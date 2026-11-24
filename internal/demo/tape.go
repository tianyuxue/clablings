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
	timeout := int((wait + 10*time.Second).Seconds())
	data := fmt.Sprintf(`Output "%s"

Set Shell "bash"
Set FontFamily "DejaVu Sans Mono"
Set FontSize 21
Set Width 1920
Set Height 1000
Set Padding 24
Set Framerate 25
Set WindowBar Colorful
Set TypingSpeed 15ms
Set WaitTimeout %ds

Hide
Type "clear; %s; echo __CLAB_'DONE'__"
Enter
Wait+Screen /HOST/
Show
Wait+Screen /__CLAB_DONE__/
Sleep 1s
`, filepath.Base(output), timeout, command)
	return os.WriteFile(path, []byte(data), 0o644)
}

func formatVHSWait(d time.Duration) string {
	seconds := int(d.Round(time.Second) / time.Second)
	return strconv.Itoa(seconds) + "s"
}

func ShellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\"'\"'") + "'"
}
