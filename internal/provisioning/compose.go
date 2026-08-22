package provisioning

import (
	"fmt"
	"net"
	"path/filepath"
	"sort"
	"strings"

	"github.com/morarixhq/morarix/internal/graph"
	"gopkg.in/yaml.v3"
)

// defaultImages is used when a Dependency doesn't specify its own Image
// (e.g. authored via `morarix init` rather than `morarix import compose`).
var defaultImages = map[graph.DependencyType]string{
	graph.TypePostgres:   "postgres:16",
	graph.TypeMySQL:      "mysql:8",
	graph.TypeRedis:      "redis:7",
	graph.TypeKafka:      "redpandadata/redpanda:latest",
	graph.TypeRESTAPI:    "wiremock/wiremock:latest",
	// Pinned, not :latest: since LocalStack 2026.3.0, the :latest tag
	// merged community/pro into one image that refuses to start without a
	// LOCALSTACK_AUTH_TOKEN, even for these free/community-tier services.
	// 4.0.3 predates that merge and runs unauthenticated.
	graph.TypeS3:         "localstack/localstack:4.0.3",
	graph.TypeSQS:        "localstack/localstack:4.0.3",
	graph.TypeSNS:        "localstack/localstack:4.0.3",
	graph.TypeDynamoDB:   "localstack/localstack:4.0.3",
	graph.TypeKinesis:    "localstack/localstack:4.0.3",
	graph.TypeLambda:     "localstack/localstack:4.0.3",
	graph.TypeSecretsMgr: "localstack/localstack:4.0.3",
	graph.TypeSSMParam:   "localstack/localstack:4.0.3",
}

// containerPort is the default port each non-LocalStack dependency type
// listens on inside its container. LocalStack-backed types always listen
// on 4566 inside the one shared container — see buildLocalStackService.
var containerPort = map[graph.DependencyType]int{
	graph.TypePostgres: 5432,
	graph.TypeMySQL:    3306,
	graph.TypeRedis:    6379,
	graph.TypeKafka:    9092,
	graph.TypeRESTAPI:  8080,
}

func isLocalStackType(t graph.DependencyType) bool {
	switch t {
	case graph.TypeS3, graph.TypeSQS, graph.TypeSNS, graph.TypeDynamoDB, graph.TypeKinesis, graph.TypeLambda, graph.TypeSecretsMgr, graph.TypeSSMParam:
		return true
	}
	return false
}

// localStackServiceName maps a DependencyType to the service name
// LocalStack itself uses (for SERVICES= and its health endpoint).
var localStackServiceName = map[graph.DependencyType]string{
	graph.TypeS3:         "s3",
	graph.TypeSQS:        "sqs",
	graph.TypeSNS:        "sns",
	graph.TypeDynamoDB:   "dynamodb",
	graph.TypeKinesis:    "kinesis",
	graph.TypeLambda:     "lambda",
	graph.TypeSecretsMgr: "secretsmanager",
	graph.TypeSSMParam:   "ssm",
}

// composeFile mirrors just enough of the docker-compose schema for what
// Morarix generates.
type composeFile struct {
	Services map[string]composeService `yaml:"services"`
	Networks map[string]composeNetwork `yaml:"networks,omitempty"`
}

type composeService struct {
	Image       string            `yaml:"image"`
	Environment map[string]string `yaml:"environment,omitempty"`
	Command     []string          `yaml:"command,omitempty"`
	Ports       []string          `yaml:"ports,omitempty"`
	Volumes     []string          `yaml:"volumes,omitempty"`
}

type composeNetwork struct {
	Name string `yaml:"name"`
}

// freeHostPort asks the OS for an unused TCP port. There is an inherent
// TOCTOU race between this and the container actually binding it, the
// same tradeoff every "let the OS pick a port" tool makes.
func freeHostPort() (int, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, fmt.Errorf("allocating a free host port: %w", err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port, nil
}

// localStackComposeService is the reserved compose service key for the one
// shared container every LocalStack-backed dependency runs against — see
// buildLocalStackService. Schema validation rejects a dependency literally
// named this, to avoid colliding with it.
const localStackComposeService = "localstack"

// buildCompose generates the compose file content and fills in each
// Binding's HostPort/Credentials/Host. Only ever called for fidelity:real
// dependencies. servicePath resolves any dependency-relative paths (e.g.
// MappingsDir) the same way internal/seed resolves SeedFiles.
func buildCompose(deps []graph.Dependency, networkName string, servicePath string) (*composeFile, []Binding, error) {
	cf := &composeFile{
		Services: map[string]composeService{},
		Networks: map[string]composeNetwork{
			"default": {Name: networkName},
		},
	}

	var bindings []Binding
	var localstackDeps []graph.Dependency
	for _, d := range deps {
		if isLocalStackType(d.Type) {
			localstackDeps = append(localstackDeps, d)
			continue
		}

		image := d.Image
		if image != "" && d.Version != "" {
			image = image + ":" + d.Version
		} else if image == "" {
			image = defaultImages[d.Type]
		}
		if image == "" {
			return nil, nil, fmt.Errorf("dependency %q: no default image for type %q and none declared in the graph", d.ID, d.Type)
		}

		cPort, ok := containerPort[d.Type]
		if !ok {
			return nil, nil, fmt.Errorf("dependency %q: type %q has no known container port — provisioning doesn't support it yet", d.ID, d.Type)
		}
		hPort, err := freeHostPort()
		if err != nil {
			return nil, nil, err
		}

		creds := GenerateCredentials(d.Type)
		svc := composeService{
			Image: image,
			Ports: []string{fmt.Sprintf("%d:%d", hPort, cPort)},
		}

		switch d.Type {
		case graph.TypePostgres:
			svc.Environment = map[string]string{
				"POSTGRES_USER":     creds["user"],
				"POSTGRES_PASSWORD": creds["password"],
				"POSTGRES_DB":       creds["database"],
			}
		case graph.TypeMySQL:
			svc.Environment = map[string]string{
				"MYSQL_ROOT_PASSWORD": creds["password"],
				"MYSQL_DATABASE":      creds["database"],
				"MYSQL_USER":          creds["user"],
				"MYSQL_PASSWORD":      creds["password"],
			}
		case graph.TypeRedis:
			svc.Command = []string{"redis-server", "--requirepass", creds["password"]}
		case graph.TypeKafka:
			// Redpanda's default advertised Kafka address is
			// 127.0.0.1:9092 regardless of which host port compose
			// actually mapped, so a client's second-stage dial (after
			// the initial metadata fetch) fails against anything but
			// that exact port. Override it to the real mapped port.
			svc.Command = []string{
				"redpanda", "start",
				"--kafka-addr", "0.0.0.0:9092",
				"--advertise-kafka-addr", fmt.Sprintf("127.0.0.1:%d", hPort),
				"--mode", "dev-container",
				"--smp", "1",
			}
		case graph.TypeRESTAPI:
			// The REST stub (WireMock) needs no credentials or special
			// environment for a local single-node setup. If a mappings
			// directory was declared, mount it read-only at WireMock's
			// own mapping-loading convention path so mappings are live
			// from container start — no post-health loading step needed.
			if d.MappingsDir != "" {
				hostDir := filepath.Join(servicePath, d.MappingsDir)
				svc.Volumes = []string{fmt.Sprintf("%s:/home/wiremock/mappings:ro", hostDir)}
			}
		}

		cf.Services[d.ID] = svc
		bindings = append(bindings, Binding{
			DependencyID:              d.ID,
			Type:                      d.Type,
			Fidelity:                  graph.FidelityReal,
			Image:                     image,
			Host:                      "127.0.0.1",
			HostPort:                  hPort,
			Credentials:               creds,
			HealthTimeoutSeconds:      d.HealthTimeoutSeconds,
			HealthPollIntervalSeconds: d.HealthPollIntervalSeconds,
			SeedFiles:                 d.SeedFiles,
			Resource:                  d.Resource,
		})
	}

	if len(localstackDeps) > 0 {
		svc, hPort, err := buildLocalStackService(localstackDeps)
		if err != nil {
			return nil, nil, err
		}
		cf.Services[localStackComposeService] = svc
		for _, d := range localstackDeps {
			bindings = append(bindings, Binding{
				DependencyID:              d.ID,
				Type:                      d.Type,
				Fidelity:                  graph.FidelityReal,
				Image:                     svc.Image,
				Host:                      "127.0.0.1",
				HostPort:                  hPort,
				Credentials:               GenerateCredentials(d.Type),
				HealthTimeoutSeconds:      d.HealthTimeoutSeconds,
				HealthPollIntervalSeconds: d.HealthPollIntervalSeconds,
				SeedFiles:                 d.SeedFiles,
				Resource:                  d.Resource,
			})
		}
	}

	return cf, bindings, nil
}

// buildLocalStackService collapses every LocalStack-backed dependency into
// one shared container — the idiomatic way to run LocalStack (one
// container, SERVICES=a,b,c) rather than one container per service, which
// is wasteful and not how LocalStack is normally deployed. If more than one
// dependency declares a custom Image/Version, the first one in declared
// order wins.
func buildLocalStackService(deps []graph.Dependency) (composeService, int, error) {
	image := ""
	needsDocker := false
	serviceSet := make(map[string]bool, len(deps))
	for _, d := range deps {
		if image == "" {
			if d.Image != "" && d.Version != "" {
				image = d.Image + ":" + d.Version
			} else if d.Image != "" {
				image = d.Image
			}
		}
		serviceSet[localStackServiceName[d.Type]] = true
		if d.Type == graph.TypeLambda {
			needsDocker = true
		}
	}
	if image == "" {
		image = defaultImages[graph.TypeS3]
	}

	services := make([]string, 0, len(serviceSet))
	for s := range serviceSet {
		services = append(services, s)
	}
	sort.Strings(services)

	hPort, err := freeHostPort()
	if err != nil {
		return composeService{}, 0, err
	}

	svc := composeService{
		Image: image,
		Ports: []string{fmt.Sprintf("%d:4566", hPort)},
		Environment: map[string]string{
			"SERVICES": strings.Join(services, ","),
		},
	}
	if needsDocker {
		// LocalStack's Lambda executor runs each function in a sibling
		// Docker container — without the host socket mounted in, function
		// creation registers fine but the function itself sits in
		// State=Failed ("Docker not available") forever. Confirmed via a
		// live run against LocalStack 4.0.3 on Windows/Docker Desktop.
		svc.Volumes = []string{"/var/run/docker.sock:/var/run/docker.sock"}
	}

	return svc, hPort, nil
}

func marshalCompose(cf *composeFile) ([]byte, error) {
	return yaml.Marshal(cf)
}
