package main

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/morarixhq/morarix/internal/graph"
	"github.com/morarixhq/morarix/internal/provisioning"
)

func newExplainCmd() *cobra.Command {
	var bundle bool
	cmd := &cobra.Command{
		Use:   "explain [path]",
		Short: "Show the declared graph — type, fidelity, source",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runExplain(pathArg(args), bundle)
		},
	}
	cmd.Flags().BoolVar(&bundle, "bundle", false, "Package graph + failing service logs + health output into one copy-paste-ready blob (no AI call made)")
	return cmd
}

// runExplain implements `morarix explain` — shows the declared graph
// (type, fidelity, source) per dependency. Reads morarix.graph.json only,
// no live state needed, so this one is fully real today.
func runExplain(servicePath string, bundle bool) error {
	absPath, err := resolveAbs(servicePath)
	if err != nil {
		return err
	}

	g, err := graph.Load(absPath)
	if err != nil {
		return fmt.Errorf("no %s found in %s — run `morarix up` first: %w", graph.FileName, absPath, err)
	}

	fmt.Printf("Service: %s (%s)\n", g.Service.Name, g.Service.RepoPath)
	fmt.Printf("Authored at: %s | morarix %s\n\n",
		g.Metadata.AuthoredAt.Format("2006-01-02 15:04:05"), g.Metadata.MorarixVersion)

	if len(g.Dependencies) == 0 {
		fmt.Println("No dependencies declared yet — run `morarix init` or `morarix import compose`.")
		return nil
	}

	for _, d := range g.Dependencies {
		fmt.Printf("- %s\n", d.ID)
		fmt.Printf("    type:     %s\n", d.Type)
		fmt.Printf("    fidelity: %s\n", d.Fidelity)
		fmt.Printf("    source:   %s\n", d.Source)
		if d.Image != "" {
			fmt.Printf("    image:      %s:%s\n", d.Image, d.Version)
		}
		if d.StagingEndpoint != "" {
			fmt.Printf("    endpoint:   %s\n", d.StagingEndpoint)
		}
		if len(d.RequiredEnvVars) > 0 {
			fmt.Printf("    env vars:   %v\n", d.RequiredEnvVars)
		}
		fmt.Println()
	}

	if bundle {
		fmt.Println("--- --bundle: copy-paste diagnostic (no AI call made by Morarix) ---")
		m, err := provisioning.LoadRunMarker(absPath)
		if err != nil {
			fmt.Println("morarix: no active run in this directory — nothing to bundle beyond the graph above")
			return nil
		}
		if m.ComposeFile == "" {
			fmt.Println("morarix: nothing was provisioned for this run (stub/staging only) — no container logs to bundle")
			return nil
		}
		logs, err := provisioning.ComposeLogs(context.Background(), m.ComposeFile, string(m.RunID), "")
		if err != nil {
			fmt.Printf("morarix: could not fetch container logs: %v\n", err)
			return nil
		}
		fmt.Println(logs)
	}

	return nil
}
