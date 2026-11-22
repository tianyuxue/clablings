package cli

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/tianyuxue/clablings/internal/content"
	"github.com/tianyuxue/clablings/internal/demo"
	"github.com/tianyuxue/clablings/internal/engine"
)

func newDemoCmd() *cobra.Command {
	return newDemoLikeCmd(false)
}

func newRecordCmd() *cobra.Command {
	return newDemoLikeCmd(true)
}

func newDemoLikeCmd(record bool) *cobra.Command {
	var root, demoFile, tuiBin string
	var output string
	use := "demo"
	short := "Run a linear exercise demonstration"
	if record {
		use = "record"
		short = "Record a linear exercise demonstration with VHS"
	}
	cmd := &cobra.Command{
		Use:          use + " <exercise-id>",
		Short:        short,
		Args:         cobra.ExactArgs(1),
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if record && os.Geteuid() == 0 {
				return fmt.Errorf("record must run as the invoking user so VHS can start its browser; use clablings record without --sudo")
			}
			resolved, err := resolveRoot(root)
			if err != nil {
				return err
			}
			lib, err := content.Load(resolved)
			if err != nil {
				return err
			}
			ex := lib.ByID[args[0]]
			if ex == nil || ex.ChapterRef == nil {
				return fmt.Errorf("exercise not found: %s", args[0])
			}
			ch := ex.ChapterRef
			topo, err := engine.PrepareTopology(ch)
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
				if !filepath.IsAbs(output) {
					output, err = filepath.Abs(output)
					if err != nil {
						return err
					}
				}
				demoFile, err = filepath.Abs(demoFile)
				if err != nil {
					return err
				}
				resolved, err = filepath.Abs(resolved)
				if err != nil {
					return err
				}
				tape := filepath.Join(filepath.Dir(output), ".clablings-demo.tape")
				command := recordCommand(exe, resolved, args[0], demoFile, bin)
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
			return (&demo.Runner{TUIPath: bin, Topo: topo, Plan: plan}).Run(context.Background())
		},
	}
	cmd.Flags().StringVar(&root, "root", "", "library root (default: search upward for clablings.yaml)")
	cmd.Flags().StringVar(&demoFile, "demo", "", "demo YAML path (default: exercise/demo.yaml)")
	cmd.Flags().StringVar(&tuiBin, "tui-bin", "", "clab-tui executable path (default: resolve from PATH)")
	if record {
		cmd.Flags().StringVar(&output, "output", "", "output GIF path (default: exercise/demo.gif)")
	}
	return cmd
}

func recordCommand(exe, root, exerciseID, demoFile, tuiBin string) string {
	return demo.ShellQuote(exe) + " --sudo demo --root " + demo.ShellQuote(root) +
		" --demo " + demo.ShellQuote(demoFile) + " --tui-bin " + demo.ShellQuote(tuiBin) +
		" " + demo.ShellQuote(exerciseID)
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
