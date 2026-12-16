import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { reactive, ref } from 'vue'
import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import RelayListenersPage from './RelayListenersPage.vue'
import RelayCard from '../components/relay/RelayCard.vue'
import { messageStore } from '../stores/messages'

let route
let routerReplace
let selectedAgentId
let agentsData
let listenersPageData
let apiUpdateRelayListener
let apiDeleteRelayListener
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

vi.mock('../hooks/useAgents', () => ({
  useAgents: () => ({ data: { value: agentsData } })
}))

vi.mock('../hooks/useRelayListeners', () => ({
  useRelayListenersList: () => ({
    data: { value: listenersPageData },
    isLoading: listState.isLoading,
    isError: listState.isError,
    error: listState.error,
    isFetching: listState.isFetching,
    refetch: listState.refetch
  }),
  useDeleteRelayListener: () => ({
    mutateAsync: vi.fn(),
    isPending: ref(false)
  }),
  useUpdateRelayListener: () => ({ mutate: vi.fn() })
}))

vi.mock('../hooks/useTrafficSummaryForResources', () => ({
  useTrafficSummaryForResources: () => ({ nodeTotalFor: () => 0, trafficFor: () => null })
}))

vi.mock('../api', () => ({
  fetchRelayListeners: vi.fn().mockResolvedValue([]),
  fetchAllAgentsRelayListeners: vi.fn().mockResolvedValue([]),
  fetchCertificates: vi.fn().mockResolvedValue([]),
  fetchAllAgentsCertificates: vi.fn().mockResolvedValue([]),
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
        ResourceListFilterBar: {
          name: 'ResourceListFilterBar',
          props: ['agentId', 'agentBaseline', 'agents', 'q', 'searchPlaceholder', 'filterFields', 'filterValues'],
          template: '<div class="filter-bar-stub"><div class="filter-bar-stub__trailing"><slot name="trailing" /></div></div>'
        },
        SkeletonList: true,
        ViewToggle: {
          name: 'ViewToggle',
          props: ['view'],
          template: '<div class="view-toggle-stub" />'
        },
        ListPagination: true,
        IdCandidateModal: true,
        TrafficTrendModal: true,
        CreateAgentPicker: true,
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
          props: ['listener', 'agent', 'traffic', 'agentNodeTotal', 'selectable', 'selected'],
          emits: ['select'],
          template: '<div class="relay-card-stub" @click="selectable && $emit(\'select\', listener)">{{ listener.name }}</div>'
        },
        RelayTable: {
          name: 'RelayTable',
          props: ['listeners', 'agent', 'selectable', 'selectedKeys', 'allSelected', 'indeterminate'],
          emits: ['select', 'select-all'],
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

  it('places ViewToggle inside ResourceListFilterBar #trailing instead of header actions', async () => {
    listenersPageData = {
      items: [{ id: 1, name: 'relay-us', agent_id: 1, enabled: true, listen_host: '0.0.0.0', listen_port: 8443 }],
      total: 1,
      page: 1,
      page_size: 20
    }
    const wrapper = mountPage()
    await flushPromises()

    expect(wrapper.find('.relay-page__header-right .view-toggle-stub').exists()).toBe(false)
    expect(wrapper.find('.filter-bar-stub__trailing .view-toggle-stub').exists()).toBe(true)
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
    expect(wrapper.find('.relay-card-stub').exists()).toBe(true)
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
          ResourceListFilterBar: true,
          SkeletonList: true,
          ViewToggle: true,
          ListPagination: true,
          IdCandidateModal: true,
          TrafficTrendModal: true,
          CreateAgentPicker: true,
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
        { id: 11, agent_id: 'edge-1', name: 'Relay A', enabled: true, listen_port: 8443 },
        { id: 12, agent_id: 'edge-1', name: 'Relay B', enabled: false, listen_port: 9443 }
      ],
      total: 2,
      page: 1,
      page_size: 20
    }
  })

  it('supports bulk disable and reports partial failure while keeping failed listeners selected', async () => {
    apiUpdateRelayListener
      .mockResolvedValueOnce({ ok: true })
      .mockRejectedValueOnce(new Error('端口冲突'))

    const wrapper = mountPage()
    await flushPromises()

    await wrapper.get('[data-testid="relay-bulk-toggle"]').trigger('click')
    await wrapper.get('[data-bulk-action="select-all"]').trigger('click')
    expect(wrapper.get('.bulk-action-bar').text()).toContain('已选 2 项')

    await wrapper.get('[data-bulk-action="disable"]').trigger('click')
    await flushPromises()

    expect(apiUpdateRelayListener).toHaveBeenCalledTimes(2)
    expect(apiUpdateRelayListener).toHaveBeenCalledWith('edge-1', 11, { enabled: false })
    expect(apiUpdateRelayListener).toHaveBeenCalledWith('edge-1', 12, { enabled: false })
    expect(messageStore.error).toHaveBeenCalledWith(
      expect.stringContaining('已禁用 1 项，失败 1 项：端口冲突'),
      '批量禁用未全部成功'
    )
    expect(wrapper.get('.bulk-action-bar').text()).toContain('已选 1 项')
  })

  it('supports bulk enable and bulk delete with confirmation and partial failure', async () => {
    apiDeleteRelayListener
      .mockResolvedValueOnce({ ok: true })
      .mockRejectedValueOnce(new Error('监听器已被引用'))

    const wrapper = mountPage()
    await flushPromises()

    await wrapper.get('[data-testid="relay-bulk-toggle"]').trigger('click')
    await wrapper.get('[data-bulk-action="select-all"]').trigger('click')
    await wrapper.get('[data-bulk-action="enable"]').trigger('click')
    await flushPromises()
    expect(apiUpdateRelayListener).toHaveBeenCalledWith('edge-1', 11, { enabled: true })
    expect(apiUpdateRelayListener).toHaveBeenCalledWith('edge-1', 12, { enabled: true })
    expect(messageStore.success).toHaveBeenCalledWith('已启用 2 项')

    await wrapper.get('[data-bulk-action="select-all"]').trigger('click')
    await wrapper.get('[data-bulk-action="delete"]').trigger('click')
    await wrapper.get('.delete-stub__confirm').trigger('click')
    await flushPromises()

    expect(apiDeleteRelayListener).toHaveBeenCalledTimes(2)
    expect(wrapper.get('.delete-stub__error').text()).toContain('已删除 1 项，失败 1 项：监听器已被引用')
    expect(wrapper.get('.bulk-action-bar').text()).toContain('已选 1 项')
  })
})
