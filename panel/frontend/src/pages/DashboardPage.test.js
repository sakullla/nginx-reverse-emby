import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { ref } from 'vue'
import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import DashboardPage from './DashboardPage.vue'
import { __resetPreferenceCacheForTests } from '../hooks/usePreference'
import { setLocale, t } from '../i18n'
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
})
