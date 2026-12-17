---
description: "Complete upgrade and migration guide from the rule-era release to the unified Service Center: breaking changes, automatic one-time migration, removed API mapping, Agent upgrade & version gating, v1 backup import, Prometheus label rename, and rollback steps."
---

# Service Center Upgrade & Migration Guide

This release unifies HTTP Rules, L4 Rules, and Access Services into a single **Service Center**. It is a **breaking major upgrade** engineered so that runtime forwarding behavior remains strictly equivalent before and after upgrading, while preserving existing numeric IDs across traffic history, plugin policies, and audit trails.

Read this guide before upgrading production instances.

## Summary of Breaking Changes

| Area | What Changed | Action Required |
| --- | --- | --- |
| **Data Model** | New `services` table is the sole source of truth, reusing existing numeric rule IDs. Legacy tables (`rules`, `l4_rules`, `access_services`, `access_service_operations`) are dropped after migration commits. | Handled automatically on first startup with mandatory pre-migration backups and equivalence self-check. |
| **Control Plane API** | All rule-era and legacy service action endpoints are removed; replaced by `/api/services`. | Update automation scripts using the [Removed API Mapping Table](#removed-legacy-apis-and-migration-mapping) below. |
| **Agent Protocol v2** | Snapshots move to `schema_version: 2` (`services[]` replaces legacy rule arrays). Remote agents must report capability `service_snapshot_v2`. | Unupgraded remote agents are gated (`config_blocked: "needs_upgrade"`), **keep running their last applied config**, and sync immediately once upgraded. |
| **Backup Format v2** | Exports now produce `package_version: 2` (`services.json`). Preview & Import accept both v1 and v2. | Older v1 backups can be imported directly in **Settings → Data Management** with automatic conversion. |
| **Prometheus & Access Logs** | Business metric label and access log field renamed from `rule_id` to `service_id` (numeric value unchanged). | Update Grafana dashboards, PromQL alert rules, and log queries. |
| **Panel Navigation & UI** | Removed legacy HTTP/L4 Rules menus; unified under **Services**. Relay Listeners, Egress Profiles, and Internal PKI moved under **Advanced**. | Bookmarks `/rules` and `/l4` redirect automatically to `/services?kind=web` and `/services?kind=port`. |

## Automatic One-Time Data Migration

On first startup after upgrading, the control plane runs a marker-guarded migration (`migration.service_center.v1`) right after schema initialization:

1. **Mandatory Pre-Migration Backups**:
   - Logical backup archive: `data/backups/pre-service-center-<timestamp>.tar.gz` (v1 format, importable on both old and new versions).
   - SQLite deployments additionally create an atomic database snapshot via `VACUUM INTO data/backups/pre-service-center-<timestamp>.db`.
   - **If either backup fails, migration and startup abort immediately** with the database untouched.
2. **Single-Transaction Conversion & Merging**:
   - Every standalone HTTP or L4 rule becomes a `web` or `port` service with the same numeric ID and agent assignment, preserving all advanced options.
   - Rules previously managed by an Access Service merge its name, service node, path mode, probes, and dedicated listener ownership (`relay_listeners.managed_by_service_id`); in-flight cutovers are preserved.
   - Existing rules are never switched to `auto` path mode during migration, preserving exact direct/Relay behavior.
   - Traffic scope types `http_rule` and `l4_rule` are rewritten to `service` with the same `scope_id`.
   - Any edge-case legacy field that cannot map directly is preserved verbatim in `options.legacy_unmapped` and listed in the report — never silently dropped.
3. **Runtime Projection Equivalence Self-Check**:
   - Before committing, the control plane compares per-agent pre-migration and post-migration compiled projections. **Any mismatch rolls back the transaction and exits with an error** showing the backup file paths.
4. **Marker, Report & Re-Entrant Table Cleanup**:
   - Committing records `migration.service_center.v1` and the JSON report `migration.service_center.v1.report` (viewable in **Settings → Data Management**).
   - Dropping legacy tables runs in a separate re-entrant step after the marker commits: an interruption before drop completes simply finishes on next restart, and subsequent restarts never re-run the migration.

## Removed Legacy APIs and Migration Mapping

The following legacy routes (under both `/api` and `/panel-api`) have been removed and return `404`:

| Removed Legacy Endpoint | New Service Center Endpoint | Notes |
| --- | --- | --- |
| `GET /api/http-rules`, `GET /api/agents/{id}/rules`, `GET /api/rules` | `GET /api/services?kind=web&agent_id={id}` | Filter Web services by kind and node |
| `GET /api/l4-rules`, `GET /api/agents/{id}/l4-rules` | `GET /api/services?kind=port&agent_id={id}` | Filter Port services by kind and node |
| `POST /api/agents/{id}/rules`, `POST /api/rules` | `POST /api/services` (`kind: "web"`) | Create Web service (returns 202 revision envelope) |
| `POST /api/agents/{id}/l4-rules` | `POST /api/services` (`kind: "port"`) | Create Port service (returns 202 revision envelope) |
| `PUT/DELETE /api/agents/{id}/rules/{ruleId}`, `.../l4-rules/{ruleId}` | `PUT/PATCH/DELETE /api/services/{id}` | Service ID preserves original numeric rule ID |
| `POST /api/services/{id}/corrections` | `PUT /api/services/{id}` + `POST /api/services/{id}/retry` | Edit in place and retry |
| `POST /api/services/{id}/client-confirmation` | `PATCH /api/services/{id}` (`client_check` field) | Records user verification without creating a revision |
| `POST /api/services/{id}/retire` | `POST /api/services/{id}/cutover/complete` | Needed only for `parallel` cutovers (`replace` auto-retires) |
| `POST /api/services/{id}/abandon` | `POST /api/services/{id}/cutover/cancel` | Cancels a `parallel` cutover |
| `GET /api/agents/{id}/access-logs?rule_id=...` | `GET /api/agents/{id}/access-logs?service_id=...` | Query parameter renamed to `service_id` |
| `POST /api/plugins/{id}/publish` / `unpublish` (body `rule_id`) | `POST /api/plugins/{id}/publish` / `unpublish` (body `service_id`) | Publishing/unpublishing an `http.backend-provider` plugin instance as a Web Service now uses `service_id` (`rule_id` kept only as a deprecated alias) |

See the [Service & Control Plane API Reference](../reference/api.md) for complete schemas.

## Remote Agent Upgrade & Version Gating

The embedded `local` agent upgrades automatically with the control-plane image.

For **remote Agents**:

- The control plane requires remote nodes to advertise the `service_snapshot_v2` capability.
- Remote agents still running older binaries show as **Needs upgrade** (`config_blocked: "needs_upgrade"`, service status `blocked`):
  - The control plane does **not** advance desired revisions for gated nodes (`has_update: false`), so **existing forwarding continues uninterrupted on the last applied config**.
  - Any service edits targeting that node are saved and sync automatically as soon as the agent upgrades and advertises `service_snapshot_v2`.

### Upgrading Remote Agents

1. **Control-Plane Version Policy / Hot Upgrade (recommended for Linux amd64 / arm64)**:
   - Package delivery remains active while config is gated. Push the new version via Version Policies per [Standalone Agent Hot Upgrade](./agent-hot-upgrade.md).
2. **Linux Manual / Repair Upgrade**:
   ```bash
   curl -fsSL https://<panel-host>/panel-api/public/join-agent.sh | sudo sh -s -- repair-systemd
   ```
3. **macOS / Windows Binary Replacement**:
   - Download the matching platform binary and `.manifest.json` from `/panel-api/public/agent-assets/`, verify SHA-256, replace `nre-agent` / `nre-agent.exe`, and restart the launchd / Windows service or scheduled task.
   - See [Agent Nodes](../guides/agents.md#upgrading-remote-agents).

## Importing Legacy v1 Backups

- Exports from **Settings → Data Management** now write **v2** (`package_version: 2`, `services.json`, and `managed_by_service_id` on `relay_listeners`).
- Preview and Import accept both **v1** and **v2**. Importing a v1 archive runs the same conversion logic as startup migration, preserves ID remapping and conflict skipping, and adds **Converted** and **Unmapped** sections to the report.
- Corrupt or unsupported packages are rejected without altering current state. See [Backup & Restore](./backup-restore.md).

## Prometheus Metric & Access Log Field Rename

The `rule_id` label has been renamed to `service_id` (with identical numeric values) across all business metrics:

- `nre_http_requests_total`
- `nre_http_active_requests`
- `nre_http_request_duration_seconds` (`_bucket` / `_sum` / `_count`)
- `nre_l4_active_connections`
- `nre_l4_connections_total`

Example PromQL update:

```text
# Before
sum by (agent_id, rule_id) (rate(nre_http_requests_total[5m]))

# After
sum by (agent_id, service_id) (rate(nre_http_requests_total[5m]))
```

Agent access logs likewise emit `service_id`, and the access log query parameter is `service_id`.

## Rollback & Recovery Steps

### Case A: Migration Failed on Startup

Because conversion runs in a single transaction with equivalence verification, a failure leaves the database unchanged and logs the backup paths:

1. Check container logs for the failure stage and cause (disk space, database connectivity, corrupt rows).
2. If you want to revert to the previous release, simply switch the image tag in `docker-compose.yaml` back and start it — no data was modified.

### Case B: Rolling Back After Migration Committed

1. Stop the upgraded control plane:
   ```bash
   docker compose down
   ```
2. Switch `docker-compose.yaml` back to your previous release image tag.
3. **SQLite**: Restore the automatic pre-migration database snapshot over `data/panel.db`:
   ```bash
   mv ./data/panel.db ./data/panel.db.after-upgrade
   cp ./data/backups/pre-service-center-<timestamp>.db ./data/panel.db
   ```
4. **PostgreSQL / MySQL**: Restore your pre-upgrade `pg_dump` / `mysqldump` backup, or start the older version on a fresh database and import `data/backups/pre-service-center-<timestamp>.tar.gz` (v1 logical backup) via **Settings → Data Management**.
5. Start the previous control-plane version and verify health:
   ```bash
   docker compose up -d
   ```
