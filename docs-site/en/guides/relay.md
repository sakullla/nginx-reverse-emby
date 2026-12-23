---
description: "Advanced guide to Relay tunnels: how the Service Center auto-manages dedicated Relay listeners, plus manual shared listeners, multi-hop chains, and Internal PKI mTLS under Advanced → Relay Listeners."
---

# Relay Tunnels (Advanced)

Relay tunnels establish encrypted Internal PKI mutual-TLS (mTLS) links between Agent nodes.

::: tip Most Users Never Need to Configure Relay Listeners Manually
When publishing a cross-node Web or Port Service via **Services → Publish Service**, leaving **Path Mode = Auto (`auto`)** (or selecting **Auto Single-Hop Relay (`relay`)**) automatically reuses a matching shared listener or creates a dedicated listener (`managed_by_service_id`) on the Service Node — and cleans it up automatically when the service is deleted and unreferenced.

Use **Advanced → Relay Listeners** only when you need **multi-hop chains (A → B → C → Backend)**, **per-hop high availability**, **custom QUIC / multi-connection acceleration**, or **centrally managed shared listeners**.
:::

## Where to Manage Listeners

Expand **Advanced** (collapsed by default) in the left sidebar and open **Relay Listeners** (`/relay-listeners`):

- **Managed-by-Service Badge**: Dedicated listeners created by the Service Center are labeled with their owning service (`managed_by_service_id`).
- **Reference Protection**: Every listener displays the list of services referencing it. Disabling or deleting a listener still referenced by any service is rejected with the referencing service names listed.
- **Shared Listeners Are Never Mutated**: When the Service Center reuses a shared listener, it only attaches a reference and never modifies the listener's port or transport settings.

![Relay Listeners](/screenshots/panel-relay-listener.png)

## Creating a Shared or Multi-Hop Relay Listener

Prerequisites: at least two online Agent nodes, with the relay listening port open in the relay node's firewall.

Open **Advanced → Relay Listeners** and click **New Listener**:

| Field | Example | Notes |
| --- | --- | --- |
| Name | `relay-fast-vps` | Friendly name for multi-hop selection |
| Certificate Source | Internal PKI identity | Issued automatically once Internal PKI is active |
| Bind Hosts | `0.0.0.0` | Local bind address(es) on the relay node |
| Listen Port | `7443` | Local listening port on the relay node |
| Public Endpoint | `relay.example.com:7443` | Address upstream nodes dial to reach this relay |
| Multi-Connection Acceleration | Off | Allows up to 4 concurrent TCP connections per stream (both ends v1.5.34+) |
| Transport | `TLS/TCP` | Default `TLS/TCP`; optional `QUIC` over UDP |

![Create Relay Listener](/screenshots/panel-relay-form.png)

For production deployments, activate [Internal PKI](../operations/internal-pki.md) so both TLS/TCP and QUIC enforce full mutual TLS across PKI domain, identity, EKU, expiry, and revocation checks.

## Using Custom Multi-Hop Relay in a Service

Open a service's **Settings → Routing & Relay**:

1. Set **Path Mode** to **Custom Multi-Hop Relay (`custom`)**.
2. Configure `relay_layers`:
   - **Multiple listeners in one hop**: Parallel HA candidates with failover.
   - **Multiple hops**: Sequential chain (`Entry → Hop 1 → Hop 2 → Backend`).
   - Total expanded paths across all layers must not exceed **32**.
3. Optionally enable **Relay Traffic Obfs (`relay_obfs`)** for Web or TCP Port services.

```mermaid
flowchart LR
    C["📱 Client"] --> E["☁️ Entry Node"]
    E -->|"Hop 1 mTLS / QUIC Relay"| T["🔁 Transit Node (Optional Multi-Hop / Per-Hop HA)"]
    T -->|"Hop 2 mTLS Relay"| S["🏠 Service Node"]
    S -->|"LAN Direct"| B["🎬 Backend Service"]
```

## Choosing the Right Path Mode

| Scenario | Recommended Setup |
| --- | --- |
| Single host or entry reaches backend directly | Keep `auto` (direct, zero listeners created) |
| Private backend reachable only from Service Node (2 nodes) | Pick the Service Node and keep `auto` or `relay` (auto-managed listener) |
| Multi-hop chain, per-hop HA, or custom QUIC / acceleration | Create listeners in **Advanced → Relay Listeners** and use `custom` `relay_layers` |

See [Relay Protocol Internals](../reference/relay-internals.md) and [Egress Profiles (Advanced)](./egress-profiles.md) for deeper details.
