---
description: Forward TCP and UDP ports, bounded port ranges (offset/fixed up to 1,000 ports), TCP TLS SNI passthrough streams, PROXY Protocol with trusted peers, and Relay chains.
---

# L4 Forwarding & TLS SNI

L4 rules forward raw TCP or UDP traffic at the transport layer without parsing HTTP. Use L4 rules for databases, SSH, game servers, multi-port media/WebRTC ranges, proxy entrypoints, and TLS SNI passthrough routing.

## Core Configuration & Port Ranges

Navigate to **Traffic Management → L4 Rules**, select the target Agent, and click **Add L4 Rule**.

| Field | Example | Description |
| --- | --- | --- |
| **Protocol** | `tcp` or `udp` | Transport protocol |
| **Listen Host** | `0.0.0.0` or `::` | Local bind address |
| **Listen Port (`listen_port`)** | `10000` | Single port, or the start of a port range |
| **End Port (`listen_port_end`)** | `10099` (optional) | Set greater than `listen_port` to enable **bounded port-range forwarding** (up to **1,000 ports per rule**). The control plane detects overlapping port intervals on the same node/protocol/host and counts total ports against quotas |
| **Backend Port Mode (`backend_port_mode`)** | `offset` or `fixed` | Used with port ranges: `offset` maps port `listen_port + N` to `backend.port + N` (1:1); `fixed` fans all listen ports in the range into the exact configured `backend.port` |
| **Backends** | `origin.example.net:8096` | One or more `host:port` upstream targets |
| **Load Balancing** | Adaptive / Round-Robin / Random | Multi-backend selection strategy |
| **Enabled** | On | Synced to the Agent on save |

## Listen Modes (`listen_mode`)

L4 rules support three listen modes:

### 1. Standard TCP / UDP Forwarding (`tcp`)

Forwards raw TCP streams or UDP datagram sessions directly to backends (or through Egress Profiles / Relay layers).

### 2. TCP TLS SNI Passthrough (`tls_sni`)

Available when `protocol = tcp`. Multiple `tls_sni` rules can **share a single listen port** (such as `443`) on the same Agent:

- The Agent peeks the TLS `ClientHello` **without terminating TLS**, extracts the Server Name Indication (SNI), and streams raw encrypted bytes straight to the matched backend or Relay chain.
- Configure non-colliding hostnames in **`sni_hosts`** (e.g., `app1.example.com`, `*.internal.example.com`).
- Optionally mark one rule on that shared port with **`sni_default: true`** as the fallback route for unmatched SNI values.
- The control plane validates against conflicting SNI hostnames across rules sharing the same listener.

### 3. Proxy Entry (`proxy`)

Exposes a SOCKS/HTTP proxy listener on the Agent, with optional username/password authentication (`proxy_entry_auth`).

## PROXY Protocol, Policies, Egress & Access Logs

| Option | Description |
| --- | --- |
| **PROXY Protocol (`tuning.proxy_protocol`)** | TCP mode supports `decode` (accept incoming PROXY Protocol header), `send` (emit PROXY Protocol header to upstream), and **`trusted_peers`** (explicit IP/CIDR allowlist of peers permitted to send PROXY Protocol headers, preventing source-IP spoofing) |
| **Egress Profile (`egress_profile_id`)** | Route outbound L4 traffic through a `direct`, `socks`, or `http` [Egress Profile](./egress-profiles.md) |
| **Relay Layers (`relay_layers`)** | Forward TCP/UDP streams through single- or multi-hop encrypted [Relay Tunnels](./relay.md) |
| **Policy Binding (`policy_ref`)** | Attach `ip-policy` or `rate-limit` to enforce source CIDR/GeoIP filtering or new-connection / new-UDP-flow rate limits |
| **Access Log (`access_log_enabled`)** | Inherits node default (`NRE_ACCESS_LOG_ENABLED`) when unset; toggle per rule as needed |

## Verification

```bash
# Verify TCP port reachability
nc -vz <AGENT_IP> 18096
```

If traffic fails to connect, verify host and cloud firewalls (and `ports:` mappings when running `docker-compose.bridge.yaml`), or inspect live [Access & Agent Logs](./observability.md).
