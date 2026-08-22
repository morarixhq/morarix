package resourcers

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/lambda"
	lambdatypes "github.com/aws/aws-sdk-go-v2/service/lambda/types"

	"github.com/morarixhq/morarix/internal/graph"
	"github.com/morarixhq/morarix/internal/provisioning"
	"github.com/morarixhq/morarix/internal/validation"
)

// localStackDummyRole is LocalStack's default test account ID. Lambda's
// CreateFunction requires a Role ARN, but LocalStack community edition
// doesn't enforce IAM, so this doesn't need to actually exist.
const localStackDummyRole = "arn:aws:iam::000000000000:role/lambda-role"

// LambdaResourcer registers a zip-based Lambda function. Morarix never
// builds the zip — no image builds, ever — the engineer's own build step
// produces it; this only uploads it. Image-based (PackageType: Image)
// functions are out of scope for now (documented as a known limitation).
type LambdaResourcer struct{}

func (r *LambdaResourcer) Type() graph.DependencyType { return graph.TypeLambda }

func (r *LambdaResourcer) Create(ctx context.Context, b provisioning.Binding, servicePath string) error {
	zipPath := filepath.Join(servicePath, b.Resource.ZipFile)
	code, err := os.ReadFile(zipPath)
	if err != nil {
		return fmt.Errorf("reading zip_file %q: %w", b.Resource.ZipFile, err)
	}

	cfg, err := localStackConfig(ctx)
	if err != nil {
		return fmt.Errorf("loading AWS config: %w", err)
	}
	client := lambda.NewFromConfig(cfg, func(o *lambda.Options) {
		o.BaseEndpoint = aws.String(localStackEndpoint(b))
	})

	var env *lambdatypes.Environment
	if len(b.Resource.Environment) > 0 {
		env = &lambdatypes.Environment{Variables: b.Resource.Environment}
	}

	if _, err := client.CreateFunction(ctx, &lambda.CreateFunctionInput{
		FunctionName: aws.String(b.DependencyID),
		Runtime:      lambdatypes.Runtime(b.Resource.Runtime),
		Handler:      aws.String(b.Resource.Handler),
		Role:         aws.String(localStackDummyRole),
		Code:         &lambdatypes.FunctionCode{ZipFile: code},
		Environment:  env,
	}); err != nil {
		return fmt.Errorf("registering function %q: %w", b.DependencyID, err)
	}

	return waitForActive(ctx, client, b)
}

// waitForActive polls GetFunction until the freshly-registered function
// reaches Active state. The main validation pass can't do this for an
// auto-created function (see LambdaChecker's doc comment) — it only proves
// the container's lambda service is up — so the resourcer itself must poll
// here instead, using the same per-type timeout/poll-interval (and any
// per-dependency override) the main health check would otherwise use.
func waitForActive(ctx context.Context, client *lambda.Client, b provisioning.Binding) error {
	timeout := validation.TimeoutFor(graph.TypeLambda, b.HealthTimeoutSeconds)
	pollInterval := validation.PollIntervalFor(graph.TypeLambda, b.HealthPollIntervalSeconds)

	deadline, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()
	for {
		out, err := client.GetFunction(deadline, &lambda.GetFunctionInput{
			FunctionName: aws.String(b.DependencyID),
		})
		if err == nil && out.Configuration != nil {
			switch out.Configuration.State {
			case lambdatypes.StateActive:
				return nil
			case lambdatypes.StateFailed:
				return fmt.Errorf("function %q entered State=Failed: %s", b.DependencyID, aws.ToString(out.Configuration.StateReason))
			}
		}

		select {
		case <-deadline.Done():
			return fmt.Errorf("function %q did not reach Active within %s: %w", b.DependencyID, timeout, deadline.Err())
		case <-ticker.C:
		}
	}
}
