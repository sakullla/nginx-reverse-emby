---
description: Migrate Nginx-Reverse-Emby across database backends (SQLite to PostgreSQL/MySQL via migrate-storage), relocate PKI-enabled control planes, or migrate legacy Agents.
---

# Storage & Agent Migration

This page covers database backend migrations (`migrate-storage`) and legacy Agent upgrades. If you are upgrading from the rule-era release to the Service Center, read the [Service Center Upgrade & Migration Guide](./upgrade-service-center.md) first.

## Storage Backend Migration (`migrate-storage`)

Copy control-plane state from one database backend to another:

```bash
nre-control-plane migrate-storage \
  --from-driver sqlite \
  --from-dsn /opt/nginx-reverse-emby/panel/data/panel.db \
  --to-driver postgres \
  --to-dsn 'postgres://nre:nre@127.0.0.1:5432/nre?sslmode=disable'
```

| Flag | Description |
| --- | --- |
| `--from-driver` / `--to-driver` | `sqlite`, `postgres`, or `mysql` |
| `--from-dsn` / `--to-dsn` | Source and destination DSNs |
| `--from-data-root` / `--to-data-root` | Certificate & PKI data root directories (when non-default) |

- **Copied**: Agents, **Services (`services` table)**, certificates, Relay listeners (preserving `managed_by_service_id`), Egress Profiles, version policies, traffic policies, and calibration baselines.
- **Not copied**: High-volume traffic history (hourly/daily/monthly buckets).
- **Non-destructive**: `migrate-storage` copies data and refuses to run when source and destination are identical.

::: tip Shadow Verification
Always back up source data first and test `migrate-storage` against a shadow copy before switching `NRE_DATABASE_DRIVER` and `NRE_DATABASE_DSN` in production.
:::

## Relocating a PKI-Enabled Control Plane

Standard config exports do not transfer Internal PKI authority. Manage Internal PKI operations under **Advanced → Internal PKI**:

- **File-backed SQLite**: Use encrypted Protected Backups (`Advanced → Internal PKI → Protected Backup`) with identical control-plane release/schema on the target, keeping the old source stopped and isolated. See [Internal PKI Operations](./internal-pki.md).
- **PostgreSQL / MySQL**: Perform a coordinated cold restore of the database dump, `dataRoot/pki`, and `NRE_PKI_MASTER_KEY_FILE` private directory at the same stopped recovery point, or run `migrate-storage` with the source stopped and an empty target PKI state.

After relocation, update `NRE_MASTER_URL` (and `NRE_AGENT_CONTROL_URL` if using a dedicated Agent TLS listener) on each remote Agent.

## Migrating Legacy Agents

Upgrade older lightweight agents to the current Go Agent in `compat` mode before enabling Internal PKI post-quantum auto-migration under **Advanced → Internal PKI**:

```bash
curl -fsSL https://<panel-host>/panel-api/public/join-agent.sh | sh -s -- \
  migrate-from-main \
  --register-token <register-token> \
  --install-systemd
```

The script imports the existing Agent token, switches to the new directory, verifies connectivity, and cleans up old runtime files.
