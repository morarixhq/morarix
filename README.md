# Morarix

[![License](https://img.shields.io/github/license/morarixhq/morarix)](LICENSE)
[![CI](https://github.com/morarixhq/morarix/actions/workflows/ci.yml/badge.svg)](https://github.com/morarixhq/morarix/actions/workflows/ci.yml)
[![Go Report Card](https://goreportcard.com/badge/github.com/morarixhq/morarix)](https://goreportcard.com/report/github.com/morarixhq/morarix)

Bring real, prod-like dependencies — Postgres, Redis, Kafka, and eight AWS
services via LocalStack — to your laptop and CI, so integration and
end-to-end tests run against the real thing every time, without waiting on
a shared staging environment or a cloud deploy.

**The problem this solves:** integration testing today usually means one of
two bad options — mock the dependencies (fast, but proves nothing about
their real behavior), or wait on a shared staging/QA environment (slow, and
one bad deploy from any team can take it down for everyone queued behind
it). Morarix removes that dependency entirely. Declare what your service
needs once, in a small git-committed graph, and get a real, isolated
environment on your own machine or in CI in the time it takes containers to
report healthy — no shared environment to wait for, queue behind, or get
blocked by when someone else breaks it. `seed_files` means every run starts
from known, valid data too, not whatever state a shared environment happens
to be in today. That's manual environment setup and "is staging even up
right now" time that goes back into shipping.

```
morarix init                # scaffold morarix.graph.json
morarix import compose      # or: convert an existing docker-compose.yml
morarix up                  # provision + validate — real Postgres, Redis, S3... on localhost
```

Then run your existing test suite, completely unmodified, against those
real dependencies — locally and in CI, with the exact same commands. See
[why Morarix](https://github.com/morarixhq/morarix-docs/blob/main/concepts/why-morarix.md)
for the full case, including the environment-drift problem this solves
along the way.

## Install

**Via Go** (requires Go 1.22+):

```
go install github.com/morarixhq/morarix/cmd/morarix@latest
```

**Via prebuilt binary** — no Go toolchain needed. Grab the archive for your
OS/arch from the [latest release](https://github.com/morarixhq/morarix/releases/latest);
`<version>` is the release tag (e.g. `0.1.0`).

macOS / Linux:

```
curl -LO https://github.com/morarixhq/morarix/releases/download/v<version>/morarix_<version>_<os>_<arch>.tar.gz
tar xzf morarix_<version>_<os>_<arch>.tar.gz
sudo mv morarix /usr/local/bin/
morarix --version
```

`<os>` is `darwin` (macOS) or `linux`; `<arch>` is `amd64` or `arm64`
(`arm64` covers Apple Silicon).

Windows (PowerShell):

```
Invoke-WebRequest https://github.com/morarixhq/morarix/releases/download/v<version>/morarix_<version>_windows_<arch>.zip -OutFile morarix.zip
Expand-Archive morarix.zip -DestinationPath .
Move-Item .\morarix.exe C:\Windows\System32\morarix.exe   # or anywhere already on PATH
morarix --version
```

`<arch>` is `amd64` or `arm64`.

Every archive is checksummed — `checksums.txt` is attached to the same
release.

## Quickstart

This is a real, unedited transcript — `cd` into
[go-postgres](https://github.com/morarixhq/morarix-examples/tree/main/go-postgres)
from `morarix-examples` and run:

```
$ morarix up
morarix: loaded 1 dependencies for "go-postgres"
  - db                   postgres       fidelity=real

morarix: environment ready (run_id=morarix-d43d3e2ca531-1785932413, mode=isolated) — morarix.connections.json and .env.morarix written

$ go test ./...
ok      github.com/morarix/examples/go-postgres        (2 tests passed)

$ morarix down
morarix: environment torn down (was: isolated)
```

No mocks, no compose file in the example repo, no manual container
wrangling — `main_test.go` and `api_test.go` ran against the real Postgres
container `morarix up` just provisioned. A recorded GIF of this same flow
is in progress — see [`demo/`](demo/) if you want to record one yourself
in the meantime.

## How this differs from what you're probably already using

- **vs. `docker-compose` by hand** — compose has no fidelity concept (every
  service is either `real` or entirely absent — no `stub`/`staging`), no
  per-type health checks (`depends_on` isn't the same as "Postgres will
  actually accept a connection"), and nothing stops the compose file and
  your CI YAML from silently drifting apart over time. Morarix is one
  declared graph, read everywhere the service runs.
- **vs. [Testcontainers](https://testcontainers.com/)** — Testcontainers is
  a library embedded in your test code, per language, with its own API to
  learn per dependency type. Morarix is a CLI: one graph, one `morarix up`,
  zero test-code changes, and the same environment definition is shared
  across every language in a polyglot org instead of re-implemented
  per-service, per-language.
- **vs. Tilt / Skaffold / Garden and similar** — those solve a different,
  larger problem: your whole app's live-reload dev loop, usually against a
  Kubernetes cluster, often building and deploying your app itself. Morarix
  deliberately doesn't touch your app — it only provisions the dependencies
  around it, so your app keeps running exactly the way you already run it
  locally.

**Status:** `init`, `import compose`, `up`, `down`, `status`, `logs`,
`explain`, and `doctor` are all functional, with fidelity-aware dispatch
(`real`/`stub`/`staging`) driving real Docker Compose orchestration,
concrete health checkers (Postgres, MySQL, Redis, Kafka, REST, LocalStack,
Lambda), and optional schema/seed-data provisioning (`seed_files`) for
Postgres/MySQL. Verified end-to-end against a live Docker daemon, including
six runnable examples — Go, Node, TypeScript, Java, .NET, and Python — in
[morarix-examples](https://github.com/morarixhq/morarix-examples). See
`CLAUDE.md` for the project's working conventions if you're using Claude
Code.

## License
Apache 2.0 — see [LICENSE](LICENSE).
