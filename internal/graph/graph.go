// Package graph defines the morarix.graph.json schema and the read/write
// operations for it.
package graph

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

const (
	// SchemaVersion is the current morarix.graph.json schema version.
	// Bump with care — this file is meant to be diffable and human-edited,
	// so avoid breaking changes without a migration path.
	SchemaVersion = "1.0"

	// FileName is the canonical name of the graph file. It is
	// git-committable by design — never write secrets or live values into
	// it.
	FileName = "morarix.graph.json"
)

// Source identifies how a dependency entry was authored. Every entry is
// hand-authored today, either directly or via `morarix import compose`
// (which stamps its output exactly like hand-editing would).
type Source string

const (
	SourceManual Source = "manual"
)

// DependencyType is an open string rather than a closed enum so new types
// can be added without a schema break.
type DependencyType string

const (
	TypePostgres   DependencyType = "postgres"
	TypeMySQL      DependencyType = "mysql"
	TypeRedis      DependencyType = "redis"
	TypeKafka      DependencyType = "kafka"
	TypeS3         DependencyType = "s3"
	TypeSQS        DependencyType = "sqs"
	TypeSNS        DependencyType = "sns"
	TypeDynamoDB   DependencyType = "dynamodb"
	TypeKinesis    DependencyType = "kinesis"
	TypeLambda     DependencyType = "lambda"
	TypeSecretsMgr DependencyType = "secrets-manager"
	TypeSSMParam   DependencyType = "ssm-parameter-store"
	TypeRESTAPI    DependencyType = "rest-api"
)

// Fidelity governs what Provisioning/Validation actually do for a
// dependency.
type Fidelity string

const (
	FidelityReal    Fidelity = "real"    // a genuine container is provisioned and health-checked
	FidelityStub    Fidelity = "stub"    // nothing provisioned; the engineer's own mocks handle it
	FidelityStaging Fidelity = "staging" // points at a shared, already-running endpoint
)

// Dependency is a single declared dependency of the target service.
type Dependency struct {
	ID              string         `json:"id"`
	Type            DependencyType `json:"type"`
	Fidelity        Fidelity       `json:"fidelity"`
	Source          Source         `json:"source"`
	RequiredEnvVars []string       `json:"required_env_vars,omitempty"`
	Optional        bool           `json:"optional"`
	Image           string         `json:"image,omitempty"`
	Version         string         `json:"version,omitempty"`
	// StagingEndpoint is required when Fidelity is "staging" — either
	// "host:port" for a raw TCP reachability check, or a full http(s) URL
	// to GET. Ignored for "real" and "stub".
	StagingEndpoint string `json:"staging_endpoint,omitempty"`
	// HealthTimeoutSeconds / HealthPollIntervalSeconds override the
	// per-type defaults in internal/validation. Zero means "use the
	// default for this Type" — there is deliberately no single global
	// default; a flat timeout that works for Postgres/Redis is too short
	// for LocalStack Lambda, where cold start can exceed 60s.
	HealthTimeoutSeconds      int `json:"health_timeout_seconds,omitempty"`
	HealthPollIntervalSeconds int `json:"health_poll_interval_seconds,omitempty"`
	// SeedFiles is an ordered list of .sql file paths (relative to the
	// service directory) applied once this dependency reports healthy,
	// before morarix.connections.json is written. Only valid for
	// fidelity:real dependencies of a SQL-capable Type (postgres, mysql) —
	// see internal/seed. Since every fidelity:real container is freshly
	// created per `morarix up`, seeding always starts from an empty
	// database; there is no idempotency/migration-tracking concern here.
	SeedFiles []string `json:"seed_files,omitempty"`
	// MappingsDir is a directory of WireMock mapping JSON files (relative
	// to the service directory), mounted read-only into the container so
	// mappings are live from container start. Only valid for fidelity:real
	// dependencies of type rest-api — see internal/provisioning.
	MappingsDir string `json:"mappings_dir,omitempty"`
	// Resource declares the AWS resource to create — or, for Lambda, the
	// function to register — once this dependency's container reports
	// healthy, before morarix.connections.json is written. Only valid for
	// fidelity:real dependencies of a LocalStack-backed Type; which
	// sub-fields apply depends on Type (see internal/resources). Nil means
	// Morarix only ensures the service is enabled in the shared LocalStack
	// container — the engineer creates the resource themselves, matching
	// the pre-existing Lambda-registration contract.
	Resource *Resource `json:"resource,omitempty"`
}

// Resource holds the type-specific fields for auto-creating an AWS
// resource inside the shared LocalStack container (internal/resources).
// Only the fields relevant to the owning Dependency's Type are set; which
// ones are required together is enforced by schema validation, not by
// this type itself.
type Resource struct {
	BucketName        string            `json:"bucket_name,omitempty"`         // s3
	QueueName         string            `json:"queue_name,omitempty"`          // sqs
	TopicName         string            `json:"topic_name,omitempty"`          // sns
	TableName         string            `json:"table_name,omitempty"`          // dynamodb
	PartitionKey      string            `json:"partition_key,omitempty"`       // dynamodb (required with table_name)
	SortKey           string            `json:"sort_key,omitempty"`            // dynamodb (optional)
	StreamName        string            `json:"stream_name,omitempty"`         // kinesis
	ShardCount        int               `json:"shard_count,omitempty"`         // kinesis (0 => 1)
	ParameterName     string            `json:"parameter_name,omitempty"`      // ssm-parameter-store
	ParameterValueEnv string            `json:"parameter_value_env,omitempty"` // ssm-parameter-store
	SecretName        string            `json:"secret_name,omitempty"`         // secrets-manager
	SecretValueEnv    string            `json:"secret_value_env,omitempty"`    // secrets-manager
	// Runtime, Handler, and ZipFile are all required together for Lambda —
	// zip packages only (see cmd/morarix zip-only decision); image-based
	// (PackageType: Image) functions are out of scope.
	Runtime     string            `json:"runtime,omitempty"`     // lambda, e.g. "nodejs18.x"
	Handler     string            `json:"handler,omitempty"`     // lambda
	ZipFile     string            `json:"zip_file,omitempty"`    // lambda, path relative to service dir
	Environment map[string]string `json:"environment,omitempty"` // lambda, function env vars
}

// Service describes the target service this graph belongs to. RepoPath
// may be a monorepo subdirectory, not necessarily a repo root.
type Service struct {
	Name      string `json:"name"`
	RepoPath  string `json:"repo_path"`
	Language  string `json:"language,omitempty"`
	Framework string `json:"framework,omitempty"`
	// Reuse, when true, makes `morarix up` reuse this service's existing
	// containers across repeated invocations (if still healthy and the
	// graph hasn't changed) instead of tearing down and recreating them
	// every time — trades CI-grade isolation for faster local dev/test
	// loops. Override per-invocation with `morarix up --fresh`. Defaults
	// to false (fresh, isolated — matches historical behavior; omitted
	// entirely in older graph.json files, which is why the zero value
	// must stay "isolated"). See internal/provisioning.
	Reuse bool `json:"reuse,omitempty"`
}

// Metadata carries bookkeeping for a graph file.
type Metadata struct {
	AuthoredAt     time.Time `json:"authored_at"`
	MorarixVersion string    `json:"morarix_version"`
}

// Graph is the full morarix.graph.json document.
type Graph struct {
	SchemaVersion string       `json:"schema_version"`
	Service       Service      `json:"service"`
	Dependencies  []Dependency `json:"dependencies"`
	Metadata      Metadata     `json:"metadata"`
}

// New creates an empty graph shell for a service.
func New(service Service, morarixVersion string) *Graph {
	return &Graph{
		SchemaVersion: SchemaVersion,
		Service:       service,
		Dependencies:  []Dependency{},
		Metadata: Metadata{
			AuthoredAt:     time.Now().UTC(),
			MorarixVersion: morarixVersion,
		},
	}
}

// Path returns the canonical path to morarix.graph.json inside a service
// directory.
func Path(servicePath string) string {
	return filepath.Join(servicePath, FileName)
}

// Load reads and parses morarix.graph.json from a service directory.
func Load(servicePath string) (*Graph, error) {
	data, err := os.ReadFile(Path(servicePath))
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", FileName, err)
	}
	var g Graph
	if err := json.Unmarshal(data, &g); err != nil {
		return nil, fmt.Errorf("parsing %s: %w", FileName, err)
	}
	return &g, nil
}

// Save writes the graph to morarix.graph.json, pretty-printed so it stays
// diffable and human-editable.
func (g *Graph) Save(servicePath string) error {
	data, err := json.MarshalIndent(g, "", "  ")
	if err != nil {
		return fmt.Errorf("marshaling graph: %w", err)
	}
	if err := os.WriteFile(Path(servicePath), data, 0o644); err != nil {
		return fmt.Errorf("writing %s: %w", FileName, err)
	}
	return nil
}

// UpsertDependency adds a dependency, or replaces an existing one with the
// same ID.
func (g *Graph) UpsertDependency(d Dependency) {
	for i, existing := range g.Dependencies {
		if existing.ID == d.ID {
			g.Dependencies[i] = d
			return
		}
	}
	g.Dependencies = append(g.Dependencies, d)
}
