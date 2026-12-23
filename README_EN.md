<div align="center">

# Nginx-Reverse-Emby (NRE)

**Open-Source, Lightweight, Pure-Go Reverse Proxy & Multi-Node Port Forwarding Panel**

Go from zero to a working **Emby / Jellyfin media reverse proxy**, HTTPS website, or multi-node encrypted relay in **5 minutes** — with zero Nginx installation or hand-written config files.

[![License: GPL v3](https://img.shields.io/badge/License-GPLv3-2563eb.svg)](./LICENSE)
[![Runtime: Pure Go](https://img.shields.io/badge/Runtime-Pure%20Go-00ADD8.svg)](https://go.dev/)
[![Docker Hub](https://img.shields.io/docker/v/sakullla/nginx-reverse-emby?sort=semver&label=Docker%20Hub&color=2496ED)](https://hub.docker.com/r/sakullla/nginx-reverse-emby)
[![Releases](https://img.shields.io/github/v/release/sakullla/nginx-reverse-emby?label=Release&color=16a34a)](https://github.com/sakullla/nginx-reverse-emby/releases)
[![Docs](https://img.shields.io/badge/Docs-Help%20Center-7c3aed.svg)](https://sakullla.github.io/nginx-reverse-emby/en/)

[简体中文](./README.md) · **English** · [Documentation](https://sakullla.github.io/nginx-reverse-emby/en/) · [5-Min Quick Start](#-5-minute-quick-start) · [Scenarios](#-choose-your-deployment-scenario) · [FAQ](#-newbie-faq--troubleshooting)

<br />

<a href="./docs-site/public/screenshots/panel-services-list.png">
  <img src="./docs-site/public/screenshots/panel-services-list.png" alt="NRE Service Center Preview" width="920" />
</a>

<sub>*NRE modern Web console (Service Center view with sample data; click to enlarge).*</sub>

</div>

---

## Architecture at a Glance

NRE combines a **pure-Go Control Plane** with lightweight **Go execution agents (`go-agent`)**. A single container ships with an embedded `local` agent ready out of the box; when you need cross-machine routing, join remote Linux, macOS, or Windows nodes in one command.

```mermaid
flowchart LR
    Client["📱 Phone / Browser / Emby / Game Client"]
    subgraph CP["NRE Control Plane Container (Pure Go · Port 8080)"]
        UI["🖥️ Web UI & REST / MCP API"]
        Local["⚡ Embedded local Agent (Single-Host Ready)"]
        UI -.->|Pushes Snapshot v2 Config| Local
    end
    subgraph Remote["Remote / Home Agent (Optional · Linux / macOS / Windows)"]
        Agent["🛰️ nre-agent (Outbound-Only Control Link)"]
    end
    Backend1["🎬 Local Emby / Web App / Game Server<br/>127.0.0.1:8096"]
    Backend2["🏠 Home LAN Media Server / NAS<br/>192.168.1.20:8096"]

    Client -->|"HTTPS (443) / HTTP3 / TCP / UDP"| Local
    Local -->|"Direct Local Proxy"| Backend1
    Local -->|"Auto or Multi-Hop mTLS Relay"| Agent
    Agent -->|"LAN Direct"| Backend2
    Agent -.->|"Heartbeat & Pull (No Inbound Admin Port)"| UI
```

---

## Why NRE?

| Highlight | What It Solves for You |
| :--- | :--- |
| 🎬 **Built for Emby / Jellyfin Streaming** | Ships with **Rillight playback acceleration**, `Range`-based **automatic stream resume**, WebSocket passthrough, configurable 302/307 redirect rewriting, and HTTP/3 (QUIC) for smooth remote playback and seeking. |
| ⚡ **5-Minute Docker or Native Windows Deploy** | One container includes the control plane, embedded `local` node, and SQLite — **no Nginx required**. Native Windows installs are also one PowerShell command away without Docker. |
| 🔒 **Zero-Touch Auto HTTPS / ACME** | Enter your domain and NRE automatically reuses or issues Let's Encrypt certificates via **HTTP-01** or **DNS-01** (Cloudflare + 10 DNS providers via the `cloudflare-dns` plugin), auto-renews them, and never silently downgrades HTTPS to plain HTTP. |
| 🖥️ **Modern Web UI & Unified Service Center** | Manage both Web services (HTTP/HTTPS) and L4 port forwards (TCP/UDP, port ranges, shared-443 TLS SNI) in one **Services** hub — complete with guided wizards, pre-publish preview, live diagnostics, traffic stats, Telegram/Webhook alerts, and config history restore. |
| 🌐 **Multi-Node Relay & Agent Orchestration** | Join Linux, macOS, and Windows nodes that connect **outbound-only** to the control plane (NAT-friendly). Cross-node routing supports automatic single-hop or custom multi-hop **Internal PKI mTLS Relay** tunnels. |
| 🪶 **Lightweight Pure-Go Runtime & Plugins** | Single static binary with low memory usage, WASM security policies (WAF / IP policy / rate limiting), official plugin marketplace, Prometheus metrics, REST API, and scoped **MCP** grants. |

---

## 🚀 5-Minute Quick Start

> [!TIP]
> **Upgrading from an older version?** [Back up first](https://sakullla.github.io/nginx-reverse-emby/en/operations/backup-restore) and read the [Service Center Upgrade & Migration Guide](https://sakullla.github.io/nginx-reverse-emby/en/operations/upgrade-service-center).

### Step 1: Launch the NRE Panel (Pick One)

#### Option A: One-Command Linux Installer (Recommended — Installs Docker & Self-Proxy HTTPS)

```sh
curl -fsSL https://raw.githubusercontent.com/sakullla/nginx-reverse-emby/main/scripts/deploy-compose.sh | sh
```

- **Have a panel domain** (e.g. `panel.example.com`)? Point DNS to your server, allow TCP `80` and `443`, and the script sets up HTTPS and random credentials automatically.
- **No domain yet?** Press Enter to skip (restrict public access to TCP `8080` in your cloud firewall first) and open the printed local URL over an SSH tunnel.

#### Option B: Copy-Paste Docker Compose (Linux Host Networking)

```sh
mkdir -p nginx-reverse-emby/data && cd nginx-reverse-emby
curl -fsSLO https://raw.githubusercontent.com/sakullla/nginx-reverse-emby/main/docker-compose.yaml

# Generate two distinct 32+ char random tokens in .env
cat > .env <<EOF
API_TOKEN=$(openssl rand -hex 32)
MASTER_REGISTER_TOKEN=$(openssl rand -hex 32)
NRE_TIMEZONE=UTC
EOF
chmod 600 .env

docker compose up -d
# Print your panel sign-in token (store it privately)
grep '^API_TOKEN=' .env
```

The default `docker-compose.yaml` binds the panel to `127.0.0.1:8080`. Open an SSH tunnel **from your computer** and visit `http://127.0.0.1:8080`:

```sh
ssh -L 8080:127.0.0.1:8080 user@your-server-ip
```

> Using **Docker Desktop (macOS / Windows)** or explicit port mappings? Use [`docker-compose.bridge.yaml`](./docker-compose.bridge.yaml). Starting on an empty `./data` directory automatically launches the **First-Run Web Setup Wizard** — read the code with `docker compose -f docker-compose.bridge.yaml logs | grep "One-time Setup Code"`. See the [Bridge Deploy Guide](https://sakullla.github.io/nginx-reverse-emby/en/getting-started/deploy#bridge).

#### Option C: Native Windows (No Docker Required)

In an **elevated PowerShell** window on your Windows server:

```powershell
Invoke-WebRequest 'https://raw.githubusercontent.com/sakullla/nginx-reverse-emby/main/scripts/deploy-panel.ps1' -OutFile .\deploy-panel.ps1
.\deploy-panel.ps1 -InstallService -ListenAddr '127.0.0.1:8080' -SkipFirewall
```

Open the printed **Web UI URL** (`http://127.0.0.1:8080`), enter the **Setup Code**, and save the generated panel token.

---

### Step 2: Sign In

- **Linux Installer / Manual Compose**: Paste your **`API_TOKEN` (Panel token)** on the sign-in screen.
- **Native Windows / Bridge First Run**: Enter the **One-time Setup Code** in the Setup Wizard and securely save the generated panel token.
- On the **Overview** dashboard, verify the built-in `local` node shows **Online**.

---

### Step 3: Publish Your First Emby / Jellyfin Reverse Proxy

Suppose Emby or Jellyfin runs on the same Linux host at `http://127.0.0.1:8096` and you want to access it at `https://media.example.com`:

1. **Point DNS & Open Ports**: Point `media.example.com` to your entry server's public IP and allow inbound TCP `80` and `443` (plus UDP `443` if you enable HTTP/3).
2. **Start the Wizard**: Open **Services → Publish Service**, pick **Web Service (HTTP / HTTPS)**, and select the **Emby / Jellyfin Media Library** preset.
3. **Enter Both Addresses**:
   - **Existing App URL (Backend)**: `http://127.0.0.1:8096` (for Docker Bridge reaching the host, use `http://host.docker.internal:8096`; for a remote home node, use the LAN address reachable from that node)
   - **Public Domain**: Choose `HTTPS` and enter `media.example.com` (use a different domain from your panel)
   - **Nodes**: Keep Entry Node as `local` on a single host; for multi-node setups, choose your public VPS as Entry Node and your home node as Service Node.
4. **Preview & Publish**: Keep Path Mode on **Auto (`auto`)**, review the route, HTTPS redirect, and certificate plan, then click **Confirm & Publish**.
5. **Test Playback**: Once status turns **Active**, turn off Wi-Fi on your phone, open `https://media.example.com` over mobile data, sign in, start playback, and test seeking!

> Need to forward a **game server port (Minecraft, Palworld, etc.)** or **SSH / TCP / UDP**? Choose **Port Service (TCP / UDP)** in **Publish Service**, enter a free public port and target `IP:port` — no domain required. See the [5-Minute Quick Start Walkthrough](https://sakullla.github.io/nginx-reverse-emby/en/getting-started/quickstart).

---

## 🧭 Choose Your Deployment Scenario

| Scenario | Recommended Setup | Nodes & Routing | Guide |
| :--- | :--- | :--- | :--- |
| **Single-Node Beginner (1 VPS or Home Server)** | Docker Compose (Host / Bridge) or Native Windows | Uses the built-in `local` agent directly | [5-Minute Quick Start](https://sakullla.github.io/nginx-reverse-emby/en/getting-started/quickstart) · [Install & Deploy](https://sakullla.github.io/nginx-reverse-emby/en/getting-started/deploy) |
| **Multi-Node Cloud Entry + Home Media Relay** | Control plane on a public VPS + remote `nre-agent` on your home host / NAS | VPS as Entry Node, Home as Service Node, Auto Single-Hop or Custom Multi-Hop mTLS Relay (use `reverse-l4` plugin for outbound-only NAT) | [Multi-Node Agents](https://sakullla.github.io/nginx-reverse-emby/en/guides/agents) · [Relay Tunnels](https://sakullla.github.io/nginx-reverse-emby/en/guides/relay) · [Agent Examples](./AGENT_EXAMPLES.md) |
| **Legacy Standalone Nginx Mode** | Retained only for legacy host-managed Nginx setups | Uses [`deploy.sh`](./deploy.sh), [`legacy/conf.d/`](./legacy/conf.d/), and repo-root [`nginx.conf`](./nginx.conf) (**NOT the default Go control-plane runtime**) | — |

---

## ⚙️ Environment Variables (Basic vs. Advanced)

> Copy-ready template: [`.env.example`](./.env.example). Full reference: [Environment Variables Reference](https://sakullla.github.io/nginx-reverse-emby/en/reference/environment-variables).

### Basic Variables (Most Users Only Need These)

| Variable | Default | Purpose |
| :--- | :--- | :--- |
| `API_TOKEN` (alias `NRE_PANEL_TOKEN`) | Conditionally required | Panel sign-in and management API token (32+ random chars). Leave empty on a fresh Bridge `./data` dir to launch the Web Setup Wizard. |
| `MASTER_REGISTER_TOKEN` (alias `NRE_REGISTER_TOKEN`) | Conditionally required | Remote agent registration token — **must differ from `API_TOKEN`**. |
| `PANEL_BACKEND_HOST` / `PANEL_BACKEND_PORT` | `127.0.0.1` / `8080` (Host Compose) | Control-plane bind address and port (binary defaults to `0.0.0.0:8080`; can also set `NRE_CONTROL_PLANE_ADDR`). |
| `NRE_PUBLIC_URL` | *(empty)* | Public HTTPS panel URL (e.g. `https://panel.example.com`) used when generating agent join commands and asset URLs. |
| `NRE_PANEL_PUBLIC_PATH` | *(empty)* | Optional random path prefix (e.g. `/panel-a1b2c3d4`) for temporary plain-HTTP deployments; does not replace HTTPS. |
| `NRE_TIMEZONE` | `Asia/Shanghai` (Compose) / `UTC` (binary) | IANA timezone for daily/monthly traffic rollups, quota cycles, and UI timestamps. |
| `ACME_DNS_PROVIDER` + `CF_TOKEN` | *(empty)* | Set `ACME_DNS_PROVIDER=cf` with a scoped Cloudflare API Token to enable DNS-01 issuance (wildcards or environments without port `80`). |

### Advanced Variables (Hardening, Multi-Node, Database & Transport Tuning)

| Variable | Default | Purpose |
| :--- | :--- | :--- |
| `PANEL_VAULT_MASTER_KEY` / `PANEL_VAULT_KEY_ID` | Derived from `API_TOKEN` / `primary` | Explicit 32-byte Secret Vault master key and stable key ID (recommended for production). |
| `NRE_TRUST_FORWARDED_HEADERS` | `false` | Set `true` only behind a trusted reverse proxy (including NRE's own self-proxy) that strips and rewrites `X-Forwarded-*`. |
| `NRE_METRICS_TOKEN` | *(empty)* | Dedicated read-only Prometheus scrape token accepted **only** on `/api/metrics` and `/panel-api/metrics`. |
| `NRE_DATABASE_DRIVER` / `NRE_DATABASE_DSN` | `sqlite` / `<DataDir>/panel.db` | Switch storage backend to `postgres` or `mysql` (MySQL 8.0.17+; MariaDB unsupported). |
| `NRE_ENABLE_LOCAL_AGENT` | `true` (`"1"` in Compose) | Run the embedded `local` agent inside the control plane. |
| `NRE_HTTP3_ENABLED` / `NRE_HTTP2_ENABLED` | `false` / `true` | Global HTTP/3 (QUIC) default (per-service toggle recommended); `NRE_HTTP2_ENABLED=false` forces HTTP/1.1 to upstream backends. |
| `NRE_HTTP_STREAM_RESUME_ENABLED` / `..._MAX_ATTEMPTS` | `true` / `2` | Automatic `Range`-based resume for interrupted media streams and large downloads. |
| `NRE_PKI_MASTER_KEY_FILE` | `<DataDir>/pki/master.key` | Container-absolute path for an external Internal PKI master key (private writable parent dir `0700`, key file `0600`). |
| `NRE_AGENT_CONTROL_LISTEN` / `NRE_CONTROL_TRANSPORT_MODE` | *(empty)* / `compat` | Optional dedicated Internal PKI TLS listener for remote agents and transport policy (`compat` / `strict`). |
| `HTTP_PROXY` / `HTTPS_PROXY` / `NO_PROXY` | *(empty)* / `localhost,127.0.0.1,::1` | Outbound proxy for control-plane HTTP clients (e.g. plugin marketplace Git fetches). |

---

## ❓ Newbie FAQ & Troubleshooting

<details>
<summary><strong>1. The repo is named Nginx-Reverse-Emby — do I still need to install Nginx?</strong></summary>

**No!** The default runtime is a **pure-Go Control Plane + Go execution agent (`go-agent`)**. One container or static binary handles HTTP/HTTPS reverse proxying, HTTP/3, ACME certificates, and TCP/UDP forwarding. `deploy.sh`, `legacy/conf.d/`, and root `nginx.conf` are kept strictly for legacy standalone Nginx users.
</details>

<details>
<summary><strong>2. What is the difference between <code>API_TOKEN</code> and <code>MASTER_REGISTER_TOKEN</code>?</strong></summary>

- `API_TOKEN` (Panel token) signs you into the Web UI and management API — keep it strictly private.
- `MASTER_REGISTER_TOKEN` registers remote agents and **must not equal `API_TOKEN`**. For production, prefer one-time PKI enrollment tokens generated in **Nodes → Join Node**.
</details>

<details>
<summary><strong>3. Why does my website return 502 Bad Gateway or Connection Refused?</strong></summary>

The most common mistake is `127.0.0.1` perspective — **backend URLs are always dialed from the Service Node**:
- Same host (Linux Host network or Native Windows): `http://127.0.0.1:8096`
- Docker Bridge container dialing the host: `http://host.docker.internal:8096` (ensure the host app accepts Docker connections)
- Another container on the same Docker network: `http://<service-name>:8096`
- Home NAS behind another machine: join a home agent, pick it as the **Service Node**, and enter its LAN address like `http://192.168.1.20:8096`.
</details>

<details>
<summary><strong>4. Why is my HTTPS certificate stuck pending or failing?</strong></summary>

NRE **never silently downgrades HTTPS to plain HTTP** on issuance failure. Check:
1. Your domain's A / AAAA DNS records point to the entry node's public IP;
2. Default **HTTP-01** validation requires public **TCP 80** (and **TCP 443** for HTTPS);
3. If port `80` is blocked or you need wildcards (`*.example.com`), use **DNS-01** via Cloudflare or the `cloudflare-dns` Multi-DNS plugin.
</details>

<details>
<summary><strong>5. My home server has no public IP. Can I still stream Emby remotely?</strong></summary>

Yes, with two paths to check:
- **Control plane**: Your home `nre-agent` connects **outbound** to your cloud VPS panel — no home public IP required.
- **Data plane**: If the cloud VPS can dial your home node's Relay listener port, automatic single-hop Relay works out of the box. If your home network is **outbound-only** (strict NAT), use the official [`reverse-l4`](https://sakullla.github.io/nginx-reverse-emby/en/guides/plugins#reverse-l4) reverse-tunnel plugin.
</details>

<details>
<summary><strong>6. I cannot reach the panel or forgot my URL/token — what next?</strong></summary>

- Verify the service is running: `docker compose ps` and `docker compose logs -f`.
- Temporary HTTP mode on Linux uses a random `/panel-…` path; keep your SSH tunnel open and open the exact local URL printed by the installer.
- Run live diagnostics from the service's **Diagnostics** tab or run the read-only [`scripts/check-proxy.sh`](./scripts/check-proxy.sh) script on the entry node.
- Full checklist: [Troubleshooting & Newbie FAQ](https://sakullla.github.io/nginx-reverse-emby/en/operations/troubleshooting).
</details>

---

## 📚 Documentation Map

| Area | Guides |
| :--- | :--- |
| **Quick Start** | [5-Minute Quick Start](https://sakullla.github.io/nginx-reverse-emby/en/getting-started/quickstart) · [Install & Deploy](https://sakullla.github.io/nginx-reverse-emby/en/getting-started/deploy) · [Core Concepts (Visual)](https://sakullla.github.io/nginx-reverse-emby/en/getting-started/core-concepts) |
| **Step-by-Step Guides** | [Emby / Jellyfin Media](https://sakullla.github.io/nginx-reverse-emby/en/guides/emby-jellyfin) · [Web Services (HTTP/HTTPS)](https://sakullla.github.io/nginx-reverse-emby/en/guides/services-web) · [L4 Port Forwarding](https://sakullla.github.io/nginx-reverse-emby/en/guides/services-port) · [Auto HTTPS & ACME](https://sakullla.github.io/nginx-reverse-emby/en/guides/certificates) |
| **Multi-Node & Alerts** | [Multi-Node Agents](https://sakullla.github.io/nginx-reverse-emby/en/guides/agents) · [Relay Tunnels](https://sakullla.github.io/nginx-reverse-emby/en/guides/relay) · [Alert Notifications (Telegram / Webhook)](https://sakullla.github.io/nginx-reverse-emby/en/guides/alerts) · [Multi-DNS & DDNS](https://sakullla.github.io/nginx-reverse-emby/en/guides/multi-dns-ddns) |
| **Operations & Extend** | [Backup & Restore](https://sakullla.github.io/nginx-reverse-emby/en/operations/backup-restore) · [Official Plugins](https://sakullla.github.io/nginx-reverse-emby/en/guides/plugins) · [Logs & Prometheus](https://sakullla.github.io/nginx-reverse-emby/en/guides/observability) · [Internal PKI](https://sakullla.github.io/nginx-reverse-emby/en/operations/internal-pki) |
| **API & Reference** | [REST API & MCP Grants](https://sakullla.github.io/nginx-reverse-emby/en/reference/api) · [Security Best Practices](https://sakullla.github.io/nginx-reverse-emby/en/reference/security) · [Development & Build](https://sakullla.github.io/nginx-reverse-emby/en/reference/development) · [Testing Tiers](./TESTING.md) |

---

## Security & Contributing

- **Protect your secrets**: Never commit `.env`, `data/`, private keys, backups, or panel tokens. Give Prometheus a dedicated read-only `NRE_METRICS_TOKEN`, and issue scoped per-client grants starting with read-only access for MCP (`/mcp`).
- **Contribute**: [Issues](https://github.com/sakullla/nginx-reverse-emby/issues) and [Pull Requests](https://github.com/sakullla/nginx-reverse-emby/pulls) are welcome — please include your version, install method, repro steps, and redacted logs.
- **License**: Released under [GNU GPL v3.0](./LICENSE).
