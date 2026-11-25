package demo

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLoadRejectsUnknownCommand(t *testing.T) {
	path := filepath.Join(t.TempDir(), "demo.yaml")
	if err := os.WriteFile(path, []byte("version: 1\nscenes:\n  - id: a\n    caption: 题目\n    hold: 2s\n    steps:\n      - command: explode\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil || !strings.Contains(err.Error(), "unsupported command") {
		t.Fatalf("err = %v", err)
	}
}

func TestLoadAcceptsWaitAndCaption(t *testing.T) {
	path := filepath.Join(t.TempDir(), "demo.yaml")
	data := "version: 1\nscenes:\n  - id: a\n    caption: 题目内容\n    hold: 2s\n    steps:\n      - command: wait\n        text: ok\n        timeout: 2s\n"
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err != nil {
		t.Fatal(err)
	}
}

func TestValidateRejectsUnreadableCaption(t *testing.T) {
	plan := Plan{Version: 1, Scenes: []Scene{{
		ID: "a", Caption: strings.Repeat("字", 30), Hold: "2s",
	}}}
	if err := Validate(plan); err == nil || !strings.Contains(err.Error(), "reading speed") {
		t.Fatalf("err = %v", err)
	}
}

func TestVideoPolicyDefaults(t *testing.T) {
	var p *VideoPolicy
	if !p.IntroEnabled() || p.IntroDuration() != 4*time.Second {
		t.Fatal("intro defaults")
	}
	if !p.MinimapEnabled() || p.MinimapWidth() != 600 || p.MinimapOpacity() != 0.88 || !p.MinimapBorder() {
		t.Fatal("minimap defaults")
	}
	if p.MinimapPorts() != "focus" {
		t.Fatalf("minimap ports default = %q", p.MinimapPorts())
	}
	if !p.HidesDuring("capture") {
		t.Fatal("capture should hide by default")
	}
}

func TestValidateMinimapPorts(t *testing.T) {
	plan := Plan{
		Version: 1,
		Video:   &VideoPolicy{Minimap: &MinimapPolicy{Ports: "bogus"}},
		Scenes:  []Scene{{ID: "a", Hold: "1s"}},
	}
	if err := Validate(plan); err == nil || !strings.Contains(err.Error(), "minimap ports") {
		t.Fatalf("err = %v", err)
	}
	for _, ports := range []string{"", "focus", "all", "none"} {
		plan.Video.Minimap.Ports = ports
		if err := Validate(plan); err != nil {
			t.Fatalf("ports %q: %v", ports, err)
		}
	}
}

func TestLoadVideoPolicy(t *testing.T) {
	path := filepath.Join(t.TempDir(), "demo.yaml")
	data := `version: 1
video:
  intro:
    enabled: false
    duration: 6s
  minimap:
    width: 300
    opacity: 0.7
    border: false
    hide_during: []
scenes:
  - id: a
    hold: 1s
`
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	plan, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Video.IntroEnabled() || plan.Video.IntroDuration() != 6*time.Second {
		t.Fatal("intro policy")
	}
	if plan.Video.MinimapWidth() != 300 || plan.Video.MinimapOpacity() != 0.7 || plan.Video.MinimapBorder() {
		t.Fatal("minimap policy")
	}
	if plan.Video.HidesDuring("capture") {
		t.Fatal("hide_during empty should not hide")
	}
}

func TestValidateSpeechKeepsCaptionWords(t *testing.T) {
	plan := Plan{
		Version: 1,
		Scenes: []Scene{{
			ID: "a", Caption: "先看主机 h1：地址正常。",
			Speech: "先看主机 h1。地址正常。",
			Hold:   "3s",
		}},
	}
	if err := Validate(plan); err != nil {
		t.Fatalf("punctuation-only speech should pass: %v", err)
	}
	plan.Scenes[0].Speech = "先看主机 h2。地址正常。"
	if err := Validate(plan); err == nil || !strings.Contains(err.Error(), "speech") {
		t.Fatalf("changed words should fail: %v", err)
	}
}
