---
description: "Operate Internal PKI for Relay mTLS and authenticated Agent control tunnels: enrollment, post-quantum auto-migration, CA rotation, revocation, and protected SQLite backups."
---

# Internal PKI Operations

Internal PKI issues tunnel identities for remote Agents, the embedded `local` Agent, and Relay listeners, as well as server certificates for dedicated Agent control listeners. It is strictly isolated from public HTTPS website certificates and managed under **Advanced → Internal PKI** (`/pki`).

## Security Domain & Activation

Once activated (`tunnel_mtls_only`), Relay TLS/TCP and QUIC enforce mutual TLS across current PKI domain/epoch, CA generation, Agent/listener identity, EKU/purpose, expiry, and revocation. Legacy pin/CA compatibility modes are never a valid fallback during degradation.

### Enrollment & Recovery

1. For new remote Agents, generate a one-time enrollment token from **Nodes → Join Agent** (or **Advanced → Internal PKI**).
2. To recover an existing Agent's identity without breaking its Service or Relay associations, mint a **bound re-enrollment token** for that exact Agent ID under **Advanced → Internal PKI** and run the join script against the original data directory with `--force-pki-reenroll` (Linux/macOS) or `-ForcePkiReenroll` (Windows).

## Remote Agent Post-Quantum Auto-Migration

After upgrading the control plane and enrolled Agents (preserving control-plane and Agent data directories), open **Advanced → Internal PKI** and click **Enable Auto-Migration** once:

- Agents keep their existing `NRE_MASTER_URL` (HTTP, HTTPS, or reverse-proxied path).
- Inner mutual TLS authenticates the control plane and Agents while rotating ML-DSA-65 CA, Agent, and Relay identities automatically.
- Long-lived Relay sessions established under older sessions may reconnect during cutover.

## Protected Backup & Restore (File-Backed SQLite Only)

Under **Advanced → Internal PKI → Protected Backup**, you can export a passphrase-encrypted archive containing a sanitized full SQLite snapshot (enrollment tokens stripped) plus recoverable CA private keys:

- **SQLite only**: PostgreSQL and MySQL return unsupported; use coordinated cold backup/restore of the database dump, `dataRoot/pki`, and `NRE_PKI_MASTER_KEY_FILE` instead (see [Backup & Restore](./backup-restore.md)).
- **Exact schema match**: Deploy the identical control-plane release/image on the target before restoring.
- **Single-writer discipline**: Stop and isolate the old source before restoring onto a target, and save a point-in-time rollback copy of the target's SQLite DB, `dataRoot/pki`, and `NRE_PKI_MASTER_KEY_FILE` directory first.
- **Same-domain vs. Force Restore**: An initialized same-domain target accepts normal import; a fresh or different-domain target requires the authenticated multipart API with `force=true` (advancing `epoch = max(target, archive) + 1, security_revision = 0` to fence older instances). Always confirm `cleanup_pending` is `false` before resuming normal traffic or upgrading.

## Key Storage Permissions

If you externalize the Internal PKI master key with `NRE_PKI_MASTER_KEY_FILE`, mount a private writable directory (`chmod 700`, key file `chmod 600`). Read-only single-file mounts are unsupported because protected restores atomically rotate the key file in place.
