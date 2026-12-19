import { describe, expect, it } from 'vitest'
import {
  createRequestCollector,
  duplicateRequests,
  duplicateRequestsWithinLoad,
  normalizeRequestRecord,
  parsePanelApiUrl,
  perAgentFanout,
  requestKey,
  summarizeLongTasks,
  summarizeStepRequests
} from './requests.mjs'

describe('parsePanelApiUrl', () => {
  it('strips the /panel-api prefix and sorts the query', () => {
    expect(parsePanelApiUrl('http://localhost:5173/panel-api/services?page_size=50&page=1&kind=web')).toEqual({
      path: '/services',
      query: { kind: 'web', page: '1', page_size: '50' }
    })
  })

  it('ignores non-panel requests and look-alike prefixes', () => {
    expect(parsePanelApiUrl('http://localhost:5173/src/main.js')).toBeNull()
    expect(parsePanelApiUrl('http://localhost:5173/panel-apix/services')).toBeNull()
    expect(parsePanelApiUrl('http://localhost:5173/panel-api')).toEqual({ path: '/', query: {} })
  })
})

describe('perAgentFanout', () => {
  const get = (path, source = 'network') => normalizeRequestRecord({ method: 'GET', path, source })

  it('flags two or more per-agent relay-listener, traffic-summary or certificate requests', () => {
    const records = [
      get('/agents/edge-1/relay-listeners'),
      get('/agents/edge-2/relay-listeners', 'dev-mock'),
      get('/agents/edge-1/traffic-summary')
    ]
    expect(perAgentFanout(records)).toEqual({
      flagged: true,
      count: 3,
      agents: ['edge-1', 'edge-2'],
      kinds: ['relay-listeners', 'traffic-summary']
    })
  })

  it('does not flag a single per-agent request or the batch and options endpoints', () => {
    expect(perAgentFanout([get('/agents/edge-1/traffic-summary')]).flagged).toBe(false)
    const batch = [get('/agents/options'), get('/relay-listeners/options'), get('/traffic-summaries'), get('/agents/edge-1/stats'), get('/agents/edge-2/stats')]
    expect(perAgentFanout(batch)).toMatchObject({ flagged: false, count: 0 })
  })
})

describe('duplicateRequests', () => {
  it('groups by method, path and query regardless of query order', () => {
    const records = [
      normalizeRequestRecord({ method: 'GET', url: 'http://x/panel-api/services?page=1&kind=web' }),
      normalizeRequestRecord({ method: 'get', path: '/services', query: { kind: 'web', page: 1 }, source: 'dev-mock' }),
      normalizeRequestRecord({ method: 'GET', path: '/services', query: { kind: 'port', page: 1 } }),
      normalizeRequestRecord({ method: 'POST', path: '/services' }),
      normalizeRequestRecord({ method: 'GET', path: '/agents' }),
      normalizeRequestRecord({ method: 'GET', path: '/agents' }),
      normalizeRequestRecord({ method: 'GET', path: '/agents' })
    ]
    expect(duplicateRequests(records)).toEqual([
      { key: 'GET /agents', count: 3 },
      { key: 'GET /services?kind=web&page=1', count: 2 }
    ])
  })

  it('builds stable keys with empty values dropped', () => {
    expect(requestKey({ method: 'get', path: '/agents/options', query: { q: '', page: 2, ids: 'a,b' } })).toBe('GET /agents/options?ids=a%2Cb&page=2')
  })
})

describe('summarizeStepRequests', () => {
  it('reports every request in time order with the derived flags', () => {
    const summary = summarizeStepRequests([
      { method: 'GET', path: '/agents/b/relay-listeners', source: 'dev-mock', t: 30 },
      { method: 'GET', path: '/agents', t: 5 },
      { method: 'GET', path: '/agents/a/relay-listeners', source: 'dev-mock', t: 20 },
      { method: 'GET', path: '/agents', t: 40 }
    ])
    expect(summary).toMatchObject({
      total: 4,
      perAgentFanout: true,
      perAgentFanoutRequests: 2,
      perAgentFanoutAgents: 2,
      duplicates: [{ key: 'GET /agents', count: 2 }]
    })
    expect(summary.requests.map((record) => record.t)).toEqual([5, 20, 30, 40])
    expect(summary.requests[1]).toMatchObject({ source: 'dev-mock', path: '/agents/a/relay-listeners' })
  })

  it('reports a clean step', () => {
    expect(summarizeStepRequests([
      { method: 'GET', path: '/services', query: { page: 1, page_size: 50 } },
      { method: 'GET', path: '/agents/options', query: { ids: 'local' } }
    ])).toMatchObject({ total: 2, perAgentFanout: false, perAgentFanoutRequests: 0, duplicates: [] })
  })
})

describe('createRequestCollector', () => {
  it('collects per step with step-relative times and resets on take', () => {
    let clock = 1000
    const collector = createRequestCollector({ now: () => clock })
    collector.start()
    clock = 1010
    collector.addUrl('GET', 'http://localhost/panel-api/auth/verify')
    clock = 1025
    collector.add({ method: 'GET', path: '/agents/options', query: { page: 1 }, source: 'dev-mock' })
    expect(collector.addUrl('GET', 'http://localhost/assets/app.js')).toBeNull()
    expect(collector.size()).toBe(2)

    const first = collector.take()
    expect(first.map((record) => [record.path, record.t, record.source])).toEqual([
      ['/auth/verify', 10, 'network'],
      ['/agents/options', 25, 'dev-mock']
    ])
    expect(collector.size()).toBe(0)
    clock = 1100
    collector.start()
    collector.addUrl('POST', 'http://localhost/panel-api/services')
    expect(collector.take()).toEqual([{ method: 'POST', path: '/services', query: {}, source: 'network', t: 0, load: 0 }])
  })
})

describe('duplicates within one document load', () => {
  it('separates per-load bootstrap repeats from real duplicates', () => {
    const collector = createRequestCollector({ now: () => 0 })
    collector.start()
    collector.newLoad()
    collector.addUrl('GET', 'http://x/panel-api/auth/verify')
    collector.add({ method: 'GET', path: '/agents', source: 'dev-mock' })
    collector.newLoad()
    collector.addUrl('GET', 'http://x/panel-api/auth/verify')
    collector.add({ method: 'GET', path: '/agents', source: 'dev-mock' })
    collector.add({ method: 'GET', path: '/agents', source: 'dev-mock' })
    const records = collector.take()

    expect(duplicateRequests(records).map((item) => item.key)).toEqual(['GET /agents', 'GET /auth/verify'])
    expect(duplicateRequestsWithinLoad(records)).toEqual([{ key: 'GET /agents', count: 2, load: 2 }])
    expect(summarizeStepRequests(records)).toMatchObject({ documentLoads: 2, duplicatesWithinLoad: [{ key: 'GET /agents', count: 2, load: 2 }] })
  })
})

describe('summarizeLongTasks', () => {
  it('counts long tasks and sums their durations', () => {
    expect(summarizeLongTasks([{ duration: 60.4 }, { duration: 120.6 }])).toEqual({ count: 2, totalMs: 181, maxMs: 121 })
    expect(summarizeLongTasks([])).toEqual({ count: 0, totalMs: 0, maxMs: 0 })
  })
})
