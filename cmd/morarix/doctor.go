package main

import (
	"context"
	"fmt"
	"net"
	"runtime"
	"time"

	"github.com/spf13/cobra"

	"github.com/morarixhq/morarix/internal/diskspace"
	"github.com/morarixhq/morarix/internal/provisioning"
)

func newDoctorCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "doctor [path]",
		Short: "Preflight diagnostics (Docker daemon, disk space, network, active run)",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runDoctor(pathArg(args))
		},
	}
}

// runDoctor implements `morarix doctor [path]` — preflight diagnostics.
func runDoctor(servicePath string) error {
	absPath, err := resolveAbs(servicePath)
	if err != nil {
		return err
	}

	fmt.Println("morarix doctor")
	fmt.Println("---------------")

	fmt.Printf("OS/Arch:        %s/%s\n", runtime.GOOS, runtime.GOARCH)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := provisioning.DaemonPing(ctx); err != nil {
		fmt.Printf("Docker daemon:  NOT REACHABLE — %v\n", err)
	} else {
		fmt.Println("Docker daemon:  reachable")
	}

	if free, err := diskspace.Free(absPath); err != nil {
		fmt.Printf("Disk space:     could not determine (%v)\n", err)
	} else {
		fmt.Printf("Disk space:     %.1f GB free\n", float64(free)/(1<<30))
	}

	netCtx, netCancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer netCancel()
	var d net.Dialer
	if conn, err := d.DialContext(netCtx, "tcp", "registry-1.docker.io:443"); err != nil {
		fmt.Printf("Network:        cannot reach registry-1.docker.io:443 — image pulls may fail (%v)\n", err)
	} else {
		conn.Close()
		fmt.Println("Network:        registry-1.docker.io reachable")
	}

	if m, err := provisioning.LoadRunMarker(absPath); err == nil {
		fmt.Printf("Active run:     run_id=%s, %d bound port(s)\n", m.RunID, len(m.Bindings))
		for _, b := range m.Bindings {
			if b.HostPort > 0 {
				fmt.Printf("  - %s: %s:%d\n", b.DependencyID, b.Host, b.HostPort)
			}
		}
	} else {
		fmt.Println("Active run:     none")
	}

	return nil
}
