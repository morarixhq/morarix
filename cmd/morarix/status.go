package main

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/morarixhq/morarix/internal/provisioning"
)

func newStatusCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "status [path]",
		Short: "Show running services, health, ports, and fidelity mix for the current run",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runStatus(pathArg(args))
		},
	}
}

// runStatus implements `morarix status [path]` — shows the current run's
// services, fidelity mix, and container state (via `docker compose ps`).
func runStatus(servicePath string) error {
	absPath, err := resolveAbs(servicePath)
	if err != nil {
		return err
	}

	m, err := provisioning.LoadRunMarker(absPath)
	if err != nil {
		fmt.Println("morarix: no active run in this directory — run `morarix up` first")
		return nil
	}

	fmt.Printf("run_id:  %s\n", m.RunID)
	fmt.Printf("mode:    %s\n", m.Mode)
	fmt.Printf("created: %s\n\n", m.CreatedAt.Format("2006-01-02 15:04:05"))

	for _, b := range m.Bindings {
		fmt.Printf("- %-20s type=%-14s fidelity=%-8s host=%s:%d\n", b.DependencyID, b.Type, b.Fidelity, b.Host, b.HostPort)
	}

	if m.ComposeFile != "" {
		fmt.Println()
		ps, err := provisioning.ComposePS(context.Background(), m.ComposeFile, string(m.RunID))
		if err != nil {
			fmt.Printf("morarix: could not query container status: %v\n", err)
		} else {
			fmt.Print(ps)
		}
	}
	return nil
}
