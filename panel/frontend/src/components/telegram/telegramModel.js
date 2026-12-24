export const DEFAULT_TELEGRAM_API_BASE = 'https://api.telegram.org'

export const AUDIT_TIME_PRESETS = Object.freeze([
  { value: '', key: 'timeAll', ms: 0 },
  { value: '1h', key: 'time1h', ms: 3600 * 1000 },
  { value: '24h', key: 'time24h', ms: 24 * 3600 * 1000 },
  { value: '7d', key: 'time7d', ms: 7 * 24 * 3600 * 1000 }
])

export function runtimeStateTone(bot) {
  if (!bot?.enabled) return 'neutral'
  const state = String(bot?.runtime?.state || '').toLowerCase()
  if (state === 'running' || state === 'webhook_ready') return 'success'
  if (state === 'reconnecting') return 'warning'
  if (state === 'error') return 'danger'
  return 'neutral'
}

export function runtimeStateLabel(bot, t) {
  if (!bot?.enabled) return t('telegramCenter.states.stopped')
  const state = String(bot?.runtime?.state || 'stopped').toLowerCase()
  const key = `telegramCenter.states.${state}`
  const translated = t(key)
  return translated !== key ? translated : state
}

export function auditResultTone(result) {
  const normalized = String(result || '').toLowerCase()
  if (normalized === 'succeeded' || normalized === 'ok' || normalized === 'allowed') return 'success'
  if (normalized === 'denied' || normalized === 'rejected') return 'warning'
  if (normalized === 'failed' || normalized === 'error') return 'danger'
  return 'neutral'
}

export function auditActionLabel(action, t) {
  const key = `telegramCenter.audit.actions.${action}`
  const translated = t(key)
  return translated !== key ? translated : (action || '-')
}

export function auditResultLabel(result, t) {
  const normalized = String(result || '').toLowerCase()
  const key = `telegramCenter.audit.results.${normalized}`
  const translated = t(key)
  return translated !== key ? translated : (result || '-')
}

export function formatTelegramDateTime(raw, locale) {
  if (!raw) return '-'
  const date = new Date(raw)
  if (Number.isNaN(date.getTime())) return String(raw)
  return date.toLocaleString(locale)
}

export function computeAuditTimeBounds(rangeKey, nowMs = Date.now()) {
  const preset = AUDIT_TIME_PRESETS.find((item) => item.value === rangeKey)
  if (!preset || !preset.ms) return { since: '', until: '' }
  return {
    since: new Date(nowMs - preset.ms).toISOString(),
    until: ''
  }
}

export function isValidHttpsUrl(raw) {
  const trimmed = String(raw || '').trim()
  if (!trimmed) return false
  try {
    const parsed = new URL(trimmed)
    return parsed.protocol === 'https:' && Boolean(parsed.hostname)
  } catch {
    return false
  }
}

export function buildWebhookEndpointPreview(webhookBaseUrl, botId = '') {
  const base = String(webhookBaseUrl || '').trim().replace(/\/+$/, '')
  if (!base) return ''
  const idPart = String(botId || '').trim() || '<bot-id>'
  return `${base}/panel-api/telegram/webhook/${idPart}`
}

export function parseUserIdList(raw) {
  if (Array.isArray(raw)) {
    return [...new Set(raw.map((item) => String(item ?? '').trim()).filter(Boolean))]
  }
  return [
    ...new Set(
      String(raw || '')
        .split(/[\s,，]+/)
        .map((item) => item.trim())
        .filter(Boolean)
    )
  ]
}

export function createBotFormState(bot = null, { clone = false, cloneSuffix = '' } = {}) {
  const isClone = Boolean(bot && clone)
  return {
    name: bot?.name ? (isClone ? `${bot.name}${cloneSuffix}` : bot.name) : '',
    enabled: bot ? bot.enabled !== false : true,
    mode: bot?.mode === 'webhook' ? 'webhook' : 'polling',
    api_base_url: bot?.api_base_url || DEFAULT_TELEGRAM_API_BASE,
    webhook_base_url: bot?.webhook_base_url || '',
    unauthorized_reply: Boolean(bot?.unauthorized_reply),
    rotate_webhook_secret: false,
    secrets: {
      bot_token: '',
      webhook_secret: '',
      proxy_url: ''
    },
    clear_secrets: []
  }
}

export function buildBotPayload(form, { editingBot = null, t } = {}) {
  const translate = t || ((k) => k)
  const name = String(form.name || '').trim()
  if (!name) {
    return { error: translate('telegramCenter.drawer.nameRequired'), payload: null }
  }
  const token = String(form.secrets?.bot_token || '').trim()
  if (!editingBot && !token) {
    return { error: translate('telegramCenter.drawer.tokenRequired'), payload: null }
  }

  const mode = form.mode === 'webhook' ? 'webhook' : 'polling'
  const webhookBase = String(form.webhook_base_url || '').trim().replace(/\/+$/, '')
  if (mode === 'webhook' && !isValidHttpsUrl(webhookBase)) {
    return { error: translate('telegramCenter.drawer.webhookHttpsError'), payload: null }
  }

  const secrets = {}
  if (token) secrets.bot_token = token
  const webhookSecret = String(form.secrets?.webhook_secret || '').trim()
  if (mode === 'webhook' && webhookSecret) {
    secrets.webhook_secret = webhookSecret
  }
  const proxyUrl = String(form.secrets?.proxy_url || '').trim()
  if (proxyUrl) {
    secrets.proxy_url = proxyUrl
  }

  const clearSecrets = (form.clear_secrets || []).filter((field) => !secrets[field])

  const payload = {
    name,
    enabled: Boolean(form.enabled),
    mode,
    api_base_url: String(form.api_base_url || '').trim() || DEFAULT_TELEGRAM_API_BASE,
    webhook_base_url: mode === 'webhook' ? webhookBase : '',
    unauthorized_reply: Boolean(form.unauthorized_reply)
  }

  if (Object.keys(secrets).length > 0) {
    payload.secrets = secrets
  }
  if (clearSecrets.length > 0) {
    payload.clear_secrets = clearSecrets
  }
  if (editingBot && mode === 'webhook' && form.rotate_webhook_secret) {
    payload.rotate_webhook_secret = true
  }

  return { error: '', payload }
}

export function buildBotVerifyPayload(form, { editingBot = null, t } = {}) {
  const translate = t || ((k) => k)
  const token = String(form.secrets?.bot_token || '').trim()
  if (!editingBot && !token) {
    return { error: translate('telegramCenter.drawer.tokenRequired'), payload: null }
  }
  const secrets = {}
  if (token) secrets.bot_token = token
  const proxyUrl = String(form.secrets?.proxy_url || '').trim()
  if (proxyUrl) secrets.proxy_url = proxyUrl

  const clearSecrets = (form.clear_secrets || []).filter((field) => !secrets[field])
  const payload = {
    api_base_url: String(form.api_base_url || '').trim() || DEFAULT_TELEGRAM_API_BASE
  }
  if (editingBot?.id) {
    payload.bot_id = editingBot.id
  }
  if (Object.keys(secrets).length > 0) {
    payload.secrets = secrets
  }
  if (clearSecrets.length > 0) {
    payload.clear_secrets = clearSecrets
  }
  return { error: '', payload }
}

export function validOperators(users) {
  return users.length > 0 && users.every((id) => /^[1-9]\d{0,18}$/.test(id))
}

export function createBindingFormState(binding = null) {
  return {
    chat_id: binding?.chat_id || '',
    chat_type: binding?.chat_type || 'private',
    chat_title: binding?.chat_title || '',
    role: binding?.role === 'operator' ? 'operator' : 'readonly',
    allowed_user_ids: parseUserIdList(binding?.allowed_user_ids),
    pending: false,
    enabled: binding ? binding.enabled !== false : true
  }
}

export function buildBindingPayload(form, { t } = {}) {
  const translate = t || ((k) => k)
  const chatId = String(form.chat_id || '').trim()
  if (!(form.chat_type === 'private' ? /^[1-9]\d*$/ : /^-[1-9]\d*$/).test(chatId)) {
    return { error: translate('telegramCenter.bindings.chatIdRequired'), payload: null }
  }
  const users = form.chat_type !== 'private' ? parseUserIdList(form.allowed_user_ids) : []
  if (form.role === 'operator' && form.chat_type !== 'private' && !validOperators(users)) {
    return { error: translate('telegramCenter.bindings.usersRequired'), payload: null }
  }
  const payload = {
    chat_id: chatId,
    chat_type: form.chat_type || 'private',
    chat_title: String(form.chat_title || '').trim(),
    role: form.role === 'operator' ? 'operator' : 'readonly',
    allowed_user_ids: users,
    enabled: Boolean(form.enabled)
  }
  return { error: '', payload }
}

export function summarizeAuditMetadata(metadata) {
  if (!metadata || typeof metadata !== 'object') return ''
  const parts = []
  const priorityKeys = ['command', 'action', 'chat_id', 'chat_type', 'role', 'service_id', 'client_id', 'code', 'reason', 'duration_ms']
  const seen = new Set()
  for (const key of priorityKeys) {
    if (metadata[key] !== undefined && metadata[key] !== null && metadata[key] !== '') {
      parts.push(`${key}=${String(metadata[key])}`)
      seen.add(key)
    }
  }
  for (const [key, value] of Object.entries(metadata)) {
    if (seen.has(key) || value === undefined || value === null || value === '') continue
    if (parts.length >= 6) break
    const formatted = typeof value === 'object' ? JSON.stringify(value) : String(value)
    parts.push(`${key}=${formatted}`)
  }
  return parts.join(' · ')
}
