package resourcers

import (
	"context"
	"fmt"
	"os"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	ssmtypes "github.com/aws/aws-sdk-go-v2/service/ssm/types"

	"github.com/morarixhq/morarix/internal/graph"
	"github.com/morarixhq/morarix/internal/provisioning"
)

// SSMResourcer writes the declared parameter, reading its value from the
// engineer's own environment (parameter_value_env) at `morarix up` time —
// never a literal value in morarix.graph.json.
type SSMResourcer struct{}

func (r *SSMResourcer) Type() graph.DependencyType { return graph.TypeSSMParam }

func (r *SSMResourcer) Create(ctx context.Context, b provisioning.Binding, servicePath string) error {
	value, ok := os.LookupEnv(b.Resource.ParameterValueEnv)
	if !ok {
		return fmt.Errorf("env var %q (parameter_value_env for %q) is not set", b.Resource.ParameterValueEnv, b.Resource.ParameterName)
	}

	cfg, err := localStackConfig(ctx)
	if err != nil {
		return fmt.Errorf("loading AWS config: %w", err)
	}
	client := ssm.NewFromConfig(cfg, func(o *ssm.Options) {
		o.BaseEndpoint = aws.String(localStackEndpoint(b))
	})

	if _, err := client.PutParameter(ctx, &ssm.PutParameterInput{
		Name:  aws.String(b.Resource.ParameterName),
		Value: aws.String(value),
		Type:  ssmtypes.ParameterTypeSecureString,
	}); err != nil {
		return fmt.Errorf("putting parameter %q: %w", b.Resource.ParameterName, err)
	}
	return nil
}
