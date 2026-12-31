// Capture scenario: notification channels, global mute, webhook presets, and delivery history.
import { L } from '../config.mjs'

function createAlertFixtureChannels() {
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
        created_at: '2026-12-22T09:15:44Z'
      }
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
        parse_mode: 'HTML',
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
        created_at: '2026-12-23T08:05:19Z'
      }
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
      }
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
        agent_name: L('美西转发', 'US West Relay'),
        target_id: 'us-west-02',
        title: L('节点离线告警: us-west-02', 'Node Offline Alert: us-west-02'),
        created_at: '2026-12-22T07:30:02Z'
      }
    }
  ]
}

function createAlertFixtureRules() {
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
      firing_count: 1,
      last_triggered_at: '2026-12-23T09:12:00Z',
      created_at: '2026-12-10T08:00:00Z',
      updated_at: '2026-12-22T11:30:00Z'
    },
    {
      id: 'alr_node_cpu_high',
      name: L('节点 CPU 持续超过 85%', 'Node CPU Sustained > 85%'),
      description: L('避免短暂峰值误报，连续 5 分钟高负载后通知运维', 'Alerts after 5 minutes of sustained high CPU load'),
      enabled: true,
      trigger_type: 'node.cpu_high',
      condition: { threshold_percent: 85, duration_seconds: 300, hysteresis_percent: 5 },
      scope: { mode: 'all' },
      severity: 'warning',
      channel_ids: ['ch-telegram'],
      cooldown_seconds: 600,
      notify_recovery: true,
      quiet_hours: { enabled: true, start: '23:00', end: '07:00', timezone: 'Asia/Shanghai', days: [0, 6] },
      firing_count: 0,
      last_triggered_at: '2026-12-21T16:20:00Z',
      created_at: '2026-12-11T08:00:00Z',
      updated_at: '2026-12-21T16:20:00Z'
    },
    {
      id: 'alr_cert_expiring',
      name: L('证书提前 14 天到期预警', 'Certificate Expiring in 14 Days'),
      description: L('提前两周提醒即将到期的 HTTPS 证书', 'Warns two weeks ahead of HTTPS certificate expiry'),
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
      created_at: '2026-12-12T08:00:00Z',
      updated_at: '2026-12-20T09:00:00Z'
    }
  ]
}

function createAlertFixtureDeliveries() {
  return [
    {
      id: 101,
      channel_id: 'ch-webhook',
      channel_name: 'Ops Feishu Bot',
      channel_type: 'webhook',
      rule_id: 'alr_node_cpu_high',
      rule_name: L('节点 CPU 持续超过 85%', 'Node CPU Sustained > 85%'),
      event_type: 'node.recovered',
      agent_name: L('香港边缘节点', 'Hong Kong Edge'),
      target_id: 'edge-hk-01',
      severity: 'info',
      status: 'sent',
      attempts: 1,
      title: L('节点恢复在线: edge-hk-01', 'Node Recovered: edge-hk-01'),
      summary: L('边缘节点 edge-hk-01 已重新建立心跳连接，延迟 24ms', 'Edge node edge-hk-01 reconnected with 24ms heartbeat latency'),
      affected_services: [
        { id: 2, name: L('Jellyfin 平滑切换', 'Jellyfin Cutover'), kind: 'web', entry_agent_id: 'edge-hk-01' }
      ],
      occurred_at: '2026-12-22T09:42:10Z',
      created_at: '2026-12-22T09:42:10Z'
    },
    {
      id: 102,
      channel_id: 'ch-webhook',
      channel_name: 'Ops Feishu Bot',
      channel_type: 'webhook',
      event_type: 'cert.renewal_failed',
      target_id: 'media.example.com',
      severity: 'critical',
      status: 'failed',
      attempts: 3,
      title: L('证书续签失败: media.example.com', 'Certificate Renewal Failed: media.example.com'),
      summary: L('ACME DNS-01 校验超时，当前证书将于 9 天后到期', 'ACME DNS-01 challenge timed out; current certificate expires in 9 days'),
      affected_services: [
        { id: 1, name: L('Emby 家庭影院', 'Emby Media'), kind: 'web', entry_agent_id: 'local' }
      ],
      error_message: 'POST https://open.feishu.cn/open-apis/bot/v2/hook/... -> HTTP 502 Bad Gateway: upstream gateway timeout after 10000ms (attempt 3/3)',
      occurred_at: '2026-12-22T09:15:44Z',
      created_at: '2026-12-22T09:15:44Z'
    },
    {
      id: 103,
      channel_id: 'ch-telegram',
      channel_name: 'SRE Telegram Group',
      channel_type: 'telegram',
      event_type: 'mcp.service_changed',
      target_id: 'service:1',
      severity: 'info',
      status: 'sent',
      attempts: 1,
      title: L('MCP 服务写变更: Emby 家庭影院', 'MCP Service Changed: Emby Media'),
      summary: L('客户端 Claude Code Ops 调用 service_update 更新了服务 #1 的上游策略（已附带快捷运维按钮）', 'Client Claude Code Ops invoked service_update on service #1 (sent with quick action buttons)'),
      affected_services: [
        { id: 1, name: L('Emby 家庭影院', 'Emby Media'), kind: 'web', entry_agent_id: 'edge-1' }
      ],
      occurred_at: '2026-12-23T08:05:19Z',
      created_at: '2026-12-23T08:05:19Z'
    },
    {
      id: 104,
      channel_id: 'ch-bark',
      channel_name: 'On-Call iPhone',
      channel_type: 'bark',
      event_type: 'node.offline',
      agent_name: L('美西转发', 'US West Relay'),
      target_id: 'us-west-02',
      severity: 'critical',
      status: 'sent',
      attempts: 1,
      title: L('节点离线告警: us-west-02', 'Node Offline Alert: us-west-02'),
      summary: L('节点 us-west-02 连续 3 次心跳超时，当前标记为离线', 'Node us-west-02 missed 3 consecutive heartbeats and is marked offline'),
      affected_services: [
        { id: 5, name: L('Minecraft 服务器', 'Minecraft Server'), kind: 'port', entry_agent_id: 'us-west-02' }
      ],
      occurred_at: '2026-12-22T07:30:02Z',
      created_at: '2026-12-22T07:30:02Z'
    },
    {
      id: 105,
      channel_id: 'ch-webhook',
      channel_name: 'Ops Feishu Bot',
      channel_type: 'webhook',
      event_type: 'service.backend_unhealthy',
      agent_id: 'edge-1',
      target_id: 'service:1',
      severity: 'warning',
      status: 'suppressed',
      attempts: 0,
      title: L('服务后端异常: Emby 家庭影院', 'Service Backend Unhealthy: Emby Media'),
      summary: L('维护静默窗口生效中，已跳过外部推送并留痕', 'Skipped external delivery while global maintenance mute was active'),
      affected_services: [
        { id: 1, name: L('Emby 家庭影院', 'Emby Media'), kind: 'web', entry_agent_id: 'local' }
      ],
      occurred_at: '2026-12-22T06:45:00Z',
      created_at: '2026-12-22T06:45:00Z'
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

function currentMuteResponse(mute) {
  if (!mute?.active || !mute.muted_until) return emptyMute()
  const remaining = Math.max(0, Math.ceil((new Date(mute.muted_until).getTime() - Date.now()) / 1000))
  if (remaining <= 0) return emptyMute()
  return {
    active: true,
    muted_until: mute.muted_until,
    reason: mute.reason || '',
    remaining_seconds: remaining,
    updated_at: mute.updated_at || new Date().toISOString()
  }
}

export function createFixtureState() {
  return {
    alertRules: createAlertFixtureRules(),
    alertChannels: createAlertFixtureChannels(),
    alertDeliveries: createAlertFixtureDeliveries(),
    alertMute: emptyMute(),
    nextDeliveryId: 106
  }
}

export function handleApi({ route, request, url, pathname, method, state, json }) {
  if (pathname === '/alerts/rules' && method === 'GET') {
    return json(route, { ok: true, rules: state.alertRules })
  }
  if (pathname === '/alerts/rules' && method === 'POST') {
    const payload = request.postDataJSON() || {}
    const created = {
      id: `alr_${state.alertRules.length + 1}`,
      firing_count: 0,
      last_triggered_at: '',
      created_at: new Date().toISOString(),
      updated_at: new Date().toISOString(),
      ...payload
    }
    state.alertRules.unshift(created)
    return json(route, { ok: true, rule: created }, 201)
  }
  const alertRuleMatch = pathname.match(/^\/alerts\/rules\/([^/]+)$/)
  if (alertRuleMatch && method === 'GET') {
    const id = decodeURIComponent(alertRuleMatch[1])
    const found = state.alertRules.find((r) => r.id === id)
    if (!found) return json(route, { ok: false, message: 'rule not found' }, 404)
    return json(route, { ok: true, rule: found })
  }
  if (alertRuleMatch && method === 'PUT') {
    const id = decodeURIComponent(alertRuleMatch[1])
    const payload = request.postDataJSON() || {}
    const idx = state.alertRules.findIndex((r) => r.id === id)
    if (idx !== -1) {
      state.alertRules[idx] = { ...state.alertRules[idx], ...payload, id, updated_at: new Date().toISOString() }
      return json(route, { ok: true, rule: state.alertRules[idx] })
    }
    return json(route, { ok: true, rule: { ...payload, id } })
  }
  if (alertRuleMatch && method === 'DELETE') {
    const id = decodeURIComponent(alertRuleMatch[1])
    state.alertRules = state.alertRules.filter((r) => r.id !== id)
    return json(route, { ok: true })
  }
  const alertRuleTestMatch = pathname.match(/^\/alerts\/rules\/([^/]+)\/test$/)
  if (alertRuleTestMatch && method === 'POST') {
    const id = decodeURIComponent(alertRuleTestMatch[1])
    const rule = state.alertRules.find((r) => r.id === id)
    return json(route, {
      ok: true,
      rule_id: id,
      rule_name: rule?.name || id,
      deliveries: []
    })
  }
  if (pathname === '/alerts/mute' && method === 'GET') {
    return json(route, { ok: true, mute: currentMuteResponse(state.alertMute) })
  }
  if (pathname === '/alerts/mute' && method === 'PUT') {
    const payload = request.postDataJSON() || {}
    const now = Date.now()
    let untilMs = now + 3600 * 1000
    if (payload.muted_until) {
      const parsed = new Date(payload.muted_until).getTime()
      if (!Number.isNaN(parsed)) untilMs = parsed
    } else if (Number(payload.duration_seconds) > 0) {
      untilMs = now + Number(payload.duration_seconds) * 1000
    }
    state.alertMute = {
      active: true,
      muted_until: new Date(untilMs).toISOString(),
      reason: String(payload.reason || '').trim(),
      remaining_seconds: Math.max(0, Math.ceil((untilMs - now) / 1000)),
      updated_at: new Date(now).toISOString()
    }
    return json(route, { ok: true, mute: currentMuteResponse(state.alertMute) })
  }
  if (pathname === '/alerts/mute' && method === 'DELETE') {
    state.alertMute = emptyMute()
    return json(route, { ok: true, mute: emptyMute() })
  }
  if (pathname === '/alerts/channels' && method === 'GET') {
    return json(route, { ok: true, channels: state.alertChannels })
  }
  if (pathname === '/alerts/channels' && method === 'POST') {
    const payload = request.postDataJSON() || {}
    const secretFields = Object.keys(payload.secrets || {}).filter((k) => String(payload.secrets[k] || '').trim())
    const created = {
      id: `ch-${state.alertChannels.length + 1}`,
      name: payload.name || 'New Channel',
      type: payload.type || 'webhook',
      enabled: payload.enabled !== false,
      cooldown_seconds: Number(payload.cooldown_seconds || 0),
      has_secret: secretFields.length > 0,
      secret_fields: secretFields,
      events: Array.isArray(payload.events) ? payload.events : [],
      config: payload.config || {}
    }
    state.alertChannels.push(created)
    return json(route, { ok: true, channel: created }, 201)
  }
  if (pathname === '/alerts/channels/test' && method === 'POST') {
    const payload = request.postDataJSON() || {}
    const delivery = {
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
      created_at: new Date().toISOString()
    }
    return json(route, { ok: true, delivery })
  }
  const alertChannelMatch = pathname.match(/^\/alerts\/channels\/([^/]+)$/)
  if (alertChannelMatch && method === 'PUT') {
    const id = decodeURIComponent(alertChannelMatch[1])
    const payload = request.postDataJSON() || {}
    const idx = state.alertChannels.findIndex((item) => item.id === id)
    if (idx !== -1) {
      const existing = state.alertChannels[idx]
      const nextSecretFields = new Set(existing.secret_fields || [])
      for (const field of payload.clear_secrets || []) nextSecretFields.delete(field)
      for (const [field, value] of Object.entries(payload.secrets || {})) {
        if (String(value || '').trim()) nextSecretFields.add(field)
      }
      const secretFields = [...nextSecretFields]
      state.alertChannels[idx] = {
        ...existing,
        ...payload,
        id,
        secret_fields: secretFields,
        has_secret: secretFields.length > 0
      }
      return json(route, { ok: true, channel: state.alertChannels[idx] })
    }
    return json(route, { ok: true, channel: { ...payload, id } })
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
      id: state.nextDeliveryId++,
      channel_id: id,
      channel_name: ch?.name || id,
      channel_type: ch?.type || 'webhook',
      event_type: 'alert.test',
      severity: 'info',
      status: 'sent',
      attempts: 1,
      title: L('测试告警通知', 'Test Alert Notification'),
      summary: L('测试通知发送成功', 'Test notification delivered successfully'),
      created_at: new Date().toISOString()
    }
    state.alertDeliveries.unshift(delivery)
    if (ch) {
      ch.last_delivery = {
        id: delivery.id,
        status: delivery.status,
        event_type: delivery.event_type,
        title: delivery.title,
        created_at: delivery.created_at
      }
    }
    return json(route, { ok: true, delivery })
  }
  const retryMatch = pathname.match(/^\/alerts\/deliveries\/([^/]+)\/retry$/)
  if (retryMatch && method === 'POST') {
    const targetId = decodeURIComponent(retryMatch[1])
    const original = state.alertDeliveries.find((item) => String(item.id) === targetId)
    if (!original) return json(route, { ok: false, message: 'delivery not found' }, 404)
    const ch = state.alertChannels.find((item) => item.id === original.channel_id)
    if (!ch) return json(route, { ok: false, message: 'channel not found' }, 404)
    if (!ch.enabled) return json(route, { ok: false, message: 'channel is disabled' }, 409)
    const delivery = {
      ...original,
      retry_of_delivery_id: original.id,
      id: state.nextDeliveryId++,
      status: 'sent',
      attempts: 1,
      error_message: '',
      created_at: new Date().toISOString()
    }
    state.alertDeliveries.unshift(delivery)
    ch.last_delivery = {
      id: delivery.id,
      status: delivery.status,
      event_type: delivery.event_type,
      title: delivery.title,
      created_at: delivery.created_at
    }
    return json(route, { ok: true, delivery })
  }
  if (pathname === '/alerts/deliveries' && method === 'GET') {
    const statusFilter = (url.searchParams.get('status') || '').trim()
    const channelFilter = (url.searchParams.get('channel_id') || '').trim()
    const ruleFilter = (url.searchParams.get('rule_id') || '').trim()
    const eventFilter = (url.searchParams.get('event_type') || '').trim()
    const serviceFilter = (url.searchParams.get('service_id') || '').trim()
    const q = (url.searchParams.get('q') || '').trim().toLowerCase()
    const from = (url.searchParams.get('from') || url.searchParams.get('since') || '').trim()
    const to = (url.searchParams.get('to') || url.searchParams.get('until') || '').trim()
    const page = Math.max(1, Number(url.searchParams.get('page')) || 1)
    const pageSize = Math.min(200, Math.max(1, Number(url.searchParams.get('page_size') || url.searchParams.get('limit')) || 50))
    const matched = state.alertDeliveries.filter((item) => {
      if (statusFilter && item.status !== statusFilter) return false
      if (channelFilter && item.channel_id !== channelFilter) return false
      if (ruleFilter && item.rule_id !== ruleFilter) return false
      if (eventFilter && item.event_type !== eventFilter) return false
      if (serviceFilter && !(item.affected_services || []).some((svc) => String(svc.id) === serviceFilter)) return false
      if (from && item.created_at < from) return false
      if (to && item.created_at > to) return false
      if (q) {
        const hay = `${item.title || ''} ${item.summary || ''} ${item.target_id || ''} ${item.error_message || ''} ${item.channel_name || ''}`.toLowerCase()
        if (!hay.includes(q)) return false
      }
      return true
    })
    const start = (page - 1) * pageSize
    const deliveries = matched.slice(start, start + pageSize)
    return json(route, {
      ok: true,
      deliveries,
      total: matched.length,
      page,
      page_size: pageSize,
      has_more: start + deliveries.length < matched.length
    })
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
      await open('/notifications', L('告警中心', 'Alert Center'))
      const tabs = page.locator('[data-testid="alerts-view-switcher"]')
      // Default view: Alert Rules + KPI summary strip
      await page.locator('[data-testid="alert-rule-card"]').first().waitFor({ timeout: 8000 })
      await capture('notifications')

      // Create Alert Rule drawer with one-click resource threshold template & live natural language preview
      await page.locator('[data-testid="alert-create-btn"]').click()
      await page.locator('[data-testid="alert-rule-drawer"]').waitFor({ timeout: 4000 })
      await page.locator('[data-testid="rule-natural-preview"]').waitFor({ timeout: 4000 })
      await page.locator('[data-testid="rule-drawer-template"][data-template-id="nodeResource"]').click()
      await page.locator('[data-testid="rule-condition-resource"]').waitFor({ timeout: 4000 })
      await page.locator('[data-testid="rule-natural-preview"]').evaluate((el) => el.scrollIntoView({ block: 'start', behavior: 'instant' }))
      await capture('notifications-rule-create')
      await page.keyboard.press('Escape')
      const ruleDiscard = page.locator('[data-test="alert-rule-unsaved-confirm"] [data-test="confirm-dialog-confirm"]')
      if (await ruleDiscard.isVisible({ timeout: 1500 }).catch(() => false)) {
        await ruleDiscard.click()
      }
      await page.locator('[data-testid="alert-rule-drawer"]').waitFor({ state: 'hidden', timeout: 4000 })

      // Deliveries tab & failed delivery detail inspector drawer
      await tabs.locator('button[data-value="deliveries"]').click()
      await page.locator('[data-testid="alert-delivery-row"]').first().waitFor({ timeout: 8000 })
      await capture('notifications-deliveries')
      await page.locator('[data-testid="alert-delivery-row"].alert-delivery-row--failed').first().click()
      await page.locator('[data-testid="delivery-detail-drawer"]').waitFor({ timeout: 4000 })
      await capture('notifications-delivery-detail')
      await closeDialog()

      // Channels tab
      await tabs.locator('button[data-value="channels"]').click()
      await page.locator('[data-testid="alert-channel-card"]').first().waitFor({ timeout: 8000 })
      await capture('notifications-channels')
      await page.locator('[data-testid="alert-channel-health"]').first().click()
      await page.locator('[data-testid="delivery-detail-drawer"]').waitFor({ timeout: 4000 })
      await capture('notifications-channel-failure')
      await closeDialog()

      // Global temporary mute dialog & active mute banner
      await page.locator('[data-testid="alert-mute-btn"]').click()
      await page.locator('[data-testid="mute-confirm-btn"]').waitFor({ timeout: 4000 })
      await page.locator('[data-testid="mute-reason-input"] input').fill(
        L('边缘节点例行升级维护', 'Scheduled edge node upgrade maintenance')
      )
      await capture('notifications-mute-dialog')
      await page.locator('[data-testid="mute-confirm-btn"]').click()
      await page.locator('[data-testid="alert-mute-banner"]').waitFor({ timeout: 4000 })
      await capture('notifications-muted')
      await page.locator('[data-testid="alert-unmute-btn"]').click()
      await page.locator('[data-testid="alert-mute-banner"]').waitFor({ state: 'hidden', timeout: 4000 })

      // Create channel workbench drawer with Webhook robot preset
      await page.locator('[data-testid="alert-create-btn"]').click()
      await page.locator('[data-testid="alert-channel-drawer"]').waitFor({ timeout: 4000 })
      await page.locator('[data-testid="webhook-preset-card"][data-preset="feishu"]').click()
      await capture('notifications-create')

      // Switch to Telegram managed Bot mode + expand MCP event subscriptions
      await page.locator('[data-testid="channel-type-card"][data-channel-type="telegram"]').click()
      await page.locator('[data-testid="telegram-source-managed"]').waitFor({ timeout: 4000 })
      await page.locator('[data-testid="telegram-managed-bot-select"]').waitFor({ timeout: 4000 })
      const chatPicker = page.locator('[data-testid="alert-chat-picker"] button')
      await chatPicker.waitFor({ timeout: 4000 })
      await capture('notifications-create-telegram')
      await chatPicker.click()
      await page.locator('[role="listbox"] [role="option"]').first().click()
      await page.locator('[data-testid="alert-rules-toggle"]').click()
      const receiveAll = page.locator('[data-testid="alert-receive-all-toggle"] button[role="switch"]')
      if ((await receiveAll.getAttribute('aria-checked')) === 'true') {
        await receiveAll.click()
      }
      await page.locator('[data-testid="alert-event-group"]').last().waitFor({ timeout: 4000 })
      await capture('notifications-create-telegram-events')
      await page.keyboard.press('Escape')
      await page.locator('[data-test="alert-unsaved-confirm"] [data-test="confirm-dialog-confirm"]').click({ timeout: 4000 })
      await page.locator('[data-testid="alert-channel-drawer"]').waitFor({ state: 'hidden', timeout: 4000 })
    }
  }
]
