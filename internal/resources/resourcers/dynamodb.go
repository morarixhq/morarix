package resourcers

import (
	"context"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	ddbtypes "github.com/aws/aws-sdk-go-v2/service/dynamodb/types"

	"github.com/morarixhq/morarix/internal/graph"
	"github.com/morarixhq/morarix/internal/provisioning"
)

// DynamoDBResourcer creates the declared table with a hash key (and
// optional range key), always PAY_PER_REQUEST — no throughput to
// configure, keeping the declared graph fields minimal.
type DynamoDBResourcer struct{}

func (r *DynamoDBResourcer) Type() graph.DependencyType { return graph.TypeDynamoDB }

func (r *DynamoDBResourcer) Create(ctx context.Context, b provisioning.Binding, servicePath string) error {
	cfg, err := localStackConfig(ctx)
	if err != nil {
		return fmt.Errorf("loading AWS config: %w", err)
	}
	client := dynamodb.NewFromConfig(cfg, func(o *dynamodb.Options) {
		o.BaseEndpoint = aws.String(localStackEndpoint(b))
	})

	attrs := []ddbtypes.AttributeDefinition{
		{AttributeName: aws.String(b.Resource.PartitionKey), AttributeType: ddbtypes.ScalarAttributeTypeS},
	}
	keys := []ddbtypes.KeySchemaElement{
		{AttributeName: aws.String(b.Resource.PartitionKey), KeyType: ddbtypes.KeyTypeHash},
	}
	if b.Resource.SortKey != "" {
		attrs = append(attrs, ddbtypes.AttributeDefinition{
			AttributeName: aws.String(b.Resource.SortKey), AttributeType: ddbtypes.ScalarAttributeTypeS,
		})
		keys = append(keys, ddbtypes.KeySchemaElement{
			AttributeName: aws.String(b.Resource.SortKey), KeyType: ddbtypes.KeyTypeRange,
		})
	}

	if _, err := client.CreateTable(ctx, &dynamodb.CreateTableInput{
		TableName:            aws.String(b.Resource.TableName),
		AttributeDefinitions: attrs,
		KeySchema:            keys,
		BillingMode:          ddbtypes.BillingModePayPerRequest,
	}); err != nil {
		return fmt.Errorf("creating table %q: %w", b.Resource.TableName, err)
	}
	return nil
}
