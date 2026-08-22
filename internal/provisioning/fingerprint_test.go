package provisioning

import (
	"testing"

	"github.com/morarixhq/morarix/internal/graph"
)

func baseGraphForFingerprint() *graph.Graph {
	return &graph.Graph{
		Dependencies: []graph.Dependency{
			{ID: "db", Type: graph.TypePostgres, Fidelity: graph.FidelityReal, SeedFiles: []string{"seed/a.sql"}},
			{ID: "cache", Type: graph.TypeRedis, Fidelity: graph.FidelityReal},
		},
	}
}

func TestGraphFingerprintStableUnderReordering(t *testing.T) {
	g1 := baseGraphForFingerprint()
	g2 := &graph.Graph{Dependencies: []graph.Dependency{g1.Dependencies[1], g1.Dependencies[0]}}

	if graphFingerprint(g1) != graphFingerprint(g2) {
		t.Fatal("graphFingerprint() differs when dependency order changes, want stable")
	}
}

func TestGraphFingerprintChangesWithRelevantFields(t *testing.T) {
	base := graphFingerprint(baseGraphForFingerprint())

	mutations := map[string]func(*graph.Graph){
		"fidelity":     func(g *graph.Graph) { g.Dependencies[0].Fidelity = graph.FidelityStub },
		"image":        func(g *graph.Graph) { g.Dependencies[0].Image = "custom/postgres" },
		"version":      func(g *graph.Graph) { g.Dependencies[0].Version = "15" },
		"seed_files":   func(g *graph.Graph) { g.Dependencies[0].SeedFiles = append(g.Dependencies[0].SeedFiles, "seed/b.sql") },
		"mappings_dir": func(g *graph.Graph) { g.Dependencies[1].MappingsDir = "wiremock/mappings" },
		"health_timeout": func(g *graph.Graph) {
			g.Dependencies[0].HealthTimeoutSeconds = 120
		},
	}

	for name, mutate := range mutations {
		t.Run(name, func(t *testing.T) {
			g := baseGraphForFingerprint()
			mutate(g)
			if graphFingerprint(g) == base {
				t.Errorf("graphFingerprint() unchanged after mutating %s, want a different fingerprint", name)
			}
		})
	}
}

func TestGraphFingerprintDeterministic(t *testing.T) {
	g := baseGraphForFingerprint()
	if graphFingerprint(g) != graphFingerprint(g) {
		t.Fatal("graphFingerprint() not deterministic for the same graph")
	}
}
