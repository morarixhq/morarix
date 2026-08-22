// Package graphauth produces morarix.graph.json without any inference —
// `morarix init` (template scaffold) and `morarix import compose`
// (deterministic conversion of an existing compose file).
package graphauth

import "github.com/morarixhq/morarix/internal/graph"

// Parser scans a service directory for a single, deterministic source of
// dependency information. The only implementation today is ComposeParser
// (internal/graphauth/parsers), invoked explicitly via
// `morarix import compose`.
type Parser interface {
	// Name identifies the parser for logging.
	Name() string

	// Detect scans servicePath and returns whatever dependencies it can
	// find. Returning zero dependencies and a nil error is a normal,
	// expected outcome — not every service has a compose file.
	Detect(servicePath string) ([]graph.Dependency, error)
}
