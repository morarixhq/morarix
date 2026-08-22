// Package validation proves plumbing works, not business logic: TCP
// connect + SELECT 1 for SQL, PING for Redis, produce+consume for Kafka,
// a lightweight API call per LocalStack service, GET for REST stubs.
//
// Hard rule: connections.json is never written for a partially-healthy
// environment. Either everything is validated-ready, or the command exits
// non-zero with a specific, actionable diagnostic.
package validation

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/morarixhq/morarix/internal/graph"
	"github.com/morarixhq/morarix/internal/provisioning"
)

// Per-type default timeouts and poll intervals.
//
// IMPORTANT: these are NOT a single global timeout. A flat 60-second
// ceiling works for Postgres/Redis but genuinely fails for LocalStack
// Lambda, where cold-start/state-transition routinely exceeds 60 seconds —
// confirmed by direct real-world experience, not a hypothetical edge case.
// Every health check must be implemented as a POLL LOOP (check state every
// interval, exit early on success, fail only after the type-specific
// timeout) — never a single-shot check. Both values are overridable per
// dependency via health_timeout_seconds / health_poll_interval_seconds in
// morarix.graph.json.
var defaultTimeouts = map[graph.DependencyType]time.Duration{
	// 90s, not 30-45s: measured via `docker logs --timestamps` on Windows/
	// WSL2 Docker Desktop, the official postgres image's initdb-then-
	// restart cold start took ~60s end to end (slow virtiofs/overlay I/O
	// for the many small files initdb writes), not the ~10-15s typical on
	// native Linux. 45s undershot this and produced a false "unhealthy".
	graph.TypePostgres: 90 * time.Second,
	graph.TypeMySQL:    90 * time.Second,
	graph.TypeRedis:    15 * time.Second,
	graph.TypeKafka:    45 * time.Second,
	graph.TypeS3:       60 * time.Second,
	graph.TypeSQS:      60 * time.Second,
	graph.TypeSNS:      60 * time.Second,
	graph.TypeDynamoDB: 60 * time.Second,
	graph.TypeKinesis:  60 * time.Second,
	// 5 minutes: a cold Lambda's first activation can take that long
	// (observed directly in production use elsewhere); once warm it's
	// typically ~60s, but the ceiling must cover the worst case since
	// this is exactly the type that broke a flat 60s default.
	graph.TypeLambda:     300 * time.Second,
	graph.TypeSecretsMgr: 60 * time.Second,
	graph.TypeSSMParam:   60 * time.Second,
	graph.TypeRESTAPI:    30 * time.Second,
}

var defaultPollIntervals = map[graph.DependencyType]time.Duration{
	graph.TypePostgres:   1 * time.Second,
	graph.TypeMySQL:      1 * time.Second,
	graph.TypeRedis:      1 * time.Second,
	graph.TypeKafka:      2 * time.Second,
	graph.TypeS3:         2 * time.Second,
	graph.TypeSQS:        2 * time.Second,
	graph.TypeSNS:        2 * time.Second,
	graph.TypeDynamoDB:   2 * time.Second,
	graph.TypeKinesis:    2 * time.Second,
	graph.TypeLambda:     2 * time.Second,
	graph.TypeSecretsMgr: 2 * time.Second,
	graph.TypeSSMParam:   2 * time.Second,
	graph.TypeRESTAPI:    2 * time.Second,
}

// fallbackTimeout / fallbackPollInterval apply only to an unrecognized type —
// should not normally be hit given the fixed type list above.
const (
	fallbackTimeout      = 60 * time.Second
	fallbackPollInterval = 2 * time.Second
)

// stagingTimeout / stagingPollInterval are the fidelity:staging defaults —
// a reachability check against a shared endpoint the engineer doesn't
// control, reported distinctly from a real-dependency failure. These
// apply regardless of DependencyType.
const (
	stagingTimeout      = 30 * time.Second
	stagingPollInterval = 2 * time.Second
)

// TimeoutFor returns the effective timeout for a dependency: its own
// health_timeout_seconds override if set, otherwise the per-type default.
func TimeoutFor(depType graph.DependencyType, overrideSeconds int) time.Duration {
	if overrideSeconds > 0 {
		return time.Duration(overrideSeconds) * time.Second
	}
	if d, ok := defaultTimeouts[depType]; ok {
		return d
	}
	return fallbackTimeout
}

// PollIntervalFor returns the effective poll interval for a dependency: its
// own health_poll_interval_seconds override if set, otherwise the per-type
// default.
func PollIntervalFor(depType graph.DependencyType, overrideSeconds int) time.Duration {
	if overrideSeconds > 0 {
		return time.Duration(overrideSeconds) * time.Second
	}
	if d, ok := defaultPollIntervals[depType]; ok {
		return d
	}
	return fallbackPollInterval
}

// Checker validates one provisioned dependency and reports its health.
// One implementation per dependency type (Postgres/MySQL share one,
// Redis its own, Kafka its own, LocalStack services their own, REST its
// own).
//
// IMPLEMENTATION REQUIREMENT: Check must be a poll loop internally — call
// the underlying network check repeatedly at the given pollInterval,
// returning HealthHealthy as soon as it succeeds, and must respect ctx
// cancellation so the per-type timeout actually bounds it. A single-shot
// check is not sufficient — this is the exact bug a flat timeout caused
// for LocalStack Lambda (see defaultTimeouts doc comment).
type Checker interface {
	// Type returns the graph.DependencyType this checker handles.
	Type() graph.DependencyType

	// Check polls the binding until healthy or ctx is done. pollInterval
	// is resolved by the Engine (type default or the dependency's own
	// override) and passed in so every Checker implements the same
	// poll-loop shape consistently.
	Check(ctx context.Context, binding provisioning.Binding, pollInterval time.Duration) (graph.Health, error)
}

// Engine runs the appropriate Checker against every binding in a
// provisioning.Plan and produces a graph.ConnectionsFile.
type Engine struct {
	Checkers map[graph.DependencyType]Checker
}

func NewEngine() *Engine {
	return &Engine{Checkers: map[graph.DependencyType]Checker{}}
}

// Register adds a Checker for its declared DependencyType.
func (e *Engine) Register(c Checker) {
	e.Checkers[c.Type()] = c
}

// Result is a single dependency's validation outcome, including a
// human-readable diagnostic on failure — the specific failing service,
// how long it polled, and why, not just "unhealthy".
type Result struct {
	DependencyID string
	Health       graph.Health
	Diagnostic   string // populated on failure: what went wrong, e.g. tail of container logs, plus how long it polled
}

// Validate runs the appropriate checker against every binding, each with
// its own per-type (or per-dependency-override) timeout and poll interval
// resolved via TimeoutFor/PollIntervalFor — NOT a single shared timeout
// across all dependencies. This is the fix for the flat-60-second-timeout
// bug: LocalStack Lambda gets 300s by default, Redis gets 15s, etc., and
// each binding can override both via morarix.graph.json.
//
// fidelity:stub bindings never reach here — Provisioning skips them
// entirely since nothing is provisioned for them. fidelity:staging
// bindings get a reachability check (TCP connect/GET) against the
// staging default timeout/poll interval, distinct from the per-type
// real-dependency check, and its failure is reported distinctly since
// the engineer doesn't control that endpoint's uptime.
//
// Returns an error if any binding fails or times out — callers must not
// write connections.json in that case.
//
// TODO: wire real per-type Checker implementations (Postgres, Redis,
// Kafka, LocalStack, REST) for fidelity:real, and a real reachability
// checker for fidelity:staging. Until then, a dependency with no
// registered Checker reports HealthStarting with a not-yet-implemented
// diagnostic rather than a false HealthHealthy.
func (e *Engine) Validate(ctx context.Context, plan *provisioning.Plan) ([]Result, error) {
	var results []Result
	var failed bool

	for _, b := range plan.Bindings {
		var result Result
		var err error

		if b.Fidelity == graph.FidelityStaging {
			result, err = e.validateStaging(ctx, b)
		} else {
			result, err = e.validateReal(ctx, b)
		}

		if err != nil || result.Health != graph.HealthHealthy {
			failed = true
		}
		results = append(results, result)
	}

	if failed {
		return results, fmt.Errorf("validation: one or more dependencies failed to become healthy")
	}
	return results, nil
}

// validateReal checks a fidelity:real binding via its registered per-type
// Checker (poll-loop pattern with per-type timeout).
func (e *Engine) validateReal(ctx context.Context, b provisioning.Binding) (Result, error) {
	timeout := TimeoutFor(b.Type, b.HealthTimeoutSeconds)
	pollInterval := PollIntervalFor(b.Type, b.HealthPollIntervalSeconds)

	checker, ok := e.Checkers[b.Type]
	if !ok {
		return Result{
			DependencyID: b.DependencyID,
			Health:       graph.HealthStarting,
			Diagnostic: fmt.Sprintf(
				"validation: no Checker registered for type %q — see internal/validation/validation.go TODO (would poll for up to %s at %s intervals)",
				b.Type, timeout, pollInterval,
			),
		}, fmt.Errorf("no checker registered for type %q", b.Type)
	}

	bindingCtx, cancel := context.WithTimeout(ctx, timeout)
	health, err := checker.Check(bindingCtx, b, pollInterval)
	cancel()

	result := Result{DependencyID: b.DependencyID, Health: health}
	if err != nil || health != graph.HealthHealthy {
		result.Diagnostic = fmt.Sprintf("%s: unhealthy after polling up to %s: %v", b.DependencyID, timeout, err)
	}
	return result, err
}

// validateStaging checks a fidelity:staging binding via a lightweight
// reachability check against the staging defaults (30s/2s), reported
// distinctly from a fidelity:real failure. b.Endpoint is either a full
// http(s) URL (checked with a GET) or a bare "host:port" (checked with a
// TCP dial).
func (e *Engine) validateStaging(ctx context.Context, b provisioning.Binding) (Result, error) {
	timeout := stagingTimeout
	if b.HealthTimeoutSeconds > 0 {
		timeout = time.Duration(b.HealthTimeoutSeconds) * time.Second
	}
	pollInterval := stagingPollInterval
	if b.HealthPollIntervalSeconds > 0 {
		pollInterval = time.Duration(b.HealthPollIntervalSeconds) * time.Second
	}

	if b.Endpoint == "" {
		return Result{
			DependencyID: b.DependencyID,
			Health:       graph.HealthFailed,
			Diagnostic:   fmt.Sprintf("%s: fidelity:staging requires staging_endpoint in morarix.graph.json", b.DependencyID),
		}, fmt.Errorf("missing staging_endpoint")
	}

	bindingCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	health, err := stagingReachabilityPoll(bindingCtx, b.Endpoint, pollInterval)
	result := Result{DependencyID: b.DependencyID, Health: health}
	if err != nil {
		result.Diagnostic = fmt.Sprintf("%s: staging endpoint %q unreachable after polling up to %s: %v", b.DependencyID, b.Endpoint, timeout, err)
	}
	return result, err
}

// stagingReachabilityPoll retries the reachability probe every
// pollInterval until it succeeds or ctx is done.
func stagingReachabilityPoll(ctx context.Context, endpoint string, pollInterval time.Duration) (graph.Health, error) {
	probe := tcpProbe(endpoint)
	if strings.HasPrefix(endpoint, "http://") || strings.HasPrefix(endpoint, "https://") {
		probe = httpProbe(endpoint)
	}

	var lastErr error
	if err := probe(ctx); err == nil {
		return graph.HealthHealthy, nil
	} else {
		lastErr = err
	}

	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return graph.HealthFailed, fmt.Errorf("%w (last error: %v)", ctx.Err(), lastErr)
		case <-ticker.C:
			if err := probe(ctx); err == nil {
				return graph.HealthHealthy, nil
			} else {
				lastErr = err
			}
		}
	}
}

func tcpProbe(hostPort string) func(context.Context) error {
	return func(ctx context.Context) error {
		var d net.Dialer
		conn, err := d.DialContext(ctx, "tcp", hostPort)
		if err != nil {
			return err
		}
		return conn.Close()
	}
}

func httpProbe(url string) func(context.Context) error {
	return func(ctx context.Context) error {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return err
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 500 {
			return fmt.Errorf("GET %s returned %d", url, resp.StatusCode)
		}
		return nil
	}
}

// ToConnectionsFile builds the ephemeral handoff artifact from a
// successful (all-healthy) validation pass. Callers MUST check
// AllHealthy-equivalent success themselves before calling this — see the
// package-level "hard rule" doc comment above.
func ToConnectionsFile(runID provisioning.RunID, plan *provisioning.Plan, results []Result) *graph.ConnectionsFile {
	healthByID := make(map[string]graph.Health, len(results))
	for _, r := range results {
		healthByID[r.DependencyID] = r.Health
	}

	cf := &graph.ConnectionsFile{
		RunID:       string(runID),
		GeneratedAt: time.Now().UTC(),
	}
	for _, b := range plan.Bindings {
		cf.Services = append(cf.Services, graph.ServiceConnection{
			ID:               b.DependencyID,
			Host:             b.Host,
			Port:             b.HostPort,
			ConnectionString: connectionString(b),
			Credentials:      b.Credentials,
			Health:           healthByID[b.DependencyID],
		})
	}
	return cf
}

// connectionString builds a ready-to-use connection string for the
// dependency types that have an obvious canonical one. Types without one
// (Kafka brokers, LocalStack, REST) are left for the engineer to compose
// from Host/Port/Credentials directly.
func connectionString(b provisioning.Binding) string {
	switch b.Type {
	case graph.TypePostgres:
		return fmt.Sprintf("postgres://%s:%s@%s:%d/%s?sslmode=disable",
			b.Credentials["user"], b.Credentials["password"], b.Host, b.HostPort, b.Credentials["database"])
	case graph.TypeMySQL:
		return fmt.Sprintf("%s:%s@tcp(%s:%d)/%s",
			b.Credentials["user"], b.Credentials["password"], b.Host, b.HostPort, b.Credentials["database"])
	case graph.TypeRedis:
		if pw := b.Credentials["password"]; pw != "" {
			return fmt.Sprintf("redis://:%s@%s:%d", pw, b.Host, b.HostPort)
		}
		return fmt.Sprintf("redis://%s:%d", b.Host, b.HostPort)
	default:
		return ""
	}
}
