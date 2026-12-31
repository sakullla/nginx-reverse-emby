import { api } from './client'
import { normalizeAlertDelivery, normalizeServiceReferences } from './serviceReferences.js'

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

// Legacy channel-level event subscriptions (kept aligned with backend validAlertEventTypes).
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

// Configurable alert rule trigger types (mirrors backend validAlertRuleTriggerTypes).
export const ALERT_RULE_TRIGGER_TYPES = [
  { id: 'node.cpu_high', category: 'resource', label: '节点 CPU 使用率过高' },
  { id: 'node.memory_high', category: 'resource', label: '节点内存使用率过高' },
  { id: 'node.disk_high', category: 'resource', label: '节点磁盘使用率过高' },
  { id: 'service.backend_unhealthy', category: 'event', label: '服务后端异常' },
  { id: 'node.offline', category: 'event', label: '节点离线' },
  { id: 'cert.expiring', category: 'event', label: '证书临期预警' },
  { id: 'cert.renewal_failed', category: 'event', label: '证书签发/续签失败' },
  { id: 'traffic.quota_warning', category: 'event', label: '流量配额预警' },
  { id: 'traffic.quota_blocked', category: 'event', label: '流量超额阻断' },
  { id: 'pki.alert', category: 'event', label: '内部 PKI 异常' },
  { id: 'mcp.service_changed', category: 'event', label: 'MCP 服务写变更' },
  { id: 'mcp.client_revoked', category: 'event', label: 'MCP 客户端撤销' },
  { id: 'mcp.client_rotated', category: 'event', label: 'MCP 客户端密钥轮换' }
]

// Full delivery event catalog including resource threshold & recovery events.
export const ALERT_DELIVERY_EVENT_TYPES = [
  ...ALERT_EVENT_TYPES,
  { id: 'node.cpu_high', label: '节点 CPU 使用率过高' },
  { id: 'node.cpu_recovered', label: '节点 CPU 使用率恢复' },
  { id: 'node.memory_high', label: '节点内存使用率过高' },
  { id: 'node.memory_recovered', label: '节点内存使用率恢复' },
  { id: 'node.disk_high', label: '节点磁盘使用率过高' },
  { id: 'node.disk_recovered', label: '节点磁盘使用率恢复' }
]

export const ALERT_RULE_SEVERITIES = ['info', 'warning', 'critical']
export const ALERT_RULE_SCOPE_MODES = ['all', 'nodes', 'services', 'tags']

async function devAlertMock() {
  if (import.meta.env.DEV && !import.meta.env.VITEST) {
    if (typeof window !== 'undefined' && window.__NRE_DISABLE_DEV_ALERT_MOCKS__) return null
    return import('./devMocks/areas/alerts.js')
  }
  return null
}

export function normalizeAlertRule(raw) {
  if (!raw || typeof raw !== 'object') return raw
  const scope = raw.scope && typeof raw.scope === 'object' ? raw.scope : { mode: 'all' }
  const mode = String(scope.mode || 'all').trim().toLowerCase() || 'all'
  const quiet = raw.quiet_hours && typeof raw.quiet_hours === 'object' ? raw.quiet_hours : {}
  const condition = raw.condition && typeof raw.condition === 'object' ? raw.condition : {}
  const count = typeof raw.firing_count === 'string' && /^\d+$/.test(raw.firing_count)
    ? Number(raw.firing_count) : raw.firing_count
  return {
    id: String(raw.id || ''),
    name: String(raw.name || ''),
    description: String(raw.description || ''),
    enabled: raw.enabled !== false,
    trigger_type: String(raw.trigger_type || ''),
    condition: { ...condition },
    scope: {
      mode,
      ...(Array.isArray(scope.node_ids) ? { node_ids: [...scope.node_ids] } : {}),
      ...(Array.isArray(scope.service_ids) ? { service_ids: [...scope.service_ids] } : {}),
      ...(Array.isArray(scope.tags) ? { tags: [...scope.tags] } : {})
    },
    severity: ALERT_RULE_SEVERITIES.includes(String(raw.severity || '').toLowerCase())
      ? String(raw.severity).toLowerCase()
      : 'warning',
    channel_ids: Array.isArray(raw.channel_ids) ? raw.channel_ids.map(String).filter(Boolean) : [],
    cooldown_seconds: Number.isFinite(Number(raw.cooldown_seconds)) ? Math.max(0, Number(raw.cooldown_seconds)) : 300,
    notify_recovery: raw.notify_recovery !== false,
    quiet_hours: {
      enabled: Boolean(quiet.enabled),
      start: String(quiet.start || ''),
      end: String(quiet.end || ''),
      timezone: String(quiet.timezone || ''),
      days: Array.isArray(quiet.days) ? quiet.days.map(Number).filter((d) => Number.isInteger(d) && d >= 0 && d <= 6) : []
    },
    firing_count: Number.isSafeInteger(count) && count >= 0 ? count : null,
    firing_targets: Array.isArray(raw.firing_targets)
      ? raw.firing_targets.filter(target => target?.target_id).map(target => ({
          target_id: String(target.target_id),
          fired_at: String(target.fired_at || ''),
          last_evaluated_at: String(target.last_evaluated_at || ''),
          agent_name: String(target.agent_name || ''),
          certificate_domain: String(target.certificate_domain || ''),
          ...(Array.isArray(target.affected_services)
            ? { affected_services: normalizeServiceReferences(target.affected_services) }
            : {})
        }))
      : [],
    last_triggered_at: String(raw.last_triggered_at || ''),
    created_at: String(raw.created_at || ''),
    updated_at: String(raw.updated_at || '')
  }
}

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
  const dev = await devAlertMock()
  if (dev) return dev.fetchAlertChannels()
  const res = await api.get('/alerts/channels')
  return Array.isArray(res.data?.channels) ? res.data.channels : []
}

export async function createAlertChannel(payload) {
  const dev = await devAlertMock()
  if (dev) return dev.createAlertChannel(payload)
  const res = await api.post('/alerts/channels', payload)
  return res.data?.channel
}

export async function updateAlertChannel(id, payload) {
  const dev = await devAlertMock()
  if (dev) return dev.updateAlertChannel(id, payload)
  const res = await api.put(`/alerts/channels/${encodeURIComponent(id)}`, payload)
  return res.data?.channel
}

export async function deleteAlertChannel(id) {
  const dev = await devAlertMock()
  if (dev) return dev.deleteAlertChannel(id)
  await api.delete(`/alerts/channels/${encodeURIComponent(id)}`)
}

export async function testAlertChannel(id) {
  const dev = await devAlertMock()
  if (dev) return dev.testAlertChannel(id)
  const res = await api.post(`/alerts/channels/${encodeURIComponent(id)}/test`, null, {
    timeout: 15000
  })
  return res.data?.delivery ? normalizeAlertDelivery(res.data.delivery) : res.data?.delivery
}

export async function testAlertChannelDraft(payload) {
  const dev = await devAlertMock()
  if (dev) return dev.testAlertChannelDraft(payload)
  const res = await api.post('/alerts/channels/test', payload, {
    timeout: 15000
  })
  return res.data?.delivery ? normalizeAlertDelivery(res.data.delivery) : res.data?.delivery
}

export async function fetchAlertRules() {
  const dev = await devAlertMock()
  if (dev) {
    const list = await dev.fetchAlertRules()
    return Array.isArray(list) ? list.map(normalizeAlertRule) : []
  }
  const res = await api.get('/alerts/rules')
  return Array.isArray(res.data?.rules) ? res.data.rules.map(normalizeAlertRule) : []
}

export async function fetchAlertRule(id) {
  const dev = await devAlertMock()
  if (dev) return normalizeAlertRule(await dev.fetchAlertRule(id))
  const res = await api.get(`/alerts/rules/${encodeURIComponent(id)}`)
  return res.data?.rule ? normalizeAlertRule(res.data.rule) : res.data?.rule
}

export async function createAlertRule(payload) {
  const dev = await devAlertMock()
  if (dev) return normalizeAlertRule(await dev.createAlertRule(payload))
  const res = await api.post('/alerts/rules', payload)
  return res.data?.rule ? normalizeAlertRule(res.data.rule) : res.data?.rule
}

export async function updateAlertRule(id, payload) {
  const dev = await devAlertMock()
  if (dev) return normalizeAlertRule(await dev.updateAlertRule(id, payload))
  const res = await api.put(`/alerts/rules/${encodeURIComponent(id)}`, payload)
  return res.data?.rule ? normalizeAlertRule(res.data.rule) : res.data?.rule
}

export async function deleteAlertRule(id) {
  const dev = await devAlertMock()
  if (dev) return dev.deleteAlertRule(id)
  await api.delete(`/alerts/rules/${encodeURIComponent(id)}`)
}

export async function testAlertRule(id) {
  const dev = await devAlertMock()
  if (dev) return dev.testAlertRule(id)
  const res = await api.post(`/alerts/rules/${encodeURIComponent(id)}/test`, null, {
    timeout: 15000
  })
  return {
    rule_id: String(res.data?.rule_id || id),
    rule_name: String(res.data?.rule_name || ''),
    deliveries: Array.isArray(res.data?.deliveries)
      ? res.data.deliveries.map(normalizeAlertDelivery)
      : []
  }
}

export async function fetchAlertMute() {
  const dev = await devAlertMock()
  if (dev) return normalizeAlertMute(await dev.fetchAlertMute())
  const res = await api.get('/alerts/mute')
  return normalizeAlertMute(res.data?.mute)
}

export async function updateAlertMute(payload) {
  const dev = await devAlertMock()
  if (dev) return normalizeAlertMute(await dev.updateAlertMute(payload))
  const res = await api.put('/alerts/mute', payload)
  return normalizeAlertMute(res.data?.mute)
}

export async function clearAlertMute() {
  const dev = await devAlertMock()
  if (dev) return normalizeAlertMute(await dev.clearAlertMute())
  const res = await api.delete('/alerts/mute')
  return normalizeAlertMute(res.data?.mute)
}

function buildDeliveryQuery(params = {}) {
  const query = {}
  if (params.channel_id) query.channel_id = params.channel_id
  if (params.rule_id) query.rule_id = params.rule_id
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
  const dev = await devAlertMock()
  if (dev) return dev.fetchAlertDeliveries(query)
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
  const dev = await devAlertMock()
  if (dev) return dev.retryAlertDelivery(id)
  const res = await api.post(`/alerts/deliveries/${encodeURIComponent(id)}/retry`, null, {
    timeout: 15000
  })
  return res.data?.delivery ? normalizeAlertDelivery(res.data.delivery) : res.data?.delivery
}

export async function clearAlertDeliveries() {
  const dev = await devAlertMock()
  if (dev) return dev.clearAlertDeliveries()
  const res = await api.delete('/alerts/deliveries')
  return {
    ok: Boolean(res.data?.ok),
    deleted: Number(res.data?.deleted || 0)
  }
}
