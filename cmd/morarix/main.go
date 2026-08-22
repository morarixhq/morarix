// Command morarix is the CLI entrypoint. This layer owns no business
// logic — only command parsing, output formatting, and calling into the
// graphauth/provisioning/validation packages.
package main

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

// version is overridden at build time via -ldflags "-X main.version=...";
// release builds inject the real tag, so this must stay a var, not a const.
var version = "0.0.1-dev"

func main() {
	if err := newRootCmd().Execute(); err != nil {
		os.Exit(1)
	}
}

func newRootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:           "morarix",
		Short:         "Provision a working local environment from a hand-authored dependency graph.",
		SilenceUsage:  false,
		SilenceErrors: false,
	}
	root.AddCommand(
		newInitCmd(),
		newImportCmd(),
		newUpCmd(),
		newDownCmd(),
		newStatusCmd(),
		newExplainCmd(),
		newLogsCmd(),
		newDoctorCmd(),
		newVersionCmd(),
	)
	return root
}

func newVersionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print the CLI version",
		RunE: func(cmd *cobra.Command, args []string) error {
			fmt.Println("morarix", version)
			return nil
		},
	}
}

// pathArg extracts the optional single positional service-path argument,
// defaulting to the current directory.
func pathArg(args []string) string {
	if len(args) > 0 {
		return args[0]
	}
	return "."
}
