package demo

import "time"

type Plan struct {
	Version int     `yaml:"version"`
	Scenes  []Scene `yaml:"scenes"`
}

type Scene struct {
	ID    string `yaml:"id"`
	Title string `yaml:"title"`
	Steps []Step `yaml:"steps"`
	Hold  string `yaml:"hold"`
}

type Step struct {
	Command   string `yaml:"command"`
	Node      string `yaml:"node"`
	Interface string `yaml:"interface"`
	Target    string `yaml:"target"`
	Action    string `yaml:"action"`
	Tab       int    `yaml:"tab"`
	Text      string `yaml:"text"`
}

func (s Scene) HoldDuration() time.Duration {
	d, _ := time.ParseDuration(s.Hold)
	return d
}

func (p Plan) Duration() time.Duration {
	var total time.Duration
	for _, scene := range p.Scenes {
		total += scene.HoldDuration()
	}
	return total
}
