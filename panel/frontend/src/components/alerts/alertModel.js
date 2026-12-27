import { ALERT_CHANNEL_TYPES, ALERT_EVENT_TYPES, WEBHOOK_PRESETS } from '../../api/alerts'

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
  return val === 'channels' || val === 'deliveries' ? val : ''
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
  return localized !== key ? localized : (ALERT_EVENT_TYPES.find((e) => e.id === eventType)?.label || eventType)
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
  return item.title || eventLabel(item.event_type, t)
}

// Older summaries used "name (id)" for heartbeats and the bare ID for quotas.
// Replace complete IDs only, preserving e.g. "localhost" when the ID is "local".
export function deliveryMessage(item, text) {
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
  return 'danger'
}

export function deliveryStatusLabel(status, t) {
  if (status === 'sent') return t('common.succeeded')
  if (status === 'suppressed') return t('settings.alerts.statusSuppressed')
  return t('common.failed')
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
