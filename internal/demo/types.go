package demo

import (
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

type Plan struct {
	Version int          `yaml:"version"`
	Video   *VideoPolicy `yaml:"video,omitempty"`
	Scenes  []Scene      `yaml:"scenes"`
}

// VideoPolicy is per-exercise presentation policy. Go supplies defaults;
// content decides whether to use an intro, a minimap, and when to hide it.
type VideoPolicy struct {
	Intro    *IntroPolicy    `yaml:"intro,omitempty"`
	Minimap  *MinimapPolicy  `yaml:"minimap,omitempty"`
	Subtitle *SubtitlePolicy `yaml:"subtitle,omitempty"`
	Topology *TopologyPolicy `yaml:"topology,omitempty"`
}

type TopologyPolicy struct {
	Style string `yaml:"style,omitempty"`
}

type SubtitlePolicy struct {
	BarColor string `yaml:"bar_color,omitempty"`
}

type IntroPolicy struct {
	Enabled     *bool  `yaml:"enabled,omitempty"`
	Duration    string `yaml:"duration,omitempty"`
	Title       string `yaml:"title,omitempty"`
	Subtitle    string `yaml:"subtitle,omitempty"`
	Description string `yaml:"description,omitempty"`
	Topology    *bool  `yaml:"topology,omitempty"`
}

type MinimapPolicy struct {
	Enabled    *bool    `yaml:"enabled,omitempty"`
	Position   string   `yaml:"position,omitempty"`
	Width      int      `yaml:"width,omitempty"`
	Opacity    float64  `yaml:"opacity,omitempty"`
	Border     *bool    `yaml:"border,omitempty"`
	HideDuring []string `yaml:"hide_during,omitempty"`
	// Ports controls interface labels: "focus" (default) labels links on the
	// focused path, "all" labels every link, "none" hides them.
	Ports string `yaml:"ports,omitempty"`
	// HideNodes removes nodes (and their links) from the minimap.
	HideNodes []string `yaml:"hide_nodes,omitempty"`
}

type Scene struct {
	ID      string `yaml:"id"`
	Title   string `yaml:"title"`
	Caption string `yaml:"caption"`
	// Speech optionally overrides punctuation for TTS. Its words must match
	// Caption; only punctuation and whitespace may differ.
	Speech   string        `yaml:"speech,omitempty"`
	Steps    []Step        `yaml:"steps"`
	Hold     string        `yaml:"hold"`
	Topology *TopologyHint `yaml:"topology,omitempty"`
}

// TopologyHint controls minimap highlighting for a scene.
type TopologyHint struct {
	Focus []string `yaml:"focus"`
	// Labels lists explicit node:interface ports to label and highlight.
	Labels []string `yaml:"labels,omitempty"`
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
	// Duration is the dwell of a `sleep` step, e.g. "4s".
	Duration string `yaml:"duration"`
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

// demoCaptionCharsPerSecond bounds how much caption text a demo scene may hold
// per second of hold. Demo captions are spoken by TTS (roughly 6-8 chars/s at
// normal voice speed), so the window has to track the audio rather than a
// silent-reading pace.
const demoCaptionCharsPerSecond = 8

var allowedCommands = map[string]bool{
	"select":       true,
	"open":         true,
	"choose":       true,
	"tab":          true,
	"close":        true,
	"input":        true,
	"session":      true,
	"wait":         true,
	"sleep":        true,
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
	if p.Video != nil && p.Video.Intro != nil && p.Video.Intro.Duration != "" {
		if d, err := time.ParseDuration(p.Video.Intro.Duration); err != nil || d <= 0 {
			return fmt.Errorf("invalid intro duration %q", p.Video.Intro.Duration)
		}
	}
	if p.Video != nil && p.Video.Intro != nil && p.Video.Intro.Description != "" {
		lines := splitNonEmpty(p.Video.Intro.Description)
		if len(lines) > 0 {
			seg := p.Video.IntroDuration() / time.Duration(len(lines))
			for _, line := range lines {
				chars := utf8.RuneCountInString(line)
				if seg > 0 && float64(chars)/seg.Seconds() > 5.5 {
					return fmt.Errorf("intro caption %q is too fast (%.1f chars/s)", line, float64(chars)/seg.Seconds())
				}
			}
		}
	}
	if p.Video != nil && p.Video.Topology != nil {
		switch p.Video.Topology.Style {
		case "", "clab", "light", "teal", "classic", "native":
		default:
			return fmt.Errorf("invalid topology style %q", p.Video.Topology.Style)
		}
	}
	if p.Video != nil && p.Video.Subtitle != nil && p.Video.Subtitle.BarColor != "" &&
		p.Video.Subtitle.BarColor != "auto" && !validHexColor(p.Video.Subtitle.BarColor) {
		return fmt.Errorf("invalid subtitle bar_color %q", p.Video.Subtitle.BarColor)
	}
	if p.Video != nil && p.Video.Minimap != nil {
		if p.Video.Minimap.Opacity < 0 || p.Video.Minimap.Opacity > 1 {
			return fmt.Errorf("minimap opacity must be between 0 and 1")
		}
		if p.Video.Minimap.Width < 0 {
			return fmt.Errorf("minimap width must be positive")
		}
		switch p.Video.Minimap.Position {
		case "", "bottom-right", "top-right", "bottom-left", "top-left":
		default:
			return fmt.Errorf("invalid minimap position %q", p.Video.Minimap.Position)
		}
		switch p.Video.Minimap.Ports {
		case "", "focus", "all", "none":
		default:
			return fmt.Errorf("invalid minimap ports %q", p.Video.Minimap.Ports)
		}
		for _, state := range p.Video.Minimap.HideDuring {
			if state != "capture" {
				return fmt.Errorf("unsupported minimap hide state %q", state)
			}
		}
	}
	for _, scene := range p.Scenes {
		if scene.ID == "" {
			return fmt.Errorf("demo scene has empty id")
		}
		if strings.Contains(scene.Caption, "-->") || strings.Contains(scene.Caption, "\n\n") {
			return fmt.Errorf("scene %s: caption contains SRT-breaking text", scene.ID)
		}
		if scene.Speech != "" && !sameSpeechText(scene.Caption, scene.Speech) {
			return fmt.Errorf("scene %s: speech must keep the caption words; only punctuation may differ", scene.ID)
		}
		if scene.Caption != "" {
			hold := scene.HoldDuration()
			if hold <= 0 {
				return fmt.Errorf("scene %s: caption requires a positive hold", scene.ID)
			}
			chars := utf8.RuneCountInString(strings.ReplaceAll(scene.Caption, "\n", ""))
			// Demo captions are voiced by TTS and the subtitle window tracks the
			// audio, so a hold that only satisfies a silent-reading pace leaves
			// seconds of dead air after every action. 8 chars/s leaves room for
			// the voice while still rejecting genuinely overlong captions.
			if rate := float64(chars) / hold.Seconds(); rate > demoCaptionCharsPerSecond {
				return fmt.Errorf("scene %s: reading speed %.1f chars/s exceeds %d", scene.ID, rate, demoCaptionCharsPerSecond)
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
			if step.Command == "sleep" {
				d, err := time.ParseDuration(step.Duration)
				if err != nil || d <= 0 {
					return fmt.Errorf("scene %s: sleep requires a positive duration", scene.ID)
				}
			}
			if step.Command == "tab" && (step.Tab < 1 || step.Tab > 4) {
				return fmt.Errorf("scene %s: tab must be between 1 and 4", scene.ID)
			}
		}
	}
	return nil
}

func boolValue(p *bool, def bool) bool {
	if p == nil {
		return def
	}
	return *p
}

func (p *VideoPolicy) IntroEnabled() bool {
	return p == nil || p.Intro == nil || boolValue(p.Intro.Enabled, true)
}

func (p *VideoPolicy) IntroDuration() time.Duration {
	if p == nil || p.Intro == nil || p.Intro.Duration == "" {
		return 4 * time.Second
	}
	d, err := time.ParseDuration(p.Intro.Duration)
	if err != nil || d <= 0 {
		return 4 * time.Second
	}
	return d
}

func (p *VideoPolicy) MinimapEnabled() bool {
	return p == nil || p.Minimap == nil || boolValue(p.Minimap.Enabled, true)
}

func (p *VideoPolicy) MinimapPorts() string {
	if p == nil || p.Minimap == nil || p.Minimap.Ports == "" {
		return "focus"
	}
	return p.Minimap.Ports
}

func (p *VideoPolicy) MinimapWidth() int {
	if p == nil || p.Minimap == nil || p.Minimap.Width <= 0 {
		return 600
	}
	return p.Minimap.Width
}

func (p *VideoPolicy) MinimapOpacity() float64 {
	if p == nil || p.Minimap == nil || p.Minimap.Opacity <= 0 {
		return 0.88
	}
	return p.Minimap.Opacity
}

func (p *VideoPolicy) MinimapBorder() bool {
	if p == nil || p.Minimap == nil {
		return true
	}
	return boolValue(p.Minimap.Border, true)
}

func (p *VideoPolicy) MinimapPosition() string {
	if p == nil || p.Minimap == nil || p.Minimap.Position == "" {
		return "bottom-right"
	}
	return p.Minimap.Position
}

func (p *VideoPolicy) HidesDuring(state string) bool {
	if p == nil || p.Minimap == nil {
		return state == "capture"
	}
	for _, s := range p.Minimap.HideDuring {
		if s == state {
			return true
		}
	}
	return false
}

// SubtitleBarColor returns auto or an explicit #RRGGBB value.
func (p *VideoPolicy) SubtitleBarColor() string {
	if p == nil || p.Subtitle == nil || p.Subtitle.BarColor == "" {
		return "auto"
	}
	return p.Subtitle.BarColor
}

func validHexColor(s string) bool {
	if len(s) != 7 || s[0] != '#' {
		return false
	}
	for _, c := range s[1:] {
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

// MinimapHideNodes returns nodes hidden from the minimap.
func (p *VideoPolicy) MinimapHideNodes() []string {
	if p == nil || p.Minimap == nil {
		return nil
	}
	return p.Minimap.HideNodes
}

// TopologyStyle returns the topology palette name, defaulting to clab.
func (p *VideoPolicy) TopologyStyle() string {
	if p == nil || p.Topology == nil || p.Topology.Style == "" {
		return "clab"
	}
	return p.Topology.Style
}

// IntroTopology controls whether the intro shows a topology graph.
func (p *VideoPolicy) IntroTopology() bool {
	if p == nil || p.Intro == nil {
		return true
	}
	return boolValue(p.Intro.Topology, true)
}

// sameSpeechText compares text after dropping punctuation and whitespace, so
// a speech override can change pauses but not wording.
func sameSpeechText(caption, speech string) bool {
	return speechKey(caption) == speechKey(speech)
}

func speechKey(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || unicode.IsPunct(r) {
			return -1
		}
		return r
	}, text)
}
