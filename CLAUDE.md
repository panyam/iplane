## inference-plane

Reference implementation of the control plane for *Self-Hosted LLM Inference* (Apress, 2026). See [README.md](README.md) for the layout, [ARCHITECTURE.md](ARCHITECTURE.md) for the design, and [RELEASE.md](RELEASE.md) for the branch / tag / cherry-pick workflow. The CLI is in [docs/cli.md](docs/cli.md) and every `IPLANE_*` / provider key is in [docs/env.md](docs/env.md).

## Quick-ref commands

| Command | Purpose |
| --- | --- |
| `make help` | List all targets |
| `make infra-up` / `infra-down` | Obs services only; pair with `cd examples/<demo> && make serve` |
| `make up` / `down` | Full stack incl. controlplane container (`--profile fullstack`) |
| `make test` | Unit tests, no live stack |
| `make smoke` | Go integration tests against a live stack |
| `make build` / `make dist` | `bin/iplane`, or version-stamped `dist/iplane-linux-{amd64,arm64}` |
| `make load` | Synthetic traffic; `MODEL=<exact string>` for a real deployment |
| `make check-names` / `check-pins` / `check-constraints` / `check-series` | Generated names, compose fallbacks vs pins, CP/DP-1, measured Part IV figures |
| `make gen-names` | Regenerate `internal/telemetry/names.go` from `metric-names.yaml` |
| `cd protos && make gen` | Regenerate proto code into `gen/` (run `buf dep update` once after cloning) |
| `hack/*.sh` | Paid-run tooling: capacity sampling, watchdogs, `measure-run`, `deploy-watch`. **Arm the watchdog for the provider before anything can be rented.** See [hack/README.md](hack/README.md) |

## Conventions

- **Generated code is committed** (`gen/`, `internal/telemetry/names.go`). Regen and commit together. No workflow runs `make check-names`, so run it before pushing. Never hand-edit `gen/go/`.
- **Versioned releases map to book parts**: `release/v0.1` (Ch 6) through `release/v0.4` (Ch 13–15). `main` carries `CP_VERSION=dev`, release branches `vX.Y.0`. See [RELEASE.md](RELEASE.md).
- **gRPC is the source of truth.** The gRPC server binds `127.0.0.1:9090` only. Public traffic uses `:8080`, where Connect-RPC and the hand-written OpenAI-compatible handlers sit (grpc-gateway is not used; see `protos/buf.gen.yaml`).
- **Build only what can be tried on real hardware.** See [ROADMAP.md](ROADMAP.md#build-only-what-can-be-tried-on-real-hardware).
- **[CONSTRAINTS.md](CONSTRAINTS.md)** holds rules `make check-constraints` enforces. CP/DP-1: `internal/router/` and `internal/dataplane/` reach control-plane state only through the gRPC client.
- **A read that depends on privileged inputs is a service operation**, even when it writes nothing (#304, #307). See [ARCHITECTURE.md](ARCHITECTURE.md#a-read-that-depends-on-privileged-inputs-is-a-service-operation).
- **Absent is not zero.** A signal nobody could read carries `available=false`. A fabricated zero looks like a measurement and downstream logic acts on it.
- **Publish numbers from a built binary.** `make build` stamps the version and `go run` writes `dev` into the artifact (#347). Part IV figures live in `docs/data/series.yaml`, and `make check-series` re-derives each `measured` one.
- **Check a ticket's premise against the code before building to it**: its acceptance criteria (#342, #343, #350, #352), the roadmap's summary of it, and its dependencies. A closed dependency does not show up on the ticket that needs it (#359, #360).
- **No shell scripts for behavior tests.** Use build-tagged Go tests. Shell is for orchestration.
- **Format only what you touch.** `gofmt -l` flags about 25 existing files, so run `gofmt -w` per file.
- **Default engine is `mock`.** Real inference needs `--profile gpu` and an NVIDIA host.

## Read before touching

Each package keeps its own lore. Read the one for the code you are changing before trusting a status field.

- Deploy path, providers, teardown, adoption, `List` filtering: [internal/provisioners/NOTES.md](internal/provisioners/NOTES.md), then the adapter's own: [vast](internal/provisioners/vast/NOTES.md), [runpod](internal/provisioners/runpod/NOTES.md), [lambdalabs](internal/provisioners/lambdalabs/NOTES.md)
- SSH + Docker deploys on VM-style providers: [internal/deployments/sshdocker/NOTES.md](internal/deployments/sshdocker/NOTES.md)
- State file locking: [internal/provisioners/stores/file/NOTES.md](internal/provisioners/stores/file/NOTES.md)
- Fit arithmetic and the hub read: [internal/vrambudget/NOTES.md](internal/vrambudget/NOTES.md), [internal/modelstores/huggingface/NOTES.md](internal/modelstores/huggingface/NOTES.md)
- Routing: [internal/router/NOTES.md](internal/router/NOTES.md). The mock engine: [internal/backends/NOTES.md](internal/backends/NOTES.md). NVLink health: [internal/engineagent/NOTES.md](internal/engineagent/NOTES.md)
- Load sweeps and measurement bugs: [docs/load-measurement.md](docs/load-measurement.md). Warm-cache pinning: [docs/modelstore.md](docs/modelstore.md)
- Scripting the CLI (`--service-url` defaults to `:8080`, one `serve` per machine, snake_case JSON): [docs/cli.md](docs/cli.md#driving-the-cli-from-a-script)
- Examples need a prebuilt `iplane` and never build one: run `make build` first

## Stack dependencies

- `github.com/panyam/servicekit` — graceful shutdown + HTTP middleware (Tier-1, mature)
- `connectrpc.com/connect` — gRPC + Connect + HTTP/JSON on one handler
- OpenTelemetry Go SDK + OTLP/gRPC exporters
