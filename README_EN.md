# Nginx-Reverse-Emby

[简体中文](./README.md) | **English**

[![Docker Build](https://github.com/sakullla/nginx-reverse-emby/actions/workflows/docker-build.yml/badge.svg)](https://github.com/sakullla/nginx-reverse-emby/actions/workflows/docker-build.yml)
[![Docker Pulls](https://img.shields.io/docker/pulls/sakullla/nginx-reverse-emby?color=blue)](https://hub.docker.com/r/sakullla/nginx-reverse-emby)
[![Docs](https://img.shields.io/badge/docs-GitHub%20Pages-brightgreen)](https://sakullla.github.io/nginx-reverse-emby/en/)
[![License: GPL v3](https://img.shields.io/badge/license-GPLv3-blue)](./LICENSE)
[![GitHub Stars](https://img.shields.io/github/stars/sakullla/nginx-reverse-emby?style=social)](https://github.com/sakullla/nginx-reverse-emby/stargazers)

**Service-centered pure Go reverse proxy & TCP/UDP port forwarding control plane (zero Nginx dependency) — publish websites (HTTP/HTTPS) and ports (TCP/UDP) from a single modern Web panel with automatic direct/Relay path planning, automatic HTTPS, multi-node Agents, official plugins, Multi-DNS, alerts, and observability.**

* **Unified Service Center (Web + Port)** → Start from "Publish a Website" or "Forward a Port" with guided wizards, pre-publish backend reachability & DNS preflight checks, and live rollout progress; automatic direct vs. single-hop encrypted Relay and ACME TLS; collapsible advanced settings with zero capability loss.
* **Full-Featured Web Services (HTTP / HTTPS)** → Automatic HTTPS certificates (never silently downgrades to HTTP), HTTP-to-HTTPS redirects (`301`/`308`, enabled by default), per-service HTTP/3 (QUIC), bcrypt Basic Auth, custom request/response headers, security presets, CORS preflight, upstream TLS/SNI/timeouts, Rillight playback acceleration, and stream resume.
* **Full-Featured Port Services (TCP / UDP / TCP+UDP)** → Single ports or bounded port ranges (`offset`/`fixed`, up to 1,000 ports per service) with **simultaneous TCP + UDP publishing**, shared-443 TCP TLS SNI passthrough, SOCKS/HTTP proxy entry with auth, PROXY Protocol (`decode`/`send`/`trusted_peers`), multi-backend load balancing, and multi-hop encrypted Relay.
* **Zero-Friction Onboarding & Native Cross-Platform** → One-line Linux Host installer, Bridge Compose (`docker-compose.bridge.yaml`), or **Native Windows Control Plane without Docker** (zero CGO, embedded Web UI + `local` Agent, PowerShell Windows Service installer) + one-time `setup_code` Web Setup Wizard; outbound-only remote Agents for Linux, macOS, and Windows (`/join-agent.ps1`).
* **Official Plugin Ecosystem, Alerting & Observability** → 10 signed official plugins (`waf`, `ip-policy`, `rate-limit`, `cloudflare-dns` Multi-DNS, `docker-app`, `reverse-l4`, `shadowsocks-server`, `webdav`, `doh`, `accelerator-sources`), Secret Vault-backed Alert Center, `service_id`-scoped Access/Runtime/Audit Logs, and Prometheus business metrics (`NRE_METRICS_TOKEN`).

*Media servers like Emby / Jellyfin are just one common use case — the Service model works for any HTTP/HTTPS web application and TCP/UDP port.*

> ⚠️ **Upgrading from a previous release?** This release performs an automatic one-time migration from the legacy rule tables to the unified Service Center (with mandatory pre-migration backups and equivalence self-checks) and upgrades the Agent sync protocol to v2. Read the [**Service Center Upgrade & Migration Guide**](https://sakullla.github.io/nginx-reverse-emby/en/operations/upgrade-service-center) first.

### One-Line Install

**Linux VPS (Docker):**

```bash
curl -fsSL https://raw.githubusercontent.com/sakullla/nginx-reverse-emby/main/scripts/deploy-compose.sh | sh
```

**Native Windows (No Docker, PowerShell):**

```powershell
& ([scriptblock]::Create((irm 'https://raw.githubusercontent.com/sakullla/nginx-reverse-emby/main/scripts/deploy-panel.ps1'))) -InstallService -ConfigureFirewall
```

📖 [English Docs](https://sakullla.github.io/nginx-reverse-emby/en/) · 🇨🇳 [中文文档](https://sakullla.github.io/nginx-reverse-emby/) · 🚀 [Quick Start](https://sakullla.github.io/nginx-reverse-emby/en/getting-started/quickstart) · 🔄 [Upgrade Guide](https://sakullla.github.io/nginx-reverse-emby/en/operations/upgrade-service-center) · 🐳 [Docker Hub](https://hub.docker.com/r/sakullla/nginx-reverse-emby) · ⭐ [Star on GitHub](https://github.com/sakullla/nginx-reverse-emby)

***

## Table of Contents

* [Screenshots](#screenshots)
* [Core Capabilities](#core-capabilities)
* [5-Minute Quick Start](#5-minute-quick-start)
* [Native Windows Deployment (No Docker)](#native-windows-deployment-no-docker)
* [Manual Deployment & Web Setup Wizard](#manual-deployment--web-setup-wizard)
* [Joining & Upgrading Remote Agents](#joining--upgrading-remote-agents)
* [Official Plugin Ecosystem](#official-plugin-ecosystem)
* [Alerts & Observability](#alerts--observability)
* [Security Notes](#security-notes)
* [Documentation](#documentation)
* [Local Development](#local-development)
* [Contributing & License](#contributing--license)

## Screenshots

| Cluster Overview | Unified Service Center (Web + Port) |
| --- | --- |
| ![Cluster Overview](./docs-site/public/screenshots/panel-dashboard.png) | ![Service Center](./docs-site/public/screenshots/panel-services-list.png) |

| Guided Service Creation Wizard | Service Detail & Topology Diagram |
| --- | --- |
| ![Service Creation Wizard](./docs-site/public/screenshots/panel-service-wizard-web.png) | ![Service Detail & Topology](./docs-site/public/screenshots/panel-service-detail.png) |

## Core Capabilities

| Capability | Details |
| --- | --- |
| **Unified Service Center** | Single business entry point (**Services**) for Web and Port services with full-screen creation wizards, dry-run previews, topology diagrams, checks + real-client confirmation, automatic/parallel entry cutovers, and shared-resource protection on delete |
| **Web Services (HTTP / HTTPS)** | Domain routing with automatic ACME TLS, HTTP→HTTPS redirects (`301`/`308`), per-service HTTP/3 (QUIC + `Alt-Svc`), bcrypt Basic Auth (runs after WASM policies), custom request/response headers, security header presets, CORS preflight, upstream TLS/SNI/timeouts, Rillight acceleration, and stream resume |
| **Port Services (TCP / UDP)** | Single ports or bounded port ranges (`offset`/`fixed`, up to 1,000 ports), shared-443 TCP TLS SNI passthrough, SOCKS/HTTP proxy entry with auth, PROXY Protocol (`decode`/`send`/`trusted_peers`), and multi-backend load balancing |
| **Automatic Paths & Relay (Advanced)** | Automatically picks direct vs. single-hop Relay based on node topology and reachability (`127.0.0.1`/private IPs always resolve on the Service Node); dedicated Relay listeners are auto-managed, while multi-hop mTLS tunnels and Egress Profiles live under **Advanced** |
| **Multi-Node Agents** | Embedded `local` Agent out of the box; remote Agents on Linux (`amd64`/`arm64`), macOS, and Windows (`amd64`/`arm64`) connect outbound; Protocol v2 version gate keeps legacy nodes serving until upgraded |
| **Multi-DNS, DDNS & Certificates** | HTTP-01, Cloudflare env fallback, and `cloudflare-dns` Multi-DNS Credential Center (10 providers) for ACME DNS-01 and Agent DDNS; certificates list referencing Services |
| **Official Plugin Ecosystem** | 10 Ed25519-signed official plugins running in sandboxed control-plane RPC or Agent WASM/RPC runtimes; policies attach directly to `service_id` |
| **Alert Center & Observability** | Secret Vault-backed Webhook, Telegram, SMTP, and Bark alerts (listing affected Services); bounded on-demand access logs (`service_id`), runtime logs, audit logs, and `/api/metrics` Prometheus business metrics (`service_id` label, read-only `NRE_METRICS_TOKEN`) |
| **Traffic Accounting & Quotas** | Interface-level monthly node quotas + `service`-scoped traffic trends with billing cycles and calibration |

The default runtime is a **pure Go control-plane container** with an embedded `local` Go Agent — **Nginx is no longer required** (the repository keeps its historical name).

On Linux, the plugin sandbox automatically sets `GOMEMLIMIT` to 75% of each plugin's memory budget (e.g., 384 MiB for a 512 MiB budget) with no user configuration needed. See [TESTING.md](TESTING.md) for isolated capacity verification commands.

## 5-Minute Quick Start

### Option 1: One-Line Installer (Linux VPS, Host Networking)

```bash
curl -fsSL https://raw.githubusercontent.com/sakullla/nginx-reverse-emby/main/scripts/deploy-compose.sh | sh
```

Save the printed **panel URL** and **Panel token**, then sign in. Reruns in the same directory reuse the saved address, image, time zone and tokens. The installer validates Compose configuration before replacing existing files. Invalid domain input stops deployment.

The Alpine runtime includes CA certificates, time zone data and six compressed Agent binaries. Prefer statically linked process plugins. Check Alpine compatibility for custom binaries that require glibc.

For non-interactive deployments, run the following command.

```bash
curl -fsSL https://raw.githubusercontent.com/sakullla/nginx-reverse-emby/main/scripts/deploy-compose.sh | \
  sh -s -- --domain panel.example.com --cf-token YOUR_CF_TOKEN --yes --non-interactive
```

### Option 2: Bridge Compose + First-Run Web Setup Wizard

Ideal for Docker Desktop (macOS/Windows) or hosts where `network_mode: host` is undesirable:

```bash
mkdir -p nginx-reverse-emby && cd nginx-reverse-emby
curl -O https://raw.githubusercontent.com/sakullla/nginx-reverse-emby/main/docker-compose.bridge.yaml
mkdir -p data
docker compose -f docker-compose.bridge.yaml up -d
docker compose -f docker-compose.bridge.yaml logs | grep "One-time Setup Code"
```

Open `http://<host>:8080`, enter the one-time `setup_code`, and complete token and Secret Vault initialization.

### Publish Your First Web Service (HTTP / HTTPS)

1. Open **Services → Publish Service** (`/services/new`) and choose **Publish a Website (HTTP / HTTPS)**.
2. Select Entry Node = `local` and enter Backend = `http://127.0.0.1:8096` (or `http://host.docker.internal:8096` in Bridge mode).
3. Set Frontend URL = `https://app.example.com`.
4. Keep **Path Mode = Auto** (automatic HTTPS certificate and HTTP→HTTPS redirect are enabled by default; `pass_proxy_headers` defaults to `false` and can be toggled in Advanced Settings).
5. Click **Preview Plan & Continue**, review the dry-run summary, and click **Confirm & Publish Service**.

### Publish Your First Port Service (TCP / UDP)

Open **Services → Publish Service** and choose **Forward a Port (TCP / UDP)**: pick a template (SSH, Game Server, Port Range, Shared-443 TLS SNI, or Proxy Entry), enter Entry Node, public port, and backend `host:port`, preview the plan, and publish. Ensure your firewall allows the port and test externally (e.g. `nc -vz <host-ip> 25565`).

Run a read-only connectivity check for a Web Service from the entry node if needed:

```bash
curl -fsSL https://raw.githubusercontent.com/sakullla/nginx-reverse-emby/main/scripts/check-proxy.sh -o check-proxy.sh
sh check-proxy.sh --upstream https://origin.example.net --frontend https://app.example.com
```

## Native Windows Deployment (No Docker)

The control plane (`nre-control-plane.exe`) runs natively on **Windows (`amd64` / `arm64`)** with zero Docker and zero CGO dependencies. Release binaries embed the production Web UI and built-in `local` Agent, use pure-Go SQLite storage, and apply restricted Windows NTFS ACLs to the data directory and `bootstrap.json`.

### One-Line Install, Upgrade & Uninstall

Run in an **elevated (Administrator) PowerShell** to download with SHA-256 verification, register a native Windows Service (no NSSM required), and optionally configure Windows Defender Firewall rules:

```powershell
# 1) Recommended: install as a native Windows Service and open the panel port in Windows Firewall
& ([scriptblock]::Create((irm 'https://raw.githubusercontent.com/sakullla/nginx-reverse-emby/main/scripts/deploy-panel.ps1'))) -InstallService -ConfigureFirewall

# 2) Loopback-only / skip automatic Windows Firewall rules
& ([scriptblock]::Create((irm 'https://raw.githubusercontent.com/sakullla/nginx-reverse-emby/main/scripts/deploy-panel.ps1'))) -ListenAddr '127.0.0.1:8080' -SkipFirewall

# 3) Upgrade in place (preserves panel.db, bootstrap.json, and panel.env)
& ([scriptblock]::Create((irm 'https://raw.githubusercontent.com/sakullla/nginx-reverse-emby/main/scripts/deploy-panel.ps1'))) -Upgrade

# 4) Uninstall (preserves database/bootstrap by default; pass -PurgeData to delete the data directory)
& ([scriptblock]::Create((irm 'https://raw.githubusercontent.com/sakullla/nginx-reverse-emby/main/scripts/deploy-panel.ps1'))) -Uninstall
```

After installation, the script prints the local **Web UI URL** (default `http://127.0.0.1:8080`) and one-time **Setup Code** — no manual `.env` authoring required. Open the URL in your browser to finish setup and immediately publish services via the embedded `local` Agent.

> **Offline / slow-network install**: Download `nre-control-plane-windows-{amd64|arm64}.zip` and `SHA256SUMS.txt` from [Releases](https://github.com/sakullla/nginx-reverse-emby/releases), verify the checksum, extract, and run `.\deploy-panel.ps1 -LocalBinaryPath .\nre-control-plane-windows-amd64.zip -InstallService` (or place `deploy-panel.ps1` alongside the extracted `.exe` and `.manifest.json`).

### Runtime Modes & Data Directories

| Mode | Default Data Dir | Background Persistence | Firewall & Privileged Ports |
| --- | --- | --- | --- |
| **Administrator Native Windows Service** (`-InstallService`) | `%ProgramData%\nre-panel` | Runs at system boot via Windows SCM | Supports `-ConfigureFirewall` (`NRE-Panel-*` rules, cleaned on uninstall) and ports `80`/`443` |
| **Standard User Scheduled Task** (non-admin fallback or `-InstallTask`) | `%LOCALAPPDATA%\nre-panel` | Starts at user logon | Cannot modify Windows Firewall automatically; binding `80`/`443` may require elevation |

### Windows Firewall, Local Ops CLI & Troubleshooting

* **Local Ops CLI subcommands** (built into both Control Plane and Agent):
  ```powershell
  # Control Plane
  & "$env:ProgramData\nre-panel\bin\nre-control-plane.exe" --env-file "$env:ProgramData\nre-panel\panel.env" status
  & "$env:ProgramData\nre-panel\bin\nre-control-plane.exe" --env-file "$env:ProgramData\nre-panel\panel.env" logs --lines 100
  & "$env:ProgramData\nre-panel\bin\nre-control-plane.exe" --env-file "$env:ProgramData\nre-panel\panel.env" diagnose

  # Windows Remote Agent
  & "$env:ProgramData\nre-agent\bin\nre-agent.exe" --env-file "$env:ProgramData\nre-agent\agent.env" status
  & "$env:ProgramData\nre-agent\bin\nre-agent.exe" --env-file "$env:ProgramData\nre-agent\agent.env" logs --lines 100
  & "$env:ProgramData\nre-agent\bin\nre-agent.exe" --env-file "$env:ProgramData\nre-agent\agent.env" diagnose
  ```
* **Audited Firewall Rules**: Installer scripts only manage prefixed inbound rules (`NRE-Panel-*` / `NRE-Agent-*`) and remove only those rules on `-Uninstall`. When publishing services on a Windows node, the panel preflight and service detail views provide copy-ready PowerShell commands, e.g.:
  ```powershell
  New-NetFirewallRule -DisplayName "NRE-Service-TCP-25565" -Direction Inbound -Protocol TCP -LocalPort 25565 -Action Allow
  ```
* **Port `80` / `443` Already in Use (`WSAEADDRINUSE`)**: On Windows this is commonly caused by `HTTP.sys` (PID 4), IIS, or SQL Server Reporting Services. Inspect with `netstat -ano | findstr :80` (or `:443`) and `netsh http show servicestate`, then stop the conflicting service or choose an alternate listen port.
* **Port Access Denied (`WSAEACCES`)**: Besides elevation requirements, Windows Hyper-V / WSL2 / WinNAT reserves dynamic excluded port ranges. Inspect excluded ranges with `netsh interface ipv4 show excludedportrange protocol=tcp` and select an unreserved port.
* **Windows Platform Boundary**: Core HTTP/HTTPS/TCP/UDP/Relay forwarding and `wasm-policy` plugins run natively on Windows. Process-sandboxed `rpc-service` plugins require Linux nodes and are proactively blocked with a clear explanation before deployment.

## Manual Deployment & Web Setup Wizard

```bash
mkdir -p nginx-reverse-emby && cd nginx-reverse-emby
curl -O https://raw.githubusercontent.com/sakullla/nginx-reverse-emby/main/docker-compose.yaml
mkdir -p data
```

Configure `.env` (see [`.env.example`](.env.example), `chmod 600 .env`) with distinct 32+ character `API_TOKEN` and `MASTER_REGISTER_TOKEN`, then run `docker compose up -d`. Host Compose listens on `127.0.0.1:8080` by default — open an SSH tunnel (`ssh -L 8080:127.0.0.1:8080 root@<SERVER_IP>`), publish a self-proxy **Web Service** (`https://panel.example.com` → `http://127.0.0.1:8080`) on `local`, and set `NRE_PUBLIC_URL=https://panel.example.com` + `NRE_TRUST_FORWARDED_HEADERS="true"`.

## Joining & Upgrading Remote Agents

Open **Nodes → Join Agent** to generate a one-time enrollment token and copy the platform command:

* **Linux (`systemd`)** — `amd64` / `arm64`:
  ```bash
  curl -fsSL https://panel.example.com/panel-api/public/join-agent.sh | sh -s -- \
    --register-token '<TOKEN>' \
    --install-systemd
  ```
* **macOS (`launchd`)** — `amd64` / `arm64`:
  ```bash
  curl -fsSL https://panel.example.com/panel-api/public/join-agent.sh | sh -s -- \
    --register-token '<TOKEN>' \
    --install-launchd
  ```
* **Windows (PowerShell)** — `amd64` / `arm64` (add `-ConfigureFirewall` as Administrator to create `NRE-Agent-*` inbound rules, or `-SkipFirewall` to skip; non-admin automatically falls back to a per-user Scheduled Task):
  ```powershell
  & ([scriptblock]::Create((irm 'https://panel.example.com/join-agent.ps1'))) -RegisterToken 'TOKEN' -InstallService -ConfigureFirewall
  ```

When upgrading an existing remote Agent showing **Needs upgrade** (`service_snapshot_v2`):
* **Linux**: Run `curl -fsSL https://panel.example.com/panel-api/public/join-agent.sh | sudo sh -s -- repair-systemd` or push a zero-downtime hot upgrade via Version Policies.
* On **Windows**, run `& ([scriptblock]::Create((irm 'https://panel.example.com/join-agent.ps1'))) -Upgrade` from the original account. Use elevated PowerShell for a native service. Add `-InstallTask` for a scheduled task or `-DataDir 'D:\NRE Agent'` for a custom directory.
* On **macOS**, download the binary and manifest from `/panel-api/public/agent-assets/`, verify the SHA-256 digest, replace the binary and restart the service.

For smaller downloads, choose the Windows ZIP or Linux/macOS tar.gz for your architecture from [Releases](https://github.com/sakullla/nginx-reverse-emby/releases). Verify the archive against `SHA256SUMS.txt`, then extract the script, executable and manifest together. Run the bundled script with your panel URL and enrollment options. Registration still requires access to the panel.

## Official Plugin Ecosystem

Install signed official plugins directly from **Extend → Marketplace**:

| Plugin ID | Name | Runtime / Scope | What It Provides |
| --- | --- | --- | --- |
| `waf` | Web Application Firewall | Control-plane RPC + Agent WASM (`nre:policy/v1`) | HTTP inspection (observe/deny), managed & custom rules, exclusions, and security events attached per `service_id` |
| `ip-policy` | IP Policy | Control-plane RPC + Agent WASM (`nre:policy/v1`) | CIDR, GeoIP country, and China 31-province whitelist/allow/deny across HTTP, TCP, UDP, and managed plugins |
| `rate-limit` | Rate Limit | Agent WASM (`nre:policy/v1`) | Fixed-capacity GCRA per-source and service-global HTTP (429) & L4 new-connection rate limiting |
| `cloudflare-dns` | Multi-DNS Credential Center | Control-plane RPC (`dns.provider`) | Per-domain-suffix Vault-backed DNS credentials for 10 providers feeding ACME DNS-01 and Agent DDNS |
| `docker-app` | Docker App | Control-plane + Agent RPC | Compose YAML & `.env` authoring (`docker run` converter), fleet view, workspace files, logs, and S3 Backup Center |
| `reverse-l4` | Reverse L4 Tunnel | Control-plane RPC | Publish private/NAT TCP & UDP services to public entry nodes via host-PKI reverse channels |
| `shadowsocks-server` | Shadowsocks Server | Control-plane + Agent RPC | Managed TCP/UDP Shadowsocks & SS2022 accounts, SIP002/QR sharing, and GeoSite/GeoIP/CIDR dataset routing |
| `webdav` | File Sharing (WebDAV) | Agent RPC (`http.backend-provider`) | Web file manager and `/dav/` WebDAV endpoint with per-user Basic isolation or Bearer shared access |
| `doh` | DNS over HTTPS | Agent RPC (`http.backend-provider`) | Zero-config RFC 8484 DNS over HTTPS at `/dns-query` |
| `accelerator-sources` | Resource Accelerator | Agent RPC (`http.backend-provider`) | Zero-config Docker Registry, GitHub, Hugging Face, and npm proxy with offline Docker image pack export |

## Alerts & Observability

* **Alert Notification Center** (**Settings → Alerts** / **Observe → Notifications**): Secret Vault-backed **Webhook**, **Telegram**, **SMTP**, and **Bark** channels covering node, quota, certificate, and PKI events with linked affected Services.
* **Access, Runtime & Audit Logs** (**Observe → Logs**): Bounded on-demand Agent HTTP/L4 access logs filtered by `service_id` (`/api/agents/{agentID}/access-logs`), live runtime logs (`/api/agents/{agentID}/logs`), and global CRUD audit logs (`/api/audit-logs`).
* **Prometheus Metrics** (`GET /api/metrics` or `/panel-api/metrics`): Exports control-plane metrics plus per-agent, per-service business metrics (`nre_http_requests_total`, `nre_http_active_requests`, `nre_http_request_duration_seconds`, `nre_l4_active_connections`, `nre_l4_connections_total`) labeled with `service_id`. Configure a dedicated read-only `NRE_METRICS_TOKEN`.

## Service health, recovery and MCP

Enable periodic checks for web or TCP backends in service settings. Review per-target results before enabling isolation. Both options default to off and require an updated entry agent. Compare concurrent edits and preview a single-service restore from history.

Enable MCP in Settings and issue a separate read-only grant scoped to a test service. Configure your Streamable HTTP client with `https://panel.example.com/mcp` and the dedicated Bearer credential. Authorized writes execute directly. Revoke access and inspect audit records from the panel. Update scripts that modify existing services to read the current version and send `If-Match`.

See the [API, permissions and recovery drill](docs-site/en/reference/api.md).

## Security Notes

* Use distinct, random 32+ character strings for `API_TOKEN` and `MASTER_REGISTER_TOKEN`.
* Enable HTTPS for the panel promptly; temporary HTTP random paths do not replace TLS.
* Never commit `.env`, `./data`, `bootstrap.json`, certificates, or private keys to Git or public storage.
* Set an explicit `PANEL_VAULT_MASTER_KEY` (`openssl rand -hex 32`) if you plan to rotate `API_TOKEN` later.
* Use least-privilege scoped API tokens for DNS providers and a read-only `NRE_METRICS_TOKEN` for Prometheus.

## Documentation

Full English Documentation: **<https://sakullla.github.io/nginx-reverse-emby/en/>** · 中文文档: **<https://sakullla.github.io/nginx-reverse-emby/>**

| Goal | Guide |
| --- | --- |
| Deploy & publish your first Web & Port services | [Quick Start](https://sakullla.github.io/nginx-reverse-emby/en/getting-started/quickstart) |
| Host vs. Bridge Compose & Web Setup Wizard | [Deployment Guide](https://sakullla.github.io/nginx-reverse-emby/en/getting-started/deploy) |
| Service Center overview & lifecycle | [Service Center Overview](https://sakullla.github.io/nginx-reverse-emby/en/guides/services) |
| Web Services (HTTPS, HTTP/3, Auth, Headers, CORS) | [Web Services Guide](https://sakullla.github.io/nginx-reverse-emby/en/guides/services-web) |
| Port Services (Ranges, TLS SNI, Proxy, PROXY Protocol) | [Port Services Guide](https://sakullla.github.io/nginx-reverse-emby/en/guides/services-port) |
| Full advanced settings & constraints | [Advanced Settings & Field Reference](https://sakullla.github.io/nginx-reverse-emby/en/guides/services-advanced) |
| Upgrading from legacy releases & breaking changes | [Service Center Upgrade Guide](https://sakullla.github.io/nginx-reverse-emby/en/operations/upgrade-service-center) |
| Complete REST API reference | [Service & Control Plane API](https://sakullla.github.io/nginx-reverse-emby/en/reference/api) |
| All 10 official plugins | [Official Plugin Ecosystem](https://sakullla.github.io/nginx-reverse-emby/en/guides/plugins) |
| Relay tunnels & Egress Profiles (Advanced) | [Relay Tunnels](https://sakullla.github.io/nginx-reverse-emby/en/guides/relay) / [Egress Profiles](https://sakullla.github.io/nginx-reverse-emby/en/guides/egress-profiles) |
| Multi-DNS, DDNS & Certificates | [Multi-DNS & DDNS](https://sakullla.github.io/nginx-reverse-emby/en/guides/multi-dns-ddns) / [Certificates](https://sakullla.github.io/nginx-reverse-emby/en/guides/certificates) |
| Linux, macOS & Windows Agents | [Agent Nodes](https://sakullla.github.io/nginx-reverse-emby/en/guides/agents) |
| Alerts, Logs & Prometheus | [Alert Center](https://sakullla.github.io/nginx-reverse-emby/en/guides/alerts) / [Observability](https://sakullla.github.io/nginx-reverse-emby/en/guides/observability) |
| Backup, restore & troubleshooting | [Backup & Restore](https://sakullla.github.io/nginx-reverse-emby/en/operations/backup-restore) / [Troubleshooting](https://sakullla.github.io/nginx-reverse-emby/en/operations/troubleshooting) |

## Local Development

```bash
# Frontend
cd panel/frontend && npm ci && npm run dev

# Control plane
cd panel/backend-go && go test -short ./... && go run ./cmd/nre-control-plane

# Go Agent
cd go-agent && go test -short ./...

# Docker image
docker build -t nginx-reverse-emby .

# Documentation site (source in docs-site/)
cd docs-site && npm ci && npm run dev
```

## Contributing & License

* Issues & feature requests: [GitHub Issues](https://github.com/sakullla/nginx-reverse-emby/issues) (please redact tokens and secrets before posting logs).
* Pull requests for code or documentation improvements are always welcome.
* Licensed under the **GNU General Public License v3.0** — see [LICENSE](./LICENSE).
