package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/morarixhq/morarix/internal/graph"
	"github.com/morarixhq/morarix/internal/graphauth"
)

// newImportCmd implements `morarix import compose [path]` — currently
// `compose` is the only supported source, a deterministic, one-time
// conversion of an existing docker-compose.yml into morarix.graph.json.
func newImportCmd() *cobra.Command {
	importCmd := &cobra.Command{
		Use:   "import",
		Short: "Import an existing dependency description into morarix.graph.json",
	}
	importCmd.AddCommand(&cobra.Command{
		Use:   "compose [path]",
		Short: "Deterministically convert an existing docker-compose.yml",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runImportCompose(pathArg(args))
		},
	})
	return importCmd
}

func runImportCompose(servicePath string) error {
	absPath, err := resolveAbs(servicePath)
	if err != nil {
		return err
	}

	graphPath := graph.Path(absPath)
	if _, err := os.Stat(graphPath); err == nil {
		return fmt.Errorf("%s already exists — remove it first if you want to re-import", graphPath)
	}

	if marker, found := graphauth.DetectMonorepoMarker(absPath); found {
		fmt.Printf("morarix: %s found here — this looks like a workspace root, not a single service's directory.\n", marker)
		fmt.Println("morarix: run `morarix import compose` inside the specific service's subdirectory instead.")
	}

	service := graph.Service{
		Name:     filepath.Base(absPath),
		RepoPath: absPath,
	}

	g, err := graphauth.ImportCompose(service, version)
	if err != nil {
		return fmt.Errorf("import compose: %w", err)
	}
	if len(g.Dependencies) == 0 {
		return fmt.Errorf("import compose: no recognized dependencies found in a compose file under %s", absPath)
	}

	if err := g.Save(absPath); err != nil {
		return fmt.Errorf("writing %s: %w", graph.FileName, err)
	}

	fmt.Printf("morarix: imported %d dependencies from compose into %s\n", len(g.Dependencies), graph.FileName)
	for _, d := range g.Dependencies {
		fmt.Printf("  - %-20s %-14s fidelity=%s image=%s:%s\n", d.ID, d.Type, d.Fidelity, d.Image, d.Version)
	}
	fmt.Println("morarix: review fidelity for each entry — defaults to \"real\"; mark anything that should be \"stub\" or \"staging\"")
	return nil
}
