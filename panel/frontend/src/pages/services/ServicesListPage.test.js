import { monitoredService } from '../../components/service/list/__fixtures__/monitoredService.js'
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
import { serviceNeedsAttention } from '../../api/serviceModel.js'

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
// 0 keeps the rows in server order, without the group on top.
let attentionTotal = 3

function mountPage(attachTo = document.body) {
  const queryClient = new QueryClient({
    defaultOptions: {
      queries: { retry: false, staleTime: 0 },
      mutations: { retry: false }
    }
  })
  queryClients.push(queryClient)
  const wrapper = mount(ServicesListPage, {
    attachTo,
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

const currentActor = ref(null)
const resolvingIdentity = ref(false)
vi.mock('../../context/useAccessControl.js', () => ({
  useAccessControl: () => ({ actor: currentActor, loading: resolvingIdentity })
}))

beforeEach(() => {
  currentActor.value = null
  resolvingIdentity.value = false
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
  attentionTotal = 3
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
    const rows = params.status === 'attention' ? sampleServices.filter(serviceNeedsAttention) : sampleServices
    return {
      items: rows.slice(0, params.pageSize || 50),
      total: rows.length,
      page: 1,
      page_size: 50,
      counts: { all: 5, web: 3, port: 2, attention: attentionTotal },
      facets: sampleFacets
    }
  })
  // Match the real Go backend & devMocks contract: GET /services/{id} returns a
  // ServiceView without the list-only `traffic` field.
  mocks.fetchService.mockImplementation(async (id) => {
    const found = sampleServices.find((item) => String(item.id) === String(id)) || sampleServices[0]
    const { traffic: _listOnlyTraffic, ...serviceView } = found
    return serviceView
  })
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

// Bulk, layout, sorting and saved views live in the toolbar's "More" menu.
async function chooseMore(wrapper, entry) {
  await wrapper.get('[data-testid="list-more-trigger"]').trigger('click')
  await nextTick()
  const item = document.body.querySelector(`[data-testid="list-more-${entry}"]`)
  expect(item, `more entry ${entry}`).not.toBeNull()
  item.click()
  await nextTick()
  await nextTick()
}

async function openFilters(wrapper) {
  if (wrapper.find('[data-testid="services-filter-agent"]').exists()) return
  await wrapper.get('[data-testid="filter-toolbar-trigger"]').trigger('click')
  await nextTick()
}

async function chooseSelect(wrapper, testId, value) {
  if (testId.startsWith('services-filter-')) await openFilters(wrapper)
  await wrapper.get(`[data-testid="${testId}"] .base-select__trigger`).trigger('click')
  await nextTick()
  const option = document.body.querySelector(`.base-select__option[data-value="${value}"]`)
  expect(option, `${testId}=${value}`).not.toBeNull()
  option.click()
  await settle()
}

async function chooseNode(wrapper, testId, agentId) {
  await openFilters(wrapper)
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

async function confirmDisable() {
  await settle()
  expect(document.body.querySelector('[data-testid="service-disable-impact"]')).not.toBeNull()
  const apply = document.body.querySelector('[data-testid="apply-service-action"]')
  expect(apply.disabled).toBe(false)
  apply.click()
  await settle()
}
function listRequests() {
  return mocks.fetchServicesPage.mock.calls.map(([params]) => params).filter((params) => !params.relayListenerIds)
}

function sharingRequests() {
  return mocks.fetchServicesPage.mock.calls.map(([params]) => params).filter((params) => params.relayListenerIds)
}

describe('ServicesListPage', () => {
  it('waits for initial access without flashing a denial or showing writes and reports a denied read without retrying it', async () => {
    resolvingIdentity.value = true
    const wrapper = mountPage()
    await settle()
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="services-create"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="service-row-1"]').exists()).toBe(false)
    currentActor.value = { permissions: [] }
    resolvingIdentity.value = false
    await settle()
    expect(wrapper.get('[role="alert"]').find('button').exists()).toBe(false)
    currentActor.value = { permissions: ['resource.read'] }
    await settle()
    expect(wrapper.find('[data-testid="service-row-1"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="services-create"]').exists()).toBe(false)
  })

  it('withdraws bulk and write actions on role change but keeps inspection and log navigation', async () => {
    const wrapper = mountPage()
    await settle()
    await wrapper.get('[data-testid="services-select"]').trigger('click')
    await wrapper.get('[data-testid="service-row-1"] [data-testid="resource-row-select"]').setValue(true)
    currentActor.value = { permissions: ['resource.read'] }
    await settle()
    for (const name of ['services-create', 'services-select', 'resource-row-select']) {
      expect(wrapper.find('[data-testid="' + name + '"]').exists()).toBe(false)
    }
    const row = wrapper.get('[data-testid="service-row-1"]')
    await row.get('[data-testid="service-row-inspect"]').trigger('click')
    await settle()
    expect(document.querySelector('[data-testid="quick-inspect-edit"]')).toBeNull()
    expect(document.querySelector('[data-testid="quick-inspect-diagnose"]')).toBeNull()
    document.querySelector('[data-testid="quick-inspect-logs"]').click()
    await settle()
    expect(mocks.routerPush).toHaveBeenCalledWith({ path: '/logs', query: { service_id: '1' } })
    expect(mocks.batchServices).not.toHaveBeenCalled()
  })

  it('expands extra tags for filtering, keeping Escape local to the expanded group or row menu', async () => {
    const wrapper = mountPage()
    await settle()
    await chooseMore(wrapper, 'bulk')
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

  it('requires a separate confirmation for a single unversioned disable and allows cancellation', async () => {
    const wrapper = mountPage()
    await settle()
    expect(wrapper.find('[data-testid="service-row-1"] [role="switch"]').exists()).toBe(false)
    await openRowMenu(wrapper, 1, '停用服务')
    expect(mocks.patchService).not.toHaveBeenCalled()
    expect(document.body.querySelector('[data-testid="service-disable-impact"]').textContent).toContain('停用')
    const cancel = [...document.body.querySelectorAll('[role="dialog"] button')].find(button => button.textContent.includes('取消'))
    cancel.click()
    await settle()
    expect(mocks.patchService).not.toHaveBeenCalled()
    await openRowMenu(wrapper, 1, '停用服务')
    await confirmDisable()
    expect(mocks.patchService).toHaveBeenCalledTimes(1)
    expect(mocks.patchService).toHaveBeenCalledWith(1, { enabled: false }, expect.any(Object))
  })

  it('retains relay and egress filters in both list requests until explicitly cleared', async () => {
    route.query = { relay_listener_id: '10', egress_profile_id: '3', via_agent_id: 'local' }
    const wrapper = mountPage()
    await settle()
    const rows = listRequests()
    expect(rows.some(row => row.status === 'attention')).toBe(true)
    expect(rows.every(row => String(row.relayListenerId) === '10' && String(row.egressProfileId) === '3')).toBe(true)
    expect(wrapper.get('[data-testid="filter-toolbar-chips"]').text()).toContain('中继监听器 #10')
    expect(wrapper.get('[data-testid="filter-toolbar-chips"]').text()).toContain('出口配置 #3')
    await wrapper.get('[data-testid="services-summary-reset"]').trigger('click')
    await settle()
    expect(route.query).toEqual({})
    expect(listRequests().at(-1).relayListenerId).toBeUndefined()
    expect(listRequests().at(-1).egressProfileId).toBeUndefined()
  })

  it('reconfirms only the two failures after a five-service change', async () => {
    const items = [1, 2, 3, 4, 5].map(id => ({ ...sampleServices[0], id, name: 'Service ' + id }))
    mocks.fetchServicesPage.mockResolvedValue({ items, total: 5, page: 1, page_size: 50 })
    mocks.fetchService.mockImplementation(async id => items[Number(id) - 1])
    const wrapper = mountPage()
    await settle()
    await chooseMore(wrapper, 'bulk')
    const boxes = wrapper.findAll('[data-testid="resource-row-select"]')
    for (const box of boxes) await box.setValue(true)
    mocks.batchServices.mockResolvedValueOnce({
      items: items.map(({ id }) => id % 2 ? { id, ok: true } : { id, ok: false, error: 'disconnected ' + id }),
      succeeded: 3, failed: 2
    }).mockResolvedValueOnce({ items: [{ id: 2, ok: true }, { id: 4, ok: true }], succeeded: 2, failed: 0 })
    await wrapper.get('[data-bulk-action="disable"]').trigger('click')
    await confirmDisable()
    expect(mocks.batchServices).toHaveBeenCalledWith('disable', [1, 2, 3, 4, 5], expect.any(Object))
    expect(boxes.map(box => box.element.checked)).toEqual([false, true, false, true, false])
    await wrapper.get('[data-testid="services-batch-retry-failed"]').trigger('click')
    expect(mocks.batchServices).toHaveBeenCalledTimes(1)
    await confirmDisable()
    expect(mocks.batchServices).toHaveBeenLastCalledWith('disable', [2, 4], expect.any(Object))
    expect(wrapper.find('[data-testid="services-batch-failure-notice"]').exists()).toBe(false)
  })

  it('only retries failed services and preserves unrelated new selections', async () => {
    attentionTotal = 0
    const wrapper = mountPage()
    await settle()
    await chooseMore(wrapper, 'bulk')
    const boxes = wrapper.findAll('[data-testid="resource-row-select"]')
    await boxes[0].setValue(true)
    await boxes[1].setValue(true)
    mocks.batchServices.mockResolvedValueOnce({
      items: [{ id: 1, ok: true }, { id: 2, ok: false, error: 'agent disconnected' }],
      succeeded: 1, failed: 1
    })
    await wrapper.get('[data-bulk-action="disable"]').trigger('click')
    await confirmDisable()
    await boxes[2].setValue(true)
    await boxes[1].setValue(false)
    expect(wrapper.find('[data-testid="services-batch-retry-failed"]').exists()).toBe(false)
    await boxes[1].setValue(true)
    await wrapper.get('[data-testid="services-batch-retry-failed"]').trigger('click')
    await confirmDisable()
    expect(mocks.batchServices).toHaveBeenLastCalledWith('disable', [2], expect.any(Object))
    expect(boxes[2].element.checked).toBe(true)
    expect(boxes[1].element.checked).toBe(false)
    expect(wrapper.find('[data-testid="services-batch-failure-notice"]').exists()).toBe(false)
  })

  it('only confirms the failed target on a deletion retry even when another service was checked', async () => {
    attentionTotal = 0
    const wrapper = mountPage()
    await settle()
    await chooseMore(wrapper, 'bulk')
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
    await chooseMore(wrapper, 'bulk')
    await wrapper.get('[data-testid="services-select-all-checkbox"]').setValue(true)
    let finish
    mocks.fetchServicesPage.mockImplementationOnce(() => new Promise(resolve => { finish = resolve }))
    await wrapper.get('[data-testid="services-attention-filter"]').trigger('click')
    await settle()
    expect(wrapper.get('[data-bulk-action="disable"]').attributes('disabled')).toBeDefined()
    await openRowMenu(wrapper, 1, '停用服务')
    expect(document.body.querySelector('[data-testid="apply-service-action"]')).toBeNull()
    expect(mocks.patchService).not.toHaveBeenCalled()
    finish({ items: [sampleServices[1]], total: 1, page: 1, page_size: 50 })
    await settle()
    await wrapper.get('[data-testid="services-select-all-checkbox"]').setValue(true)
    await wrapper.get('[data-bulk-action="disable"]').trigger('click')
    await confirmDisable()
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

  it('renders dense rows in five columns: name and address, status, route, cycle traffic, inspection and management', async () => {
    const wrapper = mountPage()
    await settle()

    expect(wrapper.find('[data-testid="services-data-table"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="services-cards-grid"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="services-list-columns"]').element.children).toHaveLength(5)

    expect(wrapper.get('[data-testid="service-row-1"]').text()).toContain('配置已同步')
    expect(wrapper.get('[data-testid="service-row-2"]').text()).toContain('等待节点同步')
    expect(wrapper.get('[data-testid="service-row-3"] [data-testid="service-status-badge"]').text()).toBe('节点需要升级')
    expect(wrapper.get('[data-testid="service-row-4"]').text()).toContain('HTTPS 证书异常')
    expect(wrapper.get('[data-testid="service-row-5"]').text()).toContain('失败')

    const row = wrapper.get('[data-testid="service-row-1"]')
    expect(row.text()).toContain('Emby Cinema')
    const entryLink = row.get('[data-testid="service-row-open"]')
    expect(entryLink.text()).toBe('emby.example.com')
    expect(entryLink.attributes('aria-label')).toContain('https://emby.example.com')
    expect(row.find('[data-testid="service-row-copy"]').exists()).toBe(true)
    expect(entryLink.attributes('href')).toBe('https://emby.example.com')
    expect(row.get('[data-testid="service-row-backend"]').text()).toContain('http://127.0.0.1:8096')
    // Entry node name comes from the service node payload; path badge shows the hop count.
    expect(row.get('[data-testid="service-row-route"]').text()).toContain('Local Master')
    expect(row.get('[data-testid="service-row-path"]').text()).toBe('Relay ×1')
    expect(wrapper.get('[data-testid="service-row-2"] [data-testid="service-row-path"]').text()).toBe('Relay ×2')
    expect(wrapper.find('[data-testid="service-row-5"] [data-testid="service-row-path"]').exists()).toBe(false)
    // Direct routes show the address without a fictional relay or duplicate error.
    expect(wrapper.get('[data-testid="service-row-4"] [data-testid="service-row-route"]').text()).toContain('Local Master')
    expect(wrapper.find('[data-testid="service-row-5"] [data-testid="service-route-line"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="service-row-5"] [data-testid="service-row-status"]').text()).toContain('配置下发失败')
    // Cycle traffic from the list item itself.
    expect(row.get('[data-testid="service-row-traffic"]').text()).toContain('3.00 KiB')
    expect(wrapper.get('[data-testid="service-row-2"] [data-testid="service-row-traffic"]').text()).toContain('无数据')
    // A valid certificate is not worth a mention.
    expect(row.find('[data-testid="service-row-cert"]').exists()).toBe(false)
    expect(row.text()).not.toContain('2099-06-01')
    expect(row.text()).not.toContain('—')
    expect(row.find('[role="switch"]').exists()).toBe(false)
    // Low-frequency actions live in the ⋯ menu.
    expect(row.find('[data-testid="service-row-edit"]').exists()).toBe(false)
    await row.get('.base-menu__trigger').trigger('click')
    await nextTick()
    const labels = [...document.body.querySelectorAll('[role="menuitem"]')].map((el) => el.textContent.trim())
    expect(labels).toEqual(expect.arrayContaining(['编辑', '复制服务', '运行诊断', '停用服务', '删除服务']))
    document.body.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
    expect(row.findAll('[data-testid="service-row-tag"]')).toHaveLength(1)
    expect(row.text()).toContain('+2')
    expect(row.find('[data-testid="service-row-attention"]').exists()).toBe(false)
    const portRow = wrapper.get('[data-testid="service-row-2"]')
    expect(portRow.get('.svc-row__route [data-testid="service-row-waiting"]').text()).toBe('正在等待节点「Edge HK」生效')
    expect(wrapper.find('[data-testid="service-row-5"] [data-testid="service-row-attention"]').exists()).toBe(false)
    expect(portRow.get('[data-testid="service-protocol-badge"]').text()).toBe('TCP')
    expect(portRow.get('[data-testid="service-row-entry"]').text()).toContain('hk.example.com:25565')
    expect(portRow.text()).not.toContain('0.0.0.0')
    expect(portRow.text()).not.toContain('TCP TCP')
  })

  it('drops stale batch previews, reloads changed services and requires an explicit review of the new versions', async () => {
    const items = sampleServices.slice(0, 2).map(service => ({ ...service, version: 'v' + service.id }))
    mocks.fetchServicesPage.mockResolvedValue({ items, total: 2, page: 1, page_size: 50 })
    mocks.previewService.mockImplementation(async (_, { version }) => {
      if (version === 'v1') throw Object.assign(new Error(), { status: 409, code: 'service_version_conflict' })
      return { valid: true, plan_token: 'plan-' + version }
    })
    const wrapper = mountPage()
    await settle()
    await chooseMore(wrapper, 'bulk')
    await wrapper.get('[data-testid="services-select-all-checkbox"]').setValue(true)
    const disable = () => wrapper.get('[data-bulk-action="disable"]').trigger('click')
    await disable()
    await settle()
    expect(document.body.querySelector('[data-testid="apply-service-action"]')).toBeNull()
    mocks.fetchServicesPage.mockResolvedValue({
      items: [{ ...items[0], name: 'Current title', version: 'v3' }, items[1]], total: 2, page: 1, page_size: 50
    })
    document.body.querySelector('[data-testid="retry-service-review"]').click()
    await settle()
    expect(mocks.batchServices).not.toHaveBeenCalled()
    expect(mocks.previewService).toHaveBeenCalledTimes(2)
    expect(wrapper.get('[data-testid="service-row-1"]').text()).toContain('Current title')
    await disable()
    await settle()
    expect(mocks.previewService).toHaveBeenCalledTimes(4)
    expect(mocks.batchServices).not.toHaveBeenCalled()
    document.body.querySelector('[data-testid="apply-service-action"]').click()
    await settle()
    expect(mocks.batchServices).toHaveBeenCalledWith('disable', [1, 2], expect.objectContaining({
      versions: { 1: 'v3', 2: 'v2' }, planTokens: { 1: 'plan-v3', 2: 'plan-v2' }
    }))
  })

  it('binds each selected service to its own preview through batch confirmation', async () => {
    const items = sampleServices.slice(0, 2).map(service => ({ ...service, version: 'v' + service.id }))
    mocks.fetchServicesPage.mockResolvedValue({ items, total: 2, page: 1, page_size: 50 })
    mocks.previewService.mockImplementation(async (_, { id }) => ({ valid: true, plan_token: 'plan-' + id }))
    const wrapper = mountPage()
    await settle()
    await chooseMore(wrapper, 'bulk')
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

  it('supports edit from the row menu, sortable column headers, header select-all, and batch partial-failure callout', async () => {
    const wrapper = mountPage()
    await settle()

    await openRowMenu(wrapper, 1, '编辑')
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
    await chooseMore(wrapper, 'bulk')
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
    await confirmDisable()
    const notice = wrapper.get('[data-testid="services-batch-failure-notice"]')
    expect(notice.text()).toContain('Minecraft Server')
    expect(notice.text()).toContain('agent disconnected')
    await notice.get('[data-testid="services-batch-dismiss"]').trigger('click')
    expect(wrapper.find('[data-testid="services-batch-failure-notice"]').exists()).toBe(false)
  })

  it('first load of a healthy list sends one paged /services request with facets and no /services?all, /agents, per-node relay or traffic requests', async () => {
    mocks.fetchServicesPage.mockResolvedValue({ items: sampleServices.slice(0, 2), total: 2, page: 1, page_size: 50, counts: { all: 2, web: 1, port: 1, attention: 0 } })
    const wrapper = mountPage()
    await settle()

    expect(listRequests()).toHaveLength(1)
    expect(wrapper.find('[data-testid^="services-group-"]').exists()).toBe(false)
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

  describe('services that need attention', () => {
    const ids = (wrapper) => wrapper.findAll('[data-testid^="service-row-"].svc-row, [data-testid^="service-card-"].svc-card')
      .map((item) => Number(item.attributes('data-testid').split('-').at(-1)))
    const group = (wrapper) => wrapper.find('[data-testid="services-group-attention"]')
    const pinRequests = () => listRequests().filter((params) => params.status === 'attention')
    const failing = (id) => ({ ...sampleServices[4], id, name: `Broken ${id}` })
    const reply = (items, params, total = items.length) => ({ items, total, page: 1, page_size: params.pageSize, counts: { all: 60, web: 50, port: 10, attention: 12 } })

    it('pins them once above the other services with one bounded request that keeps kind, node and tag', async () => {
      route.query = { kind: 'web', agent_id: 'edge-1', via_agent_id: 'local', tag: 'media' }
      // 11 is not on this page at all, 4 would be listed below again.
      mocks.fetchServicesPage.mockImplementation(async (params) => (params.status === 'attention'
        ? reply([failing(11), sampleServices[3], failing(12), failing(13), failing(14)], params, 12)
        : reply(sampleServices, params, 60)))
      const wrapper = mountPage()
      await settle()

      expect(listRequests()).toHaveLength(2)
      expect(pinRequests()).toEqual([expect.objectContaining({ kind: 'web', agentId: 'edge-1', viaAgentId: 'local', tag: 'media', page: 1, pageSize: 5 })])
      expect(ids(wrapper)).toEqual([11, 4, 12, 13, 14, 1, 2, 3, 5])
      expect(wrapper.get('[data-testid="services-group-others"]').text()).toBe('其他服务')
      // Totals and paging stay those of the list itself.
      expect(wrapper.get('[data-testid="services-search-summary"]').text()).toContain('60')

      await wrapper.get('[data-testid="services-view-cards"]').trigger('click')
      expect(ids(wrapper)).toEqual([11, 4, 12, 13, 14, 1, 2, 3, 5])
      expect(group(wrapper).exists()).toBe(true)

      const all = wrapper.get('[data-testid="services-attention-all"]')
      expect(all.text()).toBe('查看全部 12 个')
      await all.trigger('click')
      await settle()
      expect(route.query).toEqual({ kind: 'web', agent_id: 'edge-1', via_agent_id: 'local', tag: 'media', status: 'attention' })
      expect(group(wrapper).exists()).toBe(false)
    })

    it.each([
      ['another sort order', { sort: '-traffic' }],
      ['a status filter', { status: 'pending' }],
      ['a search', { q: 'emby' }],
      ['a later page', { page: '2' }]
    ])('has no group with %s', async (_, query) => {
      route.query = query
      mocks.fetchServicesPage.mockImplementation(async (params) => reply(sampleServices, params, 60))
      const wrapper = mountPage()
      await settle()
      expect(listRequests()).toHaveLength(1)
      expect(group(wrapper).exists()).toBe(false)
      expect(ids(wrapper)).toEqual([1, 2, 3, 4, 5])
    })

    it('drops the group when the order changes and restores it with the default order', async () => {
      const wrapper = mountPage()
      await settle()
      expect(ids(wrapper)).toEqual([3, 4, 5, 1, 2])
      expect(wrapper.find('[data-testid="services-attention-all"]').exists()).toBe(false)
      await wrapper.get('[data-testid="services-sort-col-name"]').trigger('click')
      await settle()
      expect(group(wrapper).exists()).toBe(false)
      expect(ids(wrapper)).toEqual([1, 2, 3, 4, 5])
      await wrapper.get('[data-testid="services-sort-col-name"]').trigger('click')
      await settle()
      expect(ids(wrapper)).toEqual([3, 4, 5, 1, 2])
    })

    it('holds the space while loading and keeps the full list when the request fails', async () => {
      let fail
      mocks.fetchServicesPage.mockImplementation((params) => (params.status === 'attention'
        ? new Promise((_, reject) => { fail = reject })
        : Promise.resolve(reply(sampleServices, params))))
      const wrapper = mountPage()
      await settle()
      expect(group(wrapper).exists()).toBe(true)
      expect(wrapper.findAll('.services-list-page__pending')).toHaveLength(5)
      expect(ids(wrapper)).toEqual([1, 2, 3, 4, 5])
      fail(new Error('boom'))
      await settle()
      expect(group(wrapper).exists()).toBe(false)
      expect(wrapper.find('.services-list-page__pending').exists()).toBe(false)
      expect(ids(wrapper)).toEqual([1, 2, 3, 4, 5])
      await wrapper.get('[data-testid="service-row-5"] [data-testid="service-row-status"]').trigger('click')
      await settle()
      expect(document.body.querySelector('[data-testid="service-quick-inspect-drawer"]').textContent).toContain('Failed SSH')
    })

    it('selects, submits and steps through both groups in the order shown', async () => {
      mocks.fetchServicesPage.mockImplementation(async (params) => (params.status === 'attention'
        ? reply([failing(11)], params) : reply(sampleServices, params)))
      const wrapper = mountPage()
      await settle()
      await wrapper.get('[data-testid="service-row-11"] [data-testid="service-row-status"]').trigger('click')
      await settle()
      const inspector = document.body.querySelector('[data-testid="service-quick-inspect-drawer"]')
      expect(inspector.textContent).toContain('1 / 6')
      inspector.querySelector('[data-testid="quick-inspect-next"]').click()
      await settle()
      expect(wrapper.get('[data-testid="service-row-1"]').classes()).toContain('svc-row--inspected')
      inspector.querySelector('[data-testid="quick-inspect-close"]').click()
      await settle()

      await chooseMore(wrapper, 'bulk')
      await wrapper.get('[data-testid="service-row-11"] [data-testid="resource-row-select"]').setValue(true)
      await wrapper.get('[data-testid="service-row-2"] [data-testid="resource-row-select"]').setValue(true)
      await wrapper.get('[data-bulk-action="disable"]').trigger('click')
      await confirmDisable()
      expect(mocks.batchServices).toHaveBeenCalledWith('disable', [11, 2], expect.any(Object))
    })
  })

  it('leads the panel with the reason and the fix, and calls a retired entry offline without alarm', async () => {
    const url = 'http://10.0.0.8:8096'
    const service = {
      ...sampleServices[0],
      id: 31,
      name: 'Direct cutover',
      entry_agent_id: 'edge-1',
      service_agent_id: 'local',
      status: 'blocked',
      backends: [{ url }],
      routing: { path_mode: 'auto' },
      path: { mode: 'direct', transport_mode: 'direct', determined: true },
      observed_rtt_ms: 14,
      checks: [{ kind: 'probe', agent_id: 'edge-1', target: url, status: 'ok' }],
      cutover: { mode: 'parallel', from_agent_id: 'local', new_entry_ready: true, old_entry_serving: true, awaiting_completion: true },
      nodes: [
        { agent_id: 'edge-1', name: 'Edge HK', roles: ['entry'], state: 'applied', online: true },
        { agent_id: 'local', name: 'Local Master', roles: ['previous_entry'], state: 'offline', online: false }
      ]
    }
    const failed = { ...sampleServices[4], id: 32 }
    mocks.fetchServicesPage.mockResolvedValue({ items: [service, failed], total: 2, page: 1, page_size: 50, counts: { all: 2, web: 1, port: 1, attention: 0 } })
    mocks.fetchService.mockImplementation(async (id) => (String(id) === '31' ? service : failed))
    const wrapper = mountPage()
    await settle()

    const row = wrapper.get('[data-testid="service-row-31"]')
    expect(row.get('[data-testid="service-row-status"]').text()).toContain('旧入口离线，不影响当前访问')
    expect(row.find('[data-testid="service-row-attention"]').exists()).toBe(false)
    // The new route is direct: the old entry is no second node of it.
    expect(row.find('[data-testid="service-row-via-filter"]').exists()).toBe(false)
    expect(row.find('[data-testid="service-route-line"]').exists()).toBe(false)

    await row.get('[data-testid="service-row-status"]').trigger('click')
    await settle()
    const panel = document.body.querySelector('[data-testid="service-quick-inspect-drawer"]')
    const part = (id) => panel.querySelector(`[data-testid="quick-inspect-${id}"]`)
    expect(part('status').textContent).toContain('Local Master')
    expect(part('status').querySelector('.status-mark').dataset.shape).toBe('triangle')
    expect(part('topology').querySelector('[data-hop="backend"]').textContent).toContain('后端探测延迟 14 ms')
    expect(part('fix').textContent).toContain('处理切换')

    panel.querySelector('[data-testid="quick-inspect-next"]').click()
    await settle()
    expect(part('status').textContent).toContain('配置下发失败')
    expect(part('reason').textContent).toBe('bind: address already in use')
    expect(part('fix').getAttribute('href')).toBe('/agents/edge-1?service_id=32')
    part('retry').click()
    await settle()
    expect(mocks.retryService).toHaveBeenCalledWith(32, expect.any(Object))
  })

  it('takes tag options from the server facets, with counts', async () => {
    const wrapper = mountPage()
    await settle()
    await openFilters(wrapper)
    await wrapper.get('[data-testid="services-filter-tag"] .base-select__trigger').trigger('click')
    await nextTick()
    const values = [...document.body.querySelectorAll('.base-select__option')].map((el) => el.getAttribute('data-value'))
    expect(values).toEqual(expect.arrayContaining(['', 'media', 'game', 'ssh']))
    expect(document.body.querySelector('.base-select__option[data-value="media"]').textContent).toContain('#media (1)')
    document.body.querySelector('.base-select__option[data-value="game"]').click()
    await settle()
    expect(route.query.tag).toBe('game')
    expect(listRequests().find((params) => params.facets && params.tag)).toMatchObject({ tag: 'game', facets: 'tags' })
  })

  it('offers "needs attention" as a category only while something needs it, and maps it to ?status=attention', async () => {
    const wrapper = mountPage()
    await settle()

    const pill = wrapper.get('[data-testid="services-attention-filter"]')
    expect(pill.text()).toMatch(/需处理\s*3/)
    expect(pill.attributes('aria-checked')).toBe('false')

    await pill.trigger('click')
    await settle()
    expect(route.query.status).toBe('attention')
    expect(mocks.fetchServicesPage).toHaveBeenCalledWith(expect.objectContaining({ status: 'attention' }))
    expect(wrapper.get('[data-testid="services-attention-filter"]').attributes('aria-checked')).toBe('true')
    expect(wrapper.find('[data-testid="filter-chip-status"]').exists()).toBe(false)
    // The other counts would only cover the attention services here.
    expect(wrapper.get('.filter-toolbar__segments [data-value="all"]').text()).toBe('全部')

    // Clearing the conditions keeps the category; another category leaves it.
    route.query = { status: 'attention', q: 'emby' }
    await settle()
    await wrapper.get('[data-testid="services-summary-reset"]').trigger('click')
    await settle()
    expect(route.query).toEqual({ status: 'attention' })
    await wrapper.get('.filter-toolbar__segments [data-value="web"]').trigger('click')
    await settle()
    expect(route.query).toEqual({ kind: 'web' })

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

  it('keeps old links and saved views that combine a kind with needs attention, with a removable condition', async () => {
    route.query = { kind: 'web', status: 'attention' }
    const wrapper = mountPage()
    await settle()
    expect(listRequests()[0]).toMatchObject({ kind: 'web', status: 'attention' })
    const checked = () => wrapper.get('.filter-toolbar__segments [aria-checked="true"]').attributes('data-value')
    expect(checked()).toBe('web')
    expect(wrapper.get('[data-testid="filter-chip-status"]').text()).toContain('需处理')

    await wrapper.get('.filter-toolbar__segments [data-value="port"]').trigger('click')
    await settle()
    expect(route.query).toEqual({ kind: 'port', status: 'attention' })
    await wrapper.get('.filter-toolbar__segments [data-value="all"]').trigger('click')
    await settle()
    expect(route.query).toEqual({})

    route.query = { kind: 'web', status: 'attention' }
    await settle()
    await wrapper.get('[data-testid="filter-chip-status"] button').trigger('click')
    await settle()
    expect(route.query).toEqual({ kind: 'web' })
  })

  it('kind segment counts and the attention category follow the other filters', async () => {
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
    expect(wrapper.get('[data-testid="services-attention-filter"]').text()).toMatch(/需处理\s*1/)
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
    await chooseMore(wrapper, 'sort-name')
    await settle()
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

  it('keeps the toolbar to search, category, filters and more, and counts the active filters', async () => {
    route.query = { agent_id: 'edge-1', status: 'failed', sort: 'name' }
    const wrapper = mountPage()
    await settle()
    const bar = wrapper.get('.filter-toolbar__bar')
    const buttons = bar.findAll('button').filter((button) => !button.element.closest('[role="radiogroup"]'))
    expect(buttons.map((button) => button.attributes('data-testid'))).toEqual(['filter-toolbar-trigger', 'list-more-trigger'])
    // Sorting has its own condition but is not a filter.
    const toggle = wrapper.get('[data-testid="filter-toolbar-trigger"]')
    expect(toggle.text()).toContain('筛选')
    expect(toggle.get('.filter-toolbar__count').text()).toBe('2')
    expect(wrapper.find('[data-testid="services-filter-agent"]').exists()).toBe(false)
    for (const key of ['agent_id', 'status', 'sort']) expect(wrapper.find(`[data-testid="filter-chip-${key}"]`).exists()).toBe(true)
    await toggle.trigger('click')
    expect(toggle.attributes('aria-expanded')).toBe('true')
    expect(wrapper.find('[data-testid="services-filter-agent"]').exists()).toBe(true)
  })

  it('starts and exits bulk selection from the header without opening the workbench', async () => {
    const wrapper = mountPage()
    await settle()
    const header = wrapper.get('.page-header')
    expect(header.find('.page-header__description').exists()).toBe(false)
    expect(header.find('[data-testid="info-tip-trigger"]').exists()).toBe(false)
    expect(header.get('[data-testid="services-create"]').text()).toBe('发布服务')
    const select = header.get('[data-testid="services-select"]')
    expect(select.attributes('aria-pressed')).toBe('false')
    await select.trigger('click')
    expect(select.attributes('aria-pressed')).toBe('true')
    await wrapper.get('[data-testid="resource-row-select"]').setValue(true)
    expect(wrapper.get('[data-bulk-action="enable"]').attributes('disabled')).toBeUndefined()
    await select.trigger('click')
    expect(select.attributes('aria-pressed')).toBe('false')
    expect(wrapper.find('[data-testid="resource-row-select"]').exists()).toBe(false)
    expect(wrapper.find('[data-bulk-action="enable"]').exists()).toBe(false)
    expect(document.querySelector('[data-testid="service-workbench-drawer"]')).toBeNull()
  })

  it('saves, applies and deletes saved views in localStorage nre_services_saved_views', async () => {
    route.query = { kind: 'port', agent_id: 'edge-1', status: 'failed' }
    const wrapper = mountPage()
    await settle()

    await chooseMore(wrapper, 'item-saved-views')
    await nextTick()
    await wrapper.get('[data-testid="services-view-name"]').setValue('HK failures')
    await wrapper.get('[data-testid="services-saved-views-panel"] form').trigger('submit')
    await nextTick()
    const stored = JSON.parse(localStorage.getItem(SAVED_VIEWS_KEY))
    expect(stored).toHaveLength(1)
    expect(stored[0]).toMatchObject({ name: 'HK failures', query: { kind: 'port', agent_id: 'edge-1', status: 'failed' } })
    // The current filters match the saved view, so it is marked as current.
    expect(wrapper.get('[data-testid="services-view-apply-HK failures"]').attributes('aria-current')).toBe('true')
    await wrapper.get('[data-testid="services-view-name"]').trigger('keydown', { key: 'Escape' })
    await nextTick()
    expect(wrapper.find('[data-testid="services-saved-views-panel"]').exists()).toBe(false)
    expect(document.activeElement).toBe(wrapper.get('[data-testid="list-more-trigger"]').element)

    // Change the filters, then apply the view again.
    await wrapper.get('[data-testid="services-summary-reset"]').trigger('click')
    await settle()
    expect(route.query.agent_id).toBeUndefined()
    await chooseMore(wrapper, 'item-saved-views')
    await nextTick()
    await wrapper.get('[data-testid="services-view-apply-HK failures"]').trigger('click')
    await settle()
    expect(route.query).toEqual({ kind: 'port', agent_id: 'edge-1', status: 'failed' })
    expect(listRequests().at(-1)).toMatchObject({ kind: 'port', agentId: 'edge-1', status: 'failed' })

    await chooseMore(wrapper, 'item-saved-views')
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

    const cert = wrapper.get('[data-testid="service-row-4"]')
    expect(cert.get('[data-testid="service-row-status"]').text()).toContain('HTTPS 证书异常')
    expect(cert.text()).not.toContain('ACME DNS challenge failed')
    expect(cert.find('[data-testid="service-row-attention"]').exists()).toBe(false)
    await openRowMenu(wrapper, 4, '重试')
    expect(mocks.retryService).toHaveBeenCalledWith(4, expect.any(Object))

    await openRowMenu(wrapper, 5, '重试')
    await settle()
    expect(mocks.retryService).toHaveBeenCalledWith(5, expect.any(Object))

    const cutoverNotice = wrapper.get('[data-testid="service-row-6"] [data-testid="service-row-attention"]')
    expect(cutoverNotice.text()).toContain('并行运行')
    expect(cutoverNotice.get('[data-testid="service-row-attention-action"]').text()).toContain('处理切换')

    const degraded = wrapper.get('[data-testid="service-row-7"]')
    expect(degraded.get('[data-testid="service-row-status"]').text()).toContain('部分链路异常')
    await openRowMenu(wrapper, 7, '运行诊断')
    expect(mocks.routerPush).toHaveBeenCalledWith({
      name: 'service-detail',
      params: { id: '7' },
      query: { tab: 'diagnostics', run: '1' }
    })
  })

  it('shows a failed, expired or expiring certificate under the route with a way to fix it, next to other problems', async () => {
    const inDays = (days) => new Date(Date.now() + (days * 24 + 1) * 3_600_000).toISOString()
    const withCert = (id, not_after, extra = {}) => ({
      ...sampleServices[0], id, name: `Cert ${id}`, certificate: { state: 'ready', domain: 'emby.example.com', certificate_id: 8, not_after }, ...extra
    })
    mocks.fetchServicesPage.mockResolvedValue({
      items: [
        withCert(21, inDays(60)),
        withCert(22, inDays(5)),
        withCert(23, inDays(-3)),
        withCert(24, inDays(5), { nodes: [{ agent_id: 'local', name: 'Local Master', state: 'offline', online: false }] })
      ],
      total: 4, page: 1, page_size: 50, counts: { all: 4, web: 4, port: 0, attention: 0 }
    })
    const wrapper = mountPage()
    await settle()
    const row = (id) => wrapper.get(`[data-testid="service-row-${id}"]`)
    expect(row(21).find('.svc-notice').exists()).toBe(false)
    expect(row(22).get('[data-testid="service-row-cert"]').text()).toContain('HTTPS 证书 5 天后到期')
    expect(row(22).get('[data-testid="service-row-cert-action"]').attributes('href')).toBe('/certs')
    const expired = row(23).get('[data-testid="service-row-attention"]')
    expect(expired.text()).toContain('HTTPS 证书已过期')
    expect(expired.get('[data-testid="service-row-attention-action"]').attributes('href')).toBe('/certs')
    expect(row(23).find('[data-testid="service-row-cert"]').exists()).toBe(false)
    // An offline node does not hide the certificate problem.
    expect(row(24).get('[data-testid="service-row-attention"]').text()).toContain('离线')
    expect(row(24).get('[data-testid="service-row-cert"]').text()).toContain('5 天后到期')

    await chooseMore(wrapper, 'view-cards')
    expect(wrapper.get('[data-testid="service-card-22"] [data-testid="service-card-cert"]').text()).toContain('5 天后到期')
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
    expect(directRow.find('[data-testid="service-row-route"]').exists()).toBe(false)
    expect(directRow.text()).not.toContain('Local Master')
    expect(directRow.text()).not.toContain('直连')
    expect(wrapper.get('[data-testid="service-row-12"]').text()).toContain('Relay')

    await chooseMore(wrapper, 'view-cards')
    await nextTick()
    // A single node would repeat across all cards. Keep its name in the tooltip.
    expect(wrapper.get('[data-testid="service-card-11"] [data-testid="service-card-backend"]').attributes('title')).not.toContain('Local Master')
    expect(wrapper.get('[data-testid="service-card-12"] [data-testid="service-card-backend"]').attributes('title')).toContain('Local Master · Relay ×1')
    expect(wrapper.get('[data-testid="service-card-12"]').text()).not.toContain('Local Master')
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
    expect(cloneDrawer.querySelector('[data-testid="frontend-host-input"] input')?.value).toBe('emby.example.com')
    cloneDrawer.querySelector('.drawer__close').click()
    await settle()

    await chooseMore(wrapper, 'view-cards')
    await nextTick()
    await wrapper.get('[data-testid="service-card-2"] .base-menu__trigger').trigger('click')
    await nextTick()
    ;[...document.body.querySelectorAll('[role="menuitem"]')].find((el) => el.textContent.includes('复制服务')).click()
    await settle()
    const cardCloneDrawer = document.body.querySelector('[data-testid="service-workbench-drawer"]')
    expect(cardCloneDrawer.textContent).toContain('复制服务')
    expect(cardCloneDrawer.querySelector('[data-testid="port-listen-port-input"] input')?.value).toBe('25566')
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
    attentionTotal = 0
    const successSpy = vi.spyOn(messageStore, 'success').mockImplementation(() => {})
    try {
      const wrapper = mountPage()
      await settle()

      expect(wrapper.find('[data-testid="resource-row-select"]').exists()).toBe(false)
      await chooseMore(wrapper, 'bulk')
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
      const stoppedText = document.body.querySelector('[data-testid="service-delete-stopped"]')?.textContent || ''
      expect(stoppedText).toContain('Emby Cinema')
      expect(stoppedText).toContain('https://emby.example.com')
      expect(stoppedText).toContain('Local Master')
      expect(document.body.querySelector('[data-testid="service-delete-offline-note"]')?.textContent).toContain('入口可能尚未停止')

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
    await wrapper.get('[data-testid="list-more-trigger"]').trigger('click')
    expect(document.body.querySelector('[data-testid="list-more-view-list"]').getAttribute('aria-checked')).toBe('true')
    await wrapper.get('[data-testid="list-more-trigger"]').trigger('click')

    await chooseMore(wrapper, 'view-cards')
    await nextTick()
    expect(wrapper.find('[data-testid="services-cards-grid"]').exists()).toBe(true)
    expect(localStorage.getItem('nre_services_view_mode')).toBe('cards')
    expect(wrapper.get('[data-testid="service-card-1"]').text()).toContain('配置已同步')
    expect(wrapper.get('[data-testid="service-card-1"]').text()).toContain('3.00 KiB')
    expect(wrapper.get('[data-testid="service-card-2"] [data-testid="service-card-traffic-nodata"]').text()).toContain('无数据')
    expect(wrapper.get('[data-testid="service-card-3"]').text()).toContain('节点需要升级')

    await chooseMore(wrapper, 'view-list')
    await nextTick()
    expect(wrapper.find('[data-testid="services-data-table"]').exists()).toBe(true)
    expect(localStorage.getItem('nre_services_view_mode')).toBe('list')
  })

  it('says so in the delete preview when the bounded sharing lookup could not read every sharing service', async () => {
    attentionTotal = 0
    const defaultImpl = mocks.fetchServicesPage.getMockImplementation()
    mocks.fetchServicesPage.mockImplementation(async (params = {}) => {
      if (!params.relayListenerIds) return defaultImpl(params)
      const items = Array.from({ length: params.pageSize }, (_, index) => ({ id: 1000 + params.page * params.pageSize + index, kind: 'web', name: `peer-${index}`, routing: { relay_layers: [[10]] } }))
      return { items, total: 100000, page: params.page, page_size: params.pageSize, counts: { all: 100000, web: 100000, port: 0, attention: 0 } }
    })
    const wrapper = mountPage()
    await settle()
    await chooseMore(wrapper, 'bulk')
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
    attentionTotal = 0
    const wrapper = mountPage()
    await settle()

    await chooseMore(wrapper, 'bulk')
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
    await confirmDisable()
    expect(mocks.batchServices).toHaveBeenCalledWith('disable', [1, 2], expect.any(Object))
    expect(wrapper.findAll('[data-testid="resource-row-select"]').filter((box) => box.element.checked)).toHaveLength(1)

    await wrapper.get('[data-bulk-action="disable"]').trigger('click')
    await confirmDisable()
    expect(wrapper.find('[data-bulk-action="disable"]').exists()).toBe(false)

    await chooseMore(wrapper, 'bulk')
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

  it('leaves bulk mode when a filter matches nothing, and stays out after clearing it', async () => {
    const wrapper = mountPage()
    await settle()
    await chooseMore(wrapper, 'bulk')
    await nextTick()
    await wrapper.findAll('[data-testid="resource-row-select"]')[0].setValue(true)
    expect(wrapper.find('[data-bulk-action="cancel"]').exists()).toBe(true)

    const defaultImpl = mocks.fetchServicesPage.getMockImplementation()
    mocks.fetchServicesPage.mockImplementation(async (params = {}) => (params.q
      ? { items: [], total: 0, page: 1, page_size: 50, counts: { all: 0, web: 0, port: 0, attention: 0 } }
      : defaultImpl(params)))
    route.query = { q: 'nonexistent' }
    await settle()
    expect(wrapper.find('[data-testid="services-filtered-empty"]').exists()).toBe(true)
    expect(wrapper.classes()).not.toContain('services-list-page--selecting')

    await wrapper.get('[data-testid="services-empty-clear-btn"]').trigger('click')
    await settle()
    expect(wrapper.find('[data-testid="services-data-table"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="resource-row-select"]').exists()).toBe(false)
    expect(wrapper.find('[data-bulk-action="cancel"]').exists()).toBe(false)
  })

  it('extends and removes ranges in display order across rows and cards without affecting other selections', async () => {
    attentionTotal = 0
    const wrapper = mountPage()
    await settle()
    await wrapper.get('[data-testid="services-select"]').trigger('click')
    const rows = () => wrapper.findAll('[data-testid="resource-row-select"]')
    const cards = () => wrapper.findAll('[data-testid="service-card-checkbox"]')
    const checked = boxes => boxes.map(box => box.element.checked)
    await rows()[0].setValue(true)
    await rows()[2].setValue(true)
    await wrapper.findAll('[data-testid="service-row-status"]')[4].trigger('click', { shiftKey: true })
    expect(checked(rows())).toEqual([true, false, true, true, true])
    await wrapper.get('[data-testid="services-view-cards"]').trigger('click')
    expect(checked(cards())).toEqual([true, false, true, true, true])
    await cards()[2].trigger('click', { shiftKey: true })
    expect(checked(cards())).toEqual([true, false, false, false, false])

    await wrapper.get('[data-testid="service-card-1"] [data-testid="service-card-copy"]').trigger('click')
    await wrapper.get('[data-testid="service-card-2"] [data-testid="service-card-backend"]').trigger('click')
    expect(checked(cards())).toEqual([true, true, false, false, false])
    expect(mocks.routerPush).not.toHaveBeenCalled()
    await wrapper.get('[data-testid="services-view-list"]').trigger('click')
    await rows()[4].trigger('click', { shiftKey: true })
    expect(checked(rows())).toEqual([true, true, true, true, true])
    expect(wrapper.get('[data-testid="services-select-all-checkbox"]').element.checked).toBe(true)
    await rows()[3].trigger('keydown', { key: 'Escape' })
    await settle()
    expect(rows()).toHaveLength(0)
    expect(wrapper.get('[data-testid="services-select"]').attributes('aria-pressed')).toBe('false')
    expect(mocks.batchServices).not.toHaveBeenCalled()
  })

  it('forgets the range start when the query changes even if the same ids are returned', async () => {
    const wrapper = mountPage()
    await settle()
    await wrapper.get('[data-testid="services-select"]').trigger('click')
    const boxes = () => wrapper.findAll('[data-testid="resource-row-select"]')
    await boxes()[0].setValue(true)
    await wrapper.get('[data-testid="services-sort-col-name"]').trigger('click')
    await settle()
    await boxes()[4].trigger('click', { shiftKey: true })
    expect(boxes().map(box => box.element.checked)).toEqual([false, false, false, false, true])

    await wrapper.get('[data-testid="service-row-tag"]').trigger('click')
    await settle()
    await boxes()[1].trigger('click', { shiftKey: true })
    expect(boxes().map(box => box.element.checked)).toEqual([false, true, false, false, false])
    expect(mocks.batchServices).not.toHaveBeenCalled()
  })

  it('opens the panel from the surface of a card and keeps nested interactions independent', async () => {
    localStorage.setItem('nre_services_view_mode', 'cards')
    const wrapper = mountPage()
    await settle()
    const card = wrapper.get('[data-testid="service-card-1"]')
    await card.get('[data-testid="service-card-copy"]').trigger('click')
    await card.get('[data-testid="service-card-backend"]').trigger('click', { ctrlKey: true })
    expect(card.classes()).not.toContain('svc-card--inspected')
    await card.get('[data-testid="service-card-backend"]').trigger('click')
    await settle()
    expect(card.classes()).toContain('svc-card--inspected')
    expect(document.body.querySelector('[data-testid="service-quick-inspect-drawer"]').textContent).toContain('Emby Cinema')
    expect(mocks.routerPush).not.toHaveBeenCalled()
  })

  it('selects cards in bulk mode in the card view too', async () => {
    attentionTotal = 0
    localStorage.setItem('nre_services_view_mode', 'cards')
    const wrapper = mountPage()
    await settle()
    await chooseMore(wrapper, 'bulk')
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
    expect(wrapper.find('[data-testid="services-sort-col-traffic"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="services-list-columns"]').element.children).toHaveLength(4)
    await wrapper.get('[data-testid="list-more-trigger"]').trigger('click')
    await nextTick()
    expect(document.body.querySelector('[data-testid="list-more-sort--traffic"]')).toBeNull()
    expect(document.body.querySelector('[data-testid="list-more-sort-traffic"]')).toBeNull()
    expect(mocks.fetchTrafficSummary).not.toHaveBeenCalled()

    await wrapper.get('[data-testid="services-view-cards"]').trigger('click')
    expect(wrapper.find('[data-testid="service-card-traffic"]').exists()).toBe(false)
    expect(mocks.fetchTrafficSummary).not.toHaveBeenCalled()
  })

  it('opens the panel on a row click while ignoring interactive controls, text selection, and bulk mode', async () => {
    const wrapper = mountPage()
    await settle()

    const row1 = wrapper.get('[data-testid="service-row-1"]')
    expect(row1.classes()).toContain('svc-row--clickable')
    const panel = () => document.body.querySelector('[data-testid="service-quick-inspect-drawer"]')
    await row1.get('[data-testid="service-row-status"]').trigger('click')
    await settle()
    expect(panel().textContent).toContain('Emby Cinema')
    // The same row does not close it again.
    await row1.get('[data-testid="service-row-status"]').trigger('click')
    expect(row1.classes()).toContain('svc-row--inspected')
    panel().querySelector('[data-testid="quick-inspect-close"]').click()
    await settle()
    expect(row1.classes()).not.toContain('svc-row--inspected')

    // The name leads to the details; controls inside a row keep to themselves.
    expect(row1.get('[data-testid="resource-row-title"]').attributes('href')).toBe('service-detail')
    await row1.get('[data-testid="resource-row-title"]').trigger('click')
    await row1.get('[data-testid="service-row-copy"]').trigger('click')
    await row1.get('[data-testid="service-row-tag"]').trigger('click')
    await row1.get('[data-testid="service-row-node-filter"]').trigger('click')
    expect(row1.find('[role="switch"]').exists()).toBe(false)
    await row1.get('.base-menu__trigger').trigger('click')
    await nextTick()
    document.body.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
    await nextTick()
    // A menu action stops propagation and runs without navigating to detail.
    await openRowMenu(wrapper, 4, '重试')
    await settle()
    expect(mocks.retryService).toHaveBeenCalledWith(4, expect.any(Object))
    expect(mocks.routerPush).not.toHaveBeenCalled()

    // Inline notice RouterLink stops propagation too.
    await wrapper.get('[data-testid="service-row-3"] [data-testid="service-row-attention-action"]').trigger('click')
    expect(mocks.routerPush).not.toHaveBeenCalled()

    // Clicking cycle traffic navigates once to the activity tab, without double-pushing plain detail.
    await row1.get('[data-testid="service-row-traffic"] button').trigger('click')
    expect(mocks.routerPush).toHaveBeenCalledTimes(1)
    expect(mocks.routerPush).toHaveBeenCalledWith({
      name: 'service-detail',
      params: { id: '1' },
      query: { tab: 'activity' }
    })
    mocks.routerPush.mockClear()

    expect(wrapper.find('.svc-row--inspected').exists()).toBe(false)

    // Drag-selecting text inside the row must not open the panel.
    const getSelectionSpy = vi.spyOn(window, 'getSelection').mockReturnValue({
      isCollapsed: false,
      anchorNode: row1.element.firstChild,
      focusNode: row1.element.firstChild
    })
    try {
      await row1.get('[data-testid="service-row-status"]').trigger('click')
      expect(wrapper.find('.svc-row--inspected').exists()).toBe(false)
    } finally {
      getSelectionSpy.mockRestore()
    }

    // Bulk mode turns the row click into a selection and activates bottom buffer class.
    await chooseMore(wrapper, 'bulk')
    await nextTick()
    expect(wrapper.classes()).toContain('services-list-page--selecting')
    expect(wrapper.get('[data-testid="service-row-1"]').classes()).not.toContain('svc-row--clickable')
    await wrapper.get('[data-testid="service-row-1"] [data-testid="service-row-status"]').trigger('click')
    expect(wrapper.get('[data-testid="service-row-1"] [data-testid="resource-row-select"]').element.checked).toBe(true)
    expect(wrapper.find('.svc-row--inspected').exists()).toBe(false)
    expect(mocks.routerPush).not.toHaveBeenCalled()
  })

  it('injects semantic <wbr> soft breakpoints into URL-like default service names in both list rows and cards', async () => {
    const urlService = {
      ...sampleServices[0],
      id: 99,
      name: '',
      entry: { frontend_url: 'https://sntp.nosla.953699.xyz:443' }
    }
    mocks.fetchServicesPage.mockResolvedValueOnce({
      items: [urlService],
      total: 1,
      page: 1,
      page_size: 50,
      counts: { all: 1, web: 1, port: 0, attention: 0 }
    })

    const wrapper = mountPage()
    await settle()

    const rowTitle = wrapper.get('[data-testid="service-row-99"] [data-testid="resource-row-title"]')
    expect(rowTitle.text()).toBe('https://sntp.nosla.953699.xyz:443')
    const rowTitleWrap = rowTitle.get('.svc-row__name-text')
    expect(rowTitleWrap.findAll('wbr').length).toBeGreaterThan(0)
    expect(rowTitleWrap.element.innerHTML).toContain('xyz:443')

    await wrapper.get('[data-testid="services-view-cards"]').trigger('click')
    await nextTick()

    const cardTitle = wrapper.get('[data-testid="service-card-99"] [data-testid="service-card-link"]')
    expect(cardTitle.text()).toBe('https://sntp.nosla.953699.xyz:443')
    expect(cardTitle.findAll('wbr').length).toBeGreaterThan(0)
    expect(cardTitle.element.innerHTML).toContain('xyz:443')
  })

  it('cycles cycle-traffic sorting (-traffic -> traffic -> default id) from header and syncs with the More menu', async () => {
    const wrapper = mountPage()
    await settle()

    const trafficCol = wrapper.get('[data-testid="services-sort-col-traffic"]')
    expect(trafficCol.attributes('aria-pressed')).toBe('false')
    expect(trafficCol.find('.i-ph-caret-up-down').exists()).toBe(true)

    await trafficCol.trigger('click')
    await settle()
    expect(route.query.sort).toBe('-traffic')
    expect(listRequests().at(-1)).toMatchObject({ sort: '-traffic' })
    expect(trafficCol.attributes('aria-pressed')).toBe('true')
    expect(trafficCol.find('.i-ph-sort-descending').exists()).toBe(true)
    expect(wrapper.get('[data-testid="filter-chip-sort"]').text()).toContain('流量由高到低')

    await trafficCol.trigger('click')
    await settle()
    expect(route.query.sort).toBe('traffic')
    expect(listRequests().at(-1)).toMatchObject({ sort: 'traffic' })
    expect(trafficCol.find('.i-ph-sort-ascending').exists()).toBe(true)
    expect(wrapper.get('[data-testid="filter-chip-sort"]').text()).toContain('流量由低到高')

    await trafficCol.trigger('click')
    await settle()
    expect(route.query.sort).toBeUndefined()
    expect(trafficCol.attributes('aria-pressed')).toBe('false')
    expect(trafficCol.find('.i-ph-caret-up-down').exists()).toBe(true)

    // More menu exposes both traffic sort directions and stays in sync.
    await chooseMore(wrapper, 'sort--traffic')
    await settle()
    expect(route.query.sort).toBe('-traffic')
    expect(listRequests().at(-1)).toMatchObject({ sort: '-traffic' })
  })

  it('takes the abnormal target, time, and failed renewal from the row into inspection', async () => {
    const service = monitoredService({ issuance: { certificate_id: 19 } })
    mocks.fetchServicesPage.mockResolvedValue({ items: [service], total: 1, page: 1, page_size: 50 })
    mocks.fetchService.mockResolvedValue(service)
    const wrapper = mountPage()
    await settle()
    const row = wrapper.get('[data-testid="service-row-1"]')
    expect(row.get('[data-testid="service-row-status"]').text()).toBe('2 个后端，1 个异常')
    expect(row.get('[data-testid="service-row-backend"]').text()).toContain('second.example.org')
    await row.get('[data-testid="service-row-inspect"]').trigger('click')
    await settle()
    const inspect = document.body.querySelector('[data-testid="quick-inspect-body"]')
    expect(inspect.textContent).toContain('https://second.example.org 返回 HTTP 503')
    expect(inspect.querySelector('time').dateTime).toBe('2026-12-21T07:15:00Z')
    expect(inspect.querySelector('[data-testid="quick-inspect-fix"]').textContent).toContain('证书')
    inspect.querySelector('[data-testid="quick-inspect-logs"]').click()
    await settle()
    expect(mocks.routerPush).toHaveBeenCalledWith(expect.objectContaining({ query: expect.objectContaining({ service_id: '1' }) }))
  })

  it('highlights failed and unknown multi-backend summary segments with semantic danger and warning classes', async () => {
    const multiBackendService = {
      ...sampleServices[0],
      id: 88,
      name: 'Multi Backend Cluster',
      backends: [
        { url: 'http://10.0.0.1:8096' },
        { url: 'http://10.0.0.2:8096' },
        { url: 'http://10.0.0.3:8096' },
        { url: 'http://10.0.0.4:8096' }
      ],
      health: { unhealthy: 2, unknown: 1, healthy: 1 }
    }
    mocks.fetchServicesPage.mockResolvedValue({
      items: [multiBackendService],
      total: 1,
      page: 1,
      page_size: 50,
      counts: { all: 1, web: 1, port: 0, attention: 1 }
    })

    const wrapper = mountPage()
    await settle()

    const rowBackend = wrapper.get('[data-testid="service-row-88"] [data-testid="service-row-backend"]')
    expect(rowBackend.text()).toContain('http://10.0.0.1:8096+3')
    expect(wrapper.get('[data-testid="service-row-88"] [data-testid="service-row-status"]').text()).toBe('4 个后端，2 个异常')
    const summary = rowBackend.element.parentElement.title
    expect(summary).toContain('异常 2')
    expect(summary).toContain('未知 1')
    expect(summary).toContain('正常 1')

    await chooseMore(wrapper, 'view-cards')
    await nextTick()
    const cardBackend = wrapper.get('[data-testid="service-card-88"] [data-testid="service-card-backend"]')
    expect(cardBackend.get('.svc-card__backend--danger').text()).toBe('异常 2')
    expect(cardBackend.get('.svc-card__backend--warning').text()).toBe('未知 1')
    expect(cardBackend.attributes('title')).toContain('http://10.0.0.1:8096')
    expect(cardBackend.attributes('title')).toContain('http://10.0.0.4:8096')
  })

  it('shows neutral backend address summary instead of a warning unknown badge on multi-backend services without health monitoring', async () => {
    const unmonitoredMultiBackend = {
      ...sampleServices[0],
      id: 89,
      name: 'UDP Multi Target',
      kind: 'port',
      entry: { protocol: 'udp', listen_port: 45023 },
      backends: [
        { host: '10.0.0.11', port: 45023 },
        { host: '10.0.0.12', port: 45023 }
      ],
      health: null,
      options: {}
    }
    mocks.fetchServicesPage.mockResolvedValue({
      items: [unmonitoredMultiBackend],
      total: 1,
      page: 1,
      page_size: 50,
      counts: { all: 1, web: 0, port: 1, attention: 0 }
    })

    const wrapper = mountPage()
    await settle()

    const rowBackend = wrapper.get('[data-testid="service-row-89"] [data-testid="service-row-backend"]')
    expect(rowBackend.text()).toContain('10.0.0.11:45023+1')
    expect(rowBackend.find('.svc-row__backend--warning').exists()).toBe(false)

    await chooseMore(wrapper, 'view-cards')
    await nextTick()
    const cardBackend = wrapper.get('[data-testid="service-card-89"] [data-testid="service-card-backend"]')
    expect(cardBackend.text()).toBe('10.0.0.11:45023 等 2 个后端')
    expect(cardBackend.find('.svc-card__backend--warning').exists()).toBe(false)
    expect(cardBackend.attributes('title')).toContain('10.0.0.11:45023, 10.0.0.12:45023')
  })

  it('shows the upgrade notice from /agents/options?status=upgrade as one dismissible line remembered for the session', async () => {
    const wrapper = mountPage()
    await settle()

    expect(mocks.fetchAgentOptions).toHaveBeenCalledWith(expect.objectContaining({ status: 'upgrade', pageSize: 1 }))
    const notice = wrapper.get('[data-testid="services-upgrade-banner"]')
    expect(notice.classes()).toContain('agent-upgrade-notice')
    expect(notice.text()).toContain('1')
    expect(notice.get('[data-testid="services-upgrade-link"]').attributes('href')).toBe('/agents?upgrade=1')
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

  it('filters entry and path nodes separately in both views and combines them with card tags', async () => {
    const service = {
      ...sampleServices[1],
      service_agent_id: 'local',
      nodes: [...sampleServices[1].nodes, ...sampleServices[0].nodes]
    }
    mocks.fetchServicesPage.mockResolvedValue({ items: [service], total: 1, page: 1, page_size: 50 })
    const wrapper = mountPage()
    await settle()
    const via = wrapper.get('[data-testid="service-row-via-filter"]')
    expect(via.text()).toBe('Local Master')
    await via.trigger('click')
    await settle()
    expect(listRequests().at(-1).viaAgentId).toBe('local')
    expect(listRequests().at(-1).agentId).toBeUndefined()

    await wrapper.get('[data-testid="services-summary-reset"]').trigger('click')
    await settle()
    await wrapper.get('[data-testid="services-view-cards"]').trigger('click')
    const entry = wrapper.get('[data-testid="service-card-node-filter"]')
    expect(entry.text()).toBe('Edge HK')
    await entry.trigger('click')
    await settle()
    expect(listRequests().at(-1).agentId).toBe('edge-1')
    expect(listRequests().at(-1).viaAgentId).toBeUndefined()
    await wrapper.get('[data-testid="service-card-via-filter"]').trigger('click')
    await settle()
    await wrapper.get('[data-testid="service-card-tag"]').trigger('click')
    await settle()
    expect(route.query).toMatchObject({ agent_id: 'edge-1', via_agent_id: 'local', tag: 'game' })
    expect(listRequests().at(-1)).toMatchObject({ agentId: 'edge-1', viaAgentId: 'local', tag: 'game' })
    expect(mocks.routerPush).not.toHaveBeenCalled()
    expect(mocks.fetchTrafficSummary).not.toHaveBeenCalled()
  })

  it('keeps missing traffic separate from zero and links measured traffic to activity in either view', async () => {
    const traffic = sampleServices[0].traffic
    const items = sampleServices.slice(0, 3).map((item, index) => ({
      ...item, traffic: { ...traffic, used_bytes: [1024 ** 5, 0, null][index] }
    }))
    mocks.fetchServicesPage.mockResolvedValue({ items, total: 3, page: 1, page_size: 50 })
    const wrapper = mountPage()
    await settle()
    const usage = wrapper.findAll('[data-testid="service-row-traffic"]')
    expect(usage[0].get('button').attributes('aria-label')).toContain('1.00 PiB')
    expect(usage[1].get('button').text()).toBe('0 B')
    expect(usage[1].get('button').attributes('title')).toContain('1.00 PiB')
    expect(usage[2].text()).toContain('无数据')
    expect(usage[2].find('button').exists()).toBe(false)
    await wrapper.get('[data-testid="services-view-cards"]').trigger('click')
    const cardUsage = wrapper.findAll('[data-testid="service-card-traffic"]')
    expect(cardUsage[2].find('button').exists()).toBe(false)
    await cardUsage[1].get('button').trigger('click')
    expect(mocks.routerPush).toHaveBeenCalledTimes(1)
    expect(mocks.routerPush).toHaveBeenCalledWith({ name: 'service-detail', params: { id: '2' }, query: { tab: 'activity' } })
    expect(mocks.fetchTrafficSummary).not.toHaveBeenCalled()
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

  it('toggling mobile row facts disclosure does not navigate to detail even when inner traffic span unmounts on click', async () => {
    const wrapper = mountPage()
    await settle()

    const row = wrapper.get('[data-testid="service-row-1"]')
    const moreBtn = row.get('[data-testid="service-row-more"]')
    const innerSpan = moreBtn.get('span')

    await innerSpan.trigger('click')
    await nextTick()
    expect(moreBtn.attributes('aria-expanded')).toBe('true')
    expect(mocks.routerPush).not.toHaveBeenCalled()

    await moreBtn.trigger('click')
    await nextTick()
    expect(moreBtn.attributes('aria-expanded')).toBe('false')
    expect(mocks.routerPush).not.toHaveBeenCalled()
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

  it.each([
    ['http://127.0.0.1:8096', false],
    ['https://emby.example.com', true]
  ])('offers a usable web link in quick inspection only for a remote entry %s', async (url, canVisit) => {
    const service = { ...sampleServices[0], entry: { frontend_url: url } }
    mocks.fetchServicesPage.mockResolvedValue({ items: [service], total: 1, page: 1, page_size: 50 })
    mocks.fetchService.mockResolvedValue(service)
    const wrapper = mountPage()
    await settle()
    await wrapper.get('[data-testid="service-row-1"] [data-testid="service-row-inspect"]').trigger('click')
    await settle()
    const panel = document.querySelector('[data-testid="service-quick-inspect-drawer"]')
    expect(panel.querySelector('[data-testid="quick-inspect-copy"]')).not.toBeNull()
    expect(panel.querySelector('[data-testid="quick-inspect-open-url"]')?.getAttribute('href')).toBe(canVisit ? url : undefined)
  })

  it('shows protocol micro-badges and opens ServiceQuickInspectDrawer without navigating or losing filters', async () => {
    route.query = { kind: 'web', q: 'emby' }
    const wrapper = mountPage()
    await settle()

    const row1 = wrapper.get('[data-testid="service-row-1"]')
    expect(row1.get('[data-testid="service-protocol-badge"]').text()).toBe('HTTPS')
    const row2 = wrapper.get('[data-testid="service-row-2"]')
    expect(row2.get('[data-testid="service-protocol-badge"]').text()).toBe('TCP')

    // Clicking quick inspect icon opens drawer without triggering whole-row navigation
    await row1.get('[data-testid="service-row-inspect"]').trigger('click')
    await settle()
    expect(mocks.routerPush).not.toHaveBeenCalled()
    expect(route.query).toEqual({ kind: 'web', q: 'emby' })

    const drawer = document.body.querySelector('[data-testid="service-quick-inspect-drawer"]')
    expect(drawer).not.toBeNull()
    expect(drawer.textContent).toContain('Emby Cinema')
    expect(drawer.textContent).toContain('https://emby.example.com')
    expect(drawer.querySelector('[data-testid="quick-inspect-topology"]')).not.toBeNull()
    expect(drawer.querySelector('[data-testid="service-topology-diagram"]')).not.toBeNull()
    expect(drawer.textContent).toContain('http://127.0.0.1:8096')
    expect(drawer.textContent).toContain('3.00 KiB')

    // Primary CTA in quick inspect drawer opens full service detail
    drawer.querySelector('[data-testid="quick-inspect-open-detail"]').click()
    await settle()
    expect(mocks.routerPush).toHaveBeenCalledWith({ name: 'service-detail', params: { id: '1' } })

    // Card view also exposes quick inspect trigger
    mocks.routerPush.mockClear()
    await chooseMore(wrapper, 'view-cards')
    await nextTick()
    await wrapper.get('[data-testid="service-card-1"] [data-testid="service-card-inspect"]').trigger('click')
    await settle()
    expect(document.body.querySelector('[data-testid="service-quick-inspect-drawer"]')).not.toBeNull()
    document.body.querySelector('[data-testid="quick-inspect-close"]').click()
    await settle()
    expect(route.query).toEqual({ kind: 'web', q: 'emby' })
  })

  it('preserves list cycle traffic in ServiceQuickInspectDrawer after GET /services/{id} returns a ServiceView without traffic and avoids leaking traffic across services', async () => {
    mocks.fetchService.mockImplementation(async (id) => {
      const found = sampleServices.find((item) => String(item.id) === String(id)) || sampleServices[0]
      const { traffic: _listOnlyTraffic, ...serviceView } = found
      return { ...serviceView, revision: 9 }
    })
    const wrapper = mountPage()
    await settle()

    // Service 1 carries cycle traffic on the list item; detail response omits `traffic`
    await wrapper.get('[data-testid="service-row-1"] [data-testid="service-row-inspect"]').trigger('click')
    await settle()

    expect(mocks.fetchService).toHaveBeenCalledWith('1')
    const drawer = document.body.querySelector('[data-testid="service-quick-inspect-drawer"]')
    expect(drawer).not.toBeNull()
    // Detail query has resolved (revision updated from fetched ServiceView)
    expect(drawer.textContent).toContain('r9')
    // Cycle traffic and its jump button remain intact
    const trafficBtn = drawer.querySelector('[data-testid="quick-inspect-traffic"]')
    expect(trafficBtn).not.toBeNull()
    expect(trafficBtn.textContent.trim()).toBe('3.00 KiB')

    trafficBtn.click()
    await settle()
    expect(mocks.routerPush).toHaveBeenCalledWith({
      name: 'service-detail',
      params: { id: '1' },
      query: { tab: 'activity' }
    })

    // Opening service 2 (no traffic in list) must not inherit service 1's traffic
    mocks.routerPush.mockClear()
    await wrapper.get('[data-testid="service-row-2"] [data-testid="service-row-inspect"]').trigger('click')
    await settle()

    expect(mocks.fetchService).toHaveBeenCalledWith('2')
    const drawer2 = document.body.querySelector('[data-testid="service-quick-inspect-drawer"]')
    expect(drawer2).not.toBeNull()
    expect(drawer2.textContent).toContain('Minecraft Server')
    expect(drawer2.querySelector('[data-testid="quick-inspect-traffic"]')).toBeNull()
    expect(drawer2.textContent).toContain('无数据')
  })

  it('exposes an always-visible toolbar BaseSegmented view switcher persisted in nre_services_view_mode and synced with ListMoreMenu', async () => {
    const wrapper = mountPage()
    await settle()

    const viewSwitch = wrapper.get('[data-testid="services-view-switch"]')
    expect(viewSwitch.attributes('role')).toBe('radiogroup')
    expect(wrapper.get('[data-testid="services-view-list"]').attributes('aria-checked')).toBe('true')
    expect(wrapper.get('[data-testid="services-view-cards"]').attributes('aria-checked')).toBe('false')
    expect(wrapper.find('[data-testid="services-data-table"]').exists()).toBe(true)

    await wrapper.get('[data-testid="services-view-cards"]').trigger('click')
    await nextTick()
    expect(localStorage.getItem('nre_services_view_mode')).toBe('cards')
    expect(wrapper.get('[data-testid="services-view-cards"]').attributes('aria-checked')).toBe('true')
    expect(wrapper.find('[data-testid="services-cards-grid"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="service-card-1"]').attributes('data-proto')).toBe('https')
    expect(wrapper.get('[data-testid="service-card-2"]').attributes('data-proto')).toBe('tcp')

    // ListMoreMenu reflects and controls the same viewMode state
    await chooseMore(wrapper, 'view-list')
    await nextTick()
    expect(localStorage.getItem('nre_services_view_mode')).toBe('list')
    expect(wrapper.get('[data-testid="services-view-list"]').attributes('aria-checked')).toBe('true')
    expect(wrapper.find('[data-testid="services-data-table"]').exists()).toBe(true)

    // Restores persisted cards preference across remount
    await wrapper.get('[data-testid="services-view-cards"]').trigger('click')
    await nextTick()
    wrapper.unmount()
    mounted.pop()

    const remounted = mountPage()
    await settle()
    expect(remounted.get('[data-testid="services-view-cards"]').attributes('aria-checked')).toBe('true')
    expect(remounted.find('[data-testid="services-cards-grid"]').exists()).toBe(true)
  })

  it('color-codes protocol badges across HTTPS, HTTP, TCP, UDP, TLS SNI and proxy entries in list, card and quick inspect views', async () => {
    mocks.fetchServicesPage.mockResolvedValue({
      items: [
        { ...sampleServices[0], id: 41, name: 'HTTPS App', entry: { frontend_url: 'https://sec.example.com' } },
        { ...sampleServices[0], id: 42, name: 'HTTP App', entry: { frontend_url: 'http://plain.example.com' } },
        { ...sampleServices[1], id: 43, name: 'TCP App', entry: { protocol: 'tcp', listen_mode: 'tcp', listen_port: 25565 } },
        { ...sampleServices[1], id: 44, name: 'UDP App', entry: { protocol: 'udp', listen_mode: 'tcp', listen_port: 19132 } },
        { ...sampleServices[1], id: 45, name: 'SNI App', entry: { protocol: 'tcp', listen_mode: 'tls_sni', listen_port: 443, sni_hosts: ['a.example.com'] } },
        { ...sampleServices[1], id: 46, name: 'Proxy App', entry: { protocol: 'tcp', listen_mode: 'proxy', listen_port: 1080 } }
      ],
      total: 6,
      page: 1,
      page_size: 50,
      counts: { all: 6, web: 2, port: 4, attention: 0 }
    })

    const wrapper = mountPage()
    await settle()

    const expected = [
      [41, 'https'],
      [42, 'http'],
      [43, 'tcp'],
      [44, 'udp'],
      [45, 'sni'],
      [46, 'proxy']
    ]
    for (const [id, proto] of expected) {
      const badge = wrapper.get(`[data-testid="service-row-${id}"] [data-testid="service-protocol-badge"]`)
      expect(badge.attributes('data-proto')).toBe(proto)
      expect(badge.classes()).toContain(`entry-address__mode--${proto}`)
    }

    await wrapper.get('[data-testid="services-view-cards"]').trigger('click')
    await nextTick()
    for (const [id, proto] of expected) {
      expect(wrapper.get(`[data-testid="service-card-${id}"]`).attributes('data-proto')).toBe(proto)
    }

    await wrapper.get('[data-testid="service-card-41"] [data-testid="service-card-inspect"]').trigger('click')
    await settle()
    const drawer = document.body.querySelector('[data-testid="service-quick-inspect-drawer"]')
    expect(drawer.querySelector('.quick-inspect__guidance')?.getAttribute('data-tone')).toBeTruthy()
    expect(drawer.querySelector('[data-testid="topology-public-entry"]')?.getAttribute('data-proto')).toBe('https')
  })

  it('renders in en-US with zero leaked Chinese across rows, filters, views, cards, drawer, delete modal and starters', async () => {
    setLocale('en-US', { persist: false })
    const wrapper = mountPage()
    await settle()

    expect(wrapper.text()).toContain('Publish Service')
    expect(wrapper.get('[data-testid="services-attention-filter"]').text()).toMatch(/Needs attention\s*3/)
    expect(wrapper.text()).toContain('Node upgrade required')
    expect(wrapper.text()).toContain('Other services')
    expect(wrapper.text()).toContain('Waiting for node Edge HK')
    expect(wrapper.text()).toContain('No data')
    expect(collectLeakedChinese(wrapper.element)).toEqual([])

    await chooseMore(wrapper, 'item-saved-views')
    await nextTick()
    expect(collectLeakedChinese(wrapper.element)).toEqual([])
    await wrapper.get('[data-testid="services-view-name"]').trigger('keydown', { key: 'Escape' })
    await openFilters(wrapper)
    await wrapper.get('[data-testid="list-more-trigger"]').trigger('click')
    expect(collectLeakedChinese(document.body)).toEqual([])
    await wrapper.get('[data-testid="list-more-trigger"]').trigger('click')

    await openRowMenu(wrapper, 1, 'Edit')
    expect(document.body.textContent).toContain('Edit Service')
    expect(collectLeakedChinese(document.body)).toEqual([])
    document.body.querySelector('.drawer__close').click()
    await settle()

    await wrapper.get('[data-testid="service-row-1"] [data-testid="service-row-inspect"]').trigger('click')
    await settle()
    expect(document.body.querySelector('[data-testid="service-quick-inspect-drawer"]')).not.toBeNull()
    expect(document.body.querySelector('[data-testid="quick-inspect-logs"]')?.textContent).toContain('Access Logs')
    expect(document.body.textContent).toContain('Open Full Details')
    expect(collectLeakedChinese(document.body)).toEqual([])
    document.body.querySelector('[data-testid="quick-inspect-close"]').click()
    await settle()

    await chooseMore(wrapper, 'view-cards')
    await nextTick()
    expect(collectLeakedChinese(wrapper.element)).toEqual([])

    await chooseMore(wrapper, 'bulk')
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

  it('steps through the current page and ignores a late inspect response for the previous service', async () => {
    attentionTotal = 0
    let finish
    mocks.fetchService.mockImplementationOnce(() => new Promise(resolve => { finish = resolve }))
    const wrapper = mountPage()
    await settle()
    await wrapper.get('[data-testid="service-row-1"] [data-testid="service-row-inspect"]').trigger('click')
    await settle()
    const inspector = document.querySelector('[data-testid="service-quick-inspect-drawer"]')
    const previous = inspector.querySelector('[data-testid="quick-inspect-previous"]')
    const next = inspector.querySelector('[data-testid="quick-inspect-next"]')
    expect(previous.getAttribute('aria-disabled')).toBe('true')
    previous.click()
    await settle()
    expect(mocks.fetchService).toHaveBeenCalledTimes(1)
    next.click()
    await settle()
    expect(mocks.fetchService).toHaveBeenLastCalledWith('2')
    expect(inspector.textContent).toContain('Minecraft Server')
    expect(inspector.textContent).not.toContain('3.00 KiB')
    finish({ ...sampleServices[0], name: 'Stale snapshot' })
    await settle()
    expect(inspector.textContent).not.toContain('Stale snapshot')
    expect(inspector.textContent).not.toContain('3.00 KiB')
    expect(wrapper.get('[data-testid="service-row-2"]').classes()).toContain('svc-row--inspected')

    const move = key => next.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true }))
    move('ArrowLeft')
    await settle()
    expect(inspector.textContent).toContain('3.00 KiB')
    for (let index = 0; index < sampleServices.length; index++) {
      move('ArrowRight')
      await settle()
    }
    expect(next.getAttribute('aria-disabled')).toBe('true')
    expect(mocks.fetchService).toHaveBeenLastCalledWith('5')
    expect(mocks.routerPush).not.toHaveBeenCalled()
    expect(mocks.fetchServicesPage).toHaveBeenCalledTimes(1)
    inspector.querySelector('[data-testid="quick-inspect-logs"]').click()
    await settle()
    expect(mocks.routerPush).toHaveBeenCalledWith({ path: '/logs', query: { service_id: '5' } })
    expect(mocks.patchService).not.toHaveBeenCalled()
  })

  it.each([403, 404])('withdraws the old row, inspection snapshot and commands after a %s', async status => {
    const wrapper = mountPage()
    await settle()
    const qc = queryClients.at(-1)
    qc.setQueryData(['service', '1'], sampleServices[0])
    mocks.fetchService.mockRejectedValueOnce({ status })
    await wrapper.get('[data-testid="service-row-1"] [data-testid="service-row-inspect"]').trigger('click')
    await settle()
    expect(qc.getQueryData(['service', '1'])).toBeNull()
    expect(wrapper.find('[data-testid="service-row-1"]').exists()).toBe(false)
    for (const selector of ['quick-inspect-edit', 'quick-inspect-copy', 'quick-inspect-open-detail', 'quick-inspect-retry']) {
      expect(document.querySelector('[data-testid="' + selector + '"]')).toBeNull()
    }
    expect(document.body.textContent).not.toContain('Emby Cinema')
    expect(document.body.textContent).not.toContain('emby.example.com')
    expect(mocks.patchService).not.toHaveBeenCalled()
  })

  it('prefers a current list failure to a cached healthy view and a late older response', async () => {
    const current = monitoredService()
    const old = { ...monitoredService(), revision: 2, health: { healthy: 2 } }
    mocks.fetchServicesPage.mockResolvedValue({ items: [current], page: 1, page_size: 50, total: 1 })
    const wrapper = mountPage()
    await settle()
    let finish
    mocks.fetchService.mockImplementationOnce(() => new Promise(resolve => { finish = resolve }))
    const qc = queryClients.at(-1)
    qc.setDefaultOptions({ queries: { staleTime: 30000 } })
    qc.setQueryData(['service', '1'], old)
    await wrapper.get('[data-testid="service-row-1"] [data-testid="service-row-inspect"]').trigger('click')
    await settle()
    const inspector = document.querySelector('[data-testid="quick-inspect-body"]')
    expect(inspector.textContent).toContain('HTTP 503')
    expect(mocks.fetchService).toHaveBeenCalledWith('1')
    finish(old)
    await settle()
    expect(inspector.textContent).toContain('HTTP 503')
    expect(qc.getQueryData(['service', '1']).revision).toBe(3)
  })

  it('shows the matching list snapshot on transient failure and can reload it without switching services', async () => {
    mocks.fetchService.mockRejectedValueOnce(Object.assign(new Error('unavailable'), { status: 503 }))
      .mockResolvedValueOnce({ ...sampleServices[0], name: 'Reloaded name' })
    const wrapper = mountPage()
    await settle()
    await wrapper.get('[data-testid="service-row-1"] [data-testid="service-row-inspect"]').trigger('click')
    await settle()
    const inspector = document.querySelector('[data-testid="service-quick-inspect-drawer"]')
    expect(inspector.textContent).toContain('Emby Cinema')
    expect(inspector.querySelector('[data-testid="quick-inspect-error"]')).not.toBeNull()
    inspector.querySelector('[data-testid="quick-inspect-reload"]').click()
    await settle()
    expect(inspector.textContent).toContain('Reloaded name')
    expect(inspector.querySelector('[data-testid="quick-inspect-error"]')).toBeNull()
    expect(mocks.fetchService.mock.calls.map(call => call[0])).toEqual(['1', '1'])
    expect(mocks.patchService).not.toHaveBeenCalled()
  })

  it('supports desktop docked contextual inspector with seamless row-to-row switching, live summary, logs link and Escape close', async () => {
    const origMatchMedia = window.matchMedia
    window.matchMedia = vi.fn().mockImplementation((query) => ({
      matches: query.includes('1200px'),
      media: query,
      addEventListener: vi.fn(),
      removeEventListener: vi.fn()
    }))
    try {
      const wrapper = mountPage()
      await settle()

      // Default collapsed so full-width list density stays intact
      expect(wrapper.find('.services-list-page__workspace--inspecting').exists()).toBe(false)
      expect(wrapper.find('.quick-inspect-dock').exists()).toBe(false)

      // Open docked inspector from row 1 inspect button
      await wrapper.get('[data-testid="service-row-1"] [data-testid="service-row-inspect"]').trigger('click')
      await settle()

      expect(mocks.routerPush).not.toHaveBeenCalled()
      expect(wrapper.find('.services-list-page__workspace--inspecting').exists()).toBe(true)
      const dock = wrapper.get('.quick-inspect-dock[data-testid="service-quick-inspect-drawer"]')
      expect(dock.text()).toContain('Emby Cinema')
      expect(dock.findAll('.quick-inspect__section').map((section) => section.attributes('data-testid')))
        .toEqual(['quick-inspect-status', 'quick-inspect-topology', 'quick-inspect-meta'])
        expect(dock.get('[data-testid="quick-inspect-status"] [data-testid="quick-inspect-actions"]').exists()).toBe(true)
      expect(wrapper.get('[data-testid="service-row-1"]').classes()).toContain('svc-row--inspected')

      // While inspecting on desktop, clicking another row switches inspector in-place without navigating away
      await wrapper.get('[data-testid="service-row-2"] [data-testid="service-row-status"]').trigger('click')
      await settle()
      expect(mocks.routerPush).not.toHaveBeenCalled()
      expect(dock.text()).toContain('Minecraft Server')
      expect(wrapper.get('[data-testid="service-row-2"]').classes()).toContain('svc-row--inspected')
      expect(wrapper.get('[data-testid="service-row-1"]').classes()).not.toContain('svc-row--inspected')

      // Clicking "View Access Logs" navigates to /logs?service_id=2 and closes inspector
      await dock.get('[data-testid="quick-inspect-logs"]').trigger('click')
      await settle()
      expect(mocks.routerPush).toHaveBeenCalledWith({ path: '/logs', query: { service_id: '2' } })
      expect(wrapper.find('.quick-inspect-dock').exists()).toBe(false)

      // Re-open and close with Escape key
      await wrapper.get('[data-testid="service-row-1"] [data-testid="service-row-inspect"]').trigger('click')
      await settle()
      expect(wrapper.find('.quick-inspect-dock').exists()).toBe(true)
      window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
      await nextTick()
      expect(wrapper.find('.quick-inspect-dock').exists()).toBe(false)
    } finally {
      window.matchMedia = origMatchMedia
    }
  })

  // Nothing has confirmed the Relay hop, although the backend answers.
  it.each([
    ['customLayers_noServiceNode', ''],
    ['customLayers_sameNode', 'edge-1']
  ])('shows the unconfirmed Relay hop of a route without a second node: %s', async (_, serviceAgentId) => {
    const url = 'http://10.0.0.8:80'
    const service = {
      ...sampleServices[0],
      id: 51,
      entry_agent_id: 'edge-1',
      service_agent_id: serviceAgentId,
      backends: [{ url }],
      routing: { path_mode: 'custom', relay_layers: [[20]] },
      path: { mode: 'custom', determined: true },
      nodes: [
        { agent_id: 'edge-1', name: 'Edge HK', roles: ['entry'], state: 'applied', online: true },
        { agent_id: 'local', name: 'Local Master', roles: ['relay'], state: 'applied', online: true }
      ],
      checks: [{ kind: 'probe', agent_id: 'edge-1', target: url, status: 'ok' }]
    }
    mocks.fetchServicesPage.mockResolvedValue({ items: [service], total: 1, page: 1, page_size: 50, counts: { all: 1, web: 1, port: 0, attention: 0 } })
    mocks.fetchService.mockResolvedValue(service)
    const wrapper = mountPage()
    await settle()
    const lines = (root) => root.findAll('[data-testid="service-route-line"]').map((line) => [line.attributes('data-state'), line.text()])
    const row = wrapper.get('[data-testid="service-row-51"]')
    expect(lines(row)).toEqual([['unknown', '未检测']])
    expect(row.find('[data-testid="service-row-via-filter"]').exists()).toBe(false)
    expect(row.get('[data-testid="service-row-route"]').text()).toMatch(/Edge HK\s*未检测\s*Relay ×1/)

    await row.get('[data-testid="service-row-inspect"]').trigger('click')
    await settle()
    const hops = [...document.body.querySelectorAll('[data-testid="quick-inspect-topology"] [data-hop]')]
    expect(hops.map((hop) => hop.dataset.hop + ':' + hop.dataset.state)).toEqual(['public:unknown', 'relay:unknown', 'backend:unknown'])
    document.body.querySelector('[data-testid="quick-inspect-close"]').click()
    await settle()

    await wrapper.get('[data-testid="services-view-cards"]').trigger('click')
    expect(lines(wrapper.get('[data-testid="service-card-51"]'))).toEqual([['unknown', '未检测']])
  })

  describe('docked panel', () => {
    const origMatchMedia = window.matchMedia
    let main
    beforeEach(() => {
      attentionTotal = 0
      window.matchMedia = vi.fn((query) => ({ matches: query.includes('1200px'), media: query, addEventListener: vi.fn(), removeEventListener: vi.fn() }))
      main = document.body.appendChild(document.createElement('main'))
      main.tabIndex = -1
    })
    afterEach(() => {
      window.matchMedia = origMatchMedia
      vi.restoreAllMocks()
    })
    const row = (wrapper, id) => wrapper.get(`[data-testid="service-row-${id}"]`)
    const dock = () => document.body.querySelector('.quick-inspect-dock')
    // Browsers report 0 for the keyboard and 1 or more for a pointer.
    const click = async (element, detail) => {
      element.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true, detail }))
      await settle()
    }
    const escape = async () => {
      document.activeElement.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }))
      await settle()
    }

    it('takes the focus when the row button or menu is used from the keyboard, and gives it back', async () => {
      const wrapper = mountPage(main)
      await settle()
      const button = row(wrapper, 2).get('[data-testid="service-row-inspect"]').element
      button.focus()
      await click(button, 0)
      expect(document.activeElement).toBe(dock().querySelector('h2'))
      expect(document.activeElement.textContent).toBe('Minecraft Server')
      // Stepping keeps the focus on the control in use.
      const next = dock().querySelector('[data-testid="quick-inspect-next"]')
      next.focus()
      await click(next, 0)
      expect(document.activeElement).toBe(next)
      await escape()
      expect(dock()).toBeNull()
      expect(row(wrapper, 3).element.contains(document.activeElement)).toBe(true)

      const trigger = row(wrapper, 5).get('.base-menu__trigger').element
      trigger.focus()
      await click(trigger, 0)
      await click(document.body.querySelector('[data-menu-item="inspect"]'), 0)
      expect(document.activeElement).toBe(dock().querySelector('h2'))
      await escape()
      expect(row(wrapper, 5).element.contains(document.activeElement)).toBe(true)
    })

    it('leaves the focus alone after a pointer click, also once the keyboard opened it before', async () => {
      const wrapper = mountPage(main)
      await settle()
      await click(row(wrapper, 1).get('[data-testid="service-row-inspect"]').element, 0)
      await escape()
      document.activeElement.blur()
      await click(row(wrapper, 2).get('[data-testid="service-row-status"]').element, 1)
      expect(dock().textContent).toContain('Minecraft Server')
      expect(dock().contains(document.activeElement)).toBe(false)
      await click(row(wrapper, 3).get('[data-testid="service-row-inspect"]').element, 1)
      expect(dock().contains(document.activeElement)).toBe(false)
      await escape()
      expect(row(wrapper, 3).element.contains(document.activeElement)).toBe(true)
    })

    it('returns to the control in use after its review is cancelled', async () => {
      const service = { ...sampleServices[4], version: 'v1' }
      mocks.fetchServicesPage.mockResolvedValue({ items: [service], total: 1, page: 1, page_size: 50, counts: { all: 1, web: 0, port: 1, attention: 0 } })
      mocks.fetchService.mockResolvedValue(service)
      const wrapper = mountPage(main)
      await settle()
      await click(row(wrapper, 5).get('[data-testid="service-row-inspect"]').element, 0)
      const retry = dock().querySelector('[data-testid="quick-inspect-retry"]')
      retry.focus()
      await click(retry, 0)
      expect(retry.disabled).toBe(true)
      const cancel = document.body.querySelector('[data-test="service-action-preview"] .btn--secondary')
      cancel.focus()
      await click(cancel, 0)
      expect(retry.disabled).toBe(false)
      expect(document.activeElement).toBe(retry)
    })

    it('gives the focus to a neighbour, else to the content area, when the service has left the list', async () => {
      const wrapper = mountPage(main)
      await settle()
      const refreshWith = async (services) => {
        mocks.fetchServicesPage.mockResolvedValue({ items: services, total: services.length, page: 1, page_size: 50, counts: { all: 5, web: 3, port: 2, attention: 0 } })
        await queryClients.at(-1).invalidateQueries()
        await settle()
      }
      route.query = { sort: 'name' }
      await settle()
      await click(row(wrapper, 5).get('[data-testid="service-row-inspect"]').element, 0)
      await refreshWith(sampleServices.slice(0, 4))
      expect(wrapper.find('[data-testid="service-row-5"]').exists()).toBe(false)
      expect(dock().textContent).toContain('Failed SSH')
      await escape()
      expect(row(wrapper, 4).element.contains(document.activeElement)).toBe(true)

      await click(row(wrapper, 4).get('[data-testid="service-row-inspect"]').element, 0)
      await refreshWith([])
      expect(dock()).toBeNull()
      expect(document.activeElement).toBe(main)
    })

    // Rows are 50px high, and 80px while the list is narrow.
    function layOut(wrapper) {
      let scrollTop = 0
      const height = () => (wrapper.find('.services-list-page__workspace--inspecting').exists() ? 80 : 50)
      Object.defineProperty(main, 'scrollTop', { configurable: true, get: () => scrollTop, set: (value) => { scrollTop = value } })
      vi.spyOn(Element.prototype, 'getBoundingClientRect').mockImplementation(function () {
        if (this === main) return new DOMRect(0, 0, 1000, 120)
        const index = [...document.querySelectorAll('.svc-row')].indexOf(this)
        return index < 0 ? new DOMRect() : new DOMRect(0, index * height() - scrollTop, 1000, height())
      })
      return (id) => row(wrapper, id).element.getBoundingClientRect().top
    }

    it('keeps the clicked row in place and restores the exact scroll position on close', async () => {
      const wrapper = mountPage(main)
      await settle()
      const top = layOut(wrapper)
      main.scrollTop = 130
      await click(row(wrapper, 4).get('[data-testid="service-row-status"]').element, 1)
      expect([main.scrollTop, top(4)]).toEqual([220, 20])
      await escape()
      expect([main.scrollTop, top(4)]).toEqual([130, 20])
    })

    it('does not jump back when the list was scrolled meanwhile', async () => {
      const wrapper = mountPage(main)
      await settle()
      const top = layOut(wrapper)
      const reveal = vi.fn()
      row(wrapper, 5).element.scrollIntoView = reveal
      await click(row(wrapper, 5).get('[data-testid="service-row-status"]').element, 1)
      main.scrollTop = 90
      expect(top(2)).toBe(-10)
      await escape()
      // The first row on screen stays where it was.
      expect(top(2)).toBe(-10)
      expect(reveal).not.toHaveBeenCalled()
      expect(row(wrapper, 5).element.contains(document.activeElement)).toBe(true)
    })
  })
})
