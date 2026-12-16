---
description: "Understand the building blocks of Nginx-Reverse-Emby: Control Plane, Agents, HTTP & L4 Rules, Services, Egress Profiles, Relay Tunnels, Certificates, and Plugins."
---

# Core Concepts

A five-minute overview of how Nginx-Reverse-Emby works.

## Control Plane & Agent Nodes

Nginx-Reverse-Emby splits management from traffic execution into two roles:

| Role | What It Is | Responsibilities |
| --- | --- | --- |
| **Control Plane** | The container started by Docker Compose | Stores rules, certificates, Vault secrets, audit logs, and alert rules; serves the Web UI, API, and `/api/metrics`; runs control-plane RPC plugins |
| **Agent Node** | A lightweight Go binary (`nre-agent`) running on each proxy server | Listens on configured HTTP/HTTPS and L4 ports, forwards traffic, runs WASM/Agent plugins, captures bounded local access logs, and reports traffic & business metrics |

Every control-plane container embeds a ready-to-use **`local` Agent**. For single-server use, you do not need to install any remote agent.

When you add remote Linux, macOS, or Windows servers, each Agent **dials outbound** to the control plane over heartbeat and task streams. The control plane never initiates connections to Agents, which means Agents work seamlessly behind NAT or private firewalls.

## Rules vs. Unified Services

- **HTTP Rules** route traffic by domain and HTTP metadata (TLS, HTTP/3, redirects, Basic Auth, headers, CORS, WASM policies). Ideal for web apps, APIs, and media servers.
- **L4 Rules** forward raw TCP/UDP ports, bounded port ranges (`offset`/`fixed`), or TCP TLS SNI streams without terminating TLS. Ideal for databases, SSH, game servers, and non-HTTP services.
- **Unified Services** provide a higher-level, service-centric workflow that orchestrates entry URLs, reachability probes, certificate status, direct vs. Relay path selection, and safe cutover/retirement in one place.

## Certificates, Multi-DNS & DDNS

- **Public Certificates** secure HTTPS frontends via automatic Let's Encrypt ACME (**HTTP-01** or **DNS-01**) or manual PEM upload, with automatic 24-hour renewal checks.
- **Internal PKI** is a separate security domain inside **Certificate Center → Internal PKI** that issues mutual TLS (mTLS) tunnel identities for Relay listeners and encrypted Agent control channels.
- **Multi-DNS (`cloudflare-dns` plugin)** binds domain suffixes to any of 10 DNS providers (Cloudflare, AliDNS, DNSPod, Tencent Cloud DNS, Route 53, DigitalOcean, Hetzner, Porkbun, Webhook) and feeds both ACME DNS-01 and Agent DDNS.

## Egress Profiles & Relay Tunnels

- **Egress Profiles** attach an outbound `direct`, `socks`, or `http` proxy to any HTTP or L4 rule.
- **Relay Tunnels** build encrypted mTLS channels (TLS/TCP or QUIC) between Agents so traffic can hop across one or more intermediate nodes (`Client → Entry Agent → Relay Layer(s) → Exit Agent → Backend`).

## Sandboxed Official Plugins

Optional features — WAF, IP/GeoIP Policy, GCRA Rate Limit, Multi-DNS, Docker Compose App Management, Reverse L4 Tunneling, Shadowsocks Server, WebDAV, DoH, and Resource Acceleration — are delivered as Ed25519-signed plugins with explicit permission grants and resource budgets. Core proxy stability is preserved even if an optional plugin fails.

## Next Steps

- [Quick Start](./quickstart.md)
- [HTTP / HTTPS Reverse Proxy](../guides/http-rules.md)
- [L4 Forwarding & TLS SNI](../guides/l4-rules.md)
- [Official Plugin Ecosystem](../guides/plugins.md)
