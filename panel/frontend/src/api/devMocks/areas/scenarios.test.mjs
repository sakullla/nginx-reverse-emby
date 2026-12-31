// @vitest-environment node

import { afterAll, beforeAll, describe, expect, it, vi } from 'vitest'

let timeoutSpy
let flags = null

beforeAll(() => {
  // Mock latency resolves immediately; agent apply timers never fire.
  timeoutSpy = vi.spyOn(globalThis, 'setTimeout').mockImplementation((callback, delay, ...args) => {
    if (Number(delay) < 2000) callback(...args)
    return 0
  })
  vi.stubGlobal('window', { setTimeout: globalThis.setTimeout })
  vi.stubGlobal('localStorage', {
    getItem: vi.fn((key) => (key === 'panel_dev_mock_flags' && flags ? JSON.stringify(flags) : null)),
    setItem: vi.fn(),
    removeItem: vi.fn()
  })
})

afterAll(() => {
  timeoutSpy.mockRestore()
  vi.unstubAllGlobals()
})

// Fixtures read the flags once when they are built, as after a page reload.
async function loadMocks(nextFlags) {
  flags = nextFlags
  vi.resetModules()
  vi.stubEnv('DEV', true)
  return import('../index.js')
}

async function allCertificates(mocks, agents) {
  const lists = await Promise.all(agents.map((agent) => mocks.fetchCertificates(agent.id)))
  return lists.flat()
}

describe('dev mock scenario flags (panel_dev_mock_flags)', () => {
  it('links traffic warnings and rankings only to actual nodes, using their own policy and usage', async () => {
    const mocks = await loadMocks(null)
    const [agents, overview, attention] = await Promise.all([
      mocks.fetchAgents(), mocks.fetchTrafficAggregate(null, 'day'), mocks.fetchDashboardAttention()
    ])
    const ids = new Set(agents.map(node => node.id))
    expect(overview.top_nodes.every(node => ids.has(node.agent_id))).toBe(true)
    expect(overview.top_rules.every(rule => ids.has(rule.agent_id))).toBe(true)
    expect(overview.agents.filter(node => node.blocked).map(node => node.agent_id)).toEqual(attention.blocked.agent_ids)
    const [blocked] = attention.blocked.agent_ids
    const details = await mocks.fetchTrafficSummary(blocked)
    expect(details.blocked).toBe(true)
    const filtered = await mocks.fetchTrafficAggregate(blocked, 'hour')
    expect(filtered.agents).toMatchObject([{ agent_id: blocked, used_bytes: details.used_bytes, blocked: true }])
    const unknown = await mocks.fetchTrafficAggregate('removed-node', 'month')
    expect(unknown).toMatchObject({ agents: [], trend: [], top_nodes: [], top_rules: [] })
  })

  it('keeps the default fixtures when no flag is set', async () => {
    const mocks = await loadMocks(null)
    const agents = await mocks.fetchAgents()
    const page = await mocks.fetchServicesPage({ page: 1, pageSize: 20 })
    const attention = await mocks.fetchDashboardAttention()

    expect(agents.length).toBeGreaterThan(30)
    expect(agents.some((agent) => agent.status === 'offline')).toBe(true)
    expect(page.total).toBeGreaterThan(500)
    expect(attention.offline.count).toBeGreaterThan(0)
    expect(attention.blocked.count).toBeGreaterThan(0)
    expect(attention.expiring_certs.count).toBeGreaterThan(0)
    expect(attention.services.attention.length).toBeGreaterThan(0)
  })

  it('emptyServices: empty service list and every total is 0', async () => {
    const mocks = await loadMocks({ emptyServices: true })
    const page = await mocks.fetchServicesPage({ page: 1, pageSize: 20 })
    const web = await mocks.fetchServicesPage({ kind: 'web', page: 1, pageSize: 20 })
    const attention = await mocks.fetchDashboardAttention()
    const agents = await mocks.fetchAgents()

    expect(page.items).toEqual([])
    expect(page.total).toBe(0)
    expect(page.counts).toEqual({ all: 0, web: 0, port: 0, attention: 0, impaired: 0 })
    expect(web.total).toBe(0)
    expect(await mocks.fetchAllServices()).toEqual([])
    expect(attention.services).toMatchObject({ total: 0, web: 0, port: 0, by_status: {}, attention: [] })
    expect(agents.every((agent) => agent.services_count.web === 0 && agent.services_count.port === 0)).toBe(true)
    // Nodes are untouched: only services are emptied.
    expect(agents.length).toBeGreaterThan(30)
  })

  it('allHealthy: nodes online and synced, services active, no expiring certs, empty attention', async () => {
    const mocks = await loadMocks({ allHealthy: true })
    const agents = await mocks.fetchAgents()
    const services = await mocks.fetchAllServices()
    const attention = await mocks.fetchDashboardAttention()
    const certificates = await allCertificates(mocks, agents)

    expect(agents.length).toBeGreaterThan(30)
    for (const agent of agents) {
      expect(agent.status, agent.id).toBe('online')
      expect(agent.current_revision, agent.id).toBe(agent.desired_revision)
      expect(agent.last_apply_status, agent.id).toBe('success')
      expect(agent.config_blocked || '', agent.id).toBe('')
    }
    expect(services.length).toBeGreaterThan(500)
    expect(new Set(services.map((service) => service.status))).toEqual(new Set(['active']))

    expect(attention.offline.count).toBe(0)
    expect(attention.blocked.count).toBe(0)
    expect(attention.sync_failed.count).toBe(0)
    expect(attention.expiring_certs.count).toBe(0)
    expect(attention.services.attention).toEqual([])
    expect(attention.services.by_status).toEqual({ active: services.length })

    const soon = Date.now() + 30 * 24 * 60 * 60 * 1000
    for (const certificate of certificates) {
      expect(certificate.status).toBe('active')
      expect(certificate.last_error).toBe('')
      expect(new Date(certificate.not_after).getTime()).toBeGreaterThan(soon)
    }
  })

  it('singleNode: only the local node and what runs on it', async () => {
    const mocks = await loadMocks({ singleNode: true })
    const agents = await mocks.fetchAgents()
    const services = await mocks.fetchAllServices()
    const attention = await mocks.fetchDashboardAttention()

    expect(agents.map((agent) => agent.id)).toEqual(['local'])
    expect(services.length).toBeGreaterThan(0)
    for (const service of services) {
      expect(service.nodes.every((node) => node.agent_id === 'local'), service.name).toBe(true)
    }
    expect(await mocks.fetchCertificates('edge-1')).toEqual([])
    expect((await mocks.fetchCertificates('local')).length).toBeGreaterThan(0)
    expect(attention.offline.count).toBe(0)
    expect(attention.sync_failed.count).toBe(0)
  })

  it('combines flags', async () => {
    const mocks = await loadMocks({ singleNode: true, emptyServices: true })
    expect((await mocks.fetchAgents()).map((agent) => agent.id)).toEqual(['local'])
    expect((await mocks.fetchServicesPage({ page: 1, pageSize: 20 })).total).toBe(0)
  })
})
