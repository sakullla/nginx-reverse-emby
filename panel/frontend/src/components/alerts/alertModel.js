import { redactText } from '../../utils/redactText.js'
import {
  ALERT_CHANNEL_TYPES,
  ALERT_DELIVERY_EVENT_TYPES,
  ALERT_EVENT_TYPES,
  ALERT_RULE_SEVERITIES,
  ALERT_RULE_TRIGGER_TYPES,
  WEBHOOK_PRESETS
} from '../../api/alerts'

export const COOLDOWN_PRESET_VALUES = [0, 60, 300, 900, 3600]

export const MUTE_DURATION_PRESETS = [
  { value: 1800, key: 'mutePreset30m' },
  { value: 3600, key: 'mutePreset1h' },
  { value: 14400, key: 'mutePreset4h' },
  { value: 86400, key: 'mutePreset24h' }
]

export const TIME_RANGE_PRESETS = [
  { value: '', key: 'timeRangeAll', ms: 0 },
  { value: '1h', key: 'timeRange1h', ms: 3600 * 1000 },
  { value: '24h', key: 'timeRange24h', ms: 24 * 3600 * 1000 },
  { value: '7d', key: 'timeRange7d', ms: 7 * 24 * 3600 * 1000 }
]

export const CHANNEL_TYPE_ICONS = {
  webhook: 'i-ph-webhooks-logo',
  telegram: 'i-ph-paper-plane-tilt',
  smtp: 'i-ph-envelope-simple',
  bark: 'i-ph-bell-ringing'
}

export const WEBHOOK_PRESET_META = {
  generic: {
    id: 'generic',
    icon: 'i-ph-code',
    urlPlaceholder: 'https://hooks.example.com/alerts',
    showBearer: true,
    showSecret: true
  },
  feishu: {
    id: 'feishu',
    icon: 'i-ph-chats-circle',
    urlPlaceholder: 'https://open.feishu.cn/open-apis/bot/v2/hook/...',
    showBearer: false,
    showSecret: true
  },
  dingtalk: {
    id: 'dingtalk',
    icon: 'i-ph-paper-plane-right',
    urlPlaceholder: 'https://oapi.dingtalk.com/robot/send?access_token=...',
    showBearer: false,
    showSecret: true
  },
  wecom: {
    id: 'wecom',
    icon: 'i-ph-chat-teardrop-text',
    urlPlaceholder: 'https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=...',
    showBearer: false,
    showSecret: false
  },
  discord: {
    id: 'discord',
    icon: 'i-ph-discord-logo',
    urlPlaceholder: 'https://discord.com/api/webhooks/...',
    showBearer: false,
    showSecret: false
  },
  slack: {
    id: 'slack',
    icon: 'i-ph-slack-logo',
    urlPlaceholder: 'https://hooks.slack.com/services/...',
    showBearer: false,
    showSecret: false
  },
  ntfy: {
    id: 'ntfy',
    icon: 'i-ph-bell-simple-ringing',
    urlPlaceholder: 'https://ntfy.sh/your-ops-topic',
    showBearer: true,
    showSecret: false
  }
}

export const EVENT_GROUP_DEFINITIONS = [
  {
    key: 'service',
    events: ['service.backend_unhealthy', 'service.backend_recovered']
  },
  {
    key: 'node',
    events: ['node.offline', 'node.recovered']
  },
  {
    key: 'traffic',
    events: ['traffic.quota_warning', 'traffic.quota_blocked', 'traffic.quota_recovered']
  },
  {
    key: 'certPki',
    events: ['cert.expiring', 'cert.renewal_failed', 'pki.alert']
  },
  {
    key: 'mcp',
    events: ['mcp.service_changed', 'mcp.client_revoked', 'mcp.client_rotated']
  }
]

export const CLEARABLE_SECRET_FIELDS = {
  webhook: ['secret', 'bearer_token'],
  smtp: ['password'],
  telegram: [],
  bark: []
}

let headerRowCounter = 0

export function nextHeaderRowId() {
  headerRowCounter += 1
  return `hdr_${headerRowCounter}`
}

export function normalizeServiceId(raw) {
  return String(raw ?? '').trim()
}

export function normalizeViewMode(raw) {
  const val = String(Array.isArray(raw) ? raw[0] : (raw ?? '')).trim()
  return val === 'rules' || val === 'channels' || val === 'deliveries' ? val : ''
}

// Only structured filters are shareable. Free text can contain a private
// destination or a fragment of an upstream error.
export function normalizeDeliveryFilters(query = {}) {
  const read = key => {
    const raw = query[key]
    return String((Array.isArray(raw) ? raw[0] : raw) || '').trim()
  }
  const status = read('status')
  const channel = read('channel_id')
  const event = read('event_type')
  const range = read('range')
  return {
    status: ['sent', 'failed', 'suppressed'].includes(status) ? status : '',
    channel_id: /^[\w.-]{1,128}$/.test(channel) ? channel : '',
    event_type: event === 'alert.test' || ALERT_DELIVERY_EVENT_TYPES.some(item => item.id === event) ? event : '',
    range: TIME_RANGE_PRESETS.some(item => item.value === range) ? range : ''
  }
}

export function channelTypeIcon(type) {
  return CHANNEL_TYPE_ICONS[type] || 'i-ph-bell'
}

export function channelTypeLabel(type, t) {
  const key = `settings.alerts.types.${type}`
  const localized = t(key)
  return localized !== key ? localized : (ALERT_CHANNEL_TYPES.find((item) => item.id === type)?.label || type)
}

export function webhookPresetLabel(preset, t) {
  const normalized = WEBHOOK_PRESETS.includes(preset) ? preset : 'generic'
  const key = `settings.alerts.webhookPresets.${normalized}.name`
  const localized = t(key)
  return localized !== key ? localized : normalized
}

export function eventLabel(eventType, t) {
  if (eventType === 'alert.test' || eventType === 'test') return t('settings.alerts.manualTest')
  const key = `settings.alerts.events.${eventType}`
  const localized = t(key)
  return localized !== key
    ? localized
    : (ALERT_DELIVERY_EVENT_TYPES.find((e) => e.id === eventType)?.label || eventType)
}

export function deliveryNodeName(item) {
  if (!/^(node|traffic)\./.test(item?.event_type)) return null
  const name = String(item.agent_name || '').trim()
  return name === item.target_id ? '' : name
}

export function deliveryTitle(item, t) {
  const name = deliveryNodeName(item)
  if (name) return eventLabel(item.event_type, t) + ': ' + name
  if (name === '' && item.target_id) return eventLabel(item.event_type, t)
  return redactDeliveryText(item.title) || eventLabel(item.event_type, t)
}

// Delivery errors can contain a complete webhook endpoint (including a
// path token or a signing key in the query). Only expose its origin.
export function redactDeliveryText(value) {
  const text = String(value ?? '').replace(/https?:\/\/[^\s<>"']+/gi, raw => {
    try {
      const url = new URL(raw)
      return url.origin + (url.pathname !== '/' || url.search || url.hash ? '/…' : '')
    } catch {
      return '[REDACTED]'
    }
  })
  return redactText(text)
}

export function deliveryAdvice(error, t) {
  if (/\b(401|403|unauthorized|forbidden)\b/i.test(error)) return t('settings.alerts.deliveryAuth')
  if (/\b(429|too many requests)\b/i.test(error)) return t('settings.alerts.deliveryLimit')
  if (/no such host|ENOTFOUND|EAI_AGAIN/i.test(error)) return t('settings.alerts.deliveryDns')
  if (/timed? ?out|deadline exceeded|超时/i.test(error)) return t('settings.alerts.deliveryTimeout')
  if (/(?:HTTP(?:\/[\d.]+)?|status(?: code)?)[:\s]+5\d\d\b/i.test(error)) return t('settings.alerts.deliveryUpstream')
  return ''
}

// Older summaries used "name (id)" for heartbeats and the bare ID for quotas.
// Replace complete IDs only, preserving e.g. "localhost" when the ID is "local".
export function deliveryMessage(item, raw) {
  const text = redactDeliveryText(raw)
  const name = deliveryNodeName(item)
  const id = item?.target_id
  if (name === null || !id || !text) return text || ''
  const source = text.replaceAll(' (' + id + ')', '').replaceAll('（' + id + '）', '')
  return source.replaceAll(id, (match, offset, value) => {
    const adjacent = (value[offset - 1] || '') + (value[offset + match.length] || '')
    if (/[A-Za-z0-9_-]/.test(adjacent) || (name && value.startsWith(name, offset))) return match
    // Numeric IDs can also be quota thresholds, retry counters or HTTP codes.
    if (/^\d+$/.test(match) && value !== match && !/(?:节点|node|agent)[:：\s]*$/i.test(value.slice(0, offset))) return match
    return name || '—'
  })
}

export function eventDescription(eventType, t) {
  const key = `settings.alerts.eventDescriptions.${eventType}`
  const localized = t(key)
  return localized !== key ? localized : ''
}

export function deliveryStatusTone(status) {
  if (status === 'sent') return 'success'
  if (status === 'suppressed') return 'warning'
  return status === 'failed' ? 'danger' : 'neutral'
}

export function deliveryStatusLabel(status, t) {
  if (status === 'sent') return t('common.succeeded')
  if (status === 'suppressed') return t('settings.alerts.statusSuppressed')
  return status === 'failed' ? t('common.failed') : t('settings.alerts.deliveryUnknown')
}

export function formatCooldown(seconds, t) {
  const num = Number(seconds) || 0
  if (num <= 0) return t('settings.alerts.cooldownNoCooldown')
  if (num % 3600 === 0) return t('settings.alerts.cooldownHours', { hours: num / 3600 })
  if (num % 60 === 0) return t('settings.alerts.cooldownMinutes', { minutes: num / 60 })
  return t('settings.alerts.cooldownLabel', { seconds: num })
}

export function formatDateTime(raw, locale) {
  if (!raw) return '-'
  const date = new Date(raw)
  if (Number.isNaN(date.getTime())) return raw
  return date.toLocaleString(locale)
}

export function formatDeliveryTime(raw, locale) {
  if (!raw) return '-'
  const date = new Date(raw)
  if (Number.isNaN(date.getTime())) return raw
  const options = { month: 'numeric', day: 'numeric', hour: '2-digit', minute: '2-digit', hourCycle: 'h23' }
  if (date.getFullYear() !== new Date().getFullYear()) options.year = 'numeric'
  return date.toLocaleString(locale, options)
}

export function formatRemainingDuration(remainingSeconds, t) {
  const totalSec = Math.max(0, Math.floor(Number(remainingSeconds) || 0))
  if (totalSec < 60) {
    return t('settings.alerts.muteDurationLessThanMinute')
  }
  const totalMin = Math.ceil(totalSec / 60)
  const hours = Math.floor(totalMin / 60)
  const minutes = totalMin % 60
  if (hours && !minutes) return t('settings.alerts.muteDurationHours', { hours })
  if (hours > 0) {
    return t('settings.alerts.muteDurationHoursMinutes', { hours, minutes })
  }
  return t('settings.alerts.muteDurationMinutes', { minutes })
}

export function computeTimeRangeBounds(rangeKey, nowMs = Date.now()) {
  const preset = TIME_RANGE_PRESETS.find((item) => item.value === rangeKey)
  if (!preset || !preset.ms) return { from: '', to: '' }
  return {
    from: new Date(nowMs - preset.ms).toISOString(),
    to: ''
  }
}

export function resolveManagedBotLabel(botId, managedBots = []) {
  const id = String(botId || '').trim()
  if (!id) return ''
  const found = (managedBots || []).find((bot) => bot?.id === id)
  if (!found) return id
  return found.bot_username ? `${found.name} (@${found.bot_username})` : found.name
}

export function validateTelegramThreadId(raw, t) {
  const trimmed = String(raw ?? '').trim()
  if (!trimmed) return { error: '', value: null }
  if (!/^[1-9]\d*$/.test(trimmed)) {
    const translate = t || ((k) => k)
    return { error: translate('settings.alerts.telegram.threadIdInvalid'), value: null }
  }
  const num = Number(trimmed)
  if (!Number.isSafeInteger(num) || num <= 0) {
    const translate = t || ((k) => k)
    return { error: translate('settings.alerts.telegram.threadIdInvalid'), value: null }
  }
  return { error: '', value: num }
}

// Webhook paths, credentials and query strings may contain access tokens.
// Only the host belongs in a list, including its tooltips.
function destinationHost(value) {
  try {
    const parsed = new URL(String(value || ''))
    return ['http:', 'https:'].includes(parsed.protocol) ? parsed.host : ''
  } catch {
    return ''
  }
}

export function channelTargetSummary(channel, t, managedBots = []) {
  const cfg = channel?.config || {}
  switch (channel?.type) {
    case 'webhook':
      return destinationHost(cfg.url)
    case 'telegram': {
      const bot = cfg.bot_id ? resolveManagedBotLabel(cfg.bot_id, managedBots) : ''
      const chat = cfg.chat_id ? String(cfg.chat_id) : ''
      const topic = cfg.message_thread_id ? '#' + cfg.message_thread_id : ''
      return [bot, chat, topic].filter(Boolean).join(' · ')
    }
    case 'smtp':
      return Array.isArray(cfg.to) ? cfg.to.join(', ') : (cfg.host || '')
    case 'bark':
      return cfg.group || destinationHost(cfg.server_url || cfg.server || 'https://api.day.app')
    default:
      return ''
  }
}

export function createChannelFormState(
  channel = null,
  { initialType = 'webhook', clone = false, cloneSuffix = '', managedBots = [] } = {}
) {
  const type = channel?.type || initialType || 'webhook'
  const cfg = channel?.config || {}
  const rawHeaders = type === 'webhook' && cfg.headers && typeof cfg.headers === 'object'
    ? Object.entries(cfg.headers).map(([key, value]) => ({
        id: nextHeaderRowId(),
        key: String(key),
        value: String(value ?? '')
      }))
    : []

  const rawPreset = type === 'webhook' ? String(cfg.preset || '').trim().toLowerCase() : ''
  const preset = WEBHOOK_PRESETS.includes(rawPreset) ? rawPreset : 'generic'
  const events = Array.isArray(channel?.events) ? [...channel.events] : []
  const cooldownSeconds = channel?.cooldown_seconds ?? 300

  const botsList = Array.isArray(managedBots) ? managedBots : []
  const existingBotId = type === 'telegram' ? String(cfg.bot_id || '').trim() : ''
  const defaultBot = botsList.find((b) => b?.enabled) || botsList[0] || null
  const telegramCredentialMode = channel && type === 'telegram'
    ? (existingBotId ? 'managed' : 'standalone')
    : (defaultBot ? 'managed' : 'standalone')
  const telegramBotId = existingBotId || (telegramCredentialMode === 'managed' && defaultBot ? defaultBot.id : '')

  return {
    name: channel?.name ? (clone ? `${channel.name}${cloneSuffix}` : channel.name) : '',
    type,
    enabled: channel ? channel.enabled !== false : true,
    cooldown_seconds: cooldownSeconds,
    customCooldownMode: !COOLDOWN_PRESET_VALUES.includes(cooldownSeconds),
    receiveAllEvents: events.length === 0,
    events,
    webhook: {
      preset,
      url: type === 'webhook' ? (cfg.url || '') : '',
      method: type === 'webhook' ? (cfg.method || 'POST') : 'POST',
      headers: rawHeaders
    },
    telegram: {
      credential_mode: telegramCredentialMode,
      bot_id: telegramBotId,
      chat_id: type === 'telegram' ? (cfg.chat_id || '') : '',
      message_thread_id: type === 'telegram' && cfg.message_thread_id ? String(cfg.message_thread_id) : '',
      api_base_url: type === 'telegram' ? (cfg.api_base_url || cfg.api_base || 'https://api.telegram.org') : 'https://api.telegram.org',
      parse_mode: type === 'telegram' && cfg.parse_mode === 'plain' ? 'plain' : 'html',
      disable_notification: type === 'telegram' ? Boolean(cfg.disable_notification) : false,
      mute_low_severity: type === 'telegram' ? Boolean(cfg.mute_low_severity) : false,
      disable_web_page_preview: type === 'telegram' ? cfg.disable_web_page_preview !== false : true,
      inline_actions: type === 'telegram' ? Boolean(cfg.inline_actions) : false
    },
    smtp: {
      host: type === 'smtp' ? (cfg.host || '') : '',
      port: type === 'smtp' ? (cfg.port || 587) : 587,
      username: type === 'smtp' ? (cfg.username || '') : '',
      from: type === 'smtp' ? (cfg.from || '') : '',
      to: type === 'smtp' && Array.isArray(cfg.to) ? cfg.to.join(', ') : '',
      use_tls: type === 'smtp' ? Boolean(cfg.use_tls ?? cfg.tls) : false,
      starttls: type === 'smtp' ? cfg.starttls !== false : true
    },
    bark: {
      server_url: type === 'bark' ? (cfg.server_url || cfg.server || 'https://api.day.app') : 'https://api.day.app',
      group: type === 'bark' ? (cfg.group || 'NRE') : 'NRE',
      sound: type === 'bark' ? (cfg.sound || '') : ''
    },
    secrets: {
      secret: '',
      bearer_token: '',
      bot_token: '',
      password: '',
      device_key: ''
    },
    clear_secrets: []
  }
}

export function validateWebhookHeaders(rows, t = (key) => key) {
  const entries = []
  const seen = new Set()
  for (const row of rows || []) {
    const key = String(row.key ?? '').trim()
    const value = String(row.value ?? '').trim()
    if (!key && !value) continue
    const invalid = (error, field = 'key') => ({
      error: t('settings.alerts.' + error),
      rowId: row.id,
      field,
      headers: null
    })
    if (!key) return invalid('webhookHeaderKeyRequired')
    if (/[\r\n]/.test(row.key)) return invalid('webhookHeaderInvalidChars')
    if (/[\r\n]/.test(row.value)) return invalid('webhookHeaderInvalidChars', 'value')
    if (!/^[!#$%&'*+.^_`|~0-9a-z-]+$/i.test(key)) return invalid('webhookHeaderInvalidName')
    const name = key.toLowerCase()
    if (name === 'authorization') return invalid('webhookHeaderAuthForbidden')
    if (seen.has(name)) return invalid('webhookHeaderDuplicate')
    if (!value) return invalid('webhookHeaderValueRequired', 'value')
    seen.add(name)
    entries.push([key, value])
  }
  return { error: '', headers: Object.fromEntries(entries) }
}

function validUrl(raw) {
  const value = String(raw || '').trim()
  return /^https?:\/\/[^/\s]/i.test(value) && Boolean(destinationHost(value))
}

function validInteger(raw, min, max) {
  return /^\d+$/.test(String(raw ?? '').trim()) && Number(raw) >= min && Number(raw) <= max
}

function recipients(value) {
  return String(value || '').split(/[,，]/).map((item) => item.trim()).filter(Boolean)
}

function validMailbox(value) {
  const address = String(value || '').trim()
  return /^[^\s@<>]+@[^\s@<>]+$/.test(address) || /^[^<>]*<[^\s@<>]+@[^\s@<>]+>$/.test(address)
}

export function validateChannelForm(form, { t = (key) => key, storedSecrets = [] } = {}) {
  const errors = {}
  const message = (key) => t('settings.alerts.' + key)
  const name = String(form.name || '').trim()
  if (!name) errors.name = message('channelNameRequired')
  else if (new TextEncoder().encode(name).length > 120) errors.name = message('channelNameTooLong')

  if (form.type === 'webhook') {
    if (!validUrl(form.webhook.url)) errors.url = message('urlInvalid')
    const header = validateWebhookHeaders(form.webhook.headers, t)
    if (header.error) errors.header = header
  } else if (form.type === 'telegram') {
    const tg = form.telegram
    if (tg.credential_mode === 'managed') {
      if (!tg.bot_id?.trim()) errors.bot = message('telegram.managedBotRequired')
    } else {
      if (!storedSecrets.includes('bot_token') && !form.secrets.bot_token.trim()) errors.botToken = message('botTokenRequired')
      if (tg.api_base_url.trim() && !validUrl(tg.api_base_url)) errors.apiBase = message('urlInvalid')
    }
    if (!String(tg.chat_id || '').trim()) errors.chat = message('chatRequired')
    const thread = validateTelegramThreadId(tg.message_thread_id, t)
    if (thread.error) errors.thread = thread.error
  } else if (form.type === 'smtp') {
    const smtp = form.smtp
    if (!smtp.host.trim() || /\s/.test(smtp.host.trim())) errors.host = message('smtpHostRequired')
    if (!validInteger(smtp.port, 1, 65535)) errors.port = message('smtpPortInvalid')
    if (!validMailbox(smtp.from)) errors.from = message('smtpFromInvalid')
    const addresses = recipients(smtp.to)
    if (!addresses.length || !addresses.every(validMailbox)) errors.to = message('smtpToInvalid')
  } else if (form.type === 'bark') {
    if (!storedSecrets.includes('device_key') && !form.secrets.device_key.trim()) errors.deviceKey = message('deviceKeyRequired')
    if (form.bark.server_url.trim() && !validUrl(form.bark.server_url)) errors.server = message('urlInvalid')
  }

  if (!validInteger(form.cooldown_seconds, 0, 86400)) errors.cooldown = message('cooldownInvalid')
  // The API treats an empty subscription list as a wildcard.
  if (!form.receiveAllEvents && !form.events?.length) errors.events = message('eventsRequired')
  return errors
}

export function buildChannelPayload(form, { channelId = '', t, storedSecrets } = {}) {
  const errors = validateChannelForm(form, { t, storedSecrets })
  const [first] = Object.values(errors)
  if (first) return { error: first.error || first, payload: null }

  const payload = {
    name: String(form.name || '').trim(),
    type: form.type,
    enabled: Boolean(form.enabled),
    cooldown_seconds: Number(form.cooldown_seconds),
    events: form.receiveAllEvents ? [] : [...(form.events || [])],
    config: {},
    secrets: {}
  }

  if (channelId) {
    payload.channel_id = channelId
  }

  const allowedClear = new Set(CLEARABLE_SECRET_FIELDS[form.type] || [])
  const clearSecrets = (form.clear_secrets || []).filter((field) => allowedClear.has(field))

  if (form.type === 'webhook') {
    const { headers } = validateWebhookHeaders(form.webhook.headers, t)
    const preset = WEBHOOK_PRESETS.includes(form.webhook.preset) ? form.webhook.preset : 'generic'
    payload.config = {
      url: String(form.webhook.url || '').trim(),
      method: form.webhook.method || 'POST',
      preset
    }
    if (headers && Object.keys(headers).length > 0) {
      payload.config.headers = headers
    }
    if (String(form.secrets.secret || '').trim()) {
      payload.secrets.secret = String(form.secrets.secret).trim()
    }
    if (String(form.secrets.bearer_token || '').trim()) {
      payload.secrets.bearer_token = String(form.secrets.bearer_token).trim()
    }
  } else if (form.type === 'telegram') {
    const { value: threadId } = validateTelegramThreadId(form.telegram.message_thread_id, t)
    const isManaged = form.telegram.credential_mode === 'managed'
    const botId = isManaged ? form.telegram.bot_id.trim() : ''
    const cfg = {
      chat_id: String(form.telegram.chat_id || '').trim(),
      parse_mode: form.telegram.parse_mode === 'plain' ? 'plain' : 'html',
      disable_notification: Boolean(form.telegram.disable_notification),
      mute_low_severity: Boolean(form.telegram.mute_low_severity),
      disable_web_page_preview: form.telegram.disable_web_page_preview !== false,
      inline_actions: isManaged ? Boolean(form.telegram.inline_actions) : false
    }
    if (isManaged) {
      cfg.bot_id = botId
    } else {
      cfg.api_base_url = String(form.telegram.api_base_url || '').trim() || 'https://api.telegram.org'
      if (String(form.secrets.bot_token || '').trim()) {
        payload.secrets.bot_token = String(form.secrets.bot_token).trim()
      }
    }
    if (threadId !== null) {
      cfg.message_thread_id = threadId
    }
    payload.config = cfg
  } else if (form.type === 'smtp') {
    payload.config = {
      host: String(form.smtp.host || '').trim(),
      port: Number(form.smtp.port),
      username: String(form.smtp.username || '').trim(),
      from: String(form.smtp.from || '').trim(),
      to: recipients(form.smtp.to),
      use_tls: Boolean(form.smtp.use_tls),
      starttls: Boolean(form.smtp.starttls)
    }
    if (String(form.secrets.password || '').trim()) {
      payload.secrets.password = String(form.secrets.password).trim()
    }
  } else if (form.type === 'bark') {
    payload.config = {
      server_url: String(form.bark.server_url || '').trim() || 'https://api.day.app',
      group: String(form.bark.group || '').trim() || 'NRE',
      sound: String(form.bark.sound || '').trim()
    }
    if (String(form.secrets.device_key || '').trim()) {
      payload.secrets.device_key = String(form.secrets.device_key).trim()
    }
  }

  const finalClear = clearSecrets.filter((field) => !payload.secrets[field])
  if (finalClear.length > 0) {
    payload.clear_secrets = finalClear
  }
  if (!Object.keys(payload.secrets).length) {
    delete payload.secrets
  }

  return { error: '', payload }
}

export function buildSafeTogglePayload(channel, nextEnabled) {
  const rawConfig = channel?.config && typeof channel.config === 'object'
    ? JSON.parse(JSON.stringify(channel.config))
    : {}
  return {
    name: channel.name,
    type: channel.type,
    enabled: nextEnabled,
    cooldown_seconds: Number(channel.cooldown_seconds) || 0,
    events: Array.isArray(channel.events) ? [...channel.events] : [],
    config: rawConfig
  }
}

// ---------------------------------------------------------------------------
// Configurable Alert Rules (R7 / R8)
// ---------------------------------------------------------------------------

export const RULE_RESOURCE_TRIGGERS = Object.freeze([
  'node.cpu_high',
  'node.memory_high',
  'node.disk_high'
])

export const RULE_RECOVERY_TRIGGERS = Object.freeze([
  'service.backend_unhealthy',
  'node.offline',
  'traffic.quota_blocked',
  'node.cpu_high',
  'node.memory_high',
  'node.disk_high'
])

export const RULE_DURATION_PRESETS = Object.freeze([0, 60, 120, 300, 600])
export const RULE_CERT_DAYS_PRESETS = Object.freeze([3, 7, 14, 30])
export const RULE_TRAFFIC_THRESHOLD_PRESETS = Object.freeze([70, 80, 85, 90])

export const RULE_QUIET_TIMEZONE_OPTIONS = Object.freeze([
  '',
  'Asia/Shanghai',
  'UTC',
  'Asia/Tokyo',
  'Asia/Singapore',
  'Europe/London',
  'America/New_York',
  'America/Los_Angeles'
])

export const ALERT_RULE_TEMPLATES = Object.freeze([
  {
    id: 'serviceUnhealthy',
    icon: 'i-ph-heartbeat',
    trigger_type: 'service.backend_unhealthy',
    severity: 'critical',
    condition: {},
    scope: { mode: 'all' },
    cooldown_seconds: 300,
    notify_recovery: true
  },
  {
    id: 'nodeOffline',
    icon: 'i-ph-plugs-connected',
    trigger_type: 'node.offline',
    severity: 'critical',
    condition: { duration_seconds: 120 },
    scope: { mode: 'all' },
    cooldown_seconds: 300,
    notify_recovery: true
  },
  {
    id: 'nodeResource',
    icon: 'i-ph-cpu',
    trigger_type: 'node.cpu_high',
    severity: 'warning',
    condition: { threshold_percent: 85, duration_seconds: 300, hysteresis_percent: 5 },
    scope: { mode: 'all' },
    cooldown_seconds: 600,
    notify_recovery: true
  },
  {
    id: 'certExpiring',
    icon: 'i-ph-certificate',
    trigger_type: 'cert.expiring',
    severity: 'warning',
    condition: { days_before_expiry: 14 },
    scope: { mode: 'all' },
    cooldown_seconds: 86400,
    notify_recovery: false
  },
  {
    id: 'trafficQuota',
    icon: 'i-ph-chart-line-up',
    trigger_type: 'traffic.quota_warning',
    severity: 'warning',
    condition: { threshold_percent: 85 },
    scope: { mode: 'all' },
    cooldown_seconds: 3600,
    notify_recovery: false
  }
])

const VALID_RULE_TRIGGER_SET = new Set(ALERT_RULE_TRIGGER_TYPES.map((item) => item.id))

export function isResourceTrigger(triggerType) {
  return RULE_RESOURCE_TRIGGERS.includes(String(triggerType || '').trim())
}

export function supportsRecoveryTrigger(triggerType) {
  return RULE_RECOVERY_TRIGGERS.includes(String(triggerType || '').trim())
}

export function severityTone(severity) {
  const s = String(severity || '').toLowerCase()
  if (s === 'critical') return 'danger'
  if (s === 'warning') return 'warning'
  return 'info'
}

export function formatDurationHuman(seconds, t = (key) => key) {
  const sec = Math.max(0, Math.floor(Number(seconds) || 0))
  if (sec <= 0) return t('settings.alerts.rules.durationImmediate')
  if (sec % 3600 === 0) return t('settings.alerts.rules.durationHours', { hours: sec / 3600 })
  if (sec % 60 === 0) return t('settings.alerts.rules.durationMinutes', { minutes: sec / 60 })
  return t('settings.alerts.rules.durationSeconds', { seconds: sec })
}

export function isValidHHMM(raw) {
  const value = String(raw || '').trim()
  if (!/^\d{2}:\d{2}$/.test(value)) return false
  const [h, m] = value.split(':').map(Number)
  return h >= 0 && h <= 23 && m >= 0 && m <= 59
}

export function createRuleFormState(
  rule = null,
  { template = null, clone = false, cloneSuffix = '', defaultChannelIds = [], defaultTimezone = '', t = (key) => key } = {}
) {
  const tpl = template
    ? (typeof template === 'string' ? ALERT_RULE_TEMPLATES.find((item) => item.id === template) : template)
    : null
  const source = rule || tpl || {}
  const triggerType = source.trigger_type || 'service.backend_unhealthy'
  const cond = source.condition && typeof source.condition === 'object' ? source.condition : {}
  const scope = source.scope && typeof source.scope === 'object' ? source.scope : { mode: 'all' }
  const quiet = source.quiet_hours && typeof source.quiet_hours === 'object' ? source.quiet_hours : {}

  const defaultName = rule?.name
    ? (clone ? `${rule.name}${cloneSuffix}` : rule.name)
    : (tpl ? t(`settings.alerts.rules.templates.${tpl.id}.defaultName`) : '')

  const cooldownSeconds = source.cooldown_seconds != null ? Number(source.cooldown_seconds) : 300
  const thresholdDefault = triggerType === 'traffic.quota_warning' ? 80 : 85
  const durationDefault = triggerType === 'node.offline' ? 120 : (isResourceTrigger(triggerType) ? 300 : 0)

  const channelIds = Array.isArray(rule?.channel_ids)
    ? [...rule.channel_ids]
    : [...(Array.isArray(defaultChannelIds) ? defaultChannelIds : [])]

  return {
    name: defaultName,
    description: rule?.description || '',
    enabled: rule ? rule.enabled !== false : true,
    trigger_type: triggerType,
    severity: ALERT_RULE_SEVERITIES.includes(source.severity) ? source.severity : 'warning',
    condition: {
      threshold_percent: cond.threshold_percent != null ? Number(cond.threshold_percent) : thresholdDefault,
      duration_seconds: cond.duration_seconds != null ? Number(cond.duration_seconds) : durationDefault,
      hysteresis_percent: cond.hysteresis_percent != null ? Number(cond.hysteresis_percent) : 5,
      days_before_expiry: cond.days_before_expiry != null ? Number(cond.days_before_expiry) : 14
    },
    scope: {
      mode: ['all', 'nodes', 'services', 'tags'].includes(scope.mode) ? scope.mode : 'all',
      node_ids: Array.isArray(scope.node_ids) ? [...scope.node_ids] : [],
      service_ids: Array.isArray(scope.service_ids) ? scope.service_ids.map(Number).filter((n) => Number.isInteger(n) && n > 0) : [],
      tags: Array.isArray(scope.tags) ? [...scope.tags] : []
    },
    channel_ids: channelIds,
    cooldown_seconds: cooldownSeconds,
    customCooldownMode: !COOLDOWN_PRESET_VALUES.includes(cooldownSeconds),
    notify_recovery: source.notify_recovery !== undefined ? Boolean(source.notify_recovery) : supportsRecoveryTrigger(triggerType),
    quiet_hours: {
      enabled: Boolean(quiet.enabled),
      start: quiet.start || '23:00',
      end: quiet.end || '07:00',
      timezone: quiet.timezone || defaultTimezone || '',
      days: Array.isArray(quiet.days) ? [...quiet.days] : []
    }
  }
}

export function applyRuleTemplate(form, templateId, { t = (key) => key } = {}) {
  const tpl = ALERT_RULE_TEMPLATES.find((item) => item.id === templateId)
  if (!tpl) return false
  form.name = t(`settings.alerts.rules.templates.${tpl.id}.defaultName`)
  form.trigger_type = tpl.trigger_type
  form.severity = tpl.severity
  form.cooldown_seconds = tpl.cooldown_seconds
  form.customCooldownMode = !COOLDOWN_PRESET_VALUES.includes(tpl.cooldown_seconds)
  form.notify_recovery = tpl.notify_recovery
  form.scope.mode = tpl.scope.mode || 'all'
  form.scope.node_ids = []
  form.scope.service_ids = []
  form.scope.tags = []
  if (tpl.condition.threshold_percent != null) {
    form.condition.threshold_percent = tpl.condition.threshold_percent
  }
  if (tpl.condition.duration_seconds != null) {
    form.condition.duration_seconds = tpl.condition.duration_seconds
  } else {
    form.condition.duration_seconds = 0
  }
  if (tpl.condition.hysteresis_percent != null) {
    form.condition.hysteresis_percent = tpl.condition.hysteresis_percent
  }
  if (tpl.condition.days_before_expiry != null) {
    form.condition.days_before_expiry = tpl.condition.days_before_expiry
  }
  return true
}

function validFloatRange(raw, min, max) {
  if (raw === '' || raw === null || raw === undefined) return false
  const num = Number(raw)
  return Number.isFinite(num) && num >= min && num <= max
}

export function validateRuleForm(form, { t = (key) => key } = {}) {
  const errors = {}
  const msg = (key) => t(`settings.alerts.rules.${key}`)

  const name = String(form?.name || '').trim()
  if (!name) errors.name = msg('errNameRequired')
  else if ([...name].length > 120) errors.name = msg('errNameTooLong')

  const desc = String(form?.description || '').trim()
  if ([...desc].length > 512) errors.description = msg('errDescTooLong')

  const trigger = String(form?.trigger_type || '').trim()
  if (!VALID_RULE_TRIGGER_SET.has(trigger)) errors.trigger_type = msg('errTriggerRequired')

  const cond = form?.condition || {}
  if (isResourceTrigger(trigger)) {
    if (!validFloatRange(cond.threshold_percent, 1, 100)) errors.threshold_percent = msg('errThresholdRange')
    if (!validInteger(cond.duration_seconds, 0, 86400)) errors.duration_seconds = msg('errDurationRange')
    if (!validFloatRange(cond.hysteresis_percent, 0, 20)) errors.hysteresis_percent = msg('errHysteresisRange')
  } else if (trigger === 'node.offline') {
    if (!validInteger(cond.duration_seconds, 0, 86400)) errors.duration_seconds = msg('errDurationRange')
  } else if (trigger === 'cert.expiring') {
    if (!validInteger(cond.days_before_expiry, 1, 365)) errors.days_before_expiry = msg('errCertDaysRange')
  } else if (trigger === 'traffic.quota_warning') {
    if (!validFloatRange(cond.threshold_percent, 1, 100)) errors.threshold_percent = msg('errThresholdRange')
  }

  const scope = form?.scope || { mode: 'all' }
  if (scope.mode === 'nodes' && !(scope.node_ids || []).length) {
    errors.scope = msg('errScopeNodesRequired')
  } else if (scope.mode === 'services' && !(scope.service_ids || []).length) {
    errors.scope = msg('errScopeServicesRequired')
  } else if (scope.mode === 'tags' && !(scope.tags || []).length) {
    errors.scope = msg('errScopeTagsRequired')
  }

  if (!Array.isArray(form?.channel_ids) || !form.channel_ids.filter(Boolean).length) {
    errors.channel_ids = msg('errChannelsRequired')
  }

  if (!validInteger(form?.cooldown_seconds, 0, 86400)) {
    errors.cooldown_seconds = msg('errCooldownRange')
  }

  const quiet = form?.quiet_hours || {}
  if (quiet.enabled) {
    if (!isValidHHMM(quiet.start) || !isValidHHMM(quiet.end)) {
      errors.quiet_hours = msg('errQuietHoursTime')
    } else if (String(quiet.start).trim() === String(quiet.end).trim()) {
      errors.quiet_hours = msg('errQuietHoursSame')
    }
  }

  return errors
}

export function buildRulePayload(form, { t = (key) => key } = {}) {
  const errors = validateRuleForm(form, { t })
  const [firstError] = Object.values(errors)
  if (firstError) return { error: firstError, errors, payload: null }

  const trigger = String(form.trigger_type).trim()
  const cond = {}
  if (isResourceTrigger(trigger)) {
    cond.threshold_percent = Number(form.condition.threshold_percent)
    cond.duration_seconds = Number(form.condition.duration_seconds)
    cond.hysteresis_percent = Number(form.condition.hysteresis_percent)
  } else if (trigger === 'node.offline') {
    cond.duration_seconds = Number(form.condition.duration_seconds)
  } else if (trigger === 'cert.expiring') {
    cond.days_before_expiry = Number(form.condition.days_before_expiry)
  } else if (trigger === 'traffic.quota_warning') {
    cond.threshold_percent = Number(form.condition.threshold_percent)
  }

  const scopeMode = form.scope?.mode || 'all'
  const scope = { mode: scopeMode }
  if (scopeMode === 'nodes') {
    scope.node_ids = [...new Set((form.scope.node_ids || []).map((id) => String(id).trim()).filter(Boolean))]
  } else if (scopeMode === 'services') {
    scope.service_ids = [...new Set((form.scope.service_ids || []).map(Number).filter((id) => Number.isInteger(id) && id > 0))]
  } else if (scopeMode === 'tags') {
    scope.tags = [...new Set((form.scope.tags || []).map((tag) => String(tag).trim()).filter(Boolean))]
  }

  const qh = form.quiet_hours || {}
  const quietHours = qh.enabled
    ? {
        enabled: true,
        start: String(qh.start).trim(),
        end: String(qh.end).trim(),
        ...(String(qh.timezone || '').trim() ? { timezone: String(qh.timezone).trim() } : {}),
        ...(Array.isArray(qh.days) && qh.days.length ? { days: [...new Set(qh.days.map(Number))].sort((a, b) => a - b) } : {})
      }
    : { enabled: false }

  const payload = {
    name: String(form.name).trim(),
    description: String(form.description || '').trim(),
    enabled: Boolean(form.enabled),
    trigger_type: trigger,
    condition: cond,
    scope,
    severity: ALERT_RULE_SEVERITIES.includes(form.severity) ? form.severity : 'warning',
    channel_ids: [...new Set((form.channel_ids || []).map((id) => String(id).trim()).filter(Boolean))],
    cooldown_seconds: Number(form.cooldown_seconds),
    notify_recovery: supportsRecoveryTrigger(trigger) ? Boolean(form.notify_recovery) : false,
    quiet_hours: quietHours
  }

  return { error: '', errors: {}, payload }
}

export function buildRuleTogglePayload(rule, nextEnabled) {
  return {
    name: rule.name,
    description: rule.description || '',
    enabled: Boolean(nextEnabled),
    trigger_type: rule.trigger_type,
    condition: rule.condition ? JSON.parse(JSON.stringify(rule.condition)) : {},
    scope: rule.scope ? JSON.parse(JSON.stringify(rule.scope)) : { mode: 'all' },
    severity: rule.severity || 'warning',
    channel_ids: Array.isArray(rule.channel_ids) ? [...rule.channel_ids] : [],
    cooldown_seconds: Number(rule.cooldown_seconds) || 0,
    notify_recovery: Boolean(rule.notify_recovery),
    quiet_hours: rule.quiet_hours ? JSON.parse(JSON.stringify(rule.quiet_hours)) : { enabled: false }
  }
}

export function formatRuleConditionSummary(ruleOrForm, t = (key) => key) {
  const trigger = String(ruleOrForm?.trigger_type || '').trim()
  const cond = ruleOrForm?.condition || {}
  if (isResourceTrigger(trigger)) {
    const metricKey = `settings.alerts.rules.metricNames.${trigger}`
    const metric = t(metricKey)
    const threshold = cond.threshold_percent != null && cond.threshold_percent !== '' ? Number(cond.threshold_percent) : 85
    const durationSec = Math.max(0, Number(cond.duration_seconds) || 0)
    const durationPart = durationSec > 0
      ? t('settings.alerts.rules.condResourceDuration', { duration: formatDurationHuman(durationSec, t) })
      : ''
    return t('settings.alerts.rules.condResource', { metric, threshold, duration: durationPart })
  }
  if (trigger === 'node.offline') {
    const durationSec = Math.max(0, Number(cond.duration_seconds) || 0)
    if (durationSec > 0) {
      return t('settings.alerts.rules.condOfflineGrace', { duration: formatDurationHuman(durationSec, t) })
    }
    return t('settings.alerts.rules.condOfflineImmediate')
  }
  if (trigger === 'cert.expiring') {
    const days = Number(cond.days_before_expiry) || 14
    return t('settings.alerts.rules.condCertDays', { days })
  }
  if (trigger === 'traffic.quota_warning') {
    const threshold = Number(cond.threshold_percent) || 80
    return t('settings.alerts.rules.condTrafficPercent', { threshold })
  }
  return eventLabel(trigger, t)
}

export function formatRuleScopeSummary(scope, { triggerType = '', t = (key) => key, nodeMap = null, serviceMap = null } = {}) {
  const mode = String(scope?.mode || 'all').trim().toLowerCase()
  if (mode === 'nodes') {
    const ids = Array.isArray(scope?.node_ids) ? scope.node_ids : []
    if (ids.length === 1 && nodeMap?.get(ids[0])) return nodeMap.get(ids[0])
    if (ids.length <= 2 && nodeMap) {
      const names = ids.map((id) => nodeMap.get(id)).filter(Boolean)
      if (names.length === ids.length && names.length > 0) return names.join(', ')
    }
    return t('settings.alerts.rules.scopeSummaryNodes', { count: ids.length })
  }
  if (mode === 'services') {
    const ids = Array.isArray(scope?.service_ids) ? scope.service_ids : []
    if (ids.length === 1 && serviceMap?.get(Number(ids[0]))) return serviceMap.get(Number(ids[0]))
    if (ids.length <= 2 && serviceMap) {
      const names = ids.map((id) => serviceMap.get(Number(id))).filter(Boolean)
      if (names.length === ids.length && names.length > 0) return names.join(', ')
    }
    return t('settings.alerts.rules.scopeSummaryServices', { count: ids.length })
  }
  if (mode === 'tags') {
    const tags = Array.isArray(scope?.tags) ? scope.tags : []
    return t('settings.alerts.rules.scopeSummaryTags', { tags: tags.join(', ') || '—' })
  }
  if (isResourceTrigger(triggerType) || triggerType === 'node.offline' || triggerType.startsWith('traffic.')) {
    return t('settings.alerts.rules.scopeSummaryAllNodes')
  }
  if (triggerType === 'service.backend_unhealthy' || triggerType === 'mcp.service_changed') {
    return t('settings.alerts.rules.scopeSummaryAllServices')
  }
  return t('settings.alerts.rules.scopeSummaryAll')
}

export function buildRuleNaturalSummary(ruleOrForm, { t = (key) => key, channels = [], nodeMap = null, serviceMap = null } = {}) {
  const trigger = String(ruleOrForm?.trigger_type || 'service.backend_unhealthy').trim()
  const cond = ruleOrForm?.condition || {}
  const scopeText = formatRuleScopeSummary(ruleOrForm?.scope, { triggerType: trigger, t, nodeMap, serviceMap })

  let conditionText = ''
  if (isResourceTrigger(trigger)) {
    const metric = t(`settings.alerts.rules.metricNames.${trigger}`)
    const threshold = cond.threshold_percent != null && cond.threshold_percent !== '' ? Number(cond.threshold_percent) : 85
    const durationSec = Math.max(0, Number(cond.duration_seconds) || 0)
    conditionText = durationSec > 0
      ? t('settings.alerts.rules.naturalConditionResource', { metric, threshold, duration: formatDurationHuman(durationSec, t) })
      : t('settings.alerts.rules.naturalConditionResourceImmediate', { metric, threshold })
  } else if (trigger === 'node.offline') {
    const durationSec = Math.max(0, Number(cond.duration_seconds) || 0)
    conditionText = durationSec > 0
      ? t('settings.alerts.rules.naturalConditionOfflineGrace', { duration: formatDurationHuman(durationSec, t) })
      : t('settings.alerts.rules.naturalConditionOfflineImmediate')
  } else if (trigger === 'cert.expiring') {
    conditionText = t('settings.alerts.rules.naturalConditionCert', { days: Number(cond.days_before_expiry) || 14 })
  } else if (trigger === 'traffic.quota_warning') {
    conditionText = t('settings.alerts.rules.naturalConditionTraffic', { threshold: Number(cond.threshold_percent) || 80 })
  } else {
    conditionText = t('settings.alerts.rules.naturalConditionEvent', { event: eventLabel(trigger, t) })
  }

  const severity = t(`settings.alerts.severity.${ALERT_RULE_SEVERITIES.includes(ruleOrForm?.severity) ? ruleOrForm.severity : 'warning'}`)
  const channelMap = new Map((channels || []).map((ch) => [ch.id, ch]))
  const selectedChannels = (ruleOrForm?.channel_ids || [])
    .filter(id => channelMap.get(id)?.enabled !== false)
    .map((id) => channelMap.get(id)?.name || id)
    .filter(Boolean)
  const channelsText = selectedChannels.length
    ? selectedChannels.join(', ')
    : t(ruleOrForm?.channel_ids?.length ? 'settings.alerts.rules.noEnabledChannel' : 'settings.alerts.rules.naturalNoChannel')

  const extras = [formatCooldown(ruleOrForm?.cooldown_seconds ?? 300, t)]
  if (supportsRecoveryTrigger(trigger)) {
    extras.push(ruleOrForm?.notify_recovery ? t('settings.alerts.rules.naturalRecoveryOn') : t('settings.alerts.rules.naturalRecoveryOff'))
  }
  const qh = ruleOrForm?.quiet_hours
  if (qh?.enabled && isValidHHMM(qh.start) && isValidHHMM(qh.end)) {
    extras.push(t('settings.alerts.rules.naturalQuiet', { start: qh.start, end: qh.end }))
  }

  return t('settings.alerts.rules.naturalTemplate', {
    scope: scopeText,
    condition: conditionText,
    severity,
    channels: channelsText,
    extras: extras.join(' · ')
  })
}
