---
layout: home

hero:
  name: Nginx-Reverse-Emby
  text: 通用 HTTP/HTTPS 反代 + L4 TCP/UDP 转发控制面板
  tagline: 纯 Go 实现，不依赖 Nginx。支持自动 HTTPS、HTTP/3、L4 端口段与 TLS SNI 透传、跨平台 Agent、10 款官方插件、多 DNS、告警中心与 Prometheus 监控。
  actions:
    - theme: brand
      text: 快速开始
      link: /getting-started/quickstart
    - theme: alt
      text: 官方插件生态
      link: /guides/plugins
    - theme: alt
      text: English Docs
      link: /en/
    - theme: alt
      text: GitHub
      link: https://github.com/sakullla/nginx-reverse-emby

features:
  - icon: 🚀
    title: 开箱即用与 Web 初始化向导
    details: 一键部署或 Bridge 端口映射 Compose；空数据目录留空令牌即可进入一次性安装码保护的 Web 初始化向导，内置 local Agent。
    link: /getting-started/deploy
    linkText: 部署指南
  - icon: 🌐
    title: 全功能 HTTP / HTTPS 反向代理
    details: 支持自动 ACME 证书、单规则 HTTP/3 (QUIC)、HTTP→HTTPS 跳转、Basic Auth、响应头 / 安全预设 / CORS 与上游 TLS/SNI/超时。
    link: /guides/http-rules
    linkText: HTTP 反向代理
  - icon: 🔌
    title: 增强 L4 转发与 TLS SNI 透传
    details: TCP/UDP 端口段转发（offset/fixed，最多 1000 端口）、TCP TLS SNI 透传、PROXY Protocol（trusted_peers）与加密 Relay 隧道。
    link: /guides/l4-rules
    linkText: L4 端口转发
  - icon: 🧩
    title: 10 款官方签名插件
    details: 涵盖 WAF、IP 策略、速率限制、多 DNS 凭证中心、Docker 应用、四层反向穿透、Shadowsocks 服务、WebDAV、DoH 与资源加速。
    link: /guides/plugins
    linkText: 官方插件生态
  - icon: 🔔
    title: 告警通知与日志监控
    details: Vault 加密的 Webhook / Telegram / SMTP / Bark 告警中心；按需拉取访问日志与 Agent 运行日志，全局审计日志与 Prometheus 业务指标。
    link: /guides/observability
    linkText: 日志与监控
  - icon: 🖥️
    title: Linux / macOS / Windows 节点
    details: 节点主动连接控制面，NAT 后无需公网 IP；Windows 原生 PowerShell 一键加入与计划任务/服务托管，支持多 DNS DDNS 与流量额度。
    link: /guides/agents
    linkText: Agent 节点管理
---
