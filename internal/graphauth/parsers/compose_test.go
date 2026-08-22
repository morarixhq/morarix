package parsers

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/morarixhq/morarix/internal/graph"
)

func writeComposeFile(t *testing.T, dir, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "docker-compose.yml"), []byte(content), 0o644); err != nil {
		t.Fatalf("writing docker-compose.yml: %v", err)
	}
}

func TestDetectSkipsBuildOnlyServices(t *testing.T) {
	dir := t.TempDir()
	writeComposeFile(t, dir, `
services:
  app:
    build: .
    ports:
      - "3000:3000"
  db:
    image: postgres:16
    environment:
      POSTGRES_USER: morarix
      POSTGRES_PASSWORD: secret
      POSTGRES_DB: morarix
`)

	p := &ComposeParser{}
	deps, err := p.Detect(dir)
	if err != nil {
		t.Fatalf("Detect() error = %v", err)
	}

	if len(deps) != 1 {
		t.Fatalf("len(deps) = %d, want 1 (the build-only \"app\" service must be skipped)", len(deps))
	}
	got := deps[0]
	if got.ID != "db" || got.Type != graph.TypePostgres || got.Fidelity != graph.FidelityReal {
		t.Errorf("dep = %+v, want id=db type=postgres fidelity=real", got)
	}
	if got.Image != "postgres" || got.Version != "16" {
		t.Errorf("image/version = %q:%q, want postgres:16", got.Image, got.Version)
	}
}

func TestDetectSkipsUnrecognizedImages(t *testing.T) {
	dir := t.TempDir()
	writeComposeFile(t, dir, `
services:
  mystery:
    image: some-registry.example.com/totally-custom-thing:1.0
`)

	p := &ComposeParser{}
	deps, err := p.Detect(dir)
	if err != nil {
		t.Fatalf("Detect() error = %v", err)
	}
	if len(deps) != 0 {
		t.Fatalf("len(deps) = %d, want 0 (unrecognized image must be skipped, not guessed at)", len(deps))
	}
}

func TestDetectNoComposeFileReturnsNilNotError(t *testing.T) {
	dir := t.TempDir()

	p := &ComposeParser{}
	deps, err := p.Detect(dir)
	if err != nil {
		t.Fatalf("Detect() error = %v, want nil when no compose file is present", err)
	}
	if deps != nil {
		t.Errorf("deps = %v, want nil", deps)
	}
}

func TestDetectEnvironmentBothForms(t *testing.T) {
	dir := t.TempDir()
	writeComposeFile(t, dir, `
services:
  db:
    image: mysql:8
    environment:
      - MYSQL_ROOT_PASSWORD=secret
      - MYSQL_DATABASE=morarix
`)

	p := &ComposeParser{}
	deps, err := p.Detect(dir)
	if err != nil {
		t.Fatalf("Detect() error = %v", err)
	}
	if len(deps) != 1 {
		t.Fatalf("len(deps) = %d, want 1", len(deps))
	}
	want := map[string]bool{"MYSQL_ROOT_PASSWORD": true, "MYSQL_DATABASE": true}
	if len(deps[0].RequiredEnvVars) != len(want) {
		t.Fatalf("RequiredEnvVars = %v, want keys %v", deps[0].RequiredEnvVars, want)
	}
	for _, v := range deps[0].RequiredEnvVars {
		if !want[v] {
			t.Errorf("unexpected RequiredEnvVars entry %q", v)
		}
	}
}
