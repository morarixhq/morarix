package main

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/morarixhq/morarix/internal/provisioning"
)

func newLogsCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "logs [service] [path]",
		Short: "Tail a specific dependency's container logs (all services if omitted)",
		Args:  cobra.MaximumNArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			service, servicePath := "", "."
			if len(args) > 0 {
				service = args[0]
			}
			if len(args) > 1 {
				servicePath = args[1]
			}
			return runLogs(service, servicePath)
		},
	}
}

// runLogs implements `morarix logs [service] [path]` — tails a specific
// dependency's container logs (or all of them if service is omitted),
// namespaced to the current run.
func runLogs(service, servicePath string) error {
	absPath, err := resolveAbs(servicePath)
	if err != nil {
		return err
	}

	m, err := provisioning.LoadRunMarker(absPath)
	if err != nil {
		return fmt.Errorf("no active run in %s — run `morarix up` first: %w", absPath, err)
	}
	if m.ComposeFile == "" {
		fmt.Println("morarix: nothing was provisioned for this run (stub/staging only) — no container logs to show")
		return nil
	}

	logs, err := provisioning.ComposeLogs(context.Background(), m.ComposeFile, string(m.RunID), service)
	if err != nil {
		return fmt.Errorf("logs: %w", err)
	}
	fmt.Print(logs)
	return nil
}
