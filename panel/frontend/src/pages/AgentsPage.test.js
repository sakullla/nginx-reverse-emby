import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, shallowMount } from '@vue/test-utils'
import { computed, nextTick, ref, unref } from 'vue'
import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import AgentsPage from './AgentsPage.vue'
import AgentTable from '../components/AgentTable.vue'
import AgentMonitorCard from '../components/AgentMonitorCard.vue'
import { collectLeakedChinese, useEnglishLocale } from '../test/zeroLeak'

const createPkiEnrollmentToken = vi.fn()
const updateAgentMutateAsync = vi.fn()
const apiDeleteAgent = vi.fn()
let agentsData
const currentActor = ref(null)
vi.mock('../context/useAccessControl', () => ({
  useAccessControl: () => ({ actor: currentActor })
}))
beforeEach(() => { currentActor.value = null })

let agentsError
const pageError = ref(null)
beforeEach(() => { pageError.value = null })
let monitorData
let monitorActive
let monitorStreamLastOptions
let trafficSummariesData
let trafficSummariesCalls = []
let routeQuery
const routerPush = vi.fn()
const routerReplace = vi.fn()
const refetchAgents = vi.fn()

vi.mock('vue-router', () => ({
  useRouter: () => ({ push: routerPush, replace: routerReplace }),
  useRoute: () => ({ query: routeQuery })
}))

vi.mock('../hooks/useAgents', () => ({
  useUpdateAgent: () => ({ mutateAsync: updateAgentMutateAsync, isPending: ref(false) }),
  useDeleteAgent: () => ({ mutateAsync: apiDeleteAgent, isPending: ref(false) })
}))

// A tiny in-memory GET /agents (paged mode): filters, counts that ignore the
// status filter, and pages, over the test's agentsData.
const pageCalls = []
function fakeStatus(agent) {
  return agent.status === 'offline' ? 'offline' : (agent.status || 'online')
}
function fakeAgentsPage(options = {}) {
  const data = computed(() => {
    if (options.enabled !== undefined && !unref(options.enabled)) return undefined
    const params = {
      page: Number(unref(options.page)) || 1,
      pageSize: Number(unref(options.pageSize)) || 20,
      q: String(unref(options.q) || '').toLowerCase(),
      status: unref(options.status) || '',
      connection: unref(options.connection),
      sync: unref(options.sync),
      upgrade: unref(options.upgrade),
      offlineFor: unref(options.offlineFor),
      mode: unref(options.mode) || '',
      tag: unref(options.tag) || '',
      sort: unref(options.sort) || '',
      facets: unref(options.facets)
    }
    pageCalls.push(params)
    const counts = { all: 0, online: 0, offline: 0, failed: 0, pending: 0, upgrade: 0 }
    const tagFacet = {}
    const matched = []
    for (const agent of agentsData.value || []) {
      if (params.mode && agent.mode !== params.mode) continue
      if (params.q && ![agent.id, agent.name, ...(agent.tags || [])].some((value) => String(value || '').toLowerCase().includes(params.q))) continue
      if (!params.status || fakeStatus(agent) === params.status) {
        for (const tag of agent.tags || []) tagFacet[tag] = (tagFacet[tag] || 0) + 1
      }
      if (params.tag && !(agent.tags || []).includes(params.tag)) continue
      counts.all += 1
      counts[fakeStatus(agent)] = (counts[fakeStatus(agent)] || 0) + 1
      if (agent.config_blocked) counts.upgrade += 1
      if (params.status === 'upgrade' ? !agent.config_blocked : (params.status && fakeStatus(agent) !== params.status)) continue
      matched.push(agent)
    }
    const start = (params.page - 1) * params.pageSize
    const page = { items: matched.slice(start, start + params.pageSize), total: matched.length, page: params.page, page_size: params.pageSize, counts }
    if ((params.facets || []).includes('tags')) page.facets = { tags: tagFacet }
    return page
  })
  return {
    data,
    isLoading: ref(false),
    isError: agentsError,
    error: pageError,
    isFetching: ref(false),
    refetch: refetchAgents
  }
}

vi.mock('../hooks/useAgentsPage', () => ({
  useAgentsPage: (options) => fakeAgentsPage(options)
}))

// Search reaches the list params at once in these tests (no 250ms wait).
vi.mock('../hooks/useDebouncedRef', async () => {
  const { ref: vueRef, watch } = await import('vue')
  return {
    SEARCH_DEBOUNCE_MS: 0,
    useDebouncedRef: (source) => {
      const read = () => (typeof source === 'function' ? source() : source.value)
      const value = vueRef(read())
      watch(read, (next) => { value.value = next }, { flush: 'sync' })
      return Object.assign(value, { flush() {}, cancel() {} })
    }
  }
})

vi.mock('../hooks/useAgentMonitorStream', () => ({
  useAgentMonitorStream: (options = {}) => {
    monitorStreamLastOptions = options
    return { data: monitorData, active: monitorActive }
  }
}))

vi.mock('../hooks/useTrafficSummaries', () => ({
  useTrafficSummaries: (agentIds, options = {}) => {
    const readIds = () => (typeof agentIds === 'function' ? agentIds() : unref(agentIds)) || []
    trafficSummariesCalls.push({ getIds: readIds, options })
    return {
      summaries: computed(() => trafficSummariesData?.value || {}),
      summaryFor: (id) => trafficSummariesData?.value?.[String(id)] || null,
      isLoading: ref(false)
    }
  }
}))

// Real filter hook so URL/query integration stays covered here.
vi.mock('../hooks/useAgentFilters', async (importOriginal) => {
  const actual = await importOriginal()
  return {
    ...actual,
    useAgentFilters: (...args) => actual.useAgentFilters(...args)
  }
})

vi.mock('../api', () => ({
  fetchSystemInfo: vi.fn().mockResolvedValue({ master_register_token: 'fixed-token' }),
  deleteAgent: (...args) => apiDeleteAgent(...args)
}))

vi.mock('../api/pki', () => ({
  createPkiEnrollmentToken: (...args) => createPkiEnrollmentToken(...args)
}))

vi.mock('../stores/messages', () => ({
  messageStore: { success: vi.fn(), error: vi.fn(), warning: vi.fn() }
}))

const BaseModalStub = {
  name: 'BaseModal',
  props: ['modelValue', 'closeOnClickModal'],
  emits: ['update:modelValue'],
  template: '<div><slot /></div>'
}

const BaseButtonStub = {
  name: 'BaseButton',
  template: '<button v-bind="$attrs"><slot /></button>'
}

const EmptyStateStub = {
  name: 'EmptyState',
  props: ['title', 'description'],
  template: '<div class="empty-state-stub"><slot name="icon" /><slot /><slot name="action" /></div>'
}

async function chooseMore(wrapper, entry) {
  await wrapper.get('[data-testid="list-more-trigger"]').trigger('click')
  await nextTick()
  await wrapper.get(`[data-testid="list-more-${entry}"]`).trigger('click')
  await nextTick()
}

async function setSearch(wrapper, value) {
  const bar = wrapper.findComponent({ name: 'AgentFilterBar' })
  bar.vm.$emit('update:searchQuery', value)
  await nextTick()
}

describe('AgentsPage header, join and states', () => {
  beforeEach(() => {
    localStorage.clear()
    routeQuery = {}
    routerReplace.mockClear()
    refetchAgents.mockClear()
    agentsData = ref([])
    agentsError = ref(false)
    monitorData = ref([])
    monitorActive = ref(false)
    trafficSummariesData = ref({})
    trafficSummariesCalls = []
    createPkiEnrollmentToken.mockReset()
    createPkiEnrollmentToken.mockReturnValue(new Promise(() => {}))
  })

  it('requires administrator access to enroll and resource write to edit, but lets readers follow references', async () => {
    agentsData.value = [{ id: 'edge-1', name: 'Restricted', status: 'online' }]
    currentActor.value = { permissions: ['resource.read', 'resource.write'] }
    const wrapper = mount(AgentsPage, {
      global: { stubs: { BaseModal: BaseModalStub, OperationStatusList: true, AgentJoinModal: true, AgentEditModal: true } }
    })
    expect(wrapper.find('[data-testid="agents-join-btn"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="agent-row-actions"]').exists()).toBe(true)
    currentActor.value = { permissions: ['resource.read'] }
    await nextTick()
    expect(wrapper.find('[data-testid="agent-row-actions"]').exists()).toBe(false)
    expect(wrapper.findComponent({ name: 'AgentFilterBar' }).props('canBulk')).toBe(false)
    await wrapper.get('[data-testid="agent-table-services"]').trigger('click')
    expect(routerPush).toHaveBeenCalledWith({ path: '/agents/edge-1', query: { tab: 'related' } })
    pageError.value = { status: 403 }
    agentsError.value = true
    await nextTick()
    expect(wrapper.text()).not.toContain('Restricted')
    expect(wrapper.find('[data-testid="agents-subtitle"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="agents-error"]').text()).toContain('已无法访问')
    wrapper.unmount()
  })

  it('refreshes the current nodes from the header without starting enrollment', async () => {
    agentsData.value = [{ id: 'edge-1', name: 'Edge', status: 'online' }]
    const wrapper = mount(AgentsPage, {
      global: { stubs: { BaseModal: BaseModalStub, OperationStatusList: true, AgentJoinModal: true, AgentEditModal: true } }
    })

    const header = wrapper.get('.page-header')
    expect(header.get('[data-testid="agents-join-btn"]').exists()).toBe(true)
    await header.get('[data-testid="agents-refresh"]').trigger('click')
    expect(refetchAgents).toHaveBeenCalledOnce()
    expect(createPkiEnrollmentToken).not.toHaveBeenCalled()
    expect(wrapper.findComponent({ name: 'AgentJoinModal' }).exists()).toBe(false)
  })

  it('opens and closes the shared join modal from the header', async () => {
    agentsData.value = [{ id: 'local', name: 'Local', is_local: true, status: 'online' }]
    const wrapper = shallowMount(AgentsPage, {
      global: { stubs: { BaseButton: BaseButtonStub, PageHeader: false } }
    })

    // Mounted lazily: nothing (token, system info) loads before first use.
    expect(wrapper.findComponent({ name: 'AgentJoinModal' }).exists()).toBe(false)

    await wrapper.get('[data-testid="agents-join-btn"]').trigger('click')
    const modal = wrapper.findComponent({ name: 'AgentJoinModal' })
    expect(modal.props('modelValue')).toBe(true)

    modal.vm.$emit('update:modelValue', false)
    await nextTick()
    expect(modal.props('modelValue')).toBe(false)
  })

  it('does not overlay a stale package snapshot after the monitor stream disconnects', async () => {
    routeQuery = { view: 'monitor' }
    const running = 'b'.repeat(64)
    agentsData.value = [{
      id: 'edge-1',
      status: 'online',
      runtime_package_version: '2.0.0',
      runtime_package_sha256: running,
      desired_package_sha256: running,
      package_sync_status: 'aligned'
    }]
    monitorData.value = [{
      id: 'edge-1',
      status: 'offline',
      runtime_package_version: '1.0.0',
      runtime_package_sha256: 'a'.repeat(64),
      desired_package_sha256: running,
      package_sync_status: 'pending'
    }]

    const wrapper = shallowMount(AgentsPage, {
      global: { stubs: { BaseModal: BaseModalStub } }
    })
    const card = wrapper.findComponent({ name: 'AgentMonitorCard' })
    expect(card.props('agent')).toMatchObject({
      runtime_package_version: '2.0.0',
      runtime_package_sha256: running,
      package_sync_status: 'aligned'
    })
  })

  it('keeps realtime liveness overlays while the monitor stream is active', async () => {
    routeQuery = { view: 'monitor' }
    agentsData.value = [{ id: 'edge-1', status: 'offline' }]
    monitorData.value = [{ id: 'edge-1', status: 'online' }]
    monitorActive.value = true

    const wrapper = shallowMount(AgentsPage, {
      global: { stubs: { BaseModal: BaseModalStub } }
    })
    expect(wrapper.findComponent({ name: 'AgentMonitorCard' }).props('agent')).toMatchObject({
      id: 'edge-1',
      status: 'online'
    })
  })

  it('separates load failure from the empty state and offers retry', async () => {
    agentsError.value = true
    const wrapper = shallowMount(AgentsPage, {
      global: { stubs: { BaseModal: BaseModalStub } }
    })

    const errorState = wrapper.findComponent({ name: 'ErrorState' })
    expect(errorState.exists()).toBe(true)
    expect(errorState.attributes('data-testid')).toBe('agents-error')
    expect(errorState.props('title')).toBe('节点列表加载失败')
    expect(wrapper.text()).not.toContain('暂无节点')

    errorState.vm.$emit('retry')
    expect(refetchAgents).toHaveBeenCalledTimes(1)
  })

  it('offers a join CTA from the genuine empty state', async () => {
    const wrapper = shallowMount(AgentsPage, {
      global: { stubs: { BaseModal: BaseModalStub, EmptyState: EmptyStateStub } }
    })

    expect(wrapper.find('[data-testid="agents-error"]').exists()).toBe(false)
    const cta = wrapper.find('[data-testid="agents-empty-join"]')
    expect(cta.exists()).toBe(true)

    await cta.trigger('click')
    expect(wrapper.findComponent({ name: 'AgentJoinModal' }).props('modelValue')).toBe(true)
  })

  it('defaults to compact rows and keeps the card grid as the optional view', async () => {
    agentsData.value = [{ id: 'edge-1', name: 'edge-1', status: 'online' }]
    const wrapper = shallowMount(AgentsPage, {
      global: { stubs: { BaseModal: BaseModalStub } }
    })
    expect(wrapper.findComponent({ name: 'AgentTable' }).exists()).toBe(true)
    expect(wrapper.findComponent({ name: 'AgentMonitorCard' }).exists()).toBe(false)

    wrapper.findComponent({ name: 'AgentFilterBar' }).vm.$emit('update:view', 'monitor')
    await nextTick()
    expect(wrapper.findComponent({ name: 'AgentTable' }).exists()).toBe(false)
    expect(wrapper.findComponent({ name: 'AgentMonitorCard' }).exists()).toBe(true)
    expect(localStorage.getItem('agent-list-view')).toBe('monitor')
  })

  it('triggers a manual refresh from the More menu', async () => {
    agentsData.value = [{ id: 'edge-1', status: 'online' }]
    const wrapper = shallowMount(AgentsPage, {
      global: { stubs: { BaseModal: BaseModalStub, AgentFilterBar: false, FilterToolbar: false, ListMoreMenu: false, teleport: true } }
    })

    await chooseMore(wrapper, 'item-refresh')
    expect(refetchAgents).toHaveBeenCalledTimes(1)
  })
})

describe('AgentsPage list UX', () => {
  beforeEach(() => {
    localStorage.clear()
    routeQuery = {}
    routerReplace.mockClear()
    refetchAgents.mockClear()
    agentsData = ref([])
    agentsError = ref(false)
    monitorData = ref([])
    monitorActive = ref(false)
    trafficSummariesData = ref({})
    trafficSummariesCalls = []
    createPkiEnrollmentToken.mockReset()
    createPkiEnrollmentToken.mockReturnValue(new Promise(() => {}))
  })

  it('shows failed and offline nodes first and one count per node status', async () => {
    agentsData.value = ['online', 'pending', 'failed', 'offline'].map(status => ({ id: status, name: status, status }))
    agentsData.value[0].config_blocked = 'needs_upgrade'
    const wrapper = mount(AgentsPage, {
      global: { stubs: { BaseModal: BaseModalStub, OperationStatusList: true, AgentEditModal: true } }
    })
    await flushPromises()
    expect(pageCalls.at(-1)).toMatchObject({ status: '', sort: 'status', page: 1 })
    const counts = wrapper.findAll('[data-testid^="agents-status-"]').map((item) => item.text())
    expect(counts).toEqual(['全部4', '未报异常1', '离线1', '同步失败1', '同步中1', '需升级1'])
    expect(wrapper.findAll('.node-states')).toHaveLength(1)
    expect(wrapper.find('.agent-upgrade-notice').exists()).toBe(false)
    expect(wrapper.get('[data-testid="agents-subtitle"]').text()).toContain('4 个节点 · 3 已连接')
    wrapper.unmount()
  })

  it('combines the independent connection, age, sync, upgrade and tag filters and clears them from the URL', async () => {
    routeQuery = { tag: 'west', connection: 'offline', offline_for: '86400', needs_upgrade: '1', view: 'list' }
    agentsData.value = [{ id: 'edge', name: 'Office', tags: ['west'], status: 'offline' }]
    const wrapper = mount(AgentsPage, {
      global: { stubs: { BaseModal: BaseModalStub, OperationStatusList: true, AgentEditModal: true, teleport: true } }
    })
    await wrapper.get('[data-testid="filter-toolbar-trigger"]').trigger('click')
    await wrapper.get('[data-field-key="sync"] button[data-value="failed"]').trigger('click')
    expect(pageCalls.at(-1)).toMatchObject({ tag: 'west', status: '', connection: 'offline', offlineFor: '86400', sync: 'failed', upgrade: '1', page: 1 })
    expect(routerReplace).toHaveBeenLastCalledWith({ query: expect.objectContaining({ needs_upgrade: '1', sync: 'failed', offline_for: '86400' }) })
    await wrapper.get('[data-field-key="connection"] button[data-value="online"]').trigger('click')
    expect(pageCalls.at(-1)).toMatchObject({ connection: 'online', offlineFor: '', sync: 'failed', upgrade: '1' })
    await wrapper.get('[data-testid="filter-toolbar-clear"]').trigger('click')
    expect(pageCalls.at(-1)).toMatchObject({ tag: '', connection: '', offlineFor: '', sync: '', upgrade: '' })
    expect(routerReplace.mock.calls.at(-1)[0].query).not.toHaveProperty('needs_upgrade')
    wrapper.unmount()
  })

  it('opens the correct row by stable ID even for duplicate names and missing impact data', async () => {
    agentsData.value = [
      { id: 'a', name: 'Office', related_services_count: 0 },
      { id: 'b', name: 'Office', services_count: { web: 1 } }
    ]
    const wrapper = mount(AgentsPage, { global: { stubs: { BaseModal: BaseModalStub, OperationStatusList: true, AgentEditModal: true } } })
    const related = id => wrapper.get(`[data-testid="agent-row-${id}"] [data-testid="agent-table-services"]`)
    expect(related('a').text()).toContain('0')
    expect(related('b').text()).toContain('未获取')
    await related('b').trigger('click')
    expect(routerPush).toHaveBeenLastCalledWith({ path: '/agents/b', query: { tab: 'related' } })
    await related('a').trigger('click')
    expect(routerPush).toHaveBeenLastCalledWith({ path: '/agents/a', query: { tab: 'related' } })
    wrapper.unmount()
  })

  it('keeps the sort of existing links and the direction chosen for status', async () => {
    agentsData.value = [{ id: 'us', name: 'Seattle', status: 'online' }]
    for (const [query, sort] of [
      [{ sort: 'last_seen_at', order: 'desc' }, '-last_seen_at'],
      [{ sort: 'http_rules_count' }, '-web_services_count'],
      [{ sort: 'status', order: 'desc' }, '-status'],
      [{ sort: 'bogus', order: 'desc' }, 'status']
    ]) {
      routeQuery = query
      const wrapper = shallowMount(AgentsPage, { global: { stubs: { BaseModal: BaseModalStub } } })
      expect(pageCalls.at(-1)).toMatchObject({ sort })
      wrapper.unmount()
    }
  })

  it('filters by a status count and sorts matching nodes at the server', async () => {
    agentsData.value = [
      { id: 'eu', name: 'Paris', status: 'offline' },
      { id: 'us', name: 'Seattle', status: 'online' }
    ]
    const wrapper = mount(AgentsPage, {
      global: { stubs: { BaseModal: BaseModalStub, OperationStatusList: true, AgentEditModal: true } }
    })
    const offline = wrapper.get('[data-testid="agents-status-offline"]')
    const sort = key => wrapper.get('[data-testid="agents-sort-' + key + '"]').trigger('click')
    await offline.trigger('click')
    expect(offline.attributes('aria-pressed')).toBe('true')
    expect(wrapper.find('[data-testid="agent-row-eu"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="agent-row-us"]').exists()).toBe(false)
    await sort('services')
    expect(pageCalls.at(-1)).toMatchObject({ status: 'offline', sort: '-services_count' })
    await sort('services')
    expect(pageCalls.at(-1)).toMatchObject({ status: 'offline', sort: 'services_count' })
    await sort('name')
    expect(pageCalls.at(-1)).toMatchObject({ status: 'offline', sort: 'name' })
    await offline.trigger('click')
    expect(pageCalls.at(-1)).toMatchObject({ status: '', sort: 'name' })
    expect(wrapper.find('[data-testid="agent-row-us"]').exists()).toBe(true)
    expect(routerReplace).toHaveBeenLastCalledWith({ query: expect.objectContaining({ sort: 'name', order: 'asc' }) })
    wrapper.unmount()
  })

  it('syncs the search term into the URL query and shows the filtered count', async () => {
    agentsData.value = [
      { id: 'edge-1', name: 'edge-1', status: 'online', last_seen_at: new Date().toISOString() },
      { id: 'core-1', name: 'core-1', status: 'online', last_seen_at: new Date().toISOString() }
    ]
    const wrapper = shallowMount(AgentsPage, {
      global: { stubs: { BaseModal: BaseModalStub, PageHeader: false } }
    })

    expect(wrapper.get('[data-testid="agents-subtitle"]').text()).toContain('2 个节点')

    await setSearch(wrapper, 'edge')
    await nextTick()
    await nextTick()

    expect(routerReplace).toHaveBeenCalledWith(expect.objectContaining({
      query: expect.objectContaining({ search: 'edge' })
    }))
    expect(wrapper.get('[data-testid="agents-subtitle"]').text()).toContain('筛选出 1 个节点')
    expect(pageCalls.at(-1)).toMatchObject({ q: 'edge', page: 1, pageSize: 20 })
  })

  it('offers the tag facet of the whole list, not only the tags of the visible page', async () => {
    routeQuery = { view: 'list', tag: 'gone' }
    agentsData.value = Array.from({ length: 25 }, (_, i) => ({
      id: `a${i}`,
      name: `agent-${String(i).padStart(2, '0')}`,
      status: i === 24 ? 'offline' : 'online',
      tags: i >= 20 ? ['late'] : ['early']
    }))
    const wrapper = shallowMount(AgentsPage, {
      global: { stubs: { BaseModal: BaseModalStub } }
    })
    await nextTick()

    expect(pageCalls.at(-1)).toMatchObject({ tag: 'gone', facets: ['tags'] })
    const bar = wrapper.findComponent({ name: 'AgentFilterBar' })
    // "late" only exists past the first page; the stale active tag stays removable.
    expect(bar.props('availableTags')).toEqual(['early', 'gone', 'late'])

    bar.vm.$emit('update:statusFilter', 'offline')
    await nextTick()
    await nextTick()
    expect(wrapper.findComponent({ name: 'AgentFilterBar' }).props('availableTags')).toEqual(['gone', 'late'])
  })

  it('omits unused filters for an empty installation and offers search once a node joins', async () => {
    const wrapper = shallowMount(AgentsPage, {
      global: { stubs: { BaseModal: BaseModalStub, EmptyState: EmptyStateStub } }
    })

    expect(wrapper.findComponent({ name: 'AgentFilterBar' }).exists()).toBe(false)
    agentsData.value = [{ id: 'local', name: 'Local', is_local: true, status: 'online' }]
    await nextTick()
    const bar = wrapper.findComponent({ name: 'AgentFilterBar' })
    expect(bar.exists()).toBe(true)
    expect(bar.props('searchQuery')).toBe('')
    expect(wrapper.find('.page-header input').exists()).toBe(false)
  })

  it('applies status filters emitted by the filter bar', async () => {
    routeQuery = { view: 'monitor' }
    agentsData.value = [
      { id: 'edge-1', name: 'edge-1', status: 'online', last_seen_at: new Date().toISOString() },
      { id: 'core-1', name: 'core-1', status: 'offline', last_seen_at: new Date().toISOString() }
    ]
    const wrapper = shallowMount(AgentsPage, {
      global: { stubs: { BaseModal: BaseModalStub } }
    })

    wrapper.findComponent({ name: 'AgentFilterBar' }).vm.$emit('update:statusFilter', 'offline')
    await nextTick()
    await nextTick()

    const cards = wrapper.findAllComponents({ name: 'AgentMonitorCard' })
    expect(cards).toHaveLength(1)
    expect(cards[0].props('agent').id).toBe('core-1')
    expect(routerReplace).toHaveBeenCalledWith(expect.objectContaining({
      query: expect.objectContaining({ status: 'offline' })
    }))
  })

  it('paginates the list view with ListPagination', async () => {
    routeQuery = { view: 'list' }
    agentsData.value = Array.from({ length: 25 }, (_, i) => ({
      id: `a${i}`,
      name: `agent-${i}`,
      status: 'online',
      last_seen_at: new Date(Date.now() - i * 60000).toISOString()
    }))
    const wrapper = shallowMount(AgentsPage, {
      global: { stubs: { BaseModal: BaseModalStub } }
    })

    const pagination = wrapper.findComponent({ name: 'ListPagination' })
    expect(pagination.exists()).toBe(true)
    expect(pagination.props('total')).toBe(25)
    expect(wrapper.findComponent({ name: 'AgentTable' }).props('agents')).toHaveLength(20)

    pagination.vm.$emit('update:page', 2)
    await nextTick()
    expect(wrapper.findComponent({ name: 'AgentTable' }).props('agents')).toHaveLength(5)
    expect(pagination.props('page')).toBe(2)
    expect(routerReplace).toHaveBeenLastCalledWith({ query: expect.objectContaining({ page: '2' }) })
  })

  it('caps the monitor grid at the same page size', async () => {
    routeQuery = { view: 'monitor' }
    agentsData.value = Array.from({ length: 22 }, (_, i) => ({
      id: `a${i}`,
      name: `agent-${i}`,
      status: 'online',
      last_seen_at: new Date(Date.now() - i * 60000).toISOString()
    }))
    const wrapper = shallowMount(AgentsPage, {
      global: { stubs: { BaseModal: BaseModalStub } }
    })

    expect(wrapper.findAllComponents({ name: 'AgentMonitorCard' })).toHaveLength(20)
    expect(wrapper.findComponent({ name: 'ListPagination' }).props('total')).toBe(22)
  })

  it('keeps the current page across background data refreshes with new array identities', async () => {
    routeQuery = { view: 'list' }
    const makeAgents = () => Array.from({ length: 25 }, (_, i) => ({
      id: `a${i}`,
      name: `agent-${i}`,
      status: 'online',
      last_seen_at: new Date(Date.now() - i * 60000).toISOString()
    }))
    agentsData.value = makeAgents()
    const wrapper = shallowMount(AgentsPage, {
      global: { stubs: { BaseModal: BaseModalStub, EmptyState: EmptyStateStub } }
    })

    const pagination = wrapper.findComponent({ name: 'ListPagination' })
    pagination.vm.$emit('update:page', 2)
    await nextTick()
    expect(pagination.props('page')).toBe(2)
    expect(wrapper.findComponent({ name: 'AgentTable' }).props('agents')).toHaveLength(5)

    // Simulate the 10s background poll / SSE merge: same content, but every
    // element is a fresh object so filteredAgents gets a brand-new array.
    agentsData.value = makeAgents().map(agent => ({ ...agent, last_seen_at: new Date().toISOString() }))
    await nextTick()
    await nextTick()

    expect(wrapper.findComponent({ name: 'ListPagination' }).props('page')).toBe(2)
    expect(wrapper.findComponent({ name: 'AgentTable' }).props('agents')).toHaveLength(5)

    // User-side filter input changes still reset to page 1.
    await setSearch(wrapper, 'agent-')
    await nextTick()
    await nextTick()
    expect(wrapper.findComponent({ name: 'ListPagination' }).props('page')).toBe(1)

    // A shrinking list clamps an out-of-range page back into range.
    await setSearch(wrapper, '')
    await nextTick()
    wrapper.findComponent({ name: 'ListPagination' }).vm.$emit('update:page', 2)
    await nextTick()
    agentsData.value = makeAgents().slice(0, 15)
    await nextTick()
    await nextTick()
    expect(wrapper.findComponent({ name: 'ListPagination' }).exists()).toBe(false)
    expect(wrapper.findComponent({ name: 'AgentTable' }).props('agents')).toHaveLength(15)
  })
})

describe('AgentsPage edit modal validation and dirty guard', () => {
  const EditBaseModalStub = {
    name: 'BaseModal',
    props: ['modelValue', 'title', 'subtitle', 'size', 'showFooter', 'closeOnClickModal', 'beforeClose', 'preventClose', 'dataTest', 'role', 'ariaDescribedby'],
    emits: ['update:modelValue', 'confirm'],
    template: '<div v-if="modelValue" class="modal-stub" :data-test="dataTest || undefined"><slot /><div v-if="showFooter" class="modal-footer"><slot name="footer" /></div></div>'
  }

  function mountAgentsForEdit(agentList) {
    routeQuery = { view: 'list' }
    agentsData.value = agentList
    return mount(AgentsPage, {
      global: {
        plugins: [[VueQueryPlugin, { queryClient: new QueryClient() }]],
        stubs: {
          BaseModal: EditBaseModalStub,
          AgentFilterBar: true,
          AgentMonitorCard: true,
          OperationStatusList: true,
          DeleteConfirmDialog: true,
          ListPagination: true,
          SkeletonList: true,
          EmptyState: EmptyStateStub,
          ErrorState: true,
          AgentTable: {
            name: 'AgentTable',
            props: ['agents', 'clickable'],
            emits: ['click', 'rename', 'delete'],
            template: '<div class="agent-table-stub"><button v-for="agent in agents" :key="agent.id" type="button" :data-testid="`trigger-edit-${agent.id}`" @click="$emit(\'rename\', agent)">编辑</button></div>'
          }
        }
      }
    })
  }

  beforeEach(() => {
    localStorage.clear()
    routeQuery = { view: 'list' }
    routerReplace.mockClear()
    refetchAgents.mockClear()
    updateAgentMutateAsync.mockReset()
    updateAgentMutateAsync.mockResolvedValue({})
    agentsData = ref([])
    agentsError = ref(false)
    monitorData = ref([])
    monitorActive = ref(false)
    trafficSummariesData = ref({})
    trafficSummariesCalls = []
    createPkiEnrollmentToken.mockReset()
    createPkiEnrollmentToken.mockReturnValue(new Promise(() => {}))
  })

  it('validates empty name and invalid or redacted outbound_proxy_url inline via FieldError without closing modal', async () => {
    const wrapper = mountAgentsForEdit([
      {
        id: 'edge-1',
        name: '边缘节点-01',
        is_local: false,
        outbound_proxy_url: 'socks://user:xxxxx@127.0.0.1:1080',
        tags: ['edge'],
        status: 'online',
        last_seen_at: new Date().toISOString()
      }
    ])

    await wrapper.get('[data-testid="trigger-edit-edge-1"]').trigger('click')
    await nextTick()

    const nameInput = wrapper.get('[data-testid="agents-edit-name"]')
    const proxyInput = wrapper.get('[data-testid="agents-edit-outbound"]')

    await nameInput.setValue('   ')
    await proxyInput.setValue('not-a-valid-url')
    await wrapper.get('[data-testid="agents-edit-save"]').trigger('click')
    await flushPromises()

    expect(updateAgentMutateAsync).not.toHaveBeenCalled()
    expect(wrapper.find('[data-testid="agents-edit-modal-body"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="agents-edit-name-error"]').text()).toContain('节点名称不能为空')
    expect(wrapper.get('[data-testid="agents-edit-outbound-error"]').text()).toContain('格式不正确')
    expect(proxyInput.element.value).toBe('not-a-valid-url')

    // Redacted password edited without re-entering keeps modal + draft open
    await nameInput.setValue('边缘节点-草稿')
    await proxyInput.setValue('socks://user:xxxxx@10.0.0.9:1080')
    await wrapper.get('[data-testid="agents-edit-save"]').trigger('click')
    await flushPromises()

    expect(updateAgentMutateAsync).not.toHaveBeenCalled()
    expect(wrapper.find('[data-testid="agents-edit-modal-body"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="agents-edit-name-error"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="agents-edit-outbound-error"]').text()).toContain('密码已隐藏')
    expect(nameInput.element.value).toBe('边缘节点-草稿')
    expect(proxyInput.element.value).toBe('socks://user:xxxxx@10.0.0.9:1080')

    // Valid values submit cleanly and close modal
    await proxyInput.setValue('socks://user:new-pass@10.0.0.9:1080')
    await wrapper.get('[data-testid="agents-edit-save"]').trigger('click')
    await flushPromises()

    expect(updateAgentMutateAsync).toHaveBeenCalledWith({
      agentId: 'edge-1',
      payload: expect.objectContaining({
        name: '边缘节点-草稿',
        outbound_proxy_url: 'socks://user:new-pass@10.0.0.9:1080'
      })
    })
    expect(wrapper.find('[data-testid="agents-edit-modal-body"]').exists()).toBe(false)
  })

  it('guards dirty edit modal close with ConfirmDialog while allowing clean immediate close', async () => {
    const wrapper = mountAgentsForEdit([
      {
        id: 'edge-1',
        name: '边缘节点-01',
        is_local: false,
        outbound_proxy_url: '',
        tags: [],
        status: 'online',
        last_seen_at: new Date().toISOString()
      }
    ])

    // Clean modal closes immediately
    await wrapper.get('[data-testid="trigger-edit-edge-1"]').trigger('click')
    await nextTick()
    await wrapper.get('[data-testid="agents-edit-cancel"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="agents-edit-modal-body"]').exists()).toBe(false)
    expect(wrapper.find('[data-test="agents-edit-unsaved-confirm"]').exists()).toBe(false)

    // Dirty modal opens ConfirmDialog; cancel retains draft, confirm discards and closes
    await wrapper.get('[data-testid="trigger-edit-edge-1"]').trigger('click')
    await nextTick()
    await wrapper.get('[data-testid="agents-edit-name"]').setValue('未保存草稿')
    await wrapper.get('[data-testid="agents-edit-cancel"]').trigger('click')
    await nextTick()

    const confirmDialog = wrapper.find('[data-test="agents-edit-unsaved-confirm"]')
    expect(confirmDialog.exists()).toBe(true)
    expect(confirmDialog.text()).toContain('有未保存的修改')

    await confirmDialog.get('[data-test="confirm-dialog-cancel"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-test="agents-edit-unsaved-confirm"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="agents-edit-modal-body"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="agents-edit-name"]').element.value).toBe('未保存草稿')

    // Escape/backdrop via beforeClose prompts and closes after confirm
    const editModal = wrapper.findAllComponents({ name: 'BaseModal' })
      .find((comp) => comp.props('dataTest') === 'agents-edit-modal')
    expect(editModal).toBeTruthy()
    const beforeClosePromise = editModal.props('beforeClose')('escape')
    await nextTick()
    await wrapper.get('[data-test="agents-edit-unsaved-confirm"] [data-test="confirm-dialog-confirm"]').trigger('click')
    await flushPromises()
    expect(await beforeClosePromise).toBe(true)
    editModal.vm.$emit('update:modelValue', false)
    await nextTick()
    expect(wrapper.find('[data-testid="agents-edit-modal-body"]').exists()).toBe(false)
  })
})

describe('AgentsPage bulk actions', () => {
  beforeEach(() => {
    localStorage.clear()
    routeQuery = { view: 'list' }
    refetchAgents.mockClear()
    apiDeleteAgent.mockReset().mockResolvedValue({ ok: true })
    agentsError = ref(false)
    monitorData = ref([])
    monitorActive = ref(false)
    trafficSummariesData = ref({})
    trafficSummariesCalls = []
    agentsData = ref([
      {
        id: 'local',
        name: 'Local Master',
        is_local: true,
        status: 'online',
        mode: 'master',
        last_seen_at: new Date().toISOString()
      },
      {
        id: 'edge-1',
        name: 'Edge 1',
        is_local: false,
        status: 'online',
        mode: 'agent',
        last_seen_at: new Date().toISOString()
      },
      {
        id: 'edge-2',
        name: 'Edge 2',
        is_local: false,
        status: 'offline',
        mode: 'agent',
        last_seen_at: new Date().toISOString()
      }
    ])
  })

  it('excludes the local node from bulk deletion and retries only failed remote nodes', async () => {
    apiDeleteAgent.mockResolvedValueOnce({ ok: true }).mockRejectedValueOnce(new Error('节点被占用'))

    const wrapper = mount(AgentsPage, {
      global: {
        stubs: {
          teleport: true,
          OperationStatusList: true,
          BaseModal: BaseModalStub,
          ConfirmDialog: true,
          DeleteConfirmDialog: {
            name: 'DeleteConfirmDialog',
            props: ['show', 'title', 'message', 'name', 'confirmText', 'loading', 'error'],
            emits: ['confirm', 'cancel'],
            template: `<div v-if="show" class="delete-stub">
              <span class="delete-stub__error">{{ error }}</span>
              <button class="delete-stub__confirm" @click="$emit('confirm')">confirm</button>
            </div>`
          }
        }
      }
    })
    await flushPromises()

    expect(wrapper.find('[data-testid="agents-push-config"]').exists()).toBe(false)

    await chooseMore(wrapper, 'bulk')
    expect(wrapper.get('[data-testid="agent-row-local"] input').element.disabled).toBe(true)
    await wrapper.get('[data-bulk-action="select-all"]').trigger('click')
    expect(wrapper.get('.bulk-action-bar').text()).toContain('已选 2 项')
    expect(wrapper.find('[data-bulk-action="apply"]').exists()).toBe(false)

    await wrapper.get('[data-bulk-action="delete"]').trigger('click')
    const dialog = wrapper.findAllComponents({ name: 'DeleteConfirmDialog' }).find(item => item.props('show'))
    expect(dialog.props('name')).toBe('Edge 1, Edge 2')
    await wrapper.get('.delete-stub__confirm').trigger('click')
    await flushPromises()

    expect(apiDeleteAgent).toHaveBeenCalledTimes(2)
    expect(apiDeleteAgent).not.toHaveBeenCalledWith('local')
    expect(refetchAgents).toHaveBeenCalled()
    expect(wrapper.get('.delete-stub__error').text()).toContain('已删除 1 项，失败 1 项：节点被占用')
    expect(wrapper.get('.bulk-action-bar').text()).toContain('已选 1 项')
    expect(wrapper.get('[data-testid="agent-row-edge-2"] input').element.checked).toBe(true)
    await wrapper.get('.delete-stub__confirm').trigger('click')
    await flushPromises()
    expect(apiDeleteAgent).toHaveBeenCalledTimes(3)
    expect(apiDeleteAgent).toHaveBeenLastCalledWith('edge-2')
    expect(wrapper.find('.delete-stub').exists()).toBe(false)
    expect(wrapper.find('.bulk-action-bar').exists()).toBe(false)
  })

  it('keeps the single delete dialog open with the same target on failure and prevents duplicate requests', async () => {
    apiDeleteAgent.mockRejectedValueOnce(new Error('节点被占用'))
    const wrapper = mount(AgentsPage, {
      global: { stubs: { OperationStatusList: true, BaseModal: BaseModalStub, teleport: true } }
    })
    await flushPromises()
    await wrapper.get('[data-testid="agent-row-local"] [data-testid="agent-row-actions"] button').trigger('click')
    expect(wrapper.findAll('[role="menuitem"]').map((item) => item.text())).toEqual(['编辑节点'])
    await wrapper.get('[data-testid="agent-row-local"] [data-testid="agent-row-actions"] button').trigger('click')
    await wrapper.get('[data-testid="agent-row-edge-1"] [data-testid="agent-row-actions"] button').trigger('click')
    await wrapper.get('[data-testid="base-action-menu-item-delete"]').trigger('click')
    const confirm = wrapper.get('.delete-dialog__btn--confirm')
    confirm.element.click()
    confirm.element.click()
    await flushPromises()
    expect(apiDeleteAgent).toHaveBeenCalledTimes(1)
    expect(wrapper.get('.delete-dialog__error').text()).toContain('节点被占用')
    expect(wrapper.get('.delete-dialog__highlight').text()).toBe('Edge 1')
    await confirm.trigger('click')
    await flushPromises()
    expect(apiDeleteAgent.mock.calls).toEqual([['edge-1'], ['edge-1']])
    expect(wrapper.find('.delete-dialog').exists()).toBe(false)
    wrapper.unmount()
  })
})

describe('AgentsPage service counts and needs_upgrade gate', () => {
  beforeEach(() => {
    localStorage.clear()
    sessionStorage.clear()
    routeQuery = {}
    routerPush.mockClear()
    routerReplace.mockClear()
    refetchAgents.mockClear()
    agentsError = ref(false)
    monitorData = ref([])
    monitorActive = ref(false)
    trafficSummariesData = ref({})
    trafficSummariesCalls = []
    agentsData = ref([
      {
        id: 'local',
        name: 'Local Master',
        is_local: true,
        status: 'online',
        mode: 'local',
        services_count: { web: 5, port: 2 },
        config_blocked: '',
        last_seen_at: new Date().toISOString()
      },
      {
        id: 'edge-old',
        name: 'HK Legacy',
        is_local: false,
        status: 'online',
        mode: 'pull',
        version: '0.9.4',
        services_count: { web: 3, port: 1 },
        config_blocked: 'needs_upgrade',
        last_seen_at: new Date().toISOString()
      }
    ])
  })

  it('limits upgrade previews and links to nodes matching the current search, mode and tag', async () => {
    routeQuery = { search: 'legacy', mode: 'pull', tag: 'edge', status: 'upgrade' }
    const legacy = agentsData.value[1]
    legacy.tags = ['edge']
    agentsData.value.push(
      { ...legacy, id: 'other', name: 'Paris' },
      { ...legacy, id: 'master', name: 'US Legacy', mode: 'master' },
      { ...legacy, id: 'core', name: 'JP Legacy', tags: ['core'] }
    )
    const wrapper = mount(AgentsPage, {
      global: { stubs: { BaseModal: BaseModalStub, OperationStatusList: true, AgentEditModal: true } }
    })
    await flushPromises()
    expect(wrapper.get('[data-testid="agents-status-upgrade"]').text()).toContain('1')
    await wrapper.get('[data-testid="agents-upgrade-guide-btn"]').trigger('click')
    const guide = wrapper.get('[data-testid="agent-upgrade-guide-body"]').text()
    expect(guide).toContain('HK Legacy')
    expect(guide).not.toMatch(/Paris|US Legacy|JP Legacy/)
    wrapper.unmount()
  })

  it('opens the entire filtered upgrade list when more than 100 nodes need an upgrade', async () => {
    routeQuery = { upgrade: '1', page: '3', mode: 'pull', tag: 'edge', search: 'legacy', view: 'monitor' }
    const legacy = agentsData.value[1]
    agentsData.value = Array.from({ length: 114 }, (_, i) => ({
      ...legacy, id: 'node-' + i, name: 'Legacy ' + i, tags: ['edge']
    }))
    const wrapper = mount(AgentsPage, {
      global: { stubs: { BaseModal: BaseModalStub, OperationStatusList: true, AgentEditModal: true } }
    })
    await flushPromises()
    expect(wrapper.findAll('[data-testid="agent-upgrade-guide-node"]')).toHaveLength(100)
    await wrapper.get('[data-testid="upgrade-view-all"]').trigger('click')
    await flushPromises()
    expect(routerReplace).toHaveBeenLastCalledWith({
      query: { mode: 'pull', tag: 'edge', search: 'legacy', view: 'monitor', status: 'upgrade' }
    })
    expect(wrapper.getComponent({ name: 'AgentUpgradeGuideModal' }).props('modelValue')).toBe(false)
    wrapper.unmount()
  })

  it('offers the summary upgrade guide only with the needs-upgrade filter', async () => {
    routeQuery = { view: 'monitor' }
    const wrapper = mount(AgentsPage, {
      global: {
        stubs: {
          OperationStatusList: true,
          BaseModal: {
            name: 'BaseModal',
            props: ['modelValue', 'title', 'subtitle', 'showFooter'],
            emits: ['update:modelValue'],
            template: '<div v-if="modelValue" class="modal-stub"><slot /><slot name="footer" /></div>'
          }
        }
      }
    })
    await flushPromises()

    const subtitle = wrapper.get('[data-testid="agents-subtitle"]').text()
    expect(subtitle).toContain('2 个节点 · 2 已连接')
    expect(wrapper.find('[data-testid="monitor-card-needs-upgrade"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="agents-upgrade-guide-btn"]').exists()).toBe(false)

    await wrapper.get('[data-testid="agents-status-upgrade"]').trigger('click')
    await flushPromises()
    expect(wrapper.findAllComponents({ name: 'AgentMonitorCard' })).toHaveLength(1)
    expect(wrapper.get('[data-testid="agents-upgrade-guide-btn"]').text()).toContain('查看升级指引')

    await wrapper.get('[data-testid="agents-upgrade-guide-btn"]').trigger('click')
    await nextTick()
    expect(wrapper.find('[data-testid="agent-upgrade-guide-body"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="agent-upgrade-guide-body"]').text()).toContain('HK Legacy')
    expect(wrapper.get('[data-testid="agent-upgrade-guide-body"]').text()).toContain('0.9.4')
  })

  it('auto-opens the upgrade guide modal when ?upgrade=1 is present and cleans the URL on close', async () => {
    routeQuery = { upgrade: '1' }
    const wrapper = mount(AgentsPage, {
      global: {
        stubs: {
          OperationStatusList: true,
          BaseModal: {
            name: 'BaseModal',
            props: ['modelValue', 'title', 'subtitle', 'showFooter'],
            emits: ['update:modelValue'],
            template: '<div v-if="modelValue" class="modal-stub"><slot /><slot name="footer" /></div>'
          }
        }
      }
    })
    await flushPromises()

    expect(wrapper.find('[data-testid="agent-upgrade-guide-body"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="agent-upgrade-guide-body"]').text()).toContain('HK Legacy')

    wrapper.findComponent({ name: 'AgentUpgradeGuideModal' }).vm.$emit('update:modelValue', false)
    await nextTick()
    expect(wrapper.find('[data-testid="agent-upgrade-guide-body"]').exists()).toBe(false)
    expect(routerReplace).toHaveBeenCalledWith({ query: {} })
  })

  it('navigates to node detail from ?upgrade=1 modal without cancelling push via router.replace', async () => {
    routeQuery = { upgrade: '1' }
    const wrapper = mount(AgentsPage, {
      global: {
        stubs: {
          OperationStatusList: true,
          BaseModal: {
            name: 'BaseModal',
            props: ['modelValue', 'title', 'subtitle', 'showFooter'],
            emits: ['update:modelValue'],
            template: '<div v-if="modelValue" class="modal-stub"><slot /><slot name="footer" /></div>'
          }
        }
      }
    })
    await flushPromises()

    expect(wrapper.find('[data-testid="agent-upgrade-guide-body"]').exists()).toBe(true)
    await wrapper.get('.upgrade-guide__node-link').trigger('click')
    await nextTick()
    await flushPromises()

    expect(wrapper.find('[data-testid="agent-upgrade-guide-body"]').exists()).toBe(false)
    expect(routerPush).toHaveBeenCalledWith('/agents/edge-old')
    expect(routerReplace).not.toHaveBeenCalled()
  })

  it('keeps the upgrade guide reachable while the list is filtered by needs-upgrade', async () => {
    routeQuery = { status: 'upgrade' }
    const wrapper = mount(AgentsPage, {
      global: { stubs: { OperationStatusList: true, BaseModal: true } }
    })
    await flushPromises()
    expect(wrapper.get('[data-testid="agents-status-upgrade"]').attributes('aria-pressed')).toBe('true')
    expect(wrapper.findAll('.agent-table__row')).toHaveLength(1)
    expect(wrapper.find('[data-testid="agents-upgrade-guide-btn"]').exists()).toBe(true)

    wrapper.findComponent({ name: 'AgentFilterBar' }).vm.$emit('update:statusFilter', 'offline')
    await flushPromises()
    expect(wrapper.find('[data-testid="agents-upgrade-guide-btn"]').exists()).toBe(false)
  })

  it('shows services_count and needs_upgrade badge in AgentTable list view', async () => {
    routeQuery = { view: 'list' }
    const wrapper = mount(AgentsPage, {
      global: {
        stubs: {
          OperationStatusList: true,
          BaseModal: true
        }
      }
    })
    await flushPromises()

    expect(wrapper.find('[data-testid="agent-table-needs-upgrade"]').exists()).toBe(true)
    const servicesCells = wrapper.findAll('[data-testid="agent-table-services"]').map((cell) => cell.text())
    expect(servicesCells.some((text) => text.includes('5 网站') && text.includes('2 端口'))).toBe(true)
    expect(servicesCells.some((text) => text.includes('3 网站') && text.includes('1 端口'))).toBe(true)
  })
})

describe('AgentTable rows', () => {
  function mountTable(agent) {
    return mount(AgentTable, { props: { agents: [{ id: 'edge-1', name: 'edge-1', status: 'online', ...agent }] } })
  }

  it('shows heartbeat age and rejects future or missing evidence', () => {
    const lastSeen = new Date(Date.now() - 3 * 3600 * 1000).toISOString()
    expect(mountTable({ last_seen_at: lastSeen }).get('[data-testid="agent-table-heartbeat"]').text()).toBe('3 小时前')
    expect(mountTable({ status: 'offline', last_seen_at: new Date(Date.now() + 100000).toISOString() }).text()).toContain('未获取上次在线时间')
    const offlineRow = mountTable({ status: 'offline', last_seen_at: lastSeen })
    expect(offlineRow.get('[data-testid="agent-table-last-seen"]').text()).toBe('3 小时前')
    expect(offlineRow.get('.agent-status-badge').classes()).toContain('agent-status-badge--danger')
    expect(mountTable({ status: 'offline' }).get('[data-testid="agent-table-last-seen"]').text()).toBe('未获取上次在线时间')
  })

  it('shows a failed sync as a warning with the first line of its message', () => {
    const row = mountTable({ last_apply_status: 'failed', version: '1.0.0', last_apply_message: '\nport 443 in use\nstack trace' })
    expect(row.get('.agent-status-badge').text()).toBe('同步失败')
    expect(row.get('.agent-status-badge').classes()).toContain('agent-status-badge--warning')
    const reason = row.get('[data-testid="agent-table-sync-reason"]')
    expect(reason.text()).toBe('port 443 in use')
    expect(reason.attributes('title')).toContain('stack trace')
    // Without a message the version keeps its place.
    expect(mountTable({ last_apply_status: 'failed', version: '1.0.0' }).get('[data-testid="agent-table-version"]').text()).toBe('v1.0.0')
  })

  it('says no data instead of drawing an empty bar, and keeps a real 0%', () => {
    const meter = (row, key) => row.get(`[data-testid="agent-table-meter-${key}"]`)
    const partial = mountTable({ metrics: { cpu_usage_percent: 0, memory_usage_percent: null, disk_usage_percent: 40 } })
    expect(meter(partial, 'cpu').text()).toContain('0%')
    expect(meter(partial, 'cpu').find('.agent-table__meter-track').exists()).toBe(true)
    expect(meter(partial, 'mem').text()).toContain('无数据')
    expect(meter(partial, 'mem').find('.agent-table__meter-track').exists()).toBe(false)
    expect(meter(partial, 'disk').text()).toContain('40%')

    // Offline nodes may still carry their last readings.
    const offline = mountTable({ status: 'offline', metrics: { cpu_usage_percent: 12, memory_usage_percent: 30, disk_usage_percent: 40 } })
    expect(offline.find('[data-testid="agent-table-resources"]').exists()).toBe(false)
    expect(offline.find('.agent-table__meter-track').exists()).toBe(false)
  })

  it('shows the service total and keeps the split for screen readers and the tooltip', () => {
    const cell = mountTable({ related_services_count: 8, services_count: { web: 5, port: 2 } }).get('[data-testid="agent-table-services"]')
    expect(cell.get('[aria-hidden="true"]').text()).toContain('8')
    expect(cell.text()).toContain('入口 7')
    expect(cell.attributes('title')).toBe('5 网站 · 2 端口')
    expect(cell.get('.visually-hidden').text()).toBe('5 网站 · 2 端口')
  })

  it('prefers the DDNS domain over the agent URL and leaves the DDNS status out', () => {
    const wrapper = mountTable({
      agent_url: 'http://192.0.2.115:8080',
      ddns_domain: 'nosla-sjc.example.com',
      last_seen_ip: '192.0.2.115',
      ddns_status: { status: 'idle' }
    })
    expect(wrapper.get('.agent-table__endpoint').text()).toBe('nosla-sjc.example.com')
    expect(wrapper.text()).not.toContain('待解析')
    expect(mountTable({ last_seen_ip: '203.0.113.10' }).get('.agent-table__endpoint').text()).toBe('203.0.113.10')
  })

  it('collapses several DDNS domains to the first one and a count, with the full list in the tooltip', () => {
    const address = mountTable({ ddns_domain: '*.dmit.sakullla.cyou, sub.sakullla.cyou' }).get('.agent-table__address')
    expect(address.get('.agent-table__endpoint').text()).toBe('*.dmit.sakullla.cyou')
    expect(address.text()).toContain('+1')
    expect(address.attributes('title')).toBe('*.dmit.sakullla.cyou, sub.sakullla.cyou')
    expect(mountTable({ ddns_domain: 'edge.example.com' }).get('.agent-table__address').text()).toBe('edge.example.com')
  })

  it('wires monitor stream and page-scoped traffic summaries into list view and renders resource bars & quota states', async () => {
    localStorage.clear()
    routeQuery = { view: 'list' }
    agentsData = ref([
      {
        id: 'edge-1',
        name: 'Edge HK',
        status: 'online',
        version: '1.4.0',
        tags: ['edge', 'hk', 'media'],
        services_count: { web: 4, port: 1 },
        last_seen_at: new Date().toISOString()
      },
      {
        id: 'edge-2',
        name: 'Edge Unlimited',
        status: 'online',
        last_seen_at: new Date().toISOString()
      },
      {
        id: 'edge-3',
        name: 'Edge Blocked',
        status: 'online',
        last_seen_at: new Date().toISOString()
      },
      {
        id: 'edge-4',
        name: 'Edge Zero Quota',
        status: 'online',
        last_seen_at: new Date().toISOString()
      },
      {
        id: 'edge-5',
        name: 'Edge Idle',
        status: 'online',
        last_seen_at: new Date().toISOString()
      }
    ])
    monitorData = ref([
      {
        id: 'edge-1',
        status: 'online',
        metrics: {
          cpu_usage_percent: 42.3,
          cpu_used_cores: 1.7,
          cpu_total_cores: 4,
          memory_usage_percent: 76.2,
          memory_used_bytes: 3 * 1024 ** 3,
          memory_total_bytes: 4 * 1024 ** 3,
          disk_usage_percent: 91.4,
          disk_used_bytes: 91 * 1024 ** 3,
          disk_total_bytes: 100 * 1024 ** 3
        }
      }
    ])
    monitorActive = ref(true)
    // Match real GET /traffic-summaries (TrafficSummaryLite) contract:
    // used_bytes, quota_bytes, remaining_bytes, blocked, direction, cycle_start, cycle_end.
    trafficSummariesData = ref({
      'edge-1': {
        used_bytes: 250 * 1024 ** 3,
        quota_bytes: 500 * 1024 ** 3,
        remaining_bytes: 250 * 1024 ** 3,
        blocked: false,
        direction: 'both',
        cycle_start: '2026-05-01T00:00:00Z',
        cycle_end: '2026-06-01T00:00:00Z'
      },
      'edge-2': {
        used_bytes: 120 * 1024 ** 3,
        quota_bytes: null,
        remaining_bytes: null,
        blocked: false,
        direction: 'both',
        cycle_start: '2026-05-01T00:00:00Z',
        cycle_end: '2026-06-01T00:00:00Z'
      },
      'edge-3': {
        used_bytes: 1.5 * 1024 ** 3,
        quota_bytes: 1 * 1024 ** 3,
        remaining_bytes: 0,
        blocked: true,
        direction: 'both',
        cycle_start: '2026-05-01T00:00:00Z',
        cycle_end: '2026-06-01T00:00:00Z'
      },
      'edge-4': {
        used_bytes: 1024,
        quota_bytes: 0,
        remaining_bytes: 0,
        blocked: false,
        direction: 'both',
        cycle_start: '2026-05-01T00:00:00Z',
        cycle_end: '2026-06-01T00:00:00Z'
      }
    })
    trafficSummariesCalls = []

    const wrapper = mount(AgentsPage, {
      global: { stubs: { OperationStatusList: true, AgentFilterBar: true, BaseModal: BaseModalStub } }
    })
    await flushPromises()

    expect(unref(monitorStreamLastOptions?.enabled)).toBe(true)
    expect(trafficSummariesCalls.at(-1).getIds()).toEqual(['edge-1', 'edge-2', 'edge-3', 'edge-4', 'edge-5'])

    // Limited quota node: shows used, / quota, and quota progress bar
    const row1 = wrapper.get('[data-testid="agent-row-edge-1"]')
    expect(row1.get('[data-testid="agent-table-version"]').text()).toBe('v1.4.0')
    expect(row1.get('[data-testid="agent-table-meter-cpu"]').text()).toContain('42%')
    expect(row1.get('[data-testid="agent-table-meter-cpu"] .agent-table__meter-fill').classes()).toContain('agent-table__meter-fill--primary')
    expect(row1.get('[data-testid="agent-table-meter-mem"]').text()).toContain('76%')
    expect(row1.get('[data-testid="agent-table-meter-mem"] .agent-table__meter-fill').classes()).toContain('agent-table__meter-fill--warning')
    expect(row1.get('[data-testid="agent-table-meter-disk"]').text()).toContain('91%')
    expect(row1.get('[data-testid="agent-table-meter-disk"] .agent-table__meter-fill').classes()).toContain('agent-table__meter-fill--danger')
    const traffic1 = row1.get('[data-testid="agent-table-traffic"]')
    expect(traffic1.text()).toContain('250.0 GiB')
    expect(traffic1.text()).toContain('/ 500.0 GiB')
    expect(traffic1.text()).not.toContain('无限制')
    expect(traffic1.find('.agent-table__quota-track').exists()).toBe(true)
    expect(traffic1.get('.agent-table__quota-fill').attributes('style')).toContain('width: 50%')

    // Unlimited node: shows used + 无限制 and no progress bar
    const row2 = wrapper.get('[data-testid="agent-row-edge-2"]')
    const traffic2 = row2.get('[data-testid="agent-table-traffic"]')
    expect(traffic2.text()).toContain('120.0 GiB')
    expect(traffic2.text()).toContain('无限制')
    expect(traffic2.find('.agent-table__quota-track').exists()).toBe(false)

    // Blocked node: shows used + 已阻断 badge + danger progress bar
    const row3 = wrapper.get('[data-testid="agent-row-edge-3"]')
    const traffic3 = row3.get('[data-testid="agent-table-traffic"]')
    expect(traffic3.text()).toContain('1.50 GiB')
    expect(traffic3.get('.agent-table__traffic-blocked').text()).toBe('已阻断')
    expect(traffic3.get('.agent-table__quota-fill').classes()).toContain('agent-table__meter-fill--danger')

    // Zero-byte quota node: treated as configured quota (0 B), NOT unlimited
    const row4 = wrapper.get('[data-testid="agent-row-edge-4"]')
    const traffic4 = row4.get('[data-testid="agent-table-traffic"]')
    expect(traffic4.text()).toContain('1.00 KiB')
    expect(traffic4.text()).toContain('/ 0 B')
    expect(traffic4.text()).not.toContain('无限制')
    expect(traffic4.get('.agent-table__quota-fill').attributes('style')).toContain('width: 100%')
    expect(traffic4.get('.agent-table__quota-fill').classes()).toContain('agent-table__meter-fill--danger')

    // Node with no metrics or traffic summary yet -> graceful fallback
    const row5 = wrapper.get('[data-testid="agent-row-edge-5"]')
    expect(row5.get('[data-testid="agent-table-resources"]').text().match(/无数据/g)).toHaveLength(3)
    expect(row5.get('[data-testid="agent-table-traffic"]').text()).toBe('—')
  })

  it('also accepts legacy monthly_quota_bytes when passed directly to AgentTable', () => {
    const wrapper = mount(AgentTable, {
      props: {
        agents: [{ id: 'edge-legacy', name: 'Legacy', status: 'online' }],
        trafficSummaries: {
          'edge-legacy': {
            used_bytes: 100 * 1024 ** 3,
            monthly_quota_bytes: 200 * 1024 ** 3,
            blocked: false
          }
        }
      }
    })
    const traffic = wrapper.get('[data-testid="agent-table-traffic"]')
    expect(traffic.text()).toContain('100.0 GiB')
    expect(traffic.text()).toContain('/ 200.0 GiB')
    expect(traffic.get('.agent-table__quota-fill').attributes('style')).toContain('width: 50%')
  })

  it('enables traffic summaries in monitor card view and passes trafficSummary to AgentMonitorCard', async () => {
    localStorage.clear()
    routeQuery = { view: 'monitor' }
    agentsData = ref([
      {
        id: 'edge-card-1',
        name: 'Edge Card 1',
        status: 'online',
        version: '1.5.0',
        services_count: { web: 2, port: 3 },
        last_seen_at: new Date().toISOString()
      }
    ])
    monitorData = ref([
      {
        id: 'edge-card-1',
        status: 'online',
        metrics: { cpu_usage_percent: 30, memory_usage_percent: 45, disk_usage_percent: 20 }
      }
    ])
    monitorActive = ref(true)
    trafficSummariesData = ref({
      'edge-card-1': {
        used_bytes: 150 * 1024 ** 3,
        quota_bytes: 500 * 1024 ** 3,
        blocked: false
      }
    })
    trafficSummariesCalls = []

    const wrapper = mount(AgentsPage, {
      global: { stubs: { OperationStatusList: true, AgentFilterBar: true, BaseModal: BaseModalStub } }
    })
    await flushPromises()

    const lastCall = trafficSummariesCalls.at(-1)
    expect(unref(lastCall.options.enabled)).toBe(true)
    expect(lastCall.getIds()).toEqual(['edge-card-1'])
    const card = wrapper.get('[data-testid="agent-monitor-grid"]')
    expect(card.get('[data-testid="monitor-card-services"]').text()).toContain('5')
    expect(card.get('[data-testid="monitor-card-traffic"]').text()).toContain('150.0 GiB')
    expect(card.get('[data-testid="monitor-card-traffic"]').text()).toContain('/ 500.0 GiB')
    expect(card.get('[data-testid="monitor-card-quota-track"] .agent-monitor-card__quota-fill').attributes('style')).toContain('width: 30%')
  })

  it('injects semantic <wbr> soft breakpoints into long agent names and endpoints in table rows and monitor cards', async () => {
    const longAgent = {
      id: 'edge-long-1',
      name: 'edge.sntp.nosla.953699.xyz',
      is_local: false,
      status: 'online',
      mode: 'pull',
      agent_url: 'https://edge.sntp.nosla.953699.xyz:8443',
      version: 'v0.12.3-rc.1',
      last_seen_at: new Date().toISOString()
    }

    const tableWrapper = mount(AgentTable, {
      props: { agents: [longAgent], showActions: false }
    })
    const tableRow = tableWrapper.get('[data-testid="agent-row-edge-long-1"]')
    const tableName = tableRow.get('.agent-table__name')
    const tableEndpoint = tableRow.get('.agent-table__endpoint')
    expect(tableName.text()).toBe('edge.sntp.nosla.953699.xyz')
    expect(tableName.findAll('wbr').length).toBeGreaterThan(0)
    expect(tableName.element.innerHTML).toContain('953699.xyz')
    expect(tableEndpoint.findAll('wbr').length).toBeGreaterThan(0)

    const cardWrapper = mount(AgentMonitorCard, {
      props: { agent: longAgent, showActions: true }
    })
    const cardName = cardWrapper.get('[data-testid="monitor-card-name"]')
    expect(cardName.text()).toBe('edge.sntp.nosla.953699.xyz')
    expect(cardName.findAll('wbr').length).toBeGreaterThan(0)
    expect(cardName.element.innerHTML).toContain('953699.xyz')

    // Selectable mode disables actionsEnabled so AgentMonitorCard renders the fallback endpoint span
    const selectableCardWrapper = mount(AgentMonitorCard, {
      props: { agent: longAgent, showActions: true, selectable: true }
    })
    const selectableName = selectableCardWrapper.get('[data-testid="monitor-card-name"]')
    const fallbackEndpoint = selectableCardWrapper.get('.agent-monitor-card__endpoint')
    expect(selectableName.findAll('wbr').length).toBeGreaterThan(0)
    expect(fallbackEndpoint.findAll('wbr').length).toBeGreaterThan(0)
  })
})

describe('AgentsPage en-US zero-leak', () => {
  useEnglishLocale()

  beforeEach(() => {
    localStorage.clear()
    sessionStorage.clear()
    routeQuery = {}
    agentsError = ref(false)
    monitorData = ref([])
    monitorActive = ref(false)
    trafficSummariesData = ref({})
    trafficSummariesCalls = []
    agentsData = ref([
      {
        id: 'local',
        name: 'Local Node',
        is_local: true,
        status: 'online',
        mode: 'local',
        services_count: { web: 2, port: 1 },
        config_blocked: '',
        last_seen_at: new Date().toISOString()
      },
      {
        id: 'edge-hk',
        name: 'HK Edge',
        is_local: false,
        status: 'online',
        mode: 'pull',
        version: '0.9.4',
        services_count: { web: 1, port: 0 },
        config_blocked: 'needs_upgrade',
        last_seen_at: new Date().toISOString()
      }
    ])
  })

  it('renders header, upgrade hint, list view, and upgrade guide modal without Chinese', async () => {
    routeQuery = { status: 'upgrade' }
    const wrapper = mount(AgentsPage, {
      global: {
        stubs: {
          OperationStatusList: true,
          AgentFilterBar: true,
          BaseModal: {
            name: 'BaseModal',
            props: ['modelValue', 'title', 'subtitle', 'showFooter'],
            emits: ['update:modelValue'],
            template: '<div v-if="modelValue"><div class="modal-title">{{ title }}</div><div class="modal-sub">{{ subtitle }}</div><slot /><slot name="footer" /></div>'
          }
        }
      }
    })
    await flushPromises()

    expect(collectLeakedChinese(wrapper.element)).toEqual([])

    await wrapper.get('[data-testid="agents-upgrade-guide-btn"]').trigger('click')
    await nextTick()
    expect(collectLeakedChinese(wrapper.element)).toEqual([])
  })
})
