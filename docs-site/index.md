---
layout: page
sidebar: false
aside: false
title: Nginx-Reverse-Emby 帮助中心
eyebrow: 纯 Go 反向代理与多节点转发面板
titleLine: 5 分钟把你的服务
accentLine: 安全连到全世界
description: 为 Emby / Jellyfin 媒体库、网站、API 或游戏服务器配置自动 HTTPS 与多节点加密中继。单容器内置 local 节点，支持 Linux、Windows 与 Docker，无需安装 Nginx。
pills:
  - 纯 Go 运行时 · 零 Nginx 依赖
  - 自动 ACME HTTPS / HTTP3
  - Emby / Jellyfin 流媒体加速
  - 多节点 mTLS Relay 中继
start: 5 分钟快速上手
install: 安装与部署
concepts: 核心概念图解
preview: 服务中心界面预览（示例数据）
zoom: 点击看大图
stepsHeading: 从零到可用，只需三步
stepsLead: 不写一行 Nginx 配置，在浏览器里走完安装、建站到实测播放。
steps:
  - title: 启动 NRE 控制面
    text: 用一条命令启动 Docker 容器或 Windows 原生服务，自带内置 local 节点与 SQLite。
    hint: "docker compose up -d"
  - title: 填入原地址与域名
    text: 在「发布服务」向导中选择 Emby / 网站 / 游戏端口，填好原地址与访问入口。
    hint: "127.0.0.1:8096 → media.example.com"
  - title: 自动签发 HTTPS 并实测
    text: 自动完成 ACME 证书申请与节点下发，切到手机移动数据直接打开验证。
    hint: "状态：运行中 · 证书有效"
heading: 你想先完成什么？
pathsLead: 按你的实际目标选一条实战路径，文档全程提供复制即用的命令与检查清单。
paths:
  - icon: media
    title: 外出流畅看 Emby / Jellyfin
    text: 通过 media.example.com 在手机和电视播放家里媒体库，内置 Rillight 加速与断流续传。
    action: Emby / Jellyfin 反代实战
    link: guides/emby-jellyfin
  - icon: web
    title: 给网站、NAS 或 API 配 HTTPS
    text: 自动签发并续期 Let's Encrypt 证书，支持多后端负载均衡、安全头、Basic Auth 与 HTTP/3。
    action: 5 分钟发布第一个网站
    link: getting-started/quickstart#website
  - icon: port
    title: 转发游戏、SSH 或 TLS 端口
    text: 支持 TCP/UDP 单端口、连续端口段与共享 443 TLS SNI 透传，没有域名也能直接用 IP 连接。
    action: 转发一个游戏端口
    link: getting-started/quickstart#port
featuresHeading: 为什么选择 NRE？
featuresLead: 兼顾新手开箱即用与多节点生产运维。
features:
  - icon: media
    title: 流媒体专属优化
    text: 内置 Rillight 播放加速、Range 断流自动续传、WebSocket 透传与可控 302 重定向改写。
  - icon: bolt
    title: 5 分钟轻量部署
    text: 单容器自带控制面与 local Agent；Windows 也提供免 Docker 原生服务安装脚本。
  - icon: lock
    title: 零门槛自动 HTTPS
    text: 自动 HTTP-01 与多服务商 DNS-01 证书签发续期，签发失败绝不静默降级为明文 HTTP。
  - icon: layers
    title: 统一服务中心 UI
    text: 网站与端口服务集中管理，提供发布前预览、实时诊断、访问日志、流量统计与变更历史回滚。
  - icon: network
    title: 多节点与加密 Relay
    text: 远程 Agent 主动出站连控制面，跨节点内网后端自动建立内部 PKI mTLS 加密隧道。
  - icon: cpu
    title: 纯 Go 与插件生态
    text: 低内存占用，支持 WASM 安全策略、Telegram / Webhook 告警、Prometheus 与 MCP 自动化。
more: 常用直达入口
links:
  - { text: 排障指南与新手 FAQ, path: operations/troubleshooting }
  - { text: 环境变量速查, path: reference/environment-variables }
  - { text: 备份与恢复, path: operations/backup-restore }
  - { text: 升级与迁移, path: operations/upgrade-service-center }
  - { text: API 与 MCP, path: reference/api }
---

<script setup>
import StartHere from './.vitepress/theme/StartHere.vue'
</script>

<StartHere />
