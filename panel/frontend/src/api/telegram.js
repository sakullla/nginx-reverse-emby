import { api } from './client'

export const TELEGRAM_MODES = Object.freeze(['polling', 'webhook'])
export const TELEGRAM_ROLES = Object.freeze(['readonly', 'operator'])
export const TELEGRAM_CHAT_TYPES = Object.freeze(['private', 'group', 'supergroup'])

export const TELEGRAM_AUDIT_ACTIONS = Object.freeze([
  'telegram.bot.command',
  'telegram.bot.callback',
  'telegram.bot.confirm_prompted',
  'telegram.bot.confirm_executed',
  'telegram.bot.confirm_cancelled',
  'telegram.bot.confirm_denied',
  'telegram.bot.service_diagnosed',
  'telegram.bot.pairing_claimed',
  'telegram.bot.pairing_approved',
  'telegram.bot.pairing_rejected',
  'telegram.bot.pairing_denied',
  'telegram.bot.pairing_rate_limited',
  'telegram.bot.unauthorized',
  'telegram.bot.webhook_rejected'
])

export function normalizeTelegramOverview(raw, bots = []) {
  if (raw && typeof raw === 'object') {
    return {
      total_bots: Number(raw.total_bots ?? bots.length) || 0,
      running_bots: Number(raw.running_bots ?? 0) || 0,
      error_bots: Number(raw.error_bots ?? 0) || 0,
      total_bindings: Number(raw.total_bindings ?? 0) || 0,
      pending_pairings: Number(raw.pending_pairings ?? 0) || 0
    }
  }
  const list = Array.isArray(bots) ? bots : []
  return {
    total_bots: list.length,
    running_bots: list.filter((b) => b?.enabled && (b?.runtime?.state === 'running' || b?.runtime?.state === 'webhook_ready')).length,
    error_bots: list.filter((b) => b?.runtime?.state === 'error').length,
    total_bindings: list.reduce((sum, b) => sum + (Number(b?.binding_count) || 0), 0),
    pending_pairings: list.reduce((sum, b) => sum + (Number(b?.pending_pairings) || 0), 0)
  }
}

export async function fetchTelegramBots() {
  const res = await api.get('/telegram/bots')
  const bots = Array.isArray(res.data?.bots) ? res.data.bots : []
  return {
    bots,
    overview: normalizeTelegramOverview(res.data?.overview, bots)
  }
}

export async function fetchTelegramBot(id) {
  const res = await api.get(`/telegram/bots/${encodeURIComponent(id)}`)
  return res.data?.bot
}

export async function createTelegramBot(payload) {
  const res = await api.post('/telegram/bots', payload, { timeout: 20000 })
  return res.data?.bot
}

export async function updateTelegramBot(id, payload) {
  const res = await api.put(`/telegram/bots/${encodeURIComponent(id)}`, payload, { timeout: 20000 })
  return res.data?.bot
}

export async function toggleTelegramBot(id, enabled) {
  const body = typeof enabled === 'boolean' ? { enabled } : {}
  const res = await api.post(`/telegram/bots/${encodeURIComponent(id)}/toggle`, body, { timeout: 20000 })
  return res.data?.bot
}

export async function deleteTelegramBot(id, { force = false } = {}) {
  try {
    await api.delete(`/telegram/bots/${encodeURIComponent(id)}`, {
      params: force ? { force: 'true' } : undefined
    })
  } catch (err) {
    if (err?.response?.data?.channels && !err.channels) {
      err.channels = err.response.data.channels
    }
    throw err
  }
}

export async function verifyTelegramBotDraft(payload) {
  const res = await api.post('/telegram/bots/verify', payload, { timeout: 15000 })
  return res.data?.result
}

export async function testTelegramBot(id) {
  const res = await api.post(`/telegram/bots/${encodeURIComponent(id)}/test`, null, { timeout: 15000 })
  return res.data?.result
}

export async function syncTelegramBotCommands(id) {
  const res = await api.post(`/telegram/bots/${encodeURIComponent(id)}/sync-commands`, null, { timeout: 15000 })
  return res.data?.bot
}

export async function fetchTelegramBindings(botId) {
  const res = await api.get(`/telegram/bots/${encodeURIComponent(botId)}/bindings`)
  return Array.isArray(res.data?.bindings) ? res.data.bindings : []
}

export async function createTelegramBinding(botId, payload) {
  const res = await api.post(`/telegram/bots/${encodeURIComponent(botId)}/bindings`, payload)
  return res.data?.binding
}

export async function updateTelegramBinding(botId, bindingId, payload) {
  const res = await api.put(
    `/telegram/bots/${encodeURIComponent(botId)}/bindings/${encodeURIComponent(bindingId)}`,
    payload
  )
  return res.data?.binding
}

export async function deleteTelegramBinding(botId, bindingId) {
  await api.delete(
    `/telegram/bots/${encodeURIComponent(botId)}/bindings/${encodeURIComponent(bindingId)}`
  )
}

export async function fetchTelegramPairingCodes(botId) {
  const res = await api.get(`/telegram/bots/${encodeURIComponent(botId)}/pairing-codes`)
  return Array.isArray(res.data?.pairing_codes) ? res.data.pairing_codes : []
}

export async function createTelegramPairingCode(botId) {
  const res = await api.post(`/telegram/bots/${encodeURIComponent(botId)}/pairing-codes`)
  return res.data?.pairing_code
}

export async function approveTelegramPairingCode(botId, code, payload = {}) {
  const res = await api.post(
    `/telegram/bots/${encodeURIComponent(botId)}/pairing-codes/${encodeURIComponent(code)}/approve`,
    payload
  )
  return {
    binding: res.data?.binding,
    pairing_code: res.data?.pairing_code
  }
}

export async function rejectTelegramPairingCode(botId, code) {
  const res = await api.post(
    `/telegram/bots/${encodeURIComponent(botId)}/pairing-codes/${encodeURIComponent(code)}/reject`
  )
  return res.data?.pairing_code
}

export async function fetchTelegramAudit(params = {}) {
  const query = {}
  if (params.bot_id) query.bot_id = String(params.bot_id).trim()
  if (params.action) query.action = String(params.action).trim()
  if (params.result) query.result = String(params.result).trim()
  if (params.q && String(params.q).trim()) query.q = String(params.q).trim()
  if (params.since) query.since = params.since
  else if (params.from) query.since = params.from
  if (params.until) query.until = params.until
  else if (params.to) query.until = params.to
  if (params.page) query.page = Number(params.page)
  if (params.limit) query.limit = Number(params.limit)
  else if (params.page_size) query.limit = Number(params.page_size)

  const res = await api.get('/telegram/audit', { params: query })
  const events = Array.isArray(res.data?.events) ? res.data.events : []
  const page = Number(res.data?.page || params.page || 1)
  const limit = Number(res.data?.limit || params.limit || params.page_size || 20)
  const total = Number.isFinite(Number(res.data?.total)) ? Number(res.data.total) : events.length
  const totalPages = Number.isFinite(Number(res.data?.total_pages))
    ? Number(res.data.total_pages)
    : Math.max(1, Math.ceil(total / Math.max(1, limit)))
  return {
    events,
    total,
    page,
    limit,
    total_pages: totalPages,
    has_more: typeof res.data?.has_more === 'boolean' ? res.data.has_more : page < totalPages
  }
}
