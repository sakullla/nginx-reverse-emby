// Capture scenario: single-page service publisher. Web: empty form, template +
// domain with automatic preview (multi node), node choice, More options with
// the flat advanced sections, field errors (local invalid value and a server
// conflict from the preview), result, and the single-node variant
// (singleNode dev mock flag). Port: single port, range (plus the range-cap
// error), TLS SNI and proxy entry.
export function createFixtureState() {
  return {
    createdService: null
  }
}

export function handleApi({ route, request, pathname, method, json, state }) {
  if (pathname === '/relay-listeners' && method === 'GET') {
    return json(route, {
      listeners: [
        { id: 1, name: 'hk-relay-1', agent_id: 'edge-hk', listen_port: 40001, public_host: 'hk.nodes.example.com', public_port: 40001, enabled: true },
        { id: 2, name: 'local-relay-1', agent_id: 'local', listen_port: 40002, public_host: 'home.example.com', public_port: 40002, enabled: true }
      ]
    })
  }
  if (pathname === '/egress-profiles' && method === 'GET') {
    return json(route, {
      profiles: [
        { id: 1, name: 'Default SOCKS5', type: 'socks', enabled: true }
      ]
    })
  }
  if (pathname === '/services/preview' && method === 'POST') {
    let body = {}
    try {
      body = request.postDataJSON() || {}
    } catch {
      body = {}
    }
    const entryAgent = body.entry_agent_id || 'local'
    const serviceAgent = body.service_agent_id || entryAgent
    const isRelay = entryAgent !== serviceAgent || body.routing?.path_mode === 'relay'
    const frontendUrl = body.entry?.frontend_url || 'https://media.example.com'
    const domain = frontendUrl.replace(/^https?:\/\//i, '').replace(/\/.*$/, '')
    return json(route, {
      preview: {
        valid: true,
        errors: [],
        plan: {
          service: body,
          path: {
            requested: body.routing?.path_mode || 'auto',
            mode: isRelay ? 'relay' : 'direct',
            determined: true,
            summary: isRelay ? `${entryAgent} → relay(${serviceAgent}) → backend` : `${entryAgent} → backend`,
            entry_agent_id: entryAgent,
            service_agent_id: serviceAgent,
            dial_agent_id: serviceAgent
          },
          listener: isRelay
            ? {
              action: 'create',
              agent_id: serviceAgent,
              name: 'svc-new-relay',
              listen_port: 40008,
              public_host: `${serviceAgent}.nodes.example.com`,
              shared: false
            }
            : null,
          certificate: body.kind === 'web' && frontendUrl.startsWith('https://')
            ? { action: 'issue', domain, issuer_mode: 'local_http01', state: 'pending' }
            : null,
          probes: [],
          warnings: []
        }
      }
    })
  }
  if (pathname === '/services' && method === 'POST') {
    let body = {}
    try {
      body = request.postDataJSON() || {}
    } catch {
      body = {}
    }
    const created = {
      id: 108,
      kind: body.kind || 'web',
      name: body.name || 'media.example.com',
      entry_agent_id: body.entry_agent_id || 'local',
      service_agent_id: body.service_agent_id || '',
      enabled: true,
      status: 'pending',
      status_reason: 'waiting for nodes to apply',
      tags: body.tags || ['media'],
      entry: body.entry || { frontend_url: 'https://media.example.com' },
      backends: body.backends || [{ url: 'http://127.0.0.1:8096' }],
      load_balancing: body.load_balancing || { strategy: 'adaptive' },
      routing: body.routing || { path_mode: 'auto' },
      options: body.options || {},
      nodes: [
        { agent_id: body.entry_agent_id || 'local', name: '本机 Agent', roles: ['entry'], state: 'pending', online: true }
      ],
      checks: []
    }
    state.createdService = created
    return json(route, {
      service: created,
      service_operation: {
        id: 'op-108',
        kind: 'service',
        status: 'pending',
        agents: [{ agent_id: created.entry_agent_id, desired_revision: 5 }]
      }
    }, 202)
  }
  if (pathname === '/services/108' && method === 'GET' && state.createdService) {
    return json(route, { service: state.createdService })
  }
  return undefined
}

export const steps = [
  {
    name: 'services-wizard',
    order: 310,
    async run({ page, L, capture, open, desktop, withMockFlags }) {
      // Below 1024px the summary is a bottom bar; the enabled submit button is
      // the readiness signal at every width.
      const waitPreviewValid = () => page.locator('[data-testid="wizard-submit-btn"]:not([disabled])').waitFor({ timeout: 8000 })
      // Bring a field to the middle of the viewport (clear of the mobile bottom bar).
      const center = (locator) => locator.evaluate((el) => el.scrollIntoView({ block: 'center', behavior: 'instant' }))
      await open('/services/new', L('发布服务', 'Publish Service'))
      await page.locator('[data-composer-section="target"]').waitFor({ timeout: 5000 })
      await capture('services-composer-empty')

      // Template + domain: the preview runs automatically
      await page.locator('[data-testid="wizard-template-webEmby"]').click()
      await page.locator('[data-testid="frontend-host-input"] input').fill('cinema.example.com')
      await waitPreviewValid()
      await capture('services-composer-ready')
      if (!desktop) {
        await page.locator('[data-testid="split-layout-toggle"]').click()
        await page.locator('[data-testid="wizard-preview-ready"]').waitFor({ timeout: 5000 })
        await capture('services-composer-summary-expanded')
        await page.locator('[data-testid="split-layout-toggle"]').click()
        await page.locator('[data-testid="wizard-preview-ready"]').waitFor({ state: 'hidden', timeout: 5000 })
      }

      // Node choice
      await page.locator('[data-testid="composer-nodes-toggle"]').click()
      await page.locator('[data-testid="routing-path-mode"]').waitFor({ timeout: 5000 })
      await capture('services-composer-nodes')

      // More options with advanced sections
      await page.locator('[data-testid="composer-more-toggle"]').click()
      await page.locator('[data-testid="wizard-advanced-panel"]').waitFor({ timeout: 5000 })
      await page.locator('[data-test="editor-section-access-security"] .workbench-section__trigger').click()
      await page.locator('[data-test="editor-section-protocol-perf"] .workbench-section__trigger').click()
      const passProxyBtn = page.locator('[data-testid="pass-proxy-headers-switch"] button[role="switch"]')
      const initialPassProxy = await passProxyBtn.getAttribute('aria-checked')
      if (initialPassProxy !== 'false') {
        throw new Error(`expected pass-proxy-headers-switch aria-checked="false", got ${initialPassProxy}`)
      }
      // Scroll tuning switches into view inside the real scrollable container and verify toggling causes zero scroll-jump.
      const scrollBefore = await page.evaluate(() => {
        const target = document.querySelector('[data-testid="proxy-redirect-switch"]')
        let node = target?.parentElement
        let scroller = document.scrollingElement || document.documentElement
        while (node && node !== document.body) {
          const style = getComputedStyle(node)
          if ((style.overflowY === 'auto' || style.overflowY === 'scroll') && node.scrollHeight > node.clientHeight) {
            scroller = node
            break
          }
          node = node.parentElement
        }
        target?.scrollIntoView({ block: 'center', behavior: 'instant' })
        return scroller.scrollTop
      })
      for (const testId of ['rillight-switch', 'proxy-redirect-switch', 'pass-proxy-headers-switch']) {
        await page.locator(`[data-testid="${testId}"] button[role="switch"]`).click()
        await page.locator(`[data-testid="${testId}"] .base-switch__label`).click()
      }
      const scrollAfter = await page.evaluate(() => {
        const target = document.querySelector('[data-testid="proxy-redirect-switch"]')
        let node = target?.parentElement
        let scroller = document.scrollingElement || document.documentElement
        while (node && node !== document.body) {
          const style = getComputedStyle(node)
          if ((style.overflowY === 'auto' || style.overflowY === 'scroll') && node.scrollHeight > node.clientHeight) {
            scroller = node
            break
          }
          node = node.parentElement
        }
        return scroller.scrollTop
      })
      if (Math.abs(scrollAfter - scrollBefore) > 1) {
        throw new Error(`scroll jumped when toggling tuning switches: before=${scrollBefore} after=${scrollAfter}`)
      }
      await page.evaluate(() => {
        const target = document.querySelector('[data-testid="proxy-redirect-switch"]')
        let node = target?.parentElement
        while (node && node !== document.body) {
          const style = getComputedStyle(node)
          if ((style.overflowY === 'auto' || style.overflowY === 'scroll') && node.scrollHeight > node.clientHeight) {
            node.scrollTop = 0
            break
          }
          node = node.parentElement
        }
      })
      await waitPreviewValid()
      await capture('services-composer-more')

      // Field errors: a local invalid value, then a conflict found by the
      // preview (media.example.com is already published on the local node)
      const hostInput = page.locator('[data-testid="frontend-host-input"] input')
      const backendInput = page.locator('[data-testid="web-backend-url-0"] input')
      await backendInput.fill('not-a-url')
      await page.locator('[data-testid="web-backend-url-0"] input[aria-invalid="true"]').waitFor({ timeout: 5000 })
      await center(backendInput)
      await capture('services-composer-local-error')
      await backendInput.fill('http://127.0.0.1:8096')
      await hostInput.fill('media.example.com')
      await page.locator('[data-testid="frontend-host-input"] input[aria-invalid="true"]').waitFor({ timeout: 8000 })
      await center(hostInput)
      await capture('services-composer-conflict')
      if (!desktop) {
        await page.locator('[data-testid="split-layout-toggle"]').click()
        await page.locator('[data-testid="wizard-preview-errors"]').waitFor({ timeout: 5000 })
        await capture('services-composer-conflict-summary')
        await page.locator('[data-testid="split-layout-toggle"]').click()
        await page.locator('[data-testid="wizard-preview-errors"]').waitFor({ state: 'hidden', timeout: 5000 })
      }
      await hostInput.fill('cinema.example.com')

      await waitPreviewValid()
      await page.locator('[data-testid="wizard-submit-btn"]').click()
      await page.locator('[data-testid="wizard-submit-result"]').waitFor({ timeout: 8000 })
      await capture('services-composer-result')

      // Port forwarding: the four access modes
      await open('/services/new?kind=port', L('发布服务', 'Publish Service'))
      await page.locator('[data-testid="wizard-port-mode-range"]').waitFor({ timeout: 5000 })
      await page.locator('[data-testid="port-listen-port-input"] input').fill('25600')
      await page.locator('[data-testid="port-backend-host-0"] input').fill('127.0.0.1')
      await page.locator('[data-testid="port-backend-port-0"] input').fill('25565')
      await waitPreviewValid()
      await capture('services-composer-port')

      await page.locator('[data-testid="wizard-port-mode-range"]').click()
      await page.locator('[data-testid="port-listen-port-input"] input').fill('30000')
      await page.locator('[data-testid="port-listen-port-end-input"] input').fill('31500')
      await page.locator('[data-testid="port-listen-port-end-input"] input[aria-invalid="true"]').waitFor({ timeout: 5000 })
      await center(page.locator('[data-testid="port-listen-port-end-input"] input'))
      await capture('services-composer-port-range-error')
      await page.locator('[data-testid="port-listen-port-end-input"] input').fill('30050')
      await page.locator('[data-testid="port-backend-port-0"] input').fill('30000')
      await waitPreviewValid()
      await capture('services-composer-port-range')

      await page.locator('[data-testid="wizard-port-mode-tlsSni"]').click()
      await page.locator('[data-testid="port-listen-port-input"] input').fill('443')
      await page.locator('[data-testid="sni-hosts-textarea"]').fill('stream.example.com\n*.media.example.com')
      await page.locator('[data-testid="port-backend-port-0"] input').fill('8443')
      await waitPreviewValid()
      await capture('services-composer-port-tls-sni')

      await page.locator('[data-testid="wizard-port-mode-proxy"]').click()
      await page.locator('[data-testid="port-listen-port-input"] input').fill('1081')
      await page.locator('[data-testid="wizard-proxy-no-backend"]').waitFor({ timeout: 5000 })
      const proxyAuth = page.locator('[data-testid="proxy-auth-switch"] button[role="switch"]')
      if ((await proxyAuth.getAttribute('aria-checked')) !== 'true') await proxyAuth.click()
      await page.locator('[data-testid="proxy-auth-username"] input').fill('ops-proxy')
      await page.locator('[data-testid="proxy-auth-password"] input').fill('s3cr3t-pass')
      await waitPreviewValid()
      await capture('services-composer-port-proxy')

      // Single node: no node choice, the path options stay reachable
      await withMockFlags({ singleNode: true }, async () => {
        await page.locator('main').getByText(L('发布服务', 'Publish Service'), { exact: false }).filter({ visible: true }).first().waitFor({ timeout: 20000 })
        await page.locator('[data-composer-section="target"]').waitFor({ timeout: 5000 })
        await page.locator('[data-testid="wizard-template-webNas"]').click()
        await page.locator('[data-testid="frontend-host-input"] input').fill('nas.example.com')
        await waitPreviewValid()
        await page.locator('[data-testid="composer-nodes-toggle"]').click()
        await page.locator('[data-testid="routing-path-mode"]').waitFor({ timeout: 5000 })
        if (await page.locator('[data-testid="wizard-entry-agent-select"]').count()) {
          throw new Error('single node: the entry node choice should be hidden')
        }
        await capture('services-composer-single-node')
      }, { urlPath: '/services/new' })
    }
  }
]
