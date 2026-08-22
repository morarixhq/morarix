// Package resourcers has one Resourcer implementation per resource-creating
// DependencyType, registered against internal/resources.Engine by
// cmd/morarix.
package resourcers

import (
	"context"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"

	"github.com/morarixhq/morarix/internal/provisioning"
)

// localStackConfig builds an AWS SDK config pointed at a LocalStack
// binding's host:port, using the fixed "test"/"test" credentials
// LocalStack accepts for any account it hasn't been told to enforce IAM
// for — the same ones internal/validation/checkers.LambdaChecker already
// uses for its health poll.
func localStackConfig(ctx context.Context) (aws.Config, error) {
	return config.LoadDefaultConfig(ctx,
		config.WithRegion("us-east-1"),
		config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider("test", "test", "")),
	)
}

func localStackEndpoint(b provisioning.Binding) string {
	return fmt.Sprintf("http://%s:%d", b.Host, b.HostPort)
}
