package resourcers

import (
	"context"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/kinesis"

	"github.com/morarixhq/morarix/internal/graph"
	"github.com/morarixhq/morarix/internal/provisioning"
)

// KinesisResourcer creates the declared stream via a real Kinesis
// CreateStream call, defaulting to a single shard.
type KinesisResourcer struct{}

func (r *KinesisResourcer) Type() graph.DependencyType { return graph.TypeKinesis }

func (r *KinesisResourcer) Create(ctx context.Context, b provisioning.Binding, servicePath string) error {
	cfg, err := localStackConfig(ctx)
	if err != nil {
		return fmt.Errorf("loading AWS config: %w", err)
	}
	client := kinesis.NewFromConfig(cfg, func(o *kinesis.Options) {
		o.BaseEndpoint = aws.String(localStackEndpoint(b))
	})

	shardCount := int32(1)
	if b.Resource.ShardCount > 0 {
		shardCount = int32(b.Resource.ShardCount)
	}
	if _, err := client.CreateStream(ctx, &kinesis.CreateStreamInput{
		StreamName: aws.String(b.Resource.StreamName),
		ShardCount: aws.Int32(shardCount),
	}); err != nil {
		return fmt.Errorf("creating stream %q: %w", b.Resource.StreamName, err)
	}
	return nil
}
