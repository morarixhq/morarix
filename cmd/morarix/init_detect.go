package main

import (
	"bufio"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// seedFileDirs are the conventional locations morarix init scans for
// ordered .sql seed files. Always forward-slash — this becomes part of
// the relative path stored in morarix.graph.json, which must stay
// portable across OSes.
var seedFileDirs = []string{"seed", "migrations", "db/seed"}

// detectSeedFiles scans conventional folders for .sql files and returns
// them as forward-slash relative paths, sorted for a deterministic,
// reproducible order.
func detectSeedFiles(servicePath string) []string {
	var found []string
	for _, dir := range seedFileDirs {
		entries, err := os.ReadDir(filepath.Join(servicePath, dir))
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".sql") {
				continue
			}
			found = append(found, dir+"/"+e.Name())
		}
	}
	sort.Strings(found)
	return found
}

// envExampleFiles are the conventional names morarix init checks for env
// var *name* hints — never values; morarix.graph.json never holds secrets.
var envExampleFiles = []string{".env.example", ".env.sample"}

// detectEnvVarNames parses the first .env.example/.env.sample it finds in
// servicePath and returns the declared variable names (keys only).
func detectEnvVarNames(servicePath string) []string {
	for _, name := range envExampleFiles {
		names, ok := parseEnvVarNames(filepath.Join(servicePath, name))
		if ok {
			return names
		}
	}
	return nil
}

func parseEnvVarNames(path string) ([]string, bool) {
	f, err := os.Open(path)
	if err != nil {
		return nil, false
	}
	defer f.Close()

	var names []string
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if idx := strings.Index(line, "="); idx != -1 {
			names = append(names, strings.TrimSpace(line[:idx]))
		}
	}
	return names, true
}

// wiremockMappingsDir is the conventional relative path morarix init
// detects/scaffolds for WireMock mapping JSON files — mirrors how
// seed_files conventionally lives under seed/migrations.
const wiremockMappingsDir = "wiremock/mappings"

// hasMappingsDir reports whether servicePath already has a populated
// WireMock mappings folder.
func hasMappingsDir(servicePath string) bool {
	entries, err := os.ReadDir(filepath.Join(servicePath, wiremockMappingsDir))
	return err == nil && len(entries) > 0
}

// starterWiremockMapping is a trivial GET /health stub so `morarix up`
// produces an immediately-working REST stub before the engineer authors
// real mappings.
const starterWiremockMapping = `{
  "request": {
    "method": "GET",
    "url": "/health"
  },
  "response": {
    "status": 200,
    "jsonBody": { "status": "ok" },
    "headers": { "Content-Type": "application/json" }
  }
}
`

// scaffoldMappingsDir creates the conventional WireMock mappings folder
// with a starter mapping.
func scaffoldMappingsDir(servicePath string) error {
	dir := filepath.Join(servicePath, wiremockMappingsDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "health.json"), []byte(starterWiremockMapping), 0o644)
}
