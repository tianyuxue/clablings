package demo

import (
	"fmt"
	"html"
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

type topologyPalette struct {
	Background    string
	HostFill      string
	HostBorder    string
	SwitchFill    string
	SwitchBorder  string
	RouterFill    string
	RouterBorder  string
	Link          string
	Font          string
	Highlight     string
	PortFill      string
	PortFont      string
	PortFocusFill string
	PortFocusFont string

	// Print switches the minimap to the video's print language: hairline
	// outlines, no fill, and a serif face. Empty FontName keeps the default.
	Print    bool
	FontName string
}

var topologyPalettes = map[string]topologyPalette{
	"clab": {
		Background: "#0b1220", HostFill: "#0284c7", HostBorder: "#7dd3fc",
		SwitchFill: "#075985", SwitchBorder: "#38bdf8",
		RouterFill: "#0f766e", RouterBorder: "#5eead4",
		Link: "#475569", Font: "#f8fafc", Highlight: "#f472b6",
		PortFill: "#075985", PortFont: "#bae6fd",
		PortFocusFill: "#9d174d", PortFocusFont: "#fbcfe8",
	},
	"light": {
		Background: "#f8fafc", HostFill: "#dbeafe", HostBorder: "#0386d2",
		SwitchFill: "#e0f2fe", SwitchBorder: "#0386d2",
		RouterFill: "#ccfbf1", RouterBorder: "#0f766e",
		Link: "#bae6fd", Font: "#0f172a", Highlight: "#e11d48",
		PortFill: "#e0f2fe", PortFont: "#0369a1",
		PortFocusFill: "#e11d48", PortFocusFont: "#ffffff",
	},
	"teal": {
		Background: "#111827", HostFill: "#0f766e", HostBorder: "#5eead4",
		SwitchFill: "#b45309", SwitchBorder: "#fcd34d",
		RouterFill: "#4338ca", RouterBorder: "#a5b4fc",
		Link: "#64748b", Font: "#f8fafc", Highlight: "#fb7185",
		PortFill: "#115e59", PortFont: "#99f6e4",
		PortFocusFill: "#9f1239", PortFocusFont: "#ffe4e6",
	},
	"native": {
		Background: "#171717", HostFill: "#12181D", HostBorder: "#4E9FE0",
		SwitchFill: "#12181D", SwitchBorder: "#4EC9B0",
		RouterFill: "#12181D", RouterBorder: "#E8B44A",
		Link: "#3A4149", Font: "#F2F4F7", Highlight: "#E8B44A",
		PortFill: "#12181D", PortFont: "#8B98A5",
		PortFocusFill: "#E8B44A", PortFocusFont: "#171717",
		Print: true, FontName: "Noto Serif CJK SC",
	},
	"classic": {
		Background: "#0f1117", HostFill: "#1d4ed8", HostBorder: "#334155",
		SwitchFill: "#7c3aed", SwitchBorder: "#334155",
		RouterFill: "#0f766e", RouterBorder: "#334155",
		Link: "#64748b", Font: "#f8fafc", Highlight: "#ff5f87",
		PortFill: "#1e293b", PortFont: "#cbd5e1",
		PortFocusFill: "#be123c", PortFocusFont: "#ffe4e6",
	},
}

func topologyPaletteFor(name string) topologyPalette {
	if p, ok := topologyPalettes[name]; ok {
		return p
	}
	return topologyPalettes["clab"]
}

// WithoutNodes returns a copy of the topology without the given nodes and
// any link touching them.
func WithoutNodes(topo *engine.Topology, hide []string) *engine.Topology {
	if topo == nil || len(hide) == 0 {
		return topo
	}
	hidden := make(map[string]bool, len(hide))
	for _, name := range hide {
		hidden[name] = true
	}
	out := &engine.Topology{Name: topo.Name}
	for _, node := range topo.Nodes {
		if !hidden[node.Name] {
			out.Nodes = append(out.Nodes, node)
		}
	}
	for _, link := range topo.Links {
		if !hidden[link.A] && !hidden[link.B] {
			out.Links = append(out.Links, link)
		}
	}
	return out
}

// BuildTopologyDOT renders the parsed topology with the default clab palette.
func BuildTopologyDOT(topo *engine.Topology) string {
	return BuildTopologyDOTStyled(topo, nil, "LR", "clab")
}

// BuildTopologyDOTWithOptions keeps the original signature for tests and
// callers that do not need a custom palette.
func BuildTopologyDOTWithOptions(topo *engine.Topology, focus []string, rankdir string) string {
	return BuildTopologyDOTStyled(topo, focus, rankdir, "clab")
}

// BuildTopologyDOTStyled renders a topology with a named palette and optional
// node/edge highlighting. rankdir is LR for the minimap, TB for the intro.
func BuildTopologyDOTStyled(topo *engine.Topology, focus []string, rankdir, style string) string {
	return BuildTopologyDOTStyledWithBackground(topo, focus, rankdir, style, "")
}

// BuildTopologyDOTStyledWithBackground overrides the graph background, e.g.
// "transparent" for the intro so it blends with the sampled terminal color.
func BuildTopologyDOTStyledWithBackground(topo *engine.Topology, focus []string, rankdir, style, background string) string {
	return BuildTopologyDOTWithPorts(topo, focus, rankdir, style, background, "none")
}

// BuildTopologyDOTWithPorts renders a topology with optional interface labels.
// ports is "none", "focus" (links where both endpoints are focused), or "all".
// Labels are drawn on switch/router endpoints so host eth1 badges do not
// duplicate the same information.
func BuildTopologyDOTWithPorts(topo *engine.Topology, focus []string, rankdir, style, background, ports string) string {
	return BuildTopologyDOTWithPortsAndLabels(topo, focus, nil, rankdir, style, background, ports)
}

// BuildTopologyDOTWithPortsAndLabels adds explicit node:interface labels.
func BuildTopologyDOTWithPortsAndLabels(topo *engine.Topology, focus, labels []string, rankdir, style, background, ports string) string {
	if rankdir == "" {
		rankdir = "LR"
	}
	p := topologyPaletteFor(style)
	if background != "" {
		p.Background = background
	}
	focused := map[string]bool{}
	for _, name := range focus {
		focused[name] = true
	}
	explicit := map[string]map[string]bool{}
	for _, label := range labels {
		node, iface, ok := strings.Cut(label, ":")
		if !ok || node == "" || iface == "" {
			continue
		}
		if explicit[node] == nil {
			explicit[node] = map[string]bool{}
		}
		explicit[node][iface] = true
	}
	groups := map[string]string{}
	for _, n := range topo.Nodes {
		groups[n.Name] = strings.ToLower(n.Group)
	}
	var b strings.Builder
	b.WriteString("graph \"topology\" {\n")
	fmt.Fprintf(&b, "  graph [rankdir=%s, bgcolor=%q, pad=\"0.35\", nodesep=\"0.40\", ranksep=\"0.55\", margin=0];\n", rankdir, p.Background)
	fontName := "Noto Sans CJK SC"
	nodeStyle := "rounded,filled"
	nodePen := 1.4
	edgePen := 1.8
	if p.Print {
		if p.FontName != "" {
			fontName = p.FontName
		}
		nodeStyle = "rounded"
		nodePen = 1.2
		edgePen = 1.2
	}
	fmt.Fprintf(&b, "  node [shape=box, style=%q, fontcolor=%q, fontname=%q, fontsize=20, color=%q, penwidth=%.1f, margin=\"0.18,0.10\", height=0.55];\n", nodeStyle, p.Font, fontName, p.HostBorder, nodePen)
	fmt.Fprintf(&b, "  edge [color=%q, penwidth=%.1f];\n", p.Link, edgePen)
	for _, n := range topo.Nodes {
		fill := p.HostFill
		shape := ""
		border := p.HostBorder
		switch groups[n.Name] {
		case "switch":
			fill, border = p.SwitchFill, p.SwitchBorder
			if !p.Print {
				shape = "shape=hexagon, height=0.75, "
			}
		case "router":
			fill, border = p.RouterFill, p.RouterBorder
			if p.Print {
				shape = "shape=circle, height=0.85, "
			} else {
				shape = "shape=diamond, height=0.85, "
			}
		}
		highlight := ""
		if focused[n.Name] {
			highlight = fmt.Sprintf(`color=%q, penwidth=3, `, p.Highlight)
		} else {
			highlight = fmt.Sprintf(`color=%q, `, border)
		}
		fmt.Fprintf(&b, "  %s [%s%sfillcolor=%q];\n", dotQuote(n.Name), highlight, shape, fill)
	}
	for _, l := range topo.Links {
		tailExplicit := explicit[l.A][l.PortA]
		headExplicit := explicit[l.B][l.PortB]
		explicitLink := tailExplicit || headExplicit
		highlighted := (focused[l.A] && focused[l.B]) || explicitLink
		withPorts := ports == "all" || (ports == "focus" && (focused[l.A] && focused[l.B])) || explicitLink
		if !withPorts {
			if highlighted {
				fmt.Fprintf(&b, "  %s -- %s [color=%q, penwidth=3];\n", dotQuote(l.A), dotQuote(l.B), p.Highlight)
			} else {
				fmt.Fprintf(&b, "  %s -- %s;\n", dotQuote(l.A), dotQuote(l.B))
			}
			continue
		}
		attrs := []string{}
		if highlighted {
			attrs = append(attrs, fmt.Sprintf("color=%q", p.Highlight), "penwidth=3")
		} else {
			attrs = append(attrs, fmt.Sprintf("color=%q", p.Link), "penwidth=1.8")
		}
		tailNet := isNetworkGroup(groups[l.A])
		headNet := isNetworkGroup(groups[l.B])
		labelBoth := !tailNet && !headNet
		labelled := false
		if explicitLink {
			if tailExplicit && l.PortA != "" {
				attrs = append(attrs, "taillabel="+portLabel(l.PortA, highlighted, p))
				labelled = true
			}
			if headExplicit && l.PortB != "" {
				attrs = append(attrs, "headlabel="+portLabel(l.PortB, highlighted, p))
				labelled = true
			}
		} else {
			if (tailNet || labelBoth) && l.PortA != "" {
				attrs = append(attrs, "taillabel="+portLabel(l.PortA, highlighted, p))
				labelled = true
			}
			if (headNet || labelBoth) && l.PortB != "" {
				attrs = append(attrs, "headlabel="+portLabel(l.PortB, highlighted, p))
				labelled = true
			}
		}
		if labelled {
			attrs = append(attrs, `labeldistance="1.3"`)
		}
		fmt.Fprintf(&b, "  %s -- %s [%s];\n", dotQuote(l.A), dotQuote(l.B), strings.Join(attrs, ", "))
	}
	b.WriteString("}\n")
	return b.String()
}

func isNetworkGroup(group string) bool {
	return group == "switch" || group == "router"
}

func portLabel(text string, focused bool, p topologyPalette) string {
	fill, font := p.PortFill, p.PortFont
	if focused {
		fill, font = p.PortFocusFill, p.PortFocusFont
	}
	return fmt.Sprintf(
		`<<TABLE BORDER="0" CELLBORDER="0" CELLPADDING="1" BGCOLOR=%q><TR><TD><FONT COLOR=%q POINT-SIZE="12">%s</FONT></TD></TR></TABLE>>`,
		fill, font, html.EscapeString(text))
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
	// A capture left open at the end of the plan still covers the corner;
	// keep the minimap hidden until the last scene ends.
	if !open.IsZero() && len(tl.Scenes) > 0 {
		out = append(out, MinimapInterval{
			Start: maxDuration(0, open.Sub(crop)),
			End:   maxDuration(0, tl.Scenes[len(tl.Scenes)-1].End.Sub(crop)),
		})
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

// SceneLabels returns explicit node:interface ports to label on the minimap.
func SceneLabels(scene Scene) []string {
	if scene.Topology == nil || len(scene.Topology.Labels) == 0 {
		return nil
	}
	return dedupeStrings(scene.Topology.Labels)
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
	Start  time.Duration
	End    time.Duration
	Focus  []string
	Labels []string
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
		out = append(out, SceneWindow{Start: start, End: end, Focus: SceneFocus(scene, topo), Labels: SceneLabels(scene)})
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

// TopologyBackground returns the palette background for intro composition.
func TopologyBackground(style string) string {
	return topologyPaletteFor(style).Background
}
