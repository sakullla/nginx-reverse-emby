---
layout: page
sidebar: false
aside: false
title: Start here
eyebrow: Self-hosted reverse proxy and port forwarding
titleLine: Your services,
accentLine: easy to reach
description: Add HTTPS to a site, use your media library away from home or forward a game port. One panel runs on Linux, Windows or Docker with no Nginx dependency.
start: Publish a service
install: Install options
preview: Services with sample data
zoom: View full size
heading: What would you like to connect?
paths:
  - icon: media
    title: Stream away from home
    text: Sign in to Emby or Jellyfin at media.example.com. Keep your library at home and use a cloud server as the public entry point.
    action: Set up and test playback
    link: guides/emby-jellyfin
  - icon: web
    title: Put a site on your domain
    text: Give an existing blog, website or API an HTTPS address. Bring a domain and a server that can receive public connections.
    action: Start with your current URL
    link: getting-started/quickstart#website
  - icon: port
    title: Invite friends to a game
    text: Forward an available port to your game server. Check the protocol and port, then share your public IP with other players.
    action: Forward a game port
    link: getting-started/quickstart#port
more: Already up and running?
links:
  - { text: Troubleshoot, path: operations/troubleshooting }
  - { text: Back up and restore, path: operations/backup-restore }
  - { text: Upgrade, path: operations/upgrade-service-center }
  - { text: API and MCP, path: reference/api }
---

<script setup>
import StartHere from '../.vitepress/theme/StartHere.vue'
</script>

<StartHere />
