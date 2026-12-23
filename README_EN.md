# Nginx-Reverse-Emby

[简体中文](./README.md) · **English** · [Help center](https://sakullla.github.io/nginx-reverse-emby/en/) · [Releases](https://github.com/sakullla/nginx-reverse-emby/releases) · [Before upgrading](https://sakullla.github.io/nginx-reverse-emby/en/operations/upgrade-service-center)

**Put a website on HTTPS, reach your home media library or invite friends to a game.** NRE is an open-source, self-hosted reverse proxy and port forwarding panel for one or more machines. Both the panel and the forwarding agent run in Go. No Nginx installation is required.

| Goal | Bring | Walkthrough |
| --- | --- | --- |
| Stream from Emby or Jellyfin | A working library, a domain and a public entry point | [Sign in and test playback](https://sakullla.github.io/nginx-reverse-emby/en/guides/emby-jellyfin) |
| Publish a blog, site or API | A running web app, a domain and a public entry point | [Open a site over HTTPS](https://sakullla.github.io/nginx-reverse-emby/en/getting-started/quickstart#website) |
| Forward a game port | A public IP, a free port and the game's protocol | [Join using an IP address](https://sakullla.github.io/nginx-reverse-emby/en/getting-started/quickstart#port) |

[**Install the panel**](#install-the-panel) · [Already installed](#publish-a-service) · [Troubleshooting](https://sakullla.github.io/nginx-reverse-emby/en/operations/troubleshooting)

[![Panel showing service addresses and status](./docs-site/public/screenshots/panel-services-list.png)](./docs-site/public/screenshots/panel-services-list.png)

*Panel screenshot with sample data. Select the image to enlarge it.*

## Install the panel

Choose one method. The built-in `local` node can connect to applications on the same machine. Public access requires an entry point that accepts inbound connections on your chosen ports. If your home network has no public IP, you can use a cloud server and [add a home node](https://sakullla.github.io/nginx-reverse-emby/en/guides/agents). Check the forwarding path separately from the management connection.

> Coming from an older version? [Back up first](https://sakullla.github.io/nginx-reverse-emby/en/operations/backup-restore) and [read the migration notes](https://sakullla.github.io/nginx-reverse-emby/en/operations/upgrade-service-center). Legacy rules migrate to services and older agents may need upgrading. Keep your existing data and credentials.

### Linux server with Docker

Run the [installer](./scripts/deploy-compose.sh) over SSH. If you have no panel domain, restrict public access to TCP `8080` at your cloud firewall first. Temporary HTTP mode listens on public interfaces.

```sh
curl -fsSL https://raw.githubusercontent.com/sakullla/nginx-reverse-emby/main/scripts/deploy-compose.sh | sh
```

- **With a panel domain**, enter a name like `panel.example.com` that already points to your server. The default challenge needs public TCP 80 and HTTPS needs TCP 443. Cloudflare credentials are optional.
- **Without a domain**, leave it blank. Run the printed SSH tunnel command on your computer and use the complete local URL, including its random path. Avoid sending credentials over plain HTTP on a public network.
- Sign in with the printed **Panel token** and store it privately. The registration token is for nodes. Use the tunnel if the certificate is still pending.

### Native Windows

In an elevated PowerShell window on the server, run the [installer](./scripts/deploy-panel.ps1). This registers a service at boot and binds the management panel to loopback.

```powershell
Invoke-WebRequest 'https://raw.githubusercontent.com/sakullla/nginx-reverse-emby/main/scripts/deploy-panel.ps1' -OutFile .\deploy-panel.ps1
.\deploy-panel.ps1 -InstallService -ListenAddr '127.0.0.1:8080' -SkipFirewall
```

Open the printed **Web UI URL** and enter the **Setup Code** on first run. Save the generated panel token for future sign-ins. Allow inbound service ports separately. [Windows maintenance and troubleshooting](https://sakullla.github.io/nginx-reverse-emby/en/getting-started/deploy#windows)

### Docker Desktop or explicit port mapping

Follow the [Bridge Compose guide](https://sakullla.github.io/nginx-reverse-emby/en/getting-started/deploy#bridge). Bind the management port locally before starting the container. Read the one-time setup code from its logs. Map game ports in Compose with the correct protocol.

## Publish a service

Start from Overview or create a service under **Services**. Pick one example and replace its addresses with your own.

- **Publish a site.** With host networking on Linux, your local media server might run at `http://127.0.0.1:8096`. Point `media.example.com` at the entry node, enter the existing URL and the new address `https://media.example.com`, review the route and certificate, then publish. Test sign-in and playback over mobile data. Use separate domains for the panel and the library.
- **Forward a game port.** If a game on that machine listens on TCP `25565`, pick single-port forwarding. Set a free public port such as `25566`, target `127.0.0.1:25565` and allow inbound TCP `25566`. Join from another network using the server's public IP with `:25566`. Check whether your game needs TCP or UDP.

`127.0.0.1` refers to the machine or container that connects to the application. In Bridge mode, try `host.docker.internal` for a host service that accepts connections from Docker. Test from a real client after the nodes apply the change. [Step-by-step guide](https://sakullla.github.io/nginx-reverse-emby/en/getting-started/quickstart) · [Troubleshooting checklist](https://sakullla.github.io/nginx-reverse-emby/en/operations/troubleshooting)

## Manage your services

| Goal | Help |
| --- | --- |
| Configure applications | [Web and access control](https://sakullla.github.io/nginx-reverse-emby/en/guides/services-web) · [Port ranges and TLS routing](https://sakullla.github.io/nginx-reverse-emby/en/guides/services-port) · [Advanced fields](https://sakullla.github.io/nginx-reverse-emby/en/guides/services-advanced) |
| Add machines | [Linux, macOS and Windows agents](https://sakullla.github.io/nginx-reverse-emby/en/guides/agents) · [Relay](https://sakullla.github.io/nginx-reverse-emby/en/guides/relay) · [Internal PKI](https://sakullla.github.io/nginx-reverse-emby/en/operations/internal-pki) |
| Manage certificates and policies | [HTTPS](https://sakullla.github.io/nginx-reverse-emby/en/guides/certificates) · [DNS and DDNS](https://sakullla.github.io/nginx-reverse-emby/en/guides/multi-dns-ddns) · [Plugins](https://sakullla.github.io/nginx-reverse-emby/en/guides/plugins) |
| Operate services | [Logs and Prometheus](https://sakullla.github.io/nginx-reverse-emby/en/guides/observability) · [Alerts](https://sakullla.github.io/nginx-reverse-emby/en/guides/alerts) · [Traffic quotas](https://sakullla.github.io/nginx-reverse-emby/en/guides/traffic-quota) · [Recovery](https://sakullla.github.io/nginx-reverse-emby/en/operations/backup-restore) |
| Automate changes | [API, MCP grants and single-service recovery](https://sakullla.github.io/nginx-reverse-emby/en/reference/api) · [Environment variables](https://sakullla.github.io/nginx-reverse-emby/en/reference/environment-variables) |

Periodic checks and isolation for web and TCP backends default to off. Upgrade the entry agent and review check results before enabling isolation. Compare concurrent edits and preview a single-service restore from history. Read the current version and send `If-Match` when updating a service via the API.

For MCP, issue each client its own grant. Start with read-only access to a test service. Configure Streamable HTTP at the panel's `/mcp` endpoint and send the dedicated Bearer credential. Authorized writes take effect directly. Review the audit log and revoke grants in the panel.

Protect `.env`, `data/`, keys and backups. In a manual installation, use two distinct random values of at least 32 characters for `API_TOKEN` and `MASTER_REGISTER_TOKEN`. Give monitoring its own read-only `NRE_METRICS_TOKEN`. [Security guide](https://sakullla.github.io/nginx-reverse-emby/en/reference/security)

## Contributing

[Development and builds](https://sakullla.github.io/nginx-reverse-emby/en/reference/development) · [Testing](./TESTING.md) · [Forwarding benchmarks](./scripts/http-relay-perf/README.md) · [Docker Hub](https://hub.docker.com/r/sakullla/nginx-reverse-emby)

[Issues](https://github.com/sakullla/nginx-reverse-emby/issues) and [pull requests](https://github.com/sakullla/nginx-reverse-emby/pulls) are welcome. Include your version, installation method, steps to reproduce and redacted logs.

Licensed under [GNU GPL v3.0](./LICENSE).
