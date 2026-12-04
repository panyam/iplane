# Environment variables

Viper binds env vars with the `IPLANE_` prefix; nested config keys
flatten to underscore (so `backend.engine` → `IPLANE_BACKEND_ENGINE`).

| Var                                | Purpose                                  |
| ---------------------------------- | ---------------------------------------- |
| `IPLANE_BACKEND_ENGINE`            | `mock` (default) or `vllm`               |
| `IPLANE_BACKEND_URL`               | Backend base URL (vllm only)             |
| `IPLANE_SERVICE_URL`               | `iplane instance` / `iplane deployment` remote transport (e.g., `http://localhost:8080`); in-process state file when unset |
| `IPLANE_RUNPOD_DEBUG`              | `1` logs RunPod HTTP request/response bytes (sans Authorization) to stderr |
| `IPLANE_RUNPOD_PHASE_TRACE`        | `1` prints one TSV line per engine-readiness tick with the raw cold-start signals (`elapsed`, `phase`, `machine`, `createdAt`, `lastStartedAt`, `health`) and keeps probing pod status past engine-init. Diagnostic for issue 208; observability-only, never changes phase emission or readiness |
| `IPLANE_ENGINE_READY_TIMEOUT`       | Go duration overriding how long ANY deploy path waits for the engine to answer `/health`. Applies to every path (Vast, RunPod, the sshdocker path for Lambda). Defaults: RunPod 10m; Vast 30m, scaled up with the container disk (10m + 10s/GB) when this is unset. The CLI's `deploy --timeout` (default 45m) is a separate client-side wait and cannot extend it |
| `MEASURE_RUN_PORT`                 | Port `hack/measure-run.sh` runs its own daemon on (default 18080). It is deliberately not 8080: a paid run must not be reachable by a `freeport 8080` aimed at something else |
| `IPLANE_ENGINE_ABORT_ON_SLOW_DOWNLOAD` | `0` stops a deploy abandoning itself when the agent's measured download rate projects past the engine-ready deadline. On by default. Only ever fires on a positive, sustained, clearly-too-slow rate; a stalled download runs to the deadline as before |
| `IPLANE_RUNPOD_ENGINE_READY_TIMEOUT` | Same, scoped to RunPod, and wins over the generic one when both are set. Kept for operators who already export it |
| `IPLANE_SKIP_MODEL_VALIDATION`     | `1` bypasses the HF pre-flight check on `CreateDeployment` (offline / firewalled / non-HF models) |
| `IPLANE_SKIP_IMAGE_ARCH`           | `1` stops the deploy path reading the engine image's supported architectures from its registry. The read already fails open, so this only saves the timeout on an air-gapped run |
| `IPLANE_OTEL_ENDPOINT`             | OTLP URL **propagated to the engine pod** as `OTEL_EXPORTER_OTLP_ENDPOINT`. Either a hosted OTLP URL or `$(iplane telemetry url)` for the cloudflared tunnel. |
| `IPLANE_OTEL_HEADERS`              | Comma-separated `KEY=VALUE` auth headers paired with `IPLANE_OTEL_ENDPOINT`. Required for hosted providers; unused for the tunnel. |
| `OTEL_EXPORTER_OTLP_ENDPOINT`      | OTLP collector address for `iplane serve` itself (control-plane traces/metrics) |
| `HF_TOKEN`                         | Propagated to engine pods for gated-model fetches; HF pre-flight check also uses it for gated-model existence probes |
| `RUNPOD_API_KEY`                   | Required for `iplane instance create runpod ...`. The adapter speaks only REST v2 (`api.runpod.io/v2`) since 2026-10; a scoped key needs `pods:read/write`, `catalog:read`, `volumes:read/write` and `authentication:read/write` (SSH keys), and Full access covers all of them. `make runpod-v2-check` verifies a key read-only |
| `IPLANE_PROVIDER`                  | Default provider for CLI commands and demo binaries when `--provider` is omitted. Falls back to `runpod` if unset (preserves Ch 6 behavior). Example: `IPLANE_PROVIDER=vast iplane deployment deploy llama --model ...` |
| `VAST_API_KEY`                     | Required when `IPLANE_PROVIDER=vast` (or `--provider vast`). Bearer-token auth on `console.vast.ai`. |
| `IPLANE_VAST_MIN_INET_DOWN_MBPS`   | Lower bound on a Vast host's advertised download bandwidth, pushed into the offer search. Default 1000. `0` disables the floor. |
| `IPLANE_VAST_MIN_RELIABILITY`      | Lower bound on Vast's `reliability2` host score, same search. Default 0.98. `0` disables the floor. Both exist because the cheapest offer is cheap for a reason: see the marketplace gotcha below. |
| `LAMBDA_API_KEY`                   | Required when `IPLANE_PROVIDER=lambdalabs` (or `--provider lambdalabs`). HTTP-Basic auth on `cloud.lambdalabs.com` (apiKey as username, empty password). |

Future provider API keys (not yet implemented): `EQUINIX_AUTH_TOKEN`, `EQUINIX_PROJECT_ID`. See `.env.local.example`.

The provider→API-key mapping lives in `internal/provisioners/apikey.go` (`ProviderAPIKeyEnv`, `EnsureProviderAPIKey`). Add new providers there; cmd/ and examples/common/ pick them up automatically.
