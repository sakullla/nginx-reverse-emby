import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import { nextTick, reactive, ref } from 'vue'
import ServiceDetailPage from './ServiceDetailPage.vue'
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

const mocks = vi.hoisted(() => ({
  routerReplace: vi.fn((loc) => {
    if (loc && typeof loc === 'object' && 'query' in loc) {
      route.query = { ...(loc.query || {}) }
    }
  }),
  routerPush: vi.fn(),
  fetchService: vi.fn(),
  fetchAllServices: vi.fn(),
  fetchAgents: vi.fn(),
  fetchAllRelayListeners: vi.fn(),
  fetchEgressProfiles: vi.fn(),
  fetchSystemInfo: vi.fn(),
  fetchTrafficSummary: vi.fn(),
  fetchTrafficTrend: vi.fn(),
  fetchAgentAccessLogs: vi.fn(),
  patchService: vi.fn(),
  updateService: vi.fn(),
  retryService: vi.fn(),
  completeServiceCutover: vi.fn(),
  cancelServiceCutover: vi.fn(),
  deleteService: vi.fn(),
  diagnoseService: vi.fn(),
  fetchAgentTask: vi.fn()
}))

vi.mock('vue-router', () => ({
  useRoute: () => route,
  useRouter: () => ({
    replace: mocks.routerReplace,
    push: mocks.routerPush,
    resolve: (to) => ({ href: typeof to === 'string' ? to : (to?.path || '/services') })
  }),
  RouterLink: {
    props: ['to'],
    template: '<a :href="typeof to === \'string\' ? to : (to?.path || to?.name || \'\')"><slot /></a>'
  }
}))

vi.mock('../../api', () => ({
  fetchService: (...args) => mocks.fetchService(...args),
  fetchAllServices: (...args) => mocks.fetchAllServices(...args),
  fetchAgents: (...args) => mocks.fetchAgents(...args),
  fetchAllRelayListeners: (...args) => mocks.fetchAllRelayListeners(...args),
  fetchEgressProfiles: (...args) => mocks.fetchEgressProfiles(...args),
  fetchSystemInfo: (...args) => mocks.fetchSystemInfo(...args),
  fetchTrafficSummary: (...args) => mocks.fetchTrafficSummary(...args),
  fetchTrafficTrend: (...args) => mocks.fetchTrafficTrend(...args),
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

const agentsFixture = [
  { id: 'local', name: 'Local Master', status: 'online', config_blocked: '' },
  { id: 'edge-1', name: 'Edge HK', status: 'online', config_blocked: '' },
  { id: 'edge-old', name: 'Edge Legacy', status: 'online', config_blocked: 'needs_upgrade' }
]

// Realistic backend RelayListener shape (without managed_by_service_id or referenced_by_services)
const relayListenersFixture = [
  { id: 1, name: 'svc-1-relay', agent_id: 'local', listen_port: 40001, public_host: 'local.example.com' },
  { id: 2, name: 'shared-relay', agent_id: 'edge-1', listen_port: 40002, public_host: 'hk.example.com' }
]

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
  template: '<a :href="typeof to === \'string\' ? to : (to?.path || to?.name || \'\')"><slot /></a>'
}

const mounted = []
const queryClients = []

function mountPage() {
  const queryClient = new QueryClient({
    defaultOptions: {
      queries: { retry: false, staleTime: 0 },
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

beforeEach(() => {
  setLocale('zh-CN', { persist: false })
  route.params = { id: '1' }
  route.query = {}
  vi.clearAllMocks()
  mocks.fetchService.mockResolvedValue(baseWebService)
  mocks.fetchAllServices.mockResolvedValue([baseWebService, peerSharedService])
  mocks.fetchAgents.mockResolvedValue(agentsFixture)
  mocks.fetchAllRelayListeners.mockResolvedValue(relayListenersFixture)
  mocks.fetchEgressProfiles.mockResolvedValue([{ id: 7, name: 'HK Residential' }])
  mocks.fetchSystemInfo.mockResolvedValue({ traffic_stats_enabled: true })
  mocks.fetchTrafficSummary.mockResolvedValue({
    used_bytes: 20480,
    policy: { direction: 'both' },
    services: [{ scope_type: 'service', scope_id: '1', rx_bytes: 4096, tx_bytes: 6144, accounted_bytes: 10240 }]
  })
  mocks.fetchTrafficTrend.mockResolvedValue([
    { bucket_start: '2026-12-15T00:00:00Z', rx_bytes: 2048, tx_bytes: 2048, accounted_bytes: 4096 }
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

  it('shows four tabs and a header with type, status, copyable address, enable switch, edit and more menu', async () => {
    const wrapper = mountPage()
    await flushPromises()
    await nextTick()

    const tabs = wrapper.findAll('[role="tab"]')
    expect(tabs.map((tab) => tab.text())).toEqual(['概览', '设置', '流量与日志', '诊断'])

    expect(wrapper.text()).toContain('Jellyfin Cinema')
    expect(wrapper.find('[data-testid="detail-status"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="detail-entry-copy"]').text()).toContain('https://jf.example.com')
    expect(wrapper.get('[data-testid="detail-open-entry"]').attributes('href')).toBe('https://jf.example.com')
    expect(wrapper.get('[data-testid="detail-enable-switch"]').text()).toContain('已启用')
    expect(wrapper.find('[data-testid="detail-more-menu"] .base-menu__trigger').exists()).toBe(true)

    await wrapper.get('[data-testid="detail-edit-btn"]').trigger('click')
    await flushPromises()
    expect(route.query.tab).toBe('settings')
    expect(wrapper.find('[data-testid="service-settings-editor"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="detail-edit-btn"]').exists()).toBe(false)
  })

  it('maps bookmarks of the former tabs to the merged tabs', async () => {
    for (const [legacy, expected] of [['traffic', 'service-activity-tab'], ['logs', 'service-activity-tab'], ['resources', 'service-diagnostics-panel']]) {
      route.query = { tab: legacy }
      const wrapper = mountPage()
      await flushPromises()
      await nextTick()
      expect(wrapper.find(`[data-testid="${expected}"]`).exists(), legacy).toBe(true)
      wrapper.unmount()
      mounted.pop()
    }
  })

  it('renders Overview with the most important notice, access card, key information, topology and recent traffic', async () => {
    const wrapper = mountPage()
    await flushPromises()
    await nextTick()

    // Parallel cutover is the only notice and offers complete/cancel
    expect(wrapper.find('[data-testid="overview-cutover-banner"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="overview-more-issues"]').exists()).toBe(false)
    await wrapper.get('[data-testid="cutover-complete-btn"]').trigger('click')
    await flushPromises()
    expect(mocks.completeServiceCutover).toHaveBeenCalledWith(1, expect.any(Object))
    await wrapper.get('[data-testid="cutover-cancel-btn"]').trigger('click')
    await flushPromises()
    expect(mocks.cancelServiceCutover).toHaveBeenCalledWith(1, expect.any(Object))

    // Access card: address, reachability, how to verify
    const access = wrapper.get('[data-testid="overview-access-card"]')
    expect(access.text()).toContain('https://jf.example.com')
    expect(access.find('[data-testid="overview-reachability"]').exists()).toBe(true)
    expect(access.get('[data-testid="overview-verify-command"]').isVisible()).toBe(false)
    await access.get('[data-testid="overview-verify-toggle"]').trigger('click')
    expect(access.get('[data-testid="overview-verify-command"]').isVisible()).toBe(true)
    expect(wrapper.get('[data-testid="overview-verify-command"]').text()).toContain('curl -I https://jf.example.com')

    expect(wrapper.find('[data-testid="overview-summary-card"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="service-topology-diagram"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="topology-retiring-node"]').exists()).toBe(true)

    // Recent traffic links to the activity tab
    expect(mocks.fetchTrafficTrend).toHaveBeenCalledWith('edge-1', expect.objectContaining({ scope_type: 'service', scope_id: '1' }))
    expect(wrapper.find('[data-testid="overview-traffic"]').exists()).toBe(true)
    await wrapper.get('[data-testid="overview-traffic-more"]').trigger('click')
    await flushPromises()
    expect(route.query.tab).toBe('activity')

    route.query = {}
    await flushPromises()
    // Links to logs & notifications filtered by service_id
    expect(wrapper.get('[data-testid="overview-logs-link"]').attributes('href')).toContain('/logs')
    expect(wrapper.get('[data-testid="overview-alerts-link"]').attributes('href')).toContain('/notifications')
  })

  it('shows one prioritized notice at a time: needs upgrade first, deleting with retry', async () => {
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
    expect(deletingWrapper.text()).toContain('shared listener is used by other services')
    expect(deletingWrapper.find('[data-testid="detail-enable-switch"]').exists()).toBe(false)
    await deletingWrapper.get('[data-testid="overview-deleting-retry"]').trigger('click')
    await flushPromises()
    expect(mocks.retryService).toHaveBeenCalledWith(1, expect.any(Object))
  })

  it('embeds ServiceSettingsEditor in settings tab and uses PATCH for metadata-only renames', async () => {
    route.query = { tab: 'settings' }
    const wrapper = mountPage()
    await flushPromises()
    await nextTick()

    expect(wrapper.find('[data-testid="service-settings-editor"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="detail-danger-zone"]').exists()).toBe(true)
    const nameInput = wrapper.get('[data-testid="editor-service-name-input"] input')
    await nameInput.setValue('Jellyfin Renamed')
    await nextTick()

    await wrapper.get('[data-testid="editor-review-diff-btn"]').trigger('click')
    await nextTick()
    const confirmBtn = document.body.querySelector('[data-testid="confirm-diff-save"]')
    expect(confirmBtn).not.toBeNull()
    confirmBtn.click()
    await flushPromises()

    expect(mocks.patchService).toHaveBeenCalledWith(
      1,
      expect.objectContaining({ name: 'Jellyfin Renamed' }),
      expect.any(Object)
    )
    expect(mocks.updateService).not.toHaveBeenCalled()
  })

  it('combines traffic and logs in one tab and keeps diagnostics, checks, client confirmation and resources together', async () => {
    const wrapper = mountPage()
    await flushPromises()
    await nextTick()

    // Traffic & logs
    await openTab(wrapper, 2)
    expect(wrapper.find('[data-testid="service-traffic-tab"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="service-traffic-accounted"]').text()).toContain('10.0 KiB')
    expect(wrapper.find('[data-testid="service-logs-tab"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="logs-panel-access"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="detail-open-full-logs"]').attributes('href')).toContain('/logs')
    expect(mocks.fetchAgentAccessLogs).toHaveBeenCalledWith('edge-1', expect.objectContaining({ service_id: '1' }))

    await wrapper.get('[data-testid="access-filter-agent"] .base-select__trigger').trigger('click')
    await nextTick()
    const localOption = document.body.querySelector('.base-select__option[data-value="local"]')
    expect(localOption).not.toBeNull()
    localOption.click()
    await flushPromises()
    await nextTick()
    expect(mocks.fetchAgentAccessLogs).toHaveBeenCalledWith('local', expect.objectContaining({ service_id: '1' }))

    // Diagnostics
    await openTab(wrapper, 3)
    await wrapper.get('[data-testid="diagnostic-run-btn"]').trigger('click')
    await flushPromises()
    await nextTick()
    expect(mocks.diagnoseService).toHaveBeenCalledWith(1)
    expect(wrapper.find('[data-testid="diagnostic-conclusion"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="diagnostic-relay-paths"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="diagnostic-backend-quality"]').text()).toContain('极佳')

    // Checks with stale probes and node roles
    expect(wrapper.get('[data-testid="overview-check-probe"]').text()).toContain('已过期')
    expect(wrapper.get('[data-testid="overview-check-probe"]').text()).toContain('Local Master')
    expect(wrapper.get('[data-testid="overview-check-path"]').text()).toContain('路径判定')
    expect(wrapper.get('[data-testid="overview-check-cutover"]').text()).toContain('入口切换')
    expect(wrapper.get('[data-testid="overview-node-local"]').text()).toContain('Relay 中继')
    expect(wrapper.get('[data-testid="overview-node-local"]').text()).toContain('旧入口')

    // Stale client_check ({ confirmed: false, confirmed_at, stale: true })
    expect(wrapper.get('[data-testid="client-check-badge"]').text()).toContain('配置已变更（需复核）')
    expect(wrapper.find('[data-testid="client-check-stale"]').exists()).toBe(true)
    await wrapper.get('[data-testid="client-check-confirm-btn"]').trigger('click')
    await flushPromises()
    expect(mocks.patchService).toHaveBeenCalledWith(1, { client_check: { confirmed: true } }, expect.any(Object))

    // Related resources (shared listener referencing services)
    expect(wrapper.find('[data-testid="service-resources-tab"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="resources-relay-1"]').text()).toContain('svc-1-relay')
    expect(wrapper.get('[data-testid="resources-relay-1"]').text()).toContain('由本服务自动管理')
    expect(wrapper.find('[data-testid="resources-relay-refs-1"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="resources-relay-2"]').text()).toContain('shared-relay')
    expect(wrapper.get('[data-testid="resources-relay-2"]').text()).toContain('共享 / 自定义监听器')
    const sharedRefs = wrapper.get('[data-testid="resources-relay-refs-2"]')
    expect(sharedRefs.text()).toContain('Peer SSH Relay')
    expect(sharedRefs.find('a[href="/services/9"]').exists()).toBe(true)
    expect(wrapper.text()).toContain('HK Residential')
    expect(wrapper.text()).toContain('waf:default')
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
    expect(document.body.textContent).toContain('会保留的共享资源')
  })

  it('runs diagnostics from the more menu', async () => {
    const wrapper = mountPage()
    await flushPromises()
    await nextTick()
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

  it('renders all 4 tabs (including Diagnostics results) and delete modal in en-US with zero leaked Chinese', async () => {
    setLocale('en-US', { persist: false })
    const wrapper = mountPage()
    await flushPromises()
    await nextTick()
    expect(collectLeakedChinese(wrapper.element)).toEqual([])

    const tabs = wrapper.findAll('[role="tab"]')
    expect(tabs).toHaveLength(4)
    for (let index = 0; index < tabs.length; index += 1) {
      await openTab(wrapper, index)
      if (index === 3) {
        expect(wrapper.get('[data-testid="client-check-badge"]').text()).toContain('Config changed (re-verify)')
        expect(wrapper.get('[data-testid="overview-node-local"]').text()).toContain('Previous Entry')
        expect(wrapper.get('[data-testid="overview-node-local"]').text()).toContain('Relay')
        expect(wrapper.get('[data-testid="overview-check-path"]').text()).toContain('Path Selection')
        expect(wrapper.get('[data-testid="overview-check-cutover"]').text()).toContain('Entry Cutover')
        await wrapper.get('[data-testid="diagnostic-run-btn"]').trigger('click')
        await flushPromises()
        await nextTick()
        expect(wrapper.get('[data-testid="diagnostic-backend-quality"]').text()).toBe('Excellent')
      }
      expect(collectLeakedChinese(wrapper.element)).toEqual([])
    }

    await openTab(wrapper, 1)
    await wrapper.get('[data-testid="detail-delete-btn"]').trigger('click')
    await nextTick()
    expect(collectLeakedChinese(document.body)).toEqual([])
  })
})
