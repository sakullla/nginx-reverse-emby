import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { reactive, ref } from 'vue'
import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import CertsPage from './CertsPage.vue'
import { messageStore } from '../stores/messages'

let route
let routerReplace
const routerPush = vi.fn()
let selectedAgentId
let agentsData
let certsPageData
let deleteMutateAsync
let apiDeleteCertificate
let apiIssueCertificate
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
  useRouter: () => ({ replace: routerReplace, push: routerPush }),
  RouterLink: { props: ['to'], template: '<a><slot /></a>' }
}))

vi.mock('../context/AgentContext', () => ({
  useAgent: () => ({
    selectedAgentId: { value: selectedAgentId },
    systemInfo: { value: null }
  })
}))

// Node scope without /agents: a stand-in over agentsData.
vi.mock('../components/certs/useInfraNodeScope.js', async () => {
  const { createInfraNodeScopeStub } = await import('../test/infraNodeScopeStub.js')
  return { useInfraNodeScope: createInfraNodeScopeStub(() => agentsData) }
})

vi.mock('../hooks/useCertificates', () => ({
  useCertificatesList: () => ({
    data: { value: certsPageData },
    isLoading: listState.isLoading,
    isPlaceholderData: listState.isPlaceholderData,
    isError: listState.isError,
    error: listState.error,
    isFetching: listState.isFetching,
    refetch: listState.refetch
  }),
  useDeleteCertificate: () => ({
    mutateAsync: deleteMutateAsync,
    isPending: ref(false)
  }),
  useIssueCertificate: () => ({ mutate: vi.fn() })
}))

vi.mock('../api', () => ({
  fetchCertificatesPage: vi.fn().mockResolvedValue({ items: [], total: 0, page: 1, page_size: 100 }),
  deleteCertificate: (...args) => apiDeleteCertificate(...args),
  issueCertificate: (...args) => apiIssueCertificate(...args)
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
  const wrapper = mount(CertsPage, {
    global: {
      plugins: [[VueQueryPlugin, { queryClient }]],
      stubs: {
        RouterLink: { props: ['to'], template: '<a><slot /></a>' },
        CertificateCenterChrome: { template: '<header class="cert-chrome-stub"><slot name="actions" /></header>' },
        OperationStatusList: true,
        InfraListToolbar: {
          name: 'InfraListToolbar',
          props: ['search', 'searchPlaceholder', 'fields', 'values', 'canBulk', 'bulkMode', 'busy', 'showViewToggle', 'view'],
          emits: ['update:search', 'update:filter', 'update:view', 'toggle-bulk', 'clear-filters', 'filters-open'],
          template: '<div class="filter-bar-stub"><button v-if="canBulk" data-testid="bulk-stub" @click="$emit(\'toggle-bulk\')" /><div v-if="showViewToggle" class="view-toggle-stub" :data-view="view" /></div>'
        },
        SkeletonList: true,
        ListPagination: true,
        NodePickDialog: true,
        BaseModal: true,
        CertificateForm: true,
        CertCard: {
          name: 'CertCard',
          props: ['cert', 'agent', 'selectable', 'selected'],
          emits: ['delete', 'select'],
          template: '<div class="cert-card-stub" :data-selected="selected ? \'true\' : \'false\'" @click="selectable && $emit(\'select\', cert)">{{ cert.domain }}</div>'
        },
        CertTable: {
          name: 'CertTable',
          props: ['certificates', 'agent', 'selectable', 'selectedKeys', 'allSelected', 'indeterminate'],
          emits: ['delete', 'select', 'select-all'],
          template: '<div class="cert-table-stub" />'
        },
        DeleteConfirmDialog: {
          name: 'DeleteConfirmDialog',
          props: ['show', 'title', 'message', 'name', 'confirmText', 'loading', 'error'],
          emits: ['confirm', 'cancel'],
          template: `<div v-if="show" class="delete-stub">
            <slot />
            <slot name="details" />
            <span class="delete-stub__error">{{ error }}</span>
            <button class="delete-stub__confirm" @click="$emit('confirm')">confirm</button>
          </div>`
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

describe('CertsPage toolbar & boundary states', () => {
  beforeEach(() => {
    route = reactive({ query: { agentId: '1' } })
    routerReplace = vi.fn((target) => {
      if (target?.query) route.query = target.query
    })
    selectedAgentId = '1'
    agentsData = [{ id: 1, name: 'master' }]
    certsPageData = { items: [], total: 0, page: 1, page_size: 20 }
    deleteMutateAsync = vi.fn()
  })

  it('retains read-only inspection, drops open actions and cached rows when a refresh revokes access', async () => {
    localStorage.setItem('view:certs', 'list')
    const item = { id: 6, agent_id: 1, domain: 'restricted.example', enabled: true, status: 'active' }
    certsPageData = { items: [item], total: 1, page: 1, page_size: 20 }
    const wrapper = mountPage()
    await flushPromises()
    const table = () => wrapper.findComponent({ name: 'CertTable' })
    expect(table().exists()).toBe(true)
    table().vm.$emit('delete', item)
    await flushPromises()
    expect(wrapper.find('.delete-stub').exists()).toBe(true)
    currentActor.value = { permissions: ['resource.read'] }
    await flushPromises()
    expect(table().exists()).toBe(true)
    expect(wrapper.find('.delete-stub').exists()).toBe(false)
    expect(wrapper.find('[data-testid="bulk-stub"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="certs-create"]').exists()).toBe(false)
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
})

describe('CertsPage bulk actions', () => {
  beforeEach(() => {
    apiDeleteCertificate = vi.fn().mockResolvedValue({ ok: true })
    apiIssueCertificate = vi.fn().mockResolvedValue({ ok: true })
    selectedAgentId = 'edge-1'
    route.query = { agentId: 'edge-1' }
    agentsData = [{ id: 'edge-1', name: 'Edge 1' }]
    certsPageData = {
      items: [
        { id: 101, agent_id: 'edge-1', domain: 'a.example.com', enabled: true, status: 'active' },
        { id: 102, agent_id: 'edge-1', domain: 'b.example.com', enabled: true, status: 'error' }
      ],
      total: 2,
      page: 1,
      page_size: 20
    }
  })

  it('supports bulk issue/renew and reports partial failure while keeping failed items selected', async () => {
    apiIssueCertificate
      .mockResolvedValueOnce({ ok: true })
      .mockRejectedValueOnce(new Error('ACME DNS 未就绪'))

    const wrapper = mountPage()
    await flushPromises()

    await wrapper.get('[data-testid="bulk-stub"]').trigger('click')
    await wrapper.get('[data-bulk-action="select-all"]').trigger('click')
    expect(wrapper.get('.bulk-action-bar').text()).toContain('已选 2 项')

    await wrapper.get('[data-bulk-action="issue"]').trigger('click')
    await flushPromises()

    expect(apiIssueCertificate).toHaveBeenCalledTimes(2)
    expect(apiIssueCertificate).toHaveBeenCalledWith('edge-1', 101)
    expect(apiIssueCertificate).toHaveBeenCalledWith('edge-1', 102)
    expect(messageStore.error).toHaveBeenCalledWith(
      expect.stringContaining('已提交签发 1 项，失败 1 项：ACME DNS 未就绪'),
      '批量签发/续期未全部成功'
    )
    expect(wrapper.get('.bulk-action-bar').text()).toContain('已选 1 项')
  })
})

// BaseActionMenu (design-system component) carries a zh trigger title that the
