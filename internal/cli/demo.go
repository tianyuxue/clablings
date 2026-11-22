package cli

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/tianyuxue/clablings/internal/build"
	"github.com/tianyuxue/clablings/internal/config"
	"github.com/tianyuxue/clablings/internal/content"
	"github.com/tianyuxue/clablings/internal/demo"
	"github.com/tianyuxue/clablings/internal/engine"
	"github.com/tianyuxue/clablings/internal/reset"
	"github.com/tianyuxue/clablings/internal/state"
)

func newDemoCmd() *cobra.Command {
	return newDemoLikeCmd(false)
}

func newRecordCmd() *cobra.Command {
	return newDemoLikeCmd(true)
}

func newDemoLikeCmd(record bool) *cobra.Command {
	var root, demoFile, tuiBin, output string
	var destroy, prepareOnly, noPrepare bool
	use := "demo"
	short := "Run the current exercise demonstration"
	if record {
		use = "record"
		short = "Record the current exercise demonstration with VHS"
	}
	cmd := &cobra.Command{
		Use:          use + " [exercise-id]",
		Short:        short,
		Args:         cobra.MaximumNArgs(1),
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if record && os.Geteuid() == 0 {
				return fmt.Errorf("record must run as the invoking user so VHS can start its browser; use clablings record without --sudo")
			}
			if record && (prepareOnly || noPrepare) {
				return fmt.Errorf("--prepare-only and --no-prepare are only valid for demo")
			}
			resolved, err := resolveRoot(root)
			if err != nil {
				return err
			}
			lib, err := content.Load(resolved)
			if err != nil {
				return err
			}
			ex, err := resolveDemoExercise(lib, resolved, args)
			if err != nil {
				return err
			}
			if demoFile == "" {
				demoFile = filepath.Join(ex.Dir, "demo.yaml")
			}
			plan, err := demo.Load(demoFile)
			if err != nil {
				return fmt.Errorf("load demo %s: %w", demoFile, err)
			}
			bin, err := resolveTUI(tuiBin)
			if err != nil {
				return err
			}
			if record {
				return runRecord(cmd, resolved, ex, plan, demoFile, bin, output, destroy)
			}
			return runDemo(cmd, resolved, ex, plan, bin, destroy, prepareOnly, noPrepare)
		},
	}
	cmd.Flags().StringVar(&root, "root", "", "library root (default: search upward for clablings.yaml)")
	cmd.Flags().StringVar(&demoFile, "demo", "", "demo YAML path (default: exercise/demo.yaml)")
	cmd.Flags().StringVar(&tuiBin, "tui-bin", "", "clab-tui executable path (default: resolve from PATH)")
	cmd.Flags().BoolVar(&destroy, "destroy", false, "destroy the lab after a successful demo")
	cmd.Flags().BoolVar(&prepareOnly, "prepare-only", false, "deploy and reset the exercise, then exit")
	cmd.Flags().BoolVar(&noPrepare, "no-prepare", false, "skip deploy and reset; use an already prepared lab")
	if record {
		cmd.Flags().StringVar(&output, "output", "", "output GIF path (default: exercise/demo.gif)")
	}
	return cmd
}

// runDemo deploys the exercise chapter, arms the exercise's initial state, and
// runs the scenes against a clab-tui child process. The lab is kept unless
// --destroy is given and the demo succeeds.
func runDemo(cmd *cobra.Command, root string, ex *content.Exercise, plan demo.Plan, tuiBin string, destroy, prepareOnly, noPrepare bool) error {
	ctx := cmd.Context()
	_, lifecycle, res, err := demoDeps(root)
	if err != nil {
		return err
	}
	ch := ex.ChapterRef
	if ch == nil {
		return fmt.Errorf("exercise %s has no chapter", ex.FullID())
	}
	if !noPrepare && ex.Type != content.TypeQuiz && ch.HasTopology() {
		if err := lifecycle.Deploy(ctx, ch); err != nil {
			return fmt.Errorf("prepare chapter %s: %w", ch.ID, err)
		}
		if err := res.Fast(ctx, ex); err != nil {
			return fmt.Errorf("reset exercise %s: %w", ex.FullID(), err)
		}
	}
	if prepareOnly {
		return nil
	}
	topo, err := engine.PrepareTopology(ch)
	if err != nil {
		return err
	}
	if err := (&demo.Runner{TUIPath: tuiBin, Topo: topo, Plan: plan}).Run(ctx); err != nil {
		return err
	}
	if destroy {
		return lifecycle.Destroy(ctx, ch)
	}
	return nil
}

func runRecord(cmd *cobra.Command, root string, ex *content.Exercise, plan demo.Plan, demoFile, tuiBin, output string, destroy bool) error {
	vhs, err := exec.LookPath("vhs")
	if err != nil {
		return fmt.Errorf("vhs not found in PATH: %w", err)
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if output == "" {
		output = filepath.Join(filepath.Dir(demoFile), "demo.gif")
	}
	output, err = filepath.Abs(output)
	if err != nil {
		return err
	}
	demoFile, err = filepath.Abs(demoFile)
	if err != nil {
		return err
	}
	root, err = filepath.Abs(root)
	if err != nil {
		return err
	}
	// Prepare outside the recording so deployment and reset output never land
	// in the video; the tape then runs the demo with --no-prepare.
	prepare := exec.CommandContext(cmd.Context(), exe,
		"--sudo", "demo", "--prepare-only",
		"--root", root, "--demo", demoFile, "--tui-bin", tuiBin, ex.FullID())
	prepare.Stdout = cmd.OutOrStdout()
	prepare.Stderr = cmd.ErrOrStderr()
	if err := prepare.Run(); err != nil {
		return fmt.Errorf("prepare lab: %w", err)
	}
	tape := filepath.Join(filepath.Dir(output), ".clablings-demo.tape")
	command := recordCommand(exe, root, ex.FullID(), demoFile, tuiBin, destroy, true)
	if err := demo.WriteTape(tape, output, command, plan); err != nil {
		return err
	}
	defer os.Remove(tape)
	vhsCmd := exec.CommandContext(cmd.Context(), vhs, filepath.Base(tape))
	vhsCmd.Dir = filepath.Dir(tape)
	vhsCmd.Stdin = cmd.InOrStdin()
	outputBytes, err := vhsCmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("vhs: %w: %s", err, strings.TrimSpace(string(outputBytes)))
	}
	return nil
}

// demoDeps builds the engine, lifecycle, and resetter shared with watch.
func demoDeps(root string) (*engine.Engine, *lifecycleAdapter, *reset.Resetter, error) {
	cfg, err := config.Load()
	if err != nil {
		cfg = nil
	}
	clabBin := "containerlab"
	dockerBin := "docker"
	defaultImage := ""
	if cfg != nil {
		clabBin = binOr(cfg.Containerlab.BinPath, clabBin)
		dockerBin = binOr(cfg.Docker.BinPath, dockerBin)
		defaultImage = cfg.Build.DefaultImage
	}
	eng := engine.New(clabBin, dockerBin)
	builder := build.New(eng.Runner(), dockerBin, defaultImage)
	res := reset.New(reset.Options{Root: root, Engine: reset.FromEngine(eng), Rebuilder: builder})
	return eng, newLifecycleAdapter(eng), res, nil
}

// resolveDemoExercise picks the exercise the demo should show: an explicit ID,
// then the exercise whose directory contains the working directory, then the
// current exercise recorded by watch. It never writes progress state.
func resolveDemoExercise(lib *content.Library, root string, args []string) (*content.Exercise, error) {
	if len(args) == 1 {
		return lib.Resolve(args[0])
	}
	if wd, err := os.Getwd(); err == nil {
		if ex := exerciseAt(lib, wd); ex != nil {
			return ex, nil
		}
	}
	st, err := state.Load(root)
	if err == nil && st != nil && st.Current != "" {
		if ex := lib.ByID[st.Current]; ex != nil {
			return ex, nil
		}
	}
	var corrupt *state.CorruptError
	if err != nil && !errors.As(err, &corrupt) {
		return nil, err
	}
	return nil, fmt.Errorf("no exercise selected: pass an exercise ID, run from an exercise directory, or start clablings watch first")
}

// exerciseAt returns the exercise whose directory contains dir.
func exerciseAt(lib *content.Library, dir string) *content.Exercise {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil
	}
	for {
		for _, ex := range lib.Order {
			exAbs, err := filepath.Abs(ex.Dir)
			if err != nil {
				continue
			}
			if exAbs == abs {
				return ex
			}
		}
		parent := filepath.Dir(abs)
		if parent == abs {
			return nil
		}
		abs = parent
	}
}

func recordCommand(exe, root, exerciseID, demoFile, tuiBin string, destroy, noPrepare bool) string {
	command := demo.ShellQuote(exe) + " --sudo demo --root " + demo.ShellQuote(root) +
		" --demo " + demo.ShellQuote(demoFile) + " --tui-bin " + demo.ShellQuote(tuiBin)
	if noPrepare {
		command += " --no-prepare"
	}
	if destroy {
		command += " --destroy"
	}
	return command + " " + demo.ShellQuote(exerciseID)
}

func resolveTUI(explicit string) (string, error) {
	if explicit != "" {
		abs, err := filepath.Abs(explicit)
		if err != nil {
			return "", err
		}
		return abs, nil
	}
	if configured := os.Getenv("CLAB_TUI_BIN"); configured != "" {
		return resolveTUI(configured)
	}
	if bin, err := exec.LookPath("clab-tui"); err == nil {
		return bin, nil
	}
	candidates := []string{"/usr/local/bin/clab-tui", "/usr/bin/clab-tui"}
	if sudoUser := os.Getenv("SUDO_USER"); sudoUser != "" {
		if u, err := user.Lookup(sudoUser); err == nil {
			candidates = append(candidates, filepath.Join(u.HomeDir, ".local", "bin", "clab-tui"))
		}
	}
	for _, candidate := range candidates {
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate, nil
		}
	}
	return "", fmt.Errorf("clab-tui not found; set --tui-bin or CLAB_TUI_BIN")
}
