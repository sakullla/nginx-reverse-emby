---
description: Monitor Nginx-Reverse-Emby with on-demand Agent HTTP/L4 access logs, live Agent runtime logs, control-plane CRUD audit logs, and Prometheus business metrics with read-only NRE_METRICS_TOKEN.
---

# Logs & Prometheus Metrics

Nginx-Reverse-Emby separates high-volume traffic logs, Agent process logs, security audit logs, and Prometheus metrics so you get deep visibility without bloating the control-plane SQLite database.

## 1. HTTP / L4 Access Logs (Bounded on Agent, Queried On Demand)

Each Agent writes redacted HTTP and L4 access logs into a bounded local ring buffer and rotating disk files — never pushing raw traffic logs into control-plane SQLite. When you open **Observe → Logs → Access Logs** (or any service's **Detail → Logs** tab), the control plane fetches filtered entries on demand over the bidirectional task stream (works for both the embedded `local` Agent and all online remote Agents). Entries display the **Service Name** and link directly to the service detail page.

### Storage Bounds & Controls

- **In-memory ring buffer**: latest `2,000` entries.
- **Disk rotation limits**: `4 MiB` per active file, `16 MiB` total across active + up to `3` archives, `7`-day retention, and a `64 MiB` minimum free-disk guard.
- **Automatic redaction**: sensitive auth headers, tokens, and query parameters are redacted before storage and display.
- **Global & per-service toggles**:
  - Global Agent default: `NRE_ACCESS_LOG_ENABLED` (default `true`).
  - Per-service override: `access_log_enabled` on every Web and Port Service.

### Query Endpoint

```text
GET /api/agents/{agentID}/access-logs?protocol=&service_id=&status=&status_class=&q=&since=&until=&limit=200
```

| Parameter | Description |
| --- | --- |
| `protocol` | Filter by protocol (`http`, `tcp`, `udp`, etc.) |
| `service_id` | Filter by numeric Service ID (same numeric value as migrated legacy rule IDs) |
| `status` / `status_class` | Exact HTTP status (`100`–`599`) or status class (`2xx`, `3xx`, `4xx`, `5xx`) |
| `q` | Keyword search across host, path, client IP, upstream, etc. |
| `since` / `until` | RFC3339 / RFC3339Nano timestamps |
| `limit` | Max rows returned (default `200`, cap `1000`) |

If an Agent is offline or disconnected from the task stream, the API returns HTTP `503` with `code: "agent_offline"` cleanly.

## 2. Agent Runtime Logs

Inspect recent process logs for any online Agent (including `local`) directly from **Observe → Logs → Runtime Logs** or **Nodes → Node Detail → Runtime Logs** without SSH access:

```text
GET /api/agents/{agentID}/logs?level=&q=&since=&until=&limit=200
```

Supports filtering by `level`, keyword `q`, and `since` / `until` timestamps.

## 3. Global Control-Plane Audit Logs

Control-plane middleware records redacted CRUD mutations (`service.*`, certificates, agents, alerts, plugins, secrets) and access-control events into durable audit storage. Historical `http_rule` and `l4_rule` audit targets automatically resolve to matching Service links in the UI.

Browse and filter them under **Observe → Logs → Audit Logs** (API: `GET /api/audit-logs` or `GET /api/access/audit-events`).

## 4. Prometheus Business Metrics & `NRE_METRICS_TOKEN`

`GET /api/metrics` (and `/panel-api/metrics`) serves Prometheus exposition format (`text/plain; version=0.0.4`) merging control-plane internals, live embedded `local` Agent metrics, and heartbeat-reported business metrics from all remote Agents (remote active request/connection gauges automatically zero out if an Agent's snapshot is older than 2 minutes).

### Exported Business Metrics

| Metric | Type | Labels | Description |
| --- | --- | --- | --- |
| `nre_http_requests_total` | `counter` | `agent_id`, `service_id`, `status_class` | Total HTTP proxy requests by status class (`2xx`, `3xx`, `4xx`, `5xx`, `other`) |
| `nre_http_active_requests` | `gauge` | `agent_id`, `service_id` | Current in-flight HTTP proxy requests |
| `nre_http_request_duration_seconds` | `histogram` | `agent_id`, `service_id`, `le` | HTTP request latency histogram in seconds (buckets: `0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10`) |
| `nre_l4_active_connections` | `gauge` | `agent_id`, `service_id`, `protocol` | Current active L4 TCP connections or UDP sessions (`protocol`: `tcp`, `udp`, `tls_sni`, `proxy`) |
| `nre_l4_connections_total` | `counter` | `agent_id`, `service_id`, `protocol`, `outcome` | Completed L4 connections/sessions (`outcome`: `ok`, `error`, `denied`, `blocked`) |

::: info Label Rename Notice
Business metrics now use `service_id` (same numeric IDs as before). See the [Service Center Upgrade Guide](../operations/upgrade-service-center.md#prometheus-metric-access-log-field-rename) for PromQL migration examples.
:::

### Read-Only `NRE_METRICS_TOKEN` Authentication

Never place your full admin `API_TOKEN` inside Prometheus configs. Instead, configure a dedicated read-only metrics token in either of two ways:

1. **Environment variable**: Set `NRE_METRICS_TOKEN=<random-32+-char-token>` on the control plane.
2. **Secret Vault**: Create a Vault secret named `system.metrics_token` (or `metrics_token`, or with purpose `metrics_scrape`); the control plane caches its SHA-256 digest per active secret version.

Pass the token via `Authorization: Bearer <token>` or `X-Metrics-Token: <token>`. **`NRE_METRICS_TOKEN` is accepted exclusively on `GET` and `HEAD` `/api/metrics` and `/panel-api/metrics`, and is strictly rejected on every management API endpoint.**

### Example `prometheus.yml`

```yaml
scrape_configs:
  - job_name: nre
    scheme: https
    metrics_path: /api/metrics
    scrape_interval: 15s
    authorization:
      type: Bearer
      credentials: "<your-NRE_METRICS_TOKEN>"
    static_configs:
      - targets: ["panel.example.com"]
```

Quick CLI verification:

```bash
curl -fsS -H "Authorization: Bearer <your-NRE_METRICS_TOKEN>" \
  https://panel.example.com/api/metrics | grep "^nre_"
```
