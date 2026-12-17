---
description: Configure Direct, SOCKS, and HTTP Egress Profiles under Advanced → Egress Profiles and combine them with Web/Port Services and encrypted Relay tunnels.
---

# Egress Profiles (Advanced)

Services can combine two outbound routing mechanisms in complex networks: **Egress Profiles** and **Relay Tunnels**.

## Egress Profiles

Manage global outbound proxy profiles under **Advanced → Egress Profiles** (`/egress-profiles`, API: `/api/egress-profiles`), then attach them to any **Web Service** or **Port Service** via **Settings → Routing & Relay** (`egress_profile_id`).

### Supported Profile Types

| Type (`type`) | `proxy_url` Example | Description |
| --- | --- | --- |
| `direct` | *(empty)* | Dial upstream directly from the node's network interface |
| `socks` | `socks5://user:pass@127.0.0.1:1080` | Dial through a SOCKS proxy (`socks://`, `socks5://`, `socks5h://`, optional credentials) |
| `http` | `http://user:pass@127.0.0.1:8080` | Dial through an HTTP `CONNECT` proxy (`http://`, optional credentials) |

::: tip Secret Masking & Reference Protection
- Passwords inside `proxy_url` are masked as `xxxxx` on API/UI read; editing only name or description preserves the stored password.
- Updating an Egress Profile automatically computes all dependent nodes (including nodes reached through Relay chains) and rolls out consistent revisions.
- An Egress Profile cannot be deleted or disabled while still referenced by any service.
:::

## Combining Egress Profiles with Relay Tunnels

| Dimension | Egress Profile | Relay Tunnel |
| --- | --- | --- |
| Target | Agent → external SOCKS / HTTP proxy | Agent → Relay listener on another NRE Agent |
| Security | Depends on the external proxy protocol | Enforced Internal PKI mutual TLS (TLS/TCP or QUIC) |
| Typical Topology | Local proxy client or upstream proxy pool | Multi-host relay into private networks or cross-region routing |

```text
Client → Entry Node A ──(Relay mTLS)──→ Service Node B ──(Egress Profile / Direct)──→ Backend
```

See [Relay Tunnels (Advanced)](./relay.md) and [Relay Protocol Internals](../reference/relay-internals.md) for multi-hop setup.
