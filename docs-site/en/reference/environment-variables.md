---
description: Complete environment variables reference for the Nginx-Reverse-Emby control plane, Secret Vault, Database, ACME/DDNS, HTTP transport, Relay, Traffic, Observability, and Agents.
---

# Environment Variables Reference

Durations use Go duration syntax (e.g., `500ms`, `5s`, `2m`, `24h`). Most `NRE_*` variables also accept legacy aliases.

## Quick Index (Basic vs. Advanced)

::: tip Beginners only need the Basic section
For a standard single-host Emby or website deployment, leave the advanced tuning variables at their defaults.
:::

### Basic Variables (First-Run Setup)

| Goal | Variable | Recommended Value |
| --- | --- | --- |
| Panel sign-in token | `API_TOKEN` (alias `NRE_PANEL_TOKEN`) | 32+ random chars (leave empty on fresh Bridge dir for Setup Wizard) |
| Agent register token | `MASTER_REGISTER_TOKEN` (alias `NRE_REGISTER_TOKEN`) | A different 32+ random string |
| Timezone for traffic rollups | `NRE_TIMEZONE` | IANA timezone (e.g., `UTC`, `Asia/Shanghai`, `America/New_York`) |
| Public HTTPS panel URL | `NRE_PUBLIC_URL` | e.g., `https://panel.example.com` (used in Agent join commands) |
| Random path for temp HTTP | `NRE_PANEL_PUBLIC_PATH` | e.g., `/panel-a1b2c3d4` (does not replace HTTPS) |
| Cloudflare DNS-01 issuance | `ACME_DNS_PROVIDER` + `CF_TOKEN` | `ACME_DNS_PROVIDER=cf` + scoped Cloudflare API Token |

### Advanced Variables (Production, Multi-Node & Tuning)

| Goal | Variable |
| --- | --- |
| Pin Secret Vault master key | `PANEL_VAULT_MASTER_KEY` + `PANEL_VAULT_KEY_ID` |
| Dedicated read-only Prometheus token | `NRE_METRICS_TOKEN` |
| Switch to PostgreSQL / MySQL | `NRE_DATABASE_DRIVER` + `NRE_DATABASE_DSN` |
| External Internal PKI master key | `NRE_PKI_MASTER_KEY_FILE` |
| Dedicated Agent TLS control listener | `NRE_AGENT_CONTROL_LISTEN` + `NRE_CONTROL_TRANSPORT_MODE` |
| Upstream HTTP/2 & stream resume tuning | `NRE_HTTP2_ENABLED` / `NRE_HTTP_STREAM_RESUME_ENABLED` |
| Access log & global HTTP/3 defaults | `NRE_ACCESS_LOG_ENABLED` / `NRE_HTTP3_ENABLED` |
| Disable traffic stats module | `NRE_TRAFFIC_STATS_ENABLED=false` |

## Control Plane

| Variable | Default | Description |
| --- | --- | --- |
| `NRE_PANEL_TOKEN` (alias `API_TOKEN`) | Conditionally required | Panel login & API token. If both panel and register tokens are unset on an empty data directory, the control plane enters First-Run Setup Mode and writes `<DataDir>/bootstrap.json` (`0600`). Refuses to start with placeholder values or when existing state is detected without tokens. |
| `NRE_REGISTER_TOKEN` (aliases `MASTER_REGISTER_TOKEN`, `PANEL_REGISTER_TOKEN`, `API_TOKEN`) | Conditionally required | Legacy reusable Agent registration token. |
| `NRE_METRICS_TOKEN` | *(empty)* | Dedicated read-only scrape token accepted **only** on `GET`/`HEAD` `/api/metrics` and `/panel-api/metrics` (`Authorization: Bearer` or `X-Metrics-Token`). Can also be stored in Secret Vault as `system.metrics_token`. |
| `NRE_CONTROL_PLANE_ADDR` (aliases `PANEL_BACKEND_HOST` + `PANEL_BACKEND_PORT`) | `0.0.0.0:8080` | Control-plane listen address (Host Compose defaults to `127.0.0.1:8080`; Bridge Compose uses `0.0.0.0:8080`). |
| `NRE_PUBLIC_URL` | *(empty)* | Public HTTPS origin of the panel (e.g., `https://panel.example.com`). Used for Agent join commands and update URLs. |
| `NRE_PANEL_PUBLIC_PATH` | *(empty)* | Optional random path prefix (e.g., `/panel-a1b2c3d4`) for temporary plain-HTTP deployments. Does not replace HTTPS. |
| `NRE_TRUST_FORWARDED_HEADERS` | `false` | Trust `X-Forwarded-*` headers only when behind a reverse proxy that strips and rewrites client-supplied values. |
| `NRE_CONTROL_PLANE_DATA_DIR` (alias `PANEL_DATA_ROOT`) | `/opt/nginx-reverse-emby/panel/data` | Persistent data directory (SQLite DB, `bootstrap.json`, PKI, plugin cache). |
| `NRE_PKI_MASTER_KEY_FILE` | *(empty)* | Optional container-absolute path to an external Internal PKI master key (parent directory must be private and writable for atomic rotation). |
| `NRE_AGENT_CONTROL_LISTEN` / `NRE_AGENT_CONTROL_HOSTNAME` | *(empty)* | Optional dedicated TLS listener address and hostname for Internal PKI Agent control traffic. |
| `NRE_CONTROL_TRANSPORT_MODE` | `compat` | Agent control transport policy (`compat` or `strict`). |
| `NRE_ENABLE_LOCAL_AGENT` (alias `MASTER_LOCAL_AGENT_ENABLED`) | `true` | Run the embedded `local` Agent inside the control plane. |
| `NRE_LOCAL_AGENT_ID` / `NRE_LOCAL_AGENT_NAME` | `local` | Identifier and display name for the embedded local Agent. |
| `NRE_TIMEZONE` | `UTC` (binary) / `Asia/Shanghai` (Compose) | IANA timezone for traffic rollups, billing cycles, and panel timestamps. |
| `NRE_HEARTBEAT_INTERVAL` | `30s` | Control-plane heartbeat cadence reference. |
| `NRE_REVISION_APPLY_TIMEOUT` / `NRE_REVISION_DRAIN_TIMEOUT` | `1m` / `10m` | Revision apply and generation drain timeouts (can be overridden per Agent via `NRE_REVISION_AGENT_TIMEOUT_OVERRIDES` JSON). |
| `NRE_MARKETPLACE_REFRESH_TIMEOUT` | `30m` | Max duration for a marketplace Git refresh and verification cycle. |
| `HTTP_PROXY` / `HTTPS_PROXY` / `NO_PROXY` | *(empty)* | Optional outbound proxy for marketplace Git refreshes and control-plane HTTP clients. |

## Secret Vault

| Variable | Default | Description |
| --- | --- | --- |
| `PANEL_VAULT_MASTER_KEY` | Derived from `API_TOKEN` (or persisted in `bootstrap.json` by Setup Wizard) | Explicit 32-byte envelope key (64-hex, base64, or 32-byte literal). |
| `PANEL_VAULT_KEY_ID` | Key digest / `primary` (Compose) | Stable identifier for the active Vault key. Must change when rotating keys. |
| `PANEL_VAULT_PREVIOUS_MASTER_KEY` / `PANEL_VAULT_PREVIOUS_API_TOKEN` / `PANEL_VAULT_PREVIOUS_KEY_ID` | *(empty)* | Temporary inputs for one-time key rotation; remove after startup confirms migration. |

## Database

| Variable | Default | Description |
| --- | --- | --- |
| `NRE_DATABASE_DRIVER` | `sqlite` | `sqlite`, `postgres`, or `mysql`. |
| `NRE_DATABASE_DSN` | `<DataDir>/panel.db` (SQLite) | Connection string for PostgreSQL or MySQL. |

## Certificates, ACME & DDNS

| Variable | Default | Description |
| --- | --- | --- |
| `ACME_DNS_PROVIDER` | *(empty)* | Set to `cf` to enable Cloudflare ACME DNS-01 (required for both `cloudflare` domain mappings in the `cloudflare-dns` plugin and `CF_TOKEN` env fallback). Non-Cloudflare plugin providers work for ACME DNS-01 without setting `ACME_DNS_PROVIDER`. |
| `CLOUDFLARE_DNS_API_TOKEN` (aliases `CF_DNS_API_TOKEN`, `CF_TOKEN`, `CF_Token`) | *(empty)* | Global Cloudflare fallback API token when no plugin suffix mapping matches. |
| `NRE_MANAGED_CERT_RENEW_INTERVAL` | `24h` | Managed certificate renewal scan interval. |
| `NRE_MANAGED_CERT_ACME_TIMEOUT` | `60m` | Per-certificate ACME issuance/renewal timeout. |
| `NRE_DDNS_IP_PROBE_INTERVAL` | `5m` | Minimum interval between Agent public IP probes. |
| `NRE_DDNS_TTL` (alias `DDNS_TTL`) | `120` | Default DDNS record TTL (seconds). |
| `NRE_DDNS_TIMEOUT_MS` (alias `DDNS_TIMEOUT_MS`) | `15000` | Per-request DNS API timeout (ms). |
| `NRE_DDNS_INTERVAL_MS` (alias `DDNS_INTERVAL_MS`) | `300000` | Control-plane background DDNS sweep interval (ms). |
| `NRE_DDNS_API_BASE` (alias `DDNS_API_BASE`) | `https://api.cloudflare.com/client/v4` | Cloudflare API base URL override. |

## HTTP Upstream Transport & Relay

| Variable | Default | Description |
| --- | --- | --- |
| `NRE_HTTP2_ENABLED` | `true` | Enable HTTP/2 to upstream backends (`false` forces HTTP/1.1 upstream; does not disable client HTTP/2). |
| `NRE_HTTP_DIAL_TIMEOUT` / `NRE_HTTP_TLS_HANDSHAKE_TIMEOUT` / `NRE_HTTP_RESPONSE_HEADER_TIMEOUT` | `30s` / `10s` / `30s` | Default upstream HTTP timeouts (overridable per Web Service). |
| `NRE_HTTP_IDLE_CONN_TIMEOUT` / `NRE_HTTP_KEEP_ALIVE` / `NRE_HTTP_MAX_CONNS_PER_HOST` | `90s` / `30s` / `64` | Upstream connection pool tuning. |
| `NRE_HTTP_STREAM_RESUME_ENABLED` / `NRE_HTTP_STREAM_RESUME_MAX_ATTEMPTS` / `NRE_HTTP_SAME_BACKEND_RETRY_ATTEMPTS` | `true` / `2` / `1` | Interrupted download/stream resume and idempotent retry settings. |
| `NRE_BACKEND_FAILURE_BACKOFF_BASE` / `NRE_BACKEND_FAILURE_BACKOFF_LIMIT` | `1s` / `15s` | Exponential backoff bounds after backend failures. |
| `NRE_RELAY_DIAL_TIMEOUT` / `NRE_RELAY_HANDSHAKE_TIMEOUT` / `NRE_RELAY_FRAME_TIMEOUT` / `NRE_RELAY_IDLE_TIMEOUT` | `5s` / `5s` / `5s` / `2m` | Relay tunnel timeout settings. |

## Traffic Accounting & Standalone Agent

| Variable | Default | Description |
| --- | --- | --- |
| `NRE_TRAFFIC_STATS_ENABLED` | `true` | Enable or disable traffic accounting and quota enforcement. |
| `NRE_TRAFFIC_CLEANUP_INTERVAL` | `24h` | Traffic history cleanup cadence (`0`/`off`/`disabled` to disable). |
| `NRE_TRAFFIC_INTERFACES` | *(empty = all)* | Comma-separated interface names to monitor on the Agent. |
| `NRE_ACCESS_LOG_ENABLED` | `true` | Global Agent default for bounded local HTTP/L4 access logs (overridable per Service). |
| `NRE_HTTP3_ENABLED` | `false` | Global Agent default for HTTP/3 (QUIC) ingress (overridable per HTTPS Web Service). |
| `NRE_AGENT_ID` / `NRE_AGENT_NAME` / `NRE_AGENT_TOKEN` / `NRE_MASTER_URL` / `NRE_DATA_DIR` | *(set by join script)* | Standalone Agent identity, control-plane URL, and data directory (`/var/lib/nre-agent` on Linux; `%ProgramData%\nre-agent` or `%LOCALAPPDATA%\nre-agent` on Windows). |
| `NRE_HEARTBEAT_INTERVAL` (Agent) | `10s` | Agent heartbeat sync cadence. |
