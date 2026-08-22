package checkers

import (
	"context"
	"fmt"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/lambda"
	lambdatypes "github.com/aws/aws-sdk-go-v2/service/lambda/types"

	"github.com/morarixhq/morarix/internal/graph"
	"github.com/morarixhq/morarix/internal/provisioning"
)

// LambdaChecker polls the function's actual state via the real Lambda API
// until Active — container-up is not the same as function-ready, and
// cold start/state transition routinely exceeds a flat 60s ceiling,
// which is why Lambda gets its own, much longer default timeout in
// internal/validation.
//
// Function-name convention: the dependency's ID in morarix.graph.json.
//
// Two contracts depending on whether the dependency declares a Resource:
//   - Resource == nil: the engineer's own deploy step must have already
//     registered the function in LocalStack before `morarix up` runs, so
//     this polls GetFunction until Active, same as always.
//   - Resource != nil: internal/resources.Engine registers the function
//     itself, but only *after* validation succeeds (same lifecycle slot
//     seed_files occupies) — so the function does not exist yet at this
//     point. Checking GetFunction here would deadlock forever. Instead
//     this only proves the shared LocalStack container's lambda service is
//     up, identical to the other LocalStack-backed types; the resourcer
//     itself (internal/resources/resourcers/lambda.go) polls for Active
//     after CreateFunction.
type LambdaChecker struct{}

func (c *LambdaChecker) Type() graph.DependencyType { return graph.TypeLambda }

func (c *LambdaChecker) Check(ctx context.Context, b provisioning.Binding, pollInterval time.Duration) (graph.Health, error) {
	if b.Resource != nil {
		return pollUntilHealthy(ctx, pollInterval, func(ctx context.Context) error {
			return checkLocalStackService(ctx, b.Host, b.HostPort, "lambda")
		})
	}

	endpoint := fmt.Sprintf("http://%s:%d", b.Host, b.HostPort)
	cfg, err := config.LoadDefaultConfig(ctx,
		config.WithRegion("us-east-1"),
		config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider("test", "test", "")),
	)
	if err != nil {
		return graph.HealthFailed, fmt.Errorf("loading AWS config: %w", err)
	}
	client := lambda.NewFromConfig(cfg, func(o *lambda.Options) {
		o.BaseEndpoint = aws.String(endpoint)
	})

	return pollUntilHealthy(ctx, pollInterval, func(ctx context.Context) error {
		out, err := client.GetFunction(ctx, &lambda.GetFunctionInput{
			FunctionName: aws.String(b.DependencyID),
		})
		if err != nil {
			return err
		}
		if out.Configuration == nil || out.Configuration.State != lambdatypes.StateActive {
			state := "unknown"
			if out.Configuration != nil {
				state = string(out.Configuration.State)
			}
			return fmt.Errorf("function state is %q, not Active", state)
		}
		return nil
	})
}
