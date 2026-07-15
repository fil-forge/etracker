# etracker — Agent Guide

Go service for egress tracking. Storage nodes batch retrieval receipts (`space/content/retrieve`) and report them via `space/egress/track` UCAN invocations; etracker records the batches in DynamoDB, periodically consolidates them into per-space/per-node egress totals, and exposes the aggregated data for billing (UCAN query capability, admin dashboard, Prometheus metrics).

## Quick Reference

```bash
make build           # build service (./etracker) and client (./client) binaries
make etracker        # service binary only
make client          # client binary only
make test            # go test -v ./...
make preview-admin   # run admin dashboard preview server with mock data
```

Module: `github.com/fil-forge/etracker` (Go 1.25). Version is injected from `version.json` via ldflags into `internal/build`.

## Layout

```
cmd/
  etracker/          # service entry point (cobra); `start` runs the server
  client/            # CLI client; `track` invokes space/egress/track against a service
  preview-admin/     # local admin-dashboard preview with mock data
internal/
  server/            # HTTP + ucanto server; methods.go = UCAN service methods,
                     # handlers.go = HTTP handlers (root, UCAN POST, receipts, metrics)
  consolidator/      # space/egress/consolidate implementation + periodic loop
  service/           # core business logic (record, stats), OTel metrics
  config/            # viper-based config + go-playground/validator validation
  db/                # DynamoDB table wrappers, one package per table:
                     # egress, consolidated, spacestats, storageproviders,
                     # customer, consumer (interface + dynamodb.go each)
  presets/           # known provider DIDs, principal resolver
  metrics/           # OpenTelemetry/Prometheus metric definitions
  build/             # version info (set at build time)
web/                 # admin dashboard: session auth, html/template, embedded static assets
deploy/              # Terraform (shared/ + app/) and deployment Makefile
```

## UCAN Capabilities

Capability schemas live in `github.com/fil-forge/go-libstoracha/capabilities`; the UCAN server is `github.com/fil-forge/go-ucanto`.

| Capability | Where handled | Purpose |
|---|---|---|
| `space/egress/track` | `internal/server/methods.go` | Receive a batch of retrieval receipts from a storage node; records it and forks a `space/egress/consolidate` effect |
| `space/egress/consolidate` | `internal/consolidator/` | Aggregate a tracked batch into consolidated egress data |
| `account/egress/get` | `internal/server/methods.go` | Query aggregated egress for an account |

Handler pattern: `userver.WithServiceMethod(egress.TrackAbility, userver.Provide(egress.Track, handler))` returning `result.Result[Ok, Error]` plus optional `fx.Effects` — never a bare Go error for domain failures.

## Data Flow

1. A storage node invokes `space/egress/track` with caveats containing receipts and the retrieval endpoint. The track handler records the batch (`service.Record`) and forks a self-invoked `space/egress/consolidate` effect referencing the track invocation as `Cause`.
2. The consolidator also runs on a ticker (`consolidation_interval`, min 300s), pulling unprocessed egress records in batches (`consolidation_batch_size`) via the egress table's unprocessed index. Per the spec, consolidation happens as the result of a `space/egress/consolidate` invocation, so the loop invokes the capability on the consolidator's own embedded ucanto server rather than calling aggregation code directly.
3. Consolidation validates the embedded receipts (the original invocation must be `space/content/retrieve` — checked in `consolidator.go`), sums egress per space/node, and writes to the consolidated and space-stats tables.
4. Receipts for processed invocations are retrievable at `GET /receipts/{cid}`.

## HTTP Endpoints

- `GET /` — service banner (version, service DID)
- `POST /` — ucanto (UCAN-over-HTTP, CAR transport) endpoint
- `GET /receipts/{cid}` — receipt lookup
- `GET|POST /admin` — dashboard (basic user/password + session cookie, see `web/`)
- `GET /metrics` — Prometheus, gated by `metrics_auth_token`

## Configuration

Viper + cobra flags, validated in `internal/config`. Key settings: `port`, `private_key` (ed25519), `did` (must be `did:web:`), DynamoDB table names/regions and index names for all six tables, `consolidation_interval`/`consolidation_batch_size`, pricing knobs (`client_egress_usd_per_tib`, `provider_egress_usd_per_tib`), admin dashboard credentials, `known_providers` and `trusted_authorities` (lists of `did:web:` DIDs). AWS credentials come from the default AWS SDK config chain.

## Testing

- testify assertions; tests colocated (`internal/server/methods_test.go`, `internal/consolidator/consolidator_test.go`, `internal/service/service_test.go`).
- Use ed25519 test signers for deterministic DIDs, per the go-ucanto ecosystem convention.

## Integration Points and Gotchas

- **Upstream producers:** storage nodes (piri) batch `space/content/retrieve` receipts and send them via `space/egress/track`. The receipt/caveat formats must stay aligned with the storage node's egress output — schema changes here directly affect billing accuracy.
- **Capability schemas live in go-libstoracha**, not this repo. Changing them affects every producer and consumer of these capabilities; add new capabilities rather than mutating existing schemas.
- **Customer/consumer/storage-provider tables** are read from external systems (separate table regions are configurable) — treat their schemas as owned elsewhere.
- **DIDs:** the service identity is a `did:web` wrapping an ed25519 key (`signer.Wrap`); clients may authenticate with ed25519 or RSA verifiers.
- This service is separate from the JS gateway's egress tracking path (`space/content/serve/egress/record` via Cloudflare Queue) — do not conflate the two pipelines.
- `deploy/` contains Terraform state config and env templates; deployment changes go through `deploy/Makefile`, not the root Makefile.
