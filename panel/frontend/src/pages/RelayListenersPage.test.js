import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { reactive, ref } from 'vue'
import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import RelayListenersPage from './RelayListenersPage.vue'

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

vi.mock('../hooks/useRelayListeners', () => ({
  useRelayListenersList: () => ({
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
})

// BaseActionMenu (design-system component) carries a zh trigger title that the
