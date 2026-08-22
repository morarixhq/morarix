package graphauth

import (
	"os"
	"path/filepath"
)

// monorepoMarkers are files whose presence in a directory indicates it's
// a monorepo root (or workspace root) rather than a single service's own
// directory — the graph should be scoped to a service subdirectory, not
// wired across every workspace package (that's the same multi-service
// graph problem this codebase doesn't solve, independent of repo
// topology).
var monorepoMarkers = []string{
	"pnpm-workspace.yaml",
	"nx.json",
	"turbo.json",
	"lerna.json",
	"go.work",
}

// DetectMonorepoMarker reports whether servicePath itself contains a
// monorepo/workspace marker file, and which one. Used to warn the
// engineer they may be pointing `morarix init`/`morarix import compose`
// at a workspace root rather than a specific service's subdirectory.
func DetectMonorepoMarker(servicePath string) (marker string, found bool) {
	for _, m := range monorepoMarkers {
		if _, err := os.Stat(filepath.Join(servicePath, m)); err == nil {
			return m, true
		}
	}
	return "", false
}
