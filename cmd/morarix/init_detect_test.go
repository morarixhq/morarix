package main

import (
	"os"
	"path/filepath"
	"testing"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("creating dir for %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("writing %s: %v", path, err)
	}
}

func TestDetectSeedFilesScansConventionalDirsSorted(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "seed", "b_data.sql"), "-- data")
	writeFile(t, filepath.Join(dir, "seed", "a_schema.sql"), "-- schema")
	writeFile(t, filepath.Join(dir, "migrations", "001_init.sql"), "-- init")
	writeFile(t, filepath.Join(dir, "seed", "readme.txt"), "not sql")

	got := detectSeedFiles(dir)
	want := []string{"migrations/001_init.sql", "seed/a_schema.sql", "seed/b_data.sql"}
	if len(got) != len(want) {
		t.Fatalf("detectSeedFiles() = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("detectSeedFiles()[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestDetectSeedFilesNoneFound(t *testing.T) {
	dir := t.TempDir()
	if got := detectSeedFiles(dir); got != nil {
		t.Errorf("detectSeedFiles() = %v, want nil", got)
	}
}

func TestDetectEnvVarNamesParsesKeysOnly(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, ".env.example"), "# comment\nDATABASE_URL=postgres://localhost/db\nAPI_KEY=changeme\n\n")

	got := detectEnvVarNames(dir)
	want := map[string]bool{"DATABASE_URL": true, "API_KEY": true}
	if len(got) != len(want) {
		t.Fatalf("detectEnvVarNames() = %v, want keys %v", got, want)
	}
	for _, n := range got {
		if !want[n] {
			t.Errorf("unexpected env var name %q", n)
		}
	}
}

func TestDetectEnvVarNamesNoFileFound(t *testing.T) {
	dir := t.TempDir()
	if got := detectEnvVarNames(dir); got != nil {
		t.Errorf("detectEnvVarNames() = %v, want nil", got)
	}
}

func TestHasMappingsDir(t *testing.T) {
	dir := t.TempDir()
	if hasMappingsDir(dir) {
		t.Fatal("hasMappingsDir() = true, want false before scaffolding")
	}
	if err := scaffoldMappingsDir(dir); err != nil {
		t.Fatalf("scaffoldMappingsDir() error = %v", err)
	}
	if !hasMappingsDir(dir) {
		t.Fatal("hasMappingsDir() = false, want true after scaffolding")
	}
	if _, err := os.Stat(filepath.Join(dir, wiremockMappingsDir, "health.json")); err != nil {
		t.Errorf("expected a starter mapping file: %v", err)
	}
}
