import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import ServiceTopologyDiagram from './ServiceTopologyDiagram.vue'
import { setLocale } from '../../../i18n'

vi.mock('vue-router', () => ({
  RouterLink: {
    name: 'RouterLink',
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
    expect(more.text()).toContain('再看 2 个后端')
    const failure = wrapper.get('[data-testid="topology-backend-item"]')
    expect(failure.attributes('data-index')).toBe('3')
    expect(failure.text()).toContain('HTTP 503')
    await more.trigger('click')
    const targets = wrapper.findAll('[data-testid="topology-backend-item"]')
    expect(targets).toHaveLength(5)
    expect(targets[0].text()).toContain('http://[2001:db8:1:2:3:4:5:4]:8096')
    expect(targets[0].text()).toContain('HTTP 503')
    expect(targets[4].attributes('data-health')).toBe('unknown')
    await wrapper.setProps({ service: { ...service, id: 46, health: null } })
    expect(more.attributes('aria-expanded')).toBe('false')
    expect(wrapper.findAll('[data-testid="topology-backend-item"]')).toHaveLength(3)
    expect(more.text()).not.toContain('异常')
  })

  const entry = { agent_id: 'edge-1', name: 'Edge HK', roles: ['entry'], state: 'applied', online: true }
  const target = { agent_id: 'local', name: 'Local Master', roles: ['relay'], state: 'applied', online: true }
  const direct = {
    id: 1,
    kind: 'web',
    status: 'active',
    enabled: true,
    entry_agent_id: 'edge-1',
    entry: { frontend_url: 'https://emby.example.com' },
    certificate: { state: 'ready', not_after: '2999-01-01' },
    backends: [{ url: 'http://127.0.0.1:8096' }],
    routing: { path_mode: 'direct' },
    path: { mode: 'direct', transport_mode: 'direct', determined: true, observed_rtt_ms: 14 },
    nodes: [entry]
  }
  const relay = {
    ...direct,
    service_agent_id: 'local',
    routing: { path_mode: 'relay', relay_layers: [[10]] },
    path: { mode: 'relay', transport_mode: 'tls_tcp', determined: true, observed_rtt_ms: 42 },
    nodes: [entry, target]
  }
  const hopsOf = (wrapper) => wrapper.findAll('[data-testid="topology-hop"]').map((hop) => [
    hop.attributes('data-hop'), hop.attributes('data-state'), hop.get('[data-testid="topology-hop-state"]').text()
  ])

  it.each([[false], [true]])('names the state of every hop in text and shape (compact: %s)', (compact) => {
    const wrapper = mountDiagram({ ...relay, nodes: [entry, { ...target, state: 'offline', online: false }] }, { compact })
    expect(hopsOf(wrapper)).toEqual([
      ['public', 'unknown', '外部访问待验证'],
      ['relay', 'failed', '节点离线'],
      ['backend', 'failed', '节点离线']
    ])
    const shapes = wrapper.findAll('[data-testid="topology-hop"] .status-mark').map((mark) => mark.attributes('data-shape'))
    expect(shapes).toEqual(['dash', 'square', 'square'])
    expect(wrapper.get('[data-testid="topology-relay-node"]').attributes('data-state')).toBe('danger')
    expect(wrapper.get('[data-testid="topology-entry-node"]').text()).toContain('在线')
  })

  const probed = (service, agent, patch = {}) => ({
    ...service, checks: [{ kind: 'probe', agent_id: agent, target: 'http://127.0.0.1:8096', status: 'ok', ...patch }]
  })

  it('names the latency as the backend probe on the last hop, direct or through a Relay', () => {
    const measured = mountDiagram(probed(relay, 'local'))
    expect(measured.findAll('[data-testid="overview-rtt-badge"]')).toHaveLength(1)
    expect(measured.get('[data-hop="backend"] [data-testid="overview-rtt-badge"]').text()).toBe('后端探测延迟 42 ms')
    expect(measured.get('[data-hop="relay"] [data-testid="overview-transport-badge"]').text()).toBe('Relay TLS-TCP')
    const plain = mountDiagram(probed(direct, 'edge-1'))
    expect(plain.get('[data-hop="backend"]').text()).toContain('直连')
    expect(plain.get('[data-hop="backend"] [data-testid="overview-rtt-badge"]').text()).toBe('后端探测延迟 14 ms')
  })

  it.each([
    ['there is no measurement', probed({ ...relay, path: { ...relay.path, observed_rtt_ms: null } }, 'local')],
    ['the backend is unknown', relay],
    ['the probe failed', probed(relay, 'local', { status: 'failed', message: 'connection refused' })]
  ])('shows no latency when %s', (_, service) => {
    expect(mountDiagram(service).find('[data-testid="overview-rtt-badge"]').exists()).toBe(false)
  })

  it('keeps a high latency a remark instead of a fault of the line', () => {
    const wrapper = mountDiagram(probed({ ...relay, path: { ...relay.path, observed_rtt_ms: 210 } }, 'local'))
    expect(wrapper.get('[data-hop="backend"]').attributes('data-state')).toBe('ok')
    expect(wrapper.get('[data-testid="overview-rtt-badge"]').attributes('data-tone')).toBe('warning')
  })

  it('keeps the previous entry beside the new one during a parallel cutover', () => {
    const wrapper = mountDiagram({
      ...relay,
      status: 'pending',
      cutover: { mode: 'parallel', from_agent_id: 'old', old_entry_serving: true },
      nodes: [{ ...entry, state: 'pending' }, target, { agent_id: 'old', name: 'Edge Old', roles: ['previous_entry'], state: 'applied', online: true }]
    })
    const old = wrapper.get('[data-testid="topology-retiring-node"]')
    expect(old.text()).toContain('Edge Old')
    expect(old.text()).toContain('并行切换')
    expect(old.text()).toContain('旧入口运行中')
    expect(old.attributes('data-state')).toBe('unknown')
    expect(old.find('[data-edge-kind="fork"]').exists()).toBe(true)
    expect(hopsOf(wrapper).map(([id, state]) => [id, state])).toEqual([['public', 'waiting'], ['relay', 'waiting'], ['backend', 'unknown']])
  })

  it.each([[true, '在线', 'unknown'], [false, '离线', 'failed']])('draws a direct cutover without its old entry as a Relay node (online: %s)', (online, label, state) => {
    const wrapper = mountDiagram(probed({
      ...direct,
      service_agent_id: 'local',
      routing: { path_mode: 'auto' },
      cutover: { mode: 'parallel', from_agent_id: 'local', old_entry_serving: true },
      nodes: [entry, { ...target, roles: ['previous_entry'], state: online ? 'applied' : 'offline', online }]
    }, 'edge-1'))
    expect(wrapper.find('[data-testid="topology-relay-node"]').exists()).toBe(false)
    expect(hopsOf(wrapper).map(([id, hop]) => [id, hop])).toEqual([['public', 'unknown'], ['backend', 'ok']])
    expect(wrapper.get('[data-testid="topology-retiring-node"]').attributes('data-state')).toBe(state)
    expect(wrapper.get('[data-testid="topology-retiring-node"]').text()).toContain('Local Master')
  })

  it('takes the name and the state of a Relay stage from the same node', () => {
    const chain = mountDiagram({
      ...direct,
      service_agent_id: 'local',
      routing: { path_mode: 'custom', relay_layers: [[1], [2]] },
      path: { mode: 'custom', transport_mode: 'quic', determined: true },
      nodes: [entry, { ...target, agent_id: 'hop-1', name: 'Hop 1' }, { ...target, agent_id: 'hop-2', name: 'Hop 2' }]
    }).get('[data-testid="topology-relay-node"]')
    expect(chain.text()).toContain('2 跳 Relay 链路')
    expect(chain.text()).not.toContain('Local Master')
    expect(chain.get('a').text()).toBe('Hop 1')
    // The listener of a single Relay can run on a node other than the service node.
    const shared = mountDiagram({ ...relay, nodes: [entry, { ...target, agent_id: 'hop-1', name: 'Hop 1' }] })
      .get('[data-testid="topology-relay-node"]')
    expect(shared.findAll('a').map((link) => link.text())).toEqual(['Hop 1'])
    expect(shared.text()).not.toContain('服务侧节点')
  })

  it('opens each configured relay listener in layer order while keeping the failing node separate', () => {
    const wrapper = mountDiagram({
      ...relay, id: 12, path: { mode: 'custom' },
      routing: { path_mode: 'custom', relay_layers: [[19, 24, 19], [7]] },
      nodes: [entry, { ...target, agent_id: 'hop-X', name: 'Faulty node', state: 'offline', online: false }]
    })
    const stage = wrapper.get('[data-testid="topology-relay-node"]')
    expect(stage.get('a').attributes('href')).toBe('/agents/hop-X?service_id=12')
    const layers = stage.get('[data-testid="topology-layers"]').findAll('li')
    expect(layers.map(layer => layer.findAll('a').map(a => a.text()))).toEqual([['#19', '#24'], ['#7']])
    expect(layers[1].get('a').attributes('aria-label')).toContain('第 2 跳')
    expect(layers[1].getComponent({ name: 'RouterLink' }).props('to')).toEqual({
      path: '/relay-listeners', query: { service_id: '12', search: '#id=7' }
    })
  })

  it('names the failing hop of a custom Relay chain', () => {
    const wrapper = mountDiagram({
      ...direct,
      routing: { path_mode: 'custom', relay_layers: [[1], [2]] },
      path: { mode: 'custom', transport_mode: 'quic', determined: true },
      nodes: [entry, { ...target, agent_id: 'hop-1', name: 'Hop 1' }, { ...target, agent_id: 'hop-2', name: 'Hop 2', state: 'offline', online: false }]
    })
    const chain = wrapper.get('[data-testid="topology-relay-node"]')
    expect(chain.text()).toContain('2 跳 Relay 链路')
    expect(chain.text()).toContain('离线')
    expect(chain.get('a').text()).toBe('Hop 2')
    expect(wrapper.get('[data-hop="relay"]').attributes('data-state')).toBe('failed')
  })

  it('shows every backend with its state, reason and full address', () => {
    const service = {
      ...direct,
      backends: [{ url: 'http://192.168.10.24:8096' }, { url: 'http://192.168.10.25:8096' }, { url: 'http://192.168.10.26:8096' }],
      health: { targets: [{ backend: 0, state: 'unhealthy', status_code: 503, reason: 'unexpected_status' }] },
      checks: [{ kind: 'probe', agent_id: 'edge-1', target: 'http://192.168.10.25:8096', status: 'ok' }]
    }
    const wrapper = mountDiagram(service)
    const items = wrapper.findAll('[data-testid="topology-backend-item"]')
    expect(items.map((item) => item.attributes('data-health'))).toEqual(['unhealthy', 'unknown', 'unknown'])
    expect(items[0].get('.svc-topo__backend').text()).toBe('http://192.168.10.24:8096')
    expect(items[0].get('.svc-topo__backend-flag').text()).toContain('HTTP 503')
    expect(items[1].text()).toContain('未检测')
    expect(items[2].text()).toContain('未检测')
    expect(wrapper.find('[data-testid="topology-action-diagnose"]').exists()).toBe(true)
    expect(mountDiagram(service, { compact: true }).find('[data-testid="topology-action-diagnose"]').exists()).toBe(false)
  })

  it('marks the public entry by its certificate and links the fix outside the side panel', () => {
    const failed = { ...direct, certificate: { state: 'error', last_error: 'ACME challenge failed' } }
    const wrapper = mountDiagram(failed)
    expect(wrapper.get('[data-testid="topology-public-entry"]').attributes('data-state')).toBe('danger')
    expect(wrapper.get('[data-hop="public"]').attributes('data-state')).toBe('failed')
    expect(wrapper.get('[data-testid="topology-action-cert"]').attributes('href')).toBe('/certs')
    expect(mountDiagram(failed, { compact: true }).find('[data-testid="topology-action-cert"]').exists()).toBe(false)

    const soon = new Date(Date.now() + 5 * 24 * 3600 * 1000).toISOString()
    const expiring = mountDiagram({ ...direct, client_check: { confirmed: true }, certificate: { state: 'ready', not_after: soon } })
    expect(expiring.get('[data-testid="topology-public-entry"]').attributes('data-state')).toBe('warning')
    expect(expiring.get('[data-hop="public"]').attributes('data-state')).toBe('ok')
  })
})
