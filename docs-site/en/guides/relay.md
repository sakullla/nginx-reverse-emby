---
description: Build encrypted TLS/TCP and QUIC Relay tunnels between Agents with Internal PKI mutual TLS and multi-hop forwarding.
---

# Relay Tunnels

Relay tunnels establish encrypted mutual-TLS (mTLS) channels between Agent nodes so traffic can traverse one or more intermediate relays before reaching the upstream backend.

## Prerequisites

- Control plane deployed and healthy
- At least two Agent nodes (an entry node and a relay/exit node)
- Relay listen port open in firewalls on the relay node

## Step 1: Create a Relay Listener

Open **Infrastructure → Relay Listeners**, select the relay Agent, and click **New Listener**:

| Field | Example | Notes |
| --- | --- | --- |
| **Name** | `relay-transit-01` | Friendly identifier |
| **Certificate Source** | Internal PKI tunnel identity | Production Relay mTLS uses Internal PKI identities (managed under **Certificate Center → Internal PKI**) |
| **Bind Address** | `0.0.0.0` | Listen address on the relay node |
| **Listen Port** | `7443` | Actual listening port |
| **Public Endpoint** | `relay.example.com:7443` | Address upstream Agents dial to reach this listener |
| **Transport** | `TLS/TCP` or `QUIC` | Start with `TLS/TCP`; try `QUIC` on lossy links |
| **Multi-Connection Acceleration** | Off / On | Optional: allows up to 4 parallel connections per TCP stream across this hop (requires v1.5.34+ on both ends) |

Save the listener and confirm it shows as enabled.

## Step 2: Attach Relay Layers to HTTP or L4 Rules

When creating or editing an [HTTP rule](./http-rules.md) or [L4 rule](./l4-rules.md), open the **Relay Configuration** section and click **Add Relay Layer**:

```text
Client → Entry Agent → Relay Tunnel (Layer 1) → [Optional Layer 2] → Backend
```

- Multiple listeners in **one layer** act as parallel candidates.
- Multiple **layers** execute sequentially hop by hop.
- Start with a single layer and single listener to verify end-to-end connectivity before adding multi-hop chains.

## Internal PKI Security Model

Production Relay tunnels enforce **strict mutual TLS (mTLS)** backed by **Certificate Center → Internal PKI**:

- Both peers present certificates issued under the active PKI domain with verified identity, EKU, validity window, and revocation status.
- If Internal PKI is degraded or a certificate is expired/revoked, the Relay data plane **fails closed** while keeping Agent heartbeat/revision control channels operational.
- Multi-select bulk operations are available on the Relay Listeners page for faster fleet maintenance.
