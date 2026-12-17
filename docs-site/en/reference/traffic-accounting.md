---
description: How Nginx-Reverse-Emby collects interface traffic counters, enforces monthly quotas, tracks service-scoped traffic trends, and handles calibrations and retention.
---

# Traffic Accounting Internals

The control plane collects host interface counters from each Agent for monthly node quotas and also aggregates `service`-scoped traffic trends (service migration rewrites legacy `http_rule`/`l4_rule` scopes to `service` with the same ID, and deleting a service cascades its traffic cleanup).

## Collection Flow

1. Agents read kernel interface counters via netlink, falling back to `/proc/net/dev`.
2. Agents read `/proc/sys/kernel/random/boot_id` to detect host reboots.
3. On interface recreate or counter wrap/reset, the Agent records a reset and baselines from the current value to avoid negative deltas.
4. The control plane persists raw cursors, hourly buckets, daily/monthly rollups, node policies, calibration baselines, and events.

## Interface Filtering

All interfaces are collected by default. Restrict collection with:

```ini
NRE_TRAFFIC_INTERFACES=eth0,eth1
```

In Docker bridge mode, an Agent only observes container-interface traffic. Use host networking or run the Agent directly on the host to account host-wide traffic.

## Billing Cycles & Quotas

Each node configures a traffic policy under **Nodes → Select Node → Traffic Policy**:

| Field | Description |
| --- | --- |
| Direction | Inbound (`rx`), outbound (`tx`), bidirectional, max, or hybrid formula |
| Cycle Start Day | Monthly reset day (`1–31`, default `1`) |
| Monthly Quota | Byte cap per cycle (blank = unlimited) |
| Block When Exceeded | Automatically blocks proxy traffic (`traffic_blocked`) until the next cycle or manual adjustment |

## Retention

| Granularity | Default Retention |
| --- | --- |
| Hourly buckets | 30 days |
| Daily rollups | 3 months |
| Monthly rollups | 24 months |

Expired data is pruned on `NRE_TRAFFIC_CLEANUP_INTERVAL` (default `24h`).

## Manual Calibration

After replacing a NIC, reinstalling the OS, or migrating hosts, apply a **Baseline Offset** or **Clear Current Cycle** from the node detail page (`traffic_baselines`).

See [Traffic Accounting & Quotas](../guides/traffic-quota.md) for UI steps.
