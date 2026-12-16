/** Visual capture of the panel against the Vite dev server. Synthetic fixtures; never acceptance evidence. */
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { chromium } from 'playwright'

const frontendRoot = fileURLToPath(new URL('..', import.meta.url))
const outDir = process.env.NRE_CAPTURE_OUT
  ?? path.join(frontendRoot, 'docs', 'verification', 'ui')
const baseURL = (process.env.NRE_CAPTURE_URL ?? 'http://localhost:5173').replace(/\/$/, '')
const themes = (process.env.NRE_CAPTURE_THEMES ?? 'sakura-day,sakura-night').split(',').map((item) => item.trim()).filter(Boolean)
const widths = (process.env.NRE_CAPTURE_WIDTHS ?? '1360,900,390').split(',').map((item) => Number(item.trim())).filter((item) => item > 0)
const captureLocale = (process.env.NRE_CAPTURE_LOCALE ?? 'zh-CN').trim() || 'zh-CN'
const isEnglishLocale = captureLocale.toLowerCase().startsWith('en')
const L = (zh, en) => (isEnglishLocale ? en : zh)
const onlySteps = new Set(
  (process.env.NRE_CAPTURE_STEPS ?? '').split(',').map((item) => item.trim()).filter(Boolean)
)

fs.mkdirSync(outDir, { recursive: true })

const plugins = [
  {
    plugin_id: 'official.emby-helper',
    name: 'Emby 助手',
    version: '1.4.2',
    current_lifecycle: 'active',
    runtime_kind: 'rpc-service',
    active_source_kind: 'official',
    active_source_risk_label: '低'
  },
  {
    plugin_id: 'official.waf',
    name: '网站防火墙',
    version: '2.1.0',
    current_lifecycle: 'installed',
    runtime_kind: 'wasm-policy',
    active_source_kind: 'official',
    active_source_risk_label: '低'
  }
]

const sources = [
  {
    id: 'official',
    name: '官方市场',
    kind: 'official',
    purpose: 'market',
    risk_label: 'official',
    url: 'https://example.com/official/market.git',
    ref_kind: 'tag',
    ref_name: 'v1.4.2',
    last_result: 'succeeded',
    last_error: '',
    last_completed_at: '2026-10-01T08:00:00Z'
  },
  {
    id: 'community',
    name: '社区仓库',
    kind: 'custom',
    purpose: 'plugin',
    risk_label: 'community',
    url: 'https://example.com/community/plugins.git',
    ref_kind: 'branch',
    ref_name: 'main',
    last_result: 'succeeded',
    last_error: '',
    last_completed_at: '2026-09-28T03:12:00Z'
  }
]

const catalog = {
  official: [
    { id: 'official.emby-helper', name: 'Emby 助手', version: '1.4.2', sha256: 'preview-emby-helper', description: '媒体访问入口' },
    { id: 'official.waf', name: '网站防火墙', version: '2.1.0', sha256: 'preview-waf', description: '入口请求检查' }
  ],
  community: [
    { id: 'community.ddns', name: '动态域名', version: '0.9.1', sha256: 'preview-ddns', description: '公网地址自动更新' }
  ]
}

const pluginFixtureAgents = [
  {
    id: 'local',
    name: '本机 Agent',
    status: 'online',
    desired_revision: 4,
    current_revision: 4,
    last_apply_status: 'success'
  },
  {
    id: 'edge-hk',
    name: '香港边缘节点',
    status: 'online',
    desired_revision: 4,
    current_revision: 3,
    last_apply_status: 'failed'
  }
]

function pluginDetail(id) {
  const summary = plugins.find((item) => item.plugin_id === id) ?? {
    plugin_id: id,
    name: id,
    version: '1.0.0',
    current_lifecycle: 'installed'
  }
  const deployed = summary.plugin_id === 'official.emby-helper'
  return {
    plugin: {
      ...summary,
      active_source_id: summary.active_source_kind === 'official' ? 'official' : 'community',
      ...(deployed ? {
        rollback_package_digest: 'sha256:rollback-emby-helper',
        rollback_permissions: ['http.outbound', 'secret.use']
      } : {})
    },
    ...(deployed ? {
      available_update: {
        version: '1.5.0',
        source_id: 'official',
        source_kind: 'official'
      }
    } : {}),
    package: {
      version: summary.version,
      manifest: {
        name: summary.name,
        description: deployed ? '把 Emby 发布到选定节点。' : '检查进入站点的请求。',
        http_backend_providers: deployed ? [{ id: 'default', display_name: '默认' }] : []
      }
    },
    instances: deployed ? [{ id: 'inst-emby', resource_group_id: 'default', targets: ['local'], config_version: 4, current_state: 'active' }] : [],
    agent_statuses: deployed ? [{
      instance_id: 'inst-emby',
      agent_id: 'local',
      target_scope: 'active',
      runtime_state: 'active',
      generation_id: 'gen-emby-4',
      current_revision: 4,
      desired_revision: 4,
      operation_kind: 'configure',
      operation_status: 'succeeded',
      reported_at: '2026-10-01T08:00:00Z',
      runtime_budget: { memory_bytes: 134217728, timeout_ms: 5000 },
      runtime_details: { crash_count: 0, restart_count: 1 }
    }] : [],
    published_entries: deployed ? [{
      rule_id: 12,
      agent_id: 'local',
      instance_id: 'inst-emby',
      frontend_url: 'https://media.example.com',
      enabled: true,
      accessible: true
    }] : []
  }
}

function pluginFixtureLogs(cursor) {
  if (cursor === 'cursor-older-1') {
    return {
      entries: [
        {
          id: 98,
          agent_id: 'control-plane',
          level: 'info',
          message: 'plugin instance inst-emby bootstrapped',
          created_at: '2026-10-01T07:50:00Z'
        }
      ],
      next_cursor: ''
    }
  }
  return {
    entries: [
      {
        id: 101,
        agent_id: 'local',
        level: 'info',
        message: 'emby helper proxy ready on https://media.example.com',
        created_at: '2026-10-01T08:00:12Z'
      },
      {
        id: 100,
        agent_id: 'local',
        level: 'warning',
        message: 'upstream latency above 250ms, keeping warm pool',
        created_at: '2026-10-01T07:58:40Z'
      },
      {
        id: 99,
        agent_id: 'control-plane',
        level: 'info',
        message: 'revision 4 synced to target local',
        created_at: '2026-10-01T07:55:00Z'
      }
    ],
    next_cursor: 'cursor-older-1'
  }
}

const pluginFixtureOperations = [
  {
    id: 'op-emby-configure',
    kind: 'configure',
    status: 'succeeded',
    actor_id: 'admin',
    target_revision: 4,
    created_at: '2026-10-01T07:55:00Z',
    completed_at: '2026-10-01T07:55:08Z',
    agent_results: {
      local: { state: 'succeeded' }
    }
  },
  {
    id: 'op-emby-upgrade-prev',
    kind: 'upgrade',
    status: 'failed',
    actor_id: 'admin',
    target_revision: 3,
    error: 'upstream checksum mismatch, kept active version',
    created_at: '2026-09-29T12:10:00Z',
    completed_at: '2026-09-29T12:10:19Z',
    agent_results: {
      local: { state: 'failed' }
    }
  }
]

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
      created_at: '2026-12-16T07:30:02Z'
    }
  ]
}

const logFixtureAccessEntries = [
  {
    timestamp: '2026-12-16T09:51:12Z',
    protocol: 'http',
    rule_id: 1,
    client_ip: '203.0.113.42',
    method: 'GET',
    host: 'local.jellyfin.staging.proxy.services.internal.company.io',
    path: '/Videos/4821/stream.mkv',
    upstream: 'http://192.168.1.11:8096',
    status: 200,
    outcome: 'ok',
    duration_ms: 48,
    bytes_in: 642,
    bytes_out: 4812940,
    user_agent: 'Infuse-Direct/7.8.2',
    headers: {
      'x-forwarded-proto': 'https',
      'x-request-id': 'req-9f21a'
    }
  },
  {
    timestamp: '2026-12-16T09:49:44Z',
    protocol: 'http',
    rule_id: 2,
    client_ip: '198.51.100.18',
    method: 'GET',
    host: 'local.plex.dev.proxy.infra.production.aws.cloud',
    path: '/Items/1092/Images/Primary',
    upstream: 'http://192.168.1.12:32400',
    status: 304,
    outcome: 'ok',
    duration_ms: 14,
    bytes_in: 410,
    bytes_out: 256
  },
  {
    timestamp: '2026-12-16T09:47:19Z',
    protocol: 'http',
    rule_id: 2,
    client_ip: '198.51.100.99',
    method: 'POST',
    host: 'local.plex.dev.proxy.infra.production.aws.cloud',
    path: '/Users/AuthenticateByName',
    upstream: 'http://192.168.1.12:32400',
    status: 401,
    outcome: 'unauthorized',
    duration_ms: 9,
    bytes_in: 820,
    bytes_out: 312,
    error: 'basic auth credentials rejected for realm "Admin Portal"'
  },
  {
    timestamp: '2026-12-16T09:44:05Z',
    protocol: 'http',
    rule_id: 3,
    client_ip: '203.0.113.88',
    method: 'GET',
    host: 'local.navidrome.test.proxy.apps.staging.devops.net',
    path: '/rest/ping.view',
    upstream: 'http://192.168.1.13:4533',
    status: 502,
    outcome: 'error',
    duration_ms: 5012,
    bytes_in: 512,
    bytes_out: 184,
    error: 'dial tcp 192.168.1.13:4533: i/o timeout after 5000ms'
  },
  {
    timestamp: '2026-12-16T09:40:31Z',
    protocol: 'l4',
    rule_id: 1,
    client_ip: '203.0.113.77',
    host: '0.0.0.0:25565',
    upstream: '192.168.1.20:25565',
    status: 0,
    outcome: 'ok',
    duration_ms: 18420,
    bytes_in: 128400,
    bytes_out: 942100
  }
]

const logFixtureRuntimeEntries = [
  {
    timestamp: '2026-12-16T09:50:12Z',
    level: 'error',
    source: 'http-proxy',
    message: 'upstream dial tcp 192.168.1.13:4533: i/o timeout (rule_id=3, host=local.navidrome.test.proxy.apps.staging.devops.net)'
  },
  {
    timestamp: '2026-12-16T09:48:30Z',
    level: 'warn',
    source: 'acme-renew',
    message: 'DNS-01 propagation check retry 2/5 for media.example.com; waiting 15s'
  },
  {
    timestamp: '2026-12-16T09:45:01Z',
    level: 'info',
    source: 'config-apply',
    message: 'applied desired revision 5 (100 HTTP rules, 5 L4 rules, 2 TLS certs) in 18ms'
  },
  {
    timestamp: '2026-12-16T09:41:55Z',
    level: 'debug',
    source: 'relay-mux',
    message: 'keepalive probe ok on listener relay-hk-tls (rtt=23.4ms)'
  }
]

function createLogFixtureAuditEvents() {
  return [
    {
      id: 'aud-301',
      created_at: '2026-12-16T09:52:00Z',
      actor_id: 'admin',
      action: 'http_rule.update',
      target_kind: 'http_rule',
      target_id: '2',
      result: 'succeeded',
      metadata: {
        agent_id: 'local',
        frontend_url: 'https://local.plex.dev.proxy.infra.production.aws.cloud',
        basic_auth_enabled: true,
        http3_enabled: true,
        changed_fields: ['basic_auth', 'cors', 'http3_enabled']
      }
    },
    {
      id: 'aud-302',
      created_at: '2026-12-16T09:40:15Z',
      actor_id: 'admin',
      action: 'alert_channel.create',
      target_kind: 'alert_channel',
      target_id: 'ch-webhook',
      result: 'succeeded',
      metadata: {
        type: 'webhook',
        events: ['node.offline', 'node.recovered', 'cert.renewal_failed'],
        vault_encrypted: true
      }
    },
    {
      id: 'aud-303',
      created_at: '2026-12-16T09:20:08Z',
      actor_id: 'ops-viewer',
      action: 'alert_delivery.clear',
      target_kind: 'alert_delivery',
      target_id: 'all',
      result: 'denied',
      metadata: {
        reason: 'missing required permission alerts.write',
        ip: '198.51.100.44'
      }
    },
    {
      id: 'aud-304',
      created_at: '2026-12-16T08:55:42Z',
      actor_id: 'admin',
      action: 'l4_rule.create',
      target_kind: 'l4_rule',
      target_id: '2',
      result: 'succeeded',
      metadata: {
        agent_id: 'local',
        listen_mode: 'tls_sni',
        listen_port: 8443,
        sni_hosts: ['stream.example.com', '*.media.example.com']
      }
    }
  ]
}

function json(route, body, status = 200) {
  return route.fulfill({
    status,
    contentType: 'application/json',
    body: JSON.stringify(body)
  })
}

async function fulfillPanelApi(route, fixture) {
  const request = route.request()
  const url = new URL(request.url())
  const pathname = url.pathname.replace(/^\/panel-api/, '') || '/'
  if (pathname === '/agents/monitor-stream') {
    return route.fulfill({
      status: 200,
      contentType: 'application/x-ndjson',
      body: `${JSON.stringify({ type: 'snapshot', payload: { agents: [] } })}\n`
    })
  }
  if (pathname === '/auth/me') {
    return json(route, {
      actor: {
        username: 'admin',
        display_name: '管理员',
        permissions: ['*'],
        visible_resource_groups: ['default'],
        bootstrap: false
      }
    })
  }
  if (pathname === '/auth/verify') return json(route, { ok: true })
  if (pathname === '/auth/logout' || pathname === '/auth/login') return json(route, { ok: true })
  if (pathname === '/plugin-ui-routes') return json(route, { routes: [] })
  if (pathname === '/plugin-resource-groups') {
    return json(route, { groups: [{ id: 'default', name: '默认组', description: '' }] })
  }
  if (pathname === '/agents' && request.method() === 'GET') {
    return json(route, { agents: pluginFixtureAgents })
  }
  if (pathname === '/plugins' && request.method() === 'GET') return json(route, { plugins })
  if (pathname === '/plugins/package-detail') {
    const selection = request.postDataJSON() || {}
    const entry = Object.values(catalog).flat().find((item) => item.id === selection.plugin_id)
    return json(route, {
      package: {
        digest: entry?.sha256,
        version: entry?.version,
        manifest: { id: entry?.id, name: entry?.name },
        permissions: ['http.outbound', 'secret.use', 'dns.manage']
      }
    })
  }
  if (/^\/plugins\/[^/]+\/instances\/[^/]+\/logs$/.test(pathname) && request.method() === 'GET') {
    return json(route, pluginFixtureLogs(url.searchParams.get('cursor') || ''))
  }
  if (/^\/plugins\/[^/]+\/operations$/.test(pathname)) return json(route, { operations: pluginFixtureOperations })
  const pluginMatch = pathname.match(/^\/plugins\/([^/]+)$/)
  if (pluginMatch && request.method() === 'GET') {
    return json(route, pluginDetail(decodeURIComponent(pluginMatch[1])))
  }
  if (pathname === '/marketplace/sources' && request.method() === 'GET') return json(route, { sources })
  const entriesMatch = pathname.match(/^\/marketplace\/sources\/([^/]+)\/entries$/)
  if (entriesMatch) {
    const id = decodeURIComponent(entriesMatch[1])
    return json(route, { entries: catalog[id] ?? [], direct_plugin: null })
  }
  if (pathname === '/alerts/channels' && request.method() === 'GET') {
    return json(route, { channels: fixture.alertChannels })
  }
  if (pathname === '/alerts/channels' && request.method() === 'POST') {
    const payload = request.postDataJSON() || {}
    const created = {
      id: `ch-${fixture.alertChannels.length + 1}`,
      name: payload.name || 'New Channel',
      type: payload.type || 'webhook',
      enabled: payload.enabled !== false,
      cooldown_seconds: Number(payload.cooldown_seconds || 0),
      has_secret: Boolean(payload.secrets && Object.keys(payload.secrets).length),
      events: Array.isArray(payload.events) ? payload.events : [],
      config: payload.config || {}
    }
    fixture.alertChannels.push(created)
    return json(route, { channel: created }, 201)
  }
  const alertChannelMatch = pathname.match(/^\/alerts\/channels\/([^/]+)$/)
  if (alertChannelMatch && request.method() === 'PUT') {
    const id = decodeURIComponent(alertChannelMatch[1])
    const payload = request.postDataJSON() || {}
    const idx = fixture.alertChannels.findIndex((item) => item.id === id)
    if (idx !== -1) {
      fixture.alertChannels[idx] = { ...fixture.alertChannels[idx], ...payload, id }
      return json(route, { channel: fixture.alertChannels[idx] })
    }
    return json(route, { channel: { ...payload, id } })
  }
  if (alertChannelMatch && request.method() === 'DELETE') {
    const id = decodeURIComponent(alertChannelMatch[1])
    fixture.alertChannels = fixture.alertChannels.filter((item) => item.id !== id)
    return json(route, { ok: true })
  }
  const alertTestMatch = pathname.match(/^\/alerts\/channels\/([^/]+)\/test$/)
  if (alertTestMatch && request.method() === 'POST') {
    const id = decodeURIComponent(alertTestMatch[1])
    const ch = fixture.alertChannels.find((item) => item.id === id)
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
    fixture.alertDeliveries.unshift(delivery)
    return json(route, { delivery })
  }
  if (pathname === '/alerts/deliveries' && request.method() === 'GET') {
    const statusFilter = (url.searchParams.get('status') || '').trim()
    const channelFilter = (url.searchParams.get('channel_id') || '').trim()
    const eventFilter = (url.searchParams.get('event_type') || '').trim()
    const deliveries = fixture.alertDeliveries.filter((item) => {
      if (statusFilter && item.status !== statusFilter) return false
      if (channelFilter && item.channel_id !== channelFilter) return false
      if (eventFilter && item.event_type !== eventFilter) return false
      return true
    })
    return json(route, { deliveries })
  }
  if (pathname === '/alerts/deliveries' && request.method() === 'DELETE') {
    const deleted = fixture.alertDeliveries.length
    fixture.alertDeliveries = []
    return json(route, { ok: true, deleted })
  }
  const accessLogsMatch = pathname.match(/^\/agents\/([^/]+)\/access-logs$/)
  if (accessLogsMatch && request.method() === 'GET') {
    const agentId = decodeURIComponent(accessLogsMatch[1])
    const proto = (url.searchParams.get('protocol') || '').trim().toLowerCase()
    const statusClass = (url.searchParams.get('status_class') || '').trim().toLowerCase()
    const ruleId = (url.searchParams.get('rule_id') || '').trim()
    const q = (url.searchParams.get('q') || '').trim().toLowerCase()
    const entries = logFixtureAccessEntries.filter((entry) => {
      if (proto && entry.protocol !== proto) return false
      if (ruleId && String(entry.rule_id) !== ruleId) return false
      if (statusClass === '2xx' && !(entry.status >= 200 && entry.status < 300)) return false
      if (statusClass === '3xx' && !(entry.status >= 300 && entry.status < 400)) return false
      if (statusClass === '4xx' && !(entry.status >= 400 && entry.status < 500)) return false
      if (statusClass === '5xx' && !(entry.status >= 500)) return false
      if (q && !JSON.stringify(entry).toLowerCase().includes(q)) return false
      return true
    })
    return json(route, {
      agent_id: agentId,
      enabled: true,
      total: entries.length,
      truncated: false,
      entries
    })
  }
  const runtimeLogsMatch = pathname.match(/^\/agents\/([^/]+)\/logs$/)
  if (runtimeLogsMatch && request.method() === 'GET') {
    const agentId = decodeURIComponent(runtimeLogsMatch[1])
    const level = (url.searchParams.get('level') || '').trim().toLowerCase()
    const q = (url.searchParams.get('q') || '').trim().toLowerCase()
    const entries = logFixtureRuntimeEntries.filter((entry) => {
      if (level && entry.level !== level) return false
      if (q && !JSON.stringify(entry).toLowerCase().includes(q)) return false
      return true
    })
    return json(route, {
      agent_id: agentId,
      enabled: true,
      total: entries.length,
      truncated: false,
      entries
    })
  }
  if (pathname === '/access/audit-events' && request.method() === 'GET') {
    const targetKind = (url.searchParams.get('target_kind') || '').trim().toLowerCase()
    const resultFilter = (url.searchParams.get('result') || '').trim().toLowerCase()
    const q = (url.searchParams.get('q') || '').trim().toLowerCase()
    const auditEvents = fixture.auditEvents.filter((evt) => {
      if (targetKind && evt.target_kind !== targetKind) return false
      if (resultFilter && evt.result !== resultFilter) return false
      if (q && !JSON.stringify(evt).toLowerCase().includes(q)) return false
      return true
    })
    return json(route, {
      audit_events: auditEvents,
      total: auditEvents.length,
      page: 1,
      limit: 50,
      total_pages: 1,
      has_more: false,
      next_cursor: ''
    })
  }
  if (pathname === '/access/audit-events' && request.method() === 'DELETE') {
    const deleted = fixture.auditEvents.length
    fixture.auditEvents = []
    return json(route, { ok: true, deleted })
  }
  if (pathname === '/revision-events') return json(route, { events: [], next_cursor: 0 })
  if (pathname.startsWith('/operations/')) return json(route, { operation_id: 'op-1', apply_status: 'applied', completed_at: '2026-10-01T08:00:00Z', agents: [] })
  if (pathname === '/pki/control-migration') return json(route, { migration: fixture.migration })
  if (pathname === '/pki/control-migration/enable' && request.method() === 'POST') {
    fixture.migration = {
      enabled: true, phase: 'verifying_links', mode: 'compat', ready: 2, required: 3,
      blockers: [{ agent_id: 'edge-1', kind: 'relay', code: 'relay_handshake_pending', resource: '21/quic', last_proof: '2026-10-01T08:00:00Z' }]
    }
    return json(route, { migration: fixture.migration })
  }
  if (pathname === '/pki/overview') return json(route, {
    overview: {
      pki_domain_id: 'fixture-domain', security_revision: 18, identity_count: 3,
      certificate_count: 5, runtime_status: 'healthy'
    }
  })
  if (pathname.startsWith('/pki/')) return json(route, {})
  if (request.method() === 'GET') return json(route, {})
  return json(route, { ok: true })
}

async function launchBrowser() {
  const channels = process.env.NRE_CAPTURE_CHANNEL
    ? [process.env.NRE_CAPTURE_CHANNEL]
    : ['msedge', 'chrome']
  for (const channel of channels) {
    try {
      return await chromium.launch({ channel, headless: true })
    } catch (error) {
      console.warn(`channel ${channel} unavailable (${error.message}); trying next fallback`)
    }
  }
  return await chromium.launch({ headless: true })
}

const failures = []
const browser = await launchBrowser()

for (const width of widths) {
  for (const theme of themes) {
    const context = await browser.newContext({ viewport: { width, height: 1000 }, deviceScaleFactor: 1, hasTouch: width < 1024, locale: captureLocale })
    const fixture = {
      migration: { enabled: false, phase: 'disabled', mode: 'compat', ready: 0, required: 0 },
      alertChannels: createAlertFixtureChannels(),
      alertDeliveries: createAlertFixtureDeliveries(),
      auditEvents: createLogFixtureAuditEvents()
    }
    await context.route('**/panel-api/**', (route) => fulfillPanelApi(route, fixture))
    await context.addInitScript(({ initialTheme, initialLocale }) => {
      localStorage.setItem('panel_token', 'admin')
      localStorage.setItem('theme', initialTheme)
      localStorage.setItem('nre_locale', initialLocale)
      localStorage.setItem('sidebar_collapsed', 'false')
      localStorage.setItem('sidebar_open_groups', JSON.stringify(['traffic', 'infra', 'plugins']))
    }, { initialTheme: theme, initialLocale: captureLocale })
    const page = await context.newPage()
    page.on('pageerror', (error) => failures.push({ theme, width, message: error.message }))

    async function settle() {
      // Let lazy route modules mount before checking their loading indicators.
      await page.waitForTimeout(500)
      await page.waitForFunction(() => {
        const busy = document.querySelectorAll('.spinner, .skeleton, [class*="skeleton"], [data-testid="traffic-trend-loading"]')
        return [...busy].every((el) => !el.getClientRects().length)
      }, undefined, { timeout: 8000 })
      // ApexCharts mounts its canvas before painting the series; wait until each
      // chart host has painted marks (or legitimately shows its empty state) so
      // screenshots do not capture a blank plot area. Best effort.
      await page.waitForFunction(() => {
        const hosts = [...document.querySelectorAll('.traffic-trend-chart')]
        return hosts.every((host) => {
          if (host.querySelector('[data-testid="traffic-trend-loading"]')) return false
          if (host.querySelector('[data-testid="traffic-trend-empty"]')) return true
          const canvas = host.querySelector('.apexcharts-canvas')
          return Boolean(canvas && canvas.querySelector('.apexcharts-series path, .apexcharts-series rect'))
        })
      }, undefined, { timeout: 5000 }).catch(() => {})
      await page.evaluate(() => document.fonts.ready)
    }

    async function chooseLocalAgent() {
      const all = page.getByRole('button', { name: L('全部节点', 'All Nodes') })
      if (!(await all.count())) return
      await all.first().click()
      await page.getByRole('option', { name: isEnglishLocale ? /Local Agent|本机 Agent/ : /本机 Agent/ }).click()
    }

    async function chooseAllAgents() {
      const trigger = page.locator('.agent-search-select__trigger').first()
      if (!(await trigger.count())) return
      const allLabel = L('全部节点', 'All Nodes')
      if ((await trigger.textContent()).includes(allLabel)) return
      await trigger.click()
      await page.getByRole('option', { name: allLabel }).click()
      await trigger.filter({ hasText: allLabel }).waitFor({ timeout: 4000 })
    }

    async function capture(name) {
      await settle()
      await page.evaluate((activeTheme) => {
        document.documentElement.dataset.theme = activeTheme
      }, theme)
      const file = path.join(outDir, `${name}-${theme}-${width}.png`)
      await page.screenshot({ path: file, animations: 'disabled' })
      const over = await page.evaluate(() => [...document.querySelectorAll('main, section, article, input, textarea, select, button, table')]
        .filter((el) => el.getClientRects().length && el.getBoundingClientRect().right > window.innerWidth + 1)
        .slice(0, 8)
        .map((el) => ({ tag: el.tagName, text: (el.textContent || '').replace(/\s+/g, ' ').trim().slice(0, 80) })))
      if (over.length) failures.push({ name, theme, width, over })
      const scrolled = await page.evaluate(() => {
        const el = document.querySelector('.app-shell .content')
        if (!el || el.scrollHeight <= el.clientHeight + 40) return false
        el.scrollTop = el.scrollHeight
        return true
      })
      if (scrolled) {
        await page.waitForTimeout(80)
        const endFile = path.join(outDir, `${name}-end-${theme}-${width}.png`)
        await page.screenshot({ path: endFile, animations: 'disabled' })
        await page.evaluate(() => {
          const el = document.querySelector('.app-shell .content')
          if (el) el.scrollTop = 0
        })
      }
      console.log(file)
    }

    async function open(urlPath, readyText) {
      await page.goto(`${baseURL}${urlPath}`, { waitUntil: 'domcontentloaded' })
      await page.locator('main').getByText(readyText, { exact: false }).filter({ visible: true }).first().waitFor({ timeout: 20000 })
    }

    const visibleMenu = () => page.locator('[data-testid="base-action-menu-panel"]:visible')

    async function openFirstMoreMenu(scope) {
      await scope.getByTitle(L('更多操作', 'More actions')).first().click()
      await visibleMenu().first().waitFor({ timeout: 4000 })
    }

    async function closeMenu() {
      await page.keyboard.press('Escape')
      await visibleMenu().first().waitFor({ state: 'hidden', timeout: 2000 }).catch(() => {})
    }

    // Enter bulk mode via the page toggle, select the first two rules, capture, then exit.
    async function captureBulk(name, toggleTestId, checkboxSelector) {
      await page.locator(`[data-testid="${toggleTestId}"]`).click()
      const boxes = page.locator(checkboxSelector)
      await boxes.first().waitFor({ timeout: 4000 })
      await boxes.nth(0).check()
      await boxes.nth(1).check()
      await page.getByRole('toolbar', { name: L('批量操作', 'Bulk actions') }).waitFor({ timeout: 4000 })
      await capture(name)
      await page.getByRole('toolbar', { name: L('批量操作', 'Bulk actions') }).locator('[data-bulk-action="cancel"]').click()
      await boxes.first().waitFor({ state: 'detached', timeout: 4000 })
    }

    async function closeDialog() {
      const dialog = page.getByRole('dialog').last()
      if (!(await dialog.isVisible().catch(() => false))) return
      await page.keyboard.press('Escape')
      try {
        await dialog.waitFor({ state: 'hidden', timeout: 1200 })
        return
      } catch {
        // Modals with closeOnClickModal=false and no beforeClose intentionally ignore Escape.
      }
      const closeBtn = dialog.getByRole('button', { name: L('关闭', 'Close') }).first()
      if (await closeBtn.isVisible().catch(() => false)) {
        await closeBtn.click()
      }
      await dialog.waitFor({ state: 'hidden', timeout: 4000 }).catch(() => {})
    }

    const desktop = width >= 1024

    async function step(name, run) {
      if (onlySteps.size && !onlySteps.has(name)) return
      try {
        await run()
      } catch (error) {
        failures.push({ name, theme, width, message: error.message })
        console.error(`FAIL ${name} ${theme} ${width}: ${error.message}`)
      }
    }

    await step('login', async () => {
      await page.goto(`${baseURL}/login`, { waitUntil: 'domcontentloaded' })
      await page.evaluate(() => localStorage.removeItem('panel_token'))
      await page.reload({ waitUntil: 'domcontentloaded' })
      await page.getByRole('heading', { name: /NRE/ }).waitFor()
      await capture('login')
      await page.getByRole('button', { name: L('连接', 'Connect') }).click()
      await page.getByRole('alert').waitFor()
      await capture('login-error')
      await page.evaluate(({ activeTheme, activeLocale }) => {
        localStorage.setItem('panel_token', 'admin')
        localStorage.setItem('theme', activeTheme)
        localStorage.setItem('nre_locale', activeLocale)
        localStorage.setItem('sidebar_open_groups', JSON.stringify(['traffic', 'infra', 'plugins']))
      }, { activeTheme: theme, activeLocale: captureLocale })
    })

    await step('dashboard', async () => {
      await open('/', L('集群概览', 'Cluster Overview'))
      await capture('dashboard')
      if (desktop) {
        await page.getByRole('button', { name: L('全局搜索', 'Global Search') }).click()
        await page.getByRole('dialog', { name: L('全局搜索', 'Global Search') }).waitFor()
        await page.getByRole('combobox').fill('emby')
        await page.waitForTimeout(700)
        await capture('search')
        await closeDialog()
        await page.getByRole('button', { name: L('账号', 'Account') }).click()
        await page.getByRole('menu', { name: L('账号', 'Account') }).waitFor()
        await capture('account-menu')
        await page.keyboard.press('Escape')
        await page.locator('.theme-trigger').click()
        await page.getByRole('menu', { name: L('外观', 'Appearance') }).waitFor()
        await capture('theme-menu')
        await page.keyboard.press('Escape')
      } else {
        await page.getByRole('button', { name: L('更多', 'More') }).click()
        await page.getByRole('menu').waitFor()
        await capture('mobile-more')
        await page.keyboard.press('Escape')
      }
    })

    await step('agents', async () => {
      await open('/agents', L('节点管理', 'Nodes'))
      await capture('agents')
      await page.getByRole('button', { name: L('筛选', 'Filter') }).click()
      await page.getByRole('button', { name: L('离线', 'Offline'), exact: true }).waitFor({ timeout: 4000 })
      await capture('agents-filter')
      await page.getByRole('button', { name: L('离线', 'Offline'), exact: true }).click()
      await page.keyboard.press('Escape')
      await page.waitForTimeout(200)
      await capture('agents-offline')
      await open('/agents', L('节点管理', 'Nodes'))
      if (!desktop) return
      await page.getByTitle(L('列表视图', 'List View')).click()
      await page.waitForTimeout(200)
      await capture('agents-list')
      await page.getByTitle(L('监控视图', 'Monitor View')).click()
      await page.getByRole('button', { name: L('加入节点', 'Add Node') }).click()
      await page.getByRole('dialog').waitFor()
      await capture('agents-join')
      await closeDialog()
    })

    await step('agent-detail', async () => {
      await open('/agents/local', L('本机 Agent', 'Local Agent'))
      await capture('agent-detail')
      await page.locator('[data-testid="detail-action-more"]').getByTitle(L('更多操作', 'More actions')).click()
      await visibleMenu().first().waitFor({ timeout: 4000 })
      await capture('agent-detail-more')
      await closeMenu()
    })

    await step('services', async () => {
      await open('/services', L('服务', 'Services'))
      await page.locator('[data-testid="service-card"]').first().waitFor({ timeout: 8000 })
      await capture('services')

      const searchInput = page.getByPlaceholder(L('搜索名称 / 入口地址 / 后端 URL...', 'Search name / entry URL / backend URL...'))
      await searchInput.fill('no-such-service-match')
      await page.locator('[data-testid="services-filter-empty"]').waitFor({ timeout: 4000 })
      await capture('services-filter-empty')
      await page.locator('[data-testid="services-clear-filters"]').click()
      await page.locator('[data-testid="service-card"]').first().waitFor({ timeout: 4000 })

      await page.locator('[data-testid="services-add"]').click()
      await page.locator('[data-testid="service-form"]').waitFor({ timeout: 4000 })
      await page.locator('#service-name').fill('Navidrome 音乐')
      await page.locator('#service-backend-url').fill('http://127.0.0.1:4533')
      await page.locator('#service-agent').click()
      const agentDropdown = page.locator('.agent-search-select__dropdown:visible')
      await agentDropdown.waitFor({ timeout: 4000 })
      await capture('services-form-modal')
      await agentDropdown.getByRole('option', { name: isEnglishLocale ? /Local Agent|本机 Agent/ : /本机 Agent/ }).first().click()
      await agentDropdown.waitFor({ state: 'hidden', timeout: 4000 })
      await page.locator('[data-testid="sync-entry-agent"]').click()
      await page.getByRole('dialog').getByRole('button', { name: L('取消', 'Cancel') }).click()
      await page.locator('[data-testid="service-form"]').waitFor({ state: 'hidden', timeout: 4000 })

      await page.locator('[data-testid="service-card"]').filter({ hasText: 'Jellyfin 客厅端' }).click()
      await page.locator('[data-testid="service-detail"]').waitFor({ timeout: 8000 })
      await capture('services-detail')

      await page.locator('[data-testid="service-detail"]').getByRole('button', { name: L('删除', 'Delete') }).click()
      await page.locator('[data-testid="service-delete"]').waitFor({ timeout: 4000 })
      await capture('services-delete-modal')
      await page.getByRole('alertdialog').getByRole('button', { name: L('返回', 'Back') }).click()
      await page.locator('[data-testid="service-delete"]').waitFor({ state: 'hidden', timeout: 4000 })
      await page.locator('[data-testid="detail-back"]').click()
      await page.locator('[data-testid="service-card"]').first().waitFor({ timeout: 4000 })

      await page.route('**/panel-api/services', (route) => json(route, { ok: true, services: [] }))
      await page.evaluate(() => {
        localStorage.setItem('panel_dev_mock_flags', JSON.stringify({ emptyAccessServices: true }))
      })
      try {
        await open('/services', L('还没有服务', 'No services yet'))
        await capture('services-empty')
      } finally {
        await page.evaluate(() => {
          localStorage.removeItem('panel_dev_mock_flags')
        })
        await page.unroute('**/panel-api/services')
      }
    })

    await step('rules', async () => {
      await open('/rules', L('HTTP 规则', 'HTTP Rules'))
      await capture('rules')
      await chooseLocalAgent()
      await page.getByRole('button', { name: L('添加规则', 'Add Rule') }).waitFor()
      await capture('rules-agent')
      await openFirstMoreMenu(page.locator('.rules-page'))
      await capture('rules-card-more')
      await closeMenu()
      await openFirstMoreMenu(page.locator('.rules-page'))
      await visibleMenu().first().locator('[data-testid="base-action-menu-item-diagnose"]').click()
      await page.getByRole('dialog').waitFor({ timeout: 8000 })
      await page.locator('.relay-path-card').first().waitFor({ timeout: 10000 })
      await capture('rules-diagnostic')
      await closeDialog()
      await captureBulk('rules-bulk', 'rules-bulk-toggle', 'input.rule-card__select')
      if (desktop) {
        await page.getByTitle(L('列表视图', 'List View')).click()
        await capture('rules-list')
        await captureBulk('rules-list-bulk', 'rules-bulk-toggle', 'tbody input.rules-table__checkbox')
      }
      await page.getByRole('button', { name: L('添加规则', 'Add Rule') }).click()
      await page.getByRole('dialog').waitFor()
      await capture('rules-create')
      await page.locator('[data-test="workbench-section-security"] .workbench-section__trigger').click()
      await page.locator('[data-test="workbench-section-upstream"] .workbench-section__trigger').click()
      await capture('rules-workbench-advanced')
      await closeDialog()
      await page.getByRole('button', { name: L('筛选', 'Filter') }).click()
      await capture('rules-filter')
      await page.keyboard.press('Escape')
    })

    await step('l4', async () => {
      await open('/l4', L('L4 规则', 'L4 Rules'))
      await capture('l4')
      await chooseLocalAgent()
      await openFirstMoreMenu(page.locator('.rules-page'))
      await capture('l4-card-more')
      await closeMenu()
      await captureBulk('l4-bulk', 'l4-bulk-toggle', 'input.l4-card__checkbox')
      if (desktop) {
        await page.getByTitle(L('列表视图', 'List View')).click()
        await capture('l4-list')
        await captureBulk('l4-list-bulk', 'l4-bulk-toggle', 'tbody input.rules-table__checkbox')
        await page.getByTitle(L('卡片视图', 'Card View')).click()
      }
      await page.getByRole('button', { name: L('添加 L4 规则', 'Add L4 Rule') }).click()
      await page.getByRole('dialog').waitFor()
      await capture('l4-create')
      await page.locator('[data-test="section-proxy-protocol"] .workbench-section__trigger').click()
      await page.locator('[data-test="section-routing"] .workbench-section__trigger').click()
      await capture('l4-workbench-advanced')
      await closeDialog()
    })

    await step('notifications', async () => {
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
    })

    await step('logs', async () => {
      await open('/logs', L('日志中心', 'Log Center'))
      const accessItem = page.locator('[data-testid="access-log-row"], [data-testid="access-log-card"]').filter({ visible: true }).first()
      await accessItem.waitFor({ timeout: 8000 })
      await capture('logs-access')
      await accessItem.click()
      await page.locator('[data-testid="log-detail-drawer"]').waitFor({ timeout: 4000 })
      await capture('logs-access-detail')
      await closeDialog()

      await page.locator('[data-testid="logs-tab-runtime"]').click()
      const runtimeItem = page.locator('[data-testid="runtime-log-row"], [data-testid="runtime-log-card"]').filter({ visible: true }).first()
      await runtimeItem.waitFor({ timeout: 8000 })
      await capture('logs-runtime')

      await page.locator('[data-testid="logs-tab-audit"]').click()
      const auditItem = page.locator('[data-testid="audit-log-row"], [data-testid="audit-log-card"]').filter({ visible: true }).first()
      await auditItem.waitFor({ timeout: 8000 })
      await capture('logs-audit')
      await auditItem.click()
      await page.locator('[data-testid="log-detail-drawer"]').waitFor({ timeout: 4000 })
      await capture('logs-audit-detail')
      await closeDialog()
    })

    // 全部节点 table variants: list view without an agent filter.
    if (desktop) {
      await step('rules-list-all', async () => {
        await open('/rules', L('HTTP 规则', 'HTTP Rules'))
        await chooseAllAgents()
        await page.getByTitle(L('列表视图', 'List View')).click()
        await page.locator('table.rules-table tbody tr').first().waitFor({ timeout: 8000 })
        await capture('rules-list-all')
        await page.getByTitle(L('卡片视图', 'Card View')).click()
      })
      await step('l4-list-all', async () => {
        await open('/l4', L('L4 规则', 'L4 Rules'))
        await chooseAllAgents()
        await page.getByTitle(L('列表视图', 'List View')).click()
        await page.locator('table.rules-table tbody tr').first().waitFor({ timeout: 8000 })
        await capture('l4-list-all')
        await page.getByTitle(L('卡片视图', 'Card View')).click()
      })
    }

    await step('certs', async () => {
      await open('/certs', L('公网证书', 'Public Certificates'))
      await capture('certs')
      await chooseLocalAgent()
      await page.getByRole('button', { name: L('新建证书', 'New Certificate') }).click()
      await page.getByRole('dialog').waitFor()
      await capture('certs-create')
      await closeDialog()
    })

    await step('pki', async () => {
      await open('/pki', L('内部 PKI', 'Internal PKI'))
      const enableMigration = page.getByRole('button', { name: L('启用自动迁移', 'Enable Auto Migration') })
      await enableMigration.waitFor()
      await capture('pki')
      await enableMigration.click()
      await page.getByText(L('正在验证链路', 'Verifying Links'), { exact: true }).waitFor()
      await capture('pki-automatic-migration')
    })

    await step('relays', async () => {
      await open('/relay-listeners', L('Relay 监听器', 'Relay Listeners'))
      await capture('relays')
      await chooseLocalAgent()
      await page.getByRole('button', { name: L('新建监听器', 'New Listener') }).click()
      await page.getByRole('dialog').waitFor()
      await capture('relays-create')
      await page.getByText(L('监听证书来源', 'Listener Certificate Source'), { exact: true }).scrollIntoViewIfNeeded()
      await capture('relays-transport')
      await closeDialog()
    })

    await step('plugins', async () => {
      await open('/plugins', L('已安装插件', 'Installed Plugins'))
      await capture('plugins')
      await open('/plugins/official.emby-helper', 'Emby 助手')
      await capture('plugin-detail')
      await page.locator('[data-test="plugin-tab-nodes"]').click()
      await page.locator('[data-test="plugin-agent-status-panel"]').waitFor({ timeout: 4000 })
      await capture('plugin-detail-nodes')
      await page.locator('[data-test="plugin-tab-logs"]').click()
      await page.locator('[data-test="plugin-logs-panel"]').waitFor({ timeout: 4000 })
      await page.locator('.plugin-log-list li').first().waitFor({ timeout: 4000 })
      await capture('plugin-detail-logs')
      await page.locator('[data-test="plugin-tab-maintenance"]').click()
      await page.locator('[data-test="plugin-maintenance-panel"]').waitFor({ timeout: 4000 })
      await capture('plugin-detail-maintenance')
      await open('/plugins/marketplace', L('插件市场', 'Plugin Marketplace'))
      await capture('marketplace')
      await page.getByRole('button', { name: L('列表视图', 'List View') }).click()
      await capture('marketplace-list')
      await page.getByRole('button', { name: L('卡片视图', 'Card View') }).click()
      await page.locator('[data-test="marketplace-package-community.ddns"]').click()
      await capture('marketplace-inspect')
      await page.locator('[data-test="marketplace-inspect-action"]').click()
      await page.locator('[data-test="marketplace-confirm-submit"]').waitFor()
      await capture('marketplace-install')
      let pendingInstall = false
      let installedDDNS = false
      const ddns = { plugin_id: 'community.ddns', name: '动态域名', active_version: '0.9.1' }
      await page.route('**/panel-api/plugins', (route) => json(route, {
        plugins: [...plugins, ...(pendingInstall ? [{ ...ddns, pending_operation_id: 'op-configure', pending_kind: 'configure' }] : installedDDNS ? [ddns] : [])]
      }))
      await page.route('**/panel-api/plugins/install', (route) => json(route, { message: '暂时连不上服务，请稍后重试。' }, 503))
      await page.locator('[data-test="marketplace-confirm-submit"]').click()
      await page.locator('[data-test="marketplace-action-error"]').waitFor()
      await capture('marketplace-install-error')
      await page.unroute('**/panel-api/plugins/install')
      await page.route('**/panel-api/plugins/install', (route) => {
        pendingInstall = true
        return json(route, { message: 'plugin state conflict', details: 'another plugin operation is already pending' }, 409)
      })
      await page.locator('[data-test="marketplace-confirm-submit"]').click()
      await page.locator('[data-test="marketplace-pending-status"]').waitFor()
      await capture('marketplace-pending')
      await page.route('**/panel-api/plugins/community.ddns', (route) => {
        const detail = pluginDetail(ddns.plugin_id)
        detail.plugin = { ...detail.plugin, ...ddns, pending_operation_id: 'op-configure', pending_kind: 'configure' }
        detail.package.manifest.name = ddns.name
        return json(route, detail)
      })
      await page.route('**/panel-api/plugins/community.ddns/operations', (route) => json(route, {
        operations: [{ id: 'op-configure', kind: 'configure', status: 'running', created_at: '2026-10-01T08:00:00Z', agent_results: { local: { state: 'running' } } }]
      }))
      await page.locator('[data-test="marketplace-pending-detail"]').click()
      await page.locator('[data-test="plugin-pending-progress"]').waitFor()
      await capture('plugin-operation-progress')
      await open('/plugins/marketplace', L('插件市场', 'Plugin Marketplace'))
      await page.locator('[data-test="marketplace-card-action-community.ddns"]').click()
      await page.locator('[data-test="marketplace-pending-status"]').waitFor()
      pendingInstall = false
      installedDDNS = true
      await page.locator('[data-test="marketplace-pending-refresh"]').click()
      await page.locator('[data-test="marketplace-pending-status"]').waitFor({ state: 'hidden' })
      await capture('marketplace-operation-complete')
      await closeDialog()
      await page.unroute('**/panel-api/plugins')
      await page.unroute('**/panel-api/plugins/install')
      await page.unroute('**/panel-api/plugins/community.ddns')
      await page.unroute('**/panel-api/plugins/community.ddns/operations')
      await open('/plugins/marketplace/official.waf?source=official', '网站防火墙')
      await capture('marketplace-detail')
      await open('/plugins/repositories', L('插件仓库', 'Plugin Repositories'))
      await capture('repositories')
    })

    await step('settings', async () => {
      await open('/settings', L('系统设置', 'System Settings'))
      await capture('settings')
      for (const tab of [
        { slug: '备份恢复', label: L('备份恢复', 'Backup & Restore') },
        { slug: '网络出口', label: L('网络出口', 'Network Egress') },
        { slug: '告警通知', label: L('告警通知', 'Alert Notifications') },
        { slug: '系统关于', label: L('系统关于', 'About') }
      ]) {
        await page.getByRole('button', { name: tab.label }).click()
        await capture(`settings-${tab.slug}`)
      }
    })

    await context.close()
  }
}

await browser.close()
fs.writeFileSync(path.join(outDir, 'report.json'), JSON.stringify({ baseURL, locale: captureLocale, themes, widths, failures }, null, 2))
console.log(JSON.stringify({ failures }, null, 2))
if (failures.length) process.exitCode = 1
