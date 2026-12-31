import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import DashboardTrafficModule from './DashboardTrafficModule.vue'
import { fetchSystemInfo, fetchTrafficAggregate } from '../../api'
import { __resetPreferenceCacheForTests } from '../../hooks/usePreference'
import { setLocale } from '../../i18n'
import { collectLeakedChinese } from '../../test/zeroLeak'

const routerPush = vi.fn()

vi.mock('vue-router', () => ({
  useRouter: () => ({ push: routerPush })
}))

let trafficStatsEnabled = true
let aggregateByRequest = {}
let agents = []
let lastQueryClient = null
const mountedWrappers = []

vi.mock('../../api', () => ({
  fetchSystemInfo: vi.fn(async () => ({ traffic_stats_enabled: trafficStatsEnabled })),
  fetchAgents: vi.fn(async () => { throw new Error('the traffic module must not load every node') }),
  fetchAgentOptions: vi.fn(async () => ({
    items: [{ id: 'edge-1', name: 'edge-1', status: 'online', online: true, tags: [] }], total: 1, page: 1, page_size: 50
  })),
  fetchTrafficAggregate: vi.fn(async (agentId, granularity) => {
    const key = agentId || 'all'
    const aggregate = aggregateByRequest[key] ?? buildAggregate(agentId, granularity)
    return {
      ...aggregate,
      agents: [...(aggregate.agents || [])],
      trend: [...(aggregate.trend || [])],
      category_trend: [...(aggregate.category_trend || [])],
      top_rules: [...(aggregate.top_rules || [])],
      top_nodes: [...(aggregate.top_nodes || [])]
    }
  })
}))

// NodePicker searches nodes server-side; the stub exposes its v-model.
const NodePickerStub = {
  name: 'NodePicker',
  props: { modelValue: String, placeholder: String, kind: String, clearable: Boolean, ariaLabel: String },
  emits: ['update:modelValue', 'close'],
  template: '<div class="node-picker-stub">{{ modelValue || placeholder }}</div>'
}

const ApexChartStub = {
  name: 'apexchart',
  template: '<div data-testid="apexchart" :data-series="JSON.stringify(series)" />',
  props: ['type', 'options', 'series', 'height', 'width']
}

function createQueryClient() {
  lastQueryClient = new QueryClient({
    defaultOptions: {
      queries: { retry: false },
      mutations: { retry: false }
    }
  })
  return lastQueryClient
}

async function mountModule({ realPicker = false } = {}) {
  const wrapper = mount(DashboardTrafficModule, {
    attachTo: document.body,
    global: {
      plugins: [[VueQueryPlugin, { queryClient: createQueryClient() }]],
      stubs: {
        apexchart: ApexChartStub,
        ...(realPicker ? {} : { NodePicker: NodePickerStub })
      }
    }
  })
  mountedWrappers.push(wrapper)
  await settleAsyncWork()
  return wrapper
}

async function settleAsyncWork() {
  await flushPromises()
  await nextTick()
  await flushPromises()
  await nextTick()
}

// The "More" menu and the ranking dialog are teleported to the body.
const inBody = (testid) => [...document.querySelectorAll(`[data-testid="${testid}"]`)]

async function openMore(wrapper) {
  await wrapper.get('[data-testid="list-more-trigger"]').trigger('click')
  await nextTick()
}

async function chooseMore(wrapper, entry) {
  await openMore(wrapper)
  inBody(`list-more-${entry}`)[0].click()
  await settleAsyncWork()
}

async function openRanking(wrapper, mode = '') {
  await chooseMore(wrapper, 'item-ranking')
  if (!mode) return
  document.querySelector(`.traffic-ranking [data-value="${mode}"]`).click()
  await nextTick()
}

const chartSeries = (wrapper) => wrapper.getComponent(ApexChartStub).props('series').map((item) => item.name)
const granularityButton = (wrapper, value) => wrapper.get(`.dashboard-traffic__tools [data-value="${value}"]`)

function buildAggregate(agentId = null, granularity = 'day') {
  const selectedAgents = agentId
    ? agents.filter((agent) => agent.agent_id === agentId)
    : agents
  const trend = [{
    bucket_start: '2026-05-01T00:00:00Z',
    rx_bytes: granularity === 'hour' ? 10 : 100,
    tx_bytes: 20,
    accounted_bytes: granularity === 'hour' ? 30 : 120
  }]
  return {
    ok: true,
    agents: selectedAgents,
    trend,
    category_trend: [
      {
        category: 'service',
        points: trend.map((p) => ({ ...p, accounted_bytes: Math.round(p.accounted_bytes * 0.8), rx_bytes: Math.round(p.rx_bytes * 0.8), tx_bytes: Math.round(p.tx_bytes * 0.8) }))
      },
      {
        category: 'relay_listener',
        points: trend.map((p) => ({ ...p, accounted_bytes: Math.round(p.accounted_bytes * 0.2), rx_bytes: Math.round(p.rx_bytes * 0.2), tx_bytes: Math.round(p.tx_bytes * 0.2) }))
      }
    ],
    top_nodes: selectedAgents.map((agent) => ({
      agent_id: agent.agent_id,
      name: agent.name,
      used_bytes: granularUsedBytes(agent.agent_id, granularity),
      quota_bytes: agent.quota_bytes
    })),
    top_rules: []
  }
}

function granularUsedBytes(agentId, granularity) {
  const values = {
    hour: { 'edge-1': 64, 'edge-2': 128 },
    day: { 'edge-1': 640, 'edge-2': 1280 },
    month: { 'edge-1': 6400, 'edge-2': 12800 }
  }
  return values[granularity]?.[agentId] ?? 0
}

describe('DashboardTrafficModule', () => {
  beforeEach(() => {
    localStorage.clear()
    __resetPreferenceCacheForTests()
    setLocale('zh-CN', { persist: false })
    trafficStatsEnabled = true
    agents = [
      {
        agent_id: 'edge-1',
        name: 'edge-1',
        used_bytes: 1024,
        quota_bytes: null,
        remaining_bytes: null,
        direction: 'both',
        cycle_start: '2026-05-01T00:00:00Z',
        cycle_end: '2026-06-01T00:00:00Z'
      },
      {
        agent_id: 'edge-2',
        name: 'edge-2',
        used_bytes: 2048,
        quota_bytes: null,
        remaining_bytes: null,
        direction: 'both',
        cycle_start: '2026-05-01T00:00:00Z',
        cycle_end: '2026-06-01T00:00:00Z'
      }
    ]
    aggregateByRequest = {}
    vi.clearAllMocks()
    routerPush.mockClear()
    vi.useRealTimers()
  })

  afterEach(() => {
    while (mountedWrappers.length) {
      mountedWrappers.pop().unmount()
    }
    lastQueryClient?.clear()
    lastQueryClient = null
    document.body.innerHTML = ''
    setLocale('zh-CN', { persist: false })
    vi.restoreAllMocks()
  })

  it('does not fetch aggregate data when traffic stats are disabled', async () => {
    trafficStatsEnabled = false

    const wrapper = await mountModule()

    expect(fetchSystemInfo).toHaveBeenCalled()
    expect(fetchTrafficAggregate).not.toHaveBeenCalled()
    expect(wrapper.find('.dashboard-traffic').exists()).toBe(false)
  })

  it('summarizes only the plotted interval and opens the current ranking without a new request', async () => {
    aggregateByRequest.all = {
      ...buildAggregate(),
      trend: [
        { bucket_start: '2026-05-01T00:00:00Z', accounted_bytes: 120, rx_bytes: 100, tx_bytes: 20 },
        { bucket_start: '2026-05-02T00:00:00Z', accounted_bytes: 50, rx_bytes: 20, tx_bytes: 30 }
      ]
    }
    const wrapper = await mountModule()
    const values = () => wrapper.get('[data-testid="traffic-telemetry"]').findAll('dd').map(dd => dd.text())
    expect(values()).toEqual(['170 B', '120 B', '85 B'])
    await chooseMore(wrapper, 'item-details')
    expect(values()).toEqual(['170 B', '120 B', '50 B'])
    await wrapper.get('[data-testid="traffic-open-ranking"]').trigger('click')
    await settleAsyncWork()
    expect(inBody('top-node-item')).toHaveLength(2)
    expect(fetchTrafficAggregate).toHaveBeenCalledTimes(1)
  })

  it('loads the aggregate dashboard at day granularity by default', async () => {
    await mountModule()

    expect(fetchTrafficAggregate).toHaveBeenCalledWith(null, 'day')
  })

  it('keeps the latest period first in the data table and follows view changes without refetching', async () => {
    const wrapper = await mountModule()
    await chooseMore(wrapper, 'item-table')
    expect(wrapper.get('tbody th').text()).toBe('2026-05-01')
    expect(wrapper.findAll('tbody td').map(cell => cell.text())).toEqual(['120 B', '100 B', '20 B'])
    await chooseMore(wrapper, 'view-rules')
    expect(wrapper.findAll('tbody td').map(cell => cell.text())).toEqual(['96 B', '24 B'])
    expect(fetchTrafficAggregate).toHaveBeenCalledTimes(1)
    await openMore(wrapper)
    expect(inBody('list-more-item-table')[0].getAttribute('aria-checked')).toBe('true')
    inBody('list-more-item-table')[0].click()
    await settleAsyncWork()
    expect(wrapper.find('table').exists()).toBe(false)
  })

  it('draws only the total until received and sent traffic is asked for', async () => {
    const wrapper = await mountModule()
    expect(chartSeries(wrapper)).toEqual(['用量'])
    await chooseMore(wrapper, 'item-details')
    expect(chartSeries(wrapper)).toEqual(['用量', 'RX', 'TX'])
    await chooseMore(wrapper, 'item-details')
    expect(chartSeries(wrapper)).toEqual(['用量'])
  })

  it('has only the period choice and the menu next to the title', async () => {
    const wrapper = await mountModule()
    expect(wrapper.findAll('.dashboard-traffic__header button').map((button) => button.text())).toEqual(['小时', '日', '月', '更多'])
    expect(wrapper.find('.node-picker-stub').exists()).toBe(false)
    expect(wrapper.find('[data-testid="traffic-quota"]').exists()).toBe(false)
  })

  it('keeps a stored service view', async () => {
    localStorage.setItem('pref:dashboard.trafficView', JSON.stringify('rules'))
    __resetPreferenceCacheForTests()
    const wrapper = await mountModule()
    expect(chartSeries(wrapper)).toEqual(['服务', 'Relay'])
    await openMore(wrapper)
    expect(inBody('list-more-view-rules')[0].getAttribute('aria-checked')).toBe('true')
    // Received and sent bytes exist for the total only.
    expect(inBody('list-more-item-details')[0].disabled).toBe(true)
  })

  it('does not show old totals or rankings while changing from the fleet to a node named all', async () => {
    const wrapper = await mountModule()
    await chooseMore(wrapper, 'item-node')
    let finish
    fetchTrafficAggregate.mockImplementationOnce(() => new Promise(resolve => { finish = resolve }))
    const picker = wrapper.getComponent({ name: 'NodePicker' })
    picker.vm.$emit('update:modelValue', 'all')
    await settleAsyncWork()
    expect(fetchTrafficAggregate).toHaveBeenCalledWith('all', 'day')
    expect(wrapper.find('[data-testid="kpi-used"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="traffic-telemetry"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="traffic-open-ranking"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="traffic-trend-loading"]').exists()).toBe(true)
    await openRanking(wrapper)
    expect(inBody('top-node-item')).toHaveLength(0)
    finish({ agents: [], trend: [], top_nodes: [] })
    await settleAsyncWork()
    expect(wrapper.get('[data-testid="kpi-used"]').text()).toBe('本周期用量 —')
    expect(wrapper.find('[data-testid="traffic-quota"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="traffic-trend-empty"]').exists()).toBe(true)
  })

  it('sums the remaining quota in one line and names nodes over it in a warning colour', async () => {
    agents = [
      { agent_id: 'edge-1', name: 'edge-1', used_bytes: 3072, quota_bytes: 1024, remaining_bytes: 0 },
      { agent_id: 'edge-2', name: 'edge-2', used_bytes: 1024, quota_bytes: 4096, remaining_bytes: 3072 },
      { agent_id: 'edge-3', name: 'edge-3', used_bytes: 1024, quota_bytes: null, remaining_bytes: null }
    ]
    const wrapper = await mountModule()
    const quota = wrapper.get('[data-testid="traffic-quota"]')
    expect(quota.get('[data-testid="kpi-remaining"]').text()).toBe('剩余额度 3.00 KiB / 5.00 KiB')
    expect(quota.attributes('title')).toBe('2 个限额节点 · 已用 4.00 KiB / 5.00 KiB')
    const over = quota.get('[data-testid="traffic-over-quota"]')
    expect(over.text()).toBe('1 个节点超额')
    expect(over.classes()).toContain('dashboard-traffic__quota--danger')
  })

  it('leaves nodes that are already blocked to the attention list', async () => {
    agents = [
      { agent_id: 'edge-1', name: 'edge-1', used_bytes: 3072, quota_bytes: 1024, remaining_bytes: 0, blocked: true },
      { agent_id: 'edge-2', name: 'edge-2', used_bytes: 8192, quota_bytes: 4096, remaining_bytes: 0, blocked: false }
    ]
    const wrapper = await mountModule()
    expect(wrapper.get('[data-testid="traffic-over-quota"]').text()).toBe('1 个节点超额')

    agents = [agents[0]]
    const blockedOnly = await mountModule()
    expect(blockedOnly.find('[data-testid="kpi-remaining"]').exists()).toBe(true)
    expect(blockedOnly.find('[data-testid="traffic-over-quota"]').exists()).toBe(false)
  })

  it('switches the trend to services from the menu and ranks by the same view', async () => {
    aggregateByRequest.all = {
      ...buildAggregate(),
      category_trend: [
        {
          category: 'service',
          points: [{ bucket_start: '2026-05-01T00:00:00Z', rx_bytes: 50, tx_bytes: 10, accounted_bytes: 60 }]
        },
        {
          category: 'relay_listener',
          points: [{ bucket_start: '2026-05-01T00:00:00Z', rx_bytes: 0, tx_bytes: 0, accounted_bytes: 0 }]
        }
      ],
      top_rules: [
        { agent_id: 'edge-1', key: 'edge-1:service:1', scope_type: 'service', scope_id: '1', label: 'edge-1 / Emby (#1)', accounted_bytes: 1024 }
      ]
    }
    const wrapper = await mountModule()
    await chooseMore(wrapper, 'view-rules')
    expect(chartSeries(wrapper)).toEqual(['服务'])
    await openRanking(wrapper)
    expect(inBody('top-service-item')).toHaveLength(1)
    expect(inBody('top-node-item')).toHaveLength(0)
    document.querySelector('.traffic-ranking [data-value="nodes"]').click()
    await nextTick()
    expect(inBody('top-node-item')).toHaveLength(2)
    // Looking at another ranking does not change the trend.
    expect(chartSeries(wrapper)).toEqual(['服务'])
  })

  it('switches granularity and re-fetches aggregate', async () => {
    const wrapper = await mountModule()

    expect(fetchTrafficAggregate).toHaveBeenCalledWith(null, 'day')

    await granularityButton(wrapper, 'hour').trigger('click')
    await settleAsyncWork()

    expect(fetchTrafficAggregate).toHaveBeenCalledWith(null, 'hour')
  })

  it('renders overlapping top services from different agents without duplicate Vue keys', async () => {
    const warnSpy = vi.spyOn(console, 'warn').mockImplementation(() => {})
    aggregateByRequest.all = {
      ...buildAggregate(),
      top_rules: [
        { agent_id: 'edge-1', key: 'edge-1:service:1', scope_type: 'service', scope_id: '1', label: 'edge-1 / Emby (#1)', accounted_bytes: 1024 },
        { agent_id: 'edge-2', key: 'edge-2:service:1', scope_type: 'service', scope_id: '1', label: 'edge-2 / Emby (#1)', accounted_bytes: 2048 }
      ]
    }

    const wrapper = await mountModule()
    await openRanking(wrapper, 'rules')
    expect(inBody('top-service-item')).toHaveLength(2)

    const duplicateKeyWarning = warnSpy.mock.calls.some((args) =>
      args.some((arg) => String(arg).includes('Duplicate keys'))
    )
    expect(duplicateKeyWarning).toBe(false)
    expect(document.body.textContent).toContain('edge-1 / Emby (#1)')
    expect(document.body.textContent).toContain('edge-2 / Emby (#1)')

    warnSpy.mockRestore()
  })

  it('navigates top nodes using keyboard-accessible button and route params for reserved agent ids', async () => {
    agents = [
      { agent_id: 'edge/1', name: 'edge/1', used_bytes: 2048, quota_bytes: null, remaining_bytes: null, direction: 'both' },
      { agent_id: 'edge-2', name: 'edge-2', used_bytes: 1024, quota_bytes: null, remaining_bytes: null, direction: 'both' }
    ]

    const wrapper = await mountModule()
    await openRanking(wrapper)
    const rows = inBody('top-node-item')
    expect(rows.map((row) => row.tagName)).toEqual(['BUTTON', 'BUTTON'])
    rows[0].click()
    await nextTick()
    expect(inBody('top-node-item')).toHaveLength(0)

    expect(routerPush).toHaveBeenCalledWith({
      name: 'agent-detail',
      params: { id: 'edge/1' }
    })
  })

  it('navigates top services directly to /services/:id, relay listeners to /relay-listeners, and falls back to agent detail', async () => {
    aggregateByRequest.all = {
      ...buildAggregate(),
      top_rules: [
        { agent_id: 'edge/2', key: 'edge/2:service:1', scope_type: 'service', scope_id: '1', label: 'edge-2 / Emby (#1)', accounted_bytes: 4096 },
        { agent_id: 'edge-1', key: 'edge-1:l4_rule:9', scope_type: 'l4_rule', scope_id: '9', label: 'edge-1 / MC (#9)', accounted_bytes: 2048 },
        { agent_id: 'edge-1', key: 'edge-1:relay_listener:7', scope_type: 'relay_listener', scope_id: '7', label: 'edge-1 / Relay #7', accounted_bytes: 1024 },
        { agent_id: 'edge-3', key: 'edge-3:unknown', scope_type: '', scope_id: '', label: 'edge-3 / unknown', accounted_bytes: 512 }
      ]
    }

    const wrapper = await mountModule()
    const follow = async (index) => {
      await openRanking(wrapper, 'rules')
      expect(inBody('top-service-item')).toHaveLength(4)
      inBody('top-service-item')[index].click()
      await nextTick()
    }

    await follow(0)
    expect(routerPush).toHaveBeenLastCalledWith('/services/1')

    await follow(1)
    expect(routerPush).toHaveBeenLastCalledWith('/services/9')

    await follow(2)
    expect(routerPush).toHaveBeenLastCalledWith({
      path: '/relay-listeners',
      query: { agentId: 'edge-1', search: '#id=7' }
    })

    await follow(3)
    expect(routerPush).toHaveBeenLastCalledWith({
      name: 'agent-detail',
      params: { id: 'edge-3' }
    })

    await openRanking(wrapper, 'rules')
    expect(document.querySelectorAll('.traffic-ranking__bar > span')[1].style.width).toBe('50%')
  })

  it('marks the chosen period for screen readers', async () => {
    const wrapper = await mountModule()
    expect(granularityButton(wrapper, 'day').attributes('aria-checked')).toBe('true')
    await granularityButton(wrapper, 'hour').trigger('click')
    await settleAsyncWork()
    expect(granularityButton(wrapper, 'hour').attributes('aria-checked')).toBe('true')
    expect(granularityButton(wrapper, 'day').attributes('aria-checked')).toBe('false')
  })

  it('announces initial loading and offers a retry after an aggregate failure', async () => {
    let resolvePending
    fetchTrafficAggregate.mockImplementationOnce(() => new Promise((resolve) => { resolvePending = resolve }))

    const wrapper = mount(DashboardTrafficModule, {
      global: {
        plugins: [[VueQueryPlugin, { queryClient: createQueryClient() }]],
        stubs: { apexchart: ApexChartStub, NodePicker: NodePickerStub }
      }
    })
    mountedWrappers.push(wrapper)
    await flushPromises()
    await nextTick()

    expect(wrapper.find('[role="status"][aria-label]').exists()).toBe(true)
    expect(wrapper.find('.spinner').exists()).toBe(false)

    resolvePending(buildAggregate())
    await settleAsyncWork()
    expect(wrapper.find('[role="status"][aria-label]').exists()).toBe(false)

    fetchTrafficAggregate.mockRejectedValueOnce(new Error('aggregate unavailable'))
    await granularityButton(wrapper, 'hour').trigger('click')
    await settleAsyncWork()

    const errorEl = wrapper.get('[data-testid="traffic-error"]')
    expect(errorEl.text()).toContain('流量数据加载失败')
    expect(errorEl.text()).toContain('aggregate unavailable')

    await errorEl.get('button').trigger('click')
    await settleAsyncWork()
    expect(wrapper.find('[data-testid="traffic-error"]').exists()).toBe(false)
    expect(wrapper.findComponent({ name: 'TrafficTrendChart' }).exists()).toBe(true)
  })

  it('keeps previous data and surfaces its age inside the ranking until a retry succeeds', async () => {
    const wrapper = await mountModule()
    const before = wrapper.get('[data-testid="traffic-telemetry"]').text()
    await wrapper.get('[data-testid="traffic-open-ranking"]').trigger('click')
    fetchTrafficAggregate.mockRejectedValueOnce(new Error('refresh unavailable'))
    await wrapper.vm.refresh()
    await settleAsyncWork()
    expect(wrapper.get('[data-testid="traffic-telemetry"]').text()).toBe(before)
    expect(wrapper.get('[data-testid="traffic-error"]').text()).toContain('刷新失败')
    const error = inBody('traffic-ranking-error')[0]
    expect(error.textContent).toContain('刷新失败')
    error.querySelector('button').click()
    await settleAsyncWork()
    expect(inBody('traffic-ranking-error')).toHaveLength(0)
    expect(wrapper.find('[data-testid="traffic-error"]').exists()).toBe(false)
  })

  it('removes cached totals and ranking entries if the server revokes access', async () => {
    const wrapper = await mountModule()
    await openRanking(wrapper)
    expect(inBody('top-node-item')).toHaveLength(2)
    fetchTrafficAggregate.mockRejectedValueOnce(Object.assign(new Error('access revoked'), { response: { status: 403 } }))
    await wrapper.vm.refresh()
    await settleAsyncWork()
    expect(wrapper.find('[data-testid="traffic-telemetry"]').exists()).toBe(false)
    expect(inBody('top-node-item')).toHaveLength(0)
    inBody('traffic-ranking-error')[0].querySelector('button').click()
    await settleAsyncWork()
    expect(inBody('traffic-ranking-error')).toHaveLength(0)
    expect(inBody('top-node-item')).toHaveLength(2)
  })

  it('filters to one node through NodePicker and back to all nodes on clear', async () => {
    aggregateByRequest = {
      all: buildAggregate(),
      'edge-1': {
        ...buildAggregate('edge-1'),
        agents: [agents[0]],
        top_nodes: [{
          agent_id: 'edge-1',
          name: 'edge-1',
          used_bytes: 1024,
          quota_bytes: null
        }]
      }
    }
    const wrapper = await mountModule()
    expect(fetchTrafficAggregate).toHaveBeenCalledWith(null, 'day')
    await chooseMore(wrapper, 'item-node')
    const picker = wrapper.getComponent({ name: 'NodePicker' })
    expect(picker.props('clearable')).toBe(true)
    expect(picker.props('placeholder')).toBe('全部节点')

    picker.vm.$emit('update:modelValue', 'edge-1')
    await settleAsyncWork()
    expect(fetchTrafficAggregate).toHaveBeenCalledWith('edge-1', 'day')
    expect(wrapper.get('[data-testid="kpi-used"]').text()).toBe('本周期用量 1.00 KiB')
    // The picker stays as the visible sign that one node is selected.
    expect(picker.props('modelValue')).toBe('edge-1')

    const callsBefore = fetchTrafficAggregate.mock.calls.length
    picker.vm.$emit('update:modelValue', '')
    await settleAsyncWork()
    expect(wrapper.findComponent({ name: 'NodePicker' }).exists()).toBe(false)
    // Back to the cached all-nodes aggregate; one aggregate query per view.
    expect(fetchTrafficAggregate.mock.calls.length - callsBefore).toBeLessThanOrEqual(1)
  })

  it('offers the node picker while the first totals are still loading', async () => {
    fetchTrafficAggregate.mockImplementationOnce(() => new Promise(() => {}))
    const wrapper = await mountModule()
    expect(wrapper.find('[role="status"][aria-label]').exists()).toBe(true)
    await chooseMore(wrapper, 'item-node')
    expect(wrapper.findComponent({ name: 'NodePicker' }).exists()).toBe(true)
  })

  it('puts the picker away when it is closed without a choice', async () => {
    const wrapper = await mountModule()
    await chooseMore(wrapper, 'item-node')
    wrapper.getComponent({ name: 'NodePicker' }).vm.$emit('close')
    await settleAsyncWork()
    expect(wrapper.findComponent({ name: 'NodePicker' }).exists()).toBe(false)
    expect(fetchTrafficAggregate).toHaveBeenCalledTimes(1)
  })

  it('returns the focus to the menu when the node picker is dismissed with Escape', async () => {
    const wrapper = await mountModule({ realPicker: true })
    await chooseMore(wrapper, 'item-node')
    const search = document.querySelector('.resource-picker__search-input')
    expect(document.activeElement).toBe(search)
    search.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }))
    await settleAsyncWork()
    expect(document.querySelector('.resource-picker')).toBeNull()
    expect(document.activeElement).toBe(wrapper.get('[data-testid="list-more-trigger"]').element)
  })

  it('keeps the focus on the control that was clicked to dismiss the node picker', async () => {
    const wrapper = await mountModule({ realPicker: true })
    await chooseMore(wrapper, 'item-node')
    const month = granularityButton(wrapper, 'month').element
    month.dispatchEvent(new MouseEvent('mousedown', { bubbles: true, cancelable: true }))
    month.focus()
    month.click()
    await settleAsyncWork()
    expect(document.querySelector('.resource-picker')).toBeNull()
    expect(document.activeElement).toBe(month)
  })

  it('shows a compact EmptyState with guidance when the TOP services list is empty', async () => {
    aggregateByRequest.all = { ...buildAggregate(), top_rules: [] }
    const wrapper = await mountModule()

    await openRanking(wrapper, 'rules')
    const [empty] = inBody('top-empty')
    expect(empty.classList.contains('empty-state-container--compact')).toBe(true)
    expect(empty.textContent).toContain('暂无服务流量数据')
    expect(empty.textContent).toContain('服务产生流量后将在此显示排行')
  })

  it('passes traffic-specific empty copy to the trend chart', async () => {
    const wrapper = await mountModule()

    const chart = wrapper.findComponent({ name: 'TrafficTrendChart' })
    expect(chart.props('emptyTitle')).toBe('暂无流量数据')
    expect(chart.props('emptyDescription')).toBe('节点上报流量后将在此显示趋势')
  })

  it('exposes openRanking so the overview hero traffic stat can open the ranking modal directly', async () => {
    const wrapper = await mountModule()
    expect(inBody('top-node-item')).toHaveLength(0)

    wrapper.vm.openRanking()
    await nextTick()
    expect(inBody('top-node-item')).toHaveLength(2)

    wrapper.vm.openRanking('rules')
    await nextTick()
    expect(inBody('top-empty')).toHaveLength(1)
  })

  it('renders cleanly in en-US with zero leaked Chinese across both node and service views', async () => {
    setLocale('en-US', { persist: false })
    aggregateByRequest.all = {
      ...buildAggregate(),
      top_rules: [
        { agent_id: 'edge-1', key: 'edge-1:service:1', scope_type: 'service', scope_id: '1', label: 'edge-1 / Emby (#1)', accounted_bytes: 1024 }
      ]
    }
    const wrapper = await mountModule()
    expect(wrapper.text()).toContain('Traffic Trend')
    expect(collectLeakedChinese(wrapper.element)).toEqual([])

    await openMore(wrapper)
    expect(collectLeakedChinese(document.body)).toEqual([])
    inBody('list-more-view-rules')[0].click()
    await settleAsyncWork()
    await openRanking(wrapper)
    expect(collectLeakedChinese(document.body)).toEqual([])
  })
})
