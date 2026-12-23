---
description: Configure the Secret Vault-backed Alert Notification Center (Webhook, Telegram, SMTP, Bark) for node, traffic quota, certificate, and PKI alerts.
---

# Alert Notification Center

The control plane includes a non-blocking **Alert Notification Center** (configure channels under **Settings → Alerts**, browse events and deliveries under **Observe → Notifications**) that monitors node availability, traffic quotas, certificate expiration/renewal, and Internal PKI health, delivering notifications to Webhook, Telegram, SMTP, or Bark channels. Alert events automatically surface **affected Services** (matched by node or certificate domain) with direct links.

## 3-Minute Telegram Bot Setup (Quick Walkthrough)

Telegram is the fastest, free way to get instant mobile alerts:

1. **Create a bot & copy `bot_token`**: Message `@BotFather` in Telegram, run `/newbot`, and copy the token (`123456:ABC-DEF...`).
2. **Find your `chat_id`**: Send any message (e.g. `hi`) to your new bot, then open `https://api.telegram.org/bot<YOUR_TOKEN>/getUpdates` in a browser and read `"chat":{"id": ...}` (positive number for direct chat, negative `-100...` for groups).
3. **Add the channel in NRE**: Go to **Settings → Alerts → New Channel**, choose **Telegram**:
   - Paste **Bot Token** (stored encrypted in Secret Vault, never echoed back) and **Chat ID**;
   - Subscribe to key events (recommended starter set: `node.offline`, `node.recovered`, `cert.expiring`, `cert.renewal_failed`, `traffic.quota_warning`);
   - Keep cooldown at `300` seconds to prevent alert storms.
4. **Click Test**: Verify `alert.test` arrives on your phone, and monitor deliveries anytime under **Observe → Notifications**.

## Supported Channels (4 Types)

All channel credentials are encrypted in the host **Secret Vault** on create/update and **never echoed** on read — API responses only expose `has_secret` and the list of configured `secret_fields`. Omitting secrets during an update preserves the existing Vault values.

| Type (`type`) | Non-Secret Config (`config`) | Vault Secrets (`secrets`) | Notes & Security |
| --- | --- | --- | --- |
| **`webhook`** | `url` (required), `method` (`POST` or `PUT`, default `POST`), optional `headers` (`Authorization` disallowed here — use `secrets.bearer_token`) | `secret` (optional signing secret), `bearer_token` (optional `Bearer` header) | Built-in SSRF protection blocks loopback, private, link-local, CGNAT (`100.64.0.0/10`), and cloud metadata IPs at validation, dial time, and across redirects (max 3) |
| **`telegram`** | `chat_id` (required), optional `api_base_url` (default `https://api.telegram.org`) | `bot_token` (**required**) | Sends formatted alerts via the Telegram Bot API |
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
