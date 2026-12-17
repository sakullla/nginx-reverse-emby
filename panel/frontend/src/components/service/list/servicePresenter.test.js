import { describe, expect, it } from 'vitest'
import { computeDeleteImpact, findListenerReferencingServices } from './servicePresenter.js'

const t = (key) => key

describe('servicePresenter relay listener ownership and delete impact', () => {
  const agents = [
    { id: 'local', name: 'Local Master' },
    { id: 'edge-1', name: 'Edge HK' }
  ]

  // Realistic backend RelayListener JSON (no managed_by_service_id or referenced_by_services)
  const backendListeners = [
    { id: 10, name: 'auto-listener-10', agent_id: 'local', listen_port: 40001 },
    { id: 20, name: 'shared-listener-20', agent_id: 'edge-1', listen_port: 40002 }
  ]

  it('classifies a dedicated managed listener as cleaned without adding a contradictory generic retained listener entry', () => {
    const svc = {
      id: 1,
      kind: 'web',
      name: 'Emby',
      entry_agent_id: 'edge-1',
      entry: { frontend_url: 'http://emby.example.com' },
      routing: { path_mode: 'relay', managed_listener_id: 10, relay_layers: [[10]] }
    }

    const impact = computeDeleteImpact([svc], {
      agents,
      relayListeners: backendListeners,
      allServices: [svc],
      t
    })

    expect(impact.cleaned).toHaveLength(1)
    expect(impact.cleaned[0]).toMatchObject({ kind: 'relay_listener', id: '10', label: 'auto-listener-10 (#10)' })
    expect(impact.retained.some((item) => item.kind === 'relay_listener')).toBe(false)
    expect(impact.retained.some((item) => item.kind === 'agent')).toBe(true)
  })

  it('retains a managed listener when another service in allServices also references it', () => {
    const svc1 = {
      id: 1,
      kind: 'web',
      name: 'Emby',
      entry_agent_id: 'edge-1',
      entry: { frontend_url: 'http://emby.example.com' },
      routing: { path_mode: 'relay', managed_listener_id: 10, relay_layers: [[10]] }
    }
    const svc2 = {
      id: 2,
      kind: 'port',
      name: 'Game Port',
      entry_agent_id: 'edge-1',
      entry: { protocol: 'tcp', listen_port: 25565 },
      routing: { path_mode: 'relay', relay_layers: [[10]] }
    }

    const impact = computeDeleteImpact([svc1], {
      agents,
      relayListeners: backendListeners,
      allServices: [svc1, svc2],
      t
    })

    expect(impact.cleaned).toHaveLength(0)
    expect(impact.retained.some((item) => item.kind === 'relay_listener' && item.id === 'auto-listener-10 (#10)')).toBe(true)
  })

  it('retains non-managed custom listeners and falls back to listener.referenced_by_services when allServices is empty', () => {
    const svc = {
      id: 2,
      kind: 'port',
      name: 'SSH',
      entry_agent_id: 'edge-1',
      entry: { protocol: 'tcp', listen_port: 2222 },
      routing: { path_mode: 'relay', relay_layers: [[20]] }
    }

    const refs = findListenerReferencingServices(20, {
      allServices: [],
      listener: { id: 20, referenced_by_services: [{ id: 2, name: 'SSH' }, { id: 7, name: 'DB' }] },
      excludeServiceIds: [2]
    })
    expect(refs.map((item) => item.id)).toEqual([7])

    const impact = computeDeleteImpact([svc], {
      agents,
      relayListeners: backendListeners,
      allServices: [svc],
      t
    })
    expect(impact.cleaned).toHaveLength(0)
    expect(impact.retained.some((item) => item.kind === 'relay_listener' && item.id === 'shared-listener-20 (#20)')).toBe(true)
  })

  it('adds conservative generic retained listener note only when relay service has no known listener IDs', () => {
    const svc = {
      id: 3,
      kind: 'web',
      name: 'Opaque Relay Service',
      entry_agent_id: 'edge-1',
      entry: { frontend_url: 'http://opaque.example.com' },
      routing: { path_mode: 'relay', relay_layers: [] }
    }

    const impact = computeDeleteImpact([svc], {
      agents,
      relayListeners: backendListeners,
      allServices: [svc],
      t
    })

    expect(impact.cleaned).toHaveLength(0)
    expect(impact.retained.some((item) => item.kind === 'relay_listener' && item.id === '')).toBe(true)
  })
})
