import { monitoredService } from '../../components/service/list/__fixtures__/monitoredService.js'
import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import { nextTick, reactive, ref } from 'vue'
import ServiceDetailPage from './ServiceDetailPage.vue'
import ComposerResult from '../../components/service/composer/ComposerResult.vue'
import { setLocale } from '../../i18n'
import { collectLeakedChinese } from '../../test/zeroLeak'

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

  it('keeps the service summary on a read-only settings link and closes write actions on downgrade', async () => {
    route.query = { tab: 'settings' }
    const wrapper = mountPage()
    await flushPromises()
    expect(wrapper.find('[data-testid="service-settings-editor"]').exists()).toBe(true)
    currentActor.value = { permissions: ['resource.read'] }
    await flushPromises()
    expect(wrapper.find('[data-testid="overview-config-summary"]').exists()).toBe(true)
    for (const name of ['service-settings-editor', 'detail-danger-zone', 'detail-edit-btn']) {
      expect(wrapper.find('[data-testid="' + name + '"]').exists()).toBe(false)
    }
    expect(mocks.patchService).not.toHaveBeenCalled()
    expect(mocks.deleteService).not.toHaveBeenCalled()
  })

  it('does not dispatch a diagnostic task from a run link after a read-only login', async () => {
    currentActor.value = { permissions: ['resource.read'] }
    route.query = { tab: 'diagnostics', run: '1' }
    const wrapper = mountPage()
    await flushPromises()
    expect(wrapper.find('[data-testid="service-health-panel"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="diagnostic-run-btn"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="client-check-confirm-btn"]').exists()).toBe(false)
    expect(mocks.diagnoseService).not.toHaveBeenCalled()
  })

  it('shows five tabs, header actions, opens unified ServiceWorkbenchDrawer on Edit Config and Clone from more menu', async () => {
    const wrapper = mountPage()
    await flushPromises()
    await nextTick()

    const tabs = wrapper.findAll('[role="tab"]')
    expect(tabs.map((tab) => tab.get('.base-tabs__label').text())).toEqual(['概览', '设置', '流量与日志', '诊断', '变更历史'])
    // Only the cutover is pending. Historical probes are not active incidents.
    expect(tabs[3].get('.base-tabs__badge').text()).toBe('1')

    expect(wrapper.text()).toContain('Jellyfin Cinema')
    expect(wrapper.find('[data-testid="detail-status"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="service-health-strip"] h2').text()).toBeTruthy()
    expect(wrapper.get('[data-testid="detail-entry-copy"]').text()).toContain('https://jf.example.com')
    expect(wrapper.get('[data-testid="detail-open-entry"]').attributes('href')).toBe('https://jf.example.com')
    expect(wrapper.find('[data-testid="detail-enable-switch"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="detail-edit-btn"]').text()).toContain('编辑配置')
    expect(wrapper.find('[data-testid="detail-more-menu"] .base-menu__trigger').exists()).toBe(true)

    // Primary "Edit Configuration" button opens slide-over ServiceWorkbenchDrawer (not switching tabs)
    await wrapper.get('[data-testid="detail-edit-btn"]').trigger('click')
    await vi.dynamicImportSettled()
    await flushPromises()
    await nextTick()
    expect(route.query.tab).toBeUndefined()
    const drawer = document.body.querySelector('[data-testid="service-workbench-drawer"]')
    expect(drawer).not.toBeNull()

    // Regular metadata rename saves directly without a confirmation modal and PATCHes
    const nameInput = drawer.querySelector('[data-testid="editor-service-name-input"] input')
    expect(nameInput).not.toBeNull()
    nameInput.value = 'Jellyfin Drawer Renamed'
    nameInput.dispatchEvent(new Event('input', { bubbles: true }))
    await nextTick()
    const saveBtn = drawer.querySelector('[data-testid="editor-save-btn"]')
    expect(saveBtn).not.toBeNull()
    saveBtn.click()
    await flushPromises()
    await nextTick()
    expect(document.body.querySelector('[data-testid="confirm-save-btn"]')).toBeNull()

    expect(mocks.patchService).toHaveBeenCalledWith(
      1,
      expect.objectContaining({ name: 'Jellyfin Drawer Renamed' }),
      expect.any(Object)
    )
    expect(mocks.updateService).not.toHaveBeenCalled()
    expect(mocks.fetchService).toHaveBeenCalledTimes(2)

    // More menu includes "Duplicate" (复制服务) which opens ServiceWorkbenchDrawer in clone mode
    await wrapper.get('[data-testid="detail-more-menu"] .base-menu__trigger').trigger('click')
    await nextTick()
    const cloneItem = [...document.body.querySelectorAll('[role="menuitem"]')].find((item) => item.textContent.includes('复制服务'))
    expect(cloneItem).toBeTruthy()
    cloneItem.click()
    await flushPromises()
    await nextTick()

    const cloneNotice = document.body.querySelector('[data-testid="workbench-clone-notice"]')
    expect(cloneNotice).not.toBeNull()
    const cloneHostInput = document.body.querySelector('[data-testid="frontend-host-input"] input')
    expect(cloneHostInput?.value).toBe('jf.example.com')
  })

  it('maps legacy tab bookmarks (traffic, logs, resources) and auto-expands resources for ?tab=resources', async () => {
    for (const [legacy, expected] of [['traffic', 'service-activity-tab'], ['logs', 'service-activity-tab'], ['resources', 'service-diagnostics-panel']]) {
      route.query = { tab: legacy }
      const wrapper = mountPage()
      await flushPromises()
      await nextTick()
      expect(wrapper.find(`[data-testid="${expected}"]`).exists(), legacy).toBe(true)
      if (legacy === 'resources') {
        const trigger = wrapper.get('[data-testid="diagnostics-resources-section"] .workbench-section__trigger')
        expect(trigger.attributes('aria-expanded')).toBe('true')
      }
      wrapper.unmount()
      mounted.pop()
    }
  })

  it('states every overview fact once: conclusion with usage, forwarding path, and closed details', async () => {
    const wrapper = mountPage()
    await flushPromises()
    await nextTick()

    // Parallel cutover banner prioritized at top with complete/cancel actions
    expect(wrapper.find('[data-testid="overview-cutover-banner"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="overview-more-issues"]').exists()).toBe(false)
    await wrapper.get('[data-testid="cutover-complete-btn"]').trigger('click')
    await flushPromises()
    expect(mocks.completeServiceCutover).toHaveBeenCalledWith(1, expect.any(Object))
    await wrapper.get('[data-testid="cutover-cancel-btn"]').trigger('click')
    await flushPromises()
    expect(mocks.cancelServiceCutover).toHaveBeenCalledWith(1, expect.any(Object))

    // Old separate Access Card is gone — unified into overview-runtime-card
    expect(wrapper.find('[data-testid="overview-access-card"]').exists()).toBe(false)
    const runtimeCard = wrapper.get('[data-testid="overview-runtime-card"]')
    expect(runtimeCard.find('[data-testid="service-topology-diagram"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="detail-entry-copy"]').text()).toContain('https://jf.example.com')
    const links = wrapper.findAll('a[href="https://jf.example.com"]')
    expect(links).toHaveLength(1)
    expect(links[0].attributes('rel')).toContain('noopener')
    expect(runtimeCard.find('[data-testid="topology-retiring-node"]').exists()).toBe(true)
    // The transport, both entries and every entry point are named once.
    for (const id of ['overview-path-badge', 'topology-entry-node', 'topology-retiring-node', 'health-tile-traffic', 'overview-logs-link', 'overview-alerts-link', 'overview-diagnostics-shortcut']) {
      expect(wrapper.findAll(`[data-testid="${id}"]`), id).toHaveLength(1)
    }
    expect(wrapper.find('[data-testid="overview-open-diagnostics"]').exists()).toBe(false)
    // Applied nodes carry no state label.
    expect(runtimeCard.text()).not.toContain('已生效')

    // Technical facts, the certificate and the verification command are closed by default
    const details = wrapper.get('[data-testid="overview-details"]')
    const detailsToggle = details.get('.workbench-section__trigger')
    expect(detailsToggle.attributes('aria-expanded')).toBe('false')
    expect(details.get('[data-testid="overview-verify-command"]').isVisible()).toBe(false)
    expect(details.get('[data-testid="overview-cert-status"]').isVisible()).toBe(false)
    // The only probe in this payload belongs to a previous revision.
    expect(wrapper.find('[data-testid="overview-reachability"]').exists()).toBe(false)
    await detailsToggle.trigger('click')
    expect(details.get('[data-testid="overview-verify-command"]').isVisible()).toBe(true)
    expect(details.get('[data-testid="overview-verify-command"]').text()).toContain('curl -I https://jf.example.com')

    // Concise metadata card does NOT repeat entry URL, backend URL, or node names
    const metaCard = wrapper.get('[data-testid="overview-summary-card"]')
    expect(wrapper.get('[data-testid="overview-config-summary"]').text()).toContain('网站 · HTTPS')
    expect(metaCard.text()).toContain('#media')
    expect(metaCard.text()).toContain('r4')
    expect(metaCard.text()).toContain('#1, #2')
    expect(metaCard.text()).not.toContain('https://jf.example.com')
    expect(metaCard.text()).not.toContain('http://192.168.10.24:8096')
    expect(metaCard.text()).not.toContain('Edge HK')

    // The summary presents access and traffic together.
    const strip = wrapper.get('[data-testid="service-health-strip"]')
    expect(strip.find('[data-testid="health-strip-transport"]').exists()).toBe(false)
    expect(strip.get('[data-testid="health-tile-access"]').text()).toContain('入口并行切换中')
    expect(strip.get('[data-testid="health-access-detail"]').text()).toContain('新旧入口均在提供服务')
    expect(strip.get('[data-testid="health-traffic-total"]').text()).toContain('10.0 KiB')
    expect(strip.findAll('[data-testid="overview-cutover-banner"]')).toHaveLength(1)
    expect(strip.find('[data-testid="health-attention-client-check"]').exists()).toBe(true)
    // The 14-day sparkline loads after the first paint.
    expect(mocks.fetchTrafficTrend).not.toHaveBeenCalled()
    await new Promise((resolve) => setTimeout(resolve, 450))
    await flushPromises()
    expect(mocks.fetchTrafficTrend).toHaveBeenCalledWith('edge-1', expect.objectContaining({ scope_type: 'service', scope_id: '1', granularity: 'day' }))
    await strip.get('[data-testid="health-tile-traffic"]').trigger('click')
    await flushPromises()
    expect(route.query.tab).toBe('activity')
    // No full /services or /agents lists.
    expect(mocks.fetchAllServices).not.toHaveBeenCalled()
    expect(mocks.fetchAgents).not.toHaveBeenCalled()

    route.query = {}
    await flushPromises()
    await nextTick()
    expect(wrapper.get('[data-testid="overview-logs-link"]').attributes('href')).toContain('/logs')
    expect(wrapper.get('[data-testid="overview-alerts-link"]').attributes('href')).toContain('/notifications')

    // Lightweight Alerts & Telegram linkage card with coverage badges & quick links
    const alertsCard = wrapper.get('[data-testid="overview-alerts-card"]')
    expect(alertsCard.get('[data-testid="overview-alerts-coverage-badge"]').text()).toContain('1')
    expect(alertsCard.get('[data-testid="overview-alerts-telegram-badge"]').text()).toContain('Telegram')
    const setupHref = alertsCard.get('[data-testid="overview-alert-setup-link"]').attributes('href')
    expect(setupHref).toContain('/notifications?')
    expect(setupHref).toContain('view=channels')
    expect(setupHref).toContain('service_id=1')
    expect(alertsCard.get('[data-testid="overview-telegram-link"]').attributes('href')).toBe('/settings?tab=telegram')
  })

  it('leads with the conclusion, then the access route, the latest changes and the configuration', async () => {
    const wrapper = mountPage()
    await flushPromises()
    const blocks = ['service-health-strip', 'overview-runtime-card', 'overview-recent-changes', 'overview-config-summary', 'overview-details']
    const order = [...wrapper.element.querySelectorAll(blocks.map(id => `[data-testid="${id}"]`).join(','))].map(el => el.dataset.testid)
    expect(order).toEqual(blocks)
  })

  it('loads at most three latest changes on their own and links the full history', async () => {
    const items = [1, 2, 3, 4].map(n => ({
      version: `v${n}`, action: 'service.update', status: n === 1 ? 'failed' : 'applied', actor: `user-${n}`,
      created_at: '2026-12-16T08:00:00Z', changed_fields: ['backends', 'name', 'tags', 'options']
    }))
    let finish
    mocks.fetchServiceHistory.mockReturnValueOnce(new Promise(resolve => { finish = resolve }))
    const wrapper = mountPage()
    await flushPromises()
    // The rest of the overview does not wait.
    expect(wrapper.find('[data-testid="service-topology-diagram"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="overview-recent-change"]').exists()).toBe(false)
    finish({ items, can_restore: false })
    await flushPromises()
    const rows = wrapper.findAll('[data-testid="overview-recent-change"]')
    expect(rows).toHaveLength(3)
    expect(rows[0].text()).toContain('修改')
    expect(rows[0].text()).toContain('+1')
    expect(rows[0].text()).toContain('失败')
    expect(rows[0].text()).toContain('user-1')
    await wrapper.get('[data-testid="overview-history-link"]').trigger('click')
    await flushPromises()
    expect(route.query.tab).toBe('history')
  })

  it('keeps the overview usable when the latest changes fail and retries only them', async () => {
    mocks.fetchServiceHistory.mockRejectedValueOnce(new Error('storage unavailable'))
    const wrapper = mountPage()
    await flushPromises()
    expect(wrapper.find('[data-testid="service-health-strip"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="overview-config-summary"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="overview-history-error"]').text()).toContain('无法读取变更历史')
    await wrapper.get('[data-testid="overview-history-retry"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="overview-history-error"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="overview-recent-changes"]').text()).toContain('暂无变更记录')
    expect(mocks.fetchService).toHaveBeenCalledTimes(1)

    mocks.fetchServiceHistory.mockRejectedValueOnce(Object.assign(new Error('forbidden'), { status: 403 }))
    route.params = { id: '9' }
    await flushPromises()
    queryClients.at(-1).clear()
    const denied = mountPage()
    await flushPromises()
    expect(denied.get('[data-testid="overview-history-error"]').text()).toContain('无权查看变更记录')
    expect(denied.find('[data-testid="overview-history-retry"]').exists()).toBe(false)
  })

  it('treats empty events [] and wildcard * as full-event alert coverage, excludes unrelated-only channels, and falls back gracefully on error', async () => {
    // Default control-plane channels use events: [] (subscribe all) or ['*']
    mocks.fetchAlertChannels.mockResolvedValueOnce([
      { id: 'ch-tg-all', name: 'Default Telegram', type: 'telegram', enabled: true, events: [] },
      { id: 'ch-wh-star', name: 'Wildcard Webhook', type: 'webhook', enabled: true, events: ['*'] },
      { id: 'ch-pki-only', name: 'PKI Only', type: 'webhook', enabled: true, events: ['pki.alert'] },
      { id: 'ch-off', name: 'Disabled All', type: 'telegram', enabled: false, events: [] }
    ])
    const allEventsWrapper = mountPage()
    await flushPromises()
    await nextTick()

    expect(allEventsWrapper.get('[data-testid="overview-alerts-coverage-badge"]').text()).toContain('2')
    expect(allEventsWrapper.get('[data-testid="overview-alerts-telegram-badge"]').text()).toContain('1')
    const setupHref = allEventsWrapper.get('[data-testid="overview-alert-setup-link"]').attributes('href')
    expect(setupHref).toContain('view=channels')
    expect(setupHref).toContain('service_id=1')
    allEventsWrapper.unmount()
    mounted.pop()

    // Uncovered: only disabled or unrelated-event channels exist
    mocks.fetchAlertChannels.mockResolvedValueOnce([
      { id: 'ch-off', name: 'Disabled Webhook', type: 'webhook', enabled: false, events: ['service.backend_unhealthy'] },
      { id: 'ch-pki', name: 'PKI Only', type: 'telegram', enabled: true, events: ['pki.alert'] }
    ])
    const uncoveredWrapper = mountPage()
    await flushPromises()
    await nextTick()

    expect(uncoveredWrapper.get('[data-testid="overview-alerts-coverage-badge"]').text()).toContain('未配置提醒')
    expect(uncoveredWrapper.find('[data-testid="overview-alerts-telegram-badge"]').exists()).toBe(false)
    expect(uncoveredWrapper.get('[data-testid="overview-alert-setup-link"]').attributes('href')).toContain('view=channels')
    expect(uncoveredWrapper.get('[data-testid="overview-telegram-link"]').attributes('href')).toBe('/settings?tab=telegram')
    uncoveredWrapper.unmount()
    mounted.pop()

    // Graceful fallback when alert channels API is unavailable (e.g. 403)
    mocks.fetchAlertChannels.mockRejectedValueOnce(Object.assign(new Error('forbidden'), { status: 403 }))
    const fallbackWrapper = mountPage()
    await flushPromises()
    await nextTick()

    expect(fallbackWrapper.find('[data-testid="overview-alerts-card"]').exists()).toBe(true)
    expect(fallbackWrapper.find('[data-testid="overview-alerts-coverage-badge"]').exists()).toBe(false)
    expect(fallbackWrapper.get('[data-testid="overview-alert-setup-link"]').attributes('href')).toContain('/notifications?view=channels')
    expect(fallbackWrapper.get('[data-testid="overview-telegram-link"]').attributes('href')).toBe('/settings?tab=telegram')
  })

  it('shows healthy badge on active healthy overview and collapses all diagnostics detail sections by default', async () => {
    mocks.fetchService.mockResolvedValueOnce(healthyWebService)
    mocks.fetchAllServices.mockResolvedValueOnce([healthyWebService])
    route.params = { id: '3' }

    const wrapper = mountPage()
    await flushPromises()
    await nextTick()

    expect(wrapper.find('[data-testid="overview-healthy-badge"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="overview-status-banner"]').exists()).toBe(false)

    // Switch to Diagnostics tab: all 3 layered sections default collapsed for a healthy service
    await openTab(wrapper, 3)
    expect(wrapper.get('[data-testid="diagnostics-sync-section"] .workbench-section__trigger').attributes('aria-expanded')).toBe('false')
    expect(wrapper.get('[data-testid="diagnostics-resources-section"] .workbench-section__trigger').attributes('aria-expanded')).toBe('false')
    expect(wrapper.get('[data-testid="diagnostics-client-check-section"] .workbench-section__trigger').attributes('aria-expanded')).toBe('false')

    // Clicking a section trigger expands it on demand; raw revisions live in technical details.
    await wrapper.get('[data-testid="diagnostics-sync-section"] .workbench-section__trigger').trigger('click')
    expect(wrapper.get('[data-testid="diagnostics-sync-section"] .workbench-section__trigger').attributes('aria-expanded')).toBe('true')
    expect(wrapper.get('[data-testid="overview-node-local"]').text()).not.toContain('r3 / r3')
    expect(wrapper.get('[data-testid="diagnostics-tech-details"]').text()).toContain('当前 未知')
    expect(wrapper.get('[data-testid="diagnostics-tech-details"]').text()).toContain('最近尝试 r3')
  })

  it('shows one prioritized notice at a time: needs upgrade first, deleting with retry, and failure troubleshooting', async () => {
    mocks.fetchService.mockResolvedValueOnce({
      ...baseWebService,
      status: 'blocked',
      nodes: [{ agent_id: 'edge-old', name: 'Edge Legacy', roles: ['entry'], state: 'blocked', blocked: 'needs_upgrade', online: true }]
    })
    const blockedWrapper = mountPage()
    await flushPromises()
    await nextTick()

    expect(blockedWrapper.find('[data-testid="overview-needs-upgrade-banner"]').exists()).toBe(true)
    expect(blockedWrapper.get('[data-testid="overview-upgrade-link"]').attributes('href')).toContain('/agents/edge-old')
    // The cutover notice is folded behind "more"
    expect(blockedWrapper.find('[data-testid="overview-cutover-banner"]').exists()).toBe(false)
    await blockedWrapper.get('[data-testid="overview-more-issues"]').trigger('click')
    expect(blockedWrapper.find('[data-testid="overview-cutover-banner"]').exists()).toBe(true)
    blockedWrapper.unmount()
    mounted.pop()

    mocks.fetchService.mockResolvedValueOnce({
      ...baseWebService,
      status: 'deleting',
      nodes: [{ agent_id: 'edge-old', state: 'blocked', blocked: 'needs_upgrade' }],
      cutover: null,
      deletion: {
        pending: true,
        retained: [{ kind: 'relay_listener', id: '2', reason: 'shared listener is used by other services' }]
      }
    })
    const deletingWrapper = mountPage()
    await flushPromises()
    await nextTick()

    expect(deletingWrapper.find('[data-testid="overview-deleting-banner"]').exists()).toBe(true)
    expect(deletingWrapper.find('[data-testid="overview-upgrade-link"]').exists()).toBe(false)
    expect(deletingWrapper.text()).toContain('shared listener is used by other services')
    expect(deletingWrapper.find('[data-testid="detail-enable-switch"]').exists()).toBe(false)
    expect(deletingWrapper.find('[data-testid="detail-edit-btn"]').exists()).toBe(false)
    await deletingWrapper.get('[data-testid="overview-deleting-retry"]').trigger('click')
    await flushPromises()
    expect(mocks.retryService).toHaveBeenCalledWith(1, expect.any(Object))
    deletingWrapper.unmount()
    mounted.pop()

    mocks.fetchService.mockResolvedValueOnce({
      ...baseWebService,
      status: 'failed',
      status_reason: 'upstream connection refused',
      cutover: null
    })
    const failedWrapper = mountPage()
    await flushPromises()
    await nextTick()

    // The reported reason is readable without opening anything.
    const failure = failedWrapper.get('[data-testid="overview-status-banner"]')
    expect(failure.get('[data-testid="overview-failure-reason"]').text()).toBe('upstream connection refused')
    expect(failure.get('[data-testid="overview-failure-reason"]').element.closest('details')).toBeNull()
    expect(failedWrapper.findAll('[data-testid="overview-open-diagnostics"], [data-testid="overview-diagnostics-shortcut"]')).toHaveLength(1)
    await failedWrapper.get('[data-testid="overview-retry-btn"]').trigger('click')
    await flushPromises()
    expect(mocks.retryService).toHaveBeenCalledWith(1, expect.any(Object))
  })

  it.each([
    ['waiting for the new node', { nodes: [{ state: 'pending', name: 'Edge HK' }] }, '等待节点 Edge HK'],
    ['failed on the new node', { nodes: [{ state: 'failed', name: 'Edge HK' }] }, '节点 Edge HK 应用配置失败'],
    ['certificate failed', { certificate: { state: 'error' } }, '证书异常'],
    ['preparing', { cutover: { ...baseWebService.cutover, new_entry_ready: false } }, '正在同步新旧入口'],
    ['not awaiting confirmation', { cutover: { ...baseWebService.cutover, awaiting_completion: false } }, '正在同步新旧入口'],
    ['automatic', { cutover: { ...baseWebService.cutover, mode: 'replace' } }, '自动停用旧入口']
  ])('only offers manual completion when ready, excluding %s', async (_, override, message) => {
    mocks.fetchService.mockResolvedValueOnce({ ...baseWebService, ...override })
    const wrapper = mountPage()
    await flushPromises()
    expect(wrapper.get('[data-testid="health-tile-access"]').text()).toContain(message)
    const overview = wrapper.get('[data-testid="service-overview-tab"]')
    if (override.nodes || override.certificate) expect(overview.text()).not.toContain('新入口已就绪')
    expect(overview.text()).not.toContain('新旧入口并行')
    expect(overview.text()).not.toContain('完成切换')
    expect(overview.find('[data-testid="cutover-complete-btn"]').exists()).toBe(false)
    // Cancelling stays possible while the previous entry still serves.
    expect(overview.find('[data-testid="cutover-cancel-btn"]').exists()).toBe(override.cutover?.mode !== 'replace')
  })

  it.each([
    ['bypassed direct failure', [], '配置已同步', null],
    ['active relay success', [{ agent_id: 'local', status: 'ok' }], '配置已同步', '正常'],
    ['timeout', [{ agent_id: 'local', status: 'failed', message: 'i/o timeout' }], '后端探测超时', '后端探测超时']
  ])('matches the active path in both access and probe summaries for %s', async (_, active, heading, expected) => {
    const checks = [
      ...active.map(item => ({ kind: 'probe', checked_at: '2026-12-16T08:00:00Z', ...item })),
      { kind: 'probe', agent_id: 'edge-1', status: 'failed', checked_at: '2026-12-16T09:00:00Z' }
    ]
    mocks.fetchService.mockResolvedValueOnce({ ...baseWebService, status: 'active', client_check: null, cutover: null, checks })
    const wrapper = mountPage()
    await flushPromises()
    expect(wrapper.get('[data-testid="health-tile-access"]').text()).toContain(heading)
    const signal = wrapper.find('[data-testid="overview-reachability"]')
    if (expected) {
      expect(signal.text()).toContain(expected)
      expect(signal.text()).not.toContain('失败')
    } else expect(signal.exists()).toBe(false)
  })

  it('keeps verification commands secondary and updates the next action when the node applies', async () => {
    const initial = { ...baseWebService, cutover: null, nodes: [{ agent_id: 'edge-1', name: 'Edge HK', state: 'pending' }] }
    const result = mount(ComposerResult, { attachTo: document.body, props: { result: { service: initial } } })
    mounted.push(result)
    expect(result.get('[data-testid="wizard-next-steps"]').text()).toContain('Edge HK')
    expect(result.get('[data-testid="result-details-panel"]').isVisible()).toBe(false)
    expect(result.find('[data-testid="wizard-open-entry"]').exists()).toBe(false)
    await result.setProps({ liveService: { ...healthyWebService, id: initial.id, client_check: null } })
    expect(result.get('[data-testid="wizard-next-steps"]').text()).toContain('请从外部网络验证访问')
    expect(result.get('[data-testid="wizard-open-entry"]').attributes('href')).toBe('https://emby.example.com')
    await result.get('[data-testid="wizard-view-service"]').trigger('click')
    expect(result.emitted('view-service')).toEqual([[initial.id, 'diagnostics', 'client']])
    await result.setProps({ liveService: { ...healthyWebService, id: initial.id } })
    expect(result.get('[data-testid="wizard-next-steps"]').text()).toContain('上次确认时间')
    expect(result.get('[data-testid="wizard-next-steps"]').text()).toContain('2026')
    await result.get('[data-testid="wizard-view-service"]').trigger('click')
    expect(result.emitted('view-service').at(-1)).toEqual([initial.id])
  })

  it('keeps a missing entry address non-copyable and avoids an invented verification command', async () => {
    const service = { id: 41, kind: 'port', status: 'active', entry_agent_id: 'edge-1', entry: { listen_port: 25600, listen_host: '0.0.0.0' } }
    const result = mount(ComposerResult, { attachTo: document.body, props: { result: { service } } })
    mounted.push(result)
    expect(result.text()).toContain('端口 25600')
    expect(result.text()).not.toContain('0.0.0.0')
    expect(result.find('[data-testid="wizard-verify-command"]').exists()).toBe(false)
    expect(result.find('.copy-field').exists()).toBe(false)
    await result.setProps({ agents: [{ id: 'edge-1', public_host: 'game.example.com' }] })
    expect(result.text()).toContain('game.example.com:25600')
    expect(result.get('[data-testid="wizard-verify-command"]').text()).toContain('nc -zv game.example.com 25600')
  })

  it('keeps the filtered list destination and returns through history', async () => {
    const previous = window.history.state
    try {
      window.history.replaceState({ back: '/services?agent_id=edge-1&sort=name&page=3' }, '')
      const wrapper = mountPage()
      await flushPromises()
      const link = wrapper.get('[data-testid="service-detail-back"]')
      expect(link.attributes('href')).toBe('/services?agent_id=edge-1&sort=name&page=3')
      await link.trigger('click')
      expect(mocks.routerBack).toHaveBeenCalledOnce()
    } finally {
      window.history.replaceState(previous, '')
    }
  })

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

  it('embeds unified ServiceSettingsEditor in ?tab=settings and uses one-click PATCH for metadata-only renames', async () => {
    route.query = { tab: 'settings' }
    const wrapper = mountPage()
    await flushPromises()
    await nextTick()

    expect(wrapper.find('[data-testid="service-settings-editor"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="detail-edit-btn"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="detail-danger-zone"]').exists()).toBe(true)

    const nameInput = wrapper.get('[data-testid="editor-service-name-input"] input')
    await nameInput.setValue('Jellyfin Renamed')
    await nextTick()

    // Regular metadata rename saves directly without a confirmation modal and PATCHes
    await wrapper.get('[data-testid="editor-save-btn"]').trigger('click')
    await flushPromises()
    expect(document.body.querySelector('[data-testid="confirm-save-btn"]')).toBeNull()

    expect(mocks.patchService).toHaveBeenCalledWith(
      1,
      expect.objectContaining({ name: 'Jellyfin Renamed' }),
      expect.any(Object)
    )
    expect(mocks.updateService).not.toHaveBeenCalled()
  })

  it.each([403, 404])('removes header data and commands if a previously open detail returns %s', async status => {
    const wrapper = mountPage()
    await flushPromises()
    expect(wrapper.text()).toContain(baseWebService.name)
    mocks.fetchService.mockRejectedValueOnce({ response: { status } })
    await queryClients.at(-1).invalidateQueries({ queryKey: ['service', String(baseWebService.id)] })
    await flushPromises()
    expect(wrapper.text()).not.toContain(baseWebService.name)
    expect(wrapper.text()).not.toContain(baseWebService.entry.frontend_url)
    expect(wrapper.find('[data-testid="detail-more-menu"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="service-detail-back"]').exists()).toBe(true)
  })

  it('waits for a node before collecting a service-only alert and forwards just the original range', async () => {
    route.query = { alert_scope: 'service', alert_at: '2026-12-16T08:00:00Z', agent_id: 'not-the-event-node', secret: 'no' }
    const wrapper = mountPage()
    await flushPromises()
    expect(wrapper.get('[data-testid="detail-alert-scope"]').text()).toContain('原节点不可用')
    for (const link of ['[data-testid="detail-alert-context"] a', '[data-testid="overview-logs-link"]']) {
      const href = wrapper.get(link).attributes('href')
      const query = new URL(href, 'https://panel.invalid').searchParams
      expect(Object.fromEntries(query)).toEqual({
        service_id: '1', alert_at: '2026-12-16T08:00:00.000Z', alert_scope: 'service',
        since: '2026-12-16T07:45:00.000Z', until: '2026-12-16T08:15:00.000Z'
      })
    }
    await openTab(wrapper, 2)
    expect(mocks.fetchAgentAccessLogs).not.toHaveBeenCalled()
    await wrapper.get('[data-testid="access-filter-agent"] .base-select__trigger').trigger('click')
    await nextTick()
    document.body.querySelector('.base-select__option[data-value="local"]').click()
    await flushPromises()
    expect(mocks.fetchAgentAccessLogs).toHaveBeenCalledWith('local', expect.objectContaining({
      service_id: '1', since: '2026-12-16T07:45:00.000Z', until: '2026-12-16T08:15:00.000Z'
    }))
  })

  it('combines traffic and logs in one tab and auto-expands troubled diagnostics layers (sync, checks, client check, resources)', async () => {
    const wrapper = mountPage()
    await flushPromises()
    await nextTick()

    // Traffic & logs
    await openTab(wrapper, 2)
    expect(wrapper.find('[data-testid="service-traffic-tab"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="service-traffic-accounted"]').text()).toContain('10.0 KiB')
    expect(wrapper.find('[data-testid="service-logs-tab"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="logs-panel-access"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="detail-open-full-logs"]').attributes('href')).toBe('/logs?service_id=1')
    // Related alerts and AI troubleshooting are in the page menu outside the overview.
    for (const [item, target] of [
      ['alerts', { path: '/notifications', query: { service_id: '1' } }],
      ['ai', { path: '/settings', query: { tab: 'mcp' } }]
    ]) {
      await wrapper.get('[data-testid="detail-more-menu"] .base-menu__trigger').trigger('click')
      await nextTick()
      document.body.querySelector(`[data-menu-item="${item}"]`).click()
      await flushPromises()
      expect(mocks.routerPush).toHaveBeenLastCalledWith(target)
    }
    expect(mocks.fetchAgentAccessLogs).toHaveBeenCalledWith('edge-1', expect.objectContaining({ service_id: '1' }))

    await wrapper.get('[data-testid="access-filter-agent"] .base-select__trigger').trigger('click')
    await nextTick()
    const localOption = document.body.querySelector('.base-select__option[data-value="local"]')
    expect(localOption).not.toBeNull()
    localOption.click()
    await flushPromises()
    await nextTick()
    expect(mocks.fetchAgentAccessLogs).toHaveBeenCalledWith('local', expect.objectContaining({ service_id: '1' }))

    // Diagnostics hero
    await openTab(wrapper, 3)
    await wrapper.get('[data-testid="diagnostic-run-btn"]').trigger('click')
    await flushPromises()
    await nextTick()
    expect(mocks.diagnoseService).toHaveBeenCalledWith(1)
    expect(wrapper.find('[data-testid="diagnostic-conclusion"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="diagnostic-relay-paths"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="diagnostic-backend-quality"]').text()).toContain('极佳')

    // Sync & checks auto-expanded because of pending cutover + stale probe
    expect(wrapper.get('[data-testid="diagnostics-sync-section"] .workbench-section__trigger').attributes('aria-expanded')).toBe('true')
    expect(wrapper.get('[data-testid="overview-check-probe"]').text()).toContain('已过期')
    expect(wrapper.get('[data-testid="overview-check-probe"]').text()).toContain('Local Master')
    expect(wrapper.get('[data-testid="overview-check-path"]').text()).toContain('转发路径')
    expect(wrapper.get('[data-testid="overview-check-cutover"]').text()).toContain('入口切换')
    expect(wrapper.get('[data-testid="overview-node-local"]').text()).not.toContain('r4 / r4')
    expect(wrapper.get('[data-testid="diagnostics-tech-details"]').text()).toContain('最近尝试 r4')
    expect(wrapper.get('[data-testid="overview-check-probe"]').text()).not.toContain('reachable')
    expect(wrapper.get('[data-testid="overview-node-local"]').text()).toContain('Relay 中继')
    expect(wrapper.get('[data-testid="overview-node-local"]').text()).toContain('旧入口')

    // Client check auto-expanded because stale: true
    expect(wrapper.get('[data-testid="diagnostics-client-check-section"] .workbench-section__trigger').attributes('aria-expanded')).toBe('true')
    expect(wrapper.get('[data-testid="client-check-badge"]').text()).toContain('配置已变更（需重新验证）')
    expect(wrapper.find('[data-testid="client-check-stale"]').exists()).toBe(true)
    await wrapper.get('[data-testid="client-check-confirm-btn"]').trigger('click')
    await flushPromises()
    expect(mocks.patchService).toHaveBeenCalledWith(1, { client_check: { confirmed: true } }, expect.any(Object))

    // Related resources collapsed (nodes online & cert ready) -> expand on click and verify shared refs
    const resTrigger = wrapper.get('[data-testid="diagnostics-resources-section"] .workbench-section__trigger')
    expect(resTrigger.attributes('aria-expanded')).toBe('false')
    await resTrigger.trigger('click')
    await flushPromises()
    await nextTick()
    expect(resTrigger.attributes('aria-expanded')).toBe('true')

    expect(wrapper.find('[data-testid="service-resources-tab"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="resources-relay-1"]').text()).toContain('svc-1-relay')
    expect(wrapper.get('[data-testid="resources-relay-1"]').text()).toContain('服务自动托管')
    expect(wrapper.find('[data-testid="resources-relay-refs-1"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="resources-relay-2"]').text()).toContain('shared-relay')
    expect(wrapper.get('[data-testid="resources-relay-2"]').text()).toContain('共享 / 自定义')
    const sharedRefs = wrapper.get('[data-testid="resources-relay-refs-2"]')
    expect(sharedRefs.text()).toContain('Peer SSH Relay')
    expect(sharedRefs.find('a[href="/services/9"]').exists()).toBe(true)
    // Sharing comes from one batched /services?relay_listener_id=… lookup, not one per listener.
    const sharingCalls = mocks.fetchServicesPage.mock.calls.map(([params]) => params).filter((params) => params?.relayListenerIds)
    expect(sharingCalls).toEqual([expect.objectContaining({ relayListenerIds: [1, 2], page: 1 })])
    expect(wrapper.text()).toContain('HK Residential')
    expect(wrapper.text()).toContain('waf:default')
  })

  it('retains known relay data and retries only the failed part of the resources lookup', async () => {
    route.query = { tab: 'diagnostics' }
    mocks.fetchServicesPage.mockRejectedValueOnce(new Error('timeout'))
    mocks.fetchRelayListenerOptions.mockResolvedValueOnce({
      items: [{ id: 1, name: 'Relay IPv6', host: '2001:db8::123', port: 8443 }], total: 1
    })
    const wrapper = mountPage()
    await flushPromises()
    expect(mocks.fetchRelayListenerOptions).not.toHaveBeenCalled()
    await wrapper.get('[data-testid="diagnostics-resources-section"] .workbench-section__trigger').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="resources-relay-1"]').text()).toContain('[2001:db8::123]:8443')
    expect(wrapper.get('[data-testid="resources-relay-notice"]').text()).toContain('未能加载')
    await wrapper.get('[data-testid="resources-relay-retry"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="resources-relay-notice"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="resources-relay-refs-2"]').text()).toContain('Peer SSH Relay')
    expect(mocks.fetchRelayListenerOptions).toHaveBeenCalledTimes(1)
    expect(mocks.fetchServicesPage).toHaveBeenCalledTimes(2)
  })

  it('omits certificate section for plain HTTP services and lists shared retained resources in delete modal', async () => {
    mocks.fetchService.mockResolvedValueOnce({
      ...baseWebService,
      entry: { frontend_url: 'http://plain.example.com' },
      certificate: null
    })
    route.query = { tab: 'resources' }
    const wrapper = mountPage()
    await flushPromises()
    await nextTick()

    expect(wrapper.find('[data-testid="service-diagnostics-panel"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="resources-cert-section"]').exists()).toBe(false)

    // Delete from the more menu
    await wrapper.get('[data-testid="detail-more-menu"] .base-menu__trigger').trigger('click')
    await nextTick()
    const deleteItem = [...document.body.querySelectorAll('[role="menuitem"]')].find((item) => item.textContent.includes('删除'))
    expect(deleteItem).toBeTruthy()
    deleteItem.click()
    await nextTick()
    expect(document.body.textContent).toContain('http://plain.example.com')
    expect(document.body.textContent).toContain('shared-relay')
    expect(document.body.textContent).toContain('保留的共享资源')
  })

  it('counts one pending node with its apply check once and preserves independent certificate failures', async () => {
    route.query = { tab: 'diagnostics', alert_at: '2026-12-16T08:00:00Z' }
    mocks.fetchService.mockResolvedValue({
      ...baseWebService,
      nodes: [{ ...baseWebService.nodes[0], state: 'pending', applied_revision: 3 }],
      checks: [
        { kind: 'apply', agent_id: 'edge-1', status: 'pending' },
        { kind: 'cutover', agent_id: 'edge-1', status: 'pending' },
        { kind: 'certificate', agent_id: 'edge-1', status: 'failed' },
        { kind: 'probe', agent_id: 'local', status: 'failed', stale: true }
      ]
    })
    const wrapper = mountPage()
    await flushPromises()
    expect(wrapper.findAll('[role="tab"]')[3].get('.base-tabs__badge').text()).toBe('2')
    expect(wrapper.get('[data-testid="sync-pending-count"]').text()).toContain('1 项同步中')
    expect(wrapper.get('[data-testid="diagnostics-sync-section"]').text()).toContain('1 项异常')
    expect(wrapper.get('[data-testid="detail-alert-context"]').text()).toContain('最近变更')
    expect(wrapper.get('[data-testid="detail-alert-context"] a').attributes('href')).toContain('service_id=1')
  })

  it('explains forbidden service access without asking for a retry', async () => {
    mocks.fetchService.mockRejectedValue(Object.assign(new Error('forbidden'), { status: 403 }))
    const wrapper = mountPage()
    await flushPromises()
    expect(wrapper.get('[data-testid="detail-error-state"]').text()).toContain('无权查看')
    expect(wrapper.find('[data-testid="detail-error-retry-btn"]').exists()).toBe(false)
  })

  it('renders clear 404 and load error states with back-to-list and retry actions', async () => {
    mocks.fetchService.mockRejectedValueOnce(Object.assign(new Error('not found'), { status: 404 }))
    const notFoundWrapper = mountPage()
    await flushPromises()
    await nextTick()
    expect(notFoundWrapper.find('[data-testid="detail-error-state"]').exists()).toBe(true)
    expect(notFoundWrapper.find('[data-testid="detail-error-back-btn"]').exists()).toBe(true)
    expect(notFoundWrapper.find('[data-testid="detail-error-retry-btn"]').exists()).toBe(false)
    notFoundWrapper.unmount()
    mounted.pop()

    mocks.fetchService.mockRejectedValue(new Error('network down'))
    const errWrapper = mountPage()
    await flushPromises()
    await nextTick()
    await vi.waitFor(() => {
      expect(errWrapper.find('[data-testid="detail-error-back-btn"]').exists()).toBe(true)
    })
    expect(errWrapper.find('[data-testid="detail-error-retry-btn"]').exists()).toBe(true)
  })

  it('shows UDP probe notice on diagnostics tab and port mode metadata on overview for UDP port services', async () => {
    mocks.fetchService.mockResolvedValueOnce({
      ...healthyWebService,
      id: 8,
      kind: 'port',
      name: 'WireGuard UDP',
      entry: { protocol: 'udp', listen_host: '0.0.0.0', listen_port: 51820, listen_mode: 'tcp' },
      backends: [{ host: '192.168.1.5', port: 51820 }],
      certificate: null
    })
    const wrapper = mountPage()
    await flushPromises()
    await nextTick()

    expect(wrapper.find('[data-testid="overview-cert-status"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="detail-open-entry"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="overview-config-summary"]').text()).toContain('UDP')

    await openTab(wrapper, 3)
    expect(wrapper.find('[data-testid="diagnostic-udp-notice"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="diagnostic-run-btn"]').attributes('disabled')).toBeDefined()
  })

  it('auto-expands related resources section on diagnostics tab when certificate fails or node is offline', async () => {
    mocks.fetchService.mockResolvedValueOnce({
      ...healthyWebService,
      id: 4,
      status: 'degraded',
      certificate: { state: 'error', domain: 'broken.example.com', last_error: 'ACME challenge failed' },
      nodes: [
        { agent_id: 'local', name: 'Local Master', roles: ['entry'], state: 'offline', applied_revision: 2, required_revision: 3, online: false }
      ]
    })
    route.params = { id: '4' }
    route.query = { tab: 'diagnostics' }
    const wrapper = mountPage()
    await flushPromises()
    await nextTick()

    expect(wrapper.get('[data-testid="diagnostics-sync-section"] .workbench-section__trigger').attributes('aria-expanded')).toBe('true')
    expect(wrapper.get('[data-testid="diagnostics-resources-section"] .workbench-section__trigger').attributes('aria-expanded')).toBe('true')
    expect(wrapper.get('[data-testid="resources-cert-section"]').text()).toContain('ACME challenge failed')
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

  it.each([false, true])('distinguishes HTTP 503 responses from connection failures in stats, samples and the copied summary (mixed %s)', async mixed => {
    const backend = 'https://private.invalid'
    const summary = { sent: mixed ? 2 : 1, succeeded: 1, failed: Number(mixed), quality: '极佳' }
    const samples = [{ attempt: 1, success: true, status_code: 503, latency_ms: 4, backend }]
    if (mixed) samples.push({ attempt: 2, success: false, error: 'connection refused', backend })
    const result = { summary, samples, backends: [{ backend, summary }] }
    route.query = { tab: 'diagnostics', run: '1' }
    mocks.diagnoseService.mockResolvedValueOnce({
      task: { state: 'completed', result },
      remediations: [{ id: 'copy_firewall_command', action: 'copy_command', command: 'example' }]
    })
    const wrapper = mountPage()
    await flushPromises()
    expect(wrapper.get('[data-testid="diagnostics-remediations"]').element.open).toBe(false)
    const stats = wrapper.get('[data-testid="diagnostic-stats"]').text()
    expect(stats).toContain('连接成功')
    expect(stats).toContain('HTTP 5xx')
    if (mixed) expect(stats).toContain('连接失败')
    const toggle = wrapper.get('[data-testid="diagnostic-toggle-backends"]')
    if (toggle.attributes('aria-expanded') === 'false') await toggle.trigger('click')
    const rows = wrapper.get('[data-testid="diagnostic-backends"]')
    expect(rows.text()).toContain('应用 5xx 响应 1 次')
    expect(rows.text()).not.toContain('极佳')
    await wrapper.get('[data-testid="diagnostic-toggle-samples"]').trigger('click')
    const list = wrapper.get('[data-testid="diagnostic-sample-list"]')
    expect(list.text()).toContain('HTTP 503')
    expect(list.find('.svc-diag__ok').exists()).toBe(false)
    const writeText = vi.fn().mockResolvedValue(undefined)
    const original = Object.getOwnPropertyDescriptor(navigator, 'clipboard')
    Object.defineProperty(navigator, 'clipboard', { configurable: true, value: { writeText } })
    try {
      await wrapper.get('[data-testid="diagnostic-copy-summary"]').trigger('click')
      await flushPromises()
    } finally {
      if (original) Object.defineProperty(navigator, 'clipboard', original)
      else Reflect.deleteProperty(navigator, 'clipboard')
    }
    expect(writeText).toHaveBeenCalledOnce()
    const copied = writeText.mock.calls[0][0]
    expect(copied).toContain('连接成功 1 · 连接失败 ' + Number(mixed))
    expect(copied).toContain('应用 5xx 响应 1 次 · HTTP 503')
    expect(copied).not.toContain('private.invalid')
  })

  it('filters failed samples locally without leaking URL details and resets the filter for the next probe', async () => {
    const bad = 'https://example:sample@backend.test/ping?secret=hidden'
    const result = {
      summary: { sent: 2, succeeded: 1, failed: 1 },
      backends: [{ backend: bad, summary: { sent: 2, succeeded: 1, failed: 1 } }],
      samples: [
        { attempt: 1, backend: 'http://ok.test', success: true, status_code: 200, latency_ms: 12 },
        { attempt: 2, backend: bad, success: false, status_code: 503, error: 'Unavailable ' + bad }
      ]
    }
    const response = { task: { state: 'completed', result } }
    route.query = { tab: 'diagnostics', run: '1' }
    mocks.diagnoseService.mockResolvedValueOnce(response).mockResolvedValueOnce(response)
    const wrapper = mountPage()
    await flushPromises()
    const expand = () => wrapper.get('[data-testid="diagnostic-toggle-samples"]').trigger('click')
    const list = () => wrapper.get('[data-testid="diagnostic-sample-list"]')
    await expand()
    expect(list().findAll('li')).toHaveLength(2)
    expect(wrapper.get('[data-testid="diagnostic-conclusion"]').text()).toContain('backend.test/ping')
    expect(wrapper.text()).not.toContain('secret=hidden')
    expect(wrapper.text()).not.toContain('example:sample')
    await wrapper.get('[data-testid="diagnostic-sample-filter"] [data-value="failed"]').trigger('click')
    expect(list().findAll('li')).toHaveLength(1)
    expect(list().text()).toContain('HTTP 503')
    await openTab(wrapper, 0)
    await openTab(wrapper, 3)
    expect(list().findAll('li')).toHaveLength(1)
    expect(mocks.diagnoseService).toHaveBeenCalledTimes(1)
    expect(mocks.fetchAgentTask).not.toHaveBeenCalled()
    await wrapper.get('[data-testid="diagnostic-run-btn"]').trigger('click')
    await flushPromises()
    await expand()
    expect(list().findAll('li')).toHaveLength(2)
    expect(mocks.diagnoseService).toHaveBeenCalledTimes(2)
  })

  it('keeps the last diagnostic through tab switches but clears it after a revision changes', async () => {
    route.query = { tab: 'diagnostics', run: '1', alert_at: '2026-12-16T08:00:00Z' }
    const wrapper = mountPage()
    await flushPromises()
    expect(route.query).toEqual({ tab: 'diagnostics', alert_at: '2026-12-16T08:00:00Z' })
    await wrapper.get('[data-testid="diagnostic-toggle-samples"]').trigger('click')
    await openTab(wrapper, 0)
    expect(wrapper.find('[data-testid="diagnostic-conclusion"]').exists()).toBe(false)
    await openTab(wrapper, 3)
    expect(wrapper.find('[data-testid="diagnostic-conclusion"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="diagnostic-toggle-samples"]').attributes('aria-expanded')).toBe('true')
    expect(mocks.diagnoseService).toHaveBeenCalledTimes(1)
    expect(mocks.fetchAgentTask).toHaveBeenCalledTimes(1)
    const cache = queryClients.at(-1)
    cache.setQueryData(['service', '1'], { ...baseWebService, revision: 99 })
    await flushPromises()
    expect(wrapper.find('[data-testid="diagnostic-conclusion"]').exists()).toBe(false)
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

  it.each([403, 404])('stops polling rejected task reads (%i)', async status => {
    route.query = { tab: 'diagnostics', run: '1' }
    mocks.fetchAgentTask.mockRejectedValueOnce({ status })
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] })
    try {
      const wrapper = mountPage()
      await flushPromises()
      await vi.advanceTimersByTimeAsync(6000)
      const notice = wrapper.get('[data-testid="diagnostic-read-error"]')
      expect(notice.text()).toContain(status === 403 ? '无权' : '已过期')
      expect(wrapper.find('[data-testid="diagnostic-running"]').exists()).toBe(false)
      expect(wrapper.find('[data-testid="diagnostic-retry-read"]').exists()).toBe(false)
      expect(mocks.fetchAgentTask).toHaveBeenCalledTimes(1)
    } finally {
      vi.useRealTimers()
    }
  })

  it('shows incomplete dispatch responses and clears previous findings when re-running fails', async () => {
    route.query = { tab: 'diagnostics' }
    const wrapper = mountPage()
    await flushPromises()
    const run = () => wrapper.get('[data-testid="diagnostic-run-btn"]').trigger('click')
    mocks.diagnoseService.mockResolvedValueOnce({ ok: true, task: { state: 'pending' } })
    await run()
    await flushPromises()
    expect(wrapper.find('[data-testid="diagnostic-start-error"]').exists()).toBe(true)
    expect(mocks.fetchAgentTask).not.toHaveBeenCalled()
    mocks.diagnoseService.mockResolvedValueOnce({ task: { state: 'completed', result: { summary: { sent: 2, succeeded: 2, failed: 0 } } } })
    await run()
    await flushPromises()
    expect(wrapper.find('[data-testid="diagnostic-conclusion"]').exists()).toBe(true)
    expect(mocks.fetchAgentTask).not.toHaveBeenCalled()
    mocks.diagnoseService.mockRejectedValueOnce({ status: 403 })
    await run()
    await flushPromises()
    expect(wrapper.find('[data-testid="diagnostic-start-error"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="diagnostic-run-btn"]').attributes('disabled')).toBeDefined()
    expect(wrapper.find('[data-testid="diagnostic-conclusion"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="diagnostic-stats"]').exists()).toBe(false)
  })

  it.each([
    { status: 'deleting' },
    { status: 'disabled', enabled: false },
    { kind: 'port', entry: { protocol: 'udp', listen_port: 9000 } }
  ])('never starts unavailable diagnostics via a deep link (%o)', async overrides => {
    mocks.fetchService.mockResolvedValueOnce({ ...baseWebService, ...overrides })
    route.query = { tab: 'diagnostics', run: '1' }
    const wrapper = mountPage()
    await flushPromises()
    expect(wrapper.get('[data-testid="diagnostic-run-btn"]').attributes('disabled')).toBeDefined()
    expect(wrapper.find('[data-testid="diagnostic-idle"]').exists()).toBe(false)
    expect(mocks.diagnoseService).not.toHaveBeenCalled()
    expect(mocks.fetchAgentTask).not.toHaveBeenCalled()
  })

  it('keeps optional commands collapsed until there is a relevant failure and follows node progress', async () => {
    const service = {
      ...healthyWebService, id: 1,
      nodes: [{ ...healthyWebService.nodes[0], required_revision: 4 }],
      remediations: [{ id: 'copy_firewall_command', action: 'copy_command', command: 'example' }]
    }
    mocks.fetchService.mockResolvedValueOnce(service)
    const wrapper = mountPage()
    await flushPromises()
    await wrapper.get('[data-testid="health-sync-progress"]').trigger('click')
    await flushPromises()
    const recommendations = () => wrapper.get('[data-testid="diagnostics-remediations"]').element.open
    const sync = () => wrapper.get('[data-testid="overview-node-local"]').text()
    expect(sync()).toContain('待生效')
    expect(recommendations()).toBe(false)
    const update = async (node) => {
      queryClients.at(-1).setQueryData(['service', '1'], { ...service, nodes: [{ ...service.nodes[0], ...node }] })
      await flushPromises()
    }
    await update({ online: false })
    expect(sync()).toContain('离线')
    expect(recommendations()).toBe(true)
    await update({ applied_revision: 4 })
    expect(sync()).toContain('已生效')
    expect(recommendations()).toBe(false)
    await wrapper.get('[data-testid="diagnostics-remediations"] summary').trigger('click')
    expect(recommendations()).toBe(true)
    expect(mocks.diagnoseService).not.toHaveBeenCalled()
  })

  it('opens the manual access check once after publishing without sending a probe or confirming access', async () => {
    mocks.fetchService.mockResolvedValueOnce({ ...healthyWebService, id: 1, client_check: null })
    route.query = { tab: 'diagnostics', check: 'client', alert_at: '2026-12-16T08:00:00Z' }
    const wrapper = mountPage()
    await flushPromises()
    const client = wrapper.get('[data-testid="diagnostics-client-check-section"] button')
    expect(client.attributes('aria-expanded')).toBe('true')
    expect(document.activeElement).toBe(client.element)
    expect(route.query).toEqual({ tab: 'diagnostics', alert_at: '2026-12-16T08:00:00Z' })
    expect(mocks.diagnoseService).not.toHaveBeenCalled()
    expect(mocks.patchService).not.toHaveBeenCalled()
  })

  it('shows sync progress or client verification without running an unrelated probe', async () => {
    mocks.fetchService.mockResolvedValueOnce({
      ...healthyWebService,
      id: 1,
      nodes: [{ agent_id: 'local', state: 'pending', online: true, required_revision: 3 }]
    })
    const wrapper = mountPage()
    await flushPromises()
    await wrapper.get('[data-testid="health-sync-progress"]').trigger('click')
    await flushPromises()
    const sync = wrapper.get('[data-testid="diagnostics-sync-section"] button')
    expect(sync.attributes('aria-expanded')).toBe('true')
    expect(document.activeElement).toBe(sync.element)
    await openTab(wrapper, 0)
    queryClients.at(-1).setQueryData(['service', '1'], { ...healthyWebService, id: 1, client_check: null })
    await flushPromises()
    await wrapper.get('[data-testid="health-attention-verify"] button').trigger('click')
    await flushPromises()
    const client = wrapper.get('[data-testid="diagnostics-client-check-section"] button')
    expect(client.attributes('aria-expanded')).toBe('true')
    expect(document.activeElement).toBe(client.element)
    expect(mocks.diagnoseService).not.toHaveBeenCalled()
    expect(mocks.patchService).not.toHaveBeenCalled()
  })

  it('keeps cycle usage available on a trend failure and retries only the selected service range', async () => {
    route.query = { tab: 'activity' }
    mocks.fetchTrafficTrend.mockRejectedValueOnce(new Error('timeout'))
    const wrapper = mountPage()
    await flushPromises()
    const traffic = wrapper.get('[data-testid="service-traffic-tab"]')
    expect(traffic.get('[data-testid="service-traffic-accounted"]').text()).toBe('10.0 KiB')
    expect(traffic.get('[data-testid="service-traffic-error"]').text()).toContain('流量趋势加载失败')
    expect(traffic.find('[data-testid="traffic-trend-empty"]').exists()).toBe(false)
    await traffic.get('[data-testid="service-traffic-retry"]').trigger('click')
    await flushPromises()
    expect(mocks.fetchTrafficSummary).toHaveBeenCalledTimes(1)
    expect(mocks.fetchTrafficTrend).toHaveBeenCalledTimes(2)
    expect(traffic.find('[data-testid="service-traffic-error"]').exists()).toBe(false)
    expect(traffic.get('[data-testid="service-traffic-rx"]').text()).toBe('4.00 KiB')
    expect(traffic.get('[data-testid="service-traffic-tx"]').text()).toBe('6.00 KiB')
    await traffic.get('[data-testid="service-traffic-table"]').trigger('click')
    expect(traffic.get('[data-testid="service-traffic-range-total"]').text()).toContain('4.00 KiB')
    expect(traffic.get('[data-testid="service-traffic-scope-note"]').text()).toContain('Edge HK')
    expect(traffic.get('table').text()).toContain('2026-12-15')
    await traffic.get('[data-value="hour"]').trigger('click')
    await flushPromises()
    expect(mocks.fetchTrafficTrend).toHaveBeenLastCalledWith('edge-1', expect.objectContaining({
      granularity: 'hour', scope_type: 'service', scope_id: '1'
    }))
    expect(traffic.get('table').text()).toContain('2026-12-15 00:00')
  })

  it('keeps measured zeros distinct from missing counters in the service summary and trend table', async () => {
    route.query = { tab: 'activity' }
    mocks.fetchTrafficSummary.mockResolvedValueOnce({
      used_bytes: 10000,
      policy: { direction: 'rx' },
      services: [{ scope_type: 'service', scope_id: '1', rx_bytes: 32 }]
    })
    mocks.fetchTrafficTrend.mockResolvedValueOnce([
      { bucket_start: '2026-12-14T00:00:00Z', rx_bytes: 0 },
      { bucket_start: '2026-12-15T00:00:00Z', tx_bytes: 8192 }
    ])
    const wrapper = mountPage()
    await flushPromises()
    const traffic = wrapper.get('[data-testid="service-traffic-tab"]')
    expect(traffic.get('[data-testid="service-traffic-accounted"]').text()).toBe('32 B')
    expect(traffic.get('[data-testid="service-traffic-tx"]').text()).toBe('—')
    expect(traffic.get('[data-testid="service-traffic-share"]').text()).toBe('<1%')
    await traffic.get('[data-testid="service-traffic-table"]').trigger('click')
    const rows = traffic.findAll('tbody tr')
    expect(rows[0].findAll('td').map(cell => cell.text())).toEqual(['—', '—', '8.00 KiB'])
    expect(rows[1].findAll('td').map(cell => cell.text())).toEqual(['0 B', '0 B', '—'])
    expect(traffic.get('[data-testid="service-traffic-range-total"]').text()).toContain('合计 —')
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

  it('offers an administrator handoff when the failed issuance is outside the viewer scope', async () => {
    const view = monitoredService({ issuance: { message: 'private reason', target: 'private.invalid' } })
    delete view.health
    delete view.options.health_check
    mocks.fetchService.mockResolvedValueOnce(view)
    const wrapper = mountPage()
    await flushPromises()
    expect(wrapper.get('[data-testid="health-access-detail"]').text()).toContain('证书管理员')
    expect(wrapper.find('[data-testid="overview-open-issuance"]').exists()).toBe(false)
    expect(wrapper.text()).not.toContain('private reason')
    expect(wrapper.text()).not.toContain('private.invalid')
  })

  it('reveals additional targets and opens the affected health report without losing another report', async () => {
    mocks.fetchService.mockResolvedValueOnce({
      ...healthyWebService,
      id: 1,
      backends: Array.from({ length: 4 }, (_, index) => ({ url: `https://nas-${index}.example.com` })),
      options: { health_check: { interval_seconds: 10, timeout_seconds: 2, path: '/health' } },
      health: {
        healthy: 3,
        unhealthy: 1,
        agent_id: 'local',
        targets: [
          { backend: 0, state: 'healthy', last_failure: '0001-01-01T00:00:00Z' },
          { backend: 3, state: 'unhealthy', isolated: true, reason: 'unexpected_status', status_code: 503 }
        ]
      }
    })
    const wrapper = mountPage()
    await flushPromises()
    const list = wrapper.get('[data-testid="topology-backend-node"]')
    expect(list.get('[data-testid="topology-backend-item"]').text()).toContain('nas-3')
    expect(list.text()).toContain('HTTP 503')
    expect(list.text()).not.toContain('nas-2')
    await list.get('.svc-topo__more').trigger('click')
    expect(list.text()).toContain('nas-2')
    await list.get('.svc-topo__more').trigger('click')
    expect(list.text()).not.toContain('nas-2')
    expect(list.text()).toContain('nas-3')

    const monitoring = wrapper.get('[data-testid="service-monitoring"]')
    const [affected, healthy] = monitoring.findAll('details')
    expect(affected.get('summary').text()).toContain('nas-3')
    expect(affected.get('summary').text()).toContain('#4')
    expect(healthy.get('summary').text()).toContain('nas-0')
    healthy.element.open = true
    expect(affected.element.open).toBe(false)
    expect(wrapper.get('[data-testid="health-access-detail"]').text()).toBe('https://nas-3.example.com 返回 HTTP 503。')
    expect(wrapper.find('[data-testid="health-edit-backend"]').exists()).toBe(true)
    expect(monitoring.get('[data-testid="monitoring-counts"]').text()).toBe('异常 1 · 正常 3')
    await monitoring.get('[data-testid="monitoring-policy-toggle"]').trigger('click')
    expect(monitoring.get('.monitoring__summary').isVisible()).toBe(true)
    expect(monitoring.get('.monitoring__summary').text()).toContain('/health')
    await wrapper.get('[data-testid="health-attention-backend-health"] button').trigger('click')
    expect(affected.element.open).toBe(true)
    expect(healthy.element.open).toBe(true)
    expect(document.activeElement).toBe(affected.get('summary').element)
    expect(document.activeElement.textContent).toContain('503')
    expect(monitoring.text()).not.toMatch(/Invalid Date|0001|undefined/)
    expect(mocks.diagnoseService).not.toHaveBeenCalled()
  })

  it('does not report a disabled service as healthy or load overview-only data on settings', async () => {
    route.query = { tab: 'settings' }
    mocks.fetchService.mockResolvedValueOnce({ ...healthyWebService, id: 1, enabled: false, status: 'disabled' })
    const wrapper = mountPage()
    await flushPromises()
    expect(mocks.fetchAlertChannels).not.toHaveBeenCalled()
    expect(mocks.fetchTrafficSummary).not.toHaveBeenCalled()
    await openTab(wrapper, 0)
    expect(wrapper.get('[data-testid="service-health-strip"]').text()).not.toContain('运行正常')
    expect(mocks.fetchAlertChannels).toHaveBeenCalledOnce()
  })

  it('keeps a healthy overview to its conclusion, path and one line per remaining section', async () => {
    mocks.fetchService.mockResolvedValueOnce({
      ...healthyWebService,
      id: 1,
      options: { health_check: { interval_seconds: 10, path: '/health' } },
      health: { healthy: 1, unhealthy: 0, agent_id: 'local', targets: [{ backend: 0, state: 'healthy', status_code: 200 }] }
    })
    const wrapper = mountPage()
    await flushPromises()
    const strip = wrapper.get('[data-testid="service-health-strip"]')
    expect(strip.findAll('button')).toHaveLength(1)
    expect(strip.get('button').attributes('data-testid')).toBe('health-tile-traffic')
    const report = wrapper.get('[data-testid="service-monitoring"] details')
    expect(wrapper.get('[data-testid="monitoring-counts"]').text()).toBe('正常 1')
    expect(report.element.parentElement.style.display).toBe('none')
    await wrapper.get('[data-testid="monitoring-policy-toggle"]').trigger('click')
    expect(report.element.parentElement.style.display).toBe('')
  })

  it('warns about an expiring certificate in the conclusion and links it', async () => {
    mocks.fetchService.mockResolvedValueOnce({
      ...healthyWebService,
      id: 1,
      certificate: { state: 'ready', domain: 'emby.example.com', not_after: new Date(Date.now() + 5.5 * 86_400_000).toISOString() }
    })
    const wrapper = mountPage()
    await flushPromises()
    const strip = wrapper.get('[data-testid="service-health-strip"]')
    expect(strip.get('[data-testid="overview-cert-notice"]').text()).toContain('5 天后到期')
    expect(strip.get('[data-testid="overview-open-certificate"]').attributes('href')).toContain('/certs')
    expect(wrapper.findAll('[data-testid="overview-open-certificate"]')).toHaveLength(1)
  })

  it('leaves no traffic tile when statistics are off', async () => {
    mocks.fetchSystemInfo.mockResolvedValue({ traffic_stats_enabled: false })
    const wrapper = mountPage()
    await flushPromises()
    expect(wrapper.find('[data-testid="health-tile-traffic"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="health-tile-access"]').exists()).toBe(true)
  })

  // Every state keeps the fix of its headline when the certificate is about to expire.
  const pendingNode = [{ agent_id: 'local', name: 'Local Master', roles: ['entry'], state: 'pending', online: true, applied_revision: 2, required_revision: 3 }]
  const healthPolicy = { options: { health_check: { interval_seconds: 10, path: '/health' } } }
  it.each([
    ['an unhealthy backend', '后端返回 HTTP 503', ['[data-testid="health-attention-backend-health"] button', '[data-testid="health-edit-backend"]'], {
      ...healthPolicy,
      health: { healthy: 0, unhealthy: 1, agent_id: 'local', targets: [{ backend: 0, state: 'unhealthy', reason: 'unexpected_status', status_code: 503 }] }
    }],
    ['a failed backend connection', '后端连接失败', ['[data-testid="health-attention-probe"] button'], {
      checks: [{ kind: 'probe', agent_id: 'local', target: 'http://127.0.0.1:8096', status: 'failed', message: 'connection refused' }]
    }],
    ['an unconfirmed backend', '后端状态待确认', ['[data-testid="health-attention-backend-health"] button'], {
      ...healthPolicy,
      health: { healthy: 0, unhealthy: 0, unknown: 1, agent_id: 'local', targets: [{ backend: 0, state: 'unknown' }] }
    }],
    ['an unverified service', '配置已同步', ['[data-testid="health-attention-verify"] button'], { client_check: null }],
    ['a node still syncing', '等待节点同步', ['[data-testid="health-sync-progress"]'], { status: 'pending', nodes: pendingNode }]
  ])('offers both fixes for %s with an expiring certificate', async (_, title, selectors, override) => {
    const service = { ...healthyWebService, id: 1, ...override }
    mocks.fetchService.mockResolvedValueOnce(service)
    const wrapper = mountPage()
    await flushPromises()
    const strip = wrapper.get('[data-testid="service-health-strip"]')
    const actions = () => strip.findAll('.svc-overview__actions button, .svc-overview__actions a').map(item => item.text())
    expect(strip.get('h2').text()).toContain(title)
    const usual = actions()
    expect(usual.length).toBeGreaterThan(0)

    queryClients.at(-1).setQueryData(['service', '1'], {
      ...service,
      certificate: { ...service.certificate, not_after: new Date(Date.now() + 5.5 * 86_400_000).toISOString() }
    })
    await flushPromises()
    expect(strip.get('h2').text()).toContain(title)
    for (const selector of selectors) expect(strip.find(selector).exists()).toBe(true)
    expect(actions().filter(label => label !== '处理证书')).toEqual(usual)
    expect(strip.get('[data-testid="overview-cert-notice"]').text()).toContain('5 天后到期')
    expect(strip.get('[data-testid="overview-open-certificate"]').attributes('href')).toContain('/certs')
    // One certificate link on the whole overview, details included.
    expect(wrapper.findAll('[data-testid="overview-open-certificate"]')).toHaveLength(1)
    expect(wrapper.find('[data-testid="overview-cert-status"]').exists()).toBe(false)
  })

  const failedEntry = { ...baseWebService.nodes[0], state: 'failed', message: 'bind: address already in use' }
  it.each([
    ['replace', '入口切换失败', { mode: 'replace', old_entry_serving: false }, {}, false],
    ['parallel, old entry stopped', '入口切换失败', { old_entry_serving: false }, {}, false],
    ['parallel, old entry serving', '新配置未生效', {}, {}, true],
    ['parallel, new entry rejected', '新配置未生效', {}, { nodes: [failedEntry, baseWebService.nodes[1]] }, true]
  ])('explains a failed cutover and retries it (%s)', async (_, title, cutover, override, cancellable) => {
    mocks.fetchService.mockResolvedValue({
      ...baseWebService,
      ...override,
      status: 'degraded',
      status_reason: 'cutover incomplete',
      cutover: { ...baseWebService.cutover, new_entry_ready: false, awaiting_completion: false, last_error: 'bind: address already in use', ...cutover }
    })
    const wrapper = mountPage()
    await flushPromises()
    const strip = wrapper.get('[data-testid="service-health-strip"]')
    expect(strip.get('h2').text()).toBe(title)
    expect(strip.get('[data-testid="health-access-detail"]').text()).toContain(cancellable ? '旧入口仍在服务' : '重试')
    expect(strip.get('[data-testid="overview-cutover-error"]').text()).toBe('bind: address already in use')
    expect(strip.find('[data-testid="cutover-cancel-btn"]').exists()).toBe(cancellable)
    expect(strip.find('[data-testid="cutover-complete-btn"]').exists()).toBe(false)

    // Unfolding the other notices does not add a second retry.
    await strip.get('[data-testid="overview-more-issues"]').trigger('click')
    expect(strip.findAll('button').filter(button => button.text() === '重试')).toHaveLength(1)

    const retry = strip.get('[data-testid="cutover-retry-btn"]')
    expect(retry.element.disabled).toBe(false)
    await retry.trigger('click')
    await flushPromises()
    expect(mocks.retryService).toHaveBeenCalledWith(1, expect.any(Object))
    expect(mocks.cancelServiceCutover).not.toHaveBeenCalled()
  })

  it('leaves actions the overview shows out of the page menu and keeps them on other tabs', async () => {
    const menuItems = async (wrapper) => {
      const trigger = wrapper.get('[data-testid="detail-more-menu"] .base-menu__trigger')
      await trigger.trigger('click')
      await nextTick()
      const ids = [...document.body.querySelectorAll('[data-menu-item]')].map(item => item.dataset.menuItem)
      await trigger.trigger('click')
      await nextTick()
      return ids
    }
    // Waiting for a node: a retry is possible, but only the menu offers it.
    const waiting = { ...healthyWebService, id: 1, status: 'pending', nodes: pendingNode }
    mocks.fetchService.mockResolvedValueOnce(waiting)
    const wrapper = mountPage()
    await flushPromises()
    expect(wrapper.find('[data-testid="overview-alerts-link"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="overview-diagnostics-shortcut"]').exists()).toBe(true)
    expect(await menuItems(wrapper)).toEqual(['clone', 'retry', 'ai', 'toggle-enabled', 'delete'])

    queryClients.at(-1).setQueryData(['service', '1'], { ...healthyWebService, id: 1, status: 'failed', status_reason: 'bind failed' })
    await flushPromises()
    expect(wrapper.find('[data-testid="overview-retry-btn"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="overview-open-diagnostics"]').exists()).toBe(true)
    expect(await menuItems(wrapper)).toEqual(['clone', 'ai', 'toggle-enabled', 'delete'])

    for (const index of [1, 2, 3, 4]) {
      await openTab(wrapper, index)
      expect(await menuItems(wrapper)).toEqual(['clone', 'retry', 'diagnose', 'alerts', 'ai', 'toggle-enabled', 'delete'])
    }
    await openTab(wrapper, 0)
    expect(await menuItems(wrapper)).toEqual(['clone', 'ai', 'toggle-enabled', 'delete'])
  })

  it('runs diagnostics from the more menu', async () => {
    const wrapper = mountPage()
    await flushPromises()
    await openTab(wrapper, 2)
    await wrapper.get('[data-testid="detail-more-menu"] .base-menu__trigger').trigger('click')
    await nextTick()
    const diagnose = [...document.body.querySelectorAll('[role="menuitem"]')].find((item) => item.textContent.includes('诊断'))
    expect(diagnose).toBeTruthy()
    diagnose.click()
    await flushPromises()
    await nextTick()
    expect(route.query.tab).toBe('diagnostics')
    expect(mocks.diagnoseService).toHaveBeenCalledWith(1)
  })

  it('renders all 5 tabs, edit/clone drawers, delete modal, and error state in en-US with zero leaked Chinese', async () => {
    setLocale('en-US', { persist: false })
    const wrapper = mountPage()
    await flushPromises()
    await nextTick()
    expect(collectLeakedChinese(wrapper.element)).toEqual([])

    const tabs = wrapper.findAll('[role="tab"]')
    expect(tabs).toHaveLength(5)
    for (let index = 0; index < tabs.length; index += 1) {
      await openTab(wrapper, index)
      if (index === 2) {
        await wrapper.get('[data-testid="detail-more-menu"] .base-menu__trigger').trigger('click')
        await nextTick()
        expect(document.body.querySelector('[data-menu-item="ai"]').textContent).toContain('Ask AI / MCP')
        expect(collectLeakedChinese(document.body)).toEqual([])
        await wrapper.get('[data-testid="detail-more-menu"] .base-menu__trigger').trigger('click')
      }
      if (index === 3) {
        expect(wrapper.get('[data-testid="client-check-badge"]').text()).toContain('Config changed (re-verify)')
        expect(wrapper.get('[data-testid="overview-node-local"]').text()).toContain('Previous Entry')
        expect(wrapper.get('[data-testid="overview-node-local"]').text()).toContain('Relay')
        expect(wrapper.get('[data-testid="overview-check-path"]').text()).toContain('Forwarding Path')
        expect(wrapper.get('[data-testid="overview-check-cutover"]').text()).toContain('Entry Cutover')
        await wrapper.get('[data-testid="diagnostics-resources-section"] .workbench-section__trigger').trigger('click')
        await wrapper.get('[data-testid="diagnostic-run-btn"]').trigger('click')
        await flushPromises()
        await nextTick()
        expect(wrapper.get('[data-testid="diagnostic-backend-quality"]').text()).toBe('Excellent')
      }
      expect(collectLeakedChinese(wrapper.element)).toEqual([])
    }

    // Open Edit Workbench Drawer in en-US
    await openTab(wrapper, 0)
    await wrapper.get('[data-testid="detail-edit-btn"]').trigger('click')
    await flushPromises()
    await nextTick()
    expect(collectLeakedChinese(document.body)).toEqual([])

    // Close edit drawer then open Clone Workbench Drawer in en-US
    let closeBtn = document.body.querySelector('[data-testid="service-workbench-drawer"] .base-drawer__close')
    closeBtn?.click()
    await flushPromises()
    await nextTick()

    await wrapper.get('[data-testid="detail-more-menu"] .base-menu__trigger').trigger('click')
    await nextTick()
    const cloneItem = [...document.body.querySelectorAll('[role="menuitem"]')].find((item) => item.textContent.includes('Duplicate'))
    expect(cloneItem).toBeTruthy()
    cloneItem.click()
    await flushPromises()
    await nextTick()
    expect(collectLeakedChinese(document.body)).toEqual([])

    closeBtn = document.body.querySelector('[data-testid="service-workbench-drawer"] .base-drawer__close')
    closeBtn?.click()
    await flushPromises()
    await nextTick()

    await openTab(wrapper, 1)
    // Verify unsaved settings leave confirmation dialog has zero leaked Chinese in en-US
    await wrapper.get('[data-testid="editor-service-name-input"] input').setValue('Jellyfin Unsaved')
    await nextTick()
    await wrapper.findAll('[role="tab"]')[0].trigger('click')
    await nextTick()
    expect(document.body.querySelector('[data-test="detail-settings-leave-dialog"]')).not.toBeNull()
    expect(collectLeakedChinese(document.body)).toEqual([])
    document.body.querySelector('[data-test="confirm-dialog-cancel"]').click()
    await flushPromises()
    await nextTick()

    await wrapper.get('[data-testid="detail-delete-btn"]').trigger('click')
    await nextTick()
    expect(collectLeakedChinese(document.body)).toEqual([])
    wrapper.unmount()
    mounted.pop()

    // Error state in en-US
    mocks.fetchService.mockRejectedValueOnce(Object.assign(new Error('not found'), { status: 404 }))
    const errWrapper = mountPage()
    await flushPromises()
    await nextTick()
    expect(collectLeakedChinese(errWrapper.element)).toEqual([])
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

  it('clears stale settings submit errors when leaving settings tab or switching serviceId', async () => {
    route.query = { tab: 'settings' }
    mocks.patchService.mockRejectedValueOnce(new Error('backend validation boom'))
    const wrapper = mountPage()
    await flushPromises()
    await nextTick()

    await wrapper.get('[data-testid="editor-service-name-input"] input').setValue('Bad Name')
    await nextTick()
    await wrapper.get('[data-testid="editor-save-btn"]').trigger('click')
    await flushPromises()
    expect(document.body.querySelector('[data-testid="confirm-save-btn"]')).toBeNull()
    await nextTick()
    expect(wrapper.text()).toContain('backend validation boom')

    // Leaving settings tab (confirming discard) clears previous submit error
    await wrapper.findAll('[role="tab"]')[0].trigger('click')
    await nextTick()
    document.body.querySelector('[data-test="confirm-dialog-confirm"]').click()
    await flushPromises()
    await nextTick()

    await openTab(wrapper, 1)
    expect(wrapper.text()).not.toContain('backend validation boom')

    // Switching serviceId also clears previous submit error
    mocks.patchService.mockRejectedValueOnce(new Error('service 1 error'))
    await wrapper.get('[data-testid="editor-service-name-input"] input').setValue('Another Name')
    await nextTick()
    await wrapper.get('[data-testid="editor-save-btn"]').trigger('click')
    await flushPromises()
    expect(document.body.querySelector('[data-testid="confirm-save-btn"]')).toBeNull()
    await nextTick()
    expect(wrapper.text()).toContain('service 1 error')

    mocks.fetchService.mockResolvedValueOnce(healthyWebService)
    route.params = { id: '3' }
    await flushPromises()
    await nextTick()
    expect(wrapper.text()).not.toContain('service 1 error')
  })

  it('withholds overview healthy badge when active service has pending certificate or unhealthy node', async () => {
    // Active service with pending/issuing certificate
    mocks.fetchService.mockResolvedValueOnce({
      ...healthyWebService,
      id: 11,
      certificate: { state: 'issuing', domain: 'emby.example.com' }
    })
    route.params = { id: '11' }
    const certPendingWrapper = mountPage()
    await flushPromises()
    await nextTick()
    expect(certPendingWrapper.find('[data-testid="overview-healthy-badge"]').exists()).toBe(false)
    certPendingWrapper.unmount()
    mounted.pop()

    // Active service with an offline/failed node
    mocks.fetchService.mockResolvedValueOnce({
      ...healthyWebService,
      id: 12,
      nodes: [
        { agent_id: 'local', name: 'Local Master', roles: ['entry'], state: 'offline', applied_revision: 3, required_revision: 3, online: false }
      ]
    })
    route.params = { id: '12' }
    const offlineNodeWrapper = mountPage()
    await flushPromises()
    await nextTick()
    expect(offlineNodeWrapper.find('[data-testid="overview-healthy-badge"]').exists()).toBe(false)
  })

  it('forwards diagnostic remediation target_field into ServiceWorkbenchDrawer and focuses the field', async () => {
    mocks.fetchService.mockResolvedValueOnce({
      ...healthyWebService,
      id: 14,
      status: 'degraded',
      remediations: [
        {
          id: 'edit_backends',
          action: 'edit_service',
          priority: 'primary',
          title: 'Check backend address',
          description: 'Verify that the backend service is running.',
          target_field: 'backends'
        }
      ]
    })
    route.params = { id: '14' }
    route.query = { tab: 'diagnostics' }
    const wrapper = mountPage()
    await flushPromises()
    await nextTick()

    await wrapper.get('[data-testid="diagnostic-remediation-btn-edit_backends"]').trigger('click')
    await flushPromises()
    await nextTick()
    await nextTick()
    await flushPromises()
    await nextTick()

    expect(document.body.querySelector('[data-testid="service-workbench-drawer"]')).not.toBeNull()
    const backendInput = document.body.querySelector('[data-testid="web-backend-url-0"] input')
    expect(backendInput).not.toBeNull()
    expect(document.activeElement).toBe(backendInput)
  })

  it('renders interactive forwarding topology with public entry, cert status, transport, parallel cutover, and abnormal stage highlights', async () => {
    mocks.fetchService.mockResolvedValueOnce({
      ...baseWebService,
      id: 15,
      status: 'degraded',
      certificate: { state: 'error', domain: 'jf.example.com', last_error: 'DNS-01 failed' },
      path: { requested: 'relay', mode: 'relay', transport_mode: 'quic', observed_rtt_ms: 42, summary: 'edge-1 -> relay -> local', determined: true },
      health: {
        healthy: 0,
        unhealthy: 1,
        unknown: 0,
        targets: [{ backend: 0, state: 'unhealthy', status_code: 502, reason: 'unexpected_status' }]
      },
      nodes: [
        { agent_id: 'edge-1', name: 'Edge HK', roles: ['entry'], state: 'offline', online: false },
        { agent_id: 'local', name: 'Local Master', roles: ['relay'], state: 'applied', online: true }
      ]
    })
    route.params = { id: '15' }
    const wrapper = mountPage()
    await flushPromises()
    await nextTick()

    const topo = wrapper.get('[data-testid="service-topology-diagram"]')
    const pubEntry = topo.get('[data-testid="topology-public-entry"]')
    expect(pubEntry.text()).toContain('jf.example.com')
    expect(pubEntry.text()).toContain('HTTPS')
    expect(pubEntry.attributes('data-state')).toBe('danger')
    expect(pubEntry.get('[data-testid="topology-action-cert"]').attributes('href')).toContain('/certs')

    const entryNode = topo.get('[data-testid="topology-entry-node"]')
    expect(entryNode.attributes('data-state')).toBe('danger')
    expect(entryNode.text()).toContain('Edge HK')

    expect(topo.get('[data-testid="topology-retiring-node"]').text()).toContain('并行切换')
    expect(topo.get('[data-testid="overview-transport-badge"]').text()).toContain('QUIC')
    // The backend is failing, so an earlier probe latency is left out.
    expect(topo.find('[data-testid="overview-rtt-badge"]').exists()).toBe(false)

    const backendNode = topo.get('[data-testid="topology-backend-node"]')
    expect(backendNode.attributes('data-state')).toBe('danger')
    expect(backendNode.get('[data-testid="topology-backend-item"]').attributes('data-health')).toBe('unhealthy')
    expect(backendNode.text()).toContain('HTTP 502')
    expect(backendNode.find('[data-testid="topology-action-diagnose"]').exists()).toBe(true)
    expect(backendNode.find('[data-testid="topology-action-logs"]').exists()).toBe(true)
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

  it('removes pastel diagonal gradient washes from ServiceHealthStrip in v8 precision mode', () => {
    const stripCss = readFileSync(
      resolve(import.meta.dirname, '../../components/service/detail/ServiceHealthStrip.vue'),
      'utf8'
    ).match(/<style[^>]*>([\s\S]*?)<\/style>/)?.[1] || ''
    const stripRule = stripCss.match(/\.svc-strip\s*\{([^}]*)\}/)?.[1] || ''
    expect(stripRule).toContain('background: var(--color-bg-surface)')
    expect(stripRule).not.toContain('linear-gradient')
  })
})
