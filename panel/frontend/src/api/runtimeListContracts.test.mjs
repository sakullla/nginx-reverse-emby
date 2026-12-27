// @vitest-environment node

import { beforeEach, describe, expect, it, vi } from 'vitest'

const requests = vi.hoisted(() => ({ get: vi.fn() }))

vi.mock('./client', () => ({
  api: { get: requests.get },
  longRunningRequest: { timeout: 0 }
}))

vi.mock('../stores/operations', () => ({ recordAcceptedOperation: vi.fn() }))

const runtime = await import('./runtime.js')
const services = await import('./services.js')
const { PANEL_QUERY_DEFAULTS, createPanelQueryClient } = await import('./queryClient.js')

describe('runtime list contract (02 ADR-3/4/5)', () => {
  beforeEach(() => {
    requests.get.mockReset()
  })

  it('fetchAgentsPage sends the paged /agents params and normalizes counts', async () => {
    requests.get.mockResolvedValueOnce({ data: {
      agents: [{ id: 'edge-1', name: 'Edge', services_count: { web: 2, port: 1 } }],
      total: 41,
      page: 3,
      page_size: 20,
      counts: { all: 41, online: 30, offline: 11 }
    } })

    const page = await runtime.fetchAgentsPage({ page: 3, pageSize: 20, q: ' hk ', status: 'online', mode: 'all', tag: 'edge', sort: '-last_seen_at' })

    expect(requests.get).toHaveBeenCalledWith('/agents', { params: { page: 3, page_size: 20, q: 'hk', status: 'online', tag: 'edge', sort: '-last_seen_at' } })
    expect(page).toMatchObject({ total: 41, page: 3, page_size: 20, counts: { all: 41, online: 30, offline: 11, failed: 0, pending: 0, upgrade: 0 } })
    expect(page.items[0]).toMatchObject({ id: 'edge-1', services_total: 3 })
  })

  it('asks /agents, /certificates and /relay-listeners for tag facets and keeps them', async () => {
    requests.get
      .mockResolvedValueOnce({ data: { agents: [], total: 0, facets: { tags: { hk: 3, edge: '2', none: 0 } } } })
      .mockResolvedValueOnce({ data: { certificates: [{ id: 1, domain: 'a.example', tags: ['media'] }], total: 1, facets: { tags: { media: 1 } } } })
      .mockResolvedValueOnce({ data: { listeners: [], total: 0, facets: { tags: {} } } })
      .mockResolvedValueOnce({ data: { listeners: [], total: 0 } })

    const agents = await runtime.fetchAgentsPage({ page: 1, pageSize: 1, tag: 'hk', facets: ['tags', 'unknown'] })
    const certs = await runtime.fetchCertificatesPage({ page: 1, pageSize: 1, tags: ['media'], facets: ['tags'] })
    const listeners = await runtime.fetchRelayListenersPage({ page: 1, pageSize: 1, facets: 'tags' })
    const plain = await runtime.fetchRelayListenersPage({ page: 1 })

    expect(requests.get.mock.calls[0]).toEqual(['/agents', { params: { page: 1, page_size: 1, tag: 'hk', facets: 'tags' } }])
    expect(agents.facets).toEqual({ tags: { hk: 3, edge: 2 } })
    expect(requests.get.mock.calls[1]).toEqual(['/certificates', { params: { page: 1, page_size: 1, tags: 'media', facets: 'tags' } }])
    expect(certs.facets).toEqual({ tags: { media: 1 } })
    expect(requests.get.mock.calls[2]).toEqual(['/relay-listeners', { params: { page: 1, page_size: 1, facets: 'tags' } }])
    expect(listeners.facets).toEqual({ tags: {} })
    expect(requests.get.mock.calls[3][1].params.facets).toBeUndefined()
    expect(plain).not.toHaveProperty('facets')
  })

  it('clamps the /agents page size to the backend maximum', async () => {
    requests.get.mockResolvedValueOnce({ data: { agents: [], total: 0 } })
    await runtime.fetchAgentsPage({ pageSize: 500 })
    expect(requests.get.mock.calls[0][1].params).toEqual({ page: 1, page_size: 100 })
  })

  it('fetchAgentOptions searches, resolves ids and returns ids_only answers', async () => {
    requests.get
      .mockResolvedValueOnce({ data: { items: [{ id: 'hk-01', name: 'HK', status: 'offline', online: false, tags: ['hk'], host: '1.2.3.4', last_seen: 't' }], total: 1, page: 1, page_size: 50 } })
      .mockResolvedValueOnce({ data: { ids: ['a', 'b'], total: 12000, truncated: true } })

    const page = await runtime.fetchAgentOptions({ q: 'hk', status: 'offline', ids: ['b', 'a', 'a'], pageSize: 500 })
    const all = await runtime.fetchAgentOptions({ q: 'hk', idsOnly: true, page: 4 })

    expect(requests.get.mock.calls[0]).toEqual(['/agents/options', { params: { page: 1, page_size: 200, q: 'hk', status: 'offline', ids: 'b,a' } }])
    expect(page.items[0]).toEqual({ id: 'hk-01', name: 'HK', platform: '', status: 'offline', online: false, mode: '', tags: ['hk'], host: '1.2.3.4', last_seen: 't' })
    expect(requests.get.mock.calls[1]).toEqual(['/agents/options', { params: { q: 'hk', ids_only: 1 } }])
    expect(all).toEqual({ ids: ['a', 'b'], total: 12000, truncated: true })
  })

  it('fetchRelayListenerOptions sends agent, enabled, tag, exclude and ids filters', async () => {
    requests.get
      .mockResolvedValueOnce({ data: { items: [{ id: '7', name: 'relay-7', agent_id: 'edge', agent_name: 'Edge', host: 'r.example', port: 7443, enabled: true, status: 'active', tags: ['relay'] }], total: 1 } })
      .mockResolvedValueOnce({ data: { ids: [3, '4'], total: 2 } })

    const page = await runtime.fetchRelayListenerOptions({ q: '#7', agentId: 'edge', downloadForAgent: 'remote', enabled: true, excludeIds: [3, 4], ids: [7] })
    const ids = await runtime.fetchRelayListenerOptions({ agentId: 'all', idsOnly: true, tag: ['hk', 'edge'] })

    expect(requests.get.mock.calls[0]).toEqual(['/relay-listeners/options', { params: { page: 1, page_size: 50, q: '#7', agent_id: 'edge', download_for_agent: 'remote', enabled: true, exclude_ids: '3,4', ids: '7' } }])
    expect(page.items[0]).toMatchObject({ id: 7, agent_name: 'Edge', port: 7443, enabled: true })
    expect(requests.get.mock.calls[1]).toEqual(['/relay-listeners/options', { params: { tag: 'hk,edge', ids_only: 1 } }])
    expect(ids).toEqual({ ids: [3, 4], total: 2, truncated: false })
  })

  it('fetchTrafficSummaries batches at most 100 agent ids per request and merges the answers', async () => {
    const ids = Array.from({ length: 150 }, (_, index) => `n-${index}`)
    requests.get.mockImplementation(async (_path, { params }) => ({ data: { summaries: Object.fromEntries(params.agent_ids.split(',').map((id) => [id, { used_bytes: 5, quota_bytes: null, blocked: false, cycle_start: 'a', cycle_end: 'b' }])) } }))

    const summaries = await runtime.fetchTrafficSummaries([...ids, 'n-0'])

    expect(requests.get).toHaveBeenCalledTimes(2)
    expect(requests.get.mock.calls.map(([path, config]) => [path, config.params.agent_ids.split(',').length])).toEqual([['/traffic-summaries', 100], ['/traffic-summaries', 50]])
    expect(Object.keys(summaries)).toHaveLength(150)
    expect(summaries['n-149']).toEqual({ used_bytes: 5, quota_bytes: null, remaining_bytes: null, blocked: false, direction: 'both', cycle_start: 'a', cycle_end: 'b' })
  })

  it('sends no request for an empty traffic summary batch', async () => {
    await expect(runtime.fetchTrafficSummaries([])).resolves.toEqual({})
    expect(requests.get).not.toHaveBeenCalled()
  })

  it('extends list params with sort, ownership, exclude_ids and expiring_within_days', async () => {
    expect(runtime.buildListQueryParams({ sort: '-listen_port', ownership: 'managed', excludeIds: [9, 2], expiringWithinDays: 30 })).toEqual({
      page: 1, page_size: 20, sort: '-listen_port', ownership: 'service_managed', exclude_ids: '9,2', expiring_within_days: '30'
    })
    expect(runtime.buildListQueryParams({ sort: 'name; drop', ownership: 'other', excludeIds: [], expiringWithinDays: 0 })).toEqual({ page: 1, page_size: 20 })

    requests.get.mockResolvedValueOnce({ data: { listeners: [], total: 0 } })
    await runtime.fetchRelayListenersPage({ ownership: 'manual', sort: 'name' })
    expect(requests.get).toHaveBeenLastCalledWith('/relay-listeners', { params: { page: 1, page_size: 20, sort: 'name', ownership: 'manual' } })

    requests.get.mockResolvedValueOnce({ data: { certificates: [], total: 0 } })
    await runtime.fetchCertificatesPage({ expiringWithinDays: 30, sort: 'not_after' })
    expect(requests.get).toHaveBeenLastCalledWith('/certificates', { params: { page: 1, page_size: 20, sort: 'not_after', expiring_within_days: '30' } })
  })

  it('fetchServicesPage sends entry agent_id, via_agent_id and facets and keeps traffic and facets', async () => {
    requests.get.mockResolvedValueOnce({ data: {
      services: [{ id: 3, kind: 'web', traffic: { used_bytes: '42', cycle_start: 's', cycle_end: 'e' } }, { id: 4, kind: 'port' }],
      total: 2,
      page: 1,
      page_size: 50,
      counts: { all: 2, web: 1, port: 1, attention: 0 },
      facets: { tags: { media: 2, bad: -1 } }
    } })

    const page = await services.fetchServicesPage({ agentId: 'edge-1', viaAgentId: 'relay-9', facets: ['tags', 'nope'], egressProfileId: 2, relayListenerId: '7', page: 1, pageSize: 50 })

    expect(requests.get).toHaveBeenCalledWith('/services', { params: {
      agent_id: 'edge-1', via_agent_id: 'relay-9', egress_profile_id: '2', relay_listener_id: '7', facets: 'tags', page: 1, page_size: 50
    } })
    expect(page.items[0].traffic).toEqual({ used_bytes: 42, cycle_start: 's', cycle_end: 'e' })
    expect(page.items[1]).not.toHaveProperty('traffic')
    expect(page.facets).toEqual({ tags: { media: 2 } })
  })
})

describe('query client defaults (02 ADR-7)', () => {
  it('uses a 30s stale time, no refetch on window focus and one retry', () => {
    expect(PANEL_QUERY_DEFAULTS).toEqual({ staleTime: 30_000, refetchOnWindowFocus: false, retry: 1 })
    const client = createPanelQueryClient()
    expect(client.getDefaultOptions().queries).toMatchObject({ staleTime: 30_000, refetchOnWindowFocus: false, retry: 1 })
  })
})
