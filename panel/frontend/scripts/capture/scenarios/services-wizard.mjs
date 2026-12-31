// Capture scenario: unified service workbench (/services/new). Web: empty form
// (type, domain, app address, entry node, simplified Direct/Relay forwarding),
// a preset brought in by a link, scene preset + domain with instant non-blocking
// submit, RelayListenerPicker hops on the first screen, grouped advanced options
// (policy capability card, 后端连接 timeouts in seconds, switch scroll-jump
// regression), local field error & submit-time conflict at the field, one-step
// direct publish returning to /services with an actionable toast, and single-node
// hiding (singleNode dev mock flag). Port: access modes + quick ports in the
// advanced settings with hidden 0.0.0.0 listen host, range (+ cap error), TLS SNI, proxy.
import { isLargeScale } from '../fixtures.mjs'

export function createFixtureState() {
  return {
    createdService: null
  }
}

export function handleApi({ route, request, pathname, method, json, state, L }) {
  if (pathname === '/relay-listeners/options' && method === 'GET') {
    const url = new URL(request.url())
    const all = [
      { id: 1, name: 'hk-relay-1', agent_id: 'edge-hk', agent_name: '香港边缘节点', host: 'hk.nodes.example.com', port: 40001, enabled: true, status: 'active', tags: [] },
      { id: 2, name: 'local-relay-1', agent_id: 'local', agent_name: L('本机 Agent', 'Local Agent'), host: 'home.example.com', port: 40002, enabled: true, status: 'active', tags: [] }
    ]
    const ids = (url.searchParams.get('ids') || '').split(',').map(Number).filter(Boolean)
    const items = ids.length ? all.filter((item) => ids.includes(item.id)) : all
    return json(route, { items, total: items.length, page: 1, page_size: 50 })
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
    if (body.kind === 'web' && domain.toLowerCase() === 'media.example.com') {
      return json(route, {
        preview: {
          valid: false,
          errors: [{ field: 'entry.frontend_url', message: `media.example.com is already published on ${entryAgent}` }],
          plan: null
        }
      })
    }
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
    const entryAgent = body.entry_agent_id || 'local'
    const frontendUrl = body.entry?.frontend_url || ''
    const domain = frontendUrl.replace(/^https?:\/\//i, '').replace(/\/.*$/, '')
    if (body.kind === 'web' && domain.toLowerCase() === 'media.example.com') {
      return json(route, {
        error: `media.example.com is already published on ${entryAgent}`,
        fields: [{ field: 'entry.frontend_url', message: `media.example.com is already published on ${entryAgent}` }]
      }, 409)
    }
    const created = {
      id: 108,
      kind: body.kind || 'web',
      name: body.name || domain || 'media.example.com',
      entry_agent_id: entryAgent,
      service_agent_id: body.service_agent_id || '',
      enabled: true,
      status: 'pending',
      status_reason: 'waiting for nodes to apply',
      tags: body.tags || ['media'],
      entry: body.entry || { frontend_url: 'https://media.example.com' },
      backends: body.backends || [{ url: 'http://127.0.0.1:8096' }],
      load_balancing: body.load_balancing || { strategy: 'adaptive' },
      routing: body.routing || { path_mode: 'direct' },
      options: body.options || {},
      nodes: [
        { agent_id: entryAgent, name: L('本机 Agent', 'Local Agent'), roles: ['entry'], state: 'pending', online: true }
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
    name: 'service-protection',
    order: 309,
    async run({ page, L, capture, open }) {
      if (isLargeScale) return
      for (const kind of ['web', 'port']) {
        await open(`/services/new?kind=${kind}`, L('发布服务', 'Publish Service'))
        await page.getByTestId('workbench-advanced-toggle').click()
        await page.locator('[data-test="workbench-section-access-security"] .workbench-section__trigger').click()
        const item = page.locator('[data-test="plugin-capability-item-waf"]')
        await item.waitFor({ timeout: 5000 })
        await item.evaluate((node) => node.scrollIntoView({ block: 'center', behavior: 'instant' }))
        await capture(`service-protection-${kind}`)
      }
    }
  },
  {
    name: 'services-wizard',
    order: 310,
    async run({ page, L, capture, open, withMockFlags }) {
      // Relies on default-fixture names and conflicts; scale.mjs covers the
      // publish form's relay hop pickers at scale.
      if (isLargeScale) return
      // Non-blocking submit: enabled immediately when required fields are filled.
      const waitSubmitReady = () => page.locator('[data-testid="wizard-submit-btn"]:not([disabled])').waitFor({ timeout: 5000 })
      const center = (locator) => locator.evaluate((el) => el.scrollIntoView({ block: 'center', behavior: 'instant' }))

      await open('/services/new', L('发布服务', 'Publish Service'))
      await page.locator('[data-testid="workbench-core-section"]').waitFor({ timeout: 5000 })
      await page.locator('[data-testid="web-backend-url-0"] input').waitFor({ timeout: 5000 })
      if (await page.getByTestId('wizard-service-name-input').isVisible().catch(() => false)) {
        throw new Error('wizard-service-name-input should start inside the advanced settings')
      }
      if (await page.getByTestId('workbench-cross-node-switch').count()) {
        throw new Error('workbench-cross-node-switch should be removed in simplified routing')
      }
      if (await page.getByTestId('service-preflight-panel').count()) {
        throw new Error('service-preflight-panel should start collapsed and unmounted')
      }
      // Simplified two-option forwarding mode on the first screen: direct vs custom (via Relay).
      const pathRadios = await page.locator('[data-testid="routing-path-mode"] [role="radio"]').evaluateAll((els) => els.map((el) => el.dataset.value))
      if (pathRadios.join(',') !== 'direct,custom') {
        throw new Error(`expected simplified routing-path-mode options direct,custom, got ${pathRadios.join(',')}`)
      }
      await page.getByTestId('workbench-web-presets').waitFor({ timeout: 5000 })
      if (await page.locator('main [data-testid="info-tip-trigger"]').count()) throw new Error('publish form: explanation icons are back')
      await capture('services-composer-empty')

      // A preset brought in by a starter link is visible on the first screen.
      await open('/services/new?template=webEmby', L('发布服务', 'Publish Service'))
      await page.locator('[data-testid="workbench-core-section"] [data-testid="workbench-preset-banner"]').click()
      await capture('services-composer-template')

      // Scene preset + domain: submit unlocks immediately without background /services/preview polling.
      await open('/services/new', L('发布服务', 'Publish Service'))
      const advanced = page.locator('[data-testid="workbench-advanced-toggle"]')
      await page.locator('[data-testid="wizard-template-webEmby"]').click()
      await page.locator('[data-testid="workbench-preset-banner"]').waitFor({ timeout: 5000 })
      await page.locator('[data-testid="web-backend-url-0"] input').fill('http://192.168.1.20:8096')
      await page.locator('[data-testid="frontend-host-input"] input').fill('cinema.example.com')
      await waitSubmitReady()
      await capture('services-composer-ready')

      // Simplified Relay forwarding: switching to "Via Relay" automatically opens hop 1 picker.
      await page.locator('[data-testid="routing-path-mode"] [data-value="custom"]').click()
      await page.locator('[data-testid="relay-layer-picker-0"] .resource-picker__trigger').waitFor({ timeout: 5000 })
      await page.locator('[data-testid="relay-layer-picker-0"] .resource-picker__trigger').click()
      await page.locator('.resource-picker__panel [role="option"]').first().waitFor({ timeout: 5000 })
      await capture('services-composer-relay-hops')
      await page.keyboard.press('Escape')
      await page.locator('[data-testid="routing-path-mode"] [data-value="direct"]').click()

      // Intent groups: 访问与安全 (visual policy card), 后端连接 and 媒体优化.
      await advanced.click()
      await page.locator('[data-test="workbench-section-access-security"] .workbench-section__trigger').click()
      await page.locator('[data-test="workbench-section-access-security"] [data-testid="service-policy-logging-field"]').waitFor({ timeout: 5000 })
      // Wait for InlinePluginCapabilityCard async fetch to settle before measuring scroll stability below it.
      await page.locator('[data-test="plugin-capability-item-waf"]').waitFor({ timeout: 5000 })
      await page.locator('[data-test="workbench-section-media"] .workbench-section__trigger').click()
      await page.locator('[data-test="workbench-section-backend-connection"] .workbench-section__trigger').click()
      await page.locator('[data-testid="upstream-timeouts-section"]').waitFor({ timeout: 5000 })
      const passProxyBtn = page.locator('[data-testid="pass-proxy-headers-switch"] button[role="switch"]')
      await passProxyBtn.waitFor({ timeout: 5000 })
      const initialPassProxy = await passProxyBtn.getAttribute('aria-checked')
      if (initialPassProxy !== 'false') {
        throw new Error(`expected pass-proxy-headers-switch aria-checked="false", got ${initialPassProxy}`)
      }

      // Toggling a switch (button or label) must not move the scroll position:
      // center each switch in the real scroll container, then toggle it twice.
      const scrollTopAround = (testId, center) => page.evaluate(({ id, doCenter }) => {
        const target = document.querySelector(`[data-testid="${id}"]`)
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
        if (doCenter) target?.scrollIntoView({ block: 'center', behavior: 'instant' })
        return scroller.scrollTop
      }, { id: testId, doCenter: center })
      for (const testId of ['rillight-switch', 'proxy-redirect-switch', 'pass-proxy-headers-switch']) {
        const scrollBefore = await scrollTopAround(testId, true)
        await page.locator(`[data-testid="${testId}"] button[role="switch"]`).click()
        await page.locator(`[data-testid="${testId}"] .base-switch__label`).click()
        const scrollAfter = await scrollTopAround(testId, false)
        if (Math.abs(scrollAfter - scrollBefore) > 1) {
          throw new Error(`scroll jumped when toggling ${testId}: before=${scrollBefore} after=${scrollAfter}`)
        }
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
      await waitSubmitReady()
      await capture('services-composer-more')

      // Field errors: a local invalid value, then a submit-time conflict at the
      // field (media.example.com is already published on local).
      const hostInput = page.locator('[data-testid="frontend-host-input"] input')
      const backendInput = page.locator('[data-testid="web-backend-url-0"] input')
      await backendInput.fill('not-a-url')
      await page.locator('[data-testid="web-backend-url-0"] input[aria-invalid="true"]').waitFor({ timeout: 5000 })
      await center(backendInput)
      await capture('services-composer-local-error')

      await backendInput.fill('http://127.0.0.1:8096')
      await hostInput.fill('media.example.com')
      await waitSubmitReady()
      await page.locator('[data-testid="wizard-submit-btn"]').click()
      await page.locator('[data-testid="frontend-host-input"] input[aria-invalid="true"]').waitFor({ timeout: 8000 })
      await center(hostInput)
      await capture('services-composer-conflict')
      await hostInput.fill('cinema.example.com')

      // One-step direct publish: returns straight to /services with an actionable receipt (no confirm modal or result wizard).
      await waitSubmitReady()
      await page.locator('[data-testid="wizard-submit-btn"]').click()
      await page.waitForURL(/\/services(?:\?|$)/, { timeout: 10000 })
      if (await page.locator('[data-testid="confirm-create-summary"]').count()) {
        throw new Error('one-step publish must not open confirm-create-summary modal')
      }
      if (await page.locator('[data-testid="wizard-submit-result"]').count()) {
        throw new Error('one-step publish must not render full-screen wizard-submit-result')
      }
      // The inline receipt dismisses the duplicate toast once it is in view.
      const receipt = page.getByTestId('recent-service-publish')
      const published = receipt.getByTestId('recent-publish-copy')
      await published.waitFor({ timeout: 8000 })
      await receipt.getByTestId('recent-publish-open').waitFor({ timeout: 8000 })
      if (new URL(await published.getAttribute('title')).hostname !== 'cinema.example.com') {
        throw new Error('Publication receipt must point to the newly accepted address')
      }
      await capture('services-composer-published')
      const closeToast = page.locator('.status-message__close').first()
      if (await closeToast.isVisible().catch(() => false)) {
        await closeToast.click()
      }

      // Port forwarding: protocol, port, target and entry node; access modes stay in advanced settings
      await open('/services/new?kind=port', L('发布服务', 'Publish Service'))
      await page.locator('[data-testid="port-listen-port-input"]').waitFor({ timeout: 5000 })
      if (await page.getByTestId('wizard-port-mode-range').isVisible().catch(() => false)) {
        throw new Error('wizard-port-mode-range should start inside the advanced settings')
      }
      await page.getByTestId('workbench-quick-ports').waitFor({ timeout: 5000 })
      if (await page.locator('[data-testid="port-listen-host-input"]').isVisible().catch(() => false)) {
        throw new Error('port first screen: 0.0.0.0 listen_host should be hidden in advanced section by default')
      }
      await page.locator('[data-testid="port-listen-port-input"] input').fill('25600')
      await page.locator('[data-testid="port-backend-host-0"] input').fill('127.0.0.1')
      await page.locator('[data-testid="port-backend-port-0"] input').fill('25565')
      await waitSubmitReady()
      await capture('services-composer-port')

      await advanced.click()
      await page.locator('[data-testid="wizard-port-mode-range"]').waitFor({ timeout: 5000 })
      // Fields appear above the cards; the chosen card must stay under the pointer.
      const rangeCard = page.locator('[data-testid="wizard-port-mode-range"]')
      await center(rangeCard)
      const cardTop = () => rangeCard.evaluate((el) => el.getBoundingClientRect().top)
      const topBefore = await cardTop()
      await rangeCard.click()
      await page.locator('[data-testid="port-listen-port-end-input"]').waitFor({ timeout: 5000 })
      await page.waitForTimeout(100)
      const moved = Math.abs(await cardTop() - topBefore)
      if (moved > 2) throw new Error(`access mode cards moved ${moved}px when the mode changed`)
      await page.locator('[data-testid="port-listen-port-input"] input').fill('30000')
      await page.locator('[data-testid="port-listen-port-end-input"] input').fill('31500')
      await page.locator('[data-testid="port-listen-port-end-input"] input[aria-invalid="true"]').waitFor({ timeout: 5000 })
      await center(page.locator('[data-testid="port-listen-port-end-input"] input'))
      await capture('services-composer-port-range-error')
      await page.locator('[data-testid="port-listen-port-end-input"] input').fill('30050')
      await page.locator('[data-testid="port-backend-port-0"] input').fill('30000')
      await waitSubmitReady()
      await capture('services-composer-port-range')

      await page.locator('[data-testid="wizard-port-mode-tlsSni"]').click()
      await page.locator('[data-testid="port-listen-port-input"] input').fill('443')
      await page.locator('[data-testid="sni-hosts-textarea"]').fill('stream.example.com\n*.media.example.com')
      await page.locator('[data-testid="port-backend-port-0"] input').fill('8443')
      await waitSubmitReady()
      await capture('services-composer-port-tls-sni')

      await page.locator('[data-testid="wizard-port-mode-proxy"]').click()
      await page.locator('[data-testid="port-listen-port-input"] input').fill('1081')
      await page.locator('[data-testid="wizard-proxy-no-backend"]').waitFor({ timeout: 5000 })
      const proxyAuth = page.locator('[data-testid="proxy-auth-switch"] button[role="switch"]')
      if ((await proxyAuth.getAttribute('aria-checked')) !== 'true') await proxyAuth.click()
      await page.locator('[data-testid="proxy-auth-username"] input').fill('ops-proxy')
      await page.locator('[data-testid="proxy-auth-password"] input').fill('s3cr3t-pass')
      await waitSubmitReady()
      await capture('services-composer-port-proxy')

      // Single node: first screen hides node/relay block completely; advanced routing stays reachable.
      await withMockFlags({ singleNode: true }, async () => {
        await page.locator('main').getByText(L('发布服务', 'Publish Service'), { exact: false }).filter({ visible: true }).first().waitFor({ timeout: 20000 })
        await page.locator('[data-testid="workbench-core-section"]').waitFor({ timeout: 5000 })
        if (await page.locator('[data-testid="workbench-nodes-block"]').count()) {
          throw new Error('single node: the first-screen nodes block should be hidden')
        }
        if (await page.locator('[data-testid="wizard-entry-agent-select"]').count()) {
          throw new Error('single node: the entry node choice should be hidden on first screen')
        }
        await page.locator('[data-testid="web-backend-url-0"] input').fill('http://192.168.1.20:5000')
        await page.locator('[data-testid="wizard-template-webNas"]').click()
        await page.locator('[data-testid="frontend-host-input"] input').fill('nas.example.com')
        await waitSubmitReady()
        await page.locator('[data-testid="workbench-advanced-toggle"]').click()
        await page.locator('[data-test="workbench-section-routing-relay"] .workbench-section__trigger').click()
        await page.locator('[data-testid="routing-path-mode"]').waitFor({ timeout: 5000 })
        await page.locator('[data-testid="workbench-adv-entry-agent-select"]').waitFor({ timeout: 5000 })
        await capture('services-composer-single-node')
      }, { urlPath: '/services/new' })
    }
  }
]
