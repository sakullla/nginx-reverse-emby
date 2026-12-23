---
title: 5-Minute Quick Start
description: Go from zero to a working Emby/Jellyfin media reverse proxy, HTTPS website, or forwarded game port in 5 minutes with copy-paste commands.
---

# 5-Minute Quick Start

This walkthrough takes you from **nothing installed** to **real external client access** — no Nginx installation and no hand-written config files.

| What do you want to connect first? | Time | Route |
| --- | --- | --- |
| Stream Emby or Jellyfin away from home | ~5 min | [Emby / Jellyfin Walkthrough](../guides/emby-jellyfin.md) |
| Put a website, NAS, or API on auto HTTPS | ~5 min | [Route A · Publish a website](#website) |
| Forward a game, SSH, or TCP/UDP port (no domain required) | ~3 min | [Route B · Forward a port](#port) |

::: tip Upgrading an existing NRE instance?
[Back up first](../operations/backup-restore.md) and review the [Service Center Upgrade & Migration Guide](../operations/upgrade-service-center.md).
:::

---

## Step 1: Start & Sign In to the Panel {#login}

If you haven't installed NRE yet, pick the command matching your host (full details in [Install & Deploy](./deploy.md)):

::: code-group
```sh [Linux One-Command Installer (Recommended)]
curl -fsSL https://raw.githubusercontent.com/sakullla/nginx-reverse-emby/main/scripts/deploy-compose.sh | sh
```

```sh [Linux Manual Docker Compose]
mkdir -p nginx-reverse-emby/data && cd nginx-reverse-emby
curl -fsSLO https://raw.githubusercontent.com/sakullla/nginx-reverse-emby/main/docker-compose.yaml
cat > .env <<EOF
API_TOKEN=$(openssl rand -hex 32)
MASTER_REGISTER_TOKEN=$(openssl rand -hex 32)
NRE_TIMEZONE=UTC
EOF
chmod 600 .env
docker compose up -d
grep '^API_TOKEN=' .env
```

```powershell [Native Windows (Elevated PowerShell)]
Invoke-WebRequest 'https://raw.githubusercontent.com/sakullla/nginx-reverse-emby/main/scripts/deploy-panel.ps1' -OutFile .\deploy-panel.ps1
.\deploy-panel.ps1 -InstallService -ListenAddr '127.0.0.1:8080' -SkipFirewall
```
:::

Open the panel and sign in:

- **First-Run Setup Wizard** (Native Windows / fresh Docker Bridge): read the one-time setup code from the install summary or `docker compose -f docker-compose.bridge.yaml logs | grep "One-time Setup Code"`, finish setup, and store the generated panel token privately.
- **Sign-In Screen** (Linux Installer / Manual Compose): paste your **`API_TOKEN` (Panel token)**. Without a domain, open an SSH tunnel from your computer (`ssh -L 8080:127.0.0.1:8080 user@your-server-ip`) and visit the complete local URL printed by the installer (keeping any `/panel-…` suffix).
- **Page unreachable or token rejected?** See [Troubleshooting · Access & Credentials](../operations/troubleshooting.md#login). Never share tokens in issues or screenshots.

![Panel token field on the sign-in page](/screenshots/panel-login.png)

On **Overview**, confirm the embedded **`local`** node shows **Online** (single-host setups need no extra agent). If no node is online, visit [Multi-Node Agents](../guides/agents.md).

![Overview of nodes and services](/screenshots/panel-dashboard.png)

> *UI Screenshot Slot: screenshots live under `docs-site/public/screenshots/` and can be refreshed in place as the panel UI evolves.*

---

## Step 2: Publish Your First Service

### Route A · Publish a Website or Emby / Jellyfin (Auto HTTPS) {#website}

Suppose a web app runs on your Linux server at `http://127.0.0.1:3000` (or Emby at `http://127.0.0.1:8096`) and you want visitors to open `https://app.example.com`:

1. **Point DNS & Open Ports**: Point `app.example.com` (A and any AAAA records) at your entry server's public IP. Allow inbound **TCP 443** (plus **TCP 80** for default HTTP-01 certificate validation, and **UDP 443** if you enable HTTP/3). Keep a separate domain for the admin panel.
2. **Launch the Wizard**: Open **Services → Publish Service**, select **Web Service (HTTP / HTTPS)** (or click the **Emby / Jellyfin** preset directly).
3. **Enter Both URLs**:
   - **Existing App URL (Backend)**: full URL with scheme, e.g. `http://127.0.0.1:3000` or `http://127.0.0.1:8096`.
   - **Public Domain**: select `HTTPS` and enter `app.example.com` (do not enter the public domain in both fields).
4. **Verify Node & Checks**: Keep Entry Node as `local` on host networking (for containers or remote hosts, see the [Target Address Table](#address)). Run the built-in DNS/backend checks before continuing.

![Original app address and public domain in the website form](/screenshots/panel-service-wizard-web.png)

5. **Preview & Confirm**: Review the route, HTTPS redirect, and certificate plan, then click **Confirm & Publish**. Monitor issuance under **Certificates** if pending. Failed issuance never silently downgrades to HTTP — see [Certificate Troubleshooting](../operations/troubleshooting.md#certificate).

![Check the path and certificate before publishing](/screenshots/panel-service-wizard-confirm.png)

**✅ How to verify**: Once status shows **Active**, disable Wi-Fi on your phone and open `https://app.example.com` over mobile data. Confirm the browser lock icon is valid and complete a real sign-in. For Emby / Jellyfin, run through the [5-step playback checklist](../guides/emby-jellyfin.md#playback-verification-checklist). Timeouts or 502? See [Website Troubleshooting](../operations/troubleshooting.md#website).

---

### Route B · Forward a Game or Custom Port (TCP / UDP) {#port}

Suppose a game server on the same Linux host listens on TCP `25565`, and friends should connect via `Public-IP:25566` with no domain required:

1. **Verify the origin**: Join the game server locally first and note whether it uses TCP, UDP, or both.
2. **Launch the Port Wizard**: Open **Services → Publish Service** → **Port Service (TCP / UDP)**, pick **Single Port** and **TCP**:
   - **Public Port**: `25566` (any available public port)
   - **Target**: `127.0.0.1:25565` (for Bridge or remote hosts, check the [Target Address Table](#address))
3. **Open Firewalls & Port Mappings**: Allow inbound **TCP 25566** in cloud and host firewalls. With Docker Bridge, also add `"25566:25566/tcp"` under `ports:` in `docker-compose.bridge.yaml` and re-run `docker compose -f docker-compose.bridge.yaml up -d`.

![Public port and target in the port forwarding form](/screenshots/panel-service-wizard-port.png)

4. **Publish**: Confirm entry `25566 → backend 25565`, submit, and wait for status to turn **Active**.

**✅ How to verify**: Have someone on another network join using `Public-IP:25566`. A TCP port check (`nc -vz`) only verifies the socket accepts connections; for UDP, verify actual gameplay packets with the real client. Stuck? See [Port Troubleshooting](../operations/troubleshooting.md#port).

---

## Which Target Address Should I Use? {#address}

**Golden Rule**: Backend addresses are always dialed **from the Service Node's perspective**. `127.0.0.1` always means the machine or container dialing your app. Examples below use media port `8096`:

| Where does your app run? | Target URL | Quick check |
| --- | --- | --- |
| Same host as Linux Host NRE or Native Windows NRE | `http://127.0.0.1:8096` | Run `curl -I http://127.0.0.1:8096` on that host |
| Host of a Docker Bridge container | `http://host.docker.internal:8096` | Ensure the host app listens on `0.0.0.0` / accepts Docker connections |
| Another container on the same Docker network | `http://jellyfin:8096` | Replace `jellyfin` with your Compose service name |
| Home LAN unreachable from your cloud VPS | [Join a home node](../guides/agents.md), pick it as Service Node, use `http://192.168.1.20:8096` | Confirm entry can reach the [Relay listener](../guides/relay.md); for outbound-only NAT, consider [`reverse-l4`](../guides/plugins.md#reverse-l4) |

---

## Next Steps

- [Core Concepts (Visual)](./core-concepts.md) — Understand Control Plane, Agents, Entry vs. Service nodes, and Auto Relay in 2 minutes
- [First Emby / Jellyfin Proxy](../guides/emby-jellyfin.md) — Streaming acceleration, stream resume, and playback checks
- [Auto SSL & ACME Certificates](../guides/certificates.md) — Wildcards and Multi-DNS / Cloudflare DNS-01
- [Alert Notifications](../guides/alerts.md) — Connect a Telegram Bot in 3 minutes for downtime and certificate alerts
