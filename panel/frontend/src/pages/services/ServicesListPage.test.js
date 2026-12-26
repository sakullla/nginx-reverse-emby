import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import { nextTick, reactive, ref } from 'vue'
import ServicesListPage from './ServicesListPage.vue'
import { messageStore } from '../../stores/messages.js'
import { setLocale } from '../../i18n'
import { collectLeakedChinese } from '../../test/zeroLeak'
import { resetPickerStack } from '../../components/pickers/pickerStack.js'
import { resetRecentPicksCache } from '../../components/pickers/recentPicks.js'
import { pushModal, resetModalStack } from '../../composables/useModalStack.js'
import { SAVED_VIEWS_KEY } from '../../components/service/list/savedViews.js'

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
  routerReplace: vi.fn(),
  routerPush: vi.fn(() => Promise.resolve()),
  fetchServicesPage: vi.fn(),
  fetchAllServices: vi.fn(),
  fetchService: vi.fn(),
  fetchAgents: vi.fn(),
  fetchAgentOptions: vi.fn(),
  fetchRelayListenerOptions: vi.fn(),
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
  fetchAgentOptions: (...args) => mocks.fetchAgentOptions(...args),
  fetchRelayListenerOptions: (...args) => mocks.fetchRelayListenerOptions(...args),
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

// /agents/options rows (id, name, status, online, host, tags).
const agentOptions = [
  { id: 'local', name: 'Local Master', status: 'online', online: true, mode: 'master', tags: [], host: 'local' },
  { id: 'edge-1', name: 'Edge HK', status: 'online', online: true, mode: 'pull', tags: ['hk'], host: 'hk.example.com' },
  { id: 'edge-old', name: 'Edge Legacy', status: 'online', online: true, mode: 'pull', tags: [], host: 'old.example.com' }
]

// /relay-listeners/options rows.
const listenerOptions = [
  { id: 10, name: 'svc-1-relay', agent_id: 'local', agent_name: 'Local Master', host: 'local.example.com', port: 40001, enabled: true, status: 'active', tags: [] },
  { id: 20, name: 'shared-relay', agent_id: 'edge-1', agent_name: 'Edge HK', host: 'hk.example.com', port: 40002, enabled: true, status: 'active', tags: [] }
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
    certificate: { state: 'ready', domain: 'emby.example.com', not_after: '2099-06-01T00:00:00Z' },
    nodes: [{ agent_id: 'local', name: 'Local Master', roles: ['entry'], state: 'applied', online: true }],
    traffic: { used_bytes: 3072, cycle_start: '2026-12-01T00:00:00Z', cycle_end: '2027-01-01T00:00:00Z' }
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
    routing: { path_mode: 'custom', relay_layers: [[20], [21]] },
    path: { mode: 'custom', summary: 'edge-1 -> backend', determined: true },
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
    nodes: [{ agent_id: 'edge-old', name: 'Edge Legacy', roles: ['entry'], state: 'blocked', blocked: 'needs_upgrade', online: true }],
    traffic: { used_bytes: 0, cycle_start: '', cycle_end: '' }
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

// Facets the server returns for the unfiltered list.
const sampleFacets = { tags: { media: 1, emby: 1, home: 1, game: 1, legacy: 1, https: 1, ssh: 1 } }

const RouterLinkStub = {
  props: ['to'],
  template: '<a :href="typeof to === \'string\' ? to : (to?.path || to?.name || \'\')"><slot /></a>'
}

const mounted = []
const queryClients = []
let fleetTotal = 3
let upgradeTotal = 1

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

async function settle() {
  await flushPromises()
  await vi.dynamicImportSettled()
  await nextTick()
  await flushPromises()
}

function agentOptionsReply(params = {}) {
  if (params.idsOnly) return { ids: agentOptions.map((item) => item.id), total: agentOptions.length, truncated: false }
  if (params.status === 'upgrade') {
    const rows = params.ids ? [] : agentOptions.filter((item) => item.id === 'edge-old').slice(0, upgradeTotal)
    return { items: rows.slice(0, params.pageSize || 50), total: params.ids ? 0 : upgradeTotal, page: 1, page_size: params.pageSize || 50 }
  }
  let rows = agentOptions.slice(0, fleetTotal)
  if (params.ids) rows = rows.filter((item) => params.ids.includes(item.id))
  if (params.status === 'online') rows = rows.filter((item) => item.online)
  if (params.q) rows = rows.filter((item) => item.name.toLowerCase().includes(String(params.q).toLowerCase()))
  const size = params.pageSize || 50
  return { items: rows.slice(0, size), total: rows.length, page: params.page || 1, page_size: size }
}

beforeEach(() => {
  localStorage.clear()
  sessionStorage.clear()
  resetPickerStack()
  resetRecentPicksCache()
  resetModalStack()
  setLocale('zh-CN', { persist: false })
  route.query = {}
  vi.clearAllMocks()
  fleetTotal = 3
  upgradeTotal = 1
  mocks.routerReplace.mockImplementation((loc) => {
    if (loc && typeof loc === 'object' && 'query' in loc) route.query = { ...(loc.query || {}) }
  })
  mocks.fetchAgentOptions.mockImplementation(async (params) => agentOptionsReply(params))
  mocks.fetchRelayListenerOptions.mockImplementation(async (params = {}) => {
    const rows = params.ids ? listenerOptions.filter((item) => params.ids.map(Number).includes(item.id)) : listenerOptions
    return { items: rows, total: rows.length, page: 1, page_size: params.pageSize || 50 }
  })
  mocks.fetchEgressProfiles.mockResolvedValue([])
  mocks.fetchHTTPBackendProviders.mockResolvedValue([])
  mocks.fetchPluginCapabilitiesStatus.mockResolvedValue({ capabilities: [] })
  mocks.fetchSystemInfo.mockResolvedValue({ traffic_stats_enabled: true })
  mocks.fetchTrafficSummary.mockResolvedValue({ used_bytes: 0, services: [] })
  mocks.fetchServicesPage.mockImplementation(async (params = {}) => {
    if (params.relayListenerIds) {
      // Services sharing any of the listeners (delete impact), one batched request.
      const wanted = params.relayListenerIds.map(Number)
      const extra = wanted.includes(20)
        ? [{ id: 99, kind: 'port', name: 'Peer Using Shared Relay', entry_agent_id: 'edge-1', routing: { path_mode: 'relay', relay_layers: [[20]] } }]
        : []
      const items = [...sampleServices.filter((service) => (service.routing?.relay_layers || []).flat().some((id) => wanted.includes(Number(id)))), ...extra]
      return { items, total: items.length, page: 1, page_size: params.pageSize || 100, counts: { all: items.length, web: 0, port: 0, attention: 0 } }
    }
    return {
      items: sampleServices,
      total: sampleServices.length,
      page: 1,
      page_size: 50,
      counts: { all: 5, web: 3, port: 2, attention: 3 },
      facets: sampleFacets
    }
  })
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
  resetModalStack()
  vi.useRealTimers()
  setLocale('zh-CN', { persist: false })
})

async function chooseSelect(wrapper, testId, value) {
  await wrapper.get(`[data-testid="${testId}"] .base-select__trigger`).trigger('click')
  await nextTick()
  const option = document.body.querySelector(`.base-select__option[data-value="${value}"]`)
  expect(option, `${testId}=${value}`).not.toBeNull()
  option.click()
  await settle()
}

async function chooseNode(wrapper, testId, agentId) {
  await wrapper.get(`[data-testid="${testId}"] .resource-picker__trigger`).trigger('click')
  await settle()
  const option = document.body.querySelector(`[role="option"][data-key="${agentId}"]:not([data-pinned])`)
  expect(option, `${testId} option ${agentId}`).not.toBeNull()
  option.click()
  await settle()
}

async function openRowMenu(wrapper, id, label) {
  await wrapper.get(`[data-testid="service-row-${id}"] .base-menu__trigger`).trigger('click')
  await nextTick()
  const item = [...document.body.querySelectorAll('[role="menuitem"]')].find((el) => el.textContent.includes(label))
  expect(item, `menu item ${label}`).toBeTruthy()
  item.click()
  await settle()
}

function listRequests() {
  return mocks.fetchServicesPage.mock.calls.map(([params]) => params).filter((params) => !params.relayListenerIds)
}

function sharingRequests() {
  return mocks.fetchServicesPage.mock.calls.map(([params]) => params).filter((params) => params.relayListenerIds)
}

describe('ServicesListPage', () => {
  it('expands extra tags for filtering, keeping Escape local to the expanded group or row menu', async () => {
    const wrapper = mountPage()
    await settle()
    await wrapper.get('[data-testid="services-bulk-toggle"]').trigger('click')
    const row = wrapper.get('[data-testid="service-row-1"]')
    await row.get('[data-testid="resource-row-select"]').setValue(true)
    const more = row.get('[data-testid="service-row-tags-more"]')
    await more.trigger('click')
    const tags = () => row.findAll('[data-testid="service-row-tag"]')
    expect(tags().map(tag => tag.text())).toEqual(['#media', '#emby', '#home'])
    await tags()[1].trigger('keydown', { key: 'Escape' })
    expect(tags()).toHaveLength(1)
    expect(document.activeElement).toBe(more.element)
    await row.get('.base-menu__trigger').trigger('click')
    await row.get('[role="menu"]').trigger('keydown', { key: 'Escape' })
    expect(row.get('[data-testid="resource-row-select"]').element.checked).toBe(true)
    await more.trigger('click')
    await tags()[2].trigger('click')
    await settle()
    expect(route.query.tag).toBe('home')
    expect(listRequests().at(-1).tag).toBe('home')
    expect(row.get('[data-testid="resource-row-select"]').element.checked).toBe(false)
  })

  it('only retries failed services and preserves unrelated new selections', async () => {
    const wrapper = mountPage()
    await settle()
    await wrapper.get('[data-testid="services-bulk-toggle"]').trigger('click')
    const boxes = wrapper.findAll('[data-testid="resource-row-select"]')
    await boxes[0].setValue(true)
    await boxes[1].setValue(true)
    mocks.batchServices.mockResolvedValueOnce({
      items: [{ id: 1, ok: true }, { id: 2, ok: false, error: 'agent disconnected' }],
      succeeded: 1, failed: 1
    })
    await wrapper.get('[data-bulk-action="disable"]').trigger('click')
    await settle()
    await boxes[2].setValue(true)
    await boxes[1].setValue(false)
    expect(wrapper.find('[data-testid="services-batch-retry-failed"]').exists()).toBe(false)
    await boxes[1].setValue(true)
    await wrapper.get('[data-testid="services-batch-retry-failed"]').trigger('click')
    await settle()
    expect(mocks.batchServices).toHaveBeenLastCalledWith('disable', [2], expect.any(Object))
    expect(boxes[2].element.checked).toBe(true)
    expect(boxes[1].element.checked).toBe(false)
    expect(wrapper.find('[data-testid="services-batch-failure-notice"]').exists()).toBe(false)
  })

  it('only confirms the failed target on a deletion retry even when another service was checked', async () => {
    const wrapper = mountPage()
    await settle()
    await wrapper.get('[data-testid="services-bulk-toggle"]').trigger('click')
    const boxes = wrapper.findAll('[data-testid="resource-row-select"]')
    await boxes[0].setValue(true)
    await boxes[1].setValue(true)
    mocks.batchServices.mockResolvedValueOnce({
      items: [{ id: 1, ok: true }, { id: 2, ok: false }], succeeded: 1, failed: 1
    })
    await wrapper.get('[data-bulk-action="delete"]').trigger('click')
    await settle()
    document.body.querySelector('[data-testid="service-delete-confirm"]').click()
    await settle()
    await boxes[2].setValue(true)
    await wrapper.get('[data-testid="services-batch-retry-failed"]').trigger('click')
    await settle()
    const modal = document.body.querySelector('[data-testid="service-delete-content"]')
    expect(modal.textContent).toContain('Minecraft Server')
    expect(modal.textContent).not.toContain(sampleServices[2].name)
    document.body.querySelector('[data-testid="service-delete-confirm"]').click()
    await settle()
    expect(mocks.deleteService).toHaveBeenCalledWith(2, expect.any(Object))
    expect(mocks.batchServices).toHaveBeenCalledTimes(1)
    expect(boxes[2].element.checked).toBe(true)
  })

  it('prevents writes on previous results while a filter is loading', async () => {
    const wrapper = mountPage()
    await settle()
    await wrapper.get('[data-testid="services-bulk-toggle"]').trigger('click')
    await wrapper.get('[data-testid="services-select-all-checkbox"]').setValue(true)
    let finish
    mocks.fetchServicesPage.mockImplementationOnce(() => new Promise(resolve => { finish = resolve }))
    await wrapper.get('[data-testid="services-attention-filter"]').trigger('click')
    await settle()
    expect(wrapper.get('[data-bulk-action="disable"]').attributes('disabled')).toBeDefined()
    await wrapper.get('[data-testid="service-row-1"] [role="switch"]').trigger('click')
    expect(mocks.patchService).not.toHaveBeenCalled()
    finish({ items: [sampleServices[1]], total: 1, page: 1, page_size: 50 })
    await settle()
    await wrapper.get('[data-testid="services-select-all-checkbox"]').setValue(true)
    await wrapper.get('[data-bulk-action="disable"]').trigger('click')
    await settle()
    expect(mocks.batchServices).toHaveBeenCalledWith('disable', [2], expect.any(Object))
  })

  it('recovers from a stale page link without discarding filters or showing the first-service wizard', async () => {
    route.query = { page: '12', page_size: '20', tag: 'media' }
    mocks.fetchServicesPage.mockImplementation(async ({ page }) => ({
      items: page === 3 ? [sampleServices[0]] : [], total: 42, page, page_size: 20
    }))
    const wrapper = mountPage()
    await settle()
    expect(listRequests().map(item => item.page)).toEqual([12, 3])
    expect(route.query).toEqual({ page: '3', page_size: '20', tag: 'media' })
    expect(wrapper.get('[data-testid="service-row-1"]').text()).toContain('Emby Cinema')
  })

  it('renders dense rows: status, name and address (copy/open), backend, entry node with path badge, cycle traffic, certificate expiry, switch and ⋯ menu', async () => {
    const wrapper = mountPage()
    await settle()

    expect(wrapper.find('[data-testid="services-data-table"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="services-cards-grid"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="services-list-columns"]').exists()).toBe(true)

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
    // Entry node name comes from the service node payload; path badge shows the hop count.
    expect(row.get('[data-testid="service-row-route"]').text()).toContain('Local Master')
    expect(row.get('[data-testid="service-row-path"]').text()).toBe('Relay ×1')
    expect(wrapper.get('[data-testid="service-row-2"] [data-testid="service-row-path"]').text()).toBe('Relay ×2')
    expect(wrapper.get('[data-testid="service-row-5"] [data-testid="service-row-path"]').text()).toBe('直连')
    // Cycle traffic from the list item itself.
    expect(row.get('[data-testid="service-row-traffic"]').text()).toContain('3.00 KiB')
    expect(wrapper.get('[data-testid="service-row-2"] [data-testid="service-row-traffic"]').text()).toContain('无数据')
    // Certificate expiry date.
    expect(row.get('[data-testid="service-row-cert"]').text()).toContain('2099-06-01')
    expect(row.find('[role="switch"]').exists()).toBe(true)
    // Low-frequency actions live in the ⋯ menu.
    expect(row.find('[data-testid="service-row-edit"]').exists()).toBe(false)
    await row.get('.base-menu__trigger').trigger('click')
    await nextTick()
    const labels = [...document.body.querySelectorAll('[role="menuitem"]')].map((el) => el.textContent.trim())
    expect(labels).toEqual(expect.arrayContaining(['编辑', '复制服务', '运行诊断', '删除服务']))
    document.body.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
    expect(row.findAll('[data-testid="service-row-tag"]')).toHaveLength(1)
    expect(row.text()).toContain('+2')
    expect(row.find('[data-testid="service-row-attention"]').exists()).toBe(false)
    const portRow = wrapper.get('[data-testid="service-row-2"]')
    expect(portRow.text()).toContain('TCP hk.example.com:25565')
    expect(portRow.text()).not.toContain('0.0.0.0')
    expect(portRow.text()).not.toContain('TCP TCP')
  })

  it('binds each selected service to its own preview through batch confirmation', async () => {
    const items = sampleServices.slice(0, 2).map(service => ({ ...service, version: 'v' + service.id }))
    mocks.fetchServicesPage.mockResolvedValue({ items, total: 2, page: 1, page_size: 50 })
    mocks.previewService.mockImplementation(async (_, { id }) => ({ valid: true, plan_token: 'plan-' + id }))
    const wrapper = mountPage()
    await settle()
    await wrapper.get('[data-testid="services-bulk-toggle"]').trigger('click')
    await wrapper.get('[data-testid="services-select-all-checkbox"]').setValue(true)
    await wrapper.get('[data-bulk-action="disable"]').trigger('click')
    await settle()
    expect(mocks.batchServices).not.toHaveBeenCalled()
    document.body.querySelector('[data-testid="apply-service-action"]').click()
    await settle()
    expect(mocks.batchServices).toHaveBeenCalledWith('disable', [1, 2], expect.objectContaining({
      versions: { 1: 'v1', 2: 'v2' }, planTokens: { 1: 'plan-1', 2: 'plan-2' }
    }))
  })

  it('supports quick-edit from row, sortable column headers, header select-all, and batch partial-failure callout', async () => {
    const wrapper = mountPage()
    await settle()

    // Quick-edit opens the edit drawer directly in one click
    await wrapper.get('[data-testid="service-row-1"] [data-testid="service-row-quick-edit"]').trigger('click')
    await settle()
    const drawer = document.body.querySelector('[data-testid="service-workbench-drawer"]')
    expect(drawer?.textContent).toContain('编辑服务')
    drawer.querySelector('.drawer__close').click()
    await settle()

    // Column header sort toggles ?sort=name and back to default
    await wrapper.get('[data-testid="services-sort-col-name"]').trigger('click')
    await settle()
    expect(route.query.sort).toBe('name')
    await wrapper.get('[data-testid="services-sort-col-name"]').trigger('click')
    await settle()
    expect(route.query.sort).toBeUndefined()

    // Header select-all checkbox in bulk mode + partial-failure details callout
    await wrapper.get('[data-testid="services-bulk-toggle"]').trigger('click')
    await nextTick()
    const selectAll = wrapper.get('[data-testid="services-select-all-checkbox"]')
    await selectAll.setValue(true)
    await nextTick()
    expect(wrapper.findAll('[data-testid="resource-row-select"]').every((box) => box.element.checked)).toBe(true)

    mocks.batchServices.mockResolvedValueOnce({
      action: 'disable',
      items: [
        { id: 1, ok: true },
        { id: 2, ok: false, error: 'agent disconnected' }
      ],
      succeeded: 1,
      failed: 1
    })
    await wrapper.get('[data-bulk-action="disable"]').trigger('click')
    await settle()
    const notice = wrapper.get('[data-testid="services-batch-failure-notice"]')
    expect(notice.text()).toContain('Minecraft Server')
    expect(notice.text()).toContain('agent disconnected')
    await notice.get('[data-testid="services-batch-dismiss"]').trigger('click')
    expect(wrapper.find('[data-testid="services-batch-failure-notice"]').exists()).toBe(false)
  })

  it('first load sends one paged /services request with facets and no /services?all, /agents, per-node relay or traffic requests', async () => {
    const wrapper = mountPage()
    await settle()

    expect(listRequests()).toHaveLength(1)
    expect(listRequests()[0]).toMatchObject({ page: 1, pageSize: 50, facets: 'tags' })
    expect(mocks.fetchAllServices).not.toHaveBeenCalled()
    expect(mocks.fetchAgents).not.toHaveBeenCalled()
    expect(mocks.fetchTrafficSummary).not.toHaveBeenCalled()
    expect(mocks.fetchRelayListenerOptions).not.toHaveBeenCalled()
    // Only one-row fleet lookups (size, online, upgrade) go to /agents/options.
    const optionCalls = mocks.fetchAgentOptions.mock.calls.map(([params]) => params)
    expect(optionCalls.length).toBeLessThanOrEqual(3)
    for (const params of optionCalls) expect(params.pageSize).toBeLessThanOrEqual(2)
    expect(wrapper.find('[data-testid="service-row-1"]').exists()).toBe(true)
  })

  it('takes tag options from the server facets, with counts', async () => {
    const wrapper = mountPage()
    await settle()
    await wrapper.get('[data-testid="services-filter-tag"] .base-select__trigger').trigger('click')
    await nextTick()
    const values = [...document.body.querySelectorAll('.base-select__option')].map((el) => el.getAttribute('data-value'))
    expect(values).toEqual(expect.arrayContaining(['', 'media', 'game', 'ssh']))
    expect(document.body.querySelector('.base-select__option[data-value="media"]').textContent).toContain('#media (1)')
    document.body.querySelector('.base-select__option[data-value="game"]').click()
    await settle()
    expect(route.query.tag).toBe('game')
    expect(listRequests().at(-1)).toMatchObject({ tag: 'game', facets: 'tags' })
  })

  it('shows the attention pill from counts.attention and toggles ?status=attention', async () => {
    const wrapper = mountPage()
    await settle()

    const pill = wrapper.get('[data-testid="services-attention-filter"]')
    expect(pill.text()).toContain('需关注 (3)')
    expect(pill.attributes('aria-pressed')).toBe('false')

    await pill.trigger('click')
    await settle()
    expect(route.query.status).toBe('attention')
    expect(mocks.fetchServicesPage).toHaveBeenCalledWith(expect.objectContaining({ status: 'attention' }))
    expect(pill.attributes('aria-pressed')).toBe('true')
    expect(wrapper.find('[data-testid="filter-chip-status"]').exists()).toBe(false)

    await pill.trigger('click')
    await settle()
    expect(route.query.status).toBeUndefined()

    wrapper.unmount()
    mounted.pop()
    mocks.fetchServicesPage.mockResolvedValue({
      items: [sampleServices[0]],
      total: 1,
      page: 1,
      page_size: 50,
      counts: { all: 1, web: 1, port: 0, attention: 0 }
    })
    const healthyWrapper = mountPage()
    await settle()
    expect(healthyWrapper.find('[data-testid="services-attention-filter"]').exists()).toBe(false)
  })

  it('kind segment counts and the attention pill follow the other filters', async () => {
    mocks.fetchServicesPage.mockImplementation(async (params = {}) => {
      if (params.agentId === 'edge-1') {
        return {
          items: sampleServices.filter((service) => service.entry_agent_id === 'edge-1'),
          total: 2,
          page: 1,
          page_size: 50,
          counts: { all: 2, web: 0, port: 2, attention: 1 },
          facets: { tags: { game: 1, ssh: 1 } }
        }
      }
      return { items: sampleServices, total: 5, page: 1, page_size: 50, counts: { all: 5, web: 3, port: 2, attention: 3 }, facets: sampleFacets }
    })
    const wrapper = mountPage()
    await settle()
    const segments = () => wrapper.get('.filter-toolbar__segments')
    expect(segments().get('[data-value="all"]').text()).toContain('5')
    expect(segments().get('[data-value="web"]').text()).toContain('3')

    await chooseNode(wrapper, 'services-filter-agent', 'edge-1')
    expect(route.query.agent_id).toBe('edge-1')
    expect(listRequests().at(-1)).toMatchObject({ agentId: 'edge-1' })
    expect(segments().get('[data-value="all"]').text()).toContain('2')
    expect(segments().get('[data-value="port"]').text()).toContain('2')
    expect(wrapper.get('[data-testid="services-attention-filter"]').text()).toContain('(1)')
    // Every listed row has edge-1 as its entry node.
    const rows = wrapper.findAll('[data-testid^="service-row-"][data-testid$="1"], [data-testid="service-row-2"], [data-testid="service-row-5"]')
    expect(rows.length).toBeGreaterThan(0)
    for (const id of [2, 5]) {
      expect(wrapper.get(`[data-testid="service-row-${id}"] [data-testid="service-row-route"]`).text()).toContain('Edge HK')
    }
    expect(wrapper.find('[data-testid="service-row-1"]').exists()).toBe(false)
  })

  it('filters by entry node (agent_id, entry only), via node (via_agent_id), status, sort and debounced search, with chips and URL state', async () => {
    const wrapper = mountPage()
    await settle()

    await wrapper.get('.filter-toolbar__segments [data-value="port"]').trigger('click')
    await settle()
    expect(route.query.kind).toBe('port')

    await chooseNode(wrapper, 'services-filter-agent', 'edge-1')
    expect(route.query.agent_id).toBe('edge-1')
    expect(listRequests().at(-1)).toMatchObject({ agentId: 'edge-1', kind: 'port' })
    expect(listRequests().at(-1).viaAgentId).toBeUndefined()

    await chooseNode(wrapper, 'services-filter-via', 'local')
    expect(route.query.via_agent_id).toBe('local')
    expect(listRequests().at(-1)).toMatchObject({ agentId: 'edge-1', viaAgentId: 'local' })

    await chooseSelect(wrapper, 'services-filter-status', 'failed')
    expect(route.query.status).toBe('failed')
    await chooseSelect(wrapper, 'services-filter-sort', 'name')
    expect(route.query.sort).toBe('name')

    expect(wrapper.get('[data-testid="filter-chip-agent_id"]').text()).toContain('入口节点: Edge HK')
    expect(wrapper.get('[data-testid="filter-chip-via_agent_id"]').text()).toContain('经过节点: Local Master')
    expect(wrapper.find('[data-testid="filter-chip-status"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="filter-chip-sort"]').exists()).toBe(true)

    // Search is debounced: the URL changes only after 250ms.
    vi.useFakeTimers()
    const input = wrapper.get('[data-testid="filter-toolbar-search"]')
    await input.setValue('em')
    await input.setValue('emby')
    await nextTick()
    expect(route.query.q).toBeUndefined()
    await vi.advanceTimersByTimeAsync(260)
    vi.useRealTimers()
    await settle()
    expect(route.query.q).toBe('emby')
    expect(mocks.fetchServicesPage).not.toHaveBeenCalledWith(expect.objectContaining({ q: 'em' }))

    await wrapper.get('[data-testid="service-row-1"] [data-testid="service-row-tag"]').trigger('click')
    await settle()
    expect(route.query.tag).toBe('media')

    await wrapper.get('[data-testid="filter-chip-status"] button').trigger('click')
    await settle()
    expect(route.query.status).toBeUndefined()
    expect(route.query.agent_id).toBe('edge-1')

    await wrapper.get('[data-testid="services-summary-reset"]').trigger('click')
    await settle()
    expect(route.query.agent_id).toBeUndefined()
    expect(route.query.via_agent_id).toBeUndefined()
    expect(route.query.q).toBeUndefined()
    expect(route.query.tag).toBeUndefined()
    expect(route.query.sort).toBeUndefined()
    expect(route.query.kind).toBe('port')
  })

  it('keeps old agentId links working as the entry-node filter', async () => {
    route.query = { agentId: 'edge-1' }
    const wrapper = mountPage()
    await settle()
    expect(listRequests()[0]).toMatchObject({ agentId: 'edge-1' })
    expect(wrapper.get('[data-testid="filter-chip-agent_id"]').text()).toContain('Edge HK')
    await chooseSelect(wrapper, 'services-filter-status', 'failed')
    expect(route.query.agent_id).toBe('edge-1')
    expect(route.query.agentId).toBeUndefined()
  })

  it('folds the filter row behind the toggle at every width, which counts the active filters', async () => {
    route.query = { agent_id: 'edge-1', status: 'failed', sort: 'name' }
    const wrapper = mountPage()
    await settle()
    const toggle = wrapper.get('[data-testid="services-filter-toggle"]')
    const row = wrapper.get('[data-testid="services-filter-row"]')
    expect(toggle.attributes('aria-controls')).toBe(row.attributes('id'))
    expect(toggle.attributes('aria-expanded')).toBe('false')
    expect(toggle.text()).toContain('筛选')
    expect(toggle.attributes('aria-label')).toContain('3')
    // Folded by default so the list starts right below the toolbar; the
    // controls stay mounted.
    expect(row.classes()).toContain('services-list-page__filters--collapsed')
    expect(row.find('[data-testid="services-filter-agent"]').exists()).toBe(true)
    await toggle.trigger('click')
    expect(toggle.attributes('aria-expanded')).toBe('true')
    expect(row.classes()).not.toContain('services-list-page__filters--collapsed')
    // Active filters stay visible as chips while the row is folded.
    expect(wrapper.find('[data-testid="filter-chip-agent_id"]').exists()).toBe(true)
  })

  it('keeps the page explanation behind an InfoTip instead of a description line', async () => {
    const wrapper = mountPage()
    await settle()
    expect(wrapper.find('.page-header__description').exists()).toBe(false)
    const info = wrapper.get('[data-testid="services-page-info"] [data-testid="info-tip-trigger"]')
    expect(info.attributes('aria-label')).toBe('关于服务管理')
    await info.trigger('click')
    expect(wrapper.get('[data-testid="info-tip-bubble"]').text()).toContain('统一发布内网 Web 应用与 TCP/UDP 端口服务')
  })

  it('saves, applies and deletes saved views in localStorage nre_services_saved_views', async () => {
    route.query = { kind: 'port', agent_id: 'edge-1', status: 'failed' }
    const wrapper = mountPage()
    await settle()

    await wrapper.get('[data-testid="services-saved-views-trigger"]').trigger('click')
    await nextTick()
    await wrapper.get('[data-testid="services-view-name"]').setValue('HK failures')
    await wrapper.get('[data-testid="services-saved-views-panel"] form').trigger('submit')
    await nextTick()
    const stored = JSON.parse(localStorage.getItem(SAVED_VIEWS_KEY))
    expect(stored).toHaveLength(1)
    expect(stored[0]).toMatchObject({ name: 'HK failures', query: { kind: 'port', agent_id: 'edge-1', status: 'failed' } })
    // The current filters match the saved view, so the trigger shows its name.
    expect(wrapper.get('[data-testid="services-saved-views-trigger"]').text()).toContain('HK failures')
    await wrapper.get('[data-testid="services-saved-views-trigger"]').trigger('click')
    await nextTick()
    expect(wrapper.find('[data-testid="services-saved-views-panel"]').exists()).toBe(false)

    // Change the filters, then apply the view again.
    await wrapper.get('[data-testid="services-summary-reset"]').trigger('click')
    await settle()
    expect(route.query.agent_id).toBeUndefined()
    await wrapper.get('[data-testid="services-saved-views-trigger"]').trigger('click')
    await nextTick()
    await wrapper.get('[data-testid="services-view-apply-HK failures"]').trigger('click')
    await settle()
    expect(route.query).toEqual({ kind: 'port', agent_id: 'edge-1', status: 'failed' })
    expect(listRequests().at(-1)).toMatchObject({ kind: 'port', agentId: 'edge-1', status: 'failed' })

    await wrapper.get('[data-testid="services-saved-views-trigger"]').trigger('click')
    await nextTick()
    await wrapper.get('[data-testid="services-view-delete-HK failures"]').trigger('click')
    await nextTick()
    expect(JSON.parse(localStorage.getItem(SAVED_VIEWS_KEY))).toEqual([])
  })

  it('shows compact attention reasons and quick actions on non-healthy rows only', async () => {
    const cutoverService = {
      ...sampleServices[0],
      id: 6,
      name: 'Cutover App',
      status: 'pending',
      cutover: {
        mode: 'parallel', from_agent_id: 'local', to_agent_id: 'edge-1',
        new_entry_ready: true, old_entry_serving: true, awaiting_completion: true
      }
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
      page_size: 50,
      counts: { all: 7, web: 5, port: 2, attention: 4 }
    })

    const wrapper = mountPage()
    await settle()

    const blockedNotice = wrapper.get('[data-testid="service-row-3"] [data-testid="service-row-attention"]')
    expect(blockedNotice.text()).toContain('入口节点需升级')
    expect(blockedNotice.get('[data-testid="service-row-attention-action"]').attributes('href')).toBe('/agents/edge-old?service_id=3')

    const certNotice = wrapper.get('[data-testid="service-row-4"] [data-testid="service-row-attention"]')
    expect(certNotice.text()).toContain('HTTPS 证书异常')
    expect(certNotice.text()).not.toContain('ACME DNS challenge failed')
    await certNotice.get('[data-testid="service-row-attention-action"]').trigger('click')
    await settle()
    expect(mocks.retryService).toHaveBeenCalledWith(4, expect.any(Object))

    const failedNotice = wrapper.get('[data-testid="service-row-5"] [data-testid="service-row-attention"]')
    await failedNotice.get('[data-testid="service-row-attention-action"]').trigger('click')
    await settle()
    expect(mocks.retryService).toHaveBeenCalledWith(5, expect.any(Object))

    const cutoverNotice = wrapper.get('[data-testid="service-row-6"] [data-testid="service-row-attention"]')
    expect(cutoverNotice.text()).toContain('并行运行')
    expect(cutoverNotice.get('[data-testid="service-row-attention-action"]').text()).toContain('处理切换')

    const degradedNotice = wrapper.get('[data-testid="service-row-7"] [data-testid="service-row-attention"]')
    await degradedNotice.get('[data-testid="service-row-attention-action"]').trigger('click')
    expect(mocks.routerPush).toHaveBeenCalledWith({
      name: 'service-detail',
      params: { id: '7' },
      query: { tab: 'diagnostics', run: '1' }
    })
  })

  it('hides the redundant node name and 直连 badge on single-node fleets', async () => {
    fleetTotal = 1
    upgradeTotal = 0
    mocks.fetchServicesPage.mockResolvedValue({
      items: [
        { ...sampleServices[0], id: 11, name: 'Direct Web', routing: { path_mode: 'direct' }, path: { mode: 'direct', determined: true } },
        { ...sampleServices[0], id: 12, name: 'Relay Web', routing: { path_mode: 'relay', relay_layers: [[10]] }, path: { mode: 'relay', determined: true } }
      ],
      total: 2,
      page: 1,
      page_size: 50,
      counts: { all: 2, web: 2, port: 0, attention: 0 }
    })

    const wrapper = mountPage()
    await settle()

    const directRow = wrapper.get('[data-testid="service-row-11"]')
    expect(directRow.get('[data-testid="service-row-backend"]').text()).toContain('http://127.0.0.1:8096')
    expect(directRow.find('[data-testid="service-row-cert"]').exists()).toBe(true)
    expect(directRow.get('[data-testid="service-row-route"]').text()).not.toContain('Local Master')
    expect(directRow.text()).not.toContain('直连')
    expect(wrapper.get('[data-testid="service-row-12"]').text()).toContain('Relay')

    await wrapper.get('[data-testid="services-view-cards"]').trigger('click')
    await nextTick()
    expect(wrapper.get('[data-testid="service-card-11"]').find('[data-testid="service-card-nodes"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="service-card-12"]').find('[data-testid="service-card-nodes"]').exists()).toBe(true)
  })

  it('opens the workbench drawer for create, edit (from the ⋯ menu, keeping filters) and clone from row and card menus', async () => {
    route.query = { kind: 'web', q: 'emby' }
    const wrapper = mountPage()
    await settle()

    await wrapper.get('[data-testid="services-create"]').trigger('click')
    await settle()
    expect(mocks.routerPush).not.toHaveBeenCalled()
    const createDrawer = document.body.querySelector('[data-testid="service-workbench-drawer"]')
    expect(createDrawer.textContent).toContain('发布新服务')
    createDrawer.querySelector('.drawer__close').click()
    await settle()

    await openRowMenu(wrapper, 1, '编辑')
    expect(mocks.routerPush).not.toHaveBeenCalled()
    expect(route.query).toEqual({ kind: 'web', q: 'emby' })
    const drawer = document.body.querySelector('[data-testid="service-workbench-drawer"]')
    expect(drawer.textContent).toContain('编辑服务')
    expect(drawer.textContent).toContain('Emby Cinema')
    drawer.querySelector('.drawer__close').click()
    await settle()
    expect(route.query).toEqual({ kind: 'web', q: 'emby' })

    await openRowMenu(wrapper, 1, '复制服务')
    const cloneDrawer = document.body.querySelector('[data-testid="service-workbench-drawer"]')
    expect(cloneDrawer.textContent).toContain('复制服务')
    expect(cloneDrawer.querySelector('[data-testid="workbench-clone-notice"]')).not.toBeNull()
    expect(cloneDrawer.querySelector('[data-testid="wizard-service-name-input"] input')?.value).toContain('Emby Cinema')
    expect(cloneDrawer.querySelector('[data-testid="frontend-host-input"] input')?.value).toBe('')
    cloneDrawer.querySelector('.drawer__close').click()
    await settle()

    await wrapper.get('[data-testid="services-view-cards"]').trigger('click')
    await nextTick()
    await wrapper.get('[data-testid="service-card-2"] .base-menu__trigger').trigger('click')
    await nextTick()
    ;[...document.body.querySelectorAll('[role="menuitem"]')].find((el) => el.textContent.includes('复制服务')).click()
    await settle()
    const cardCloneDrawer = document.body.querySelector('[data-testid="service-workbench-drawer"]')
    expect(cardCloneDrawer.textContent).toContain('复制服务')
    expect(cardCloneDrawer.querySelector('[data-testid="port-listen-port-input"] input')?.value).toBe('')
  })

  it('defaults to 50 per page and keeps 20/50/100', async () => {
    mocks.fetchServicesPage.mockResolvedValue({
      items: sampleServices,
      total: 120,
      page: 1,
      page_size: 50,
      counts: { all: 120, web: 80, port: 40, attention: 3 }
    })
    const wrapper = mountPage()
    await settle()

    expect(listRequests()[0]).toMatchObject({ pageSize: 50 })
    expect(wrapper.get('[data-testid="services-pagination"]').text()).toContain('1/3')
    await wrapper.get('[data-testid="services-next-page"]').trigger('click')
    await settle()
    expect(route.query.page).toBe('2')

    await wrapper.get('[data-testid="services-page-size"] .base-select__trigger').trigger('click')
    await nextTick()
    document.body.querySelector('.base-select__option[data-value="100"]').click()
    await settle()
    expect(route.query.page_size).toBe('100')
    expect(route.query.page).toBeUndefined()
    expect(mocks.fetchServicesPage).toHaveBeenCalledWith(expect.objectContaining({ pageSize: 100 }))
  })

  it('shows a skeleton during the first load instead of the empty state', async () => {
    let resolvePage
    mocks.fetchServicesPage.mockImplementationOnce(() => new Promise((resolve) => {
      resolvePage = resolve
    }))

    const wrapper = mountPage()
    await nextTick()
    expect(wrapper.find('[data-testid="services-empty"]').exists()).toBe(false)
    expect(wrapper.find('.skeleton-list, [class*="skeleton"]').exists()).toBe(true)

    resolvePage({ items: [], total: 0, page: 1, page_size: 50, counts: { all: 0, web: 0, port: 0, attention: 0 } })
    await settle()
    expect(wrapper.find('[data-testid="services-empty"]').exists()).toBe(true)
  })

  it('single delete from bulk mode shows the dedicated listener cleanup from listener options and exits bulk mode', async () => {
    const successSpy = vi.spyOn(messageStore, 'success').mockImplementation(() => {})
    try {
      const wrapper = mountPage()
      await settle()

      expect(wrapper.find('[data-testid="resource-row-select"]').exists()).toBe(false)
      await wrapper.get('[data-testid="services-bulk-toggle"]').trigger('click')
      await nextTick()
      await wrapper.findAll('[data-testid="resource-row-select"]')[0].setValue(true)
      await nextTick()
      await wrapper.get('[data-bulk-action="delete"]').trigger('click')
      await settle()

      // Names come from /relay-listeners/options?ids, sharing from one /services?relay_listener_id=… lookup.
      expect(mocks.fetchRelayListenerOptions).toHaveBeenCalledWith(expect.objectContaining({ ids: ['10'] }))
      expect(sharingRequests()).toEqual([expect.objectContaining({ relayListenerIds: [10], page: 1, pageSize: 100 })])
      const cleanedText = document.body.querySelector('[data-testid="service-delete-cleaned"]')?.textContent || ''
      const retainedText = document.body.querySelector('[data-testid="service-delete-retained"]')?.textContent || ''
      expect(cleanedText).toContain('svc-1-relay (#10)')
      expect(retainedText).not.toContain('Relay 监听器')

      document.body.querySelector('[data-testid="service-delete-confirm"]').click()
      await settle()
      expect(mocks.deleteService).toHaveBeenCalledWith(1, expect.any(Object))
      expect(successSpy).toHaveBeenCalledWith('已提交服务删除任务')
      expect(wrapper.find('[data-bulk-action="delete"]').exists()).toBe(false)
    } finally {
      successSpy.mockRestore()
    }
  })

  it('switches between list and card views, persists the choice, and maps the legacy table value to the list', async () => {
    localStorage.setItem('nre_services_view_mode', 'table')
    const wrapper = mountPage()
    await settle()

    expect(wrapper.find('[data-testid="services-data-table"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="services-view-list"]').attributes('aria-pressed')).toBe('true')

    await wrapper.get('[data-testid="services-view-cards"]').trigger('click')
    await nextTick()
    expect(wrapper.find('[data-testid="services-cards-grid"]').exists()).toBe(true)
    expect(localStorage.getItem('nre_services_view_mode')).toBe('cards')
    expect(wrapper.get('[data-testid="service-card-1"]').text()).toContain('运行中')
    expect(wrapper.get('[data-testid="service-card-1"]').text()).toContain('3.00 KiB')
    expect(wrapper.get('[data-testid="service-card-2"] [data-testid="service-card-traffic-nodata"]').text()).toContain('无数据')
    expect(wrapper.get('[data-testid="service-card-3"]').text()).toContain('需升级')

    await wrapper.get('[data-testid="services-view-list"]').trigger('click')
    await nextTick()
    expect(wrapper.find('[data-testid="services-data-table"]').exists()).toBe(true)
    expect(localStorage.getItem('nre_services_view_mode')).toBe('list')
  })

  it('says so in the delete preview when the bounded sharing lookup could not read every sharing service', async () => {
    const defaultImpl = mocks.fetchServicesPage.getMockImplementation()
    mocks.fetchServicesPage.mockImplementation(async (params = {}) => {
      if (!params.relayListenerIds) return defaultImpl(params)
      const items = Array.from({ length: params.pageSize }, (_, index) => ({ id: 1000 + params.page * params.pageSize + index, kind: 'web', name: `peer-${index}`, routing: { relay_layers: [[10]] } }))
      return { items, total: 100000, page: params.page, page_size: params.pageSize, counts: { all: 100000, web: 100000, port: 0, attention: 0 } }
    })
    const wrapper = mountPage()
    await settle()
    await wrapper.get('[data-testid="services-bulk-toggle"]').trigger('click')
    await nextTick()
    await wrapper.findAll('[data-testid="resource-row-select"]')[0].setValue(true)
    await nextTick()
    await wrapper.get('[data-bulk-action="delete"]').trigger('click')
    await settle()

    // Paged only up to the bound, never one request per listener.
    expect(sharingRequests().map((params) => params.page)).toEqual([1, 2, 3, 4, 5])
    expect(sharingRequests().every((params) => params.relayListenerIds.join(',') === '10')).toBe(true)
    expect(document.body.querySelector('[data-testid="service-delete-sharing-incomplete"]')?.textContent || '').toContain('未能检查全部共用这些 Relay 监听器的服务')
    document.body.querySelector('[data-testid="service-delete-cancel"]').click()
    await settle()
  })

  it('supports bulk disable with partial-failure selection and bulk delete with shared listeners retained', async () => {
    const wrapper = mountPage()
    await settle()

    await wrapper.get('[data-testid="services-bulk-toggle"]').trigger('click')
    await nextTick()
    const checkboxes = wrapper.findAll('[data-testid="resource-row-select"]')
    await checkboxes[0].setValue(true)
    await checkboxes[1].setValue(true)
    await nextTick()

    mocks.batchServices.mockResolvedValueOnce({
      action: 'disable',
      items: [{ id: 1, ok: true }, { id: 2, ok: false, error: 'node offline' }],
      succeeded: 1,
      failed: 1
    })
    await wrapper.get('[data-bulk-action="disable"]').trigger('click')
    await settle()
    expect(mocks.batchServices).toHaveBeenCalledWith('disable', [1, 2], expect.any(Object))
    expect(wrapper.findAll('[data-testid="resource-row-select"]').filter((box) => box.element.checked)).toHaveLength(1)

    await wrapper.get('[data-bulk-action="disable"]').trigger('click')
    await settle()
    expect(wrapper.find('[data-bulk-action="disable"]').exists()).toBe(false)

    await wrapper.get('[data-testid="services-bulk-toggle"]').trigger('click')
    await nextTick()
    const boxesAgain = wrapper.findAll('[data-testid="resource-row-select"]')
    await boxesAgain[0].setValue(true)
    await boxesAgain[1].setValue(true)
    await nextTick()
    mocks.fetchServicesPage.mockClear()
    await wrapper.get('[data-bulk-action="delete"]').trigger('click')
    await settle()

    // Three listeners (10, 20, 21) → one batched sharing lookup, not one per listener.
    expect(sharingRequests()).toEqual([expect.objectContaining({ relayListenerIds: [10, 20, 21], page: 1 })])
    expect(document.body.querySelector('[data-testid="service-delete-sharing-incomplete"]')).toBeNull()
    const modalText = document.body.textContent || ''
    expect(modalText).toContain('批量删除 2 个服务')
    expect(modalText).toContain('https://emby.example.com')
    expect(modalText).toContain('保留的共享资源')
    expect(modalText).toContain('shared-relay')

    document.body.querySelector('[data-testid="service-delete-confirm"]').click()
    await settle()
    expect(mocks.batchServices).toHaveBeenCalledWith('delete', [1, 2], expect.any(Object))
  })

  it('selects cards in bulk mode in the card view too', async () => {
    localStorage.setItem('nre_services_view_mode', 'cards')
    const wrapper = mountPage()
    await settle()
    await wrapper.get('[data-testid="services-bulk-toggle"]').trigger('click')
    await nextTick()
    await wrapper.findAll('[data-testid="service-card-checkbox"]')[0].setValue(true)
    await nextTick()
    await wrapper.get('[data-bulk-action="enable"]').trigger('click')
    await settle()
    expect(mocks.batchServices).toHaveBeenCalledWith('enable', [1], expect.any(Object))
  })

  it('hides the traffic column when traffic stats are disabled', async () => {
    mocks.fetchSystemInfo.mockResolvedValue({ traffic_stats_enabled: false })
    const wrapper = mountPage()
    await settle()
    expect(wrapper.find('[data-testid="service-row-traffic"]').exists()).toBe(false)
    expect(mocks.fetchTrafficSummary).not.toHaveBeenCalled()
  })

  it('shows the upgrade notice from /agents/options?status=upgrade as one dismissible line remembered for the session', async () => {
    const wrapper = mountPage()
    await settle()

    expect(mocks.fetchAgentOptions).toHaveBeenCalledWith(expect.objectContaining({ status: 'upgrade', pageSize: 1 }))
    const notice = wrapper.get('[data-testid="services-upgrade-banner"]')
    expect(notice.text()).toContain('1')
    expect(notice.get('[data-testid="services-upgrade-link"]').attributes('href')).toBe('/agents')
    await notice.get('[data-testid="services-upgrade-dismiss"]').trigger('click')
    expect(wrapper.find('[data-testid="services-upgrade-banner"]').exists()).toBe(false)
    expect(sessionStorage.getItem('nre_services_upgrade_notice_dismissed')).toBe('1')

    wrapper.unmount()
    mounted.pop()
    const again = mountPage()
    await settle()
    expect(again.find('[data-testid="services-upgrade-banner"]').exists()).toBe(false)
  })

  it.each([
    [{ all: 0, online: 0, upgrade: 0 }, '先接入一台节点'],
    [{ all: 1, online: 0, offline: 1, upgrade: 0 }, '恢复在线节点'],
    [{ all: 1, online: 0, pending: 1, upgrade: 0 }, '检查节点状态'],
    [{ all: 1, online: 0, failed: 1, upgrade: 0 }, '检查节点状态'],
    [{ all: 1, online: 1, upgrade: 1 }, '先升级节点，再发布服务']
  ])('directs a first-time publisher to the missing prerequisite for %o', async (counts, title) => {
    mocks.fetchServicesPage.mockResolvedValue({ items: [], total: 0, counts: { all: 0 } })
    mocks.fetchAgentOptions.mockResolvedValue({ items: [], counts, total: counts.online })
    const wrapper = mountPage()
    await settle()
    const action = wrapper.get('[data-testid="services-node-required"]')
    expect(action.text()).toContain(title)
    expect(action.getComponent({ name: 'BaseButton' }).props('to').query.status)
      .toBe(counts.offline ? 'offline' : undefined)
    expect(wrapper.find('[data-testid="services-starter-grid"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="services-create"]').exists()).toBe(false)
  })

  it.each([
    ['online', '先升级节点，再发布服务'],
    ['offline', ''],
    [null, '检查节点状态']
  ])('checks which node needs an upgrade in a mixed fleet (%s)', async (status, title) => {
    mocks.fetchServicesPage.mockResolvedValue({ items: [], total: 0, counts: { all: 0 } })
    const counts = { all: 2, online: 1, offline: 1, upgrade: 1 }
    mocks.fetchAgentOptions.mockImplementation(async params => ({
      items: params.status === 'upgrade' && status ? [{ id: 'old', status }] : [],
      counts,
      total: 1
    }))
    const wrapper = mountPage()
    await settle()
    if (title) expect(wrapper.get('[data-testid="services-node-required"]').text()).toContain(title)
    expect(wrapper.find('[data-testid="services-example-web"]').exists()).toBe(!title)
  })

  it('retries a failed upgrade sample and restores the first service starters', async () => {
    mocks.fetchServicesPage.mockResolvedValue({ items: [], total: 0, counts: { all: 0 } })
    const counts = { all: 2, online: 1, offline: 1, upgrade: 1 }
    let attempts = 0
    mocks.fetchAgentOptions.mockImplementation(async params => {
      if (params.status !== 'upgrade') return { items: [], counts, total: 1 }
      if (++attempts === 1) throw new Error('temporarily unavailable')
      return { items: [{ id: 'old', status: 'offline' }], counts, total: 1 }
    })
    const wrapper = mountPage()
    await settle()
    expect(wrapper.find('[data-testid="services-example-web"]').exists()).toBe(false)
    await wrapper.get('[data-testid="services-fleet-error"] button').trigger('click')
    await settle()
    expect(attempts).toBe(2)
    expect(wrapper.find('[data-testid="services-fleet-error"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="services-example-web"]').exists()).toBe(true)
  })

  it('renders the true empty state with starters, and a filtered empty state with a clear action', async () => {
    mocks.fetchServicesPage.mockResolvedValue({ items: [], total: 0, page: 1, page_size: 50, counts: { all: 0, web: 0, port: 0, attention: 0 } })

    const wrapper = mountPage()
    await settle()

    expect(wrapper.find('[data-testid="services-empty"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="services-example-emby"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="services-example-emby"]').text()).toContain('推荐')
    expect(wrapper.get('[data-testid="services-example-emby"]').text()).toContain('自动 HTTPS')
    expect(wrapper.find('[data-testid="services-example-web"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="services-example-port"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="services-filters"]').exists()).toBe(false)

    await wrapper.get('[data-testid="services-example-emby"]').trigger('click')
    await settle()
    const embyDrawer = document.body.querySelector('[data-testid="service-workbench-drawer"]')
    expect(embyDrawer.querySelector('[data-testid="workbench-preset-banner"]')).not.toBeNull()
    expect(embyDrawer.querySelector('[data-testid="workbench-preset-pills"]')?.textContent).toContain('Rillight')
    embyDrawer.querySelector('.drawer__close').click()
    await settle()

    await wrapper.get('[data-testid="services-example-proxy"]').trigger('click')
    await settle()
    const drawer = document.body.querySelector('[data-testid="service-workbench-drawer"]')
    expect(drawer.querySelector('[data-testid="wizard-proxy-no-backend"]')).not.toBeNull()
    expect(drawer.querySelector('[data-testid="port-listen-port-input"] input')?.value).toBe('1080')
    drawer.querySelector('.drawer__close').click()
    await settle()

    mocks.fetchServicesPage.mockResolvedValue({ items: [], total: 0, page: 1, page_size: 50, counts: { all: 5, web: 3, port: 2, attention: 0 } })
    route.query = { q: 'nonexistent' }
    await settle()
    expect(wrapper.find('[data-testid="services-filtered-empty"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="services-filters"]').exists()).toBe(true)
    await wrapper.get('[data-testid="services-empty-clear-btn"]').trigger('click')
    await settle()
    expect(route.query.q).toBeUndefined()
  })

  it('captures / on window before document listeners to focus list search, respecting open modals and showing the shortcut hint', async () => {
    const wrapper = mountPage()
    await settle()

    expect(wrapper.get('[data-testid="filter-toolbar-search-shortcut"]').text()).toBe('/')

    const documentSpy = vi.fn()
    document.addEventListener('keydown', documentSpy)
    try {
      const event = new KeyboardEvent('keydown', { key: '/', bubbles: true, cancelable: true })
      document.body.dispatchEvent(event)
      expect(event.defaultPrevented).toBe(true)
      expect(documentSpy).not.toHaveBeenCalled()
      expect(document.activeElement).toBe(wrapper.get('[data-testid="filter-toolbar-search"]').element)

      // While another modal is open, / passes through to document listeners instead of stealing focus.
      wrapper.get('[data-testid="filter-toolbar-search"]').element.blur()
      pushModal('test-global-search')
      const modalEvent = new KeyboardEvent('keydown', { key: '/', bubbles: true, cancelable: true })
      document.body.dispatchEvent(modalEvent)
      expect(modalEvent.defaultPrevented).toBe(false)
      expect(documentSpy).toHaveBeenCalledTimes(1)
      expect(document.activeElement).not.toBe(wrapper.get('[data-testid="filter-toolbar-search"]').element)
    } finally {
      document.removeEventListener('keydown', documentSpy)
    }
  })

  it('shows a live matched result summary when searching or filtering and allows one-click reset and node click filtering', async () => {
    const wrapper = mountPage()
    await settle()

    expect(wrapper.find('[data-testid="services-search-summary"]').exists()).toBe(false)

    // Clicking entry node name in row filters by entry node
    await wrapper.get('[data-testid="service-row-2"] [data-testid="service-row-node-filter"]').trigger('click')
    await settle()
    expect(route.query.agent_id).toBe('edge-1')
    expect(wrapper.get('[data-testid="services-search-summary"]').text()).toContain('匹配 5 个服务')

    // Active search shows keyword in summary
    route.query = { q: 'emby' }
    await settle()
    expect(wrapper.get('[data-testid="services-search-summary"]').text()).toContain('匹配 5 个服务')
    expect(wrapper.get('[data-testid="services-search-summary"]').text()).toContain('emby')

    // One-click reset clears active search & filters
    await wrapper.get('[data-testid="services-summary-reset"]').trigger('click')
    await settle()
    expect(route.query.q).toBeUndefined()
    expect(wrapper.find('[data-testid="services-search-summary"]').exists()).toBe(false)

    // Clicking entry node name in card view also filters by entry node
    await wrapper.get('[data-testid="services-view-cards"]').trigger('click')
    await nextTick()
    await wrapper.get('[data-testid="service-card-2"] [data-testid="service-card-nodes"]').trigger('click')
    await settle()
    expect(route.query.agent_id).toBe('edge-1')
  })

  it('summarizes active search and filters in the filtered empty state', async () => {
    mocks.fetchServicesPage.mockResolvedValue({ items: [], total: 0, page: 1, page_size: 50, counts: { all: 5, web: 3, port: 2, attention: 0 } })
    route.query = { q: 'missing-app', kind: 'web', status: 'failed' }
    const wrapper = mountPage()
    await settle()

    const empty = wrapper.get('[data-testid="services-filtered-empty"]')
    expect(empty.text()).toContain('未找到与「missing-app」匹配的服务')
    expect(empty.text()).toContain('网站')
    expect(empty.text()).toContain('失败')
    await wrapper.get('[data-testid="services-empty-clear-btn"]').trigger('click')
    await settle()
    expect(route.query.q).toBeUndefined()
    expect(route.query.kind).toBeUndefined()
    expect(route.query.status).toBeUndefined()
  })

  it('preselects the active entry-node list filter when opening the create service drawer', async () => {
    route.query = { agent_id: 'edge-1' }
    const wrapper = mountPage()
    await settle()

    await wrapper.get('[data-testid="services-create"]').trigger('click')
    await settle()

    const trigger = document.body.querySelector('[data-testid="wizard-entry-agent-select"] .resource-picker__trigger')
    expect(trigger).not.toBeNull()
    expect(trigger.textContent).toContain('Edge HK')
  })

  it('renders in en-US with zero leaked Chinese across rows, filters, views, cards, drawer, delete modal and starters', async () => {
    setLocale('en-US', { persist: false })
    const wrapper = mountPage()
    await settle()

    expect(wrapper.text()).toContain('Publish Service')
    expect(wrapper.text()).toContain('Needs attention (3)')
    expect(wrapper.text()).toContain('Upgrade needed')
    expect(wrapper.text()).toContain('No data')
    expect(collectLeakedChinese(wrapper.element)).toEqual([])

    await wrapper.get('[data-testid="services-saved-views-trigger"]').trigger('click')
    await nextTick()
    expect(collectLeakedChinese(wrapper.element)).toEqual([])
    await wrapper.get('[data-testid="services-saved-views-trigger"]').trigger('click')

    await openRowMenu(wrapper, 1, 'Edit')
    expect(document.body.textContent).toContain('Edit Service')
    expect(collectLeakedChinese(document.body)).toEqual([])
    document.body.querySelector('.drawer__close').click()
    await settle()

    await wrapper.get('[data-testid="services-view-cards"]').trigger('click')
    await nextTick()
    expect(collectLeakedChinese(wrapper.element)).toEqual([])

    await wrapper.get('[data-testid="services-bulk-toggle"]').trigger('click')
    await nextTick()
    await wrapper.findAll('[data-testid="service-card-checkbox"]')[1].setValue(true)
    await nextTick()
    await wrapper.get('[data-bulk-action="delete"]').trigger('click')
    await settle()
    expect(document.body.textContent).toContain('Shared resources kept')
    expect(collectLeakedChinese(document.body)).toEqual([])
    document.body.querySelector('[data-testid="service-delete-cancel"]').click()
    await nextTick()

    wrapper.unmount()
    mounted.pop()
    mocks.fetchServicesPage.mockResolvedValue({ items: [], total: 0, page: 1, page_size: 50, counts: { all: 0, web: 0, port: 0, attention: 0 } })
    const emptyWrapper = mountPage()
    await settle()
    expect(emptyWrapper.get('[data-testid="services-example-web"]').text()).toContain('Web Service')
    expect(collectLeakedChinese(emptyWrapper.element)).toEqual([])
  })
})
