package demo

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func captureFFmpeg(t *testing.T) (*string, *[]string) {
	t.Helper()
	var dir string
	var args []string
	orig := runFFmpeg
	runFFmpeg = func(d string, a []string) error {
		dir, args = d, append([]string(nil), a...)
		return nil
	}
	t.Cleanup(func() { runFFmpeg = orig })
	return &dir, &args
}

func TestEncodeSegmentArgs(t *testing.T) {
	_, args := captureFFmpeg(t)
	if err := EncodeSegment("/a/raw.mp4", "/b/out.mp4", time.Second, 3*time.Second); err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(*args, " ")
	for _, want := range []string{"-ss 1.000", "-t 2.000", "libx264", "+faststart"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("args %q missing %q", joined, want)
		}
	}
}

func TestBurnSubtitlesUsesCaptionBar(t *testing.T) {
	dir, args := captureFFmpeg(t)
	if err := BurnSubtitles("/a/raw.mp4", "/b/01_access.zh.srt", "/b/01_access-zh.mp4"); err != nil {
		t.Fatal(err)
	}
	if *dir != "/b" {
		t.Fatalf("dir = %q", *dir)
	}
	joined := strings.Join(*args, " ")
	for _, want := range []string{"pad=iw:ih+160", "subtitles=01_access.zh.srt", "libx264"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("args %q missing %q", joined, want)
		}
	}
}

func TestMaxTapeDurationCoversWaits(t *testing.T) {
	plan := Plan{Scenes: []Scene{
		{Hold: "2s", Steps: []Step{{Command: "select"}, {Command: "wait", Timeout: "3s"}}},
		{Hold: "1s", Steps: []Step{{Command: "input"}}},
	}}
	got := MaxTapeDuration(plan)
	want := 2*time.Second + 1*time.Second + 3*time.Second + 3*2*time.Second + 10*time.Second
	if got != want {
		t.Fatalf("duration = %v, want %v", got, want)
	}
}

func TestResolveVideoDir(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "clab-exercises")
	exDir := filepath.Join(root, "chapters", "01-vlan-trunk", "exercises", "01_access")
	video := filepath.Join(base, "vhs-video")
	for _, dir := range []string{exDir, video} {
		if err := osMkdirAll(dir); err != nil {
			t.Fatal(err)
		}
	}
	got, err := ResolveVideoDir("", exDir)
	want := filepath.Join(video, "01-vlan-trunk", "01_access")
	if err != nil || got != want {
		t.Fatalf("got %q, err %v, want %q", got, err, want)
	}
	if _, err := ResolveVideoDir("", t.TempDir()); err == nil {
		t.Fatal("expected error without vhs-video and --output-dir")
	}
}

func TestWriteTapeUsesWorstCaseDuration(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "demo.tape")
	plan := Plan{Scenes: []Scene{{Hold: "2s", Steps: []Step{{Command: "wait", Timeout: "3s"}}}}}
	if err := WriteTape(path, filepath.Join(dir, "raw.mp4"), "cmd", plan); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	s := string(data)
	if !strings.Contains(s, "Output \"raw.mp4\"") || !strings.Contains(s, "Set Width 1440") {
		t.Fatalf("tape:\n%s", s)
	}
	want := formatVHSWait(MaxTapeDuration(plan))
	if !strings.Contains(s, "Sleep "+want) {
		t.Fatalf("tape missing Sleep %s:\n%s", want, s)
	}
}

func TestVideoWindowAlignsCropWithReady(t *testing.T) {
	base := time.Date(2026, 11, 22, 20, 0, 0, 0, time.UTC)
	tl := &Timeline{Ready: base, Scenes: []SceneTiming{
		{ID: "a", Start: base, End: base.Add(2 * time.Second)},
		{ID: "b", Start: base.Add(2 * time.Second), End: base.Add(4 * time.Second)},
	}}
	start, end, crop, err := VideoWindow(tl)
	if err != nil {
		t.Fatal(err)
	}
	if start != 0 {
		t.Fatalf("start = %v", start)
	}
	if end != 5*time.Second {
		t.Fatalf("end = %v, want 5s", end)
	}
	if !crop.Equal(base) {
		t.Fatalf("crop = %v", crop)
	}
}

func TestComposeMinimapArgs(t *testing.T) {
	_, args := captureFFmpeg(t)
	hide := []MinimapInterval{
		{Start: 68 * time.Second, End: 78*time.Second + 420*time.Millisecond},
	}
	if err := ComposeMinimap("/v/in.mp4", "/v/topo.png", "/v/out.mp4", 420, 0.88, hide, 10*time.Second); err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(*args, " ")
	for _, want := range []string{
		"scale=420",
		"colorchannelmixer=aa=0.88",
		"enable='not(between(t,68.000,78.420))'",
		"-loop 1",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("args %q missing %q", joined, want)
		}
	}
}
