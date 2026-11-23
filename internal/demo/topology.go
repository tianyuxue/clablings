package demo

import (
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/tianyuxue/clablings/internal/engine"
)

// MinimapInterval is a video-time range where the topology minimap is hidden.
type MinimapInterval struct {
	Start time.Duration
	End   time.Duration
}

// BuildTopologyDOT renders the parsed topology as a compact left-to-right
// Graphviz graph styled for the dark terminal recording.
func BuildTopologyDOT(topo *engine.Topology) string {
	return BuildTopologyDOTWithOptions(topo, nil, "LR")
}

// BuildTopologyDOTWithOptions renders a topology with optional node/edge
// highlighting and a layout direction (LR for the minimap, TB for the intro).
func BuildTopologyDOTWithOptions(topo *engine.Topology, focus []string, rankdir string) string {
	if rankdir == "" {
		rankdir = "LR"
	}
	focused := map[string]bool{}
	for _, name := range focus {
		focused[name] = true
	}
	var b strings.Builder
	b.WriteString("graph \"topology\" {\n")
	fmt.Fprintf(&b, "  graph [rankdir=%s, bgcolor=\"#0f1117\", pad=\"0.35\", nodesep=\"0.40\", ranksep=\"0.55\", margin=0];\n", rankdir)
	b.WriteString("  node [shape=box, style=\"rounded,filled\", fontcolor=\"#f8fafc\", fontname=\"Noto Sans CJK SC\", fontsize=20, color=\"#334155\", penwidth=1.4, margin=\"0.20,0.12\", height=0.55];\n")
	b.WriteString("  edge [color=\"#64748b\", penwidth=1.8];\n")
	for _, n := range topo.Nodes {
		fill := "#1d4ed8"
		shape := ""
		switch strings.ToLower(n.Group) {
		case "switch":
			fill, shape = "#7c3aed", "shape=hexagon, height=0.75, "
		case "router":
			fill, shape = "#0f766e", "shape=diamond, height=0.85, "
		}
		highlight := ""
		if focused[n.Name] {
			highlight = `color="#ff5f87", penwidth=3, `
		}
		fmt.Fprintf(&b, "  %s [%s%sfillcolor=%q];\n", dotQuote(n.Name), highlight, shape, fill)
	}
	for _, l := range topo.Links {
		if focused[l.A] && focused[l.B] {
			fmt.Fprintf(&b, "  %s -- %s [color=\"#ff5f87\", penwidth=3];\n", dotQuote(l.A), dotQuote(l.B))
			continue
		}
		fmt.Fprintf(&b, "  %s -- %s;\n", dotQuote(l.A), dotQuote(l.B))
	}
	b.WriteString("}\n")
	return b.String()
}

func dotQuote(s string) string {
	return `"` + strings.ReplaceAll(s, `"`, `\"`) + `"`
}

// RenderTopologyPNG renders a DOT file with Graphviz.
func RenderTopologyPNG(dotPath, pngPath string) error {
	cmd := exec.Command("dot", "-Tpng", "-Gdpi=180", "-o", pngPath, dotPath)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("graphviz: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// MinimapHiddenIntervals returns capture-pane intervals in video time. The
// minimap fades out while a capture pane is open so it never covers packets.
func MinimapHiddenIntervals(plan Plan, tl *Timeline, crop time.Time) []MinimapInterval {
	steps := map[string][]Step{}
	for _, scene := range plan.Scenes {
		steps[scene.ID] = scene.Steps
	}
	var out []MinimapInterval
	var open time.Time
	for _, scene := range tl.Scenes {
		for _, step := range steps[scene.ID] {
			switch {
			case step.Command == "capture" && step.Action == "start":
				open = scene.Start
			case step.Command == "choose" && strings.HasPrefix(step.Action, "filter:"):
				// Capture is started by picking a filter from Interface Actions.
				open = scene.Start
			case step.Command == "capture" && step.Action == "close":
				if !open.IsZero() {
					out = append(out, MinimapInterval{
						Start: maxDuration(0, open.Sub(crop)),
						End:   maxDuration(0, scene.End.Sub(crop)),
					})
					open = time.Time{}
				}
			}
		}
	}
	return out
}

func maxDuration(a, b time.Duration) time.Duration {
	if a > b {
		return a
	}
	return b
}

// SceneFocus returns the topology nodes a scene should highlight: explicit
// scene.topology.focus wins; otherwise the last selected/session node and the
// peer of a selected interface.
func SceneFocus(scene Scene, topo *engine.Topology) []string {
	if scene.Topology != nil && len(scene.Topology.Focus) > 0 {
		return dedupeStrings(scene.Topology.Focus)
	}
	var focus []string
	for _, step := range scene.Steps {
		if step.Node == "" {
			continue
		}
		focus = append(focus, step.Node)
		if step.Interface != "" {
			if peer := linkPeer(topo, step.Node, step.Interface); peer != "" {
				focus = append(focus, peer)
			}
		}
	}
	return dedupeStrings(focus)
}

func linkPeer(topo *engine.Topology, node, iface string) string {
	if topo == nil {
		return ""
	}
	for _, l := range topo.Links {
		if l.A == node && l.PortA == iface {
			return l.B
		}
		if l.B == node && l.PortB == iface {
			return l.A
		}
	}
	return ""
}

func dedupeStrings(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}

// SceneWindow is one interval where a minimap variant is visible.
type SceneWindow struct {
	Start time.Duration
	End   time.Duration
	Focus []string
}

// SceneWindows maps scene timing to focus variants, skipping intervals where
// the policy hides the minimap.
func SceneWindows(plan Plan, tl *Timeline, crop time.Time, hide []MinimapInterval, topo *engine.Topology) []SceneWindow {
	scenes := map[string]Scene{}
	for _, s := range plan.Scenes {
		scenes[s.ID] = s
	}
	var out []SceneWindow
	for _, timing := range tl.Scenes {
		start := timing.Start.Sub(crop)
		end := timing.End.Sub(crop)
		if start < 0 {
			start = 0
		}
		if end <= start || hiddenInterval(start, end, hide) {
			continue
		}
		scene := scenes[timing.ID]
		out = append(out, SceneWindow{Start: start, End: end, Focus: SceneFocus(scene, topo)})
	}
	return out
}

func hiddenInterval(start, end time.Duration, hide []MinimapInterval) bool {
	for _, iv := range hide {
		if start < iv.End && end > iv.Start {
			return true
		}
	}
	return false
}
