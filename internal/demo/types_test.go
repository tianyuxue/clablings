package demo

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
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
