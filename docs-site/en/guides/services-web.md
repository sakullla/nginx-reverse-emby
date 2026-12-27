---
description: "Publish and manage HTTP/HTTPS Web Services in the Service Center: wizard templates, automatic HTTPS and redirects, defaults, multi-backend LB, plugin providers, security headers, CORS, upstream TLS/timeouts, Rillight, and stream resume."
---

# Web Services (HTTP / HTTPS)

Choose a **web service** to open a site such as `https://app.example.com` in a browser. For a game port or TLS passthrough, use [port forwarding](./services-port.md). New here? [Follow the website walkthrough](../getting-started/quickstart.md#website).

The API uses `kind: "web"`. Return to service settings to configure multiple backends, access control, routing and timeouts.

## Prerequisites

- Control plane deployed per the [Deployment Guide](../getting-started/deploy.md) with at least one online node (`local` is built in).
- Domain DNS pointing to your entry node, with TCP `80` / `443` open (plus UDP `443` if enabling HTTP/3).

## Publishing a Web Service via the Wizard

Create a service under **Services** or go to `/services/new`. Check the following details. Keep any preselected settings that fit your setup.

### 1. Type & Scenario Template

Choose a web service and optionally select an editable preset.

| Template | Best For | Pre-filled Highlights |
| --- | --- | --- |
| **Emby / Jellyfin Media** | Media servers | Targets port 8096, enables HTTP→HTTPS redirect and Rillight playback acceleration |
| **NAS / Internal Admin UI** | Synology, NAS, router UIs | Proxies private HTTP admin interfaces with automatic HTTPS |
| **Website / Blog / API** | General web apps & APIs | Standard HTTPS setup with redirect and HTTP/3 ready |
| **Custom Web Service** | Any HTTP/HTTPS workload | Clean slate for custom configuration |

![Publish Web Service Wizard](/screenshots/panel-service-wizard-web.png)

### 2. Backend & Nodes

- **Entry Node (`entry_agent_id`)**: Public-facing node browsers connect to (`local` for single-host).
- **Service Node (`service_agent_id`)**: Node that dials the backend; leave blank on a single host (same as Entry Node).
- **Backends (`backends`)**: Supports multiple backends with **Adaptive**, **Round Robin**, or **Random** load balancing, from two sources:
  - **HTTP / HTTPS URL**: e.g. `http://127.0.0.1:8096` or `https://origin.example.net`.
  - **Plugin Provider (`plugin_provider`)**: Select an installed `http.backend-provider` instance (`webdav`, `doh`, `accelerator-sources`) without manually wiring local ports.

::: tip Localhost and Private Backend Addresses
Enter the existing app URL reachable from the service node. Its `127.0.0.1` refers to that machine or container. For connections from a container to the host, [check the address table](../getting-started/quickstart.md#address).
:::

### 3. Access Entry

- **Frontend URL (`entry.frontend_url`)**: Pick `https://` (recommended) or `http://` and enter the full domain, e.g. `https://media.example.com`.
- **Service Name (`name`)**: Optional; defaults to the frontend domain.

### 4. Path & HTTPS

- **Path Mode (`routing.path_mode`)**: Defaults to `auto`.
  - Same entry & service node → direct delivery (no Relay listener created).
  - Cross-node private backend or unreachable from entry → automatically creates or reuses a single-hop Relay listener (never modifies existing shared listeners).
- **Automatic HTTPS**: For `https://` entries, the control plane reuses a matching valid certificate or issues one via configured HTTP-01 / DNS-01. **Certificate issuance failures never silently downgrade to HTTP** — your inputs are preserved and the detail page surfaces the exact failure and a Retry action.
- **Defaults on Creation**:
  - `redirect_http_to_https`: Enabled (`true`, status `301`) by default for HTTPS entries; toggleable directly on the Confirm step (or switchable to `308`).
  - `pass_proxy_headers`: Defaults to **`false`**; toggle on under Advanced Settings or **Settings → Upstream & Timeouts** when your backend expects `X-Forwarded-*` / `X-Real-IP`.
  - `proxy_redirect`: Defaults to **`true`**, rewriting upstream `302`/`307` `Location` headers to your public domain.

### 5. Confirm Plan & Publish

Review the public domain, app address, path, listener and certificate plan. `POST /api/services/preview` previews changes without saving. Resolve any port or domain conflicts before publishing. After a timeout, look up the domain in Services before submitting again.

Once the nodes apply the change, open the new URL from an external network. Check the certificate and try a real task such as signing in. [Troubleshoot domains, entry and backends](../operations/troubleshooting.md#website).

![Confirm Publish Plan Preview](/screenshots/panel-service-wizard-confirm.png)

## Key Web Service Capabilities

All advanced capabilities remain available in the wizard's optional Advanced drawer and the service's **Settings** tab (see [Advanced Settings & Field Reference](./services-advanced.md) for full details):

| Capability | Editor Section | Highlights |
| --- | --- | --- |
| **HTTP → HTTPS Redirect** | Entry | HTTPS non-80 only; `301` or `308`; validates against `:80` conflicts |
| **Per-Service HTTP/3 (QUIC)** | Performance & Protocol | HTTPS only; emits `Alt-Svc` and serves QUIC on UDP 443 (map `443/udp` in Bridge mode) |
| **HTTP Basic Auth** | Access & Security | Multi-user bcrypt storage (hashes never echoed); evaluated after WASM policies |
| **Security Header Presets** | Access & Security | Standard / Strict presets for HSTS, `X-Frame-Options`, and `Referrer-Policy` |
| **Custom Request / Response Headers** | Request & Response | Attach upstream headers; `set` / `add` / `delete` client response headers |
| **CORS** | Request & Response | `allow_origins`, `allow_methods`, `allow_headers`, `expose_headers`, `allow_credentials`, `max_age`, and built-in `OPTIONS` preflight |
| **Upstream TLS / SNI / Timeouts** | Upstream & Timeouts | `insecure_skip_verify`, `server_name` override, `dial_ms`, `tls_handshake_ms`, `response_header_ms` |
| **Rillight Media Acceleration** | Performance & Protocol | Optimizes long-haul Emby / Jellyfin streaming & recovery |
| **Web service policies** | Access & Security / Policy & Logging | Select `waf` or `rate-limit`. With the combined WAF, a site can inherit the global Web mode, observe, block or turn off Web checks. IP rules remain independent. The per-site Web overlay limit is 32 KiB. |
| **Egress Profile & Multi-Hop Relay** | Routing & Relay | Attach `direct`/`socks`/`http` Egress Profile or custom `relay_layers` (≤32 expanded paths) |
| **Access Log Toggle** | Policy & Logging | Per-service override over node `NRE_ACCESS_LOG_ENABLED` |

## Self-Proxying the Panel with HTTPS

By default, Host Compose binds the panel to `127.0.0.1:8080`. After signing in via SSH tunnel:

1. Open **Services → Publish Service** and choose **Publish a Website (HTTP / HTTPS)**.
2. Set Entry Node = `local`, Backend = `http://127.0.0.1:8080`, Frontend URL = `https://panel.example.com`.
3. Ensure DNS points to your VPS and ports 80/443 are open, then publish and wait for **Active**.
4. Add to `docker-compose.yaml` and run `docker compose up -d`:

```yaml
environment:
  NRE_PUBLIC_URL: https://panel.example.com
  NRE_TRUST_FORWARDED_HEADERS: "true"
```

Agent join scripts and update package URLs will then automatically use your HTTPS panel URL.

## Stream Resume

Web Services include automatic interrupted-stream recovery for downloads and media playback when the upstream supports `Accept-Ranges: bytes` and returns a stable `ETag` or `Last-Modified`. See [Environment Variables](../reference/environment-variables.md) for tuning knobs.
