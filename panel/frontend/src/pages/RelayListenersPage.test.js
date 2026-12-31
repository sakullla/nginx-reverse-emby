import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { reactive, ref } from 'vue'
import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import RelayListenersPage from './RelayListenersPage.vue'
import RelayCard from '../components/relay/RelayCard.vue'
import RelayTable from '../components/relay/RelayTable.vue'
import { messageStore } from '../stores/messages'
import { collectLeakedChinese, useEnglishLocale } from '../test/zeroLeak'

const updateListenerMutate = vi.fn()
let route
let routerReplace
let selectedAgentId
let agentsData
let listenersPageData
let apiUpdateRelayListener
let apiDeleteRelayListener
let deleteListenerMutateAsync = vi.fn()
const currentActor = ref(null)
vi.mock('../context/useAccessControl', () => ({
  useAccessControl: () => ({ actor: currentActor })
}))
beforeEach(() => { currentActor.value = null })

let listState
const mountedWrappers = []
const queryClients = []

vi.mock('vue-router', () => ({
  useRoute: () => route,
  useRouter: () => ({ replace: routerReplace }),
  RouterLink: { props: ['to'], template: '<a><slot /></a>' }
}))

vi.mock('../context/AgentContext', () => ({
  useAgent: () => ({
    selectedAgentId: { value: selectedAgentId },
    systemInfo: { value: { traffic_stats_enabled: false } }
  })
}))

// Node scope without /agents: a stand-in over agentsData.
vi.mock('../components/certs/useInfraNodeScope.js', async () => {
  const { createInfraNodeScopeStub } = await import('../test/infraNodeScopeStub.js')
  return { useInfraNodeScope: createInfraNodeScopeStub(() => agentsData) }
})

let lastListOptions
vi.mock('../hooks/useRelayListeners', () => ({
  useRelayListenersList: (options) => (lastListOptions = options, {
    data: { value: listenersPageData },
    isLoading: listState.isLoading,
    isPlaceholderData: listState.isPlaceholderData,
    isError: listState.isError,
    error: listState.error,
    isFetching: listState.isFetching,
    refetch: listState.refetch
  }),
  useDeleteRelayListener: () => ({
    mutateAsync: (...args) => deleteListenerMutateAsync(...args),
    isPending: ref(false)
  }),
  useUpdateRelayListener: () => ({ mutateAsync: (...args) => updateListenerMutate(...args) })
}))

vi.mock('../hooks/useTrafficSummaryForResources', () => ({
  useTrafficSummaryForResources: () => ({ nodeTotalFor: () => 0, trafficFor: () => null })
}))

vi.mock('../api', () => ({
  fetchRelayListenersPage: vi.fn().mockResolvedValue({ items: [], total: 0, page: 1, page_size: 100 }),
  fetchCertificatesPage: vi.fn().mockResolvedValue({ items: [], total: 0, page: 1, page_size: 100 }),
  updateRelayListener: (...args) => apiUpdateRelayListener(...args),
  deleteRelayListener: (...args) => apiDeleteRelayListener(...args)
}))

vi.mock('../stores/messages', () => ({
  messageStore: {
    success: vi.fn(),
    error: vi.fn(),
    info: vi.fn(),
    warning: vi.fn()
  }
}))

function mountPage() {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false } }
  })
  queryClients.push(queryClient)
  const wrapper = mount(RelayListenersPage, {
    global: {
      plugins: [[VueQueryPlugin, { queryClient }]],
      stubs: {
        RouterLink: { props: ['to'], template: '<a><slot /></a>' },
        OperationStatusList: true,
        InfraListToolbar: {
          name: 'InfraListToolbar',
          props: ['search', 'searchPlaceholder', 'fields', 'values', 'canBulk', 'bulkMode', 'busy', 'showViewToggle', 'view'],
          emits: ['update:search', 'update:filter', 'update:view', 'toggle-bulk', 'clear-filters', 'filters-open'],
          template: '<div class="filter-bar-stub"><button v-if="canBulk" data-testid="bulk-stub" @click="$emit(\'toggle-bulk\')" /><div v-if="showViewToggle" class="view-toggle-stub" :data-view="view" /></div>'
        },
        SkeletonList: true,
        ListPagination: true,
        TrafficTrendModal: {
          name: 'TrafficTrendModal',
          props: ['visible', 'agentId', 'scopeType', 'scopeId', 'scopeLabel', 'direction'],
          template: '<div class="trend-stub" />'
        },
        NodePickDialog: true,
        BaseModal: true,
        RelayListenerForm: true,
        DeleteConfirmDialog: {
          name: 'DeleteConfirmDialog',
          props: ['show', 'title', 'message', 'name', 'confirmText', 'loading', 'error'],
          emits: ['confirm', 'cancel'],
          template: `<div v-if="show" class="delete-stub">
            <span class="delete-stub__error">{{ error }}</span>
            <button class="delete-stub__confirm" @click="$emit('confirm')">confirm</button>
          </div>`
        },
        RelayCard: {
          name: 'RelayCard',
          props: ['listener', 'agent', 'traffic', 'agentNodeTotal', 'managedBy', 'referencedBy', 'selectable', 'selected'],
          emits: ['select', 'delete'],
          template: `<div class="relay-card-stub" :data-managed="managedBy?.name || ''" :data-refs="(referencedBy || []).map(s => s.name).join(',')" @click="selectable && $emit('select', listener)">{{ listener.name }}</div>`
        },
        RelayTable: {
          name: 'RelayTable',
          props: ['listeners', 'agent', 'serviceLinksByListener', 'selectable', 'selectedKeys', 'allSelected', 'indeterminate'],
          emits: ['select', 'select-all', 'delete', 'toggle', 'traffic-click', 'select-tag'],
          template: '<div class="relay-table-stub" />'
        }
      }
    }
  })
  mountedWrappers.push(wrapper)
  return wrapper
}

beforeEach(() => {
  listState = {
    isLoading: ref(false),
    isPlaceholderData: ref(false),
    isError: ref(false),
    error: ref(null),
    isFetching: ref(false),
    refetch: vi.fn()
  }
})

afterEach(() => {
  while (mountedWrappers.length) {
    mountedWrappers.pop().unmount()
  }
  while (queryClients.length) {
    queryClients.pop().clear()
  }
  vi.clearAllMocks()
})

describe('RelayListenersPage toolbar & boundary states', () => {
  beforeEach(() => {
    route = reactive({ query: { agentId: '1' } })
    routerReplace = vi.fn((target) => {
      if (target?.query) route.query = target.query
    })
    selectedAgentId = '1'
    agentsData = [{ id: 1, name: 'master' }]
    listenersPageData = { items: [], total: 0, page: 1, page_size: 20 }
  })

  it('retains read-only inspection, drops open actions and cached rows when a refresh revokes access', async () => {
    localStorage.setItem('view:relay', 'list')
    const item = { id: 6, agent_id: 1, name: 'restricted.example', enabled: true }
    listenersPageData = { items: [item], total: 1, page: 1, page_size: 20 }
    const wrapper = mountPage()
    await flushPromises()
    const table = () => wrapper.findComponent({ name: 'RelayTable' })
    expect(table().exists()).toBe(true)
    table().vm.$emit('delete', item)
    await flushPromises()
    expect(wrapper.find('.delete-stub').exists()).toBe(true)
    currentActor.value = { permissions: ['resource.read'] }
    await flushPromises()
    expect(table().exists()).toBe(true)
    expect(wrapper.find('.delete-stub').exists()).toBe(false)
    expect(wrapper.find('[data-testid="bulk-stub"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="relay-create"]').exists()).toBe(false)
    listState.error.value = { status: 503 }
    listState.isError.value = true
    await flushPromises()
    expect(table().exists()).toBe(true)
    listState.error.value = { response: { status: 403 } }
    await flushPromises()
    expect(table().exists()).toBe(false)
    expect(wrapper.text()).toContain('已无法访问')
    expect(wrapper.findComponent({ name: 'ListPagination' }).exists()).toBe(false)
  })

  it('keeps the view switch in the list toolbar, defaults to compact rows and maps filter events', async () => {
    localStorage.removeItem('view:relay')
    listenersPageData = {
      items: [{ id: 1, name: 'relay-us', agent_id: 1, enabled: true, listen_host: '0.0.0.0', listen_port: 8443 }],
      total: 1,
      page: 1,
      page_size: 20
    }
    const wrapper = mountPage()
    await flushPromises()

    expect(wrapper.find('.page-header .view-toggle-stub').exists()).toBe(false)
    expect(wrapper.get('.filter-bar-stub .view-toggle-stub').attributes('data-view')).toBe('list')
    expect(wrapper.find('.relay-table-stub').isVisible()).toBe(true)

    const toolbar = wrapper.findComponent({ name: 'InfraListToolbar' })
    expect(toolbar.props('fields').map((field) => field.key)).toEqual(['enabled', 'ownership', 'tags', 'certificate_id', 'sync'])
    toolbar.vm.$emit('update:filter', { key: 'sync', value: 'pending' })
    await flushPromises()
    expect(routerReplace).toHaveBeenLastCalledWith({ query: { agentId: '1', sync: 'pending' } })
    toolbar.vm.$emit('clear-filters')
    await flushPromises()
    expect(routerReplace).toHaveBeenLastCalledWith({ query: { agentId: '1' } })
    localStorage.removeItem('view:relay')
  })

  it('keeps counts in pagination and the header to the title and the create action', async () => {
    listenersPageData = {
      items: [
        { id: 1, name: 'relay-us', agent_id: 1, enabled: true, listen_port: 8443 },
        { id: 2, name: 'relay-eu', agent_id: 1, enabled: true, listen_port: 9443 }
      ],
      total: 27,
      page: 1,
      page_size: 20
    }
    const wrapper = mountPage()
    await flushPromises()

    expect(wrapper.findComponent({ name: 'ListPagination' }).props('total')).toBe(27)
    expect(wrapper.find('[data-testid="info-tip-trigger"]').exists()).toBe(false)
    expect(wrapper.get('.page-header').findAll('button').map((button) => button.text())).toEqual(['新建监听器'])
    expect(wrapper.get('[data-testid="network-center-tab-relays"]').attributes('aria-current')).toBe('page')
    expect(wrapper.get('[data-testid="network-center-tab-egress"]').attributes('aria-current')).toBeUndefined()
  })

  it('makes the node scope a condition that clears to every node', async () => {
    agentsData = [{ id: '1', name: 'master' }, { id: '2', name: 'edge' }]
    route.query = { agentId: '2', enabled: 'true' }
    const wrapper = mountPage()
    await flushPromises()
    const toolbar = wrapper.findComponent({ name: 'InfraListToolbar' })
    expect(toolbar.props('values').agentId).toBe('2')
    expect(toolbar.props('fields')[0].options).toEqual([{ value: '2', label: 'edge' }])
    toolbar.vm.$emit('clear-filters')
    await flushPromises()
    expect(routerReplace).toHaveBeenLastCalledWith({ query: { agentId: '__all__' } })
    expect(lastListOptions.agentFilter.value).toBe('__all__')
    expect(toolbar.props('values').agentId).toBe('')
  })

  it('opens the traffic trend modal and toggles listeners from compact rows', async () => {
    const listener = { id: 1, name: 'relay-us', agent_id: 1, enabled: true, listen_port: 8443, related_services_count: 0 }
    listenersPageData = { items: [listener], total: 1, page: 1, page_size: 20 }
    const wrapper = mountPage()
    await flushPromises()

    const table = wrapper.findComponent({ name: 'RelayTable' })
    table.vm.$emit('traffic-click', listener)
    await flushPromises()
    const trend = wrapper.findComponent({ name: 'TrafficTrendModal' })
    expect(trend.props('visible')).toBe(true)
    expect(trend.props('scopeType')).toBe('relay_listener')
    expect(trend.props('scopeId')).toBe('1')

    let finish
    updateListenerMutate.mockImplementationOnce(() => new Promise(resolve => { finish = resolve }))
    table.vm.$emit('toggle', listener)
    await flushPromises()
    expect(updateListenerMutate).not.toHaveBeenCalled()
    await wrapper.get('.delete-stub__confirm').trigger('click')
    await wrapper.get('.delete-stub__confirm').trigger('click')
    expect(updateListenerMutate).toHaveBeenCalledTimes(1)
    finish()
    await flushPromises()
    expect(updateListenerMutate).toHaveBeenCalledWith({ id: 1, enabled: false, agentId: '1' })
  })

  it('round trips the page and sorting through the URL and resets to the first page on quick filters', async () => {
    route.query = { ...route.query, page: '3', sort: 'listen_port', service_id: '8' }
    listenersPageData = { items: [{ id: 41, name: 'relay-41', enabled: true }], total: 48 }
    const wrapper = mountPage()
    await flushPromises()
    expect(lastListOptions.page.value).toBe(3)
    expect(lastListOptions.filters.value.sort).toBe('listen_port')
    await wrapper.get('[data-testid="relay-quick-sync"]').trigger('click')
    await flushPromises()
    expect(lastListOptions.page.value).toBe(1)
    expect(lastListOptions.filters.value.sync).toBe('pending')
    expect(route.query).toEqual({ service_id: '8', agentId: '1', sort: 'listen_port', sync: 'pending' })
    await wrapper.get('[data-testid="relay-quick-ownership"]').trigger('click')
    await wrapper.get('[data-testid="relay-quick-sync"]').trigger('click')
    await wrapper.get('[data-testid="relay-quick-enabled"]').trigger('click')
    await flushPromises()
    expect(lastListOptions.filters.value).toMatchObject({ ownership: 'managed', sync: undefined })
    expect(lastListOptions.enabledFilter.value).toBe(false)
    wrapper.findComponent({ name: 'ListPagination' }).vm.$emit('update:page', 2)
    await flushPromises()
    expect(route.query.page).toBe('2')
    wrapper.findComponent({ name: 'InfraListShortcuts' }).vm.$emit('update:sort', 'name')
    await flushPromises()
    expect(route.query.page).toBeUndefined()
    expect(lastListOptions.filters.value.sort).toBe('name')
  })

  it('hides old page actions during a page change and recovers an out of range page', async () => {
    route.query = { page: '8' }
    listState.isPlaceholderData.value = true
    listenersPageData = { items: [{ id: 45, name: 'previous', enabled: true }], total: 45 }
    const wrapper = mountPage()
    await flushPromises()
    expect(lastListOptions.page.value).toBe(8)
    expect(wrapper.find('.relay-table-stub').exists()).toBe(false)
    listState.isPlaceholderData.value = false
    await flushPromises()
    expect(lastListOptions.page.value).toBe(3)
    expect(wrapper.find('.relay-table-stub').exists()).toBe(true)
  })

  it('shows ErrorState when the list fails with no data and retries via refetch', async () => {
    listState.isError.value = true
    listState.error.value = new Error('中转列表超时')

    const wrapper = mountPage()
    await flushPromises()

    const error = wrapper.findComponent({ name: 'ErrorState' })
    expect(error.exists()).toBe(true)
    expect(error.text()).toContain('Relay 监听器加载失败')
    expect(error.text()).toContain('中转列表超时')
    expect(wrapper.text()).not.toContain('暂无 Relay 监听器')

    await error.get('button').trigger('click')
    expect(listState.refetch).toHaveBeenCalledTimes(1)
  })

  it('keeps existing items and toasts when a background refresh fails', async () => {
    listenersPageData = {
      items: [{ id: 1, name: 'relay-us', agent_id: 1, enabled: true, listen_host: '0.0.0.0', listen_port: 8443 }],
      total: 1,
      page: 1,
      page_size: 20
    }
    const wrapper = mountPage()
    await flushPromises()

    listState.error.value = new Error('刷新异常')
    listState.isError.value = true
    await flushPromises()

    expect(wrapper.findComponent({ name: 'ErrorState' }).exists()).toBe(false)
    expect(wrapper.find('.relay-table-stub').exists()).toBe(true)
    expect(messageStore.error).toHaveBeenCalledWith(expect.any(Error), '刷新 Relay 监听器列表失败')
  })

  it('distinguishes 0-match filters (with clear action) from a truly empty list', async () => {
    const empty = mountPage()
    await flushPromises()
    expect(empty.text()).toContain('暂无 Relay 监听器')
    expect(empty.find('[data-testid="relay-clear-filters"]').exists()).toBe(false)
    empty.unmount()
    mountedWrappers.pop()

    route.query = { agentId: '1', enabled: 'false', sync: 'pending', search: 'nonexistent' }
    const filtered = mountPage()
    await flushPromises()
    expect(filtered.text()).toContain('没有匹配的 Relay 监听器')
    expect(filtered.text()).toContain('搜索“nonexistent”')
    expect(filtered.text()).toContain('启用状态：停用')
    expect(filtered.text()).toContain('同步状态：待同步')

    await filtered.get('[data-testid="relay-clear-filters"]').trigger('click')
    await flushPromises()
    expect(routerReplace).toHaveBeenLastCalledWith({ query: { agentId: '1' } })
  })
})

describe('RelayCard public endpoint copy', () => {
  let writeText

  beforeEach(() => {
    writeText = vi.fn().mockResolvedValue(undefined)
    Object.defineProperty(window, 'isSecureContext', { value: true, configurable: true })
    Object.defineProperty(navigator, 'clipboard', {
      value: { writeText },
      configurable: true
    })
  })

  it('copies the public endpoint without triggering card edit', async () => {
    const listener = {
      id: 12,
      name: 'hk-relay',
      enabled: true,
      public_host: 'relay.example.com',
      public_port: 8443,
      listen_host: '0.0.0.0',
      listen_port: 8443,
      transport_mode: 'quic'
    }
    const wrapper = mount(RelayCard, {
      props: { listener, agent: { id: 1, name: 'master' } }
    })
    mountedWrappers.push(wrapper)

    expect(wrapper.get('[data-testid="relay-card-transport"]').text()).toBe('QUIC')
    expect(wrapper.get('[data-testid="relay-card-transport"]').attributes('data-transport')).toBe('quic')
    await wrapper.get('[data-testid="relay-copy-endpoint"]').trigger('click')
    await flushPromises()

    expect(writeText).toHaveBeenCalledWith('relay.example.com:8443')
    expect(messageStore.success).toHaveBeenCalledWith('已复制公网入口')
    expect(wrapper.emitted('edit')).toBeUndefined()
  })

  it('falls back to bind_hosts when public_host is unset', async () => {
    const listener = {
      id: 13,
      name: 'jp-relay',
      enabled: true,
      bind_hosts: ['203.0.113.5'],
      listen_port: 9443
    }
    const wrapper = mount(RelayCard, {
      props: { listener, agent: { id: 1, name: 'master' } }
    })
    mountedWrappers.push(wrapper)

    expect(wrapper.get('[data-testid="relay-card-transport"]').text()).toBe('TLS/TCP')
    expect(wrapper.get('[data-testid="relay-card-transport"]').attributes('data-transport')).toBe('tls')
    await wrapper.get('[data-testid="relay-copy-endpoint"]').trigger('click')
    await flushPromises()

    expect(writeText).toHaveBeenCalledWith('203.0.113.5:9443')
  })

  it('hides the copy button when host is missing or placeholder even with a port', () => {
    const listener = {
      id: 14,
      name: 'unbound-relay',
      enabled: true,
      public_host: '',
      bind_hosts: [],
      listen_host: '',
      listen_port: 8443
    }
    const wrapper = mount(RelayCard, {
      props: { listener, agent: { id: 1, name: 'master' } }
    })
    mountedWrappers.push(wrapper)

    expect(wrapper.find('[data-testid="relay-copy-endpoint"]').exists()).toBe(false)
  })
})

describe('RelayListenersPage single root and dirty guard', () => {
  beforeEach(() => {
    route = reactive({ query: { agentId: '1' } })
    routerReplace = vi.fn((target) => {
      if (target?.query) route.query = target.query
    })
    selectedAgentId = '1'
    agentsData = [{ id: 1, name: 'master' }]
    listenersPageData = { items: [], total: 0, page: 1, page_size: 20 }
  })

  it('uses a single root element and prompts ConfirmDialog when closing a dirty RelayListenerForm', async () => {
    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    queryClients.push(queryClient)
    const wrapper = mount(RelayListenersPage, {
      attachTo: document.body,
      global: {
        plugins: [[VueQueryPlugin, { queryClient }]],
        stubs: {
          RouterLink: { props: ['to'], template: '<a><slot /></a>' },
          OperationStatusList: true,
          InfraListToolbar: true,
          SkeletonList: true,
          ListPagination: true,
          TrafficTrendModal: true,
          NodePickDialog: true,
          DeleteConfirmDialog: true,
          RelayCard: true,
          RelayTable: true,
          RelayListenerForm: {
            name: 'RelayListenerForm',
            props: ['initialData', 'agentId'],
            emits: ['dirty-change', 'success', 'cancel'],
            template: '<div class="relay-form-stub"><button type="button" data-test="stub-cancel" @click="$emit(\'cancel\')">cancel</button></div>'
          }
        }
      }
    })
    mountedWrappers.push(wrapper)
    await flushPromises()

    expect(wrapper.element.nodeType).toBe(Node.ELEMENT_NODE)
    expect(wrapper.element.classList.contains('relay-page')).toBe(true)

    // Clean closes immediately
    await wrapper.get('button[aria-label="新建监听器"]').trigger('click')
    await flushPromises()
    expect(document.body.querySelector('.relay-form-stub')).not.toBeNull()
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }))
    await flushPromises()
    expect(document.body.querySelector('.relay-form-stub')).toBeNull()

    // Dirty prompts ConfirmDialog
    await wrapper.get('button[aria-label="新建监听器"]').trigger('click')
    await flushPromises()
    wrapper.findComponent({ name: 'RelayListenerForm' }).vm.$emit('dirty-change', true)
    await flushPromises()

    document.body.querySelector('[data-test="stub-cancel"]').click()
    await flushPromises()
    expect(document.body.querySelector('[data-test="relay-unsaved-confirm"]')).not.toBeNull()
    expect(document.body.querySelector('.relay-form-stub')).not.toBeNull()

    document.body.querySelector('[data-test="confirm-dialog-confirm"]').click()
    await flushPromises()
    expect(document.body.querySelector('.relay-form-stub')).toBeNull()
  })
})

describe('RelayListenersPage bulk actions', () => {
  beforeEach(() => {
    apiUpdateRelayListener = vi.fn().mockResolvedValue({ ok: true })
    apiDeleteRelayListener = vi.fn().mockResolvedValue({ ok: true })
    selectedAgentId = 'edge-1'
    route.query = { agentId: 'edge-1' }
    agentsData = [{ id: 'edge-1', name: 'Edge 1' }]
    listenersPageData = {
      items: [
        { id: 11, agent_id: 'edge-1', name: 'Relay A', enabled: true, listen_port: 8443, related_services_count: 0 },
        { id: 12, agent_id: 'edge-1', name: 'Relay B', enabled: false, listen_port: 9443, related_services_count: 0 }
      ],
      total: 2,
      page: 1,
      page_size: 20
    }
  })

  it('supports bulk disable and reports partial failure while keeping failed listeners selected', async () => {
    listenersPageData.items[1].enabled = true
    apiUpdateRelayListener
      .mockResolvedValueOnce({ ok: true })
      .mockRejectedValueOnce(new Error('端口冲突'))

    const wrapper = mountPage()
    await flushPromises()

    await wrapper.get('[data-testid="bulk-stub"]').trigger('click')
    await wrapper.get('[data-bulk-action="select-all"]').trigger('click')
    expect(wrapper.get('.bulk-action-bar').text()).toContain('已选 2 项')

    await wrapper.get('[data-bulk-action="disable"]').trigger('click')
    expect(apiUpdateRelayListener).not.toHaveBeenCalled()
    await wrapper.get('.delete-stub__confirm').trigger('click')
    await flushPromises()

    expect(apiUpdateRelayListener).toHaveBeenCalledTimes(2)
    expect(apiUpdateRelayListener).toHaveBeenCalledWith('edge-1', 11, { enabled: false })
    expect(apiUpdateRelayListener).toHaveBeenCalledWith('edge-1', 12, { enabled: false })
    expect(messageStore.error).toHaveBeenCalledWith(
      expect.stringContaining('已禁用 1 项，失败 1 项：端口冲突'),
      '批量禁用未全部成功'
    )
    expect(wrapper.get('.bulk-action-bar').text()).toContain('已选 1 项')
    await wrapper.get('.delete-stub__confirm').trigger('click')
    await flushPromises()
    expect(apiUpdateRelayListener.mock.calls.map(([, id]) => id)).toEqual([11, 12, 12])
  })

  it('supports bulk enable and bulk delete with confirmation and partial failure', async () => {
    apiDeleteRelayListener
      .mockResolvedValueOnce({ ok: true })
      .mockRejectedValueOnce(new Error('监听器已被引用'))

    const wrapper = mountPage()
    await flushPromises()

    await wrapper.get('[data-testid="bulk-stub"]').trigger('click')
    await wrapper.get('[data-bulk-action="select-all"]').trigger('click')
    await wrapper.get('[data-bulk-action="enable"]').trigger('click')
    expect(apiUpdateRelayListener).not.toHaveBeenCalled()
    await wrapper.get('.delete-stub__confirm').trigger('click')
    await flushPromises()
    expect(apiUpdateRelayListener).toHaveBeenCalledTimes(1)
    expect(apiUpdateRelayListener).toHaveBeenCalledWith('edge-1', 12, { enabled: true })
    expect(messageStore.success).toHaveBeenCalledWith('已启用 1 项')

    await wrapper.get('[data-bulk-action="select-all"]').trigger('click')
    await wrapper.get('[data-bulk-action="delete"]').trigger('click')
    await wrapper.get('.delete-stub__confirm').trigger('click')
    await flushPromises()

    expect(apiDeleteRelayListener).toHaveBeenCalledTimes(2)
    expect(wrapper.get('.delete-stub__error').text()).toContain('已删除 1 项，失败 1 项：监听器已被引用')
    expect(wrapper.get('.bulk-action-bar').text()).toContain('已选 1 项')
    await wrapper.get('.delete-stub__confirm').trigger('click')
    await flushPromises()
    expect(apiDeleteRelayListener.mock.calls.map(([, id]) => id)).toEqual([11, 12, 12])
  })
})

describe('Relay listener managed ownership and service references', () => {
  beforeEach(() => {
    route = reactive({ query: { agentId: 'local' } })
    routerReplace = vi.fn((target) => {
      if (target?.query) route.query = target.query
    })
    selectedAgentId = 'local'
    agentsData = [{ id: 'local', name: 'Local Agent' }]
    deleteListenerMutateAsync = vi.fn()
    listenersPageData = {
      items: [
        { id: 1, agent_id: 'local', name: 'relay-managed', enabled: true, listen_port: 7443, public_host: 'r1.example.com', public_port: 7443, managed_by_service_id: 21 },
        { id: 2, agent_id: 'local', name: 'relay-manual', related_services_count: 0, enabled: true, listen_port: 8443, public_host: 'r2.example.com', public_port: 8443 }
      ],
      total: 2,
      page: 1,
      page_size: 20
    }
  })

  it('loads no service list for references and sends the ownership filter to the server', async () => {
    const wrapper = mountPage()
    await flushPromises()

    expect(wrapper.findAll('.relay-card-stub')).toHaveLength(0)
    await wrapper.findComponent({ name: 'InfraListToolbar' }).vm.$emit('update:view', 'card')
    await flushPromises()
    expect(wrapper.find('.relay-table-stub').exists()).toBe(false)
    expect(wrapper.findAll('.relay-card-stub')).toHaveLength(2)
    wrapper.findComponent({ name: 'InfraListToolbar' }).vm.$emit('update:view', 'list')
    await flushPromises()
    expect(lastListOptions.filters.value.ownership).toBeUndefined()

    route.query = { agentId: 'local', ownership: 'managed' }
    await flushPromises()
    expect(lastListOptions.filters.value).toMatchObject({ ownership: 'managed' })
  })

  it('loads the tag facet only after the Filters panel opens, with every filter except tags', async () => {
    const api = await import('../api')
    api.fetchRelayListenersPage.mockResolvedValueOnce({ items: [], total: 7, page: 1, page_size: 1, facets: { tags: { edge: 3, hk: 5 } } })
    route.query = { agentId: 'local', tags: 'jp', ownership: 'managed', enabled: 'true' }
    const wrapper = mountPage()
    await flushPromises()
    expect(api.fetchRelayListenersPage).not.toHaveBeenCalled()
    expect(api.fetchCertificatesPage).not.toHaveBeenCalled()

    const toolbar = wrapper.findComponent({ name: 'InfraListToolbar' })
    toolbar.vm.$emit('filters-open')
    await flushPromises()
    expect(api.fetchRelayListenersPage).toHaveBeenCalledTimes(1)
    const params = api.fetchRelayListenersPage.mock.calls[0][0]
    expect(params).toMatchObject({ agentId: 'local', page: 1, pageSize: 1, enabled: true, ownership: 'managed', facets: ['tags'] })
    expect(params.tags).toBeUndefined()
    // Every faceted tag, plus the selected one the facet does not list.
    const tagField = toolbar.props('fields').find((field) => field.key === 'tags')
    expect(tagField.options.map((option) => option.value)).toEqual(['edge', 'hk', 'jp'])
    // The certificate filter is a picker that loads nothing until opened.
    const certField = toolbar.props('fields').find((field) => field.key === 'certificate_id')
    expect(certField.type).toBe('component')
    expect(certField.component.name || certField.component.__name).toBe('CertificatePicker')
    expect(certField.props).toMatchObject({ agentId: 'local' })
    expect(api.fetchCertificatesPage).not.toHaveBeenCalled()
  })

  it('labels the active certificate filter from an exact id lookup', async () => {
    const api = await import('../api')
    const { setAuthToken, clearAuthToken } = await import('../api/authState')
    setAuthToken('relay-page-test-token')
    try {
      api.fetchCertificatesPage.mockResolvedValueOnce({ items: [{ id: 3, domain: 'relay.example.com' }], total: 1, page: 1, page_size: 1 })
      route.query = { agentId: 'local', cert: '3' }
      const wrapper = mountPage()
      await flushPromises()

      expect(api.fetchCertificatesPage).toHaveBeenCalledTimes(1)
      expect(api.fetchCertificatesPage).toHaveBeenCalledWith({ q: '#id=3', page: 1, pageSize: 1 })
      expect(lastListOptions.filters.value).toMatchObject({ certificateId: '3' })
      const certField = wrapper.findComponent({ name: 'InfraListToolbar' }).props('fields').find((field) => field.key === 'certificate_id')
      expect(certField.options).toEqual([{ value: '3', label: '#3 relay.example.com' }])
    } finally {
      clearAuthToken()
    }
  })

  it('shows the managed owner from the listener without loading services', () => {
    const card = mount(RelayCard, {
      props: { listener: listenersPageData.items[0], agent: { id: 'local', name: 'Local' } },
      global: { stubs: { RouterLink: { props: ['to'], template: '<a><slot /></a>' } } }
    })
    mountedWrappers.push(card)
    expect(card.get('[data-testid="relay-managed-badge"]').text()).toContain('服务 #21')
    const manual = mount(RelayCard, {
      props: { listener: listenersPageData.items[1], agent: { id: 'local', name: 'Local' } },
      global: { stubs: { RouterLink: { props: ['to'], template: '<a><slot /></a>' } } }
    })
    mountedWrappers.push(manual)
    // Referencing services load on demand.
    expect(manual.get('[data-testid="lazy-service-refs-toggle"]').text()).toContain('关联服务')
  })

  it('displays referencing services inline when delete is rejected with resource_in_use', async () => {
    deleteListenerMutateAsync.mockRejectedValue({
      response: {
        data: {
          code: 'resource_in_use',
          message: '监听器正被服务使用',
          services: [{ id: 21, name: 'Jellyfin Portal', kind: 'web', entry_agent_id: 'edge-1' }]
        }
      }
    })

    const wrapper = mountPage()
    await flushPromises()

    const table = wrapper.findComponent({ name: 'RelayTable' })
    table.vm.$emit('delete', listenersPageData.items[0])
    await flushPromises()
    expect(wrapper.find('.delete-stub__confirm').exists()).toBe(false)
    table.vm.$emit('delete', listenersPageData.items[1])
    await flushPromises()
    await wrapper.get('.delete-stub__confirm').trigger('click')
    await flushPromises()

    expect(wrapper.get('.delete-stub__error').text()).toContain('监听器正被服务使用')
    expect(wrapper.get('.delete-stub__error').text()).toContain('Jellyfin Portal')
  })

  it('renders managed badge and linked services on RelayCard and RelayTable', () => {
    const listener = {
      id: 1,
      agent_id: 'local',
      name: 'relay-managed',
      enabled: true,
      listen_port: 7443,
      public_host: 'r1.example.com',
      public_port: 7443,
      transport_mode: 'tls_tcp',
      tls_mode: 'pin_and_ca'
    }
    const managedBy = { id: 21, name: 'Jellyfin Portal', kind: 'web' }
    const referencedBy = [managedBy, { id: 22, name: 'Minecraft TCP', kind: 'port' }]

    const card = mount(RelayCard, {
      props: { listener, agent: { id: 'local', name: 'Local' }, managedBy, referencedBy }
    })
    mountedWrappers.push(card)
    expect(card.get('[data-testid="relay-managed-badge"]').text()).toContain('由服务 Jellyfin Portal 自动管理')
    expect(card.get('[data-testid="relay-service-refs"]').text()).toContain('Jellyfin Portal')
    expect(card.get('[data-testid="relay-service-refs"]').text()).toContain('Minecraft TCP')

    const table = mount(RelayTable, {
      props: {
        listeners: [listener],
        agent: { id: 'local', name: 'Local' },
        serviceLinksByListener: { 1: { managedBy, referencedBy } }
      }
    })
    mountedWrappers.push(table)
    expect(table.get('[data-testid="relay-table-managed-badge"]').text()).toContain('Jellyfin Portal')
    expect(table.text()).toContain('Minecraft TCP')
  })
})

// BaseActionMenu (design-system component) carries a zh trigger title that the
// runtime phrase dictionary translates; stub it so these checks cover this area's strings.
const actionMenuStub = { name: 'BaseActionMenu', props: ['items'], template: '<button type="button" aria-label="More actions" />' }

describe('Relay listeners en-US zero-leak rendering', () => {
  useEnglishLocale()

  it('renders RelayListenersPage, RelayCard, and RelayTable in en-US with zero Chinese leaks', async () => {
    route = reactive({ query: { agentId: 'local' } })
    routerReplace = vi.fn()
    selectedAgentId = 'local'
    agentsData = [{ id: 'local', name: 'Local Agent' }]
    const listener = {
      id: 1,
      agent_id: 'local',
      name: 'relay-managed',
      enabled: true,
      listen_port: 7443,
      public_host: 'r1.example.com',
      public_port: 7443,
      transport_mode: 'quic',
      tls_mode: 'pin_and_ca',
      trust_mode_source: 'auto',
      certificate_id: 3,
      tags: ['relay']
    }
    listenersPageData = { items: [listener], total: 1, page: 1, page_size: 20 }

    const card = mount(RelayCard, {
      props: {
        listener,
        agent: { id: 'local', name: 'Local Agent' },
        managedBy: { id: 21, name: 'Jellyfin Portal', kind: 'web' },
        referencedBy: [{ id: 21, name: 'Jellyfin Portal', kind: 'web' }]
      }
    })
    mountedWrappers.push(card)
    expect(card.text()).toContain('Auto-managed by Jellyfin Portal')
    expect(collectLeakedChinese(card.element)).toEqual([])

    const table = mount(RelayTable, {
      global: { stubs: { BaseActionMenu: actionMenuStub } },
      props: {
        listeners: [listener],
        agent: { id: 'local', name: 'Local Agent' },
        serviceLinksByListener: {
          1: {
            managedBy: { id: 21, name: 'Jellyfin Portal', kind: 'web' },
            referencedBy: [{ id: 21, name: 'Jellyfin Portal', kind: 'web' }]
          }
        }
      }
    })
    mountedWrappers.push(table)
    expect(table.text()).toContain('Auto-managed by Jellyfin Portal')
    expect(table.text()).toContain('Auto Trust')
    expect(collectLeakedChinese(table.element)).toEqual([])

    const page = mountPage()
    await flushPromises()
    expect(collectLeakedChinese(page.element)).toEqual([])
  })
})

describe('RelayTable compact rows', () => {
  const listeners = [
    { id: 1, agent_id: 'local', name: 'relay-a', enabled: true, public_host: 'r1.example.com', public_port: 7443, transport_mode: 'quic', tags: ['a', 'b', 'c'] },
    { id: 2, agent_id: 'local', name: 'relay-b', enabled: false, bind_hosts: ['10.0.0.2'], listen_port: 8443, transport_mode: 'tls_tcp' }
  ]

  it('shows endpoint, transport, status and emits row actions', async () => {
    const wrapper = mount(RelayTable, {
      props: { listeners, agent: { id: 'local', name: 'Local' } },
      global: { stubs: { RouterLink: { props: ['to'], template: '<a><slot /></a>' } } }
    })
    mountedWrappers.push(wrapper)

    const rows = wrapper.findAll('[data-testid="relay-row"]')
    expect(rows).toHaveLength(2)
    expect(rows[0].text()).toContain('r1.example.com:7443')
    expect(rows[0].text()).toContain('QUIC')
    expect(rows[0].get('[data-testid="relay-row-transport"]').attributes('data-transport')).toBe('quic')
    expect(rows[0].text()).toContain('+1')
    expect(rows[1].text()).toContain('10.0.0.2:8443')
    expect(rows[1].text()).toContain('TLS/TCP')
    expect(rows[1].get('[data-testid="relay-row-transport"]').attributes('data-transport')).toBe('tls')
    expect(rows[1].get('.relay-list__state').text()).toBe('停用')

    await rows[0].get('[data-testid="relay-row-toggle"] [role="switch"]').trigger('click')
    expect(wrapper.emitted('toggle')[0][0]).toMatchObject({ id: 1 })
    expect(rows[0].get('[data-testid="resource-row-actions"]').findAll('button')).toHaveLength(1)
    expect(rows[0].get('.relay-list__state').text()).toBe('启用')
    wrapper.findAllComponents({ name: 'BaseActionMenu' })[1].vm.$emit('select', { id: 'delete' })
    expect(wrapper.emitted('delete')[0][0]).toMatchObject({ id: 2 })
    await rows[1].trigger('click')
    expect(wrapper.emitted('edit')[0][0]).toMatchObject({ id: 2 })
  })

  it('exposes a single endpoint, trust details and clickable tags without opening the editor', async () => {
    const wrapper = mount(RelayTable, {
      props: { listeners, agent: null },
      global: { stubs: { RouterLink: { props: ['to'], template: '<a><slot /></a>' } } }
    })
    mountedWrappers.push(wrapper)
    const endpoints = wrapper.findAll('[data-testid="relay-row-endpoint"]')
    expect(endpoints).toHaveLength(2)
    expect(endpoints[0].text()).toContain('r1.example.com:7443')
    expect(endpoints[1].text()).toContain('10.0.0.2:8443')
    const details = wrapper.get('[data-testid="relay-row-details"]')
    expect(details.element.style.display).toBe('none')
    await wrapper.get('[data-testid="row-details-toggle"]').trigger('click')
    expect(details.element.style.display).toBe('')
    expect(details.text()).toContain('兼容')
    expect(details.text()).toContain('QUIC')
    await wrapper.get('[data-testid="resource-tags-more"]').trigger('click')
    await wrapper.findAll('[data-testid="resource-tag"]').at(-1).trigger('click')
    expect(wrapper.emitted('select-tag')).toEqual([['c']])
    expect(wrapper.emitted('edit')).toBeUndefined()
  })

  it('folds traffic, edit and delete into the row menu while keeping the switch', async () => {
    const wrapper = mount(RelayTable, {
      props: { listeners, agent: null },
      global: { stubs: { RouterLink: { props: ['to'], template: '<a><slot /></a>' } } }
    })
    mountedWrappers.push(wrapper)

    const menu = wrapper.findAllComponents({ name: 'BaseActionMenu' })[0]
    expect(menu.props('items').map((item) => item.id)).toEqual(['traffic', 'edit', 'delete'])
    menu.vm.$emit('select', { id: 'traffic' })
    expect(wrapper.emitted('traffic-click')[0][0]).toMatchObject({ id: 1 })
  })

  it('selects rows in bulk mode and disables row actions', async () => {
    const wrapper = mount(RelayTable, {
      props: { listeners, agent: null, selectable: true, selectedKeys: ['local:2'] },
      global: { stubs: { RouterLink: { props: ['to'], template: '<a><slot /></a>' } } }
    })
    mountedWrappers.push(wrapper)

    const rows = wrapper.findAll('[data-testid="relay-row"]')
    expect(rows[1].get('[data-testid="resource-row-select"]').element.checked).toBe(true)
    expect(rows[0].find('[data-testid="relay-row-menu"]').exists()).toBe(false)
    await rows[0].trigger('click')
    expect(wrapper.emitted('select')[0][0]).toMatchObject({ id: 1 })
    expect(wrapper.emitted('edit')).toBeUndefined()
  })


})
