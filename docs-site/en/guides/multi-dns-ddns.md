---
description: Configure the Multi-DNS Credential Center (cloudflare-dns plugin) for 10 DNS providers and automate ACME DNS-01 challenges and Agent DDNS A/AAAA updates.
---

# Multi-DNS & DDNS

The control plane routes both **ACME DNS-01 certificate challenges** and **Agent DDNS updates** through a unified Multi-DNS layer. Configure credentials once per domain suffix and reuse them everywhere.

## Multi-DNS Credential Center (`cloudflare-dns`)

The official `cloudflare-dns` plugin preserves its canonical plugin ID (`cloudflare-dns`), resource group (`resource-group/cloudflare-dns`), and Vault `secret_ref` / `mapping-catalog` schema for zero-break upgrades while serving as the **Multi-DNS Credential Center**.

### Supported Providers (10 Total)

Each domain suffix binds one provider (normalized to lowercase without trailing dots; **longest matching suffix wins**):

| Provider ID | Provider | API Endpoint | Notes |
| --- | --- | --- | --- |
| `cloudflare` | Cloudflare | `api.cloudflare.com` | Default for legacy mappings omitting `provider`; scoped API Token |
| `aliyun` | Alibaba Cloud DNS (AliDNS) | `alidns.aliyuncs.com` | AccessKey ID & Secret |
| `dnspod-cn` | DNSPod (China) | `dnsapi.cn` | DNSPod API Token |
| `dnspod-com` | DNSPod International | `api.dnspod.com` | DNSPod International credentials |
| `tencent-dns` | Tencent Cloud DNS | `dnspod.tencentcloudapi.com` | Tencent Cloud SecretId / SecretKey |
| `route53` | AWS Route 53 | `route53.amazonaws.com` | Native AWS SigV4 signing |
| `digitalocean` | DigitalOcean DNS | `api.digitalocean.com` | DigitalOcean API Token |
| `hetzner` | Hetzner DNS | `dns.hetzner.com` | Hetzner DNS API Token |
| `porkbun` | Porkbun | `api.porkbun.com` | Porkbun API Key & Secret Key |
| `webhook` | Generic HTTPS Webhook / ACME-DNS | Custom HTTPS URL | Strict `https://`-only, private/loopback/link-local/metadata SSRF guardrails, dial-time IP validation, and redirect blocking |

::: tip Secret Vault Storage
All provider credentials are written once into the host **Secret Vault** on create or rotate. They are never stored in plaintext plugin state and are never echoed in API responses, error messages, UI lists, or audit logs.
:::

### How Control-Plane DNS Routing Works

- **Cloudflare mappings & env fallback**: Resolved via `POST /.nre/providers/dns/token` or fallback env vars (`CLOUDFLARE_DNS_API_TOKEN`, `CF_DNS_API_TOKEN`, `CF_TOKEN`, `CF_Token`). Note: Cloudflare **ACME DNS-01** still requires setting `ACME_DNS_PROVIDER=cf` on the control plane whether credentials come from a `cloudflare` plugin mapping or the `CF_TOKEN` env fallback.
- **All non-Cloudflare providers**: The control plane accepts any plugin-managed DNS provider ID and routes ACME DNS-01 (`TXT`) and DDNS (`A`/`AAAA`) mutations through `POST /.nre/providers/dns/records/ensure` and `POST /.nre/providers/dns/records/delete` **without** requiring `ACME_DNS_PROVIDER`.

## Agent DDNS (Dynamic DNS)

For residential ISPs or nodes with dynamic public IPv4/IPv6 addresses, enable DDNS directly on the Agent:

1. **Public IP Probing**: Each Agent probes its public IPv4/IPv6 at most once every `NRE_DDNS_IP_PROBE_INTERVAL` (default `5m`) during heartbeat sync and reports changes to the control plane.
2. **Asynchronous Reconciliation**:
   - Heartbeat updates enqueue DDNS reconciliation asynchronously so DNS API latency never blocks the heartbeat path.
   - A background sweep runs every `NRE_DDNS_INTERVAL_MS` (default `300000` ms = 5 minutes) to handle retries and quiet nodes.
3. **Zero Credential Exposure to Agents**: DNS credentials remain exclusively on the control plane and are never sent to Agents.

### Quick Setup

1. Install and enable the `cloudflare-dns` plugin from the panel marketplace, then add a domain suffix mapping in **Infrastructure → Multi-DNS Credentials** (or configure `CF_TOKEN` for Cloudflare fallback).
2. Open **Agents → Select Agent → DDNS Settings**, enter the target hostname (e.g., `home-edge.example.com`), and enable IPv4 and/or IPv6 updates.
3. Save and check the Agent's DDNS status card for the synced IP and last reconcile timestamp.

### DDNS Environment Variables

| Variable | Default | Description |
| --- | --- | --- |
| `ACME_DNS_PROVIDER` | *(empty)* | Set to `cf` to enable Cloudflare ACME DNS-01 (required for both `cloudflare` mappings in the `cloudflare-dns` plugin and `CF_TOKEN` env fallback; not required for non-Cloudflare plugin providers) |
| `CLOUDFLARE_DNS_API_TOKEN` (aliases: `CF_DNS_API_TOKEN`, `CF_TOKEN`, `CF_Token`) | *(empty)* | Global Cloudflare fallback token used only when no plugin suffix mapping matches |
| `NRE_DDNS_IP_PROBE_INTERVAL` | `5m` | Minimum interval between Agent public IP probes |
| `NRE_DDNS_TTL` (alias `DDNS_TTL`) | `120` | DNS record TTL in seconds |
| `NRE_DDNS_TIMEOUT_MS` (alias `DDNS_TIMEOUT_MS`) | `15000` | Per-request DNS API timeout (ms) |
| `NRE_DDNS_INTERVAL_MS` (alias `DDNS_INTERVAL_MS`) | `300000` | Control-plane background DDNS sweep interval (ms) |
| `NRE_DDNS_API_BASE` (alias `DDNS_API_BASE`) | `https://api.cloudflare.com/client/v4` | Override Cloudflare API base URL |
