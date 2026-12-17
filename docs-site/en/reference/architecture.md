---
description: "Architecture and design of Nginx-Reverse-Emby: services as the sole source of truth, pure compiler, Snapshot v2 protocol gating, UI navigation, and storage backends."
---

# Architecture & Design

Nginx-Reverse-Emby is a **Service Center**-driven pure Go reverse proxy and port forwarding control plane. It deploys via Docker Compose with an embedded `local` Agent and zero Nginx dependency.

## High-Level Data Flow

```text
                  ┌──────────────── Control Plane ────────────────┐
 Browser ──► /api/services ─► ServiceService ─► services table (sole source of truth)
                            │          │  validate / plan (path, listener, cert, conflicts)
                            │          ▼
                            │   Compiler (pure function)
                            │     service → ServiceEntry(kind=http|l4) [+ managed Relay listener]
                            │          ▼
                            │   Revision / Snapshot v2 ──► Remote Agents (cap: service_snapshot_v2)
                            │                          └──► Embedded local Agent (in-process projection)
                            └── Traffic / Logs / Plugin Policies / Audit: keyed by (agent_id, service_id)
```

- **Single source of truth**: The `services` table (`kind: web | port`) is the sole business configuration store; no duplicate rule tables exist.
- **Outbound-only remote Agents**: Remote Agents always initiate outbound connections to the control plane (heartbeat + revision pull), simplifying NAT and firewall setups.
- **Protocol v2 version gate (`service_snapshot_v2`)**: Remote nodes without this capability are marked `config_blocked: "needs_upgrade"`, continue serving their last applied config, and sync automatically once upgraded.

## Panel Information Architecture

```text
Overview      ─ Node & service stats, attention items, onboarding checklist, service traffic
Services      ─ Unified list (All / Web / Port), full-screen wizard, 6-tab detail view
Nodes         ─ Node list & detail (services on node, runtime logs, DDNS, traffic policy, upgrades)
Certificates  ─ Public HTTPS / ACME & manual PEM certificates (lists referencing services)
Observe
  ├─ Logs     ─ Access logs (filtered by service_id), runtime logs, global audit logs
  └─ Notifications ─ Alert events & deliveries (linked to affected services)
Extend
  ├─ Plugins  ─ Installed plugins (policies attach directly to services)
  └─ Marketplace ─ Official & custom plugin sources and repositories
Advanced (collapsed by default)
  ├─ Relay Listeners ─ Managed (managed_by_service_id) & shared/multi-hop listeners
  ├─ Egress Profiles ─ Direct / SOCKS / HTTP outbound proxy profiles
  └─ Internal PKI    ─ Agent control tunnel & Relay mTLS CA, identities, rotation, backups
Settings      ─ General, Alert channels, Data Management (v2 backups & migration report), Version Policies, About
```

Mobile bottom navigation exposes **Overview · Services · Nodes · More**.

## Request Routing

```text
Browser / API Client → Go Control Plane
  ├─ /api/* and /panel-api/* equivalent management routes (auth + audit + idempotency)
  ├─ /api/metrics (supports read-only NRE_METRICS_TOKEN)
  ├─ /panel-api/public/* (join-agent.sh, join-agent.ps1, prebuilt Agent assets)
  └─ Built Vue 3 static frontend / SPA fallback
```

## Agent Sync Flow (Snapshot v2)

1. A client writes to `/api/services`; `ServiceService` validates and plans path/listener/certificate changes and commits in one revision mutation.
2. The compiler projects services into Snapshot v2 (`schema_version: 2`, `services: []ServiceEntry`) together with Relay listeners, Egress Profiles, and certificate materials, producing an immutable snapshot and digest.
3. Remote Agents advertising `service_snapshot_v2` detect the new `desired_revision` on heartbeat, pull the snapshot, project it into runtime HTTP/L4 handlers, activate the new generation, and drain old sessions cleanly.
4. The embedded `local` Agent runs the same Snapshot v2 projection in-process (including `EgressProfileID` and `RelayObfs`).

## Storage Backends

SQLite (`./data/panel.db`) works out of the box. PostgreSQL and MySQL are supported via `NRE_DATABASE_DRIVER` and `NRE_DATABASE_DSN` (see [Storage & Agent Migration](../operations/migration.md)):

| Database | `NRE_DATABASE_DRIVER` | DSN Example |
| --- | --- | --- |
| SQLite (default) | `sqlite` | Auto-detected |
| PostgreSQL | `postgres` | `postgres://user:pass@host:5432/db?sslmode=disable` |
| MySQL | `mysql` | `user:pass@tcp(host:3306)/db?parseTime=true&charset=utf8mb4` |

## Host Networking vs. Bridge Mode

The embedded `local` Agent binds listeners dynamically as services are added (80/443 for Web, custom ports for Port Services and Relay listeners):

- **Host networking (`docker-compose.yaml`)**: Shares the host stack so any new port binds immediately without editing Compose.
- **Bridge port mapping (`docker-compose.bridge.yaml`)**: Ideal for Docker Desktop or locked-down hosts; map required public ports explicitly under `ports:`.
