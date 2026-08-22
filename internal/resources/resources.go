// Package resources creates the AWS resource an engineer declared under a
// LocalStack-backed dependency's `resource` block (a bucket, queue, topic,
// table, stream, parameter, secret) — or registers a zip-based Lambda
// function — once that dependency's container reports healthy, before
// morarix.connections.json is written. It is deliberately narrow: one
// create call per declared resource, no idempotency/diffing, since every
// fidelity:real container is freshly created per `morarix up`.
package resources

import (
	"context"
	"fmt"

	"github.com/morarixhq/morarix/internal/graph"
	"github.com/morarixhq/morarix/internal/provisioning"
)

// Resourcer creates one provisioned dependency's declared AWS resource.
// One implementation per resource-creating DependencyType.
type Resourcer interface {
	Type() graph.DependencyType
	Create(ctx context.Context, binding provisioning.Binding, servicePath string) error
}

// Engine runs the appropriate Resourcer against every binding in a
// provisioning.Plan that declares a Resource.
type Engine struct {
	Resourcers map[graph.DependencyType]Resourcer
}

func NewEngine() *Engine {
	return &Engine{Resourcers: map[graph.DependencyType]Resourcer{}}
}

// Register adds a Resourcer for its declared DependencyType.
func (e *Engine) Register(r Resourcer) {
	e.Resourcers[r.Type()] = r
}

// Create runs each binding's declared resource creation, relative to
// servicePath for anything that reads a local file (Lambda's zip_file).
// Only called after Validate has already confirmed every binding is
// healthy — callers must not write connections.json if this returns an
// error, matching the same "all healthy or nothing" rule Validate and
// internal/seed enforce.
func (e *Engine) Create(ctx context.Context, servicePath string, plan *provisioning.Plan) error {
	for _, b := range plan.Bindings {
		if b.Resource == nil {
			continue
		}

		r, ok := e.Resourcers[b.Type]
		if !ok {
			return fmt.Errorf("resources: no resourcer registered for type %q (dependency %q)", b.Type, b.DependencyID)
		}
		if err := r.Create(ctx, b, servicePath); err != nil {
			return fmt.Errorf("resources: creating resource for dependency %q: %w", b.DependencyID, err)
		}
	}
	return nil
}
