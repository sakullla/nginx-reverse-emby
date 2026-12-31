import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { nextTick, ref } from 'vue'
import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import AgentDetailPage from './AgentDetailPage.vue'
import { resetOperations } from '../stores/operations'

let routeParams
let routeQuery
let systemInfo
let useLiveDetail = false
let agentRecord
let agentsListOverride = null
let agentsLoadingState = false
let agentsErrorState = false
const detailError = ref(null)
const accessActor = ref(null)
vi.mock('../context/useAccessControl', () => ({
  useAccessControl: () => ({ actor: accessActor, can: key => accessActor.value?.permissions?.includes(key) })
}))
let currentAgentStats
let mockServices = []
let mockCertificates = []
let certificateQueryOverride
let mockRelayListeners = []
const routerPush = vi.fn()
const routerReplace = vi.fn((location) => {
  routeQuery = { ...(location?.query || {}) }
})
const refetchAgentsMock = vi.fn()
const mountedPages = new Map()
const apiCalls = {
  deleteAgent: vi.fn(),
  fetchTrafficPolicy: vi.fn(),
  fetchTrafficSummary: vi.fn(),
  fetchTrafficTrend: vi.fn(),
  updateTrafficPolicy: vi.fn(),
  calibrateTraffic: vi.fn(),
  cleanupTraffic: vi.fn(),
  updateAgent: vi.fn()
}

vi.mock('vue-router', () => ({
  useRoute: () => ({
    params: routeParams,
    get query() { return routeQuery }
  }),
  useRouter: () => ({ push: routerPush, replace: routerReplace }),
  RouterLink: {
    props: ['to'],
    template: '<a><slot /></a>'
  }
}))

vi.mock('../components/base/BaseModal.vue', () => ({
  default: {
    name: 'BaseModal',
    props: ['modelValue', 'title', 'subtitle', 'size', 'showFooter', 'beforeClose', 'preventClose', 'dataTest', 'role', 'closeOnClickModal', 'ariaDescribedby'],
    emits: ['update:modelValue', 'confirm'],
    template: '<div v-if="modelValue" class="modal-stub" :data-test="dataTest || undefined"><div class="modal-title">{{ title }}</div><div v-if="subtitle" class="modal-subtitle">{{ subtitle }}</div><slot /><div v-if="showFooter" class="modal-footer"><slot name="footer" /></div></div>'
  }
}))

vi.mock('../components/DeleteConfirmDialog.vue', () => ({
  default: {
    name: 'DeleteConfirmDialog',
    props: ['show', 'title', 'message', 'confirmText', 'loading'],
    emits: ['confirm', 'cancel'],
    template: '<div v-if="show" class="delete-dialog-stub"><div class="delete-dialog-title">{{ title }}</div><button class="delete-dialog-confirm" @click="$emit(\'confirm\')">{{ confirmText }}</button><button class="delete-dialog-cancel" @click="$emit(\'cancel\')">取消</button></div>'
  }
}))

vi.mock('../api', () => ({
  // The operations tray resolves node names via /agents/options?ids= and
  // revisions via GET /agents/{id}.
  fetchAgentOptions: vi.fn(async (params = {}) => {
    const rows = (agentsListOverride !== null ? agentsListOverride : [agentRecord])
      .filter((item) => !Array.isArray(params.ids) || params.ids.includes(item.id))
    return { items: rows.map((item) => ({ id: item.id, name: item.name, status: item.status })), total: rows.length }
  }),
  fetchAgent: vi.fn(async (id) => (agentsListOverride !== null ? agentsListOverride : [agentRecord]).find((item) => item.id === id) || null),
  fetchAgentStats: vi.fn(async () => currentAgentStats),
  fetchSystemInfo: vi.fn(async () => systemInfo),
  fetchTrafficPolicy: (...args) => apiCalls.fetchTrafficPolicy(...args),
  updateTrafficPolicy: (...args) => apiCalls.updateTrafficPolicy(...args),
  fetchTrafficSummary: (...args) => apiCalls.fetchTrafficSummary(...args),
  fetchTrafficTrend: (...args) => apiCalls.fetchTrafficTrend(...args),
  calibrateTraffic: (...args) => apiCalls.calibrateTraffic(...args),
  cleanupTraffic: (...args) => apiCalls.cleanupTraffic(...args),
  deleteAgent: (...args) => apiCalls.deleteAgent(...args)
}))

// The page reads one node (GET /agents/{id}); agentsListOverride stands for
// the server's node records.
vi.mock('../context/useAuthState', () => ({
  useAuthState: () => ({ hasToken: ref(true) })
}))
vi.mock('../components/agent/useAgentDetail', async importOriginal => {
  const { useAgentDetail } = await importOriginal()
  const { computed, ref, unref } = await import('vue')
  return {
    useAgentDetail: (idRef) => useLiveDetail ? useAgentDetail(idRef) : ({
      data: computed(() => (agentsListOverride !== null ? agentsListOverride : [agentRecord]).find((item) => item.id === unref(idRef)) || null),
      isLoading: ref(agentsLoadingState),
      isError: computed(() => agentsErrorState || !!detailError.value),
      error: detailError,
      isFetching: ref(false),
      refetch: refetchAgentsMock
    })
  }
})

vi.mock('../hooks/useAgents', async () => {
  const { ref } = await import('vue')
  return {
    useUpdateAgent: () => ({
      isPending: ref(false),
      mutateAsync: (...args) => apiCalls.updateAgent(...args)
    }),
    useDeleteAgent: () => ({
      isPending: ref(false),
      mutateAsync: (...args) => apiCalls.deleteAgent(...args)
    })
  }
})

// Mirrors the server filters: agent_id matches the entry node only,
// via_agent_id any node on the path (entry, service side, path nodes).
function serviceUsesAgent(service, agentId) {
  if (service.entry_agent_id === agentId || service.service_agent_id === agentId) return true
  return (service.nodes || []).some((node) => node.agent_id === agentId)
}

vi.mock('../hooks/useServices', async () => {
  const { computed, unref } = await import('vue')
  return {
    useAllServices: (options = {}) => {
      return {
        data: computed(() => {
          const entry = unref(options.agentId)
          const via = unref(options.viaAgentId)
          return mockServices.filter((service) => (
            (!entry || service.entry_agent_id === entry) && (!via || serviceUsesAgent(service, via))
          ))
        })
      }
    }
  }
})

vi.mock('../hooks/useRelayListeners', async () => {
  const { ref } = await import('vue')
  return {
    useRelayListeners: () => ({ data: ref(mockRelayListeners) })
  }
})

vi.mock('../hooks/useCertificates', async () => {
  const { ref } = await import('vue')
  return {
    useCertificates: () => certificateQueryOverride || { data: ref(mockCertificates) }
  }
})

function createQueryClient() {
  return new QueryClient({
    defaultOptions: {
      queries: { retry: false },
      mutations: { retry: false }
    }
  })
}

async function selectHeaderMenu(wrapper, id) {
  await wrapper.get('[data-testid="detail-action-more"] .base-menu__trigger').trigger('click')
  await nextTick()
  const item = wrapper.get(`[data-menu-item="${id}"]`)
  await item.trigger('click')
  await nextTick()
  return item.element
}

async function mountPage(queryClient = createQueryClient()) {
  const wrapper = mount(AgentDetailPage, {
    global: {
      plugins: [[VueQueryPlugin, { queryClient }]],
      stubs: {
        RouterLink: {
          name: 'RouterLink',
          props: ['to'],
          template: '<a><slot /></a>'
        },
        apexchart: {
          name: 'apexchart',
          props: ['type', 'options', 'series', 'height', 'width'],
          template: '<div data-testid="apexchart" :data-height="height" />'
        }
      }
    }
  })
  mountedPages.set(wrapper, queryClient)
  await nextTick()
  await vi.dynamicImportSettled()
  await nextTick()
  return wrapper
}

function disposePage(wrapper) {
  const queryClient = mountedPages.get(wrapper)
  if (!wrapper.vm?.$?.isUnmounted) {
    wrapper.unmount()
  }
  queryClient?.clear()
  mountedPages.delete(wrapper)
}

async function openTab(wrapper, id) {
  await wrapper.get(`[data-test="detail-tab-btn-${id}"]`).trigger('click')
  await nextTick()
  await vi.dynamicImportSettled()
  await flushPromises()
  await nextTick()
}

beforeEach(() => {
  resetOperations()
  localStorage.clear()
  routeParams = { id: 'edge-1' }
  routeQuery = {}
  routerReplace.mockClear()
  systemInfo = { traffic_stats_enabled: true, master_register_token: 'test-token' }
  agentsListOverride = null
  agentsLoadingState = false
  agentsErrorState = false
  detailError.value = null
  accessActor.value = null
  refetchAgentsMock.mockReset()
  mockServices = []
  mockCertificates = []
  certificateQueryOverride = null
  mockRelayListeners = []
  useLiveDetail = false
  agentRecord = {
    id: 'edge-1',
    name: '边缘节点-01',
    agent_url: 'http://edge-1.example.com',
    last_seen_at: new Date().toISOString(),
    desired_revision: 1,
    current_revision: 1,
    last_apply_status: 'success',
    is_local: false
  }
  currentAgentStats = {
    status: '正常',
    traffic: {
      total: { rx_bytes: 100, tx_bytes: 200 }
    }
  }
  routerPush.mockClear()
  vi.restoreAllMocks()
  vi.clearAllMocks()
  vi.spyOn(window, 'confirm').mockReturnValue(true)
  vi.spyOn(window, 'prompt').mockReturnValue(null)
  apiCalls.fetchTrafficPolicy.mockResolvedValue({
    direction: 'both',
    cycle_start_day: 1,
    monthly_quota_bytes: 1099511627776,
    block_when_exceeded: true,
    hourly_retention_days: 30,
    daily_retention_months: 3,
    monthly_retention_months: 36
  })
  apiCalls.fetchTrafficSummary.mockResolvedValue({
    used_bytes: 300,
    policy: { direction: 'both' },
    aggregates: [
      { scope_type: 'http', scope_id: '', rx_bytes: 1024, tx_bytes: 2048, accounted_bytes: 3072 }
    ],
    http_rules: [
      { scope_type: 'http_rule', scope_id: '7', rx_bytes: 4096, tx_bytes: 8192, accounted_bytes: 12288 }
    ],
    l4_rules: [
      { scope_type: 'l4_rule', scope_id: '9', rx_bytes: 16384, tx_bytes: 32768, accounted_bytes: 49152 }
    ],
    relay_listeners: [
      { scope_type: 'relay_listener', scope_id: '11', rx_bytes: 65536, tx_bytes: 131072, accounted_bytes: 196608 }
    ],
    monthly_quota_bytes: 1099511627776,
    remaining_bytes: 1099511627476,
    cycle_start: '2026-05-01T00:00:00Z',
    cycle_end: '2026-06-01T00:00:00Z',
    blocked: false
  })
  apiCalls.fetchTrafficTrend.mockResolvedValue([
    { bucket_start: '2026-05-01T00:00:00Z', rx_bytes: 100, tx_bytes: 200, accounted_bytes: 300 },
    { bucket_start: '2026-05-02T00:00:00Z', rx_bytes: 10000, tx_bytes: 10000, accounted_bytes: 100 }
  ])
  apiCalls.updateTrafficPolicy.mockResolvedValue({})
  apiCalls.calibrateTraffic.mockResolvedValue({})
  apiCalls.cleanupTraffic.mockResolvedValue({})
  apiCalls.deleteAgent.mockResolvedValue({})
  apiCalls.updateAgent.mockResolvedValue({})
})

afterEach(() => {
  for (const wrapper of [...mountedPages.keys()]) {
    disposePage(wrapper)
  }
  document.body.innerHTML = ''
  vi.restoreAllMocks()
})

describe('AgentDetailPage', () => {
  it('withdraws a cached node and open editor on a 403 but preserves both for a temporary outage', async () => {
    agentRecord.last_seen_ip = '192.0.2.5'
    const wrapper = await mountPage()
    await selectHeaderMenu(wrapper, 'edit')
    detailError.value = { status: 503 }
    await nextTick()
    expect(wrapper.get('[data-testid="detail-edit-name"]').element.value).toBe(agentRecord.name)
    detailError.value = { response: { status: 403 } }
    await nextTick()
    expect(wrapper.text()).not.toContain(agentRecord.name)
    expect(wrapper.text()).not.toContain(agentRecord.last_seen_ip)
    expect(wrapper.find('[data-testid="detail-action-more"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="detail-edit-name"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="detail-load-error"]').exists()).toBe(true)
    detailError.value = null
    await nextTick()
    expect(wrapper.text()).toContain(agentRecord.name)
    expect(wrapper.find('[data-testid="detail-edit-name"]').exists()).toBe(false)
  })

  it('validates the reporting interval before saving and retries only the failed part', async () => {
    apiCalls.updateAgent.mockRejectedValueOnce(new Error('interval failed'))
    const wrapper = await mountPage()
    await openTab(wrapper, 'traffic')
    const interval = wrapper.get('[data-testid="traffic-policy-card-advanced"] input')
    await wrapper.get('[data-testid="traffic-policy-card-quota"] input').setValue('2')
    await interval.setValue('0s')
    await wrapper.get('.traffic-policy-form__save').trigger('click')
    expect(apiCalls.updateTrafficPolicy).not.toHaveBeenCalled()
    expect(wrapper.get('.traffic-policy-form [role="alert"]').text()).toContain('30s')
    await interval.setValue('1m30s')
    const current = mountedPages.get(wrapper).getQueryData(['traffic-policy', 'edge-1'])
    apiCalls.fetchTrafficPolicy.mockResolvedValue({ ...current, monthly_quota_bytes: 2 * 1024 ** 4 })
    await wrapper.get('.traffic-policy-form__save').trigger('click')
    await flushPromises()
    expect(wrapper.get('.traffic-policy-form [role="alert"]').text()).toContain('上报周期保存失败')
    expect(interval.element.value).toBe('1m30s')
    await wrapper.get('.traffic-policy-form__save').trigger('click')
    await flushPromises()
    expect(apiCalls.updateTrafficPolicy).toHaveBeenCalledTimes(1)
    expect(apiCalls.updateAgent).toHaveBeenCalledTimes(2)
    expect(apiCalls.updateAgent).toHaveBeenLastCalledWith({
      agentId: 'edge-1', payload: { traffic_stats_interval: '1m30s' }
    })
    expect(wrapper.find('.traffic-policy-form [role="alert"]').exists()).toBe(false)
    expect(wrapper.get('.traffic-policy-form__save').element.disabled).toBe(true)
  })

  it('keeps a dirty DDNS draft across cancel and failure, then saves the original domain input', async () => {
    agentRecord.ddns_config = {
      enabled: true, domain: 'old.example.test',
      ipv4: { enabled: true, source: 'public_api' },
      ipv6: { enabled: true, source: 'public_api' }
    }
    const wrapper = await mountPage()
    await selectHeaderMenu(wrapper, 'ddns')
    const domain = wrapper.get('[data-testid="agent-ddns-form-domain"]')
    const save = wrapper.get('[data-testid="agent-ddns-form-save"]')
    await domain.setValue('，, ...\n')
    expect(save.element.disabled).toBe(true)
    const raw = 'Test.example.test.，test.EXAMPLE.test\ncdn.example.test'
    await domain.setValue(raw)
    expect(wrapper.findAll('[data-testid="ddns-preview"] li')).toHaveLength(2)
    expect(wrapper.get('[data-testid="ddns-preview"]').text()).toContain('4 条记录')
    await wrapper.get('[data-testid="agent-ddns-form-cancel"]').trigger('click')
    await wrapper.get('[data-test="ddns-unsaved-confirm"] [data-test="confirm-dialog-cancel"]').trigger('click')
    expect(domain.element.value).toBe(raw)
    apiCalls.updateAgent.mockRejectedValueOnce(new Error('api_key=not-for-display'))
    await save.trigger('click')
    await flushPromises()
    expect(wrapper.text()).not.toContain('not-for-display')
    expect(wrapper.get('[data-testid="detail-ddns-modal-body"]').text()).toContain('修改已保留')
    expect(domain.element.value).toBe(raw)
    await save.trigger('click')
    await flushPromises()
    expect(apiCalls.updateAgent.mock.calls.at(-1)[0].payload.ddns_config.domain).toBe(raw)
    expect(wrapper.find('[data-testid="detail-ddns-modal-body"]').exists()).toBe(false)
  })
})

// Online nodes: the badge (as in the list and its filter), the sync status, the
