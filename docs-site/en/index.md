---
layout: page
sidebar: false
aside: false
title: Nginx-Reverse-Emby Help Center
eyebrow: Pure-Go Reverse Proxy & Multi-Node Forwarding Panel
titleLine: Put your services online
accentLine: in 5 minutes flat
description: Add automatic HTTPS and multi-node encrypted relays to Emby / Jellyfin, websites, APIs, or game servers. One container includes the control plane and embedded local node — no Nginx required.
pills:
  - Pure Go · Zero Nginx
  - Auto ACME HTTPS & HTTP/3
  - Emby / Jellyfin Streaming Boost
  - Multi-Node mTLS Relay
start: 5-Minute Quick Start
install: Install & Deploy
concepts: Visual Core Concepts
preview: Service Center UI preview (sample data)
zoom: Click to enlarge
stepsHeading: Zero to working in three steps
stepsLead: Skip hand-written Nginx configs — deploy, publish, and verify straight from your browser.
steps:
  - title: Start the Control Plane
    text: Launch one Docker container or native Windows service with an embedded local node and SQLite out of the box.
    hint: "docker compose up -d"
  - title: Enter Origin & Public Address
    text: Pick Emby / Web / Port in the Publish Service wizard and enter your existing backend URL and domain or port.
    hint: "127.0.0.1:8096 → media.example.com"
  - title: Auto HTTPS & Verify Live
    text: NRE issues your TLS certificate, syncs nodes, and lets you test live from mobile data or a real client.
    hint: "Status: Active · TLS Valid"
heading: What do you want to connect first?
pathsLead: Pick the workflow that matches your goal — every guide includes copy-paste steps and real-client checks.
paths:
  - icon: media
    title: Stream Emby / Jellyfin Away From Home
    text: Reach your home media library at media.example.com with Rillight acceleration and Range-based stream resume.
    action: Emby / Jellyfin Walkthrough
    link: guides/emby-jellyfin
  - icon: web
    title: Put a Website, NAS, or API on HTTPS
    text: Automated Let's Encrypt issuance & renewal, multi-backend load balancing, security headers, Basic Auth, and HTTP/3.
    action: Publish Your First Site
    link: getting-started/quickstart#website
  - icon: port
    title: Forward Game, SSH, or TLS Ports
    text: Single ports, contiguous port ranges, and shared-443 TLS SNI passthrough over TCP or UDP — no domain needed.
    action: Forward a Game Port
    link: getting-started/quickstart#port
featuresHeading: Why NRE?
featuresLead: Designed for 5-minute beginner onboarding and resilient multi-node operations.
features:
  - icon: media
    title: Streaming-First Optimization
    text: Built-in Rillight playback boost, automatic Range stream resume, WebSocket support, and configurable 302 rewrites.
  - icon: bolt
    title: 5-Minute Lightweight Deploy
    text: One container bundles the control plane and local agent; Windows users also get a native no-Docker installer.
  - icon: lock
    title: Zero-Touch Auto HTTPS
    text: Automated HTTP-01 and multi-provider DNS-01 ACME certificates that never silently downgrade to plain HTTP.
  - icon: layers
    title: Unified Service Center UI
    text: Manage Web and Port services together with pre-publish previews, live diagnostics, access logs, and history restore.
  - icon: network
    title: Multi-Node mTLS Relay
    text: Outbound-only remote agents work behind NAT, with automatic single-hop or custom multi-hop Internal PKI relays.
  - icon: cpu
    title: Pure Go & Plugin Ecosystem
    text: Low memory footprint, WASM security policies, Telegram / Webhook alerts, Prometheus metrics, and scoped MCP grants.
more: Popular shortcuts
links:
  - { text: Troubleshooting & FAQ, path: operations/troubleshooting }
  - { text: Environment Variables, path: reference/environment-variables }
  - { text: Backup & Restore, path: operations/backup-restore }
  - { text: Upgrade & Migration, path: operations/upgrade-service-center }
  - { text: API & MCP, path: reference/api }
---

<script setup>
import StartHere from '../.vitepress/theme/StartHere.vue'
</script>

<StartHere />
