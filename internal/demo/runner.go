package demo

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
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
	if err := yaml.Unmarshal(data, &plan); err != nil {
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
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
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
			if step.Command == "wait" {
				if err := client.WaitScreen(step.Text, step.TimeoutDuration()); err != nil {
					_ = cmd.Process.Kill()
					_ = cmd.Wait()
					return fmt.Errorf("scene %s: %w", scene.ID, err)
				}
				continue
			}
			id++
			if err := client.Command(Request{
				Version: 1, ID: fmt.Sprintf("%d", id), Command: step.Command,
				Node: step.Node, Interface: step.Interface, Target: step.Target,
				Action: step.Action, Tab: step.Tab, Text: step.Text,
			}); err != nil {
				_ = cmd.Process.Kill()
				_ = cmd.Wait()
				return fmt.Errorf("scene %s step %d: %w", scene.ID, id, err)
			}
		}
		if d := scene.HoldDuration(); d > 0 {
			timer := time.NewTimer(d)
			select {
			case <-ctx.Done():
				timer.Stop()
				_ = cmd.Process.Kill()
				_ = cmd.Wait()
				return ctx.Err()
			case <-timer.C:
			}
		}
		timeline.EndScene(scene.ID, time.Now())
	}
	id++
	if err := client.Command(Request{Version: 1, ID: fmt.Sprintf("%d", id), Command: "quit"}); err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return fmt.Errorf("quit clab-tui: %w", err)
	}
	return cmd.Wait()
}
