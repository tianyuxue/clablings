package demo

import (
	"strings"
	"testing"
	"time"

	"github.com/tianyuxue/clablings/internal/engine"
)

func TestBuildTopologyDOTGroupsAndLinks(t *testing.T) {
	dot := BuildTopologyDOT(&engine.Topology{
		Nodes: []engine.TopoNode{
			{Name: "h1", Group: "host"},
			{Name: "sw1", Group: "switch"},
		},
		Links: []engine.TopoLink{{A: "h1", B: "sw1"}},
	})
	for _, want := range []string{
		`"h1" [fillcolor="#1d4ed8"]`,
		`"sw1" [shape=hexagon`,
		`"h1" -- "sw1"`,
		`rankdir=LR`,
	} {
		if !strings.Contains(dot, want) {
			t.Fatalf("dot missing %q:\n%s", want, dot)
		}
	}
}

func TestMinimapHiddenIntervals(t *testing.T) {
	base := time.Date(2026, 11, 23, 10, 0, 0, 0, time.UTC)
	plan := Plan{Scenes: []Scene{
		{ID: "before", Steps: []Step{{Command: "select"}}},
		{ID: "capture", Steps: []Step{{Command: "choose", Action: "filter:icmp"}}},
		{ID: "capture-close", Steps: []Step{{Command: "capture", Action: "close"}}},
		{ID: "after", Steps: []Step{{Command: "tab"}}},
	}}
	tl := &Timeline{Ready: base, Scenes: []SceneTiming{
		{ID: "before", Start: base, End: base.Add(2 * time.Second)},
		{ID: "capture", Start: base.Add(2 * time.Second), End: base.Add(5 * time.Second)},
		{ID: "capture-close", Start: base.Add(5 * time.Second), End: base.Add(7 * time.Second)},
		{ID: "after", Start: base.Add(7 * time.Second), End: base.Add(9 * time.Second)},
	}}
	got := MinimapHiddenIntervals(plan, tl, base)
	if len(got) != 1 || got[0].Start != 2*time.Second || got[0].End != 7*time.Second {
		t.Fatalf("intervals = %#v", got)
	}
}

func TestMinimapHiddenIntervalsEmptyWithoutCapture(t *testing.T) {
	plan := Plan{Scenes: []Scene{{ID: "a"}}}
	tl := &Timeline{Scenes: []SceneTiming{{ID: "a", Start: time.Unix(0, 0), End: time.Unix(1, 0)}}}
	if got := MinimapHiddenIntervals(plan, tl, time.Unix(0, 0)); len(got) != 0 {
		t.Fatalf("intervals = %#v", got)
	}
}
