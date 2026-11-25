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
		`fillcolor="#0284c7"`,
		`"sw1" [color="#38bdf8", shape=hexagon`,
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

func TestBuildTopologyDOTHighlightsFocus(t *testing.T) {
	topo := &engine.Topology{
		Nodes: []engine.TopoNode{{Name: "h1", Group: "host"}, {Name: "sw1", Group: "switch"}},
		Links: []engine.TopoLink{{A: "h1", B: "sw1"}},
	}
	dot := BuildTopologyDOTWithOptions(topo, []string{"h1", "sw1"}, "TB")
	if !strings.Contains(dot, `"h1" [color="#f472b6"`) {
		t.Fatalf("node highlight missing:\n%s", dot)
	}
	if !strings.Contains(dot, `"h1" -- "sw1" [color="#f472b6"`) {
		t.Fatalf("edge highlight missing:\n%s", dot)
	}
	if !strings.Contains(dot, "rankdir=TB") {
		t.Fatalf("direction missing:\n%s", dot)
	}
}

func TestBuildTopologyDOTPortLabelsFocus(t *testing.T) {
	topo := &engine.Topology{
		Nodes: []engine.TopoNode{
			{Name: "h1", Group: "host"},
			{Name: "h2", Group: "host"},
			{Name: "sw1", Group: "switch"},
			{Name: "sw2", Group: "switch"},
		},
		Links: []engine.TopoLink{
			{A: "h1", PortA: "eth1", B: "sw1", PortB: "eth1"},
			{A: "h2", PortA: "eth1", B: "sw1", PortB: "eth2"},
			{A: "sw1", PortA: "eth3", B: "sw2", PortB: "eth1"},
		},
	}
	dot := BuildTopologyDOTWithPorts(topo, []string{"h1", "sw1"}, "LR", "clab", "", "focus")
	if !strings.Contains(dot, "headlabel=<<TABLE") || !strings.Contains(dot, ">eth1</FONT>") {
		t.Fatalf("switch-side port label missing:\n%s", dot)
	}
	for _, absent := range []string{">eth2</FONT>", ">eth3</FONT>"} {
		if strings.Contains(dot, absent) {
			t.Fatalf("unfocused link label %q present:\n%s", absent, dot)
		}
	}
}

func TestBuildTopologyDOTPortLabelsAll(t *testing.T) {
	topo := &engine.Topology{
		Nodes: []engine.TopoNode{
			{Name: "h1", Group: "host"},
			{Name: "sw1", Group: "switch"},
			{Name: "sw2", Group: "switch"},
		},
		Links: []engine.TopoLink{
			{A: "h1", PortA: "eth1", B: "sw1", PortB: "eth1"},
			{A: "sw1", PortA: "eth3", B: "sw2", PortB: "eth1"},
		},
	}
	dot := BuildTopologyDOTWithPorts(topo, nil, "LR", "clab", "", "all")
	for _, want := range []string{">eth1</FONT>", ">eth3</FONT>"} {
		if !strings.Contains(dot, want) {
			t.Fatalf("port label %q missing:\n%s", want, dot)
		}
	}
}

func TestBuildTopologyDOTExplicitHostLabel(t *testing.T) {
	topo := &engine.Topology{
		Nodes: []engine.TopoNode{{Name: "h1", Group: "host"}, {Name: "sw1", Group: "switch"}},
		Links: []engine.TopoLink{{A: "h1", PortA: "eth1", B: "sw1", PortB: "eth1"}},
	}
	dot := BuildTopologyDOTWithPortsAndLabels(topo, []string{"h1"}, []string{"h1:eth1"}, "LR", "clab", "", "focus")
	if !strings.Contains(dot, "taillabel=<<TABLE") || !strings.Contains(dot, ">eth1</FONT>") {
		t.Fatalf("host-side label missing:\n%s", dot)
	}
	if strings.Contains(dot, "headlabel") {
		t.Fatalf("unexpected switch-side label:\n%s", dot)
	}
}

func TestBuildTopologyDOTExplicitSwitchLabels(t *testing.T) {
	topo := &engine.Topology{
		Nodes: []engine.TopoNode{
			{Name: "h1", Group: "host"},
			{Name: "sw1", Group: "switch"},
			{Name: "sw2", Group: "switch"},
		},
		Links: []engine.TopoLink{
			{A: "h1", PortA: "eth1", B: "sw1", PortB: "eth1"},
			{A: "sw1", PortA: "eth3", B: "sw2", PortB: "eth1"},
		},
	}
	dot := BuildTopologyDOTWithPortsAndLabels(topo, []string{"sw1"}, []string{"sw1:eth1", "sw1:eth3"}, "LR", "clab", "", "focus")
	for _, want := range []string{">eth1</FONT>", ">eth3</FONT>", "headlabel=<<TABLE", "taillabel=<<TABLE"} {
		if !strings.Contains(dot, want) {
			t.Fatalf("label %q missing:\n%s", want, dot)
		}
	}
}

func TestBuildTopologyDOTPortLabelsDefaultOff(t *testing.T) {
	topo := &engine.Topology{
		Nodes: []engine.TopoNode{{Name: "h1", Group: "host"}, {Name: "sw1", Group: "switch"}},
		Links: []engine.TopoLink{{A: "h1", PortA: "eth1", B: "sw1", PortB: "eth1"}},
	}
	dot := BuildTopologyDOT(topo)
	if strings.Contains(dot, "taillabel") || strings.Contains(dot, "headlabel") {
		t.Fatalf("default DOT should not contain port labels:\n%s", dot)
	}
}

func TestSceneFocusExplicitAndDerived(t *testing.T) {
	topo := &engine.Topology{
		Nodes: []engine.TopoNode{{Name: "h2"}, {Name: "sw1"}},
		Links: []engine.TopoLink{{A: "sw1", PortA: "eth2", B: "h2", PortB: "eth1"}},
	}
	explicit := Scene{Topology: &TopologyHint{Focus: []string{"h2", "h2", "sw1"}}}
	if got := SceneFocus(explicit, topo); len(got) != 2 || got[0] != "h2" {
		t.Fatalf("explicit = %#v", got)
	}
	derived := Scene{Steps: []Step{{Command: "select", Node: "sw1", Interface: "eth2"}}}
	got := SceneFocus(derived, topo)
	if len(got) != 2 || got[0] != "sw1" || got[1] != "h2" {
		t.Fatalf("derived = %#v", got)
	}
}

func TestSceneWindowsSkipHiddenCapture(t *testing.T) {
	base := time.Date(2026, 11, 23, 10, 0, 0, 0, time.UTC)
	plan := Plan{Scenes: []Scene{{ID: "a"}, {ID: "b"}, {ID: "c"}}}
	tl := &Timeline{Scenes: []SceneTiming{
		{ID: "a", Start: base, End: base.Add(2 * time.Second)},
		{ID: "b", Start: base.Add(2 * time.Second), End: base.Add(5 * time.Second)},
		{ID: "c", Start: base.Add(5 * time.Second), End: base.Add(7 * time.Second)},
	}}
	hide := []MinimapInterval{{Start: 2 * time.Second, End: 5 * time.Second}}
	got := SceneWindows(plan, tl, base, hide, nil)
	if len(got) != 2 || got[0].Start != 0 || got[1].Start != 5*time.Second {
		t.Fatalf("windows = %#v", got)
	}
}
