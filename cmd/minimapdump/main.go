// Command minimapdump renders the demo minimap for a topology file, for
// previewing palette changes without recording a video.
package main

import (
	"fmt"
	"os"

	"github.com/tianyuxue/clablings/internal/demo"
	"github.com/tianyuxue/clablings/internal/engine"
)

func main() {
	if len(os.Args) < 4 {
		fmt.Fprintln(os.Stderr, "usage: minimapdump <topology.yaml> <palette> <out.png>")
		os.Exit(2)
	}
	topo, err := engine.ParseTopology(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	dot := demo.BuildTopologyDOTStyled(topo, nil, "LR", os.Args[2])
	dotPath := os.Args[3] + ".dot"
	if err := os.WriteFile(dotPath, []byte(dot), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := demo.RenderTopologyPNG(dotPath, os.Args[3]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println(os.Args[3])
}
