// @vitest-environment node

import { beforeEach, describe, expect, it, vi } from 'vitest'

const requests = vi.hoisted(() => ({ get: vi.fn() }))
vi.mock('./client', () => ({ api: { get: requests.get } }))

const refs = await import('./serviceReferences.js')
const logs = await import('./logs.js')
const alerts = await import('./alerts.js')

beforeEach(() => requests.get.mockReset())

describe('service references across modules', () => {
  it('falls back to the legacy rule counts only when services_count is missing', () => {
    expect(refs.normalizeAgentSummary({ id: 'old', http_rules_count: 2, l4_rules_count: 1 })).toMatchObject({
      services_count: { web: 2, port: 1 },
      services_total: 3,
      needs_upgrade: false
    })
    expect(refs.normalizeAgentSummary({ id: 'new', services_count: { web: 0, port: 4 }, http_rules_count: 9 })).toMatchObject({
      services_count: { web: 0, port: 4 },
      http_rules_count: 0,
      l4_rules_count: 4
    })
  })

  it('retains the distinction between hidden and explicitly empty service counts', () => {
    const hidden = refs.normalizeAgentSummary({ id: 'a' })
    const empty = refs.normalizeAgentSummary({ id: 'b', services_count: { web: 0, port: 0 }, related_services_count: 0 })
    expect(hidden.entry_count_unknown).toBe(true)
    expect(hidden.related_services_count).toBeUndefined()
    expect(empty.entry_count_unknown).toBeFalsy()
    expect(empty.related_services_count).toBe(0)
  })

  it('reads resource_in_use rejections with hidden services', () => {
    const error = new Error('in use')
    error.response = { data: { code: 'resource_in_use', message: 'listener is used', services: [{ id: 3, name: 'A', kind: 'port', entry_agent_id: 'x' }], hidden_services_count: 1 } }

    expect(refs.resourceInUseDetails(error)).toEqual({
      message: 'listener is used',
      services: [{ id: 3, name: 'A', kind: 'port', entry_agent_id: 'x' }],
      hidden_services_count: 1
    })
    expect(refs.resourceInUseDetails(new Error('other'))).toBeNull()
  })

  it('maps rule-era export keys to services and drops unknown keys', () => {
    expect(refs.normalizeBackupInclude(['http_rules', 'l4_rules', 'agents', 'nope', 'services'])).toEqual(['services', 'agents'])
  })

  it('attaches affected services to alert deliveries', async () => {
    requests.get.mockResolvedValueOnce({ data: { deliveries: [
      { id: 1, event_type: 'node.offline', affected_services: [{ id: 5, name: 'Emby', kind: 'web', entry_agent_id: 'edge' }] },
      { id: 2, event_type: 'pki.alert' }
    ] } })

    const deliveries = await alerts.fetchAlertDeliveries({ limit: 10 })

    expect(requests.get).toHaveBeenCalledWith('/alerts/deliveries', { params: { limit: 10 } })
    expect(deliveries[0].affected_services).toEqual([{ id: 5, name: 'Emby', kind: 'web', entry_agent_id: 'edge' }])
    expect(deliveries[1].affected_services).toEqual([])
  })
})

describe('access logs by service', () => {
  it('filters by service_id and translates the deprecated rule_id parameter', async () => {
    requests.get.mockResolvedValue({ data: { entries: [] } })

    await logs.fetchAgentAccessLogs('edge', { service_id: 12, limit: 50 })
    await logs.fetchAgentAccessLogs('edge', { rule_id: 13 })
    await logs.fetchAgentAccessLogs('edge', { service_id: 14, rule_id: 99 })

    expect(requests.get.mock.calls.map((call) => call[1].params)).toEqual([
      { service_id: '12', limit: '50' },
      { service_id: '13' },
      { service_id: '14' }
    ])
  })

  it('returns service_id on every entry, keeping rule_id as an alias', async () => {
    requests.get.mockResolvedValueOnce({ data: { entries: [{ service_id: 7 }, { rule_id: 8 }, { path: '/' }] } })

    const result = await logs.fetchAgentAccessLogs('edge')

    expect(result.entries).toEqual([
      { service_id: 7, rule_id: 7 },
      { service_id: 8, rule_id: 8 },
      { path: '/' }
    ])
  })
})
