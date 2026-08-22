package provisioning

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"

	"github.com/morarixhq/morarix/internal/graph"
)

// fingerprintDependency carries only the fields that affect what gets
// provisioned or seeded for a dependency — deliberately excluding ID
// ordering concerns (handled by sorting before hashing) and anything
// cosmetic like Source/Optional.
type fingerprintDependency struct {
	ID                        string               `json:"id"`
	Type                      graph.DependencyType `json:"type"`
	Fidelity                  graph.Fidelity       `json:"fidelity"`
	Image                     string               `json:"image"`
	Version                   string               `json:"version"`
	StagingEndpoint           string               `json:"staging_endpoint"`
	HealthTimeoutSeconds      int                  `json:"health_timeout_seconds"`
	HealthPollIntervalSeconds int                  `json:"health_poll_interval_seconds"`
	SeedFiles                 []string             `json:"seed_files"`
	MappingsDir               string               `json:"mappings_dir"`
}

// graphFingerprint hashes the provisioning/seeding-relevant fields of
// every dependency, sorted by ID so author order never affects the
// result. Used by shared (reuse) mode to detect whether the graph changed
// since the currently-running shared environment was created, so a real
// edit is told apart from a no-op re-run of `morarix up`.
func graphFingerprint(g *graph.Graph) string {
	deps := make([]fingerprintDependency, 0, len(g.Dependencies))
	for _, d := range g.Dependencies {
		deps = append(deps, fingerprintDependency{
			ID:                        d.ID,
			Type:                      d.Type,
			Fidelity:                  d.Fidelity,
			Image:                     d.Image,
			Version:                   d.Version,
			StagingEndpoint:           d.StagingEndpoint,
			HealthTimeoutSeconds:      d.HealthTimeoutSeconds,
			HealthPollIntervalSeconds: d.HealthPollIntervalSeconds,
			SeedFiles:                 d.SeedFiles,
			MappingsDir:               d.MappingsDir,
		})
	}
	sort.Slice(deps, func(i, j int) bool { return deps[i].ID < deps[j].ID })

	// Marshaling a []fingerprintDependency can't fail.
	data, _ := json.Marshal(deps)
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
