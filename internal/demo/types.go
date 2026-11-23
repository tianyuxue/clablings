package demo

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

type Plan struct {
	Version int     `yaml:"version"`
	Scenes  []Scene `yaml:"scenes"`
}

type Scene struct {
	ID      string `yaml:"id"`
	Title   string `yaml:"title"`
	Caption string `yaml:"caption"`
	Steps   []Step `yaml:"steps"`
	Hold    string `yaml:"hold"`
}

type Step struct {
	Command   string `yaml:"command"`
	Node      string `yaml:"node"`
	Interface string `yaml:"interface"`
	Target    string `yaml:"target"`
	Action    string `yaml:"action"`
	Tab       int    `yaml:"tab"`
	Text      string `yaml:"text"`
	Timeout   string `yaml:"timeout"`
	// Reveal controls whether input is typed on screen: "instant" or "false"
	// disables the per-character delay; default is visible typing.
	Reveal string `yaml:"reveal"`
}

func (s Scene) HoldDuration() time.Duration {
	d, _ := time.ParseDuration(s.Hold)
	return d
}

// TimeoutDuration returns the wait timeout, defaulting to five seconds.
func (s Step) TimeoutDuration() time.Duration {
	d, err := time.ParseDuration(s.Timeout)
	if err != nil || d <= 0 {
		return 5 * time.Second
	}
	return d
}

func (p Plan) Duration() time.Duration {
	var total time.Duration
	for _, scene := range p.Scenes {
		total += scene.HoldDuration()
	}
	return total
}

var allowedCommands = map[string]bool{
	"select":       true,
	"open":         true,
	"choose":       true,
	"tab":          true,
	"close":        true,
	"input":        true,
	"session":      true,
	"wait":         true,
	"clear_screen": true,
	"capture":      true,
	"trace":        true,
}

// Validate checks that a plan only uses supported commands, has readable
// captions, and carries the values the runner needs.
func Validate(p Plan) error {
	if p.Version != 1 {
		return fmt.Errorf("unsupported demo version %d", p.Version)
	}
	if len(p.Scenes) == 0 {
		return fmt.Errorf("demo has no scenes")
	}
	for _, scene := range p.Scenes {
		if scene.ID == "" {
			return fmt.Errorf("demo scene has empty id")
		}
		if strings.Contains(scene.Caption, "-->") || strings.Contains(scene.Caption, "\n\n") {
			return fmt.Errorf("scene %s: caption contains SRT-breaking text", scene.ID)
		}
		if scene.Caption != "" {
			hold := scene.HoldDuration()
			if hold <= 0 {
				return fmt.Errorf("scene %s: caption requires a positive hold", scene.ID)
			}
			chars := utf8.RuneCountInString(strings.ReplaceAll(scene.Caption, "\n", ""))
			if rate := float64(chars) / hold.Seconds(); rate > 5 {
				return fmt.Errorf("scene %s: reading speed %.1f chars/s exceeds 5", scene.ID, rate)
			}
		}
		for _, step := range scene.Steps {
			if !allowedCommands[step.Command] {
				return fmt.Errorf("scene %s: unsupported command %q", scene.ID, step.Command)
			}
			if step.Command == "wait" {
				if step.Text == "" {
					return fmt.Errorf("scene %s: wait requires text", scene.ID)
				}
				if step.Timeout != "" {
					if _, err := time.ParseDuration(step.Timeout); err != nil {
						return fmt.Errorf("scene %s: invalid wait timeout %q", scene.ID, step.Timeout)
					}
				}
			}
			if step.Command == "tab" && (step.Tab < 1 || step.Tab > 4) {
				return fmt.Errorf("scene %s: tab must be between 1 and 4", scene.ID)
			}
		}
	}
	return nil
}
