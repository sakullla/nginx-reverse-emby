import { describe, expect, it } from 'vitest'
import { serviceRetiringEntry, serviceRouteHops } from './serviceRoute.js'

const t = (key) => key.split('.').at(-1)
const entry = { agent_id: 'edge', roles: ['entry'], state: 'applied', online: true }
const target = { agent_id: 'home', roles: ['relay'], state: 'applied', online: true }
const url = 'http://10.0.0.1:8096'
const confirmed = { confirmed: true, stale: false }
const probe = { kind: 'probe', agent_id: 'edge', target: url, status: 'ok' }
const direct = {
  kind: 'web',
  status: 'active',
  enabled: true,
  entry_agent_id: 'edge',
  entry: { frontend_url: 'https://a.example.com' },
  certificate: { state: 'ready' },
  backends: [{ url }],
  path: { mode: 'direct', determined: true },
  nodes: [entry]
}
const relay = { ...direct, service_agent_id: 'home', path: { mode: 'relay', determined: true }, nodes: [entry, target] }
const states = (service) => serviceRouteHops(service, t).map((hop) => `${hop.id}:${hop.state}:${hop.label}`)

describe('serviceRouteHops', () => {
  it('reports nothing as normal without evidence, even when every node applied the configuration', () => {
    expect(states(direct)).toEqual(['public:unknown:unverified', 'backend:unknown:untested'])
    expect(states(relay)).toEqual(['public:unknown:unverified', 'relay:unknown:untested', 'backend:unknown:untested'])
    expect(states({})).toEqual(['public:unknown:unverified', 'backend:unknown:noBackend'])
    expect(states({ ...direct, client_check: { confirmed: true, stale: true }, checks: [{ ...probe, stale: true }] }))
      .toEqual(['public:unknown:stale', 'backend:unknown:untested'])
  })

  it('confirms each hop only by the check that covers it', () => {
    expect(states({ ...direct, client_check: confirmed, checks: [probe] })).toEqual(['public:ok:confirmed', 'backend:ok:connected'])
    // The service node probes its backend directly, not through the Relay.
    expect(states({ ...relay, checks: [{ ...probe, agent_id: 'home' }] }))
      .toEqual(['public:unknown:unverified', 'relay:unknown:untested', 'backend:ok:connected'])
    // Periodic checks take the whole route.
    expect(states({ ...relay, health: { agent_id: 'edge', targets: [{ backend: 0, state: 'healthy' }] } }))
      .toEqual(['public:unknown:unverified', 'relay:ok:connected', 'backend:ok:connected'])
    expect(states({ ...relay, health: { agent_id: 'edge', targets: [{ backend: 0, state: 'unhealthy', status_code: 503 }] } })[1])
      .toBe('relay:ok:connected')
    // No answer at all: an earlier client confirmation no longer settles the Relay.
    expect(states({ ...relay, client_check: confirmed, health: { agent_id: 'edge', targets: [{ backend: 0, state: 'unhealthy' }] } }))
      .toEqual(['public:ok:confirmed', 'relay:unknown:untested', 'backend:failed:backendFailed'])
  })

  it.each([
    ['offline', { state: 'applied', online: false }, 'failed:nodeOffline'],
    ['offline and outdated', { state: 'blocked', blocked: 'needs_upgrade', online: false }, 'failed:nodeOffline'],
    ['rejected', { state: 'failed' }, 'failed:nodeFailed'],
    ['missing', { state: 'missing' }, 'failed:nodeMissing'],
    ['syncing', { state: 'pending' }, 'waiting:nodePending'],
    ['outdated', { state: 'blocked' }, 'waiting:nodeUpgrade']
  ])('marks the hops next to a node that is %s', (_, patch, expected) => {
    const evidence = { client_check: confirmed, checks: [probe, { ...probe, agent_id: 'home' }] }
    expect(states({ ...direct, ...evidence, nodes: [{ ...entry, ...patch }] })).toEqual([`public:${expected}`, `backend:${expected}`])
    expect(states({ ...relay, ...evidence, nodes: [entry, { ...target, ...patch }] }))
      .toEqual(['public:ok:confirmed', `relay:${expected}`, `backend:${expected}`])
  })

  it('separates certificate faults from a certificate still being issued', () => {
    const first = (certificate) => states({ ...direct, client_check: confirmed, certificate })[0]
    expect(first({ state: 'error' })).toBe('public:failed:certError')
    expect(first({ state: 'ready', not_after: '2020-01-01' })).toBe('public:failed:certExpired')
    expect(first({ state: 'issuing' })).toBe('public:waiting:certPending')
  })

  it('is grey for disabled and deleting services whatever was confirmed before', () => {
    const service = { ...relay, client_check: confirmed, checks: [{ ...probe, agent_id: 'home' }] }
    expect(states({ ...service, status: 'disabled', enabled: false }).every((hop) => hop.endsWith(':disabled:disabled'))).toBe(true)
    expect(states({ ...service, status: 'deleting' }).every((hop) => hop.endsWith(':waiting:deleting'))).toBe(true)
  })

  it('needs every backend confirmed and reports partial failures', () => {
    const backends = [{ url }, { url: 'http://10.0.0.2:8096' }]
    const last = (service) => states({ ...direct, backends, ...service }).at(-1)
    expect(last({ checks: [probe] })).toBe('backend:unknown:backendsUntested')
    expect(last({ health: { targets: [{ backend: 0, state: 'healthy' }, { backend: 1, state: 'unhealthy' }] } })).toBe('backend:failed:backendsFailed')
    expect(last({ health: { targets: [{ backend: 0, state: 'healthy' }, { backend: 1, state: 'healthy' }] } })).toBe('backend:ok:connected')
  })

  it('does not read a timeout or a server error as a verdict on the backend', () => {
    const last = (patch) => states({ ...direct, checks: [{ ...probe, ...patch }] }).at(-1)
    expect(last({ status: 'failed', message: 'dial tcp: i/o timeout' })).toBe('backend:unknown:timeout')
    expect(last({ status: 'failed', message: 'connection refused' })).toBe('backend:failed:backendFailed')
    expect(last({ message: 'HTTP 502' })).toBe('backend:unknown:untested')
  })

  it('leaves the target of a proxy entry open and flags an undecided path', () => {
    const proxy = { ...direct, kind: 'port', entry: { listen_mode: 'proxy', listen_port: 1080 }, certificate: null, backends: [] }
    expect(states({ ...proxy, client_check: confirmed })).toEqual(['public:ok:confirmed', 'backend:unknown:clientTarget'])
    expect(states({ ...relay, path: { mode: 'relay', determined: false } })[1]).toBe('relay:unknown:undetermined')
  })

  it('leaves the entry being replaced out of the current route', () => {
    const old = { agent_id: 'old', roles: ['previous_entry'], state: 'offline', online: false }
    const service = { ...direct, client_check: confirmed, nodes: [entry, old], cutover: { mode: 'parallel', from_agent_id: 'old', old_entry_serving: true } }
    expect(states(service)).toEqual(['public:ok:confirmed', 'backend:unknown:untested'])
    expect(serviceRetiringEntry(service, t)).toMatchObject({ id: 'old', state: 'failed', label: 'nodeOffline' })
    const online = { ...service, nodes: [entry, { ...old, state: 'applied', online: true }] }
    expect(serviceRetiringEntry(online, t)).toMatchObject({ state: 'unknown', label: 'oldServing' })
    expect(serviceRetiringEntry({ ...online, cutover: { ...service.cutover, old_entry_serving: false } }, t)).toMatchObject({ state: 'waiting', label: 'oldStopping' })
    expect(serviceRetiringEntry(direct, t)).toBeNull()
  })
})
