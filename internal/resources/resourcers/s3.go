package resourcers

import (
	"context"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"

	"github.com/morarixhq/morarix/internal/graph"
	"github.com/morarixhq/morarix/internal/provisioning"
)

// S3Resourcer creates the declared bucket via a real S3 CreateBucket call
// against the shared LocalStack container.
type S3Resourcer struct{}

func (r *S3Resourcer) Type() graph.DependencyType { return graph.TypeS3 }

func (r *S3Resourcer) Create(ctx context.Context, b provisioning.Binding, servicePath string) error {
	cfg, err := localStackConfig(ctx)
	if err != nil {
		return fmt.Errorf("loading AWS config: %w", err)
	}
	client := s3.NewFromConfig(cfg, func(o *s3.Options) {
		o.BaseEndpoint = aws.String(localStackEndpoint(b))
		o.UsePathStyle = true
	})

	if _, err := client.CreateBucket(ctx, &s3.CreateBucketInput{
		Bucket: aws.String(b.Resource.BucketName),
	}); err != nil {
		return fmt.Errorf("creating bucket %q: %w", b.Resource.BucketName, err)
	}
	return nil
}
