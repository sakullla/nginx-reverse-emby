import { monitoredService } from '../../components/service/list/__fixtures__/monitoredService.js'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import { nextTick, reactive, ref } from 'vue'
import ServicesListPage from './ServicesListPage.vue'
import { setLocale } from '../../i18n'
import { resetPickerStack } from '../../components/pickers/pickerStack.js'
import { resetRecentPicksCache } from '../../components/pickers/recentPicks.js'
import { resetModalStack } from '../../composables/useModalStack.js'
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

describe('ServicesListPage', () => {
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
  })
})
