import { formatPanelDateTime } from '../../utils/panelDateTime'
import { redactText } from '../../utils/redactText'

export const DEFAULT_TELEGRAM_API_BASE = 'https://api.telegram.org'

export function botChatUrl(username) {
  return /^[a-z][a-z0-9_]{1,28}bot$/i.test(username || '') ? 'https://t.me/' + username : ''
}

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
  if (state === 'reconnecting' || state === 'stopped' || !state) return 'warning'
  if (state === 'error') return 'danger'
  return 'neutral'
}

export function runtimeStateLabel(bot, t) {
  if (!bot?.enabled) return t('telegramCenter.states.stopped')
  const state = String(bot?.runtime?.state || '').toLowerCase()
  if (!state) return t('telegramCenter.bots.unknown')
  if (state === 'stopped') return t('telegramCenter.bots.inactive')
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

function commandName(value) {
  const command = String(value || '').trim().split(/\s+/, 1)[0]
  return /^\/[a-z0-9_]{1,32}(?:@[a-z0-9_]{5,32})?$/i.test(command) ? command : ''
}

export function auditEventTitle(item, t) {
  const label = auditActionLabel(item.action, t)
  const metadata = item.metadata || {}
  if (item.action === 'telegram.bot.command') return commandName(metadata.command) || label
  const action = String(metadata.action || metadata.op || '').replace('.', '_')
  if (!['svc_diag', 'svc_retry', 'svc_enable', 'svc_disable', 'mute_set', 'mute_clear', 'mcp_revoke'].includes(action)) {
    return label
  }
  const operation = t('telegramCenter.audit.operations.' + action)
  return item.action === 'telegram.bot.confirm_executed' ? operation : operation + ' · ' + label
}

export function auditResultLabel(result, t) {
  const normalized = String(result || '').toLowerCase()
  if (['allowed', 'ok'].includes(normalized)) return t('telegramCenter.audit.results.succeeded')
  if (normalized === 'rejected') return t('telegramCenter.audit.results.denied')
  if (normalized === 'error') return t('telegramCenter.audit.results.failed')
  const key = `telegramCenter.audit.results.${normalized}`
  const translated = t(key)
  return translated !== key ? translated : (result || '-')
}

export function formatTelegramDateTime(raw) {
  return formatPanelDateTime(raw, '-')
}

// Credentials can occur inside Telegram API request paths as well as ordinary error fields.
export function telegramDiagnostic(message) {
  return redactText(message)
    .replace(/\b(bot)?\d{5,}:[\w-]{15,}/gi, '[REDACTED]')
    .replace(/(\/bind(?:@\w+)?\s+)\S+/gi, '$1[REDACTED]')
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
    return /^https:\/\/[^/]/i.test(trimmed) && Boolean(parsed.hostname) &&
      !parsed.username && !parsed.password && !trimmed.includes('?') && !trimmed.includes('#')
  } catch {
    return false
  }
}

export function isValidWebhookSecret(value) {
  const secret = String(value || '').trim()
  return !secret || /^[A-Za-z0-9_-]{16,256}$/.test(secret)
}

export function buildWebhookEndpointPreview(webhookBaseUrl, botId = '') {
  const base = String(webhookBaseUrl || '').trim().replace(/\/+$/, '')
  const idPart = String(botId || '').trim()
  if (!idPart || !isValidHttpsUrl(base)) return ''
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
    if (!isValidWebhookSecret(webhookSecret)) {
      return { error: translate('telegramCenter.drawer.webhookSecretHint'), payload: null }
    }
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
    binding_version: binding?.version || '',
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
    ...(form.binding_version ? { binding_version: form.binding_version } : {}),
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
  const keys = ['command', 'action', 'chat_id', 'chat_type', 'role', 'service_id', 'client_id', 'reason', 'duration_ms']
  for (const key of keys) {
    const value = metadata[key]
    if (value == null || value === '' || typeof value === 'object') continue
    const display = key === 'command' ? commandName(value) : value
    if (display === '') continue
    parts.push(key + '=' + telegramDiagnostic(display))
  }
  return parts.join(' · ')
}
