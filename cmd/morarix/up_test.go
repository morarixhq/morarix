package main

import (
	"testing"

	"github.com/morarixhq/morarix/internal/graph"
)

func TestValidateGraphSchemaMappingsDirRequiresRESTAPI(t *testing.T) {
	g := &graph.Graph{
		Dependencies: []graph.Dependency{
			{
				ID:          "db",
				Type:        graph.TypePostgres,
				Fidelity:    graph.FidelityReal,
				MappingsDir: "wiremock/mappings",
			},
		},
	}
	err := validateGraphSchema(g)
	if err == nil {
		t.Fatal("validateGraphSchema() error = nil, want error for mappings_dir on a non-rest-api type")
	}
}

func TestValidateGraphSchemaMappingsDirRequiresFidelityReal(t *testing.T) {
	g := &graph.Graph{
		Dependencies: []graph.Dependency{
			{
				ID:          "stub-api",
				Type:        graph.TypeRESTAPI,
				Fidelity:    graph.FidelityStub,
				MappingsDir: "wiremock/mappings",
			},
		},
	}
	err := validateGraphSchema(g)
	if err == nil {
		t.Fatal("validateGraphSchema() error = nil, want error for mappings_dir on a stub fidelity dependency")
	}
}

func TestValidateGraphSchemaMappingsDirAllowedForRealRESTAPI(t *testing.T) {
	g := &graph.Graph{
		Dependencies: []graph.Dependency{
			{
				ID:          "mock-api",
				Type:        graph.TypeRESTAPI,
				Fidelity:    graph.FidelityReal,
				MappingsDir: "wiremock/mappings",
			},
		},
	}
	if err := validateGraphSchema(g); err != nil {
		t.Fatalf("validateGraphSchema() error = %v, want nil for a valid rest-api + fidelity:real + mappings_dir", err)
	}
}
