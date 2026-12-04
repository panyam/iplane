# The `iplane` CLI

Single binary `iplane` with cobra subcommands. The Docker image
`ENTRYPOINT` is the same binary, default `CMD` is `serve`.

| Subcommand           | Purpose                                                |
| -------------------- | ------------------------------------------------------ |
| `iplane serve`       | Run the control plane (gRPC + HTTP + v0.2 router on :8080) |
| `iplane up`          | One-shot: provision + deploy + chat REPL + teardown (the Ch 6 flagship) |
| `iplane instance`    | `create` / `list` / `describe` / `destroy` / `ssh` / `wait`. `create auto <id>` picks the cheapest fitting candidate across every configured provider and records the vendor it chose (in-process state file OR `--service-url <remote>`) |
| `iplane deployment`  | `deploy` / `describe` / `destroy` / `list` / `query` / `wait` / `watch` / `models` / `status` / `touch` / `migrate`. `migrate <id> --to <provider>` moves a running deployment without changing its id: grows onto the destination, waits for it to serve, then drains the source. `--dry-run` says whether the warm cache follows. `deploy --provider external --engine-endpoints url1,url2` attaches to operator-run engines (one replica per URL, no provisioning) |
| `iplane telemetry`   | `url` — discover the cloudflared tunnel URL (for engine OTLP propagation) |
| `iplane model`       | `pin` / `ls` / `unpin` / `describe` / `budget`. Warm-cache pin registry (Ch 9): `pin <model> --provider --region` pre-stages weights onto a provider volume so deploys mount instead of re-downloading. `pin`/`unpin` are in-process and need the state lock, so pin **before** `iplane serve`; the read verbs take no lock and honour `--service-url` (#307). `describe` reports a model's trained shape, including the expert shape and per-step active parameters for a mixture-of-experts model; `budget <model> --vram-gb N` answers whether it fits, per card count, renting nothing (Ch 12), and `budget --sessions-at 8k,128k,1M` answers how many concurrent sessions fit instead. `budget --expert-parallel` sizes the other arrangement, where a row is the expert width and `--tp` is the tensor width inside it. See [docs/modelstore.md](modelstore.md) |
| `iplane capacity`    | `--provider a,b,c` / `--all` — ask providers what they would rent, renting nothing. Read-only and free by contract; takes no state lock, so it answers while `serve` is running. Providers that cannot answer say so rather than returning an empty list. `--reclaim yes` prices the interruptible tier; `--fabric` drops candidates whose interconnect nobody vouched for. RunPod rows carry the datacenter and `datacenter_storage`, which is what says where a warm cache can live (#399) |
| `iplane fleet`       | `status` / `drain` — verbs over engines that registered themselves via the control channel. A member is one engine (one endpoint, one model) over a span of cards and nodes; single-card and distributed engines appear in the same list, differing only by the span column. The LINKS column carries interconnect health (Ch 10) |
| `iplane engine-agent`| Runs next to an engine on the rented box and registers it, renewing on the cadence the control plane returns. Silence past the lease is how the control plane learns the engine is gone. Reads its own card count and link health; everything else (identity, endpoint) is injected at deploy time |
| `iplane load`        | Fire synthetic OpenAI traffic. `--rps` is the open loop (fixed arrival rate); `--sweep 1,2,4,8` is the closed loop that walks a concurrency ladder, waits for steady state, discards the warm-up and reports throughput, achieved batch and latency/TTFT/ITL percentiles. `--prompt-tokens N` sets context length from a public-domain corpus. `iplane load session` is the closed-loop multi-turn driver (`--sessions/--turns/--think-time`, stamps `X-IPlane-Session`) for the Ch 8 sticky-routing demo. See [docs/load-measurement.md](load-measurement.md) |
| `iplane mock-engine` | (hidden, dev/CI) standalone OpenAI-compatible mock engine over the mock backend; pair with `--provider external` for a GPU-free multi-replica harness. `--latency <dur>` for a fixed fast latency (routing demos); default is the realistic bimodal-with-tail mixture. `--links N` simulates an NVLink board so the Ch 10 degraded-not-dead state and the `fleet status` LINKS column are demonstrable GPU-free. `--kv-budget-tokens N` gives it a capacity ceiling that falls as context rises; `--token-latency <dur>` paces streamed frames so inter-token latency is measurable. Both default off |
| `iplane gen-names`   | Regenerate Go consts from `metric-names.yaml` |

`--config <path>` is a persistent flag. Each subcommand has its own
flags; `iplane <cmd> --help` for the full list. State-changing
subcommands (`instance create`, `instance destroy`) accept `--dry-run`
to preview the action without provider calls or state-file writes —
see [docs/cli-dry-run.md](cli-dry-run.md) for the pattern.

## JSON output is snake_case

`iplane`'s JSON output is snake_case, not camelCase. It marshals with protojson's `UseProtoNames`, so `deployment describe --output json` emits `instance_ids` and `replica_specs`. Confirming that `writeProtoJSON` is used and inferring camelCase from protojson's *default* is wrong, and a parser built on the guess reports a deployment as having no replicas rather than failing: `deploy-watch` was silent for the first five minutes of a $54/hr run that way. Read the marshaller's options, not its name.

## Driving the CLI from a script

Three traps here have each cost a paid rental. `--service-url` **defaults to `http://localhost:8080`**, and `--state-dir` is ignored whenever it is set, so an in-process invocation needs `--service-url ""` explicitly or it silently talks to whatever daemon is up. `deployment describe` has `--output`, no `-o` shorthand, so `-o json` errors and a script parsing its stdout gets an empty string. And `grpcAddr` is a hardcoded `127.0.0.1:9090` const with no flag, so **only one `iplane serve` can run per machine**; a script that needs its own state should drive the CLI in-process rather than standing up a second daemon. Any readiness guard built on these must fail *safe*: read "could not determine the state" as "keep going", never as "it failed". Reading it as failure tore down a healthy 72B mid-run.
