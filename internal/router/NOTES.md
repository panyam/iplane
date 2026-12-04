# internal/router — NOTES

Lore for the data path. Read this before trusting a field on a Deployment
or assuming a demo's default.

## The router forwards a request's body and the engine's reply byte for byte

The flat route reads only `model` from the body, to pick a deployment, and replays the buffered bytes to the engine. The deploy-id route never reads the body. `tokenCountingWriter` parses usage from the reply, but only after writing each byte to the client. So a field iplane has no type for, such as vLLM's `seed`, `chat_template_kwargs`, `structured_outputs` or `logprobs`, reaches the engine as sent, and the reply's `logprobs` come back. OpenAI clients rely on this; chakra's Qwen3 runs turn thinking off with `chat_template_kwargs` (panyam/chakra#438). The typed `backends.GenerateRequest` drops these fields, but it serves only v0.1's built-in inference path. Pinned on all three routes, queued included, by `TestFieldsTheRouterDoesNotKnowReachTheEngine` and `TestStreamedLogprobsComeBackAsSent`.

## Scheduler defaults to OFF

`router.queue.servicers` defaults to `0` in `deploy/config.yaml`, which means no scheduler is constructed and the router takes the direct-forward path (Beat 1 behavior). The v0.2 release/v0.2 snapshot ships with this default to avoid surprising operators on existing deploys; demo 05 requires `servicers > 0` (and `in_flight_cap > 0` for the queue-pressure story to be visible). Documented in `examples/05-fair-queueing/README.md`'s troubleshooting section.

## `in_flight_cap` is per replica, and it decides who holds a request

With `in_flight_cap > 0` a deployment may have `in_flight_cap x` (routable replicas) requests at its engines, and the scheduler's workers only pop and hand off: the slot is held for the engine round trip, the worker is not. With `in_flight_cap: 0` each worker carries its request to completion, so `servicers` is a global ceiling of `servicers / R` requests per second across every deployment, whatever the replica count (Little's law). Demo 06 used to run that way with 16 servicers and its replica-scaling curve stayed flat. Demo 05 keeps the cap at 0 on purpose, to make a queue build. Pinned by `TestRouter_Queued_ThroughputScalesWithReplicas`.

## DEGRADED still serves

A DEGRADED deployment forwards like RUNNING, over whichever replicas are stamped and not quarantined; only a DEGRADED record with no endpoint at all answers 502. The idle-TTL reaper treats it like RUNNING too, since it is still billing.

## Priority is request-level, not deployment-level

When tempted to put routing/queueing policy on a runtime artifact (Deployment, Instance), check whether the property describes the artifact itself or the *traffic flowing through it*. If traffic, it belongs at the routing layer, not on the artifact. See `protos/provisioner/v1/types.proto`'s reserved-field-22 comment for the receipt; PR 131 corrected this mid-review.

## `engine_endpoint` (singular) is legacy; `engine_endpoints` (plural) is the real per-replica set

The plural, parallel to `instance_ids`, is what the router routes over (`effectiveEndpoints`). The singular is only stamped for the `count==1` case (`recordCreateSlots`) and by slot-0's deploy emit. A multi-replica deployment created *directly* (not scaled up from 1) never stamps the singular — so any readiness/eligibility check must be plural-aware (`hasStampedEndpoint`), not singular-only. Demo 06 dodged this by starting at 1 replica then scaling; the external provider (first from-scratch multi-replica path) exposed it.

## Prefix-affinity (Ch 8) essentials

Toggle via `router.routing_policy: round_robin | prefix_affinity` on `iplane serve` (config/env, a startup property — not per-request). `router.affinity_overload_threshold` (0 = off) enables the load-aware override: when a pinned replica has >= N in-flight, spill that turn to the coolest replica but *keep the pin* (temporary detour; the session snaps back when it cools). Affinity keys on `X-IPlane-Session`; header-less clients (a plain OpenAI SDK) get a body-derived key — `hash(first system msg + first user msg)` — but ONLY on the flat `/v1/chat/completions` URL, which already parses the body for `model`. The deploy-id URL streams the body unparsed and stays header-only. The `iplane.router.affinity.total` hit-rate is a router-side routing-locality **proxy**, not the engine's `gpu_prefix_cache_hit_rate` (real engine scraping is deferred to issue 51); don't conflate them. `iplane mock-engine --latency 3ms` keeps routing demos fast — see `examples/07-prefix-affinity/`.

