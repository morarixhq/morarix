package provisioning

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// runMarkerDir is gitignored — it holds the bookkeeping `morarix down`,
// `morarix status`, and `morarix logs` need to find and act on the
// current run without re-provisioning or re-reading morarix.graph.json.
const runMarkerDir = ".morarix"

// RunMode distinguishes a one-shot isolated run from a persistent shared
// (reused) one. See internal/provisioning's decideAction.
type RunMode string

const (
	ModeIsolated RunMode = "isolated"
	ModeShared   RunMode = "shared"
)

// RunMarker is the on-disk record of the most recent `morarix up`'s
// provisioned run, written after a successful `docker compose up` so
// `morarix down` can always tear down whatever got started, even if
// Validation subsequently fails.
type RunMarker struct {
	RunID       RunID     `json:"run_id"`
	ComposeFile string    `json:"compose_file"`
	NetworkName string    `json:"network_name"`
	Bindings    []Binding `json:"bindings"`
	CreatedAt   time.Time `json:"created_at"`
	// Mode records whether this run is isolated (default) or shared
	// (service.reuse:true in morarix.graph.json). GraphFingerprint is only
	// meaningful when Mode == ModeShared — it's compared against the
	// current graph on the next `morarix up` to detect whether the graph
	// changed since this shared environment was created.
	Mode             RunMode `json:"mode"`
	GraphFingerprint string  `json:"graph_fingerprint,omitempty"`
}

func markerPath(servicePath string) string {
	return filepath.Join(servicePath, runMarkerDir, "run.json")
}

// SaveRunMarker persists the current run's bookkeeping.
func SaveRunMarker(servicePath string, m RunMarker) error {
	dir := filepath.Join(servicePath, runMarkerDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("creating %s: %w", dir, err)
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return fmt.Errorf("marshaling run marker: %w", err)
	}
	if err := os.WriteFile(markerPath(servicePath), data, 0o644); err != nil {
		return fmt.Errorf("writing run marker: %w", err)
	}
	return nil
}

// LoadRunMarker reads back the current run's bookkeeping. Returns an error
// wrapping os.ErrNotExist if no run is currently provisioned.
func LoadRunMarker(servicePath string) (*RunMarker, error) {
	data, err := os.ReadFile(markerPath(servicePath))
	if err != nil {
		return nil, fmt.Errorf("reading run marker: %w", err)
	}
	var m RunMarker
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("parsing run marker: %w", err)
	}
	return &m, nil
}

// DeleteRunMarker removes the run marker after a successful teardown.
func DeleteRunMarker(servicePath string) error {
	err := os.Remove(markerPath(servicePath))
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("removing run marker: %w", err)
	}
	return nil
}
