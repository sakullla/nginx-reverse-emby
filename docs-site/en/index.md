---
layout: home

hero:
  name: Nginx-Reverse-Emby
  text: General-Purpose HTTP/HTTPS Proxy & L4 TCP/UDP Control Plane
  tagline: Pure Go with zero Nginx dependency. Automatic HTTPS, HTTP/3, L4 port ranges & TLS SNI passthrough, cross-platform Agents, 10 official plugins, Multi-DNS, alerts, and Prometheus observability.
  actions:
    - theme: brand
      text: Quick Start
      link: /en/getting-started/quickstart
    - theme: alt
      text: Official Plugins
      link: /en/guides/plugins
    - theme: alt
      text: 中文文档
      link: /
    - theme: alt
      text: GitHub
      link: https://github.com/sakullla/nginx-reverse-emby

features:
  - icon: 🚀
    title: Bridge Compose & Web Setup Wizard
    details: Deploy with one command or docker-compose.bridge.yaml. Starting with an empty data dir and unset tokens opens a setup-code-guarded first-run Web Setup Wizard with an embedded local Agent.
    link: /en/getting-started/deploy
    linkText: Deployment Guide
  - icon: 🌐
    title: Full-Featured HTTP / HTTPS Proxy
    details: Automatic ACME TLS, per-rule HTTP/3 (QUIC + Alt-Svc), HTTP-to-HTTPS redirect (301/308), bcrypt Basic Auth, response headers / security presets / CORS, and per-rule upstream TLS/SNI/timeouts.
    link: /en/guides/http-rules
    linkText: HTTP Proxy Guide
  - icon: 🔌
    title: L4 Port Ranges & TLS SNI Passthrough
    details: Forward single ports or ranges (up to 1,000 ports with offset/fixed mapping), route TCP TLS by ClientHello SNI without terminating TLS, PROXY Protocol (trusted_peers), and Relay tunnels.
    link: /en/guides/l4-rules
    linkText: L4 Forwarding Guide
  - icon: 🧩
    title: 10 Signed Official Plugins
    details: WAF, IP Policy, Rate Limit (GCRA), Multi-DNS Credential Center (10 providers), Docker App, Reverse L4, Shadowsocks Server, WebDAV, DoH, and Resource Accelerator.
    link: /en/guides/plugins
    linkText: Explore Plugins
  - icon: 🔔
    title: Alert Center & Observability
    details: Secret Vault-backed Webhook, Telegram, SMTP, and Bark alerts; on-demand Agent access & runtime logs, global CRUD audit logs, and Prometheus business metrics with NRE_METRICS_TOKEN.
    link: /en/guides/observability
    linkText: Logs & Prometheus
  - icon: 🖥️
    title: Linux, macOS & Windows Agents
    details: Agents dial outbound to the control plane so NAT nodes need no public IP. Includes one-line PowerShell Windows join (/join-agent.ps1), Multi-DNS DDNS, and traffic quotas.
    link: /en/guides/agents
    linkText: Agent Management
---
