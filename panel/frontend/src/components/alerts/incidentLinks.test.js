import { describe, expect, it } from 'vitest'
import { normalizeAlertRule } from '../../api/alerts.js'
import { incidentCertificateLink, incidentLogLink, incidentServiceLink, incidentWindow } from './incidentLinks.js'

const time = '2026-12-31T14:32:00+08:00'
const bounds = { since: '2026-12-31T06:17:00.000Z', until: '2026-12-31T06:47:00.000Z' }
const service = { id: 12, name: 'Media', entry_agent_id: 'entry-node' }

function query(path) {
  return Object.fromEntries(new URL(path, 'https://panel.test').searchParams)
}

describe('alert incident references', () => {
  it('keeps missing counts and visibility distinct from an evaluated zero or no related services', () => {
    expect(normalizeAlertRule({}).firing_count).toBeNull()
    expect(normalizeAlertRule({ firing_count: null }).firing_count).toBeNull()
    expect(normalizeAlertRule({ firing_count: '' }).firing_count).toBeNull()
    expect(normalizeAlertRule({ firing_count: 0 }).firing_count).toBe(0)
    const rule = normalizeAlertRule({
      firing_count: '3', firing_targets: [
        { target_id: 'monitor', fired_at: time, affected_services: [service], summary: 'private' },
        { target_id: 'hidden' }, { target_id: 'none', affected_services: [] }
      ]
    })
    expect(rule.firing_count).toBe(3)
    expect(rule.firing_targets[0].affected_services).toMatchObject([service])
    expect(rule.firing_targets[0]).not.toHaveProperty('summary')
    expect(rule.firing_targets[1]).not.toHaveProperty('affected_services')
    expect(rule.firing_targets[2].affected_services).toEqual([])
  })

  it('uses the event node instead of a current entry on backend and node alerts', () => {
    const incident = {
      target_id: 'relay-3', event_type: 'node.offline', first_seen_at: time, created_at: '2026-12-31T14:59:00+08:00',
      name: 'not-a-query', summary: 'token=private', error_message: 'requested /media?key=private'
    }
    expect(query(incidentLogLink(incident, service))).toEqual({
      tab: 'access', service_id: '12', agent_id: 'relay-3', ...bounds
    })
    expect(query(incidentLogLink({ ...incident, agent_id: 'former', event_type: 'service.backend_unhealthy' }, service))).toEqual({
      tab: 'access', service_id: '12', agent_id: 'former', ...bounds
    })
    expect(query(incidentServiceLink(service, incident))).toEqual({
      tab: 'diagnostics', agent_id: 'relay-3', alert_at: '2026-12-31T06:32:00.000Z', ...bounds
    })
    expect(incidentWindow({ fired_at: time }, { alert_at: incident.created_at })).toMatchObject(bounds)
  })

  it.each([undefined, '', 'bad?token=private', ['former'], 'not a node'])('does not guess a backend event node from the current route (%s)', agent_id => {
    const item = { target_id: '12', event_type: 'service.backend_recovered', occurred_at: time, agent_id }
    expect(query(incidentServiceLink(service, item))).toEqual({
      tab: 'diagnostics', alert_scope: 'service', alert_at: '2026-12-31T06:32:00.000Z', ...bounds
    })
    expect(query(incidentLogLink(item, service))).toEqual({
      tab: 'access', service_id: '12', alert_scope: 'service', ...bounds
    })
    expect(incidentLogLink(item)).toBe('')
  })

  it('never substitutes the service entry for an invalid source or forwards non-identifiers', () => {
    const malformed = { event_type: 'node.offline', target_id: 'bad?token=private', fired_at: time }
    expect(incidentLogLink(malformed)).toBe('')
    expect(incidentLogLink(malformed, service)).toBe('')
    expect(incidentLogLink({ event_type: 'node.offline', target_id: 'relay-1' })).toBe('')
    expect(incidentCertificateLink({ ...malformed, event_type: 'cert.expiring' })).toBe('')
    expect(incidentServiceLink({ id: '12/../danger' }, malformed)).toBe('')
    expect(incidentServiceLink(service, malformed)).not.toContain('private')
  })

  it('never substitutes dispatch time for missing event time and honors explicit bounds', () => {
    const delivery = {
      event_type: 'node.offline', target_id: 'relay-3', retry_of_delivery_id: 8,
      created_at: '2026-12-31T16:00:00+08:00'
    }
    expect(incidentWindow(delivery)).toEqual({})
    expect(incidentLogLink(delivery, service)).toBe('')
    expect(incidentWindow({ ...delivery, occurred_at: 'unknown' })).toEqual({})
    expect(incidentWindow(delivery, bounds)).toEqual(bounds)
    expect(incidentWindow({ ...delivery, occurred_at: time })).toEqual({ alert_at: '2026-12-31T06:32:00.000Z', ...bounds })
    const certificate = { ...delivery, target_id: 77, event_type: 'cert.expiring' }
    expect(query(incidentCertificateLink(certificate))).toEqual({ search: '#id=77' })
  })
})
