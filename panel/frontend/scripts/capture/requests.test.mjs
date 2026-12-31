import { expect, it } from 'vitest'
import { createRequestCollector, summarizeStepRequests } from './requests.mjs'

it('traces per-agent requests and duplicate loads without counting a normal bootstrap twice', () => {
  const collector = createRequestCollector({ now: () => 0 })
  collector.start()
  collector.newLoad()
  collector.addUrl('GET', 'http://x/panel-api/auth/verify')
  collector.newLoad()
  collector.addUrl('GET', 'http://x/panel-api/auth/verify')
  collector.addUrl('GET', 'http://x/panel-api/services?page=1&kind=web')
  collector.add({ method: 'GET', path: '/services', query: { kind: 'web', page: 1 }, source: 'dev-mock' })
  collector.add({ method: 'GET', path: '/agents/a/relay-listeners', source: 'dev-mock' })
  collector.addUrl('GET', 'http://x/panel-api/agents/b/relay-listeners')
  collector.addUrl('GET', 'http://x/assets/app.js')

  expect(summarizeStepRequests(collector.take())).toMatchObject({
    total: 6,
    documentLoads: 2,
    perAgentFanout: true,
    perAgentFanoutAgents: 2,
    duplicatesWithinLoad: [{ key: 'GET /services?kind=web&page=1', count: 2, load: 2 }]
  })
  expect(collector.size()).toBe(0)
})
