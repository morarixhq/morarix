package graph

import (
	"path/filepath"
	"testing"
)

func TestNewSetsDefaults(t *testing.T) {
	g := New(Service{Name: "svc", RepoPath: "/tmp/svc"}, "0.0.1-test")

	if g.SchemaVersion != SchemaVersion {
		t.Errorf("SchemaVersion = %q, want %q", g.SchemaVersion, SchemaVersion)
	}
	if g.Metadata.MorarixVersion != "0.0.1-test" {
		t.Errorf("MorarixVersion = %q, want %q", g.Metadata.MorarixVersion, "0.0.1-test")
	}
	if g.Metadata.AuthoredAt.IsZero() {
		t.Error("AuthoredAt should be set")
	}
	if g.Dependencies == nil {
		t.Error("Dependencies should be initialized to an empty slice, not nil")
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	dir := t.TempDir()

	g := New(Service{Name: "svc", RepoPath: dir}, "0.0.1-test")
	g.UpsertDependency(Dependency{
		ID:              "db",
		Type:            TypePostgres,
		Fidelity:        FidelityReal,
		Source:          SourceManual,
		RequiredEnvVars: []string{"DATABASE_URL"},
		Image:           "postgres",
		Version:         "16",
	})

	if err := g.Save(dir); err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	loaded, err := Load(dir)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if len(loaded.Dependencies) != 1 {
		t.Fatalf("len(Dependencies) = %d, want 1", len(loaded.Dependencies))
	}
	got := loaded.Dependencies[0]
	if got.ID != "db" || got.Type != TypePostgres || got.Fidelity != FidelityReal {
		t.Errorf("round-tripped dependency = %+v, want id=db type=postgres fidelity=real", got)
	}
	if got.Image != "postgres" || got.Version != "16" {
		t.Errorf("round-tripped image/version = %q:%q, want postgres:16", got.Image, got.Version)
	}
}

func TestLoadMissingFile(t *testing.T) {
	dir := t.TempDir()
	if _, err := Load(dir); err == nil {
		t.Error("Load() on a directory with no graph file should return an error")
	}
}

func TestUpsertDependencyReplacesByID(t *testing.T) {
	g := New(Service{Name: "svc"}, "0.0.1-test")
	g.UpsertDependency(Dependency{ID: "db", Type: TypePostgres, Fidelity: FidelityReal})
	g.UpsertDependency(Dependency{ID: "db", Type: TypePostgres, Fidelity: FidelityStub})

	if len(g.Dependencies) != 1 {
		t.Fatalf("len(Dependencies) = %d, want 1 (replace, not append)", len(g.Dependencies))
	}
	if g.Dependencies[0].Fidelity != FidelityStub {
		t.Errorf("Fidelity = %q, want %q (second Upsert should have replaced the first)", g.Dependencies[0].Fidelity, FidelityStub)
	}
}

func TestUpsertDependencyAppendsNewID(t *testing.T) {
	g := New(Service{Name: "svc"}, "0.0.1-test")
	g.UpsertDependency(Dependency{ID: "db", Type: TypePostgres, Fidelity: FidelityReal})
	g.UpsertDependency(Dependency{ID: "cache", Type: TypeRedis, Fidelity: FidelityReal})

	if len(g.Dependencies) != 2 {
		t.Fatalf("len(Dependencies) = %d, want 2", len(g.Dependencies))
	}
}

func TestPath(t *testing.T) {
	got := Path(filepath.Join("a", "b"))
	want := filepath.Join("a", "b", FileName)
	if got != want {
		t.Errorf("Path() = %q, want %q", got, want)
	}
}
