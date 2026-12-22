import { api } from './client'
import { normalizeAlertDelivery } from './serviceReferences.js'

export const ALERT_CHANNEL_TYPES = [
  { id: 'webhook', label: 'Webhook' },
  { id: 'telegram', label: 'Telegram' },
  { id: 'smtp', label: 'SMTP 邮件' },
  { id: 'bark', label: 'Bark 推送' }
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
  { id: 'pki.alert', label: '内部 PKI 异常' }
]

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
  return res.data?.delivery
}

export async function fetchAlertDeliveries(params = {}) {
  const query = {}
  if (params.channel_id) query.channel_id = params.channel_id
  if (params.event_type) query.event_type = params.event_type
  if (params.status) query.status = params.status
  if (params.limit) query.limit = params.limit
  const res = await api.get('/alerts/deliveries', { params: query })
  // Node, traffic and certificate events carry affected_services.
  return Array.isArray(res.data?.deliveries) ? res.data.deliveries.map(normalizeAlertDelivery) : []
}

export async function clearAlertDeliveries() {
  const res = await api.delete('/alerts/deliveries')
  return {
    ok: Boolean(res.data?.ok),
    deleted: Number(res.data?.deleted || 0)
  }
}
