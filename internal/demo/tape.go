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
	wait := plan.Duration() + 10*time.Second
	data := fmt.Sprintf(`Output %s

Set Shell "bash"
Set FontFamily "DejaVu Sans Mono"
Set FontSize 14
Set Width 1200
Set Height 800
Set Padding 18
Set WindowBar Colorful
Set TypingSpeed 15ms

Type "clear; %s"
Enter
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
