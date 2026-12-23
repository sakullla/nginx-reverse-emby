# Install & Deploy

NRE runs on a **pure-Go Control Plane + embedded `local` Agent** architecture — **no Nginx installation required**. Pick the deployment path that best matches your host:

| Environment | Recommended Method | First Sign-In | Best For |
| --- | --- | --- | --- |
| **Linux server** with Docker Host networking | [One-Command Installer](#linux) (Recommended) | Printed `Panel token` | Most VPS and Linux home-server beginners |
| **Linux server** with full Compose / `.env` control | [Manual Host Compose](#manual) | Self-generated `API_TOKEN` + SSH tunnel | Docker Compose & ops automation users |
| **Docker Desktop (macOS/Windows)** or explicit port limits | [Bridge Compose](#bridge) | One-time `Setup Code` from container logs | Local trials, NAS bridge mode, strict port maps |
| **Windows host** without Docker | [Native Windows Service](#windows) | `Setup Code` printed in PowerShell | Direct Windows installations |

::: info Note on Legacy Standalone Nginx Mode
`deploy.sh`, `legacy/conf.d/`, and repo-root `nginx.conf` are retained only for legacy standalone Nginx host-mode setups and are not part of the default Go control-plane runtime. New users do not need them.
:::

For an existing installation, [back up](../operations/backup-restore.md) and [read the upgrade notes](../operations/upgrade-service-center.md) first. Replace all domain names, IPs and account names in these examples.

## Linux server {#linux}

Run the following in your SSH session on the server. If you have no panel domain, first restrict public access to TCP `8080` in your cloud firewall. Temporary HTTP mode listens on `0.0.0.0:8080`. Check for existing listeners before taking over ports 80 or 443.

```sh
curl -fsSL https://raw.githubusercontent.com/sakullla/nginx-reverse-emby/main/scripts/deploy-compose.sh | sh
```

1. **Domain.** Enter an administration domain that points at the entry machine, such as `panel.example.com`. Use a separate name such as `media.example.com` for your media library. The installer attempts to create an HTTPS service for the panel, so you may already see one service at first sign-in. Leave the name blank for temporary access with a random path.
2. **Certificate.** Skip Cloudflare credentials for HTTP-01. Public TCP 80 is required for the challenge and TCP 443 for HTTPS. With Cloudflare, limit your API token to the relevant zone with zone read and DNS read/edit permissions. Avoid the Global API Key.
3. **Save your credentials.** Store the complete URL and `Panel token` privately. Use the latter to sign in. Reserve `MASTER_REGISTER_TOKEN` for enrolling agents.
4. **Open the panel.** Use the printed HTTPS address once the certificate is valid. For temporary HTTP, pending certificates or HTTP fallback, use the SSH tunnel below.

Run the printed tunnel command **on your computer**. Replace `user@server.example.com` with your SSH destination.

```sh
ssh -L 8080:127.0.0.1:8080 user@server.example.com
```

Keep the session open and copy the full local URL from the installer. Include any `/panel-…` suffix. The tunnel leaves the remote listener in place, so continue to restrict public HTTP access. From Overview, [publish your first service](./quickstart.md).

::: details Installation directory and unattended setup
The installer saves `docker-compose.yaml`, `.env` and `data/` under `nginx-reverse-emby/` by default. Review the existing configuration before running it in the same directory again. It reuses saved settings and tokens. Prompts use `/dev/tty` where available.

```sh
curl -fsSL https://raw.githubusercontent.com/sakullla/nginx-reverse-emby/main/scripts/deploy-compose.sh | sh -s -- --domain panel.example.com --yes --non-interactive
```

Use `--domain` for self-proxy mode. With an existing HTTPS reverse proxy, use `--public-url https://panel.example.com` instead and forward to `127.0.0.1:8080` on this machine. Other options include `--dir`, `--image`, `--timezone`, `--cf-token`, `--non-interactive` and `--yes`. You can supply `API_TOKEN`, `MASTER_REGISTER_TOKEN`, `CF_TOKEN`, `ACME_DNS_PROVIDER`, `NRE_DOMAIN` and `NRE_NONINTERACTIVE=1` through the environment. Keep credentials out of shell history.
:::

## Native Windows {#windows}

On amd64 or arm64, open an elevated PowerShell window in a fresh directory. This downloads the installer and registers a service that runs at boot. Only the local machine can directly access the management port.

```powershell
Invoke-WebRequest 'https://raw.githubusercontent.com/sakullla/nginx-reverse-emby/main/scripts/deploy-panel.ps1' -OutFile .\deploy-panel.ps1
.\deploy-panel.ps1 -InstallService -ListenAddr '127.0.0.1:8080' -SkipFirewall
```

If script execution is blocked, review the source and script, then follow your environment's execution policy. You can also use [Bridge Compose](#bridge).

1. On the Windows machine, open the printed **Web UI URL**, typically `http://127.0.0.1:8080`.
2. On first run enter the **Setup Code**. If it is missing, check the **Log File** shown in the summary. On an existing instance, sign in with the panel token you saved.
3. Save the generated panel token. From Overview, [choose what to publish](./quickstart.md). Open service ports separately for external traffic. `-SkipFirewall` adds no inbound rules. Management and service ports are independent.

::: details Services, scheduled tasks and upgrades
The service uses `%ProgramData%\nre-panel` by default. A standard user gets a scheduled task that starts at sign-in and uses `%LOCALAPPDATA%\nre-panel`. You can also specify `-InstallTask`. Check **Data Dir** in the output. Existing installations retain `panel.env`.

Use the original installation account and directory. Run `.\deploy-panel.ps1 -Upgrade` to upgrade or `.\deploy-panel.ps1 -Uninstall` to uninstall while retaining data. `-PurgeData` deletes the data, so back up first. On a slow connection, download the matching archive from [Releases](https://github.com/sakullla/nginx-reverse-emby/releases), verify it against `SHA256SUMS.txt`, extract the script, executable and manifest together and run the second installation command above.

For local operations, use the commands printed by the installer. The example below uses the default administrator directory. Replace `status` with `logs` or `diagnose` as needed.

```powershell
& "$env:ProgramData\nre-panel\bin\nre-control-plane.exe" --env-file "$env:ProgramData\nre-panel\panel.env" status
```

Administrators can use `-ConfigureFirewall` to create `NRE-Panel-*` inbound rules. Choose either that option or `-SkipFirewall`. For port conflicts, check `Get-NetTCPConnection -State Listen` and `netsh http show servicestate`. For denied bindings, inspect reserved ranges with `netsh interface ipv4 show excludedportrange protocol=tcp`. Use Linux nodes for plugins requiring Linux process isolation.
:::

## Bridge port mapping {#bridge}

Use a POSIX shell on the Docker Compose host in a fresh directory. On Windows you can use a WSL terminal with Docker Desktop integration.

```sh
mkdir nginx-reverse-emby && cd nginx-reverse-emby
curl -fsSLO https://raw.githubusercontent.com/sakullla/nginx-reverse-emby/main/docker-compose.bridge.yaml
mkdir data
```

**Edit `docker-compose.bridge.yaml` before startup.** Replace the first mapping under `ports` with `"127.0.0.1:8080:8080"`. Keep the container listener on `0.0.0.0` and retain HTTP 80 and HTTPS 443 mappings. For the game example add `- "25566:25566/tcp"` under the same `ports` list. Add the UDP mapping too if required. Map to the entry listener port, which may differ from the game process port.

```sh
docker compose -f docker-compose.bridge.yaml config -q
docker compose -f docker-compose.bridge.yaml up -d
docker compose -f docker-compose.bridge.yaml logs | grep "One-time Setup Code"
```

Fix any validation errors before starting the container. Open `http://127.0.0.1:8080` on the host or use the SSH tunnel above for a remote machine. Enter the latest setup code, save your generated panel token and [publish a service](./quickstart.md).

Use the included `host.docker.internal:host-gateway` mapping for host apps that accept connections from the container. After adding a service or Relay port, run `docker compose -f docker-compose.bridge.yaml up -d` again and check both host and cloud firewalls.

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

## Manual Host Compose {#manual}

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
ssh -L 8080:127.0.0.1:8080 user@server.example.com
```

Replace the SSH destination with your own. Open `http://127.0.0.1:8080` and sign in with `API_TOKEN`. Check health at `http://127.0.0.1:8080/panel-api/health` (or `/healthz`).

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
