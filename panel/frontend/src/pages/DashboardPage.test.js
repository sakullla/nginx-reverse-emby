import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { nextTick, ref } from 'vue'
import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import DashboardPage from './DashboardPage.vue'
import { __resetPreferenceCacheForTests } from '../hooks/usePreference'
import { ONBOARDING_CHECKLIST_KEY, reopenOnboardingChecklist } from '../components/dashboard/onboardingState'
import { setLocale, t } from '../i18n'
import { collectLeakedChinese } from '../test/zeroLeak'
import { fleetCountsQueryOptions } from '../components/dashboard/fleetQueries'
import { serviceHeadline } from '../components/service/list/servicePresenter'

const FLOW_REQUEST = { page: 1, pageSize: 100, sort: '-traffic' }

const issuesAttention = {
  ok: true,
  offline: { count: 1, agent_ids: ['a2'], affected_services: [{ id: 7 }] },
  blocked: { count: 0, agent_ids: [], affected_services: [] },
  sync_failed: { count: 0, agent_ids: [], affected_services: [] },
  expiring_certs: { count: 2, items: [] },
  certs_total: 4,
  services: {
    total: 3, web: 2, port: 1, by_status: { active: 2, failed: 1 },
    impaired: [{ id: 7, name: 'Emby', kind: 'web' }], blocked: [], attention: [{ id: 7, name: 'Emby', kind: 'web' }]
  }
}

const healthyAttention = {
  ok: true,
  offline: { count: 0, agent_ids: [], affected_services: [] },
  blocked: { count: 0, agent_ids: [], affected_services: [] },
  sync_failed: { count: 0, agent_ids: [], affected_services: [] },
  expiring_certs: { count: 0, items: [] },
  certs_total: 4,
  services: { total: 3, web: 2, port: 1, by_status: { active: 3 }, impaired: [], blocked: [], attention: [] }
}

const emptyAttention = {
  ...healthyAttention,
  certs_total: 0,
  services: { total: 0, web: 0, port: 0, by_status: {}, attention: [] }
}

const { useCertificatesSpy, openRankingSpy, agentsState, attentionState, servicesState, trafficState } = vi.hoisted(() => ({
  useCertificatesSpy: vi.fn(),
  openRankingSpy: vi.fn(),
  agentsState: { list: [], ref: null, isError: false, error: null, isFetching: false, refetch: null },
  attentionState: { data: null, ref: null, error: false, refetch: null, updatedAt: 0 },
  servicesState: { list: [], ref: null, isLoading: false },
  trafficState: { enabled: true }
}))

const RouterLinkStub = vi.hoisted(() => ({
  name: 'RouterLink',
  props: ['to'],
  template: '<a :data-to="typeof to === \'string\' ? to : JSON.stringify(to)"><slot /></a>'
}))

vi.mock('vue-router', () => ({
  useRoute: () => ({ path: '/', query: {} }),
  useRouter: () => ({ push: vi.fn(), replace: vi.fn() }),
  RouterLink: RouterLinkStub
}))

vi.mock('../context/useAuthState', async () => {
  const { ref: vueRef } = await import('vue')
  return { useAuthState: () => ({ hasToken: vueRef(true), credentialVersion: vueRef(0) }) }
})
const access = vi.hoisted(() => ({ permissions: ['resource.read', 'resource.write'] }))
vi.mock('../context/useAccessControl', () => ({
  useAccessControl: () => ({
    actor: ref({ permissions: access.permissions }),
    can: permission => access.permissions.includes(permission),
    loading: ref(false), error: ref(null), refreshActor: vi.fn()
  })
}))

// In-memory GET /agents (paged mode): counts of every status (they ignore
// the status filter) and one page of the requested status.
function fakeStatus(agent) {
  if (agent.status === 'offline') return 'offline'
  if (agent.sync_status === 'pending') return 'pending'
  return agent.sync_status === 'failed' ? 'failed' : 'online'
}
const fetchAgentsPage = vi.fn(async (params = {}) => {
  if (agentsState.isError) throw agentsState.error || new Error('failed')
  const counts = { all: 0, online: 0, offline: 0, failed: 0, pending: 0, upgrade: 0 }
  const matched = []
  for (const agent of agentsState.list) {
    if (params.upgrade === '0' && agent.config_blocked) continue
    counts.all += 1
    counts[fakeStatus(agent)] += 1
    if (agent.config_blocked) counts.upgrade += 1
    const status = params.status || ''
    if (status === 'upgrade' ? agent.config_blocked : (!status || fakeStatus(agent) === status)) matched.push(agent)
  }
  const size = params.pageSize || params.page_size || 20
  return { items: matched.slice(0, size), total: matched.length, page: 1, page_size: size, counts }
})
const fetchTrafficAggregate = vi.fn(async () => ({
  ok: true,
  agents: [{ agent_id: 'a1', name: 'edge-1', used_bytes: 1024 }, { agent_id: 'a2', name: 'edge-2', used_bytes: 2048 }]
}))
const fetchServicesPage = vi.fn(async () => {
  if (servicesState.isError) throw servicesState.error || new Error('services api down')
  return { items: servicesState.list, total: servicesState.total ?? servicesState.list.length, page: 1, page_size: 20 }
})
const fetchService = vi.fn(async id => {
  if (servicesState.detailError) throw servicesState.detailError
  return servicesState.list.find(item => String(item.id) === String(id)) ?? null
})

vi.mock('../hooks/useAttention', () => ({
  useAttention: () => ({
    data: attentionState.ref,
    dataUpdatedAt: ref(attentionState.updatedAt),
    isError: ref(attentionState.error),
    isFetching: ref(false),
    refetch: attentionState.refetch
  })
}))

vi.mock('../hooks/useCertificates', () => ({
  useCertificates: useCertificatesSpy.mockReturnValue({ data: ref([]) })
}))

vi.mock('../api', () => ({
  fetchSystemInfo: async () => {
    if (trafficState.infoError) throw new Error('system info down')
    return { traffic_stats_enabled: trafficState.enabled }
  },
  fetchTrafficAggregate: (...args) => fetchTrafficAggregate(...args),
  fetchAgentsPage: (...args) => fetchAgentsPage(...args),
  fetchServicesPage: (...args) => fetchServicesPage(...args),
  fetchService: (...args) => fetchService(...args),
  fetchAgents: () => { throw new Error('the overview must not load every node') },
  fetchAllServices: () => { throw new Error('the overview must not load every service') }
}))

vi.mock('../components/traffic/DashboardTrafficModule.vue', () => ({
  default: {
    name: 'DashboardTrafficModule',
    setup(_, { expose }) {
      expose({ openRanking: openRankingSpy, refresh: vi.fn() })
      return {}
    },
    template: '<div data-testid="traffic-module" />'
  }
}))

const mountedWrappers = []

function createQueryClient() {
  return new QueryClient({ defaultOptions: { queries: { retry: false, retryDelay: 0 } } })
}

async function mountPage(queryClient = createQueryClient()) {
  const wrapper = mount(DashboardPage, {
    attachTo: document.body,
    global: {
      plugins: [[VueQueryPlugin, { queryClient }]],
      components: { RouterLink: RouterLinkStub }
    }
  })
  mountedWrappers.push(wrapper)
  await flushPromises()
  return wrapper
}

function setAttention(data) {
  attentionState.data = data
  attentionState.ref = ref(data)
}

beforeEach(() => {
  access.permissions = ['resource.read', 'resource.write']
  localStorage.clear()
  __resetPreferenceCacheForTests()
  setLocale('zh-CN', { persist: false })
  agentsState.list = [
    { id: 'a1', name: 'edge-1', status: 'online', services_count: { web: 2, port: 1 } },
    { id: 'a2', name: 'edge-2', status: 'offline', services_count: { web: 0, port: 0 } }
  ]
  agentsState.isError = false
  agentsState.error = null
  agentsState.isFetching = false
  agentsState.refetch = vi.fn()
  attentionState.error = false
  attentionState.updatedAt = 0
  attentionState.refetch = vi.fn()
  fetchAgentsPage.mockClear()
  fetchServicesPage.mockClear()
  fetchService.mockClear()
  fetchTrafficAggregate.mockClear()
  trafficState.enabled = true
  trafficState.infoError = false
  setAttention(issuesAttention)
  servicesState.list = [
    { id: 7, kind: 'web', name: 'Emby', status: 'failed', entry_agent_id: 'a2', entry: { frontend_url: 'https://emby.example.com' }, traffic: { used_bytes: 4096 } },
    { id: 9, kind: 'port', name: 'Minecraft', status: 'active', entry_agent_id: 'a1', entry: { protocol: 'tcp', listen_port: 25565 }, traffic: { used_bytes: 2048 } }
  ]
  servicesState.isLoading = false
  servicesState.isError = false
  servicesState.error = null
  servicesState.detailError = null
})

afterEach(() => {
  while (mountedWrappers.length) mountedWrappers.pop().unmount()
  document.body.innerHTML = ''
  setLocale('zh-CN', { persist: false })
  vi.clearAllMocks()
})

const indexOf = (wrapper, testid) => wrapper.html().indexOf(`data-testid="${testid}"`)
async function toggleFlow(wrapper) {
  await wrapper.get('[data-testid="dashboard-toggle-flow"]').trigger('click')
  await flushPromises()
}

describe('DashboardPage health overview', () => {
  it('uses the same backend evidence as service details without changing either status filter', async () => {
    const impaired = Array.from({ length: 50 }, (_, index) => ({ id: index + 100 }))
    const blocked = Array.from({ length: 36 }, (_, index) => ({ id: index + 200 }))
    const media = {
      id: 1, kind: 'web', name: 'Media', status: 'active',
      backends: [{ url: 'http://one.test' }, { url: 'http://two.test' }],
      health: {
        healthy: 1, unhealthy: 1, targets: [
          { backend: 0, state: 'healthy', status_code: 200 },
          { backend: 1, state: 'unhealthy', reason: 'unexpected_status', status_code: 503 }
        ]
      }
    }
    servicesState.list = [media]
    setAttention({
      ...healthyAttention,
      services: {
        total: 87, by_status: { active: 1, failed: 49, degraded: 1, blocked: 36 }, impaired, blocked,
        attention: [...impaired, ...blocked, { id: media.id, name: media.name }]
      }
    })
    const wrapper = await mountPage()
    const to = key => wrapper.get(`[data-testid="attention-action-${key}"]`).attributes('data-to')
    expect(wrapper.get('[data-testid="attention-services"] .attention-row__title').text()).toBe('50 个运行异常')
    expect(to('services')).toBe('/services?status=impaired')
    expect(to('undelivered')).toBe('/services?status=blocked')
    expect(to('review')).toBe('/services/1')
    expect(wrapper.get('[data-testid="attention-review"]').text()).toContain(serviceHeadline(media, t).label)
    expect(wrapper.get('[data-testid="attention-evidence"]').text()).toContain('503')
    expect(fetchService.mock.calls).toEqual([['1']])
    expect(fetchServicesPage).not.toHaveBeenCalled()
    await wrapper.get('[data-testid="attention-toggle-plan"]').trigger('click')
    await wrapper.get('[data-testid="dashboard-refresh"]').trigger('click')
    await flushPromises()
    expect(to('services')).toBe('/services?status=impaired')
    expect(to('undelivered')).toBe('/services?status=blocked')
    expect(wrapper.get('[data-testid="attention-toggle-plan"]').attributes('aria-expanded')).toBe('true')
  })

  it('loads the reopened checklist when returning to cached counts and active issues', async () => {
    reopenOnboardingChecklist()
    const client = createQueryClient()
    await client.ensureQueryData(fleetCountsQueryOptions())
    const wrapper = await mountPage(client)
    expect(wrapper.get('[data-testid="attention-action-services"]').attributes('data-to')).toBe('/services/7')
    expect(wrapper.get('[data-testid="onboarding-checklist"]').isVisible()).toBe(true)
    expect(fetchServicesPage).toHaveBeenCalledWith({ page: 1, pageSize: 20 })
  })

  it('refreshes the same service within one issue group on the overview polling interval', async () => {
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] })
    try {
      const observed = code => ({
        ...servicesState.list[0],
        backends: [{ url: 'https://backend.example' }],
        health: { unhealthy: 1, targets: [{ backend: 0, state: 'unhealthy', reason: 'unexpected_status', status_code: code }] }
      })
      servicesState.list[0] = observed(503)
      const wrapper = await mountPage()
      expect(wrapper.get('[data-testid="attention-evidence"]').text()).toContain('503')
      servicesState.list[0] = observed(502)
      await vi.advanceTimersByTimeAsync(29_999)
      expect(fetchService).toHaveBeenCalledTimes(1)
      await vi.advanceTimersByTimeAsync(1)
      await flushPromises()
      expect(fetchService.mock.calls).toEqual([['7'], ['7']])
      expect(wrapper.get('[data-testid="attention-evidence"]').text()).toContain('502')
      expect(wrapper.get('[data-testid="attention-evidence"]').text()).not.toContain('503')
    } finally {
      vi.useRealTimers()
    }
  })

  it('rechecks both sources when the same service ID conflicts with its summary', async () => {
    fetchService.mockResolvedValueOnce({ ...servicesState.list[0], status: 'active' })
    const wrapper = await mountPage()
    expect(wrapper.find('[data-testid="attention-evidence"]').exists()).toBe(false)
    await wrapper.get('[data-testid="dashboard-evidence-error"] button').trigger('click')
    await flushPromises()
    expect(attentionState.refetch).toHaveBeenCalledTimes(1)
    expect(fetchService.mock.calls).toEqual([['7'], ['7']])
    expect(wrapper.find('[data-testid="dashboard-evidence-error"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="attention-services"]').text()).toContain(serviceHeadline(servicesState.list[0], t).label)
  })

  it.each([403, 404])('withdraws the previous service and its evidence on a %i response, then rechecks access', async status => {
    const wrapper = await mountPage()
    const row = () => wrapper.get('[data-testid="attention-services"]')
    expect(row().text()).toContain('Emby')
    fetchService.mockRejectedValueOnce({ status })
    await wrapper.get('[data-testid="dashboard-refresh"]').trigger('click')
    await flushPromises()
    expect(row().text()).not.toContain('Emby')
    expect(wrapper.find('[data-to="/services/7"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="attention-evidence"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="attention-action-offline"]').attributes('data-to')).toBe('/agents/a2')
    await wrapper.get('[data-testid="dashboard-evidence-error"] button').trigger('click')
    await flushPromises()
    expect(attentionState.refetch).toHaveBeenCalledTimes(2)
    expect(row().text()).toContain('Emby')
    expect(wrapper.get('[data-testid="attention-action-services"]').attributes('data-to')).toBe('/services/7')
  })

  it('keeps a dated diagnosis during a temporary failure and retries just that service', async () => {
    const wrapper = await mountPage()
    servicesState.detailError = { status: 503 }
    await wrapper.get('[data-testid="dashboard-refresh"]').trigger('click')
    await vi.waitFor(() => expect(wrapper.get('[data-testid="dashboard-evidence-error"]').text()).toContain('刷新失败，显示'))
    expect(wrapper.get('[data-testid="attention-action-services"]').attributes('data-to')).toBe('/services/7')
    const requests = fetchService.mock.calls.length
    servicesState.detailError = null
    await wrapper.get('[data-testid="dashboard-evidence-error"] button').trigger('click')
    await flushPromises()
    expect(fetchService).toHaveBeenCalledTimes(requests + 1)
    expect(attentionState.refetch).toHaveBeenCalledTimes(1)
    expect(wrapper.find('[data-testid="dashboard-evidence-error"]').exists()).toBe(false)
  })

  it('keeps a retired service hidden while permission rechecks fail temporarily', async () => {
    const client = createQueryClient()
    const wrapper = await mountPage(client)
    const row = () => wrapper.get('[data-testid="attention-services"]')
    await wrapper.get('[data-testid="attention-scope"]').trigger('click')
    expect(wrapper.get('[data-testid="attention-related"]').text()).toContain('Emby')
    fetchService.mockRejectedValueOnce({ status: 403 })
    await wrapper.get('[data-testid="dashboard-refresh"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="attention-scope"]').exists()).toBe(false)
    servicesState.detailError = { status: 503 }
    await wrapper.get('[data-testid="dashboard-evidence-error"] button').trigger('click')
    await vi.waitFor(() => expect(client.isFetching()).toBe(0))
    expect(row().text()).not.toContain('Emby')
    expect(wrapper.find('[data-to="/services/7"]').exists()).toBe(false)
    servicesState.detailError = null
    await wrapper.get('[data-testid="dashboard-evidence-error"] button').trigger('click')
    await flushPromises()
    expect(row().text()).toContain('Emby')
  })

  it('keeps an online node with no revisions neutral in the expanded breakdown', async () => {
    agentsState.list = [{ id: 'new', status: 'online', current_revision: 0, desired_revision: 0 }]
    setAttention(healthyAttention)
    const wrapper = await mountPage()
    await wrapper.get('[data-testid="health-toggle"]').trigger('click')
    const nodes = wrapper.get('[data-testid="health-stat-nodes"]')
    expect(nodes.text()).toContain('1 / 1 在线')
    expect(nodes.text()).toContain('1 未报异常')
    expect(nodes.text()).not.toContain('已同步')
  })

  it('keeps a late diagnosis from attaching to a different incident and hides resolved evidence', async () => {
    let finish
    fetchService.mockImplementationOnce(() => new Promise(resolve => { finish = resolve }))
    const wrapper = await mountPage()
    const ref = { id: 9, name: 'New issue' }
    attentionState.ref.value = {
      ...issuesAttention,
      services: { ...issuesAttention.services, impaired: [ref], attention: [ref] }
    }
    await flushPromises()
    finish(servicesState.list[0])
    await flushPromises()
    expect(wrapper.get('[data-testid="attention-action-services"]').attributes('data-to')).toBe('/services/9')
    expect(wrapper.find('[data-testid="attention-evidence"]').exists()).toBe(false)
    await wrapper.get('[data-testid="dashboard-evidence-error"] button').trigger('click')
    expect(attentionState.refetch).toHaveBeenCalledTimes(1)
  })

  it('keeps stale counts with their own timestamps while refreshing only the failed area', async () => {
    attentionState.updatedAt = new Date().setHours(10, 12, 34, 0)
    attentionState.error = true
    const wrapper = await mountPage()
    expect(wrapper.get('[data-testid="attention-error"]').text()).toContain('10:12:34')
    expect(wrapper.get('[data-testid="attention-action-services"]').attributes('data-to')).toBe('/services/7')
    agentsState.isError = true
    await wrapper.get('[data-testid="dashboard-refresh"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="dashboard-agents-error"]').text()).toContain('刷新失败')
    expect(wrapper.get('[data-testid="health-stat-nodes"]').text()).toContain('1 / 2')
    agentsState.isError = false
    await wrapper.get('[data-testid="dashboard-agents-retry"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="dashboard-agents-error"]').exists()).toBe(false)
    expect(attentionState.refetch).toHaveBeenCalledTimes(1)
  })

  it('does not offer publication or joining to a read-only actor even when the visible set is empty', async () => {
    access.permissions = ['resource.read']
    const wrapper = await mountPage()
    expect(wrapper.find('[data-testid="dashboard-publish-service"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="attention-action-services"]').exists()).toBe(true)
    agentsState.list = []
    attentionState.ref.value = emptyAttention
    await wrapper.get('[data-testid="dashboard-refresh"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="dashboard-empty-nodes"]').text()).toContain('仅可查看')
    expect(wrapper.find('[data-testid="dashboard-empty-nodes"] a').exists()).toBe(false)
    expect(wrapper.find('[data-testid="onboarding-checklist"]').exists()).toBe(false)
  })

  it('refreshes active queries once and keeps refresh disabled until the pending summary settles', async () => {
    let finish
    attentionState.refetch.mockReturnValueOnce(new Promise(resolve => { finish = resolve }))
    const wrapper = await mountPage()
    fetchAgentsPage.mockClear()
    fetchServicesPage.mockClear()
    const button = wrapper.get('[data-testid="dashboard-refresh"]')
    await button.trigger('click')
    await button.trigger('click')
    expect(button.attributes('aria-busy')).toBe('true')
    expect(attentionState.refetch).toHaveBeenCalledTimes(1)
    expect(fetchAgentsPage.mock.calls.map(([query]) => query.status)).toEqual(['offline'])
    expect(fetchServicesPage).not.toHaveBeenCalled()
    expect(fetchService).toHaveBeenCalledTimes(2)
    finish()
    await flushPromises()
    expect(button.attributes('aria-busy')).toBe('false')
  })

  it('keeps the last update time visible to touch users after a count refresh', async () => {
    attentionState.updatedAt = new Date().setHours(9, 8, 7, 0)
    const wrapper = await mountPage()
    const button = wrapper.get('[data-testid="dashboard-refresh"]')
    expect(button.attributes('title')).toBe('刷新概览')
    expect(button.attributes('aria-label')).toBe('刷新概览')
    expect(wrapper.get('[data-testid="dashboard-updated"]').text()).toContain('09:08:07')
    attentionState.ref.value = healthyAttention
    await flushPromises()
    expect(wrapper.find('[data-testid="attention-action-services"]').exists()).toBe(false)
  })

  it('leads with a direct object action, followed by totals, the trend and optional traffic flow', async () => {
    const wrapper = await mountPage()
    const order = ['attention-list', 'health-hero', 'traffic-module', 'traffic-flow'].map((id) => indexOf(wrapper, id))
    expect(order.every((idx) => idx >= 0), wrapper.html()).toBe(true)
    expect([...order].sort((a, b) => a - b)).toEqual(order)

    const rows = (group) => wrapper.get(`[data-testid="attention-group-${group}"]`).findAll('[data-tone][data-testid]').map((row) => row.attributes('data-testid'))
    expect(rows('impact')).toEqual(['attention-services', 'attention-offline'])
    expect(rows('plan')).toEqual(['attention-certs'])
    expect(wrapper.get('[data-testid="attention-action-offline"]').attributes('data-to')).toBe('/agents/a2')
    expect(wrapper.get('[data-testid="attention-action-services"]').attributes('data-to')).toBe('/services/7')
    expect(wrapper.get('[data-testid="dashboard-publish-service"]').attributes('data-to')).toBe('/services/new')
    expect(wrapper.findAll('.btn--primary').map(button => button.attributes('data-testid'))).toEqual(['attention-action-services'])
    expect(fetchService).toHaveBeenCalledWith('7')
    expect(wrapper.get('[data-testid="attention-services"]').text()).toContain(serviceHeadline(servicesState.list[0], t).label)
    // Publishing has one entry once there are services.
    expect(wrapper.find('[data-testid="dashboard-quick-launch"]').exists()).toBe(false)
  })

  it('shows key numbers from the summaries without querying certificates separately', async () => {
    const wrapper = await mountPage()
    // Node numbers come from server counts: one paged request while healthy.
    expect(fetchAgentsPage).toHaveBeenCalledTimes(1)
    expect(fetchAgentsPage).toHaveBeenCalledWith(expect.objectContaining({ status: 'offline', page: 1, pageSize: 6 }))
    expect(wrapper.get('[data-testid="health-stat-services"]').text()).toContain('3')
    expect(wrapper.get('[data-testid="health-stat-nodes"]').text()).toContain('1 / 2 在线')
    expect(wrapper.get('[data-testid="health-stat-certs"]').text()).toContain('4')
    expect(wrapper.get('[data-testid="health-stat-traffic"]').text()).toContain('3.00 KiB')
    await wrapper.get('[data-testid="health-stat-traffic"]').trigger('click')
    expect(openRankingSpy).toHaveBeenCalledTimes(1)
    expect(fetchTrafficAggregate).toHaveBeenCalledTimes(1)
    expect(useCertificatesSpy).not.toHaveBeenCalled()
  })

  it('explains that traffic statistics are off and requests no traffic', async () => {
    trafficState.enabled = false
    const wrapper = await mountPage()
    expect(wrapper.get('[data-testid="health-stat-traffic"]').text()).toContain('流量统计已关闭')
    expect(wrapper.get('[data-testid="traffic-flow-off"]').text()).toContain('NRE_TRAFFIC_STATS_ENABLED')
    expect(wrapper.find('[data-testid="traffic-module"]').exists()).toBe(false)
    expect(fetchTrafficAggregate).not.toHaveBeenCalled()
    expect(fetchServicesPage).not.toHaveBeenCalled()
  })

  it('reports each node problem once, with node names that open the node', async () => {
    agentsState.list = [
      { id: 'a1', name: 'edge-1', status: 'online' },
      { id: 'a2', name: 'edge-2', status: 'offline' },
      { id: 'a3', name: 'edge-3', status: 'online', sync_status: 'failed' },
      { id: 'a4', name: 'edge-4', status: 'online', sync_status: 'failed' }
    ]
    const wrapper = await mountPage()
    // Server counts: online 1, offline 1, failed 2. Failed nodes are connected, not offline.
    await wrapper.get('[data-testid="attention-toggle-plan"]').trigger('click')
    expect(wrapper.get('[data-testid="health-stat-nodes"]').text()).toContain('3 / 4')
    const links = (key) => wrapper.get(`[data-testid="attention-${key}"]`).findAll('[data-testid="attention-link"]')
      .map((link) => [link.text(), link.attributes('data-to')])
    expect(links('offline')).toEqual([['edge-2', '/agents/a2']])
    expect(links('sync')).toEqual([['edge-3', '/agents/a3'], ['edge-4', '/agents/a4']])
    const attentionPanel = wrapper.get('[data-testid="attention-list"]')
    expect(attentionPanel.findAll('[data-testid="attention-offline"]')).toHaveLength(1)
    expect(attentionPanel.findAll('[data-testid="attention-sync"]')).toHaveLength(1)
    expect(attentionPanel.text()).not.toContain('edge-1')
  })

  it('counts upgrade nodes from the server, not from the loaded page', async () => {
    const upgrade = (id, status = 'online') => ({ id, name: id, status, config_blocked: 'needs_upgrade', needs_upgrade: true })
    agentsState.list = [
      { id: 'a1', name: 'edge-1', status: 'online' },
      { id: 'a2', name: 'edge-2', status: 'offline' },
      ...Array.from({ length: 40 }, (_, index) => upgrade(`u${index}`))
    ]
    setAttention(healthyAttention)
    const wrapper = await mountPage()
    // One page of 6 upgrade nodes is loaded; the row counts all 40.
    expect(fetchAgentsPage).toHaveBeenCalledWith(expect.objectContaining({ status: 'upgrade', pageSize: 6 }))
    expect(wrapper.get('[data-testid="attention-action-upgrade"]').text()).toContain('40 个节点待升级')
    await wrapper.get('[data-testid="attention-toggle-plan"]').trigger('click')
    expect(wrapper.get('[data-testid="attention-upgrade"]').text()).toContain('40 个节点需要升级')
    const more = wrapper.get('[data-testid="attention-more-upgrade"]')
    expect(more.text()).toBe('另有 37 个')
    expect(wrapper.get('[data-testid="attention-action-upgrade"]').attributes('data-to')).toBe('/agents?status=upgrade')
    // The node list is newer than the attention summary: still reported.
    expect(wrapper.get('[data-testid="attention-offline"]').text()).toContain('1 个节点离线')
  })

  it('opens pending work without claiming external availability, and distinguishes incomplete older snapshots', async () => {
    agentsState.list = [{ id: 'local', status: 'online' }]
    setAttention({ ...healthyAttention, services: { ...healthyAttention.services, by_status: { pending: 2, active: 1 } } })
    const wrapper = await mountPage()
    const summary = () => wrapper.get('[data-testid="attention-clear"] .attention-clear__title')
    expect(summary().text()).toContain('2 个服务等待节点同步')
    expect(summary().attributes('data-to')).toBe('/services?status=pending')
    attentionState.ref.value = { ...healthyAttention, services: { ...healthyAttention.services, by_status: { disabled: 3 } } }
    await flushPromises()
    expect(summary().attributes('data-to')).toBe('/services?status=disabled')
    attentionState.ref.value = { ...healthyAttention, services: { total: 3, by_status: { active: 3 }, attention: [] } }
    await flushPromises()
    expect(summary().text()).toBe('服务状态信息不完整')
    expect(summary().attributes('data-to')).toBe('/services')
    expect(fetchService).not.toHaveBeenCalled()
  })

  it('replaces the list with one status line when everything is healthy', async () => {
    agentsState.list = [{ id: 'local', status: 'online', services_count: { web: 3, port: 0 } }]
    setAttention(healthyAttention)
    const wrapper = await mountPage()
    expect(wrapper.get('[data-testid="attention-clear"] .attention-clear__title').text()).toBe('当前未发现需处理的异常')
    expect(wrapper.find('[data-testid="attention-list"]').exists()).toBe(false)
    expect(wrapper.find('.dashboard__lead--split').exists()).toBe(false)
    expect(wrapper.get('[data-testid="health-stat-nodes"]').attributes('data-to')).toBe('/agents')
    expect(wrapper.find('[data-testid="onboarding-checklist"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="traffic-flow-chart"]').exists()).toBe(false)
    expect(fetchServicesPage).not.toHaveBeenCalled()
    expect(fetchService).not.toHaveBeenCalled()
  })

  it('draws the traffic flow from one services request, never one per node', async () => {
    const wrapper = await mountPage()
    expect(fetchServicesPage).not.toHaveBeenCalled()
    await toggleFlow(wrapper)
    expect(fetchServicesPage).toHaveBeenCalledTimes(1)
    expect(fetchServicesPage).toHaveBeenCalledWith(FLOW_REQUEST)
    const flow = wrapper.get('[data-testid="traffic-flow"]')
    const nodes = flow.findAll('[data-testid="traffic-flow-node"]')
    // Names come from the traffic summary; a2 is offline in the attention summary.
    expect(nodes.map((node) => node.text())).toEqual(['edge-2离线4.00 KiB', 'edge-12.00 KiB'])
    expect(flow.get('[data-testid="traffic-flow-diagnose"]').attributes('data-to')).toBe('/services/7?tab=diagnostics')
    await toggleFlow(wrapper)
    await wrapper.get('[data-testid="dashboard-refresh"]').trigger('click')
    await flushPromises()
    expect(fetchServicesPage).toHaveBeenCalledTimes(1)
    expect(flow.find('[data-testid="traffic-flow-chart"]').exists()).toBe(false)
  })

  it('tells zero traffic from missing traffic data', async () => {
    servicesState.list = servicesState.list.map((service) => ({ ...service, traffic: { used_bytes: 0 } }))
    const empty = await mountPage()
    await toggleFlow(empty)
    expect(empty.find('[data-testid="traffic-flow-empty"]').exists()).toBe(true)
    servicesState.list = servicesState.list.map(({ traffic, ...service }) => service)
    const missing = await mountPage()
    await toggleFlow(missing)
    expect(missing.find('[data-testid="traffic-flow-unavailable"]').exists()).toBe(true)
  })

  it('retries the system information the traffic blocks depend on', async () => {
    trafficState.infoError = true
    const wrapper = await mountPage()
    expect(wrapper.get('[data-testid="dashboard-settings-error"]').text()).toContain('无法读取流量统计设置')
    trafficState.infoError = false
    await wrapper.get('[data-testid="dashboard-settings-error"] button').trigger('click')
    await flushPromises()
    await toggleFlow(wrapper)
    expect(wrapper.find('[data-testid="traffic-flow-chart"]').exists()).toBe(true)
  })

  it('handles attention and node load failures per block, each with retry', async () => {
    attentionState.error = true
    setAttention(undefined)
    const withAttErr = await mountPage()
    expect(withAttErr.find('[data-testid="attention-clear"]').exists()).toBe(false)
    await withAttErr.get('[data-testid="attention-retry"]').trigger('click')
    expect(attentionState.refetch).toHaveBeenCalledTimes(1)
    // The node list still names offline nodes while the summary is down.
    expect(withAttErr.get('[data-testid="attention-offline"]').text()).toContain('edge-2')
    // The traffic flow does not depend on the summary.
    await toggleFlow(withAttErr)
    expect(withAttErr.findAll('[data-testid="traffic-flow-service"]')).toHaveLength(2)

    servicesState.isError = true
    servicesState.error = new Error('services unavailable')
    const withBothErr = await mountPage()
    await toggleFlow(withBothErr)
    const flowError = withBothErr.get('[data-testid="traffic-flow-error"]')
    expect(flowError.text()).toContain('services unavailable')
    const servicesBefore = fetchServicesPage.mock.calls.length
    await flowError.get('button').trigger('click')
    await flushPromises()
    expect(fetchServicesPage.mock.calls.length).toBeGreaterThan(servicesBefore)
    servicesState.isError = false
    servicesState.error = null

    attentionState.error = false
    setAttention(issuesAttention)
    agentsState.list = []
    agentsState.isError = true
    agentsState.error = new Error('network down')
    const wrapper = await mountPage()
    const errorState = wrapper.get('[data-testid="dashboard-agents-error"]')
    expect(errorState.text()).toContain('节点列表加载失败')
    expect(errorState.text()).toContain('network down')
    expect(wrapper.find('[data-testid="onboarding-checklist"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="health-stat-nodes"]').text()).toContain('—')
    expect(wrapper.find('[data-testid="attention-list"]').exists()).toBe(true)

    const before = fetchAgentsPage.mock.calls.length
    await errorState.get('button').trigger('click')
    await flushPromises()
    expect(fetchAgentsPage.mock.calls.length).toBeGreaterThan(before)
  })

  it('keeps the previous flow and offers a retry when a refresh fails', async () => {
    const wrapper = await mountPage()
    await toggleFlow(wrapper)
    servicesState.isError = true
    servicesState.error = new Error('services unavailable')
    await wrapper.get('[data-testid="dashboard-refresh"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="traffic-flow-chart"]').exists()).toBe(true)
    servicesState.isError = false
    await wrapper.get('[data-testid="traffic-flow-retry"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="traffic-flow-retry"]').exists()).toBe(false)
  })

  it('does not start flow analysis or claim a healthy state while the summary is loading', async () => {
    agentsState.list = [{ id: 'local', status: 'online' }]
    attentionState.error = false
    setAttention(undefined)
    const wrapper = await mountPage()
    expect(wrapper.find('[data-testid="traffic-flow"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="attention-loading"]').isVisible()).toBe(true)
    expect(wrapper.find('[data-testid="attention-clear"]').exists()).toBe(false)
    expect(fetchServicesPage).not.toHaveBeenCalled()

    attentionState.ref.value = issuesAttention
    await flushPromises()
    const flow = wrapper.get('[data-testid="traffic-flow"]')
    expect(fetchServicesPage).not.toHaveBeenCalled()
    await toggleFlow(wrapper)
    expect(fetchServicesPage).toHaveBeenCalledTimes(1)
    expect(fetchServicesPage).toHaveBeenCalledWith(FLOW_REQUEST)
    expect(flow.findAll('[data-testid="traffic-flow-service"]').length).toBeGreaterThan(0)
  })
})

describe('DashboardPage with zero services', () => {
  beforeEach(() => {
    agentsState.list = [{ id: 'local', status: 'online', services_count: { web: 0, port: 0 } }]
    servicesState.list = []
    setAttention(emptyAttention)
  })

  it.each([
    [[], '先接入一台节点', '/agents'],
    [[{ id: 'offline', status: 'offline' }], '恢复在线节点', '/agents/offline'],
    [[{ id: 'old', status: 'online', config_blocked: 'needs_upgrade' }], '先升级节点', '/agents/old'],
    [[{ id: 'wait', status: 'online', sync_status: 'pending' }], '检查节点状态', '/agents/wait'],
    [[{ id: 'a', status: 'online', sync_status: 'failed' }, { id: 'b', status: 'online', sync_status: 'failed' }], '检查节点状态', '/agents?status=failed'],
    [[{ id: 'fail', status: 'online', sync_status: 'failed' }], '检查节点状态', '/agents/fail']
  ])('offers the appropriate recovery path for %j', async (nodes, title, target) => {
    if (!nodes.length) access.permissions.push('system.admin')
    agentsState.list = nodes
    const wrapper = await mountPage()
    expect(wrapper.get('[data-testid="onboarding-step-node"]').text()).toContain(title)
    if (nodes.length === 1) expect(wrapper.get('[data-testid="onboarding-step-node"]').text()).toContain(nodes[0].id)
    expect(wrapper.get('[data-testid="onboarding-add-node"]').attributes('data-to')).toBe(target)
    expect(wrapper.find('[data-testid="onboarding-add-web"]').exists()).toBe(false)
    await wrapper.get('[data-testid="onboarding-dismiss"]').trigger('click')
    expect(wrapper.find('[data-testid="dashboard-empty-add-web"]').exists()).toBe(false)
    await wrapper.get('[data-testid="dashboard-resume"]').trigger('click')
    expect(wrapper.get('[data-testid="onboarding-step-node"]').text()).toContain(title)
  })

  it('lets a publisher use an existing node but reserves enrollment for an administrator', async () => {
    const wrapper = await mountPage()
    expect(wrapper.find('[data-testid="dashboard-quick-nodes"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="onboarding-add-web"]').attributes('data-to')).toContain('/services/new')
    agentsState.list = []
    const withoutNodes = await mountPage()
    expect(withoutNodes.find('[data-testid="onboarding-add-node"]').exists()).toBe(false)
    expect(withoutNodes.get('[data-testid="onboarding-step-node"]').text()).toContain('联系管理员')
    await withoutNodes.get('[data-testid="onboarding-dismiss"]').trigger('click')
    expect(withoutNodes.find('[data-testid="dashboard-empty-nodes"] a').exists()).toBe(false)
  })

  it('keeps publishing available if the node awaiting an upgrade is offline', async () => {
    agentsState.list.push({ id: 'other', status: 'offline', config_blocked: 'needs_upgrade' })
    const wrapper = await mountPage()
    expect(wrapper.get('[data-testid="onboarding-add-web"]').attributes('data-to')).toContain('/services/new')
    expect(wrapper.find('[data-testid="onboarding-add-node"]').exists()).toBe(false)
  })

  it('asks for only one eligible node when the upgrade sample cannot prove availability', async () => {
    agentsState.list.push(...Array.from({ length: 7 }, (_, index) => ({
      id: `old-${index}`, status: 'offline', config_blocked: 'needs_upgrade'
    })))
    const wrapper = await mountPage()
    expect(fetchAgentsPage).toHaveBeenCalledWith(expect.objectContaining({ status: 'online', upgrade: '0', pageSize: 1 }))
    expect(wrapper.get('[data-testid="onboarding-add-web"]').attributes('data-to')).toContain('/services/new')
  })

  it('never converts a failed node lookup into a first-run setup prompt', async () => {
    agentsState.isError = true
    const wrapper = await mountPage()
    expect(wrapper.find('[data-testid="onboarding-checklist"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="dashboard-publish-service"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="dashboard-agents-error"]').isVisible()).toBe(true)
  })

  it('puts the onboarding checklist first with publishing as the primary action', async () => {
    const wrapper = await mountPage()
    expect(indexOf(wrapper, 'onboarding-checklist')).toBeGreaterThanOrEqual(0)
    expect(indexOf(wrapper, 'onboarding-checklist')).toBeLessThan(indexOf(wrapper, 'health-hero'))
    const addWeb = wrapper.get('[data-testid="onboarding-add-web"]')
    expect(addWeb.attributes('data-to')).toContain('/services/new')
    expect(addWeb.attributes('data-to')).toContain('"kind":"web"')
    expect(wrapper.find('[data-testid="dashboard-publish-service"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="health-hero"]').isVisible()).toBe(false)
    await wrapper.get('[data-testid="dashboard-toggle-details"]').trigger('click')
    expect(wrapper.get('[data-testid="health-hero"]').isVisible()).toBe(true)
    expect(wrapper.find('[data-testid="dashboard-empty-services"]').exists()).toBe(false)

    // A real service completes step 2 (the attention summary counts it).
    expect(fetchServicesPage).not.toHaveBeenCalled()
    servicesState.list = [{ id: 5, kind: 'web', name: 'Emby', entry: { frontend_url: 'https://emby.example.com' } }]
    attentionState.ref.value = { ...emptyAttention, services: { total: 1, web: 1, port: 0, by_status: { active: 1 }, attention: [] } }
    await flushPromises()
    expect(wrapper.find('[data-testid="onboarding-step-verify"]').exists()).toBe(true)
    expect(fetchServicesPage).toHaveBeenCalledWith({ page: 1, pageSize: 20 })
  })

  it('keeps a publish card when the checklist was skipped, and reopens the checklist on request', async () => {
    const wrapper = await mountPage()
    await wrapper.get('[data-testid="onboarding-dismiss"]').trigger('click')
    await nextTick()
    expect(wrapper.find('[data-testid="onboarding-checklist"]').exists()).toBe(false)
    const guide = wrapper.get('[data-testid="dashboard-empty-services"]')
    expect(guide.get('[data-testid="dashboard-empty-add-media"]').attributes('data-to')).toContain('"template":"webEmby"')
    expect(guide.get('[data-testid="dashboard-empty-add-web"]').attributes('data-to')).toContain('"kind":"web"')
    expect(guide.get('[data-testid="dashboard-empty-add-port"]').attributes('data-to')).toContain('"kind":"port"')
    expect(wrapper.find('[data-testid="dashboard-quick-launch"]').exists()).toBe(true)

    reopenOnboardingChecklist()
    await nextTick()
    expect(wrapper.find('[data-testid="onboarding-checklist"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="dashboard-empty-services"]').exists()).toBe(false)
  })

  it('stays dismissed across reloads', async () => {
    localStorage.setItem(`pref:${ONBOARDING_CHECKLIST_KEY}`, JSON.stringify({
      started: true,
      dismissed: true,
      verifyDone: false,
      httpsDone: false,
      reopened: false
    }))
    __resetPreferenceCacheForTests()
    const wrapper = await mountPage()
    expect(wrapper.find('[data-testid="onboarding-checklist"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="dashboard-empty-services"]').exists()).toBe(true)
  })

  it('renders cleanly in en-US with zero leaked Chinese', async () => {
    setLocale('en-US', { persist: false })
    const wrapper = await mountPage()
    expect(wrapper.text()).toContain('Overview')
    expect(wrapper.text()).toContain('Publish your first service')
    expect(wrapper.text()).not.toContain('All healthy')
    expect(collectLeakedChinese(wrapper.element)).toEqual([])
  })
})

describe('DashboardPage en-US with issues', () => {
  it('renders cleanly with zero leaked Chinese', async () => {
    setLocale('en-US', { persist: false })
    const wrapper = await mountPage()
    expect(wrapper.text()).toContain('Needs attention')
    expect(wrapper.text()).toContain('1 node offline')
    expect(collectLeakedChinese(wrapper.element)).toEqual([])
  })
})
