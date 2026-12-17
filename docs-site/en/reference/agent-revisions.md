---
description: Agent Sync Protocol v2 (Snapshot schema_version=2 and service_snapshot_v2 version gate) and asynchronous revision delivery (202 envelope, idempotency, retry, and rollback).
---

# Agent Sync Protocol & Revisions

Configuration write APIs (`/api/services`, Relay listeners, certificates, Egress Profiles, node settings, version policies, and backup imports) return `202 Accepted` once static validation and persistence succeed. A `202` means an immutable revision was created — not yet that every agent runtime has cut over.

Panel requests authenticate with `X-Panel-Token`; remote Agent calls authenticate with each node's `X-Agent-Token`. `/panel-api` and `/api` expose identical contracts.

## Snapshot v2 & Version Gating

The Service Center upgrades Agent snapshots to **v2**:

- `schema_version: 2`
- `services: []ServiceEntry` replaces the legacy `rules` and `l4_rules` fields. Each `ServiceEntry` carries `id`, `kind` (`"http"` | `"l4"`), `revision`, `enabled`, `tags`, and its `http` or `l4` spec.
- `relay_listeners`, `egress_profiles`, and `certificates` remain unchanged.
- `go-agent` projects `services[]` at the control/core boundary into internal runtime handlers, advertises capability **`service_snapshot_v2`**, and emits `service_id` in access logs and Prometheus metrics.

### Remote Node Version Gate

When a remote Agent does not advertise `service_snapshot_v2`:

1. The node is flagged `config_blocked = "needs_upgrade"` and referencing services display status `blocked`.
2. The control plane **does not advance `desired_revision`** for that node (`has_update = false` on heartbeat); the node continues running its last applied config.
3. Version policy and upgrade package delivery stay enabled so the node can still upgrade normally.
4. Once upgraded and advertising `service_snapshot_v2`, the gate clears and the latest revision is generated immediately.

The embedded `local` Agent ships in lockstep with the control plane and runs the same Snapshot v2 projection in-process.

## Writes & the 202 Revision Envelope

Pass an optional `Idempotency-Key` (≤256 bytes) on all retryable writes:

```bash
curl -i -X POST http://127.0.0.1:8080/panel-api/services \
  -H 'X-Panel-Token: <panel-token>' \
  -H 'Content-Type: application/json' \
  -H 'Idempotency-Key: service-create-20261217-01' \
  --data '{
    "kind": "web",
    "entry_agent_id": "local",
    "entry": { "frontend_url": "http://127.0.0.1:18080" },
    "backends": [{ "url": "http://127.0.0.1:8096" }],
    "routing": { "path_mode": "auto" }
  }'
```

Typical response:

```json
{
  "ok": true,
  "operation_id": "op-...",
  "agent_id": "local",
  "desired_revision": 42,
  "apply_status": "pending",
  "status_url": "/panel-api/operations/op-...",
  "no_op": false,
  "replayed": false,
  "agents": [
    {
      "agent_id": "local",
      "desired_revision": 42,
      "apply_status": "pending",
      "status_url": "/panel-api/agents/local/revisions/42",
      "snapshot_digest": "...",
      "no_op": false
    }
  ],
  "service": {}
}
```

- `Location` header points to `status_url`.
- Replaying the same `Idempotency-Key` with an equivalent request returns the original response with `Idempotency-Replayed: true`; mismatched payloads return `409 Conflict`.
- Metadata-only updates (`PATCH /api/services/{id}` changing only `name`, `tags`, or `client_check`) return `200 OK` with no revision.
- Validation or conflict errors return `4xx` without creating a revision. If apply fails after commit, the last-known-good generation continues serving.

## Querying Status & Events

```text
GET /panel-api/operations/{operation_id}
GET /panel-api/agents/{agent_id}/revisions/{revision}
GET /panel-api/revision-events?after={cursor}&limit={1..500}&operation_id={id}&agent_id={id}
```

- `apply_status`: `pending`, `applying`, `applied`, `failed`, `superseded` (cross-agent partial failure marks the operation `degraded`).
- `drain_status`: `draining`, `drained`, `forced`. `applied + draining` is normal — new traffic is already on the new generation while old sessions finish draining.
- All status responses include `Cache-Control: no-store`.

## Retry & Rollback

```text
POST /panel-api/agents/{agent_id}/revisions/{failed_revision}/retry
POST /panel-api/agents/{agent_id}/revisions/rollback
```

Both accept `Idempotency-Key` and return a 202 envelope. `retry` reschedules a failed revision; `rollback` copies the last-known-good snapshot into a new highest `desired_revision` without rewriting history. Services also expose `POST /api/services/{id}/retry`.

## Remote Agent Pull / Start / Report Protocol

```text
POST /panel-api/agent-revisions/pull
POST /panel-api/agent-revisions/{revision}/start
POST /panel-api/agent-revisions/{revision}/report
```

`pull` delivers the highest executable `desired_revision`, immutable Snapshot v2, digest, target version, and a lease bound to `(agent_id, revision, retry_cycle, attempt, lease_id)`. After preparing the generation, the Agent calls `start` and then monotonically reports `applied`, `failed`, `drained`, or `forced`.

## Retention

Revision retention runs on startup and every 24 hours: keeps up to 30 days and 500 revisions per Agent while permanently pinning current desired/applied, last-known-good, and active/draining generations. `Idempotency-Key` records expire after 24 hours.
