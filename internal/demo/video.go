package demo

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

// runFFmpeg is a seam so tests can inspect arguments without running ffmpeg.
var runFFmpeg = func(dir string, args []string) error {
	cmd := exec.Command("ffmpeg", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("ffmpeg: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// MaxTapeDuration is the worst-case recording length: every hold, every wait
// timeout, a per-step budget, and startup margin. Extra tail is trimmed later.
func MaxTapeDuration(p Plan) time.Duration {
	total := 10 * time.Second
	for _, scene := range p.Scenes {
		total += scene.HoldDuration()
		total += time.Duration(len(scene.Steps)) * 2 * time.Second
		for _, step := range scene.Steps {
			if step.Command == "wait" {
				total += step.TimeoutDuration()
			}
			if step.Command == "sleep" {
				if d, err := time.ParseDuration(step.Duration); err == nil {
					total += d
				}
			}
			if step.Command == "input" {
				total += time.Duration(utf8.RuneCountInString(step.Text)) * 40 * time.Millisecond
			}
		}
	}
	return total
}

// EncodeSegment cuts [start,end] out of raw and writes an MP4.
func EncodeSegment(raw, out string, start, end time.Duration) error {
	if end <= start {
		return fmt.Errorf("empty video segment: %s..%s", start, end)
	}
	return runFFmpeg("", []string{
		"-y", "-loglevel", "error",
		"-ss", fmt.Sprintf("%.3f", start.Seconds()),
		"-i", raw,
		"-t", fmt.Sprintf("%.3f", (end - start).Seconds()),
		"-c:v", "libx264", "-preset", "veryfast", "-pix_fmt", "yuv420p", "-movflags", "+faststart",
		out,
	})
}

// BurnSubtitles renders srt into a bottom caption bar on the already-trimmed
// video. It is optional; subtitle text stays editable in the SRT file.
func BurnSubtitles(raw, srtPath, out, barColor string) error {
	raw, err := filepath.Abs(raw)
	if err != nil {
		return err
	}
	out, err = filepath.Abs(out)
	if err != nil {
		return err
	}
	dir := filepath.Dir(srtPath)
	if barColor == "" {
		barColor = "#171717"
	}
	// BorderStyle=1 draws only an outline; the bar color is sampled from the
	// terminal background so it does not read as a separate black frame.
	style := "FontName=Noto Sans CJK SC,FontSize=10,PrimaryColour=&H00FFFFFF," +
		"OutlineColour=&H80000000,BorderStyle=1,Outline=1,Shadow=0,MarginV=2,Alignment=2"
	vf := fmt.Sprintf("pad=iw:ih+80:0:0:0x%s,subtitles=%s:fontsdir=/usr/share/fonts/opentype/noto:force_style='%s'",
		strings.TrimPrefix(barColor, "#"), filepath.Base(srtPath), style)
	return runFFmpeg(dir, []string{
		"-y", "-loglevel", "error",
		"-i", raw,
		"-vf", vf,
		"-c:v", "libx264", "-preset", "veryfast", "-pix_fmt", "yuv420p", "-movflags", "+faststart",
		out,
	})
}

func osMkdirAll(dir string) error { return os.MkdirAll(dir, 0o755) }

// Overlay is one timed image overlay (a minimap variant or a callout).
type Overlay struct {
	PNG      string
	Start    time.Duration
	End      time.Duration
	Width    int
	Opacity  float64
	Border   bool
	Position string
}

// ComposeOverlays chains timed image overlays onto a video. Each overlay is
// scaled, optionally bordered, made semi-transparent, and positioned in a
// corner for its time window.
func ComposeOverlays(videoPath, outPath string, overlays []Overlay, duration time.Duration) error {
	if len(overlays) == 0 {
		return nil
	}
	args := []string{"-y", "-loglevel", "error", "-i", videoPath}
	for _, ov := range overlays {
		args = append(args, "-loop", "1", "-i", ov.PNG)
	}
	var filter strings.Builder
	prev := "[0:v]"
	for i, ov := range overlays {
		label := fmt.Sprintf("m%d", i)
		next := fmt.Sprintf("v%d", i)
		border := ""
		if ov.Border {
			border = ",pad=iw+4:ih+4:2:2:color=0x94a3b8@0.7"
		}
		fmt.Fprintf(&filter, "[%d:v]scale=%d:-1,format=rgba%s,colorchannelmixer=aa=%.2f[%s];",
			i+1, ov.Width, border, ov.Opacity, label)
		x, y := overlayPosition(ov.Position)
		fmt.Fprintf(&filter, "%s[%s]overlay=%s:%s:enable='between(t,%.3f,%.3f)'[%s];",
			prev, label, x, y, ov.Start.Seconds(), ov.End.Seconds(), next)
		prev = "[" + next + "]"
	}
	last := strings.TrimSuffix(prev, ";")
	last = strings.Trim(last, "[]")
	filter.WriteString("[" + last + "]null[outv]")
	args = append(args,
		"-filter_complex", filter.String(),
		"-map", "[outv]",
		"-t", fmt.Sprintf("%.3f", duration.Seconds()),
		"-c:v", "libx264", "-preset", "veryfast", "-pix_fmt", "yuv420p", "-movflags", "+faststart",
		outPath,
	)
	return runFFmpeg("", args)
}

func overlayPosition(pos string) (string, string) {
	switch pos {
	case "top-right":
		return "W-w-24", "24"
	case "bottom-left":
		return "24", "H-h-48"
	case "top-left":
		return "24", "24"
	default:
		return "W-w-24", "H-h-48"
	}
}

// BuildIntro renders a full-screen topology title card. Description text is
// intentionally not drawn here: it belongs to the subtitle track so it can be
// voiced later.
func BuildIntro(pngPath, title, subtitle, outPath string, duration time.Duration, backgroundColor string) error {
	if backgroundColor == "" {
		backgroundColor = "#0f1117"
	}
	dir := filepath.Dir(outPath)
	titleFile := filepath.Join(dir, ".intro-title.txt")
	subtitleFile := filepath.Join(dir, ".intro-subtitle.txt")
	if err := os.WriteFile(titleFile, []byte(title), 0o644); err != nil {
		return err
	}
	defer os.Remove(titleFile)
	if err := os.WriteFile(subtitleFile, []byte(subtitle), 0o644); err != nil {
		return err
	}
	defer os.Remove(subtitleFile)
	font := "/usr/share/fonts/opentype/noto/NotoSansCJK-Regular.ttc"
	fadeOut := duration.Seconds() - 0.4
	if fadeOut < 0 {
		fadeOut = 0
	}
	args := []string{
		"-y", "-loglevel", "error",
		"-f", "lavfi", "-i", fmt.Sprintf("color=c=0x%s:s=1920x1000:r=25:d=%.3f", strings.TrimPrefix(backgroundColor, "#"), duration.Seconds()),
	}
	var filter string
	if pngPath == "" {
		filter = fmt.Sprintf(
			"[0:v]drawtext=fontfile=%s:textfile=%s:x=(w-text_w)/2:y=400:fontsize=64:fontcolor=0xf8fafc,"+
				"drawtext=fontfile=%s:textfile=%s:x=(w-text_w)/2:y=489:fontsize=32:fontcolor=0x94a3b8,"+
				"fade=t=in:st=0:d=0.4,fade=t=out:st=%.2f:d=0.4[v]",
			font, titleFile, font, subtitleFile, fadeOut)
	} else {
		args = append(args, "-loop", "1", "-i", pngPath)
		filter = fmt.Sprintf(
			"[1:v]scale=-1:689[g];[0:v][g]overlay=(W-w)/2:189[bg];"+
				"[bg]drawtext=fontfile=%s:textfile=%s:x=(w-text_w)/2:y=49:fontsize=56:fontcolor=0xf8fafc,"+
				"drawtext=fontfile=%s:textfile=%s:x=(w-text_w)/2:y=116:fontsize=29:fontcolor=0x94a3b8,"+
				"fade=t=in:st=0:d=0.4,fade=t=out:st=%.2f:d=0.4[v]",
			font, titleFile, font, subtitleFile, fadeOut)
	}
	args = append(args,
		"-filter_complex", filter,
		"-map", "[v]",
		"-t", fmt.Sprintf("%.3f", duration.Seconds()),
		"-c:v", "libx264", "-preset", "veryfast", "-pix_fmt", "yuv420p", "-movflags", "+faststart",
		outPath,
	)
	return runFFmpeg("", args)
}

// ConcatVideos prepends intro to body.
func ConcatVideos(intro, body, outPath string) error {
	return runFFmpeg("", []string{
		"-y", "-loglevel", "error",
		"-i", intro, "-i", body,
		"-filter_complex", "[0:v][1:v]concat=n=2:v=1:a=0[v]",
		"-map", "[v]",
		"-c:v", "libx264", "-preset", "veryfast", "-pix_fmt", "yuv420p", "-movflags", "+faststart",
		outPath,
	})
}

// VideoWindow maps the hidden-start recording to the scene timeline.
func VideoWindow(tl *Timeline) (start, end time.Duration, crop time.Time, err error) {
	if tl == nil || tl.Ready.IsZero() {
		return 0, 0, time.Time{}, fmt.Errorf("timeline has no ready event")
	}
	if len(tl.Scenes) == 0 {
		return 0, 0, time.Time{}, fmt.Errorf("timeline has no scenes")
	}
	crop = tl.Ready
	start = 0
	last := tl.Scenes[len(tl.Scenes)-1].End
	end = start + last.Sub(tl.Ready) + time.Second
	if end <= start {
		return 0, 0, time.Time{}, fmt.Errorf("empty video window")
	}
	return start, end, crop, nil
}

// ResolveVideoDir maps an exercise directory to its chapter-archived output
// directory, preferring an explicit value, then CLAB_VIDEO_ROOT, then a
// sibling vhs-video repository.
func ResolveVideoDir(explicit, exerciseDir string) (string, error) {
	if explicit != "" {
		return filepath.Abs(explicit)
	}
	chapterDir := filepath.Dir(filepath.Dir(exerciseDir))
	chapter := filepath.Base(chapterDir)
	exercise := filepath.Base(exerciseDir)
	if root := os.Getenv("CLAB_VIDEO_ROOT"); root != "" {
		return filepath.Join(root, chapter, exercise), nil
	}
	libRoot := filepath.Dir(filepath.Dir(chapterDir))
	videoRoot := filepath.Join(libRoot, "..", "vhs-video")
	info, err := os.Stat(videoRoot)
	if err != nil || !info.IsDir() {
		return "", fmt.Errorf("video repository not found; pass --output-dir or set CLAB_VIDEO_ROOT")
	}
	return filepath.Join(videoRoot, chapter, exercise), nil
}

// DetectBackgroundColor samples a frame and returns its most common color.
// Terminal UIs are dominated by their background, so the mode is a reliable
// subtitle-bar color even when the VHS theme changes.
func DetectBackgroundColor(videoPath string) (string, error) {
	return DetectBackgroundColorAt(videoPath, 2*time.Second)
}

// DetectBackgroundColorAt samples at a specific offset, useful when the video
// starts with an intro that has a different background.
func DetectBackgroundColorAt(videoPath string, at time.Duration) (string, error) {
	cmd := exec.Command("ffmpeg", "-loglevel", "error", "-ss", fmt.Sprintf("%.3f", at.Seconds()), "-i", videoPath,
		"-frames:v", "1", "-f", "image2pipe", "-vcodec", "png", "-")
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("sample background: %w", err)
	}
	img, err := png.Decode(bytes.NewReader(out))
	if err != nil {
		return "", err
	}
	return dominantColor(img), nil
}

func dominantColor(img image.Image) string {
	counts := map[uint32]int{}
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, a := img.At(x, y).RGBA()
			if a == 0 {
				continue
			}
			counts[(r>>8)<<16|(g>>8)<<8|(bl>>8)]++
		}
	}
	var best uint32
	bestN := -1
	for c, n := range counts {
		if n > bestN {
			best, bestN = c, n
		}
	}
	return fmt.Sprintf("#%06x", best)
}

func splitNonEmpty(s string) []string {
	var out []string
	for _, line := range strings.Split(s, "\n") {
		if strings.TrimSpace(line) != "" {
			out = append(out, line)
		}
	}
	return out
}

// MapWindow is one minimap image and its visible interval.
type MapWindow struct {
	PNG   string
	Start time.Duration
	End   time.Duration
}

// ComposeMinimapTrack builds a transparent minimap track and overlays it once.
// Chaining one overlay per scene is much slower because every layer is
// re-evaluated for every frame.
func ComposeMinimapTrack(bodyPath, outPath string, windows []MapWindow, duration time.Duration, width int, opacity float64, border bool, position string) error {
	if len(windows) == 0 {
		return nil
	}
	sort.Slice(windows, func(i, j int) bool { return windows[i].Start < windows[j].Start })
	dir, err := os.MkdirTemp("", "clablings-map-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)

	scaled := map[string]string{}
	for _, w := range windows {
		if _, ok := scaled[w.PNG]; ok {
			continue
		}
		out := filepath.Join(dir, fmt.Sprintf("map-%d.png", len(scaled)))
		filter := fmt.Sprintf("scale=%d:-1,format=rgba", width)
		if border {
			filter += ",pad=iw+4:ih+4:2:2:color=0x94a3b8@0.7"
		}
		filter += fmt.Sprintf(",colorchannelmixer=aa=%.2f", opacity)
		if err := runFFmpeg("", []string{"-y", "-loglevel", "error", "-i", w.PNG, "-vf", filter, "-frames:v", "1", out}); err != nil {
			return err
		}
		scaled[w.PNG] = out
	}
	first := scaled[windows[0].PNG]
	f, err := os.Open(first)
	if err != nil {
		return err
	}
	cfg, err := png.DecodeConfig(f)
	_ = f.Close()
	if err != nil {
		return err
	}
	transparent := filepath.Join(dir, "transparent.png")
	if err := writeTransparentPNG(transparent, cfg.Width, cfg.Height); err != nil {
		return err
	}

	var list strings.Builder
	cursor := time.Duration(0)
	add := func(path string, d time.Duration) {
		if d <= 0 {
			return
		}
		fmt.Fprintf(&list, "file '%s'\nduration %.3f\n", path, d.Seconds())
	}
	for _, w := range windows {
		if w.Start > cursor {
			add(transparent, w.Start-cursor)
		}
		end := w.End
		if end > duration {
			end = duration
		}
		add(scaled[w.PNG], end-w.Start)
		cursor = end
	}
	if cursor < duration {
		add(transparent, duration-cursor)
	}
	listPath := filepath.Join(dir, "list.txt")
	if err := os.WriteFile(listPath, []byte(list.String()), 0o644); err != nil {
		return err
	}
	track := filepath.Join(dir, "track.mov")
	if err := runFFmpeg("", []string{
		"-y", "-loglevel", "error",
		"-f", "concat", "-safe", "0", "-i", listPath,
		"-vf", "fps=25,format=rgba", "-c:v", "qtrle", "-pix_fmt", "rgba", track,
	}); err != nil {
		return err
	}
	x, y := overlayPosition(position)
	filter := fmt.Sprintf("[0:v][1:v]overlay=x=%s:y=%s:format=auto", x, y)
	return runFFmpeg("", []string{
		"-y", "-loglevel", "error",
		"-i", bodyPath, "-i", track,
		"-filter_complex", filter,
		"-t", fmt.Sprintf("%.3f", duration.Seconds()),
		"-c:v", "libx264", "-preset", "veryfast", "-pix_fmt", "yuv420p", "-movflags", "+faststart",
		outPath,
	})
}

func writeTransparentPNG(path string, w, h int) error {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return png.Encode(f, img)
}
