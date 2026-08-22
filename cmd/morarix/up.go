package main

import (
	"context"
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/morarixhq/morarix/internal/graph"
	"github.com/morarixhq/morarix/internal/provisioning"
	"github.com/morarixhq/morarix/internal/resources"
	"github.com/morarixhq/morarix/internal/resources/resourcers"
	"github.com/morarixhq/morarix/internal/seed"
	"github.com/morarixhq/morarix/internal/seed/seeders"
	"github.com/morarixhq/morarix/internal/validation"
	"github.com/morarixhq/morarix/internal/validation/checkers"
)

func newUpCmd() *cobra.Command {
	var fresh bool
	cmd := &cobra.Command{
		Use:   "up [path]",
		Short: "Provision and validate the environment from morarix.graph.json",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runUp(pathArg(args), fresh)
		},
	}
	cmd.Flags().BoolVar(&fresh, "fresh", false, "force an isolated, freshly-provisioned environment even if service.reuse is set in morarix.graph.json")
	return cmd
}

// newValidationEngine returns a validation.Engine with every concrete
// Checker Morarix currently ships registered.
func newValidationEngine() *validation.Engine {
	e := validation.NewEngine()
	e.Register(&checkers.PostgresChecker{})
	e.Register(&checkers.MySQLChecker{})
	e.Register(&checkers.RedisChecker{})
	e.Register(&checkers.KafkaChecker{})
	e.Register(&checkers.RESTChecker{})
	e.Register(&checkers.LambdaChecker{})
	for _, c := range checkers.LocalStackCheckers() {
		e.Register(c)
	}
	return e
}

// newSeedEngine returns a seed.Engine with every concrete Seeder Morarix
// currently ships registered — the SQL-capable types only (Postgres,
// MySQL); see validateGraphSchema for the corresponding restriction on
// seed_files.
func newSeedEngine() *seed.Engine {
	e := seed.NewEngine()
	e.Register(&seeders.PostgresSeeder{})
	e.Register(&seeders.MySQLSeeder{})
	return e
}

// newResourcesEngine returns a resources.Engine with every concrete
// Resourcer Morarix currently ships registered — one per LocalStack-backed
// DependencyType that supports declarative resource creation.
func newResourcesEngine() *resources.Engine {
	e := resources.NewEngine()
	e.Register(&resourcers.S3Resourcer{})
	e.Register(&resourcers.SQSResourcer{})
	e.Register(&resourcers.SNSResourcer{})
	e.Register(&resourcers.DynamoDBResourcer{})
	e.Register(&resourcers.KinesisResourcer{})
	e.Register(&resourcers.SSMResourcer{})
	e.Register(&resourcers.SecretsManagerResourcer{})
	e.Register(&resourcers.LambdaResourcer{})
	return e
}

// runUp implements `morarix up [path]` — load the already-authored
// morarix.graph.json, validate it against the schema, provision, validate,
// print summary. There is no discovery step — the graph must already
// exist via `morarix init` or `morarix import compose`.
//
// fresh forces an isolated run even if service.reuse is set — the escape
// hatch CI (or anyone wanting a guaranteed clean slate) should always use.
func runUp(servicePath string, fresh bool) error {
	absPath, err := resolveAbs(servicePath)
	if err != nil {
		return err
	}

	g, err := graph.Load(absPath)
	if err != nil {
		return fmt.Errorf("no %s found in %s — run `morarix init` or `morarix import compose` first: %w", graph.FileName, absPath, err)
	}

	if err := validateGraphSchema(g); err != nil {
		return fmt.Errorf("%s is invalid: %w", graph.FileName, err)
	}

	fmt.Printf("morarix: loaded %d dependencies for %q\n", len(g.Dependencies), g.Service.Name)
	for _, d := range g.Dependencies {
		fmt.Printf("  - %-20s %-14s fidelity=%s\n", d.ID, d.Type, d.Fidelity)
	}

	ctx := context.Background()
	requestReuse := g.Service.Reuse && !fresh

	provEngine := provisioning.NewEngine()
	plan, err := provEngine.Provision(ctx, g, absPath, requestReuse)
	if err != nil {
		var conflict *provisioning.ErrEnvironmentConflict
		if errors.As(err, &conflict) {
			return fmt.Errorf("provisioning: %w", conflict)
		}
		return fmt.Errorf("provisioning: %w", err)
	}

	if plan.Reused {
		fmt.Printf("\nmorarix: reusing existing environment (run_id=%s, mode=%s) — skipping provisioning and seeding\n", plan.RunID, plan.Mode)
	}

	valEngine := newValidationEngine()
	results, err := valEngine.Validate(ctx, plan)
	if err != nil {
		fmt.Println("\nmorarix: environment is not healthy:")
		for _, r := range results {
			if r.Diagnostic != "" {
				fmt.Printf("  - %s: %s (%s)\n", r.DependencyID, r.Health, r.Diagnostic)
			}
		}
		if plan.ComposeFile != "" {
			fmt.Printf("morarix: containers are still running (run_id=%s) — inspect with `morarix logs`, tear down with `morarix down`\n", plan.RunID)
		}
		return fmt.Errorf("validation failed, %s was not written: %w", graph.ConnectionsFileName, err)
	}

	if !plan.Reused {
		resourcesEngine := newResourcesEngine()
		if err := resourcesEngine.Create(ctx, absPath, plan); err != nil {
			fmt.Printf("\nmorarix: creating AWS resources failed: %v\n", err)
			if plan.ComposeFile != "" {
				fmt.Printf("morarix: containers are still running (run_id=%s) — inspect with `morarix logs`, tear down with `morarix down`\n", plan.RunID)
			}
			return fmt.Errorf("resource creation failed, %s was not written: %w", graph.ConnectionsFileName, err)
		}

		seedEngine := newSeedEngine()
		if err := seedEngine.Seed(ctx, absPath, plan); err != nil {
			fmt.Printf("\nmorarix: seeding failed: %v\n", err)
			if plan.ComposeFile != "" {
				fmt.Printf("morarix: containers are still running (run_id=%s) — inspect with `morarix logs`, tear down with `morarix down`\n", plan.RunID)
			}
			return fmt.Errorf("seeding failed, %s was not written: %w", graph.ConnectionsFileName, err)
		}
	}

	cf := validation.ToConnectionsFile(plan.RunID, plan, results)
	if err := cf.Save(absPath); err != nil {
		return fmt.Errorf("saving %s: %w", graph.ConnectionsFileName, err)
	}
	if err := cf.SaveEnvFile(absPath); err != nil {
		return fmt.Errorf("saving %s: %w", graph.EnvFileName, err)
	}

	fmt.Printf("\nmorarix: environment ready (run_id=%s, mode=%s) — %s and %s written\n", plan.RunID, plan.Mode, graph.ConnectionsFileName, graph.EnvFileName)
	return nil
}

// validateGraphSchema checks the loaded graph's required fields before
// Provisioning ever sees it: every dependency has a non-empty type, and
// fidelity is one of the three valid values.
func validateGraphSchema(g *graph.Graph) error {
	for _, d := range g.Dependencies {
		if d.ID == "" {
			return fmt.Errorf("dependency has empty id")
		}
		if d.Type == "" {
			return fmt.Errorf("dependency %q: type is required", d.ID)
		}
		switch d.Fidelity {
		case graph.FidelityReal, graph.FidelityStub:
		case graph.FidelityStaging:
			if d.StagingEndpoint == "" {
				return fmt.Errorf("dependency %q: fidelity:staging requires staging_endpoint", d.ID)
			}
		default:
			return fmt.Errorf("dependency %q: fidelity must be one of real|stub|staging, got %q", d.ID, d.Fidelity)
		}
		if len(d.SeedFiles) > 0 {
			if d.Fidelity != graph.FidelityReal {
				return fmt.Errorf("dependency %q: seed_files is only supported for fidelity:real, got %q", d.ID, d.Fidelity)
			}
			if d.Type != graph.TypePostgres && d.Type != graph.TypeMySQL {
				return fmt.Errorf("dependency %q: seed_files is only supported for type postgres or mysql, got %q", d.ID, d.Type)
			}
		}
		if d.MappingsDir != "" {
			if d.Fidelity != graph.FidelityReal {
				return fmt.Errorf("dependency %q: mappings_dir is only supported for fidelity:real, got %q", d.ID, d.Fidelity)
			}
			if d.Type != graph.TypeRESTAPI {
				return fmt.Errorf("dependency %q: mappings_dir is only supported for type rest-api, got %q", d.ID, d.Type)
			}
		}
		if d.ID == "localstack" {
			return fmt.Errorf("dependency %q: \"localstack\" is a reserved id, used internally for the shared LocalStack container", d.ID)
		}
		if err := validateResource(d); err != nil {
			return err
		}
	}
	return nil
}

// resourceFieldsByType lists which graph.Resource fields (by their
// morarix.graph.json name) are meaningful for each resource-creating
// DependencyType — the single source of truth validateResource uses to
// reject fields that leaked in from the wrong type.
var resourceFieldsByType = map[graph.DependencyType][]string{
	graph.TypeS3:         {"bucket_name"},
	graph.TypeSQS:        {"queue_name"},
	graph.TypeSNS:        {"topic_name"},
	graph.TypeDynamoDB:   {"table_name", "partition_key", "sort_key"},
	graph.TypeKinesis:    {"stream_name", "shard_count"},
	graph.TypeSSMParam:   {"parameter_name", "parameter_value_env"},
	graph.TypeSecretsMgr: {"secret_name", "secret_value_env"},
	graph.TypeLambda:     {"runtime", "handler", "zip_file", "environment"},
}

// validateResource checks a dependency's resource block (if any) against
// its declared type — mirrors the SeedFiles/MappingsDir checks above.
// Only the field(s) matching the dependency's Type may be set, and
// fields with a required companion must be set together, never partial.
func validateResource(d graph.Dependency) error {
	r := d.Resource
	if r == nil {
		return nil
	}
	if d.Fidelity != graph.FidelityReal {
		return fmt.Errorf("dependency %q: resource is only supported for fidelity:real, got %q", d.ID, d.Fidelity)
	}

	present := map[string]bool{
		"bucket_name":         r.BucketName != "",
		"queue_name":          r.QueueName != "",
		"topic_name":          r.TopicName != "",
		"table_name":          r.TableName != "",
		"partition_key":       r.PartitionKey != "",
		"sort_key":            r.SortKey != "",
		"stream_name":         r.StreamName != "",
		"shard_count":         r.ShardCount != 0,
		"parameter_name":      r.ParameterName != "",
		"parameter_value_env": r.ParameterValueEnv != "",
		"secret_name":         r.SecretName != "",
		"secret_value_env":    r.SecretValueEnv != "",
		"runtime":             r.Runtime != "",
		"handler":             r.Handler != "",
		"zip_file":            r.ZipFile != "",
		"environment":         len(r.Environment) > 0,
	}

	allowedFields, ok := resourceFieldsByType[d.Type]
	if !ok {
		return fmt.Errorf("dependency %q: resource is not supported for type %q", d.ID, d.Type)
	}
	allowed := make(map[string]bool, len(allowedFields))
	for _, f := range allowedFields {
		allowed[f] = true
	}
	for name, isSet := range present {
		if isSet && !allowed[name] {
			return fmt.Errorf("dependency %q: resource.%s is not supported for type %s", d.ID, name, d.Type)
		}
	}

	switch d.Type {
	case graph.TypeS3:
		if !present["bucket_name"] {
			return fmt.Errorf("dependency %q: resource.bucket_name is required for type s3", d.ID)
		}
	case graph.TypeSQS:
		if !present["queue_name"] {
			return fmt.Errorf("dependency %q: resource.queue_name is required for type sqs", d.ID)
		}
	case graph.TypeSNS:
		if !present["topic_name"] {
			return fmt.Errorf("dependency %q: resource.topic_name is required for type sns", d.ID)
		}
	case graph.TypeDynamoDB:
		if !present["table_name"] || !present["partition_key"] {
			return fmt.Errorf("dependency %q: resource.table_name and resource.partition_key are required together for type dynamodb", d.ID)
		}
	case graph.TypeKinesis:
		if !present["stream_name"] {
			return fmt.Errorf("dependency %q: resource.stream_name is required for type kinesis", d.ID)
		}
	case graph.TypeSSMParam:
		if !present["parameter_name"] || !present["parameter_value_env"] {
			return fmt.Errorf("dependency %q: resource.parameter_name and resource.parameter_value_env are required together for type ssm-parameter-store", d.ID)
		}
	case graph.TypeSecretsMgr:
		if !present["secret_name"] || !present["secret_value_env"] {
			return fmt.Errorf("dependency %q: resource.secret_name and resource.secret_value_env are required together for type secrets-manager", d.ID)
		}
	case graph.TypeLambda:
		if present["runtime"] || present["handler"] || present["zip_file"] {
			if !present["runtime"] || !present["handler"] || !present["zip_file"] {
				return fmt.Errorf("dependency %q: resource.runtime, resource.handler, and resource.zip_file are required together for type lambda", d.ID)
			}
		}
	}
	return nil
}
