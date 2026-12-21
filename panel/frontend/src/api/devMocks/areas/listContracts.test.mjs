// @vitest-environment node

// DEV mock semantics of the 02 list contract: entry-only agent_id and
// via_agent_id, filter-aware counts, tag facets, per-page traffic, the
// paged /agents mode, the options endpoints with ids/ids_only, server-side
// relay and certificate filters and the batch traffic summaries.
import { afterAll, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest'

let flags = {}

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

async function loadMocks(nextFlags = {}) {
  flags = nextFlags
  vi.resetModules()
  vi.stubEnv('DEV', true)
  vi.stubGlobal('window', { setTimeout: globalThis.setTimeout })
  vi.stubGlobal('localStorage', {
    getItem: vi.fn((key) => (key === 'panel_dev_mock_flags' ? JSON.stringify(flags) : null)),
    setItem: vi.fn(),
    removeItem: vi.fn()
  })
  return import('../index.js')
}

describe('dev mock services list contract', () => {
  let mocks
  beforeEach(async () => {
    mocks = await loadMocks()
  })

  it('agent_id matches the entry node only; via_agent_id matches any node on the path', async () => {
    // "Jellyfin 平滑切换" enters on edge-1 and is served by local through relay.
    const entryLocal = await mocks.fetchAllServices({ agentId: 'local' })
    const viaLocal = await mocks.fetchAllServices({ viaAgentId: 'local' })

    expect(entryLocal.every((service) => service.entry_agent_id === 'local')).toBe(true)
    const relayed = viaLocal.find((service) => service.entry_agent_id === 'edge-1' && service.service_agent_id === 'local')
    expect(relayed).toBeTruthy()
    expect(entryLocal.some((service) => service.id === relayed.id)).toBe(false)
    expect(viaLocal.length).toBeGreaterThan(entryLocal.length)
  })

  it('counts follow every filter except kind and facets count tags over every filter except tag', async () => {
    const all = await mocks.fetchServicesPage({ page: 1, pageSize: 5, facets: 'tags' })
    const local = await mocks.fetchServicesPage({ agentId: 'local', page: 1, pageSize: 5, facets: ['tags'] })
    const localWeb = await mocks.fetchServicesPage({ agentId: 'local', kind: 'web', page: 1, pageSize: 5 })
    const localMedia = await mocks.fetchServicesPage({ agentId: 'local', tag: 'media', page: 1, pageSize: 5, facets: 'tags' })
    const everyLocal = await mocks.fetchAllServices({ agentId: 'local' })

    expect(local.counts.all).toBe(everyLocal.length)
    expect(local.counts.all).toBeLessThan(all.counts.all)
    expect(local.counts.web + local.counts.port).toBe(local.counts.all)
    expect(localWeb.counts).toEqual(local.counts)
    expect(localWeb.total).toBe(local.counts.web)
    expect(localMedia.counts.all).toBeLessThan(local.counts.all)
    // The tag facet ignores the tag filter itself.
    expect(localMedia.facets.tags).toEqual(local.facets.tags)
    expect(local.facets.tags.media).toBe(everyLocal.filter((service) => service.tags.includes('media')).length)
    expect(localWeb.facets).toBeUndefined()

    const attention = await mocks.fetchServicesPage({ agentId: 'local', status: 'attention', page: 1, pageSize: 50 })
    expect(attention.counts.attention).toBe(attention.total)
  })

  it('page items carry the cycle traffic of their entry node', async () => {
    const page = await mocks.fetchServicesPage({ page: 1, pageSize: 3 })
    for (const item of page.items) {
      expect(item.traffic).toMatchObject({ cycle_start: expect.any(String), cycle_end: expect.any(String) })
      expect(item.traffic.used_bytes).toBeGreaterThanOrEqual(0)
    }
  })
})

describe('dev mock agents list contract', () => {
  let mocks
  beforeEach(async () => {
    mocks = await loadMocks()
  })

  it('pages /agents with status counts that ignore the status filter', async () => {
    const all = await mocks.fetchAgentsPage({ page: 1, pageSize: 10 })
    const offline = await mocks.fetchAgentsPage({ status: 'offline', page: 1, pageSize: 100 })
    const full = await mocks.fetchAgents()

    expect(all.total).toBe(full.length)
    expect(all.items).toHaveLength(10)
    expect(all.counts.all).toBe(full.length)
    expect(offline.counts).toEqual(all.counts)
    expect(offline.total).toBe(all.counts.offline)
    expect(offline.items.every((agent) => agent.status === 'offline')).toBe(true)
    expect(all.counts.online + all.counts.offline + all.counts.failed + all.counts.pending).toBe(all.counts.all)
  })

  it('searches, filters by tag and sorts the paged list', async () => {
    const hk = await mocks.fetchAgentsPage({ q: '香港', page: 1, pageSize: 100, sort: '-name' })
    expect(hk.total).toBeGreaterThan(1)
    expect(hk.items.every((agent) => agent.name.includes('香港'))).toBe(true)
    const names = hk.items.map((agent) => agent.name)
    expect(names).toEqual([...names].sort((a, b) => b.localeCompare(a)))
    const edge = await mocks.fetchAgentsPage({ tag: 'edge', page: 1, pageSize: 100 })
    expect(edge.items.map((agent) => agent.id).sort()).toEqual(['edge-1', 'edge-2'])
  })

  it('counts agent tags over every filter except tag', async () => {
    const all = await mocks.fetchAgentsPage({ page: 1, pageSize: 1, facets: 'tags' })
    const edgeOnly = await mocks.fetchAgentsPage({ tag: 'edge', page: 1, pageSize: 1, facets: ['tags'] })
    const offline = await mocks.fetchAgentsPage({ status: 'offline', page: 1, pageSize: 100, facets: 'tags' })
    const full = await mocks.fetchAgents()

    expect(all.facets.tags.edge).toBe(full.filter((agent) => agent.tags.includes('edge')).length)
    expect(edgeOnly.total).toBe(2)
    expect(edgeOnly.facets.tags).toEqual(all.facets.tags)
    const offlineTags = {}
    for (const agent of offline.items) for (const tag of agent.tags) offlineTags[tag] = (offlineTags[tag] || 0) + 1
    expect(offline.facets.tags).toEqual(offlineTags)
    expect((await mocks.fetchAgentsPage({ page: 1 })).facets).toBeUndefined()
  })

  it('serves picker options by name with ids lookup and ids_only', async () => {
    const first = await mocks.fetchAgentOptions({ page: 1, pageSize: 5 })
    const second = await mocks.fetchAgentOptions({ page: 2, pageSize: 5 })
    const byIds = await mocks.fetchAgentOptions({ ids: ['edge-2', 'local', 'missing'] })
    const offlineIds = await mocks.fetchAgentOptions({ status: 'offline', idsOnly: true })
    const offline = await mocks.fetchAgentsPage({ status: 'offline', page: 1, pageSize: 100 })

    expect(first.items).toHaveLength(5)
    expect(Object.keys(first.items[0]).sort()).toEqual(['host', 'id', 'last_seen', 'mode', 'name', 'online', 'platform', 'status', 'tags'])
    expect(second.items[0].id).not.toBe(first.items[0].id)
    expect(first.total).toBe(second.total)
    expect(byIds.items.map((item) => item.id).sort()).toEqual(['edge-2', 'local'])
    expect(offlineIds.ids.sort()).toEqual(offline.items.map((agent) => agent.id).sort())
    expect(offlineIds).toMatchObject({ total: offline.total, truncated: false })
  })
})

describe('dev mock relay listener and certificate filters', () => {
  let mocks
  beforeEach(async () => {
    mocks = await loadMocks()
  })

  it('relay options search, exclude used listeners and resolve ids', async () => {
    const all = await mocks.fetchRelayListenerOptions({})
    const excluded = await mocks.fetchRelayListenerOptions({ excludeIds: [1] })
    const byHost = await mocks.fetchRelayListenerOptions({ q: 'relay-b.example' })
    const edge = await mocks.fetchRelayListenerOptions({ agentId: 'edge-1', idsOnly: true })

    expect(all.items[0]).toEqual(expect.objectContaining({ id: 1, agent_id: 'local', agent_name: '本机 Agent', host: 'relay-a.example.com', port: 7443, enabled: true }))
    expect(excluded.items.map((item) => item.id)).not.toContain(1)
    expect(excluded.total).toBe(all.total - 1)
    expect(byHost.items.map((item) => item.id)).toEqual([2])
    expect(edge.ids.sort()).toEqual([2, 4])
  })

  it('relay options filter by tag with any-of semantics', async () => {
    const all = await mocks.fetchRelayListenerOptions({})
    const tagged = await mocks.fetchRelayListenerOptions({ tag: 'relay' })
    const anyOf = await mocks.fetchRelayListenerOptions({ tag: 'missing,shared' })
    const none = await mocks.fetchRelayListenerOptions({ tag: 'missing', idsOnly: true })
    expect(tagged.total).toBe(all.total)
    expect(anyOf.total).toBe(all.total)
    expect(none).toEqual({ ids: [], total: 0, truncated: false })
  })

  it('relay list applies ownership, exclude_ids and sort before total and paging', async () => {
    const byPort = await mocks.fetchRelayListenersPage({ sort: '-listen_port', page: 1, pageSize: 10 })
    expect(byPort.items.map((item) => item.listen_port)).toEqual([9443, 8443, 7443])
    const without = await mocks.fetchRelayListenersPage({ excludeIds: ['2'], page: 1, pageSize: 10 })
    expect(without.total).toBe(2)
    const managed = await mocks.fetchRelayListenersPage({ ownership: 'service_managed', page: 1, pageSize: 10 })
    const manual = await mocks.fetchRelayListenersPage({ ownership: 'manual', page: 1, pageSize: 10 })
    expect(managed.total + manual.total).toBe(byPort.total)
  })

  it('certificate list filters expiring certificates and #id server-side', async () => {
    const all = await mocks.fetchCertificatesPage({ page: 1, pageSize: 100 })
    const expiring = await mocks.fetchCertificatesPage({ expiringWithinDays: 30, sort: 'not_after', page: 1, pageSize: 1 })
    const exact = await mocks.fetchCertificatesPage({ q: '#id=3', agentId: 'edge-1', page: 1, pageSize: 20 })

    const limit = Date.now() + 30 * 24 * 3600 * 1000
    const expected = all.items.filter((cert) => Date.parse(cert.not_after) <= limit)
    expect(expiring.total).toBe(expected.length)
    expect(expiring.items).toHaveLength(1)
    expect(Date.parse(expiring.items[0].not_after)).toBe(Math.min(...expected.map((cert) => Date.parse(cert.not_after))))
    expect(exact.items.map((cert) => cert.id)).toEqual([3])
    expect(exact.total).toBe(1)
  })

  it('certificate and relay lists filter tags and count them over every other filter', async () => {
    const certs = await mocks.fetchCertificatesPage({ page: 1, pageSize: 100, facets: ['tags'] })
    const relayTagged = await mocks.fetchCertificatesPage({ tags: ['relay'], page: 1, pageSize: 1, facets: 'tags' })
    const edgeCerts = await mocks.fetchCertificatesPage({ agentId: 'edge-1', tags: ['uploaded', 'media'], page: 1, pageSize: 100, facets: 'tags' })
    const countTags = (items) => {
      const counts = {}
      for (const item of items) for (const tag of new Set(item.tags || [])) counts[tag] = (counts[tag] || 0) + 1
      return counts
    }

    expect(certs.facets.tags).toEqual(countTags(certs.items))
    expect(relayTagged.total).toBe(certs.items.filter((cert) => cert.tags.includes('relay')).length)
    expect(relayTagged.facets.tags).toEqual(certs.facets.tags)
    expect(edgeCerts.items.map((cert) => cert.id).sort()).toEqual([1, 3])
    const edgeAll = await mocks.fetchCertificatesPage({ agentId: 'edge-1', page: 1, pageSize: 100 })
    expect(edgeCerts.facets.tags).toEqual(countTags(edgeAll.items))
    expect(edgeAll.facets).toBeUndefined()

    const listeners = await mocks.fetchRelayListenersPage({ page: 1, pageSize: 100, facets: 'tags' })
    const someTag = Object.keys(listeners.facets.tags)[0]
    const tagged = await mocks.fetchRelayListenersPage({ tags: [someTag], page: 1, pageSize: 100, facets: 'tags' })
    expect(listeners.facets.tags).toEqual(countTags(listeners.items))
    expect(tagged.total).toBe(listeners.facets.tags[someTag])
    expect(tagged.facets.tags).toEqual(listeners.facets.tags)
    const byCert = await mocks.fetchRelayListenersPage({ certificateId: 2, page: 1, pageSize: 100 })
    expect(byCert.items.length).toBeGreaterThan(0)
    expect(byCert.items.every((listener) => listener.certificate_id === 2)).toBe(true)
  })

  it('expiring_within_days keeps expired certificates and treats 0 as a filter, like the backend', async () => {
    const all = await mocks.fetchCertificatesPage({ page: 1, pageSize: 100 })
    const expired = all.items.filter((cert) => Date.parse(cert.not_after) < Date.now())
    const zero = await mocks.fetchCertificatesPage({ expiringWithinDays: 0, page: 1, pageSize: 100 })
    const week = await mocks.fetchCertificatesPage({ expiring_within_days: '7', page: 1, pageSize: 100 })
    const unset = await mocks.fetchCertificatesPage({ expiringWithinDays: null, page: 1, pageSize: 100 })

    expect(expired.length).toBeGreaterThan(0)
    expect(zero.total).toBe(expired.length)
    expect(zero.items.map((cert) => cert.domain).sort()).toEqual(expired.map((cert) => cert.domain).sort())
    // 7 days keeps the expired ones and those with at most 7 whole days left.
    expect(week.total).toBe(all.items.filter((cert) => Date.parse(cert.not_after) < Date.now() + 8 * 24 * 3600 * 1000).length)
    expect(week.total).toBeGreaterThan(zero.total)
    expect(unset.total).toBe(all.total)
  })

  it('expiringWithin follows service.matchesExpiringWithinDays at the day boundaries', async () => {
    const { expiringWithin } = await import('./certs.js')
    const now = Date.parse('2026-12-19T00:00:00Z')
    const at = (hours) => ({ not_after: new Date(now + hours * 3600 * 1000).toISOString() })
    const zero = expiringWithin(0, now)
    expect(zero(at(-24 * 400))).toBe(true)
    expect(zero(at(23))).toBe(true)
    expect(zero(at(24))).toBe(false)
    const thirty = expiringWithin(30, now)
    expect(thirty(at(30 * 24 + 23))).toBe(true)
    expect(thirty(at(31 * 24))).toBe(false)
    expect(thirty({ not_after: '' })).toBe(false)
    expect(thirty({ not_after: 'not a date' })).toBe(false)
    for (const unset of [undefined, null, '', '  ', -1, 'abc', 1.5]) expect(expiringWithin(unset, now)).toBeNull()
    expect(expiringWithin('0', now)).toBeTypeOf('function')
  })

  it('batch traffic summaries match the per-agent summary', async () => {
    const batch = await mocks.fetchTrafficSummaries(['local', 'edge-1', 'missing', 'local'])
    const single = await mocks.fetchTrafficSummary('edge-1')

    expect(Object.keys(batch).sort()).toEqual(['edge-1', 'local'])
    expect(batch['edge-1']).toEqual({
      used_bytes: single.used_bytes,
      quota_bytes: single.monthly_quota_bytes,
      remaining_bytes: single.remaining_bytes,
      blocked: single.blocked,
      direction: single.policy.direction,
      cycle_start: single.cycle_start,
      cycle_end: single.cycle_end
    })
  })
})
