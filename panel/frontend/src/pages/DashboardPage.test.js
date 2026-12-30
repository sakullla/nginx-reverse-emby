import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { nextTick, ref } from 'vue'
import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import DashboardPage from './DashboardPage.vue'
import { __resetPreferenceCacheForTests } from '../hooks/usePreference'
import { ONBOARDING_CHECKLIST_KEY, reopenOnboardingChecklist } from '../components/dashboard/onboardingState'
import { setLocale } from '../i18n'
import { collectLeakedChinese } from '../test/zeroLeak'

const FLOW_REQUEST = { page: 1, pageSize: 100, sort: '-traffic' }

const issuesAttention = {
  ok: true,
  offline: { count: 1, agent_ids: ['a2'], affected_services: [{ id: 7 }] },
  blocked: { count: 0, agent_ids: [], affected_services: [] },
  sync_failed: { count: 0, agent_ids: [], affected_services: [] },
  expiring_certs: { count: 2, items: [] },
  certs_total: 4,
  services: { total: 3, web: 2, port: 1, by_status: { active: 2, failed: 1 }, attention: [{ id: 7, name: 'Emby', kind: 'web' }] }
}

const healthyAttention = {
  ok: true,
  offline: { count: 0, agent_ids: [], affected_services: [] },
  blocked: { count: 0, agent_ids: [], affected_services: [] },
  sync_failed: { count: 0, agent_ids: [], affected_services: [] },
  expiring_certs: { count: 0, items: [] },
  certs_total: 4,
  services: { total: 3, web: 2, port: 1, by_status: { active: 3 }, attention: [] }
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

// In-memory GET /agents (paged mode): counts of every status (they ignore
// the status filter) and one page of the requested status.
function fakeStatus(agent) {
  if (agent.status === 'offline') return 'offline'
  return agent.sync_status === 'failed' ? 'failed' : 'online'
}
const fetchAgentsPage = vi.fn(async (params = {}) => {
  if (agentsState.isError) throw agentsState.error || new Error('failed')
  const counts = { all: 0, online: 0, offline: 0, failed: 0, pending: 0, upgrade: 0 }
  const matched = []
  for (const agent of agentsState.list) {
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

async function mountPage() {
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } })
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
})

afterEach(() => {
  while (mountedWrappers.length) mountedWrappers.pop().unmount()
  document.body.innerHTML = ''
  setLocale('zh-CN', { persist: false })
  vi.clearAllMocks()
})

const indexOf = (wrapper, testid) => wrapper.html().indexOf(`data-testid="${testid}"`)

describe('DashboardPage health overview', () => {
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
    expect(fetchServicesPage).toHaveBeenCalledTimes(1)
    expect(fetchServicesPage).toHaveBeenCalledWith(FLOW_REQUEST)
    finish()
    await flushPromises()
    expect(button.attributes('aria-busy')).toBe('false')
  })

  it('keeps the last update time on the refresh action', async () => {
    attentionState.updatedAt = new Date(2026, 0, 1, 9, 8, 7).getTime()
    const wrapper = await mountPage()
    const button = wrapper.get('[data-testid="dashboard-refresh"]')
    expect(button.attributes('title')).toBe('刷新概览 · 09:08:07 更新')
    expect(button.attributes('aria-label')).toBe('刷新概览')
    expect(wrapper.text()).not.toContain('09:08:07')
  })

  it('shows what needs attention, the key numbers, the traffic flow and the trend, in this order', async () => {
    const wrapper = await mountPage()
    const order = ['attention-list', 'health-hero', 'traffic-flow', 'traffic-module'].map((id) => indexOf(wrapper, id))
    expect(order.every((idx) => idx >= 0), wrapper.html()).toBe(true)
    expect([...order].sort((a, b) => a - b)).toEqual(order)

    const rows = (group) => wrapper.get(`[data-testid="attention-group-${group}"]`).findAll('[data-tone][data-testid]').map((row) => row.attributes('data-testid'))
    expect(rows('impact')).toEqual(['attention-services', 'attention-offline'])
    expect(rows('plan')).toEqual(['attention-certs'])
    expect(wrapper.get('[data-testid="attention-action-offline"]').attributes('data-to')).toBe('/agents/a2')
    expect(wrapper.get('[data-testid="attention-action-services"]').attributes('data-to')).toBe('/services/7')
    expect(wrapper.get('[data-testid="dashboard-publish-service"]').attributes('data-to')).toBe('/services/new')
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
    expect(wrapper.get('[data-testid="health-stat-nodes"]').text()).toContain('3 / 4')
    const links = (key) => wrapper.get(`[data-testid="attention-${key}"]`).findAll('[data-testid="attention-link"]')
      .map((link) => [link.text(), link.attributes('data-to')])
    expect(links('offline')).toEqual([['edge-2', '/agents/a2']])
    expect(links('sync')).toEqual([['edge-3', '/agents/a3'], ['edge-4', '/agents/a4']])
    const attentionPanel = wrapper.get('[data-testid="attention-list"]')
    expect(attentionPanel.text().match(/离线/g)).toHaveLength(1)
    expect(attentionPanel.text().match(/同步失败/g)).toHaveLength(1)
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
    expect(wrapper.get('[data-testid="attention-upgrade"]').text()).toContain('40 个节点需要升级')
    const more = wrapper.get('[data-testid="attention-more-upgrade"]')
    expect(more.text()).toBe('另有 37 个')
    expect(wrapper.get('[data-testid="attention-action-upgrade"]').attributes('data-to')).toBe('/agents?status=upgrade')
    // The node list is newer than the attention summary: still reported.
    expect(wrapper.get('[data-testid="attention-offline"]').text()).toContain('1 个节点离线')
  })

  it('replaces the list with one status line when everything is healthy', async () => {
    agentsState.list = [{ id: 'local', status: 'online', services_count: { web: 3, port: 0 } }]
    setAttention(healthyAttention)
    const wrapper = await mountPage()
    expect(wrapper.get('[data-testid="attention-clear"] .attention-clear__title').text()).toBe('运行正常')
    expect(wrapper.find('[data-testid="attention-list"]').exists()).toBe(false)
    expect(wrapper.find('.dashboard__lead--split').exists()).toBe(false)
    expect(wrapper.get('[data-testid="health-stat-nodes"]').attributes('data-to')).toBe('/agents')
    expect(wrapper.find('[data-testid="onboarding-checklist"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="traffic-flow-chart"]').exists()).toBe(true)
  })

  it('draws the traffic flow from one services request, never one per node', async () => {
    const wrapper = await mountPage()
    expect(fetchServicesPage).toHaveBeenCalledTimes(1)
    expect(fetchServicesPage).toHaveBeenCalledWith(FLOW_REQUEST)
    const flow = wrapper.get('[data-testid="traffic-flow"]')
    const nodes = flow.findAll('[data-testid="traffic-flow-node"]')
    // Names come from the traffic summary; a2 is offline in the attention summary.
    expect(nodes.map((node) => node.text())).toEqual(['edge-2离线4.00 KiB', 'edge-12.00 KiB'])
    expect(flow.get('[data-testid="traffic-flow-diagnose"]').attributes('data-to')).toBe('/services/7?tab=diagnostics')
  })

  it('tells zero traffic from missing traffic data', async () => {
    servicesState.list = servicesState.list.map((service) => ({ ...service, traffic: { used_bytes: 0 } }))
    expect((await mountPage()).find('[data-testid="traffic-flow-empty"]').exists()).toBe(true)
    servicesState.list = servicesState.list.map(({ traffic, ...service }) => service)
    expect((await mountPage()).find('[data-testid="traffic-flow-unavailable"]').exists()).toBe(true)
  })

  it('retries the system information the traffic blocks depend on', async () => {
    trafficState.infoError = true
    const wrapper = await mountPage()
    expect(wrapper.get('[data-testid="traffic-flow-error"]').text()).toContain('system info down')
    trafficState.infoError = false
    await wrapper.get('[data-testid="traffic-flow-error"] button').trigger('click')
    await flushPromises()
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
    expect(withAttErr.findAll('[data-testid="traffic-flow-service"]')).toHaveLength(2)

    servicesState.isError = true
    servicesState.error = new Error('services unavailable')
    const withBothErr = await mountPage()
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

  it('shows a skeleton instead of an empty flow while /dashboard/attention is still loading', async () => {
    attentionState.error = false
    setAttention(undefined)
    const wrapper = await mountPage()
    const flow = wrapper.get('[data-testid="traffic-flow"]')
    expect(flow.find('.skeleton-list').exists()).toBe(true)
    expect(fetchServicesPage).not.toHaveBeenCalled()

    attentionState.ref.value = issuesAttention
    await flushPromises()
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
    [[{ id: 'offline', status: 'offline' }], '恢复在线节点', '/agents?status=offline'],
    [[{ id: 'old', status: 'online', config_blocked: 'needs_upgrade' }], '先升级节点', '/agents'],
    [[{ id: 'fail', status: 'online', sync_status: 'failed' }], '检查节点状态', '/agents']
  ])('offers the appropriate recovery path for %j', async (nodes, title, target) => {
    agentsState.list = nodes
    const wrapper = await mountPage()
    expect(wrapper.get('[data-testid="onboarding-step-node"]').text()).toContain(title)
    expect(wrapper.get('[data-testid="onboarding-add-node"]').attributes('data-to')).toBe(target)
    expect(wrapper.find('[data-testid="onboarding-add-web"]').exists()).toBe(false)
    await wrapper.get('[data-testid="onboarding-dismiss"]').trigger('click')
    expect(wrapper.find('[data-testid="dashboard-empty-add-web"]').exists()).toBe(false)
    await wrapper.get('[data-testid="dashboard-resume"]').trigger('click')
    expect(wrapper.get('[data-testid="onboarding-step-node"]').text()).toContain(title)
  })

  it('keeps publishing available if the node awaiting an upgrade is offline', async () => {
    agentsState.list.push({ id: 'other', status: 'offline', config_blocked: 'needs_upgrade' })
    const wrapper = await mountPage()
    expect(wrapper.get('[data-testid="onboarding-add-web"]').attributes('data-to')).toContain('/services/new')
    expect(wrapper.find('[data-testid="onboarding-add-node"]').exists()).toBe(false)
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
    expect(wrapper.text()).toContain('All healthy')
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
