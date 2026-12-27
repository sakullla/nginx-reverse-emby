---
description: Configure the Secret Vault-backed Alert Notification Center (Webhook, Telegram, SMTP, Bark) for node, traffic quota, certificate, and PKI alerts.
---

# Alert Notification Center

Open **Notifications** to see deliveries and retry failures. Open **Settings → Alerts** to manage channels. Select an affected service to inspect its health.

## Connect a Telegram chat

1. Send `/newbot` to `@BotFather`. In **Settings → Telegram Bot**, add a bot, paste the token, verify it and save.
2. Open the bot’s chat permissions. Generate a pairing code and send the complete `/bind` command to the bot in the intended chat.
3. Review the applicant and chat before approval. For a group, select who can perform operations. Other members have read-only access. Re-pairing preserves existing resource restrictions when no new scope is supplied.
4. In **Settings → Alerts**, add a Telegram channel. Select the managed bot and a paired chat. Enable inline actions to open the relevant service or node list from the alert.
5. Send a test and verify receipt in that chat. Check **Notifications** if it does not arrive. Retrying a failed delivery sends another real message.

Use `/status` for an overview, `/services keyword` to find a service, `/nodes` to check each node’s reported version and sync status, and `/certs` to review expiry. Use `/alerts` to inspect failed deliveries. The bot uses the panel time zone (`NRE_TIMEZONE`).

`/mute` controls delivery across **all channels**. Events are still recorded. Administrators can inspect clients and audit events with `/mcp`. The requester must confirm service changes, mute changes and emergency revocation within 60 seconds.

## Supported Channels (4 Types)

All channel credentials are encrypted in the host **Secret Vault** on create/update and **never echoed** on read — API responses only expose `has_secret` and the list of configured `secret_fields`. Omitting secrets during an update preserves the existing Vault values.

| Type (`type`) | Non-Secret Config (`config`) | Vault Secrets (`secrets`) | Notes & Security |
| --- | --- | --- | --- |
| **`webhook`** | `url` (required), `method` (`POST` or `PUT`, default `POST`), optional `headers` (`Authorization` disallowed here — use `secrets.bearer_token`) | `secret` (optional signing secret), `bearer_token` (optional `Bearer` header) | Built-in SSRF protection blocks loopback, private, link-local, CGNAT (`100.64.0.0/10`), and cloud metadata IPs at validation, dial time, and across redirects (max 3) |
| **`telegram`** | `chat_id`, managed `bot_id` or standalone token, optional `message_thread_id` | `bot_token` for standalone mode | Inline actions require a managed bot and authorized chat |
| **`smtp`** | `host`, `port`, `username`, `from`, `to` (recipient list), `use_tls`, `starttls` | `password` (optional depending on server) | Supports implicit TLS and STARTTLS |
| **`bark`** | Optional `server_url` (default `https://api.day.app`), `group` (default `NRE`), `sound` | `device_key` (**required**) | Push notifications for iOS / macOS Bark clients |

## Subscribed Event Types

Each channel subscribes independently to any combination of events:

| Event Type (`event_type`) | Trigger & Patrol Cadence |
| --- | --- |
| `node.offline` | An Agent goes offline (background patrol every 30 seconds) |
| `node.recovered` | A previously offline Agent reconnects |
| `traffic.quota_warning` | Node traffic reaches its configured warning threshold |
| `traffic.quota_blocked` | Node exceeds its monthly quota and traffic blocking activates |
| `traffic.quota_recovered` | Billing rollover or quota adjustment clears the block |
| `cert.expiring` | A managed certificate enters its 30-day expiry window (patrolled every 6 hours, 24-hour per-cert cooldown) |
| `cert.renewal_failed` | An ACME issuance or renewal attempt fails |
| `service.backend_unhealthy`, `service.backend_recovered` | A service backend becomes unhealthy or recovers |
| `mcp.service_changed` | An MCP client changes a service |
| `mcp.client_rotated`, `mcp.client_revoked` | An administrator rotates or revokes credentials |
| `pki.alert` | Internal PKI raises or escalates an alert (patrolled every 60 seconds) |

## Delivery Engine, Cooldown & History

- **Non-Blocking Async Dispatch**: Events enter a bounded queue (capacity 256, 2 workers) so slow external alert endpoints never stall heartbeats or proxy operations.
- **Bounded Retries**: 10-second per-attempt timeout with up to 2 backoff retries on transient failure.
- **Cooldown Deduplication (`cooldown_seconds`)**: Configurable per channel (default `300` seconds, allowed range `0`–`86400`), keyed by `(channel_id, dedup_key)`.
- **Test Delivery & History**: Clicking **Test** sends a synchronous `alert.test` message and returns the delivery record immediately. All deliveries (status, attempts, error message, timestamp) are recorded in bounded history.

## API Endpoints

All endpoints require panel authentication (supported under both `/api` and `/panel-api`):

- `GET /api/alerts/channels` — list configured channels (redacted)
- `POST /api/alerts/channels` — create channel and store secrets in Vault
- `GET / PUT / DELETE /api/alerts/channels/{id}` — inspect, update, or delete a channel
- `POST /api/alerts/channels/{id}/test` — send a synchronous test notification
- `GET /api/alerts/deliveries?channel_id=&event_type=&status=&limit=50` — query delivery history
- `POST /api/alerts/deliveries/{id}/retry` — Retry a failed delivery
- `GET / PUT / DELETE /api/alerts/mute` — Inspect, set or clear global mute


When editing a chat or approving another pairing for it, use the `version` from `GET /panel-api/telegram/bots/{id}/bindings` as `binding_version`. For a new chat, omit this field. A 409 response means the authorization or pairing has changed. Refresh and review it before submitting again. Editing a binding preserves its original issuer.
