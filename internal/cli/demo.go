package cli

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/tianyuxue/clablings/internal/content"
	"github.com/tianyuxue/clablings/internal/demo"
	"github.com/tianyuxue/clablings/internal/engine"
)

func newDemoCmd() *cobra.Command {
	var root, demoFile, tuiBin string
	cmd := &cobra.Command{
		Use:          "demo <exercise-id>",
		Short:        "Run a linear exercise demonstration",
		Args:         cobra.ExactArgs(1),
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			resolved, err := resolveRoot(root)
			if err != nil {
				return err
			}
			lib, err := content.Load(resolved)
			if err != nil {
				return err
			}
			ex := lib.ByID[args[0]]
			if ex == nil || ex.ChapterRef == nil {
				return fmt.Errorf("exercise not found: %s", args[0])
			}
			ch := ex.ChapterRef
			topo, err := engine.PrepareTopology(ch)
			if err != nil {
				return err
			}
			if demoFile == "" {
				demoFile = filepath.Join(ex.Dir, "demo.yaml")
			}
			plan, err := demo.Load(demoFile)
			if err != nil {
				return fmt.Errorf("load demo %s: %w", demoFile, err)
			}
			bin := tuiBin
			if bin == "" {
				bin, err = exec.LookPath("clab-tui")
				if err != nil {
					return fmt.Errorf("clab-tui not found in PATH: %w", err)
				}
			}
			return (&demo.Runner{TUIPath: bin, Topo: topo, Plan: plan}).Run(context.Background())
		},
	}
	cmd.Flags().StringVar(&root, "root", "", "library root (default: search upward for clablings.yaml)")
	cmd.Flags().StringVar(&demoFile, "demo", "", "demo YAML path (default: exercise/demo.yaml)")
	cmd.Flags().StringVar(&tuiBin, "tui-bin", "", "clab-tui executable path (default: resolve from PATH)")
	return cmd
}
