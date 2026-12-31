import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { reactive, ref } from 'vue'
import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import CertsPage from './CertsPage.vue'
import CertCard from '../components/certs/CertCard.vue'
import CertTable from '../components/certs/CertTable.vue'
import CertificateCenterChrome from '../components/certs/CertificateCenterChrome.vue'
import { messageStore } from '../stores/messages'
import { collectLeakedChinese, useEnglishLocale } from '../test/zeroLeak'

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

let lastListOptions
vi.mock('../hooks/useCertificates', () => ({
  useCertificatesList: (options) => (lastListOptions = options, {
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

describe('CertsPage delete contract', () => {
  afterEach(() => localStorage.removeItem('view:certs'))
  beforeEach(() => {
    localStorage.setItem('view:certs', 'card')
    route = reactive({ query: { agentId: '1' } })
    routerReplace = vi.fn()
    selectedAgentId = '1'
    agentsData = [{ id: 1, name: 'master' }]
    certsPageData = { items: [], total: 0, page: 1, page_size: 20 }
    deleteMutateAsync = vi.fn()
  })

  it('keeps the confirm dialog open with the failure reason when delete fails', async () => {
    const cert = { id: 9, domain: 'a.example.com', agent_id: 1, enabled: true, status: 'active' }
    certsPageData = { items: [cert], total: 1, page: 1, page_size: 20 }
    deleteMutateAsync.mockRejectedValue(new Error('证书被规则引用，无法删除'))

    const wrapper = mountPage()
    await flushPromises()

    wrapper.findComponent({ name: 'CertCard' }).vm.$emit('delete', cert)
    await flushPromises()

    const dialog = wrapper.findComponent({ name: 'DeleteConfirmDialog' })
    expect(dialog.props('show')).toBe(true)

    await wrapper.get('.delete-stub__confirm').trigger('click')
    await flushPromises()

    expect(deleteMutateAsync).toHaveBeenCalledWith({ id: 9, agentId: '1' })
    expect(dialog.props('show')).toBe(true)
    expect(dialog.props('error')).toBe('证书被规则引用，无法删除')
  })

  it('closes the confirm dialog only after the delete settles successfully', async () => {
    const cert = { id: 9, domain: 'a.example.com', agent_id: 1, enabled: true, status: 'active' }
    certsPageData = { items: [cert], total: 1, page: 1, page_size: 20 }
    deleteMutateAsync.mockResolvedValue({})

    const wrapper = mountPage()
    await flushPromises()

    wrapper.findComponent({ name: 'CertCard' }).vm.$emit('delete', cert)
    await flushPromises()

    const dialog = wrapper.findComponent({ name: 'DeleteConfirmDialog' })
    expect(dialog.props('show')).toBe(true)

    await wrapper.get('.delete-stub__confirm').trigger('click')
    await flushPromises()

    expect(deleteMutateAsync).toHaveBeenCalledTimes(1)
    expect(wrapper.findComponent({ name: 'DeleteConfirmDialog' }).props('show')).toBe(false)
  })

  it('explains instead of silently ignoring system Relay CA deletion', async () => {
    const cert = { id: 3, domain: 'relay-ca', agent_id: 1, enabled: true, status: 'active', tags: ['system:relay-ca'] }
    certsPageData = { items: [cert], total: 1, page: 1, page_size: 20 }

    const wrapper = mountPage()
    await flushPromises()

    wrapper.findComponent({ name: 'CertCard' }).vm.$emit('delete', cert)
    await flushPromises()

    expect(messageStore.error).toHaveBeenCalledWith(expect.stringContaining('系统 Relay CA'))
    expect(wrapper.findComponent({ name: 'DeleteConfirmDialog' }).props('show')).toBe(false)
    expect(deleteMutateAsync).not.toHaveBeenCalled()
  })

  it('surfaces a message instead of throwing when a mutation lacks an agent', async () => {
    const cert = { id: 9, domain: 'a.example.com', enabled: true, status: 'active' }
    route.query = { agentId: '__all__' }
    selectedAgentId = '__all__'
    agentsData = [
      { id: 1, name: 'master' },
      { id: 2, name: 'edge' }
    ]
    certsPageData = { items: [cert], total: 1, page: 1, page_size: 20 }

    const wrapper = mountPage()
    await flushPromises()

    const card = wrapper.findComponent({ name: 'CertCard' })
    expect(() => card.vm.$emit('delete', cert)).not.toThrow()
    await flushPromises()

    const dialog = wrapper.findComponent({ name: 'DeleteConfirmDialog' })
    expect(dialog.props('show')).toBe(true)
    await wrapper.get('.delete-stub__confirm').trigger('click')
    await flushPromises()

    expect(messageStore.error).toHaveBeenCalledWith(expect.stringContaining('缺少节点归属'))
    expect(deleteMutateAsync).not.toHaveBeenCalled()
    expect(dialog.props('show')).toBe(true)
  })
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

  it('keeps the view switch in the list toolbar and defaults to the compact list', async () => {
    localStorage.removeItem('view:certs')
    certsPageData = {
      items: [{ id: 1, domain: 'a.example.com', agent_id: 1, enabled: true, status: 'active' }],
      total: 1,
      page: 1,
      page_size: 20
    }
    const wrapper = mountPage()
    await flushPromises()

    expect(wrapper.find('.cert-chrome-stub .view-toggle-stub').exists()).toBe(false)
    expect(wrapper.get('.filter-bar-stub .view-toggle-stub').attributes('data-view')).toBe('list')
    expect(localStorage.getItem('view:certs')).toBe('list')
    expect(wrapper.find('.cert-table-stub').isVisible()).toBe(true)
    expect(wrapper.find('.cert-card-stub').exists()).toBe(false)

    // A stored card choice is respected.
    localStorage.setItem('view:certs', 'card')
    const cards = mountPage()
    await flushPromises()
    expect(cards.get('.filter-bar-stub .view-toggle-stub').attributes('data-view')).toBe('card')
    expect(cards.find('.cert-card-stub').exists()).toBe(true)
    expect(cards.find('.cert-table-stub').exists()).toBe(false)
    localStorage.removeItem('view:certs')
  })

  it('loads tag choices from the list facet once the Filters panel opens', async () => {
    const api = await import('../api')
    api.fetchCertificatesPage.mockResolvedValueOnce({ items: [], total: 9, page: 1, page_size: 1, facets: { tags: { media: 4, auto: 2 } } })
    route.query = { agentId: '1', status: 'active', tags: 'old', expiring: 'true', search: 'media' }
    const wrapper = mountPage()
    await flushPromises()
    expect(api.fetchCertificatesPage).not.toHaveBeenCalled()

    const toolbar = wrapper.findComponent({ name: 'InfraListToolbar' })
    toolbar.vm.$emit('filters-open')
    await flushPromises()
    await new Promise((resolve) => setTimeout(resolve, 300))
    await flushPromises()
    expect(api.fetchCertificatesPage).toHaveBeenCalled()
    const params = api.fetchCertificatesPage.mock.calls.at(-1)[0]
    expect(params).toMatchObject({ agentId: '1', page: 1, pageSize: 1, status: 'active', q: 'media', expiringWithinDays: 30, facets: ['tags'] })
    expect(params.tags).toBeUndefined()
    const tagField = toolbar.props('fields').find((field) => field.key === 'tags')
    expect(tagField.options.map((option) => option.value)).toEqual(['auto', 'media', 'old'])
  })

  it('maps toolbar filter events to URL query updates and clears panel fields at once', async () => {
    const wrapper = mountPage()
    await flushPromises()
    const toolbar = wrapper.findComponent({ name: 'InfraListToolbar' })
    expect(toolbar.props('fields').map((field) => field.key)).toEqual(['enabled', 'status', 'tags', 'referenced', 'expiring'])

    toolbar.vm.$emit('update:filter', { key: 'status', value: 'error' })
    await flushPromises()
    expect(routerReplace).toHaveBeenLastCalledWith({ query: { agentId: '1', status: 'error' } })
    expect(wrapper.findComponent({ name: 'InfraListToolbar' }).props('values').status).toBe('error')

    toolbar.vm.$emit('update:filter', { key: 'tags', value: ['media'] })
    await flushPromises()
    expect(routerReplace).toHaveBeenLastCalledWith({ query: { agentId: '1', status: 'error', tags: 'media' } })

    toolbar.vm.$emit('clear-filters')
    await flushPromises()
    expect(routerReplace).toHaveBeenLastCalledWith({ query: { agentId: '1' } })

  })

  it('makes the node scope a condition that clears to every node and survives a reload', async () => {
    agentsData = [{ id: '1', name: 'master' }, { id: '2', name: 'edge' }]
    route.query = { agentId: '2', status: 'error' }
    const wrapper = mountPage()
    await flushPromises()
    const toolbar = wrapper.findComponent({ name: 'InfraListToolbar' })
    const scope = toolbar.props('fields')[0]
    expect(scope).toMatchObject({ key: 'agentId', label: '节点', options: [{ value: '2', label: 'edge' }] })
    expect(toolbar.props('values').agentId).toBe('2')
    expect(lastListOptions.agentFilter.value).toBe('2')
    expect(wrapper.text()).toContain('节点：edge')

    // Removing only the scope keeps the other conditions.
    toolbar.vm.$emit('update:filter', { key: 'agentId', value: '' })
    await flushPromises()
    expect(routerReplace).toHaveBeenLastCalledWith({ query: { agentId: '__all__', status: 'error' } })
    expect(toolbar.props('values').agentId).toBe('')
    expect(lastListOptions.agentFilter.value).toBe('__all__')

    toolbar.vm.$emit('update:filter', { key: 'agentId', value: '2' })
    await flushPromises()
    expect(routerReplace).toHaveBeenLastCalledWith({ query: { agentId: '2', status: 'error' } })

    // Clear all resets it together with the rest, in one update.
    routerReplace.mockClear()
    toolbar.vm.$emit('clear-filters')
    await flushPromises()
    expect(routerReplace).toHaveBeenCalledTimes(1)
    expect(routerReplace).toHaveBeenLastCalledWith({ query: { agentId: '__all__' } })

    // The remembered node (selectedAgentId = 1) does not come back on reload.
    const reloaded = mountPage()
    await flushPromises()
    expect(reloaded.findComponent({ name: 'InfraListToolbar' }).props('values').agentId).toBe('')
    expect(lastListOptions.agentFilter.value).toBe('__all__')
  })

  it('shows ErrorState when the list fails with no data and retries via refetch', async () => {
    listState.isError.value = true
    listState.error.value = new Error('证书接口超时')

    const wrapper = mountPage()
    await flushPromises()

    const error = wrapper.findComponent({ name: 'ErrorState' })
    expect(error.exists()).toBe(true)
    expect(error.text()).toContain('证书列表加载失败')
    expect(error.text()).toContain('证书接口超时')
    expect(wrapper.text()).not.toContain('暂无证书')

    await error.get('button').trigger('click')
    expect(listState.refetch).toHaveBeenCalledTimes(1)
  })

  it('keeps existing items and toasts when a background refresh fails', async () => {
    certsPageData = {
      items: [{ id: 1, domain: 'a.example.com', agent_id: 1, enabled: true, status: 'active' }],
      total: 1,
      page: 1,
      page_size: 20
    }
    const wrapper = mountPage()
    await flushPromises()

    listState.error.value = new Error('网络波动')
    listState.isError.value = true
    await flushPromises()

    expect(wrapper.findComponent({ name: 'ErrorState' }).exists()).toBe(false)
    expect(wrapper.find('.cert-table-stub').exists()).toBe(true)
    expect(messageStore.error).toHaveBeenCalledWith(expect.any(Error), '刷新证书列表失败')
  })

  it('distinguishes 0-match filters (with clear action) from a truly empty list', async () => {
    const empty = mountPage()
    await flushPromises()
    expect(empty.text()).toContain('暂无证书')
    expect(empty.find('[data-testid="certs-clear-filters"]').exists()).toBe(false)
    empty.unmount()
    mountedWrappers.pop()

    route.query = { agentId: '1', status: 'error', search: 'missing.example.com' }
    const filtered = mountPage()
    await flushPromises()
    expect(filtered.text()).toContain('没有匹配的证书')
    expect(filtered.text()).toContain('搜索“missing.example.com”')
    expect(filtered.text()).toContain('证书状态：签发失败')

    await filtered.get('[data-testid="certs-clear-filters"]').trigger('click')
    await flushPromises()
    expect(routerReplace).toHaveBeenLastCalledWith({ query: { agentId: '1' } })
  })

  it('combines shortcuts with a shared sort, resetting pagination without dropping node scope', async () => {
    route.query = { agentId: '1', page: '3', sort: 'domain', tags: 'edge' }
    certsPageData.total = 61
    const wrapper = mountPage()
    await flushPromises()
    expect(lastListOptions.page.value).toBe(3)
    expect(lastListOptions.filters.value.sort).toBe('domain')
    await wrapper.get('[data-testid="certs-quick-expiring"]').trigger('click')
    await wrapper.get('[data-testid="certs-quick-status"]').trigger('click')
    wrapper.findComponent({ name: 'InfraListShortcuts' }).vm.$emit('update:sort', 'not_after')
    await flushPromises()
    expect(lastListOptions.page.value).toBe(1)
    expect(lastListOptions.filters.value).toMatchObject({ tags: ['edge'], expiringWithinDays: 30, sort: 'not_after' })
    expect(route.query).toEqual({ agentId: '1', tags: 'edge', status: 'error', expiring: 'true', sort: 'not_after' })
    await wrapper.get('[data-testid="certs-quick-status"]').trigger('click')
    await flushPromises()
    expect(lastListOptions.status.value).toBe('')
    expect(route.query.expiring).toBe('true')
  })

  it('blocks stale placeholder actions while changing pages and then restores them', async () => {
    listState.isPlaceholderData.value = true
    certsPageData = { total: 1, items: [{ id: 7, domain: 'example.com', agent_id: 1 }] }
    const wrapper = mountPage()
    await flushPromises()
    expect(wrapper.find('[data-testid="bulk-stub"]').exists()).toBe(false)
    expect(wrapper.find('.cert-table-stub,.cert-card-stub').exists()).toBe(false)
    listState.isPlaceholderData.value = false
    await flushPromises()
    expect(wrapper.find('[data-testid="bulk-stub"]').exists()).toBe(true)
    expect(wrapper.find('.cert-table-stub,.cert-card-stub').exists()).toBe(true)
  })

  it('sends the expiring filter to the server so total and pages follow it, and clears cleanly', async () => {
    route.query = { agentId: '1', expiring: 'true' }
    certsPageData = { items: [], total: 0, page: 1, page_size: 20 }

    const wrapper = mountPage()
    await flushPromises()

    expect(lastListOptions.filters.value).toMatchObject({ expiringWithinDays: 30 })
    expect(wrapper.text()).toContain('没有匹配的证书')
    expect(wrapper.text()).toContain('即将过期')
    await wrapper.get('[data-testid="certs-clear-filters"]').trigger('click')
    await flushPromises()
    expect(routerReplace).toHaveBeenLastCalledWith({ query: { agentId: '1' } })
    expect(lastListOptions.filters.value.expiringWithinDays).toBeUndefined()
  })

  it('looks up #id=N on the server across every node without per-node requests', async () => {
    route.query = { agentId: '1', search: '#id=9' }
    const cert = { id: 9, domain: 'x.example.com', agent_id: 'edge-2', enabled: true, status: 'active' }
    certsPageData = { items: [cert], total: 1, page: 1, page_size: 20 }

    const wrapper = mountPage()
    await flushPromises()

    expect(lastListOptions.q.value).toBe('#id=9')
    expect(lastListOptions.agentFilter.value).toBe('__all__')
    // Rows from any node show their node badge.
    expect(wrapper.findComponent({ name: 'CertTable' }).props('agent')).toBeNull()
  })

  it('keeps a source node only while the exact certificate and the visible service match', async () => {
    route.query = { search: '#id=9', agent_id: 'edge-1', service_id: '12' }
    certsPageData = {
      items: [{ id: 9, agent_id: 'edge-1', used_by_services: [{ id: 12 }] }],
      total: 1, page: 1, page_size: 20
    }
    const wrapper = mountPage()
    await flushPromises()
    const link = wrapper.findComponent({ name: 'ServiceReturnLink' })
    expect(link.props('agentId')).toBe('edge-1')
    listState.isPlaceholderData.value = true
    await flushPromises()
    expect(link.props('agentId')).toBe('')
    listState.isPlaceholderData.value = false
    route.query = { ...route.query, service_id: '81' }
    await flushPromises()
    expect(link.props('agentId')).toBe('')
  })

  it('uses a single root element and guards dirty CertificateForm modals with ConfirmDialog', async () => {
    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    queryClients.push(queryClient)
    const wrapper = mount(CertsPage, {
      attachTo: document.body,
      global: {
        plugins: [[VueQueryPlugin, { queryClient }]],
        stubs: {
          RouterLink: { props: ['to'], template: '<a><slot /></a>' },
          CertificateCenterChrome: { template: '<header class="cert-chrome-stub"><slot name="actions" /></header>' },
          OperationStatusList: true,
          InfraListToolbar: true,
          SkeletonList: true,
          ListPagination: true,
          NodePickDialog: true,
          DeleteConfirmDialog: true,
          CertCard: true,
          CertTable: true,
          CertificateForm: {
            name: 'CertificateForm',
            props: ['initialData', 'agentId'],
            emits: ['dirty-change', 'success', 'cancel'],
            template: '<div class="cert-form-stub"><button type="button" data-test="stub-cancel" @click="$emit(\'cancel\')">cancel</button></div>'
          }
        }
      }
    })
    mountedWrappers.push(wrapper)
    await flushPromises()

    expect(wrapper.element.nodeType).toBe(Node.ELEMENT_NODE)
    expect(wrapper.element.classList.contains('certs-page')).toBe(true)

    // Clean closes immediately on Escape
    await wrapper.get('button[aria-label="新建证书"]').trigger('click')
    await flushPromises()
    expect(document.body.querySelector('.cert-form-stub')).not.toBeNull()
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }))
    await flushPromises()
    expect(document.body.querySelector('.cert-form-stub')).toBeNull()

    // Dirty prompts ConfirmDialog
    await wrapper.get('button[aria-label="新建证书"]').trigger('click')
    await flushPromises()
    wrapper.findComponent({ name: 'CertificateForm' }).vm.$emit('dirty-change', true)
    await flushPromises()

    document.body.querySelector('[data-test="stub-cancel"]').click()
    await flushPromises()
    expect(document.body.querySelector('[data-test="certs-unsaved-confirm"]')).not.toBeNull()
    document.body.querySelector('[data-test="confirm-dialog-confirm"]').click()
    await flushPromises()
    expect(document.body.querySelector('.cert-form-stub')).toBeNull()
  })
})

describe('CertsPage header switch and single toolbar More menu', () => {
  it('links directly to internal PKI without a second More menu and exposes wildcard/upload presets in the toolbar More menu', async () => {
    route = reactive({ query: { agentId: '1' } })
    routerReplace = vi.fn()
    selectedAgentId = '1'
    agentsData = [{ id: 1, name: 'master' }]
    certsPageData = { items: [], total: 0, page: 1, page_size: 20 }
    const chrome = mount(CertificateCenterChrome, {
      props: { domain: 'public', title: '公网证书' },
      global: { stubs: { RouterLink: { name: 'RouterLink', props: ['to'], template: '<a :data-to="to"><slot /></a>' } } }
    })
    mountedWrappers.push(chrome)
    expect(chrome.find('[data-testid="cert-center-menu"]').exists()).toBe(false)
    const switchLink = chrome.get('[data-testid="cert-center-switch"]')
    expect(switchLink.text()).toContain('内部 PKI')
    expect(switchLink.attributes('data-to')).toBe('/pki')

    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    queryClients.push(queryClient)
    const page = mount(CertsPage, {
      global: {
        plugins: [[VueQueryPlugin, { queryClient }]],
        stubs: {
          RouterLink: { props: ['to'], template: '<a :data-to="to"><slot /></a>' },
          OperationStatusList: true,
          InfraListToolbar: {
            name: 'InfraListToolbar',
            props: ['moreItems'],
            emits: ['select-more'],
            template: '<div class="toolbar-stub" />'
          },
          NodePickDialog: true,
          DeleteConfirmDialog: true,
          BaseModal: { props: ['modelValue'], template: '<div v-if="modelValue"><slot /></div>' },
          CertificateForm: { name: 'CertificateForm', props: ['initialPreset'], template: '<div />' }
        }
      }
    })
    mountedWrappers.push(page)
    await flushPromises()
    expect(page.find('[data-testid="cert-center-menu"]').exists()).toBe(false)
    expect(page.get('[data-testid="cert-center-switch"]').attributes('data-to')).toBe('/pki')
    const toolbar = page.findComponent({ name: 'InfraListToolbar' })
    expect(toolbar.props('moreItems').map((item) => item.id)).toEqual(['https', 'uploaded'])
    toolbar.vm.$emit('select-more', 'uploaded')
    await flushPromises()
    expect(page.findComponent({ name: 'CertificateForm' }).props('initialPreset')).toBe('uploaded')
  })
})

describe('CertCard copy actions', () => {
  let writeText

  beforeEach(() => {
    writeText = vi.fn().mockResolvedValue(undefined)
    Object.defineProperty(window, 'isSecureContext', { value: true, configurable: true })
    Object.defineProperty(navigator, 'clipboard', {
      value: { writeText },
      configurable: true
    })
  })

  it('copies the certificate domain without triggering card edit', async () => {
    const cert = { id: 7, domain: 'media.example.com', enabled: true, status: 'active' }
    const wrapper = mount(CertCard, {
      props: { cert, agent: { id: 1, name: 'master' } }
    })
    mountedWrappers.push(wrapper)

    const copyBtn = wrapper.get('[data-testid="cert-copy-domain"]')
    await copyBtn.trigger('click')
    await flushPromises()

    expect(writeText).toHaveBeenCalledWith('media.example.com')
    expect(messageStore.success).toHaveBeenCalledWith('已复制域名')
    expect(wrapper.emitted('edit')).toBeUndefined()
  })

  it.each(['', '-', '—'])('hides the copy button when domain is empty or placeholder (%s)', (domain) => {
    const cert = { id: 8, domain, enabled: true, status: 'active' }
    const wrapper = mount(CertCard, {
      props: { cert, agent: { id: 1, name: 'master' } }
    })
    mountedWrappers.push(wrapper)

    expect(wrapper.find('[data-testid="cert-copy-domain"]').exists()).toBe(false)
  })

  it('keeps the full issuance error separate from retry details and copies it without activating the card', async () => {
    const lastError = 'acme cloudflare_zone_lookup: challenge operation failed\n' + 'detail'.repeat(30)
    const cert = {
      id: 9, domain: 'media.example.com', enabled: true, status: 'error',
      last_error: lastError, next_retry_at_unix: 1800000000, retry_count: 2
    }
    const wrapper = mount(CertCard, {
      props: { cert, agent: { id: 1, name: 'master' }, selectable: true }
    })
    mountedWrappers.push(wrapper)

    expect(wrapper.get('.cert-problem__reason').text()).toBe(lastError)
    expect(wrapper.get('.cert-problem__retry').text()).toContain('下次重试')
    await wrapper.get('[data-testid="cert-copy-error"]').trigger('click')
    await flushPromises()
    expect(writeText).toHaveBeenCalledWith(lastError)
    expect(wrapper.emitted('select')).toBeUndefined()
    expect(wrapper.emitted('edit')).toBeUndefined()

    await wrapper.setProps({ cert: { ...cert, status: 'active', last_error: '', next_retry_at_unix: 0 } })
    expect(wrapper.find('[data-testid="cert-problem"]').exists()).toBe(false)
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

  it('separates uploaded certificate sync, skips issuing rows, and excludes the system CA from deletion', async () => {
    const base = certsPageData.items[1]
    certsPageData.items = [
      certsPageData.items[0],
      { ...base, certificate_type: 'uploaded' },
      { ...base, id: 103, usage: 'relay_ca', domain: '__relay-ca.internal' },
      { ...base, id: 104, status: 'issuing', domain: 'busy.example.com' },
      { ...base, id: 105, enabled: false, domain: 'paused.example.com', used_by_services: [{ id: 9, name: 'Example service' }] }
    ]
    certsPageData.total = 5
    const wrapper = mountPage()
    await flushPromises()
    const action = name => wrapper.get('[data-bulk-action="' + name + '"]')
    await wrapper.get('[data-testid="bulk-stub"]').trigger('click')
    await action('select-all').trigger('click')
    await action('issue').trigger('click')
    await flushPromises()
    expect(apiIssueCertificate.mock.calls).toEqual([['edge-1', 101]])
    await action('sync').trigger('click')
    await flushPromises()
    expect(apiIssueCertificate.mock.calls).toEqual([['edge-1', 101], ['edge-1', 102]])
    expect(action('issue').element.disabled).toBe(true)
    await action('delete').trigger('click')
    const preview = wrapper.get('[data-testid="resource-delete-preview"]')
    expect(preview.text()).toContain('busy.example.com')
    expect(wrapper.get('[data-testid="impact-review"]').text()).toContain('Example service')
    expect(preview.text()).not.toContain('__relay-ca.internal')
    await wrapper.get('.delete-stub__confirm').trigger('click')
    await flushPromises()
    expect(apiDeleteCertificate.mock.calls).toEqual([['edge-1', 104], ['edge-1', 105]])
    expect(action('delete').element.disabled).toBe(true)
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

  it('confirms bulk delete and retains failed items with summary inside the dialog', async () => {
    apiDeleteCertificate
      .mockResolvedValueOnce({ ok: true })
      .mockRejectedValueOnce(new Error('证书正在被规则引用'))

    const wrapper = mountPage()
    await flushPromises()

    await wrapper.get('[data-testid="bulk-stub"]').trigger('click')
    await wrapper.get('[data-bulk-action="select-all"]').trigger('click')
    await wrapper.get('[data-bulk-action="delete"]').trigger('click')

    const dialog = wrapper.get('.delete-stub')
    await dialog.get('.delete-stub__confirm').trigger('click')
    await flushPromises()

    expect(apiDeleteCertificate).toHaveBeenCalledTimes(2)
    expect(wrapper.get('.delete-stub__error').text()).toContain('已删除 1 项，失败 1 项：证书正在被规则引用')
    expect(wrapper.get('.delete-stub__error').text()).toContain('待重试 · edge-1:102')
    expect(wrapper.get('.bulk-action-bar').text()).toContain('已选 1 项')
    await wrapper.get('.delete-stub__confirm').trigger('click')
    await flushPromises()
    expect(apiDeleteCertificate.mock.calls.map(([, id]) => id)).toEqual([101, 102, 102])
  })
})

describe('Certificate service usage references', () => {
  it('expands linked services on CertCard and CertTable with links to service details', async () => {
    const cert = {
      id: 1,
      domain: 'media.example.com',
      enabled: true,
      status: 'active',
      usage: 'https',
      certificate_type: 'acme',
      related_services_count: 2,
      used_by_services: [
        { id: 10, name: 'Emby Media', kind: 'web', entry_agent_id: 'local' },
        { id: 11, name: 'Jellyfin', kind: 'web', entry_agent_id: 'local' }
      ]
    }
    const card = mount(CertCard, {
      props: { cert, agent: { id: 'local', name: 'Local' } }
    })
    mountedWrappers.push(card)

    expect(card.find('[data-testid="service-ref-link"]').exists()).toBe(false)
    await card.get('[data-testid="certificate-impact-count"]').trigger('click')
    const links = card.findAll('[data-testid="service-ref-link"]')
    expect(links).toHaveLength(2)
    expect(links[0].text()).toContain('Emby Media')
    expect(links[0].attributes('to') || card.findComponent({ name: 'ServiceRefLinks' }).props('services')[0].id).toBeTruthy()
    expect(card.text()).toContain('Jellyfin')

    const table = mount(CertTable, {
      props: { certificates: [cert], agent: { id: 'local', name: 'Local' } }
    })
    mountedWrappers.push(table)
    await table.get('[data-testid="certificate-impact-count"]').trigger('click')
    expect(table.text()).toContain('Emby Media')
    expect(table.text()).toContain('Jellyfin')
  })

  it('shows an unused hint for public HTTPS certs with no linked services and hides it for relay certs', () => {
    const unusedPublic = mount(CertCard, {
      props: {
        cert: { id: 2, domain: 'idle.example.com', enabled: true, status: 'active', usage: 'https', related_services_count: 0, used_by_services: [] },
        agent: { id: 'local', name: 'Local' }
      }
    })
    mountedWrappers.push(unusedPublic)
    expect(unusedPublic.find('[data-testid="cert-used-by-services"]').text()).toContain('未发现可见服务引用')

    const relayCa = mount(CertCard, {
      props: {
        cert: { id: 3, domain: '__relay-ca.internal', enabled: true, status: 'active', usage: 'relay_ca', tags: ['system:relay-ca'], used_by_services: [] },
        agent: { id: 'local', name: 'Local' }
      }
    })
    mountedWrappers.push(relayCa)
    expect(relayCa.find('[data-testid="cert-used-by-services"]').exists()).toBe(false)
  })
})

// BaseActionMenu (design-system component) carries a zh trigger title that the
// runtime phrase dictionary translates; stub it so these checks cover this area's strings.
const actionMenuStub = { name: 'BaseActionMenu', props: ['items'], template: '<button type="button" aria-label="More actions" />' }

describe('Certificates en-US zero-leak rendering', () => {
  useEnglishLocale()

  it('renders CertificateCenterChrome, CertCard, CertTable, and CertsPage in en-US without Chinese leaks', async () => {
    route = reactive({ query: { agentId: 'local' } })
    routerReplace = vi.fn()
    selectedAgentId = 'local'
    agentsData = [{ id: 'local', name: 'Local Agent' }]
    const cert = {
      id: 1,
      agent_id: 'local',
      domain: 'media.example.com',
      enabled: true,
      status: 'active',
      scope: 'domain',
      usage: 'https',
      certificate_type: 'acme',
      not_after: new Date(Date.now() + 60 * 24 * 60 * 60 * 1000).toISOString(),
      used_by_services: [{ id: 10, name: 'Emby Media', kind: 'web', entry_agent_id: 'local' }],
      tags: ['media']
    }
    certsPageData = { items: [cert], total: 1, page: 1, page_size: 20 }

    const chrome = mount(CertificateCenterChrome, {
      props: { domain: 'public', title: 'Public Certificates' },
      global: { stubs: { RouterLink: { props: ['to'], template: '<a :data-to="to"><slot /></a>' } } }
    })
    mountedWrappers.push(chrome)
    expect(collectLeakedChinese(chrome.element)).toEqual([])
    expect(chrome.get('[data-testid="cert-center-switch"]').text()).toContain('Internal PKI')

    const card = mount(CertCard, { props: { cert, agent: { id: 'local', name: 'Local Agent' } } })
    mountedWrappers.push(card)
    expect(card.text()).toContain('Used by')
    expect(card.text()).toContain('Emby Media')
    expect(collectLeakedChinese(card.element)).toEqual([])

    const table = mount(CertTable, { props: { certificates: [cert], agent: { id: 'local', name: 'Local Agent' } }, global: { stubs: { BaseActionMenu: actionMenuStub } } })
    mountedWrappers.push(table)
    expect(table.text()).toContain('Emby Media')
    expect(table.text()).toContain('Auto ACME')
    expect(collectLeakedChinese(table.element)).toEqual([])

    const idle = mount(CertTable, { props: { certificates: [{ ...cert, id: 2, related_services_count: 0, used_by_services: [] }], agent: null, selectable: true }, global: { stubs: { BaseActionMenu: actionMenuStub } } })
    mountedWrappers.push(idle)
    expect(idle.text()).toContain('No visible service references')
    expect(collectLeakedChinese(idle.element)).toEqual([])

    const page = mountPage()
    await flushPromises()
    expect(collectLeakedChinese(page.element)).toEqual([])
  })
})

describe('CertTable compact rows', () => {
  const certs = [
    { id: 1, agent_id: 'local', domain: 'ok.example.com', enabled: true, status: 'active', usage: 'https', certificate_type: 'acme', tags: ['a', 'b', 'c'] },
    { id: 2, agent_id: 'local', domain: 'bad.example.com', enabled: true, status: 'error', last_error: 'dns timeout', usage: 'https', certificate_type: 'acme' },
    { id: 3, agent_id: 'local', domain: 'relay-ca', enabled: true, status: 'active', usage: 'relay_ca', tags: ['system:relay-ca'] }
  ]

  it('renders one row per certificate with status, error, tag overflow and guarded actions', async () => {
    const wrapper = mount(CertTable, { props: { certificates: certs, agent: { id: 'local', name: 'Local' } } })
    mountedWrappers.push(wrapper)

    const rows = wrapper.findAll('[data-testid="cert-row"]')
    expect(rows).toHaveLength(3)
    expect(rows[0].text()).toContain('生效中')
    expect(rows[0].text()).toContain('+1')
    expect(rows[1].text()).toContain('签发失败')
    expect(rows[1].text()).toContain('dns timeout')
    // Only the failed row offers a direct action; every row ends in one menu.
    expect(rows[0].find('[data-testid="cert-retry"]').exists()).toBe(false)
    expect(rows.map((row) => row.get('[data-testid="resource-row-actions"]').findAll('button').length)).toEqual([1, 1, 1])

    await rows[1].get('[data-testid="cert-retry"]').trigger('click')
    expect(wrapper.emitted('issue')[0][0]).toMatchObject({ id: 2 })
    expect(wrapper.emitted('edit')).toBeUndefined()

    await rows[0].trigger('click')
    expect(wrapper.emitted('edit')[0][0]).toMatchObject({ id: 1 })
    expect(wrapper.emitted('select')).toBeUndefined()
  })

  it('keeps every row action in one menu', async () => {
    const wrapper = mount(CertTable, { props: { certificates: certs, agent: { id: 'local', name: 'Local' } } })
    mountedWrappers.push(wrapper)

    const menus = wrapper.findAllComponents({ name: 'BaseActionMenu' })
    expect(menus).toHaveLength(3)
    expect(menus[0].props('items').map((item) => item.id)).toEqual(['edit', 'delete'])
    expect(menus[1].props('items').map((item) => item.id)).toEqual(['issue', 'edit', 'delete'])
    expect(menus[2].props('items').map((item) => item.id)).toEqual(['edit'])

    menus[1].vm.$emit('select', { id: 'issue' })
    menus[0].vm.$emit('select', { id: 'delete' })
    expect(wrapper.emitted('issue')[0][0]).toMatchObject({ id: 2 })
    expect(wrapper.emitted('delete')[0][0]).toMatchObject({ id: 1 })
  })

  it('keeps the failure reason, retry time and issue/expiry dates on their own lines', async () => {
    const failing = {
      id: 9, agent_id: 'local', domain: 'very-long-subdomain.failing.example.com', enabled: true, status: 'error',
      last_error: 'acme: dns-01 challenge timed out waiting for TXT record',
      next_retry_at_unix: 1800000000, retry_count: 2,
      last_issue_at: '2026-01-02T03:04:05Z', not_after: '2027-01-02T03:04:05Z',
      usage: 'https', certificate_type: 'acme'
    }
    const wrapper = mount(CertTable, { props: { certificates: [failing], agent: null } })
    mountedWrappers.push(wrapper)

    const row = wrapper.get('[data-testid="cert-row"]')
    const problem = row.get('[data-testid="cert-row-problem"]')
    expect(problem.text()).toContain('dns-01 challenge timed out')
    expect(problem.text()).toContain('下次重试')
    // The problem line is separate from the id/usage/source/node line.
    expect(row.get('.cert-list__sub').text()).not.toContain('dns-01')
    const dates = row.get('[data-testid="cert-row-dates"]')
    expect(dates.text()).toContain('签发')
    expect(dates.text()).toContain('到期')

    const toggle = row.get('[data-testid="row-details-toggle"]')
    const details = row.get('[data-testid="cert-row-details"]')
    expect(toggle.attributes('aria-expanded')).toBe('false')
    expect(details.element.style.display).toBe('none')
    await toggle.trigger('click')
    expect(toggle.attributes('aria-expanded')).toBe('true')
    expect(toggle.attributes('aria-controls')).toBe(details.attributes('id'))
    expect(details.element.style.display).toBe('')
    expect(wrapper.emitted('edit')).toBeUndefined()
  })

  it('shows expired active certificates distinctly and lets users filter by hidden tags without editing', async () => {
    const expired = { ...certs[0], not_after: '2020-01-02T00:00:00Z' }
    const wrapper = mount(CertTable, { props: { certificates: [expired] } })
    mountedWrappers.push(wrapper)
    expect(wrapper.text()).toContain('已过期')
    expect(wrapper.text()).not.toContain('生效中')
    await wrapper.get('[data-testid="row-details-toggle"]').trigger('click')
    await wrapper.get('[data-testid="resource-tags-more"]').trigger('click')
    await wrapper.findAll('[data-testid="resource-tag"]')[2].trigger('click')
    expect(wrapper.emitted('select-tag')).toEqual([['c']])
    expect(wrapper.emitted('edit')).toBeUndefined()
  })

  it('offers the replacement next to an uploaded certificate that runs out, and only there', async () => {
    const inDays = (days) => new Date(Date.now() + (days + 0.5) * 24 * 60 * 60 * 1000).toISOString()
    const uploaded = { ...certs[0], certificate_type: 'uploaded', status: 'active', last_error: '' }
    const wrapper = mount(CertTable, {
      props: {
        certificates: [
          { ...uploaded, id: 1, not_after: '2020-01-02T00:00:00Z' },
          { ...uploaded, id: 2, not_after: inDays(5) },
          { ...uploaded, id: 3, not_after: inDays(80) },
          { ...uploaded, id: 4, certificate_type: 'acme', not_after: inDays(5) },
          { ...uploaded, id: 5, enabled: false, not_after: '2020-01-02T00:00:00Z' }
        ]
      }
    })
    mountedWrappers.push(wrapper)
    const rows = wrapper.findAll('[data-testid="cert-row"]')
    expect(rows.map((row) => row.find('[data-testid="cert-replace"]').exists())).toEqual([true, true, false, false, false])
    await rows[0].get('[data-testid="cert-replace"]').trigger('click')
    expect(wrapper.emitted('edit')).toHaveLength(1)
    expect(wrapper.emitted('edit')[0][0].id).toBe(1)
    await wrapper.setProps({ selectable: true })
    expect(wrapper.find('[data-testid="cert-replace"]').exists()).toBe(false)
  })

  it('distinguishes public HTTPS, mixed, and internal relay certificates and renders semantic expiry progress', () => {
    const inDays = (days) => new Date(Date.now() + (days + 0.5) * 24 * 60 * 60 * 1000).toISOString()
    const wrapper = mount(CertTable, {
      props: {
        certificates: [
          { ...certs[0], id: 1, domain: 'app.example.com', usage: 'https', certificate_type: 'acme', issuer_mode: 'master_cf_dns', not_after: inDays(60) },
          { ...certs[0], id: 2, domain: 'relay.internal', usage: 'relay_tunnel', certificate_type: 'internal_ca', not_after: inDays(20) },
          { ...certs[2], id: 3, domain: '__nre_relay_ca__', usage: 'relay_ca', certificate_type: 'internal_ca', not_after: inDays(300) },
          { ...certs[0], id: 4, domain: 'mix.example.com', usage: 'mixed', certificate_type: 'acme', issuer_mode: 'local_http01', not_after: inDays(3) }
        ]
      }
    })
    mountedWrappers.push(wrapper)

    const kinds = wrapper.findAll('[data-testid="cert-row-kind"]')
    expect(kinds.map((el) => el.attributes('data-cert-kind'))).toEqual(['public', 'relay', 'relay', 'mixed'])
    expect(kinds[0].text()).toBe('HTTPS')
    expect(kinds[1].text()).toBe('Relay')
    expect(kinds[2].text()).toBe('系统 Relay CA')
    expect(kinds[3].text()).toBe('混合')
    expect(wrapper.findAll('.cert-list__head > span').map((el) => el.text())).toEqual(['域名 / IP', '节点 / 类型', '状态', '关联服务'])
    expect(wrapper.findAll('[data-testid="cert-row-source"]').map((el) => el.text())).toEqual(['自动签发 · DNS 验证 · Cloudflare', '内部自签', '内部自签', '自动签发 · HTTP-01 验证'])
    expect(wrapper.findAll('.cert-status__track')).toHaveLength(4)
    expect(wrapper.findAll('.cert-status__fill').map((el) => el.classes().find((c) => c.startsWith('cert-status__fill--')))).toEqual([
      'cert-status__fill--success',
      'cert-status__fill--warning',
      'cert-status__fill--success',
      'cert-status__fill--warning'
    ])
  })

  it('offers validation review on an ACME error without implying an unknown issuer or issuing a replacement', async () => {
    const cert = { ...certs[0], id: 14, certificate_type: 'acme', issuer_mode: '', status: 'error', last_error: 'Check DNS record' }
    const wrapper = mount(CertTable, { props: { certificates: [cert] } })
    mountedWrappers.push(wrapper)
    expect(wrapper.get('[data-testid="cert-row-source"]').text()).toContain('未提供验证方式')
    await wrapper.get('[data-testid="cert-check-validation"]').trigger('click')
    expect(wrapper.emitted('edit')).toEqual([[cert]])
    expect(wrapper.emitted('issue')).toBeUndefined()
  })

  it('keeps short-lived validity on the common scale and refreshes the renewal state as time passes', async () => {
    const now = Date.parse('2026-01-01T08:00:00Z')
    const cert = { ...certs[0], last_issue_at: new Date(now).toISOString(), not_after: '2026-01-08T08:00:00Z' }
    const wrapper = mount(CertTable, { props: { certificates: [cert], now } })
    mountedWrappers.push(wrapper)
    expect(parseFloat(wrapper.get('.cert-status__fill').element.style.width)).toBeLessThan(10)
    expect(wrapper.findComponent({ name: 'BaseActionMenu' }).props('items')[0].id).toBe('issue')
    await wrapper.setProps({ now: Date.parse(cert.not_after) })
    expect(wrapper.get('.status-pill').text()).toContain('已过期')
    expect(wrapper.get('.cert-status__fill').element.style.width).toBe('0%')
  })

  it('reads state and remaining validity as one status', () => {
    const inDays = (days) => new Date(Date.now() + (days + 0.5) * 24 * 60 * 60 * 1000).toISOString()
    const wrapper = mount(CertTable, {
      props: {
        certificates: [
          { ...certs[0], id: 1, not_after: inDays(80) },
          { ...certs[0], id: 2, not_after: inDays(20) },
          { ...certs[0], id: 3, not_after: inDays(3) },
          { ...certs[1], id: 4, not_after: inDays(3) },
          { ...certs[0], id: 5, enabled: false, not_after: inDays(80) }
        ]
      }
    })
    mountedWrappers.push(wrapper)
    const pills = wrapper.findAll('.status-pill')
    expect(pills.map((pill) => pill.attributes('data-status'))).toEqual(['active', 'warning', 'warning', 'failed', 'disabled'])
    expect(pills[0].text()).toContain('剩余 80 天')
    expect(pills[3].text()).toBe('签发失败')
    expect(wrapper.findAll('.cert-status')[3].text()).toContain('剩余 3 天')
    expect(pills[4].text()).toBe('已禁用')
  })

  it('selects rows instead of editing in bulk mode and exposes select-all', async () => {
    const wrapper = mount(CertTable, {
      props: { certificates: certs, agent: null, selectable: true, selectedKeys: new Set(['local:1']) }
    })
    mountedWrappers.push(wrapper)

    const rows = wrapper.findAll('[data-testid="cert-row"]')
    expect(rows[0].get('[data-testid="resource-row-select"]').element.checked).toBe(true)
    expect(rows[0].find('[data-testid="cert-row-menu"]').exists()).toBe(false)
    expect(rows[1].find('[data-testid="cert-retry"]').exists()).toBe(false)

    await rows[1].trigger('click')
    expect(wrapper.emitted('select')[0][0]).toMatchObject({ id: 2 })
    expect(wrapper.emitted('edit')).toBeUndefined()

    await wrapper.get('[data-testid="cert-table-select-all"]').trigger('change')
    expect(wrapper.emitted('select-all')).toHaveLength(1)
  })

  it('folds id, issued date, usage/source metadata and tags into details without triggering edit', async () => {
    const cert = {
      id: 42,
      agent_id: 'local',
      domain: 'stream.example.com',
      enabled: true,
      status: 'active',
      usage: 'https',
      certificate_type: 'acme',
      last_issue_at: '2026-01-02T03:04:05Z',
      not_after: '2027-01-02T03:04:05Z',
      tags: ['media', 'edge'],
      used_by_services: [{ id: 10, name: 'Emby', kind: 'web', entry_agent_id: 'local' }]
    }
    const wrapper = mount(CertCard, {
      props: { cert, agent: { id: 'local', name: 'Local' } }
    })
    mountedWrappers.push(wrapper)

    // Primary card view shows domain, status, remaining validity and linked services
    expect(wrapper.get('.cert-card__name').text()).toBe('stream.example.com')
    expect(wrapper.get('.cert-card__facts').text()).toContain('Emby')
    expect(wrapper.get('.cert-card__facts').text()).not.toContain('签发时间')

    // Secondary details live in the collapsible disclosure
    const details = wrapper.get('details.cert-card__details')
    expect(details.attributes('open')).toBeUndefined()
    expect(details.text()).toContain('#42')
    expect(details.text()).toContain('自动签发')
    expect(details.text()).toContain('签发')

    await details.get('summary').trigger('click')
    expect(wrapper.emitted('edit')).toBeUndefined()

    await details.findAll('[data-testid="resource-tag"]')[0].trigger('click')
    expect(wrapper.emitted('select-tag')).toEqual([['media']])
    expect(wrapper.emitted('edit')).toBeUndefined()
  })
})
