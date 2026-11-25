package demo

import (
	"fmt"
	"strings"
	"time"
)

// BuildSRT renders scene captions as an SRT file rebased to crop. Captions
// come from the current plan when present, else from the recorded timeline,
// so editing demo.yaml can refresh subtitles without re-recording.
func BuildSRT(plan Plan, tl *Timeline, crop time.Time) string {
	return buildSRT(plan, tl, crop, false)
}

// BuildVoiceSRT renders the TTS script with the same cue timing as BuildSRT.
// It uses Scene.Speech when present, otherwise derives punctuation from the
// caption so line breaks and colons become readable pauses.
func BuildVoiceSRT(plan Plan, tl *Timeline, crop time.Time) string {
	return buildSRT(plan, tl, crop, true)
}

func buildSRT(plan Plan, tl *Timeline, crop time.Time, voice bool) string {
	captions := map[string]string{}
	speech := map[string]string{}
	for _, scene := range plan.Scenes {
		if scene.Caption != "" {
			captions[scene.ID] = scene.Caption
		}
		if scene.Speech != "" {
			speech[scene.ID] = scene.Speech
		}
	}
	var sb strings.Builder
	n := 0
	if tl.IntroSeconds > 0 && plan.Video != nil && plan.Video.Intro != nil {
		lines := splitNonEmpty(plan.Video.Intro.Description)
		if len(lines) > 0 {
			intro := time.Duration(tl.IntroSeconds * float64(time.Second))
			seg := intro / time.Duration(len(lines))
			for i, line := range lines {
				start := time.Duration(i) * seg
				end := start + seg
				n++
				fmt.Fprintf(&sb, "%d\n%s --> %s\n%s\n\n", n, srtTime(start), srtTime(end), line)
			}
		}
	}
	for _, scene := range tl.Scenes {
		caption := scene.Caption
		if c := captions[scene.ID]; c != "" {
			caption = c
		}
		if voice {
			if s := speech[scene.ID]; s != "" {
				caption = s
			} else {
				caption = autoSpeech(caption)
			}
		}
		if caption == "" {
			continue
		}
		start := scene.Start.Sub(crop)
		end := scene.End.Sub(crop)
		if start < 0 {
			start = 0
		}
		if end <= start {
			continue
		}
		n++
		fmt.Fprintf(&sb, "%d\n%s --> %s\n%s\n\n", n, srtTime(start), srtTime(end), strings.TrimSpace(caption))
	}
	return sb.String()
}

// autoSpeech turns display line breaks and colons into punctuation that TTS
// can pause on. It never changes words; Scene.Speech can override it.
func autoSpeech(caption string) string {
	lines := splitNonEmpty(caption)
	var sb strings.Builder
	for i, line := range lines {
		line = strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(line, "：", "。"), ":", "。"))
		if i < len(lines)-1 && !endsSpeechPause(line) {
			line += "，"
		}
		sb.WriteString(line)
	}
	return sb.String()
}

func endsSpeechPause(line string) bool {
	runes := []rune(strings.TrimSpace(line))
	if len(runes) == 0 {
		return true
	}
	return strings.ContainsRune("，。！？；、,.!?;", runes[len(runes)-1])
}

func srtTime(d time.Duration) string {
	ms := d.Milliseconds()
	hours := ms / 3_600_000
	ms %= 3_600_000
	minutes := ms / 60_000
	ms %= 60_000
	seconds := ms / 1000
	ms %= 1000
	return fmt.Sprintf("%02d:%02d:%02d,%03d", hours, minutes, seconds, ms)
}
