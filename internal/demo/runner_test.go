package demo

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const fakeTUI = `#!/usr/bin/env python3
import json, os, socket, sys
args = sys.argv
path = args[args.index("--control-socket") + 1]
try:
    os.unlink(path)
except FileNotFoundError:
    pass
srv = socket.socket(socket.AF_UNIX)
srv.bind(path)
srv.listen(1)
conn, _ = srv.accept()
f = conn.makefile("rw")
f.write(json.dumps({"version": 1, "event": "hello"}) + "\n")
f.write(json.dumps({"version": 1, "event": "topology.ready", "target": "lab"}) + "\n")
f.flush()
for line in f:
    req = json.loads(line)
    text = "ready" if req.get("command") == "screen" else ""
    f.write(json.dumps({"version": 1, "id": req["id"], "ok": True, "text": text}) + "\n")
    f.flush()
    if req.get("command") == "quit":
        break
`

func TestRunnerWritesTimeline(t *testing.T) {
	dir := t.TempDir()
	fake := filepath.Join(dir, "fake-tui.py")
	if err := os.WriteFile(fake, []byte(fakeTUI), 0o755); err != nil {
		t.Fatal(err)
	}
	timelinePath := filepath.Join(dir, "timeline.json")
	plan := Plan{Version: 1, Scenes: []Scene{
		{ID: "a", Caption: "第一段", Hold: "100ms", Steps: []Step{{Command: "select", Node: "h1"}}},
		{ID: "b", Caption: "第二段", Hold: "100ms", Steps: []Step{{Command: "wait", Text: "ready", Timeout: "2s"}}},
	}}
	r := Runner{TUIPath: fake, Topo: "/tmp/topo.clab.yml", Plan: plan, TimelinePath: timelinePath}
	if err := r.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	tl, err := LoadTimeline(timelinePath)
	if err != nil {
		t.Fatal(err)
	}
	if tl.Ready.IsZero() {
		t.Fatal("ready not recorded")
	}
	if len(tl.Scenes) != 2 || tl.Scenes[0].ID != "a" || tl.Scenes[1].ID != "b" {
		t.Fatalf("scenes = %#v", tl.Scenes)
	}
	if !tl.Scenes[0].End.After(tl.Scenes[0].Start) {
		t.Fatalf("scene a timing = %#v", tl.Scenes[0])
	}
}

func TestSendInputTypesEachRune(t *testing.T) {
	var sent []string
	var sleeps []time.Duration
	err := sendInput(func(s string) error {
		sent = append(sent, s)
		return nil
	}, "ab\n", 10*time.Millisecond, func(d time.Duration) { sleeps = append(sleeps, d) })
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(sent, "") != "ab\n" || len(sent) != 3 {
		t.Fatalf("sent = %#v", sent)
	}
	if len(sleeps) != 2 || sleeps[0] != 10*time.Millisecond {
		t.Fatalf("sleeps = %#v", sleeps)
	}
}

func TestInputDelayHonorsReveal(t *testing.T) {
	if got := inputDelay(Step{}); got != 40*time.Millisecond {
		t.Fatalf("default delay = %v", got)
	}
	for _, reveal := range []string{"instant", "false"} {
		if got := inputDelay(Step{Reveal: reveal}); got != 0 {
			t.Fatalf("%s delay = %v", reveal, got)
		}
	}
}
