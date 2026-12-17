---
description: "Backup and restore guide for Nginx-Reverse-Emby: v2 panel exports (services.json), importing legacy v1 backups with conversion reports, SQLite snapshots, and Internal PKI recovery boundaries."
---

# Backup & Restore

Nginx-Reverse-Emby supports two primary backup mechanisms plus a dedicated protected backup path for Internal PKI:

| Method | Best For | Pros | Limitations |
| --- | --- | --- | --- |
| **Panel Export / Import (v2)** | Portable config backups, cross-host moves, importing legacy v1 backups | Preview & conflict handling; accepts both v1 and v2 | Excludes raw traffic history and Internal PKI restore guarantees |
| **Direct `./data` / DB Snapshot** | Same-host SQLite or PostgreSQL/MySQL disaster recovery | Complete point-in-time state | Requires coordinated stop/cold snapshot for DB + PKI keys |

## Panel Export & Import (v2, Recommended)

Open **Settings → Data Management**. This view also displays the persisted **Service Center Migration Report** (`migration.service_center.v1.report`) after upgrading.

![Data Management](/screenshots/panel-backup-export.png)

### Export (`package_version: 2`)

Select the resources to export (or Select All): Agents, **Services (`services.json`)**, Relay listeners (including `managed_by_service_id`), Egress Profiles, Certificates (with private keys), Version Policies, Traffic Policies, and Calibration Baselines. Click **Export Selected Backup** to download a `.tar.gz` archive.

- **Included**: Agents, Services (`services.json`), Egress Profiles, Relay listeners (`managed_by_service_id`), certificates, version policies, traffic policies/baselines, `manifest.json`.
- **Excluded**: High-volume traffic history (hourly/daily/monthly buckets), ephemeral observed service state (probes/cutover/deletion), and `entry_token` (regenerated on import).

::: warning Unencrypted Sensitive Material
Standard `.tar.gz` exports are unencrypted and may contain Agent tokens and certificate private keys. Encrypt before storing remotely and never commit to Git.
:::

### Import (Accepts Both v1 and v2)

Preview and Import support both **v2** archives and legacy **v1** archives exported before the Service Center upgrade. Corrupt archives or unknown versions are rejected without altering current data:

1. Upload the `.tar.gz` archive to inspect `package_version`.
2. Review planned additions and skipped conflicts. For **v1** archives, the importer automatically converts legacy rules into services using the same logic as startup migration and displays **Converted**, **Merged**, and **Unmapped** sections.
3. Confirm import — any failure rolls back completely so existing data remains intact.

Conflict rules: duplicate Agent names and duplicate certificate domains are skipped; system Relay CA is not duplicated; `local` references remap automatically.

### Automatic Pre-Migration Backups

Upgrading from the rule-era release automatically creates `data/backups/pre-service-center-<timestamp>.tar.gz` (v1 logical backup) and, on SQLite, `data/backups/pre-service-center-<timestamp>.db` (`VACUUM INTO`) before modifying the database. See [Service Center Upgrade & Migration Guide](./upgrade-service-center.md#rollback-recovery-steps).

## Internal PKI Recovery Boundaries

- **File-backed SQLite**: Export and restore encrypted archives under **Advanced → Internal PKI → Protected Backup**. The archive is a sanitized full SQLite snapshot + CA private keys (not PKI-only) and requires an exact schema fingerprint match on the target. See [Internal PKI Operations](./internal-pki.md).
- **PostgreSQL / MySQL**: Protected SQLite archives are not supported. Perform coordinated cold backups capturing the database dump (`pg_dump` / `mysqldump`), `dataRoot/pki`, and the `NRE_PKI_MASTER_KEY_FILE` private directory at the same stopped point in time.

## Direct SQLite `./data` Backup

```bash
# Offline consistent tarball
docker compose down
tar -czf nre-data-backup-$(date +%Y%m%d).tgz data
docker compose up -d

# Online SQLite snapshot without downtime
sqlite3 ./data/panel.db ".backup ./panel-backup.db"
```
