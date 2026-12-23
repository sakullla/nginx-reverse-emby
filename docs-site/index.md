---
layout: page
sidebar: false
aside: false
title: 从这里开始
eyebrow: 自托管反向代理与端口转发
titleLine: 给你的服务
accentLine: 一个好记的地址
description: 用一个面板给网站配上 HTTPS，让家里的媒体库用域名打开，或把游戏端口转到另一台机器。支持 Linux、Windows 和 Docker，无需安装 Nginx。
start: 发布第一个服务
install: 选择安装方式
preview: 服务列表截图，使用示例数据
zoom: 点击看大图
heading: 你想怎样访问服务？
paths:
  - icon: media
    title: 在外面看家里的电影
    text: 让电视或手机通过 media.example.com 登录 Emby 或 Jellyfin。媒体库在家，入口可以在云端。
    action: 配置媒体库并测试播放
    link: guides/emby-jellyfin
  - icon: web
    title: 用域名打开网站
    text: 为已运行的博客、网站或 API 配置 HTTPS。需要一个域名和能接收公网访问的入口。
    action: 从现有网址开始
    link: getting-started/quickstart#website
  - icon: port
    title: 邀请朋友加入游戏
    text: 把服务器的一个空闲端口转到游戏服。知道协议和端口就能开始，可以直接用公网 IP。
    action: 转发一个游戏端口
    link: getting-started/quickstart#port
more: 已经在用？
links:
  - { text: 排查访问问题, path: operations/troubleshooting }
  - { text: 备份与恢复, path: operations/backup-restore }
  - { text: 升级与迁移, path: operations/upgrade-service-center }
  - { text: API 与 MCP, path: reference/api }
---

<script setup>
import StartHere from './.vitepress/theme/StartHere.vue'
</script>

<StartHere />
