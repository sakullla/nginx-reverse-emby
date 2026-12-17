---
description: Track per-node inbound, outbound, and total network traffic, configure monthly quotas and billing cycles, and trigger automated warning/block alerts.
---

# Traffic Accounting & Quotas

Nginx-Reverse-Emby collects interface-level traffic counters from every Agent for per-node monthly quotas and also tracks `service`-scoped traffic trends (automatically cascade-cleaned when a service is deleted).

## Viewing Traffic

- **Overview**: Shows aggregate usage, quota utilization, blocked nodes, and top services (clicking any row jumps to the service detail page).
- **Service Detail → Traffic**: Shows service-scoped traffic trends with explicit scope labeling; disabled or missing data is rendered explicitly rather than faking `0`.

![Panel Overview](/screenshots/panel-dashboard.png)

## How Traffic Is Accounted

- Each Agent samples host network interface counters (optionally restricted via `NRE_TRAFFIC_INTERFACES`, comma-separated; empty = all non-loopback interfaces) and reports deltas to the control plane.
- Daily and monthly rollover boundaries follow the control plane's configured `NRE_TIMEZONE` (Compose default: `Asia/Shanghai`; binary default: `UTC`).
- Disable traffic accounting completely if not needed via `NRE_TRAFFIC_STATS_ENABLED=false`.

## Configuring a Node Traffic Policy

Open **Nodes → Select Node → Traffic Policy**:

- **Accounting Direction**: Choose inbound (`rx`), outbound (`tx`), or bidirectional (`total`) depending on your VPS provider's billing model.
- **Monthly Quota & Billing Reset Day**: Set the byte limit and monthly reset day.
- **Warning Threshold & Auto-Block**: Configure a warning percentage and whether exceeding 100% automatically blocks new proxy traffic on that node until the next billing cycle or manual adjustment.
- **Manual Calibration**: If you join a VPS mid-month, apply a calibration offset so panel totals match your cloud provider's dashboard.

## Alert Integration

Pair Traffic Policies with the [Alert Notification Center](./alerts.md) to receive immediate notifications for:
- `traffic.quota_warning` — when usage crosses the warning threshold
- `traffic.quota_blocked` — when quota enforcement blocks traffic
- `traffic.quota_recovered` — when a new billing cycle or updated policy lifts the block

## Retention & Cleanup

Old traffic history is automatically pruned every 24 hours by default. Tune or disable cleanup via `NRE_TRAFFIC_CLEANUP_INTERVAL` (set to `0`, `off`, or `disabled` to keep history indefinitely).
