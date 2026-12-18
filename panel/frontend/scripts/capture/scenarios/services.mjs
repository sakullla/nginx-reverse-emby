// Capture scenario: Service Center list (true empty, compact rows, cards, filter
// panel, filtered empty), service detail (4 tabs) and delete confirmation modal.
// Also checks the density target: >= 10 rows in the viewport at 1360x1000 and
// the first row in the viewport at 390px.
// Fixture IDs align with devMocks/areas/services.js (id=1 Emby, id=2 Jellyfin
// parallel cutover, id=3 cert failed, id=4 deleting, id=5 Minecraft) so the
// scenario works cleanly against both Vite dev server and preview builds.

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
      policy_ref: { policy_id: 'waf:default' },
      revision: 4,
      updated_at: '2026-12-16T08:00:00Z',
      path: { requested: 'relay', mode: 'relay', summary: 'edge-hk → relay → local', determined: true },
      certificate: { state: 'ready', domain: 'jf.example.com', not_after: '2027-06-01' },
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

export const steps = [
  {
    name: 'services',
    order: 300,
    async run({ page, width, L, json, capture, open, withMockFlags }) {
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
            return json(route, { services: [], total: 0, page: 1, page_size: 20, counts: { all: 0, web: 0, port: 0 } })
          }
          const kind = (url.searchParams.get('kind') || '').trim().toLowerCase()
          const q = (url.searchParams.get('q') || '').trim().toLowerCase()
          const counts = {
            all: services.length,
            web: services.filter((item) => item.kind === 'web').length,
            port: services.filter((item) => item.kind === 'port').length
          }
          const filtered = services.filter((item) => {
            if (kind && item.kind !== kind) return false
            if (q && !item.name.toLowerCase().includes(q)) return false
            return true
          })
          return json(route, { services: filtered, total: filtered.length, page: 1, page_size: 20, counts })
        }
        const relayMatch = pathname.match(/^\/agents\/([^/]+)\/relay-listeners$/)
        if (relayMatch && method === 'GET') {
          const aid = decodeURIComponent(relayMatch[1])
          const allListeners = [
            { id: 1, name: 'jf-auto-relay', agent_id: 'local', listen_host: '0.0.0.0', listen_port: 40001, public_host: 'local.example.com', enabled: true },
            { id: 2, name: 'hk-shared-relay', agent_id: 'edge-hk', listen_host: '0.0.0.0', listen_port: 40002, public_host: 'hk.example.com', enabled: true }
          ]
          return json(route, { listeners: allListeners.filter((item) => item.agent_id === aid) })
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

      await page.route('**/panel-api/**', routeHandler)
      const densityProblems = []
      try {
        // 0. True Empty State (both web & port examples). DEV builds read the
        // in-browser mocks, preview builds the route handler above.
        // The mock flags live in localStorage: load the app origin first.
        await open('/services', L('发布服务', 'Publish Service'))
        returnEmptyServices = true
        await withMockFlags({ emptyServices: true }, async () => {
          await page.locator('main').getByText(L('还没有服务', 'No services yet')).first().waitFor({ timeout: 20000 })
          await page.locator('[data-testid="services-example-web"]').waitFor({ timeout: 5000 })
          await page.locator('[data-testid="services-example-port"]').waitFor({ timeout: 5000 })
          await capture('services-empty')
        }, { urlPath: '/services' })
        returnEmptyServices = false

        // 1. Populated list: compact rows (default view)
        await page.evaluate(() => localStorage.removeItem('nre_services_view_mode'))
        await open('/services', 'Emby 家庭影院')
        await page.locator('[data-testid="services-data-table"]').waitFor({ timeout: 5000 })
        const density = await page.evaluate(() => {
          const rows = [...document.querySelectorAll('[data-testid="services-data-table"] [data-testid]')]
            .filter((el) => /^service-row-\d+$/.test(el.dataset.testid))
          const fullyVisible = rows.filter((el) => {
            const rect = el.getBoundingClientRect()
            return rect.height > 0 && rect.top >= 0 && rect.bottom <= window.innerHeight
          })
          const first = rows[0]?.getBoundingClientRect()
          return {
            total: rows.length,
            visible: fullyVisible.length,
            firstInViewport: Boolean(first && first.top >= 0 && first.top < window.innerHeight)
          }
        })
        if (width >= 1360 && density.visible < 10) {
          densityProblems.push(`expected >= 10 service rows in the viewport at ${width}px, got ${density.visible}/${density.total}`)
        }
        if (width <= 390 && !density.firstInViewport) {
          densityProblems.push(`first service row is not in the viewport at ${width}px`)
        }
        console.log(`services density @${width}: ${density.visible}/${density.total} rows visible, first in viewport=${density.firstInViewport}`)
        await capture('services-list')

        // 2. Filter panel (node / status / tag / sort)
        // Popover on wide screens, drawer on narrow ones: both have the Done button.
        const filterDone = page.locator('[data-testid="filter-toolbar-done"]:visible')
        await page.locator('[data-testid="filter-toolbar-trigger"]').click()
        await filterDone.first().waitFor({ timeout: 5000 })
        await capture('services-filter-panel')
        await filterDone.first().click()
        await page.locator('[data-testid="filter-toolbar-done"]:visible').first().waitFor({ state: 'detached', timeout: 4000 }).catch(() => {})
        await page.waitForTimeout(300)

        // 3. Card view
        await page.locator('[data-testid="services-view-cards"]').click()
        await page.locator('[data-testid="services-cards-grid"]').waitFor({ timeout: 5000 })
        await capture('services-cards')
        await page.locator('[data-testid="services-view-list"]').click()
        await page.locator('[data-testid="services-data-table"]').waitFor({ timeout: 5000 })

        // 4. Port Kind Filter
        await page.locator('[data-testid="services-filters"] .filter-toolbar__segments [data-value="port"]').click()
        await page.waitForURL(/kind=port/)
        await capture('services-port')

        // 5. Filtered Empty State
        await open('/services?q=nonexistent-service-xyz', L('没有匹配的服务', 'No matching services'))
        await capture('services-filtered-empty')

        // 6. Legacy /rules redirect check
        await open('/rules', 'Emby 家庭影院')
        await page.waitForURL(/kind=web/)

        // 7. Service Detail: Overview tab (id=2 Jellyfin parallel cutover + relay topology)
        await open('/services/2', 'Jellyfin 平滑切换')
        await page.locator('[data-testid="service-topology-diagram"]').waitFor({ timeout: 5000 })
        await capture('service-detail-overview')

        // 8. Detail: Settings Tab (Common + Advanced)
        await page.locator('[role="tab"]').nth(1).click()
        await page.locator('[data-testid="service-settings-editor"]').waitFor({ timeout: 5000 })
        await capture('service-detail-settings')

        // 8b. Settings: expand an advanced section with subcards (upstream TLS +
        // timeouts) to check the flat, single-level hierarchy in both themes.
        const upstreamSection = page.locator('[data-editor-section="upstream-timeouts"]')
        await upstreamSection.locator('.workbench-section__trigger').first().click()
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

        // 11. Detail: Diagnostics Tab (diagnostics, checks, client check, resources)
        await page.locator('[role="tab"]').nth(3).click()
        await page.locator('[data-testid="diagnostic-run-btn"]').click()
        await page.locator('[data-testid="diagnostic-conclusion"]').waitFor({ timeout: 10000 })
        await page.locator('[data-testid="service-resources-tab"]').waitFor({ timeout: 5000 })
        await capture('service-detail-diagnostics')
      } finally {
        await page.unroute('**/panel-api/**', routeHandler)
      }
      if (densityProblems.length) throw new Error(densityProblems.join('; '))
    }
  }
]
