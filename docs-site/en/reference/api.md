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
  -H 'If-Match: "<current-version>"' \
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
  --data '{"action":"disable","ids":[12,15],"versions":{"12":"<v12>","15":"<v15>"},"plan_tokens":{"12":"<plan12>","15":"<plan15>"}}'
```

`action` accepts `enable`, `disable`, or `delete`. `batch.items` reports per-ID `ok`, `service`, `operation`, or error details.

## Service versions, recovery and monitoring

- Read `service.version` in the list or detail response. Details also include an ETag. Send `If-Match: "<version>"` for PUT, PATCH, DELETE, retries, cutover completion or cancellation, and restores. Missing versions return 428. Stale versions return 409. Even metadata writes advance the version. Keep the draft and compare it with the latest values before retrying.
- Preview edits by sending the complete configuration to `POST /api/services/preview?id=12`. For lifecycle changes append `&action=enable`, `disable`, `retry`, `cutover/complete` or `cutover/cancel` and send an empty object. Review `preview.valid`, `errors` and `impact`, then send `preview.plan_token` as `If-Service-Plan` on the write. Supply per-ID `versions` and `plan_tokens` for a batch enable or disable. Check every item.
- Read newest-first history at `GET /api/services/12/history`. Send `{"version":"<historical version>","preview":true}` to `POST /api/services/12/restore` with the **current** If-Match. Review the impact before resending with preview false and the plan token. Restores require administrator access and produce a new version. An unpublished state keeps the configuration disabled. Resolve missing or replaced shared resources and unavailable credentials manually. History ends at deletion. Restores cannot revive connections or undo external effects.
- Omit `options.health_check` to keep monitoring off. For a website use `{"path":"/ready","expected_status":200,"interval_seconds":30,"timeout_seconds":3,"failures":3,"recoveries":2,"isolate":false}`. Paths are origin-relative. By default HTTP accepts 200–399 and never follows redirects. Omit path and status for TCP connect checks. Combined TCP and UDP services check TCP only. UDP-only, dynamic plugin targets and port offsets are unsupported. Intervals range from 1 to 86400 seconds. Timeouts range from 1 to 300 seconds and cannot exceed the interval. Thresholds range from 1 to 100.
- Enable isolation separately for two or more fixed backends. Confirmed failures stop receiving new traffic, including when all targets fail. Probes continue and recovered targets rejoin automatically. Upgrade the entry agent to support `service_health_v1` first. Agents run up to 16 probes concurrently. While monitoring, heartbeats run at the configured interval or five times the shortest probe interval, whichever is shorter. An outage spanning more than 16 samples can leave gaps. Detail responses include zero-based `health.targets[].backend`, last success and failure, isolation and up to 16 observations. Stale and offline targets are unknown. Alert events are `service.backend_unhealthy` and `service.backend_recovered`.

## MCP access

Use a Streamable HTTP client supporting a static Bearer token. This endpoint does not offer OAuth login, legacy SSE or a stdio bridge. Administrators manage their own clients under Settings. The global switch requires full access and defaults to off. Connect to `/mcp` at the site root over HTTPS or loopback HTTP. If TLS terminates upstream, only enable `NRE_TRUST_FORWARDED_HEADERS` when the direct port is isolated and the proxy overwrites forwarded headers. Preserve the original Host. Keep credentials out of URLs and source control.

```toml
[mcp_servers.nre]
url = "https://panel.example.com/mcp"
bearer_token_env_var = "NRE_MCP_TOKEN"
```

**The panel selects full access by default for new clients.** Anyone with the credential can create, change, disable and restore services within the issuer’s permissions. All resources includes future resources visible to the issuer. Choose read-only before issuing a credential for monitoring. To limit actions or resources, choose custom access and select services or nodes by name. Selecting all search results grants access to that selection only. A grant for specific services excludes service creation and does not follow a deleted service if you recreate it under the same name.

Inject the token shown once into the Codex client environment. If a system proxy interferes with loopback requests, include `localhost,127.0.0.1` in the client’s `NO_PROXY`. Check access with `services_list`. Defaults are 60 requests per minute and two concurrent diagnostics per client, configurable from 1–6000 and 1–16 respectively. Dynamic proxies, new Relay listeners and secret inputs are unavailable.

| Permission | Tools |
| --- | --- |
| read | services_list, service_get, service_history, operation_get, nodes_list, certificates_list, alerts_list, alert_channels_list, telegram_bots_list |
| logs | service_logs with RFC3339 from and to, up to 24 hours |
| diagnose | service_diagnose and diagnosis_get require scoped_diagnosis_v1. telegram_bot_test checks bot identity only |
| preview | service_preview for offline impact review |
| create, update | service_create, service_update |
| enable, disable, retry | service_enable, service_disable, service_retry |
| cutover | service_migrate, cutover_complete, cutover_cancel |
| restore | service_restore |

`services_list` returns health summaries and `backend_count`. In `service_get`, `backends` and `health.targets` share the same page. `page` starts at 1. `page_size` defaults to 20 and is capped at 50. Target indices are zero-based across the whole service. Before replacing backends, read all pages and verify that `version` stayed the same.

Authorized writes execute directly. Read the version with `service_get`. To rename a service, preview `{"service_id":12,"config":{"name":"Media"}}` with `service_preview`. Pass the same arguments to `service_update` with `version`, a unique `request_id` and the returned `plan_token`. Without a separate preview the server validates the plan during submission. After a timeout, check `operation_get` using the original request ID or retry the identical request with that ID. Clients can only retrieve authorized operations of their own.

For a recovery drill, edit a test service and select a recoverable entry in `service_history`. Use the current `version` and historical `history_id` with `service_restore`. Verify node progress and real traffic before revoking the client. Panel audit and recovery remain available with MCP off. Administration paths under `/panel-api/mcp` or `/api/mcp` include settings, clients, clients/{id}/rotate, clients/{id}/revoke and audit. Only issuance and rotation return the token.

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
