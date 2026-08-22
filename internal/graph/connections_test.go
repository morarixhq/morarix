package graph

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAllHealthy(t *testing.T) {
	cases := []struct {
		name     string
		services []ServiceConnection
		want     bool
	}{
		{"empty", nil, true},
		{"all healthy", []ServiceConnection{{Health: HealthHealthy}, {Health: HealthHealthy}}, true},
		{"one failed", []ServiceConnection{{Health: HealthHealthy}, {Health: HealthFailed}}, false},
		{"one starting", []ServiceConnection{{Health: HealthHealthy}, {Health: HealthStarting}}, false},
		{"not-applicable never blocks", []ServiceConnection{{Health: HealthHealthy}, {Health: HealthNotApplicable}}, true},
		{"only not-applicable", []ServiceConnection{{Health: HealthNotApplicable}}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cf := &ConnectionsFile{Services: tc.services}
			if got := cf.AllHealthy(); got != tc.want {
				t.Errorf("AllHealthy() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestSaveAndSaveEnvFile(t *testing.T) {
	dir := t.TempDir()
	cf := &ConnectionsFile{
		RunID: "morarix-test-1",
		Services: []ServiceConnection{
			{
				ID:               "db",
				Host:             "127.0.0.1",
				Port:             5432,
				ConnectionString: "postgres://user:pass@127.0.0.1:5432/db",
				Credentials:      map[string]string{"user": "morarix", "password": "secret"},
				Health:           HealthHealthy,
			},
		},
	}

	if err := cf.Save(dir); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, ConnectionsFileName)); err != nil {
		t.Errorf("%s was not written: %v", ConnectionsFileName, err)
	}

	if err := cf.SaveEnvFile(dir); err != nil {
		t.Fatalf("SaveEnvFile() error = %v", err)
	}
	data, err := os.ReadFile(filepath.Join(dir, EnvFileName))
	if err != nil {
		t.Fatalf("reading %s: %v", EnvFileName, err)
	}
	env := string(data)
	for _, want := range []string{
		"MORARIX_DB_HOST=127.0.0.1",
		"MORARIX_DB_PORT=5432",
		"MORARIX_DB_PASSWORD=secret",
	} {
		if !strings.Contains(env, want) {
			t.Errorf(".env.morarix missing %q, got:\n%s", want, env)
		}
	}
}

func TestEnvSafe(t *testing.T) {
	if got := envSafe("my-service.name"); got != "MY_SERVICE_NAME" {
		t.Errorf("envSafe() = %q, want %q", got, "MY_SERVICE_NAME")
	}
}
