package graphauth

import (
	"fmt"

	"github.com/morarixhq/morarix/internal/graph"
	"github.com/morarixhq/morarix/internal/graphauth/parsers"
)

// DetectCompose deterministically scans servicePath for an existing
// docker-compose.yml/.yaml and returns whatever recognized dependencies it
// finds (nil, nil if none) — the shared detection step behind both
// `morarix import compose` and `morarix init`'s guided compose-file step.
func DetectCompose(servicePath string) ([]graph.Dependency, error) {
	p := &parsers.ComposeParser{}
	return p.Detect(servicePath)
}

// ImportCompose deterministically converts an existing docker-compose.yml /
// docker-compose.yaml into a graph.Graph. This is not inference — it's a
// direct read of a file the engineer already authored — so every
// resulting Dependency is stamped source: manual, exactly like hand-editing
// would produce. fidelity defaults to "real" since the compose file
// implies a real container was already in use; the engineer edits the
// file afterward to mark anything that should be "stub" or "staging"
// instead.
func ImportCompose(service graph.Service, morarixVersion string) (*graph.Graph, error) {
	deps, err := DetectCompose(service.RepoPath)
	if err != nil {
		return nil, fmt.Errorf("import compose: %w", err)
	}

	g := graph.New(service, morarixVersion)
	for _, d := range deps {
		d.Source = graph.SourceManual
		if d.Fidelity == "" {
			d.Fidelity = graph.FidelityReal
		}
		g.UpsertDependency(d)
	}
	return g, nil
}
