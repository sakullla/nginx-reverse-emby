---
description: Orchestrate end-to-end service publishing with Unified Services — reachability probes, direct vs. Relay path selection, certificate readiness, cutover confirmation, and safe old-entry retirement.
---

# Unified Services

**Unified Services** provide a service-centric orchestration layer on top of HTTP rules, Relay listeners, certificates, reachability probes, and traffic metrics. Instead of manually coordinating resources across multiple pages when publishing or migrating a service across nodes, you declare the service once and let the control plane track every step.

You can still manage fine-grained rules directly under [HTTP / HTTPS Reverse Proxy](./http-rules.md) and [L4 Forwarding & TLS SNI](./l4-rules.md) whenever you prefer low-level control.

## Core Service Model

When creating or updating a service (`POST /api/services`), you declare:

| Field | Description |
| --- | --- |
| **Service Name (`name`)** | Human-readable service name |
| **Backend URL (`backend_url`)** | Real upstream endpoint with scheme and port |
| **Service Agent (`service_agent_id`)** | The node that can directly reach the backend (e.g., an internal or origin-side Agent) |
| **Entry Agent (`entry_agent_id`)** | The public-facing node accepting client connections |
| **Entry URL (`entry_url`)** | Public HTTP/HTTPS frontend URL |
| **Relay Listen Port / Public Host (optional)** | `relay_listen_port` and `relay_public_host` when the entry node reaches the service node through a Relay listener |

### Automated Orchestration Lifecycle

1. **Reachability Probes (`probes`)**: The control plane dispatches `probe_backend_reachability` tasks to the relevant nodes and records reachability status, HTTP status code, and timestamps.
2. **Direct vs. Relay Path (`path.mode`)**:
   - `direct` when the entry agent can reach the backend directly;
   - `relay` when the entry agent routes through a Relay listener hosted on the service agent.
3. **Certificate & HTTPS Readiness (`certificate` / `https_ready`)**: Tracks ACME issuance, expiry (`not_after`), and errors inline on the service card.
4. **Safe Cutover & Retirement (`switch_phase`)**: When changing the entry domain or entry node, the service progresses through structured phases:
   - **Prepare New Entry** → provisions the pending HTTP rule and any required Relay listener;
   - **Wait for New Entry** → tracks revision apply status and certificate readiness;
   - **Client Confirmation (`POST /api/services/{id}/client-confirmation`)** → lets an operator confirm real client traffic works before tearing down the previous entry;
   - **Retire Old Entry (`POST /api/services/{id}/retire`)** → removes the old entry safely (or use `POST /api/services/{id}/abandon` to cancel an in-progress cutover).

## Operational Actions & Bulk Management

The Services page supports both single-item and multi-select bulk actions:

- **Corrections (`POST /api/services/{id}/corrections`)**: Fix misconfigured URLs or node assignments and re-run orchestration in place.
- **Retry (`POST /api/services/{id}/retry`)**: Resume pending apply/probe steps after a node comes online or DNS propagates.
- **Client Confirmation / Retire / Abandon**: Complete or roll back entry migrations without blind downtime.
- **Safe Deletion (`DELETE /api/services/{id}`)**: Tracks required agent revisions, reports stopped entries and deleted listeners, and explicitly lists shared resources retained (`retained`) because another rule still references them.

## When to Use Services vs. Direct Rules

| Use Case | Recommended Feature |
| --- | --- |
| Publish or migrate a web service across nodes with automatic direct/Relay selection and safe retirement | **Unified Services** |
| Fine-tune per-rule HTTP/3, Basic Auth, CORS, custom response headers, upstream TLS/SNI, or WASM policies | [HTTP / HTTPS Reverse Proxy](./http-rules.md) |
| Forward TCP/UDP ports, port ranges, or TCP TLS SNI streams | [L4 Forwarding & TLS SNI](./l4-rules.md) |
| Expose internal/NAT TCP or UDP ports over a reverse channel | [`reverse-l4` Plugin](./plugins.md#6-reverse-l4-reverse-l4-tunnel) |
