package demo

import (
	"path/filepath"
	"testing"
	"time"
)

func TestTimelineRoundTrip(t *testing.T) {
	base := time.Date(2026, 11, 22, 20, 0, 0, 0, time.UTC)
	tl := &Timeline{}
	tl.MarkReady(base)
	tl.StartScene("a", "第一段", base)
	tl.EndScene("a", base.Add(3*time.Second))

	path := filepath.Join(t.TempDir(), "timeline.json")
	if err := SaveTimeline(path, tl); err != nil {
		t.Fatal(err)
	}
	got, err := LoadTimeline(path)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Ready.Equal(base) || len(got.Scenes) != 1 {
		t.Fatalf("got %#v", got)
	}
	if !got.Scenes[0].End.Equal(base.Add(3 * time.Second)) {
		t.Fatalf("end = %v", got.Scenes[0].End)
	}
}
