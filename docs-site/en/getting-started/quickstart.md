---
description: Deploy Nginx-Reverse-Emby, publish your first Web Service (HTTP/HTTPS) and Port Service (TCP/UDP) through the Service Center wizard, and verify end-to-end connectivity.
---

# Quick Start: Publish Your First Web & Port Services

This guide walks you through a complete end-to-end loop: deploy the control plane, sign in, and publish both a **Web Service (HTTP/HTTPS)** and a **Port Service (TCP/UDP)** through the unified **Service Center**. A single host can run everything with the embedded `local` agent before you add remote nodes, custom multi-hop Relay, or official plugins.

If you are publishing Emby or Jellyfin, also follow the [Emby / Jellyfin Media Services Guide](../guides/emby-jellyfin.md) to verify sign-in, playback, and seeking.

## Prerequisites

| Requirement | Example & Notes |
| --- | --- |
| Docker host | Linux VPS (Host networking) or any Docker Compose host (Bridge mode) |
| Website domain | e.g. `app.example.com` pointing to your entry node, with TCP `80` / `443` (and UDP `443` for HTTP/3) open |
| Backend address | Web backend such as `http://127.0.0.1:8096` or `https://origin.example.net`; port backend such as `127.0.0.1:25565` |

::: tip Localhost and Private IP Semantics
If your backend runs on a private home network (`192.168.x.x` or `127.0.0.1`) unreachable from your public VPS, enroll an Agent inside that network and pick it as the **Service Node** in the wizard. The control plane interprets `127.0.0.1` and private IPs relative to the **Service Node** — never the Entry Node's own localhost — and automatically sets up single-hop Relay when needed.
:::

## Step 1: Deploy and Sign In

### Option A: One-Line Installer (Recommended for Linux VPS, Host Networking)

```bash
curl -fsSL https://raw.githubusercontent.com/sakullla/nginx-reverse-emby/main/scripts/deploy-compose.sh | sh
```

The script creates a directory, generates random tokens, and starts the control plane with its embedded `local` agent. The domain prompt is for your **panel domain** (e.g. `panel.example.com`) — keep it separate from your application domains:

- Have a panel domain ready: point DNS to your VPS and enter it; Cloudflare Token is optional (skip to use HTTP-01).
- No domain yet: press Enter to start with temporary access or an SSH tunnel, and enable HTTPS for the panel later.

### Option B: Bridge Port-Mapping Compose + First-Run Web Setup Wizard

Ideal for Docker Desktop (macOS / Windows) or environments where `network_mode: host` is not suitable:

```bash
mkdir -p nginx-reverse-emby && cd nginx-reverse-emby
curl -O https://raw.githubusercontent.com/sakullla/nginx-reverse-emby/main/docker-compose.bridge.yaml
mkdir -p data
docker compose -f docker-compose.bridge.yaml up -d
```

When `data/` is empty and `API_TOKEN` / `MASTER_REGISTER_TOKEN` are unset, the control plane starts in Setup Mode and logs a one-time setup code:

```bash
docker compose -f docker-compose.bridge.yaml logs | grep "One-time Setup Code"
```

Open `http://<host-ip>:8080`, enter the `setup_code`, and complete token and Secret Vault initialization. See the [Deployment Guide](./deploy.md) for full details.

![Panel Login](/screenshots/panel-login.png)

After signing in, you land on **Overview**. Fresh installations display a data-driven **Getting Started Checklist** (online node → publish first service → verify access), which you can follow or dismiss and reopen later from the Help menu.

![Panel Overview](/screenshots/panel-dashboard.png)

## Step 2: Publish Your First Web Service (HTTP / HTTPS)

Open **Services → Publish Service** (`/services/new`) in the left sidebar to launch the full-screen wizard:

1. **Type & Template**: Choose **Publish a Website (HTTP / HTTPS)** and optionally pick a preset template (Emby / Jellyfin, NAS / Admin UI, Website / Blog / API, or Custom).
2. **Backend & Nodes**:
   - **Entry Node**: Pick `local` for a single host (or your public-facing entry node in a multi-node setup).
   - **Service Node**: Leave blank (same as Entry Node) on a single host, or pick the node that can reach your private backend.
   - **Backend Address**: Enter the full URL with scheme and port, e.g. `http://127.0.0.1:8096` (or `http://host.docker.internal:8096` in Bridge mode).
3. **Access Entry**:
   - **Frontend URL**: Select `https://` and enter `app.example.com`.
   - **Service Name**: Optional; defaults to the frontend domain.
4. **Path & HTTPS**:
   - Keep **Path Mode = Auto**. The control plane chooses direct delivery or automatically provisions/reuses a single-hop Relay listener.
   - For `https://` entries, **Automatic HTTPS certificate** and **HTTP → HTTPS redirect (`301`)** are enabled by default. `pass_proxy_headers` defaults to `false` (you can enable it in Advanced Settings or later under the service's **Settings** tab).
5. **Confirm Plan**: Click **Preview Plan & Continue**. The control plane runs a dry-run preview (without saving) showing the planned path, Relay listener plan (no listener is created when direct works), and certificate reuse/issuance plan. You can toggle **HTTP → HTTPS redirect** right on this screen, then click **Confirm & Publish Service**.
6. **Apply Progress**: Watch each affected node move from **Pending** to **Active**. Open **View Service Details** to copy or launch the public URL.

![Publish Web Service Wizard](/screenshots/panel-service-wizard-web.png)

![Confirm Publish Plan](/screenshots/panel-service-wizard-confirm.png)

### Verify Your Web Service from a Real Client

Open `https://app.example.com` in your browser and confirm the page loads with a valid TLS certificate. On the service's **Overview** tab, click **Confirm Client Access** to record your real-client verification separately from node-side system probes.

If the site does not load, run the read-only connectivity check on the entry node:

```bash
curl -fsSL https://raw.githubusercontent.com/sakullla/nginx-reverse-emby/main/scripts/check-proxy.sh -o check-proxy.sh
sh check-proxy.sh --upstream http://127.0.0.1:8096 --frontend https://app.example.com
```

You can also run live checks from the service detail **Diagnostics** tab.

## Step 3: Publish Your First Port Service (TCP / UDP)

Port services forward non-HTTP traffic such as SSH, game servers, databases, TLS SNI passthrough, or SOCKS/HTTP proxy entries. Open **Services → Publish Service**:

1. **Type & Template**: Choose **Forward a Port (TCP / UDP)** and optionally select a template (e.g., Game Server TCP or SSH).
2. **Backend & Nodes**: Select **Entry Node** (e.g. `local`), **Service Node** (blank for same host), and enter the backend host and port (e.g. `127.0.0.1` and `25565`).
3. **Access Entry**:
   - Pick **Protocol** (`TCP` or `UDP`) and **Access Mode** (**Single Port** to start; bounded Port Range, TLS SNI Passthrough, and Proxy Entry are also supported).
   - Enter **Listen Host** (default `0.0.0.0`) and **Public Port** (e.g. `25565`).
4. **Path & Advanced**: Keep **Auto** path mode (TCP probes backend reachability to decide direct vs. Relay; UDP cannot be auto-probed, so it defaults to direct with an explicit notice and can be switched to Relay manually).
5. **Confirm & Publish**: Review the dry-run plan and click **Confirm & Publish Service**.

![Publish Port Service Wizard](/screenshots/panel-service-wizard-port.png)

### Verify Your Port Service from an External Client

::: warning Firewall & Port Mapping
An **Active** agent status only means the agent bound the port locally — it does not prove your cloud firewall allows inbound traffic. In Host mode, open the port in your cloud security group and host firewall; in Bridge mode, also map the port under `ports:` in `docker-compose.bridge.yaml`.
:::

Test from your local machine (for example, TCP `25565`):

```bash
nc -vz <entry-node-public-ip-or-domain> 25565
```

For TCP port services, you can also run diagnostics directly from the service's **Diagnostics** tab.

## Next Steps

- [Service Center Overview](../guides/services.md) — Service statuses, detail tabs, entry cutovers, and safe deletion
- [Web Services Guide](../guides/services-web.md) / [Port Services Guide](../guides/services-port.md) — Deep dives for both service kinds
- [Deployment Guide](./deploy.md#securing-the-panel-with-https-self-proxy) — Publish an HTTPS Web Service for the panel itself
- [Agent Nodes](../guides/agents.md) — Join Linux, macOS, and Windows remote Agents
- [Official Plugin Ecosystem](../guides/plugins.md) — Install WAF, IP Policy, Rate Limit, and Multi-DNS
- Upgrading from the rule-era release? Read the [Service Center Upgrade & Migration Guide](../operations/upgrade-service-center.md) first
