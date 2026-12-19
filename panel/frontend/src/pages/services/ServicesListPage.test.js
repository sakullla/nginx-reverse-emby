import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import { nextTick, reactive, ref } from 'vue'
import ServicesListPage from './ServicesListPage.vue'
import { messageStore } from '../../stores/messages.js'
import { setLocale } from '../../i18n'
import { collectLeakedChinese } from '../../test/zeroLeak'

vi.mock('../../context/useAuthState', () => ({
  useAuthState: () => ({ hasToken: ref(true) })
}))

const route = reactive({
  name: 'services',
  path: '/services',
  query: {},
  params: {}
})

const mocks = vi.hoisted(() => ({
  routerReplace: vi.fn((loc) => {
    if (loc && typeof loc === 'object' && 'query' in loc) {
      route.query = { ...(loc.query || {}) }
    }
  }),
  routerPush: vi.fn(() => Promise.resolve()),
  fetchServicesPage: vi.fn(),
  fetchAllServices: vi.fn(),
  fetchService: vi.fn(),
  fetchAgents: vi.fn(),
  fetchAllRelayListeners: vi.fn(),
  fetchEgressProfiles: vi.fn(),
  fetchHTTPBackendProviders: vi.fn(),
  fetchPluginCapabilitiesStatus: vi.fn(),
  fetchSystemInfo: vi.fn(),
  fetchTrafficSummary: vi.fn(),
  previewService: vi.fn(),
  createService: vi.fn(),
  updateService: vi.fn(),
  patchService: vi.fn(),
  retryService: vi.fn(),
  deleteService: vi.fn(),
  batchServices: vi.fn()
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
  fetchServicesPage: (...args) => mocks.fetchServicesPage(...args),
  fetchAllServices: (...args) => mocks.fetchAllServices(...args),
  fetchService: (...args) => mocks.fetchService(...args),
  fetchAgents: (...args) => mocks.fetchAgents(...args),
  fetchAllRelayListeners: (...args) => mocks.fetchAllRelayListeners(...args),
  fetchEgressProfiles: (...args) => mocks.fetchEgressProfiles(...args),
  fetchHTTPBackendProviders: (...args) => mocks.fetchHTTPBackendProviders(...args),
  fetchPluginCapabilitiesStatus: (...args) => mocks.fetchPluginCapabilitiesStatus(...args),
  fetchSystemInfo: (...args) => mocks.fetchSystemInfo(...args),
  fetchTrafficSummary: (...args) => mocks.fetchTrafficSummary(...args),
  previewService: (...args) => mocks.previewService(...args),
  createService: (...args) => mocks.createService(...args),
  updateService: (...args) => mocks.updateService(...args),
  patchService: (...args) => mocks.patchService(...args),
  retryService: (...args) => mocks.retryService(...args),
  deleteService: (...args) => mocks.deleteService(...args),
  batchServices: (...args) => mocks.batchServices(...args)
}))

const sampleAgents = [
  { id: 'local', name: 'Local Master', status: 'online', config_blocked: '' },
  { id: 'edge-1', name: 'Edge HK', status: 'online', config_blocked: '' },
  { id: 'edge-old', name: 'Edge Legacy', status: 'online', config_blocked: 'needs_upgrade' }
]

// Realistic backend RelayListener shape (does not include managed_by_service_id or referenced_by_services)
const sampleRelayListeners = [
  { id: 10, name: 'svc-1-relay', agent_id: 'local', listen_port: 40001, public_host: 'local.example.com' },
  { id: 20, name: 'shared-relay', agent_id: 'edge-1', listen_port: 40002, public_host: 'hk.example.com' }
]

const sampleServices = [
  {
    id: 1,
    kind: 'web',
    name: 'Emby Cinema',
    entry_agent_id: 'local',
    service_agent_id: 'local',
    enabled: true,
    status: 'active',
    status_reason: '',
    tags: ['media', 'emby', 'home'],
    entry: { frontend_url: 'https://emby.example.com' },
    backends: [{ url: 'http://127.0.0.1:8096' }],
    routing: { path_mode: 'relay', managed_listener_id: 10, relay_layers: [[10]] },
    path: { mode: 'relay', summary: 'local -> local', determined: true },
    certificate: { state: 'ready', domain: 'emby.example.com', not_after: '2027-06-01' },
    nodes: [{ agent_id: 'local', name: 'Local Master', roles: ['entry'], state: 'applied', online: true }]
  },
  {
    id: 2,
    kind: 'port',
    name: 'Minecraft Server',
    entry_agent_id: 'edge-1',
    enabled: true,
    status: 'pending',
    status_reason: 'waiting for node to apply',
    tags: ['game'],
    entry: { protocol: 'tcp', listen_host: '0.0.0.0', listen_port: 25565, listen_mode: 'tcp' },
    backends: [{ host: '10.0.0.20', port: 25565 }],
    routing: { path_mode: 'relay', relay_layers: [[20]] },
    path: { mode: 'relay', summary: 'edge-1 -> backend', determined: true },
    nodes: [{ agent_id: 'edge-1', name: 'Edge HK', roles: ['entry'], state: 'pending', online: true }]
  },
  {
    id: 3,
    kind: 'web',
    name: 'Legacy Node App',
    entry_agent_id: 'edge-old',
    enabled: true,
    status: 'blocked',
    status_reason: 'entry node needs an upgrade (needs_upgrade)',
    tags: ['legacy'],
    entry: { frontend_url: 'https://legacy.example.com' },
    backends: [{ url: 'http://10.0.0.50:8080' }],
    routing: { path_mode: 'direct' },
    path: { mode: 'direct', summary: 'edge-old -> backend', determined: true },
    nodes: [{ agent_id: 'edge-old', name: 'Edge Legacy', roles: ['entry'], state: 'blocked', blocked: 'needs_upgrade', online: true }]
  },
  {
    id: 4,
    kind: 'web',
    name: 'Broken Cert App',
    entry_agent_id: 'local',
    enabled: true,
    status: 'degraded',
    status_reason: 'certificate: ACME DNS challenge failed',
    tags: ['https'],
    entry: { frontend_url: 'https://broken.example.com' },
    backends: [{ url: 'http://127.0.0.1:3000' }],
    routing: { path_mode: 'direct' },
    path: { mode: 'direct', summary: 'local -> backend', determined: true },
    certificate: { state: 'error', domain: 'broken.example.com', last_error: 'ACME DNS challenge failed' },
    nodes: [{ agent_id: 'local', name: 'Local Master', roles: ['entry'], state: 'applied', online: true }]
  },
  {
    id: 5,
    kind: 'port',
    name: 'Failed SSH',
    entry_agent_id: 'edge-1',
    enabled: true,
    status: 'failed',
    status_reason: 'bind: address already in use',
    tags: ['ssh'],
    entry: { protocol: 'tcp', listen_host: '0.0.0.0', listen_port: 2222, listen_mode: 'tcp' },
    backends: [{ host: '10.0.0.22', port: 22 }],
    routing: { path_mode: 'direct' },
    path: { mode: 'direct', summary: 'edge-1 -> backend', determined: true },
    nodes: [{ agent_id: 'edge-1', name: 'Edge HK', roles: ['entry'], state: 'failed', message: 'bind: address already in use', online: true }]
  }
]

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
  const wrapper = mount(ServicesListPage, {
    attachTo: document.body,
    global: {
      plugins: [[VueQueryPlugin, { queryClient }]],
      components: { RouterLink: RouterLinkStub }
    }
  })
  mounted.push(wrapper)
  return wrapper
}

beforeEach(() => {
  localStorage.clear()
  sessionStorage.clear()
  setLocale('zh-CN', { persist: false })
  route.query = {}
  vi.clearAllMocks()
  mocks.fetchAgents.mockResolvedValue(sampleAgents)
  mocks.fetchAllRelayListeners.mockResolvedValue(sampleRelayListeners)
  mocks.fetchEgressProfiles.mockResolvedValue([])
  mocks.fetchHTTPBackendProviders.mockResolvedValue([])
  mocks.fetchPluginCapabilitiesStatus.mockResolvedValue({ capabilities: [] })
  mocks.fetchSystemInfo.mockResolvedValue({ traffic_stats_enabled: true })
  mocks.fetchTrafficSummary.mockImplementation(async (agentId) => {
    if (agentId === 'local') {
      return {
        used_bytes: 10240,
        services: [{ scope_type: 'service', scope_id: '1', rx_bytes: 1024, tx_bytes: 2048, accounted_bytes: 3072 }]
      }
    }
    return { used_bytes: 0, services: [] }
  })
  mocks.fetchServicesPage.mockResolvedValue({
    items: sampleServices,
    total: sampleServices.length,
    page: 1,
    page_size: 20,
    counts: { all: 5, web: 3, port: 2, attention: 3 }
  })
  mocks.fetchAllServices.mockResolvedValue([
    ...sampleServices,
    {
      id: 99,
      kind: 'port',
      name: 'Peer Using Shared Relay',
      entry_agent_id: 'edge-1',
      routing: { path_mode: 'relay', relay_layers: [[20]] }
    }
  ])
  mocks.fetchService.mockResolvedValue(sampleServices[0])
  mocks.previewService.mockResolvedValue({ valid: true, errors: [], plan: { path: { mode: 'direct' } } })
  mocks.createService.mockResolvedValue({ service: { ...sampleServices[0], id: 42 } })
  mocks.updateService.mockResolvedValue({ service: sampleServices[0] })
  mocks.patchService.mockResolvedValue({ service: sampleServices[0] })
  mocks.retryService.mockResolvedValue({ service: sampleServices[3] })
  mocks.deleteService.mockResolvedValue({ service: { ...sampleServices[0], status: 'deleting' } })
  mocks.batchServices.mockResolvedValue({ action: 'disable', items: [{ id: 1, ok: true }, { id: 2, ok: true }], succeeded: 2, failed: 0 })
})

afterEach(() => {
  while (mounted.length) mounted.pop().unmount()
  while (queryClients.length) queryClients.pop().clear()
  document.body.innerHTML = ''
  localStorage.clear()
  setLocale('zh-CN', { persist: false })
})

describe('ServicesListPage', () => {
  async function openFilters(wrapper) {
    if (!wrapper.find('[data-testid="filter-toolbar-panel"]').exists()) {
      await wrapper.get('[data-testid="filter-toolbar-trigger"]').trigger('click')
      await nextTick()
    }
  }

  async function chooseFilter(wrapper, testId, value) {
    await openFilters(wrapper)
    await wrapper.get(`[data-testid="${testId}"] .base-select__trigger`).trigger('click')
    await nextTick()
    const option = document.body.querySelector(`[data-testid="${testId}"] .base-select__option[data-value="${value}"]`)
    expect(option, `${testId}=${value}`).not.toBeNull()
    option.click()
    await flushPromises()
  }

  it('renders compact rows by default with type, address, backend, path, nodes, status, switch, edit, menu and at most two tags', async () => {
    const wrapper = mountPage()
    await flushPromises()
    await nextTick()

    expect(wrapper.find('[data-testid="services-data-table"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="services-cards-grid"]').exists()).toBe(false)

    expect(wrapper.get('[data-testid="service-row-1"]').text()).toContain('运行中')
    expect(wrapper.get('[data-testid="service-row-2"]').text()).toContain('待生效')
    expect(wrapper.get('[data-testid="service-row-3"]').text()).toContain('需升级')
    expect(wrapper.get('[data-testid="service-row-4"]').text()).toContain('部分生效')
    expect(wrapper.get('[data-testid="service-row-5"]').text()).toContain('失败')

    const row = wrapper.get('[data-testid="service-row-1"]')
    expect(row.text()).toContain('Emby Cinema')
    expect(row.text()).toContain('https://emby.example.com')
    expect(row.find('[data-testid="service-row-copy"]').exists()).toBe(true)
    expect(row.get('[data-testid="service-row-open"]').attributes('href')).toBe('https://emby.example.com')
    expect(row.get('[data-testid="service-row-backend"]').text()).toContain('http://127.0.0.1:8096')
    expect(row.text()).toContain('Relay')
    expect(row.text()).toContain('Local Master')
    expect(row.find('[role="switch"]').exists()).toBe(true)
    expect(row.find('[data-testid="service-row-edit"]').exists()).toBe(true)
    expect(row.find('.base-menu__trigger').exists()).toBe(true)
    expect(row.findAll('[data-testid="service-row-tag"]')).toHaveLength(2)
    expect(row.text()).toContain('+1')
    expect(row.find('[data-testid="service-row-cert"]').exists()).toBe(true)
    // Healthy rows render no inline attention strip
    expect(row.find('[data-testid="service-row-attention"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="service-row-2"]').find('[data-testid="service-row-attention"]').exists()).toBe(false)
    // Port services show their access mode label and listener
    expect(wrapper.get('[data-testid="service-row-2"]').text()).toContain('TCP 0.0.0.0:25565')

    expect(wrapper.find('[data-testid="services-upgrade-banner"]').exists()).toBe(true)
  })

  it('shows one-click attention filter pill when counts.attention > 0 and drives ?status=attention filtering', async () => {
    const wrapper = mountPage()
    await flushPromises()
    await nextTick()

    const pill = wrapper.get('[data-testid="services-attention-filter"]')
    expect(pill.text()).toContain('需关注 (3)')
    expect(pill.attributes('aria-pressed')).toBe('false')

    await pill.trigger('click')
    await flushPromises()
    expect(route.query.status).toBe('attention')
    expect(mocks.fetchServicesPage).toHaveBeenCalledWith(expect.objectContaining({ status: 'attention' }))
    expect(pill.attributes('aria-pressed')).toBe('true')
    expect(wrapper.get('[data-testid="filter-chip-status"]').text()).toContain('需关注')

    // Second click clears status=attention
    await pill.trigger('click')
    await flushPromises()
    expect(route.query.status).toBeUndefined()
    expect(pill.attributes('aria-pressed')).toBe('false')

    // Hidden when counts.attention === 0
    wrapper.unmount()
    mounted.pop()
    mocks.fetchServicesPage.mockResolvedValue({
      items: [sampleServices[0]],
      total: 1,
      page: 1,
      page_size: 20,
      counts: { all: 1, web: 1, port: 0, attention: 0 }
    })
    const healthyWrapper = mountPage()
    await flushPromises()
    await nextTick()
    expect(healthyWrapper.find('[data-testid="services-attention-filter"]').exists()).toBe(false)
  })

  it('shows compact inline attention reasons and quick actions on non-healthy rows only', async () => {
    const cutoverService = {
      ...sampleServices[0],
      id: 6,
      name: 'Cutover App',
      status: 'pending',
      cutover: { mode: 'parallel', from_agent_id: 'local', to_agent_id: 'edge-1' }
    }
    const degradedNonCert = {
      ...sampleServices[3],
      id: 7,
      name: 'Partial App',
      certificate: { state: 'ready', domain: 'partial.example.com' },
      status_reason: 'secondary backend unreachable'
    }
    mocks.fetchServicesPage.mockResolvedValue({
      items: [...sampleServices, cutoverService, degradedNonCert],
      total: 7,
      page: 1,
      page_size: 20,
      counts: { all: 7, web: 5, port: 2, attention: 4 }
    })

    const wrapper = mountPage()
    await flushPromises()
    await nextTick()

    // Blocked (needs_upgrade) -> upgrade guide link
    const blockedNotice = wrapper.get('[data-testid="service-row-3"] [data-testid="service-row-attention"]')
    expect(blockedNotice.text()).toContain('入口节点需升级')
    expect(blockedNotice.get('[data-testid="service-row-attention-action"]').attributes('href')).toBe('/agents/edge-old')

    // Cert error -> inline retry action
    const certNotice = wrapper.get('[data-testid="service-row-4"] [data-testid="service-row-attention"]')
    expect(certNotice.text()).toContain('ACME DNS challenge failed')
    await certNotice.get('[data-testid="service-row-attention-action"]').trigger('click')
    await flushPromises()
    expect(mocks.retryService).toHaveBeenCalledWith(4, expect.any(Object))

    // Failed -> inline retry action
    const failedNotice = wrapper.get('[data-testid="service-row-5"] [data-testid="service-row-attention"]')
    expect(failedNotice.text()).toContain('bind: address already in use')
    await failedNotice.get('[data-testid="service-row-attention-action"]').trigger('click')
    await flushPromises()
    expect(mocks.retryService).toHaveBeenCalledWith(5, expect.any(Object))

    // Parallel cutover -> inline detail link
    const cutoverNotice = wrapper.get('[data-testid="service-row-6"] [data-testid="service-row-attention"]')
    expect(cutoverNotice.text()).toContain('并行运行')
    expect(cutoverNotice.get('[data-testid="service-row-attention-action"]').text()).toContain('处理切换')

    // Degraded without cert error -> inline diagnose action
    const degradedNotice = wrapper.get('[data-testid="service-row-7"] [data-testid="service-row-attention"]')
    expect(degradedNotice.text()).toContain('secondary backend unreachable')
    await degradedNotice.get('[data-testid="service-row-attention-action"]').trigger('click')
    expect(mocks.routerPush).toHaveBeenCalledWith({
      name: 'service-detail',
      params: { id: '7' },
      query: { tab: 'diagnostics', run: '1' }
    })
  })

  it('de-emphasizes redundant direct node info on single-node clusters while keeping backend and cert visible', async () => {
    mocks.fetchAgents.mockResolvedValue([
      { id: 'local', name: 'Local Master', status: 'online', config_blocked: '' }
    ])
    const singleNodeServices = [
      {
        ...sampleServices[0],
        id: 11,
        name: 'Direct Web',
        routing: { path_mode: 'direct' },
        path: { mode: 'direct', summary: 'local -> backend', determined: true }
      },
      {
        ...sampleServices[0],
        id: 12,
        name: 'Relay Web',
        routing: { path_mode: 'relay', relay_layers: [[10]] },
        path: { mode: 'relay', summary: 'local -> relay -> backend', determined: true }
      }
    ]
    mocks.fetchServicesPage.mockResolvedValue({
      items: singleNodeServices,
      total: 2,
      page: 1,
      page_size: 20,
      counts: { all: 2, web: 2, port: 0, attention: 0 }
    })

    const wrapper = mountPage()
    await flushPromises()
    await nextTick()

    const directRow = wrapper.get('[data-testid="service-row-11"]')
    expect(directRow.get('[data-testid="service-row-backend"]').text()).toContain('http://127.0.0.1:8096')
    expect(directRow.find('[data-testid="service-row-cert"]').exists()).toBe(true)
    expect(directRow.text()).not.toContain('Local Master')
    expect(directRow.text()).not.toContain('直连')

    // Relay service still displays its route info even on a single-node cluster
    const relayRow = wrapper.get('[data-testid="service-row-12"]')
    expect(relayRow.text()).toContain('Relay')

    // Card view follows the same single-node de-noising rule
    await wrapper.get('[data-testid="services-view-cards"]').trigger('click')
    await nextTick()
    expect(wrapper.get('[data-testid="service-card-11"]').find('[data-testid="service-card-nodes"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="service-card-12"]').find('[data-testid="service-card-nodes"]').exists()).toBe(true)
  })

  it('opens the slide-over workbench drawer for create, edit (preserving filters), and clone from row and card', async () => {
    route.query = { kind: 'web', q: 'emby' }
    const wrapper = mountPage()
    await flushPromises()
    await nextTick()

    // 0. Publish Service primary CTA opens slide-over workbench in create mode (no navigation)
    await wrapper.get('[data-testid="services-create"]').trigger('click')
    await flushPromises()
    await nextTick()
    expect(mocks.routerPush).not.toHaveBeenCalled()
    const createDrawer = document.body.querySelector('[data-testid="service-workbench-drawer"]')
    expect(createDrawer).not.toBeNull()
    expect(createDrawer.textContent).toContain('发布新服务')
    createDrawer.querySelector('.drawer__close').click()
    await flushPromises()
    await nextTick()

    // 1. Edit from list row opens slide-over drawer without leaving /services or clearing filters
    await wrapper.get('[data-testid="service-row-1"] [data-testid="service-row-edit"]').trigger('click')
    await flushPromises()
    await nextTick()

    expect(mocks.routerPush).not.toHaveBeenCalled()
    expect(route.query).toEqual({ kind: 'web', q: 'emby' })
    const drawer = document.body.querySelector('[data-testid="service-workbench-drawer"]')
    expect(drawer).not.toBeNull()
    expect(drawer.textContent).toContain('编辑服务')
    expect(drawer.textContent).toContain('Emby Cinema')

    // Close drawer and confirm filters are still intact
    drawer.querySelector('.drawer__close').click()
    await flushPromises()
    await nextTick()
    expect(route.query).toEqual({ kind: 'web', q: 'emby' })

    // 2. Clone from row menu opens clone drawer with copy suffix and cleared entry domain
    await wrapper.get('[data-testid="service-row-1"] .base-menu__trigger').trigger('click')
    await nextTick()
    const cloneOption = [...document.body.querySelectorAll('[role="menuitem"]')]
      .find((el) => el.textContent.includes('复制服务'))
    expect(cloneOption).toBeTruthy()
    cloneOption.click()
    await flushPromises()
    await nextTick()

    const cloneDrawer = document.body.querySelector('[data-testid="service-workbench-drawer"]')
    expect(cloneDrawer).not.toBeNull()
    expect(cloneDrawer.textContent).toContain('复制服务')
    expect(cloneDrawer.querySelector('[data-testid="workbench-clone-notice"]')).not.toBeNull()
    const nameInput = cloneDrawer.querySelector('[data-testid="wizard-service-name-input"] input')
    expect(nameInput?.value).toContain('Emby Cinema')
    const hostInput = cloneDrawer.querySelector('[data-testid="frontend-host-input"] input')
    expect(hostInput?.value).toBe('')

    // Close clone drawer (no edits yet -> closes without discard guard)
    cloneDrawer.querySelector('.drawer__close').click()
    await flushPromises()
    await nextTick()

    // 3. Clone from card quick action works too
    await wrapper.get('[data-testid="services-view-cards"]').trigger('click')
    await nextTick()
    await wrapper.get('[data-testid="service-card-2"] [data-testid="service-card-clone"]').trigger('click')
    await flushPromises()
    await nextTick()
    const cardCloneDrawer = document.body.querySelector('[data-testid="service-workbench-drawer"]')
    expect(cardCloneDrawer).not.toBeNull()
    expect(cardCloneDrawer.textContent).toContain('复制服务')
    const portInput = cardCloneDrawer.querySelector('[data-testid="port-listen-port-input"] input')
    expect(portInput?.value).toBe('')
  })

  it('filters by type segment, node, status, tag and keyword with removable chips, keeping URL semantics', async () => {
    const wrapper = mountPage()
    await flushPromises()
    await nextTick()

    // Type segments always visible, with counts
    const segments = wrapper.get('.filter-toolbar__segments')
    expect(segments.get('[data-value="web"]').text()).toContain('3')
    await segments.get('[data-value="port"]').trigger('click')
    await flushPromises()
    expect(route.query.kind).toBe('port')

    // Node and status live under "Filter"
    expect(wrapper.find('[data-testid="services-filter-agent"]').exists()).toBe(false)
    await chooseFilter(wrapper, 'services-filter-agent', 'edge-1')
    expect(route.query.agent_id).toBe('edge-1')
    expect(mocks.fetchServicesPage).toHaveBeenCalledWith(expect.objectContaining({ agentId: 'edge-1' }))

    await chooseFilter(wrapper, 'services-filter-status', 'failed')
    expect(route.query.status).toBe('failed')
    expect(mocks.fetchServicesPage).toHaveBeenCalledWith(expect.objectContaining({ status: 'failed' }))

    await chooseFilter(wrapper, 'services-filter-sort', 'name')
    expect(route.query.sort).toBe('name')

    await wrapper.get('[data-testid="filter-toolbar-done"]').trigger('click')
    await nextTick()

    // Active conditions show as chips
    expect(wrapper.get('[data-testid="filter-chip-agent_id"]').text()).toContain('Edge HK')
    expect(wrapper.find('[data-testid="filter-chip-status"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="filter-chip-sort"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="filter-toolbar-trigger"]').text()).toContain('3')

    // Keyword search
    await wrapper.get('[data-testid="filter-toolbar-search"]').setValue('emby')
    await flushPromises()
    expect(route.query.q).toBe('emby')

    // Tag click from a row
    await wrapper.get('[data-testid="service-row-1"] [data-testid="service-row-tag"]').trigger('click')
    await flushPromises()
    expect(route.query.tag).toBe('media')
    expect(wrapper.find('[data-testid="filter-chip-tag"]').exists()).toBe(true)

    // Remove one chip
    await wrapper.get('[data-testid="filter-chip-status"] button').trigger('click')
    await flushPromises()
    expect(route.query.status).toBeUndefined()
    expect(route.query.agent_id).toBe('edge-1')

    // Clear all
    await wrapper.get('[data-testid="filter-toolbar-chips-clear"]').trigger('click')
    await flushPromises()
    expect(route.query.agent_id).toBeUndefined()
    expect(route.query.q).toBeUndefined()
    expect(route.query.tag).toBeUndefined()
    expect(route.query.sort).toBeUndefined()
    expect(route.query.kind).toBe('port')
  })

  it('keeps 20/50/100 pagination', async () => {
    mocks.fetchServicesPage.mockResolvedValue({
      items: sampleServices,
      total: 120,
      page: 1,
      page_size: 20,
      counts: { all: 120, web: 80, port: 40, attention: 3 }
    })
    const wrapper = mountPage()
    await flushPromises()
    await nextTick()

    expect(wrapper.get('[data-testid="services-pagination"]').text()).toContain('1/6')
    await wrapper.get('[data-testid="services-next-page"]').trigger('click')
    await flushPromises()
    expect(route.query.page).toBe('2')

    await wrapper.get('[data-testid="services-page-size"] .base-select__trigger').trigger('click')
    await nextTick()
    document.body.querySelector('.base-select__option[data-value="50"]').click()
    await flushPromises()
    expect(route.query.page_size).toBe('50')
    expect(route.query.page).toBeUndefined()
    expect(mocks.fetchServicesPage).toHaveBeenCalledWith(expect.objectContaining({ pageSize: 50 }))
  })

  it('shows SkeletonList during initial unfiltered loading instead of flashing EmptyState', async () => {
    let resolvePage
    mocks.fetchServicesPage.mockImplementationOnce(() => new Promise((resolve) => {
      resolvePage = resolve
    }))

    const wrapper = mountPage()
    await nextTick()

    expect(wrapper.find('[data-testid="services-empty"]').exists()).toBe(false)
    expect(wrapper.find('.skeleton-list, [class*="skeleton"]').exists()).toBe(true)

    resolvePage({
      items: [],
      total: 0,
      page: 1,
      page_size: 20,
      counts: { all: 0, web: 0, port: 0, attention: 0 }
    })
    await flushPromises()
    await nextTick()

    expect(wrapper.find('[data-testid="services-empty"]').exists()).toBe(true)
  })

  it('exits bulk mode, displays success toast, and shows accurate dedicated-listener cleanup on single-item delete from bulk mode', async () => {
    const successSpy = vi.spyOn(messageStore, 'success').mockImplementation(() => {})
    try {
      const wrapper = mountPage()
      await flushPromises()
      await nextTick()

      expect(wrapper.find('[data-testid="resource-row-select"]').exists()).toBe(false)
      await wrapper.get('[data-testid="services-bulk-toggle"]').trigger('click')
      await nextTick()

      const checkboxes = wrapper.findAll('[data-testid="resource-row-select"]')
      await checkboxes[0].setValue(true)
      await nextTick()

      await wrapper.get('[data-bulk-action="delete"]').trigger('click')
      await nextTick()

      // Service #1 has dedicated managed listener #10 (no managed_by_service_id on backend listener).
      const cleanedText = document.body.querySelector('[data-testid="service-delete-cleaned"]')?.textContent || ''
      const retainedText = document.body.querySelector('[data-testid="service-delete-retained"]')?.textContent || ''
      expect(cleanedText).toContain('svc-1-relay (#10)')
      expect(retainedText).not.toContain('Relay 监听器')

      const confirmBtn = document.body.querySelector('[data-testid="service-delete-confirm"]')
      confirmBtn.click()
      await flushPromises()
      await nextTick()

      expect(mocks.deleteService).toHaveBeenCalledWith(1, expect.any(Object))
      expect(successSpy).toHaveBeenCalledWith('已开始删除服务')
      expect(wrapper.find('[data-bulk-action="delete"]').exists()).toBe(false)
    } finally {
      successSpy.mockRestore()
    }
  })

  it('switches between list and card views, persists the choice, and maps the legacy table value to the list', async () => {
    localStorage.setItem('nre_services_view_mode', 'table')
    const wrapper = mountPage()
    await flushPromises()
    await nextTick()

    expect(wrapper.find('[data-testid="services-data-table"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="services-view-list"]').attributes('aria-pressed')).toBe('true')

    await wrapper.get('[data-testid="services-view-cards"]').trigger('click')
    await nextTick()
    expect(wrapper.find('[data-testid="services-cards-grid"]').exists()).toBe(true)
    expect(localStorage.getItem('nre_services_view_mode')).toBe('cards')
    expect(wrapper.get('[data-testid="service-card-1"]').text()).toContain('运行中')
    expect(wrapper.get('[data-testid="service-card-3"]').text()).toContain('需升级')

    await wrapper.get('[data-testid="services-view-list"]').trigger('click')
    await nextTick()
    expect(wrapper.find('[data-testid="services-data-table"]').exists()).toBe(true)
    expect(localStorage.getItem('nre_services_view_mode')).toBe('list')
  })

  it('supports bulk disable, partial-failure selection preservation, and bulk delete with delete impact modal', async () => {
    const wrapper = mountPage()
    await flushPromises()
    await nextTick()

    await wrapper.get('[data-testid="services-bulk-toggle"]').trigger('click')
    await nextTick()

    const checkboxes = wrapper.findAll('[data-testid="resource-row-select"]')
    expect(checkboxes.length).toBeGreaterThanOrEqual(2)
    await checkboxes[0].setValue(true)
    await checkboxes[1].setValue(true)
    await nextTick()

    // Partial failure retains failed ID in bulk selection
    mocks.batchServices.mockResolvedValueOnce({
      action: 'disable',
      items: [{ id: 1, ok: true }, { id: 2, ok: false, error: 'node offline' }],
      succeeded: 1,
      failed: 1
    })
    await wrapper.get('[data-bulk-action="disable"]').trigger('click')
    await flushPromises()
    await nextTick()
    expect(mocks.batchServices).toHaveBeenCalledWith('disable', [1, 2], expect.any(Object))
    expect(wrapper.find('[data-bulk-action="disable"]').exists()).toBe(true)
    const remainingChecked = wrapper.findAll('[data-testid="resource-row-select"]').filter((box) => box.element.checked)
    expect(remainingChecked).toHaveLength(1)

    // Full success exits bulk mode
    await wrapper.get('[data-bulk-action="disable"]').trigger('click')
    await flushPromises()
    await nextTick()
    expect(wrapper.find('[data-bulk-action="disable"]').exists()).toBe(false)

    await wrapper.get('[data-testid="services-bulk-toggle"]').trigger('click')
    await nextTick()
    const boxesAgain = wrapper.findAll('[data-testid="resource-row-select"]')
    await boxesAgain[0].setValue(true)
    await boxesAgain[1].setValue(true)
    await nextTick()

    await wrapper.get('[data-bulk-action="delete"]').trigger('click')
    await nextTick()

    const modalText = document.body.textContent || ''
    expect(modalText).toContain('批量删除 2 个服务')
    expect(modalText).toContain('https://emby.example.com')
    expect(modalText).toContain('会保留的共享资源')
    expect(modalText).toContain('将自动清理的专用资源')
    expect(modalText).toContain('shared-relay')

    const confirmBtn = document.body.querySelector('[data-testid="service-delete-confirm"]')
    confirmBtn.click()
    await flushPromises()
    expect(mocks.batchServices).toHaveBeenCalledWith('delete', [1, 2], expect.any(Object))
  })

  it('selects cards in bulk mode in the card view too', async () => {
    localStorage.setItem('nre_services_view_mode', 'cards')
    const wrapper = mountPage()
    await flushPromises()
    await nextTick()
    await wrapper.get('[data-testid="services-bulk-toggle"]').trigger('click')
    await nextTick()
    await wrapper.findAll('[data-testid="service-card-checkbox"]')[0].setValue(true)
    await nextTick()
    await wrapper.get('[data-bulk-action="enable"]').trigger('click')
    await flushPromises()
    expect(mocks.batchServices).toHaveBeenCalledWith('enable', [1], expect.any(Object))
  })

  it('shows service-level traffic when present, explicit No Data when absent, and skips requests when disabled', async () => {
    const wrapper = mountPage()
    await flushPromises()
    await nextTick()

    expect(mocks.fetchTrafficSummary).toHaveBeenCalledWith('local')
    expect(mocks.fetchTrafficSummary).toHaveBeenCalledWith('edge-1')

    expect(wrapper.get('[data-testid="service-row-1"] [data-testid="service-row-traffic"]').text()).toContain('3.00 KiB')
    expect(wrapper.get('[data-testid="service-row-2"] [data-testid="service-row-traffic"]').text()).toContain('无数据')

    // Card view keeps the same data
    await wrapper.get('[data-testid="services-view-cards"]').trigger('click')
    await nextTick()
    expect(wrapper.get('[data-testid="service-card-1"]').text()).toContain('3.00 KiB')
    expect(wrapper.get('[data-testid="service-card-2"] [data-testid="service-card-traffic-nodata"]').text()).toContain('无数据')

    wrapper.unmount()
    mounted.pop()
    localStorage.clear()
    vi.clearAllMocks()
    mocks.fetchSystemInfo.mockResolvedValue({ traffic_stats_enabled: false })
    const disabledWrapper = mountPage()
    await flushPromises()
    await nextTick()

    expect(mocks.fetchTrafficSummary).not.toHaveBeenCalled()
    expect(disabledWrapper.find('[data-testid="service-row-traffic"]').exists()).toBe(false)
  })

  it('shows the upgrade notice as one dismissible line remembered for the session', async () => {
    const wrapper = mountPage()
    await flushPromises()
    await nextTick()

    const notice = wrapper.get('[data-testid="services-upgrade-banner"]')
    expect(notice.text()).toContain('1')
    expect(notice.get('[data-testid="services-upgrade-link"]').attributes('href')).toBe('/agents')
    await notice.get('[data-testid="services-upgrade-dismiss"]').trigger('click')
    expect(wrapper.find('[data-testid="services-upgrade-banner"]').exists()).toBe(false)
    expect(sessionStorage.getItem('nre_services_upgrade_notice_dismissed')).toBe('1')

    wrapper.unmount()
    mounted.pop()
    const again = mountPage()
    await flushPromises()
    await nextTick()
    expect(again.find('[data-testid="services-upgrade-banner"]').exists()).toBe(false)
  })

  it('renders true empty state with 3 scenario starter cards that open the slide-over workbench with matching presets', async () => {
    mocks.fetchServicesPage.mockResolvedValue({
      items: [],
      total: 0,
      page: 1,
      page_size: 20,
      counts: { all: 0, web: 0, port: 0, attention: 0 }
    })

    const wrapper = mountPage()
    await flushPromises()
    await nextTick()

    expect(wrapper.find('[data-testid="services-empty"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="services-example-web"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="services-example-port"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="services-example-proxy"]').exists()).toBe(true)
    // Nothing to filter yet
    expect(wrapper.find('[data-testid="services-filters"]').exists()).toBe(false)

    // Clicking the Proxy starter opens the slide-over workbench prefilled for Proxy Entry
    await wrapper.get('[data-testid="services-example-proxy"]').trigger('click')
    await flushPromises()
    await nextTick()
    const drawer = document.body.querySelector('[data-testid="service-workbench-drawer"]')
    expect(drawer).not.toBeNull()
    expect(drawer.querySelector('[data-testid="wizard-proxy-no-backend"]')).not.toBeNull()
    expect(drawer.querySelector('[data-testid="port-listen-port-input"] input')?.value).toBe('1080')
    drawer.querySelector('.drawer__close').click()
    await flushPromises()
    await nextTick()

    // Filtered empty state
    mocks.fetchServicesPage.mockResolvedValue({
      items: [],
      total: 0,
      page: 1,
      page_size: 20,
      counts: { all: 5, web: 3, port: 2, attention: 0 }
    })
    route.query = { q: 'nonexistent' }
    await flushPromises()
    await nextTick()

    expect(wrapper.find('[data-testid="services-filtered-empty"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="services-filters"]').exists()).toBe(true)
    await wrapper.get('[data-testid="services-empty-clear-btn"]').trigger('click')
    await flushPromises()
    expect(route.query.q).toBeUndefined()
  })

  it('renders in en-US with zero leaked Chinese across attention pill, rows, cards, filter panel, workbench drawer, starter cards, and delete modal', async () => {
    setLocale('en-US', { persist: false })
    const wrapper = mountPage()
    await flushPromises()
    await nextTick()

    expect(wrapper.text()).toContain('Publish Service')
    expect(wrapper.text()).toContain('Needs attention (3)')
    expect(wrapper.text()).toContain('Upgrade needed')
    expect(wrapper.text()).toContain('No data')
    expect(collectLeakedChinese(wrapper.element)).toEqual([])

    await openFilters(wrapper)
    expect(collectLeakedChinese(wrapper.element)).toEqual([])
    await wrapper.get('[data-testid="filter-toolbar-done"]').trigger('click')

    // Open slide-over edit drawer in en-US
    await wrapper.get('[data-testid="service-row-1"] [data-testid="service-row-edit"]').trigger('click')
    await flushPromises()
    await nextTick()
    expect(document.body.textContent).toContain('Edit Service')
    expect(collectLeakedChinese(document.body)).toEqual([])
    document.body.querySelector('.drawer__close').click()
    await flushPromises()
    await nextTick()

    // Card view in en-US
    await wrapper.get('[data-testid="services-view-cards"]').trigger('click')
    await nextTick()
    expect(collectLeakedChinese(wrapper.element)).toEqual([])

    // Delete modal in en-US
    await wrapper.get('[data-testid="services-bulk-toggle"]').trigger('click')
    await nextTick()
    await wrapper.findAll('[data-testid="service-card-checkbox"]')[1].setValue(true)
    await nextTick()
    await wrapper.get('[data-bulk-action="delete"]').trigger('click')
    await nextTick()
    expect(document.body.textContent).toContain('Shared resources kept')
    expect(collectLeakedChinese(document.body)).toEqual([])
    document.body.querySelector('[data-testid="service-delete-cancel"]').click()
    await nextTick()

    // Empty starter cards in en-US
    wrapper.unmount()
    mounted.pop()
    mocks.fetchServicesPage.mockResolvedValue({
      items: [],
      total: 0,
      page: 1,
      page_size: 20,
      counts: { all: 0, web: 0, port: 0, attention: 0 }
    })
    const emptyWrapper = mountPage()
    await flushPromises()
    await nextTick()
    expect(emptyWrapper.text()).toContain('Publish a Website / Emby / NAS')
    expect(emptyWrapper.text()).toContain('Create a Proxy Entry')
    expect(collectLeakedChinese(emptyWrapper.element)).toEqual([])
  })
})
