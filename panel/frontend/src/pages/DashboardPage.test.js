import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { nextTick, ref } from 'vue'
import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import DashboardPage from './DashboardPage.vue'
import { __resetPreferenceCacheForTests } from '../hooks/usePreference'
import { ONBOARDING_CHECKLIST_KEY } from '../components/dashboard/onboardingState'
import { setLocale } from '../i18n'
import { collectLeakedChinese } from '../test/zeroLeak'

const attentionPayload = {
  ok: true,
  offline: { count: 1, agent_ids: ['a2'], affected_services: [] },
  blocked: { count: 0, agent_ids: [], affected_services: [] },
  sync_failed: { count: 0, agent_ids: [], affected_services: [] },
  expiring_certs: { count: 2, items: [] },
  certs_total: 4,
  services: { total: 3, web: 2, port: 1, by_status: { active: 3 }, attention: [] }
}

const { useCertificatesSpy, agentsState, attentionState, servicesState } = vi.hoisted(() => ({
  useCertificatesSpy: vi.fn(),
  agentsState: { list: [], ref: null, isError: false, error: null, isFetching: false, refetch: null },
  attentionState: { data: null, ref: null, error: false, refetch: null },
  servicesState: { list: [], ref: null, isLoading: false }
}))

vi.mock('vue-router', () => ({
  useRoute: () => ({ path: '/', query: {} }),
  useRouter: () => ({ push: vi.fn(), replace: vi.fn() }),
  RouterLink: { props: ['to'], template: '<a :data-to="typeof to === \'string\' ? to : JSON.stringify(to)"><slot /></a>' }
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

vi.mock('../hooks/useServices', () => ({
  useAllServices: () => {
    servicesState.ref = ref(servicesState.list)
    return {
      data: servicesState.ref,
      isLoading: ref(servicesState.isLoading)
    }
  }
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
    props: ['attention', 'agents', 'error'],
    emits: ['retry'],
    template: '<div data-testid="attention-bar" :data-error="String(!!error)" @retry="$emit(\'retry\')" />'
  }
}))

vi.mock('../components/dashboard/ClusterMetricsCard.vue', () => ({
  default: {
    name: 'ClusterMetricsCard',
    props: ['agents', 'serviceSummary', 'certsTotal', 'certsExpiring', 'defaultAgentId'],
    template: '<div data-testid="cluster-metrics" :data-certs-total="certsTotal" :data-certs-expiring="certsExpiring" :data-services-total="serviceSummary?.total ?? 0" />'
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

const mountedWrappers = []

async function mountPage() {
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  const wrapper = mount(DashboardPage, {
    attachTo: document.body,
    global: {
      plugins: [[VueQueryPlugin, { queryClient }]],
      stubs: {
        RouterLink: { props: ['to'], template: '<a :data-to="typeof to === \'string\' ? to : JSON.stringify(to)"><slot /></a>' }
      }
    }
  })
  mountedWrappers.push(wrapper)
  await flushPromises()
  return wrapper
}

beforeEach(() => {
  localStorage.clear()
  __resetPreferenceCacheForTests()
  setLocale('zh-CN', { persist: false })
  agentsState.list = [
    { id: 'a1', status: 'online', services_count: { web: 2, port: 1 } },
    { id: 'a2', status: 'offline', services_count: { web: 0, port: 0 } }
  ]
  agentsState.isError = false
  agentsState.error = null
  agentsState.isFetching = false
  agentsState.refetch = vi.fn()
  attentionState.data = attentionPayload
  attentionState.error = false
  attentionState.refetch = vi.fn()
  attentionState.ref = ref(attentionState.data)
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

describe('DashboardPage service-first overview layout', () => {
  it('renders health & service summary before traffic module and provides publish-service CTA', async () => {
    const wrapper = await mountPage()
    const html = wrapper.html()
    const order = [
      'data-testid="attention-bar"',
      'data-testid="cluster-metrics"',
      'data-testid="agent-tiles"',
      'data-testid="traffic-module"'
    ].map((marker) => html.indexOf(marker))
    expect(order.every((idx) => idx >= 0), `missing section in: ${html}`).toBe(true)
    expect([...order].sort((a, b) => a - b)).toEqual(order)
    expect(wrapper.get('[data-testid="dashboard-publish-service"]').attributes('data-to')).toBe('/services/new')
  })

  it('passes aggregated cert and service summaries to ClusterMetricsCard without querying certificates separately', async () => {
    const metrics = (await mountPage()).get('[data-testid="cluster-metrics"]')
    expect(metrics.attributes('data-certs-total')).toBe('4')
    expect(metrics.attributes('data-certs-expiring')).toBe('2')
    expect(metrics.attributes('data-services-total')).toBe('3')
    expect(useCertificatesSpy).not.toHaveBeenCalled()
  })

  it('uses compact layout and detailed tiles when there are <= 4 agents, dense grid for > 4', async () => {
    agentsState.list = [{ id: 'local', status: 'online', services_count: { web: 1, port: 0 } }]
    const single = await mountPage()
    expect(single.get('.dashboard__health').classes()).toContain('dashboard__health--compact')
    expect(single.get('[data-testid="agent-tiles"]').attributes('data-detailed')).toBe('true')

    agentsState.list = Array.from({ length: 6 }, (_, i) => ({ id: `a${i}`, status: 'online', services_count: { web: 1, port: 0 } }))
    const many = await mountPage()
    expect(many.get('.dashboard__health').classes()).not.toContain('dashboard__health--compact')
    expect(many.get('[data-testid="agent-tiles"]').attributes('data-detailed')).toBe('false')
  })

  it('surfaces attention errors and node load errors with retry', async () => {
    attentionState.error = true
    const withAttErr = await mountPage()
    expect(withAttErr.get('[data-testid="attention-bar"]').attributes('data-error')).toBe('true')

    attentionState.error = false
    agentsState.list = []
    agentsState.isError = true
    agentsState.error = new Error('network down')
    const wrapper = await mountPage()

    const errorState = wrapper.get('[data-testid="dashboard-agents-error"]')
    expect(errorState.text()).toContain('节点列表加载失败')
    expect(errorState.text()).toContain('network down')
    expect(wrapper.find('[data-testid="onboarding-checklist"]').exists()).toBe(false)

    await errorState.get('button').trigger('click')
    expect(agentsState.refetch).toHaveBeenCalledTimes(1)
  })
})

describe('DashboardPage data-driven onboarding, empty service guide, and Help reopen', () => {
  it('shows onboarding checklist and empty-services CTA pointing to /services/new when zero services exist', async () => {
    agentsState.list = [{ id: 'local', status: 'online', services_count: { web: 0, port: 0 } }]
    servicesState.list = []
    attentionState.ref.value = { ...attentionPayload, services: { total: 0, web: 0, port: 0, by_status: {}, attention: [] } }

    const wrapper = await mountPage()
    const html = wrapper.html()
    expect(html.indexOf('data-testid="onboarding-checklist"')).toBeGreaterThanOrEqual(0)
    expect(html.indexOf('data-testid="attention-bar"')).toBeGreaterThan(html.indexOf('data-testid="onboarding-checklist"'))

    // Empty services guide links to /services/new
    const emptyGuide = wrapper.get('[data-testid="dashboard-empty-services"]')
    expect(emptyGuide.get('[data-testid="dashboard-empty-add-web"]').attributes('data-to')).toContain('/services/new')
    expect(emptyGuide.get('[data-testid="dashboard-empty-add-port"]').attributes('data-to')).toContain('/services/new')

    // Step 2 stays incomplete until real service appears
    expect(wrapper.find('[data-testid="onboarding-add-web"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="onboarding-service-done"]').exists()).toBe(false)

    // Real service created -> step 2 completes automatically and empty guide disappears
    servicesState.ref.value = [{ id: 5, kind: 'web', name: 'Emby', entry: { frontend_url: 'https://emby.example.com' } }]
    await nextTick()
    expect(wrapper.find('[data-testid="onboarding-service-done"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="dashboard-empty-services"]').exists()).toBe(false)
  })

  it('reopens the onboarding checklist from the Help drawer after it was dismissed', async () => {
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

    await wrapper.get('[data-testid="help-entry-btn"]').trigger('click')
    await nextTick()
    document.body.querySelector('[data-testid="help-reopen-onboarding"]').click()
    await nextTick()

    expect(wrapper.find('[data-testid="onboarding-checklist"]').exists()).toBe(true)
  })

  it('renders cleanly in en-US with zero leaked Chinese', async () => {
    setLocale('en-US', { persist: false })
    agentsState.list = [{ id: 'local', status: 'online', services_count: { web: 0, port: 0 } }]
    servicesState.list = []
    attentionState.ref.value = { ...attentionPayload, services: { total: 0, web: 0, port: 0, by_status: {}, attention: [] } }

    const wrapper = await mountPage()
    expect(wrapper.text()).toContain('Overview')
    expect(wrapper.text()).toContain('Publish Service')
    expect(collectLeakedChinese(wrapper.element)).toEqual([])
  })
})
