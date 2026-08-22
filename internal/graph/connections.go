package graph

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// ConnectionsFileName is the ephemeral, per-run handoff artifact. Unlike
// FileName (morarix.graph.json), this must never be committed — it
// carries live credentials.
const ConnectionsFileName = "morarix.connections.json"

// EnvFileName is the flattened convenience file for direct consumption by
// existing test runners (vitest/pytest/etc.) or Postman/Bruno environment
// import.
const EnvFileName = ".env.morarix"

// Health mirrors the states a Validation Engine health check can report for
// a single provisioned dependency.
type Health string

const (
	HealthHealthy       Health = "healthy"
	HealthStarting      Health = "starting"
	HealthFailed        Health = "failed"
	HealthNotApplicable Health = "not-applicable" // fidelity: stub — nothing was provisioned, so nothing to check
)

// ServiceConnection is the live, runtime connection info for one
// provisioned dependency. Contains real values — never checked into git.
type ServiceConnection struct {
	ID               string            `json:"id"`
	Host             string            `json:"host"`
	Port             int               `json:"port"`
	ConnectionString string            `json:"connection_string"`
	Credentials      map[string]string `json:"credentials,omitempty"`
	Health           Health            `json:"health"`
}

// ConnectionsFile is the full morarix.connections.json document, generated
// fresh on every `morarix up`.
type ConnectionsFile struct {
	RunID       string               `json:"run_id"`
	GeneratedAt time.Time            `json:"generated_at"`
	Services    []ServiceConnection  `json:"services"`
}

// AllHealthy reports whether every fidelity:real service is healthy.
// HealthNotApplicable (stub-fidelity dependencies, nothing provisioned)
// never blocks readiness — only the real/staging subset must be healthy
// before connections.json is written.
func (c *ConnectionsFile) AllHealthy() bool {
	for _, s := range c.Services {
		if s.Health == HealthNotApplicable {
			continue
		}
		if s.Health != HealthHealthy {
			return false
		}
	}
	return true
}

func connectionsPath(servicePath string) string {
	return filepath.Join(servicePath, ConnectionsFileName)
}

func envFilePath(servicePath string) string {
	return filepath.Join(servicePath, EnvFileName)
}

// Save writes morarix.connections.json. Callers must have already verified
// AllHealthy() — this function does not re-check, to keep the "all healthy
// or nothing gets written" decision explicit at the call site, not buried
// in the writer.
func (c *ConnectionsFile) Save(servicePath string) error {
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return fmt.Errorf("marshaling connections file: %w", err)
	}
	if err := os.WriteFile(connectionsPath(servicePath), data, 0o600); err != nil {
		return fmt.Errorf("writing %s: %w", ConnectionsFileName, err)
	}
	return nil
}

// SaveEnvFile flattens connection credentials into a .env.morarix file for
// direct consumption by whatever test framework the engineer already uses.
// Naming convention: MORARIX_<ID>_<FIELD>, uppercased.
func (c *ConnectionsFile) SaveEnvFile(servicePath string) error {
	var out string
	for _, s := range c.Services {
		id := envSafe(s.ID)
		out += fmt.Sprintf("MORARIX_%s_HOST=%s\n", id, s.Host)
		out += fmt.Sprintf("MORARIX_%s_PORT=%d\n", id, s.Port)
		out += fmt.Sprintf("MORARIX_%s_CONNECTION_STRING=%s\n", id, s.ConnectionString)
		for k, v := range s.Credentials {
			out += fmt.Sprintf("MORARIX_%s_%s=%s\n", id, envSafe(k), v)
		}
	}
	return os.WriteFile(envFilePath(servicePath), []byte(out), 0o600)
}

func envSafe(s string) string {
	out := make([]rune, 0, len(s))
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z':
			out = append(out, r-32) // uppercase
		case r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			out = append(out, r)
		default:
			out = append(out, '_')
		}
	}
	return string(out)
}
