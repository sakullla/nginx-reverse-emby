---
description: Backup & restore best practices, security checklist, and common troubleshooting steps for Nginx-Reverse-Emby.
---

# Backup, Security & Troubleshooting

## Backup & Restore

- **Configuration Backup**: Export JSON backups (full or selective) from **Settings → Backup & Restore** (`GET /api/system/backup/export`), and preview before importing (`POST /api/system/backup/import/preview`).
- **Full Disaster Recovery**: Back up `./data` (SQLite database, `bootstrap.json`, Internal PKI files) together with your `.env` / `PANEL_VAULT_MASTER_KEY` and any external `NRE_PKI_MASTER_KEY_FILE` as a single encrypted recovery point.
- **Internal PKI Protected Backup**: Use **Certificate Center → Internal PKI → Protected Export/Import** when migrating or rotating PKI authorities.

::: warning Protect Sensitive Data
Never commit `./data`, `.env`, `bootstrap.json`, private keys, or API tokens to Git repositories or public cloud storage.
:::

## Security Checklist

1. Use distinct 32+ character random strings for `API_TOKEN` and `MASTER_REGISTER_TOKEN`.
2. Enable HTTPS for the panel promptly and set `NRE_PUBLIC_URL`.
3. Use a dedicated read-only `NRE_METRICS_TOKEN` for Prometheus scraping rather than `API_TOKEN`.
4. Set an explicit `PANEL_VAULT_MASTER_KEY` if you intend to rotate `API_TOKEN` in the future.
5. Configure least-privilege scoped API tokens for Multi-DNS providers and restrict `trusted_peers` when decoding PROXY Protocol.

## Troubleshooting

### Proxy Rule Is Unreachable

Check in order:
1. **DNS**: Does the frontend domain resolve to the Agent node's public IP?
2. **Firewalls & Port Mapping**: Are TCP `80` / `443` (and UDP `443` for HTTP/3, or custom L4 ports) open in both cloud security groups and host firewall? If using `docker-compose.bridge.yaml`, confirm the ports are mapped under `ports:`.
3. **Upstream Reachability**: Run `curl -I <backend_url>` from the Agent node itself. In Bridge mode, use `host.docker.internal:<port>` rather than `127.0.0.1` to reach services on the Docker host.
4. **Rule & Agent State**: Confirm the rule is enabled, assigned to the right Agent, and that the latest revision applied cleanly.
5. **Read-Only Probe**:
   ```bash
   curl -fsSL https://raw.githubusercontent.com/sakullla/nginx-reverse-emby/main/scripts/check-proxy.sh -o check-proxy.sh
   sh check-proxy.sh --upstream https://origin.example.net --frontend https://app.example.com
   ```
6. **Live Logs**: Open **Logs → Access Logs** and **Agents → Agent Detail → Runtime Logs** to inspect exact upstream or TLS errors without SSH.

### First-Run Setup Wizard Does Not Appear

- Setup Mode activates **only** when both `API_TOKEN` (`NRE_PANEL_TOKEN`) and `MASTER_REGISTER_TOKEN` (`NRE_REGISTER_TOKEN`) are unset **and** `./data` contains neither `bootstrap.json` nor an existing database.
- If you see `refusing to enter first-run setup mode`, existing control-plane state was detected in `./data`; supply your existing tokens via environment variables or restore `bootstrap.json`.
- Too many wrong `setup_code` attempts return `429 Too Many Requests` (5 per minute per client IP, 20 globally); wait for the `Retry-After` window and check the exact code in `docker compose logs`.

### ACME Certificate Issuance Fails

- **HTTP-01**: Verify TCP `80` is reachable from the public internet and not blocked by a CDN proxy or ISP.
- **DNS-01**: Verify the domain suffix is mapped in **Infrastructure → Multi-DNS Credentials** (`cloudflare-dns` plugin) or that `ACME_DNS_PROVIDER=cf` and a valid `CF_TOKEN` are set.
- Check **Infrastructure → Certificate Center** for the detailed last error, and configure [Alert Notifications](../guides/alerts.md) for `cert.renewal_failed`.

### Access Logs or Runtime Logs Return `agent_offline`

On-demand log queries require an active bidirectional task stream between the control plane and the target Agent. Confirm the Agent is online in **Agents** and check network connectivity from the Agent to `NRE_PUBLIC_URL` (or `NRE_AGENT_CONTROL_LISTEN`).
