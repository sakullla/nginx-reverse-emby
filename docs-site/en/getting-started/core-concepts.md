---
description: "Understand the building blocks of Nginx-Reverse-Emby: Control Plane, Agents, Unified Services (Web & Port), Entry vs. Service Nodes, Auto Paths & Relay, Certificates & Internal PKI, Protocol v2 gating, and Plugins."
---

# Core Concepts

Suppose your phone opens `https://media.example.com`. An entry node receives the request and either connects to the media library directly or forwards traffic through another machine. The addresses and rules you save together in the panel form a **service**.

## Control Plane and Agent Nodes

| Component | Where it runs | What it does |
| --- | --- | --- |
| Control plane | Docker container, Windows service or scheduled task | Lets you save configuration, manage certificates and read status reports and logs in a browser |
| Agent node | Built-in `local` node or a remote process | Accepts connections, reaches the app, performs probes and reports results |

Choose `local` for a single machine. Remote agents run on Linux, macOS or Windows and initiate outbound connections to fetch configuration. An online node has a working management connection. Websites, games and Relay still require their own network path and listener ports.

## Services: The Single Source of Truth

Choose a service type based on how the client connects.

| Service Kind (`kind`) | Purpose | Key Capabilities |
| --- | --- | --- |
| **Web Service (`web`)** | Browser & HTTP/HTTPS apps (Emby / Jellyfin, NAS, blogs, APIs) | Domain routing, automatic ACME HTTPS, HTTP→HTTPS redirect, HTTP/3, Basic Auth, response/security header presets, CORS, upstream TLS/SNI/timeouts, Rillight acceleration, WASM policies |
| **Port Service (`port`)** | TCP / UDP non-Web traffic (SSH, game servers, databases, TLS passthrough, proxy entry) | Single port or bounded port range (up to 1,000 ports, `offset`/`fixed`), shared-443 TCP TLS SNI passthrough, SOCKS/HTTP proxy entry with auth, PROXY Protocol, WASM policies |

Lists, detail views, global search, traffic accounting, access logs, audit events, certificate usage, Relay references, and plugin policy attachments all share the same numeric **Service ID**.

## Entry Node vs. Service Node

Every service separates two node roles:

- **Entry Node (`entry_agent_id`)**: The public-facing node clients connect to (binds the domain or public port).
- **Service Node (`service_agent_id`)**: The node that actually dials your backend. Leave blank on a single host (same as Entry Node).

```text
Single-host direct: Client → Entry Node (local) ──→ Backend
Cross-node Relay:   Client → Entry Node A ──(Relay mTLS)──→ Service Node B ──→ Private Backend
```

**Localhost and private IP semantics**: Addresses like `127.0.0.1`, `localhost`, or `192.168.x.x` are always interpreted in the **Service Node's** network — never accidentally dialed on the Entry Node itself.

## Automatic Paths and Managed Relay Listeners

Services support four path modes (`routing.path_mode`):

1. **Auto (`auto`, recommended default)**:
   - Loopback/private backends: direct when Entry Node == Service Node, automatic single-hop Relay otherwise.
   - Public backends: HTTP probe for Web services and TCP connect probe for TCP Port services; direct when the entry node reaches the backend (no listener created), automatic single-hop Relay when only the service node reaches it.
   - UDP Port services cannot be reliably probed, so they default to direct with an explicit "undetermined" notice; you can switch to Relay manually.
2. **Direct (`direct`)**: Entry node connects directly to the backend without Relay.
3. **Auto Single-Hop Relay (`relay`)**: Routes through the Service Node; the control plane reuses a dedicated listener, reuses a matching shared listener, or creates a dedicated listener automatically — and never mutates shared listeners.
4. **Custom Multi-Hop Relay (`custom`)**: Advanced mode allowing hand-authored `relay_layers` (up to 32 expanded paths).

Standalone Relay listener management lives under **Advanced → Relay Listeners** (collapsed by default). Service-created listeners carry `managed_by_service_id` and are cleaned up automatically when the owning service is deleted and no other service references them.

## Configuration State vs. Real-World Availability

Saving a service does not immediately prove clients can reach it. The Service Center separates four layers of truth:

1. **Saved (Revision Created)**: Write APIs return `202 Accepted` once persisted into an immutable revision.
2. **Applied on Nodes (`applied`)**: Every involved node has applied its required revision. Remote nodes running older binaries without the `service_snapshot_v2` capability are gated as **Needs Upgrade (`blocked`)** and keep running their last applied configuration until upgraded.
3. **Certificates & System Probes**: Live HTTPS certificate status plus node-side reachability checks with location and timestamp; probes are marked **Stale** when a node goes offline or configuration changes.
4. **Client Access Confirmation (`client_check`)**: A separate user-recorded check confirming access from a real external client — never conflated with node-side probes.

## Certificates, Internal PKI, and Panel Navigation

- **Public Certificates (Sidebar: Certificates)**: Automated ACME (HTTP-01 / DNS-01) or manual PEM upload for Web Services, showing which services use each certificate.
- **Internal PKI (Sidebar: Advanced → Internal PKI)**: Dedicated to Agent control tunnels and Relay mTLS data plane, strictly isolated from public website certificates.
- **Task-oriented navigation**: **Overview · Services · Nodes · Certificates · Observe (Logs / Notifications) · Extend (Plugins / Marketplace) · Advanced (Relay Listeners / Egress Profiles / Internal PKI) · Settings**. Mobile bottom bar: **Overview · Services · Nodes · More**.

## Next Steps

- [Quick Start](./quickstart.md) — Publish your first Web and Port services in 5 minutes
- [Service Center Overview](../guides/services.md) — List management, detail tabs, entry cutover, and safe deletion
- [Architecture & Design](../reference/architecture.md) — Full data flow from `/api/services` to Snapshot v2
