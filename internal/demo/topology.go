package demo

import (
	"fmt"
	"os"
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
	var b strings.Builder
	b.WriteString("graph \"topology\" {\n")
	b.WriteString("  graph [rankdir=LR, bgcolor=\"#0f1117\", pad=\"0.35\", nodesep=\"0.40\", ranksep=\"0.55\", margin=0];\n")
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
		fmt.Fprintf(&b, "  %s [%sfillcolor=%q];\n", dotQuote(n.Name), shape, fill)
	}
	for _, l := range topo.Links {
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

// WriteTopologyDot writes the graph source for a topology.
func WriteTopologyDot(topo *engine.Topology, path string) error {
	return os.WriteFile(path, []byte(BuildTopologyDOT(topo)), 0o644)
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
