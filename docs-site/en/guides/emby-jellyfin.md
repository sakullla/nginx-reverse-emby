---
title: Emby / Jellyfin Media Services & HTTPS
description: Publish Emby or Jellyfin through the Service Center wizard with automatic HTTPS, verify playback and seeking, and troubleshoot stalls or buffering.
---

# Emby / Jellyfin Media Services

Suppose you can already open `http://192.168.1.20:8096` at home. You want to open the same library at `https://media.example.com` when away. Replace both examples with your own addresses. Emby or Jellyfin still handles storage and transcoding. Playback speed depends on your network and origin.

## Which machine can reach the library?

[Install and sign in](../getting-started/quickstart.md#login), then point a domain separate from the management domain at the public entry node. Allow TCP 80 for the default HTTP challenge and TCP 443 for HTTPS.

| Deployment | Choose a node and target |
| --- | --- |
| Library on the same machine | Choose `local`. With host networking or native Windows, try `http://127.0.0.1:8096`. For Bridge, [check the address table](../getting-started/quickstart.md#address). |
| Entry machine can reach your home network | Enter the private URL that works from that machine. Check the app accepts its connections. |
| Cloud entry cannot reach your home network directly | [Join a home node](./agents.md) and select it to connect to the library. Check the cloud entry can reach the [Relay listener](./relay.md) on the home node. |

::: warning Outbound connections only?
An online node has a management connection. If the entry cannot connect to the home Relay, first establish a reachable network path or consider [reverse tunneling](./plugins.md#reverse-l4). Verify playback separately.
:::

## Enter the two addresses

1. From Overview or Services, publish a website and pick the Emby / Jellyfin preset. Check its port.
2. Enter the existing library URL you verified earlier. If your home node connects to the app, make sure it is selected.
3. For public access, select HTTPS and enter `media.example.com`. Keep automatic routing. Review the domain, connection path and certificate plan before publishing.
4. Once the nodes apply the configuration and the certificate is valid, disconnect your phone from Wi-Fi and open the new address in a browser. Add `https://media.example.com` in the media client and use your media account. Keep the panel token private.

![Website form with sample domain and library address](/screenshots/panel-service-wizard-web.png)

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
