package demo

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func WriteTape(path, output, command string, plan Plan) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	wait := MaxTapeDuration(plan)
	data := fmt.Sprintf(`Output "%s"

Set Shell "bash"
Set FontFamily "DejaVu Sans Mono"
Set FontSize 16
Set Width 1440
Set Height 900
Set Padding 18
Set Framerate 25
Set WindowBar Colorful
Set TypingSpeed 15ms
Set WaitTimeout 60s

Hide
Type "clear; %s"
Enter
Wait+Screen /HOST/
Show
Sleep %s
`, filepath.Base(output), command, formatVHSWait(wait))
	return os.WriteFile(path, []byte(data), 0o644)
}

func formatVHSWait(d time.Duration) string {
	seconds := int(d.Round(time.Second) / time.Second)
	return strconv.Itoa(seconds) + "s"
}

func ShellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\"'\"'") + "'"
}
