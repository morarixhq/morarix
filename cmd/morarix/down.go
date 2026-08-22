package main

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/morarixhq/morarix/internal/provisioning"
)

func newDownCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "down [path]",
		Short: "Tear down the current run's containers and network",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runDown(pathArg(args))
		},
	}
}

// runDown implements `morarix down [path]` — tears down the current run's
// containers and network, read from the .morarix/run.json marker written
// by `morarix up`. Never touches any other run, never touches
// morarix.graph.json.
func runDown(servicePath string) error {
	absPath, err := resolveAbs(servicePath)
	if err != nil {
		return err
	}

	m, loadErr := provisioning.LoadRunMarker(absPath)

	if err := provisioning.Teardown(context.Background(), absPath); err != nil {
		return fmt.Errorf("down: %w", err)
	}
	if loadErr == nil {
		fmt.Printf("morarix: environment torn down (was: %s)\n", m.Mode)
	} else {
		fmt.Println("morarix: environment torn down")
	}
	return nil
}
