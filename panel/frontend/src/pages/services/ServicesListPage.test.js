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
  routerPush: vi.fn(),
  fetchServicesPage: vi.fn(),
  fetchAllServices: vi.fn(),
  fetchAgents: vi.fn(),
  fetchAllRelayListeners: vi.fn(),
  fetchSystemInfo: vi.fn(),
  fetchTrafficSummary: vi.fn(),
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
  fetchAgents: (...args) => mocks.fetchAgents(...args),
  fetchAllRelayListeners: (...args) => mocks.fetchAllRelayListeners(...args),
  fetchSystemInfo: (...args) => mocks.fetchSystemInfo(...args),
  fetchTrafficSummary: (...args) => mocks.fetchTrafficSummary(...args),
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
    tags: ['media', 'emby'],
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
      plugins: [[VueQueryPlugin, { queryClient }]]
    }
  })
  mounted.push(wrapper)
  return wrapper
}

beforeEach(() => {
  localStorage.clear()
  setLocale('zh-CN', { persist: false })
  route.query = {}
  vi.clearAllMocks()
  mocks.fetchAgents.mockResolvedValue(sampleAgents)
  mocks.fetchAllRelayListeners.mockResolvedValue(sampleRelayListeners)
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
    counts: { all: 5, web: 3, port: 2 }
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
  it('renders both web and port services with distinct statuses (active, pending, degraded, failed, blocked)', async () => {
    const wrapper = mountPage()
    await flushPromises()
    await nextTick()

    expect(wrapper.find('[data-testid="services-cards-grid"]').exists()).toBe(true)
    expect(wrapper.text()).toContain('Emby Cinema')
    expect(wrapper.text()).toContain('Minecraft Server')
    expect(wrapper.text()).toContain('Legacy Node App')
    expect(wrapper.text()).toContain('Broken Cert App')
    expect(wrapper.text()).toContain('Failed SSH')

    expect(wrapper.get('[data-testid="service-card-1"]').text()).toContain('运行中')
    expect(wrapper.get('[data-testid="service-card-2"]').text()).toContain('待生效')
    expect(wrapper.get('[data-testid="service-card-3"]').text()).toContain('需升级')
    expect(wrapper.get('[data-testid="service-card-4"]').text()).toContain('部分生效')
    expect(wrapper.get('[data-testid="service-card-5"]').text()).toContain('失败')
    expect(wrapper.find('[data-testid="services-upgrade-banner"]').exists()).toBe(true)
  })

  it('filters by kind, node, status, tag, and keyword search', async () => {
    const wrapper = mountPage()
    await flushPromises()
    await nextTick()

    // Kind segmented -> port
    await wrapper.findAll('[data-testid="services-kind"] [role="radio"]')[2].trigger('click')
    await flushPromises()
    expect(route.query.kind).toBe('port')

    // Node filter -> edge-1
    await wrapper.get('[data-testid="services-filter-agent"] .base-select__trigger').trigger('click')
    await nextTick()
    const agentOption = document.body.querySelector('.base-select__option[data-value="edge-1"]')
    expect(agentOption).not.toBeNull()
    agentOption.click()
    await flushPromises()
    expect(route.query.agent_id).toBe('edge-1')
    expect(mocks.fetchServicesPage).toHaveBeenCalledWith(expect.objectContaining({ agentId: 'edge-1' }))

    // Status filter -> failed
    await wrapper.get('[data-testid="services-filter-status"] .base-select__trigger').trigger('click')
    await nextTick()
    const statusOption = document.body.querySelector('.base-select__option[data-value="failed"]')
    expect(statusOption).not.toBeNull()
    statusOption.click()
    await flushPromises()
    expect(route.query.status).toBe('failed')
    expect(mocks.fetchServicesPage).toHaveBeenCalledWith(expect.objectContaining({ status: 'failed' }))

    // Search keyword
    const searchInput = wrapper.get('[data-testid="services-search-input"] input')
    await searchInput.setValue('emby')
    await flushPromises()
    expect(route.query.q).toBe('emby')

    // Tag click from card
    await wrapper.get('[data-testid="service-card-1"] [data-testid="service-card-tag"]').trigger('click')
    await flushPromises()
    expect(route.query.tag).toBe('media')

    // Clear filters
    await wrapper.get('[data-testid="services-clear-filters"]').trigger('click')
    await flushPromises()
    expect(route.query.agent_id).toBeUndefined()
    expect(route.query.status).toBeUndefined()
    expect(route.query.q).toBeUndefined()
    expect(route.query.tag).toBeUndefined()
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
      counts: { all: 0, web: 0, port: 0 }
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

      await wrapper.get('[data-testid="services-bulk-toggle"]').trigger('click')
      await nextTick()

      const checkboxes = wrapper.findAll('[data-testid="service-card-checkbox"]')
      await checkboxes[0].setValue(true)
      await nextTick()

      await wrapper.get('[data-bulk-action="delete"]').trigger('click')
      await nextTick()

      // Service #1 has dedicated managed listener #10 (no managed_by_service_id on backend listener).
      // It should appear in cleaned and NOT trigger a contradictory retained relay listener entry.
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

  it('switches between card view and table view and persists choice', async () => {
    const wrapper = mountPage()
    await flushPromises()
    await nextTick()

    expect(wrapper.find('[data-testid="services-cards-grid"]').exists()).toBe(true)
    await wrapper.get('[data-testid="services-view-table"]').trigger('click')
    await nextTick()

    expect(wrapper.find('[data-testid="services-data-table"]').exists()).toBe(true)
    expect(localStorage.getItem('nre_services_view_mode')).toBe('table')

    await wrapper.get('[data-testid="services-view-cards"]').trigger('click')
    await nextTick()
    expect(wrapper.find('[data-testid="services-cards-grid"]').exists()).toBe(true)
  })

  it('supports bulk disable and bulk delete with delete impact modal', async () => {
    const wrapper = mountPage()
    await flushPromises()
    await nextTick()

    await wrapper.get('[data-testid="services-bulk-toggle"]').trigger('click')
    await nextTick()

    const checkboxes = wrapper.findAll('[data-testid="service-card-checkbox"]')
    expect(checkboxes.length).toBeGreaterThanOrEqual(2)
    await checkboxes[0].setValue(true)
    await checkboxes[1].setValue(true)
    await nextTick()

    // Bulk disable
    await wrapper.get('[data-bulk-action="disable"]').trigger('click')
    await flushPromises()
    expect(mocks.batchServices).toHaveBeenCalledWith('disable', [1, 2], expect.any(Object))

    // Re-enter bulk mode and test batch delete confirmation modal
    await wrapper.get('[data-testid="services-bulk-toggle"]').trigger('click')
    await nextTick()
    const boxesAgain = wrapper.findAll('[data-testid="service-card-checkbox"]')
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

  it('shows service-level traffic when present, explicit No Data when absent, and skips requests when disabled', async () => {
    const wrapper = mountPage()
    await flushPromises()
    await nextTick()

    // Fetches summaries for distinct entry_agent_ids on the page
    expect(mocks.fetchTrafficSummary).toHaveBeenCalledWith('local')
    expect(mocks.fetchTrafficSummary).toHaveBeenCalledWith('edge-1')

    // Service #1 has recorded traffic (3.00 KiB)
    expect(wrapper.get('[data-testid="service-card-1"]').text()).toContain('3.00 KiB')
    // Service #2 has no bucket -> displays "无数据" instead of fake 0 B
    expect(wrapper.get('[data-testid="service-card-2"] [data-testid="service-card-traffic-nodata"]').text()).toContain('无数据')

    // Now test with traffic stats disabled
    wrapper.unmount()
    vi.clearAllMocks()
    mocks.fetchSystemInfo.mockResolvedValue({ traffic_stats_enabled: false })
    const disabledWrapper = mountPage()
    await flushPromises()
    await nextTick()

    expect(mocks.fetchTrafficSummary).not.toHaveBeenCalled()
    expect(disabledWrapper.find('[data-testid="service-card-traffic"]').exists()).toBe(false)
  })

  it('renders true empty state with both examples and filtered empty state with clear button', async () => {
    mocks.fetchServicesPage.mockResolvedValueOnce({
      items: [],
      total: 0,
      page: 1,
      page_size: 20,
      counts: { all: 0, web: 0, port: 0 }
    })

    const wrapper = mountPage()
    await flushPromises()
    await nextTick()

    expect(wrapper.find('[data-testid="services-empty"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="services-example-web"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="services-example-port"]').exists()).toBe(true)

    // Filtered empty state
    mocks.fetchServicesPage.mockResolvedValue({
      items: [],
      total: 0,
      page: 1,
      page_size: 20,
      counts: { all: 5, web: 3, port: 2 }
    })
    route.query = { q: 'nonexistent' }
    await flushPromises()
    await nextTick()

    expect(wrapper.find('[data-testid="services-filtered-empty"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="services-empty-clear-btn"]').exists()).toBe(true)
  })

  it('renders in en-US with zero leaked Chinese across cards, table, and delete modal', async () => {
    setLocale('en-US', { persist: false })
    const wrapper = mountPage()
    await flushPromises()
    await nextTick()

    expect(wrapper.text()).toContain('Publish Service')
    expect(wrapper.text()).toContain('Upgrade needed')
    expect(wrapper.text()).toContain('No data')
    expect(collectLeakedChinese(wrapper.element)).toEqual([])

    // Switch to table view
    await wrapper.get('[data-testid="services-view-table"]').trigger('click')
    await nextTick()
    expect(collectLeakedChinese(wrapper.element)).toEqual([])

    // Open delete modal via bulk mode
    await wrapper.get('[data-testid="services-bulk-toggle"]').trigger('click')
    await nextTick()
    await wrapper.findAll('.data-table__checkbox')[1].setValue(true)
    await nextTick()
    await wrapper.get('[data-bulk-action="delete"]').trigger('click')
    await nextTick()
    expect(document.body.textContent).toContain('Shared resources kept')
    expect(collectLeakedChinese(document.body)).toEqual([])
  })
})
