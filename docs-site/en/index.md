---
layout: home

hero:
  name: Nginx-Reverse-Emby
  text: Service-Centered Pure Go Reverse Proxy & Port Forwarding Control Plane
  tagline: Zero Nginx dependency. Start from "Publish a Website" or "Forward a Port" with automatic direct/Relay path planning and HTTPS certificates, plus full advanced settings, 10 official plugins, Multi-DNS, alerts, and observability.
  actions:
    - theme: brand
      text: Quick Start
      link: /en/getting-started/quickstart
    - theme: alt
      text: Service Center
      link: /en/guides/services
    - theme: alt
      text: Upgrade Guide
      link: /en/operations/upgrade-service-center
    - theme: alt
      text: 中文文档
      link: /

features:
  - icon: 🧭
    title: Unified Service Center (Web + Port)
    details: Manage HTTP/HTTPS websites and TCP/UDP port forwards in one unified Service model. Publish in minutes with guided wizards, automatic direct or Relay path planning, and collapsible advanced settings with zero capability loss.
    link: /en/guides/services
    linkText: Service Center Overview
  - icon: 🌐
    title: Web Services (HTTP / HTTPS)
    details: Automatic ACME certificate reuse or issuance, HTTP-to-HTTPS redirect enabled by default, per-service HTTP/3 (QUIC), Basic Auth, response & security header presets, CORS, upstream TLS/SNI/timeouts, Rillight acceleration, and WASM policies.
    link: /en/guides/services-web
    linkText: Web Services Guide
  - icon: 🔌
    title: Port Services (TCP / UDP)
    details: Single ports, bounded port ranges (up to 1,000 ports with offset/fixed mapping), TCP TLS SNI passthrough sharing 443, SOCKS/HTTP proxy entry with auth, PROXY Protocol (trusted_peers), and multi-hop Relay.
    link: /en/guides/services-port
    linkText: Port Services Guide
  - icon: 🚀
    title: Zero-Friction Deploy & Cross-Platform Agents
    details: One-line Host install or Bridge Compose + setup-code-guarded Web Setup Wizard with an embedded local node. Remote Linux, macOS, and Windows Agents dial outbound — no public IP needed behind NAT.
    link: /en/getting-started/deploy
    linkText: Deployment Guide
  - icon: 🧩
    title: 10 Signed Official Plugins
    details: WAF, IP Policy, Rate Limit (GCRA), Multi-DNS Credential Center (10 providers), Docker App, Reverse L4, Shadowsocks Server, WebDAV, DoH, and Resource Accelerator — policies attach directly to services.
    link: /en/guides/plugins
    linkText: Official Plugins
  - icon: 🔔
    title: Alert Center & Full Observability
    details: Secret Vault-backed Webhook, Telegram, SMTP, and Bark alerts; on-demand access logs filtered by service_id, global CRUD audit logs, and Prometheus business metrics with read-only NRE_METRICS_TOKEN.
    link: /en/guides/observability
    linkText: Logs & Prometheus
---
