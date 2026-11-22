package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tianyuxue/clablings/internal/content"
)

func TestRecordCommandKeepsExerciseID(t *testing.T) {
	got := recordCommand(
		"/opt/clablings",
		"/lib",
		"01-vlan-trunk/03_native",
		"/tmp/demo.yaml",
		"/opt/clab-tui",
		"/tmp/timeline.json",
		false,
		true,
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
	if strings.Contains(got, "--destroy") {
		t.Fatalf("record command %q should not destroy by default", got)
	}
	if !strings.Contains(got, "--no-prepare") {
		t.Fatalf("record command %q should skip preparation inside VHS", got)
	}
	if strings.HasSuffix(got, "--tui-bin '/opt/clab-tui'") {
		t.Fatalf("record command %q is missing the exercise argument", got)
	}
}

func TestRecordCommandCanDestroy(t *testing.T) {
	got := recordCommand("/opt/clablings", "/lib", "01-vlan-trunk/01_access", "/tmp/demo.yaml", "/opt/clab-tui", "/tmp/timeline.json", true, false)
	if !strings.Contains(got, "--destroy") {
		t.Fatalf("record command %q missing --destroy", got)
	}
	if strings.Contains(got, "--no-prepare") {
		t.Fatalf("record command %q should only skip preparation when asked", got)
	}
}

func TestResolveDemoExercisePrecedence(t *testing.T) {
	root := t.TempDir()
	lib := &content.Library{
		Order: []*content.Exercise{
			{ID: "01_access", Chapter: "ch", Dir: filepath.Join(root, "ch", "exercises", "01_access")},
			{ID: "02_trunk", Chapter: "ch", Dir: filepath.Join(root, "ch", "exercises", "02_trunk")},
		},
		ByID: map[string]*content.Exercise{},
	}
	for _, ex := range lib.Order {
		lib.ByID[ex.FullID()] = ex
	}

	got, err := resolveDemoExercise(lib, root, []string{"02_trunk"})
	if err != nil || got.ID != "02_trunk" {
		t.Fatalf("explicit: got %v, err %v", got, err)
	}

	nested := filepath.Join(lib.Order[0].Dir, "h2")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(nested)
	got, err = resolveDemoExercise(lib, root, nil)
	if err != nil || got.ID != "01_access" {
		t.Fatalf("cwd: got %v, err %v", got, err)
	}
}

func TestResolveDemoExerciseFallsBackToCurrent(t *testing.T) {
	root := t.TempDir()
	lib := &content.Library{
		Order: []*content.Exercise{
			{ID: "01_access", Chapter: "ch", Dir: filepath.Join(root, "ch", "exercises", "01_access")},
		},
		ByID: map[string]*content.Exercise{},
	}
	lib.ByID["ch/01_access"] = lib.Order[0]

	state := `{"version":1,"current":"ch/01_access","exercises":{}}` + "\n"
	if err := os.WriteFile(filepath.Join(root, ".clablings_state.json"), []byte(state), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := resolveDemoExercise(lib, root, nil)
	if err != nil || got.ID != "01_access" {
		t.Fatalf("current: got %v, err %v", got, err)
	}
}

func TestResolveDemoExerciseWithoutSelection(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	if _, err := resolveDemoExercise(&content.Library{}, root, nil); err == nil {
		t.Fatal("expected an error when nothing selects an exercise")
	}
}
