import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { computed, nextTick, ref, unref } from 'vue'
import AgentsPage from './AgentsPage.vue'

const createPkiEnrollmentToken = vi.fn()
const updateAgentMutateAsync = vi.fn()
const apiDeleteAgent = vi.fn()
let agentsData
const currentActor = ref(null)
vi.mock('../context/useAccessControl', () => ({
  useAccessControl: () => ({ actor: currentActor })
}))
beforeEach(() => { currentActor.value = null })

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
    isError: ref(false),
    error: ref(null),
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
  useAgentMonitorStream: () => ({ data: ref([]), active: ref(false) })
}))

vi.mock('../hooks/useTrafficSummaries', () => ({
  useTrafficSummaries: () => ({ summaries: ref({}), summaryFor: () => null, isLoading: ref(false) })
}))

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

async function chooseMore(wrapper, entry) {
  await wrapper.get('[data-testid="list-more-trigger"]').trigger('click')
  await nextTick()
  await wrapper.get(`[data-testid="list-more-${entry}"]`).trigger('click')
  await nextTick()
}

describe('AgentsPage list UX', () => {
  beforeEach(() => {
    localStorage.clear()
    routeQuery = {}
    routerReplace.mockClear()
    refetchAgents.mockClear()
    agentsData = ref([])
    pageCalls.length = 0
    createPkiEnrollmentToken.mockReset()
    createPkiEnrollmentToken.mockReturnValue(new Promise(() => {}))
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
})

describe('AgentsPage bulk actions', () => {
  beforeEach(() => {
    localStorage.clear()
    routeQuery = { view: 'list' }
    refetchAgents.mockClear()
    apiDeleteAgent.mockReset().mockResolvedValue({ ok: true })
    pageCalls.length = 0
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
})
