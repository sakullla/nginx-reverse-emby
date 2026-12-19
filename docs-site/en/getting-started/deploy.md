---
description: Deploy Nginx-Reverse-Emby using the one-line script, Bridge port-mapping Compose, Host Compose, First-Run Web Setup Wizard, HTTPS self-proxy, Secret Vault, and external databases.
---

# Deployment Guide

Nginx-Reverse-Emby ships as a single **pure Go** Docker image containing the control plane, web UI, embedded `local` agent, and prebuilt Linux/macOS/Windows agent binaries. No Nginx installation is required.

## Choosing Host Mode vs. Bridge Mode

| Mode | Compose File | Best For | Port Behavior |
| --- | --- | --- | --- |
| **Host networking** | `docker-compose.yaml` | Dedicated Linux VPS where you dynamically add Port Services and Relay listeners from the UI | Shares the host network stack; new service ports bind directly without restarting the container |
| **Bridge port-mapping** | `docker-compose.bridge.yaml` | macOS / Windows Docker Desktop, managed container hosts, or locked-down environments | Explicitly maps `8080`, `80`, `443/tcp`, `443/udp` (plus any custom service ports you add) and injects `host.docker.internal` |

## Option 1: One-Line Installer (Linux VPS)

```bash
curl -fsSL https://raw.githubusercontent.com/sakullla/nginx-reverse-emby/main/scripts/deploy-compose.sh | sh
```

Non-interactive / CI example:

```bash
curl -fsSL https://raw.githubusercontent.com/sakullla/nginx-reverse-emby/main/scripts/deploy-compose.sh | \
  sh -s -- \
  --dir nginx-reverse-emby \
  --domain panel.example.com \
  --cf-token YOUR_CF_TOKEN \
  --yes --non-interactive
```

Supported flags include `--dir`, `--image`, `--timezone`, `--domain`, `--public-url`, `--cf-token`, `--non-interactive`, and `--yes`. Equivalent environment variables: `API_TOKEN`, `MASTER_REGISTER_TOKEN`, `CF_TOKEN`, `ACME_DNS_PROVIDER`, `NRE_DOMAIN`, `NRE_NONINTERACTIVE=1`.

## Option 2: Bridge Compose + First-Run Web Setup Wizard

```bash
mkdir -p nginx-reverse-emby && cd nginx-reverse-emby
curl -O https://raw.githubusercontent.com/sakullla/nginx-reverse-emby/main/docker-compose.bridge.yaml
mkdir -p data
docker compose -f docker-compose.bridge.yaml up -d
```

Highlights of `docker-compose.bridge.yaml`:
- Maps `${PANEL_PORT:-8080}:8080`, `${HTTP_PORT:-80}:80`, `${HTTPS_PORT:-443}:443/tcp`, and `${HTTPS_PORT:-443}:443/udp` (for HTTP/3 QUIC). Add extra port ranges under `ports:` if you run Port Services or Relay listeners on `local`.
- Sets `PANEL_BACKEND_HOST: 0.0.0.0` inside the container so Docker port forwarding reaches the control plane. For public servers, bind `${PANEL_PORT:-8080}:8080` to `127.0.0.1:8080:8080` and expose the panel via HTTPS.
- Adds `extra_hosts: ["host.docker.internal:host-gateway"]` so Web and Port Services can target services running on the host via `host.docker.internal`.

### How First-Run Setup Mode Works

When **both** `API_TOKEN` (`NRE_PANEL_TOKEN`) and `MASTER_REGISTER_TOKEN` (`NRE_REGISTER_TOKEN`) are unset **and** the data directory `./data` is brand new (no `bootstrap.json` and no existing database/state):

1. The control plane starts in **Setup Mode** and logs a one-time 32-hex-character setup code:
   ```bash
   docker compose -f docker-compose.bridge.yaml logs | grep "One-time Setup Code"
   ```
2. All standard `/api/*`, `/panel-api/*`, and `/agent-api/*` endpoints return `503 setup_required` until setup completes, except health and setup routes (`/api/setup/status`, `POST /api/setup/complete`).
3. Invalid `setup_code` submissions are rate-limited (5 failures/minute per client IP, 20/minute globally → `429 Too Many Requests`).
4. Submitting the valid `setup_code` (with optional custom `panel_token` and `register_token` of at least 16 characters, or left blank for auto-generated 32-byte random tokens) atomically writes `./data/bootstrap.json` (`0600`), generates and persists a Secret Vault master key (unless `PANEL_VAULT_MASTER_KEY` is provided), swaps the live router to normal operation, and permanently locks Setup Mode.
5. **Safety guard**: If an existing database or state is already present in `./data` and environment tokens are omitted, the control plane refuses to enter Setup Mode and exits with an error rather than allowing re-initialization.

## Option 3: Manual Host Compose

```bash
mkdir -p nginx-reverse-emby && cd nginx-reverse-emby
curl -O https://raw.githubusercontent.com/sakullla/nginx-reverse-emby/main/docker-compose.yaml
mkdir -p data
```

Create a `.env` file (`chmod 600 .env`) with distinct 32+ character random tokens — `docker-compose.yaml` enforces required `${API_TOKEN:?...}` and `${MASTER_REGISTER_TOKEN:?...}` interpolation, so Compose will refuse to start if they are omitted. For zero-env startup into the First-Run Web Setup Wizard, use `docker-compose.bridge.yaml` above (or change `:?` to `:-` in your customized Host Compose file):

```ini
API_TOKEN=<random-32+-char-panel-token>
MASTER_REGISTER_TOKEN=<random-32+-char-register-token>
PANEL_VAULT_MASTER_KEY=<output-of-openssl-rand-hex-32>
PANEL_VAULT_KEY_ID=primary
NRE_TIMEZONE=UTC
```

Start the service:

```bash
docker compose up -d
```

Host Compose listens on `127.0.0.1:8080` by default. Open an SSH tunnel for initial sign-in:

```bash
ssh -L 8080:127.0.0.1:8080 root@<VPS_IP>
```

Health check endpoint: `http://127.0.0.1:8080/panel-api/health` (or `/healthz`).

## Securing the Panel with HTTPS Self-Proxy

1. Sign in, open **Services → Publish Service**, and create a **Web Service** on `local`:
   - **Frontend URL**: `https://panel.example.com`
   - **Backend URL**: `http://127.0.0.1:8080`
2. Once the certificate is active, update your Compose environment and run `docker compose up -d`:
   ```yaml
   environment:
     NRE_PUBLIC_URL: https://panel.example.com
     NRE_TRUST_FORWARDED_HEADERS: "true"
   ```

Only enable `NRE_TRUST_FORWARDED_HEADERS` when the upstream proxy (such as the embedded `local` agent) strips and rewrites client-supplied `X-Forwarded-*` headers.

## Secret Vault Master Key & Rotation

`PANEL_VAULT_MASTER_KEY` encrypts Alert channel secrets, Multi-DNS credentials, and plugin secrets. If left blank in env-var deployments, it is derived deterministically from `API_TOKEN`. If you ever plan to rotate `API_TOKEN`, set an explicit 32-byte `PANEL_VAULT_MASTER_KEY` (`openssl rand -hex 32`) up front and back it up together with `./data`.

To rotate an existing Vault key, provide the new `PANEL_VAULT_MASTER_KEY` + a new `PANEL_VAULT_KEY_ID` alongside `PANEL_VAULT_PREVIOUS_MASTER_KEY` (or `PANEL_VAULT_PREVIOUS_API_TOKEN`) + `PANEL_VAULT_PREVIOUS_KEY_ID`. After startup confirms re-encryption succeeded, remove the `PANEL_VAULT_PREVIOUS_*` variables.

## External Databases (Optional)

SQLite (`./data/panel.db`) is the zero-config default. To use PostgreSQL or MySQL:

```yaml
# PostgreSQL
environment:
  NRE_DATABASE_DRIVER: postgres
  NRE_DATABASE_DSN: "postgres://nre:nre@postgres:5432/nre?sslmode=disable"

# MySQL
environment:
  NRE_DATABASE_DRIVER: mysql
  NRE_DATABASE_DSN: "nre:nre@tcp(mysql:3306)/nre?parseTime=true&charset=utf8mb4"
```

MySQL needs version 8.0.17 or later (8.4 recommended); MariaDB is not supported. At startup the control plane switches its tables to `utf8mb4` with the case-sensitive `utf8mb4_0900_bin` collation. On an existing MySQL database, the first upgraded start converts every table still on another collation once, so back the database up first. If you set a custom `sql_mode` in the DSN, leave out `NO_ZERO_DATE` and `NO_ZERO_IN_DATE`.

## Outbound Proxy (Optional)

Marketplace Git refreshes and control-plane HTTP clients honor `HTTP_PROXY`, `HTTPS_PROXY`, and `NO_PROXY`. Keep `localhost,127.0.0.1,::1` and internal networks in `NO_PROXY` so control traffic is never routed through the outbound proxy.

See [Environment Variables Reference](../reference/environment-variables.md) for the complete list of control-plane and agent variables.
