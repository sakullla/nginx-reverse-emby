import { api } from './client'
import { normalizeAlertDelivery } from './serviceReferences.js'

export const ALERT_CHANNEL_TYPES = [
  { id: 'webhook', label: 'Webhook' },
  { id: 'telegram', label: 'Telegram' },
  { id: 'smtp', label: 'SMTP 邮件' },
  { id: 'bark', label: 'Bark 推送' }
]

export const WEBHOOK_PRESETS = [
  'generic',
  'feishu',
  'dingtalk',
  'wecom',
  'discord',
  'slack',
  'ntfy'
]

export const ALERT_EVENT_TYPES = [
  { id: 'service.backend_unhealthy', label: '服务后端异常' },
  { id: 'service.backend_recovered', label: '服务后端恢复' },
  { id: 'node.offline', label: '节点离线' },
  { id: 'node.recovered', label: '节点恢复在线' },
  { id: 'traffic.quota_warning', label: '流量配额预警' },
  { id: 'traffic.quota_blocked', label: '流量超额阻断' },
  { id: 'traffic.quota_recovered', label: '流量阻断恢复' },
  { id: 'cert.expiring', label: '证书临期预警' },
  { id: 'cert.renewal_failed', label: '证书签发/续签失败' },
  { id: 'pki.alert', label: '内部 PKI 异常' },
  { id: 'mcp.service_changed', label: 'MCP 服务写变更' },
  { id: 'mcp.client_revoked', label: 'MCP 客户端撤销' },
  { id: 'mcp.client_rotated', label: 'MCP 客户端密钥轮换' }
]

export function normalizeAlertMute(raw) {
  if (!raw || typeof raw !== 'object') {
    return {
      active: false,
      muted_until: '',
      reason: '',
      remaining_seconds: 0,
      updated_at: ''
    }
  }
  return {
    active: Boolean(raw.active),
    muted_until: String(raw.muted_until || ''),
    reason: String(raw.reason || ''),
    remaining_seconds: Math.max(0, Number(raw.remaining_seconds || 0)),
    updated_at: String(raw.updated_at || '')
  }
}

export function extractDeliveriesPage(result, fallbackPage = 1, fallbackPageSize = 50) {
  if (Array.isArray(result)) {
    const meta = result.__pageMeta
    const total = Number.isFinite(Number(meta?.total)) ? Number(meta.total) : result.length
    const page = Number.isFinite(Number(meta?.page)) && Number(meta.page) > 0 ? Number(meta.page) : fallbackPage
    const pageSize = Number.isFinite(Number(meta?.page_size)) && Number(meta.page_size) > 0
      ? Number(meta.page_size)
      : fallbackPageSize
    const hasMore = typeof meta?.has_more === 'boolean' ? meta.has_more : page * pageSize < total
    return {
      deliveries: result,
      total,
      page,
      page_size: pageSize,
      has_more: hasMore
    }
  }
  if (result && typeof result === 'object') {
    const deliveries = Array.isArray(result.deliveries)
      ? result.deliveries.map(normalizeAlertDelivery)
      : []
    const total = Number.isFinite(Number(result.total)) ? Number(result.total) : deliveries.length
    const page = Number.isFinite(Number(result.page)) && Number(result.page) > 0 ? Number(result.page) : fallbackPage
    const pageSize = Number.isFinite(Number(result.page_size)) && Number(result.page_size) > 0
      ? Number(result.page_size)
      : fallbackPageSize
    const hasMore = typeof result.has_more === 'boolean' ? result.has_more : page * pageSize < total
    return {
      deliveries,
      total,
      page,
      page_size: pageSize,
      has_more: hasMore
    }
  }
  return {
    deliveries: [],
    total: 0,
    page: fallbackPage,
    page_size: fallbackPageSize,
    has_more: false
  }
}

export async function fetchAlertChannels() {
  const res = await api.get('/alerts/channels')
  return Array.isArray(res.data?.channels) ? res.data.channels : []
}

export async function createAlertChannel(payload) {
  const res = await api.post('/alerts/channels', payload)
  return res.data?.channel
}

export async function updateAlertChannel(id, payload) {
  const res = await api.put(`/alerts/channels/${encodeURIComponent(id)}`, payload)
  return res.data?.channel
}

export async function deleteAlertChannel(id) {
  await api.delete(`/alerts/channels/${encodeURIComponent(id)}`)
}

export async function testAlertChannel(id) {
  const res = await api.post(`/alerts/channels/${encodeURIComponent(id)}/test`, null, {
    timeout: 15000
  })
  return res.data?.delivery ? normalizeAlertDelivery(res.data.delivery) : res.data?.delivery
}

export async function testAlertChannelDraft(payload) {
  const res = await api.post('/alerts/channels/test', payload, {
    timeout: 15000
  })
  return res.data?.delivery ? normalizeAlertDelivery(res.data.delivery) : res.data?.delivery
}

export async function fetchAlertMute() {
  const res = await api.get('/alerts/mute')
  return normalizeAlertMute(res.data?.mute)
}

export async function updateAlertMute(payload) {
  const res = await api.put('/alerts/mute', payload)
  return normalizeAlertMute(res.data?.mute)
}

export async function clearAlertMute() {
  const res = await api.delete('/alerts/mute')
  return normalizeAlertMute(res.data?.mute)
}

function buildDeliveryQuery(params = {}) {
  const query = {}
  if (params.channel_id) query.channel_id = params.channel_id
  if (params.event_type) query.event_type = params.event_type
  if (params.status) query.status = params.status
  if (params.q && String(params.q).trim()) query.q = String(params.q).trim()
  if (params.from) query.from = params.from
  else if (params.since) query.from = params.since
  if (params.to) query.to = params.to
  else if (params.until) query.to = params.until
  if (params.service_id) query.service_id = params.service_id
  if (params.page) query.page = params.page
  if (params.page_size) query.page_size = params.page_size
  else if (params.limit) query.limit = params.limit
  return query
}

export async function fetchAlertDeliveries(params = {}) {
  const query = buildDeliveryQuery(params)
  const res = await api.get('/alerts/deliveries', { params: query })
  // Node, traffic and certificate events carry affected_services.
  const list = Array.isArray(res.data?.deliveries)
    ? res.data.deliveries.map(normalizeAlertDelivery)
    : []
  const page = Number.isFinite(Number(res.data?.page)) && Number(res.data.page) > 0
    ? Number(res.data.page)
    : Number(params.page || 1)
  const pageSize = Number.isFinite(Number(res.data?.page_size)) && Number(res.data.page_size) > 0
    ? Number(res.data.page_size)
    : Number(params.page_size || params.limit || 50)
  const total = Number.isFinite(Number(res.data?.total)) ? Number(res.data.total) : list.length
  const hasMore = typeof res.data?.has_more === 'boolean'
    ? res.data.has_more
    : page * pageSize < total
  Object.defineProperty(list, '__pageMeta', {
    value: { total, page, page_size: pageSize, has_more: hasMore },
    enumerable: false,
    configurable: true
  })
  return list
}

export async function fetchAlertDeliveriesPage(params = {}) {
  const list = await fetchAlertDeliveries(params)
  return extractDeliveriesPage(list, Number(params.page || 1), Number(params.page_size || params.limit || 50))
}

export async function retryAlertDelivery(id) {
  const res = await api.post(`/alerts/deliveries/${encodeURIComponent(id)}/retry`, null, {
    timeout: 15000
  })
  return res.data?.delivery ? normalizeAlertDelivery(res.data.delivery) : res.data?.delivery
}

export async function clearAlertDeliveries() {
  const res = await api.delete('/alerts/deliveries')
  return {
    ok: Boolean(res.data?.ok),
    deleted: Number(res.data?.deleted || 0)
  }
}
