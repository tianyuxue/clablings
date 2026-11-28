package cli

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"sort"
	"strings"
	"time"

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
	var root, demoFile, tuiBin, outputDir, timelinePath string
	var destroy, burn, prepareOnly, noPrepare, destroyOnly, noGitReset, noMinimap, noIntro bool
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
			if record && (prepareOnly || noPrepare || destroyOnly) {
				return fmt.Errorf("--prepare-only, --no-prepare and --destroy-only are only valid for demo")
			}
			if record {
				// Recording resets and destroys the lab. Force a dedicated
				// instance even if the caller exported CLABLINGS_INSTANCE.
				if err := os.Setenv("CLABLINGS_INSTANCE", "video"); err != nil {
					return err
				}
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
			if destroyOnly {
				return runDestroy(cmd, resolved, ex)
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
				return runRecord(cmd, resolved, ex, plan, demoFile, bin, outputDir, burn, destroy, noMinimap, noIntro)
			}
			return runDemo(cmd, resolved, ex, plan, bin, destroy, prepareOnly, noPrepare, noGitReset, timelinePath)
		},
	}
	cmd.Flags().StringVar(&root, "root", "", "library root (default: search upward for clablings.yaml)")
	cmd.Flags().StringVar(&demoFile, "demo", "", "demo YAML path (default: exercise/demo.yaml)")
	cmd.Flags().StringVar(&tuiBin, "tui-bin", "", "clab-tui executable path (default: resolve from PATH)")
	cmd.Flags().BoolVar(&destroy, "destroy", false, "destroy the lab after a successful demo")
	cmd.Flags().BoolVar(&prepareOnly, "prepare-only", false, "deploy and reset the exercise, then exit")
	cmd.Flags().BoolVar(&noPrepare, "no-prepare", false, "skip deploy and reset; use an already prepared lab")
	cmd.Flags().BoolVar(&destroyOnly, "destroy-only", false, "destroy the exercise lab and exit")
	cmd.Flags().StringVar(&timelinePath, "timeline", "", "write demo scene timing to this path")
	cmd.Flags().BoolVar(&noGitReset, "no-git-reset", false, "skip git checkout during the fast reset")
	if record {
		cmd.Flags().StringVar(&outputDir, "output-dir", "", "video directory (default: sibling vhs-video/<chapter>/<exercise>)")
		cmd.Flags().BoolVar(&burn, "burn", false, "also render a burned-in subtitle MP4")
		cmd.Flags().BoolVar(&noMinimap, "no-minimap", false, "do not overlay the topology minimap")
		cmd.Flags().BoolVar(&noIntro, "no-intro", false, "do not prepend the topology intro")
	}
	return cmd
}

// runDemo deploys the exercise chapter, arms the exercise's initial state, and
// runs the scenes against a clab-tui child process. The lab is kept unless
// --destroy is given and the demo succeeds.
func runDemo(cmd *cobra.Command, root string, ex *content.Exercise, plan demo.Plan, tuiBin string, destroy, prepareOnly, noPrepare, noGitReset bool, timelinePath string) error {
	ctx := cmd.Context()
	_, lifecycle, res, err := demoDeps(root, noGitReset)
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
	if topo != ch.TopologyPath {
		defer os.Remove(topo)
	}
	if err := (&demo.Runner{TUIPath: tuiBin, Topo: topo, Plan: plan, TimelinePath: timelinePath}).Run(ctx); err != nil {
		return err
	}
	if destroy {
		if err := lifecycle.Destroy(ctx, ch); err != nil {
			return err
		}
		removeDerived(ch)
	}
	return nil
}

func runDestroy(cmd *cobra.Command, root string, ex *content.Exercise) error {
	_, lifecycle, _, err := demoDeps(root, true)
	if err != nil {
		return err
	}
	if ex.ChapterRef == nil {
		return fmt.Errorf("exercise %s has no chapter", ex.FullID())
	}
	if err := lifecycle.Destroy(cmd.Context(), ex.ChapterRef); err != nil {
		return err
	}
	removeDerived(ex.ChapterRef)
	return nil
}

// removeDerived deletes the generated topology beside the chapter source.
func removeDerived(ch *content.Chapter) {
	if ch != nil && ch.HasTopology() {
		_ = os.Remove(engine.DerivedTopologyPath(ch))
	}
}

func runRecord(cmd *cobra.Command, root string, ex *content.Exercise, plan demo.Plan, demoFile, tuiBin, outputDir string, burn, destroy, noMinimap, noIntro bool) error {
	vhs, err := exec.LookPath("vhs")
	if err != nil {
		return fmt.Errorf("vhs not found in PATH: %w", err)
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	dir, err := demo.ResolveVideoDir(outputDir, ex.Dir)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	base := ex.ID
	raw := filepath.Join(dir, base+".raw.mp4")
	final := filepath.Join(dir, base+".mp4")
	srtPath := filepath.Join(dir, base+".zh.srt")
	timelinePath := filepath.Join(dir, base+".timeline.json")
	tape := filepath.Join(dir, "."+base+".tape")

	recordStart := time.Now()
	timingStart := time.Now()
	step := func(name string) {
		fmt.Fprintf(cmd.ErrOrStderr(), "[record] %-10s %.1fs\n", name, time.Since(timingStart).Seconds())
		timingStart = time.Now()
	}
	// Prepare outside the recording so deploy and reset never reach the video.
	prepare := exec.CommandContext(cmd.Context(), exe,
		"--sudo", "demo", "--prepare-only",
		"--root", root, "--demo", demoFile, "--tui-bin", tuiBin, "--no-git-reset", ex.FullID())
	prepare.Stdout = cmd.OutOrStdout()
	prepare.Stderr = cmd.ErrOrStderr()
	prepare.Env = os.Environ()
	if err := prepare.Run(); err != nil {
		return fmt.Errorf("prepare lab: %w", err)
	}
	removeDerived(ex.ChapterRef)
	step("prepare")
	if destroy {
		// Cleanup must also happen when VHS, encoding or burning fails.
		defer func() {
			destroyCmd := exec.Command(exe, "--sudo", "demo", "--destroy-only", "--root", root, ex.FullID())
			destroyCmd.Stdout = cmd.OutOrStdout()
			destroyCmd.Stderr = cmd.ErrOrStderr()
			destroyCmd.Env = os.Environ()
			if err := destroyCmd.Run(); err != nil {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: destroy lab: %v\n", err)
			}
		}()
	}

	timelineDir, err := os.MkdirTemp("", "clablings-timeline-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(timelineDir)
	timelineTmp := filepath.Join(timelineDir, "timeline.json")
	command := recordCommand(exe, root, ex.FullID(), demoFile, tuiBin, timelineTmp, false, true)
	if err := demo.WriteTape(tape, raw, command, plan); err != nil {
		return err
	}
	defer os.Remove(tape)

	vhsCmd := exec.CommandContext(cmd.Context(), vhs, filepath.Base(tape))
	vhsCmd.Dir = filepath.Dir(tape)
	vhsCmd.Stdin = cmd.InOrStdin()
	vhsCmd.Env = append(os.Environ(), "CLABLINGS_DEMO_TIMELINE="+timelineTmp)
	outputBytes, err := vhsCmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("vhs: %w: %s", err, strings.TrimSpace(string(outputBytes)))
	}

	step("vhs")
	timeline, err := demo.LoadTimeline(timelineTmp)
	if err != nil {
		return fmt.Errorf("read demo timeline: %w", err)
	}
	start, end, crop, err := demo.VideoWindow(timeline)
	if err != nil {
		return err
	}
	timeline.Crop = crop
	timeline.DemoFile = demoFile
	if err := demo.EncodeSegment(raw, final, start, end); err != nil {
		return err
	}
	step("encode")
	if !noMinimap && plan.Video.MinimapEnabled() {
		if err := composeMinimap(ex, plan, timeline, crop, final, end-start); err != nil {
			fmt.Fprintf(cmd.ErrOrStderr(), "warning: minimap: %v\n", err)
		}
	}
	step("minimap")
	barColor := plan.Video.SubtitleBarColor()
	if barColor == "auto" {
		if c, err := demo.DetectBackgroundColor(final); err == nil {
			barColor = c
		} else {
			fmt.Fprintf(cmd.ErrOrStderr(), "warning: sample subtitle background: %v\n", err)
			barColor = "#171717"
		}
	}
	introDur := time.Duration(0)
	if !noIntro && plan.Video.IntroEnabled() {
		d, err := composeIntro(ex, plan, final, barColor)
		if err != nil {
			fmt.Fprintf(cmd.ErrOrStderr(), "warning: intro: %v\n", err)
		} else {
			introDur = d
		}
	}
	step("intro")
	timeline.IntroSeconds = introDur.Seconds()
	timeline.SubtitleBarColor = barColor
	if err := demo.SaveTimeline(timelinePath, timeline); err != nil {
		return fmt.Errorf("save timeline: %w", err)
	}
	srtCrop := crop
	if introDur > 0 {
		srtCrop = crop.Add(-introDur)
	}
	srt := demo.BuildSRT(plan, timeline, srtCrop)
	if err := os.WriteFile(srtPath, []byte(srt), 0o644); err != nil {
		return err
	}
	voiceSrtPath := filepath.Join(dir, base+".voice.srt")
	if err := os.WriteFile(voiceSrtPath, []byte(demo.BuildVoiceSRT(plan, timeline, srtCrop)), 0o644); err != nil {
		return err
	}
	burned := filepath.Join(dir, base+"-zh.mp4")
	step("subtitle")
	if burn {
		if err := demo.BurnSubtitles(final, srtPath, burned, barColor); err != nil {
			return err
		}
	} else {
		// A previous recording may have left a burned file that no longer
		// matches this one.
		_ = os.Remove(burned)
	}
	if burn {
		step("burn")
	}
	fmt.Fprintf(cmd.ErrOrStderr(), "[record] total      %.1fs\n", time.Since(recordStart).Seconds())
	fmt.Fprintf(cmd.OutOrStdout(), "video: %s\nsubtitle: %s\n", final, srtPath)
	fmt.Fprintf(cmd.OutOrStdout(), "re-render: clablings render %s --burn\n", ex.FullID())
	return nil
}

func newRenderCmd() *cobra.Command {
	var root, outputDir, inputVideo, outputVideo, srtFile, barColorFlag string
	var burn bool
	cmd := &cobra.Command{
		Use:          "render [exercise-id]",
		Short:        "Regenerate subtitles or a burned-in video without re-recording",
		Args:         cobra.MaximumNArgs(1),
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if srtFile != "" {
				if !burn || inputVideo == "" || outputVideo == "" {
					return fmt.Errorf("--srt requires --burn, --input and --output")
				}
				color := barColorFlag
				if color == "" {
					color = "#171717"
				}
				if err := demo.BurnSubtitles(inputVideo, srtFile, outputVideo, color); err != nil {
					return err
				}
				fmt.Fprintf(cmd.OutOrStdout(), "video: %s\n", outputVideo)
				return nil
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
			dir, err := demo.ResolveVideoDir(outputDir, ex.Dir)
			if err != nil {
				return err
			}
			planPath := filepath.Join(ex.Dir, "demo.yaml")
			plan, err := demo.Load(planPath)
			if err != nil {
				return err
			}
			timelinePath := filepath.Join(dir, ex.ID+".timeline.json")
			timeline, err := demo.LoadTimeline(timelinePath)
			if err != nil {
				return fmt.Errorf("load timeline: %w", err)
			}
			if timeline.DemoFile != "" {
				plan, err = demo.Load(timeline.DemoFile)
				if err != nil {
					return err
				}
			}
			crop := timeline.Crop
			if crop.IsZero() {
				crop = timeline.Ready
			}
			if timeline.IntroSeconds > 0 {
				crop = crop.Add(-time.Duration(timeline.IntroSeconds * float64(time.Second)))
			}
			srtPath := filepath.Join(dir, ex.ID+".zh.srt")
			srt := demo.BuildSRT(plan, timeline, crop)
			if err := os.WriteFile(srtPath, []byte(srt), 0o644); err != nil {
				return err
			}
			voiceSrtPath := filepath.Join(dir, ex.ID+".voice.srt")
			if err := os.WriteFile(voiceSrtPath, []byte(demo.BuildVoiceSRT(plan, timeline, crop)), 0o644); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "subtitle: %s\nvoice script: %s\n", srtPath, voiceSrtPath)
			if inputVideo != "" && !burn {
				return fmt.Errorf("--input requires --burn")
			}
			if burn {
				raw := inputVideo
				if raw == "" {
					raw = filepath.Join(dir, ex.ID+".mp4")
				}
				if _, err := os.Stat(raw); err != nil {
					return fmt.Errorf("video %s not found; run clablings record first", raw)
				}
				barColor := timeline.SubtitleBarColor
				if barColor == "" {
					offset := 2*time.Second + time.Duration(timeline.IntroSeconds*float64(time.Second))
					if c, err := demo.DetectBackgroundColorAt(raw, offset); err == nil {
						barColor = c
						timeline.SubtitleBarColor = c
						_ = demo.SaveTimeline(timelinePath, timeline)
					}
				}
				out := outputVideo
				if out == "" {
					out = filepath.Join(dir, ex.ID+"-zh.mp4")
				}
				if err := demo.BurnSubtitles(raw, srtPath, out, barColor); err != nil {
					return err
				}
				fmt.Fprintf(cmd.OutOrStdout(), "video: %s\n", out)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&root, "root", "", "library root (default: search upward for clablings.yaml)")
	cmd.Flags().StringVar(&outputDir, "output-dir", "", "video directory (default: sibling vhs-video/<chapter>/<exercise>)")
	cmd.Flags().BoolVar(&burn, "burn", false, "render a burned-in subtitle MP4")
	cmd.Flags().StringVar(&inputVideo, "input", "", "video to burn (default: exercise clean master)")
	cmd.Flags().StringVar(&outputVideo, "output", "", "output video path (default: <exercise>-zh.mp4)")
	cmd.Flags().StringVar(&srtFile, "srt", "", "use this SRT and skip exercise/timeline lookup (requires --burn)")
	cmd.Flags().StringVar(&barColorFlag, "bar-color", "", "subtitle bar color for --srt (default #171717)")
	return cmd
}

// demoDeps builds the engine, lifecycle, and resetter shared with watch.
func demoDeps(root string, skipGit bool) (*engine.Engine, *lifecycleAdapter, *reset.Resetter, error) {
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
	res := reset.New(reset.Options{Root: root, Engine: reset.FromEngine(eng), Rebuilder: builder, SkipGit: skipGit})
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

func recordCommand(exe, root, exerciseID, demoFile, tuiBin, timelinePath string, destroy, noPrepare bool) string {
	command := demo.ShellQuote(exe) + " --sudo demo --root " + demo.ShellQuote(root) +
		" --demo " + demo.ShellQuote(demoFile) + " --tui-bin " + demo.ShellQuote(tuiBin)
	if timelinePath != "" {
		command += " --timeline " + demo.ShellQuote(timelinePath)
	}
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

// composeMinimap renders per-scene topology variants and overlays them on the
// terminal recording. Timing and focus come from the plan; failures are
// non-fatal because a recording without the map is still usable.
func composeMinimap(ex *content.Exercise, plan demo.Plan, timeline *demo.Timeline, crop time.Time, final string, duration time.Duration) error {
	if ex.ChapterRef == nil || !ex.ChapterRef.HasTopology() {
		return nil
	}
	topo, err := engine.ParseTopology(ex.ChapterRef.TopologyPath)
	if err != nil {
		return err
	}
	topo = demo.WithoutNodes(topo, plan.Video.MinimapHideNodes())
	dir, err := os.MkdirTemp("", "clablings-minimap-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)

	var hide []demo.MinimapInterval
	if plan.Video.HidesDuring("capture") {
		hide = demo.MinimapHiddenIntervals(plan, timeline, crop)
	}
	windows := demo.SceneWindows(plan, timeline, crop, hide, topo)
	if len(windows) == 0 {
		return nil
	}

	variants := map[string]string{}
	render := func(focus, labels []string) (string, error) {
		key := focusKey(focus) + "|" + focusKey(labels)
		if png, ok := variants[key]; ok {
			return png, nil
		}
		dotPath := filepath.Join(dir, fmt.Sprintf("map-%d.dot", len(variants)))
		pngPath := filepath.Join(dir, fmt.Sprintf("map-%d.png", len(variants)))
		if err := os.WriteFile(dotPath, []byte(demo.BuildTopologyDOTWithPortsAndLabels(topo, focus, labels, "LR", plan.Video.TopologyStyle(), "", plan.Video.MinimapPorts())), 0o644); err != nil {
			return "", err
		}
		if err := demo.RenderTopologyPNG(dotPath, pngPath); err != nil {
			return "", err
		}
		variants[key] = pngPath
		return pngPath, nil
	}

	var maps []demo.MapWindow
	for _, w := range windows {
		png, err := render(w.Focus, w.Labels)
		if err != nil {
			return err
		}
		maps = append(maps, demo.MapWindow{PNG: png, Start: w.Start, End: w.End})
	}
	tmp := final + ".map.mp4"
	if err := demo.ComposeMinimapTrack(final, tmp, maps, duration,
		plan.Video.MinimapWidth(), plan.Video.MinimapOpacity(),
		plan.Video.MinimapBorder(), plan.Video.MinimapPosition()); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, final)
}

// composeIntro prepends a full-screen topology title card. It returns the
// intro duration so subtitles can be shifted.
func composeIntro(ex *content.Exercise, plan demo.Plan, final, backgroundColor string) (time.Duration, error) {
	if ex.ChapterRef == nil || !ex.ChapterRef.HasTopology() {
		return 0, nil
	}
	topo, err := engine.ParseTopology(ex.ChapterRef.TopologyPath)
	if err != nil {
		return 0, err
	}
	dir, err := os.MkdirTemp("", "clablings-intro-")
	if err != nil {
		return 0, err
	}
	defer os.RemoveAll(dir)
	pngPath := ""
	if plan.Video.IntroTopology() {
		dotPath := filepath.Join(dir, "intro.dot")
		pngPath = filepath.Join(dir, "intro.png")
		dot := demo.BuildTopologyDOTStyledWithBackground(topo, nil, "TB", plan.Video.TopologyStyle(), "transparent")
		if err := os.WriteFile(dotPath, []byte(dot), 0o644); err != nil {
			return 0, err
		}
		if err := demo.RenderTopologyPNG(dotPath, pngPath); err != nil {
			return 0, err
		}
	}
	title := ex.Title
	subtitle := ex.ChapterRef.ID + " / " + ex.ID
	if plan.Video != nil && plan.Video.Intro != nil {
		if plan.Video.Intro.Title != "" {
			title = plan.Video.Intro.Title
		}
		if plan.Video.Intro.Subtitle != "" {
			subtitle = plan.Video.Intro.Subtitle
		}
	}
	duration := plan.Video.IntroDuration()
	introPath := final + ".intro.mp4"
	if backgroundColor == "" {
		backgroundColor = "#171717"
	}
	if err := demo.BuildIntro(pngPath, title, subtitle, introPath, duration, backgroundColor); err != nil {
		_ = os.Remove(introPath)
		return 0, err
	}
	defer os.Remove(introPath)
	joined := final + ".joined.mp4"
	if err := demo.ConcatVideos(introPath, final, joined); err != nil {
		_ = os.Remove(joined)
		return 0, err
	}
	if err := os.Rename(joined, final); err != nil {
		return 0, err
	}
	return duration, nil
}

func focusKey(focus []string) string {
	c := append([]string(nil), focus...)
	sort.Strings(c)
	return strings.Join(c, ",")
}
