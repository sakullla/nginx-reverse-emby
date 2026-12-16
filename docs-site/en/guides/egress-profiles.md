---
description: Combine Egress Profiles (direct, SOCKS, HTTP) with multi-hop encrypted Relay Mesh tunnels to control outbound routing for HTTP and L4 rules.
---

# Egress Profiles & Relay Mesh

In multi-node topologies, you have two complementary tools to control how traffic reaches an upstream backend: **Egress Profiles** and **Relay Tunnels (Relay Mesh)**.

## Egress Profiles

Egress Profiles are control-plane-managed outbound proxy definitions (`/api/egress-profiles`) that can be attached to any **HTTP rule** or **L4 rule** via `egress_profile_id`.

### Supported Profile Types

| Type (`type`) | `proxy_url` Example | Behavior |
| --- | --- | --- |
| `direct` | *(empty)* | Connects directly from the Agent's host network interface |
| `socks` | `socks5://user:pass@127.0.0.1:1080` | Dials upstreams through a SOCKS proxy (`socks://`, `socks5://`, or `socks5h://`, with optional credentials) |
| `http` | `http://user:pass@127.0.0.1:8080` | Dials upstreams through an HTTP proxy (`http://` scheme only, using `CONNECT` tunneling with optional credentials) |

::: tip Credential Redaction & Dependency Sync
- Passwords embedded in `proxy_url` are redacted as `xxxxx` in API responses and UI reads; editing non-URL fields preserves the existing password automatically.
- Updating an Egress Profile automatically computes all dependent Agents (including indirect Relay chain participants) and rolls out the change via coordinated revisions.
- Profiles currently referenced by active rules cannot be silently deleted or disabled without updating referencing rules first.
:::

## Combining Egress Profiles with Relay Mesh

| Aspect | Egress Profile | Relay Tunnel |
| --- | --- | --- |
| **Target** | External SOCKS or HTTP proxy | Another NRE Agent running a Relay Listener |
| **Security** | External proxy protocol | Control-plane Internal PKI mutual TLS (mTLS) over TLS/TCP or QUIC |
| **Use Cases** | Route through a local proxy client or upstream proxy pool | Multi-hop routing (`A → B → C → Origin`), optimized transit VPS, or bridging isolated networks |

### Example Topology

```text
Client → Entry Agent A ──(Relay mTLS Tunnel)──→ Exit Agent B ──(Egress Profile / Direct)──→ Upstream
```

- **Parallel candidates within a layer**: Adding multiple Relay listeners to the same layer provides failover / selection across parallel relays.
- **Sequential multi-hop layers (`relay_layers`)**: Adding multiple layers chains hops in order (`Entry → Layer 1 → Layer 2 → Upstream`).
- **Multi-connection acceleration**: Enabling multi-connection acceleration on a Relay listener allows up to 4 concurrent connections per TCP stream across high-BDP hops (both endpoints require v1.5.34+).

See [Relay Tunnels](./relay.md) for step-by-step Relay listener configuration.
