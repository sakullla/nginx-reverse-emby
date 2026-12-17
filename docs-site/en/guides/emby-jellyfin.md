---
title: Emby / Jellyfin Media Services & HTTPS
description: Publish Emby or Jellyfin through the Service Center wizard with automatic HTTPS, verify playback and seeking, and troubleshoot stalls or buffering.
---

# Emby / Jellyfin Media Services

Publish your Emby or Jellyfin server behind your own HTTPS domain so TVs, set-top boxes, phones, and browsers can connect directly without client-side proxy setup.

NRE does not store, scrape, or transcode media. Playback throughput depends on the actual network path and bandwidth across Client → Entry Node → Backend.

## Choosing the Right Topology

| Where Your Media Server Runs | Recommended Setup |
| --- | --- |
| Same VPS or directly reachable public/LAN host | Publish a Web Service on `local` with the backend URL |
| Private home network (`127.0.0.1` / `192.168.x.x`) unreachable from your VPS | Enroll an Agent on your home host, then pick your VPS as **Entry Node**, home Agent as **Service Node**, and keep **Path Mode = Auto** for automatic single-hop Relay |

Complete the [Quick Start](../getting-started/quickstart.md) deployment first if you have not installed the control plane yet.

## Publishing with the Built-In Template

Open **Services → Publish Service** (`/services/new`):

1. **Type & Template**: Choose **Publish a Website (HTTP / HTTPS)** and select the **Emby / Jellyfin Media** template (pre-fills port `8096`, HTTP→HTTPS redirect, and Rillight playback acceleration).
2. **Backend & Nodes**:
   - **Entry Node**: `local` on a single host, or your public VPS in a multi-node setup.
   - **Service Node**: Leave blank on a single host, or select your home/LAN node.
   - **Backend Address**: e.g. `http://192.168.1.100:8096` or `http://127.0.0.1:8096`.
3. **Access Entry**: Enter `https://media.example.com` (keep the panel itself on a separate domain such as `panel.example.com`).
4. **Path & HTTPS**: Keep **Auto** so certificates and direct/Relay routing are planned automatically.
5. **Confirm & Publish**: Review the dry-run plan, publish, and wait for **Active**.

In your Emby / Jellyfin client, enter `https://media.example.com` and sign in with your **media server account** (not your NRE Panel token).

## Playback Verification Checklist

Loading the login page alone is not enough. Test on your real client and network:

1. **Sign-in & browsing**: Libraries, posters, and item metadata load cleanly.
2. **Playback start**: Common formats start with expected video, audio, and subtitles.
3. **Seeking & pause/resume**: Jump to the middle of a video, pause, and resume.
4. **Sustained playback**: Watch long enough to confirm no mid-stream stalls or unexpected episode skips.
5. **Baseline comparison**: Compare direct vs. proxied playback on the same client and file to separate origin/transcoding limits from proxy path issues.

Click **Confirm Client Access** on the service **Overview** tab once verified.

## Common Issues

### Login Page Opens, but Playback Fails

Verify the client connects to your public domain and check whether the backend redirects media URLs to an unreachable LAN address. See [When to Disable 302/307 Redirect Rewriting](../operations/troubleshooting.md#when-to-disable-302-307-redirect-rewriting).

### Seeking Fails or Mid-Stream Stalls

Compare directly against the origin first. Stream resume requires the backend to support `Accept-Ranges: bytes` with a stable `ETag` or `Last-Modified` (see [Web Services — Stream Resume](./services-web.md#stream-resume)). On high-latency links, confirm **Rillight Media Acceleration** is enabled under **Settings → Performance & Protocol**.

### Isolating Where the Problem Happens

Run live checks from the service's **Diagnostics** tab or run the [Read-Only Connectivity Check](../operations/troubleshooting.md#read-only-connectivity-check) on the entry node. Never post `.env`, panel tokens, private keys, or signed playback URLs in public issues.
