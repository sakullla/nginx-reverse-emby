---
description: Deploy Nginx-Reverse-Emby with one-line Host Compose or Bridge Compose + First-Run Web Setup Wizard, create your first HTTPS reverse proxy rule, and join Linux or Windows Agents.
---

# Quick Start

This guide walks you from a clean host to your first working HTTPS reverse proxy in a few minutes. Single-node deployments use the embedded `local` agent out of the box; you can add remote Linux, macOS, or Windows nodes and plugins at any time.

## Prerequisites

| Requirement | Example / Notes |
| --- | --- |
| **Host with Docker** | Linux VPS, or macOS/Windows Docker Desktop (use Bridge Compose) |
| **Frontend Domain** | `app.example.com` pointing to your host, with TCP `80` / `443` (and UDP `443` for HTTP/3) open |
| **Upstream Backend** | `https://origin.example.net` or a locally reachable address such as `http://192.168.1.100:8096` (or `http://host.docker.internal:8096` in Bridge mode) |

First confirm that the proxy host can reach the upstream service:

```bash
curl -I --connect-timeout 5 --max-time 10 https://origin.example.net
```

Proceed once you get an HTTP response (`401`/`403`/`405` still confirm network reachability). If DNS fails or the connection times out, resolve upstream connectivity first or plan to connect an internal node via [Relay Tunnels](../guides/relay.md).

## Step 1: Deploy the Control Plane

Choose the option that fits your host environment.

### Option A: One-Line Installer (Linux VPS, Host Networking)

```bash
curl -fsSL https://raw.githubusercontent.com/sakullla/nginx-reverse-emby/main/scripts/deploy-compose.sh | sh
```

The script creates a directory, generates random tokens, and starts the stack with `network_mode: host`. Interactive prompts ask at most two questions:

1. **Panel domain** (e.g., `panel.example.com` — use a different domain from your business apps; press Enter to skip for temporary HTTP access).
2. **Cloudflare API Token** (optional; enables DNS-01 verification, or skip for HTTP-01).

Save the printed **Panel URL** and **Panel token**, then open the URL and sign in with the token.

### Option B: Bridge Compose + First-Run Web Setup Wizard

If `network_mode: host` is not available or you prefer explicit port mapping (e.g., Docker Desktop or container platforms), use [`docker-compose.bridge.yaml`](https://github.com/sakullla/nginx-reverse-emby/blob/main/docker-compose.bridge.yaml):

```bash
mkdir -p nginx-reverse-emby && cd nginx-reverse-emby
curl -O https://raw.githubusercontent.com/sakullla/nginx-reverse-emby/main/docker-compose.bridge.yaml
mkdir -p data
docker compose -f docker-compose.bridge.yaml up -d
```

Because `./data` is empty and both `API_TOKEN` and `MASTER_REGISTER_TOKEN` are unset, the control plane automatically enters **First-Run Setup Mode** and prints a one-time setup code to its logs:

```bash
docker compose -f docker-compose.bridge.yaml logs | grep "One-time Setup Code"
```

1. Open `http://<host>:8080` in your browser.
2. Enter the **One-time Setup Code** from the logs.
3. Leave the token fields blank to auto-generate strong random tokens, or enter custom `panel_token` and `register_token` values (minimum 16 characters, no placeholder values).
4. Submit to complete initialization. The control plane writes `./data/bootstrap.json` (`0600`), initializes the Secret Vault master key, locks Setup Mode permanently, and lets you sign in immediately.

See the [Deployment Guide](./deploy.md) for non-interactive Compose, HTTPS self-proxy setup, and PostgreSQL/MySQL options.

## Step 2: Create Your First HTTPS Rule

1. Open **Traffic Management → HTTP Rules**, select the `local` node, and click **Add Rule**.
2. Fill in the core fields:

| Field | Example | Notes |
| --- | --- | --- |
| **Frontend URL** | `https://app.example.com` | Choosing `https://` triggers automatic ACME certificate issuance |
| **Backend URL** | `https://origin.example.net` | Include scheme and port (`http://host.docker.internal:8096` for host services in Bridge mode) |
| **HTTP→HTTPS Redirect** | On (`301` or `308`) | Optional: automatically synthesizes a `:80` redirect route |
| **HTTP/3 (QUIC)** | On (optional) | Emits `Alt-Svc` and serves QUIC on UDP 443 |
| **Enabled** | On | Rules only take effect when enabled |

3. Save the rule. The `local` agent syncs automatically and issues an ACME certificate via HTTP-01 (requires TCP `80`) or DNS-01 (if configured via [Multi-DNS & DDNS](../guides/multi-dns-ddns.md)).

## Step 3: Verify Connectivity

Open `https://app.example.com` in your browser. If anything fails, run the read-only probe script directly on the proxy host (never include tokens or signed URLs):

```bash
curl -fsSL https://raw.githubusercontent.com/sakullla/nginx-reverse-emby/main/scripts/check-proxy.sh -o check-proxy.sh
sh check-proxy.sh --upstream https://origin.example.net --frontend https://app.example.com
```

## Step 4: Join Additional Nodes (Linux, macOS & Windows)

Open **Agents → Join Agent** in the panel to copy a one-line installer with a one-time enrollment token:

- **Linux (systemd)**:
  ```bash
  curl -fsSL https://panel.example.com/panel-api/public/join-agent.sh | sh -s -- \
    --register-token '<TOKEN>' --install-systemd
  ```
- **Windows (PowerShell 5.1 / 7+)**:
  ```powershell
  & ([scriptblock]::Create((irm 'https://panel.example.com/join-agent.ps1'))) -RegisterToken 'TOKEN' -InstallService
  ```

See [Agent Nodes](../guides/agents.md) for macOS, NAT nodes, PKI pinning, and uninstall instructions.

## Next Steps

- [Configure HTTPS for the panel itself](../guides/http-rules.md#self-proxying-the-panel-over-https)
- [Explore Unified Services](../guides/services.md) and [L4 Forwarding & TLS SNI](../guides/l4-rules.md)
- [Install Official Plugins (WAF, IP Policy, Rate Limit, Multi-DNS, Docker App, etc.)](../guides/plugins.md)
- [Set up Alert Notifications](../guides/alerts.md) and [Logs & Prometheus Metrics](../guides/observability.md)
