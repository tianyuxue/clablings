package cli

import (
	"strings"
	"testing"
)

func TestRecordCommandKeepsExerciseID(t *testing.T) {
	got := recordCommand(
		"/opt/clablings",
		"/lib",
		"01-vlan-trunk/03_native",
		"/tmp/demo.yaml",
		"/opt/clab-tui",
	)

	for _, want := range []string{
		"--sudo demo",
		"--root '/lib'",
		"--demo '/tmp/demo.yaml'",
		"--tui-bin '/opt/clab-tui'",
		"'01-vlan-trunk/03_native'",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("record command %q missing %q", got, want)
		}
	}
	if strings.HasSuffix(got, "--tui-bin '/opt/clab-tui'") {
		t.Fatalf("record command %q is missing the exercise argument", got)
	}
}
