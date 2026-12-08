package demo

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

type Runner struct {
	TUIPath      string
	Topo         string
	Plan         Plan
	TimelinePath string
}

func Load(path string) (Plan, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Plan{}, err
	}
	var plan Plan
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&plan); err != nil {
		return Plan{}, err
	}
	if err := Validate(plan); err != nil {
		return Plan{}, err
	}
	return plan, nil
}

func (r *Runner) Run(ctx context.Context) error {
	runDir, err := os.MkdirTemp("", "clablings-demo-")
	if err != nil {
		return fmt.Errorf("create demo run directory: %w", err)
	}
	defer os.RemoveAll(runDir)

	topo := r.Topo
	if !filepath.IsAbs(topo) {
		topo, err = filepath.Abs(topo)
		if err != nil {
			return err
		}
	}
	// containerlab inspects the working directory, so give the TUI a directory
	// with exactly one topology file to avoid "found N lab files" failures.
	topoLink := filepath.Join(runDir, "demo.clab.yml")
	if err := os.Symlink(topo, topoLink); err != nil {
		return fmt.Errorf("link demo topology: %w", err)
	}
	socket := filepath.Join(runDir, "control.sock")

	cmd := exec.CommandContext(ctx, r.TUIPath, "--file", topoLink, "--control-socket", socket)
	cmd.Dir = runDir
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start clab-tui: %w", err)
	}
	client, err := Dial(socket, 10*time.Second)
	if err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return err
	}
	defer client.Close()
	if err := client.WaitEvent("topology.ready", 10*time.Second); err != nil {
		stopTUI(cmd, client)
		return fmt.Errorf("wait for topology: %w", err)
	}
	timelinePath := r.TimelinePath
	if timelinePath == "" {
		timelinePath = os.Getenv("CLABLINGS_DEMO_TIMELINE")
	}
	timeline := &Timeline{}
	timeline.MarkReady(time.Now())
	defer func() {
		if timelinePath != "" {
			_ = SaveTimeline(timelinePath, timeline)
		}
	}()

	id := 0
	for _, scene := range r.Plan.Scenes {
		timeline.StartScene(scene.ID, scene.Caption, time.Now())
		for _, step := range scene.Steps {
			if step.Command == "sleep" {
				// Lets a demo dwell on a state before the next action, so the
				// take lines up with the narration instead of front-loading
				// every keystroke into the first second.
				d, _ := time.ParseDuration(step.Duration)
				timer := time.NewTimer(d)
				select {
				case <-ctx.Done():
					timer.Stop()
					stopTUI(cmd, client)
					return ctx.Err()
				case <-timer.C:
				}
				continue
			}
			if step.Command == "wait" {
				if err := client.WaitScreen(step.Text, step.TimeoutDuration()); err != nil {
					stopTUI(cmd, client)
					return fmt.Errorf("scene %s: %w", scene.ID, err)
				}
				continue
			}
			if step.Command == "input" {
				if err := sendInput(func(text string) error {
					id++
					return client.Command(Request{Version: 1, ID: fmt.Sprintf("%d", id), Command: "input", Text: text})
				}, step.Text, inputDelay(step), time.Sleep); err != nil {
					stopTUI(cmd, client)
					return fmt.Errorf("scene %s input: %w", scene.ID, err)
				}
				if strings.HasSuffix(step.Text, "\n") {
					// Give the shell time to execute and redraw its prompt
					// before the next command starts typing.
					time.Sleep(250 * time.Millisecond)
				}
				continue
			}
			id++
			if err := client.Command(Request{
				Version: 1, ID: fmt.Sprintf("%d", id), Command: step.Command,
				Node: step.Node, Interface: step.Interface, Target: step.Target,
				Action: step.Action, Tab: step.Tab, Text: step.Text,
			}); err != nil {
				stopTUI(cmd, client)
				return fmt.Errorf("scene %s step %d: %w", scene.ID, id, err)
			}
			if step.Command == "clear_screen" {
				// Let the shell redraw its prompt before typing the next
				// command; otherwise the first characters can overwrite it.
				time.Sleep(300 * time.Millisecond)
			}
		}
		if d := scene.HoldDuration(); d > 0 {
			timer := time.NewTimer(d)
			select {
			case <-ctx.Done():
				timer.Stop()
				stopTUI(cmd, client)
				return ctx.Err()
			case <-timer.C:
			}
		}
		timeline.EndScene(scene.ID, time.Now())
	}
	id++
	if err := client.Command(Request{Version: 1, ID: fmt.Sprintf("%d", id), Command: "quit"}); err != nil {
		stopTUI(cmd, client)
		return fmt.Errorf("quit clab-tui: %w", err)
	}
	return cmd.Wait()
}

// stopTUI asks the TUI to quit so it can close sessions, then kills it if it
// does not exit promptly. Error paths use it instead of SIGKILL alone.
func stopTUI(cmd *exec.Cmd, client *Client) {
	done := make(chan struct{})
	go func() {
		_ = client.Command(Request{Version: 1, ID: "stop", Command: "quit"})
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
	}
	waited := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(waited)
	}()
	select {
	case <-waited:
	case <-time.After(2 * time.Second):
		_ = cmd.Process.Kill()
		<-waited
	}
}

// inputDelay is the per-character delay for visible command typing. Demo input
// is typed by default; reveal: instant/false disables it.
func inputDelay(step Step) time.Duration {
	switch step.Reveal {
	case "instant", "false":
		return 0
	}
	return 40 * time.Millisecond
}

// sendInput types text one rune at a time so viewers see the command being
// entered instead of it appearing all at once.
func sendInput(send func(string) error, text string, delay time.Duration, sleep func(time.Duration)) error {
	runes := []rune(text)
	for i, r := range runes {
		if err := send(string(r)); err != nil {
			return err
		}
		if i < len(runes)-1 && delay > 0 {
			sleep(delay)
		}
	}
	return nil
}
