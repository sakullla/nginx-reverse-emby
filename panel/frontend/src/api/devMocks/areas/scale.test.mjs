// @vitest-environment node

// The deterministic scale data set (scripts/capture/scale.mjs) and the DEV
// mocks under the `scale` flag, plus the DEV request log the capture
// recorder reads.
import { afterAll, beforeAll, describe, expect, it, vi } from 'vitest'
import {
  SCALE_DEFAULTS,
  createPrng,
  defaultScaleFixtures,
  generateScaleFixtures,
  listenersByAgent,
  scaleTrafficBytes
} from '../../../../scripts/capture/scale.mjs'
import { describeDevRequest } from '../../devRequestLog.js'

beforeAll(() => {
  vi.spyOn(globalThis, 'setTimeout').mockImplementation((callback, delay, ...args) => {
    if (Number(delay) < 2000) callback(...args)
    return 0
  })
})

afterAll(() => {
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

describe('scale generator', () => {
  it('produces 5000 agents, 5000 relay listeners and 1000 services by default', () => {
    const data = defaultScaleFixtures()
    expect(SCALE_DEFAULTS).toMatchObject({ agents: 5000, listeners: 5000, services: 1000 })
    expect(data.agents).toHaveLength(5000)
    expect(data.listeners).toHaveLength(5000)
    expect(data.services).toHaveLength(1000)
    expect(new Set(data.agents.map((agent) => agent.id)).size).toBe(5000)
    expect(new Set(data.listeners.map((listener) => listener.id)).size).toBe(5000)
    expect(data.agents[0]).toMatchObject({ id: 'local', is_local: true, mode: 'local' })
  })

  it('is deterministic for the same options and differs for another seed', () => {
    const left = generateScaleFixtures({ agents: 300, listeners: 200, services: 120 })
    const right = generateScaleFixtures({ agents: 300, listeners: 200, services: 120 })
    const other = generateScaleFixtures({ agents: 300, listeners: 200, services: 120, seed: 7 })
    expect(JSON.stringify(left)).toBe(JSON.stringify(right))
    expect(JSON.stringify(left.services)).not.toBe(JSON.stringify(other.services))
    const random = createPrng(42)
    const sequence = [random(), random(), random()]
    const again = createPrng(42)
    expect([again(), again(), again()]).toEqual(sequence)
    expect(scaleTrafficBytes('node-0001')).toEqual(scaleTrafficBytes('node-0001'))
  })

  it('mixes tags, statuses, kinds, relay paths and listener ownership', () => {
    const { agents, listeners, services } = defaultScaleFixtures()
    const statuses = new Set(agents.map((agent) => agent.status))
    expect(statuses).toEqual(new Set(['online', 'offline']))
    expect(agents.some((agent) => agent.config_blocked === 'needs_upgrade')).toBe(true)
    expect(agents.some((agent) => agent.last_apply_status === 'failed')).toBe(true)
    expect(new Set(agents.flatMap((agent) => agent.tags)).size).toBeGreaterThan(20)
    expect(new Set(services.map((service) => service.kind))).toEqual(new Set(['web', 'port']))
    const relayed = services.filter((service) => service.routing.path_mode === 'relay')
    expect(relayed.length).toBeGreaterThan(200)
    expect(relayed.some((service) => service.routing.relay_layers.length === 3)).toBe(true)
    const byId = new Map(listeners.map((listener) => [listener.id, listener]))
    for (const service of relayed) {
      for (const [listenerId] of service.routing.relay_layers) {
        expect(byId.get(listenerId).agent_id).not.toBe(service.entry_agent_id)
      }
      const last = service.routing.relay_layers.at(-1)[0]
      expect(service.service_agent_id).toBe(byId.get(last).agent_id)
    }
    expect(listeners.some((listener) => listener.managed_by_service_id > 0)).toBe(true)
    const grouped = listenersByAgent(listeners)
    expect(Object.values(grouped).flat()).toHaveLength(5000)
    const counts = agents.reduce((sum, agent) => sum + agent.services_count.web + agent.services_count.port, 0)
    expect(counts).toBe(1000)
  })
})

describe('DEV mocks with the scale flag', () => {
  let mocks
  beforeAll(async () => {
    vi.resetModules()
    vi.stubEnv('DEV', true)
    vi.stubGlobal('window', { setTimeout: globalThis.setTimeout })
    vi.stubGlobal('localStorage', {
      getItem: vi.fn((key) => (key === 'panel_dev_mock_flags' ? JSON.stringify({ scale: true }) : null)),
      setItem: vi.fn(),
      removeItem: vi.fn()
    })
    mocks = await import('../index.js')
  })

  it('serves the scale fleet through the paged and options endpoints', async () => {
    const agents = await mocks.fetchAgentsPage({ page: 1, pageSize: 50 })
    expect(agents.total).toBe(5000)
    expect(agents.counts.all).toBe(5000)
    const options = await mocks.fetchAgentOptions({ q: '香港', pageSize: 200 })
    expect(options.items).toHaveLength(200)
    // 5000 nodes over 20 regions; index 0 is the local node.
    expect(options.total).toBe(249)
    const allIds = await mocks.fetchAgentOptions({ idsOnly: true })
    expect(allIds).toMatchObject({ total: 5000, truncated: false })
    expect(allIds.ids).toHaveLength(5000)
  })

  it('serves 5000 relay listeners and 1000 services with entry-only and via filters', async () => {
    const listeners = await mocks.fetchRelayListenerOptions({ pageSize: 200, page: 25 })
    expect(listeners.total).toBe(5000)
    expect(listeners.items).toHaveLength(200)
    const services = await mocks.fetchServicesPage({ page: 1, pageSize: 50, facets: 'tags' })
    expect(services.total).toBe(1000)
    expect(services.counts.all).toBe(1000)
    expect(Object.keys(services.facets.tags).length).toBeGreaterThan(5)

    const { services: raw, listeners: rawListeners } = defaultScaleFixtures()
    const relayed = raw.find((service) => service.routing.path_mode === 'relay')
    const hopAgent = rawListeners[relayed.routing.relay_layers[0][0] - 1].agent_id
    const entry = await mocks.fetchAllServices({ agentId: hopAgent })
    const via = await mocks.fetchAllServices({ viaAgentId: hopAgent })
    expect(entry.every((service) => service.entry_agent_id === hopAgent)).toBe(true)
    expect(via.map((service) => service.id)).toContain(relayed.id)
  })

  it('answers a services page quickly at scale', async () => {
    const started = performance.now()
    await mocks.fetchServicesPage({ page: 3, pageSize: 50, viaAgentId: 'node-0042', q: 'emby' })
    expect(performance.now() - started).toBeLessThan(2000)
  })
})

describe('DEV request log', () => {
  it('describes mocked calls as the requests production would send', () => {
    expect(describeDevRequest('fetchServicesPage', [{ agentId: 'edge', page: 2, pageSize: 50, facets: 'tags' }])).toEqual([
      { method: 'GET', path: '/services', query: { agent_id: 'edge', facets: 'tags', page: '2', page_size: '50' }, source: 'dev-mock', fn: 'fetchServicesPage' }
    ])
    expect(describeDevRequest('fetchTrafficSummary', ['edge 1'])[0].path).toBe('/agents/edge%201/traffic-summary')
    expect(describeDevRequest('fetchAgentOptions', [{ q: 'hk', idsOnly: true }])[0]).toMatchObject({ path: '/agents/options', query: { q: 'hk', ids_only: '1' } })
  })

  it('describes the deprecated fan-out helpers as one request per node', () => {
    const records = describeDevRequest('fetchAllRelayListeners', [], { agentIds: ['local', 'edge-1', 'edge-2'] })
    expect(records.map((item) => item.path)).toEqual(['/agents', '/agents/local/relay-listeners', '/agents/edge-1/relay-listeners', '/agents/edge-2/relay-listeners'])
    expect(describeDevRequest('fetchAllAgentsCertificates', [['a', 'b']]).map((item) => item.path)).toEqual(['/agents/a/certificates', '/agents/b/certificates'])
    expect(describeDevRequest('fetchTrafficSummaries', [Array.from({ length: 150 }, (_, index) => `n${index}`)])).toHaveLength(2)
    expect(describeDevRequest('unknownFunction', [])).toEqual([])
  })
})
