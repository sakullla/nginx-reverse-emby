---
description: "REST API reference for the Nginx-Reverse-Emby Control Plane and Service Center: all /api/services endpoints, dry-run preview, 202 revision envelopes, idempotency, batch actions, diagnostics, and related module endpoints."
---

# Service & Control Plane API Reference

The control plane exposes identical management routes under `/api` and `/panel-api` (examples below use `/api`).

## Authentication, Idempotency & Conventions

- **Authentication**: Pass `X-Panel-Token: <panel-token>` (or `Authorization: Bearer <session>`) on management APIs. `GET /api/metrics` additionally accepts read-only `NRE_METRICS_TOKEN`.
- **202 Revision Envelope**: Service mutations that change runtime configuration (create, update, enable/disable, delete, retry, cutover) return `202 Accepted` with `Location: /api/operations/{operation_id}`, alongside `service`, `operation_id`, `desired_revision`, `apply_status`, `agents`, and optional `service_operation`, `plan`, and `warnings`.
- **Metadata-Only Writes**: `PATCH /api/services/{id}` updating only `name`, `tags`, or `client_check` returns `200 OK` without creating a revision.
- **Idempotency (`Idempotency-Key`)**: All write endpoints accept an optional `Idempotency-Key` (≤256 bytes). Replaying the same key with an equivalent request returns the original response with `Idempotency-Replayed: true`; reusing a key with a different payload returns `409 Conflict`.
- **Validation & Conflict Errors**:
  - Field validation errors return `400 Bad Request` with `code: "validation_failed"` and `fields: [{field, code, message}]`.
  - Entry domain/port/SNI conflicts return `409 Conflict` with `code: "service_conflict"` and conflicting `fields`.
- **Audit & Authorization**: `requestResource` uses resource kind `service` (numeric ID); audit actions are recorded as `service.create`, `service.update`, `service.delete`, `service.retry`, `service.diagnose`, `service.cutover`, and `service.batch`.

::: tip Legacy Rule Endpoints Removed
All rule-era and legacy service action endpoints have been removed and now return `404`. See the [Service Center Upgrade & Migration Guide — Removed APIs & Mapping](../operations/upgrade-service-center.md#removed-legacy-apis-and-migration-mapping) when updating automation scripts.
:::

## Service Center Endpoints (`/api/services`)

| Method & Path | Status | Description |
| --- | --- | --- |
| `GET /api/services` | `200` | List services with filters & pagination; returns `services`, `total`, `page`, `page_size`, `counts: {all, web, port}` |
| `POST /api/services/preview` | `200` | Dry-run preview (never persists); pass `?id=<service_id>` to preview an update; returns `valid`, `errors`, `plan` |
| `POST /api/services` | `202` / `201` | Create a Web or Port service |
| `GET /api/services/{id}` | `200` | Retrieve full service view (`status`, `path`, `nodes`, `checks`, `certificate`, `cutover`, `deletion`, `client_check`) |
| `PUT /api/services/{id}` | `202` / `200` | Replace full service definition (cross-node entry moves follow `cutover_mode`) |
| `PATCH /api/services/{id}` | `200` / `202` | Patch `name`, `tags`, `enabled`, or `client_check` |
| `DELETE /api/services/{id}` | `202` / `200` | Delete service, retaining shared resources and tracking node removal |
| `POST /api/services/{id}/retry` | `202` / `200` | Re-probe and re-dispatch a failed or pending service |
| `POST /api/services/{id}/diagnose` | `202` | Dispatch a live diagnostic task to the entry node (Web and TCP Port services); returns `task_id` and `task` |
| `POST /api/services/{id}/cutover/complete` | `202` / `200` | Complete a `parallel` cutover and retire the old entry |
| `POST /api/services/{id}/cutover/cancel` | `202` / `200` | Cancel a `parallel` cutover and remove the new entry |
| `POST /api/services/batch` | `200` | Batch `enable`, `disable`, or `delete` by ID list |

### 1. List Services (`GET /api/services`)

Query parameters:

| Parameter | Description |
| --- | --- |
| `kind` | `web` or `port` (omit for all) |
| `agent_id` | Filter by associated node (entry or service side) |
| `status` | `active` / `pending` / `degraded` / `failed` / `disabled` / `blocked` / `deleting` |
| `tag` | Exact tag match |
| `q` | Free-text search across name, domain, port, backend, or ID |
| `page` / `page_size` | Pagination controls |
| `sort` | Sort order (prefix `-` for descending: `id`, `-id`, `name`, `-name`, `updated_at`, `-updated_at`, `status`, `-status`; defaults to ascending `id`) |

### 2. Dry-Run Preview (`POST /api/services/preview`)

Validates fields, computes forwarding path, listener plan, certificate plan, and conflict checks **without writing to the database**:

```bash
curl -sS -X POST http://127.0.0.1:8080/api/services/preview \
  -H 'X-Panel-Token: <panel-token>' \
  -H 'Content-Type: application/json' \
  --data '{
    "kind": "web",
    "name": "Emby",
    "entry_agent_id": "local",
    "entry": {
      "frontend_url": "https://emby.example.com",
      "redirect_http_to_https": true,
      "redirect_http_status": 301
    },
    "backends": [{ "url": "http://127.0.0.1:8096" }],
    "routing": { "path_mode": "auto" }
  }'
```

The response `preview` object contains `valid`, `errors`, and `plan` (`path`, `listener`, `certificate`, `cutover`, `probes`, `warnings`).

### 3. Create a Web Service (`POST /api/services`)

```bash
curl -i -X POST http://127.0.0.1:8080/api/services \
  -H 'X-Panel-Token: <panel-token>' \
  -H 'Content-Type: application/json' \
  -H 'Idempotency-Key: web-emby-001' \
  --data '{
    "kind": "web",
    "name": "Emby",
    "entry_agent_id": "local",
    "enabled": true,
    "tags": ["media"],
    "entry": {
      "frontend_url": "https://emby.example.com",
      "redirect_http_to_https": true,
      "redirect_http_status": 301
    },
    "backends": [{ "url": "http://127.0.0.1:8096" }],
    "load_balancing": { "strategy": "adaptive" },
    "routing": { "path_mode": "auto" },
    "options": {
      "pass_proxy_headers": false,
      "proxy_redirect": true
    }
  }'
```

### 4. Create a Port Service (`POST /api/services`)

```bash
curl -i -X POST http://127.0.0.1:8080/api/services \
  -H 'X-Panel-Token: <panel-token>' \
  -H 'Content-Type: application/json' \
  -H 'Idempotency-Key: port-mc-001' \
  --data '{
    "kind": "port",
    "name": "Minecraft",
    "entry_agent_id": "local",
    "enabled": true,
    "entry": {
      "protocol": "tcp",
      "listen_mode": "tcp",
      "listen_host": "0.0.0.0",
      "listen_port": 25565
    },
    "backends": [{ "host": "127.0.0.1", "port": 25565 }],
    "load_balancing": { "strategy": "adaptive" },
    "routing": { "path_mode": "auto" }
  }'
```

### 5. Patch Metadata & Client Check (`PATCH /api/services/{id}`)

Record external client verification without generating a new revision:

```bash
curl -sS -X PATCH http://127.0.0.1:8080/api/services/12 \
  -H 'X-Panel-Token: <panel-token>' \
  -H 'Content-Type: application/json' \
  --data '{
    "client_check": {
      "confirmed": true,
      "note": "Verified from home browser over HTTPS"
    }
  }'
```

### 6. Batch Actions (`POST /api/services/batch`)

```bash
curl -sS -X POST http://127.0.0.1:8080/api/services/batch \
  -H 'X-Panel-Token: <panel-token>' \
  -H 'Content-Type: application/json' \
  --data '{"action":"disable","ids":[12,15]}'
```

`action` accepts `enable`, `disable`, or `delete`. `batch.items` reports per-ID `ok`, `service`, `operation`, or error details.

## Related Control Plane Endpoints

| Area | Endpoints | Service Center Changes |
| --- | --- | --- |
| **Agents** | `GET /api/agents`, `GET/PUT/DELETE /api/agents/{id}`, `POST /api/agents/{id}/apply` | Summary exposes `services_count: {web, port}`; legacy remote nodes expose `config_blocked: "needs_upgrade"` |
| **Access & Runtime Logs** | `GET /api/agents/{id}/access-logs?service_id=...`, `GET /api/agents/{id}/logs`, `GET /api/audit-logs` | Access log filter parameter and output field renamed to `service_id` |
| **Traffic & Quotas** | `GET /api/traffic-overview`, `GET /api/traffic-aggregate`, `GET /api/agents/{id}/traffic-trend` | Traffic scope type rewritten to `service` with cascade cleanup on service deletion |
| **Relay Listeners (Advanced)** | `GET /api/relay-listeners`, `POST /api/agents/{id}/relay-listeners`, `PUT/DELETE /api/agents/{id}/relay-listeners/{listenerId}` | Includes `managed_by_service_id`; disabling/deleting referenced listeners fails listing referencing service names |
| **Egress Profiles (Advanced)** | `GET/POST /api/egress-profiles`, `GET/PUT/DELETE /api/egress-profiles/{id}` | Referenced by services via `egress_profile_id` |
| **Certificates & PKI** | `GET/POST /api/certificates`, `POST /api/certificates/{id}/issue`, `/api/pki/*` | Certificate usage reports referencing services |
| **Plugin Publish & Policy** | `POST /api/plugins/{id}/publish`, `POST /api/plugins/{id}/unpublish`, `POST /api/plugins/{id}/configure` | `publish` / `unpublish` exposes or unpublishes an `http.backend-provider` instance as a Web Service (`frontend_url`, `targets`, `policy_chains`, optional `service_id`; `unpublish` takes `service_id`); policy plugins attach to services via `configure` (`bindings`) or `service.policy_ref` |
| **Backup & Import (v2)** | `GET /api/system/backup/export`, `POST /api/system/backup/import/preview`, `POST /api/system/backup/import`, `GET /api/system/backup/counts` | Exports v2 (`services.json`, optional `?include=...`); preview & import accept both v1 and v2 with conversion reports |
| **Operations & Revisions** | `GET /api/operations/{id}`, `GET /api/agents/{id}/revisions/{rev}`, `GET /api/revision-events` | See [Agent Sync Protocol & Revisions](./agent-revisions.md) |
| **Prometheus Metrics** | `GET /api/metrics` (supports read-only `NRE_METRICS_TOKEN`) | Business metric label renamed to `service_id`; see [Observability](../guides/observability.md) |
