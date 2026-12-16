---
description: Configure HTTP and HTTPS reverse proxy rules with automatic ACME TLS, per-rule HTTP/3, HTTP-to-HTTPS redirect, bcrypt Basic Auth, response headers, security presets, CORS, upstream TLS/SNI, and per-rule timeouts.
---

# HTTP / HTTPS Reverse Proxy

HTTP rules route requests by domain to one or more upstream backends (or Agent HTTP backend provider plugins) with automatic HTTPS, HTTP/3, authentication, header manipulation, CORS, WASM security policies, and interrupted stream resume.

## Prerequisites

- Control plane [deployed](../getting-started/deploy.md) and reachable
- Frontend domain DNS pointing to the target Agent node (`local` for single-server setups)
- TCP `80` / `443` (and UDP `443` for HTTP/3) open in host and cloud firewalls

## Creating an HTTP Rule

Navigate to **Traffic Management → HTTP Rules**, select the target Agent (e.g., `local`), and click **Add Rule**.

### Core Fields

| Field | Example | Notes |
| --- | --- | --- |
| **Frontend URL** | `https://app.example.com` | Select `http://` or `https://`; choosing `https://` triggers automatic ACME certificate issuance |
| **Backends** | `https://origin.example.net` or plugin provider | Add one or more backend URLs (with load-balancing strategy) or select an installed `http.backend-provider` plugin (`webdav`, `doh`, `accelerator-sources`) |
| **Tags** | `web`, `prod` | Optional labels for filtering |
| **Enabled** | On | Rules only take effect when enabled |

## General-Purpose HTTP Proxy Capabilities

### HTTP-to-HTTPS Redirect (`redirect_http_to_https`)

Available on `https://` rules. When enabled, the control plane automatically synthesizes a `:80` HTTP redirect route for the same domain without violating same-port constraints:

- Supported redirect status codes (`redirect_http_status`): **`301`** (Moved Permanently) or **`308`** (Permanent Redirect, preserving HTTP method/body).
- Conflict guard: if an explicit `:80` HTTP rule already binds the same host on that node, saving is rejected with a clear conflict error.

### Per-Rule HTTP/3 (`http3_enabled`)

Enable or disable HTTP/3 (QUIC) individually per HTTPS rule (or rely on the node's global `NRE_HTTP3_ENABLED` default):

- Active HTTP/3 rules serve QUIC on UDP 443 and emit `Alt-Svc` headers so browsers upgrade seamlessly while keeping HTTP/1.1 and HTTP/2 working.
- In Bridge Compose (`docker-compose.bridge.yaml`), `443:443/udp` is mapped by default.

### HTTP Basic Auth (`basic_auth`)

Protect any HTTP/HTTPS site with built-in HTTP Basic Authentication:

- Configure a `realm` and one or more username/password pairs.
- Passwords are stored as **bcrypt** hashes and **redacted on read** — hashes are never returned by read APIs.
- **Execution order**: Basic Auth executes **after** WASM `policy_ref` evaluation (`waf`, `ip-policy`, `rate-limit`), so brute-force or blocked clients are stopped by policy plugins before reaching authentication.

### Response Headers, Security Presets & CORS

- **Custom Response Headers (`response_headers`)**: Apply ordered `set`, `add`, or `delete` operations on upstream responses.
- **Security Header Presets (`security_headers`)**:
  - **HSTS**: `hsts`, `hsts_max_age`, `hsts_include_subdomains`, `hsts_preload`
  - **`X-Frame-Options`** (`x_frame_options`)
  - **`Referrer-Policy`** (`referrer_policy`)
- **CORS (`cors`)**: Configure `allow_origins`, `allow_methods`, `allow_headers`, `expose_headers`, `allow_credentials`, and `max_age`. Handles `OPTIONS` preflight requests directly at the proxy layer.

### Upstream TLS, SNI & Per-Rule Timeouts

- **Upstream TLS (`upstream_tls`)**:
  - `insecure_skip_verify`: allow self-signed or private-CA HTTPS upstreams on a per-rule basis without weakening global verification.
  - `server_name`: override the TLS SNI hostname sent to the upstream.
- **Per-Rule Timeouts (`timeouts`)**: Override `dial_ms`, `tls_handshake_ms`, and `response_header_ms` per rule; pooled per-rule transports are used under the hood. Unset values inherit the Agent's global `NRE_HTTP_*` defaults.

### Additional Options

| Option | Description |
| --- | --- |
| **Policy Binding (`policy_ref`)** | Attach official WASM policies (`waf`, `ip-policy`, `rate-limit`); inline capability cards let you install/enable or jump directly to plugin settings |
| **Access Log Toggle (`access_log_enabled`)** | Inherits node default (`NRE_ACCESS_LOG_ENABLED`, default `true`) when unset; toggle per rule to reduce noise on high-volume media streams |
| **Request Headers (`custom_headers` / `pass_proxy_headers` / `user_agent`)** | Inject headers to upstream, forward proxy headers, or customize User-Agent; restrict trusted `X-Forwarded-For` peers with `trusted_proxy_ranges` |
| **Proxy 302/307 Redirects (`proxy_redirect`)** | Rewrites backend redirect `Location` headers to the frontend domain (disable for OAuth callbacks or external redirects) |
| **Egress Profile (`egress_profile_id`)** | Route upstream connections through a configured `direct`, `socks`, or `http` [Egress Profile](./egress-profiles.md) |
| **Relay Layers (`relay_layers`)** | Forward traffic through one or more encrypted [Relay Tunnel](./relay.md) layers |
| **Rillight Acceleration** | Optional multi-connection upstream pull acceleration for compatible Rillight media players on long-haul links |

## Self-Proxying the Panel Over HTTPS

By default, Host Compose binds the panel to `127.0.0.1:8080`. To expose the panel securely over HTTPS:

1. Create an HTTP rule on `local`:
   - **Frontend URL**: `https://panel.example.com`
   - **Backend URL**: `http://127.0.0.1:8080`
2. Once the certificate is active, set in Compose and restart:
   ```yaml
   environment:
     NRE_PUBLIC_URL: https://panel.example.com
     NRE_TRUST_FORWARDED_HEADERS: "true"
   ```

## Interrupted Stream Resume

The HTTP proxy includes built-in interrupted stream resume for downloads and video playback when the upstream supports `Accept-Ranges: bytes` and stable `ETag` or `Last-Modified` validators (configurable via `NRE_HTTP_STREAM_RESUME_*`).
