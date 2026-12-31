import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { nextTick, reactive, ref } from 'vue'
import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import AgentDetailPage from './AgentDetailPage.vue'
import AgentStatusBadge from '../components/AgentStatusBadge.vue'
import { fetchAgent, fetchAgentStats } from '../api'
import { createPanelQueryClient } from '../api/queryClient.js'
import { recordAcceptedOperation, resetOperations } from '../stores/operations'
import { messageStore } from '../stores/messages'
import { collectLeakedChinese, useEnglishLocale } from '../test/zeroLeak'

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
let servicesQueryOptions = []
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
      servicesQueryOptions.push(options)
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

function headerMenuIds(wrapper) {
  return wrapper.getComponent({ name: 'BaseMenu' }).props('items').map((item) => item.id)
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

function rows(wrapper, list) {
  return wrapper.findAll(`[data-testid="${list}"] .resource-row`)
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
  servicesQueryOptions = []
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
  it('displays the verified build instead of a stale join label and never shows the pending target as running', async () => {
    const running = 'abcd1234'.repeat(8)
    agentRecord = reactive({
      ...agentRecord,
      version: '1.5.36', runtime_package_version: '1', runtime_package_sha256: running,
      desired_package_sha256: running.toUpperCase(), desired_version: '', package_sync_status: 'aligned'
    })
    const wrapper = await mountPage()
    await openTab(wrapper, 'system')
    const runningLabel = () => wrapper.get('[data-testid="detail-system-package"]').text()
    expect(runningLabel()).toContain('面板包 abcd1234')
    expect(runningLabel()).not.toContain('1.5.36')
    agentRecord.desired_version = 'v2.3.4'
    agentRecord.desired_package_sha256 = 'c'.repeat(64)
    agentRecord.package_sync_status = 'pending'
    await nextTick()
    expect(runningLabel()).toContain('运行包 abcd1234')
    expect(runningLabel()).not.toContain('v2.3.4')
    agentRecord.runtime_package_sha256 = 'c'.repeat(64)
    agentRecord.package_sync_status = 'aligned'
    await nextTick()
    expect(runningLabel()).toContain('v2.3.4')
  })

  it('restores accepted mutation status for the current agent after navigation or reload', async () => {
    recordAcceptedOperation({
      operation_id: 'operation-other-agent',
      agent_id: 'edge-2',
      desired_revision: 7,
      apply_status: 'pending'
    })
    recordAcceptedOperation({
      operation_id: 'operation-page',
      status_url: '/panel-api/operations/operation-page',
      agent_id: 'edge-1',
      desired_revision: 2,
      apply_status: 'pending'
    })

    const wrapper = await mountPage()

    const operationStatus = wrapper.get('[aria-label="配置生效状态"]')
    expect(operationStatus.text()).toContain('已保存，等待生效')
    expect(operationStatus.text()).toContain('边缘节点-01')
    expect(operationStatus.text()).toContain('revision 2')
    expect(operationStatus.text()).not.toContain('edge-1')
    expect(operationStatus.text()).not.toContain('edge-2')
    disposePage(wrapper)
  })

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

  it('does not reopen a denied node from cache after 503, remount or an intervening node', async () => {
    useLiveDetail = true
    const client = createPanelQueryClient()
    client.setQueryDefaults(['agents', 'detail'], { retryDelay: 1 })
    const original = { ...agentRecord, id: 'node-51', name: 'Private Node', last_seen_ip: '192.0.2.86' }
    const other = { ...agentRecord, id: 'node-52', name: 'Other Node' }
    routeParams = reactive({ id: original.id })
    agentsListOverride = [original, other]
    const first = await mountPage(client)
    await vi.waitFor(() => expect(first.text()).toContain(original.name))
    await selectHeaderMenu(first, 'edit')
    expect(first.get('[data-testid="detail-edit-name"]').element.value).toBe(original.name)
    fetchAgent.mockRejectedValueOnce({ status: 403 })
    await first.get('[data-testid="detail-action-refresh"]').trigger('click')
    await vi.waitFor(() => expect(first.find('[data-testid="detail-load-error"]').exists()).toBe(true))
    fetchAgent.mockRejectedValueOnce({ status: 503 }).mockRejectedValueOnce({ status: 503 })
    await first.get('[data-testid="detail-load-error"] button').trigger('click')
    const key = ['agents', 'detail', original.id]
    await vi.waitFor(() => expect(client.getQueryState(key).error?.status).toBe(503))
    expect(first.text()).not.toContain(original.name)
    expect(client.getQueryData(key)).toBeUndefined()
    first.unmount()
    mountedPages.delete(first)

    let resolve
    fetchAgent.mockReturnValueOnce(new Promise(done => { resolve = done }))
    const next = await mountPage(client)
    const hidden = () => {
      expect(client.getQueryState(key).fetchStatus).toBe('fetching')
      expect(next.text()).not.toContain(original.name)
      expect(next.text()).not.toContain(original.last_seen_ip)
      expect(next.find('[data-testid="detail-action-more"]').exists()).toBe(false)
      expect(next.find('[data-testid="detail-edit-name"]').exists()).toBe(false)
    }
    hidden()
    routeParams.id = other.id
    await vi.waitFor(() => expect(next.text()).toContain(other.name))
    routeParams.id = original.id
    await flushPromises()
    hidden()
    resolve({ ...original, name: 'Newly visible', last_seen_ip: '192.0.2.88' })
    await vi.waitFor(() => expect(next.text()).toContain('Newly visible'))
    expect(next.text()).not.toContain(original.last_seen_ip)
    await selectHeaderMenu(next, 'edit')
    expect(next.get('[data-testid="detail-edit-name"]').element.value).toBe('Newly visible')
  })

  it('keeps the node readable when write access is lost, closes edits and hides publication, DDNS and traffic management', async () => {
    const wrapper = await mountPage()
    await selectHeaderMenu(wrapper, 'edit')
    accessActor.value = { permissions: ['resource.read'] }
    await nextTick()
    expect(wrapper.find('[data-testid="detail-edit-name"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="detail-action-more"]').exists()).toBe(false)
    await wrapper.get('[data-testid="detail-action-refresh"]').trigger('click')
    expect(refetchAgentsMock).toHaveBeenCalled()
    await openTab(wrapper, 'related')
    expect(wrapper.find('[data-testid="detail-services-publish"]').exists()).toBe(false)
    await openTab(wrapper, 'system')
    expect(wrapper.find('[data-testid="detail-system-ddns"]').exists()).toBe(false)
    await openTab(wrapper, 'traffic')
    expect(wrapper.find('.agent-traffic__management').exists()).toBe(false)
  })

  it('points to the failing second backend and neither invents success nor discards the configuration state', async () => {
    const checked_at = new Date().toISOString()
    mockServices = [{
      id: 61, name: 'Emby', entry_agent_id: 'edge-1', kind: 'web', status: 'active', enabled: true,
      backends: [{ url: 'http://healthy.example' }, { url: 'http://bad.example' }],
      health: { state: 'degraded', targets: [
        { backend: 0, protocol: 'http', state: 'healthy', status_code: 200, checked_at },
        { backend: 1, protocol: 'http', state: 'unhealthy', reason: 'unexpected_status', status_code: 503, checked_at }
      ] }
    }, { id: 62, entry_agent_id: 'edge-1', kind: 'port', enabled: true }]
    const wrapper = await mountPage()
    await openTab(wrapper, 'related')
    const row = wrapper.get('[data-testid="detail-service-row-61"]')
    expect(row.text()).toContain('2 个后端，1 个异常')
    expect(row.text()).toContain('http://bad.example')
    expect(row.text()).toContain('HTTP 503')
    expect(row.get('[data-config-status]').attributes('data-config-status')).toBe('active')
    expect(wrapper.get('[data-testid="detail-service-row-62"]').text()).toContain('状态待确认')
    await row.trigger('click')
    expect(routerPush).toHaveBeenCalledWith('/services/61')
  })

  it('exposes the list-page edit action and saves name/outbound proxy', async () => {
    agentRecord.outbound_proxy_url = 'socks://old@127.0.0.1:1080'
    apiCalls.updateAgent.mockResolvedValue({ id: 'edge-1', name: '新名称' })

    const wrapper = await mountPage()
    expect(headerMenuIds(wrapper)).toContain('edit')

    await selectHeaderMenu(wrapper, 'edit')
    await nextTick()

    expect(wrapper.find('[data-testid="detail-edit-modal-body"]').exists()).toBe(true)
    const nameInput = wrapper.find('[data-testid="detail-edit-name"]')
    const proxyInput = wrapper.find('[data-testid="detail-edit-outbound"]')
    expect(nameInput.element.value).toBe('边缘节点-01')
    expect(proxyInput.element.value).toBe('socks://old@127.0.0.1:1080')

    await nameInput.setValue('新名称')
    await proxyInput.setValue('socks://new@127.0.0.1:1081')
    await wrapper.find('[data-testid="detail-edit-save"]').trigger('click')
    await flushPromises()

    expect(apiCalls.updateAgent).toHaveBeenCalledWith({
      agentId: 'edge-1',
      payload: expect.objectContaining({
        name: '新名称',
        outbound_proxy_url: 'socks://new@127.0.0.1:1081'
      })
    })
    expect(wrapper.find('[data-testid="detail-edit-modal-body"]').exists()).toBe(false)
    disposePage(wrapper)
  })

  it('keeps the header to name, status, address and menu, and moves version and DDNS to the system tab', async () => {
    agentRecord.status = 'online'
    agentRecord.mode = 'master'
    agentRecord.version = 'v1.2.3'
    agentRecord.tags = ['prod', 'edge']
    agentRecord.last_seen_ipv4 = '203.0.113.10'
    agentRecord.ddns_domain = 'edge.example.com'
    agentRecord.ddns_status = { status: 'ok' }

    const wrapper = await mountPage()
    const header = wrapper.get('[data-testid="detail-header"]')
    const titleRow = header.get('.page-header__title-row')
    expect(titleRow.get('h1').text()).toContain('边缘节点-01')
    expect(titleRow.findComponent(AgentStatusBadge).exists()).toBe(true)
    expect(header.get('[data-testid="detail-header-ipv4"]').text()).toContain('203.0.113.10')
    expect(header.find('[data-testid="detail-header-lastseen"]').exists()).toBe(false)
    for (const text of ['v1.2.3', 'edge.example.com', '已解析', 'prod']) expect(header.text()).not.toContain(text)
    expect(headerMenuIds(wrapper)).toContain('ddns')

    await openTab(wrapper, 'system')
    const system = wrapper.get('[data-testid="detail-system-info"]').text()
    for (const text of ['v1.2.3', 'edge.example.com', '已解析']) expect(system).toContain(text)
  })

  it('falls back to the address from the node list when no IP was reported', async () => {
    const wrapper = await mountPage()
    expect(wrapper.get('[data-testid="detail-header-endpoint"]').text()).toBe('edge-1.example.com')
  })

  it('surfaces a failed DDNS update in the header and opens the DDNS form from it', async () => {
    agentRecord.ddns_domain = 'edge.example.com'
    agentRecord.ddns_status = { status: 'error' }
    const wrapper = await mountPage()
    const status = wrapper.get('[data-testid="detail-ddns-status"]')
    expect(status.text()).toContain('解析失败')
    await status.trigger('click')
    expect(wrapper.find('[data-testid="detail-ddns-modal-body"]').exists()).toBe(true)
  })

  it('keeps IPv4 visible in the header on every tab using the resolved DDNS address as fallback', async () => {
    agentRecord.ddns_domain = 'edge.example.com'
    agentRecord.ddns_status = {
      status: 'ok',
      last_resolved_ipv4: '203.0.113.25'
    }

    const wrapper = await mountPage()

    expect(wrapper.find('[data-testid="detail-header-ipv4"]').text()).toContain('203.0.113.25')
    await openTab(wrapper, 'system')
    expect(wrapper.find('[data-testid="detail-header-ipv4"]').text()).toContain('203.0.113.25')
  })

  it('offers DDNS configuration without any DDNS state in the header when unconfigured', async () => {
    agentRecord.ddns_domain = ''
    const wrapper = await mountPage()
    expect(wrapper.find('[data-testid="detail-ddns-status"]').exists()).toBe(false)
    expect(headerMenuIds(wrapper)).toContain('ddns')
  })

  it('shows delete confirmation and deletes the agent', async () => {
    const wrapper = await mountPage()

    await selectHeaderMenu(wrapper, 'delete')

    expect(wrapper.find('.delete-dialog-stub').exists()).toBe(true)
    expect(wrapper.find('.delete-dialog-title').text()).toContain('确认删除节点')

    await wrapper.find('.delete-dialog-confirm').trigger('click')
    await nextTick()

    expect(apiCalls.deleteAgent).toHaveBeenCalledWith('edge-1')
    expect(routerPush).toHaveBeenCalledWith('/agents')
  })

  it('protects local agents from edit and delete actions', async () => {
    agentRecord.is_local = true
    const wrapper = await mountPage()
    const deleteItem = wrapper.getComponent({ name: 'BaseMenu' }).props('items').find((item) => item.id === 'delete')
    expect(deleteItem.disabled).toBe(true)
    expect(headerMenuIds(wrapper)).not.toContain('edit')
    await wrapper.get('[data-testid="detail-action-more"] .base-menu__trigger').trigger('click')
    await nextTick()
    expect(wrapper.get('[data-menu-item="delete"]').element.disabled).toBe(true)
  })

  it('adds tags in the edit modal and submits them in the update payload', async () => {
    apiCalls.updateAgent.mockResolvedValue({ id: 'edge-1' })

    const wrapper = await mountPage()
    await selectHeaderMenu(wrapper, 'edit')
    await nextTick()

    const tagInput = wrapper.find('[data-testid="detail-edit-tag-input"]')
    await tagInput.setValue('edge')
    await tagInput.trigger('keydown', { key: 'Enter' })
    await tagInput.setValue('hk')
    await tagInput.trigger('keydown', { key: 'Enter' })

    await wrapper.find('[data-testid="detail-edit-save"]').trigger('click')
    await flushPromises()

    expect(apiCalls.updateAgent).toHaveBeenCalledWith(expect.objectContaining({
      agentId: 'edge-1',
      payload: expect.objectContaining({
        tags: ['edge', 'hk']
      })
    }))
  })

  it('returns to the source service with time and only a corroborated node ID', async () => {
    routeQuery = { tab: 'related', service_id: '12', agent_id: 'edge-1', alert_at: '2026-12-30T05:00:00Z', arbitrary: 'drop-me' }
    mockServices = [{ id: 12, entry_agent_id: 'edge-2', service_agent_id: 'edge-1', name: 'Shared' }]
    const wrapper = await mountPage()
    const link = wrapper.findComponent({ name: 'ServiceReturnLink' })
    expect(link.props('agentId')).toBe('edge-1')
    expect(link.findComponent({ name: 'BaseButton' }).props('to')).toEqual({
      name: 'service-detail',
      params: { id: '12' },
      query: {
        agent_id: 'edge-1',
        alert_at: '2026-12-30T05:00:00.000Z',
        since: '2026-12-30T04:45:00.000Z',
        until: '2026-12-30T05:15:00.000Z'
      }
    })
    routeQuery = { service_id: '99', agent_id: 'edge-1' }
    const unrelated = await mountPage()
    expect(unrelated.findComponent({ name: 'ServiceReturnLink' }).props('agentId')).toBe('')
  })

  it('renders services on this node (entry and service-side) in the related tab', async () => {
    mockServices = [
      {
        id: 1,
        kind: 'web',
        name: 'Media Web',
        entry_agent_id: 'edge-1',
        entry: { frontend_url: 'https://a.example.com' },
        backends: [{ url: 'http://10.0.0.1:8080' }],
        enabled: true,
        status: 'active',
        tags: ['web', 'prod']
      },
      {
        id: 2,
        kind: 'web',
        name: 'Relayed Origin',
        entry_agent_id: 'edge-2',
        service_agent_id: 'edge-1',
        entry: { frontend_url: 'https://b.example.com' },
        backends: [{ url: 'http://10.0.0.2:8080' }],
        enabled: false,
        status: 'disabled',
        tags: []
      },
      {
        id: 101,
        kind: 'port',
        name: 'Minecraft',
        entry_agent_id: 'edge-1',
        entry: { protocol: 'tcp', listen_host: '0.0.0.0', listen_port: 25565 },
        backends: [{ host: '192.168.1.20', port: 25565 }],
        enabled: true,
        status: 'active',
        tags: ['game']
      }
    ]

    const wrapper = await mountPage()
    expect(wrapper.get('[data-testid="detail-count-services"]').text()).toContain('3')
    await openTab(wrapper, 'related')

    expect(wrapper.text()).toContain('该节点上的服务')
    const rows = wrapper.findAll('[data-testid="detail-services-list"] .resource-row')
    expect(rows.length).toBe(3)

    expect(rows[0].text()).toContain('Media Web')
    expect(rows[0].text()).toContain('https://a.example.com')
    expect(rows[0].text()).toContain('http://10.0.0.1:8080')
    expect(rows[0].text()).toContain('入口')
    expect(rows[0].text()).toContain('网站')
    // Tags only show up while searching, where they explain a match.
    expect(rows[0].text()).not.toContain('prod')

    expect(rows[1].text()).toContain('Relayed Origin')
    expect(rows[1].text()).toContain('服务侧')
    expect(rows[1].text()).toContain('已停用')

    expect(rows[2].text()).toContain('Minecraft')
    expect(rows[2].text()).toContain('tcp://0.0.0.0:25565')
    expect(rows[2].text()).toContain('192.168.1.20:25565')
    expect(rows[2].text()).toContain('端口')
  })

  it('lists services that use the node only as service side, relay hop or retiring entry (via_agent_id)', async () => {
    mockServices = [
      {
        id: 31,
        kind: 'web',
        name: 'Service Side Only',
        entry_agent_id: 'edge-2',
        service_agent_id: 'edge-1',
        entry: { frontend_url: 'https://side.example.com' },
        backends: [{ url: 'http://10.0.0.31:8096' }],
        enabled: true,
        status: 'active',
        nodes: [{ agent_id: 'edge-2', roles: ['entry'] }],
        tags: []
      },
      {
        id: 32,
        kind: 'port',
        name: 'Relay Hop Only',
        entry_agent_id: 'edge-3',
        entry: { protocol: 'tcp', listen_host: '0.0.0.0', listen_port: 2222 },
        backends: [{ host: '10.0.0.32', port: 22 }],
        enabled: true,
        status: 'active',
        nodes: [{ agent_id: 'edge-3', roles: ['entry'] }, { agent_id: 'edge-1', roles: ['relay'] }],
        tags: []
      },
      {
        id: 33,
        kind: 'web',
        name: 'Cutover Away',
        entry_agent_id: 'edge-4',
        entry: { frontend_url: 'https://cutover.example.com' },
        backends: [{ url: 'http://10.0.0.33:8096' }],
        enabled: true,
        status: 'active',
        nodes: [{ agent_id: 'edge-4', roles: ['entry'] }, { agent_id: 'edge-1', roles: ['retiring'] }],
        tags: []
      },
      {
        id: 34,
        kind: 'web',
        name: 'Unrelated',
        entry_agent_id: 'edge-5',
        entry: { frontend_url: 'https://other.example.com' },
        backends: [{ url: 'http://10.0.0.34:8096' }],
        enabled: true,
        status: 'active',
        nodes: [{ agent_id: 'edge-5', roles: ['entry'] }],
        tags: []
      }
    ]
    apiCalls.fetchTrafficSummary.mockResolvedValueOnce({
      used_bytes: 300,
      policy: { direction: 'both' },
      services: [
        { scope_type: 'service', scope_id: '32', rx_bytes: 4096, tx_bytes: 8192, accounted_bytes: 12288 }
      ],
      monthly_quota_bytes: 1099511627776,
      remaining_bytes: 1099511627476,
      cycle_start: '2026-05-01T00:00:00Z',
      cycle_end: '2026-06-01T00:00:00Z',
      blocked: false
    })

    const wrapper = await mountPage()
    // The page asks for every service on the node's path, not entry-only.
    expect(servicesQueryOptions.length).toBeGreaterThan(0)
    for (const options of servicesQueryOptions) {
      expect(options.agentId).toBeUndefined()
      expect(options.viaAgentId?.value ?? options.viaAgentId).toBe('edge-1')
    }
    const servicesCount = wrapper.get('[data-testid="detail-count-services"]').text()
    expect(servicesCount).toContain('3')
    expect(servicesCount).toContain('2 网站 · 1 端口')

    await wrapper.get('[data-testid="detail-overview-open-traffic"]').trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('Relay Hop Only (#32)')

    await openTab(wrapper, 'related')
    const list = rows(wrapper, 'detail-services-list')
    expect(list).toHaveLength(3)
    expect(wrapper.text()).not.toContain('Unrelated')
    expect(wrapper.text()).not.toContain('该节点暂无关联服务')

    const byName = (name) => list.find((row) => row.text().includes(name))
    expect(byName('Service Side Only').find('[data-testid="detail-service-role-service"]').exists()).toBe(true)
    expect(byName('Service Side Only').text()).toContain('服务侧')
    expect(byName('Relay Hop Only').text()).toContain('中转')
    expect(byName('Cutover Away').find('[data-testid="detail-service-role-retiring"]').exists()).toBe(true)
    expect(byName('Cutover Away').text()).toContain('切换中')
  })

  it('switches role lists without double-counting a service used at both the entry and a relay hop', async () => {
    mockServices = [
      { id: 1, name: 'Dual', kind: 'web', entry_agent_id: 'edge-1', nodes: [{ agent_id: 'edge-1', roles: ['entry'] }, { agent_id: 'edge-1', roles: ['relay'] }] },
      { id: 2, name: 'Entry', kind: 'port', entry_agent_id: 'edge-1', nodes: [] },
      { id: 3, name: 'Old node', kind: 'port', entry_agent_id: 'edge-2', nodes: [{ agent_id: 'edge-1', roles: ['retiring'] }] }
    ]
    const wrapper = await mountPage()
    await openTab(wrapper, 'related')
    const shown = () => rows(wrapper, 'detail-services-list').map(row => row.attributes('data-testid'))
    const role = key => wrapper.get(`[data-testid="detail-role-${key}"]`)
    expect(shown()).toHaveLength(3)
    await role('relay').trigger('click')
    expect(shown()).toEqual(['detail-service-row-1'])
    await role('entry').trigger('click')
    expect(shown()).toEqual(['detail-service-row-1', 'detail-service-row-2'])
    await role('other').trigger('click')
    expect(shown()).toEqual(['detail-service-row-3'])
    await role('all').trigger('click')
    expect(shown()).toHaveLength(3)
  })

  it('does not duplicate the Deleting badge when a service already has deleting status', async () => {
    mockServices = [
      {
        id: 88,
        kind: 'web',
        name: 'Retiring Portal',
        entry_agent_id: 'edge-1',
        entry: { frontend_url: 'https://retiring.example.com' },
        backends: [{ url: 'http://10.0.0.8:8080' }],
        enabled: true,
        status: 'deleting',
        nodes: [{ agent_id: 'edge-1', roles: ['entry', 'deleting'] }],
        tags: []
      },
      {
        id: 89,
        kind: 'web',
        name: 'Partial Cleanup',
        entry_agent_id: 'edge-2',
        entry: { frontend_url: 'https://partial.example.com' },
        backends: [{ url: 'http://10.0.0.9:8080' }],
        enabled: true,
        status: 'active',
        nodes: [{ agent_id: 'edge-1', roles: ['deleting'] }],
        tags: []
      }
    ]

    const wrapper = await mountPage()
    await openTab(wrapper, 'related')
    const rows = wrapper.findAll('[data-testid="detail-services-list"] .resource-row')
    expect(rows.length).toBe(2)

    // Deleting service shows StatusPill('deleting') once, without a redundant role badge
    expect(rows[0].find('[data-testid="detail-service-role-entry"]').exists()).toBe(true)
    expect(rows[0].find('[data-testid="detail-service-role-deleting"]').exists()).toBe(false)
    expect(rows[0].text().match(/删除中/g)?.length).toBe(1)

    // Active service with node-level deleting role still displays the node role badge
    expect(rows[1].find('[data-testid="detail-service-role-deleting"]').exists()).toBe(true)
  })

  it('keeps the current node when publishing from its empty services tab', async () => {
    mockServices = []
    const wrapper = await mountPage()
    await openTab(wrapper, 'related')
    expect(wrapper.find('[data-testid="detail-services-empty"]').exists()).toBe(true)
    const publishLink = wrapper.findAllComponents({ name: 'RouterLink' })
      .find((link) => link.attributes('data-testid') === 'detail-services-publish')
    expect(publishLink).toBeTruthy()
    expect(publishLink.props('to')).toEqual({ path: '/services/new', query: { agent_id: routeParams.id } })
  })

  it('navigates to service detail page when a service row is clicked', async () => {
    mockServices = [
      {
        id: 42,
        kind: 'web',
        name: 'Emby',
        entry_agent_id: 'edge-1',
        entry: { frontend_url: 'https://a.example.com' },
        backends: [{ url: 'http://10.0.0.1:8080' }],
        enabled: true,
        status: 'active',
        tags: []
      }
    ]

    const wrapper = await mountPage()
    await openTab(wrapper, 'related')
    const row = wrapper.get('[data-testid="detail-services-list"] .resource-row')
    await row.trigger('click')
    await nextTick()

    expect(routerPush).toHaveBeenCalledWith('/services/42')
  })

  it('displays needs_upgrade badge and banner and opens the upgrade guide modal', async () => {
    agentRecord.version = '0.9.4'
    agentRecord.config_blocked = 'needs_upgrade'

    const wrapper = await mountPage()

    expect(wrapper.find('[data-testid="detail-needs-upgrade-badge"]').exists()).toBe(true)
    const banner = wrapper.get('[data-testid="detail-needs-upgrade-banner"]')
    expect(banner.text()).toContain('需要升级')
    expect(banner.text()).toContain('0.9.4')

    await wrapper.get('[data-testid="detail-upgrade-guide-btn"]').trigger('click')
    await nextTick()
    expect(wrapper.find('[data-testid="agent-upgrade-guide-body"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="agent-upgrade-guide-body"]').text()).toContain('边缘节点-01')
  })

  it('navigates to certificate and listener pages when detail rows are clicked', async () => {
    mockCertificates = [{ id: 11, domain: 'cdn.example.com', name: 'edge-cert', status: 'active', enabled: true, tags: [] }]
    mockRelayListeners = [{
      id: 21,
      name: 'public-relay',
      listen_host: '0.0.0.0',
      listen_port: 8443,
      public_host: 'relay.example.com',
      public_port: 8443,
      transport_mode: 'quic',
      tags: [],
      enabled: true,
    }]

    const wrapper = await mountPage()
    await openTab(wrapper, 'related')
    await wrapper.find('[data-testid="detail-certificates-list"] .resource-row').trigger('click')
    await nextTick()
    expect(routerPush).toHaveBeenCalledWith(expect.objectContaining({
      path: '/certs',
      query: expect.objectContaining({ agentId: 'edge-1', search: '#id=11' })
    }))

    await wrapper.find('[data-testid="detail-listeners-list"] .resource-row').trigger('click')
    await nextTick()
    expect(routerPush).toHaveBeenCalledWith(expect.objectContaining({
      path: '/relay-listeners',
      query: expect.objectContaining({ agentId: 'edge-1', search: '#id=21' })
    }))
  })

  it('renders certificate rows with domain primary id and localized status', async () => {
    mockCertificates = [
      {
        id: 11,
        domain: 'cdn.example.com',
        name: 'edge-cert',
        status: 'active',
        enabled: true,
        tags: ['edge', 'cdn'],
        last_issue_at: '2026-06-01T08:30:00Z',
      },
      { id: 12, domain: 'fail.example.com', name: 'fail-cert', status: 'error', enabled: true, tags: [] },
    ]
    const wrapper = await mountPage()
    await openTab(wrapper, 'related')

    const rows = wrapper.findAll('[data-testid="detail-certificates-list"] .resource-row')
    expect(rows.length).toBeGreaterThanOrEqual(2)
    expect(rows[0].text()).toContain('cdn.example.com')
    expect(rows[0].text()).toContain('edge-cert')
    expect(rows[0].text()).toContain('生效中')
    expect(rows[0].text()).toContain('签发')
    expect(rows[0].text()).not.toContain('到期')
    expect(rows[1].text()).toContain('fail.example.com')
    expect(rows[1].text()).toContain('签发失败')
  })

  it('renders relay listener rows with primary name, secondary address, and enabled status', async () => {
    mockRelayListeners = [
      {
        id: 21,
        name: 'public-relay',
        listen_host: '0.0.0.0',
        listen_port: 8443,
        public_host: 'relay.example.com',
        public_port: 8443,
        transport_mode: 'quic',
        tags: ['public', 'edge'],
        enabled: true,
      },
      {
        id: 22,
        name: 'offline-relay',
        listen_host: '127.0.0.1',
        listen_port: 9000,
        tags: [],
        enabled: false,
      },
    ]
    const wrapper = await mountPage()
    await openTab(wrapper, 'related')

    const rows = wrapper.findAll('[data-testid="detail-listeners-list"] .resource-row')
    expect(rows.length).toBeGreaterThanOrEqual(2)
    expect(rows[0].text()).toContain('public-relay')
    expect(rows[0].text()).toContain('relay.example.com:8443')
    expect(rows[0].text()).toContain('QUIC')
    expect(rows[0].text()).toContain('启用')
    expect(rows[1].text()).toContain('offline-relay')
    expect(rows[1].text()).toContain('127.0.0.1:9000')
    expect(rows[1].text()).toContain('禁用')
  })

  it('searches related resources by tag and shows the matching tags', async () => {
    mockServices = Array.from({ length: 11 }, (_, i) => ({
      id: i + 1,
      kind: 'web',
      name: `Service ${i + 1}`,
      entry_agent_id: 'edge-1',
      entry: { frontend_url: `https://r${i + 1}.example.com` },
      backends: [],
      enabled: true,
      status: 'active',
      tags: i === 4 ? ['media'] : []
    }))
    mockCertificates = [{ id: 11, domain: 'cdn.example.com', status: 'active', enabled: true, tags: ['media', 'cdn'] }]
    mockRelayListeners = [{ id: 21, name: 'relay', listen_host: '0.0.0.0', listen_port: 8443, enabled: true, tags: ['media'] }]
    const wrapper = await mountPage()
    await openTab(wrapper, 'related')
    const search = wrapper.get('[data-testid="filter-toolbar-search"]')
    expect(search.attributes('placeholder')).toBe('搜索服务、证书或监听')

    await search.setValue('media')
    expect(rows(wrapper, 'detail-services-list').map((row) => row.text())).toEqual([expect.stringContaining('Service 5')])
    for (const list of ['detail-services-list', 'detail-certificates-list', 'detail-listeners-list']) {
      expect(rows(wrapper, list)[0].get('.agent-related__tags').text()).toContain('media')
    }
    await search.setValue('nothing-here')
    expect(wrapper.text()).toContain('没有匹配的资源')
  })

  it('retries a failed resource independently and keeps cached rows labeled on refresh failure', async () => {
    const query = certificateQueryOverride = {
      data: ref(undefined), isError: ref(true), isFetching: ref(false), refetch: vi.fn()
    }
    const wrapper = await mountPage()
    const button = wrapper.get('[data-testid="detail-count-certificates"]')
    expect(button.text()).toContain('重试')
    expect(button.text()).not.toContain('0')
    await button.trigger('click')
    expect(query.refetch).toHaveBeenCalledOnce()
    expect(refetchAgentsMock).not.toHaveBeenCalled()
    expect(routerReplace).not.toHaveBeenCalled()

    query.isError.value = false
    query.isFetching.value = true
    await nextTick()
    expect(button.attributes('aria-busy')).toBe('true')
    expect(button.element.disabled).toBe(true)
    await openTab(wrapper, 'related')
    const section = wrapper.get('[data-testid="detail-certificates-section"]')
    expect(section.find('[data-testid="detail-certificates-empty"]').exists()).toBe(false)
    query.data.value = [{ id: 99, domain: 'docs.example.com', status: 'valid' }]
    query.isFetching.value = false
    await nextTick()
    expect(section.text()).toContain('docs.example.com')
    expect(section.find('[data-testid="detail-retry-certificates"]').exists()).toBe(false)

    query.isError.value = true
    await nextTick()
    expect(section.text()).toContain('上次的结果')
    expect(section.text()).toContain('docs.example.com')
    await section.get('[data-testid="detail-retry-certificates"]').trigger('click')
    expect(query.refetch).toHaveBeenCalledTimes(2)
    expect(refetchAgentsMock).not.toHaveBeenCalled()
  })

  it('withdraws cached resources only in the section that returned 403', async () => {
    const query = certificateQueryOverride = {
      data: ref([{ id: 92, domain: 'private.example' }]), error: ref(null),
      isError: ref(false), isFetching: ref(false), refetch: vi.fn()
    }
    mockServices = [{ id: 61, name: 'Allowed', entry_agent_id: 'edge-1', kind: 'web' }]
    const wrapper = await mountPage()
    await openTab(wrapper, 'related')
    expect(wrapper.text()).toContain('private.example')
    query.isError.value = true
    query.error.value = { status: 403 }
    await nextTick()
    expect(wrapper.text()).not.toContain('private.example')
    expect(wrapper.text()).toContain('Allowed')
    await wrapper.get('[data-testid="detail-retry-certificates"]').trigger('click')
    expect(query.refetch).toHaveBeenCalledOnce()
    query.error.value = { status: 503 }
    await nextTick()
    expect(wrapper.text()).not.toContain('private.example')
  })

  it('limits long service lists to 10 rows with an expand-all / collapse entry', async () => {
    mockServices = Array.from({ length: 12 }, (_, i) => ({
      id: i + 1,
      kind: 'web',
      name: `Service ${i + 1}`,
      entry_agent_id: 'edge-1',
      entry: { frontend_url: `https://r${i + 1}.example.com` },
      backends: [{ url: 'http://10.0.0.1:8080' }],
      enabled: true,
      status: 'active',
      tags: []
    }))

    const wrapper = await mountPage()
    await openTab(wrapper, 'related')

    expect(wrapper.findAll('[data-testid="detail-services-list"] .resource-row').length).toBe(10)
    const more = wrapper.find('[data-testid="detail-services-more"]')
    expect(more.exists()).toBe(true)
    expect(more.text()).toContain('查看全部 12 条')
    const search = wrapper.get('[data-testid="detail-related-search"] input')
    await search.setValue('#id=1')
    expect(rows(wrapper, 'detail-services-list')).toHaveLength(1)
    expect(rows(wrapper, 'detail-services-list')[0].attributes('data-testid')).toBe('detail-service-row-1')
    await search.setValue('')

    await wrapper.get('[data-testid="detail-services-more"]').trigger('click')
    await nextTick()
    expect(wrapper.findAll('[data-testid="detail-services-list"] .resource-row').length).toBe(12)
    expect(wrapper.find('[data-testid="detail-services-more"]').text()).toContain('收起')

    await wrapper.find('[data-testid="detail-services-more"]').trigger('click')
    await nextTick()
    expect(wrapper.findAll('[data-testid="detail-services-list"] .resource-row').length).toBe(10)
  })

  it.each(['success', 'failed'])('keeps the previous %s in history while a new revision is pending', async (status) => {
    Object.assign(agentRecord, {
      desired_revision: 7, current_revision: 5, last_apply_revision: 5,
      last_apply_status: status, last_apply_message: 'Attempt on revision 5'
    })
    const wrapper = await mountPage()
    expect(wrapper.get('[data-testid="detail-header-sync"]').text()).toBe('同步中')
    expect(wrapper.find('[data-testid="detail-sync-failed"]').exists()).toBe(false)
    await openTab(wrapper, 'system')
    const events = wrapper.get('[data-testid="detail-sync-events"]')
    expect(events.text()).toContain('同步中')
    expect(events.text()).toContain('上次尝试 · 配置 5 · ' + (status === 'failed' ? '同步失败' : '已同步'))
    expect(events.text()).toContain('Attempt on revision 5')
  })

  it('surfaces a failed sync above the tabs with a link to the sync events', async () => {
    agentRecord.last_apply_status = 'failed'
    agentRecord.last_apply_message = 'nginx config test failed'
    const wrapper = await mountPage()
    const callout = wrapper.get('[data-testid="detail-sync-failed"]')
    expect(callout.text()).toContain('同步失败')
    expect(callout.text()).toContain('nginx config test failed')

    await wrapper.get('[data-testid="detail-sync-failed-view"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="detail-sync-events"]').text()).toContain('nginx config test failed')
    expect(routerReplace).toHaveBeenLastCalledWith({ query: { tab: 'system' } })
  })

  it('shows the traffic summary on the overview and the trend chart in the traffic tab', async () => {
    const wrapper = await mountPage()

    const overview = wrapper.get('[data-testid="detail-tab-overview"]')
    expect(overview.find('[data-testid="detail-traffic-health"]').exists()).toBe(true)
    expect(overview.find('.traffic-summary-cards').exists()).toBe(true)
    expect(overview.text()).toContain('剩余')
    // Section links plus direct clickable related resource counts.
    expect(overview.findAll('button').map((button) => button.attributes('data-testid')))
      .toEqual([
        'detail-overview-open-related',
        'detail-count-services',
        'detail-count-certificates',
        'detail-count-listeners',
        'detail-overview-system-link',
        'detail-overview-open-system',
        'detail-overview-open-traffic',
        'detail-overview-calibrate',
      ])
    expect(overview.get('[data-testid="detail-count-services"] .agent-overview__count-icon').attributes('data-resource')).toBe('services')
    expect(overview.get('[data-testid="detail-count-certificates"] .agent-overview__count-icon').attributes('data-resource')).toBe('certificates')
    expect(overview.get('[data-testid="detail-count-listeners"] .agent-overview__count-icon').attributes('data-resource')).toBe('listeners')
    expect(overview.find('[data-testid="apexchart"]').exists()).toBe(false)

    await openTab(wrapper, 'traffic')
    // The totals stay on the overview.
    expect(wrapper.find('.traffic-summary-cards').exists()).toBe(false)
    const trend = wrapper.get('[data-testid="detail-traffic-trend"]')
    expect(trend.find('[data-testid="apexchart"]').exists()).toBe(true)
    // Apex gets measured/default pixels, never CSS percentage height strings.
    const chartHeight = Number(trend.find('[data-testid="apexchart"]').attributes('data-height'))
    expect(Number.isFinite(chartHeight)).toBe(true)
    expect(chartHeight).toBeGreaterThan(0)
    expect(apiCalls.fetchTrafficPolicy).toHaveBeenCalledWith('edge-1')
    expect(apiCalls.fetchTrafficSummary).toHaveBeenCalledWith('edge-1')
    expect(apiCalls.fetchTrafficTrend).toHaveBeenCalledWith('edge-1', expect.objectContaining({ granularity: 'day' }))
  })

  it('hides traffic content when traffic stats are disabled', async () => {
    systemInfo = { traffic_stats_enabled: false, master_register_token: 'test-token' }
    routeQuery = { tab: 'traffic' }
    const wrapper = await mountPage()

    expect(wrapper.find('[data-test="detail-tab-btn-traffic"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="detail-tab-overview"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="detail-traffic-health"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="detail-traffic-trend"]').exists()).toBe(false)
    expect(wrapper.find('.traffic-summary-cards').exists()).toBe(false)
    expect(apiCalls.fetchTrafficPolicy).not.toHaveBeenCalled()
    expect(apiCalls.fetchTrafficSummary).not.toHaveBeenCalled()
    expect(apiCalls.fetchTrafficTrend).not.toHaveBeenCalled()
  })

  it('shows blocked health badge when summary.blocked is true', async () => {
    apiCalls.fetchTrafficSummary.mockResolvedValue({
      used_bytes: 300,
      monthly_quota_bytes: 1099511627776,
      remaining_bytes: 0,
      blocked: true,
      http_rules: [],
      l4_rules: [],
      relay_listeners: []
    })
    const wrapper = await mountPage()
    const badge = wrapper.find('[data-testid="traffic-health-badge"]')
    expect(badge.exists()).toBe(true)
    expect(badge.text()).toContain('已阻断')
    expect(badge.classes().join(' ')).toContain('base-badge--danger')

    await openTab(wrapper, 'traffic')
    expect(wrapper.get('[data-testid="traffic-tab-blocked"]').text()).toContain('当前已超额阻断')
    expect(wrapper.get('.agent-traffic__management').element.open).toBe(false)
    await wrapper.get('[data-testid="traffic-tab-open-management"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('.agent-traffic__management').element.open).toBe(true)
  })

  it('does not show false 无限制 while traffic summary is still loading', async () => {
    let resolveSummary
    apiCalls.fetchTrafficSummary.mockImplementation(
      () => new Promise((resolve) => {
        resolveSummary = resolve
      })
    )
    const wrapper = await mountPage()

    expect(wrapper.find('[data-testid="traffic-summary-loading"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="traffic-health-badge"]').text()).toContain('加载中')
    expect(wrapper.find('[data-testid="detail-traffic-health"]').text()).not.toContain('无限制')

    resolveSummary({
      used_bytes: 300,
      monthly_quota_bytes: null,
      remaining_bytes: null,
      blocked: false,
      http_rules: [],
      l4_rules: [],
      relay_listeners: []
    })
    await nextTick()
    await vi.dynamicImportSettled()
    await nextTick()

    expect(wrapper.find('[data-testid="traffic-summary-loading"]').exists()).toBe(false)
    // Without a quota there is no remaining amount to show.
    expect(wrapper.find('[data-testid="traffic-summary-used"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="traffic-summary-remaining"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="traffic-health-badge"]').text()).toContain('正常')
  })

  it('shows trend empty state when points are empty after load', async () => {
    apiCalls.fetchTrafficTrend.mockResolvedValue([])
    const wrapper = await mountPage()
    await openTab(wrapper, 'traffic')
    expect(wrapper.find('[data-testid="traffic-trend-empty"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="traffic-trend-empty"]').text()).toContain('暂无流量数据')
    expect(wrapper.find('[data-testid="apexchart"]').exists()).toBe(false)
  })

  it('keeps failed loads distinct from zero traffic, unlimited quota, and a missing policy', async () => {
    apiCalls.fetchTrafficSummary.mockRejectedValueOnce(new Error('summary unavailable'))
    apiCalls.fetchTrafficTrend.mockRejectedValueOnce(new Error('trend unavailable'))
    apiCalls.fetchTrafficPolicy.mockRejectedValueOnce(new Error('policy unavailable'))
    const wrapper = await mountPage()
    await flushPromises()
    expect(wrapper.find('[data-testid="traffic-health-badge"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="traffic-summary-remaining"]').exists()).toBe(false)
    await wrapper.get('[data-testid="traffic-summary-error"] button').trigger('click')
    await vi.waitFor(() => expect(wrapper.find('[data-testid="traffic-summary-used"]').exists()).toBe(true))
    expect(apiCalls.fetchTrafficSummary).toHaveBeenCalledTimes(2)
    expect(apiCalls.fetchTrafficPolicy).toHaveBeenCalledTimes(1)

    await openTab(wrapper, 'traffic')
    expect(wrapper.find('.traffic-policy-form').exists()).toBe(false)
    expect(wrapper.find('[data-testid="traffic-trend-empty"]').exists()).toBe(false)
    await wrapper.get('[data-testid="traffic-policy-error"] button').trigger('click')
    await vi.waitFor(() => expect(wrapper.find('.traffic-policy-form').exists()).toBe(true))
    expect(apiCalls.fetchTrafficTrend).toHaveBeenCalledTimes(1)
    await wrapper.get('[data-testid="traffic-trend-error"] button').trigger('click')
    await vi.waitFor(() => expect(wrapper.find('[data-testid="apexchart"]').exists()).toBe(true))
    expect(apiCalls.fetchTrafficSummary).toHaveBeenCalledTimes(2)
  })

  it('rejects an empty host report and handles a real zero without inventing a missing direction', async () => {
    apiCalls.fetchTrafficSummary
      .mockResolvedValueOnce({ host_total: {}, accounted_bytes: '', used_bytes: 'not reported' })
      .mockResolvedValueOnce({ host_total: { rx_bytes: 0 }, policy: { direction: 'rx' }, monthly_quota_bytes: null })
    const wrapper = await mountPage()
    expect(wrapper.find('[data-testid="traffic-summary-used"]').exists()).toBe(false)
    await wrapper.get('[data-testid="traffic-summary-error"] button').trigger('click')
    await vi.waitFor(() => expect(wrapper.get('[data-testid="traffic-summary-used"]').text()).toBe('0 B'))
    expect(wrapper.get('[data-testid="traffic-summary-up"]').text()).toContain('—')
    expect(wrapper.get('[data-testid="traffic-summary-down"]').text()).toContain('0 B')
    await wrapper.get('[data-testid="detail-overview-calibrate"]').trigger('click')
    await flushPromises()
    expect(routerReplace).toHaveBeenLastCalledWith({ query: { tab: 'traffic' } })
    expect(wrapper.get('.agent-traffic__management').element.open).toBe(true)
    expect(apiCalls.updateTrafficPolicy).not.toHaveBeenCalled()
  })

  it('distinguishes calibrated quota progress from node measurements', async () => {
    apiCalls.fetchTrafficSummary.mockResolvedValue({ used_bytes: 500, accounted_bytes: 300, monthly_quota_bytes: 1000 })
    const wrapper = await mountPage()
    expect(wrapper.get('[data-testid="traffic-summary-used"]').text()).toBe('300 B')
    expect(wrapper.get('[data-testid="traffic-summary-remaining"]').text()).toBe('500 B')
    expect(wrapper.get('[data-testid="detail-overview-quota-bar"]').text()).toContain('50%')
  })

  it('keeps draft retention separate from the saved cleanup policy and preserves exact quota bytes', async () => {
    const preciseQuota = 1024 ** 4 + 101
    const policy = {
      monthly_quota_bytes: preciseQuota, cycle_start_day: 1, direction: 'both',
      hourly_retention_days: 60, daily_retention_months: 5, monthly_retention_months: 24
    }
    apiCalls.fetchTrafficPolicy.mockResolvedValue(policy)
    const wrapper = await mountPage()
    await openTab(wrapper, 'traffic')
    const input = wrapper.get('[data-testid="traffic-policy-card-retention"] input')
    await input.setValue('15')
    expect(wrapper.get('.traffic-history-manager__summary').text()).toContain('60 天')
    expect(window.dispatchEvent(new Event('beforeunload', { cancelable: true }))).toBe(false)
    mountedPages.get(wrapper).setQueryData(['traffic-policy', 'edge-1'], { ...policy, daily_retention_months: 8 })
    await vi.waitFor(() => expect(wrapper.findAll('[data-testid="traffic-policy-card-retention"] input')[1].element.value).toBe('8'))
    expect(input.element.value).toBe('15')
    apiCalls.fetchTrafficPolicy.mockResolvedValue({ ...policy, hourly_retention_days: 15, daily_retention_months: 8 })
    await wrapper.get('.traffic-policy-form').trigger('submit')
    await flushPromises()
    expect(apiCalls.updateTrafficPolicy).toHaveBeenCalledWith('edge-1', expect.objectContaining({
      monthly_quota_bytes: preciseQuota, hourly_retention_days: 15, daily_retention_months: 8
    }))
    expect(apiCalls.updateAgent).not.toHaveBeenCalled()
    expect(wrapper.get('.traffic-history-manager__summary').text()).toContain('15 天')
    expect(window.dispatchEvent(new Event('beforeunload', { cancelable: true }))).toBe(true)
  })

  it('links policy validation to the exact field and keeps a zero limit distinct from clearing it', async () => {
    const wrapper = await mountPage()
    await openTab(wrapper, 'traffic')
    const form = wrapper.get('.traffic-policy-form')
    const quota = form.get('[data-testid="traffic-policy-card-quota"] input[type="text"]')
    const cycle = form.get('[data-testid="traffic-policy-card-quota"] input[type="number"]')
    await cycle.setValue('29')
    await form.trigger('submit')
    expect(cycle.attributes('aria-invalid')).toBe('true')
    expect(cycle.attributes('aria-errormessage')).toBe(form.get('[role="alert"]').attributes('id'))
    await cycle.setValue('2')
    expect(cycle.attributes('aria-invalid')).toBeUndefined()
    await quota.setValue('0x12')
    await form.trigger('submit')
    expect(quota.attributes('aria-invalid')).toBe('true')
    expect(apiCalls.updateTrafficPolicy).not.toHaveBeenCalled()
    await quota.setValue('0')
    expect(form.get('[role="status"]').text()).toContain('没有可用额度')
    await form.trigger('submit')
    await flushPromises()
    expect(apiCalls.updateTrafficPolicy).toHaveBeenLastCalledWith('edge-1', expect.objectContaining({ monthly_quota_bytes: 0 }))
    await quota.setValue('')
    await form.trigger('submit')
    await flushPromises()
    expect(apiCalls.updateTrafficPolicy).toHaveBeenLastCalledWith('edge-1', expect.objectContaining({ monthly_quota_bytes: null }))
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

  it('leaves calibration input available on failure and waits for success before closing', async () => {
    apiCalls.calibrateTraffic.mockRejectedValueOnce(new Error('calibration failed'))
    const wrapper = await mountPage()
    await openTab(wrapper, 'traffic')
    await wrapper.get('[data-testid="traffic-history-actions-main"] button').trigger('click')
    const input = wrapper.get('.traffic-calibrate-modal__input')
    await input.setValue('1.25')
    await wrapper.get('.traffic-calibrate-modal__confirm').trigger('click')
    await flushPromises()
    expect(input.element.value).toBe('1.25')
    expect(wrapper.get('.traffic-calibrate-modal [role="alert"]').text()).toContain('校准失败')
    await wrapper.get('.traffic-calibrate-modal__confirm').trigger('click')
    await flushPromises()
    expect(apiCalls.calibrateTraffic).toHaveBeenCalledTimes(2)
    expect(apiCalls.calibrateTraffic).toHaveBeenLastCalledWith('edge-1', { used_bytes: 1.25 * 1024 ** 3 })
    expect(wrapper.find('.traffic-calibrate-modal').exists()).toBe(false)
  })

  it('shows this agent accounted traffic instead of group used_bytes', async () => {
    const hostBytes = 20 * 1024 ** 3
    const groupBytes = 360 * 1024 ** 3
    apiCalls.fetchTrafficSummary.mockResolvedValue({
      used_bytes: groupBytes,
      accounted_bytes: hostBytes,
      rx_bytes: hostBytes / 2,
      tx_bytes: hostBytes / 2,
      monthly_quota_bytes: 2 * 1024 ** 4,
      remaining_bytes: 2 * 1024 ** 4 - groupBytes,
      blocked: false,
      host_total: { scope_type: 'host_total', scope_id: '', rx_bytes: hostBytes / 2, tx_bytes: hostBytes / 2, accounted_bytes: hostBytes },
      host_interfaces: [{ scope_type: 'host_interface', scope_id: 'eth0', rx_bytes: hostBytes / 2, tx_bytes: hostBytes / 2, accounted_bytes: hostBytes }],
      http_rules: [],
      l4_rules: [],
      relay_listeners: []
    })
    const wrapper = await mountPage()

    expect(wrapper.get('[data-testid="traffic-summary-used"]').text()).toBe('20.0 GiB')
    expect(wrapper.get('[data-testid="traffic-summary-used"]').text()).not.toContain('360')

    await wrapper.get('[data-testid="detail-overview-open-traffic"]').trigger('click')
    await flushPromises()
    expect(routerReplace).toHaveBeenLastCalledWith({ query: { tab: 'traffic' } })
    expect(wrapper.get('[data-testid="traffic-analysis-section-breakdown"]').text()).toContain('20.0 GiB')
    expect(wrapper.text()).not.toContain('360')
  })

  it('shows the total-traffic breakdown composition in the traffic tab', async () => {
    mockServices = [
      {
        id: 7,
        kind: 'web',
        name: 'Emby Media',
        entry_agent_id: 'edge-1',
        entry: { frontend_url: 'https://media.example.com' },
        backends: [{ url: 'http://10.0.0.1:8096' }],
        enabled: true,
        status: 'active',
        tags: []
      }
    ]
    apiCalls.fetchTrafficSummary.mockResolvedValueOnce({
      used_bytes: 300,
      policy: { direction: 'both' },
      services: [
        { scope_type: 'service', scope_id: '7', rx_bytes: 4096, tx_bytes: 8192, accounted_bytes: 12288 }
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

    const wrapper = await mountPage()
    await wrapper.get('[data-testid="detail-overview-open-traffic"]').trigger('click')
    await flushPromises()

    const section = wrapper.get('[data-testid="traffic-analysis-section-breakdown"]')
    expect(section.text()).toContain('分项构成')
    expect(wrapper.find('[data-testid="traffic-analysis-breakdown-panel"]').exists()).toBe(true)
    expect(wrapper.find('.traffic-breakdown__th--usage').exists()).toBe(true)
    expect(wrapper.find('.traffic-breakdown__share-bar').exists()).toBe(true)
    expect(wrapper.find('.traffic-breakdown__th--io').text()).toContain('收发')
    expect(wrapper.text()).toContain('Emby Media (#7)')
    expect(wrapper.text()).toContain('12.0 KiB')

    const relayTab = wrapper.findAll('.traffic-breakdown__tab').find((b) => b.text().includes('Relay'))
    await relayTab?.trigger('click')
    await nextTick()
    expect(wrapper.text()).toContain('192.0 KiB')
    expect(wrapper.find('.traffic-breakdown__share-bar').exists()).toBe(true)
  })

  it('cleans up traffic history after confirmation', async () => {
    const wrapper = await mountPage()
    await openTab(wrapper, 'traffic')
    expect(wrapper.find('[data-testid="traffic-management-section-history"]').exists()).toBe(true)

    await wrapper.findAll('button').find((button) => button.text() === '清理过期数据').trigger('click')
    await nextTick()

    await wrapper.find('.delete-dialog-confirm').trigger('click')
    await nextTick()

    expect(apiCalls.cleanupTraffic).toHaveBeenCalledWith('edge-1')
  })

  it('requires the same destructive confirmation for zero typed into the calibration field', async () => {
    const wrapper = await mountPage()
    await openTab(wrapper, 'traffic')
    await wrapper.get('[data-testid="traffic-history-actions-main"] button').trigger('click')
    const input = wrapper.get('.traffic-calibrate-modal__input')
    await input.setValue('0 B')
    await input.trigger('keydown.enter')
    expect(apiCalls.calibrateTraffic).not.toHaveBeenCalled()
    await wrapper.get('.delete-dialog-confirm').trigger('click')
    await flushPromises()
    expect(apiCalls.calibrateTraffic).toHaveBeenCalledOnce()
    expect(apiCalls.calibrateTraffic).toHaveBeenCalledWith('edge-1', { used_bytes: 0 })
    expect(wrapper.find('.traffic-calibrate-modal').exists()).toBe(false)
  })

  it('calibrates traffic current usage to zero after confirmation', async () => {
    const wrapper = await mountPage()
    await openTab(wrapper, 'traffic')

    await wrapper.findAll('button').find((button) => button.text() === '从现在归零').trigger('click')
    await nextTick()
    expect(wrapper.find('.delete-dialog-stub').exists()).toBe(true)

    await wrapper.find('.delete-dialog-confirm').trigger('click')
    await nextTick()

    expect(apiCalls.calibrateTraffic).toHaveBeenCalledWith('edge-1', { used_bytes: 0 })
  })

  it('switches between the four tabs and syncs the active tab to ?tab=', async () => {
    const wrapper = await mountPage()
    const tabButtons = wrapper.findAll('[role="tab"]')
    expect(tabButtons.map((tab) => tab.text().replace(/\d+$/, '').trim())).toEqual(['概览', '关联资源', '流量', '系统'])
    expect(wrapper.get('[data-test="detail-tab-btn-overview"]').attributes('aria-selected')).toBe('true')
    expect(wrapper.get('[role="tabpanel"]').attributes('id')).toBe('tab-panel-overview')

    for (const id of ['related', 'traffic', 'system']) {
      await openTab(wrapper, id)
      expect(routerReplace).toHaveBeenLastCalledWith({ query: { tab: id } })
      expect(wrapper.find(`[data-testid="detail-tab-${id}"]`).exists()).toBe(true)
      expect(wrapper.get(`[data-test="detail-tab-btn-${id}"]`).attributes('aria-selected')).toBe('true')
    }

    await openTab(wrapper, 'overview')
    expect(routerReplace).toHaveBeenLastCalledWith({ query: {} })
    // Header actions and the More menu stay available on every tab.
    expect(wrapper.find('[data-testid="detail-action-apply"]').exists()).toBe(false)
    expect(headerMenuIds(wrapper)).toEqual(['edit', 'ddns', 'refresh', 'delete'])
  })

  it('opens the tab named in ?tab= and falls back to overview for unknown values', async () => {
    routeQuery = { tab: 'system' }
    const wrapper = await mountPage()
    expect(wrapper.find('[data-testid="detail-tab-system"]').exists()).toBe(true)
    disposePage(wrapper)

    routeQuery = { tab: 'bogus' }
    const fallback = await mountPage()
    expect(fallback.find('[data-testid="detail-tab-overview"]').exists()).toBe(true)
  })

  it('jumps from the overview related counts to the related tab', async () => {
    mockCertificates = [{ id: 11, domain: 'cdn.example.com', status: 'active', enabled: true, tags: [] }]
    const wrapper = await mountPage()
    expect(wrapper.get('[data-testid="detail-count-certificates"]').text()).toContain('1')
    await wrapper.get('[data-testid="detail-overview-open-related"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="detail-tab-related"]').exists()).toBe(true)
    expect(rows(wrapper, 'detail-certificates-list')).toHaveLength(1)
  })

  it('shows IPv4/IPv6/domain/status in the system info identity card', async () => {
    agentRecord.last_seen_ipv4 = '203.0.113.10'
    agentRecord.last_seen_ipv6 = '2001:db8::10'
    agentRecord.ddns_domain = 'edge.example.com'
    agentRecord.ddns_status = { status: 'error' }
    const wrapper = await mountPage()
    await openTab(wrapper, 'system')

    expect(wrapper.find('[data-testid="detail-identity-ipv4"]').text()).toContain('203.0.113.10')
    expect(wrapper.find('[data-testid="detail-identity-ipv6"]').text()).toContain('2001:db8::10')
    expect(wrapper.find('[data-testid="detail-identity-domain"]').text()).toContain('edge.example.com')
    expect(wrapper.find('[data-testid="detail-identity-ddns-status"]').text()).toContain('解析失败')
  })

  it('opens the DDNS config modal seeded from ddns_config and round-trips the family state', async () => {
    agentRecord.ddns_config = {
      enabled: true,
      domain: 'edge.example.com',
      ipv4: { enabled: true, source: 'public_api' },
      ipv6: { enabled: true, source: 'interface', interface: 'eth0' }
    }
    const wrapper = await mountPage()

    await selectHeaderMenu(wrapper, 'ddns')

    expect(wrapper.find('[data-testid="detail-ddns-modal-body"]').exists()).toBe(true)
    // The form must seed the full contract ddns_config (the read path the backend
    // now exposes), not just the domain — the interface input renders only when
    // source==='interface', so its value proves family state was seeded.
    expect(wrapper.find('[data-testid="agent-ddns-form-enabled"]').element.checked).toBe(true)
    expect(wrapper.find('[data-testid="agent-ddns-form-domain"]').element.value).toBe('edge.example.com')
    expect(wrapper.find('[data-testid="agent-ddns-form-ipv6-interface"]').element.value).toBe('eth0')

    await wrapper.find('[data-testid="agent-ddns-form-save"]').trigger('click')
    await nextTick()

    expect(apiCalls.updateAgent).toHaveBeenCalledWith({
      agentId: 'edge-1',
      payload: { ddns_config: expect.objectContaining({
        enabled: true,
        domain: 'edge.example.com',
        ipv6: expect.objectContaining({ enabled: true, source: 'interface', interface: 'eth0' })
      }) }
    })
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

  it('derives the master switch from family state for legacy configs without enabled', async () => {
    agentRecord.ddns_config = {
      domain: 'edge.example.com',
      ipv4: { enabled: true, source: 'public_api' }
    }
    const wrapper = await mountPage()

    await selectHeaderMenu(wrapper, 'ddns')

    expect(wrapper.find('[data-testid="agent-ddns-form-enabled"]').element.checked).toBe(true)
  })

  it('saves the switch state with success feedback', async () => {
    const successSpy = vi.spyOn(messageStore, 'success')
    agentRecord.ddns_config = {
      enabled: false,
      domain: 'edge.example.com',
      ipv4: { enabled: true, source: 'public_api' }
    }
    const wrapper = await mountPage()

    await selectHeaderMenu(wrapper, 'ddns')
    await wrapper.find('[data-testid="agent-ddns-form-save"]').trigger('click')
    await nextTick()

    // Switch-off save preserves the sub-config verbatim and confirms the save.
    expect(apiCalls.updateAgent).toHaveBeenCalledWith({
      agentId: 'edge-1',
      payload: { ddns_config: expect.objectContaining({
        enabled: false,
        domain: 'edge.example.com',
        ipv4: expect.objectContaining({ enabled: true, source: 'public_api' })
      }) }
    })
    expect(successSpy).toHaveBeenCalled()
  })

  it('keeps the edit modal open when the update fails', async () => {
    apiCalls.updateAgent.mockRejectedValueOnce(new Error('update rejected'))

    const wrapper = await mountPage()
    await selectHeaderMenu(wrapper, 'edit')
    await nextTick()

    await wrapper.get('[data-testid="detail-edit-name"]').setValue('Retained draft')
    await wrapper.find('[data-testid="detail-edit-save"]').trigger('click')
    await flushPromises()

    expect(apiCalls.updateAgent).toHaveBeenCalledWith({ agentId: 'edge-1', payload: { name: 'Retained draft' } })
    expect(wrapper.find('[data-testid="detail-edit-modal-body"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="detail-edit-name"]').element.value).toBe('Retained draft')
  })

  it('does not render a manual push-config action in the detail header', async () => {
    const wrapper = await mountPage()

    expect(wrapper.find('[data-testid="detail-action-apply"]').exists()).toBe(false)
  })

  it('refreshes agents and metrics via the header refresh action', async () => {
    const wrapper = await mountPage()
    expect(fetchAgentStats).toHaveBeenCalledTimes(1)

    await selectHeaderMenu(wrapper, 'refresh')
    await flushPromises()

    expect(fetchAgentStats).toHaveBeenCalledTimes(2)
  })

  it('replaces the metric tiles with an offline panel and long last-seen text for offline nodes', async () => {
    agentRecord.status = 'offline'
    agentRecord.last_seen_at = new Date(Date.now() - 2 * 24 * 3600 * 1000).toISOString()
    const wrapper = await mountPage()
    await flushPromises()

    expect(wrapper.find('[data-testid="detail-offline-title"]').text()).toBe('节点离线')
    expect(wrapper.find('[data-testid="detail-header-lastseen"]').text()).toBe('最后在线 2 天前')
    expect(wrapper.find('[data-testid="detail-metric-cpu"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="detail-metric-memory"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="detail-metric-disk"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="detail-info-ip"]').exists()).toBe(false)
  })

  it('shows an unknown time when no heartbeat was returned', async () => {
    agentRecord.status = 'offline'
    delete agentRecord.last_seen_at
    const wrapper = await mountPage()
    await flushPromises()

    expect(wrapper.find('[data-testid="detail-header-lastseen"]').text()).toBe('未获取上次在线时间')
  })

  it('shows 暂无监控数据 for an online node without metrics and the tiles once metrics exist', async () => {
    agentRecord.status = 'online'
    const wrapper = await mountPage()
    await flushPromises()
    expect(wrapper.find('[data-testid="detail-offline-title"]').text()).toBe('暂无监控数据')
    expect(wrapper.find('[data-testid="detail-metric-cpu"]').exists()).toBe(false)

    currentAgentStats = { ...currentAgentStats, metrics: { cpu_usage_percent: 12, memory_usage_percent: 40 } }
    await selectHeaderMenu(wrapper, 'refresh')
    await flushPromises()

    expect(wrapper.find('[data-testid="detail-offline"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="detail-metric-cpu"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="detail-metric-cpu"]').attributes('data-metric')).toBe('cpu')
    expect(wrapper.get('[data-testid="detail-metric-memory"]').attributes('data-metric')).toBe('memory')
    expect(wrapper.find('[data-testid="detail-metric-disk"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="detail-metric-disk"]').attributes('data-metric')).toBe('disk')
  })

  it('does not flash 暂无监控数据 for an online node before the first stats response', async () => {
    agentRecord.status = 'online'
    let resolveStats
    fetchAgentStats.mockImplementationOnce(() => new Promise((resolve) => { resolveStats = resolve }))
    const wrapper = await mountPage()
    await flushPromises()

    expect(wrapper.find('[data-testid="detail-offline"]').exists()).toBe(false)

    resolveStats({ ...currentAgentStats })
    await flushPromises()
    expect(wrapper.find('[data-testid="detail-offline-title"]').text()).toBe('暂无监控数据')
  })

  it('shows a metrics error with retry when agent stats fail to load', async () => {
    fetchAgentStats.mockRejectedValueOnce(new Error('stats down'))
    const wrapper = await mountPage()
    await flushPromises()

    const errorState = wrapper.getComponent({ name: 'ErrorState' })
    expect(errorState.attributes('data-testid')).toBe('detail-metrics-error')
    expect(errorState.attributes('role')).toBe('alert')

    await errorState.get('button').trigger('click')
    await flushPromises()

    expect(fetchAgentStats).toHaveBeenCalledTimes(2)
    expect(wrapper.find('[data-testid="detail-metrics-error"]').exists()).toBe(false)
  })

  it('shows sync status beside the name and in the sync-events section, not in system info', async () => {
    agentRecord.last_apply_status = 'success'
    agentRecord.last_apply_message = 'applied at revision 3'
    const wrapper = await mountPage()
    expect(wrapper.get('[data-testid="detail-header-badges"] [data-testid="detail-header-sync"]').text()).toBe('已同步')
    await openTab(wrapper, 'system')

    const systemSection = wrapper.get('[data-testid="detail-system-info"]')
    // The system-info cards no longer duplicate the sync status; the
    // sync-events section remains its single display point.
    expect(systemSection.text()).not.toContain('同步状态')
    expect(wrapper.text()).toContain('已同步')
    expect(wrapper.text()).toContain('applied at revision 3')
  })

  it('assigns a legacy IPv6 address only to the IPv6 copy action', async () => {
    agentRecord.last_seen_ip = '2001:db8::1'
    const wrapper = await mountPage()
    expect(wrapper.find('[data-testid="detail-copy-ipv4"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="detail-info-ipv6"]').text()).toBe('2001:db8::1')
    expect(wrapper.find('[data-testid="detail-copy-ipv6"]').exists()).toBe(true)
  })

  it('copies IPv4 and IPv6 addresses from the header and identity card', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined)
    const successSpy = vi.spyOn(messageStore, 'success')
    Object.defineProperty(window, 'isSecureContext', { value: true, configurable: true })
    Object.defineProperty(navigator, 'clipboard', {
      value: { writeText },
      configurable: true
    })

    agentRecord.last_seen_ipv4 = '203.0.113.10'
    agentRecord.last_seen_ipv6 = '2001:db8::10'
    const wrapper = await mountPage()

    await wrapper.get('[data-testid="detail-copy-ipv4"]').trigger('click')
    await flushPromises()
    expect(writeText).toHaveBeenLastCalledWith('203.0.113.10')
    expect(successSpy).toHaveBeenCalledWith('已复制 IPv4')

    await wrapper.get('[data-testid="detail-copy-ipv6"]').trigger('click')
    await flushPromises()
    expect(writeText).toHaveBeenLastCalledWith('2001:db8::10')
    expect(successSpy).toHaveBeenCalledWith('已复制 IPv6')

    await openTab(wrapper, 'system')
    await wrapper.get('[data-testid="detail-identity-copy-ipv4"]').trigger('click')
    await flushPromises()
    expect(writeText).toHaveBeenLastCalledWith('203.0.113.10')

    await wrapper.get('[data-testid="detail-identity-copy-ipv6"]').trigger('click')
    await flushPromises()
    expect(writeText).toHaveBeenLastCalledWith('2001:db8::10')
  })

  it('hides IP copy buttons when IPv4/IPv6 are empty or placeholders', async () => {
    agentRecord.last_seen_ipv4 = ''
    agentRecord.last_seen_ipv6 = '—'
    agentRecord.last_seen_ip = '-'
    const wrapper = await mountPage()

    expect(wrapper.find('[data-testid="detail-copy-ipv4"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="detail-copy-ipv6"]').exists()).toBe(false)

    await openTab(wrapper, 'system')
    expect(wrapper.find('[data-testid="detail-identity-copy-ipv4"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="detail-identity-copy-ipv6"]').exists()).toBe(false)
  })

  it('renders the node name as an h1 landmark and exposes aria-pressed on traffic granularity buttons', async () => {
    const wrapper = await mountPage()

    const heading = wrapper.get('[data-testid="detail-header"] h1')
    expect(heading.element.tagName).toBe('H1')
    expect(heading.text()).toBe('边缘节点-01')

    await openTab(wrapper, 'traffic')
    const granularityButtons = wrapper.findAll('.traffic-trend__mode')
    expect(granularityButtons.map((btn) => [btn.text(), btn.attributes('aria-pressed')])).toEqual([
      ['小时', 'false'],
      ['日', 'true'],
      ['月', 'false']
    ])

    await granularityButtons[0].trigger('click')
    await nextTick()
    expect(granularityButtons.map((btn) => [btn.text(), btn.attributes('aria-pressed')])).toEqual([
      ['小时', 'true'],
      ['日', 'false'],
      ['月', 'false']
    ])
  })

  it('uses SkeletonList during initial loading without bare spinner', async () => {
    agentsListOverride = []
    agentsLoadingState = true
    const wrapper = await mountPage()

    expect(wrapper.find('[data-testid="detail-loading"]').exists()).toBe(true)
    expect(wrapper.findComponent({ name: 'SkeletonList' }).exists()).toBe(true)
    expect(wrapper.find('.spinner').exists()).toBe(false)
  })

  it('separates API fetch failure (ErrorState with retry) from genuine 404 (EmptyState)', async () => {
    agentsListOverride = []
    agentsErrorState = true
    const errorWrapper = await mountPage()

    const errorState = errorWrapper.getComponent({ name: 'ErrorState' })
    expect(errorState.attributes('data-testid')).toBe('detail-load-error')
    expect(errorWrapper.find('[data-testid="detail-not-found"]').exists()).toBe(false)

    await errorState.get('button').trigger('click')
    expect(refetchAgentsMock).toHaveBeenCalledTimes(1)
    disposePage(errorWrapper)

    agentsErrorState = false
    const notFoundWrapper = await mountPage()
    expect(notFoundWrapper.find('[data-testid="detail-load-error"]').exists()).toBe(false)
    expect(notFoundWrapper.find('[data-testid="detail-not-found"]').exists()).toBe(true)
    expect(notFoundWrapper.findComponent({ name: 'EmptyState' }).exists()).toBe(true)
    expect(notFoundWrapper.text()).toContain('节点不存在或已删除')
  })

  it('gives associated service, certificate, and listener rows real links for keyboard users', async () => {
    mockServices = [
      {
        id: 1,
        kind: 'web',
        name: 'App Web',
        entry_agent_id: 'edge-1',
        entry: { frontend_url: 'https://a.example.com' },
        backends: [{ url: 'http://10.0.0.1:8080' }],
        enabled: true,
        status: 'active',
        tags: []
      }
    ]
    mockCertificates = [{ id: 11, domain: 'cdn.example.com', name: 'edge-cert', status: 'active', enabled: true, tags: [] }]
    mockRelayListeners = [{ id: 21, name: 'public-relay', listen_host: '0.0.0.0', listen_port: 8443, enabled: true, tags: [] }]

    const wrapper = await mountPage()
    await openTab(wrapper, 'related')

    const links = wrapper.findAllComponents({ name: 'RouterLink' })
      .filter((link) => link.attributes('data-testid') === 'resource-row-title')
      .map((link) => link.props('to'))
    expect(links).toEqual([
      '/services/1',
      { path: '/certs', query: { agentId: 'edge-1', search: '#id=11' } },
      { path: '/relay-listeners', query: { agentId: 'edge-1', search: '#id=21' } }
    ])
  })

  it('keeps the traffic tab free of internal wireframe terms and native selects', async () => {
    apiCalls.fetchTrafficSummary.mockResolvedValue({
      used_bytes: 300,
      monthly_quota_bytes: 1099511627776,
      remaining_bytes: 1099511627476,
      blocked: false,
      http_rules: Array.from({ length: 12 }, (_, idx) => ({
        scope_type: 'http_rule',
        scope_id: String(idx + 1),
        rx_bytes: 1024 * (idx + 1),
        tx_bytes: 1024 * (idx + 1),
        accounted_bytes: 2048 * (idx + 1)
      })),
      l4_rules: [],
      relay_listeners: []
    })

    const wrapper = await mountPage()
    await openTab(wrapper, 'traffic')

    const mgmtModalText = wrapper.text()
    expect(mgmtModalText).not.toContain('扫读当前状态')
    expect(mgmtModalText).not.toContain('主区')
    expect(mgmtModalText).not.toContain('次区')
    expect(mgmtModalText).not.toContain('次要维护面')
    const tab = wrapper.get('[data-testid="detail-tab-traffic"]')
    expect(tab.find('select').exists()).toBe(false)
    expect(wrapper.findAll('[data-testid="traffic-management-section-policy"] .base-select__trigger').length).toBeGreaterThanOrEqual(2)
    expect(wrapper.find('[data-testid="traffic-analysis-section-breakdown"] .traffic-breakdown__page-size .base-select__trigger').exists()).toBe(true)
  })

  it('validates edit modal name and outbound_proxy_url inline via FieldError without closing or discarding draft edits', async () => {
    agentRecord.outbound_proxy_url = 'socks://user:xxxxx@127.0.0.1:1080'
    const wrapper = await mountPage()

    await selectHeaderMenu(wrapper, 'edit')
    await nextTick()

    const nameInput = wrapper.get('[data-testid="detail-edit-name"]')
    const proxyInput = wrapper.get('[data-testid="detail-edit-outbound"]')

    // Empty name + invalid proxy format keep modal open and retain user draft
    await nameInput.setValue('   ')
    await proxyInput.setValue('ftp://invalid-proxy:21')
    await wrapper.get('[data-testid="detail-edit-save"]').trigger('click')
    await flushPromises()

    expect(apiCalls.updateAgent).not.toHaveBeenCalled()
    expect(wrapper.find('[data-testid="detail-edit-modal-body"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="detail-edit-name-error"]').text()).toContain('节点名称不能为空')
    expect(wrapper.get('[data-testid="detail-edit-outbound-error"]').text()).toContain('仅支持')
    expect(nameInput.attributes('aria-invalid')).toBe('true')
    expect(proxyInput.attributes('aria-invalid')).toBe('true')
    expect(proxyInput.element.value).toBe('ftp://invalid-proxy:21')

    // Redacted password edited without re-entering stays inline and keeps modal + draft open
    await nameInput.setValue('保留草稿名称')
    await proxyInput.setValue('socks://user:xxxxx@10.0.0.2:1080')
    await wrapper.get('[data-testid="detail-edit-save"]').trigger('click')
    await flushPromises()

    expect(apiCalls.updateAgent).not.toHaveBeenCalled()
    expect(wrapper.find('[data-testid="detail-edit-modal-body"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="detail-edit-name-error"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="detail-edit-outbound-error"]').text()).toContain('密码已隐藏')
    expect(nameInput.element.value).toBe('保留草稿名称')
    expect(proxyInput.element.value).toBe('socks://user:xxxxx@10.0.0.2:1080')
  })

  it('guards dirty edit modal close with ConfirmDialog while allowing clean modal immediate close', async () => {
    const wrapper = await mountPage()

    // Clean close proceeds immediately without confirmation
    await selectHeaderMenu(wrapper, 'edit')
    await nextTick()
    await wrapper.get('[data-testid="detail-edit-cancel"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="detail-edit-modal-body"]').exists()).toBe(false)
    expect(wrapper.find('[data-test="detail-edit-unsaved-confirm"]').exists()).toBe(false)

    // Dirty cancel prompts ConfirmDialog; continuing edit preserves draft
    await selectHeaderMenu(wrapper, 'edit')
    await nextTick()
    await wrapper.get('[data-testid="detail-edit-name"]').setValue('未保存的新名称')
    await wrapper.get('[data-testid="detail-edit-cancel"]').trigger('click')
    await nextTick()

    const confirmModal = wrapper.find('[data-test="detail-edit-unsaved-confirm"]')
    expect(confirmModal.exists()).toBe(true)
    expect(confirmModal.text()).toContain('有未保存的修改')

    await confirmModal.get('[data-test="confirm-dialog-cancel"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-test="detail-edit-unsaved-confirm"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="detail-edit-modal-body"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="detail-edit-name"]').element.value).toBe('未保存的新名称')

    // Dirty beforeClose (e.g. Escape/backdrop/close icon) prompts and allows discard on confirm
    const editModal = wrapper.findAllComponents({ name: 'BaseModal' })
      .find((comp) => comp.props('dataTest') === 'detail-edit-modal')
    expect(editModal).toBeTruthy()
    const beforeClosePromise = editModal.props('beforeClose')('escape')
    await nextTick()
    const confirmOnEscape = wrapper.find('[data-test="detail-edit-unsaved-confirm"]')
    expect(confirmOnEscape.exists()).toBe(true)

    await confirmOnEscape.get('[data-test="confirm-dialog-confirm"]').trigger('click')
    await flushPromises()
    expect(await beforeClosePromise).toBe(true)
    editModal.vm.$emit('update:modelValue', false)
    await nextTick()
    expect(wrapper.find('[data-testid="detail-edit-modal-body"]').exists()).toBe(false)
  })

  it.each([
    ['services', 'detail-related-services'],
    ['certificates', 'detail-related-certificates'],
    ['listeners', 'detail-related-listeners'],
  ])('jumps from overview %s count button directly to #%s on the related tab', async (key, anchorId) => {
    const queryClient = createQueryClient()
    const wrapper = mount(AgentDetailPage, {
      attachTo: document.body,
      global: {
        plugins: [[VueQueryPlugin, { queryClient }]],
        stubs: {
          RouterLink: { name: 'RouterLink', props: ['to'], template: '<a><slot /></a>' },
          apexchart: { name: 'apexchart', props: ['type', 'options', 'series', 'height', 'width'], template: '<div />' }
        }
      }
    })
    mountedPages.set(wrapper, queryClient)
    await flushPromises()

    const scrollSpy = vi.fn()
    Element.prototype.scrollIntoView = scrollSpy

    const countBtn = wrapper.get(`[data-testid="detail-count-${key}"]`)
    expect(countBtn.element.tagName).toBe('BUTTON')
    await countBtn.trigger('click')
    await flushPromises()
    await nextTick()

    expect(routerReplace).toHaveBeenCalledWith(expect.objectContaining({ query: expect.objectContaining({ tab: 'related' }) }))
    const target = document.getElementById(anchorId)
    expect(target).not.toBeNull()
    expect(scrollSpy).toHaveBeenCalled()
    expect(document.activeElement).toBe(target)
  })

  it('triggers refresh directly from the header refresh button', async () => {
    const wrapper = await mountPage()
    await wrapper.get('[data-testid="detail-action-refresh"]').trigger('click')
    await flushPromises()
    expect(refetchAgentsMock).toHaveBeenCalledTimes(1)
  })

  it('renders the 2-column overview grid with sync/system status card and network rates', async () => {
    currentAgentStats = {
      metrics: {
        cpu_usage_percent: 38.5,
        memory_usage_percent: 76.0,
        memory_used_bytes: 3 * 1024 ** 3,
        memory_total_bytes: 4 * 1024 ** 3,
        disk_usage_percent: 88.0,
        disk_used_bytes: 88 * 1024 ** 3,
        disk_total_bytes: 100 * 1024 ** 3,
        network: {
          rx_bytes_per_second: 1024 * 512,
          tx_bytes_per_second: 1024 * 128
        }
      }
    }
    agentRecord.version = '1.5.0'
    agentRecord.tags = ['hk', 'edge']
    const wrapper = await mountPage()
    await flushPromises()

    expect(wrapper.find('[data-testid="detail-zone-overview"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="detail-zone-system"]').exists()).toBe(true)
    // Container-query wrapper must enclose .agent-overview so @container queries match it
    const container = wrapper.get('[data-testid="detail-tab-overview"]')
    expect(container.classes()).toContain('agent-overview-container')
    expect(container.find('.agent-overview').exists()).toBe(true)
    expect(wrapper.get('[data-testid="detail-metric-cpu"]').attributes('data-tone')).toBe('primary')
    expect(wrapper.get('[data-testid="detail-metric-memory"]').attributes('data-tone')).toBe('warning')
    expect(wrapper.get('[data-testid="detail-metric-disk"]').attributes('data-tone')).toBe('danger')
    expect(wrapper.get('[data-testid="detail-zone-system"]').text()).toContain('1.5.0')
    expect(wrapper.get('[data-testid="detail-zone-system"]').text()).toContain('hk')
    const network = wrapper.get('[data-testid="detail-metric-network"]')
    expect(network.text()).toContain('512.0 KiB/s')
    expect(network.text()).toContain('128.0 KiB/s')

    await wrapper.get('[data-testid="detail-overview-system-link"]').trigger('click')
    await flushPromises()
    expect(routerReplace).toHaveBeenCalledWith(expect.objectContaining({ query: expect.objectContaining({ tab: 'system' }) }))
  })

  it('renders quota progress bar for zero-byte quota on overview tab', async () => {
    apiCalls.fetchTrafficSummary.mockResolvedValueOnce({
      used_bytes: 1024,
      monthly_quota_bytes: 0,
      remaining_bytes: 0,
      blocked: false,
      http_rules: [],
      l4_rules: [],
      relay_listeners: []
    })
    const wrapper = await mountPage()
    const quotaBar = wrapper.get('[data-testid="detail-overview-quota-bar"]')
    expect(quotaBar.text()).toContain('100%')
    expect(quotaBar.get('.agent-overview__quota-fill').classes()).toContain('agent-overview__quota-fill--danger')
  })
})

// Online nodes: the badge (as in the list and its filter), the sync status, the
// system tab and the callout share one name. Offline nodes keep a waiting state.
async function expectSyncNames(record, { badge, sync }) {
  Object.assign(agentRecord, { desired_revision: 7, current_revision: 5, last_apply_revision: 5, ...record })
  const wrapper = await mountPage()
  expect(wrapper.getComponent(AgentStatusBadge).text()).toBe(badge)
  expect(wrapper.get('[data-testid="detail-header-sync"]').text()).toBe(sync)
  expect(wrapper.get('[data-testid="detail-zone-system"] .status-pill').text()).toBe(sync)
  const callout = wrapper.find('[data-testid="detail-sync-failed"]')
  if (record.last_apply_status === 'success') expect(callout.exists()).toBe(false)
  else expect(callout.text()).toContain(sync)
  await openTab(wrapper, 'system')
  expect(wrapper.get('.agent-system__status').text()).toBe(sync)
}
const pendingSync = { last_apply_status: 'success' }
const failedSync = (status) => ({ last_apply_status: status, last_apply_revision: 7, last_apply_message: 'apply error' })

describe('AgentDetailPage sync status names', () => {
  it.each([
    ['online pending', { status: 'online', ...pendingSync }, { badge: '同步中', sync: '同步中' }],
    ['offline pending', { status: 'offline', ...pendingSync }, { badge: '离线', sync: '待同步' }],
    ['failed', { status: 'online', ...failedSync('failed') }, { badge: '同步失败', sync: '同步失败' }],
    ['error', { status: 'online', ...failedSync('error') }, { badge: '同步失败', sync: '同步失败' }]
  ])('uses one name for %s', (_, record, names) => expectSyncNames(record, names))
})

describe('AgentDetailPage sync status names en-US', () => {
  useEnglishLocale()
  it.each([
    ['online pending', { status: 'online', ...pendingSync }, { badge: 'Syncing', sync: 'Syncing' }],
    ['offline pending', { status: 'offline', ...pendingSync }, { badge: 'Offline', sync: 'Waiting to sync' }],
    ['failed', { status: 'online', ...failedSync('failed') }, { badge: 'Sync failed', sync: 'Sync failed' }],
    ['error', { status: 'online', ...failedSync('error') }, { badge: 'Sync failed', sync: 'Sync failed' }]
  ])('uses one name for %s', (_, record, names) => expectSyncNames(record, names))
})

describe('AgentDetailPage en-US zero-leak', () => {
  useEnglishLocale()

  it('renders identity, upgrade banner, services, system info, sync events, runtime logs, and modals without Chinese', async () => {
    systemInfo = { traffic_stats_enabled: false, master_register_token: 'test-token' }
    agentRecord = {
      id: 'edge-1',
      name: 'Edge Node 01',
      agent_url: 'http://edge-1.example.com',
      version: '0.9.4',
      config_blocked: 'needs_upgrade',
      last_seen_at: new Date().toISOString(),
      last_seen_ipv4: '203.0.113.10',
      ddns_domain: 'edge.example.com',
      ddns_status: { status: 'ok' },
      desired_revision: 3,
      current_revision: 2,
      last_apply_status: 'success',
      is_local: false
    }
    mockServices = [
      {
        id: 5,
        kind: 'web',
        name: 'Media Portal',
        entry_agent_id: 'edge-1',
        entry: { frontend_url: 'https://media.example.com' },
        backends: [{ url: 'http://10.0.0.5:8096' }],
        enabled: true,
        status: 'blocked',
        tags: ['media']
      }
    ]
    mockCertificates = [{ id: 11, domain: 'media.example.com', status: 'active', enabled: true, tags: [] }]
    mockRelayListeners = [{ id: 21, name: 'relay-1', listen_host: '0.0.0.0', listen_port: 8443, transport_mode: 'quic', enabled: true, tags: [] }]

    const wrapper = await mountPage()
    expect(collectLeakedChinese(wrapper.element)).toEqual([])
    await openTab(wrapper, 'related')
    expect(collectLeakedChinese(wrapper.element)).toEqual([])
    await openTab(wrapper, 'system')
    expect(collectLeakedChinese(wrapper.element)).toEqual([])

    await wrapper.get('[data-testid="detail-upgrade-guide-btn"]').trigger('click')
    await nextTick()
    expect(collectLeakedChinese(wrapper.element)).toEqual([])
  })
})
