package provisioning

import (
	"strings"
	"testing"

	"github.com/morarixhq/morarix/internal/graph"
)

func TestBuildComposeMountsMappingsDirForRESTAPI(t *testing.T) {
	servicePath := t.TempDir()
	deps := []graph.Dependency{
		{
			ID:          "mock-api",
			Type:        graph.TypeRESTAPI,
			Fidelity:    graph.FidelityReal,
			MappingsDir: "wiremock/mappings",
		},
	}

	cf, _, err := buildCompose(deps, "test-net", servicePath)
	if err != nil {
		t.Fatalf("buildCompose() error = %v", err)
	}

	svc, ok := cf.Services["mock-api"]
	if !ok {
		t.Fatal("expected a \"mock-api\" service in the generated compose file")
	}
	if len(svc.Volumes) != 1 {
		t.Fatalf("Volumes = %v, want exactly one mount", svc.Volumes)
	}
	if !strings.HasSuffix(svc.Volumes[0], ":/home/wiremock/mappings:ro") {
		t.Errorf("Volumes[0] = %q, want it to mount at /home/wiremock/mappings:ro", svc.Volumes[0])
	}
	if !strings.Contains(svc.Volumes[0], servicePath) {
		t.Errorf("Volumes[0] = %q, want host path resolved relative to servicePath %q", svc.Volumes[0], servicePath)
	}
}

func TestBuildComposeNoVolumesWithoutMappingsDir(t *testing.T) {
	servicePath := t.TempDir()
	deps := []graph.Dependency{
		{ID: "mock-api", Type: graph.TypeRESTAPI, Fidelity: graph.FidelityReal},
	}

	cf, _, err := buildCompose(deps, "test-net", servicePath)
	if err != nil {
		t.Fatalf("buildCompose() error = %v", err)
	}

	svc := cf.Services["mock-api"]
	if len(svc.Volumes) != 0 {
		t.Errorf("Volumes = %v, want none when mappings_dir isn't declared", svc.Volumes)
	}
}
