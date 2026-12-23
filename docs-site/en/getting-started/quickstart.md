---
title: Publish your first service
description: Sign in, choose a website or a port, and verify the result from another network.
---

# Publish your first service

Pick one route. Replace the sample domains, addresses and ports with your own. Screenshots show the panel with sample data.

| What do you already have? | Follow this route |
| --- | --- |
| A working website and a domain | [Publish a site](#website) |
| An Emby or Jellyfin server | [Publish your library and test playback](../guides/emby-jellyfin.md) |
| A game server address, port and protocol, with or without a domain | [Forward a port](#port) |

## Sign in first {#login}

Install on [Linux](./deploy.md#linux), [Windows](./deploy.md#windows) or [Docker Bridge](./deploy.md#bridge) and return here. Upgrading an existing installation? [Check the migration guide](../operations/upgrade-service-center.md).

- **First-run setup.** Find the one-time code in the Windows installation summary or Bridge container logs. Finish setup and store the generated panel token privately.
- **Sign-in page.** Enter the panel token you saved at installation. The Linux script labels it `Panel token`. For temporary HTTP, use the printed SSH tunnel and full local URL, including the random path.
- **Page unavailable or token rejected.** [Check access and credentials](../operations/troubleshooting.md#login). Keep credentials out of chat, screenshots and support requests.

![Panel token field on the sign-in page](/screenshots/panel-login.png)

Follow the guide in Overview or create a new service under **Services**. On a single machine you usually have a built-in `local` node. If no node is online, [connect or recover one](../guides/agents.md) first. You can skip the guide and reopen it from Help later.

![Overview of nodes and services](/screenshots/panel-dashboard.png)

## Route A · Publish a website {#website}

Suppose `http://127.0.0.1:3000` already works on your Linux server. You want visitors to use `https://app.example.com`.

1. **Prepare the domain.** Point `app.example.com` at your public entry server. Check its A record and any AAAA record. Allow TCP 443 at both the cloud and host firewalls. The default HTTP challenge also needs TCP 80. Reserve another name such as `panel.example.com` for administration. Without a domain, finish local setup first or use the port route for non-web traffic.
2. **Choose to publish a website.** Enter the existing app URL with its scheme. For public access, select HTTPS and enter `app.example.com`. Use different addresses for the original app and the new domain.
3. **Check where the connection starts.** In this example, `local` shares the host network with the app. For containers or other machines, [choose the correct address](#address). Run the available backend and DNS checks, then resolve any errors.

![Original app address and public domain in the website form](/screenshots/panel-service-wizard-web.png)

4. **Preview and publish.** Check the path from the public domain to the original app, certificate plan and redirect. Confirm publication after the preview succeeds. If issuance is pending, check **Certificates**. [Fix validation errors](../operations/troubleshooting.md#certificate) before retrying the existing service.

![Check the path and certificate before publishing](/screenshots/panel-service-wizard-confirm.png)

**How do I know it works?** Once the nodes apply the change, turn off Wi-Fi on your phone and open the new URL over mobile data. Look for a valid certificate and complete a real task such as signing in. For a media library, [test playback and seeking](../guides/emby-jellyfin.md). [Timeouts and 502 errors](../operations/troubleshooting.md#website)

## Route B · Forward a game port {#port}

Suppose a game server on the same Linux machine already listens on TCP `25565`. Friends will use a free public port, `25566`, with no domain required. Check your game's protocol before choosing TCP.

1. **Check the game server.** Join it at the original address and record its protocol, host and port.
2. **Choose port forwarding.** Select a single port and TCP. Set public port `25566`, target host `127.0.0.1` and target port `25565`. For a combined target field enter `127.0.0.1:25565`. [Adjust the target](#address) if the app runs elsewhere.
3. **Allow access.** Permit players to connect to TCP `25566` at both firewalls. With Bridge networking [map the port](./deploy.md#bridge) as `25566:25566/tcp`. If your game requires UDP, select and map that protocol too.

![Public port and target in the port forwarding form](/screenshots/panel-service-wizard-port.png)

4. **Check and publish.** Confirm the entry port is `25566` and the backend port is `25565`. Publish and wait for the nodes to apply the change. If another process owns the entry port, choose a free one and update your mapping and firewall.

**How do I know it works?** Have a friend on another network join the game using your public IP followed by `:25566`. A successful TCP test only shows that the port accepts connections. For UDP, use the actual client and check for a response. [Troubleshoot game ports](../operations/troubleshooting.md#port)

## Which target address should I use? {#address}

Use an address reachable from the **node connecting to your app**. Its `127.0.0.1` refers to that machine or container. These examples use media port `8096`.

| Where is the app? | Target and check |
| --- | --- |
| Same machine as the native Windows node or Linux host network | `http://127.0.0.1:8096`. Try it on that machine first. |
| Host of the Bridge container | `http://host.docker.internal:8096`. The host app must accept connections from Docker. |
| Another container on the same Docker network | `http://jellyfin:8096`. Replace `jellyfin` with your service name. |
| Home network unreachable from the cloud | [Join a home node](../guides/agents.md) and select it to reach an address like `http://192.168.1.20:8096`. Confirm the entry node can reach the [Relay listener](../guides/relay.md). For outbound-only networks, consider [reverse tunneling](../guides/plugins.md#reverse-l4). |

An **online node** can talk to the panel. Check configuration progress, backend probes and external client access separately. Use service details for diagnostics and logs. Record client verification only after testing.
