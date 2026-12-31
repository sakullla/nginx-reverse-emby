// Capture scenario: Service Center list (true empty 3-card starters, dense
// rows with path badge / cycle traffic / certificate expiry, filter row behind
// the 筛选 toggle with entry and via NodePickers, saved views, needs-attention filter,
// slide-over workbench create/edit/clone + confirm modal, compact cards,
// filtered empty), service detail (health strip, 4 tabs + slide-over edit,
// intent-grouped advanced options) and delete modal.
// Also checks the density target with healthy services only: >= 14 complete
// rows in the viewport at 1360x1000, >= 13 (zh-CN) / >= 12 (en-US) at 900x1000 (two-line rows),
// >= 5 at 390 with the first row completely visible within 844px, that
// every opened popover (saved views, filter row, entry NodePicker, row menu,
// page InfoTip) and the toolbar tools stay inside 0..viewport width
// (metrics.mjs popoverViewportProblems), and that the list
// never asks for /services?all, the full /agents list or per-node relay
// listener / traffic lists (record with NRE_CAPTURE_RECORD_REQUESTS=1; the
// services-first-load step holds only the first load of /services).
// Fixture IDs align with devMocks/areas/services.js (id=1 Emby, id=2 Jellyfin
// parallel cutover, id=3 cert failed, id=4 deleting, id=5 Minecraft) so the
// scenario works cleanly against both Vite dev server and preview builds.
import { isLargeScale } from '../fixtures.mjs'
import { measurePopoverRects, measureServiceToolbar, popoverViewportProblems, serviceToolbarProblems } from '../metrics.mjs'

function isAttentionService(service) {
  if (!service) return false
  if (['failed', 'degraded', 'blocked'].includes(service.status)) return true
  if (service.certificate?.state === 'error' || service.state?.certificate?.state === 'error') return true
  if (service.cutover?.last_error) return true
  return false
}

function buildFixtureServices() {
  return [
    {
      id: 1,
      kind: 'web',
      name: 'Emby 家庭影院',
      entry_agent_id: 'local',
      enabled: true,
      status: 'active',
      status_reason: '',
      tags: ['media', 'emby'],
      entry: { frontend_url: 'https://media.example.com', redirect_http_to_https: true, redirect_http_status: 301 },
      backends: [{ url: 'http://127.0.0.1:8096' }],
      load_balancing: { strategy: 'adaptive' },
      routing: { path_mode: 'auto' },
      options: { proxy_redirect: true },
      revision: 3,
      updated_at: '2026-12-16T08:00:00Z',
      path: { requested: 'auto', mode: 'direct', summary: 'local → backend', determined: true },
      certificate: { state: 'ready', domain: 'media.example.com', not_after: '2027-06-01' },
      traffic: { used_bytes: 1024 * 1024 * 1024 * 12.4, cycle_start: '2026-12-01T00:00:00Z', cycle_end: '2027-01-01T00:00:00Z' },
      client_check: { confirmed: true, confirmed_at: '2026-12-15T10:00:00Z', stale: false },
      nodes: [
        { agent_id: 'local', name: '本机 Agent', roles: ['entry'], state: 'applied', applied_revision: 3, required_revision: 3, online: true }
      ],
      checks: [
        { kind: 'apply', agent_id: 'local', status: 'ok', checked_at: '2026-12-16T08:00:00Z', stale: false }
      ]
    },
    {
      id: 2,
      kind: 'web',
      name: 'Jellyfin 平滑切换',
      entry_agent_id: 'edge-hk',
      service_agent_id: 'local',
      enabled: true,
      status: 'pending',
      status_reason: 'entry cutover in progress',
      tags: ['media', 'jellyfin'],
      entry: { frontend_url: 'https://jf.example.com', redirect_http_to_https: true, redirect_http_status: 301 },
      backends: [{ url: 'http://192.168.10.24:8096' }],
      load_balancing: { strategy: 'adaptive' },
      routing: { path_mode: 'relay', relay_layers: [[1], [2]], managed_listener_id: 1, relay_listen_port: 40001 },
      options: { proxy_redirect: true, pass_proxy_headers: true },
      egress_profile_id: 1,
      policy_ref: { id: 'policy:official.waf:default' },
      revision: 4,
      updated_at: '2026-12-16T08:00:00Z',
      path: { requested: 'relay', mode: 'relay', summary: 'edge-hk → relay → local', determined: true },
      certificate: { state: 'ready', domain: 'jf.example.com', not_after: '2026-12-28' },
      traffic: { used_bytes: 1024 * 1024 * 460, cycle_start: '2026-12-01T00:00:00Z', cycle_end: '2027-01-01T00:00:00Z' },
      client_check: { confirmed: false, confirmed_at: '2026-12-15T10:00:00Z', stale: true },
      cutover: {
        mode: 'parallel',
        phase: 'waiting',
        from_agent_id: 'local',
        to_agent_id: 'edge-hk',
        new_entry_ready: true,
        old_entry_serving: true,
        awaiting_completion: true,
        last_error: ''
      },
      nodes: [
        { agent_id: 'edge-hk', name: '香港边缘节点', roles: ['entry'], state: 'applied', applied_revision: 4, required_revision: 4, online: true },
        { agent_id: 'local', name: '本机 Agent', roles: ['relay', 'previous_entry'], state: 'applied', applied_revision: 4, required_revision: 4, online: true }
      ],
      checks: [
        { kind: 'apply', agent_id: 'edge-hk', status: 'ok', checked_at: '2026-12-16T08:00:00Z', stale: false },
        { kind: 'certificate', agent_id: 'edge-hk', target: 'jf.example.com', status: 'ok', checked_at: '2026-12-16T08:00:00Z', stale: false },
        { kind: 'cutover', agent_id: 'edge-hk', status: 'pending', checked_at: '2026-12-16T08:00:00Z', stale: false },
        { kind: 'probe', agent_id: 'local', target: 'http://192.168.10.24:8096', status: 'ok', message: 'reachable', checked_at: '2026-12-15T09:00:00Z', stale: true }
      ]
    },
    {
      id: 3,
      kind: 'web',
      name: '证书签发失败',
      entry_agent_id: 'local',
      enabled: true,
      status: 'degraded',
      status_reason: 'certificate: ACME DNS challenge failed',
      tags: ['https'],
      entry: { frontend_url: 'https://broken-cert.example.com' },
      backends: [{ url: 'http://127.0.0.1:3000' }],
      load_balancing: { strategy: 'adaptive' },
      routing: { path_mode: 'auto' },
      options: { proxy_redirect: true },
      revision: 2,
      updated_at: '2026-12-16T07:45:00Z',
      path: { requested: 'auto', mode: 'direct', summary: 'local → backend', determined: true },
      certificate: { state: 'error', domain: 'broken-cert.example.com', last_error: 'ACME DNS challenge failed' },
      nodes: [
        { agent_id: 'local', name: '本机 Agent', roles: ['entry'], state: 'applied', applied_revision: 2, required_revision: 2, online: true }
      ],
      checks: [
        { kind: 'certificate', agent_id: 'local', target: 'broken-cert.example.com', status: 'failed', message: 'ACME DNS challenge failed', checked_at: '2026-12-16T07:45:00Z', stale: false }
      ]
    },
    {
      id: 5,
      kind: 'port',
      name: 'Minecraft 服务器',
      entry_agent_id: 'local',
      enabled: true,
      status: 'active',
      status_reason: '',
      tags: ['TCP', 'game'],
      entry: { protocol: 'tcp', listen_host: '0.0.0.0', listen_port: 25565, listen_mode: 'tcp' },
      backends: [{ host: '192.168.1.20', port: 25565 }],
      load_balancing: { strategy: 'round_robin' },
      routing: { path_mode: 'relay', relay_layers: [[2]] },
      options: {},
      revision: 1,
      updated_at: '2026-12-16T07:30:00Z',
      path: { requested: 'auto', mode: 'relay', summary: 'local → relay → backend', determined: true },
      nodes: [
        { agent_id: 'local', name: '本机 Agent', roles: ['entry'], state: 'applied', applied_revision: 1, required_revision: 1, online: true }
      ],
      checks: []
    }
  ]
}

const DIAG_RESULT = {
  summary: { sent: 3, succeeded: 3, failed: 0, avg_latency_ms: 21 },
  relay_paths: [{
    path: [1],
    selected: true,
    success: true,
    latency_ms: 21,
    hops: [
      { from: 'client', to_listener_name: 'hk-relay-1', success: true, latency_ms: 9 },
      { from_listener_name: 'hk-relay-1', to: '192.168.10.24:8096', success: true, latency_ms: 12 }
    ]
  }],
  backends: [{
    backend: 'http://192.168.10.24:8096',
    summary: { sent: 3, succeeded: 3, failed: 0, avg_latency_ms: 21, quality: '极佳' },
    adaptive: { preferred: true, latency_ms: 20, stability: 0.99, recent_succeeded: 64, recent_failed: 0 }
  }],
  samples: [
    { attempt: 1, backend: 'http://192.168.10.24:8096', status_code: 200, success: true, latency_ms: 20 }
  ]
}

// Overview conclusions that combine two problems: the headline keeps its own
// fix, the second notice adds one, and no action is offered twice.
// `buttons` are the test ids expected in the conclusion, in order.
function buildOverviewStates() {
  const inDays = (days) => new Date(Date.now() + days * 86_400_000).toISOString()
  const node = (extra) => ({ agent_id: 'local', name: '本机 Agent', roles: ['entry'], state: 'applied', online: true, applied_revision: 4, required_revision: 4, ...extra })
  const base = {
    status: 'active', status_reason: '', enabled: true, cutover: null, checks: [], issues: [], nodes: [node()], state: {},
    // An off-route probe is discarded. Keep the configured target and the test result together.
    backends: [{ url: 'http://192.168.1.20:8096' }], entry_agent_id: 'local', path: { mode: 'direct', determined: true },
    certificate: { state: 'ready', domain: 'emby.example.com', certificate_id: 1, not_after: inDays(5.5) },
    health: null, options: {}, listen_error: null, performance_hint: null, remediations: [],
    client_check: { confirmed: true, confirmed_at: inDays(-1) }
  }
  const policy = { health_check: { interval_seconds: 10, timeout_seconds: 3, failures: 3, recoveries: 2, path: '/health' } }
  const cutover = (extra) => ({
    ...base,
    status: 'degraded',
    status_reason: 'cutover incomplete: bind: address already in use',
    certificate: { ...base.certificate, not_after: inDays(90) },
    nodes: [node(), node({ agent_id: 'edge-hk', name: '香港边缘节点', roles: ['previous_entry'] })],
    cutover: {
      mode: 'parallel', phase: 'waiting', from_agent_id: 'edge-hk', to_agent_id: 'local', old_entry_serving: true,
      new_entry_ready: false, awaiting_completion: false, last_error: 'bind: address already in use', ...extra
    }
  })
  const rejected = cutover()
  rejected.nodes[0] = node({ state: 'failed', message: 'bind: address already in use' })
  const [certificate, diagnose, more] = ['overview-open-certificate', 'overview-open-diagnostics', 'overview-more-issues']
  return [
    {
      name: 'backend-unhealthy-cert',
      buttons: ['health-attention-backend-health', 'health-edit-backend', certificate, diagnose],
      service: { ...base, options: policy, health: { agent_id: 'local', healthy: 0, unhealthy: 1, unknown: 0, targets: [{ backend: 0, state: 'unhealthy', reason: 'unexpected_status', status_code: 503, checked_at: inDays(-0.01), latency_ms: 5 }] } }
    },
    {
      name: 'backend-unreachable-cert',
      buttons: ['health-attention-probe', certificate, diagnose],
      service: { ...base, checks: [{ kind: 'probe', status: 'failed', agent_id: 'local', target: 'http://192.168.1.20:8096', message: 'connection refused', checked_at: inDays(-0.01) }] }
    },
    {
      name: 'backend-unknown-cert',
      buttons: ['health-attention-backend-health', certificate, diagnose],
      service: { ...base, options: policy, health: { agent_id: 'local', healthy: 0, unhealthy: 0, unknown: 1, targets: [{ backend: 0, state: 'unknown' }] } }
    },
    { name: 'unverified-cert', buttons: ['health-attention-verify', certificate], service: { ...base, client_check: null } },
    {
      name: 'waiting-cert',
      buttons: ['health-sync-progress', certificate],
      service: { ...base, status: 'pending', nodes: [node({ state: 'pending', applied_revision: 3 })] }
    },
    { name: 'cutover-replace-failed', buttons: ['cutover-retry-btn', diagnose, more], service: cutover({ mode: 'replace', old_entry_serving: false }) },
    { name: 'cutover-parallel-failed', buttons: ['cutover-retry-btn', 'cutover-cancel-btn', diagnose, more], service: cutover() },
    { name: 'cutover-parallel-rejected', buttons: ['overview-node-link', 'cutover-retry-btn', 'cutover-cancel-btn', diagnose, more], service: rejected }
  ]
}

export const steps = [
  {
    name: 'service-overview-states',
    order: 306,
    async run({ page, open, capture }) {
      if (isLargeScale) return
      await open('/services/1', 'Emby')
      if (!await page.locator('script[src$="/@vite/client"]').count()) return
      const mockModule = /\/src\/api\/devMocks\/areas\/services\.js/
      let current = {}
      // The DEV runtime answers in the page, so replace the reply there.
      const override = async (route) => {
        const response = await route.fetch()
        const body = await response.text()
        await route.fulfill({
          response,
          body: `${body}\n;{ const reply = fetchService; fetchService = async (id) => ({ ...await reply(id), ...${JSON.stringify(current)} }) }\n`
        })
      }
      const menu = page.locator('[data-testid="detail-more-menu"] .base-menu__trigger')
      const menuItems = async () => {
        await menu.press('Enter')
        await page.locator('[data-menu-item="ai"]').waitFor({ timeout: 4000 })
        return page.locator('[data-menu-item]').evaluateAll(items => items.map(item => item.dataset.menuItem))
      }
      const expectSame = (label, actual, expected) => {
        if (actual.join() !== expected.join()) throw new Error(`${label}: ${actual.join()} instead of ${expected.join()}`)
      }
      await page.route(mockModule, override)
      try {
        for (const { name, service, buttons } of buildOverviewStates()) {
          current = service
          await open('/services/1', 'Emby')
          const actions = page.locator('[data-testid="service-health-strip"] .svc-overview__actions')
          await actions.locator(`[data-testid="${buttons.at(-1)}"]`).waitFor({ timeout: 8000 })
          expectSame(name, await actions.locator('button, a').evaluateAll(items => items.map(item => item.dataset.testid || item.parentElement.dataset.testid)), buttons)
          const certificates = await page.locator('[data-testid="overview-open-certificate"]').count()
          if (certificates !== 1) throw new Error(`${name}: ${certificates} certificate links`)
          await capture(`service-overview-${name}`)
        }
        // The last state is a failed cutover: its retry is on the page already.
        expectSame('overview menu', await menuItems(), ['clone', 'ai', 'toggle-enabled', 'delete'])
        await capture('service-overview-menu')
        await page.keyboard.press('Escape')
        await page.locator('[role="tab"]').nth(2).click()
        await page.locator('[data-testid="service-traffic-tab"]').waitFor({ timeout: 5000 })
        expectSame('traffic menu', await menuItems(), ['clone', 'retry', 'diagnose', 'alerts', 'ai', 'toggle-enabled', 'delete'])
        await capture('service-activity-menu')
        await page.keyboard.press('Escape')
      } finally {
        await page.unroute(mockModule, override)
      }
    }
  },
  {
    name: 'service-versions',
    order: 307,
    async run({ page, open, capture }) {
      if (isLargeScale) return
      await open('/services/1?tab=overview', 'Emby')
      if (!await page.locator('script[src$="/@vite/client"]').count()) return
      const monitor = page.getByTestId('service-monitoring')
      await monitor.locator('details[data-attention] summary').first().press('Enter')
      await monitor.scrollIntoViewIfNeeded()
      await capture('service-monitoring')
      await page.locator('[role="tab"]').nth(4).press('Enter')
      const review = page.getByTestId('preview-restore').first()
      await review.scrollIntoViewIfNeeded()
      await capture('service-versions')
      await review.press('Enter')
      await page.locator('.modal [data-testid="service-impact"]').waitFor({ timeout: 12000 })
      await capture('service-restore')
      await page.keyboard.press('Escape')
      await page.locator('[role="tab"]').nth(1).click()
      await page.getByTestId('health-policy').scrollIntoViewIfNeeded()
      await capture('service-monitoring-policy')

      // Change the same target in the Vite fixture and the unsaved form.
      const target = page.getByTestId('web-backend-url-1').locator('input')
      await target.fill('http://draft.example.com:8096')
      await page.evaluate(async () => {
        // Use the app's DEV runtime. A direct import of the leaf module after
        // Vite HMR can create a second in-memory service store without ?t=.
        const mock = await import('/src/api/devRuntime.js')
        const { serviceInputFromView } = await import('/src/api/serviceModel.js')
        const current = await mock.fetchService(1)
        const input = serviceInputFromView(current)
        input.backends[1].url = 'http://current.example.com:8096'
        await mock.updateService(1, input, { version: current.version })
      })
      await page.getByTestId('editor-save-btn').press('Enter')
      const choose = page.getByTestId('choose-backends-latest')
      await choose.waitFor({ timeout: 12000 })
      await choose.focus()
      await capture('service-conflicting-backends')
      await choose.press('Enter')
      await page.getByTestId('service-confirm-save-content').waitFor({ state: 'hidden' })
      if (await target.inputValue() !== 'http://current.example.com:8096') throw new Error('Backend conflict choice was lost')
    }
  },
  {
    // Only the first load of the list, so the request recorder shows exactly
    // what it costs (no /services?all, /agents, per-node relay or traffic lists).
    name: 'services-first-load',
    order: 299,
    async run({ page, open }) {
      await page.evaluate(() => localStorage.removeItem('nre_services_view_mode')).catch(() => {})
      await open('/services', 'Emby')
      await page.locator('[data-testid="services-data-table"]').waitFor({ timeout: 10000 })
      await page.waitForTimeout(600)
    }
  },
  {
    name: 'services',
    order: 300,
    async run({ page, width, L, json, capture, open, withMockFlags, openListMore, closeListMore, chooseListMore }) {
      // The default fixture services (Emby 家庭影院, …) do not exist in the
      // scale fleet; scale.mjs captures the services list at scale instead.
      if (isLargeScale) return
      const services = buildFixtureServices()
      let returnEmptyServices = false

      const routeHandler = async (route) => {
        const request = route.request()
        const method = request.method()
        const url = new URL(request.url())
        const pathname = url.pathname.replace(/^\/panel-api/, '') || '/'

        if (pathname === '/info' && method === 'GET') {
          return json(route, { app_version: '2.0.0', traffic_stats_enabled: true, local_agent_enabled: true })
        }
        if (pathname === '/services' && method === 'GET') {
          if (returnEmptyServices) {
            return json(route, { services: [], total: 0, page: 1, page_size: 20, counts: { all: 0, web: 0, port: 0, attention: 0 } })
          }
          const kind = (url.searchParams.get('kind') || '').trim().toLowerCase()
          const status = (url.searchParams.get('status') || '').trim().toLowerCase()
          const q = (url.searchParams.get('q') || '').trim().toLowerCase()
          // relay_listener_id: one id or a comma list (any of the listeners).
          const listenerIds = (url.searchParams.get('relay_listener_id') || '').split(',').map(Number).filter(Boolean)
          const usesListener = (item) => [item.routing?.managed_listener_id, ...(item.routing?.relay_layers || []).flat()]
            .some((id) => listenerIds.includes(Number(id)))
          const counts = {
            all: services.length,
            web: services.filter((item) => item.kind === 'web').length,
            port: services.filter((item) => item.kind === 'port').length,
            attention: services.filter(isAttentionService).length
          }
          const filtered = services.filter((item) => {
            if (kind && item.kind !== kind) return false
            if (status === 'attention') {
              if (!isAttentionService(item)) return false
            } else if (status && item.status !== status) {
              return false
            }
            if (q && !item.name.toLowerCase().includes(q)) return false
            if (listenerIds.length && !usesListener(item)) return false
            return true
          })
          const tags = {}
          for (const item of filtered) for (const tag of item.tags || []) tags[tag] = (tags[tag] || 0) + 1
          const pageSize = Number(url.searchParams.get('page_size')) || 50
          return json(route, { services: filtered, total: filtered.length, page: 1, page_size: pageSize, counts, facets: { tags } })
        }
        if (pathname === '/relay-listeners/options' && method === 'GET') {
          const all = [
            { id: 1, name: 'jf-auto-relay', agent_id: 'local', agent_name: '本机 Agent', host: 'local.example.com', port: 40001, enabled: true, status: 'active', tags: [] },
            { id: 2, name: 'hk-shared-relay', agent_id: 'edge-hk', agent_name: '香港边缘节点', host: 'hk.example.com', port: 40002, enabled: true, status: 'active', tags: [] }
          ]
          const ids = (url.searchParams.get('ids') || '').split(',').map(Number).filter(Boolean)
          const items = ids.length ? all.filter((item) => ids.includes(item.id)) : all
          return json(route, { items, total: items.length, page: 1, page_size: 50 })
        }
        const detailMatch = pathname.match(/^\/services\/(\d+)$/)
        if (detailMatch && method === 'GET') {
          const found = services.find((item) => item.id === Number(detailMatch[1]))
          if (found) return json(route, { service: found })
        }
        if (pathname.match(/^\/services\/\d+\/diagnose$/) && method === 'POST') {
          return json(route, { ok: true, task_id: 'diag-capture-1', task: { id: 'diag-capture-1', agent_id: 'local', state: 'completed', result: DIAG_RESULT } }, 202)
        }
        if (pathname.match(/^\/agents\/[^/]+\/tasks\/diag-capture-1$/) && method === 'GET') {
          return json(route, { task: { id: 'diag-capture-1', agent_id: 'local', state: 'completed', result: DIAG_RESULT } })
        }
        if (pathname.match(/^\/agents\/[^/]+\/traffic\/summary$/) && method === 'GET') {
          return json(route, {
            used_bytes: 1024 * 1024 * 850,
            policy: { direction: 'both' },
            services: [{ scope_type: 'service', scope_id: '2', rx_bytes: 1024 * 1024 * 140, tx_bytes: 1024 * 1024 * 320, accounted_bytes: 1024 * 1024 * 460 }]
          })
        }
        if (pathname.match(/^\/agents\/[^/]+\/traffic\/trend$/) && method === 'GET') {
          return json(route, {
            points: [
              { bucket_start: '2026-12-12T00:00:00Z', rx_bytes: 1024 * 1024 * 20, tx_bytes: 1024 * 1024 * 50, accounted_bytes: 1024 * 1024 * 70 },
              { bucket_start: '2026-12-13T00:00:00Z', rx_bytes: 1024 * 1024 * 35, tx_bytes: 1024 * 1024 * 75, accounted_bytes: 1024 * 1024 * 110 }
            ]
          })
        }
        if (pathname === '/egress-profiles' && method === 'GET') {
          return json(route, { profiles: [{ id: 1, name: 'HK Residential' }] })
        }
        if (pathname.match(/^\/agents\/[^/]+\/logs\/access$/) && method === 'GET') {
          return json(route, { enabled: true, total: 0, truncated: false, entries: [] })
        }
        return route.fallback()
      }

      // Open popovers (and the toolbar tools they hang from) must stay inside
      // 0..viewport width; content pushed off the left edge does not show up
      // in the capture overflow check.
      const popoverProblems = []
      const TOOLBAR_TOOLS = [
        '[data-testid="services-filters"] .filter-toolbar__tools',
        '[data-testid="services-filters"] [data-testid="filter-toolbar-trigger"]',
        '[data-testid="services-filters"] [data-testid="list-more-trigger"]'
      ]
      const checkPopovers = async (name, selectors, required = selectors) => {
        const measure = await measurePopoverRects(page, selectors)
        const problems = popoverViewportProblems(measure, { name, width, required })
        if (problems.length) popoverProblems.push(...problems)
        console.log(`services popovers @${width} ${name}: ${measure.rects.map((rect) => `${rect.selector}=${rect.left}..${rect.right}`).join(', ')}`)
      }

      const openRowMenuAndSelect = async (rowTestId, itemId) => {
        const row = page.locator(`[data-testid="${rowTestId}"]`)
        await row.locator('.base-menu__trigger').click()
        const menuItem = row.locator(`[data-menu-item="${itemId}"]`)
        await menuItem.waitFor({ timeout: 4000 })
        await checkPopovers(`services-row-menu-${itemId}`, [`[data-testid="${rowTestId}"] .base-menu__panel`])
        await menuItem.click()
      }

      const closeWorkbenchDrawer = async () => {
        const drawer = page.locator('[data-testid="service-workbench-drawer"]')
        if (!(await drawer.isVisible().catch(() => false))) return
        const cancelBtn = drawer.locator('[data-testid="wizard-cancel-btn"]')
        if (await cancelBtn.isVisible().catch(() => false)) {
          await cancelBtn.click()
        } else {
          await drawer.locator('.drawer__close').click()
        }
        await drawer.waitFor({ state: 'hidden', timeout: 5000 })
      }

      await page.route('**/panel-api/**', routeHandler)
      const densityProblems = []
      try {
        // 0. True Empty State (3 plain-language scenario starter cards).
        // DEV builds read the in-browser mocks, preview builds the route handler above.
        await open('/services', L('发布服务', 'Publish Service'))
        returnEmptyServices = true
        await withMockFlags({ emptyServices: true }, async () => {
          await page.locator('[data-testid="services-empty"]').waitFor({ timeout: 20000 })
          await page.locator('[data-testid="services-example-web"]').waitFor({ timeout: 5000 })
          await page.locator('[data-testid="services-example-port"]').waitFor({ timeout: 5000 })
          await page.locator('[data-testid="services-example-proxy"]').waitFor({ timeout: 5000 })
          await capture('services-empty')
        }, { urlPath: '/services' })
        returnEmptyServices = false

        // 1. Populated list: compact rows (default view) + mid-width backend check
        await page.evaluate(() => localStorage.removeItem('nre_services_view_mode'))
        const measureDensity = () => page.evaluate(() => {
          const rows = [...document.querySelectorAll('[data-testid="services-data-table"] [data-testid]')]
            .filter((el) => /^service-row-\d+$/.test(el.dataset.testid))
          // The bottom navigation of narrow layouts covers the last rows.
          const nav = document.querySelector('[data-testid="bottom-nav"]')
          const limit = nav?.getClientRects().length ? nav.getBoundingClientRect().top : window.innerHeight
          const fullyVisible = rows.filter((el) => {
            const rect = el.getBoundingClientRect()
            return rect.height > 0 && rect.top >= 0 && rect.bottom <= limit
          })
          const first = rows[0]?.getBoundingClientRect()
          const firstBackend = rows[0]?.querySelector('[data-testid="service-row-backend"]')?.getBoundingClientRect()
          return {
            total: rows.length,
            visible: fullyVisible.length,
            firstTop: first ? Math.round(first.top) : null,
            firstBottom: first ? Math.round(first.bottom) : null,
            firstInViewport: Boolean(first && first.top >= 0 && first.top < window.innerHeight),
            firstFullyVisiblePhone: Boolean(first && first.height > 0 && first.top >= 0 && first.bottom <= Math.min(window.innerHeight, 844)),
            backendVisible: Boolean(firstBackend && firstBackend.width > 0 && firstBackend.height > 0)
          }
        })
        // The density target is about healthy services; problems add a line each.
        const density = await withMockFlags({ allHealthy: true }, async () => {
          await page.locator('[data-testid="services-data-table"]').waitFor({ timeout: 20000 })
          await page.waitForTimeout(600)
          return measureDensity()
        }, { urlPath: '/services' })
        await open('/services', 'Emby 家庭影院')
        await page.locator('[data-testid="services-group-attention"]').waitFor({ timeout: 10000 })
        await page.locator('.services-list-page__pending').first().waitFor({ state: 'detached', timeout: 10000 })
        // R6 density gate (baseline 08a0c0dc: 11 at 1360 and 900, 4 at 390):
        // >= 14 complete rows at 1360, >= 13 (zh-CN) / 12 (en-US) at 900 and
        // >= 5 at 390. Longer en-US labels may cost a row at 900.
        const zh = L('zh', 'en') === 'zh'
        const minRows = width >= 1360 ? 14 : width >= 900 ? (zh ? 13 : 12) : width <= 390 ? 5 : 0
        if (minRows && density.visible < minRows) {
          densityProblems.push(`expected >= ${minRows} service rows in the viewport at ${width}px, got ${density.visible}/${density.total}`)
        }
        if (width <= 390 && !density.firstFullyVisiblePhone) {
          densityProblems.push(`first service row is not completely visible within 844px at ${width}px (top=${density.firstTop}, bottom=${density.firstBottom})`)
        }
        if (width >= 1024 && !density.backendVisible) {
          densityProblems.push(`backend target summary is hidden at ${width}px`)
        }
        console.log(`services density @${width}: ${density.visible}/${density.total} rows visible, first=(${density.firstTop}..${density.firstBottom}), backendVisible=${density.backendVisible}`)
        const toolbar = await measureServiceToolbar(page)
        densityProblems.push(...serviceToolbarProblems(toolbar, width))
        console.log(`services toolbar @${width}: ${toolbar.controls} controls, oneLine=${toolbar.oneLine}, ${toolbar.columns} columns`)
        await capture('services-list')
        if (width <= 390) {
          const facts = page.locator('[data-testid="service-row-1"] [data-testid="service-row-more"]')
          await facts.click()
          await page.locator('[data-testid="service-row-1"] [data-testid="service-row-backend"]').waitFor({ timeout: 5000 })
          await capture('services-list-expanded')
          await facts.click()
        }
        await checkPopovers('services-list-tools', TOOLBAR_TOOLS)

        // 1a. A click on the row opens the panel; Escape closes it.
        await page.locator('[data-testid="service-row-1"] [data-testid="service-row-status"]').click()
        await page.locator('[data-testid="service-quick-inspect-drawer"]').waitFor({ timeout: 5000 })
        await page.locator('[data-testid="quick-inspect-topology"]').waitFor({ timeout: 5000 })
        await capture('services-quick-inspect')
        await page.keyboard.press('Escape')
        await page.locator('[data-testid="service-quick-inspect-drawer"]').waitFor({ state: 'hidden', timeout: 4000 })

        // "More" holds bulk selection, layout, sorting and the saved views.
        await openListMore()
        await checkPopovers('services-more', ['[data-testid="list-more-panel"]'])
        await capture('services-more')
        // The end-of-page shot scrolls, which already closes the menu.
        if (await page.locator('[data-testid="list-more-panel"]').isVisible()) await closeListMore()

        // 1b. Needs-attention category (?status=attention)
        const attentionBtn = page.locator('[data-testid="services-attention-filter"]')
        await attentionBtn.waitFor({ timeout: 5000 })
        await attentionBtn.click()
        await page.waitForURL(/status=attention/)
        await page.locator('[data-testid="service-row-attention"]').first().waitFor({ timeout: 5000 })
        await capture('services-attention')
        await page.locator('[data-testid="services-filters"] .filter-toolbar__segments [data-value="all"]').click()
        await page.locator('[data-testid="service-row-1"]').waitFor({ timeout: 5000 })

        // 1c. Slide-Over Workbench Drawer: Create (first screen + compact preflight bar)
        await page.locator('[data-testid="services-create"]').click()
        await page.locator('[data-testid="service-workbench-drawer"]').waitFor({ timeout: 5000 })
        await page.locator('[data-testid="workbench-core-section"]').waitFor({ timeout: 5000 })
        await page.locator('[data-testid="frontend-host-input"]').waitFor({ timeout: 5000 })
        await capture('services-workbench-create')
        await closeWorkbenchDrawer()

        // 1d. Slide-Over Workbench Drawer: Edit (⋯ menu) + Confirm Save Modal (entry node migration)
        await openRowMenuAndSelect('service-row-1', 'edit')
        await page.locator('[data-testid="service-workbench-drawer"]').waitFor({ timeout: 5000 })
        await page.locator('[data-testid="editor-save-btn"]').waitFor({ timeout: 5000 })
        await capture('services-workbench-edit')

        // Switch the entry node (NodePicker) to show the cutover choice in the confirm modal
        const entrySelectTrigger = page.locator('[data-testid="editor-entry-agent-select"] .resource-picker__trigger')
        if (await entrySelectTrigger.isVisible().catch(() => false)) {
          await entrySelectTrigger.click()
          const alternateOption = page.locator('.resource-picker__panel [role="option"]:not([aria-selected="true"]):not([aria-disabled="true"])').first()
          await alternateOption.waitFor({ timeout: 4000 })
          await alternateOption.click()
          await page.locator('[data-testid="editor-save-btn"]:not([disabled])').waitFor({ timeout: 5000 })
          await page.locator('[data-testid="editor-save-btn"]').click()
          await page.locator('[data-testid="service-confirm-save-content"]').waitFor({ timeout: 5000 })
          await page.locator('[data-testid="confirm-cutover-picker"]').waitFor({ timeout: 5000 })
          await page.locator('[data-testid="confirm-human-changes"]').waitFor({ timeout: 5000 })
          await capture('services-confirm-save-modal')
          await page.keyboard.press('Escape')
          await page.locator('[data-testid="service-confirm-save-content"]').waitFor({ state: 'hidden', timeout: 4000 })
          await page.locator('[data-testid="editor-reset-btn"]').click()
        }
        await closeWorkbenchDrawer()

        // 1e. Slide-Over Workbench Drawer: Clone
        await openRowMenuAndSelect('service-row-1', 'clone')
        await page.locator('[data-testid="service-workbench-drawer"]').waitFor({ timeout: 5000 })
        await page.locator('[data-testid="workbench-clone-notice"]').waitFor({ timeout: 5000 })
        await capture('services-workbench-clone')
        await closeWorkbenchDrawer()

        // 2. Filters: entry node picker open, then saved views.
        await page.locator('[data-testid="services-filters"] [data-testid="filter-toolbar-trigger"]').click()
        await page.locator('[data-testid="services-filter-agent"]').waitFor({ timeout: 5000 })
        await capture('services-filter-row-open')
        const filterPanel = page.locator('[data-testid="filter-toolbar-panel"], [data-testid="filter-toolbar-drawer"]')
        if (await page.locator('[data-testid="filter-toolbar-panel"]').count()) {
          await checkPopovers('services-filter-row-open', ['[data-testid="filter-toolbar-panel"]', ...TOOLBAR_TOOLS])
        }
        await page.locator('[data-testid="services-filter-agent"] .resource-picker__trigger').click()
        await page.locator('.resource-picker__panel [role="option"]').first().waitFor({ timeout: 5000 })
        await capture('services-filter-panel')
        await checkPopovers('services-filter-panel', ['.resource-picker__panel'])
        // Picking a node keeps the panel open and adds a removable condition.
        await page.locator('.resource-picker__panel input').first().fill('Agent')
        await page.locator('.resource-picker__panel [role="option"][data-key="local"]').first().click()
        await page.waitForURL(/agent_id=local/)
        await page.locator('[data-testid="filter-chip-agent_id"]').waitFor({ state: 'attached', timeout: 5000 })
        await page.locator('[data-testid="filter-toolbar-done"]').click()
        await filterPanel.first().waitFor({ state: 'hidden', timeout: 4000 })
        await page.locator('[data-testid="services-search-summary"]').waitFor({ timeout: 5000 })
        await capture('services-filtered')

        await chooseListMore('item-saved-views')
        await page.locator('[data-testid="services-saved-views-panel"]').waitFor({ timeout: 4000 })
        await page.locator('[data-testid="services-view-name"]').fill(L('需关注的网站', 'Websites needing attention'))
        await capture('services-saved-views')
        await checkPopovers('services-saved-views', ['[data-testid="services-saved-views-panel"]', ...TOOLBAR_TOOLS])
        await page.keyboard.press('Escape')
        await page.locator('[data-testid="services-saved-views-panel"]').waitFor({ state: 'hidden', timeout: 4000 }).catch(() => {})
        await page.locator('[data-testid="services-summary-reset"]').click()
        await page.locator('[data-testid="filter-chip-agent_id"]').waitFor({ state: 'detached', timeout: 4000 })

        // 2b. Bulk selection from the menu, left through the bulk bar
        await chooseListMore('bulk')
        await page.locator('[data-testid="resource-row-select"]').first().check()
        await capture('services-bulk')
        await page.locator('[data-bulk-action="cancel"]').click()
        await page.locator('[data-testid="resource-row-select"]').first().waitFor({ state: 'detached', timeout: 4000 })

        // 3. Card view
        await chooseListMore('view-cards')
        await page.locator('[data-testid="services-cards-grid"]').waitFor({ timeout: 5000 })
        await capture('services-cards')
        await chooseListMore('view-list')
        await page.locator('[data-testid="services-data-table"]').waitFor({ timeout: 5000 })

        // 4. Port Kind Filter
        await page.locator('[data-testid="services-filters"] .filter-toolbar__segments [data-value="port"]').click()
        await page.waitForURL(/kind=port/)
        await capture('services-port')

        // 5. Filtered Empty State
        await open('/services?q=nonexistent-service-xyz', L('未找到与「nonexistent-service-xyz」匹配的服务', 'No services matching “nonexistent-service-xyz”'))
        await capture('services-filtered-empty')

        // 6. Legacy /rules redirect check
        await open('/rules', 'Emby 家庭影院')
        await page.waitForURL(/kind=web/)

        // 7. Service Detail: Overview tab (id=2 Jellyfin parallel cutover + unified runtime path + alerts/Telegram linkage)
        await open('/services/2', 'Jellyfin 平滑切换')
        await page.locator('[data-testid="service-health-strip"]').waitFor({ timeout: 5000 })
        await page.locator('[data-testid="overview-runtime-card"]').waitFor({ timeout: 5000 })
        await page.locator('[data-testid="service-topology-diagram"]').waitFor({ timeout: 5000 })
        await page.locator('[data-testid="overview-details"]').waitFor({ timeout: 5000 })
        await capture('service-detail-overview')
        // 7a. Ids, tags, verification command and alert coverage open on demand.
        const detailsToggle = page.locator('[data-testid="overview-details"] .workbench-section__trigger')
        await detailsToggle.click()
        await page.locator('[data-testid="overview-alerts-card"]').waitFor({ timeout: 5000 })
        await capture('service-detail-overview-details')
        await detailsToggle.click()
        // 7c. A failed service leads with its reason and the fix; a working
        // one shows neither.
        await open('/services/3', '证书签发失败')
        await page.locator('[data-testid="overview-failure-reason"]').waitFor({ timeout: 5000 })
        await capture('service-detail-failed')
        await open('/services/5', 'Minecraft 服务器')
        await page.locator('[data-testid="overview-diagnostics-shortcut"]').waitFor({ timeout: 5000 })
        await capture('service-detail-healthy')
        await open('/services/2', 'Jellyfin 平滑切换')

        // 7b. Detail top "Edit Configuration" button opens unified slide-over workbench
        await page.locator('[data-testid="detail-edit-btn"]').click()
        await page.locator('[data-testid="service-workbench-drawer"]').waitFor({ timeout: 5000 })
        await closeWorkbenchDrawer()

        // 8. Detail: Settings Tab (?tab=settings renders unified workbench form + danger zone)
        await page.locator('[role="tab"]').nth(1).click()
        await page.locator('[data-testid="service-settings-editor"]').waitFor({ timeout: 5000 })
        await capture('service-detail-settings')

        // 8b. Settings: open 后端连接 (TLS, timeouts in seconds)
        await page.locator('[data-test="workbench-section-backend-connection"] .workbench-section__trigger').click()
        await page.locator('[data-testid="upstream-timeouts-section"]').waitFor({ timeout: 5000 })
        await page.locator('[data-testid="upstream-tls-section"]').scrollIntoViewIfNeeded()
        await page.waitForTimeout(300)
        await capture('service-detail-settings-advanced')
        await page.evaluate(() => window.scrollTo(0, 0))

        // 9. Delete Confirmation Modal (danger zone)
        await page.locator('[data-testid="detail-delete-btn"]').click()
        await page.locator('[data-testid="service-delete-content"]').waitFor({ timeout: 4000 })
        await capture('service-delete-modal')
        await page.locator('[data-testid="service-delete-cancel"]').click()
        await page.locator('[data-testid="service-delete-content"]').waitFor({ state: 'hidden', timeout: 4000 })

        // 10. Detail: Traffic & Logs Tab
        await page.locator('[role="tab"]').nth(2).click()
        await page.locator('[data-testid="service-traffic-tab"]').waitFor({ timeout: 5000 })
        await page.locator('[data-testid="logs-panel-access"]').waitFor({ timeout: 5000 })
        await capture('service-detail-activity')

        // 11. Detail: Diagnostics Tab (live probe hero + layered collapsible sync, resources & client check)
        await page.locator('[role="tab"]').nth(3).click()
        await page.locator('[data-testid="diagnostic-run-btn"]').click()
        await page.locator('[data-testid="diagnostic-conclusion"]').waitFor({ timeout: 10000 })
        await page.locator('[data-testid="diagnostics-sync-section"]').waitFor({ timeout: 5000 })
        await page.locator('[data-testid="service-resources-tab"]').waitFor({ timeout: 5000 })
        const resourcesTrigger = page.locator('[data-testid="diagnostics-resources-section"] .workbench-section__trigger').first()
        if ((await resourcesTrigger.getAttribute('aria-expanded')) === 'false') {
          await resourcesTrigger.click()
          await page.locator('[data-testid="resources-nodes-section"]').waitFor({ timeout: 4000 })
        }
        await capture('service-detail-diagnostics')
      } finally {
        await page.unroute('**/panel-api/**', routeHandler)
      }
      const stepProblems = [...densityProblems, ...popoverProblems]
      if (stepProblems.length) throw new Error(stepProblems.join('; '))
    }
  },
  {
    name: 'services-history',
    order: 305,
    async run({ page, open, capture, L, chooseListMore }) {
      // Only the standard Vite fixtures have multiple pages of HTTPS sites.
      if (isLargeScale) return
      await open('/services', L('发布服务', 'Publish Service'))
      if (!await page.locator('script[src$="/@vite/client"]').count()) return
      const listPath = '/services?kind=web&q=https&page=2&page_size=20'
      await open(listPath, L('发布服务', 'Publish Service'))
      const previousView = await page.evaluate(() => localStorage.getItem('nre_services_view_mode'))
      await chooseListMore('view-cards')
      try {
        const card = page.getByTestId('service-card-link').nth(16)
        const content = page.locator('.app-shell .content')
        for (const link of ['overview-logs-link', 'overview-open-certificate']) {
          await card.scrollIntoViewIfNeeded()
          const top = await content.evaluate(el => el.scrollTop)
          if (top <= 0) throw new Error('Expected a scrolled second page of services')
          await card.click()
          const detailPath = await page.getByTestId('service-detail-back').evaluate(() => location.href)
          if (link === 'overview-open-certificate') await page.locator('[data-testid="overview-details"] .workbench-section__trigger').click()
          await page.getByTestId(link).click()
          await page.getByTestId('service-return').click()
          await page.waitForURL(detailPath, { timeout: 8000 })
          await page.getByTestId('service-detail-back').click()
          await page.waitForURL(url => url.pathname + url.search === listPath, { timeout: 8000 })
          await card.waitFor({ timeout: 8000 })
          await page.waitForFunction(y => Math.abs(document.querySelector('.app-shell .content').scrollTop - y) <= 1, top, { timeout: 5000 })
        }
        await capture('services-history-restored')
      } finally {
        await page.evaluate(view => {
          if (view == null) localStorage.removeItem('nre_services_view_mode')
          else localStorage.setItem('nre_services_view_mode', view)
        }, previousView)
      }
    }
  }
]
