---
description: "Security checklist for Nginx-Reverse-Emby: strong tokens, Secret Vault and PKI key handling, panel HTTPS exposure, least-privilege DNS tokens, and Agent enrollment hygiene."
---

# Security Best Practices

Review these baseline practices before exposing Nginx-Reverse-Emby to the public internet.

## Tokens & Secrets

- Use distinct, random 32+ character strings for `API_TOKEN` and `MASTER_REGISTER_TOKEN`.
- Never commit `.env`, `./data`, `bootstrap.json`, certificates, or private keys to Git or cloud drives.
- Back up `PANEL_VAULT_MASTER_KEY` (or the panel token it is derived from) together with your database as one consistent recovery point. To rotate the Vault key after secrets exist, use the `PANEL_VAULT_PREVIOUS_*` workflow in [Environment Variables](./environment-variables.md).
- Keep the Internal PKI master key (`data/pki/master.key` or `NRE_PKI_MASTER_KEY_FILE`) in a private writable directory (`0700`, key file `0600`) so protected restores can rotate it atomically.
- Use a dedicated read-only `NRE_METRICS_TOKEN` for Prometheus scraping instead of `API_TOKEN`.

## Panel Exposure

- Host Compose binds the panel to `127.0.0.1:8080` by default; sign in over an SSH tunnel first.
- Publish a self-proxy **Web Service** (`https://panel.example.com` → `http://127.0.0.1:8080`) on `local`, then set `NRE_PUBLIC_URL=https://panel.example.com`.
- Enable `NRE_TRUST_FORWARDED_HEADERS="true"` only when an upstream proxy (such as the bundled `local` Agent) strips and rewrites client-supplied `X-Forwarded-*` headers.
- Do not expose plain HTTP port `8080` publicly without firewall restrictions.

## Firewall & Least Privilege

- Open only required ports: `80` / `443` (plus `443/udp` for HTTP/3) for Web Services, and the exact ports configured by your Port Services and Relay listeners.
- Use scoped DNS API tokens (e.g. Cloudflare Zone Read + DNS Read/Edit restricted to your zone), never global account keys.
- Periodically audit **Nodes** to remove retired Agents, and keep external PostgreSQL / MySQL ports off the public internet.

## Timely Upgrades

Keep the control plane and remote Agents up to date, and always create a backup before upgrading. See [Backup & Restore](../operations/backup-restore.md) and [Service Center Upgrade Guide](../operations/upgrade-service-center.md).
