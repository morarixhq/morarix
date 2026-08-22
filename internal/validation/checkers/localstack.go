package checkers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/morarixhq/morarix/internal/graph"
	"github.com/morarixhq/morarix/internal/provisioning"
	"github.com/morarixhq/morarix/internal/validation"
)

// localStackHealth mirrors the relevant part of LocalStack's own
// /_localstack/health endpoint response.
type localStackHealth struct {
	Services map[string]string `json:"services"`
}

// localStackServiceKey maps a DependencyType to the key LocalStack uses
// for it in its health endpoint response.
var localStackServiceKey = map[graph.DependencyType]string{
	graph.TypeS3:         "s3",
	graph.TypeSQS:        "sqs",
	graph.TypeSNS:        "sns",
	graph.TypeDynamoDB:   "dynamodb",
	graph.TypeKinesis:    "kinesis",
	graph.TypeSecretsMgr: "secretsmanager",
	graph.TypeSSMParam:   "ssm",
	graph.TypeLambda:     "lambda",
}

// checkLocalStackService does a lightweight API call — LocalStack's own
// health endpoint — rather than a full per-service SDK call. LocalStack
// reports each enabled service's status ("available"/"running") in one
// place, which is a lighter and equally valid way to prove the service is
// actually ready, not just that the container's port is open.
func checkLocalStackService(ctx context.Context, host string, port int, serviceKey string) error {
	url := fmt.Sprintf("http://%s:%d/_localstack/health", host, port)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("health endpoint returned %d", resp.StatusCode)
	}

	var h localStackHealth
	if err := json.NewDecoder(resp.Body).Decode(&h); err != nil {
		return fmt.Errorf("decoding health response: %w", err)
	}
	status, ok := h.Services[serviceKey]
	if !ok {
		return fmt.Errorf("service %q not reported by LocalStack (enable it via SERVICES=)", serviceKey)
	}
	if status != "available" && status != "running" {
		return fmt.Errorf("service %q status is %q", serviceKey, status)
	}
	return nil
}

// localStackChecker is a Checker for any LocalStack-backed AWS service
// other than Lambda, which needs its own function-state poll (see
// lambda.go).
type localStackChecker struct {
	depType graph.DependencyType
}

func (c *localStackChecker) Type() graph.DependencyType { return c.depType }

func (c *localStackChecker) Check(ctx context.Context, b provisioning.Binding, pollInterval time.Duration) (graph.Health, error) {
	key := localStackServiceKey[c.depType]
	return pollUntilHealthy(ctx, pollInterval, func(ctx context.Context) error {
		return checkLocalStackService(ctx, b.Host, b.HostPort, key)
	})
}

// LocalStackCheckers returns one Checker per LocalStack-backed type other
// than Lambda (see LambdaChecker) — a convenience for registering all of
// them in one call.
func LocalStackCheckers() []validation.Checker {
	types := []graph.DependencyType{
		graph.TypeS3, graph.TypeSQS, graph.TypeSNS, graph.TypeDynamoDB,
		graph.TypeKinesis, graph.TypeSecretsMgr, graph.TypeSSMParam,
	}
	out := make([]validation.Checker, 0, len(types))
	for _, t := range types {
		out = append(out, &localStackChecker{depType: t})
	}
	return out
}
