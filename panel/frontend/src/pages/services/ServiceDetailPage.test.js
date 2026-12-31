import { monitoredService } from '../../components/service/list/__fixtures__/monitoredService.js'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import { nextTick, reactive, ref } from 'vue'
import ServiceDetailPage from './ServiceDetailPage.vue'
import { setLocale } from '../../i18n'

vi.mock('../../context/useAuthState', () => ({
  useAuthState: () => ({ hasToken: ref(true) })
}))

const route = reactive({
  name: 'service-detail',
  path: '/services/1',
  params: { id: '1' },
  query: {}
})

const routerGuards = []

const mocks = vi.hoisted(() => ({
  routerReplace: vi.fn((loc) => {
    if (loc && typeof loc === 'object' && 'query' in loc) {
      route.query = { ...(loc.query || {}) }
    }
  }),
  routerPush: vi.fn(),
  routerBack: vi.fn(),
  routerBeforeEach: vi.fn((guard) => {
    routerGuards.push(guard)
    return () => {
      const idx = routerGuards.indexOf(guard)
      if (idx >= 0) routerGuards.splice(idx, 1)
    }
  }),
  fetchService: vi.fn(),
  fetchServiceHistory: vi.fn(),
  fetchAllServices: vi.fn(),
  fetchAgents: vi.fn(),
  fetchAgentOptions: vi.fn(),
  fetchRelayListenerOptions: vi.fn(),
  fetchServicesPage: vi.fn(),
  fetchEgressProfiles: vi.fn(),
  fetchSystemInfo: vi.fn(),
  fetchTrafficSummary: vi.fn(),
  fetchTrafficTrend: vi.fn(),
  fetchAgentAccessLogs: vi.fn(),
  fetchHTTPBackendProviders: vi.fn(),
  fetchPluginCapabilitiesStatus: vi.fn(),
  previewService: vi.fn(),
  createService: vi.fn(),
  patchService: vi.fn(),
  updateService: vi.fn(),
  retryService: vi.fn(),
  completeServiceCutover: vi.fn(),
  cancelServiceCutover: vi.fn(),
  deleteService: vi.fn(),
  diagnoseService: vi.fn(),
  fetchAgentTask: vi.fn(),
  fetchAlertChannels: vi.fn()
}))

function formatRouterTo(to) {
  if (typeof to === 'string') return to
  const base = to?.path || to?.name || ''
  if (to?.query && Object.keys(to.query).length > 0) {
    const params = new URLSearchParams(to.query).toString()
    return params ? `${base}?${params}` : base
  }
  return base
}

vi.mock('vue-router', () => ({
  routerKey: Symbol('router'),
  useRoute: () => route,
  useRouter: () => ({
    replace: mocks.routerReplace,
    push: mocks.routerPush,
    back: mocks.routerBack,
    beforeEach: mocks.routerBeforeEach,
    resolve: (to) => ({ href: formatRouterTo(to) || '/services' })
  }),
  RouterLink: {
    props: ['to'],
    computed: {
      href() {
        return formatRouterTo(this.to)
      }
    },
    template: '<a :href="href"><slot /></a>'
  }
}))

vi.mock('../../api', () => ({
  fetchServiceHistory: (...args) => mocks.fetchServiceHistory(...args),
  fetchService: (...args) => mocks.fetchService(...args),
  fetchAllServices: (...args) => mocks.fetchAllServices(...args),
  fetchAgents: (...args) => mocks.fetchAgents(...args),
  fetchAgentOptions: (...args) => mocks.fetchAgentOptions(...args),
  fetchRelayListenerOptions: (...args) => mocks.fetchRelayListenerOptions(...args),
  fetchServicesPage: (...args) => mocks.fetchServicesPage(...args),
  fetchEgressProfiles: (...args) => mocks.fetchEgressProfiles(...args),
  fetchSystemInfo: (...args) => mocks.fetchSystemInfo(...args),
  fetchTrafficSummary: (...args) => mocks.fetchTrafficSummary(...args),
  fetchTrafficTrend: (...args) => mocks.fetchTrafficTrend(...args),
  fetchHTTPBackendProviders: (...args) => mocks.fetchHTTPBackendProviders(...args),
  previewService: (...args) => mocks.previewService(...args),
  createService: (...args) => mocks.createService(...args),
  patchService: (...args) => mocks.patchService(...args),
  updateService: (...args) => mocks.updateService(...args),
  retryService: (...args) => mocks.retryService(...args),
  completeServiceCutover: (...args) => mocks.completeServiceCutover(...args),
  cancelServiceCutover: (...args) => mocks.cancelServiceCutover(...args),
  deleteService: (...args) => mocks.deleteService(...args),
  diagnoseService: (...args) => mocks.diagnoseService(...args),
  fetchAgentTask: (...args) => mocks.fetchAgentTask(...args)
}))

vi.mock('../../api/logs', () => ({
  fetchAgentAccessLogs: (...args) => mocks.fetchAgentAccessLogs(...args)
}))

vi.mock('../../api/alerts.js', () => ({
  fetchAlertChannels: (...args) => mocks.fetchAlertChannels(...args)
}))

vi.mock('../../api/plugins', () => ({
  fetchPluginCapabilitiesStatus: (...args) => mocks.fetchPluginCapabilitiesStatus(...args),
  fetchPluginPackageDetail: vi.fn(async () => ({ permissions: [] })),
  installPlugin: vi.fn(async () => ({})),
  enablePlugin: vi.fn(async () => ({}))
}))

const agentsFixture = [
  { id: 'local', name: 'Local Master', status: 'online', config_blocked: '' },
  { id: 'edge-1', name: 'Edge HK', status: 'online', config_blocked: '' },
  { id: 'edge-old', name: 'Edge Legacy', status: 'online', config_blocked: 'needs_upgrade' }
]

// /relay-listeners/options rows.
const relayListenersFixture = [
  { id: 1, name: 'svc-1-relay', agent_id: 'local', agent_name: 'Local Master', host: 'local.example.com', port: 40001, enabled: true, status: 'active', tags: [] },
  { id: 2, name: 'shared-relay', agent_id: 'edge-1', agent_name: 'Edge HK', host: 'hk.example.com', port: 40002, enabled: true, status: 'active', tags: [] }
]

function agentOptionsReply(params = {}) {
  let rows = agentsFixture
  if (params.ids) rows = rows.filter((agent) => params.ids.includes(agent.id))
  if (params.status === 'online') rows = rows.filter((agent) => agent.status === 'online')
  if (params.status === 'upgrade') rows = rows.filter((agent) => agent.config_blocked === 'needs_upgrade')
  const size = params.pageSize || 50
  return {
    items: rows.slice(0, size).map((agent) => ({ id: agent.id, name: agent.name, status: agent.status, online: agent.status === 'online', host: agent.id, tags: [] })),
    total: rows.length,
    page: 1,
    page_size: size
  }
}

const baseWebService = {
  id: 1,
  kind: 'web',
  name: 'Jellyfin Cinema',
  entry_agent_id: 'edge-1',
  service_agent_id: 'local',
  enabled: true,
  status: 'pending',
  status_reason: 'entry cutover in progress',
  tags: ['media', 'jellyfin'],
  entry: { frontend_url: 'https://jf.example.com', redirect_http_to_https: true, redirect_http_status: 301 },
  backends: [{ url: 'http://192.168.10.24:8096' }],
  load_balancing: { strategy: 'adaptive' },
  routing: { path_mode: 'relay', relay_layers: [[1], [2]], managed_listener_id: 1, relay_listen_port: 40001 },
  options: { proxy_redirect: true, pass_proxy_headers: true },
  egress_profile_id: 7,
  policy_ref: { policy_id: 'waf:default' },
  revision: 4,
  updated_at: '2026-12-16T08:00:00Z',
  path: { requested: 'relay', mode: 'relay', summary: 'edge-1 -> relay -> local', determined: true },
  certificate: { state: 'ready', domain: 'jf.example.com', not_after: '2027-06-01' },
  // Real backend stale client_check shape (service_center_observe.go:579)
  client_check: { confirmed: false, confirmed_at: '2026-12-15T10:00:00Z', stale: true },
  cutover: {
    mode: 'parallel',
    phase: 'waiting',
    from_agent_id: 'local',
    to_agent_id: 'edge-1',
    new_entry_ready: true,
    old_entry_serving: true,
    awaiting_completion: true,
    last_error: ''
  },
  nodes: [
    { agent_id: 'edge-1', name: 'Edge HK', roles: ['entry'], state: 'applied', applied_revision: 4, required_revision: 4, online: true },
    { agent_id: 'local', name: 'Local Master', roles: ['relay', 'previous_entry'], state: 'applied', applied_revision: 4, required_revision: 4, online: true }
  ],
  checks: [
    { kind: 'apply', agent_id: 'edge-1', status: 'ok', checked_at: '2026-12-16T08:00:00Z', stale: false },
    { kind: 'path', agent_id: 'edge-1', status: 'untested', message: 'probe evidence is insufficient', stale: false },
    { kind: 'cutover', agent_id: 'edge-1', status: 'pending', checked_at: '2026-12-16T08:00:00Z', stale: false },
    { kind: 'probe', agent_id: 'local', target: 'http://192.168.10.24:8096', status: 'ok', message: 'reachable', checked_at: '2026-12-15T09:00:00Z', stale: true },
    { kind: 'certificate', agent_id: 'edge-1', target: 'jf.example.com', status: 'ok', checked_at: '2026-12-16T08:00:00Z', stale: false }
  ]
}

const healthyWebService = {
  id: 3,
  kind: 'web',
  name: 'Emby Home',
  entry_agent_id: 'local',
  enabled: true,
  status: 'active',
  status_reason: '',
  tags: ['media'],
  entry: { frontend_url: 'https://emby.example.com', redirect_http_to_https: true, redirect_http_status: 301 },
  backends: [{ url: 'http://127.0.0.1:8096' }],
  load_balancing: { strategy: 'adaptive' },
  routing: { path_mode: 'auto' },
  options: { proxy_redirect: true },
  revision: 3,
  updated_at: '2026-12-16T08:00:00Z',
  path: { requested: 'auto', mode: 'direct', summary: 'local -> backend', determined: true },
  certificate: { state: 'ready', domain: 'emby.example.com', not_after: '2027-06-01' },
  client_check: { confirmed: true, confirmed_at: '2026-12-16T08:00:00Z', stale: false },
  nodes: [
    { agent_id: 'local', name: 'Local Master', roles: ['entry'], state: 'applied', applied_revision: 3, required_revision: 3, online: true }
  ],
  checks: [
    { kind: 'apply', agent_id: 'local', status: 'ok', checked_at: '2026-12-16T08:00:00Z', stale: false },
    { kind: 'certificate', agent_id: 'local', target: 'emby.example.com', status: 'ok', checked_at: '2026-12-16T08:00:00Z', stale: false },
    { kind: 'probe', agent_id: 'local', target: 'http://127.0.0.1:8096', status: 'ok', checked_at: '2026-12-16T08:00:00Z', stale: false }
  ]
}

const peerSharedService = {
  id: 9,
  kind: 'port',
  name: 'Peer SSH Relay',
  entry_agent_id: 'edge-1',
  entry: { protocol: 'tcp', listen_host: '0.0.0.0', listen_port: 2222, listen_mode: 'tcp' },
  routing: { path_mode: 'relay', relay_layers: [[2]] }
}

const RouterLinkStub = {
  props: ['to'],
  computed: {
    href() {
      return formatRouterTo(this.to)
    }
  },
  template: '<a :href="href"><slot /></a>'
}

const mounted = []
const queryClients = []

function mountPage() {
  const queryClient = new QueryClient({
    defaultOptions: {
      queries: { retry: false, retryDelay: 0, staleTime: 0 },
      mutations: { retry: false }
    }
  })
  queryClients.push(queryClient)
  const wrapper = mount(ServiceDetailPage, {
    attachTo: document.body,
    global: {
      plugins: [[VueQueryPlugin, { queryClient }]],
      components: { RouterLink: RouterLinkStub },
      stubs: {
        apexchart: { template: '<div data-testid="apexchart-stub" />' }
      }
    }
  })
  mounted.push(wrapper)
  return wrapper
}

const currentActor = ref(null)
vi.mock('../../context/useAccessControl.js', () => ({
  useAccessControl: () => ({ actor: currentActor })
}))

beforeEach(() => {
  currentActor.value = null
  setLocale('zh-CN', { persist: false })
  route.params = { id: '1' }
  route.query = {}
  routerGuards.length = 0
  vi.clearAllMocks()
  mocks.fetchService.mockResolvedValue(baseWebService)
  mocks.fetchServiceHistory.mockResolvedValue({ items: [], can_restore: true })
  mocks.fetchAllServices.mockResolvedValue([baseWebService, peerSharedService])
  mocks.fetchAgents.mockResolvedValue(agentsFixture)
  mocks.fetchAgentOptions.mockImplementation(async (params) => agentOptionsReply(params))
  mocks.fetchRelayListenerOptions.mockImplementation(async (params = {}) => {
    const rows = params.ids ? relayListenersFixture.filter((item) => params.ids.map(Number).includes(item.id)) : relayListenersFixture
    return { items: rows, total: rows.length, page: 1, page_size: params.pageSize || 50 }
  })
  mocks.fetchServicesPage.mockImplementation(async (params = {}) => {
    const all = [baseWebService, peerSharedService]
    const wanted = (params.relayListenerIds || []).map(Number)
    const items = wanted.length
      ? all.filter((service) => (service.routing?.relay_layers || []).flat().some((id) => wanted.includes(Number(id))))
      : all
    return { items, total: items.length, page: 1, page_size: params.pageSize || 20, counts: { all: items.length, web: 0, port: 0, attention: 0 } }
  })
  mocks.fetchEgressProfiles.mockResolvedValue([{ id: 7, name: 'HK Residential' }])
  mocks.fetchSystemInfo.mockResolvedValue({ traffic_stats_enabled: true })
  mocks.fetchHTTPBackendProviders.mockResolvedValue([])
  mocks.fetchPluginCapabilitiesStatus.mockResolvedValue({ capabilities: [] })
  mocks.previewService.mockResolvedValue({ ok: true, warnings: [], plan: {} })
  mocks.createService.mockResolvedValue({ service: { ...baseWebService, id: 101, name: 'Jellyfin Cinema（副本）' } })
  mocks.fetchTrafficSummary.mockResolvedValue({
    used_bytes: 20480,
    policy: { direction: 'both' },
    services: [{ scope_type: 'service', scope_id: '1', rx_bytes: 4096, tx_bytes: 6144, accounted_bytes: 10240 }]
  })
  mocks.fetchTrafficTrend.mockResolvedValue([
    { bucket_start: '2026-12-15T00:00:00Z', rx_bytes: 2048, tx_bytes: 2048, accounted_bytes: 4096 }
  ])
  mocks.fetchAlertChannels.mockResolvedValue([
    {
      id: 'ch-tg-1',
      name: 'Ops Telegram',
      type: 'telegram',
      enabled: true,
      events: ['service.backend_unhealthy', 'node.offline', 'cert.renewal_failed']
    }
  ])
  mocks.fetchAgentAccessLogs.mockResolvedValue({
    entries: [
      {
        timestamp: '2026-12-16T08:00:00Z',
        protocol: 'http',
        service_id: 1,
        client_ip: '203.0.113.5',
        method: 'GET',
        host: 'jf.example.com',
        path: '/web/index.html',
        status: 200,
        duration_ms: 15,
        bytes_in: 256,
        bytes_out: 1024
      }
    ],
    enabled: true,
    total: 1,
    truncated: false
  })
  mocks.patchService.mockResolvedValue({ service: baseWebService })
  mocks.updateService.mockResolvedValue({ service: baseWebService })
  mocks.retryService.mockResolvedValue({ service: baseWebService })
  mocks.completeServiceCutover.mockResolvedValue({ service: { ...baseWebService, cutover: null, status: 'active' } })
  mocks.cancelServiceCutover.mockResolvedValue({ service: { ...baseWebService, cutover: null, status: 'active' } })
  mocks.deleteService.mockResolvedValue({ service: { ...baseWebService, status: 'deleting' } })
  mocks.diagnoseService.mockResolvedValue({
    ok: true,
    task_id: 'diag-1',
    agent_id: 'edge-1',
    task: { id: 'diag-1', agent_id: 'edge-1', state: 'pending' }
  })
  mocks.fetchAgentTask.mockResolvedValue({
    task: {
      id: 'diag-1',
      agent_id: 'edge-1',
      state: 'completed',
      result: {
        summary: { sent: 3, succeeded: 3, failed: 0, avg_latency_ms: 18 },
        relay_paths: [{
          path: [1],
          selected: true,
          success: true,
          latency_ms: 18,
          hops: [{ from: 'client', to_listener_name: 'svc-1-relay', success: true, latency_ms: 10 }]
        }],
        backends: [{
          backend: 'http://192.168.10.24:8096',
          summary: { sent: 3, succeeded: 3, failed: 0, avg_latency_ms: 18, quality: '极佳' },
          adaptive: { preferred: true, latency_ms: 18, stability: 0.99, recent_succeeded: 42, recent_failed: 0 }
        }],
        samples: [{ attempt: 1, backend: 'http://192.168.10.24:8096', status_code: 200, success: true, latency_ms: 18 }]
      }
    }
  })
})

afterEach(() => {
  while (mounted.length) mounted.pop().unmount()
  while (queryClients.length) queryClients.pop().clear()
  document.body.innerHTML = ''
  setLocale('zh-CN', { persist: false })
})

describe('ServiceDetailPage', () => {
  async function openTab(wrapper, index) {
    await wrapper.findAll('[role="tab"]')[index].trigger('click')
    await flushPromises()
    await nextTick()
  }

  it('identifies the affected app, opens its original settings, and links the matching certificate', async () => {
    mocks.fetchService.mockResolvedValueOnce({
      ...baseWebService, status: 'degraded', cutover: null, client_check: null,
      checks: [{ kind: 'probe', agent_id: 'local', target: 'http://192.168.10.24:8096', status: 'failed', message: 'connection refused' }]
    })
    const wrapper = mountPage()
    await flushPromises()
    const access = wrapper.get('[data-testid="health-access-detail"]').text()
    expect(access).toContain('Local Master')
    expect(access).toContain('http://192.168.10.24:8096')
    const href = wrapper.get('[data-testid="overview-open-certificate"]').attributes('href')
    expect(href).toContain('agentId=edge-1')
    expect(href).toContain('service_id=1')
    expect(href).toContain('search=jf.example.com')
    await wrapper.get('[data-testid="health-attention-probe"] button').trigger('click')
    await vi.dynamicImportSettled()
    await flushPromises()
    expect(document.body.querySelector('[data-testid="service-workbench-drawer"]')).not.toBeNull()
  })

  it('runs the overview diagnostic shortcut once and keeps manual tab navigation passive', async () => {
    const wrapper = mountPage()
    await flushPromises()
    const shortcut = wrapper.get('[data-testid="overview-diagnostics-shortcut"]')
    shortcut.element.focus()
    await shortcut.trigger('click')
    await flushPromises()
    expect(route.query.tab).toBe('diagnostics')
    expect(mocks.diagnoseService).toHaveBeenCalledTimes(1)
    expect(document.activeElement).toBe(wrapper.get('[role="tab"][aria-selected="true"]').element)
    await openTab(wrapper, 0)
    await openTab(wrapper, 3)
    expect(route.query.run).toBeUndefined()
    expect(mocks.diagnoseService).toHaveBeenCalledTimes(1)
  })

  it('retries reading the same task when the connection recovers and never dispatches another probe', async () => {
    route.query = { tab: 'diagnostics', run: '1' }
    mocks.fetchAgentTask.mockRejectedValueOnce(new Error('disconnected'))
    const wrapper = mountPage()
    await flushPromises()
    expect(wrapper.find('[data-testid="diagnostic-running"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="diagnostic-read-error"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="diagnostic-conclusion"]').exists()).toBe(false)
    await wrapper.get('[data-testid="diagnostic-retry-read"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="diagnostic-read-error"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="diagnostic-conclusion"]').exists()).toBe(true)
    expect(mocks.fetchAgentTask).toHaveBeenCalledTimes(2)
    expect(mocks.fetchAgentTask).toHaveBeenLastCalledWith('edge-1', 'diag-1')
    expect(mocks.diagnoseService).toHaveBeenCalledTimes(1)
  })

  it('keeps the alert and exact failed renewal reachable without sending the user to the serving certificate', async () => {
    const view = monitoredService({ threshold: true, issuance: { certificate_id: 19 } })
    mocks.fetchService.mockResolvedValueOnce(view)
    const wrapper = mountPage()
    await flushPromises()
    expect(wrapper.get('[data-testid="health-access-detail"]').text()).toContain('https://second.example.org 返回 HTTP 503')
    expect(wrapper.get('[data-testid="health-access-detail"]').text()).toContain('尚未判定')
    const href = wrapper.get('[data-testid="overview-open-issuance"]').attributes('href')
    expect(new URL(href, 'https://panel.invalid').searchParams.get('search')).toBe('#id=19')
    await wrapper.get('[data-testid="health-attention-backend-health"] button').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="service-monitoring"] details summary').text()).toContain('second.example.org')
  })

  it('guards unsaved settings changes on tab switch, router navigation, service switch, and beforeunload', async () => {
    route.query = { tab: 'settings' }
    const wrapper = mountPage()
    await flushPromises()
    await nextTick()

    // Clean state: beforeunload does not block
    const cleanUnload = new Event('beforeunload', { cancelable: true })
    window.dispatchEvent(cleanUnload)
    expect(cleanUnload.defaultPrevented).toBe(false)

    // Edit service name -> now dirty
    const nameInput = wrapper.get('[data-testid="editor-service-name-input"] input')
    await nameInput.setValue('Jellyfin Unsaved Edit')
    await nextTick()

    // Dirty state: beforeunload blocks
    const dirtyUnload = new Event('beforeunload', { cancelable: true })
    window.dispatchEvent(dirtyUnload)
    expect(dirtyUnload.defaultPrevented).toBe(true)

    // Attempt to switch tab -> ConfirmDialog opens; cancelling keeps settings tab and edits intact
    await wrapper.findAll('[role="tab"]')[0].trigger('click')
    await nextTick()
    expect(document.body.querySelector('[data-test="detail-settings-leave-dialog"]')).not.toBeNull()
    document.body.querySelector('[data-test="confirm-dialog-cancel"]').click()
    await flushPromises()
    await nextTick()
    expect(wrapper.find('[data-testid="service-settings-editor"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="editor-service-name-input"] input').element.value).toBe('Jellyfin Unsaved Edit')

    // Router guard: staying on same service & settings tab is allowed without dialog
    expect(routerGuards.length).toBeGreaterThan(0)
    const guard = routerGuards[routerGuards.length - 1]
    const sameTabResult = guard(
      { name: 'service-detail', path: '/services/1', params: { id: '1' }, query: { tab: 'settings' } },
      { name: 'service-detail', path: '/services/1', params: { id: '1' }, query: { tab: 'settings' } }
    )
    expect(sameTabResult).toBe(true)
    expect(document.body.querySelector('[data-test="detail-settings-leave-dialog"]')).toBeNull()

    // Router guard: leaving to service list opens dialog; cancelling resolves false
    const leaveListPromise = guard(
      { name: 'services', path: '/services', params: {}, query: {} },
      { name: 'service-detail', path: '/services/1', params: { id: '1' }, query: { tab: 'settings' } }
    )
    await nextTick()
    expect(document.body.querySelector('[data-test="detail-settings-leave-dialog"]')).not.toBeNull()
    document.body.querySelector('[data-test="confirm-dialog-cancel"]').click()
    await expect(leaveListPromise).resolves.toBe(false)

    // Router guard: navigating to another serviceId opens dialog; confirming resolves true
    const switchServicePromise = guard(
      { name: 'service-detail', path: '/services/2', params: { id: '2' }, query: { tab: 'settings' } },
      { name: 'service-detail', path: '/services/1', params: { id: '1' }, query: { tab: 'settings' } }
    )
    await nextTick()
    expect(document.body.querySelector('[data-test="detail-settings-leave-dialog"]')).not.toBeNull()
    document.body.querySelector('[data-test="confirm-dialog-confirm"]').click()
    await expect(switchServicePromise).resolves.toBe(true)

    // Switching tab and confirming leaves settings tab
    await wrapper.findAll('[role="tab"]')[0].trigger('click')
    await nextTick()
    expect(document.body.querySelector('[data-test="detail-settings-leave-dialog"]')).not.toBeNull()
    document.body.querySelector('[data-test="confirm-dialog-confirm"]').click()
    await flushPromises()
    await nextTick()
    expect(wrapper.find('[data-testid="service-overview-tab"]').exists()).toBe(true)
    expect(route.query.tab).toBeUndefined()
  })

  it('opens the conflict review modal when settings save encounters a 409 version conflict', async () => {
    const initialService = {
      ...healthyWebService,
      id: 16,
      version: 'v-initial',
      backends: [{ url: 'http://127.0.0.1:8096' }]
    }
    const latestService = {
      ...initialService,
      version: 'v-latest',
      backends: [{ url: 'http://current.example.com:8096' }]
    }
    mocks.fetchService
      .mockResolvedValueOnce(initialService)
      .mockResolvedValue(latestService)
    mocks.updateService.mockRejectedValueOnce(Object.assign(new Error('Version changed'), {
      status: 409,
      conflict: true,
      code: 'service_version_conflict'
    }))

    route.params = { id: '16' }
    route.query = { tab: 'settings' }
    const wrapper = mountPage()
    await flushPromises()
    await nextTick()

    const backendInput = wrapper.get('[data-testid="web-backend-url-0"] input')
    await backendInput.setValue('http://draft.example.com:8096')
    await nextTick()

    await wrapper.get('[data-testid="editor-save-btn"]').trigger('click')
    await flushPromises()
    await nextTick()
    await flushPromises()
    await nextTick()

    expect(mocks.updateService).toHaveBeenCalledTimes(1)
    expect(document.body.querySelector('[data-testid="service-confirm-save-content"]')).not.toBeNull()
    expect(document.body.querySelector('[data-testid="choose-backends-latest"]')).not.toBeNull()
  })
})
