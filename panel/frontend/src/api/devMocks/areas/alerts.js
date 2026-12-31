// Area: Alert Center (rules, channels, deliveries, global mute) for DEV mode.
import { isDev, isEnglishLocale, sleep } from './_shared.js'
import { normalizeAlertDelivery } from '../../serviceReferences.js'

function L(zh, en) {
  return isEnglishLocale() ? en : zh
}

function clone(value) {
  return value == null ? value : JSON.parse(JSON.stringify(value))
}

function nowISO() {
  return new Date().toISOString()
}

function createInitialChannels() {
  return [
    {
      id: 'ch-webhook',
      name: 'Ops Feishu Bot',
      type: 'webhook',
      enabled: true,
      cooldown_seconds: 300,
      has_secret: true,
      secret_fields: ['secret'],
      events: ['node.offline', 'node.recovered', 'cert.renewal_failed'],
      config: {
        preset: 'feishu',
        url: 'https://open.feishu.cn/open-apis/bot/v2/hook/demo-ops-bot',
        method: 'POST',
        headers: { 'X-Env': 'production' }
      },
      last_delivery: {
        id: 102,
        status: 'failed',
        event_type: 'cert.renewal_failed',
        title: L('证书续签失败: media.example.com', 'Certificate Renewal Failed: media.example.com'),
        error_message: 'POST https://open.feishu.cn/open-apis/bot/v2/hook/... -> HTTP 502 Bad Gateway',
        occurred_at: '2026-12-22T09:15:00Z',
        created_at: '2026-12-22T09:15:44Z'
      },
      created_at: '2026-12-01T08:00:00Z',
      updated_at: '2026-12-20T10:00:00Z'
    },
    {
      id: 'ch-telegram',
      name: 'SRE Telegram Group',
      type: 'telegram',
      enabled: true,
      cooldown_seconds: 60,
      has_secret: false,
      secret_fields: [],
      events: ['service.backend_unhealthy', 'node.offline', 'mcp.service_changed', 'mcp.client_revoked'],
      config: {
        bot_id: 'tg-ops-main',
        chat_id: '-1001928374650',
        message_thread_id: 42,
        parse_mode: 'html',
        disable_notification: false,
        mute_low_severity: true,
        disable_web_page_preview: true,
        inline_actions: true
      },
      last_delivery: {
        id: 103,
        status: 'sent',
        event_type: 'mcp.service_changed',
        title: L('MCP 服务写变更: Emby 家庭影院', 'MCP Service Changed: Emby Media'),
        occurred_at: '2026-12-23T08:05:18Z',
        created_at: '2026-12-23T08:05:19Z'
      },
      created_at: '2026-12-02T08:00:00Z',
      updated_at: '2026-12-21T09:00:00Z'
    },
    {
      id: 'ch-smtp',
      name: 'Ops Mail Relay',
      type: 'smtp',
      enabled: false,
      cooldown_seconds: 900,
      has_secret: true,
      secret_fields: ['password'],
      events: ['traffic.quota_warning', 'traffic.quota_blocked', 'cert.expiring'],
      config: {
        host: 'smtp.example.com',
        port: 587,
        username: 'alerts@example.com',
        from: 'alerts@example.com',
        to: ['oncall@example.com'],
        use_tls: false,
        starttls: true
      },
      created_at: '2026-12-03T08:00:00Z',
      updated_at: '2026-12-19T12:00:00Z'
    },
    {
      id: 'ch-bark',
      name: 'On-Call iPhone',
      type: 'bark',
      enabled: true,
      cooldown_seconds: 0,
      has_secret: true,
      secret_fields: ['device_key'],
      events: ['pki.alert', 'node.offline'],
      config: {
        server_url: 'https://api.day.app',
        group: 'NRE',
        sound: 'alarm'
      },
      last_delivery: {
        id: 104,
        status: 'sent',
        event_type: 'node.offline',
        agent_name: L('边缘节点-02', 'Edge Node 02'),
        target_id: 'edge-2',
        title: L('节点离线告警: edge-2', 'Node Offline Alert: edge-2'),
        occurred_at: '2026-12-22T07:30:02Z',
        created_at: '2026-12-22T07:30:02Z'
      },
      created_at: '2026-12-04T08:00:00Z',
      updated_at: '2026-12-22T07:30:02Z'
    }
  ]
}

function createInitialRules() {
  return [
    {
      id: 'alr_service_unhealthy',
      name: L('核心服务后端异常告警', 'Core Service Backend Unhealthy'),
      description: L('监控所有公网发布服务的后端健康状态', 'Monitors backend health across all published services'),
      enabled: true,
      trigger_type: 'service.backend_unhealthy',
      condition: {},
      scope: { mode: 'all' },
      severity: 'critical',
      channel_ids: ['ch-webhook', 'ch-telegram'],
      cooldown_seconds: 300,
      notify_recovery: true,
      quiet_hours: { enabled: false },
      firing_count: 0,
      last_triggered_at: '2026-12-22T06:45:00Z',
      created_at: '2026-12-10T08:00:00Z',
      updated_at: '2026-12-22T11:30:00Z'
    },
    {
      id: 'alr_node_offline',
      name: L('边缘节点离线超 2 分钟', 'Edge Node Offline > 2 min'),
      description: L('过滤短暂抖动，持续离线 2 分钟后强提醒值班手机', 'Suppresses brief blips and pages on-call after 2 minutes offline'),
      enabled: true,
      trigger_type: 'node.offline',
      condition: { duration_seconds: 120 },
      scope: { mode: 'all' },
      severity: 'critical',
      channel_ids: ['ch-bark', 'ch-telegram'],
      cooldown_seconds: 300,
      notify_recovery: true,
      quiet_hours: { enabled: false },
      firing_count: 1,
      firing_targets: [{
        target_id: 'edge-2',
        agent_name: L('边缘节点-02', 'Edge Node 02'),
        fired_at: '2026-12-22T07:30:02Z',
        last_evaluated_at: '2026-12-23T09:12:00Z',
        affected_services: [
          { id: 5, name: L('Minecraft 服务器', 'Minecraft Server'), kind: 'port', entry_agent_id: 'local' }
        ]
      }],
      last_triggered_at: '2026-12-22T07:30:02Z',
      created_at: '2026-12-11T09:00:00Z',
      updated_at: '2026-12-21T16:00:00Z'
    },
    {
      id: 'alr_node_cpu',
      name: L('节点 CPU 持续高负载', 'Sustained High Node CPU'),
      description: L('CPU 连续 5 分钟超过 85% 时发出预警，低于 80% 自动恢复', 'Warns when CPU stays >= 85% for 5 minutes and resolves below 80%'),
      enabled: true,
      trigger_type: 'node.cpu_high',
      condition: {
        threshold_percent: 85,
        duration_seconds: 300,
        hysteresis_percent: 5
      },
      scope: { mode: 'nodes', node_ids: ['local', 'edge-1'] },
      severity: 'warning',
      channel_ids: ['ch-webhook'],
      cooldown_seconds: 600,
      notify_recovery: true,
      quiet_hours: {
        enabled: true,
        start: '23:00',
        end: '07:00',
        timezone: 'Asia/Shanghai',
        days: []
      },
      firing_count: 1,
      firing_targets: [{
        target_id: 'edge-1',
        agent_name: L('香港边缘节点', 'Hong Kong Edge'),
        fired_at: '2026-12-23T09:12:00Z',
        last_evaluated_at: '2026-12-23T09:13:00Z',
        affected_services: [
          { id: 1, name: L('Emby 家庭影院', 'Emby Media'), kind: 'web', entry_agent_id: 'local' }
        ]
      }],
      last_triggered_at: '2026-12-23T09:12:00Z',
      created_at: '2026-12-12T10:00:00Z',
      updated_at: '2026-12-22T08:45:00Z'
    },
    {
      id: 'alr_cert_expiring',
      name: L('HTTPS 证书提前 14 天预警', 'HTTPS Certificate Expiring (14d)'),
      description: L('证书剩余有效期不足 14 天时每日提醒', 'Daily reminder when certificates have fewer than 14 days left'),
      enabled: true,
      trigger_type: 'cert.expiring',
      condition: { days_before_expiry: 14 },
      scope: { mode: 'all' },
      severity: 'warning',
      channel_ids: ['ch-webhook'],
      cooldown_seconds: 86400,
      notify_recovery: false,
      quiet_hours: { enabled: false },
      firing_count: 0,
      last_triggered_at: '',
      created_at: '2026-12-13T11:00:00Z',
      updated_at: '2026-12-13T11:00:00Z'
    },
    {
      id: 'alr_traffic_quota',
      name: L('月度流量配额超 85% 预警', 'Monthly Traffic Quota > 85%'),
      description: L('按标签监控高流量节点月度配额水位', 'Monitors monthly traffic quota on tagged high-bandwidth nodes'),
      enabled: false,
      trigger_type: 'traffic.quota_warning',
      condition: { threshold_percent: 85 },
      scope: { mode: 'tags', tags: ['media', 'edge'] },
      severity: 'info',
      channel_ids: ['ch-smtp'],
      cooldown_seconds: 3600,
      notify_recovery: false,
      quiet_hours: { enabled: false },
      firing_count: 0,
      last_triggered_at: '',
      created_at: '2026-12-14T14:00:00Z',
      updated_at: '2026-12-18T14:00:00Z'
    }
  ]
}

function createInitialDeliveries() {
  return [
    {
      id: 106,
      channel_id: 'ch-webhook',
      channel_name: 'Ops Feishu Bot',
      channel_type: 'webhook',
      rule_id: 'alr_node_cpu',
      rule_name: L('节点 CPU 持续高负载', 'Sustained High Node CPU'),
      event_type: 'node.cpu_high',
      agent_name: L('香港边缘节点', 'Hong Kong Edge'),
      target_id: 'edge-1',
      severity: 'warning',
      status: 'sent',
      attempts: 1,
      title: L('节点 CPU 持续超阈值: 香港边缘节点 (91.4%)', 'High Node CPU: Hong Kong Edge (91.4%)'),
      summary: L('节点香港边缘节点 CPU 使用率连续 5 分钟高于 85%，当前 91.4%', 'Node Hong Kong Edge CPU remained above 85% for 5 minutes (current 91.4%)'),
      affected_services: [
        { id: 1, name: L('Emby 家庭影院', 'Emby Media'), kind: 'web', entry_agent_id: 'local' }
      ],
      occurred_at: '2026-12-23T09:12:00Z',
      created_at: '2026-12-23T09:12:03Z'
    },
    {
      id: 101,
      channel_id: 'ch-webhook',
      channel_name: 'Ops Feishu Bot',
      channel_type: 'webhook',
      rule_id: 'alr_node_offline',
      rule_name: L('边缘节点离线超 2 分钟', 'Edge Node Offline > 2 min'),
      event_type: 'node.recovered',
      agent_name: L('香港边缘节点', 'Hong Kong Edge'),
      target_id: 'edge-1',
      severity: 'info',
      status: 'sent',
      attempts: 1,
      title: L('节点恢复在线: edge-1', 'Node Recovered: edge-1'),
      summary: L('边缘节点 edge-1 已重新建立心跳连接，延迟 24ms', 'Edge node edge-1 reconnected with 24ms heartbeat latency'),
      affected_services: [
        { id: 2, name: L('Jellyfin 平滑切换', 'Jellyfin Cutover'), kind: 'web', entry_agent_id: 'edge-1' }
      ],
      occurred_at: '2026-12-22T09:42:00Z',
      created_at: '2026-12-22T09:42:10Z'
    },
    {
      id: 102,
      channel_id: 'ch-webhook',
      channel_name: 'Ops Feishu Bot',
      channel_type: 'webhook',
      rule_id: '',
      rule_name: '',
      event_type: 'cert.renewal_failed',
      target_id: '1',
      certificate_domain: 'media.example.com',
      severity: 'critical',
      status: 'failed',
      attempts: 3,
      title: L('证书续签失败: media.example.com', 'Certificate Renewal Failed: media.example.com'),
      summary: L('ACME DNS-01 校验超时，当前证书将于 9 天后到期', 'ACME DNS-01 challenge timed out; current certificate expires in 9 days'),
      affected_services: [
        { id: 1, name: L('Emby 家庭影院', 'Emby Media'), kind: 'web', entry_agent_id: 'local' }
      ],
      error_message: 'POST https://open.feishu.cn/open-apis/bot/v2/hook/... -> HTTP 502 Bad Gateway: upstream gateway timeout after 10000ms (attempt 3/3)',
      occurred_at: '2026-12-22T09:15:00Z',
      created_at: '2026-12-22T09:15:44Z'
    },
    {
      id: 103,
      channel_id: 'ch-telegram',
      channel_name: 'SRE Telegram Group',
      channel_type: 'telegram',
      rule_id: '',
      rule_name: '',
      event_type: 'mcp.service_changed',
      target_id: 'service:1',
      severity: 'info',
      status: 'sent',
      attempts: 1,
      title: L('MCP 服务写变更: Emby 家庭影院', 'MCP Service Changed: Emby Media'),
      summary: L('客户端 Claude Code Ops 调用 service_update 更新了服务 #1 的上游策略（已附带快捷运维按钮）', 'Client Claude Code Ops invoked service_update on service #1 (sent with quick action buttons)'),
      affected_services: [
        { id: 1, name: L('Emby 家庭影院', 'Emby Media'), kind: 'web', entry_agent_id: 'local' }
      ],
      occurred_at: '2026-12-23T08:05:18Z',
      created_at: '2026-12-23T08:05:19Z'
    },
    {
      id: 104,
      channel_id: 'ch-bark',
      channel_name: 'On-Call iPhone',
      channel_type: 'bark',
      rule_id: 'alr_node_offline',
      rule_name: L('边缘节点离线超 2 分钟', 'Edge Node Offline > 2 min'),
      event_type: 'node.offline',
      agent_name: L('边缘节点-02', 'Edge Node 02'),
      target_id: 'edge-2',
      severity: 'critical',
      status: 'sent',
      attempts: 1,
      title: L('节点离线告警: edge-2', 'Node Offline Alert: edge-2'),
      summary: L('节点 edge-2 连续 3 次心跳超时，当前标记为离线', 'Node edge-2 missed 3 consecutive heartbeats and is marked offline'),
      affected_services: [
        { id: 5, name: L('Minecraft 服务器', 'Minecraft Server'), kind: 'port', entry_agent_id: 'local' }
      ],
      occurred_at: '2026-12-22T07:30:02Z',
      created_at: '2026-12-22T07:30:02Z'
    },
    {
      id: 105,
      channel_id: 'ch-webhook',
      channel_name: 'Ops Feishu Bot',
      channel_type: 'webhook',
      rule_id: 'alr_service_unhealthy',
      rule_name: L('核心服务后端异常告警', 'Core Service Backend Unhealthy'),
      event_type: 'service.backend_unhealthy',
      target_id: '1',
      agent_id: 'edge-1',
      severity: 'warning',
      status: 'suppressed',
      attempts: 0,
      title: L('服务后端异常: Emby 家庭影院', 'Service Backend Unhealthy: Emby Media'),
      summary: L('维护静默窗口生效中，已跳过外部推送并留痕', 'Skipped external delivery while global maintenance mute was active'),
      affected_services: [
        { id: 1, name: L('Emby 家庭影院', 'Emby Media'), kind: 'web', entry_agent_id: 'local' }
      ],
      occurred_at: '2026-12-22T06:45:00Z',
      created_at: '2026-12-22T06:45:10Z'
    }
  ]
}

function emptyMute() {
  return {
    active: false,
    muted_until: '',
    reason: '',
    remaining_seconds: 0,
    updated_at: ''
  }
}

let stateLocale = null
let channelsState = []
let rulesState = []
let deliveriesState = []
let muteState = emptyMute()
let nextDeliveryId = 200
let nextChannelSeq = 10
let nextRuleSeq = 10

function ensureState() {
  const currentLocale = isEnglishLocale() ? 'en-US' : 'zh-CN'
  if (stateLocale === currentLocale && channelsState.length) return
  if (stateLocale === null) {
    stateLocale = currentLocale
    channelsState = createInitialChannels()
    rulesState = createInitialRules()
    deliveriesState = createInitialDeliveries()
    muteState = emptyMute()
  }
}

function currentMuteSnapshot() {
  if (!muteState?.active || !muteState.muted_until) return emptyMute()
  const remaining = Math.max(0, Math.ceil((new Date(muteState.muted_until).getTime() - Date.now()) / 1000))
  if (remaining <= 0) {
    muteState = emptyMute()
    return emptyMute()
  }
  return {
    active: true,
    muted_until: muteState.muted_until,
    reason: muteState.reason || '',
    remaining_seconds: remaining,
    updated_at: muteState.updated_at || nowISO()
  }
}

function createApiError(message, status = 400) {
  const err = new Error(message)
  err.status = status
  err.response = { status, data: { ok: false, message } }
  return err
}

export async function fetchAlertChannels() {
  ensureState()
  if (isDev) await sleep(60)
  return clone(channelsState)
}

export async function createAlertChannel(payload = {}) {
  ensureState()
  if (isDev) await sleep(80)
  const name = String(payload.name || '').trim()
  if (!name) throw createApiError('channel name is required', 400)
  const secretFields = Object.keys(payload.secrets || {}).filter((k) => String(payload.secrets[k] || '').trim())
  const now = nowISO()
  const created = {
    id: `ch-${++nextChannelSeq}`,
    name,
    type: payload.type || 'webhook',
    enabled: payload.enabled !== false,
    cooldown_seconds: Number(payload.cooldown_seconds || 0),
    has_secret: secretFields.length > 0,
    secret_fields: secretFields,
    events: Array.isArray(payload.events) ? [...payload.events] : [],
    config: clone(payload.config || {}),
    created_at: now,
    updated_at: now
  }
  channelsState.push(created)
  return clone(created)
}

export async function updateAlertChannel(id, payload = {}) {
  ensureState()
  if (isDev) await sleep(80)
  const idx = channelsState.findIndex((item) => item.id === id)
  if (idx === -1) throw createApiError('alert channel not found', 404)
  const existing = channelsState[idx]
  const nextSecretFields = new Set(existing.secret_fields || [])
  for (const field of payload.clear_secrets || []) nextSecretFields.delete(field)
  for (const [field, value] of Object.entries(payload.secrets || {})) {
    if (String(value || '').trim()) nextSecretFields.add(field)
  }
  const secretFields = [...nextSecretFields]
  const updated = {
    ...existing,
    name: String(payload.name ?? existing.name).trim(),
    enabled: payload.enabled === undefined ? existing.enabled : Boolean(payload.enabled),
    cooldown_seconds: payload.cooldown_seconds === undefined ? existing.cooldown_seconds : Number(payload.cooldown_seconds),
    events: Array.isArray(payload.events) ? [...payload.events] : existing.events,
    config: payload.config ? clone(payload.config) : existing.config,
    secret_fields: secretFields,
    has_secret: secretFields.length > 0,
    updated_at: nowISO()
  }
  channelsState[idx] = updated
  return clone(updated)
}

export async function deleteAlertChannel(id) {
  ensureState()
  if (isDev) await sleep(60)
  const idx = channelsState.findIndex((item) => item.id === id)
  if (idx === -1) throw createApiError('alert channel not found', 404)
  channelsState.splice(idx, 1)
}

export async function testAlertChannel(id) {
  ensureState()
  if (isDev) await sleep(120)
  const ch = channelsState.find((item) => item.id === id)
  if (!ch) throw createApiError('alert channel not found', 404)
  const delivery = {
    id: ++nextDeliveryId,
    channel_id: ch.id,
    channel_name: ch.name,
    channel_type: ch.type,
    rule_id: '',
    rule_name: '',
    event_type: 'alert.test',
    severity: 'info',
    status: 'sent',
    attempts: 1,
    title: L('测试告警通知', 'Test Alert Notification'),
    summary: L('测试通知发送成功', 'Test notification delivered successfully'),
    affected_services: [],
    occurred_at: nowISO(),
    created_at: nowISO()
  }
  deliveriesState.unshift(delivery)
  ch.last_delivery = {
    id: delivery.id,
    status: delivery.status,
    event_type: delivery.event_type,
    title: delivery.title,
    occurred_at: delivery.occurred_at,
    created_at: delivery.created_at
  }
  return normalizeAlertDelivery(clone(delivery))
}

export async function testAlertChannelDraft(payload = {}) {
  ensureState()
  if (isDev) await sleep(120)
  return normalizeAlertDelivery({
    id: 0,
    channel_id: payload.channel_id || '',
    channel_name: payload.name || L('草稿渠道', 'Draft Channel'),
    channel_type: payload.type || 'webhook',
    event_type: 'alert.test',
    severity: 'info',
    status: 'sent',
    attempts: 1,
    title: L('测试告警通知', 'Test Alert Notification'),
    summary: L('草稿配置连通性测试成功', 'Draft channel test delivered successfully'),
    affected_services: [],
    occurred_at: nowISO(),
    created_at: nowISO()
  })
}

export async function fetchAlertMute() {
  ensureState()
  if (isDev) await sleep(40)
  return currentMuteSnapshot()
}

export async function updateAlertMute(payload = {}) {
  ensureState()
  if (isDev) await sleep(60)
  const now = Date.now()
  let untilMs = now + 3600 * 1000
  if (payload.muted_until) {
    const parsed = new Date(payload.muted_until).getTime()
    if (!Number.isNaN(parsed)) untilMs = parsed
  } else if (Number(payload.duration_seconds) > 0) {
    untilMs = now + Number(payload.duration_seconds) * 1000
  }
  muteState = {
    active: true,
    muted_until: new Date(untilMs).toISOString(),
    reason: String(payload.reason || '').trim(),
    remaining_seconds: Math.max(0, Math.ceil((untilMs - now) / 1000)),
    updated_at: new Date(now).toISOString()
  }
  return currentMuteSnapshot()
}

export async function clearAlertMute() {
  ensureState()
  if (isDev) await sleep(50)
  muteState = emptyMute()
  return currentMuteSnapshot()
}

export async function fetchAlertDeliveries(params = {}) {
  ensureState()
  if (isDev) await sleep(60)
  const statusFilter = String(params.status || '').trim()
  const channelFilter = String(params.channel_id || '').trim()
  const ruleFilter = String(params.rule_id || '').trim()
  const eventFilter = String(params.event_type || '').trim()
  const serviceFilter = String(params.service_id || '').trim()
  const q = String(params.q || '').trim().toLowerCase()
  const from = String(params.from || params.since || '').trim()
  const to = String(params.to || params.until || '').trim()
  const page = Math.max(1, Number(params.page) || 1)
  const pageSize = Math.min(200, Math.max(1, Number(params.page_size || params.limit) || 50))

  const matched = deliveriesState.filter((item) => {
    if (statusFilter && item.status !== statusFilter) return false
    if (channelFilter && item.channel_id !== channelFilter) return false
    if (ruleFilter && item.rule_id !== ruleFilter) return false
    if (eventFilter && item.event_type !== eventFilter) return false
    if (serviceFilter && !(item.affected_services || []).some((svc) => String(svc.id) === serviceFilter)) return false
    if (from && item.created_at < from) return false
    if (to && item.created_at > to) return false
    if (q) {
      const hay = `${item.title || ''} ${item.summary || ''} ${item.target_id || ''} ${item.error_message || ''} ${item.channel_name || ''} ${item.rule_name || ''}`.toLowerCase()
      if (!hay.includes(q)) return false
    }
    return true
  })

  const start = (page - 1) * pageSize
  const slice = matched.slice(start, start + pageSize).map((item) => normalizeAlertDelivery(clone(item)))
  Object.defineProperty(slice, '__pageMeta', {
    value: {
      total: matched.length,
      page,
      page_size: pageSize,
      has_more: start + slice.length < matched.length
    },
    enumerable: false,
    configurable: true
  })
  return slice
}

export async function retryAlertDelivery(id) {
  ensureState()
  if (isDev) await sleep(100)
  const original = deliveriesState.find((item) => String(item.id) === String(id))
  if (!original) throw createApiError('alert delivery not found', 404)
  const ch = channelsState.find((item) => item.id === original.channel_id)
  if (!ch) throw createApiError('alert channel not found', 404)
  if (!ch.enabled) throw createApiError('alert channel is disabled', 409)
  const delivery = {
    ...clone(original),
    id: ++nextDeliveryId,
    retry_of_delivery_id: original.id,
    status: 'sent',
    attempts: 1,
    error_message: '',
    created_at: nowISO()
  }
  deliveriesState.unshift(delivery)
  ch.last_delivery = {
    id: delivery.id,
    status: delivery.status,
    event_type: delivery.event_type,
    title: delivery.title,
    occurred_at: delivery.occurred_at,
    retry_of_delivery_id: delivery.retry_of_delivery_id,
    created_at: delivery.created_at
  }
  return normalizeAlertDelivery(clone(delivery))
}

export async function clearAlertDeliveries() {
  ensureState()
  if (isDev) await sleep(60)
  const deleted = deliveriesState.length
  deliveriesState = []
  channelsState = channelsState.map((ch) => ({ ...ch, last_delivery: null }))
  return { ok: true, deleted }
}

function normalizeRuleScopePayload(scope) {
  const mode = String(scope?.mode || 'all').trim().toLowerCase()
  if (mode === 'nodes') {
    return { mode: 'nodes', node_ids: Array.isArray(scope.node_ids) ? [...new Set(scope.node_ids.map(String).filter(Boolean))] : [] }
  }
  if (mode === 'services') {
    return {
      mode: 'services',
      service_ids: Array.isArray(scope.service_ids)
        ? [...new Set(scope.service_ids.map((n) => Number(n)).filter((n) => Number.isInteger(n) && n > 0))]
        : []
    }
  }
  if (mode === 'tags') {
    return { mode: 'tags', tags: Array.isArray(scope.tags) ? [...new Set(scope.tags.map((s) => String(s).trim()).filter(Boolean))] : [] }
  }
  return { mode: 'all' }
}

function normalizeQuietHoursPayload(qh) {
  if (!qh || typeof qh !== 'object') return { enabled: false }
  return {
    enabled: Boolean(qh.enabled),
    start: String(qh.start || '').trim(),
    end: String(qh.end || '').trim(),
    timezone: String(qh.timezone || '').trim(),
    days: Array.isArray(qh.days) ? [...new Set(qh.days.map(Number).filter((d) => Number.isInteger(d) && d >= 0 && d <= 6))].sort((a, b) => a - b) : []
  }
}

export async function fetchAlertRules() {
  ensureState()
  if (isDev) await sleep(60)
  return clone(rulesState)
}

export async function fetchAlertRule(id) {
  ensureState()
  if (isDev) await sleep(40)
  const found = rulesState.find((item) => item.id === id)
  if (!found) throw createApiError('alert rule not found', 404)
  return clone(found)
}

export async function createAlertRule(payload = {}) {
  ensureState()
  if (isDev) await sleep(80)
  const name = String(payload.name || '').trim()
  if (!name) throw createApiError('alert rule name is required', 400)
  const channelIDs = Array.isArray(payload.channel_ids)
    ? [...new Set(payload.channel_ids.map((c) => String(c || '').trim()).filter(Boolean))]
    : []
  if (!channelIDs.length) throw createApiError('at least one channel_id is required', 400)
  const now = nowISO()
  const created = {
    id: `alr_dev_${++nextRuleSeq}`,
    name,
    description: String(payload.description || '').trim(),
    enabled: payload.enabled !== false,
    trigger_type: String(payload.trigger_type || 'service.backend_unhealthy').trim(),
    condition: clone(payload.condition || {}),
    scope: normalizeRuleScopePayload(payload.scope),
    severity: ['info', 'warning', 'critical'].includes(payload.severity) ? payload.severity : 'warning',
    channel_ids: channelIDs,
    cooldown_seconds: Number.isFinite(Number(payload.cooldown_seconds)) ? Math.max(0, Number(payload.cooldown_seconds)) : 300,
    notify_recovery: payload.notify_recovery !== false,
    quiet_hours: normalizeQuietHoursPayload(payload.quiet_hours),
    firing_count: 0,
    last_triggered_at: '',
    created_at: now,
    updated_at: now
  }
  rulesState.unshift(created)
  return clone(created)
}

export async function updateAlertRule(id, payload = {}) {
  ensureState()
  if (isDev) await sleep(80)
  const idx = rulesState.findIndex((item) => item.id === id)
  if (idx === -1) throw createApiError('alert rule not found', 404)
  const existing = rulesState[idx]
  const name = String(payload.name ?? existing.name).trim()
  if (!name) throw createApiError('alert rule name is required', 400)
  const channelIDs = Array.isArray(payload.channel_ids)
    ? [...new Set(payload.channel_ids.map((c) => String(c || '').trim()).filter(Boolean))]
    : existing.channel_ids
  if (!channelIDs.length) throw createApiError('at least one channel_id is required', 400)
  const nextEnabled = payload.enabled === undefined ? existing.enabled : Boolean(payload.enabled)
  const nextTrigger = String(payload.trigger_type || existing.trigger_type).trim()
  const resetState = !nextEnabled || nextTrigger !== existing.trigger_type
  const updated = {
    ...existing,
    name,
    description: payload.description === undefined ? existing.description : String(payload.description || '').trim(),
    enabled: nextEnabled,
    trigger_type: nextTrigger,
    condition: payload.condition ? clone(payload.condition) : existing.condition,
    scope: payload.scope ? normalizeRuleScopePayload(payload.scope) : existing.scope,
    severity: ['info', 'warning', 'critical'].includes(payload.severity) ? payload.severity : existing.severity,
    channel_ids: channelIDs,
    cooldown_seconds: payload.cooldown_seconds === undefined ? existing.cooldown_seconds : Math.max(0, Number(payload.cooldown_seconds)),
    notify_recovery: payload.notify_recovery === undefined ? existing.notify_recovery : Boolean(payload.notify_recovery),
    quiet_hours: payload.quiet_hours ? normalizeQuietHoursPayload(payload.quiet_hours) : existing.quiet_hours,
    firing_count: resetState ? 0 : existing.firing_count,
    updated_at: nowISO()
  }
  rulesState[idx] = updated
  return clone(updated)
}

export async function deleteAlertRule(id) {
  ensureState()
  if (isDev) await sleep(60)
  const idx = rulesState.findIndex((item) => item.id === id)
  if (idx === -1) throw createApiError('alert rule not found', 404)
  rulesState.splice(idx, 1)
}

export async function testAlertRule(id) {
  ensureState()
  if (isDev) await sleep(120)
  const rule = rulesState.find((item) => item.id === id)
  if (!rule) throw createApiError('alert rule not found', 404)
  const bound = (rule.channel_ids || [])
    .map((chId) => channelsState.find((ch) => ch.id === chId))
    .filter(Boolean)
  if (!bound.length) throw createApiError('alert channel not found', 404)
  const activeChannels = bound.filter((ch) => ch.enabled)
  if (!activeChannels.length) throw createApiError('alert channel is disabled', 409)

  const now = nowISO()
  const deliveries = activeChannels.map((ch) => {
    const delivery = {
      id: ++nextDeliveryId,
      channel_id: ch.id,
      channel_name: ch.name,
      channel_type: ch.type,
      rule_id: rule.id,
      rule_name: rule.name,
      event_type: 'alert.test',
      target_id: rule.id,
      severity: rule.severity,
      status: 'sent',
      attempts: 1,
      title: `${L('[测试]', '[Test]')} ${rule.name}`,
      summary: L(
        `这是一条来自报警规则「${rule.name}」（触发类型：${rule.trigger_type}）的试运行测试通知。`,
        `Dry-run test notification from alert rule "${rule.name}" (trigger: ${rule.trigger_type}).`
      ),
      affected_services: [],
      occurred_at: now,
      created_at: now
    }
    deliveriesState.unshift(delivery)
    ch.last_delivery = {
      id: delivery.id,
      status: delivery.status,
      event_type: delivery.event_type,
      title: delivery.title,
      occurred_at: delivery.occurred_at,
      created_at: delivery.created_at
    }
    return normalizeAlertDelivery(clone(delivery))
  })
  return {
    rule_id: rule.id,
    rule_name: rule.name,
    deliveries
  }
}

export function __resetAlertDevMocks() {
  stateLocale = null
  channelsState = []
  rulesState = []
  deliveriesState = []
  muteState = emptyMute()
  nextDeliveryId = 200
  nextChannelSeq = 10
  nextRuleSeq = 10
}
