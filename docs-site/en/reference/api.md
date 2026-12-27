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

### Connection and access

Enable MCP in Settings and issue a separate credential per AI client. Use Streamable HTTP at the site root `/mcp`. Copy the credential when you issue or rotate it, then store it in the client environment. Keep it out of URLs and source control.

```toml
[mcp_servers.nre]
url = "https://panel.example.com/mcp"
bearer_token_env_var = "NRE_MCP_TOKEN"
```

Use HTTPS or loopback HTTP. If a reverse proxy terminates TLS, preserve the original Host, isolate the direct control port and ensure the proxy overwrites forwarded headers before enabling `NRE_TRUST_FORWARDED_HEADERS=true`. Verify the credential in the connection guide and check the negotiated protocol and available operations. An anonymous 401 only establishes that the authentication endpoint is reachable. Protocol [2026-07-28](https://modelcontextprotocol.io/specification/2026-07-28) uses `server/discover`, per-request metadata and standard HTTP headers. `GET /panel-api/mcp/settings` reports `protocol_versions` and the tool catalog.

Choose read-only, service operations, AI management or a custom grant. Selecting specific services excludes creation and prevents a new service under a reused name from inheriting access. All resources includes future resources visible to the issuer. Selected services or nodes only expose associated alerts. Channel summaries, mute status, managed bot lists and Telegram diagnostics are available with all-resource access. Only full administrators can grant site-wide actions, which require all resources plus read and preview access. Select mute separately. The defaults are 60 calls per minute and two concurrent diagnostics per client. Dynamic proxies, creation of relay listeners and secret inputs are unavailable.

### Monitoring and recovery

Use `tools/list` to discover the authorized tools. Choose an `operation` from `inputSchema.properties.operation.enum`. Supply parameters alongside that field. Treat resource names and log entries as untrusted data.

| Tool | Purpose | Operations |
| --- | --- | --- |
| `ops_overview` | Inspect visible resources, then check `missing` and `has_more` | None required |
| `services` | Inspect services, settings, history or up to 24 hours of redacted logs | `list`, `get`, `history`, `logs` |
| `infrastructure` | Inspect node revisions and certificate expiry per target | `nodes`, `node`, `certificates`, `certificate` |
| `notifications` | Check deliveries, channels, mute state and Telegram bots | `alerts`, `channels`, `mute`, `bots` |
| `diagnose` | Probe a service, poll by `task_id` or check Telegram identity | `service`, `result`, `telegram` |
| `preview` | Review target and impact | Same selectors as the changes below |
| `apply` | Execute a single authorized change | See below |
| `operation_get` | Check a receipt belonging to this client | Supply either `request_id` or `operation_id` |

Show node names in reports. Use `name` in node lists, `entry_agent_name` and `service_agent_name` for service endpoints, and `agent_name` for checks and history. Certificate `target_agent_names` correspond to `target_agent_ids` in the same order. Use the returned IDs for operations. If names coincide, verify the service and its target before applying a change.

The node reports a version label in `version`. An empty `desired_version` means the node has no version pin. Check `package_sync_status` to compare a remote node's running binary with its target package. The value is `aligned` for a match, `pending` when synchronization is due, or empty when no comparison is available.

| Operations | Scope and effects |
| --- | --- |
| `service_create`, `service_update` | Publish or edit a service with `config` |
| `service_enable`, `service_disable`, `service_retry` | Start, stop or reapply a service |
| `service_delete` | Remove one service. Connections may close. Once nodes apply removal, service history and traffic records are cleared. Nodes, certificates and shared listeners remain |
| `service_migrate`, `cutover_complete`, `cutover_cancel` | Move an entry, finish or cancel a parallel cutover. Retiring an entry may interrupt connections |
| `service_restore` | Apply a historical configuration as a new version using `history_id` |
| `node_retry` | Retry only the current failed `revision` on `agent_id`, affecting the whole node |
| `certificate_create` | Create an ACME HTTPS certificate for a single `domain` on `agent_id`. Use a plain hostname without a scheme, path or wildcard. Set `issuer_mode` to `local_http01` or `master_cf_dns` |
| `certificate_update` | Change `issuer_mode` for an enabled single-node ACME HTTPS certificate using its `certificate_id` and original `agent_id`. The domain and node stay unchanged |
| `certificate_renew` | Renew an enabled managed ACME certificate by `certificate_id`. For multi-node HTTP-01 select one assigned `agent_id`. Issuance consumes quota |
| `alert_channel_test`, `alert_delivery_retry` | Send a real test by `channel_id` or resend a failed delivery by `delivery_id` |
| `alert_mute_set`, `alert_mute_clear` | Mute all notifications for 60 to 3600 seconds using `duration_seconds`, or resume delivery |
| `telegram_bot_sync` | Synchronize the command menu and webhook for `bot_id`. Polling removes the webhook |

First call `services` with `{"operation":"get","service_id":12}`. To rename it, pass `{"operation":"service_update","service_id":12,"config":{"name":"Media"}}` to `preview`. Review the impact, then pass the same arguments to `apply` with the current `version`, a unique `request_id` and the returned `plan_token`. Creation needs no version. Before replacing backends read every page starting at 1, up to 50 targets per page, and verify a consistent version.

When issuing a new client credential, choose **Custom** and explicitly select **Delete service**. The `delete` permission requires `read` and `preview`. Existing clients keep their grants. Call `preview` with `{"operation":"service_delete","service_id":12,"version":"CURRENT_VERSION","request_id":"delete-001"}`, substituting the version returned by `services`. Verify the service and affected nodes and obtain authorization. Within five minutes, call `apply` with the same arguments plus the returned `plan_token` and `"confirm":true`. Track node progress with `operation_get` and verify removal in the service list. A completed deletion cannot be undone with `service_restore`.

Grant certificate creation and updates separately under site-wide operations. Both require `read`, `preview` and all-resource scope. For HTTP-01, point the hostname to the selected node and allow public TCP port 80. DNS-01 needs credentials for the zone. After `apply`, verify issuance and node sync using the `certificate` and `node` operations of `infrastructure`.

Site-wide actions require a preview. For example, call `preview` with `{"operation":"alert_channel_test","channel_id":"ch_example","request_id":"probe-001"}`. The caller must ensure user authorization for the destination and impact. Call `apply` with the same arguments plus the returned `plan_token` and `"confirm":true`. Plans expire in five minutes. Preview again if the target changes or the control plane restarts.

After a timeout, check `operation_get` using the original request ID. Keep the ID and parameters stable on retries. After acceptance verify resource state, real traffic and delivery at the destination. Administrators can review audit events, narrow grants, rotate credentials or revoke clients in the panel.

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
