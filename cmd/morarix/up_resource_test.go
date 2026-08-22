package main

import (
	"testing"

	"github.com/morarixhq/morarix/internal/graph"
)

func TestValidateGraphSchemaResource(t *testing.T) {
	tests := []struct {
		name    string
		dep     graph.Dependency
		wantErr bool
	}{
		{
			name: "s3 valid",
			dep: graph.Dependency{
				ID: "uploads", Type: graph.TypeS3, Fidelity: graph.FidelityReal,
				Resource: &graph.Resource{BucketName: "uploads"},
			},
			wantErr: false,
		},
		{
			name: "s3 missing bucket_name",
			dep: graph.Dependency{
				ID: "uploads", Type: graph.TypeS3, Fidelity: graph.FidelityReal,
				Resource: &graph.Resource{},
			},
			wantErr: true,
		},
		{
			name: "bucket_name set on wrong type",
			dep: graph.Dependency{
				ID: "queue", Type: graph.TypeSQS, Fidelity: graph.FidelityReal,
				Resource: &graph.Resource{BucketName: "oops", QueueName: "queue"},
			},
			wantErr: true,
		},
		{
			name: "resource requires fidelity real",
			dep: graph.Dependency{
				ID: "uploads", Type: graph.TypeS3, Fidelity: graph.FidelityStub,
				Resource: &graph.Resource{BucketName: "uploads"},
			},
			wantErr: true,
		},
		{
			name: "resource not supported for type",
			dep: graph.Dependency{
				ID: "db", Type: graph.TypePostgres, Fidelity: graph.FidelityReal,
				Resource: &graph.Resource{BucketName: "oops"},
			},
			wantErr: true,
		},
		{
			name: "dynamodb valid with sort key",
			dep: graph.Dependency{
				ID: "orders", Type: graph.TypeDynamoDB, Fidelity: graph.FidelityReal,
				Resource: &graph.Resource{TableName: "orders", PartitionKey: "pk", SortKey: "sk"},
			},
			wantErr: false,
		},
		{
			name: "dynamodb missing partition_key",
			dep: graph.Dependency{
				ID: "orders", Type: graph.TypeDynamoDB, Fidelity: graph.FidelityReal,
				Resource: &graph.Resource{TableName: "orders"},
			},
			wantErr: true,
		},
		{
			name: "kinesis valid, shard_count optional",
			dep: graph.Dependency{
				ID: "events", Type: graph.TypeKinesis, Fidelity: graph.FidelityReal,
				Resource: &graph.Resource{StreamName: "events"},
			},
			wantErr: false,
		},
		{
			name: "ssm requires both fields together",
			dep: graph.Dependency{
				ID: "param", Type: graph.TypeSSMParam, Fidelity: graph.FidelityReal,
				Resource: &graph.Resource{ParameterName: "/svc/param"},
			},
			wantErr: true,
		},
		{
			name: "secrets manager valid",
			dep: graph.Dependency{
				ID: "secret", Type: graph.TypeSecretsMgr, Fidelity: graph.FidelityReal,
				Resource: &graph.Resource{SecretName: "secret", SecretValueEnv: "SECRET_VALUE"},
			},
			wantErr: false,
		},
		{
			name: "lambda all-or-nothing: partial rejected",
			dep: graph.Dependency{
				ID: "fn", Type: graph.TypeLambda, Fidelity: graph.FidelityReal,
				Resource: &graph.Resource{Runtime: "nodejs20.x", Handler: "index.handler"},
			},
			wantErr: true,
		},
		{
			name: "lambda all-or-nothing: none is valid (register-yourself contract)",
			dep: graph.Dependency{
				ID: "fn", Type: graph.TypeLambda, Fidelity: graph.FidelityReal,
				Resource: &graph.Resource{},
			},
			wantErr: false,
		},
		{
			name: "lambda valid, all three set",
			dep: graph.Dependency{
				ID: "fn", Type: graph.TypeLambda, Fidelity: graph.FidelityReal,
				Resource: &graph.Resource{Runtime: "nodejs20.x", Handler: "index.handler", ZipFile: "dist/fn.zip"},
			},
			wantErr: false,
		},
		{
			name:    "nil resource is always valid",
			dep:     graph.Dependency{ID: "db", Type: graph.TypePostgres, Fidelity: graph.FidelityReal},
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := &graph.Graph{Dependencies: []graph.Dependency{tt.dep}}
			err := validateGraphSchema(g)
			if (err != nil) != tt.wantErr {
				t.Errorf("validateGraphSchema() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestValidateGraphSchemaRejectsReservedLocalStackID(t *testing.T) {
	g := &graph.Graph{
		Dependencies: []graph.Dependency{
			{ID: "localstack", Type: graph.TypeS3, Fidelity: graph.FidelityReal, Resource: &graph.Resource{BucketName: "b"}},
		},
	}
	if err := validateGraphSchema(g); err == nil {
		t.Fatal("validateGraphSchema() error = nil, want error for reserved id \"localstack\"")
	}
}
