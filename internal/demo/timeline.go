package demo

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Timeline records when the demo became ready and when each scene ran. Its
// timestamps are wall-clock so the recorder can align video, trimming, and
// subtitles without hand-written timecodes.
type Timeline struct {
	Ready            time.Time     `json:"ready"`
	Crop             time.Time     `json:"crop,omitempty"`
	DemoFile         string        `json:"demo_file,omitempty"`
	IntroSeconds     float64       `json:"intro_seconds,omitempty"`
	SubtitleBarColor string        `json:"subtitle_bar_color,omitempty"`
	Scenes           []SceneTiming `json:"scenes"`
}

type SceneTiming struct {
	ID      string    `json:"id"`
	Caption string    `json:"caption,omitempty"`
	Start   time.Time `json:"start"`
	End     time.Time `json:"end"`
}

func (t *Timeline) MarkReady(at time.Time) { t.Ready = at }

func (t *Timeline) StartScene(id, caption string, at time.Time) {
	t.Scenes = append(t.Scenes, SceneTiming{ID: id, Caption: caption, Start: at})
}

func (t *Timeline) EndScene(id string, at time.Time) {
	for i := len(t.Scenes) - 1; i >= 0; i-- {
		if t.Scenes[i].ID == id {
			t.Scenes[i].End = at
			return
		}
	}
}

func SaveTimeline(path string, tl *Timeline) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(tl, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(path, data, 0o644)
}

func LoadTimeline(path string) (*Timeline, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var tl Timeline
	if err := json.Unmarshal(data, &tl); err != nil {
		return nil, fmt.Errorf("parse timeline %s: %w", path, err)
	}
	return &tl, nil
}
