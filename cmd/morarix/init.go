package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/AlecAivazis/survey/v2"
	"github.com/spf13/cobra"

	"github.com/morarixhq/morarix/internal/graph"
	"github.com/morarixhq/morarix/internal/graphauth"
)

func newInitCmd() *cobra.Command {
	var nonInteractive bool
	cmd := &cobra.Command{
		Use:   "init [path]",
		Short: "Guided, one-time setup of morarix.graph.json",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runInit(pathArg(args), nonInteractive)
		},
	}
	cmd.Flags().BoolVarP(&nonInteractive, "yes", "y", false,
		"accept every detected default without prompting (for scripted/batch onboarding)")
	return cmd
}

// knownTypeChoices are the dependency types the guided flow can ask about
// directly when no compose file is found to detect from.
var knownTypeChoices = []struct {
	Type  graph.DependencyType
	Label string
}{
	{graph.TypePostgres, "Postgres"},
	{graph.TypeMySQL, "MySQL"},
	{graph.TypeRedis, "Redis"},
	{graph.TypeKafka, "Kafka"},
	{graph.TypeRESTAPI, "REST API stub (WireMock)"},
	{graph.TypeS3, "S3 bucket (LocalStack)"},
	{graph.TypeSQS, "SQS queue (LocalStack)"},
	{graph.TypeSNS, "SNS topic (LocalStack)"},
	{graph.TypeDynamoDB, "DynamoDB table (LocalStack)"},
	{graph.TypeKinesis, "Kinesis stream (LocalStack)"},
	{graph.TypeSecretsMgr, "Secrets Manager secret (LocalStack)"},
	{graph.TypeSSMParam, "SSM parameter (LocalStack)"},
	{graph.TypeLambda, "Lambda function (LocalStack, zip-based)"},
}

// runInit implements `morarix init [path]` — a guided, one-time flow that
// gets an engineer to a fully-working `morarix up` with no further manual
// graph editing: it detects an existing compose file, SQL seed files,
// .env.example env var names, and a WireMock mappings folder, only asking
// for what genuinely can't be inferred (mainly fidelity). Refuses to
// overwrite an existing graph.
func runInit(servicePath string, nonInteractive bool) error {
	absPath, err := resolveAbs(servicePath)
	if err != nil {
		return err
	}

	graphPath := graph.Path(absPath)
	if _, err := os.Stat(graphPath); err == nil {
		return fmt.Errorf("%s already exists — remove it first if you want to re-init", graphPath)
	}

	if marker, found := graphauth.DetectMonorepoMarker(absPath); found {
		fmt.Printf("morarix: %s found here — this looks like a workspace root, not a single service's directory.\n", marker)
		fmt.Println("morarix: run `morarix init` inside the specific service's subdirectory instead.")
	}

	g := graph.New(graph.Service{
		Name:     filepath.Base(absPath),
		RepoPath: absPath,
	}, version)

	composeDeps, err := graphauth.DetectCompose(absPath)
	if err != nil {
		return fmt.Errorf("scanning for a compose file: %w", err)
	}

	if len(composeDeps) > 0 {
		fmt.Printf("morarix: found an existing compose file — detected %d dependency(ies):\n", len(composeDeps))
		for _, d := range composeDeps {
			fmt.Printf("  - %-20s %-14s image=%s:%s\n", d.ID, d.Type, d.Image, d.Version)
		}
		use := nonInteractive
		if !nonInteractive {
			if err := survey.AskOne(&survey.Confirm{
				Message: "Use these as the starting point for morarix.graph.json?",
				Default: true,
			}, &use); err != nil {
				return err
			}
		}
		if use {
			for _, d := range composeDeps {
				d.Source = graph.SourceManual
				if err := applyFidelity(&d, nonInteractive); err != nil {
					return err
				}
				g.UpsertDependency(d)
			}
		}
	}

	if len(g.Dependencies) == 0 {
		if nonInteractive {
			return fmt.Errorf("no compose file found and --yes was set — nothing to onboard non-interactively; run without --yes to answer a few questions, or add a docker-compose.yml first")
		}
		if err := askDependenciesFromScratch(g, absPath); err != nil {
			return err
		}
	}

	if len(g.Dependencies) == 0 {
		fmt.Println("morarix: no dependencies declared — writing an empty graph. Add entries by hand, or re-run `morarix init` after removing morarix.graph.json.")
	}

	detectSeedFilesStep(g, absPath, nonInteractive)
	detectEnvHintsStep(g, absPath, nonInteractive)
	if err := detectMappingsStep(g, absPath, nonInteractive); err != nil {
		return err
	}
	if err := reuseStep(g, nonInteractive); err != nil {
		return err
	}

	if err := g.Save(absPath); err != nil {
		return fmt.Errorf("writing %s: %w", graph.FileName, err)
	}

	fmt.Printf("\nmorarix: wrote %s with %d dependency(ies) — run `morarix up`, nothing else to edit\n", graph.FileName, len(g.Dependencies))
	for _, d := range g.Dependencies {
		fmt.Printf("  - %-20s %-14s fidelity=%s\n", d.ID, d.Type, d.Fidelity)
	}
	if g.Service.Reuse {
		fmt.Println("morarix: reuse mode enabled — `morarix up` will reuse healthy, unchanged containers; use `morarix up --fresh` to force isolation")
	}
	return nil
}

// applyFidelity fills in a dependency's Fidelity (and StagingEndpoint, if
// applicable) — the one field a compose file or a from-scratch answer
// can't supply on its own. In non-interactive mode it accepts the
// dependency's current value or defaults to "real".
func applyFidelity(d *graph.Dependency, nonInteractive bool) error {
	def := string(d.Fidelity)
	if def == "" {
		def = string(graph.FidelityReal)
	}
	if nonInteractive {
		d.Fidelity = graph.Fidelity(def)
		return nil
	}
	var choice string
	if err := survey.AskOne(&survey.Select{
		Message: fmt.Sprintf("Fidelity for %q?", d.ID),
		Options: []string{"real", "stub", "staging"},
		Default: def,
	}, &choice); err != nil {
		return err
	}
	d.Fidelity = graph.Fidelity(choice)
	if d.Fidelity == graph.FidelityStaging {
		return survey.AskOne(&survey.Input{
			Message: fmt.Sprintf("Staging endpoint for %q (host:port or URL)?", d.ID),
		}, &d.StagingEndpoint, survey.WithValidator(survey.Required))
	}
	return nil
}

// askDependenciesFromScratch is the fallback flow when no compose file
// was found (or its detected dependencies were declined) — a short
// multi-select of known types, then a couple of questions per selection.
func askDependenciesFromScratch(g *graph.Graph, servicePath string) error {
	options := make([]string, len(knownTypeChoices))
	for i, c := range knownTypeChoices {
		options[i] = c.Label
	}
	var picked []string
	if err := survey.AskOne(&survey.MultiSelect{
		Message: "What dependencies does this service need?",
		Options: options,
	}, &picked); err != nil {
		return err
	}
	for _, label := range picked {
		for _, c := range knownTypeChoices {
			if c.Label != label {
				continue
			}
			d, err := askNewDependency(c.Type, servicePath)
			if err != nil {
				return err
			}
			g.UpsertDependency(d)
		}
	}
	return nil
}

func askNewDependency(t graph.DependencyType, servicePath string) (graph.Dependency, error) {
	d := graph.Dependency{Type: t, Source: graph.SourceManual}

	if err := survey.AskOne(&survey.Input{
		Message: fmt.Sprintf("ID for this %s dependency?", t),
		Default: string(t),
	}, &d.ID); err != nil {
		return d, err
	}

	var envVars string
	if err := survey.AskOne(&survey.Input{
		Message: fmt.Sprintf("Env var name(s) %q needs (comma-separated, blank if none)?", d.ID),
	}, &envVars); err != nil {
		return d, err
	}
	for _, v := range strings.Split(envVars, ",") {
		if v = strings.TrimSpace(v); v != "" {
			d.RequiredEnvVars = append(d.RequiredEnvVars, v)
		}
	}

	if err := applyFidelity(&d, false); err != nil {
		return d, err
	}
	if err := askResourceFields(&d, servicePath); err != nil {
		return d, err
	}
	return d, nil
}

// resourceTypeLabels names the thing being auto-created, for the
// "auto-create this for me?" confirm prompt in askResourceFields.
var resourceTypeLabels = map[graph.DependencyType]string{
	graph.TypeS3:         "an S3 bucket",
	graph.TypeSQS:        "an SQS queue",
	graph.TypeSNS:        "an SNS topic",
	graph.TypeDynamoDB:   "a DynamoDB table",
	graph.TypeKinesis:    "a Kinesis stream",
	graph.TypeSSMParam:   "an SSM parameter",
	graph.TypeSecretsMgr: "a Secrets Manager secret",
	graph.TypeLambda:     "a Lambda function",
}

// askResourceFields optionally collects the fields needed to auto-create
// this dependency's AWS resource (bucket/queue/table/etc.), or register
// its Lambda function, once `morarix up` confirms the container healthy.
// Skipped for fidelity other than real, or types with no resource-creation
// support — declining leaves Resource nil, meaning Morarix only enables
// the service and the engineer creates the resource themselves, exactly
// like before this feature existed.
func askResourceFields(d *graph.Dependency, servicePath string) error {
	if d.Fidelity != graph.FidelityReal {
		return nil
	}
	label, ok := resourceTypeLabels[d.Type]
	if !ok {
		return nil
	}

	create := true
	if err := survey.AskOne(&survey.Confirm{
		Message: fmt.Sprintf("Auto-create %s for %q when `morarix up` runs (instead of creating it yourself)?", label, d.ID),
		Default: true,
	}, &create); err != nil {
		return err
	}
	if !create {
		return nil
	}

	r := &graph.Resource{}
	switch d.Type {
	case graph.TypeS3:
		if err := survey.AskOne(&survey.Input{Message: "Bucket name?", Default: d.ID}, &r.BucketName); err != nil {
			return err
		}
	case graph.TypeSQS:
		if err := survey.AskOne(&survey.Input{Message: "Queue name?", Default: d.ID}, &r.QueueName); err != nil {
			return err
		}
	case graph.TypeSNS:
		if err := survey.AskOne(&survey.Input{Message: "Topic name?", Default: d.ID}, &r.TopicName); err != nil {
			return err
		}
	case graph.TypeDynamoDB:
		if err := survey.AskOne(&survey.Input{Message: "Table name?", Default: d.ID}, &r.TableName); err != nil {
			return err
		}
		if err := survey.AskOne(&survey.Input{Message: "Partition key attribute name?"}, &r.PartitionKey, survey.WithValidator(survey.Required)); err != nil {
			return err
		}
		if err := survey.AskOne(&survey.Input{Message: "Sort key attribute name (blank if none)?"}, &r.SortKey); err != nil {
			return err
		}
	case graph.TypeKinesis:
		if err := survey.AskOne(&survey.Input{Message: "Stream name?", Default: d.ID}, &r.StreamName); err != nil {
			return err
		}
		shards := "1"
		if err := survey.AskOne(&survey.Input{Message: "Shard count?", Default: shards}, &shards); err != nil {
			return err
		}
		if n, err := strconv.Atoi(strings.TrimSpace(shards)); err == nil && n > 0 {
			r.ShardCount = n
		}
	case graph.TypeSSMParam:
		if err := survey.AskOne(&survey.Input{Message: "Parameter name?", Default: "/" + d.ID}, &r.ParameterName); err != nil {
			return err
		}
		if err := survey.AskOne(&survey.Input{
			Message: "Env var on your machine that holds the parameter's value?",
		}, &r.ParameterValueEnv, survey.WithValidator(survey.Required)); err != nil {
			return err
		}
	case graph.TypeSecretsMgr:
		if err := survey.AskOne(&survey.Input{Message: "Secret name?", Default: d.ID}, &r.SecretName); err != nil {
			return err
		}
		if err := survey.AskOne(&survey.Input{
			Message: "Env var on your machine that holds the secret's value?",
		}, &r.SecretValueEnv, survey.WithValidator(survey.Required)); err != nil {
			return err
		}
	case graph.TypeLambda:
		if err := survey.AskOne(&survey.Select{
			Message: "Runtime?",
			Options: []string{"nodejs18.x", "nodejs20.x", "python3.11", "python3.12", "go1.x", "provided.al2"},
		}, &r.Runtime); err != nil {
			return err
		}
		if err := survey.AskOne(&survey.Input{Message: "Handler?"}, &r.Handler, survey.WithValidator(survey.Required)); err != nil {
			return err
		}
		zipDefault := ""
		if detected := detectLambdaZip(servicePath); len(detected) == 1 {
			zipDefault = detected[0]
			fmt.Printf("morarix: found a build artifact — defaulting zip_file to %s\n", zipDefault)
		}
		if err := survey.AskOne(&survey.Input{
			Message: "Path to the built zip (relative to this directory)?",
			Default: zipDefault,
		}, &r.ZipFile, survey.WithValidator(survey.Required)); err != nil {
			return err
		}
	}

	d.Resource = r
	return nil
}

// detectLambdaZip looks for build-output zips in a couple of conventional
// locations before falling back to asking — mirrors detectMappingsStep's
// "detect first, ask only if ambiguous/missing" pattern.
func detectLambdaZip(servicePath string) []string {
	var found []string
	for _, pattern := range []string{"dist/*.zip", "build/*.zip", ".aws-sam/build/*/*.zip"} {
		matches, err := filepath.Glob(filepath.Join(servicePath, pattern))
		if err != nil {
			continue
		}
		for _, m := range matches {
			if rel, err := filepath.Rel(servicePath, m); err == nil {
				found = append(found, rel)
			}
		}
	}
	return found
}

// detectSeedFilesStep wires detected SQL seed files into the single
// Postgres/MySQL fidelity:real dependency, if there's exactly one —
// ambiguous with more than one, so it leaves those for a manual edit
// rather than guessing which dependency they belong to.
func detectSeedFilesStep(g *graph.Graph, absPath string, nonInteractive bool) {
	files := detectSeedFiles(absPath)
	if len(files) == 0 {
		return
	}
	var sqlDeps []int
	for i, d := range g.Dependencies {
		if d.Fidelity == graph.FidelityReal && (d.Type == graph.TypePostgres || d.Type == graph.TypeMySQL) {
			sqlDeps = append(sqlDeps, i)
		}
	}
	if len(sqlDeps) != 1 {
		if len(sqlDeps) > 1 {
			fmt.Printf("morarix: found %d SQL seed file(s) but more than one Postgres/MySQL dependency — add seed_files by hand to whichever needs them\n", len(files))
		}
		return
	}
	idx := sqlDeps[0]
	selected := files
	if !nonInteractive {
		if err := survey.AskOne(&survey.MultiSelect{
			Message: fmt.Sprintf("Found SQL seed file(s) for %q — which should morarix apply, in order, on `morarix up`?", g.Dependencies[idx].ID),
			Options: files,
			Default: files,
		}, &selected); err != nil {
			return
		}
	}
	g.Dependencies[idx].SeedFiles = selected
}

// detectEnvHintsStep merges .env.example/.env.sample var names into the
// single dependency's required_env_vars, if there's exactly one
// dependency — with more than one it's ambiguous which dependency each
// name belongs to, so it's surfaced as an FYI instead of guessed at.
func detectEnvHintsStep(g *graph.Graph, absPath string, nonInteractive bool) {
	names := detectEnvVarNames(absPath)
	if len(names) == 0 {
		return
	}
	if len(g.Dependencies) != 1 {
		fmt.Printf("morarix: found env var names in .env.example (%s) but multiple dependencies exist — add required_env_vars by hand per dependency\n", strings.Join(names, ", "))
		return
	}
	dep := &g.Dependencies[0]
	var toAdd []string
	for _, n := range names {
		if !slices.Contains(dep.RequiredEnvVars, n) {
			toAdd = append(toAdd, n)
		}
	}
	if len(toAdd) == 0 {
		return
	}
	selected := toAdd
	if !nonInteractive {
		if err := survey.AskOne(&survey.MultiSelect{
			Message: fmt.Sprintf("Found env var names in .env.example — which does %q need?", dep.ID),
			Options: toAdd,
			Default: toAdd,
		}, &selected); err != nil {
			return
		}
	}
	dep.RequiredEnvVars = append(dep.RequiredEnvVars, selected...)
}

// detectMappingsStep wires up a WireMock mappings folder for the first
// fidelity:real rest-api dependency, detecting an existing folder or
// offering to scaffold one.
func detectMappingsStep(g *graph.Graph, absPath string, nonInteractive bool) error {
	idx := -1
	for i, d := range g.Dependencies {
		if d.Type == graph.TypeRESTAPI && d.Fidelity == graph.FidelityReal {
			idx = i
			break
		}
	}
	if idx == -1 {
		return nil
	}

	if hasMappingsDir(absPath) {
		g.Dependencies[idx].MappingsDir = wiremockMappingsDir
		fmt.Printf("morarix: found an existing %s — wiring it up for %q\n", wiremockMappingsDir, g.Dependencies[idx].ID)
		return nil
	}

	scaffold := nonInteractive
	if !nonInteractive {
		if err := survey.AskOne(&survey.Confirm{
			Message: fmt.Sprintf("No %s folder found — scaffold one with a starter mapping for %q?", wiremockMappingsDir, g.Dependencies[idx].ID),
			Default: true,
		}, &scaffold); err != nil {
			return err
		}
	}
	if !scaffold {
		return nil
	}
	if err := scaffoldMappingsDir(absPath); err != nil {
		return fmt.Errorf("scaffolding %s: %w", wiremockMappingsDir, err)
	}
	g.Dependencies[idx].MappingsDir = wiremockMappingsDir
	fmt.Printf("morarix: scaffolded %s with a starter GET /health mapping\n", wiremockMappingsDir)
	return nil
}

// reuseStep asks whether repeated `morarix up` runs against this service
// should reuse already-running, still-healthy containers instead of
// tearing down and recreating them every time (see
// internal/provisioning's shared/isolated modes). Defaults to true
// interactively — the whole point of this flow is a fast local dev loop —
// but to false in --yes/non-interactive mode, since scripted/batch
// onboarding shouldn't silently change `morarix up`'s runtime semantics
// without a human seeing the prompt. CI should always pass `morarix up
// --fresh` regardless of this setting.
func reuseStep(g *graph.Graph, nonInteractive bool) error {
	if nonInteractive {
		g.Service.Reuse = false
		return nil
	}
	return survey.AskOne(&survey.Confirm{
		Message: "Reuse containers across repeated `morarix up` runs during local development (faster iteration, skips reseeding when nothing changed)? CI should still run `morarix up --fresh`.",
		Default: true,
	}, &g.Service.Reuse)
}
