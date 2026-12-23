---
description: "Troubleshooting guide for Nginx-Reverse-Emby Service Center: unreachable Web/Port services, needs_upgrade nodes, pending/deleting states, ACME certificate errors, Relay/localhost semantics, redirect rewriting, and connectivity checks."
---

# Troubleshooting & Newbie FAQ

Start from the **last step that worked** and walk down the request path: **Saved** means the panel stored your config, **Applied** means nodes loaded it, and external access must always be verified from a real device outside your server.

```mermaid
flowchart LR
    A{"Can you open & sign in to the panel?"} -->|"No"| F1["Check container/service, SSH tunnel & API_TOKEN"]
    A -->|"Yes"| B{"Entry node online & service Active?"}
    B -->|"No"| F2["Check node status, needs_upgrade gate, or ACME cert"]
    B -->|"Yes"| C{"Can an external device reach your domain/IP?"}
    C -->|"No"| F3["Check DNS records, cloud firewall & Bridge ports"]
    C -->|"Yes"| D{"Getting 502 or Connection Refused?"}
    D -->|"Yes"| F4["Verify Service Node target URL & Relay path"]
    D -->|"No"| OK["✅ Click Confirm Client Access on Overview"]
```

| Symptom | Check first |
| --- | --- |
| Cannot sign in or use the setup code | [Panel address and credentials](#login) |
| No online node or pending publication | [Node connectivity and versions](#pending) |
| Timeout, 502 or the wrong website | [Domain, entry and backend](#website) |
| HTTPS pending or issuance failed | [Certificate validation](#certificate) |
| Game client cannot connect | [Ports and protocol](#port) |
| Common beginner questions | [Newbie FAQ](#faq) |

## Panel unavailable or sign-in rejected {#login}

1. **Check the management URL.** The Linux temporary URL can include a `/panel-…` suffix. Keep the SSH tunnel open and use the full local URL in the output. For a loopback-only Windows or Bridge installation, connect on the host or via a protected tunnel.
2. **Check the process.** In the installation directory use `docker compose ps` for Linux Host or `docker compose -f docker-compose.bridge.yaml ps` for Bridge. On Windows use the [status command from the installer](../getting-started/deploy.md#windows). If stopped, check port conflicts, configuration and the data directory.
3. **Match the credential to the screen.** First-run setup needs the latest `One-time Setup Code` in the logs or the Windows `Setup Code`. After setup, use the panel token. The Linux installer stores it as `API_TOKEN` in its `.env` file. Check it privately on the host. Keep the file private. If rate-limited, wait before retrying.
4. **Keep existing data.** For errors about existing state or missing keys, check the original mounts and configuration. Avoid deleting the database or `bootstrap.json` to reset sign-in. [Recovery guide](./backup-restore.md)

## No available nodes {#pending}

On a single machine check `local`. For a remote node check its process, outbound connection to the panel and version. Once it reconnects, follow progress on the same service. Also check the [forwarding path](../guides/relay.md), particularly for home networks with inbound restrictions.

## Read-Only Connectivity Check {#read-only-connectivity-check}

Run the read-only script on the **entry node** (your VPS in single-host deployments):

```bash
curl -fsSL https://raw.githubusercontent.com/sakullla/nginx-reverse-emby/main/scripts/check-proxy.sh -o check-proxy.sh
sh check-proxy.sh --upstream https://origin.example.net --frontend https://app.example.com
```

The script sends `HEAD` requests only, never follows redirects, never downloads media, and never modifies configuration. It tests **direct connectivity from the current host** (it does not simulate Egress Profiles, Relay, plugin backends, or custom headers).

You can also dispatch live diagnostics directly from the service's **Diagnostics** tab (supported for Web Services and TCP Port Services).

## Service Shows "Needs upgrade (`blocked`)"

**Cause**: One or more remote Agents are running an older binary that does not advertise `service_snapshot_v2` (the node also shows `config_blocked: "needs_upgrade"`).

**Resolution**:
- Existing forwarding on that node **continues running on its last applied config**.
- Upgrade the remote Agent via [Service Center Upgrade Guide — Upgrading Remote Agents](./upgrade-service-center.md#upgrading-remote-agents) (`join-agent.sh repair-systemd` or Version Policy hot upgrade on Linux; replace binaries from `/panel-api/public/agent-assets/` on macOS/Windows).
- Once upgraded, pending service revisions sync automatically on the next heartbeat.

## Service Stuck in "Pending" or "Deleting"

1. Check **Overview → Node Apply Progress** to see which node lags behind (`required_revision` vs. `applied_revision`).
2. If the node is **Offline**, restore host connectivity / restart the Agent; it will converge automatically (or click **Retry**).
3. If the node is online with a failed apply, inspect **System Checks** or **Observe → Logs → Runtime Logs** for `error_code` / `error_message` (commonly a host port already in use).

## Website Domain Times Out {#website}

1. **DNS**: Run `nslookup app.example.com` locally and confirm it resolves to your entry node.
2. **Firewall & Port Mapping**: Open TCP `80` / `443` (plus UDP `443` for HTTP/3). In Bridge Compose, verify `ports:`.
3. **Service Enabled & Active**: New services may still be starting. Existing services can still be running a previous configuration.
4. **Correct Entry Node**: Confirm `entry_agent_id` matches the node your DNS points to.

## Service Is Active but Returns 502 / Connection Refused

1. **Service Node & Localhost Semantics**: `127.0.0.1` and private IPs resolve on the **Service Node**. Verify the Service Node can reach the backend (`curl -I <backend-url>`).
2. **Relay Path**: Inspect **Overview → Topology Diagram** and confirm Relay listener ports are open and Internal PKI is healthy.
3. **Backend Scheme & Headers**: Check `http://` vs. `https://`, port, whether the backend expects `X-Forwarded-*` (Web Services default to `pass_proxy_headers: false`; toggle on under **Settings → Upstream & Timeouts**). For HTTPS backends, check the certificate chain and hostname.

## HTTPS Certificate Issuance Failed {#certificate}

If issuance is pending, check the domain and latest validation result. Allow time for DNS changes to propagate. Avoid submitting credentials over public HTTP while waiting.

Web Services **never silently downgrade to HTTP** when certificate issuance fails:

1. **HTTP-01**: Confirm DNS points to the entry node and TCP `80` is publicly reachable.
2. **DNS-01**: When port `80` is unavailable or you need wildcards, configure the `cloudflare-dns` Multi-DNS Credential Center or Cloudflare env vars (see [Certificates & ACME HTTPS](../guides/certificates.md)).
3. Click **Retry** on the service detail or **Certificates** page after fixing DNS/ports.

## Port Service Errors or Connection Refused {#port}

For TCP `25566 → 25565`, test target port `25565` from the node connecting to the game server. Next, try public port `25566` from another network. With Bridge, map `25566:25566/tcp` and run the Compose startup command again. If TCP connects but the game fails, check versions, sign-in restrictions and whether the game also requires UDP.

- **Range limit / conflict**: Maximum 1,000 ports per service; overlapping ranges on the same node, protocol, and listen host are rejected.
- **UDP + TLS SNI or PROXY Protocol**: Both `tls_sni` and `proxy_protocol` are **TCP only**.
- **UDP Proxy Entry**: Requires an existing TCP proxy entry on the same node, listen host, and port.
- **UDP Auto Path**: UDP cannot be auto-probed and defaults to direct with an explicit notice; switch Path Mode to `relay` manually for private cross-node backends.
- **Firewall**: An Active status does not prove your cloud firewall allows inbound traffic — test TCP externally with `nc -vz 203.0.113.10 25566` after replacing the IP and port. Use a real client to verify UDP responses.

## When to Disable 302/307 Redirect Rewriting {#when-to-disable-302-307-redirect-rewriting}

Web Services enable `proxy_redirect` by default to rewrite upstream redirect URLs to your public domain. Turn it off under **Settings → Upstream & Timeouts** for:

- CDN origins that must preserve original redirect targets
- OAuth / SSO callbacks requiring verbatim redirect headers
- Multi-hop redirects where clients must hit intermediate URLs directly

## Why Are Probes or Client Checks Marked "Stale"?

The Service Center never presents outdated checks as current proof. Whenever a node goes offline or the service configuration changes, previous probes and `client_check` entries remain visible with their timestamp and a **Stale** badge so you know to re-verify.

## Startup Migration Failure

The one-time Service Center migration executes in a single transaction with an equivalence self-check and rolls back cleanly on failure, leaving pre-migration backups in `data/backups/`. See [Service Center Upgrade & Migration Guide](./upgrade-service-center.md#rollback-recovery-steps).

## Newbie FAQ {#faq}

### 1. Do I still need to install or configure Nginx?

**No.** The default runtime is pure Go (control plane + `go-agent`). One Docker container or static binary handles HTTP/HTTPS reverse proxying, HTTP/3, ACME certificates, and TCP/UDP forwarding. `deploy.sh`, `legacy/conf.d/`, and repo-root `nginx.conf` remain only for legacy standalone Nginx setups.

### 2. What is the difference between `API_TOKEN` and `MASTER_REGISTER_TOKEN`?

- **`API_TOKEN`**: Signs you into the Web UI and management API — keep it strictly private.
- **`MASTER_REGISTER_TOKEN`**: Registers remote agents and must differ from `API_TOKEN`. For production, prefer one-time PKI enrollment tokens generated in **Nodes → Join Node**.

### 3. Do remote Agents need an open inbound management port?

No. Every remote Agent connects **outbound** to the control plane (heartbeat + Snapshot v2 pull). Only open inbound firewall ports for public services (80/443 or custom ports) or Relay listeners that receive upstream traffic.

### 4. Should I use `127.0.0.1` or `host.docker.internal` for a local app?

- **Linux Host networking** or **Native Windows**: use `http://127.0.0.1:<port>`.
- **Docker Bridge mode** (e.g. Docker Desktop): `127.0.0.1` points inside the container; use `http://host.docker.internal:<port>` to reach the host and confirm the host app accepts container connections.

### 5. How do I recover from a traffic quota block or switch databases?

- **Traffic quota exceeded**: Blocked nodes recover automatically on the next billing cycle, or raise/disable the quota under **Nodes → Traffic Policy** (see [Traffic Accounting & Quotas](../guides/traffic-quota.md)).
- **Switch database**: Configure `NRE_DATABASE_DRIVER` and `NRE_DATABASE_DSN` and migrate via `migrate-storage` (see [Storage & Agent Migration](./migration.md)).
