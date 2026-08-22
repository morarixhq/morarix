// Package provisioning reads a graph.Graph and stands up the actual Docker
// environment for it — compose generation, isolated per-run networking,
// credential generation, and dynamic port binding.
//
// No image builds, ever. Every container here is a public registry pull —
// the target service itself is never containerized by Morarix.
package provisioning

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/morarixhq/morarix/internal/graph"
)

// RunID uniquely namespaces one `morarix up` invocation's containers and
// network, so two runs (e.g. two branches/worktrees) never collide.
type RunID string

// NewRunID generates a fresh, random run identifier, used for isolated
// (the default) runs — a new one every single `morarix up`.
func NewRunID() RunID {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return RunID(fmt.Sprintf("morarix-%s-%d", hex.EncodeToString(b), time.Now().Unix()))
}

// stableRunID derives a deterministic run identifier for shared (reuse)
// mode from the service directory, so repeated `morarix up` calls target
// the same compose project/network instead of a fresh one every time.
func stableRunID(servicePath string) RunID {
	sum := sha256.Sum256([]byte(servicePath))
	return RunID(fmt.Sprintf("morarix-shared-%s", hex.EncodeToString(sum[:6])))
}

// provisionAction is the outcome of deciding what Provision should do
// given any existing run marker, whether its containers are still up, and
// what mode was requested for this invocation.
type provisionAction int

const (
	actionFreshProvision      provisionAction = iota // no compatible existing run — provision from scratch
	actionReuseAsIs                                  // shared, unchanged graph, still healthy: skip provisioning + seeding entirely
	actionRecreateShared                              // shared, but the graph changed since creation: tear down and reprovision
	actionRefuseAlreadyRunning                        // isolated requested, an isolated run is already active
	actionRefuseModeConflict                          // requested mode differs from the active run's mode
)

// decideAction is the pure decision core of Provision's isolated/shared
// handling, factored out so it's testable without a Docker daemon.
// existing is nil when no run marker was found; running reports whether
// existing's containers were confirmed still up via `docker compose ps`.
func decideAction(existing *RunMarker, running bool, requestReuse bool, fingerprint string) provisionAction {
	if existing == nil || !running {
		return actionFreshProvision
	}
	requestedMode := ModeIsolated
	if requestReuse {
		requestedMode = ModeShared
	}
	if existing.Mode != requestedMode {
		return actionRefuseModeConflict
	}
	if requestedMode == ModeIsolated {
		return actionRefuseAlreadyRunning
	}
	if existing.GraphFingerprint == fingerprint {
		return actionReuseAsIs
	}
	return actionRecreateShared
}

// ErrEnvironmentConflict is returned by Provision when a previous run's
// containers are still up and incompatible with what was requested.
// Provision never silently tears down or orphans a running environment
// the caller didn't explicitly ask to replace — the engineer must run
// `morarix down` first.
type ErrEnvironmentConflict struct {
	RunID  RunID
	Reason string
}

func (e *ErrEnvironmentConflict) Error() string {
	return fmt.Sprintf("an environment is already running (run_id=%s): %s — run `morarix down` first", e.RunID, e.Reason)
}

// Plan is the output of translating a graph.Graph into something
// executable — the generated compose file path, the network name, and the
// per-dependency runtime config that the Validation Engine will need to
// health-check and that graph.ConnectionsFile will ultimately be built
// from.
type Plan struct {
	RunID       RunID
	NetworkName string
	ComposeFile string // path to the generated, ephemeral docker-compose.morarix.yml ("" if nothing real was provisioned)
	Bindings    []Binding
	Mode        RunMode
	// Reused is true when this Plan reflects an already-running shared
	// environment that was reused as-is — nothing was (re)provisioned and
	// callers must skip seeding.
	Reused bool
}

// Binding is one dependency's concrete runtime configuration — the actual
// host/port and generated credentials, ready to be handed to the
// Validation Engine. Type, Fidelity, and the health overrides are carried
// through from the graph so Validation can resolve the correct check and
// per-type timeout/poll interval without re-reading morarix.graph.json
// itself.
type Binding struct {
	DependencyID string
	Type         graph.DependencyType
	Fidelity     graph.Fidelity
	Image        string
	Host         string
	HostPort     int
	Credentials  map[string]string
	// Endpoint is only set for fidelity:staging — the dependency's
	// configured staging_endpoint, either "host:port" or a full http(s)
	// URL, as-authored in morarix.graph.json.
	Endpoint                  string
	HealthTimeoutSeconds      int // 0 = use the per-type (or per-fidelity, for staging) default, see internal/validation
	HealthPollIntervalSeconds int // 0 = use the per-type (or per-fidelity, for staging) default, see internal/validation
	// SeedFiles carries through graph.Dependency.SeedFiles for fidelity:real
	// bindings — see internal/seed. Empty for staging/stub and for real
	// dependencies with no seed_files declared.
	SeedFiles []string
	// Resource carries through graph.Dependency.Resource for fidelity:real
	// LocalStack-backed bindings — see internal/resources. Nil for
	// dependencies with no resource declared.
	Resource *graph.Resource
}

// Engine stands up a Docker environment from a graph.Graph.
type Engine struct{}

func NewEngine() *Engine {
	return &Engine{}
}

// Provision generates a Plan for the given graph and, for fidelity:real
// dependencies, actually runs `docker compose up -d` against a generated
// compose file. fidelity:staging dependencies get a Binding pointing at
// their configured endpoint with no provisioning action; fidelity:stub
// dependencies are skipped entirely — nothing is provisioned or bound for
// them.
//
// requestReuse is service.reuse from morarix.graph.json with any
// per-invocation `--fresh` override already applied by the caller. When
// true and a previous shared run with an identical graph is still up,
// Provision reuses it as-is (Plan.Reused = true) instead of reprovisioning.
//
// servicePath is where the ephemeral .morarix/ directory (compose file,
// run marker) is written.
func (e *Engine) Provision(ctx context.Context, g *graph.Graph, servicePath string, requestReuse bool) (*Plan, error) {
	fingerprint := graphFingerprint(g)

	existing, _ := LoadRunMarker(servicePath) // nil if none on disk
	running := false
	if existing != nil {
		if existing.Mode == "" {
			existing.Mode = ModeIsolated // marker predates the Mode field
		}
		if existing.ComposeFile == "" {
			running = true // nothing was ever provisioned for this marker; vacuously "up"
		} else {
			expected := 0
			for _, b := range existing.Bindings {
				if b.Fidelity == graph.FidelityReal {
					expected++
				}
			}
			count, err := composeRunningCount(ctx, existing.ComposeFile, string(existing.RunID))
			if err != nil {
				return nil, fmt.Errorf("provisioning: checking existing run status: %w", err)
			}
			running = expected > 0 && count >= expected
		}
	}

	switch decideAction(existing, running, requestReuse, fingerprint) {
	case actionRefuseAlreadyRunning:
		return nil, &ErrEnvironmentConflict{RunID: existing.RunID, Reason: "an isolated run is already active"}
	case actionRefuseModeConflict:
		return nil, &ErrEnvironmentConflict{RunID: existing.RunID, Reason: fmt.Sprintf("the active run's mode (%s) differs from what was requested", existing.Mode)}
	case actionReuseAsIs:
		return &Plan{
			RunID:       existing.RunID,
			NetworkName: existing.NetworkName,
			ComposeFile: existing.ComposeFile,
			Bindings:    existing.Bindings,
			Mode:        ModeShared,
			Reused:      true,
		}, nil
	case actionRecreateShared:
		if err := composeDown(ctx, existing.ComposeFile, string(existing.RunID)); err != nil {
			return nil, fmt.Errorf("provisioning: tearing down stale shared environment: %w", err)
		}
		if err := DeleteRunMarker(servicePath); err != nil {
			return nil, fmt.Errorf("provisioning: %w", err)
		}
	}

	runID := NewRunID()
	mode := ModeIsolated
	if requestReuse {
		runID = stableRunID(servicePath)
		mode = ModeShared
	}
	plan := &Plan{
		RunID:       runID,
		NetworkName: string(runID),
		Mode:        mode,
	}

	var realDeps []graph.Dependency
	for _, d := range g.Dependencies {
		switch d.Fidelity {
		case graph.FidelityStub:
			continue // nothing provisioned, nothing to bind
		case graph.FidelityStaging:
			plan.Bindings = append(plan.Bindings, Binding{
				DependencyID:              d.ID,
				Type:                      d.Type,
				Fidelity:                  graph.FidelityStaging,
				Endpoint:                  d.StagingEndpoint,
				HealthTimeoutSeconds:      d.HealthTimeoutSeconds,
				HealthPollIntervalSeconds: d.HealthPollIntervalSeconds,
			})
		case graph.FidelityReal, "":
			realDeps = append(realDeps, d)
		default:
			return nil, fmt.Errorf("provisioning: unknown fidelity %q for dependency %q", d.Fidelity, d.ID)
		}
	}

	if len(realDeps) == 0 {
		return plan, nil
	}

	if err := DaemonPing(ctx); err != nil {
		return nil, fmt.Errorf("provisioning: %w — run `morarix doctor` to check Docker status", err)
	}

	cf, realBindings, err := buildCompose(realDeps, plan.NetworkName, servicePath)
	if err != nil {
		return nil, fmt.Errorf("provisioning: %w", err)
	}
	data, err := marshalCompose(cf)
	if err != nil {
		return nil, fmt.Errorf("provisioning: marshaling compose file: %w", err)
	}

	morarixDir := filepath.Join(servicePath, runMarkerDir)
	if err := os.MkdirAll(morarixDir, 0o755); err != nil {
		return nil, fmt.Errorf("provisioning: creating %s: %w", morarixDir, err)
	}
	composeFile := filepath.Join(morarixDir, "docker-compose.morarix.yml")
	if err := os.WriteFile(composeFile, data, 0o644); err != nil {
		return nil, fmt.Errorf("provisioning: writing %s: %w", composeFile, err)
	}
	plan.ComposeFile = composeFile

	if err := composeUp(ctx, composeFile, string(runID)); err != nil {
		return nil, fmt.Errorf("provisioning: %w", err)
	}

	plan.Bindings = append(plan.Bindings, realBindings...)

	if err := SaveRunMarker(servicePath, RunMarker{
		RunID:            runID,
		ComposeFile:      composeFile,
		NetworkName:      plan.NetworkName,
		Bindings:         plan.Bindings,
		CreatedAt:        time.Now().UTC(),
		Mode:             mode,
		GraphFingerprint: fingerprint,
	}); err != nil {
		return nil, fmt.Errorf("provisioning: %w", err)
	}

	return plan, nil
}

// Teardown tears down the currently provisioned run (read from the run
// marker in servicePath) and removes the marker. Never touches
// morarix.graph.json.
func Teardown(ctx context.Context, servicePath string) error {
	m, err := LoadRunMarker(servicePath)
	if err != nil {
		return fmt.Errorf("no active run found in %s: %w", servicePath, err)
	}
	if m.ComposeFile != "" {
		if err := composeDown(ctx, m.ComposeFile, string(m.RunID)); err != nil {
			return err
		}
	}
	return DeleteRunMarker(servicePath)
}

// GenerateCredentials produces fresh, random credentials appropriate for
// depType. Never reused across runs.
func GenerateCredentials(depType graph.DependencyType) map[string]string {
	pw := make([]byte, 16)
	_, _ = rand.Read(pw)
	password := hex.EncodeToString(pw)

	switch depType {
	case graph.TypePostgres:
		return map[string]string{"user": "morarix", "password": password, "database": "morarix"}
	case graph.TypeMySQL:
		return map[string]string{"user": "morarix", "password": password, "database": "morarix"}
	case graph.TypeRedis:
		return map[string]string{"password": password}
	default:
		return map[string]string{}
	}
}
