---
description: Complete guide to the Nginx-Reverse-Emby Official Plugin Ecosystem — all 10 Ed25519-signed plugins across security policies, infrastructure, networking, and HTTP backend providers.
---

# Official Plugin Ecosystem

Nginx-Reverse-Emby features a signed plugin marketplace and sandboxed execution runtime. Every official plugin is verified with Ed25519 signatures and runs under strict resource budgets (on Linux, the sandbox automatically sets `GOMEMLIMIT` to 75% of the plugin's memory budget).

Plugins fall into three execution models:

- **Agent WASM Policy (`nre:policy/v1`)**: Runs directly inside the Agent request/connection hot path (20 ms timeout, 16 MiB memory budget, fail-closed on error/budget exhaustion) with zero external process overhead.
- **Control-Plane / Agent RPC Service (`nre:rpc/v1`)**: Provides dedicated management pages (`ui.route`) and/or Agent execution faces (Docker Compose, Shadowsocks, managed networking).
- **HTTP Backend Provider (`http.backend-provider`)**: Selectable directly as a backend in HTTP rules — the host owns the private socket and public HTTPS listener so you never expose local plugin ports.

::: tip Inline Capability Shortcuts
HTTP Rule, L4 Rule, Certificate, and Agent DDNS forms surface inline capability cards for `waf`, `ip-policy`, `rate-limit`, and `cloudflare-dns` so you can install, enable, or bind official plugins without leaving your workflow.
:::

## All 10 Official Plugins

| Plugin ID | Name | Runtime & Extension Points | Summary |
| --- | --- | --- | --- |
| [`waf`](#1-waf-web-application-firewall) | Web Application Firewall | Control-plane RPC + Agent WASM (`ui.route`, `http.request`) | Observe/deny HTTP inspection, compiled managed rules, literal custom rules, exclusions, and events with timestamp & path |
| [`ip-policy`](#2-ip-policy-ip-geoip-policy) | IP Policy | Control-plane RPC + Agent WASM (`ui.route`, `http.request`, `l4.accept`) | Single IP, CIDR, GeoIP country, and China 31-province whitelist/allow/deny across HTTP, TCP, UDP, and managed plugins |
| [`rate-limit`](#3-rate-limit-gcra-rate-limiter) | Rate Limit | Agent WASM (`http.request`, `l4.accept`) | Fixed-capacity GCRA per-source and rule-global HTTP (429) & L4 new-connection rate limiter |
| [`cloudflare-dns`](#4-cloudflare-dns-multi-dns-credential-center) | Multi-DNS Credential Center | Control-plane RPC (`dns.provider`, `ui.route`) | Per-domain-suffix Vault-backed credentials for 10 DNS providers feeding ACME DNS-01 & DDNS |
| [`docker-app`](#5-docker-app-docker-compose-management) | Docker App | Control-plane + Agent RPC (`ui.route`, `resource.group`) | Compose YAML & `.env` authoring, `docker run` converter, multi-node fleet view, workspace files, logs, and S3 Backup Center |
| [`reverse-l4`](#6-reverse-l4-reverse-l4-tunnel) | Reverse L4 Tunnel | Control-plane RPC (`ui.route`, `resource.group`) | Publish NAT/private TCP & UDP services to public entry Agents over host-PKI reverse channels |
| [`shadowsocks-server`](#7-shadowsocks-server) | Shadowsocks Server | Control-plane + Agent RPC (`ui.route`, `resource.group`) | Host-managed TCP/UDP Shadowsocks & SS2022 accounts, SIP002/QR sharing, and GeoSite/GeoIP/CIDR dataset routing |
| [`webdav`](#8-webdav-file-sharing) | File Sharing (WebDAV) | Agent RPC (`http.backend-provider`) | Web file manager and `/dav/` WebDAV endpoint with per-user Basic Auth isolation or Bearer shared access |
| [`doh`](#9-doh-dns-over-https) | DNS over HTTPS | Agent RPC (`http.backend-provider`) | Zero-config RFC 8484 DoH (`/dns-query`) with optional custom upstreams |
| [`accelerator-sources`](#10-accelerator-sources-resource-accelerator) | Resource Accelerator | Agent RPC (`http.backend-provider`) | Zero-config Docker Registry, GitHub, Hugging Face, and npm proxy with offline Docker image pack export |

---

## Security Policy Plugins

### 1. `waf` (Web Application Firewall)

Dual-face package combining a control-plane RPC management page (**Security → Web Firewall**) with an Agent `nre:policy/v1` WASM guest (`http.request`):

- **Observe & Deny Modes**: Defaults to `observe` (log without blocking); switch globally or per HTTP entry to `deny`.
- **Bounded Rule Engine**: Build-time compiled managed rules covering path traversal, injection, XSS, and dangerous request traits, plus literal ASCII custom rules and path-prefix exclusions.
- **Security Events**: Heartbeat-ingested bounded events display **timestamp (`created_at`)**, **request path (`path`)**, node, rule ID, and disposition with filtering; clicking exclude from a false positive prefills both `rule_id` and `path_prefix`.

### 2. `ip-policy` (IP & GeoIP Policy)

Dual-face package (**Security → IP Policy** + Agent WASM `http.request` & `l4.accept`) enforcing uniform immutable access policies across HTTP, TCP, UDP, and managed plugin entrypoints without touching host firewalls:

- **Selectors**: Canonical IPv4/IPv6 addresses, masked CIDRs, GeoIP country datasets (V2Fly / Loyalsoldier GeoIP), and a **China 31-province whitelist** (`cn-11` through `cn-65`, backed by DB-IP City Lite).
- **Layered Evaluation**: Up to 256 global rules plus up to 64 per-entry overlay rules; deny rules always take precedence over allow rules, and configured province whitelists act as a hard gate before allow rules.
- **Diagnostics**: Event views show timestamp, request path, matched rule, and reason with filtering.

### 3. `rate-limit` (GCRA Rate Limiter)

Pure Agent `nre:policy/v1` WASM guest powered by the host's public `nre_host_monotonic_now` (`policy.monotonic-clock`) and `nre_host_state_cas` (`policy.atomic-state`) capabilities:

- **HTTP Admission**: Atomically checks a per-source bucket and an optional rule-global bucket using GCRA; rejections return HTTP `429 Too Many Requests` without consuming the other bucket.
- **L4 Admission**: Applies only to new TCP connections and new UDP flows; established sessions bypass admission.
- **Deterministic Isolation**: Counters are scoped to generation, policy, rule, and source, discarded deterministically on disable/generation rotation, and fail closed on capacity exhaustion or missing capability grants.

---

## Infrastructure & Networking Plugins

### 4. `cloudflare-dns` (Multi-DNS Credential Center)

Control-plane RPC plugin (**Infrastructure → Multi-DNS Credentials**) keeping its canonical ID (`cloudflare-dns`) and Vault schema while supporting **10 DNS providers**: `cloudflare`, `aliyun`, `dnspod-cn`, `dnspod-com`, `tencent-dns`, `route53`, `digitalocean`, `hetzner`, `porkbun`, and SSRF-guarded HTTPS `webhook`. See [Multi-DNS & DDNS](./multi-dns-ddns.md) for full details.

### 5. `docker-app` (Docker Compose Management)

Control-plane + Agent RPC plugin (**Infrastructure → Docker App**) managing Docker Compose stacks via the Agent's allowlisted local Compose proxy (no remote Docker socket exposure required):

- **Authoring & Conversion**: Built-in `docker run` → `compose.yaml` + `.env` converter (auto-extracting sensitive keys), dual-mode `.env` editor (Raw Text / Key-Value Table with `${VAR}` inspection), offline starter templates, pre-save Compose/`.env` diffs, and high-risk permission confirmation dialogs.
- **Fleet View & High-Latency Resilience**: Cross-node **All Nodes** fleet view, batch lifecycle actions, safe batch updates, visual 4-category disk cleanup (`docker system df`), and single-command batch runtime probing that preserves last-known running state with a neutral indicator if a transient probe times out.
- **Workspace Files & Logs**: Multi-language file editor (up to 1 MiB text), chunked binary upload/download (up to 32 MiB with SHA-256 verification), and an all-services merged log console with regex/level filtering.
- **S3 Backup Center**: Up to 16 named S3 repositories with scoped-secret credentials, zero-plaintext connection testing, remote `.meta.json` sync, and cross-node restore (including restoring deleted applications onto fresh nodes).

### 6. `reverse-l4` (Reverse L4 Tunnel)

Control-plane RPC plugin (**Network → Reverse L4**) publishing internal TCP or UDP services behind NAT onto public entry nodes:

- Automatically provisions an ordinary host L4 rule (`l4.rule`) on the public entry Agent and a host-managed encrypted reverse channel (`channel.reverse`) dialed outbound by the private exit Agent using Internal PKI (no plaintext option).
- Optionally routes the reverse channel through user-managed Relay listeners.
- Management UI displays live channel health (`online`, `offline`, `unknown`) and handles idempotent create, toggle, update, and delete.

### 7. `shadowsocks-server`

Control-plane + Agent RPC plugin (**Network → Shadowsocks Accounts**) running on the host's managed network runtime:

- **Protocols & Accounts**: Pure Go standard-library `aes-128-gcm`, `aes-256-gcm`, `2022-blake3-aes-128-gcm`, and `2022-blake3-aes-256-gcm`; per-user enable/disable/key rotation, automatic or custom share host, and SIP002 URI + QR sharing.
- **Dataset Routing**: Up to 16 scoped-secret upstreams and 64 ordered routing rules matching Host-managed GeoSite (including `category-ai-!cn`), GeoIP, CIDR, and custom HTTPS remote datasets to `direct`, `reject`, or an upstream. Includes TCP TLS SNI / HTTP `Host` sniffing, live upstream handshake testing, and secret-free JSON export/import.

---

## HTTP Backend Provider Plugins

Deploy any of the three plugins below to an Agent, then pick **Plugin Provider** as the backend inside an [HTTP Rule](./http-rules.md) to publish it on your HTTPS domain with zero local port exposure:

### 8. `webdav` (File Sharing)

Provides a modern web file browser and `/dav/` WebDAV server on your domain:
- Supports HTTP Basic Auth (each valid username gets its own isolated directory automatically) or `Authorization: Bearer <password>` (shared root access).
- Defaults to an instance-owned `share/` directory, or mounts an explicit absolute `root_path` into the Agent sandbox; stopping or closing never deletes user files.

### 9. `doh` (DNS over HTTPS)

Zero-configuration RFC 8484 DNS over HTTPS endpoint at `/dns-query`, with a built-in setup page at `/` and optional custom `upstreams`.

### 10. `accelerator-sources` (Resource Accelerator)

Zero-configuration mirror and proxy for developer ecosystems (self-contained web UI at `/`):
- **Docker Registry Proxy** + **Docker Hub search & offline image pack export** (up to 16 images per pack with headless `curl` download command).
- **GitHub & Hugging Face Acceleration** (`git clone`, raw/release downloads, Git LFS, `HF_ENDPOINT`).
- **npm Registry Proxy** (`npm config set registry https://<your-host>/npm/`).
