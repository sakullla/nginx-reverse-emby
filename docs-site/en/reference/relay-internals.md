---
description: "Relay tunnel internals: TLS/TCP and QUIC transports, Internal PKI mTLS verification, managed_by_service_id, relay_layers, and timeout tuning."
---

# Relay Protocol Internals

Relay tunnels carry encrypted traffic between Agent nodes for Web Services and Port Services: the service defines the entry and backend, while Relay listeners define intermediate hops. Dedicated listeners provisioned by the Service Center carry `managed_by_service_id`.

## Transport Modes

| Mode | Description |
| --- | --- |
| `tls_tcp` | TLS over TCP. Default mode with broad network compatibility. |
| `quic` | QUIC over UDP. Lower handshake latency; requires UDP/QUIC allowed by firewalls. |

## Listener Fields

| Field | Description |
| --- | --- |
| Name | Display name in **Advanced → Relay Listeners** |
| Certificate Source | Automatically issued tunnel identity once Internal PKI is active |
| Bind Hosts | Local listen addresses on the relay node (one per line) |
| Listen Port | Local listening port on the relay node |
| Public Endpoint | Address upstream nodes dial (`host` or `host:port`) |
| Transport | `tls_tcp` or `quic` |
| Trust Policy | Enforced Internal PKI mutual TLS (`pki_mtls`) after activation |
| `managed_by_service_id` | Optional owning Service ID for auto-managed listeners |

## TLS & Trust Policy

Once Internal PKI is active (`tunnel_mtls_only`), both TLS/TCP and QUIC enforce mutual TLS across current PKI domain/epoch, CA generation, Agent/listener identity, EKU/purpose, expiry, and revocation. Legacy pin/CA compatibility modes exist only prior to PKI activation and are never a fallback during degradation.

## Relay Layers

Web and Port Services store resolved hops in `routing.relay_layers` — a 2D array where each hop holds one or more parallel HA candidate listener IDs and hops execute sequentially (maximum 32 expanded paths):

```text
Client → Layer 1 → Layer 2 → Backend
```

Auto (`auto`) and single-hop (`relay`) path modes resolve `relay_layers` automatically; custom multi-hop paths use `path_mode: "custom"`.

## Timeout Environment Variables

| Variable | Default | Description |
| --- | --- | --- |
| `NRE_RELAY_DIAL_TIMEOUT` | `5s` | Upstream relay dial timeout |
| `NRE_RELAY_HANDSHAKE_TIMEOUT` | `5s` | Relay handshake timeout |
| `NRE_RELAY_FRAME_TIMEOUT` | `5s` | Single frame read/write timeout |
| `NRE_RELAY_IDLE_TIMEOUT` | `2m` | Idle relay connection keep-alive |

For usage steps, see [Relay Tunnels (Advanced)](../guides/relay.md).
