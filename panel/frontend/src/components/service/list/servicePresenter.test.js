import { describe, expect, it } from 'vitest'
import {
  computeDeleteImpact,
  findListenerReferencingServices,
  isSingleNodeCluster,
  serviceAttentionSummary,
  serviceNeedsAttention,
  shouldHideRoutingOnFirstScreen
} from './servicePresenter.js'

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

describe('servicePresenter attention & single-node helpers', () => {
  it('identifies attention services and returns concise single-line inline notice only for non-healthy or transitional rows', () => {
    expect(serviceNeedsAttention({ status: 'active' })).toBe(false)
    expect(serviceNeedsAttention({ status: 'disabled' })).toBe(false)
    expect(serviceNeedsAttention({ status: 'failed' })).toBe(true)
    expect(serviceNeedsAttention({ status: 'degraded' })).toBe(true)
    expect(serviceNeedsAttention({ status: 'blocked' })).toBe(true)
    expect(serviceNeedsAttention({ status: 'pending', certificate: { state: 'error' } })).toBe(true)
    expect(serviceNeedsAttention({ status: 'pending', cutover: { last_error: 'apply failed' } })).toBe(true)

    expect(serviceAttentionSummary({ status: 'active' }, t)).toBeNull()
    expect(serviceAttentionSummary({ status: 'disabled' }, t)).toBeNull()

    expect(serviceAttentionSummary({ status: 'blocked' }, t)).toMatchObject({
      tone: 'warning',
      action: { key: 'upgrade' }
    })
    expect(serviceAttentionSummary({ status: 'failed', status_reason: 'port in use' }, t)).toMatchObject({
      tone: 'danger',
      reason: 'port in use',
      action: { key: 'retry' }
    })
    expect(serviceAttentionSummary({ status: 'degraded', status_reason: 'cert error' }, t)).toMatchObject({
      tone: 'warning',
      action: { key: 'diagnose' }
    })
    expect(serviceAttentionSummary({ status: 'pending', cutover: { mode: 'parallel' } }, t)).toMatchObject({
      tone: 'info',
      action: { key: 'detail' }
    })
    expect(serviceAttentionSummary({ status: 'deleting' }, t)).toMatchObject({
      tone: 'info',
      action: null
    })
  })

  it('hides routing on first screen only when <= 1 online node and draft has no cross-node or custom relay config', () => {
    const single = [{ id: 'local', status: 'online' }]
    const multi = [{ id: 'local', status: 'online' }, { id: 'edge-1', status: 'online' }]

    expect(isSingleNodeCluster(single)).toBe(true)
    expect(isSingleNodeCluster(multi)).toBe(false)

    expect(shouldHideRoutingOnFirstScreen(single, { entry_agent_id: 'local', service_agent_id: '', path_mode: 'auto' })).toBe(true)
    expect(shouldHideRoutingOnFirstScreen(multi, { entry_agent_id: 'local', service_agent_id: '', path_mode: 'auto' })).toBe(false)
    expect(shouldHideRoutingOnFirstScreen(single, { entry_agent_id: 'local', service_agent_id: 'edge-1', path_mode: 'auto' })).toBe(false)
    expect(shouldHideRoutingOnFirstScreen(single, { entry_agent_id: 'local', path_mode: 'relay' })).toBe(false)
    expect(shouldHideRoutingOnFirstScreen(single, { entry_agent_id: 'local', path_mode: 'auto', egress_profile_id: '2' })).toBe(false)
  })

  it('verifies DEV mocks for status=attention, counts.attention, offset port range, http-backend-providers, and plugin capabilities', async () => {
    const devMocks = await import('../../../api/devMocks/index.js')
    const allPage = await devMocks.fetchServicesPage({ page: 1, pageSize: 20 })
    expect(allPage.counts.all).toBeGreaterThan(0)
    expect(allPage.counts.attention).toBeGreaterThan(0)

    const attentionPage = await devMocks.fetchServicesPage({ status: 'attention', page: 1, pageSize: 50 })
    expect(attentionPage.total).toBe(allPage.counts.attention)
    expect(attentionPage.items.length).toBeGreaterThan(0)
    expect(attentionPage.items.every((item) => serviceNeedsAttention(item))).toBe(true)

    // Verify port range seed uses valid backend_port_mode: 'offset' (never 'same')
    const allPortServices = await devMocks.fetchAllServices({ kind: 'port' })
    const rangeSvc = allPortServices.find((item) => Number(item.entry?.listen_port_end) > Number(item.entry?.listen_port))
    expect(rangeSvc).toBeTruthy()
    expect(rangeSvc.entry.backend_port_mode).toBe('offset')

    // Verify http-backend-providers includes both plugin_provider and published_port samples
    const providers = await devMocks.fetchHTTPBackendProviders('local')
    expect(providers.some((item) => item.kind === 'plugin_provider' && item.instance_id && item.provider_id)).toBe(true)
    expect(providers.some((item) => item.kind === 'published_port' && item.port > 0)).toBe(true)

    // Verify plugin capabilities DEV mock responds cleanly without network 404
    const capRes = await devMocks.fetchPluginCapabilitiesStatus({
      ids: ['waf', 'ip-policy', 'rate-limit'],
      agentId: 'local',
      extensionPoint: 'http.request'
    })
    expect(capRes.marketplace_available).toBe(true)
    expect(capRes.capabilities.map((item) => item.plugin_id)).toEqual(['waf', 'ip-policy', 'rate-limit'])
    expect(capRes.capabilities[0].policies.length).toBeGreaterThan(0)

    const l4Caps = await devMocks.fetchPluginCapabilitiesStatus({
      ids: ['ip-policy', 'rate-limit'],
      agentId: 'local',
      extensionPoint: 'l4.accept'
    })
    expect(l4Caps.capabilities[0].policies.every((p) => p.kind === 'l4.accept')).toBe(true)
  })
})
