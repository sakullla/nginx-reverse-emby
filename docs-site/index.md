---
layout: home

hero:
  name: Nginx-Reverse-Emby
  text: 以服务中心为核心的纯 Go 反代与端口转发控制面板
  tagline: 不依赖 Nginx。从“发布网站”或“转发端口”出发，自动完成直连/Relay 路径规划与 HTTPS 证书准备，同时保留完整高级能力、10 款官方插件、多 DNS、告警与可观测性。
  actions:
    - theme: brand
      text: 快速开始
      link: /getting-started/quickstart
    - theme: alt
      text: 服务中心总览
      link: /guides/services
    - theme: alt
      text: 升级与迁移指南
      link: /operations/upgrade-service-center
    - theme: alt
      text: English Docs
      link: /en/

features:
  - icon: 🧭
    title: 统一服务中心（网站 + 端口）
    details: 用同一套“服务”模型管理 HTTP/HTTPS 网站与 TCP/UDP 端口转发。按场景向导 1 分钟发布，自动规划直连或单跳 Relay，高级设置按主题渐进展开且能力零丢失。
    link: /guides/services
    linkText: 服务中心总览
  - icon: 🌐
    title: 网站服务（HTTP / HTTPS）
    details: 自动复用或签发 ACME 证书，默认开启 HTTP→HTTPS 跳转，支持单服务 HTTP/3 (QUIC)、Basic Auth、响应头与安全预设、CORS、上游 TLS/SNI/超时、Rillight 播放加速与 WASM 安全策略。
    link: /guides/services-web
    linkText: 网站服务指南
  - icon: 🔌
    title: 端口服务（TCP / UDP）
    details: 支持单端口、连续端口段（最多 1000 个，offset/fixed 映射）、TCP TLS SNI 共享 443 透传、SOCKS/HTTP 代理入口与鉴权、PROXY Protocol（含 trusted_peers）与多跳 Relay。
    link: /guides/services-port
    linkText: 端口服务指南
  - icon: 🚀
    title: 开箱即用与跨平台节点
    details: 一键脚本或 Bridge Compose + 一次性安装码 Web 初始化向导，内置 local 节点；Linux / macOS / Windows 远程节点主动连接控制面，NAT 内网无需公网 IP。
    link: /getting-started/deploy
    linkText: 部署指南
  - icon: 🧩
    title: 10 款官方签名插件
    details: 涵盖 WAF、IP 策略、速率限制、多 DNS 凭证中心（10 种服务商）、Docker 应用、四层反向穿透、Shadowsocks 服务、WebDAV、DoH 与资源加速，策略直接绑定到服务。
    link: /guides/plugins
    linkText: 官方插件生态
  - icon: 🔔
    title: 告警通知与全链路可观测性
    details: Secret Vault 加密的 Webhook / Telegram / SMTP / Bark 告警中心；按 service_id 检索访问日志与审计日志，提供带只读 NRE_METRICS_TOKEN 的 Prometheus 业务指标。
    link: /guides/observability
    linkText: 日志与监控
---
