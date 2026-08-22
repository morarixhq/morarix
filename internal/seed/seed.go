// Package seed applies engineer-authored .sql files to a fidelity:real
// dependency once it reports healthy, before morarix.connections.json is
// written. It is deliberately narrow: no migration tracking, no diffing,
// no inference — a dependency's seed_files run in the declared order,
// every `morarix up`, against what is always a freshly created container.
package seed

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/morarixhq/morarix/internal/graph"
	"github.com/morarixhq/morarix/internal/provisioning"
)

// Seeder applies raw SQL content to one provisioned dependency. One
// implementation per SQL-capable DependencyType (Postgres, MySQL).
type Seeder interface {
	Type() graph.DependencyType
	Seed(ctx context.Context, binding provisioning.Binding, sql string) error
}

// Engine runs the appropriate Seeder against every binding in a
// provisioning.Plan that declares SeedFiles.
type Engine struct {
	Seeders map[graph.DependencyType]Seeder
}

func NewEngine() *Engine {
	return &Engine{Seeders: map[graph.DependencyType]Seeder{}}
}

// Register adds a Seeder for its declared DependencyType.
func (e *Engine) Register(s Seeder) {
	e.Seeders[s.Type()] = s
}

// Seed applies each binding's declared seed_files, in order, relative to
// servicePath. Only called after Validate has already confirmed every
// binding is healthy — callers must not write connections.json if this
// returns an error, matching the same "all healthy or nothing" rule
// Validate enforces.
func (e *Engine) Seed(ctx context.Context, servicePath string, plan *provisioning.Plan) error {
	for _, b := range plan.Bindings {
		if len(b.SeedFiles) == 0 {
			continue
		}

		seeder, ok := e.Seeders[b.Type]
		if !ok {
			return fmt.Errorf("seed: no seeder registered for type %q (dependency %q)", b.Type, b.DependencyID)
		}

		for _, relPath := range b.SeedFiles {
			fullPath := filepath.Join(servicePath, relPath)
			data, err := os.ReadFile(fullPath)
			if err != nil {
				return fmt.Errorf("seed: reading %s for dependency %q: %w", relPath, b.DependencyID, err)
			}
			if err := seeder.Seed(ctx, b, string(data)); err != nil {
				return fmt.Errorf("seed: applying %s to dependency %q: %w", relPath, b.DependencyID, err)
			}
		}
	}
	return nil
}
