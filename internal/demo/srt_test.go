package demo

import (
	"strings"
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

func TestBuildSRTIncludesIntroCues(t *testing.T) {
	base := time.Date(2026, 11, 23, 10, 0, 0, 0, time.UTC)
	plan := Plan{
		Video:  &VideoPolicy{Intro: &IntroPolicy{Description: "第一行\n第二行"}},
		Scenes: []Scene{{ID: "a", Caption: "场景"}},
	}
	tl := &Timeline{IntroSeconds: 4, Scenes: []SceneTiming{
		{ID: "a", Start: base, End: base.Add(2 * time.Second)},
	}}
	got := BuildSRT(plan, tl, base.Add(-4*time.Second))
	for _, want := range []string{
		"00:00:00,000 --> 00:00:02,000\n第一行",
		"00:00:02,000 --> 00:00:04,000\n第二行",
		"00:00:04,000 --> 00:00:06,000\n场景",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("srt missing %q:\n%s", want, got)
		}
	}
}

func TestBuildVoiceSRTAddsPauses(t *testing.T) {
	base := time.Date(2026, 11, 25, 10, 0, 0, 0, time.UTC)
	plan := Plan{Scenes: []Scene{{
		ID: "a", Caption: "先看主机 h1：地址正常，\n接口也是 UP。",
	}}}
	tl := &Timeline{Scenes: []SceneTiming{{ID: "a", Start: base, End: base.Add(2 * time.Second)}}}
	got := BuildVoiceSRT(plan, tl, base)
	if !strings.Contains(got, "先看主机 h1。地址正常，接口也是 UP。") {
		t.Fatalf("voice srt = %s", got)
	}
}

func TestBuildVoiceSRTUsesSpeechOverride(t *testing.T) {
	base := time.Date(2026, 11, 25, 10, 0, 0, 0, time.UTC)
	plan := Plan{Scenes: []Scene{{
		ID: "a", Caption: "先看主机 h1：地址正常。",
		Speech: "先看主机 h1。地址正常。",
	}}}
	tl := &Timeline{Scenes: []SceneTiming{{ID: "a", Start: base, End: base.Add(2 * time.Second)}}}
	got := BuildVoiceSRT(plan, tl, base)
	if !strings.Contains(got, "先看主机 h1。地址正常。") {
		t.Fatalf("voice srt = %s", got)
	}
}
