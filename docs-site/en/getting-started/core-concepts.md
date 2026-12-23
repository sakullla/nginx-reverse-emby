---
description: "Plain-language visual guide to Nginx-Reverse-Emby core concepts: Pure-Go Control Plane & Agents, Unified Services, Entry vs. Service Nodes, Auto Relay, Certificate Isolation, and the 4-Layer Truth Model."
---

# Core Concepts (Visual Guide)

New to reverse proxies or multi-node relays? Skip the jargon — this page explains every NRE building block in plain English using a real-world media streaming example.

## 1. Control Plane vs. Agent Nodes: Brain and Hands

NRE is written in pure Go and **requires no Nginx installation** in its default runtime. It consists of just two roles:

```mermaid
flowchart TB
    User["👤 You (Web Browser Admin)"]
    subgraph Control["🧠 Control Plane (Port 8080)"]
        API["Web UI / Config DB / ACME Scheduler"]
        Local["⚡ Embedded local Agent (Single-Host Ready)"]
        API -.->|In-Process Sync| Local
    end
    Remote1["🛰️ Remote Agent A (Cloud VPS · nre-agent)"]
    Remote2["🏠 Remote Agent B (Home NAS · nre-agent)"]

    User --> API
    Remote1 -.->|Outbound Heartbeat & Snapshot v2 Pull| API
    Remote2 -.->|Outbound Heartbeat & Snapshot v2 Pull| API
```

| Role | Where it runs | What it does |
| --- | --- | --- |
| **Control Plane** | Docker container or native Windows service | The "brain": serves the Web UI, stores services, schedules ACME HTTPS certificates, aggregates logs and alerts. |
| **Agent Node (`go-agent`)** | Embedded `local` or remote Linux / macOS / Windows hosts | The "hands": listens on 80/443 or custom ports, forwards traffic, runs health probes, and reports status. |

::: tip Single-Host Zero Friction
The default container ships with an embedded **`local` node**. If your apps run on the same host, just select `local` — no separate agent setup needed.
:::

::: info Current Pure-Go Runtime vs. Legacy Standalone Nginx
`deploy.sh`, `legacy/conf.d/`, and repo-root `nginx.conf` are kept strictly for legacy standalone Nginx workflows and are **not** the default Go control-plane runtime. New deployments should always use the pure-Go control plane + `go-agent`.
:::

---

## 2. Services: One Unified Configuration Model

Under **Services (`/services`)**, everything you expose falls into one of two clean types:

| Service Kind (`kind`) | Best For | Key Capabilities |
| --- | --- | --- |
| **Web Service (`web`)** | Browsers & HTTP/HTTPS apps (Emby / Jellyfin, NAS, blogs, APIs) | Domain routing, auto ACME HTTPS, HTTP→HTTPS redirect, HTTP/3 (QUIC), Rillight media boost, stream resume, Basic Auth, CORS, security headers, WASM policies |
| **Port Service (`port`)** | Non-web TCP / UDP traffic (game servers, SSH, databases, TLS passthrough, proxy entry) | Single port or port ranges (up to 1,000 ports, `offset`/`fixed`), shared-443 TCP TLS SNI passthrough, SOCKS/HTTP proxy entry, PROXY Protocol, WASM policies |

Lists, detail views, global search, traffic stats, access logs, audit events, certificate usage, Relay references, and WASM policies all tie cleanly to the same numeric **Service ID**.

---

## 3. Entry Node vs. Service Node & Automatic Relay

When your app lives on a different machine than your public entry (for instance, a home NAS behind a cloud VPS), NRE splits the route into two intuitive roles:

- **Entry Node (`entry_agent_id`)**: Public-facing node clients connect to (binds your domain or public port).
- **Service Node (`service_agent_id`)**: The node that dials your actual backend. Leave blank on a single host (defaults to the Entry Node).

```mermaid
flowchart LR
    subgraph Single["Single-Host Direct (Entry = Service = local)"]
        C1["📱 Client"] --> E1["⚡ local Agent"] --> B1["🎬 127.0.0.1:8096"]
    end
    subgraph Multi["Cross-Node Relay (Cloud Entry + Home Service Node)"]
        C2["📱 Client"] --> E2["☁️ Entry Node A (Public VPS)"]
        E2 -->|"🔒 Encrypted mTLS Relay"| S2["🏠 Service Node B (Home NAS)"]
        S2 --> B2["🎬 192.168.1.20:8096"]
    end
```

**Important semantics**: Addresses like `127.0.0.1`, `localhost`, or `192.168.1.20` are always dialed from the **Service Node's** network — never mistakenly dialed on the Entry Node itself.

### Four Path Modes (`routing.path_mode`)

1. **Auto (`auto`, recommended default)**:
   - Loopback/private backends: direct when Entry == Service; automatic single-hop Relay otherwise.
   - Public backends: HTTP probe (Web) or TCP connect probe (TCP Port); direct if entry reaches backend, automatic single-hop Relay if only Service Node reaches it.
   - UDP Port services cannot be auto-probed, so they default to direct with an explicit notice; switch manually to `relay` for private cross-node backends.
2. **Direct (`direct`)**: Entry node connects directly to the backend without Relay.
3. **Auto Single-Hop Relay (`relay`)**: Routes via the Service Node; reuses a dedicated listener, reuses a matching shared listener, or creates a dedicated listener automatically — **never mutating shared listeners**.
4. **Custom Multi-Hop Relay (`custom`)**: Advanced mode allowing hand-crafted `relay_layers` (up to 32 expanded paths).

Service-created listeners carry `managed_by_service_id` and clean up automatically when the service is deleted and unreferenced.

---

## 4. Four Layers of Truth: Saved ≠ Publicly Reachable

NRE separates four distinct verification milestones so you always know *where* a setup stands:

```mermaid
flowchart LR
    S1["1️⃣ Saved<br/>Immutable Revision Created"] --> S2["2️⃣ Applied on Nodes<br/>Listeners Started"]
    S2 --> S3["3️⃣ Cert & Node Probes<br/>HTTPS Valid + Backend Reachable"]
    S3 --> S4["4️⃣ Client Confirmed<br/>Verified Over External Network"]
```

1. **Saved (Revision Created)**: Config persisted into an immutable revision (`202 Accepted`).
2. **Applied on Nodes (`applied`)**: Every involved node applied the revision. Older agents lacking `service_snapshot_v2` are gated as **Needs Upgrade (`blocked`)** and keep running their last working config without outage.
3. **Certificates & System Probes**: Live HTTPS certificate state plus timestamped node-side probes (marked **Stale** if a node goes offline or config changes).
4. **Client Access Confirmation (`client_check`)**: Your manual confirmation after testing from a real external device — never conflated with node-internal probes.

---

## 5. Public Certificates vs. Internal PKI

- **Public Certificates (Sidebar: Certificates)**: ACME HTTPS and manual PEM certificates presented to browsers and media clients, showing every referencing service.
- **Internal PKI (Sidebar: Advanced → Internal PKI)**: Isolated security domain exclusively for Agent control tunnels and Relay mTLS data links.

## Next Steps

- [5-Minute Quick Start](./quickstart.md) — Publish your first Web or Port service right now
- [First Emby / Jellyfin Proxy](../guides/emby-jellyfin.md) — Media streaming preset and verification checklist
- [Architecture & Design](../reference/architecture.md) — Deep dive into the compiler and Snapshot v2 sync flow
