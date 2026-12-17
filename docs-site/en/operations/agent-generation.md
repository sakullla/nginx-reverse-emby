---
description: "Operating Agent configuration generations: revision states (pending, applying, applied + draining/drained/forced, failed), timeouts, Prometheus metrics, and retention."
---

# Agent Generation Operations

## State Semantics

Saving configuration, applying it at runtime, and draining older sessions are three distinct milestones:

- `saved / pending`: Persisted in DB and immutable Snapshot v2; API returned `202 Accepted`, runtime has not cut over yet.
- `applying`: Agent acknowledged `start` and is preparing the new generation.
- `applied + draining`: New generation owns all new connections and `applied_revision` has advanced; older generation continues serving existing connections.
- `applied + drained`: Older generation reached zero active sessions and released cleanly.
- `applied + forced`: Older generation hit drain timeout or the 2-draining-generation cap and was forcibly closed.
- `failed`: Desired revision stays recorded while the last-known-good generation continues serving; supports explicit `retry` or `rollback`.
- `superseded`: A newer desired revision replaced an older pending/applying revision.

Normal edits and additions drain old sessions gracefully; deleting or disabling a service (`enabled: false`) closes affected old sessions immediately once the new generation is ready.

## Timeout Configuration

Global defaults:

```ini
NRE_REVISION_APPLY_TIMEOUT=1m
NRE_REVISION_DRAIN_TIMEOUT=10m
```

Per-Agent JSON overrides:

```ini
NRE_REVISION_AGENT_TIMEOUT_OVERRIDES={"edge-a":{"apply_timeout":"45s"},"edge-b":{"drain_timeout":"15m"},"local":{"apply_timeout":"2m","drain_timeout":"8m"}}
```

Timeouts are resolved and frozen onto each revision when created. Each Agent/module retains at most 2 draining generations; creating a third forces release of the oldest (`generation_limit`).

## Monitoring & Troubleshooting

Control-plane and embedded Agent metrics exposed at `/api/metrics` (supports read-only `NRE_METRICS_TOKEN`):

- `nre_revision_queue_total` / `nre_revision_queue_duration_seconds_sum`
- `nre_revision_apply_total` / `nre_revision_apply_duration_seconds_sum`
- `nre_generation_drain_total` / `nre_generation_drain_duration_seconds_sum`
- `nre_generation_cutover_total` / `nre_generation_cutover_duration_seconds_sum`
- `nre_hot_restart_upgrade_total` / `nre_hot_restart_upgrade_duration_seconds_sum`

Structured logs correlate `operation_id`, `agent_id`, `revision`, `generation_id`, `attempt`, and `duration_ms` with all secrets/keys redacted.

Troubleshooting order:
1. Record `operation_id`, revision, and `status_url` from the `202` response.
2. Check operation status for `blocked_by`, `failed`, `superseded`, or `degraded`.
3. Inspect the Agent revision's `attempts` and `generations` to separate apply timeouts from drain timeouts.
4. Tail `/panel-api/revision-events?operation_id=...` and correlate with Agent runtime logs.
5. Fix the root cause in `error_code`/`error_message` and `retry`, or use `rollback` to copy last-known-good forward.

## Retention

Runs on startup and every 24 hours: keeps up to 30 days and 500 revisions per Agent, permanently pinning current desired/applied, last-known-good, and active/draining generations. `Idempotency-Key` records expire after 24 hours.
