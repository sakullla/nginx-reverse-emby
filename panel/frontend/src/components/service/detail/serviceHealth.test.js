import { describe, expect, it } from 'vitest'
import { nodeSyncState, serviceBackendCounts, serviceIssues } from './serviceHealth'
import { serviceBackendEntries } from '../list/servicePresenter'
import { deliveryServiceLink, serviceTimeContext } from './serviceContext'
import { normalizeServicePreflight } from '../../../api/serviceModel'

describe('service evidence', () => {
  it('allows the detail page to wait for the service response', () => {
    expect(serviceIssues(null)).toEqual([])
  })

  it('follows a node from an old revision through a disconnect, upgrade and successful sync', () => {
    const node = { state: 'applied', applied_revision: 5, required_revision: 6, online: true }
    const service = { nodes: [node] }
    expect(nodeSyncState(node)).toBe('pending')
    expect(serviceIssues(service)).toMatchObject([{ state: 'pending' }])
    node.online = false
    expect(nodeSyncState(node)).toBe('offline')
    expect(serviceIssues(service)).toMatchObject([{ state: 'failed' }])
    node.online = true
    node.blocked = 'needs_upgrade'
    expect(nodeSyncState(node)).toBe('blocked')
    delete node.blocked
    node.applied_revision = 6
    expect(nodeSyncState(node)).toBe('applied')
    expect(serviceIssues(service)).toEqual([])
  })

  it('uses ongoing evidence instead of old reachability checks', () => {
    const service = { backends: [{ url: 'http://a' }, { url: 'http://b' }], options: { health_check: {} } }
    expect(serviceBackendCounts(service)).toEqual({ healthy: 0, failed: 0, unknown: 2 })
    service.health = { healthy: 1, unhealthy: 1, unknown: 0 }
    expect(serviceBackendCounts(service)).toEqual({ healthy: 1, failed: 1, unknown: 0 })
  })
  it('uses the control plane issues when supplied, including an empty result', () => {
    expect(serviceIssues({ issues: [], nodes: [{ state: 'failed' }] })).toEqual([])
  })

  it('counts the newest active-path evidence once per target and excludes stale and client checks', () => {
    const service = {
      path: { mode: 'relay' }, service_agent_id: 'home', entry_agent_id: 'edge',
      backends: [{ url: 'https://one' }, { url: 'https://two' }, { host: '::1', port: 9090 }],
      checks: [
        { kind: 'probe', agent_id: 'edge', target: 'https://one', status: 'failed' },
        { kind: 'probe', agent_id: 'home', target: 'https://one', status: 'ok', checked_at: '2026-12-21T00:00:00Z' },
        { kind: 'probe', agent_id: 'home', target: 'https://one', status: 'failed', checked_at: '2026-12-20T00:00:00Z' },
        { kind: 'probe', agent_id: 'home', target: 'https://two', status: 'failed', stale: true },
        { kind: 'probe', agent_id: 'home', target: '[::1]:9090', status: 'failed' },
        { kind: 'client_check', status: 'pending' }
      ]
    }
    expect(serviceIssues(service)).toEqual([{ kind: 'probe', state: 'failed', agent_id: 'home', check_index: 4 }])
    expect(serviceBackendCounts(service)).toEqual({ healthy: 0, failed: 1, unknown: 2 })
    service.checks[1].healthy = true
    expect(serviceBackendCounts(service)).toEqual({ healthy: 1, failed: 1, unknown: 1 })
  })

  it('leaves a backend whose probe timed out unknown, like the route does', () => {
    const service = {
      entry_agent_id: 'edge',
      backends: [{ url: 'http://a' }, { url: 'http://b' }, { url: 'http://c' }],
      checks: [
        { kind: 'probe', agent_id: 'edge', target: 'http://a', status: 'failed', message: 'dial tcp: i/o timeout' },
        { kind: 'probe', agent_id: 'edge', target: 'http://b', status: 'timeout', healthy: false },
        { kind: 'probe', agent_id: 'edge', target: 'http://c', status: 'failed', message: 'connection refused' }
      ]
    }
    expect(serviceBackendCounts(service)).toEqual({ healthy: 0, failed: 1, unknown: 2 })
    expect(serviceBackendEntries(service).map((entry) => entry.state)).toEqual(['unknown', 'unknown', 'unhealthy'])
  })

  it('preserves negative and unknown health and the original single-retry index', () => {
    const preflight = normalizeServicePreflight({ preflight: {
      backends: [{ index: 2, reachable: true, http_status_code: 503, healthy: false }]
    } })
    expect(preflight.backend).toMatchObject({ index: 2, reachable: true, healthy: false })
    const legacy = normalizeServicePreflight({ backend: { status: 'reachable' } })
    expect(legacy.backends[0]).toMatchObject({ index: 0, healthy: null })
  })

  it('does not forward arbitrary notification content or invalid time ranges', () => {
    expect(serviceTimeContext({ alert_at: 'bad', run: '1', since: 'hello', token: 'test' })).toEqual({})
    const query = serviceTimeContext({ alert_at: '2026-12-22T10:00:00Z', secret: 'unsafe' })
    expect(query).toEqual({
      alert_at: '2026-12-22T10:00:00.000Z', since: '2026-12-22T09:45:00.000Z', until: '2026-12-22T10:15:00.000Z'
    })
    expect(serviceTimeContext({ alert_scope: 'service' })).toEqual({})
    expect(serviceTimeContext({ ...query, alert_scope: 'service', secret: 'no' })).toEqual({ ...query, alert_scope: 'service' })
    expect(serviceTimeContext({ ...query, alert_scope: 'all' })).toEqual(query)
    expect(deliveryServiceLink(17, {})).toBe('/services/17')
    expect(deliveryServiceLink(17, { created_at: '2026-12-22T10:00:00Z' })).toBe('/services/17')
    const link = deliveryServiceLink(17, { occurred_at: '2026-12-21T08:00:00Z', created_at: '2026-12-22T10:00:00Z' })
    expect(new URL(link, 'https://panel.test').searchParams.get('alert_at')).toBe('2026-12-21T08:00:00.000Z')
  })
})
