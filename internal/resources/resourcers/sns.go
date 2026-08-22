package resourcers

import (
	"context"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sns"

	"github.com/morarixhq/morarix/internal/graph"
	"github.com/morarixhq/morarix/internal/provisioning"
)

// SNSResourcer creates the declared topic via a real SNS CreateTopic call
// against the shared LocalStack container.
type SNSResourcer struct{}

func (r *SNSResourcer) Type() graph.DependencyType { return graph.TypeSNS }

func (r *SNSResourcer) Create(ctx context.Context, b provisioning.Binding, servicePath string) error {
	cfg, err := localStackConfig(ctx)
	if err != nil {
		return fmt.Errorf("loading AWS config: %w", err)
	}
	client := sns.NewFromConfig(cfg, func(o *sns.Options) {
		o.BaseEndpoint = aws.String(localStackEndpoint(b))
	})

	if _, err := client.CreateTopic(ctx, &sns.CreateTopicInput{
		Name: aws.String(b.Resource.TopicName),
	}); err != nil {
		return fmt.Errorf("creating topic %q: %w", b.Resource.TopicName, err)
	}
	return nil
}
