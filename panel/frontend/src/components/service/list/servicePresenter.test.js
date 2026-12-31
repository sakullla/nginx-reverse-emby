import { monitoredService } from './__fixtures__/monitoredService.js'
import { describe, expect, it } from 'vitest'
import {
  computeDeleteImpact,
  daysUntil,
  findListenerReferencingServices,
  isSingleNodeCluster,
  resolveServiceTrafficState,
  serviceBackendEntries,
  serviceBackendLabels,
  serviceCertificateDisplay,
  serviceCertificateNotice,
  serviceCycleTraffic,
  servicePageTrafficPeak,
  serviceClientAddress,
  serviceListAccess,
  serviceBackendsSummary,
  serviceConnectivityCommand,
  serviceGuidance,
  serviceHeadline,
  servicePublicationState,
  serviceWaitingNotice,
  serviceCertificateRoute,
  serviceHasNeedsUpgrade,
  serviceNodeName,
  serviceNodesRouteText,
  servicePathBadge,
  serviceProtocolBadge,
  serviceRelayHopCount,
  serviceAttentionSummary,
  serviceNeedsAttention,
  shouldHideRoutingOnFirstScreen
} from './servicePresenter.js'

const t = (key) => key

it('distinguishes missing service counters from a measured zero and honors the entry node policy', () => {
  const report = (counters, direction = 'max') => resolveServiceTrafficState({
    policy: { direction },
    host_total: { rx_bytes: 5000, tx_bytes: 4000 },
    services: [{ scope_id: '6', ...counters }]
  }, 6)
  expect(report({ rx_bytes: null, tx_bytes: '' }).state).toBe('no_data')
  expect(report({ rx_bytes: 0, tx_bytes: 0 }).bucket.accounted_bytes).toBe(0)
  expect(report({ rx_bytes: 20, tx_bytes: 35, accounted_bytes: null })).toEqual({
    state: 'ready', nodeTotal: 5000, bucket: { rx_bytes: 20, tx_bytes: 35, accounted_bytes: 35 }
  })
  expect(report({ rx_bytes: 4 }).bucket).toEqual({ rx_bytes: 4, tx_bytes: null, accounted_bytes: null })
  expect(report({ tx_bytes: 7 }, 'tx').bucket.accounted_bytes).toBe(7)
  expect(report({ accounted_bytes: 0, rx_bytes: 10, tx_bytes: 20 }).bucket.accounted_bytes).toBe(0)
})

it('keeps IPv6 ports unambiguous and hides URL credentials and query values in backend summaries', () => {
  const backends = [
    { host: '2001:db8::9', port: 8096 },
    { host: '[::1]', port: 8080 },
    { url: 'https://demo:sample@nas.example.com/media?key=test' },
    { plugin_provider: { provider_id: 'player', instance_id: 'local' } }
  ]
  expect(serviceBackendLabels({ backends }, t)).toEqual([
    '[2001:db8::9]:8096', '[::1]:8080', 'https://…@nas.example.com/media…', 'player · local'
  ])
})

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

  it('names a retained certificate by its own domain, or else by the service that uses it', () => {
    const translate = (key, params) => (params ? `${key}:${params.domain}` : key)
    const web = (id, frontend_url, certificate) => ({ id, kind: 'web', name: `s${id}`, entry_agent_id: 'local', entry: { frontend_url }, certificate })
    const certificates = (...services) => computeDeleteImpact(services, { agents, t: translate }).retained
      .filter((item) => item.kind === 'certificate')
      .map(({ id, label }) => ({ id, label }))
    const usedBy = (domain) => ({ id: '', label: `serviceCenter.delete.retainedCertificateOf:${domain}` })

    expect(certificates(web(1, 'https://app.example.com', { domain: '*.example.com' }))).toEqual([{ id: '*.example.com', label: '' }])
    expect(certificates(web(1, 'https://a.example.com:8443/x'), web(2, 'https://b.example.com'))).toEqual([usedBy('a.example.com'), usedBy('b.example.com')])
    expect(certificates(web(1, 'https://'))).toEqual([{ id: '', label: '' }])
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

describe('current service evidence', () => {
  it('keeps a threshold warning distinct from isolation and an expected 503', () => {
    const view = monitoredService({ threshold: true })
    const issue = view.health.targets[1]
    expect(serviceHeadline(view, t)).toMatchObject({
      key: 'backendHealth', tone: 'warning', checkedAt: issue.checked_at,
      focus: { index: 1, unexpected: true, state: 'healthy', detail: 'HTTP 503', isolated: false }
    })
    expect(serviceNeedsAttention(view)).toBe(true)
    expect(servicePublicationState(view, t).ready).toBe(false)
    for (const patch of [{ reason: '' }, { protocol: '' }, { checked_at: '0001-01-01T00:00:00Z' }, { status_code: 499 }]) {
      const accepted = { ...view, health: { ...view.health, targets: [view.health.targets[0], { ...issue, ...patch }] } }
      expect(serviceNeedsAttention(accepted)).toBe(false)
      expect(serviceHeadline(accepted, t).key).toBe('unverified')
    }
    Object.assign(issue, { state: 'unhealthy', isolated: true })
    expect(serviceHeadline(view, t)).toMatchObject({ tone: 'danger', focus: { index: 1, isolated: true } })
    for (const status of ['disabled', 'deleting', 'deleted']) {
      expect(serviceNeedsAttention({ ...view, status })).toBe(false)
      expect(serviceHeadline({ ...view, status }, t).key).toBe(status === 'disabled' ? 'disabled' : 'deleting')
    }
  })

  it('discards unrelated observations and does not restore them through aggregate counts', () => {
    for (const patch of [{ stale: true }, { protocol: 'tcp' }, { revision: 2 }, { service_id: 5 }]) {
      const view = monitoredService()
      Object.assign(view.health.targets[1], patch)
      expect(serviceHeadline(view, t).key).toBe('backendUnknown')
      expect(serviceNeedsAttention(view)).toBe(false)
      expect(serviceBackendEntries(view, t)[1]).toMatchObject({ stale: true, state: 'unknown', detail: '' })
    }
    const view = monitoredService()
    view.health = { agent_id: 'previous', unhealthy: 2 }
    expect(serviceNeedsAttention(view)).toBe(false)
    expect(serviceHeadline(view, t).key).toBe('backendUnknown')
  })

  it('uses only stale probes matching this revision, path, agent, protocol and address to explain expiry', () => {
    const view = monitoredService()
    delete view.health
    delete view.options.health_check
    const probe = { kind: 'probe', stale: true, status: 'failed', published_revision: 3, mode: 'http',
      agent_id: 'local', target: view.backends[0].url, http_status_code: 503 }
    view.checks = [probe]
    expect(serviceHeadline(view, t)).toMatchObject({ expired: true, tone: 'warning' })
    for (const patch of [{ mode: 'tcp' }, { published_revision: 2 }, { agent_id: 'other' }, { target: 'https://old.example.org' }]) {
      for (const stale of [true, false]) {
        view.checks = [{ ...probe, ...patch, stale }]
        expect(serviceHeadline(view, t)).toMatchObject({ key: 'unverified', tone: 'neutral' })
        expect(serviceNeedsAttention(view)).toBe(false)
      }
    }
    view.checks = [{ ...probe, stale: false }]
    expect(serviceHeadline(view, t).key).toBe('probe')
    view.path = { mode: 'custom' }
    expect(serviceHeadline(view, t).key).toBe('unverified')
    view.checks = [probe]
    expect(serviceHeadline(view, t).expired).toBeUndefined()
  })

  it('keeps the live certificate and a separate failed issuance distinct', () => {
    const view = monitoredService({ issuance: { certificate_id: 19 } })
    expect(serviceCertificateNotice(view, t)).toMatchObject({ action: { key: 'issuance' } })
    delete view.health
    delete view.options.health_check
    expect(serviceHeadline(view, t)).toMatchObject({ key: 'issuance', issuance: { certificate_id: 19 } })
    expect(serviceCertificateRoute(view).query.search).toBe('#id=7')
    view.checks[0].stale = true
    expect(serviceNeedsAttention(view)).toBe(false)
    expect(serviceHeadline(view, t).key).toBe('unverified')
    view.certificate.state = 'error'
    expect(serviceAttentionSummary(view, t).action.key).toBe('certificate')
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
    expect(serviceAttentionSummary({ status: 'failed', status_reason: 'serviceCenter.guide.failureTitle' }, t)).toMatchObject({
      tone: 'danger',
      reason: 'serviceCenter.guide.failureTitle',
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
      ids: ['waf', 'rate-limit'],
      agentId: 'local',
      extensionPoint: 'http.request'
    })
    expect(capRes.marketplace_available).toBe(true)
    expect(capRes.capabilities.map((item) => item.plugin_id)).toEqual(['waf', 'rate-limit'])
    const [web, ip] = capRes.capabilities[0].policies
    expect(capRes.capabilities[0].policies.map((p) => p.kind)).toEqual(['waf', 'ip'])
    expect(web.instance_id).toBeTruthy()
    expect(ip.instance_id).toBe(web.instance_id)
    expect(ip.policy_id).not.toBe(web.policy_id)

    const l4Caps = await devMocks.fetchPluginCapabilitiesStatus({
      ids: ['waf', 'rate-limit'],
      agentId: 'local',
      extensionPoint: 'l4.accept'
    })
    expect(l4Caps.capabilities.map((item) => item.plugin_id)).toEqual(['waf', 'rate-limit'])
    expect(l4Caps.capabilities[0].policies).toEqual([ip])
    expect(ip.extension_points).toContain('l4.accept')
  })
})

describe('servicePresenter dense row helpers', () => {
  const tt = (key, params) => (params ? `${key}:${JSON.stringify(params)}` : key)

  it('takes node names from the service node payload, then from a known list, then the id', () => {
    const service = { nodes: [{ agent_id: 'edge-1', name: 'Edge HK' }] }
    expect(serviceNodeName(service, 'edge-1')).toBe('Edge HK')
    expect(serviceNodeName(service, 'local', [{ id: 'local', name: 'Local Master' }])).toBe('Local Master')
    expect(serviceNodeName(service, '')).toBe('')
    expect(serviceNodesRouteText({
      entry_agent_id: 'edge-1',
      service_agent_id: 'edge-1',
      nodes: [{ agent_id: 'edge-1', name: 'Edge HK' }]
    })).toBe('Edge HK')
    expect(serviceNodesRouteText({
      entry_agent_id: 'edge-1',
      service_agent_id: 'local',
      nodes: [
        { agent_id: 'edge-1', name: 'Edge HK' },
        { agent_id: 'local', name: 'Local Master' }
      ]
    })).toBe('Edge HK → Local Master')
    expect(serviceNodesRouteText({})).toBe('—')
    // A direct route skips the service node that the service still names.
    expect(serviceNodesRouteText({ entry_agent_id: 'edge-1', service_agent_id: 'local', path: { mode: 'direct' } })).toBe('edge-1')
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

  it('distinguishes an explicit zero counter from missing or invalid measurements', () => {
    for (const used_bytes of [null, undefined, '', ' ', false, [], -1, Infinity, 'bad']) {
      expect(serviceCycleTraffic({ traffic: { used_bytes } })).toBeNull()
    }
    expect(serviceCycleTraffic({ traffic: { used_bytes: 0 } }).usedBytes).toBe(0)
    expect(serviceCycleTraffic({ traffic: { used_bytes: '123' } }).usedBytes).toBe(123)
  })

  it('compares only multiple measured services in the same valid cycle with non-zero usage', () => {
    const item = (used_bytes, cycle_start = '2026-11-01', cycle_end = '2026-12-01') => ({
      traffic: { used_bytes, cycle_start, cycle_end }
    })
    expect(servicePageTrafficPeak([{}, item(3072), item(0), item(90)])).toBe(3072)
    expect(servicePageTrafficPeak([item(3072), item(0)])).toBe(3072)
    expect(servicePageTrafficPeak([item(3072), item(null)])).toBeNull()
    expect(servicePageTrafficPeak([item(0), item(0)])).toBeNull()
    expect(servicePageTrafficPeak([item(10), item(20, '2026-11-02')])).toBeNull()
    expect(servicePageTrafficPeak([item(10), item(20, undefined, '2026-12-02')])).toBeNull()
    expect(servicePageTrafficPeak([item(10, ''), item(20, '')])).toBeNull()
    expect(servicePageTrafficPeak([item(10, 'bad'), item(20, 'bad')])).toBeNull()
    expect(servicePageTrafficPeak([item(10, '2026-12-01'), item(20, '2026-12-01')])).toBeNull()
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

  it('requires a ready entry and a pending manual decision before inviting cutover completion', () => {
    const cutover = { old_entry_serving: true, mode: 'parallel', new_entry_ready: true, awaiting_completion: true }
    const svc = { status: 'pending', cutover }
    expect(serviceAttentionSummary(svc, t).reason).toBe('serviceCenter.cutover.cardParallelNotice')
    for (const override of [{ new_entry_ready: false }, { awaiting_completion: false }, { old_entry_serving: false }]) {
      const waiting = { ...svc, cutover: { ...cutover, ...override } }
      expect(serviceAttentionSummary(waiting, t).action.label).toBe('serviceCenter.guide.progress')
    }
    expect(serviceAttentionSummary({ ...svc, cutover: { ...cutover, mode: 'replace' } }, t).reason)
      .toBe('serviceCenter.cutover.cardReplaceNotice')
    expect(serviceAttentionSummary({ ...svc, nodes: [{ state: 'failed' }] }, t).action.key).toBe('retry')
    expect(serviceAttentionSummary({ ...svc, nodes: [{ state: 'pending' }] }, t).action.label).toBe('serviceCenter.guide.progress')
  })

  it('uses a client address from the entry machine and never a wildcard or relay host', () => {
    const port = {
      kind: 'port', entry_agent_id: 'edge',
      entry: { protocol: 'tcp', listen_host: '0.0.0.0', listen_port: 25600 },
      routing: { relay_public_host: 'relay.example.net' }
    }
    const hosts = [{ id: 'edge', public_host: 'entry.example.net' }]
    expect(serviceClientAddress(port, hosts).copy).toBe('entry.example.net:25600')
    expect(serviceConnectivityCommand(port, hosts)).toBe('nc -zv entry.example.net 25600')
    for (const public_host of ['0.0.0.0', '::', '::1', '[::]', 'localhost', 'localhost.', '127.0.0.1', '::ffff:127.0.0.1', '']) {
      const agents = [{ id: 'edge', public_host }]
      expect(serviceClientAddress(port, agents).copy).toBe('')
      expect(serviceConnectivityCommand(port, agents)).toBe('')
    }
    port.entry = { ...port.entry, listen_host: '::', listen_port_end: 25610, protocol: 'udp' }
    const v6 = [{ id: 'edge', public_host: '2001:db8::42' }]
    expect(serviceClientAddress(port, v6).copy).toBe('[2001:db8::42]:25600-25610')
    expect(serviceConnectivityCommand(port, v6)).toBe('nc -zvu 2001:db8::42 25600')
    port.entry = { listen_mode: 'tls_sni', sni_hosts: ['stream.example.com'], listen_port: 8443 }
    expect(serviceClientAddress(port, hosts)).toMatchObject({
      copy: 'entry.example.net:8443', display: 'entry.example.net:8443 (stream.example.com)'
    })
  })

  it('distinguishes a local Web address from a public site backed by a local application', () => {
    for (const host of ['localhost', '127.0.0.1', '[::1]', '[::ffff:127.0.0.1]']) {
      const url = 'http://' + host + ':8096'
      const service = { kind: 'web', status: 'active', entry: { frontend_url: url } }
      expect(serviceListAccess(service)).toMatchObject({ loopback: true, display: url, copy: url })
      expect(serviceConnectivityCommand(service)).toBe('')
      expect(serviceGuidance(service, t).text).toBe('serviceCenter.guide.loopbackHint')
      service.entry.frontend_url = 'http://media.example.com'
      service.backends = [{ url }]
      expect(serviceClientAddress(service).loopback).toBeFalsy()
      expect(serviceConnectivityCommand(service)).toContain('media.example.com')
    }
  })

  it('preserves explicit loopback bindings without directing clients to the node public address', () => {
    const hosts = [{ id: 'edge', public_host: 'edge.example.net' }]
    for (const [listen_host, address] of [
      ['127.0.0.1', '127.0.0.1:25565'],
      ['127.11.0.2', '127.11.0.2:25565'],
      ['::1', '[::1]:25565'],
      ['[::1]', '[::1]:25565'],
      ['0:0:0:0:0:0:0:1', '[::1]:25565']
    ]) {
      const svc = { kind: 'port', entry_agent_id: 'edge', status: 'active', entry: { listen_host, listen_port: 25565 } }
      expect(serviceListAccess(svc, hosts)).toMatchObject({ loopback: true, display: address, copy: address })
      expect(serviceConnectivityCommand(svc, hosts)).toBe('')
      expect(serviceGuidance(svc, t)).toMatchObject({ key: 'unverified', text: 'serviceCenter.guide.loopbackHint' })
      svc.client_check = { confirmed: true, stale: true }
      expect(serviceGuidance(svc, t)).toMatchObject({ key: 'stale', text: 'serviceCenter.guide.loopbackHint' })
      svc.client_check.stale = false
      expect(serviceGuidance(svc, t).key).toBe('confirmed')
    }
  })

  it('offers only the port for wildcard listeners until the node reports an entry address', () => {
    const service = { kind: 'port', entry_agent_id: 'edge', entry: { listen_host: '::', listen_port: 25565, listen_port_end: 25570 } }
    expect(serviceListAccess(service, [])).toMatchObject({ portOnly: true, copy: '25565-25570' })
    expect(serviceClientAddress(service, []).copy).toBe('')
    expect(serviceListAccess(service, [{ id: 'edge', public_host: 'game.example.net' }]).copy).toBe('game.example.net:25565-25570')
    service.entry.listen_port = 0
    expect(serviceListAccess(service, []).copy).toBe('')
  })

  it('keeps failed targets first and removes resolved incidents from the backend summary', () => {
    const service = { backends: [{ url: 'http://a' }, { url: 'http://b' }], health: { healthy: 1, unhealthy: 1 } }
    const label = (key, { count, first } = {}) => (first ? `${first} (${count})` : key.split('.').at(-1) + ' ' + count)
    expect(serviceBackendsSummary(service, label)).toBe('failedCount 1 · healthyCount 1')
    service.health = { healthy: 2 }
    expect(serviceBackendsSummary(service, label)).toBe('healthyCount 2')
    service.health = { unknown: 2 }
    expect(serviceBackendsSummary(service, label)).toBe('unknownCount 2')
    // Without periodic health checking or probe observations, multi-backend services
    // show their backend address summary neutrally instead of a false warning "unknown N" badge.
    delete service.health
    expect(serviceBackendsSummary(service, label)).toBe('http://a (2)')
    service.options = { health_check: { enabled: true } }
    expect(serviceBackendsSummary(service, label)).toBe('unknownCount 2')
  })

  it('keeps confirmation, config, certificate and offline states separate', () => {
    const svc = { kind: 'web', status: 'active', entry: { frontend_url: 'https://test.example.org' } }
    expect(serviceGuidance(svc, t).key).toBe('unverified')
    svc.client_check = { confirmed: true }
    expect(serviceGuidance(svc, t).key).toBe('confirmed')
    svc.client_check.stale = true
    expect(serviceGuidance(svc, t).key).toBe('stale')
    svc.certificate = { state: 'issuing', domain: 'test.example.org', certificate_id: 12 }
    expect(serviceGuidance(svc, t).key).toBe('certificate')
    expect(serviceCertificateRoute({ ...svc, id: 5, entry_agent_id: 'edge' }).query)
      .toEqual({ service_id: '5', agentId: 'edge', search: '#id=12' })
    svc.certificate.state = 'error'
    expect(serviceGuidance(svc, t).key).toBe('certError')
    svc.status = 'blocked'
    svc.nodes = [{ state: 'offline', online: false }]
    expect(serviceHasNeedsUpgrade(svc)).toBe(false)
    expect(serviceGuidance(svc, t).key).toBe('offline')
  })

  it('reports an offline node before the upgrade it also needs', () => {
    const node = { agent_id: 'edge', name: 'Edge HK', state: 'blocked', blocked: 'needs_upgrade', online: false }
    const svc = { status: 'blocked', nodes: [node] }
    expect(serviceGuidance(svc, tt)).toMatchObject({ key: 'offline', tone: 'danger', text: expect.stringContaining('Edge HK') })
    expect(serviceAttentionSummary(svc, tt)).toMatchObject({ tone: 'danger', reason: expect.stringContaining('Edge HK'), action: { key: 'detail' } })
    node.online = true
    expect(serviceGuidance(svc, tt)).toMatchObject({ key: 'upgrade', tone: 'warning' })
  })

  it('does not treat an offline old entry as an outage while the new route works', () => {
    const url = 'http://10.0.0.8:8096'
    const entry = { agent_id: 'edge', name: 'Edge HK', roles: ['entry'], state: 'applied', online: true }
    const old = { agent_id: 'home', name: 'Home', roles: ['previous_entry'], state: 'offline', online: false }
    const cutover = { mode: 'parallel', from_agent_id: 'home', new_entry_ready: true, old_entry_serving: true, awaiting_completion: true }
    // An automatic path that turned out direct still names the service node.
    const svc = {
      kind: 'port', status: 'blocked', entry_agent_id: 'edge', service_agent_id: 'home', path: { mode: 'direct' },
      backends: [{ url }], nodes: [entry, old], cutover
    }
    const guide = (patch) => serviceGuidance({ ...svc, ...patch }, tt)
    expect(guide()).toMatchObject({ key: 'oldEntryOffline', tone: 'warning', text: 'serviceCenter.guide.oldEntryOfflineBody:{"node":"Home"}' })
    expect(serviceAttentionSummary(svc, tt)).toMatchObject({ tone: 'warning', action: { key: 'detail', label: 'serviceCenter.actions.manageCutover' } })
    expect(guide({ nodes: [entry, { ...old, state: 'blocked', blocked: 'needs_upgrade' }] }).key).toBe('oldEntryOffline')
    expect(guide({ cutover: { ...cutover, awaiting_completion: false } }).text).toContain('oldEntryOfflineAutoBody')

    // Problems of the current route still come first.
    expect(guide({ nodes: [{ ...entry, state: 'offline', online: false }, old] })).toMatchObject({ key: 'offline', tone: 'danger' })
    expect(guide({ nodes: [{ ...entry, state: 'pending' }, old] })).toMatchObject({ key: 'offline', tone: 'danger' })
    expect(guide({ cutover: { ...cutover, new_entry_ready: false } }).key).toBe('offline')
    expect(guide({ path: { mode: 'relay' }, nodes: [entry, { ...old, roles: ['relay', 'previous_entry'] }] }).key).toBe('offline')
    expect(guide({ health: { unhealthy: 1 } }).key).toBe('backendHealth')
    expect(guide({ checks: [{ kind: 'probe', agent_id: 'edge', target: url, status: 'failed', message: 'connection refused' }] }).key).toBe('probe')
  })

  it('names what a service that is taking effect waits for, and stays silent otherwise', () => {
    const say = (key, values = {}) => [key.split('.').at(-1), ...Object.values(values)].join(' ')
    const pending = (id) => ({ agent_id: id, name: id === 'edge' ? 'Edge HK' : '', state: 'pending', online: true })
    const svc = { status: 'pending', nodes: [{ agent_id: 'home', state: 'applied' }, pending('edge')] }
    expect(serviceWaitingNotice(svc, say)).toEqual({ key: 'waiting', tone: 'info', reason: 'node Edge HK', nodes: [{ id: 'edge', name: 'Edge HK' }] })
    expect(serviceWaitingNotice({ ...svc, nodes: [pending('edge'), pending('b')] }, say)).toMatchObject({ reason: 'nodes Edge HK 2', nodes: [{ id: 'edge' }, { id: 'b', name: 'b' }] })
    expect(serviceWaitingNotice({ status: 'pending' }, say)).toMatchObject({ reason: 'saved', nodes: [] })
    const https = { kind: 'web', status: 'pending', entry: { frontend_url: 'https://a.example.com' }, certificate: { state: 'issuing' } }
    expect(serviceWaitingNotice(https, say).reason).toBe('certificate')
    for (const status of ['active', 'disabled', 'failed']) expect(serviceWaitingNotice({ status }, say)).toBeNull()
    // Problems are reported by serviceAttentionSummary instead.
    expect(serviceWaitingNotice({ ...svc, nodes: [{ ...pending('edge'), online: false }] }, say)).toBeNull()
  })

  it('distinguishes a probe timeout from a refusal, and ignores obsolete and bypassed probes', () => {
    const probe = { kind: 'probe', agent_id: 'home', target: 'app', status: 'failed', message: 'connection refused' }
    const svc = { status: 'active', path: { mode: 'relay' }, service_agent_id: 'home', checks: [probe] }
    expect(serviceGuidance(svc, t).key).toBe('probe')
    probe.message = 'i/o timeout'
    expect(serviceGuidance(svc, t).key).toBe('timeout')
    svc.checks.push({ ...probe, status: 'ok', message: '' })
    expect(serviceGuidance(svc, t).key).toBe('unverified')
    svc.checks = [{ ...probe, stale: true }, { ...probe, agent_id: 'edge' }]
    expect(serviceGuidance(svc, t).key).toBe('unverified')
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

  it('reports a certificate problem once and stays silent while the certificate is fine', () => {
    const now = Date.now()
    const service = (certificate, extra = {}) => ({
      kind: 'web', status: 'active', entry: { frontend_url: 'https://emby.example.com' }, certificate, ...extra
    })
    const ready = (days) => ({ state: 'ready', not_after: new Date(now + days * 86_400_000).toISOString() })
    const notice = (value) => serviceCertificateNotice(value, t, now)

    expect(notice(service(ready(30)))).toBeNull()
    expect(notice(service({ state: 'issuing' }))).toBeNull()
    expect(notice({ kind: 'port', entry: { listen_port: 80 } })).toBeNull()
    expect(notice(service(ready(3.5)))).toMatchObject({ tone: 'warning', action: { key: 'certificate' } })
    expect(notice(service(ready(0.5))).reason).toBe('serviceCenter.certificate.expiresTodayNotice')
    // Already the main problem of the service.
    expect(notice(service(ready(-2)))).toBeNull()
    expect(serviceAttentionSummary(service(ready(-2)), t)).toMatchObject({
      tone: 'danger', reason: 'serviceCenter.certificate.expiredNotice', action: { key: 'certificate' }
    })
    // Behind another problem it still shows.
    expect(notice(service(ready(-2), { status: 'blocked' }))).toMatchObject({ tone: 'danger' })
    expect(notice(service({ state: 'error' }, { status: 'disabled' }))).toBeNull()
    expect(notice(service(ready(-2), { status: 'deleting' }))).toBeNull()
  })

  it('computes protocol micro-badges for web HTTPS/HTTP and port modes', () => {
    expect(serviceProtocolBadge({ kind: 'web', entry: { frontend_url: 'https://a.example.com' } }, t)).toMatchObject({ label: 'HTTPS', tone: 'info', mode: 'https' })
    expect(serviceProtocolBadge({ kind: 'web', entry: { frontend_url: 'http://a.example.com' } }, t)).toMatchObject({ label: 'HTTP', tone: 'warning', mode: 'http' })
    expect(serviceProtocolBadge({ kind: 'port', entry: { listen_mode: 'tcp', protocol: 'tcp', listen_port: 22 } }, t)).toMatchObject({ label: 'TCP', tone: 'neutral', mode: 'tcp' })
    expect(serviceProtocolBadge({ kind: 'port', entry: { listen_mode: 'tls_sni', protocol: 'tcp', listen_port: 443 } }, t)).toMatchObject({ label: 'serviceCenter.portModes.tlsSni', tone: 'info', mode: 'tls_sni' })
    expect(serviceProtocolBadge({ kind: 'port', entry: { listen_mode: 'proxy', protocol: 'tcp', listen_port: 1080 } }, t)).toMatchObject({ label: 'serviceCenter.portModes.proxy', tone: 'primary', mode: 'proxy' })
  })

  it('resolves per-backend health entries from periodic health targets and active probes', () => {
    const withHealth = {
      kind: 'web',
      backends: [{ url: 'http://10.0.0.1:8096' }, { url: 'http://10.0.0.2:8096' }, { url: 'http://10.0.0.3:8096' }],
      health: {
        targets: [
          { backend: 0, state: 'healthy' },
          { backend: 1, state: 'unhealthy', status_code: 502, reason: 'unexpected_status' },
          { backend: 2, state: 'healthy', stale: true }
        ]
      }
    }
    const translate = (key) => (key === 'serviceCenter.monitoring.states.unexpected_status' ? '状态码不符' : key)
    const entries = serviceBackendEntries(withHealth, translate)
    expect(entries).toHaveLength(3)
    expect(entries[0]).toMatchObject({ label: 'http://10.0.0.1:8096', state: 'healthy' })
    expect(entries[1]).toMatchObject({ label: 'http://10.0.0.2:8096', state: 'unhealthy', detail: 'HTTP 502 · 状态码不符' })
    expect(entries[2]).toMatchObject({ label: 'http://10.0.0.3:8096', state: 'unknown' })

    const withProbe = {
      kind: 'port',
      entry_agent_id: 'edge-1',
      backends: [{ host: '10.0.0.20', port: 25565 }],
      checks: [{ kind: 'probe', agent_id: 'edge-1', target: '10.0.0.20:25565', status: 'failed', message: 'connection refused' }]
    }
    expect(serviceBackendEntries(withProbe, t)[0]).toMatchObject({
      label: '10.0.0.20:25565',
      state: 'unhealthy',
      detail: 'connection refused'
    })
  })
})
