package resourcers

import (
	"context"
	"fmt"
	"os"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager"

	"github.com/morarixhq/morarix/internal/graph"
	"github.com/morarixhq/morarix/internal/provisioning"
)

// SecretsManagerResourcer creates the declared secret, reading its value
// from the engineer's own environment (secret_value_env) at `morarix up`
// time — never a literal value in morarix.graph.json.
type SecretsManagerResourcer struct{}

func (r *SecretsManagerResourcer) Type() graph.DependencyType { return graph.TypeSecretsMgr }

func (r *SecretsManagerResourcer) Create(ctx context.Context, b provisioning.Binding, servicePath string) error {
	value, ok := os.LookupEnv(b.Resource.SecretValueEnv)
	if !ok {
		return fmt.Errorf("env var %q (secret_value_env for %q) is not set", b.Resource.SecretValueEnv, b.Resource.SecretName)
	}

	cfg, err := localStackConfig(ctx)
	if err != nil {
		return fmt.Errorf("loading AWS config: %w", err)
	}
	client := secretsmanager.NewFromConfig(cfg, func(o *secretsmanager.Options) {
		o.BaseEndpoint = aws.String(localStackEndpoint(b))
	})

	if _, err := client.CreateSecret(ctx, &secretsmanager.CreateSecretInput{
		Name:         aws.String(b.Resource.SecretName),
		SecretString: aws.String(value),
	}); err != nil {
		return fmt.Errorf("creating secret %q: %w", b.Resource.SecretName, err)
	}
	return nil
}
