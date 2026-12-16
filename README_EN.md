# Nginx-Reverse-Emby

[简体中文](./README.md) | **English**

[![Docker Build](https://github.com/sakullla/nginx-reverse-emby/actions/workflows/docker-build.yml/badge.svg)](https://github.com/sakullla/nginx-reverse-emby/actions/workflows/docker-build.yml)
[![Docker Pulls](https://img.shields.io/docker/pulls/sakullla/nginx-reverse-emby?color=blue)](https://hub.docker.com/r/sakullla/nginx-reverse-emby)
[![Docs](https://img.shields.io/badge/docs-GitHub%20Pages-brightgreen)](https://sakullla.github.io/nginx-reverse-emby/en/)
[![License: GPL v3](https://img.shields.io/badge/license-GPLv3-blue)](./LICENSE)
[![GitHub Stars](https://img.shields.io/github/stars/sakullla/nginx-reverse-emby?style=social)](https://github.com/sakullla/nginx-reverse-emby/stargazers)

**General-purpose HTTP/HTTPS reverse proxy + L4 TCP/UDP forwarding control plane (pure Go, zero Nginx dependency) — manage multi-node proxies, automatic HTTPS, official plugins, Multi-DNS, alerts, and observability from a single Web panel with no hand-written config files.**

* **Full-Featured HTTP/HTTPS Proxy** → Automatic ACME certificates (HTTP-01 & Multi-DNS DNS-01), per-rule HTTP/3 (QUIC + `Alt-Svc`), HTTP-to-HTTPS redirects (`301`/`308`), bcrypt Basic Auth, custom response headers / security presets / CORS preflight, per-rule upstream TLS/SNI/timeouts, and interrupted stream resume.
* **Advanced L4 TCP/UDP Forwarding** → Single ports or bounded port ranges (`offset`/`fixed`, up to 1,000 ports per rule), TCP TLS SNI passthrough (`tls_sni` without terminating TLS), multi-backend load balancing, PROXY Protocol (with `trusted_peers`), proxy entry mode, and encrypted multi-hop Relay tunnels.
* **Zero-Friction Onboarding & Cross-Platform Agents** → Ready-to-run Bridge Compose (`docker-compose.bridge.yaml`), first-run Web Setup Wizard guarded by a one-time `setup_code`, built-in `local` agent, and one-line join installers for Linux, macOS, and Windows (`/join-agent.ps1`).
* **Official Plugin Ecosystem, Alerting & Observability** → 10 signed official plugins (`waf`, `ip-policy`, `rate-limit`, `cloudflare-dns` Multi-DNS, `docker-app`, `reverse-l4`, `shadowsocks-server`, `webdav`, `doh`, `accelerator-sources`), Secret Vault-backed Alert Center (Webhook/Telegram/SMTP/Bark), on-demand Access & Agent Runtime Logs, Global Audit Logs, and Prometheus business metrics (`NRE_METRICS_TOKEN`).

*Media servers like Emby / Jellyfin are just one common use case — the rule and service model works for any HTTP/HTTPS web application and TCP/UDP service.*

### One-Line Install (Linux VPS)

```bash
curl -fsSL https://raw.githubusercontent.com/sakullla/nginx-reverse-emby/main/scripts/deploy-compose.sh | sh
```

📖 [English Docs](https://sakullla.github.io/nginx-reverse-emby/en/) · 🇨🇳 [中文文档](https://sakullla.github.io/nginx-reverse-emby/) · 🚀 [Quick Start](https://sakullla.github.io/nginx-reverse-emby/en/getting-started/quickstart) · 🐳 [Docker Hub](https://hub.docker.com/r/sakullla/nginx-reverse-emby) · ⭐ [Star on GitHub](https://github.com/sakullla/nginx-reverse-emby)

***

## Table of Contents

* [Core Capabilities](#core-capabilities)
* [Quick Start](#quick-start)
* [Manual Deployment & Web Setup Wizard](#manual-deployment--web-setup-wizard)
* [Joining Remote Agents (Linux / macOS / Windows)](#joining-remote-agents-linux--macos--windows)
* [Official Plugin Ecosystem](#official-plugin-ecosystem)
* [Alerts & Observability](#alerts--observability)
* [Security Notes](#security-notes)
* [Documentation](#documentation)
* [Local Development](#local-development)
* [Contributing & License](#contributing--license)

## Core Capabilities

| Capability | Details |
| --- | --- |
| **HTTP / HTTPS Reverse Proxy** | Domain-based routing with automatic ACME TLS, per-rule HTTP/3 (QUIC + `Alt-Svc`), HTTP→HTTPS redirect synthesis (`301`/`308`), bcrypt Basic Auth (runs after WASM policy evaluation), custom response headers (`set`/`add`/`delete`), security header presets (HSTS, `X-Frame-Options`, `Referrer-Policy`), CORS preflight, per-rule upstream TLS/SNI/timeouts, and stream resume |
| **L4 TCP / UDP Forwarding** | Single port or bounded port range forwarding (`offset` / `fixed` backend mapping, up to 1,000 ports per rule), shared-listener TCP TLS SNI passthrough (`tls_sni`), multi-backend load balancing, PROXY Protocol decode/send with `trusted_peers`, and SOCKS/HTTP proxy entry |
| **Unified Services** | Service-centric workflow orchestrating entry URL, reachability probes, certificate readiness, direct vs. Relay path transitions, and safe old-entry retirement |
| **Multi-Node Agents** | Embedded `local` agent out of the box; remote agents on Linux (`amd64`/`arm64`), macOS, and Windows (`amd64`/`arm64`) connect outbound to the control plane — works behind NAT without public IPs |
| **Egress Profiles & Relay Mesh** | Attach `direct`, `socks`, or `http` Egress Profiles per rule, or chain encrypted mTLS Relay listeners (TLS/TCP and QUIC) across multiple hops |
| **Multi-DNS, DDNS & Certificates** | HTTP-01, Cloudflare env fallback, and the `cloudflare-dns` Multi-DNS Credential Center (Cloudflare, AliDNS, DNSPod CN/Com, Tencent Cloud DNS, AWS Route 53, DigitalOcean, Hetzner, Porkbun, and SSRF-guarded HTTPS Webhook) for ACME DNS-01 and Agent DDNS |
| **Official Plugin Ecosystem** | 10 Ed25519-signed official plugins running in sandboxed control-plane RPC or Agent WASM/RPC runtimes |
| **Alert Notification Center** | Secret Vault-backed Webhook, Telegram, SMTP, and Bark channels covering node offline/recovery, traffic quota warning/block/recovery, certificate expiry/renewal failure, and internal PKI alerts with cooldown deduplication, retries, and delivery history |
| **Logs & Prometheus Metrics** | Bounded Agent HTTP/L4 access logs and process logs fetched on demand over the task stream, filterable control-plane CRUD audit logs, and `/api/metrics` Prometheus business metrics with dedicated read-only `NRE_METRICS_TOKEN` |
| **Traffic Accounting & Quotas** | Interface-level inbound/outbound/total accounting with monthly quotas, enforcement blocking, billing cycles, and calibration |

The default runtime is a **pure Go control-plane container** with an embedded `local` Go Agent — **Nginx is no longer required** (the repository keeps its historical name).

On Linux, the plugin sandbox automatically sets `GOMEMLIMIT` to 75% of each plugin's memory budget (e.g., 384 MiB for a 512 MiB budget) with no user configuration needed. See [TESTING.md](TESTING.md) for isolated capacity verification commands.

## Quick Start

### Prerequisites

1. A host running Docker and Docker Compose
2. (Recommended) A domain with DNS pointing to your host, with TCP `80` / `443` (and UDP `443` for HTTP/3) open
3. An upstream service reachable from the proxy host (e.g., `https://origin.example.net` or `http://192.168.1.100:8096`)

Verify upstream reachability from the host first:

```bash
curl -I https://origin.example.net
```

### Option 1: One-Line Install Script (Linux VPS, Host Networking)

```bash
curl -fsSL https://raw.githubusercontent.com/sakullla/nginx-reverse-emby/main/scripts/deploy-compose.sh | sh
```

The script creates the deployment directory, generates random tokens, and starts the stack. Interactive prompts are minimal:

1. **Panel domain**: enter a domain pointing to this host, or press Enter for temporary HTTP access.
2. **Cloudflare API Token** (optional): enables DNS-01 verification; skip to use HTTP-01.

Save the printed **panel URL** and **Panel token** at the end.

For non-interactive / CI deployments:

```bash
curl -fsSL https://raw.githubusercontent.com/sakullla/nginx-reverse-emby/main/scripts/deploy-compose.sh | \
  sh -s -- --domain panel.example.com --cf-token YOUR_CF_TOKEN --yes --non-interactive
```

### Option 2: Bridge Port-Mapping Compose + First-Run Web Setup Wizard

Ideal for Docker Desktop (macOS/Windows), restricted containers, or any host where `network_mode: host` is undesirable. [`docker-compose.bridge.yaml`](docker-compose.bridge.yaml) maps panel port `8080`, HTTP `80`, HTTPS `443/tcp`, and HTTP/3 `443/udp`, and injects `host.docker.internal:host-gateway` so rules can proxy host services cleanly:

```bash
mkdir -p nginx-reverse-emby && cd nginx-reverse-emby
curl -O https://raw.githubusercontent.com/sakullla/nginx-reverse-emby/main/docker-compose.bridge.yaml
mkdir -p data
docker compose -f docker-compose.bridge.yaml up -d
```

When `./data` is empty and both `API_TOKEN` and `MASTER_REGISTER_TOKEN` are unset, the control plane starts in **First-Run Setup Mode** and prints a one-time setup code to the container logs:

```bash
docker compose -f docker-compose.bridge.yaml logs | grep "One-time Setup Code"
```

Open `http://<host>:8080` in your browser, enter the one-time `setup_code`, and either auto-generate or supply custom `panel_token` and `register_token` values (minimum 16 characters, non-placeholder). Completing the wizard atomically writes `./data/bootstrap.json` (`0600`), initializes the Secret Vault master key, and permanently locks Setup Mode.

### Create Your First HTTPS Reverse Proxy Rule

1. Open **Traffic Management → HTTP Rules**, select the `local` node, and click **Add Rule**.
2. Set **Frontend URL** to `https://app.example.com` and **Backend URL** to `https://origin.example.net` (or `http://host.docker.internal:8096` in Bridge mode).
3. Optional toggles right in the rule form: **HTTP→HTTPS Redirect** (`301`/`308`), **HTTP/3 (QUIC)**, **Basic Auth**, **Security Headers / CORS**, and **Access Log**.
4. Save and enable the rule. The `local` agent syncs automatically and issues an ACME certificate.

Run a read-only connectivity check from the proxy node if needed:

```bash
curl -fsSL https://raw.githubusercontent.com/sakullla/nginx-reverse-emby/main/scripts/check-proxy.sh -o check-proxy.sh
sh check-proxy.sh --upstream https://origin.example.net --frontend https://app.example.com
```

## Manual Deployment & Web Setup Wizard

For host-network manual Compose deployment:

```bash
mkdir -p nginx-reverse-emby && cd nginx-reverse-emby
curl -O https://raw.githubusercontent.com/sakullla/nginx-reverse-emby/main/docker-compose.yaml
mkdir -p data
```

Configure `.env` (see [`.env.example`](.env.example), `chmod 600 .env`) with distinct 32+ character random tokens — `docker-compose.yaml` enforces required `${API_TOKEN:?...}` and `${MASTER_REGISTER_TOKEN:?...}` interpolation. If you want zero-env startup into the First-Run Web Setup Wizard, use [`docker-compose.bridge.yaml`](docker-compose.bridge.yaml) (or change `:?` to `:-` in your copy of `docker-compose.yaml`):

```yaml
environment:
  API_TOKEN: <panel-login-token>
  MASTER_REGISTER_TOKEN: <remote-agent-register-token>
  NRE_TIMEZONE: UTC
```

Start the stack:

```bash
docker compose up -d
```

Host Compose binds the panel to `127.0.0.1:8080` by default. Open an SSH tunnel for first-time login:

```bash
ssh -L 8080:127.0.0.1:8080 root@<SERVER_IP>
```

Then configure a self-proxy rule (`https://panel.example.com` → `http://127.0.0.1:8080`) on `local` and set `NRE_PUBLIC_URL=https://panel.example.com` and `NRE_TRUST_FORWARDED_HEADERS="true"`.

## Joining Remote Agents (Linux / macOS / Windows)

Open **Agents → Join Agent** in the panel to generate a one-time enrollment token and copy the platform command:

* **Linux (systemd)** — `amd64` / `arm64`:
  ```bash
  curl -fsSL https://panel.example.com/panel-api/public/join-agent.sh | sh -s -- \
    --register-token '<TOKEN>' \
    --install-systemd
  ```
* **macOS (launchd)** — `amd64` / `arm64`:
  ```bash
  curl -fsSL https://panel.example.com/panel-api/public/join-agent.sh | sh -s -- \
    --register-token '<TOKEN>' \
    --install-launchd
  ```
* **Windows (PowerShell)** — `amd64` / `arm64` (verifies `.manifest.json` SHA-256 & size, applies restricted Windows ACLs, and installs a background Scheduled Task / Service):
  ```powershell
  & ([scriptblock]::Create((irm 'https://panel.example.com/join-agent.ps1'))) -RegisterToken 'TOKEN' -InstallService
  ```
  Uninstall on Windows: `.\join-agent.ps1 -Uninstall`.

Because Agents always dial outbound to the control plane, nodes behind NAT or private networks work without opening inbound management ports.

## Official Plugin Ecosystem

Install signed official plugins directly from the panel's **Plugins / Marketplace** view:

| Plugin ID | Name | Runtime / Scope | What It Provides |
| --- | --- | --- | --- |
| `waf` | Web Application Firewall | Control-plane RPC + Agent WASM (`nre:policy/v1`) | HTTP request inspection (observe/deny), compiled managed rules, literal custom rules, exclusions, and security events with timestamp & path |
| `ip-policy` | IP Policy | Control-plane RPC + Agent WASM (`nre:policy/v1`) | CIDR, GeoIP country, and China province whitelist/allow/deny enforcement across HTTP, TCP, UDP, and managed plugin entries |
| `rate-limit` | Rate Limit | Agent WASM (`nre:policy/v1`) | Fixed-capacity GCRA per-source and rule-global HTTP (429) & L4 new-connection rate limiting powered by `policy.monotonic-clock` and `policy.atomic-state` |
| `cloudflare-dns` | Multi-DNS Credential Center | Control-plane RPC (`dns.provider`) | Per-domain-suffix Vault-backed DNS credentials for Cloudflare, AliDNS, DNSPod CN/Com, Tencent Cloud DNS, AWS Route 53, DigitalOcean, Hetzner, Porkbun, and SSRF-guarded HTTPS Webhook |
| `docker-app` | Docker App | Control-plane + Agent RPC | Compose YAML & `.env` authoring (`docker run` converter), fleet view, live runtime probes, workspace file manager, log diagnostics, and S3 Backup Center |
| `reverse-l4` | Reverse L4 Tunnel | Control-plane RPC | Publish private/NAT TCP & UDP services to public entry nodes via host-managed PKI reverse channels |
| `shadowsocks-server` | Shadowsocks Server | Control-plane + Agent RPC | Host-managed TCP/UDP Shadowsocks & SS2022 (`aes-128/256-gcm`, `2022-blake3-aes-128/256-gcm`) accounts, SIP002/QR sharing, and GeoSite/GeoIP/CIDR dataset routing |
| `webdav` | File Sharing (WebDAV) | Agent RPC (`http.backend-provider`) | Web file manager and `/dav/` WebDAV endpoint with HTTP Basic per-user isolation or Bearer shared access |
| `doh` | DNS over HTTPS | Agent RPC (`http.backend-provider`) | Zero-config RFC 8484 DNS over HTTPS at `/dns-query` with customizable upstream resolvers |
| `accelerator-sources` | Resource Accelerator | Agent RPC (`http.backend-provider`) | Zero-config Docker Registry, GitHub, Hugging Face, and npm registry proxy with offline Docker image pack export |

## Alerts & Observability

* **Alert Notification Center** (**Settings → Alerts**): Configure **Webhook** (with optional HMAC `secret` / `bearer_token` & SSRF guard), **Telegram**, **SMTP** (TLS/STARTTLS), and **Bark** channels. Secrets are encrypted in Secret Vault and never echoed on read. Supports test delivery, cooldown deduplication, retries, and delivery history across `node.offline`, `node.recovered`, `traffic.quota_warning`, `traffic.quota_blocked`, `traffic.quota_recovered`, `cert.expiring`, `cert.renewal_failed`, and `pki.alert`.
* **Access, Runtime & Audit Logs**:
  * Bounded, redacted HTTP/L4 access logs stored locally on each Agent (`NRE_ACCESS_LOG_ENABLED=true` by default, overridable per rule) and queried on demand over the task stream (`/api/agents/{agentID}/access-logs`).
  * Live Agent process logs queried on demand from Agent detail pages (`/api/agents/{agentID}/logs`).
  * Redacted global control-plane CRUD audit logs queryable in **Logs** (`/api/audit-logs`).
* **Prometheus Metrics** (`GET /api/metrics` or `/panel-api/metrics`): Exports control-plane metrics plus per-agent, per-rule business metrics (`nre_http_requests_total`, `nre_http_active_requests`, `nre_http_request_duration_seconds`, `nre_l4_active_connections`, `nre_l4_connections_total`). Set a dedicated read-only `NRE_METRICS_TOKEN` (sent via `Authorization: Bearer <token>` or `X-Metrics-Token`) — it is accepted only on `GET`/`HEAD` metrics endpoints and strictly rejected on all management APIs.

## Security Notes

* Use distinct, random 32+ character strings for `API_TOKEN` and `MASTER_REGISTER_TOKEN`.
* Enable HTTPS for the panel promptly; temporary HTTP random paths (`NRE_PANEL_PUBLIC_PATH`) do not replace TLS.
* Never commit `.env`, `./data`, `bootstrap.json`, certificates, or private keys to Git or public storage.
* Set an explicit `PANEL_VAULT_MASTER_KEY` (e.g., `openssl rand -hex 32`) if you plan to rotate `API_TOKEN` later.
* Use least-privilege scoped API tokens for DNS providers rather than global account keys.

## Documentation

Full English Documentation: **<https://sakullla.github.io/nginx-reverse-emby/en/>** · 中文文档: **<https://sakullla.github.io/nginx-reverse-emby/>**

| Goal | Guide |
| --- | --- |
| Deploy & run your first proxy | [Quick Start](https://sakullla.github.io/nginx-reverse-emby/en/getting-started/quickstart) |
| Bridge vs. Host Compose & Web Setup Wizard | [Deployment Guide](https://sakullla.github.io/nginx-reverse-emby/en/getting-started/deploy) |
| Service-centric orchestration | [Unified Services](https://sakullla.github.io/nginx-reverse-emby/en/guides/services) |
| HTTP/3, Redirects, Basic Auth, Headers & CORS | [HTTP/HTTPS Reverse Proxy](https://sakullla.github.io/nginx-reverse-emby/en/guides/http-rules) |
| Port ranges & TCP TLS SNI passthrough | [L4 TCP/UDP Forwarding](https://sakullla.github.io/nginx-reverse-emby/en/guides/l4-rules) |
| All 10 official plugins | [Official Plugin Ecosystem](https://sakullla.github.io/nginx-reverse-emby/en/guides/plugins) |
| Egress proxies & multi-hop Relay | [Egress Profiles & Relay](https://sakullla.github.io/nginx-reverse-emby/en/guides/egress-profiles) |
| Multi-DNS, DDNS & ACME HTTPS | [Multi-DNS & DDNS](https://sakullla.github.io/nginx-reverse-emby/en/guides/multi-dns-ddns) / [Certificates](https://sakullla.github.io/nginx-reverse-emby/en/guides/certificates) |
| Linux, macOS & Windows Agents | [Agent Nodes](https://sakullla.github.io/nginx-reverse-emby/en/guides/agents) |
| Webhook, Telegram, SMTP & Bark alerts | [Alert Notification Center](https://sakullla.github.io/nginx-reverse-emby/en/guides/alerts) |
| Access/Audit/Runtime Logs & Prometheus | [Observability](https://sakullla.github.io/nginx-reverse-emby/en/guides/observability) |
| Full environment variables table | [Environment Variables](https://sakullla.github.io/nginx-reverse-emby/en/reference/environment-variables) |
| Backup, security & troubleshooting | [Troubleshooting](https://sakullla.github.io/nginx-reverse-emby/en/operations/troubleshooting) |

## Local Development

```bash
# Frontend
cd panel/frontend && npm ci && npm run dev

# Control plane
cd panel/backend-go && go test ./... && go run ./cmd/nre-control-plane

# Go Agent
cd go-agent && go test ./...

# Docker image
docker build -t nginx-reverse-emby .

# Documentation site (source in docs-site/)
cd docs-site && npm ci && npm run dev
```

## Contributing & License

* Issues & feature requests: [GitHub Issues](https://github.com/sakullla/nginx-reverse-emby/issues) (please redact tokens and secrets before posting logs).
* Pull requests for code or documentation improvements are always welcome.
* Licensed under the **GNU General Public License v3.0** — see [LICENSE](./LICENSE).
