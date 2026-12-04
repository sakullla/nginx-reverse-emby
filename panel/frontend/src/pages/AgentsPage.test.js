import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, shallowMount } from '@vue/test-utils'
import { nextTick, ref } from 'vue'
import AgentsPage from './AgentsPage.vue'
import { DOC_LINKS } from '../constants/docLinks'

const createPkiEnrollmentToken = vi.fn()
let agentsData
let agentsError
let monitorData
let monitorActive
let routeQuery
const routerReplace = vi.fn()
const refetchAgents = vi.fn()

vi.mock('vue-router', () => ({
  useRouter: () => ({ push: vi.fn(), replace: routerReplace }),
  useRoute: () => ({ query: routeQuery })
}))

vi.mock('../hooks/useAgents', () => ({
  useAgents: () => ({
    data: agentsData,
    isLoading: ref(false),
    isError: agentsError,
    isFetching: ref(false),
    refetch: refetchAgents
  }),
  useUpdateAgent: () => ({ mutateAsync: vi.fn(), isPending: ref(false) }),
  useDeleteAgent: () => ({ mutateAsync: vi.fn(), isPending: ref(false) })
}))

vi.mock('../hooks/useAgentMonitorStream', () => ({
  useAgentMonitorStream: () => ({ data: monitorData, active: monitorActive })
}))

// Real filter hook so URL/query integration stays covered here.
vi.mock('../hooks/useAgentFilters', async (importOriginal) => {
  const actual = await importOriginal()
  return {
    useAgentFilters: (agents) => actual.useAgentFilters(agents)
  }
})

vi.mock('../api', () => ({
  fetchSystemInfo: vi.fn().mockResolvedValue({ master_register_token: 'fixed-token' }),
  applyConfig: vi.fn()
}))

vi.mock('../api/pki', () => ({
  createPkiEnrollmentToken: (...args) => createPkiEnrollmentToken(...args)
}))

vi.mock('../context/AgentContext', () => ({
  useAgent: () => ({ selectedAgentId: ref('') })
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

const EmptyStateStub = {
  name: 'EmptyState',
  props: ['title', 'description'],
  template: '<div class="empty-state-stub"><slot name="icon" /><slot /><slot name="action" /></div>'
}

async function setSearch(wrapper, value) {
  const bar = wrapper.findComponent({ name: 'AgentFilterBar' })
  bar.vm.$emit('update:searchQuery', value)
  await nextTick()
}

describe('AgentsPage join modal', () => {
  beforeEach(() => {
    localStorage.clear()
    routeQuery = {}
    routerReplace.mockClear()
    refetchAgents.mockClear()
    agentsData = ref([])
    agentsError = ref(false)
    monitorData = ref([])
    monitorActive = ref(false)
    createPkiEnrollmentToken.mockReset()
    createPkiEnrollmentToken.mockReturnValue(new Promise(() => {}))
  })

  it('links the page header to the nodes documentation', () => {
    const wrapper = shallowMount(AgentsPage, {
      global: { stubs: { BaseModal: BaseModalStub } }
    })

    const link = wrapper.get('.agents-page__docs-link')
    expect(link.attributes('href')).toBe(DOC_LINKS.agents)
    expect(link.attributes('target')).toBe('_blank')
    expect(link.attributes('rel')).toBe('noopener')
  })

  it('can close while an enrollment-token request is still pending', async () => {
    const wrapper = shallowMount(AgentsPage, {
      global: { stubs: { BaseModal: BaseModalStub } }
    })

    const joinButton = wrapper.findAll('button').find((button) => button.text().includes('加入节点'))
    await joinButton.trigger('click')

    const modal = wrapper.findComponent(BaseModalStub)
    expect(modal.props('modelValue')).toBe(true)
    expect(modal.props('closeOnClickModal')).toBe(true)
    expect(createPkiEnrollmentToken).toHaveBeenCalledTimes(1)

    modal.vm.$emit('update:modelValue', false)
    await wrapper.vm.$nextTick()
    expect(modal.props('modelValue')).toBe(false)
  })

  it.each([
    ['http://panel.example:8080/edge', true],
    ['https://panel.example/edge', false]
  ])('uses the full trusted Agent address %s in the join command', async (master, localInstall) => {
    const fingerprint = 'a'.repeat(64)
    createPkiEnrollmentToken.mockResolvedValue({
      token: 'one-time-token',
      control_ca_sha256: fingerprint,
      control_master_url: master,
      expires_at: '2030-01-01T00:00:00Z'
    })
    const wrapper = shallowMount(AgentsPage, {
      global: { stubs: { BaseModal: BaseModalStub } }
    })

    try {
      await wrapper.findAll('button').find((button) => button.text() === '加入节点').trigger('click')
      await flushPromises()
      const command = wrapper.get('.join-command-line').text()
      expect(command).toContain("--master-url '" + master + "'")
      expect(command).toContain("--control-ca-sha256 '" + fingerprint + "'")
      if (localInstall) {
        expect(command).toMatch(/^sh \.\/join-agent\.sh /)
      } else {
        expect(command).toContain("--proto '=https' --proto-redir '=https'")
        expect(command).toContain("--asset-base-url '" + master + "/panel-api/public/agent-assets'")
      }
    } finally {
      wrapper.unmount()
    }
  })

  it('does not overlay a stale package snapshot after the monitor stream disconnects', async () => {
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
    expect(wrapper.findComponent(BaseModalStub).props('modelValue')).toBe(true)
    expect(createPkiEnrollmentToken).toHaveBeenCalledTimes(1)
  })

  it('triggers a manual refresh from the header', async () => {
    agentsData.value = [{ id: 'edge-1', status: 'online' }]
    const wrapper = shallowMount(AgentsPage, {
      global: { stubs: { BaseModal: BaseModalStub, EmptyState: EmptyStateStub } }
    })

    await wrapper.find('[data-testid="agents-refresh"]').trigger('click')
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
    createPkiEnrollmentToken.mockReset()
    createPkiEnrollmentToken.mockReturnValue(new Promise(() => {}))
  })

  it('syncs the search term into the URL query and shows the filtered count', async () => {
    agentsData.value = [
      { id: 'edge-1', name: 'edge-1', status: 'online', last_seen_at: new Date().toISOString() },
      { id: 'core-1', name: 'core-1', status: 'online', last_seen_at: new Date().toISOString() }
    ]
    const wrapper = shallowMount(AgentsPage, {
      global: { stubs: { BaseModal: BaseModalStub } }
    })

    expect(wrapper.get('[data-testid="agents-subtitle"]').text()).toContain('2 个节点')

    await setSearch(wrapper, 'edge')
    await nextTick()
    await nextTick()

    expect(routerReplace).toHaveBeenCalledWith(expect.objectContaining({
      query: expect.objectContaining({ search: 'edge' })
    }))
    expect(wrapper.get('[data-testid="agents-subtitle"]').text()).toContain('1 / 2 个节点')
  })

  it('keeps the search in the filter toolbar even before any agent exists', () => {
    const wrapper = shallowMount(AgentsPage, {
      global: { stubs: { BaseModal: BaseModalStub, EmptyState: EmptyStateStub } }
    })

    const bar = wrapper.findComponent({ name: 'AgentFilterBar' })
    expect(bar.exists()).toBe(true)
    expect(bar.props('searchQuery')).toBe('')
    expect(wrapper.find('.agents-page__header input').exists()).toBe(false)
  })

  it('applies status filters emitted by the filter bar', async () => {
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
  })

  it('caps the monitor grid at the same page size', async () => {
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
