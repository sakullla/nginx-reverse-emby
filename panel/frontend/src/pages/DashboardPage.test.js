import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { nextTick, ref } from 'vue'
import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import DashboardPage from './DashboardPage.vue'
import { __resetPreferenceCacheForTests } from '../hooks/usePreference'

const attentionPayload = {
  ok: true,
  offline: { count: 1, agent_ids: ['a2'] },
  blocked: { count: 0, agent_ids: [] },
  sync_failed: { count: 0, agent_ids: [] },
  expiring_certs: { count: 2, items: [] },
  certs_total: 4
}

const { useCertificatesSpy, agentsState, attentionState } = vi.hoisted(() => ({
  useCertificatesSpy: vi.fn(),
  agentsState: { list: [], ref: null, isError: false, error: null, isFetching: false, refetch: null },
  attentionState: { data: null, error: false, refetch: null }
}))

vi.mock('vue-router', () => ({
  useRoute: () => ({ query: {} }),
  useRouter: () => ({ push: vi.fn(), replace: vi.fn() }),
  RouterLink: { props: ['to'], template: '<a><slot /></a>' }
}))

vi.mock('../hooks/useAgents', () => ({
  useAgents: () => {
    agentsState.ref = ref(agentsState.list)
    return {
      data: agentsState.ref,
      isLoading: ref(false),
      isError: ref(agentsState.isError),
      error: ref(agentsState.error),
      isFetching: ref(agentsState.isFetching),
      refetch: agentsState.refetch
    }
  }
}))

vi.mock('../hooks/useAttention', () => ({
  useAttention: () => ({
    data: attentionState.ref,
    isError: ref(attentionState.error),
    refetch: attentionState.refetch
  })
}))

vi.mock('../hooks/useCertificates', () => ({
  useCertificates: useCertificatesSpy.mockReturnValue({ data: ref([]) })
}))

vi.mock('../api', () => ({
  fetchSystemInfo: vi.fn().mockResolvedValue({ traffic_stats_enabled: true })
}))

vi.mock('../components/dashboard/AttentionBar.vue', () => ({
  default: {
    name: 'AttentionBar',
    props: ['attention', 'error'],
    emits: ['retry'],
    template: '<div data-testid="attention-bar" :data-error="String(!!error)" @retry="$emit(\'retry\')" />'
  }
}))

vi.mock('../components/dashboard/ClusterMetricsCard.vue', () => ({
  default: {
    name: 'ClusterMetricsCard',
    props: ['agents', 'certsTotal', 'certsExpiring', 'defaultAgentId'],
    template: '<div data-testid="cluster-metrics" :data-certs-total="certsTotal" :data-certs-expiring="certsExpiring" />'
  }
}))

vi.mock('../components/dashboard/AgentStatusTiles.vue', () => ({
  default: {
    name: 'AgentStatusTiles',
    props: ['agents', 'detailed'],
    template: '<div data-testid="agent-tiles" :data-detailed="String(!!detailed)" />'
  }
}))

vi.mock('../components/traffic/DashboardTrafficModule.vue', () => ({
  default: { name: 'DashboardTrafficModule', template: '<div data-testid="traffic-module" />' }
}))

async function mountPage() {
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  const wrapper = mount(DashboardPage, {
    global: {
      plugins: [[VueQueryPlugin, { queryClient }]],
      stubs: { RouterLink: { props: ['to'], template: '<a><slot /></a>' } }
    }
  })
  await flushPromises()
  return wrapper
}

beforeEach(() => {
  localStorage.clear()
  __resetPreferenceCacheForTests()
  agentsState.list = [
    { id: 'a1', status: 'online' },
    { id: 'a2', status: 'offline' }
  ]
  agentsState.isError = false
  agentsState.error = null
  agentsState.isFetching = false
  agentsState.refetch = vi.fn()
  attentionState.data = attentionPayload
  attentionState.error = false
  attentionState.refetch = vi.fn()
  attentionState.ref = ref(attentionState.data)
})

afterEach(() => {
  vi.clearAllMocks()
})

describe('DashboardPage 健康优先布局', () => {
  it('健康总览(需关注条 + 集群指标 + 节点状态)排在流量模块之前', async () => {
    const html = (await mountPage()).html()
    const order = [
      'data-testid="attention-bar"',
      'data-testid="cluster-metrics"',
      'data-testid="agent-tiles"',
      'data-testid="traffic-module"'
    ].map((marker) => html.indexOf(marker))
    expect(order.every((idx) => idx >= 0), `missing section in: ${html}`).toBe(true)
    expect([...order].sort((a, b) => a - b)).toEqual(order)
    // 快捷操作已按用户反馈移除
    expect(html).not.toContain('快捷操作')
  })

  it('集群指标的证书数取自聚合接口,不再单独请求证书列表', async () => {
    const metrics = (await mountPage()).get('[data-testid="cluster-metrics"]')
    expect(metrics.attributes('data-certs-total')).toBe('4')
    expect(metrics.attributes('data-certs-expiring')).toBe('2')
    expect(useCertificatesSpy).not.toHaveBeenCalled()
  })

  it('少量节点(≤4)时健康网格切为紧凑布局,磁贴用详细行模式', async () => {
    agentsState.list = [{ id: 'local', status: 'online' }]
    const single = await mountPage()
    expect(single.get('.dashboard__health').classes()).toContain('dashboard__health--compact')
    expect(single.get('[data-testid="agent-tiles"]').attributes('data-detailed')).toBe('true')

    agentsState.list = Array.from({ length: 3 }, (_, i) => ({ id: `a${i}`, status: 'online' }))
    const few = await mountPage()
    expect(few.get('.dashboard__health').classes()).toContain('dashboard__health--compact')
    expect(few.get('[data-testid="agent-tiles"]').attributes('data-detailed')).toBe('true')
  })

  it('节点较多(>4)时维持宽栏密集磁贴布局', async () => {
    agentsState.list = Array.from({ length: 6 }, (_, i) => ({ id: `a${i}`, status: 'online' }))
    const wrapper = await mountPage()
    expect(wrapper.get('.dashboard__health').classes()).not.toContain('dashboard__health--compact')
    expect(wrapper.get('[data-testid="agent-tiles"]').attributes('data-detailed')).toBe('false')
  })

  it('注意力请求失败时向需关注条传递错误,不再停留于加载态', async () => {
    attentionState.error = true
    const wrapper = await mountPage()
    const bar = wrapper.get('[data-testid="attention-bar"]')
    expect(bar.attributes('data-error')).toBe('true')
  })

  it('节点列表请求失败时展示 ErrorState 并支持重试', async () => {
    agentsState.list = []
    agentsState.isError = true
    agentsState.error = new Error('network down')
    const wrapper = await mountPage()

    const errorState = wrapper.get('[data-testid="dashboard-agents-error"]')
    expect(errorState.text()).toContain('节点列表加载失败')
    expect(errorState.text()).toContain('network down')
    expect(wrapper.text()).not.toContain('还没有节点')
    expect(wrapper.find('[data-testid="onboarding-checklist"]').exists()).toBe(false)

    await errorState.get('button').trigger('click')
    expect(agentsState.refetch).toHaveBeenCalledTimes(1)
  })
})

describe('DashboardPage 首启上手清单', () => {
  it('无规则的新实例在需关注条之前展示三步清单', async () => {
    agentsState.list = [{ id: 'local', status: 'online', http_rules_count: 0, l4_rules_count: 0 }]
    const html = (await mountPage()).html()
    const checklistIndex = html.indexOf('data-testid="onboarding-checklist"')
    const attentionIndex = html.indexOf('data-testid="attention-bar"')
    expect(checklistIndex).toBeGreaterThanOrEqual(0)
    expect(attentionIndex).toBeGreaterThan(checklistIndex)
  })

  it('已有规则的实例不展示上手清单', async () => {
    agentsState.list = [{ id: 'local', status: 'online', http_rules_count: 4, l4_rules_count: 2 }]
    const wrapper = await mountPage()
    expect(wrapper.find('[data-testid="onboarding-checklist"]').exists()).toBe(false)
  })

  it('创建规则后第一步自动完成并移除创建入口', async () => {
    agentsState.list = [{ id: 'local', status: 'online', http_rules_count: 0, l4_rules_count: 0 }]
    const wrapper = await mountPage()
    expect(wrapper.find('[data-testid="onboarding-add-http"]').exists()).toBe(true)

    agentsState.ref.value = [{
      id: 'local',
      status: 'online',
      http_rules_count: 1,
      l4_rules_count: 0
    }]
    await nextTick()

    expect(wrapper.find('[data-testid="onboarding-rules-done"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="onboarding-add-http"]').exists()).toBe(false)
  })
})
