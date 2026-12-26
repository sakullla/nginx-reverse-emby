import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { nextTick, ref } from 'vue'
import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import DashboardPage from './DashboardPage.vue'
import { __resetPreferenceCacheForTests } from '../hooks/usePreference'
import { ONBOARDING_CHECKLIST_KEY, reopenOnboardingChecklist } from '../components/dashboard/onboardingState'
import { setLocale } from '../i18n'
import { collectLeakedChinese } from '../test/zeroLeak'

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

const { useCertificatesSpy, agentsState, attentionState, servicesState } = vi.hoisted(() => ({
  useCertificatesSpy: vi.fn(),
  agentsState: { list: [], ref: null, isError: false, error: null, isFetching: false, refetch: null },
  attentionState: { data: null, ref: null, error: false, refetch: null },
  servicesState: { list: [], ref: null, isLoading: false }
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
const fetchServicesPage = vi.fn(async () => ({ items: servicesState.list, total: servicesState.list.length, page: 1, page_size: 20 }))

vi.mock('../hooks/useAttention', () => ({
  useAttention: () => ({
    data: attentionState.ref,
    isError: ref(attentionState.error),
    isFetching: ref(false),
    refetch: attentionState.refetch
  })
}))

vi.mock('../hooks/useCertificates', () => ({
  useCertificates: useCertificatesSpy.mockReturnValue({ data: ref([]) })
}))

vi.mock('../api', () => ({
  fetchSystemInfo: vi.fn().mockResolvedValue({ traffic_stats_enabled: true }),
  fetchAgentsPage: (...args) => fetchAgentsPage(...args),
  fetchServicesPage: (...args) => fetchServicesPage(...args),
  fetchAgents: () => { throw new Error('the overview must not load every node') },
  fetchAllServices: () => { throw new Error('the overview must not load every service') }
}))

vi.mock('../components/traffic/DashboardTrafficModule.vue', () => ({
  default: { name: 'DashboardTrafficModule', template: '<div data-testid="traffic-module" />' }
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
  attentionState.refetch = vi.fn()
  fetchAgentsPage.mockClear()
  fetchServicesPage.mockClear()
  setAttention(issuesAttention)
  servicesState.list = [
    { id: 1, kind: 'web', name: 'Emby', entry: { frontend_url: 'https://emby.example.com' } }
  ]
  servicesState.isLoading = false
})

afterEach(() => {
  while (mountedWrappers.length) mountedWrappers.pop().unmount()
  document.body.innerHTML = ''
  setLocale('zh-CN', { persist: false })
  vi.clearAllMocks()
})

const indexOf = (wrapper, testid) => wrapper.html().indexOf(`data-testid="${testid}"`)

describe('DashboardPage health overview', () => {
  it('reviews every alert from the health summary after filtering, moving focus to the list', async () => {
    const wrapper = await mountPage()
    await wrapper.get('[data-testid="attention-filter-warning"]').trigger('click')
    expect(wrapper.findAll('[data-severity]')).toHaveLength(1)
    await wrapper.get('[data-testid="health-review"]').trigger('click')
    await nextTick()
    expect(wrapper.get('[data-testid="attention-filter-all"]').attributes('aria-pressed')).toBe('true')
    expect(wrapper.findAll('[data-severity]')).toHaveLength(3)
    expect(document.activeElement).toBe(wrapper.get('[data-testid="attention-list"]').element)
  })

  it('refreshes active queries once and keeps refresh disabled until the pending summary settles', async () => {
    let finish
    attentionState.refetch.mockReturnValueOnce(new Promise(resolve => { finish = resolve }))
    const wrapper = await mountPage()
    fetchAgentsPage.mockClear()
    const button = wrapper.get('[data-testid="dashboard-refresh"]')
    await button.trigger('click')
    await button.trigger('click')
    expect(button.attributes('aria-busy')).toBe('true')
    expect(attentionState.refetch).toHaveBeenCalledTimes(1)
    expect(fetchAgentsPage.mock.calls.map(([query]) => query.status)).toEqual(['offline'])
    expect(fetchServicesPage).not.toHaveBeenCalled()
    finish()
    await flushPromises()
    expect(button.attributes('aria-busy')).toBe('false')
  })

  it('opens with the health hero, then the sorted attention list, nodes and traffic', async () => {
    const wrapper = await mountPage()
    const order = ['health-hero', 'attention-list', 'dashboard-nodes', 'traffic-module'].map((id) => indexOf(wrapper, id))
    expect(order.every((idx) => idx >= 0), wrapper.html()).toBe(true)
    expect([...order].sort((a, b) => a - b)).toEqual(order)

    expect(wrapper.get('[data-testid="health-hero-headline"]').text()).toBe('3 项待处理')
    const rows = wrapper.findAll('[data-severity]').map((row) => row.attributes('data-testid'))
    expect(rows).toEqual(['attention-services', 'attention-offline', 'attention-certs'])
    expect(wrapper.get('[data-testid="attention-action-offline"]').attributes('data-to')).toBe('/agents?status=offline')
    expect(wrapper.get('[data-testid="attention-action-services"]').attributes('data-to')).toBe('/services/7')
    expect(wrapper.get('[data-testid="dashboard-publish-service"]').attributes('data-to')).toBe('/services/new')
  })

  it('shows key numbers from the attention summary without querying certificates separately', async () => {
    const wrapper = await mountPage()
    // Node numbers come from server counts: one paged request while healthy.
    expect(fetchAgentsPage).toHaveBeenCalledTimes(1)
    expect(fetchAgentsPage).toHaveBeenCalledWith(expect.objectContaining({ status: 'offline', page: 1, pageSize: 6 }))
    expect(wrapper.get('[data-testid="health-stat-services"]').text()).toContain('3')
    expect(wrapper.get('[data-testid="health-stat-services"]').text()).toContain('网站 2 · 端口 1')
    expect(wrapper.get('[data-testid="health-stat-nodes"]').text()).toContain('1 / 2')
    expect(wrapper.get('[data-testid="health-stat-certs"]').text()).toContain('4')
    expect(wrapper.get('[data-testid="health-stat-certs"]').text()).toContain('2 个即将过期')
    expect(useCertificatesSpy).not.toHaveBeenCalled()
  })

  it('labels offline nodes in the hero with the same count as the attention list, failed nodes apart', async () => {
    agentsState.list = [
      { id: 'a1', name: 'edge-1', status: 'online' },
      { id: 'a2', name: 'edge-2', status: 'offline' },
      { id: 'a3', name: 'edge-3', status: 'online', sync_status: 'failed' },
      { id: 'a4', name: 'edge-4', status: 'online', sync_status: 'failed' }
    ]
    const wrapper = await mountPage()
    const nodes = wrapper.get('[data-testid="health-stat-nodes"]')
    // Server counts: online 1, offline 1, failed 2. Failed nodes are connected, not offline.
    expect(nodes.text()).toContain('3 / 4')
    expect(nodes.get('[data-testid="health-stat-detail"]').text()).toBe('1 个离线 · 2 个同步失败')
    expect(wrapper.get('[data-testid="attention-offline"]').text()).toContain('1 个节点离线')
  })

  it('lists only nodes that need attention', async () => {
    const wrapper = await mountPage()
    const tiles = wrapper.get('[data-testid="dashboard-nodes"]').findAll('[data-testid="agent-tile"]')
    expect(tiles.map((tile) => tile.attributes('data-to'))).toEqual(['/agents/a2'])
    expect(wrapper.get('[data-testid="dashboard-view-all-nodes"]').attributes('data-to')).toBe('/agents')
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
    // One page of 6 upgrade nodes is loaded; the chip shows all 40.
    expect(fetchAgentsPage).toHaveBeenCalledWith(expect.objectContaining({ status: 'upgrade', pageSize: 6 }))
    expect(wrapper.get('[data-testid="attention-upgrade"]').text()).toContain('40 个节点需要升级')
    // 1 offline + 40 upgrade, 6 tiles shown.
    expect(wrapper.get('[data-testid="dashboard-nodes-more"]').text()).toContain('还有 35 个')
  })

  it('counts a node that is offline and needs an upgrade once', async () => {
    const upgrade = (id, status = 'online') => ({ id, name: id, status, config_blocked: 'needs_upgrade', needs_upgrade: true })
    agentsState.list = [
      { id: 'a2', name: 'edge-2', status: 'offline' },
      ...Array.from({ length: 5 }, (_, index) => ({ id: `d${index}`, name: `d${index}`, status: 'offline' })),
      upgrade('u1'),
      upgrade('u2', 'offline')
    ]
    setAttention(healthyAttention)
    const wrapper = await mountPage()
    expect(wrapper.get('[data-testid="attention-upgrade"]').text()).toContain('2 个节点需要升级')
    // Distinct: 7 offline (one also needs an upgrade) + 1 online upgrade = 8; 6 shown.
    expect(wrapper.get('[data-testid="dashboard-nodes-more"]').text()).toContain('还有 2 个')
  })

  it('says All clear and only summarizes nodes when everything is healthy', async () => {
    agentsState.list = [{ id: 'local', status: 'online', services_count: { web: 3, port: 0 } }]
    setAttention(healthyAttention)
    const wrapper = await mountPage()
    expect(wrapper.get('[data-testid="health-hero-headline"]').text()).toBe('运行正常')
    expect(wrapper.find('[data-testid="attention-list"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="health-stat-nodes"]').text()).toContain('全部在线并已同步')
    expect(wrapper.get('[data-testid="health-stat-nodes"]').attributes('data-to')).toBe('/agents')
    expect(wrapper.find('[data-testid="onboarding-checklist"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="dashboard-quick-launch"]').exists()).toBe(true)
  })

  it('handles attention and node load failures per block, each with retry', async () => {
    attentionState.error = true
    setAttention(undefined)
    const withAttErr = await mountPage()
    expect(withAttErr.get('[data-testid="health-hero"]').attributes('data-state')).toBe('error')
    await withAttErr.get('[data-testid="attention-retry"]').trigger('click')
    expect(attentionState.refetch).toHaveBeenCalledTimes(1)
    expect(withAttErr.find('[data-testid="dashboard-nodes"]').exists()).toBe(true)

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
    expect(wrapper.get('[data-testid="health-hero"]').attributes('data-state')).toBe('empty')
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
    expect(wrapper.text()).toContain('No services yet')
    expect(collectLeakedChinese(wrapper.element)).toEqual([])
  })
})

describe('DashboardPage en-US with issues', () => {
  it('renders cleanly with zero leaked Chinese', async () => {
    setLocale('en-US', { persist: false })
    const wrapper = await mountPage()
    expect(wrapper.get('[data-testid="health-hero-headline"]').text()).toBe('3 issues')
    expect(collectLeakedChinese(wrapper.element)).toEqual([])
  })
})
