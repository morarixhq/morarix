// Package parsers holds the concrete graphauth.Parser implementations.
// ComposeParser backs `morarix import compose` — a deterministic,
// one-time conversion of an existing docker-compose.yml the engineer
// already wrote, not automatic inference.
package parsers

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/morarixhq/morarix/internal/graph"
)

// knownImages maps common image name prefixes to a graph.DependencyType.
// Deliberately small and conservative: Postgres, MySQL, Redis,
// Kafka/Redpanda, and LocalStack-backed AWS services.
var knownImages = map[string]graph.DependencyType{
	"postgres":   graph.TypePostgres,
	"mysql":      graph.TypeMySQL,
	"redis":      graph.TypeRedis,
	"kafka":      graph.TypeKafka,
	"redpanda":   graph.TypeKafka,
	"localstack": graph.TypeS3, // refined further once specific AWS services are declared via env
	"wiremock":   graph.TypeRESTAPI,
}

// ComposeParser implements graphauth.Parser by scanning for an existing
// docker-compose.yml / docker-compose.yaml.
type ComposeParser struct{}

func (p *ComposeParser) Name() string { return "compose-file" }

func (p *ComposeParser) Detect(servicePath string) ([]graph.Dependency, error) {
	composePath, err := findComposeFile(servicePath)
	if err != nil {
		return nil, err
	}
	if composePath == "" {
		// No compose file present — not an error, just nothing to import.
		return nil, nil
	}
	return parseComposeFile(composePath)
}

func findComposeFile(servicePath string) (string, error) {
	candidates := []string{"docker-compose.yml", "docker-compose.yaml", "compose.yml", "compose.yaml"}
	for _, c := range candidates {
		full := filepath.Join(servicePath, c)
		if _, err := os.Stat(full); err == nil {
			return full, nil
		}
	}
	return "", nil
}

// composeYAML is deliberately a small subset of the full compose schema —
// only what's needed to identify known dependency images and their
// declared environment variables.
type composeYAML struct {
	Services map[string]composeServiceYAML `yaml:"services"`
}

type composeServiceYAML struct {
	Image       string      `yaml:"image"`
	Environment environment `yaml:"environment"`
}

// environment normalizes docker-compose's two accepted forms — a mapping
// (KEY: value) or a list ("KEY=value") — into a slice of key names.
type environment []string

func (e *environment) UnmarshalYAML(node *yaml.Node) error {
	switch node.Kind {
	case yaml.MappingNode:
		var m map[string]string
		if err := node.Decode(&m); err != nil {
			return err
		}
		for k := range m {
			*e = append(*e, k)
		}
	case yaml.SequenceNode:
		var list []string
		if err := node.Decode(&list); err != nil {
			return err
		}
		for _, kv := range list {
			if idx := strings.Index(kv, "="); idx != -1 {
				*e = append(*e, kv[:idx])
			} else {
				*e = append(*e, kv)
			}
		}
	}
	return nil
}

// parseComposeFile parses the compose file's `services:` map with a real
// YAML parser and produces one Dependency per recognized image.
// Unrecognized images are skipped, not guessed at.
func parseComposeFile(path string) ([]graph.Dependency, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading compose file: %w", err)
	}

	var cf composeYAML
	if err := yaml.Unmarshal(data, &cf); err != nil {
		return nil, fmt.Errorf("parsing compose file: %w", err)
	}

	var deps []graph.Dependency
	for name, svc := range cf.Services {
		if svc.Image == "" {
			continue // built from source, not a pullable dependency image
		}
		depType, imageName, version := classifyImage(svc.Image)
		if depType == "" {
			continue // unrecognized image, skip rather than guess
		}

		deps = append(deps, graph.Dependency{
			ID:              name,
			Type:            depType,
			Fidelity:        graph.FidelityReal, // compose implies a real container was already in use
			Optional:        false,
			Image:           imageName,
			Version:         version,
			RequiredEnvVars: []string(svc.Environment),
		})
	}
	return deps, nil
}

// classifyImage splits an image reference into its bare repository name
// (registry/org prefix stripped) and tag, and classifies it against
// knownImages. Returns ("", "", "") for an unrecognized image.
func classifyImage(image string) (depType graph.DependencyType, name, version string) {
	name = image
	if idx := strings.LastIndex(image, ":"); idx != -1 {
		name = image[:idx]
		version = image[idx+1:]
	}
	// Strip registry/org prefix, e.g. "bitnami/postgresql" -> "postgresql"
	bare := name
	if idx := strings.LastIndex(bare, "/"); idx != -1 {
		bare = bare[idx+1:]
	}
	lower := strings.ToLower(bare)

	for prefix, dt := range knownImages {
		if strings.Contains(lower, prefix) {
			return dt, name, version
		}
	}
	return "", "", ""
}
