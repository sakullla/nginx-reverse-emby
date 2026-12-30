// Capture scenario: logs center (access, runtime, audit) and detail drawers.
// Service IDs align with the shared devMocks/areas/services.js seeds:
// #1 Emby 家庭影院, #5 Minecraft 服务器, #11 plex, #12 navidrome.

const logFixtureAccessEntries = [
  {
    timestamp: '2026-12-16T09:51:12Z',
    protocol: 'https',
    service_id: 1,
    client_ip: '203.0.113.42',
    method: 'GET',
    host: 'media.example.com',
    path: '/Videos/4821/stream.mkv',
    upstream: 'http://127.0.0.1:8096',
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
    protocol: 'https',
    service_id: 11,
    client_ip: '198.51.100.18',
    method: 'GET',
    host: 'local.plex.proxy.infra.production.aws.cloud',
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
    protocol: 'https',
    service_id: 11,
    client_ip: '198.51.100.99',
    method: 'POST',
    host: 'local.plex.proxy.infra.production.aws.cloud',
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
    protocol: 'https',
    service_id: 12,
    client_ip: '203.0.113.88',
    method: 'GET',
    host: 'local.navidrome.proxy.apps.staging.devops.net',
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
    service_id: 5,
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
    message: 'upstream dial tcp 192.168.1.13:4533: i/o timeout (service_id=12, host=local.navidrome.proxy.apps.staging.devops.net)'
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
    message: 'applied desired revision 5 (4 services, 2 TLS certs) in 18ms'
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
      id: 'aud-300',
      created_at: '2026-12-16T09:55:10Z',
      actor_id: 'admin',
      action: 'service.update',
      target_kind: 'service',
      target_id: '1',
      service_id: 1,
      result: 'succeeded',
      metadata: {
        entry_agent_id: 'local',
        frontend_url: 'https://media.example.com',
        changed_fields: ['options.security_headers', 'entry.http3_enabled']
      }
    },
    {
      id: 'aud-301',
      created_at: '2026-12-16T09:52:00Z',
      actor_id: 'admin',
      action: 'http_rule.update',
      target_kind: 'http_rule',
      target_id: 'local:11',
      service_id: 11,
      result: 'succeeded',
      metadata: {
        agent_id: 'local',
        frontend_url: 'https://local.plex.proxy.infra.production.aws.cloud',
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
      target_id: 'local:5',
      result: 'succeeded',
      metadata: {
        agent_id: 'local',
        listen_mode: 'tcp',
        listen_port: 25565
      }
    }
  ]
}

export function createFixtureState() {
  return {
    auditEvents: createLogFixtureAuditEvents()
  }
}

function withinWindow(url, timestamp) {
  const since = url.searchParams.get('since')
  const until = url.searchParams.get('until')
  const time = Date.parse(timestamp)
  return (!since || time >= Date.parse(since)) && (!until || time <= Date.parse(until))
}

export function handleApi({ route, url, pathname, method, state, json }) {
  const accessLogsMatch = pathname.match(/^\/agents\/([^/]+)\/access-logs$/)
  if (accessLogsMatch && method === 'GET') {
    const agentId = decodeURIComponent(accessLogsMatch[1])
    const proto = (url.searchParams.get('protocol') || '').trim().toLowerCase()
    const statusClass = (url.searchParams.get('status_class') || '').trim().toLowerCase()
    const serviceId = (url.searchParams.get('service_id') || url.searchParams.get('rule_id') || '').trim()
    const q = (url.searchParams.get('q') || '').trim().toLowerCase()
    const entries = logFixtureAccessEntries.filter((entry) => {
      if (!withinWindow(url, entry.timestamp)) return false
      if (proto === 'http' && entry.protocol !== 'http' && entry.protocol !== 'https') return false
      if (proto === 'l4' && entry.protocol !== 'l4') return false
      if (serviceId && String(entry.service_id) !== serviceId) return false
      if (statusClass === '2xx' && !(entry.status >= 200 && entry.status < 300)) return false
      if (statusClass === '3xx' && !(entry.status >= 300 && entry.status < 400)) return false
      if (statusClass === '4xx' && !(entry.status >= 400 && entry.status < 500)) return false
      if (statusClass === '5xx' && !(entry.status >= 500)) return false
      if (q && !JSON.stringify(entry).toLowerCase().includes(q)) return false
      return true
    })
    return json(route, { agent_id: agentId, enabled: true, total: entries.length, truncated: false, entries })
  }
  const runtimeLogsMatch = pathname.match(/^\/agents\/([^/]+)\/logs$/)
  if (runtimeLogsMatch && method === 'GET') {
    const agentId = decodeURIComponent(runtimeLogsMatch[1])
    const level = (url.searchParams.get('level') || '').trim().toLowerCase()
    const q = (url.searchParams.get('q') || '').trim().toLowerCase()
    const entries = logFixtureRuntimeEntries.filter((entry) => {
      if (!withinWindow(url, entry.timestamp)) return false
      if (level && entry.level !== level) return false
      if (q && !JSON.stringify(entry).toLowerCase().includes(q)) return false
      return true
    })
    return json(route, { agent_id: agentId, enabled: true, total: entries.length, truncated: false, entries })
  }
  if (pathname === '/access/audit-events' && method === 'GET') {
    const targetKind = (url.searchParams.get('target_kind') || '').trim().toLowerCase()
    const resultFilter = (url.searchParams.get('result') || '').trim().toLowerCase()
    const q = (url.searchParams.get('q') || '').trim().toLowerCase()
    const auditEvents = state.auditEvents.filter((evt) => {
      if (!withinWindow(url, evt.created_at)) return false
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
  if (pathname === '/access/audit-events' && method === 'DELETE') {
    const deleted = state.auditEvents.length
    state.auditEvents = []
    return json(route, { ok: true, deleted })
  }
  return undefined
}

export const steps = [
  {
    name: 'logs',
    order: 500,
    async run({ page, L, capture, open, closeDialog, chooseListMore }) {
      await open('/logs', L('日志中心', 'Log Center'))
      const accessItem = page.locator('[data-testid="access-log-row"]').filter({ visible: true }).first()
      await accessItem.waitFor({ timeout: 8000 })
      await capture('logs-access')

      // Open filter popover first, then verify clicking the node badge opens the node picker directly.
      await page.locator('[data-testid="filter-toolbar-trigger"]').click()
      const nodePicker = page.locator('[data-testid="access-filter-agent"], .logs-filter-field .node-picker').first()
      await nodePicker.waitFor({ timeout: 4000 })
      await capture('logs-access-filters')
      await page.keyboard.press('Escape')
      await nodePicker.waitFor({ state: 'hidden', timeout: 4000 })

      await page.locator('[data-testid="logs-current-node"]').click()
      const otherNode = page.locator('.resource-picker__panel [role="option"][aria-selected="false"]').first()
      await otherNode.waitFor({ timeout: 4000 })
      await capture('logs-access-node-picker')
      const previousNode = await page.locator('[data-testid="logs-current-node"]').textContent()
      await otherNode.click()
      await page.waitForFunction((name) => {
        const current = document.querySelector('[data-testid="logs-current-node"]')?.textContent
        return current && current !== name
      }, previousNode, { timeout: 4000 })
      await open('/logs', L('日志中心', 'Log Center'))
      await accessItem.waitFor({ timeout: 8000 })

      await chooseListMore('item-auto-refresh')
      await page.locator('[data-testid="logs-auto-refresh-toggle"][data-state="on"]').waitFor({ timeout: 4000 })
      await capture('logs-access-auto-refresh')
      await page.locator('[data-testid="logs-auto-refresh-toggle"]').click()

      await accessItem.click()
      await page.locator('[data-testid="log-detail-drawer"]').waitFor({ timeout: 4000 })
      await capture('logs-access-detail')
      await page.getByTestId('log-related-runtime').click()
      await page.getByTestId('runtime-log-row').first().waitFor({ timeout: 8000 })
      await capture('logs-runtime-related')
      await page.getByTestId('logs-comparison-back').click()
      await accessItem.waitFor({ timeout: 8000 })

      await page.locator('[data-testid="logs-tab-runtime"]').click()
      const runtimeItem = page.locator('[data-testid="runtime-log-row"]').filter({ visible: true }).first()
      await runtimeItem.waitFor({ timeout: 8000 })
      await capture('logs-runtime')
      await runtimeItem.locator('.logs-message-text').click()
      await page.locator('[data-testid="log-detail-drawer"]').waitFor({ timeout: 4000 })
      await capture('logs-runtime-detail')
      await closeDialog()

      await page.locator('[data-testid="logs-tab-audit"]').click()
      const auditItem = page.locator('[data-testid="audit-log-row"]').filter({ visible: true }).first()
      await auditItem.waitFor({ timeout: 8000 })
      await capture('logs-audit')
      // Click the legacy http_rule audit row (2nd item) to showcase Related Service mapping in drawer
      const legacyAuditItem = page.locator('[data-testid="audit-log-row"]').filter({ visible: true }).nth(1)
      await legacyAuditItem.locator('td').first().click()
      await page.locator('[data-testid="log-detail-drawer"]').waitFor({ timeout: 4000 })
      await capture('logs-audit-detail')
      await closeDialog()
    }
  }
]
