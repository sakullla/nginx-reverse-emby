---
description: Issue, renew, and manage HTTPS TLS certificates via ACME HTTP-01, Multi-DNS DNS-01, or manual PEM upload, plus HTTP/3 and Internal PKI domain separation.
---

# Certificates & ACME HTTPS

Nginx-Reverse-Emby automates Let's Encrypt ACME issuance and renewal for HTTPS frontends while also supporting manual PEM uploads.

## Certificate Center & Internal PKI Separation

Open **Certificates** (`/certs`) in the left sidebar to manage public HTTPS / ACME and manually uploaded PEM certificates. Each certificate lists the **Services** currently referencing it, and shared certificates are always preserved when one service is deleted.

Internal tunnel identities, CA rotation, revocation, one-time enrollment tokens, and protected SQLite PKI backups live in a separate security domain under **Advanced → Internal PKI** (`/pki`), strictly isolated from public website certificates.

![Certificates List](/screenshots/panel-certificates.png)

![Create Certificate Form](/screenshots/panel-certificate-form.png)

## Three Public Certificate Sources (How to Choose)

```mermaid
flowchart TD
    Q1{"Need wildcard certs (*.example.com)<br/>or is public TCP 80 unavailable?"}
    Q1 -->|"No (standard domain + ports 80/443 open)"| H1["✅ ACME HTTP-01 (Zero-Config Default)<br/>Auto-issued and auto-renewed on publish"]
    Q1 -->|"Yes"| Q2{"Already have commercial / self-signed PEM files?"}
    Q2 -->|"No (want auto-renewal)"| D1["✅ ACME DNS-01<br/>Install cloudflare-dns Multi-DNS plugin<br/>or set ACME_DNS_PROVIDER=cf + CF_TOKEN"]
    Q2 -->|"Yes"| M1["📄 Manual PEM Upload<br/>Renew manually before expiry"]
```

| Source | Best For |
| --- | --- |
| **ACME HTTP-01 (Automatic)** | Standard public domains where TCP `80` and `443` are reachable |
| **ACME DNS-01 (Multi-DNS / Cloudflare)** | Wildcard certificates (`*.example.com`), closed port `80`, or private domains |
| **Manual PEM Upload** | Commercial, corporate-CA, or self-signed certificates |

## ACME HTTP-01 (Zero-Config Default)

Creating a [Web Service](./services-web.md) with an `https://` frontend URL automatically reuses a matching valid certificate or requests a Let's Encrypt certificate (Go issuance defaults to RSA 3072 keys) without silently downgrading to HTTP on failure. Requirements:

1. Domain DNS points to the Agent node.
2. External traffic can reach TCP `80` (for HTTP-01 challenge) and TCP `443` (for HTTPS).

## ACME DNS-01 (Multi-DNS & Cloudflare)

Use DNS-01 for wildcard domains (`*.example.com`) or environments without port `80`:

1. **Recommended — Multi-DNS Credential Center (`cloudflare-dns` plugin)**: Bind any domain suffix to one of 10 supported DNS providers (Cloudflare, AliDNS, DNSPod CN/Com, Tencent Cloud DNS, AWS Route 53, DigitalOcean, Hetzner, Porkbun, or SSRF-guarded HTTPS Webhook). All credentials live encrypted in Secret Vault.
   - **Non-Cloudflare providers** (`aliyun`, `dnspod-cn`, `dnspod-com`, `tencent-dns`, `route53`, `digitalocean`, `hetzner`, `porkbun`, `webhook`) work for ACME DNS-01 directly via the plugin record API (`/.nre/providers/dns/records/{ensure,delete}`) **without** setting `ACME_DNS_PROVIDER`.
   - **Cloudflare mappings** (`cloudflare`) still require `ACME_DNS_PROVIDER=cf` on the control plane to enable the Cloudflare ACME DNS-01 lifecycle; issuance resolves the matched domain's Vault-backed Token from `cloudflare-dns` first.
2. **Environment fallback (Cloudflare only)**: When no plugin suffix mapping matches a domain, setting `ACME_DNS_PROVIDER=cf` alongside a Cloudflare API token falls back to the environment variable:
   ```ini
   ACME_DNS_PROVIDER=cf
   CF_TOKEN=your-cloudflare-api-token
   ```
   Supported Cloudflare env aliases (highest priority first): `CLOUDFLARE_DNS_API_TOKEN` > `CF_DNS_API_TOKEN` > `CF_TOKEN` > `CF_Token`. Use a scoped API Token (`Zone:Read`, `DNS:Read`, `DNS:Edit` limited to your zone), never a Global API Key. See [Multi-DNS & DDNS](./multi-dns-ddns.md) for full details.

## Manual PEM Upload

1. Select **Manual Upload** when creating a certificate.
2. Paste the certificate PEM, private key PEM, and optional CA chain PEM.
3. Check **Self-signed certificate** if applicable.

::: tip Renewal Reminder
Manually uploaded certificates are not auto-renewed. Let's Encrypt ACME certificates are scanned every 24 hours (`NRE_MANAGED_CERT_RENEW_INTERVAL`) with a per-certificate ACME timeout of 60 minutes (`NRE_MANAGED_CERT_ACME_TIMEOUT`). Configure [Alert Notifications](./alerts.md) to receive `cert.expiring` and `cert.renewal_failed` alerts.
:::

## HTTP/3 (QUIC)

Enable HTTP/3 either **per HTTPS Web Service** (`http3_enabled` in [Web Services](./services-web.md)) or as a node-wide default via `NRE_HTTP3_ENABLED=true`. Active services advertise `Alt-Svc` and accept QUIC on UDP `443` alongside HTTP/1.1 and HTTP/2.
