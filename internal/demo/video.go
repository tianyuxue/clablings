package demo

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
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
		"-c:v", "libx264", "-pix_fmt", "yuv420p", "-movflags", "+faststart",
		out,
	})
}

// BurnSubtitles renders srt into a bottom caption bar on the already-trimmed
// video. It is optional; subtitle text stays editable in the SRT file.
func BurnSubtitles(raw, srtPath, out string) error {
	raw, err := filepath.Abs(raw)
	if err != nil {
		return err
	}
	out, err = filepath.Abs(out)
	if err != nil {
		return err
	}
	dir := filepath.Dir(srtPath)
	style := "FontName=Noto Sans CJK SC,FontSize=10,PrimaryColour=&H00FFFFFF," +
		"OutlineColour=&H80000000,BorderStyle=3,Outline=1,Shadow=0,MarginV=6,Alignment=2"
	vf := fmt.Sprintf("pad=iw:ih+160:0:0:black,subtitles=%s:fontsdir=/usr/share/fonts/opentype/noto:force_style='%s'",
		filepath.Base(srtPath), style)
	return runFFmpeg(dir, []string{
		"-y", "-loglevel", "error",
		"-i", raw,
		"-vf", vf,
		"-c:v", "libx264", "-pix_fmt", "yuv420p", "-movflags", "+faststart",
		out,
	})
}

func osMkdirAll(dir string) error { return os.MkdirAll(dir, 0o755) }

// ComposeMinimap overlays a topology image in the bottom-right corner,
// semi-transparent with a thin border. hide lists capture-pane intervals where
// the overlay must disappear so it never covers packet text.
func ComposeMinimap(videoPath, pngPath, outPath string, width int, alpha float64, hide []MinimapInterval, duration time.Duration) error {
	filter := fmt.Sprintf(
		"[1:v]scale=%d:-1,format=rgba,pad=iw+4:ih+4:2:2:color=0x94a3b8@0.7,colorchannelmixer=aa=%.2f[pip];[0:v][pip]overlay=W-w-24:H-h-48",
		width, alpha)
	if len(hide) > 0 {
		var parts []string
		for _, iv := range hide {
			parts = append(parts, fmt.Sprintf("between(t,%.3f,%.3f)", iv.Start.Seconds(), iv.End.Seconds()))
		}
		filter += ":enable='not(" + strings.Join(parts, "+") + ")'"
	}
	return runFFmpeg("", []string{
		"-y", "-loglevel", "error",
		"-i", videoPath,
		"-loop", "1", "-i", pngPath,
		"-filter_complex", filter,
		"-t", fmt.Sprintf("%.3f", duration.Seconds()),
		"-c:v", "libx264", "-pix_fmt", "yuv420p", "-movflags", "+faststart",
		outPath,
	})
}

// VideoWindow converts wall-clock scene times to offsets in the raw recording.
// VHS starts recording a little after the process starts, so timestamps are
// shifted by calibration. crop is the wall-clock zero for subtitles.
// VideoWindow maps the detected first content frame to the scene timeline.
// Crop is the wall-clock zero for subtitles; start/end are offsets in the raw
// recording, so VHS startup delay does not affect alignment.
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
