package demo

import (
	"testing"
	"time"
)

func TestBuildSRTRebasesToCrop(t *testing.T) {
	base := time.Date(2026, 11, 22, 20, 0, 0, 0, time.UTC)
	plan := Plan{Scenes: []Scene{
		{ID: "a", Caption: "第一段", Hold: "3s"},
		{ID: "b", Caption: "第二段", Hold: "2s"},
	}}
	tl := &Timeline{Ready: base, Scenes: []SceneTiming{
		{ID: "a", Caption: "第一段", Start: base, End: base.Add(3 * time.Second)},
		{ID: "b", Caption: "第二段", Start: base.Add(3 * time.Second), End: base.Add(5 * time.Second)},
	}}
	got := BuildSRT(plan, tl, base.Add(-500*time.Millisecond))
	want := "1\n00:00:00,500 --> 00:00:03,500\n第一段\n\n2\n00:00:03,500 --> 00:00:05,500\n第二段\n\n"
	if got != want {
		t.Fatalf("srt:\n%s\nwant:\n%s", got, want)
	}
}

func TestBuildSRTUsesEditedCaptions(t *testing.T) {
	base := time.Date(2026, 11, 22, 20, 0, 0, 0, time.UTC)
	plan := Plan{Scenes: []Scene{{ID: "a", Caption: "改过的字幕"}}}
	tl := &Timeline{Scenes: []SceneTiming{{ID: "a", Caption: "旧字幕", Start: base, End: base.Add(2 * time.Second)}}}
	if got := BuildSRT(plan, tl, base); !contains(got, "改过的字幕") || contains(got, "旧字幕") {
		t.Fatalf("srt = %s", got)
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || len(sub) == 0 || (len(s) > 0 && indexOf(s, sub) >= 0))
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
