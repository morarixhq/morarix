package resourcers

import (
	"context"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sqs"

	"github.com/morarixhq/morarix/internal/graph"
	"github.com/morarixhq/morarix/internal/provisioning"
)

// SQSResourcer creates the declared queue via a real SQS CreateQueue call
// against the shared LocalStack container.
type SQSResourcer struct{}

func (r *SQSResourcer) Type() graph.DependencyType { return graph.TypeSQS }

func (r *SQSResourcer) Create(ctx context.Context, b provisioning.Binding, servicePath string) error {
	cfg, err := localStackConfig(ctx)
	if err != nil {
		return fmt.Errorf("loading AWS config: %w", err)
	}
	client := sqs.NewFromConfig(cfg, func(o *sqs.Options) {
		o.BaseEndpoint = aws.String(localStackEndpoint(b))
	})

	if _, err := client.CreateQueue(ctx, &sqs.CreateQueueInput{
		QueueName: aws.String(b.Resource.QueueName),
	}); err != nil {
		return fmt.Errorf("creating queue %q: %w", b.Resource.QueueName, err)
	}
	return nil
}
