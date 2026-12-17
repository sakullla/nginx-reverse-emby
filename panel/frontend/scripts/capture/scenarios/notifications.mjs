// Capture scenario: notification channels and delivery history.
import { L } from '../config.mjs'

function createAlertFixtureChannels() {
  return [
    {
      id: 'ch-webhook',
      name: 'Ops Webhook',
      type: 'webhook',
      enabled: true,
      cooldown_seconds: 300,
      has_secret: true,
      events: ['node.offline', 'node.recovered', 'cert.renewal_failed'],
      config: {
        url: 'https://hooks.ops.example.com/nre-alerts',
        headers: { 'X-Env': 'production' }
      }
    },
    {
      id: 'ch-telegram',
      name: 'SRE Telegram Group',
      type: 'telegram',
      enabled: true,
      cooldown_seconds: 60,
      has_secret: true,
      events: [],
      config: {
        chat_id: '-1001928374650',
        api_base: 'https://api.telegram.org'
      }
    },
    {
      id: 'ch-smtp',
      name: 'Ops Mail Relay',
      type: 'smtp',
      enabled: false,
      cooldown_seconds: 900,
      has_secret: true,
      events: ['traffic.quota_warning', 'traffic.quota_blocked', 'cert.expiring'],
      config: {
        host: 'smtp.example.com',
        port: 587,
        from: 'alerts@example.com',
        to: ['oncall@example.com'],
        tls: true
      }
    },
    {
      id: 'ch-bark',
      name: 'On-Call iPhone',
      type: 'bark',
      enabled: true,
      cooldown_seconds: 0,
      has_secret: true,
      events: ['pki.alert', 'node.offline'],
      config: {
        server: 'https://api.day.app',
        group: 'NRE'
      }
    }
  ]
}

function createAlertFixtureDeliveries() {
  return [
    {
      id: 'del-101',
      channel_id: 'ch-webhook',
      channel_name: 'Ops Webhook',
      channel_type: 'webhook',
      event_type: 'node.recovered',
      status: 'sent',
      attempts: 1,
      title: L('节点恢复在线: edge-hk-01', 'Node Recovered: edge-hk-01'),
      summary: L('边缘节点 edge-hk-01 已重新建立心跳连接，延迟 24ms', 'Edge node edge-hk-01 reconnected with 24ms heartbeat latency'),
      affected_services: [
        { id: 2, name: L('Jellyfin 平滑切换', 'Jellyfin Cutover'), kind: 'web', entry_agent_id: 'edge-hk-01' }
      ],
      created_at: '2026-12-16T09:42:10Z'
    },
    {
      id: 'del-102',
      channel_id: 'ch-webhook',
      channel_name: 'Ops Webhook',
      channel_type: 'webhook',
      event_type: 'cert.renewal_failed',
      status: 'failed',
      attempts: 3,
      title: L('证书续签失败: media.example.com', 'Certificate Renewal Failed: media.example.com'),
      summary: L('ACME DNS-01 校验超时，当前证书将于 9 天后到期', 'ACME DNS-01 challenge timed out; current certificate expires in 9 days'),
      affected_services: [
        { id: 1, name: L('Emby 家庭影院', 'Emby Media'), kind: 'web', entry_agent_id: 'local' }
      ],
      error_message: 'POST https://hooks.ops.example.com/nre-alerts -> HTTP 502 Bad Gateway: upstream gateway timeout after 10000ms (attempt 3/3)',
      created_at: '2026-12-16T09:15:44Z'
    },
    {
      id: 'del-103',
      channel_id: 'ch-telegram',
      channel_name: 'SRE Telegram Group',
      channel_type: 'telegram',
      event_type: 'traffic.quota_warning',
      status: 'sent',
      attempts: 1,
      title: L('流量配额预警: edge-1', 'Traffic Quota Warning: edge-1'),
      summary: L('节点 edge-1 本周期流量已达月度配额 85.4% (1.71 TiB / 2.00 TiB)', 'Node edge-1 reached 85.4% of monthly quota (1.71 TiB / 2.00 TiB)'),
      affected_services: [
        { id: 1, name: L('Emby 家庭影院', 'Emby Media'), kind: 'web', entry_agent_id: 'edge-1' },
        { id: 5, name: L('Minecraft 服务器', 'Minecraft Server'), kind: 'port', entry_agent_id: 'edge-1' }
      ],
      created_at: '2026-12-16T08:05:19Z'
    },
    {
      id: 'del-104',
      channel_id: 'ch-bark',
      channel_name: 'On-Call iPhone',
      channel_type: 'bark',
      event_type: 'node.offline',
      status: 'sent',
      attempts: 1,
      title: L('节点离线告警: us-west-02', 'Node Offline Alert: us-west-02'),
      summary: L('节点 us-west-02 连续 3 次心跳超时，当前标记为离线', 'Node us-west-02 missed 3 consecutive heartbeats and is marked offline'),
      affected_services: [
        { id: 5, name: L('Minecraft 服务器', 'Minecraft Server'), kind: 'port', entry_agent_id: 'us-west-02' }
      ],
      created_at: '2026-12-16T07:30:02Z'
    }
  ]
}

export function createFixtureState() {
  return { alertChannels: createAlertFixtureChannels(), alertDeliveries: createAlertFixtureDeliveries() }
}

export function handleApi({ route, request, url, pathname, method, state, json }) {
  if (pathname === '/alerts/channels' && method === 'GET') return json(route, { channels: state.alertChannels })
  if (pathname === '/alerts/channels' && method === 'POST') {
    const payload = request.postDataJSON() || {}
    const created = {
      id: `ch-${state.alertChannels.length + 1}`,
      name: payload.name || 'New Channel',
      type: payload.type || 'webhook',
      enabled: payload.enabled !== false,
      cooldown_seconds: Number(payload.cooldown_seconds || 0),
      has_secret: Boolean(payload.secrets && Object.keys(payload.secrets).length),
      events: Array.isArray(payload.events) ? payload.events : [],
      config: payload.config || {}
    }
    state.alertChannels.push(created)
    return json(route, { channel: created }, 201)
  }
  const alertChannelMatch = pathname.match(/^\/alerts\/channels\/([^/]+)$/)
  if (alertChannelMatch && method === 'PUT') {
    const id = decodeURIComponent(alertChannelMatch[1])
    const payload = request.postDataJSON() || {}
    const idx = state.alertChannels.findIndex((item) => item.id === id)
    if (idx !== -1) {
      state.alertChannels[idx] = { ...state.alertChannels[idx], ...payload, id }
      return json(route, { channel: state.alertChannels[idx] })
    }
    return json(route, { channel: { ...payload, id } })
  }
  if (alertChannelMatch && method === 'DELETE') {
    const id = decodeURIComponent(alertChannelMatch[1])
    state.alertChannels = state.alertChannels.filter((item) => item.id !== id)
    return json(route, { ok: true })
  }
  const alertTestMatch = pathname.match(/^\/alerts\/channels\/([^/]+)\/test$/)
  if (alertTestMatch && method === 'POST') {
    const id = decodeURIComponent(alertTestMatch[1])
    const ch = state.alertChannels.find((item) => item.id === id)
    const delivery = {
      id: `del-test-${Date.now()}`,
      channel_id: id,
      channel_name: ch?.name || id,
      channel_type: ch?.type || 'webhook',
      event_type: 'test',
      status: 'sent',
      attempts: 1,
      title: L('测试告警通知', 'Test Alert Notification'),
      summary: L('测试通知发送成功', 'Test notification delivered successfully'),
      created_at: new Date().toISOString()
    }
    state.alertDeliveries.unshift(delivery)
    return json(route, { delivery })
  }
  if (pathname === '/alerts/deliveries' && method === 'GET') {
    const statusFilter = (url.searchParams.get('status') || '').trim()
    const channelFilter = (url.searchParams.get('channel_id') || '').trim()
    const eventFilter = (url.searchParams.get('event_type') || '').trim()
    const deliveries = state.alertDeliveries.filter((item) => {
      if (statusFilter && item.status !== statusFilter) return false
      if (channelFilter && item.channel_id !== channelFilter) return false
      if (eventFilter && item.event_type !== eventFilter) return false
      return true
    })
    return json(route, { deliveries })
  }
  if (pathname === '/alerts/deliveries' && method === 'DELETE') {
    const deleted = state.alertDeliveries.length
    state.alertDeliveries = []
    return json(route, { ok: true, deleted })
  }
  return undefined
}

export const steps = [
  {
    name: 'notifications',
    order: 400,
    async run({ page, L, capture, open, closeDialog }) {
      await open('/notifications', L('通知中心', 'Notification Center'))
      await page.locator('[data-testid="alert-channel-card"]').first().waitFor({ timeout: 8000 })
      await capture('notifications')
      await page.locator('[data-testid="alert-create-btn"]').click()
      await page.locator('[data-testid="alert-channel-drawer"]').waitFor({ timeout: 4000 })
      await capture('notifications-create')
      await closeDialog()
      await page.locator('[data-testid="alert-delivery-row"]').nth(1).click()
      await page.locator('[data-testid="delivery-detail-drawer"]').waitFor({ timeout: 4000 })
      await capture('notifications-delivery-detail')
      await closeDialog()
    }
  }
]
