---
description: "Complete field reference for Service Center advanced settings across Web and Port services: defaults, editor sections, JSON paths, and strict validation constraints."
---

# Advanced Settings & Field Reference

The service detail **Settings** tab (and the wizard's optional **Expand Advanced Settings** drawer) organizes every capability into collapsible topic groups. Groups matching defaults stay collapsed; any modified group shows a **Customized** badge and summary, and saving presents a **Change Diff Confirmation** modal before committing.

All constraints below are enforced uniformly by `servicespec` on both create/update and `POST /api/services/preview`.

## 1. Basic Information & Nodes

| Field | JSON Path | Default | Notes & Constraints |
| --- | --- | --- | --- |
| Service Name | `name` | Defaults to domain or protocol:port | Editing `name` alone never creates a revision or re-issues certificates |
| Enabled | `enabled` | `true` | Disabling stops listening and closes active sessions on the next generation |
| Entry Node | `entry_agent_id` | Required | Public-facing Agent ID; changing it triggers a cross-node cutover |
| Service Node | `service_agent_id` | Empty (same as Entry Node) | Node dialing the backend; loopback/private backends resolve here |
| Cutover Mode | `cutover_mode` | `replace` | Cross-node entry moves only: `replace` (auto-retire old) or `parallel` (manual complete/cancel) |
| Tags | `tags` | `[]` | Editing `tags` alone never creates a revision |

## 2. Access Entry (`entry`)

### Web Services (`kind: "web"`)

| Field | JSON Path | Default | Notes & Constraints |
| --- | --- | --- | --- |
| Frontend URL | `entry.frontend_url` | Required | Valid `http://` or `https://` URL; unique per node/host/port |
| HTTP → HTTPS Redirect | `entry.redirect_http_to_https` | `true` in HTTPS wizard (`false` when omitted in direct API) | **HTTPS non-80 entries only**; checked for `:80` conflicts |
| Redirect Status | `entry.redirect_http_status` | `301` | `301` or `308` |
| HTTP/3 (QUIC) | `entry.http3_enabled` | Inherit node default | **HTTPS entries only**; emits `Alt-Svc` and serves QUIC on UDP 443 |

### Port Services (`kind: "port"`)

| Field | JSON Path | Default | Notes & Constraints |
| --- | --- | --- | --- |
| Protocol | `entry.protocol` | `tcp` | `tcp` or `udp` |
| Listen Mode | `entry.listen_mode` | `tcp` | `tcp` (standard), `tls_sni` (**TCP only**), `proxy` (SOCKS/HTTP entry) |
| Listen Host | `entry.listen_host` | `0.0.0.0` | IPv4 / IPv6 bind address |
| Start / End Port | `entry.listen_port` / `entry.listen_port_end` | Required / same as start | `1–65535`, `listen_port_end >= listen_port`, **max 1,000 ports per service**; rejects overlaps on same node/protocol/host |
| Backend Port Mode | `entry.backend_port_mode` | `offset` | Port range mapping: `offset` (1:1) or `fixed` (all ports to one backend port) |
| SNI Hosts | `entry.sni_hosts` | `[]` | `tls_sni` only; exact domains or leading wildcards (`*.example.com`), no IP literals, no conflicts on same host:port |
| SNI Default Fallback | `entry.sni_default` | `false` | `tls_sni` only; at most one fallback per host:port; require at least one SNI host or `sni_default: true` |
| Proxy Entry Auth | `entry.proxy_entry_auth` | Disabled | `proxy` only (`enabled`, `username`, `password`; empty password keeps stored secret on update); **UDP proxy requires an existing TCP proxy on the same host:port** |

## 3. Backends & Load Balancing (`backends` / `load_balancing`)

- **Web backends**: One or more `url` (`http://` / `https://`) or `plugin_provider` (`{instance_id, provider_id}`).
- **Port backends**: One or more `{host, port}` (not required for `proxy` listen mode).
- **Strategy (`load_balancing.strategy`)**: `adaptive` (default), `round_robin`, or `random`.

## 4. Access Control & Security (Web Services)

| Field | JSON Path | Default | Notes & Constraints |
| --- | --- | --- | --- |
| Basic Auth | `options.basic_auth` | Disabled | `enabled`, `realm`, `users[{username, password}]`; stored as bcrypt hashes (never echoed); runs after WASM policies |
| Security Headers | `options.security_headers` | Disabled | Off / Standard / Strict presets; `hsts`, `hsts_max_age`, `hsts_include_subdomains`, `hsts_preload`, `x_frame_options` (`SAMEORIGIN`/`DENY`), `referrer_policy` |
| Trusted Proxy Ranges | `options.trusted_proxy_ranges` | `[]` | Only trust `X-Forwarded-For` from these IP/CIDR ranges (e.g., upstream CDN) |

## 5. Request & Response (Web Services)

| Field | JSON Path | Default | Notes & Constraints |
| --- | --- | --- | --- |
| Custom Request Headers | `options.custom_headers` | `[]` | `[{name, value}]` attached/overwritten toward upstream |
| Custom Response Headers | `options.response_headers` | `[]` | `[{operation: "set"\|"add"\|"delete", name, value}]`; omitted `operation` defaults to `set`, and `delete` takes no value |
| CORS | `options.cors` | Disabled | `enabled`, `allow_origins`, `allow_methods`, `allow_headers`, `expose_headers`, `allow_credentials`, `max_age`; **`allow_credentials: true` forbids `*` in `allow_origins`** |

## 6. Performance, Protocol & Upstream (Web) / Tuning (Port)

### Web Services

| Field | JSON Path | Default | Notes & Constraints |
| --- | --- | --- | --- |
| Pass Proxy Headers | `options.pass_proxy_headers` | `false` in panel wizard (inherits `PROXY_PASS_PROXY_HEADERS`, default `true`, when omitted in direct API) | Forward `X-Forwarded-*` / `X-Real-IP` to upstream |
| Proxy Redirect | `options.proxy_redirect` | `true` | Rewrite upstream `302`/`307` `Location` headers to the entry domain |
| Rillight Acceleration | `options.rillight_acceleration` | `false` | Long-haul streaming optimization for Emby / Jellyfin (HTTPS only) |
| Custom User-Agent | `options.user_agent` | Empty (pass through) | Leave blank to preserve client `User-Agent` |
| Upstream TLS / SNI | `options.upstream_tls` | Standard verify | `insecure_skip_verify` (self-signed internal backends) and `server_name` (override SNI) |
| Upstream Timeouts (ms) | `options.timeouts` | `0` (inherit node default) | `dial_ms`, `tls_handshake_ms`, `response_header_ms` |

### Port Services (`options.tuning`)

| Field | JSON Path | Default | Notes & Constraints |
| --- | --- | --- | --- |
| PROXY Protocol | `options.tuning.proxy_protocol` | Disabled | **TCP only**; `decode`, `send`, and `trusted_peers` (IP/CIDR allowlist) |

## 7. Routing, Relay & Egress (`routing` / `egress_profile_id`)

| Field | JSON Path | Default | Notes & Constraints |
| --- | --- | --- | --- |
| Path Mode | `routing.path_mode` | `auto` | `auto`, `direct`, `relay` (auto single-hop), or `custom` (multi-hop) |
| Preferred Relay Port / Public Host | `routing.relay_listen_port` / `routing.relay_public_host` | Auto / node public host | Used only when creating a new dedicated service listener |
| Custom Relay Layers | `routing.relay_layers` | `[]` | 2D array of listener IDs (parallel candidates per hop, sequential hops); **max 32 expanded paths** |
| Relay Obfs | `routing.relay_obfs` | `false` | Valid only on Relay paths for Web or TCP Port services |
| Egress Profile | `egress_profile_id` | Empty (direct) | References an Egress Profile from **Advanced → Egress Profiles** |

## 8. Policies, Logging & Migration Preservation

| Field | JSON Path | Default | Notes & Constraints |
| --- | --- | --- | --- |
| WASM / Plugin Policy | `policy_ref` | Empty | `{id, overlay}`; serialized `overlay` JSON **must not exceed 128 KiB** |
| Access Log Toggle | `access_log_enabled` | `null` (inherit node default) | `true`, `false`, or `null` (inherits `NRE_ACCESS_LOG_ENABLED`) |
| Legacy Unmapped Fields | `options.legacy_unmapped` | Read-only (migration only) | Preserves any rule-era field that cannot map cleanly during migration or v1 backup import so nothing is ever silently dropped |
