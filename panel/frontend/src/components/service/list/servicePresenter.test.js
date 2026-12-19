import { describe, expect, it } from 'vitest'
import {
  computeDeleteImpact,
  daysUntil,
  findListenerReferencingServices,
  isSingleNodeCluster,
  serviceCertificateDisplay,
  serviceCycleTraffic,
  serviceEntryDisplayAddress,
  serviceNodeName,
  servicePathBadge,
  serviceRelayHopCount,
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
    const allPortServices = (await devMocks.fetchServicesPage({ kind: 'port', page: 1, pageSize: 200 })).items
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

describe('servicePresenter dense row helpers', () => {
  const tt = (key, params) => (params ? `${key}:${JSON.stringify(params)}` : key)

  it('takes node names from the service node payload, then from a known list, then the id', () => {
    const service = { nodes: [{ agent_id: 'edge-1', name: 'Edge HK' }] }
    expect(serviceNodeName(service, 'edge-1')).toBe('Edge HK')
    expect(serviceNodeName(service, 'local', [{ id: 'local', name: 'Local Master' }])).toBe('Local Master')
    expect(serviceNodeName(service, '')).toBe('')
  })

  it('counts relay hops and builds the path badge (直连 / Relay ×N / automatic)', () => {
    expect(serviceRelayHopCount({ routing: { path_mode: 'custom', relay_layers: [[1], [2, 3], []] } })).toBe(2)
    expect(serviceRelayHopCount({ routing: { path_mode: 'relay' } })).toBe(1)
    expect(serviceRelayHopCount({ routing: { path_mode: 'direct' } })).toBe(0)

    expect(servicePathBadge({ path: { mode: 'custom' }, routing: { relay_layers: [[1], [2]] } }, tt))
      .toMatchObject({ label: 'serviceCenter.path.relayHops:{"count":2}', relay: true })
    expect(servicePathBadge({ path: { mode: 'direct' } }, tt)).toMatchObject({ label: 'serviceCenter.path.direct', relay: false })
    expect(servicePathBadge({ path: { mode: 'auto', determined: false } }, tt)).toMatchObject({ mode: 'auto', relay: false, tone: 'warning' })
  })

  it('reads cycle traffic from the list item and computes days until certificate expiry', () => {
    expect(serviceCycleTraffic({ traffic: { used_bytes: 3072, cycle_start: 'a', cycle_end: 'b' } })).toEqual({ usedBytes: 3072, cycleStart: 'a', cycleEnd: 'b' })
    expect(serviceCycleTraffic({})).toBeNull()
    expect(serviceCycleTraffic({ traffic: { used_bytes: 'x' } })).toBeNull()

    const now = Date.parse('2026-12-19T00:00:00Z')
    expect(daysUntil('2026-12-29T00:00:00Z', now)).toBe(10)
    expect(daysUntil('2026-12-18T00:00:00Z', now)).toBe(-1)
    expect(daysUntil('', now)).toBeNull()
  })

  it('deduplicates leading protocol prefixes in port display addresses while preserving web and proxy labels', () => {
    expect(serviceEntryDisplayAddress({ kind: 'web', entry: { frontend_url: 'https://emby.example.com' } }))
      .toBe('https://emby.example.com')
    expect(serviceEntryDisplayAddress({ kind: 'port', entry: { protocol: 'tcp', listen_host: '0.0.0.0', listen_port: 25565, listen_mode: 'tcp' } }))
      .toBe('0.0.0.0:25565')
    expect(serviceEntryDisplayAddress({ kind: 'port', entry: { protocol: 'udp', listen_host: '0.0.0.0', listen_port: 30000, listen_port_end: 30100, listen_mode: 'tcp' } }))
      .toBe('0.0.0.0:30000-30100')
    expect(serviceEntryDisplayAddress({ kind: 'port', entry: { protocol: 'tcp', listen_host: '0.0.0.0', listen_port: 8443, listen_mode: 'tls_sni', sni_hosts: ['stream.example.com'] } }))
      .toBe('0.0.0.0:8443 (stream.example.com)')
    expect(serviceEntryDisplayAddress({ kind: 'port', entry: { protocol: 'tcp', listen_host: '0.0.0.0', listen_port: 1080, listen_mode: 'proxy' } }))
      .toBe('TCP 0.0.0.0:1080')
  })

  it('computes unified certificate display tone and expiry hints for healthy, expiring-soon, and expired certs', () => {
    const now = Date.parse('2026-12-19T00:00:00Z')
    const base = { kind: 'web', entry: { frontend_url: 'https://emby.example.com' } }

    const healthy = serviceCertificateDisplay({ ...base, certificate: { state: 'ready', domain: 'emby.example.com', not_after: '2027-06-01T00:00:00Z' } }, tt, now)
    expect(healthy).toMatchObject({ applicable: true, tone: 'success', text: '2027-06-01' })

    const soon = serviceCertificateDisplay({ ...base, certificate: { state: 'ready', domain: 'emby.example.com', not_after: '2026-12-28T00:00:00Z' } }, tt, now)
    expect(soon).toMatchObject({ applicable: true, tone: 'warning', text: '2026-12-28', days: 9 })
    expect(soon.title).toContain('serviceCenter.certificate.expiresInDays')

    const expired = serviceCertificateDisplay({ ...base, certificate: { state: 'ready', domain: 'emby.example.com', not_after: '2026-12-10T00:00:00Z' } }, tt, now)
    expect(expired).toMatchObject({ applicable: true, tone: 'danger', text: '2026-12-10' })
    expect(expired.title).toContain('serviceCenter.certificate.expired')
  })
})
