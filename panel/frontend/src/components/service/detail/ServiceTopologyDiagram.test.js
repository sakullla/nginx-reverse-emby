import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import ServiceTopologyDiagram from './ServiceTopologyDiagram.vue'
import { setLocale } from '../../../i18n'

vi.mock('vue-router', () => ({
  RouterLink: {
    props: ['to'],
    template: '<a :href="typeof to === \'string\' ? to : (to?.path || \'\')"><slot /></a>'
  }
}))

const agents = [
  { id: 'edge-1', name: 'Edge HK', status: 'online' },
  { id: 'local', name: 'Local Master', status: 'online' }
]

const mounted = []

function mountDiagram(service, { compact = false } = {}) {
  const wrapper = mount(ServiceTopologyDiagram, {
    props: { service, agents, compact }
  })
  mounted.push(wrapper)
  return wrapper
}

function selectorSpecificity(selector) {
  // Count class + attribute selectors (ignoring element/pseudo selectors since
  // all topology rules are class/attribute based).
  const classes = (selector.match(/\.[a-zA-Z0-9_-]+/g) || []).length
  const attrs = (selector.match(/\[[^\]]+\]/g) || []).length
  return classes + attrs
}

beforeEach(() => {
  setLocale('zh-CN', { persist: false })
})

afterEach(() => {
  while (mounted.length) mounted.pop().unmount()
  setLocale('zh-CN', { persist: false })
})

describe('ServiceTopologyDiagram', () => {
  it('locates failures beyond the first three targets and collapses the list on service change', async () => {
    const service = {
      id: 45,
      kind: 'web',
      entry_agent_id: 'edge-1',
      entry: { frontend_url: 'https://emby.example.com' },
      backends: [1, 2, 3, 4, 5].map(n => ({ url: 'http://[2001:db8:1:2:3:4:5:' + n + ']:8096' })),
      health: { targets: [
        { backend: 3, state: 'unhealthy', reason: 'unexpected_status', status_code: 503 },
        { backend: 4, state: 'unhealthy', stale: true }
      ] }
    }
    const wrapper = mountDiagram(service)
    const more = wrapper.get('.svc-topo__more')
    expect(more.text()).toContain('其中 1 个异常')
    await more.trigger('click')
    const targets = wrapper.findAll('[data-testid="topology-backend-item"]')
    expect(targets).toHaveLength(5)
    expect(targets[3].text()).toContain('http://[2001:db8:1:2:3:4:5:4]:8096')
    expect(targets[3].text()).toContain('HTTP 503')
    expect(targets[4].attributes('data-health')).toBe('unknown')
    await wrapper.setProps({ service: { ...service, id: 46, health: null } })
    expect(more.attributes('aria-expanded')).toBe('false')
    expect(wrapper.findAll('[data-testid="topology-backend-item"]')).toHaveLength(3)
    expect(more.text()).not.toContain('异常')
  })

  it.each([
    [
      'primary (relay)',
      {
        id: 1,
        kind: 'web',
        entry_agent_id: 'edge-1',
        service_agent_id: 'local',
        entry: { frontend_url: 'https://emby.example.com' },
        backends: [{ url: 'http://127.0.0.1:8096' }],
        routing: { path_mode: 'relay', relay_layers: [[10]] },
        path: { mode: 'relay', transport_mode: 'tls_tcp', determined: true, observed_rtt_ms: 42 },
        nodes: [
          { agent_id: 'edge-1', name: 'Edge HK', roles: ['entry'], state: 'applied', online: true },
          { agent_id: 'local', name: 'Local Master', roles: ['relay'], state: 'applied', online: true }
        ]
      },
      'primary'
    ],
    [
      'warning (high RTT / undetermined)',
      {
        id: 2,
        kind: 'web',
        entry_agent_id: 'edge-1',
        service_agent_id: 'local',
        entry: { frontend_url: 'https://slow.example.com' },
        backends: [{ url: 'http://127.0.0.1:8096' }],
        routing: { path_mode: 'relay', relay_layers: [[10]] },
        path: { mode: 'relay', transport_mode: 'quic', determined: true, observed_rtt_ms: 210 },
        nodes: [
          { agent_id: 'edge-1', name: 'Edge HK', roles: ['entry'], state: 'applied', online: true },
          { agent_id: 'local', name: 'Local Master', roles: ['relay'], state: 'applied', online: true }
        ]
      },
      'warning'
    ],
    [
      'danger (offline entry node)',
      {
        id: 3,
        kind: 'web',
        entry_agent_id: 'edge-1',
        entry: { frontend_url: 'https://down.example.com' },
        backends: [{ url: 'http://127.0.0.1:8096' }],
        routing: { path_mode: 'direct' },
        path: { mode: 'direct', determined: true },
        nodes: [
          { agent_id: 'edge-1', name: 'Edge HK', roles: ['entry'], state: 'offline', online: false }
        ]
      },
      'danger'
    ]
  ])('renders compact mode with expected %s connector tone without nested overlay actions', (_, service, expectedTone) => {
    const wrapper = mountDiagram(service, { compact: true })
    expect(wrapper.get('[data-testid="service-topology-diagram"]').classes()).toContain('svc-topo--compact')
    const transportConnector = wrapper.findAll('.svc-topo__connector').find((el) => el.find('.svc-topo__connector-pill').exists())
    expect(transportConnector).toBeDefined()
    expect(transportConnector.attributes('data-tone')).toBe(expectedTone)
    expect(wrapper.find('[data-testid="topology-action-diagnose"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="topology-action-cert"]').exists()).toBe(false)
  })

  it('ensures compact mode strips connector-pill and node fills/borders with higher specificity than all data-tone/data-state rules', () => {
    const sfcPath = resolve(import.meta.dirname, 'ServiceTopologyDiagram.vue')
    const source = readFileSync(sfcPath, 'utf8')
    const styleMatch = source.match(/<style[^>]*>([\s\S]*?)<\/style>/)
    expect(styleMatch).not.toBeNull()
    const css = styleMatch[1].replace(/\/\*[\s\S]*?\*\//g, '')

    const tonedPillSelectors = [...css.matchAll(/([^{}]*\.svc-topo__connector\[data-tone="[^"]+"\]\s*\.svc-topo__connector-pill)\s*\{([^}]*)\}/g)]
    expect(tonedPillSelectors.length).toBeGreaterThanOrEqual(3)
    const maxTonedPillSpec = Math.max(...tonedPillSelectors.map((m) => selectorSpecificity(m[1])))

    const compactPillMatch = css.match(/([^{}]*\.svc-topo--compact[^{}]*\.svc-topo__connector\[data-tone\][^{}]*\.svc-topo__connector-pill)\s*\{([^}]*)\}/)
    expect(compactPillMatch).not.toBeNull()
    const compactPillSelectors = compactPillMatch[1].split(',').map((s) => s.trim())
    const compactToneSelector = compactPillSelectors.find((s) => s.includes('[data-tone]'))
    expect(selectorSpecificity(compactToneSelector)).toBeGreaterThan(maxTonedPillSpec)
    expect(compactPillMatch[2]).toMatch(/background:\s*transparent/)
    expect(compactPillMatch[2]).toMatch(/border:\s*0/)
    // Must preserve semantic tone text color
    expect(compactPillMatch[2]).not.toMatch(/(?:^|[;\s])color\s*:/)

    // Node compact override must also beat [data-state="..."]
    const compactNodeMatch = css.match(/([^{}]*\.svc-topo--compact[^{}]*\.svc-topo__node\[data-state\])\s*\{([^}]*)\}/)
    expect(compactNodeMatch).not.toBeNull()
    const compactNodeSelectors = compactNodeMatch[1].split(',').map((s) => s.trim())
    const compactStateSelector = compactNodeSelectors.find((s) => s.includes('[data-state]'))
    expect(selectorSpecificity(compactStateSelector)).toBeGreaterThan(selectorSpecificity('.svc-topo__node[data-state="danger"]'))
    expect(compactNodeMatch[2]).toMatch(/background:\s*transparent/)
    expect(compactNodeMatch[2]).toMatch(/border:\s*0/)
  })

  it('keeps the transport/RTT capsule on a single line and prevents the healthy node status dot from wrapping below the role header', () => {
    const sfcPath = resolve(import.meta.dirname, 'ServiceTopologyDiagram.vue')
    const source = readFileSync(sfcPath, 'utf8')
    const styleMatch = source.match(/<style[^>]*>([\s\S]*?)<\/style>/)
    expect(styleMatch).not.toBeNull()
    const css = styleMatch[1].replace(/\/\*[\s\S]*?\*\//g, '')

    const pillMatch = css.match(/\.svc-topo__connector-pill\s*\{([^}]*)\}/)
    expect(pillMatch).not.toBeNull()
    expect(pillMatch[1]).toMatch(/flex-wrap:\s*nowrap/)
    expect(pillMatch[1]).toMatch(/white-space:\s*nowrap/)

    const connectorMatch = css.match(/\.svc-topo__connector\s*\{([^}]*)\}/)
    expect(connectorMatch).not.toBeNull()
    expect(connectorMatch[1]).toMatch(/flex:\s*0\s+0\s+auto/)

    const headMatch = css.match(/\.svc-topo__head\s*\{([^}]*)\}/)
    expect(headMatch).not.toBeNull()
    expect(headMatch[1]).toMatch(/flex-wrap:\s*nowrap/)

    const dotMatch = css.match(/\.svc-topo__dot\s*\{([^}]*)\}/)
    expect(dotMatch).not.toBeNull()
    expect(dotMatch[1]).toMatch(/flex-shrink:\s*0/)

    // Render a relay cutover service with healthy target node and high RTT
    const wrapper = mountDiagram({
      id: 11,
      kind: 'web',
      entry_agent_id: 'edge-1',
      service_agent_id: 'local',
      entry: { frontend_url: 'https://jf.example.com' },
      backends: [{ url: 'http://192.168.10.24:8096' }],
      routing: { path_mode: 'relay', relay_layers: [[10]] },
      path: { mode: 'relay', transport_mode: 'tls_tcp', determined: true, observed_rtt_ms: 185 },
      nodes: [
        { agent_id: 'edge-1', name: 'Edge HK', roles: ['entry'], state: 'pending', online: true },
        { agent_id: 'local', name: 'Local Master', roles: ['relay'], state: 'applied', online: true }
      ]
    })

    const relayHead = wrapper.get('[data-testid="topology-relay-node"] .svc-topo__head')
    expect(relayHead.find('.svc-topo__role').exists()).toBe(true)
    expect(relayHead.find('.svc-topo__dot--success').exists()).toBe(true)
    const pill = wrapper.get('.svc-topo__connector-pill')
    expect(pill.get('[data-testid="overview-transport-badge"]').text()).toContain('Relay TLS-TCP')
    expect(pill.get('[data-testid="overview-rtt-badge"]').text()).toBe('185 ms')
  })

  it('assigns stage & protocol accents, keeps nodes compactly centered, and guards connector flow motion with prefers-reduced-motion', () => {
    const sfcPath = resolve(import.meta.dirname, 'ServiceTopologyDiagram.vue')
    const source = readFileSync(sfcPath, 'utf8')
    const styleMatch = source.match(/<style[^>]*>([\s\S]*?)<\/style>/)
    expect(styleMatch).not.toBeNull()
    const css = styleMatch[1].replace(/\/\*[\s\S]*?\*\//g, '')

    // Eliminates hollow stretched boxes across unequal columns
    const flowMatch = css.match(/\.svc-topo__flow\s*\{([^}]*)\}/)
    expect(flowMatch).not.toBeNull()
    expect(flowMatch[1]).toMatch(/align-items:\s*center/)

    // Healthy connectors flow and honor prefers-reduced-motion
    expect(css).toContain('@keyframes svc-topo-flow-x')
    expect(css).toMatch(/@media\s*\(prefers-reduced-motion:\s*reduce\)[\s\S]*animation:\s*none/)

    const wrapper = mountDiagram({
      id: 12,
      kind: 'web',
      entry_agent_id: 'edge-1',
      service_agent_id: 'local',
      entry: { frontend_url: 'https://media.example.com' },
      backends: [{ url: 'http://192.168.10.24:8096' }],
      routing: { path_mode: 'relay', relay_layers: [[10]] },
      path: { mode: 'relay', transport_mode: 'quic', determined: true, observed_rtt_ms: 28 },
      cutover: { mode: 'parallel', from_agent_id: 'local', old_entry_serving: true },
      nodes: [
        { agent_id: 'edge-1', name: 'Edge HK', roles: ['entry'], state: 'applied', online: true },
        { agent_id: 'local', name: 'Local Master', roles: ['relay'], state: 'applied', online: true }
      ]
    })

    const pub = wrapper.get('[data-testid="topology-public-entry"]')
    expect(pub.attributes('data-stage')).toBe('public')
    expect(pub.attributes('data-proto')).toBe('https')
    expect(pub.get('.svc-topo__proto').attributes('data-proto')).toBe('https')
    expect(wrapper.get('[data-testid="topology-entry-node"]').attributes('data-stage')).toBe('entry')
    expect(wrapper.get('[data-testid="topology-retiring-node"]').attributes('data-stage')).toBe('retiring')
    expect(wrapper.get('[data-testid="topology-relay-node"]').attributes('data-stage')).toBe('relay')
    expect(wrapper.get('[data-testid="topology-backend-node"]').attributes('data-stage')).toBe('backend')
  })

  it('ensures alert states (danger/warning/info) override stage and protocol accent variables on public entry nodes', () => {
    const sfcPath = resolve(import.meta.dirname, 'ServiceTopologyDiagram.vue')
    const source = readFileSync(sfcPath, 'utf8')
    const styleMatch = source.match(/<style[^>]*>([\s\S]*?)<\/style>/)
    expect(styleMatch).not.toBeNull()
    const css = styleMatch[1].replace(/\/\*[\s\S]*?\*\//g, '')

    const accentRules = [...css.matchAll(/([^{}]*\.svc-topo__node(?:\[data-(?:stage|proto)="[^"]+"\])+)\s*\{([^}]*)\}/g)]
    expect(accentRules.length).toBeGreaterThanOrEqual(8)

    for (const state of ['danger', 'warning', 'info']) {
      const stateRegex = new RegExp(`([^{}]*\\.svc-topo__node\\[data-state="${state}"\\])\\s*\\{([^}]*)\\}`)
      const stateMatch = css.match(stateRegex)
      expect(stateMatch, `missing [data-state="${state}"] rule`).not.toBeNull()
      const stateSpec = selectorSpecificity(stateMatch[1])
      expect(stateMatch[2]).toContain('--stage-accent:')
      expect(stateMatch[2]).toContain('--icon-bg:')
      expect(stateMatch[2]).toContain('--icon-border:')
      expect(stateMatch[2]).toContain('--icon-color:')
      for (const accentRule of accentRules) {
        const accentSpec = selectorSpecificity(accentRule[1])
        expect(stateSpec).toBeGreaterThanOrEqual(accentSpec)
        if (stateSpec === accentSpec) {
          expect(stateMatch.index).toBeGreaterThan(accentRule.index)
        }
      }
    }

    // HTTPS service with certificate error sets data-state="danger" alongside data-proto="https"
    const certErrorWrapper = mountDiagram({
      id: 21,
      kind: 'web',
      entry_agent_id: 'edge-1',
      entry: { frontend_url: 'https://broken.example.com' },
      certificate: { applicable: true, state: 'error', last_error: 'ACME challenge failed' },
      backends: [{ url: 'http://127.0.0.1:8096' }],
      routing: { path_mode: 'direct' },
      path: { mode: 'direct', determined: true },
      nodes: [{ agent_id: 'edge-1', name: 'Edge HK', roles: ['entry'], state: 'applied', online: true }]
    })
    const certErrorNode = certErrorWrapper.get('[data-testid="topology-public-entry"]')
    expect(certErrorNode.attributes('data-stage')).toBe('public')
    expect(certErrorNode.attributes('data-proto')).toBe('https')
    expect(certErrorNode.attributes('data-state')).toBe('danger')

    // HTTPS service with expiring certificate sets data-state="warning" alongside data-proto="https"
    const expiringDate = new Date(Date.now() + 5 * 24 * 3600 * 1000).toISOString()
    const certWarnWrapper = mountDiagram({
      id: 22,
      kind: 'web',
      entry_agent_id: 'edge-1',
      entry: { frontend_url: 'https://soon.example.com' },
      certificate: { applicable: true, state: 'ready', not_after: expiringDate },
      backends: [{ url: 'http://127.0.0.1:8096' }],
      routing: { path_mode: 'direct' },
      path: { mode: 'direct', determined: true },
      nodes: [{ agent_id: 'edge-1', name: 'Edge HK', roles: ['entry'], state: 'applied', online: true }]
    })
    const certWarnNode = certWarnWrapper.get('[data-testid="topology-public-entry"]')
    expect(certWarnNode.attributes('data-proto')).toBe('https')
    expect(certWarnNode.attributes('data-state')).toBe('warning')
  })

  it('connects direct nodes and switches to parallel branches while both entries are active', () => {
    // Single-entry direct service renders straight SVG vector edges
    const directWrapper = mountDiagram({
      id: 31,
      kind: 'web',
      entry_agent_id: 'edge-1',
      entry: { frontend_url: 'https://emby.example.com' },
      backends: [{ url: 'http://192.168.10.24:8096' }],
      routing: { path_mode: 'direct' },
      path: { mode: 'direct', determined: true },
      nodes: [{ agent_id: 'edge-1', name: 'Edge HK', roles: ['entry'], state: 'applied', online: true }]
    })
    const directEdges = directWrapper.findAll('[data-testid="topology-svg-edge"]')
    expect(directEdges.length).toBeGreaterThanOrEqual(2)
    expect(directEdges.every((el) => el.attributes('data-edge-kind') === 'straight')).toBe(true)

    // Parallel cutover with relay renders fork & merge SVG cubic Bezier paths with secondary retiring branch
    const parallelWrapper = mountDiagram({
      id: 32,
      kind: 'web',
      entry_agent_id: 'edge-1',
      service_agent_id: 'local',
      entry: { frontend_url: 'https://jf.example.com' },
      backends: [{ url: 'http://192.168.10.24:8096' }],
      routing: { path_mode: 'relay', relay_layers: [[10]] },
      path: { mode: 'relay', transport_mode: 'tls_tcp', determined: true, observed_rtt_ms: 185 },
      cutover: { mode: 'parallel', from_agent_id: 'local', old_entry_serving: true },
      nodes: [
        { agent_id: 'edge-1', name: 'Edge HK', roles: ['entry'], state: 'pending', online: true },
        { agent_id: 'local', name: 'Local Master', roles: ['relay'], state: 'applied', online: true }
      ]
    })
    expect(parallelWrapper.get('[data-testid="service-topology-diagram"]').classes()).toContain('svc-topo--parallel')
    const forkSvg = parallelWrapper.get('[data-testid="topology-svg-edge"][data-edge-kind="fork"]')
    const mergeSvg = parallelWrapper.get('[data-testid="topology-svg-edge"][data-edge-kind="merge"]')
    expect(forkSvg.find('.svc-topo__svg-branch-secondary').exists()).toBe(true)
    expect(mergeSvg.find('.svc-topo__svg-branch-secondary').exists()).toBe(true)
    expect(parallelWrapper.get('.svc-topo__backend').attributes('title')).toBe('http://192.168.10.24:8096')
  })

  it('keeps parallel merge transport capsules in-flow so long labels expand the connector without overflowing, and stacks unhealthy backend details below full IP:port addresses', () => {
    const sfcPath = resolve(import.meta.dirname, 'ServiceTopologyDiagram.vue')
    const source = readFileSync(sfcPath, 'utf8')
    const styleMatch = source.match(/<style[^>]*>([\s\S]*?)<\/style>/)
    expect(styleMatch).not.toBeNull()
    const css = styleMatch[1].replace(/\/\*[\s\S]*?\*\//g, '')

    // Parallel merge connector keeps the transport/RTT pill in-flow so long labels
    // expand the connector without overflowing, while taking the merge SVG out of
    // intrinsic track sizing so <svg>'s default 300px replaced width never clips
    // downstream backend cards at 1360px.
    const mergeRule = css.match(/\.svc-topo__connector--merge\s*\{([^}]*)\}/)?.[1] || ''
    expect(mergeRule).toMatch(/display:\s*grid/)
    expect(mergeRule).toMatch(/grid-template-columns:\s*minmax\(8\.5rem,\s*max-content\)/)

    const mergeTagRule = css.match(/\.svc-topo__connector--merge\s+\.svc-topo__connector-tag\s*\{([^}]*)\}/)?.[1] || ''
    expect(mergeTagRule).toMatch(/grid-area:\s*1\s*\/\s*1/)
    expect(mergeTagRule).toMatch(/position:\s*relative/)
    expect(mergeTagRule).not.toMatch(/position:\s*absolute/)

    const mergeSvgWrapRule = css.match(/\.svc-topo__connector--merge\s+\.svc-topo__svg-wrap\s*\{([^}]*)\}/)?.[1] || ''
    expect(mergeSvgWrapRule).toMatch(/position:\s*absolute/)
    expect(mergeSvgWrapRule).toMatch(/inset:\s*0/)

    // Both narrow vertical container query and compact mode restore flex layout for merge connectors
    const narrowBlock = css.match(/@container\s+topology\s*\(max-width:\s*56rem\)\s*\{([\s\S]*?)\n\}/)?.[1] || ''
    expect(narrowBlock).toMatch(/\.svc-topo__connector--merge\s*\{[^}]*display:\s*flex/)
    expect(css).toMatch(/\.svc-topo--compact\s+\.svc-topo__connector--merge\s*\{[^}]*display:\s*flex/)

    // Backend rows use a 2-column grid so unhealthy probe details sit on row 2
    // aligned with the address and wrap cleanly instead of truncating IP:port
    const backendItemRule = css.match(/\.svc-topo__backend-item\s*\{([^}]*)\}/)?.[1] || ''
    expect(backendItemRule).toMatch(/display:\s*grid/)
    expect(backendItemRule).toMatch(/grid-template-columns:\s*auto\s+minmax\(0,\s*1fr\)/)
    expect(backendItemRule).not.toMatch(/flex-wrap:\s*nowrap/)

    const backendFlagRule = css.match(/\.svc-topo__backend-flag\s*\{([^}]*)\}/)?.[1] || ''
    expect(backendFlagRule).toMatch(/grid-column:\s*2/)
    expect(backendFlagRule).toMatch(/overflow-wrap:\s*anywhere/)
    expect(backendFlagRule).not.toMatch(/flex-shrink:\s*0/)

    // Render parallel cutover + accelerated QUIC high RTT + unhealthy backends (health target + long probe error)
    const wrapper = mountDiagram({
      id: 33,
      kind: 'web',
      entry_agent_id: 'edge-1',
      service_agent_id: 'local',
      entry: { frontend_url: 'https://jf.example.com' },
      backends: [
        { url: 'http://192.168.10.24:8096' },
        { url: 'http://192.168.10.25:8096' }
      ],
      health: {
        targets: [
          { backend: 0, state: 'unhealthy', status_code: 503, reason: 'unexpected_status' }
        ]
      },
      checks: [
        {
          kind: 'probe',
          agent_id: 'local',
          target: 'http://192.168.10.25:8096',
          healthy: false,
          status: 'failed',
          message: 'dial tcp 192.168.10.25:8096: connect: connection refused',
          checked_at: '2026-12-29T12:00:00Z'
        }
      ],
      routing: { path_mode: 'relay', relay_layers: [[10]] },
      path: {
        mode: 'relay',
        transport_mode: 'quic',
        accelerated: true,
        determined: true,
        observed_rtt_ms: 185
      },
      cutover: { mode: 'parallel', from_agent_id: 'local', old_entry_serving: true },
      nodes: [
        { agent_id: 'edge-1', name: 'Edge HK', roles: ['entry'], state: 'pending', online: true },
        { agent_id: 'local', name: 'Local Master', roles: ['relay'], state: 'applied', online: true }
      ]
    })

    const transportPill = wrapper.get('.svc-topo__connector--merge .svc-topo__connector-pill')
    expect(transportPill.text()).toContain('Relay QUIC')
    expect(transportPill.get('[data-testid="overview-rtt-badge"]').text()).toBe('185 ms')

    const backendItems = wrapper.findAll('[data-testid="topology-backend-item"]')
    expect(backendItems).toHaveLength(2)
    expect(backendItems[0].attributes('data-health')).toBe('unhealthy')
    expect(backendItems[0].get('.svc-topo__backend').text()).toBe('http://192.168.10.24:8096')
    expect(backendItems[0].get('.svc-topo__backend-flag').text()).toContain('HTTP 503')
    expect(backendItems[1].attributes('data-health')).toBe('unhealthy')
    expect(backendItems[1].get('.svc-topo__backend').text()).toBe('http://192.168.10.25:8096')
    expect(backendItems[1].get('.svc-topo__backend-flag').text()).toContain('connection refused')
  })
})
