---
title: First Emby / Jellyfin Reverse Proxy
description: Publish Emby or Jellyfin in 5 minutes using the Service Center wizard with auto HTTPS, Rillight acceleration, Range stream resume, and playback checks.
---

# Emby / Jellyfin Media Services

Suppose your library already opens on your LAN at `http://192.168.1.20:8096` (or locally at `http://127.0.0.1:8096`), and you want smooth remote playback at **`https://media.example.com`** on phones, tablets, and TVs.

> Emby or Jellyfin still handles storage and transcoding; NRE adds automated HTTPS, WebSocket passthrough, **Rillight playback acceleration**, `Range`-based **automatic stream resume**, and optional multi-node encrypted relays.

## Step 1: Pick Your Network Topology

After you [install and sign in](../getting-started/quickstart.md#login), match your setup to the diagram below:

```mermaid
flowchart LR
    subgraph A["Scenario A: Single-Host (Simplest)"]
        P1["📱 Remote Client"] -->|"HTTPS 443"| L1["⚡ NRE local Agent"]
        L1 -->|"http://127.0.0.1:8096"| E1["🎬 Local Emby / Jellyfin"]
    end
    subgraph B["Scenario B: Cloud Entry + Home Media Server"]
        P2["📱 Remote Client"] -->|"HTTPS 443"| VPS["☁️ Public VPS (Entry Node)"]
        VPS -->|"🔒 mTLS Relay Tunnel"| Home["🏠 Home Agent (Service Node)"]
        Home -->|"http://192.168.1.20:8096"| E2["🎬 Home NAS Emby / Jellyfin"]
    end
```

| Deployment | Entry Node | Service Node | Target URL Example |
| --- | --- | --- | --- |
| Media server on the **same machine** (Linux Host / Native Windows) | `local` | Blank (same as Entry) | `http://127.0.0.1:8096` |
| Media server on Docker Bridge host | `local` | Blank | `http://host.docker.internal:8096` |
| Entry host can reach your home LAN directly | `local` or entry node | Blank | `http://192.168.1.20:8096` |
| Cloud VPS cannot reach your home LAN directly | Cloud VPS node | [Join a home node](./agents.md) & select it | `http://192.168.1.20:8096` (from home node's view) |

::: warning Outbound-only home network (no inbound port)?
An online home node confirms the outbound management channel works. If the cloud entry cannot dial your home node's [Relay listener port](./relay.md), either open that port or use the official [`reverse-l4` reverse-tunnel plugin](./plugins.md#reverse-l4).
:::

---

## Step 2: Prepare Domain & Firewall Ports

1. Choose a domain **separate from your admin panel** (e.g. `panel.example.com` for admin, `media.example.com` for Emby/Jellyfin).
2. Point `media.example.com` (A and any AAAA records) to your entry node's public IP.
3. Open **TCP 443** in cloud and host firewalls, plus **TCP 80** for default HTTP-01 issuance (or use [DNS-01 validation](./certificates.md#acme-dns-01-multi-dns--cloudflare) when port `80` is unavailable).

---

## Step 3: Publish Through the Service Center Wizard

1. Open **Services → Publish Service**, pick **Web Service (HTTP / HTTPS)**, and select the **Emby / Jellyfin Media Library** preset (pre-configures port `8096`, HTTPS redirect, and Rillight acceleration).
2. **Existing App URL**: Enter the verified backend URL (`http://127.0.0.1:8096` or `http://192.168.1.20:8096`). For cross-node setups, make sure your home node is selected as the **Service Node**.
3. **Public Domain**: Select `HTTPS` and enter `media.example.com`.
4. **Preview & Publish**: Keep Path Mode on **Auto (`auto`)**, inspect the route and certificate plan, and click **Confirm & Publish**.
5. **Wait for Active**: Once the certificate issues and nodes sync, status turns **Active**.

![Website form with sample domain and library address](/screenshots/panel-service-wizard-web.png)

---

## Step 4: 5-Point Playback Verification Checklist {#playback-verification-checklist}

Loading the login screen is not enough! Turn off Wi-Fi on your phone, connect over mobile data, and add `https://media.example.com` in your browser or Emby / Jellyfin / Infuse client (sign in with your media account, **never** your panel token):

1. **Sign-in & posters**: Libraries, artwork, and item metadata load cleanly.
2. **Playback start**: Common codecs start cleanly with video, audio, and subtitles.
3. **Seeking & pause/resume**: Jump repeatedly into the middle/end of a movie; pause for 30 seconds and resume.
4. **Sustained playback**: Watch 5–10 minutes continuously to confirm zero mid-stream stalls or unexpected skips.
5. **Origin baseline comparison**: When diagnosing buffering, compare direct vs. proxied playback on the same client and file to separate transcoding bottlenecks from network path issues.

Click **Confirm Client Access** on the service **Overview** tab once verified.

---

## Common Streaming Issues

### Login Page Opens, but Playback Fails

- Confirm the client points at `https://media.example.com` (default HTTPS port `443`).
- Check whether your media server issues 302 redirects to an unreachable LAN IP — or conversely, if your origin intentionally redirects to external CDN/cloud direct links, disable 302/307 rewriting under **Settings → Upstream & Timeouts**. See [When to Disable 302/307 Redirect Rewriting](../operations/troubleshooting.md#when-to-disable-302-307-redirect-rewriting).

### Seeking Fails or High-Latency Buffering

- **Rillight Media Acceleration**: Ensure **Rillight** is enabled under **Settings → Performance & Protocol** to boost throughput across high-latency links.
- **Range Stream Resume**: Enabled by default (`NRE_HTTP_STREAM_RESUME_ENABLED=true`); requires the backend to advertise `Accept-Ranges: bytes` with a stable `ETag` or `Last-Modified` (see [Web Services — Stream Resume](./services-web.md#stream-resume)).
- **HTTP/3 (QUIC)**: Enable per-service HTTP/3 under **Settings → Performance & Protocol** (ensure UDP `443` is open).

### Isolating Where the Problem Happens

Dispatch live probes from the service's **Diagnostics** tab or run the [Read-Only Connectivity Check](../operations/troubleshooting.md#read-only-connectivity-check) on the entry node. Never post `.env`, panel tokens, private keys, or signed playback URLs in public issues.
