---
description: "Publish and manage TCP/UDP Port Services in the Service Center: single ports, bounded port ranges (offset/fixed, up to 1,000), shared-443 TCP TLS SNI passthrough, SOCKS/HTTP proxy entry, PROXY Protocol, and automatic Relay."
---

# Port Services (TCP / UDP)

If you know the target host, port and protocol, single-port forwarding is often enough. The API uses `kind: "port"`. [Try the game port walkthrough](../getting-started/quickstart.md#port). To give a website its own domain and HTTPS certificate, choose a [web service](./services-web.md).

## Web Services vs. Port Services

| Aspect | Web Service (`web`) | Port Service (`port`) |
| --- | --- | --- |
| Routing | Domain, path, HTTP protocol | TCP / UDP listening port (or TCP TLS SNI hostname) |
| Automatic HTTPS | Supported (HTTP-01 / DNS-01) | Does not terminate TLS (passes through or backend terminates TLS) |
| Typical Use Cases | Emby / Jellyfin, NAS, websites, APIs | SSH, game servers, databases, shared-443 TLS SNI, SOCKS/HTTP proxy entry |

## Publishing a Port Service via the Wizard

Create a service under **Services** or go to `/services/new` and select port forwarding.

### 1. Choose a public port and a target

For a game on the same machine using host networking, players connect to the entry server's public IP and TCP `25566`. Set target host `127.0.0.1` and target port `25565`. The public port must be free and the game must already be listening on the target port. For another machine or container, [check the address](../getting-started/quickstart.md#address).

Restrict sources and set up authentication before exposing SSH or database administration ports. Expand other modes when you need a range, TLS SNI or a proxy entry.

![Publish Port Service Wizard](/screenshots/panel-service-wizard-port.png)

### 2. Four Access Modes

#### Mode A: Single Port (Default)

Forward one TCP or UDP port to one or more `host:port` backends with **Adaptive**, **Round Robin**, or **Random** load balancing.

#### Mode B: Contiguous Port Range

Enable **Forward a Port Range** and provide start and end ports (`listen_port` to `listen_port_end`):

- **Range limit**: Up to **1,000 ports** per service (`1–65535`).
- **Overlap & quota checks**: Automatically rejects overlapping ranges on the same node, protocol, and listen host, and enforces port-count quotas.
- **Backend port mapping**:
  - **Offset (`offset`, recommended)**: Maps 1:1 by offset (e.g., public `10000–10009` → backend `20000–20009`).
  - **Fixed (`fixed`)**: Sends all ports in the range to a single fixed backend port.

#### Mode C: TLS SNI Passthrough (`tls_sni`, TCP Only)

Route encrypted TLS streams by peeking at the initial `ClientHello` SNI hostname without terminating TLS on the entry node:

- **Shared listening port**: Multiple `tls_sni` services can share the same host and port (such as `0.0.0.0:443`).
- **Host matching**: Supports exact domains (`stream.example.com`) and leading wildcards (`*.media.example.com`); IP literals are rejected, and conflicting SNI hosts on the same host:port are rejected.
- **Fallback route (`sni_default`)**: At most one service per host:port may act as the fallback route for unmatched SNI hostnames.
- **TCP only**: Selecting `UDP` with TLS SNI returns a validation error.

#### Mode D: Proxy Entry (`proxy`)

Expose a SOCKS/HTTP proxy entry directly on the entry node without a fixed backend (the agent dials client-requested targets dynamically):

- **Authentication (`proxy_entry_auth`)**: Optional username/password auth; leaving password empty during edits preserves the stored credential.
- **UDP requires TCP**: A UDP proxy entry requires an existing TCP proxy entry on the same node, listen host, and port.

## Automatic Path Selection & Relay

Port Services support the same four path modes (`auto`, `direct`, `relay`, `custom`):

- **TCP Port Services**: In `auto` mode, the control plane runs a TCP connect reachability probe (`probe_backend_reachability` with `mode=tcp`) to decide between direct and automatic single-hop Relay.
- **UDP Port Services**: Because UDP cannot be reliably end-to-end probed, `auto` defaults to direct and displays an explicit "UDP reachability undetermined" notice; switch to **Auto Single-Hop Relay** or **Custom Multi-Hop Relay** if direct delivery does not reach your backend.
- **Localhost & private IPs**: Always resolved on the **Service Node's** network.

![Port Services List](/screenshots/panel-services-port.png)

## PROXY Protocol, Policies & Egress (Advanced Settings)

Available in the wizard's optional Advanced drawer and the service's **Settings** tab:

- **PROXY Protocol (TCP only)**:
  - `decode`: Parse inbound PROXY Protocol headers from an upstream load balancer to recover real client IPs.
  - `send`: Emit PROXY Protocol headers to the backend (backend must explicitly expect PROXY Protocol).
  - `trusted_peers`: Explicit IP/CIDR allowlist of upstream proxies permitted to send PROXY Protocol headers.
- **IP access and rate limits**　Open [IP access control in WAF](./plugins.md#ip-policy) for the current node and choose the listening port. Rules apply to new TCP connections and new UDP flows. Existing connections continue. Bind `rate-limit` separately if required. Port services skip Web inspection.
- **Egress Profile (`egress_profile_id`)**: Route outbound backend traffic via a `direct`, `socks`, or `http` Egress Profile.
- **Access Log Toggle (`access_log_enabled`)**: Per-service override over node `NRE_ACCESS_LOG_ENABLED`.

## External Verification & Diagnostics

::: warning Open Firewall Ports
An **Active** status proves the agent bound the local socket, not that your cloud firewall allows public traffic. Ensure the TCP/UDP port is open in your cloud security group and host firewall (and mapped in `ports:` when running Bridge Compose).
:::

Use another network and substitute the actual entry IP and port in one of these TCP tests.

```sh
nc -vz 203.0.113.10 25566
```

```powershell
Test-NetConnection 203.0.113.10 -Port 25566
```

After a successful TCP connection, join with the game client. For UDP, verify a real request and response in the application. [Check the connection in order](../operations/troubleshooting.md#port).

For TCP Port Services, you can also run live diagnostics from the **Diagnostics** tab and record external client verification via **Confirm Client Access** on the **Overview** tab.

Need outbound-only reverse tunneling from a NAT host without inbound Relay ports? Check out the official [`reverse-l4` plugin](./plugins.md#reverse-l4).
