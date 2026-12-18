// Capture scenario: single-page service publisher (empty form, template + domain
// with automatic preview, node choice, More options with advanced sections,
// result) and the port forwarding form.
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
    async run({ page, L, capture, open, desktop }) {
      // Below 1024px the summary is a bottom bar; the enabled submit button is
      // the readiness signal at every width.
      const waitPreviewValid = () => page.locator('[data-testid="wizard-submit-btn"]:not([disabled])').waitFor({ timeout: 8000 })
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
      await capture('services-composer-more')

      await waitPreviewValid()
      await page.locator('[data-testid="wizard-submit-btn"]').click()
      await page.locator('[data-testid="wizard-submit-result"]').waitFor({ timeout: 8000 })
      await capture('services-composer-result')

      // Port forwarding form
      await open('/services/new?kind=port', L('发布服务', 'Publish Service'))
      await page.locator('[data-testid="wizard-port-mode-range"]').waitFor({ timeout: 5000 })
      await capture('services-composer-port')
    }
  }
]
