# Morarix — Project Instructions for Claude Code

## What this project is
Morarix CLI is a Go CLI that manages a declared, engineer-authored dependency
graph for one service, auto-provisions a working local/CI Docker environment
from it, and hands off connection info to whatever test framework the
engineer already uses, in whatever language. Zero YAML hand-written beyond
the graph itself.

The dependency graph (`morarix.graph.json`) is always hand-authored — either
directly, via `morarix init` (scaffolds a template), or via
`morarix import compose` (a deterministic, one-time conversion of an
existing `docker-compose.yml` the engineer already wrote). There is no
automatic dependency discovery or inference anywhere in this codebase.

## Package layout
- `internal/graph` — the `morarix.graph.json` / `morarix.connections.json`
  schema types and read/write logic. `graph.json` is git-committable,
  human-editable, never contains secrets; `connections.json` and
  `.env.morarix` are ephemeral, gitignored, contain live credentials.
- `internal/graphauth` — backs `morarix init` and `morarix import compose`.
  `parsers/compose.go` parses with `gopkg.in/yaml.v3` (a real YAML parse,
  not a line-based scan). `monorepo.go` detects workspace-root markers so
  `morarix init` can warn if it's being run outside a single service's
  subdirectory.
- `internal/provisioning` — translates a graph into a `Plan`/`Binding` set
  and stands up the actual containers by shelling out to the `docker`
  CLI (`docker compose up/down/logs/ps`), not the Docker Go SDK. No image
  builds, ever — every `real` container is a public registry pull; the
  target service under development always runs as a native local process,
  never containerized by Morarix.
- `internal/validation` — health-checks provisioned dependencies and
  writes `connections.json` only when everything required is healthy.
- `internal/seed` — applies a dependency's `seed_files` (ordered `.sql`
  files) once it reports healthy, before `connections.json` is written.
  Only for `fidelity: real` Postgres/MySQL — see the `seed_files` note
  under the schema below.
- `cmd/morarix` — CLI entrypoint and command implementations
  (`init`, `import compose`, `up`, `down`, `status`, `explain`, `logs`,
  `doctor`).

## The `fidelity` concept
Every dependency in the graph has a `fidelity`: `real` (a genuine container
is provisioned and health-checked), `stub` (nothing provisioned — the
engineer's own mocks handle it, health reports `not-applicable` and never
blocks readiness), or `staging` (points at a shared, already-running
endpoint — checked with a lightweight reachability check, not the per-type
health check). This governs what Provisioning and Validation actually do
per dependency, and is the mechanism for CI cost control and for coexisting
with mock-based tests.

## Seed data
A `fidelity: real` Postgres/MySQL dependency may declare `seed_files` — an
ordered list of `.sql` file paths, relative to the service directory.
`morarix up` applies them, in order, right after that dependency reports
healthy and before `connections.json` is written; a seeding failure is
reported and handled exactly like a validation failure (containers stay
up, clear diagnostic, `morarix down` to clean up). Since every
`fidelity: real` container is freshly created per `up`, there is no
idempotency or migration-tracking concern — seeding always starts from an
empty database. `seed_files` is opt-in and rejected by schema validation
for any other fidelity or type; an engineer with their own migration
tooling (Prisma, Flyway, golang-migrate, etc.) simply doesn't declare it
and keeps doing what they already do.

## Current implementation status
Every command is functional, and the full stack has been verified
end-to-end against a live Docker daemon, including six runnable examples
in the sibling `morarix-examples` repo: `go-postgres` and `node-postgres`
(single-dependency, one per onboarding path — `init` from scratch vs.
`import compose`), plus four richer, multi-dependency examples
(`java-spring-boot`, `dotnet-minimal-api`, `node-typescript`,
`python-fastapi`, each Postgres + Redis + S3/LocalStack) covering the
remaining languages in the per-language support table.
- `internal/graph`: real, working read/write.
- `internal/graphauth`: `ImportCompose` is real and wired into
  `morarix import compose`, backed by a real `gopkg.in/yaml.v3` parse.
  Monorepo-marker detection (`monorepo.go`) is real and used by both 
  `init` and `import compose`.
- `cmd/morarix`: built on `cobra`. `init`, `import compose`, `up`, `down`,
  `status`, `logs`, `explain`, `doctor` are all fully functional.
- `internal/provisioning`: fidelity dispatch is real (`stub` skipped,
  `staging` passed through, `real` provisions by shelling out to the
  `docker` CLI — `docker compose up/down/logs/ps` — never the Docker Go
  SDK). Dynamic host ports are allocated per dependency per run via
  `net.Listen` probe-and-close.
- `internal/validation`: the `Checker` interface, per-type timeout/poll-
  interval resolution (`TimeoutFor`/`PollIntervalFor`,
  `defaultTimeouts`/`defaultPollIntervals`), and the fidelity-aware
  dispatch (`validateReal` / `validateStaging`) are all real, with
  concrete checkers registered for Postgres, MySQL, Redis, Kafka, REST,
  LocalStack, and Lambda. Every `Checker.Check` is a poll loop with a
  per-type ceiling — see `internal/validation/checkers/poll.go`.
- Per-dependency overrides: `health_timeout_seconds` /
  `health_poll_interval_seconds` on a `graph.Dependency` let an engineer
  raise a specific dependency's timeout/poll-interval above the per-type
  default (never below the concept of "poll until healthy or deadline") —
  wired end-to-end from `morarix.graph.json` through `provisioning.Binding`
  to `TimeoutFor`/`PollIntervalFor`.
- Important, already-fixed design point: health checks use per-type
  timeouts/poll-intervals, not a single flat timeout — a flat 60s ceiling
  works for Postgres/Redis but breaks LocalStack Lambda, whose cold start
  can exceed 60s (production observation: up to 5 minutes on first
  activation, ~60s once warm — the Lambda default reflects the worst
  case). Every `Checker.Check` must be a poll loop (call the underlying
  check repeatedly until success or `ctx` deadline), never a single-shot
  call — don't regress this. On Windows/WSL2 Docker Desktop specifically,
  the official Postgres image's `initdb`-then-restart cold start measured
  ~60s end to end (slow virtiofs/overlay I/O), well past what's typical on
  native Linux — the Postgres/MySQL default timeout accounts for this.
- `internal/seed`: `Seeder` interface + `Engine`, with concrete seeders for
  Postgres (via `pgx`'s simple query protocol, which runs a multi-statement
  `.sql` file with no statement-splitting needed) and MySQL (via
  `database/sql` with `multiStatements=true` set only on the seeding
  connection). Wired into `morarix up` between validation success and
  writing `connections.json`.
- `internal/graph`, `internal/graphauth`, and other packages have
  `_test.go` files alongside them; `go build ./...`, `go vet ./...`, and
  `go test ./...` are all clean.

## Stack
- Go 1.22+ (toolchain currently 1.25), plus `github.com/spf13/cobra` (CLI),
  `gopkg.in/yaml.v3` (compose parsing), `github.com/jackc/pgx/v5`
  (Postgres), `github.com/go-sql-driver/mysql` (MySQL),
  `github.com/segmentio/kafka-go` (Kafka), and `github.com/aws/aws-sdk-go-v2`
  (LocalStack Lambda checker)
- Docker Compose as the provisioning target (no custom orchestrator, no
  k8s), driven by shelling out to the `docker` CLI, not the Docker Go SDK

## Conventions
- `graph.json` is git-committable, human-editable, never contains secrets or
  live values; every entry has `source: "manual"`
- `connections.json` and `.env.morarix` are ephemeral, gitignored, contain
  live credentials — never write these unless every `real`/`staging`
  dependency is healthy
- No Docker image builds, ever — every `real` container is a public
  registry pull; the target service runs as a native local process
- No AI calls anywhere in this codebase — this governs the Go binary
  itself; a Claude Code Skill living under `.claude/skills/` (companion
  tooling that shells out to the existing CLI and reads its existing JSON
  artifacts, same category as this file) doesn't add an AI call to the
  binary and isn't an exception to this rule

## Build & test
- `go build ./...`
- `go vet ./...`
- `go test ./...`

## Workflow
- Feature branches off `main`, PR per meaningful change
- Before claiming a feature done: `go build ./...` and `go vet ./...` must pass
- Keep git history compact and readable — squash exploratory commits before
  pushing rather than leaving a trail of WIP commits
- This repository is public. Do not add references to internal roadmap,
  future-drop planning, or architecture-decision documents — those live in
  a separate, private repo. If you're unsure whether something belongs here
  or there, ask before committing it.
