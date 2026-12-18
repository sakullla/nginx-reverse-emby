import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, shallowMount } from '@vue/test-utils'
import { nextTick, ref } from 'vue'
import AgentsPage from './AgentsPage.vue'
import { DOC_LINKS } from '../constants/docLinks'
import { collectLeakedChinese, useEnglishLocale } from '../test/zeroLeak'

const createPkiEnrollmentToken = vi.fn()
const updateAgentMutateAsync = vi.fn()
const apiApplyConfig = vi.fn()
const apiDeleteAgent = vi.fn()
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
  useUpdateAgent: () => ({ mutateAsync: updateAgentMutateAsync, isPending: ref(false) }),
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
  applyConfig: (...args) => apiApplyConfig(...args),
  deleteAgent: (...args) => apiDeleteAgent(...args)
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

const BaseButtonStub = {
  name: 'BaseButton',
  template: '<button v-bind="$attrs"><slot /></button>'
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
      global: { stubs: { BaseModal: BaseModalStub, BaseButton: BaseButtonStub } }
    })

    const joinButton = wrapper.get('[data-testid="agents-join-btn"]')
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
      global: { stubs: { BaseModal: BaseModalStub, BaseButton: BaseButtonStub } }
    })

    try {
      await wrapper.get('[data-testid="agents-join-btn"]').trigger('click')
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

  it.each([
    ['https://panel.example/edge', false],
    ['http://panel.example:8080/edge', true]
  ])('renders a one-line PowerShell join command on the Windows tab for %s', async (master, localInstall) => {
    const fingerprint = 'c'.repeat(64)
    createPkiEnrollmentToken.mockResolvedValue({
      token: "win-one-time'token",
      control_ca_sha256: fingerprint,
      control_master_url: master,
      expires_at: '2030-01-01T00:00:00Z'
    })
    const wrapper = shallowMount(AgentsPage, {
      global: { stubs: { BaseModal: BaseModalStub, BaseButton: BaseButtonStub } }
    })

    try {
      await wrapper.get('[data-testid="agents-join-btn"]').trigger('click')
      await flushPromises()
      const windowsTab = wrapper.findAll('[role="tab"]').find((tab) => tab.text().includes('Windows'))
      expect(windowsTab).toBeTruthy()
      await windowsTab.trigger('click')
      await nextTick()

      const command = wrapper.get('.join-command-line').text()
      expect(command).toContain(`-MasterUrl '${master}'`)
      expect(command).toContain(`-ControlCaSha256 '${fingerprint}'`)
      expect(command).toContain("-RegisterToken 'win-one-time''token'")
      expect(command).toContain('-InstallService')
      expect(wrapper.text()).toContain('复制命令')
      expect(wrapper.text()).not.toContain('复制令牌')

      if (localInstall) {
        expect(command).toMatch(/^\.\\join-agent\.ps1 /)
      } else {
        expect(command).toContain(`& ([scriptblock]::Create((irm '${master}/join-agent.ps1')))`)
        expect(command).toContain(`-AssetBaseUrl '${master}/panel-api/public/agent-assets'`)
      }
    } finally {
      wrapper.unmount()
    }
  })

  it('registers with the script download origin when using a fixed token', async () => {
    const wrapper = shallowMount(AgentsPage, {
      global: { stubs: { BaseModal: BaseModalStub, BaseButton: BaseButtonStub } }
    })

    try {
      await wrapper.get('[data-testid="agents-join-btn"]').trigger('click')
      await flushPromises()
      const checkbox = wrapper.get('.join-token-card__checkbox')
      await checkbox.setValue(false)
      await nextTick()

      const linuxCommand = wrapper.get('.join-command-line').text()
      expect(linuxCommand).toContain(`${window.location.origin}/panel-api/public/join-agent.sh`)
      expect(linuxCommand).toContain(`--master-url '${window.location.origin}'`)
      expect(linuxCommand).toContain("--register-token 'fixed-token' --fixed-register-token")

      const windowsTab = wrapper.findAll('[role="tab"]').find((tab) => tab.text().includes('Windows'))
      await windowsTab.trigger('click')
      const command = wrapper.get('.join-command-line').text()
      expect(command).toContain("/join-agent.ps1')))")
      expect(command).toContain(`-MasterUrl '${window.location.origin}'`)
      expect(command).toContain("-RegisterToken 'fixed-token'")
      expect(command).toContain('-FixedRegisterToken')
      expect(command).toContain('-InstallService')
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
    apiApplyConfig.mockReset().mockResolvedValue({ ok: true })
    apiDeleteAgent.mockReset().mockResolvedValue({ ok: true })
    agentsError = ref(false)
    monitorData = ref([])
    monitorActive = ref(false)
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

  it('supports bulk config push and bulk delete with local-node guard and partial failure summary', async () => {
    apiApplyConfig
      .mockResolvedValueOnce({ ok: true })
      .mockResolvedValueOnce({ ok: true })
      .mockRejectedValueOnce(new Error('节点离线'))
    apiDeleteAgent.mockResolvedValue({ ok: true })

    const wrapper = mount(AgentsPage, {
      global: {
        stubs: {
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

    await wrapper.get('[data-testid="agents-bulk-toggle"]').trigger('click')
    await wrapper.get('[data-bulk-action="select-all"]').trigger('click')
    expect(wrapper.get('.bulk-action-bar').text()).toContain('已选 3 项')

    // Bulk apply: 2 succeed, 1 fails
    await wrapper.get('[data-bulk-action="apply"]').trigger('click')
    await flushPromises()
    expect(apiApplyConfig).toHaveBeenCalledTimes(3)
    expect(refetchAgents).toHaveBeenCalled()
    expect(wrapper.get('.bulk-action-bar').text()).toContain('已选 1 项')

    // Select all again and run bulk delete: local node is guarded and reported as failure
    await wrapper.get('[data-bulk-action="select-all"]').trigger('click')
    await wrapper.get('[data-bulk-action="delete"]').trigger('click')
    await wrapper.get('.delete-stub__confirm').trigger('click')
    await flushPromises()

    expect(apiDeleteAgent).toHaveBeenCalledTimes(2)
    expect(apiDeleteAgent).not.toHaveBeenCalledWith('local')
    expect(wrapper.get('.delete-stub__error').text()).toContain('已删除 2 项，失败 1 项：本地主控节点不能删除')
    expect(wrapper.get('.bulk-action-bar').text()).toContain('已选 1 项')
  })
})

describe('AgentsPage service counts and needs_upgrade gate', () => {
  beforeEach(() => {
    localStorage.clear()
    routeQuery = {}
    routerReplace.mockClear()
    refetchAgents.mockClear()
    agentsError = ref(false)
    monitorData = ref([])
    monitorActive = ref(false)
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

  it('displays services_count in subtitle and table, and shows needs_upgrade banner with upgrade guide', async () => {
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
    expect(subtitle).toContain('8 网站 / 3 端口服务')
    expect(subtitle).toContain('1 需升级')

    const banner = wrapper.get('[data-testid="agents-upgrade-banner"]')
    expect(banner.text()).toContain('1 个节点需要升级')
    expect(banner.text()).toContain('HK Legacy')

    expect(wrapper.find('[data-testid="monitor-card-needs-upgrade"]').exists()).toBe(true)

    await wrapper.get('[data-testid="agents-upgrade-guide-btn"]').trigger('click')
    await nextTick()
    expect(wrapper.find('[data-testid="agent-upgrade-guide-body"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="agent-upgrade-guide-body"]').text()).toContain('HK Legacy')
    expect(wrapper.get('[data-testid="agent-upgrade-guide-body"]').text()).toContain('0.9.4')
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

describe('AgentsPage en-US zero-leak', () => {
  useEnglishLocale()

  beforeEach(() => {
    localStorage.clear()
    routeQuery = {}
    agentsError = ref(false)
    monitorData = ref([])
    monitorActive = ref(false)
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

  it('renders header, upgrade banner, monitor grid, list view, and upgrade guide modal without Chinese', async () => {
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
