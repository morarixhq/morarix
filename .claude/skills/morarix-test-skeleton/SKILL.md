---
name: morarix-test-skeleton
description: Generate the test-setup skeleton (dotenv/connection bridge + a wired, runnable test file) for a service that already uses Morarix — reads morarix.graph.json, detects the target language/test framework, and closes the "100% manual, zero scaffolding" gap between morarix up and a runnable test. Use when a user asks to scaffold, bootstrap, or set up tests for a Morarix-managed service, or asks how to wire their test framework to morarix.connections.json / .env.morarix.
---

# Morarix test skeleton

This skill closes a specific, measured gap: once `morarix up` succeeds, nothing
in the Morarix CLI itself scaffolds the code that reads `.env.morarix` /
`morarix.connections.json` and turns it into a working test. Engineers write
that bridge by hand today — anywhere from ~8 lines (Node, using the `dotenv`
package) to ~40 lines (Go, which has no stdlib dotenv equivalent). This skill
generates that bridge, plus one runnable-but-empty test file wired to it, so
an engineer's first test compiles and runs against the real provisioned
dependency immediately.

**Scope**: plumbing only. This skill does not write business-logic test
assertions or read the target application's code to infer what to test — that
is a deliberately separate, higher-risk capability (test-case generation),
not part of this skill.

## Ground truth this skill depends on

The env-var naming convention and credential-key rules below are fully
deterministic from `(dependency ID, dependency Type)` alone, as declared in
`morarix.graph.json` — no live environment is required to compute them:

- Every non-stub dependency gets `MORARIX_<ID>_HOST`, `MORARIX_<ID>_PORT`,
  `MORARIX_<ID>_CONNECTION_STRING`, plus `MORARIX_<ID>_<CREDENTIAL_KEY>`
  (uppercased) for each entry in its credentials.
- Credential keys by dependency `type`: `postgres`/`mysql` → `user`,
  `password`, `database`; `redis` → `password`; every other type (`s3`,
  `sqs`, `sns`, `dynamodb`, `kinesis`, `lambda`, `secrets-manager`,
  `ssm-parameter-store`, `rest-api`) → **no credential keys at all** — only
  host/port exist, no `connection_string` either. For these, the bridge must
  build its own endpoint URL from host+port.

If anything here looks inconsistent with the current `morarix.graph.json`
schema, re-check `internal/graph/graph.go` and `internal/graph/connections.go`
in this repo before trusting this document — those are the source of truth,
this is a derived summary.

## Steps

1. **Locate `morarix.graph.json`** in the target directory. If it's absent,
   stop and tell the user to run `morarix init` or `morarix import compose`
   first — never invent a graph or guess at dependencies.

2. **Read `morarix.graph.json` directly.** Extract `service.language` /
   `service.framework` (may be blank) and every dependency's `id`, `type`,
   and `fidelity`. Skip `stub` dependencies entirely — they have no
   provisioned connection info to bridge to.

3. **Cross-check the language from the repo itself**, don't just trust a
   blank or stale `service.language` hint: `go.mod` → Go, `package.json` →
   Node/TypeScript, `requirements.txt`/`pyproject.toml` → Python,
   `pom.xml`/`build.gradle`/`build.gradle.kts` → Java, `*.csproj` → .NET,
   `Gemfile` → Ruby. If the graph's hint and the repo markers disagree, tell
   the user and ask which is correct rather than silently picking one.

4. **Detect the existing test framework from repo conventions already
   present** — never assume a default without checking:
   - Node/TypeScript: look in `package.json` devDependencies for `vitest`,
     `jest`, or `mocha`; if none, use Node's built-in `node:test`.
   - Go: always the standard library `testing` package.
   - Python: `pytest` if present in `requirements*.txt`/`pyproject.toml`,
     else stdlib `unittest`.
   - Java: check `pom.xml`/`build.gradle` for JUnit version (4 vs 5) and
     whether Spring Boot Test is present.
   - .NET: check the `.csproj` for `xunit`, `nunit`, or `mstest` package
     references.
   - Ruby: check `Gemfile` for `rspec` or `minitest`.

5. **For each non-stub dependency, derive its env var names** from ID + Type
   using the rules under "Ground truth" above. Do not guess names — derive
   them mechanically. List them out before generating code, so a mismatch
   is visible before it's baked into a file.

6. **Generate the dotenv/connection bridge**, one small module/file, matching
   the idiom already established by the reference examples in the sibling
   `morarix-examples` repo (`go-postgres`, `node-postgres`, and the richer
   `java-spring-boot`/`dotnet-minimal-api`/`node-typescript`/`python-fastapi`
   examples if present locally) — use whichever example matches the detected
   language as the concrete pattern to follow:
   - **Go**: no stdlib dotenv — emit a `loadDotEnv(path string) error`
     helper reading `.env.morarix` (`KEY=VALUE` lines, skip blank/`#`) via
     `os.Setenv`, called as the first line of `main()` and in each test's
     setup.
   - **Node/TypeScript**: use the `dotenv` package (`npm install dotenv` if
     not already a dependency) — `import 'dotenv/config'` or
     `dotenv.config({ path: '.env.morarix' })` at the top of a small
     config/db module.
   - **Python**: use `python-dotenv` (`pip install python-dotenv` /add to
     `requirements.txt` if missing) — `load_dotenv(".env.morarix")` near the
     top of a config module, before anything reads `os.environ`.
   - **Java**: no ecosystem-standard dotenv for dynamically-generated files —
     emit a small `MorarixEnv` loader that reads `.env.morarix` and calls
     `System.setProperty(key, value)`, invoked as the first line of `main()`;
     read values via `System.getProperty(...)`, not framework config binding.
   - **.NET**: same situation as Java — emit a small `MorarixEnv.Load(path)`
     static helper calling `Environment.SetEnvironmentVariable(key, value)`,
     invoked before `WebApplication.CreateBuilder`/host build.
   - **Ruby**: use the `dotenv` gem if the ecosystem convention is present,
     otherwise a small hand-rolled loader mirroring the Go pattern.
   - For each dependency whose client library parses connection URIs
     natively (`pg`, `ioredis`, `psycopg`, `redis-py`, Jedis-via-URI), prefer
     `MORARIX_<ID>_CONNECTION_STRING` directly. For client libraries that
     don't (Npgsql, StackExchange.Redis, JDBC via `DriverManager`), build the
     connection from the discrete host/port/user/password/database vars
     instead — don't try to hand-parse a URI the client library doesn't
     accept. For dependency types with no connection string at all (s3 and
     the rest), always build the endpoint from host+port explicitly.

7. **Generate one runnable-but-empty test file** wired to the detected
   framework and the new bridge from step 6 — proof the plumbing compiles
   and connects, not business-logic assertions. A minimal connectivity
   check (e.g. a trivial query, a ping, or a `t.Skip("TODO: write your first
   test")` once the connection opens successfully) is enough. Do not invent
   assertions about the target application's behavior — that's out of scope
   for this skill.

8. **Never silently overwrite an existing file.** If a bridge file or test
   file already exists at the target path, stop and ask the user whether to
   overwrite, merge, or pick a different name — mirror `morarix init`'s own
   refuse-to-overwrite behavior for `morarix.graph.json`.

9. **Live-environment interaction is opt-in only:**
   - It's fine to run `morarix status` to check current state — read-only.
   - Ask before running `morarix up` (provisions real Docker containers) or
     `morarix down` (tears them down) — never invoke either without explicit
     confirmation.
   - If the user confirms, offer to actually run the generated test once the
     environment is up, to prove the skeleton works end-to-end.

10. **Report exactly what was generated**: file paths, and for each one,
    which env vars it reads. This lets the engineer review the diff before
    committing, same spirit as `morarix init`'s closing summary.

## What to rely on vs. avoid

- Rely on: `morarix.graph.json` as the primary, always-present source.
  `morarix.connections.json` / `.env.morarix` as a sanity check only when a
  run is currently live (a `morarix status` check first tells you whether
  they'll be current). `morarix status` / `morarix doctor` for live-state
  checks only, never as a data source for generation.
- Avoid: parsing `morarix explain`'s text output (it's a strict re-print of
  `morarix.graph.json` with no extra information). Avoid reading
  `.morarix/run.json` — its own doc comment marks it as internal
  bookkeeping, not a stable contract.
- Never invoke `morarix up` / `morarix down` without explicit user
  confirmation — both have real side effects on the user's machine.
