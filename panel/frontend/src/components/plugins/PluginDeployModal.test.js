import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import PluginDeployModal from './PluginDeployModal.vue'
import { openSelect, selectOption } from '../../test/selectHelpers.js'
import { createNodePickerStub, serveAgentOptions } from '../../test/nodePickerStub.js'

// The test fleet: what /agents/options serves and the NodePicker stub lists.
let fleet = []
const NodePickerStub = createNodePickerStub(() => fleet)

const mocks = vi.hoisted(() => ({
  configurePlugin: vi.fn(),
  enablePlugin: vi.fn(),
  waitForPluginOperation: vi.fn(),
  publishPlugin: vi.fn(),
  listServices: vi.fn(),
  fetchAgentOptions: vi.fn(),
  success: vi.fn(),
  error: vi.fn()
}))

vi.mock('../../api', () => ({
  // Plugin service selects read one /services page (listServices holds the rows).
  fetchServicesPage: async (...args) => {
    const items = (await mocks.listServices(...args)) || []
    return { items, total: items.length, page: 1, page_size: 200 }
  },
  fetchAllServices: () => { throw new Error('plugins must not load every service') },
  fetchAgentOptions: (...args) => mocks.fetchAgentOptions(...args),
  fetchAgents: () => { throw new Error('the deploy dialog must not load every node') }
}))

vi.mock('../../api/plugins', () => ({
  configurePlugin: mocks.configurePlugin,
  enablePlugin: mocks.enablePlugin,
  waitForPluginOperation: mocks.waitForPluginOperation,
  publishPlugin: mocks.publishPlugin
}))

vi.mock('../../stores/messages', () => ({
  messageStore: {
    success: mocks.success,
    error: mocks.error
  }
}))

const BaseModalStub = {
  props: ['modelValue', 'preventClose', 'beforeClose', 'dataTest', 'showFooter'],
  template: '<div v-if="modelValue" :data-test="dataTest || undefined" :data-prevent-close="String(Boolean(preventClose))"><slot /><div class="modal-footer-stub"><slot name="footer" /></div></div>'
}

// Mounts the dialog with props.agents as the test fleet (served through
// /agents/options and listed by the NodePicker stub; not a dialog prop).
function mountDeploy(options = {}) {
  const { agents = [], ...props } = options.props || {}
  fleet = agents
  mocks.fetchAgentOptions.mockImplementation(serveAgentOptions(() => fleet))
  return mount(PluginDeployModal, {
    ...options,
    props,
    global: {
      ...(options.global || {}),
      stubs: { NodePicker: NodePickerStub, ...(options.global?.stubs || {}) }
    }
  })
}

function mountModal(overrides = {}) {
  return mountDeploy({
    props: {
      modelValue: false,
      pluginId: 'official.plugin',
      document: { schema_version: 1, components: [] },
      formEmpty: true,
      resourceGroups: [{ id: 'default', name: '默认组' }],
      agents: [{ id: 'edge-a', name: 'Edge A' }, { id: 'edge-b', name: 'Edge B' }],
      currentLifecycle: 'active',
      ...overrides
    },
    global: {
      stubs: {
        BaseModal: BaseModalStub,
        PluginDeclarativeUI: true
      }
    }
  })
}

async function openModal(wrapper) {
  await wrapper.setProps({ modelValue: true })
  await flushPromises()
}

function submitButton(wrapper) {
  return wrapper.get('[data-test="plugin-deploy-submit"]')
}

describe('PluginDeployModal target authority', () => {
  afterEach(() => {
    document.body.innerHTML = ''
  })

  beforeEach(() => {
    vi.clearAllMocks()
    mocks.configurePlugin.mockResolvedValue({ id: 'official.plugin-default' })
    mocks.enablePlugin.mockResolvedValue({})
    mocks.waitForPluginOperation.mockResolvedValue({ status: 'succeeded' })
  })

  it('fixes a control-plane-only deployment to the canonical local target', async () => {
    const wrapper = mountModal({
      targetEligibility: { canonical_local_target_id: 'local', agent_targets_allowed: false }
    })
    await openModal(wrapper)

    expect(wrapper.get('[data-test="plugin-deployment-local-target"]').text()).toContain('固定目标 local')
    expect(wrapper.find('[data-test="deployment-agent"]').exists()).toBe(false)
    await submitButton(wrapper).trigger('click')
    await flushPromises()

    expect(mocks.configurePlugin).toHaveBeenCalledWith('official.plugin', expect.objectContaining({
      targets: ['local']
    }))
    expect(mocks.configurePlugin.mock.calls[0][1].targets).not.toContain('edge-a')
  })

  it('keeps the Agent selector for a dual-face plugin', async () => {
    const wrapper = mountModal({
      targetEligibility: { canonical_local_target_id: 'local', agent_targets_allowed: true },
      faces: [{ face_id: 'local-management' }, { face_id: 'agent-execution' }]
    })
    await openModal(wrapper)

    expect(wrapper.find('[data-test="plugin-deployment-local-target"]').exists()).toBe(false)
    expect(wrapper.get('[data-test="plugin-deployment-management-only"]').text()).toContain('不创建 Agent target')
    await submitButton(wrapper).trigger('click')
    await flushPromises()
    expect(mocks.configurePlugin).toHaveBeenCalledWith('official.plugin', expect.objectContaining({ targets: [] }))

    mocks.configurePlugin.mockClear()
    await wrapper.get('[data-test="plugin-deployment-face-agent"]').trigger('click')
    expect(wrapper.get('[data-test="plugin-deployment-dual-face-note"]').text()).toContain('本地管理面自动固定')
    expect(wrapper.text()).toContain('Agent 执行面目标')
    const choices = wrapper.findAll('[data-test="deployment-agent"]')
    expect(choices).toHaveLength(2)
    await choices[0].setValue(true)
    await submitButton(wrapper).trigger('click')
    await flushPromises()

    expect(mocks.configurePlugin).toHaveBeenCalledWith('official.plugin', expect.objectContaining({
      targets: ['edge-a']
    }))
  })

  it('fails closed when local target authority is incomplete', async () => {
    const wrapper = mountModal({
      targetEligibility: { canonical_local_target_id: '', agent_targets_allowed: false }
    })
    await openModal(wrapper)

    expect(wrapper.text()).toContain('本地管理面部署目标不可用')
    expect(submitButton(wrapper).attributes('disabled')).toBeDefined()
    expect(mocks.configurePlugin).not.toHaveBeenCalled()
  })

  it('keeps a direct target API error visible to the user', async () => {
    mocks.configurePlugin.mockRejectedValueOnce(new Error('invalid argument: plugin target is ineligible'))
    const wrapper = mountModal({
      targetEligibility: { canonical_local_target_id: 'local', agent_targets_allowed: false }
    })
    await openModal(wrapper)
    await submitButton(wrapper).trigger('click')
    await flushPromises()

    expect(mocks.error).toHaveBeenCalledWith('invalid argument: plugin target is ineligible')
  })

  it('waits for accepted configuration to complete before enabling the plugin', async () => {
    let finishConfigure
    mocks.configurePlugin.mockResolvedValueOnce({ id: 'official.plugin-default', pending_operation_id: 'op-configure' })
    mocks.waitForPluginOperation.mockImplementationOnce(() => new Promise((resolve) => { finishConfigure = resolve }))
    const wrapper = mountModal({
      currentLifecycle: 'disabled',
      desiredLifecycle: 'disabled',
      targetEligibility: { canonical_local_target_id: 'local', agent_targets_allowed: false }
    })
    await openModal(wrapper)
    await submitButton(wrapper).trigger('click')
    await flushPromises()

    expect(mocks.waitForPluginOperation).toHaveBeenCalledWith('official.plugin', 'op-configure')
    expect(mocks.enablePlugin).not.toHaveBeenCalled()

    finishConfigure({ status: 'succeeded' })
    await flushPromises()
    expect(mocks.enablePlugin).toHaveBeenCalledWith('official.plugin')
  })

  it('prefills and submits existing instance targets when an instance is passed', async () => {
    const wrapper = mountModal({
      targetEligibility: { canonical_local_target_id: 'local', agent_targets_allowed: true },
      faces: [{ face_id: 'local-management' }, { face_id: 'agent-execution' }],
      initialFace: 'agent-execution',
      instance: {
        id: 'official.plugin-default',
        resource_group_id: 'default',
        targets: ['edge-a', 'local'],
        policy_chains: [{ id: 'chain-a' }],
        bindings: [{ consumer: { kind: 'http_rule', id: '1' }, target_agent_id: 'edge-a' }],
        config: { mode: 'observe' }
      },
      instances: [{ id: 'official.plugin-default' }]
    })
    await openModal(wrapper)

    const choices = wrapper.findAll('[data-test="deployment-agent"]')
    expect(choices).toHaveLength(2)
    expect(choices[0].element.checked).toBe(true)
    expect(choices[1].element.checked).toBe(false)
    await choices[1].setValue(true)
    await submitButton(wrapper).trigger('click')
    await flushPromises()

    expect(mocks.configurePlugin).toHaveBeenCalledWith('official.plugin', expect.objectContaining({
      instance_id: 'official.plugin-default',
      resource_group_id: 'default',
      targets: ['edge-a', 'edge-b'],
      policy_chains: [{ id: 'chain-a' }],
      bindings: [{ consumer: { kind: 'http_rule', id: '1' }, target_agent_id: 'edge-a' }],
      config: { mode: 'observe' }
    }))
    expect(mocks.configurePlugin.mock.calls[0][1].targets).not.toContain('local')
  })

  it('prefills the pending desired targets while an instance change is applying', async () => {
    const wrapper = mountModal({
      targetEligibility: { canonical_local_target_id: 'local', agent_targets_allowed: true },
      faces: [{ face_id: 'local-management' }, { face_id: 'agent-execution' }],
      initialFace: 'agent-execution',
      instance: {
        id: 'official.plugin-default',
        resource_group_id: 'default',
        targets: ['edge-a'],
        pending_operation_id: 'op-configure',
        pending_resource_group_id: 'default',
        pending_targets: ['edge-a', 'edge-b'],
        policy_chains: [],
        bindings: [],
        config: {}
      },
      instances: [{ id: 'official.plugin-default' }]
    })
    await openModal(wrapper)

    const choices = wrapper.findAll('[data-test="deployment-agent"]')
    expect(choices).toHaveLength(2)
    expect(choices[0].element.checked).toBe(true)
    expect(choices[1].element.checked).toBe(true)
  })

  it('uses BaseSelect for resource groups, pins a single primary CTA in footer, and explains disabled state', async () => {
    const wrapper = mountModal({
      declaresHTTPBackend: true,
      resourceGroups: [
        { id: 'default', name: '默认组' },
        { id: 'team-a', name: '业务组 A' }
      ]
    })
    await openModal(wrapper)

    expect(wrapper.find('select').exists()).toBe(false)
    expect(wrapper.findAll('.btn--primary, .btn-primary')).toHaveLength(1)
    expect(wrapper.get('.modal-footer-stub [data-test="plugin-deploy-submit"]').attributes('disabled')).toBeDefined()
    expect(wrapper.get('[data-test="plugin-deploy-disabled-reason"]').text()).toContain('请选择一个节点')

    await selectOption(wrapper, '[data-test="deployment-resource-group"]', 'team-a')
    await wrapper.findAll('[data-test="deployment-agent"]')[0].setValue(true)
    expect(wrapper.get('[data-test="plugin-deploy-disabled-reason"]').text()).toContain('请填写一条入口地址')

    const domainInput = wrapper.get('[data-test="deployment-domain"]')
    await domainInput.trigger('blur')
    expect(wrapper.get('[data-test="deployment-host-error"]').text()).toContain('请填写一条有效的入口地址')
    expect(wrapper.find('[data-test="plugin-deploy-disabled-reason"]').exists()).toBe(false)
    expect(submitButton(wrapper).attributes('disabled')).toBeDefined()

    await domainInput.setValue('media.example.com')
    expect(wrapper.find('[data-test="deployment-host-error"]').exists()).toBe(false)
    expect(wrapper.find('[data-test="plugin-deploy-disabled-reason"]').exists()).toBe(false)
    expect(submitButton(wrapper).attributes('disabled')).toBeUndefined()
  })

  it('shows the exact entry protocol and blocks URLs with embedded credentials', async () => {
    const wrapper = mountModal({ declaresHTTPBackend: true })
    await openModal(wrapper)
    await wrapper.findAll('[data-test="deployment-agent"]')[0].setValue(true)
    const input = wrapper.get('[data-test="deployment-domain"]')
    const checkbox = wrapper.get('[data-test="deployment-https"]')
    const preview = '[data-test="plugin-entry-preview"]'
    await input.setValue('https://account:example@host.test')
    await input.trigger('blur')
    expect(wrapper.get('[data-test="deployment-host-error"]').text()).toContain('移除')
    expect(submitButton(wrapper).attributes('disabled')).toBeDefined()
    expect(wrapper.find(preview).exists()).toBe(false)
    await input.setValue('http://media.example:80/path')
    expect(checkbox.element.checked).toBe(false)
    await checkbox.setValue(true)
    expect(input.element.value).toBe('https://media.example:80/path')
    expect(wrapper.get(preview).text()).toBe(input.element.value)
    expect(submitButton(wrapper).attributes('disabled')).toBeUndefined()
  })

  it('names a field problem once, at the field or in the footer', async () => {
    const wrapper = mountModal({ declaresHTTPBackend: true })
    await openModal(wrapper)
    const footer = () => wrapper.find('[data-test="plugin-deploy-disabled-reason"]')

    // An entry error does not hide that the node is still missing.
    await wrapper.get('[data-test="deployment-domain"]').trigger('blur')
    expect(wrapper.find('[data-test="deployment-host-error"]').exists()).toBe(true)
    expect(footer().text()).toContain('请选择一个节点')

    // The node picker reports its own error once touched.
    wrapper.getComponent({ name: 'NodePicker' }).vm.$emit('update:modelValue', '')
    await flushPromises()
    expect(wrapper.get('[data-test="deployment-targets-error"]').text()).toContain('请选择一个节点')
    expect(footer().exists()).toBe(false)

    wrapper.getComponent({ name: 'NodePicker' }).vm.$emit('update:modelValue', 'edge-a')
    await flushPromises()
    expect(wrapper.find('[data-test="deployment-targets-error"]').exists()).toBe(false)
    expect(wrapper.find('[data-test="deployment-host-error"]').exists()).toBe(true)
    expect(footer().exists()).toBe(false)

    // The reason that no field explains stays in the footer.
    await wrapper.setProps({ canSubmit: false })
    expect(footer().text()).not.toBe('')
    wrapper.unmount()
  })

  it('shows inline FieldError on submit failure and enables preventClose while busy', async () => {
    let rejectDeploy
    mocks.configurePlugin.mockImplementationOnce(() => new Promise((_, reject) => { rejectDeploy = reject }))
    const wrapper = mountModal({
      targetEligibility: { canonical_local_target_id: 'local', agent_targets_allowed: false }
    })
    await openModal(wrapper)

    await submitButton(wrapper).trigger('click')
    expect(wrapper.get('[data-test="plugin-deploy-modal"]').attributes('data-prevent-close')).toBe('true')

    rejectDeploy(new Error('backend validation rejected'))
    await flushPromises()
    expect(wrapper.get('[data-test="plugin-deploy-modal"]').attributes('data-prevent-close')).toBe('false')
    expect(wrapper.get('[data-test="plugin-deploy-submit-error"]').text()).toContain('backend validation rejected')
  })

  it('guards dirty modal cancellation with ConfirmDialog while closing clean modal immediately', async () => {
    const wrapper = mountModal({
      declaresHTTPBackend: true
    })
    await openModal(wrapper)

    // Clean cancel closes immediately without ConfirmDialog.
    await wrapper.get('[data-test="plugin-modal-cancel"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-test="plugin-unsaved-confirm"]').exists()).toBe(false)
    expect(wrapper.emitted('update:modelValue')?.at(-1)).toEqual([false])

    // Reopen, edit domain, and cancel -> opens ConfirmDialog.
    await wrapper.setProps({ modelValue: false })
    await openModal(wrapper)
    await wrapper.get('[data-test="deployment-domain"]').setValue('dirty.example.com')
    const emittedBefore = wrapper.emitted('update:modelValue')?.length || 0
    await wrapper.get('[data-test="plugin-modal-cancel"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-test="plugin-unsaved-confirm"]').exists()).toBe(true)
    expect(wrapper.emitted('update:modelValue')?.length || 0).toBe(emittedBefore)

    // Continue editing keeps modal open.
    await wrapper.get('[data-test="confirm-dialog-cancel"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-test="plugin-unsaved-confirm"]').exists()).toBe(false)
    expect(wrapper.emitted('update:modelValue')?.length || 0).toBe(emittedBefore)

    // Cancel again and confirm discard closes modal.
    await wrapper.get('[data-test="plugin-modal-cancel"]').trigger('click')
    await flushPromises()
    await wrapper.get('[data-test="confirm-dialog-confirm"]').trigger('click')
    await flushPromises()
    expect(wrapper.emitted('update:modelValue')?.at(-1)).toEqual([false])
  })

  it('does not mark declarative form dirty when opening and dismissing a declarative BaseSelect without changing selection', async () => {
    const wrapper = mountDeploy({
      props: {
        modelValue: false,
        pluginId: 'official.plugin',
        document: {
          schema_version: 1,
          title: '配置',
          components: [
            {
              type: 'select',
              id: 'mode',
              label: '模式',
              binding: '/mode',
              default: 'observe',
              options: [
                { value: 'observe', label: '观察' },
                { value: 'block', label: '拦截' }
              ]
            }
          ]
        },
        formEmpty: false,
        resourceGroups: [{ id: 'default', name: '默认组' }],
        agents: [{ id: 'edge-a', name: 'Edge A' }],
        currentLifecycle: 'active'
      },
      global: {
        stubs: {
          BaseModal: BaseModalStub
        }
      }
    })
    await openModal(wrapper)

    // Open declarative BaseSelect and dismiss with Escape without changing value.
    const listbox = await openSelect(wrapper, '[data-test="declarative-select"]')
    expect(listbox).toBeTruthy()
    listbox.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
    await flushPromises()

    // Cancelling should close immediately without ConfirmDialog.
    await wrapper.get('[data-test="plugin-modal-cancel"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-test="plugin-unsaved-confirm"]').exists()).toBe(false)
    expect(wrapper.emitted('update:modelValue')?.at(-1)).toEqual([false])

    // Reopen and actually change selection -> ConfirmDialog should trigger on cancel.
    await wrapper.setProps({ modelValue: false })
    await openModal(wrapper)
    const emittedBefore = wrapper.emitted('update:modelValue')?.length || 0
    await selectOption(wrapper, '[data-test="declarative-select"]', 'block')
    await flushPromises()

    await wrapper.get('[data-test="plugin-modal-cancel"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-test="plugin-unsaved-confirm"]').exists()).toBe(true)
    expect(wrapper.emitted('update:modelValue')?.length || 0).toBe(emittedBefore)
    wrapper.unmount()
  })

  it('picks deployment targets with a multi NodePicker (server search, select all matching) and never loads every node', async () => {
    const wrapper = mountModal({
      agents: [
        { id: 'edge-a', name: 'Edge Alpha', status: 'online' },
        { id: 'edge-b', name: 'Edge Beta', status: 'offline' },
        { id: 'edge-c', name: 'Edge Gamma', status: 'online' }
      ]
    })
    await openModal(wrapper)

    const picker = wrapper.getComponent({ name: 'NodePicker' })
    expect(picker.props('multiple')).toBe(true)
    expect(picker.props('kind')).toBe('plugin_target')
    // Fleet facts come from one 2-row /agents/options page.
    expect(mocks.fetchAgentOptions).toHaveBeenCalledWith({ page: 1, pageSize: 2 })
    expect(wrapper.find('[data-test="deployment-targets-error"]').exists()).toBe(false)

    // Select-all-matching in NodePicker emits the matching ids.
    picker.vm.$emit('update:modelValue', ['edge-a', 'edge-c'])
    await flushPromises()
    await submitButton(wrapper).trigger('click')
    await flushPromises()
    expect(mocks.configurePlugin).toHaveBeenCalledWith('official.plugin', expect.objectContaining({
      targets: ['edge-a', 'edge-c']
    }))
  })

  it('blocks deployment when the fleet has no node and preselects the only node', async () => {
    const empty = mountModal({ agents: [] })
    await openModal(empty)
    expect(empty.get('[data-test="deployment-targets-error"]').text()).toContain('当前没有可选择的节点')
    empty.unmount()

    const single = mountModal({ agents: [{ id: 'edge-a', name: 'Edge A', status: 'online' }] })
    await openModal(single)
    expect(single.getComponent({ name: 'NodePicker' }).props('modelValue')).toEqual(['edge-a'])
    single.unmount()
  })

  it('uses single-select NodePicker for HTTP-backed plugins and ignores secret toggle in dirty check', async () => {
    const wrapper = mountDeploy({
      props: {
        modelValue: false,
        pluginId: 'official.plugin',
        declaresHTTPBackend: true,
        document: {
          schema_version: 1,
          title: '配置',
          components: [
            { type: 'secret', id: 'token', label: '凭据', binding: '/token' }
          ]
        },
        formEmpty: false,
        resourceGroups: [{ id: 'default', name: '默认组' }],
        agents: [
          { id: 'edge-a', name: 'Edge A', status: 'online' },
          { id: 'edge-b', name: 'Edge B', status: 'online' }
        ],
        currentLifecycle: 'active'
      },
      global: {
        stubs: {
          BaseModal: BaseModalStub
        }
      }
    })
    await openModal(wrapper)

    expect(wrapper.getComponent({ name: 'NodePicker' }).props('multiple')).toBe(false)
    expect(wrapper.findAll('[data-test="deployment-agent"]').every((node) => node.attributes('type') === 'radio')).toBe(true)

    // Toggling secret visibility does not mark modal dirty.
    await wrapper.get('[data-test="declarative-secret-toggle"]').trigger('click')
    await wrapper.get('[data-test="plugin-modal-cancel"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-test="plugin-unsaved-confirm"]').exists()).toBe(false)
    expect(wrapper.emitted('update:modelValue')?.at(-1)).toEqual([false])
    wrapper.unmount()
  })

  it('fetches unified services and submits integer service_id when deploying a policy plugin with service_id field', async () => {
    mocks.listServices.mockReset().mockResolvedValue([
      { id: 12, kind: 'web', name: 'Emby Web', entry_agent_id: 'edge-a', entry: { frontend_url: 'https://media.example.com' } },
      { id: 18, kind: 'port', name: 'SSH Tunnel', entry_agent_id: 'edge-b', entry: { protocol: 'tcp', listen_port: 2222 } }
    ])
    const wrapper = mountDeploy({
      props: {
        modelValue: false,
        pluginId: 'official.waf',
        document: {
          schema_version: 1,
          title: '策略配置',
          components: [
            {
              type: 'select',
              id: 'service_id',
              label: '目标服务',
              binding: '/service_id',
              options_source: 'service',
              required: true
            }
          ]
        },
        configSchema: {
          type: 'object',
          required: ['service_id'],
          properties: { service_id: { type: 'integer', title: '目标服务' } }
        },
        formEmpty: false,
        resourceGroups: [{ id: 'default', name: '默认组' }],
        agents: [{ id: 'edge-a', name: 'Edge A', status: 'online' }],
        currentLifecycle: 'active'
      },
      global: { stubs: { BaseModal: BaseModalStub } }
    })
    await openModal(wrapper)

    expect(mocks.listServices).toHaveBeenCalled()
    await wrapper.get('[data-test="deployment-agent"]').setValue(true)
    await selectOption(wrapper, '[data-test="declarative-select"]', '12')
    await submitButton(wrapper).trigger('click')
    await flushPromises()

    expect(mocks.configurePlugin).toHaveBeenCalledWith('official.waf', expect.objectContaining({
      targets: ['edge-a'],
      config: expect.objectContaining({ service_id: 12 })
    }))
    wrapper.unmount()
  })

  it('retains bindings across pages, searches within the node and retries a failed page', async () => {
    const service = (id, agent = 'edge-a') => ({ id, kind: 'web', name: 'Site ' + id, entry_agent_id: agent })
    const wrapper = mountModal({
      pluginId: 'official.waf',
      services: [service(10), service(20, 'edge-b')],
      serviceSeed: { more: true },
      packageDetail: { manifest: {
        id: 'official.waf', runtime: { kind: 'rpc-service', host_scope: 'agent' }, extension_points: ['http.request']
      } }
    })
    await openModal(wrapper)
    mocks.listServices.mockReset()
      .mockRejectedValueOnce(new Error('temporary failure'))
      .mockResolvedValueOnce([service(101), service(102, 'edge-b')])
      .mockResolvedValueOnce([service(250), service(251, 'edge-b')])
    await wrapper.findAll('[data-test="deployment-agent"]')[0].setValue(true)
    const choices = () => wrapper.findAll('[data-test="deployment-service"]')
    await choices()[0].setValue(true)
    await wrapper.get('[data-test="binding-more"]').trigger('click')
    await flushPromises()
    expect(choices()[0].element.checked).toBe(true)
    await wrapper.get('[data-test="binding-retry"]').trigger('click')
    await flushPromises()
    expect(mocks.listServices.mock.calls.map(([params]) => params.page)).toEqual([2, 2])
    expect(choices().map(row => row.element.value)).toEqual(['10', '101'])
    await choices()[1].setValue(true)
    vi.useFakeTimers()
    try {
      await wrapper.get('[data-test="binding-search"]').setValue('Site 25')
      await vi.advanceTimersByTimeAsync(300)
      await flushPromises()
      expect(mocks.listServices).toHaveBeenLastCalledWith(expect.objectContaining({ page: 1, q: 'Site 25', kind: 'web', agentId: 'edge-a' }))
      expect(choices().map(row => row.element.value)).toEqual(['250'])
      await choices()[0].setValue(true)
      await wrapper.get('[data-test="binding-search"]').setValue('')
      await wrapper.get('[data-test="binding-selected"]').trigger('click')
      expect(choices().map(row => row.element.value)).toEqual(['10', '101', '250'])
    } finally {
      vi.useRealTimers()
    }
    await submitButton(wrapper).trigger('click')
    await flushPromises()
    expect(mocks.configurePlugin.mock.calls[0][1].bindings.map(item => item.consumer.id)).toEqual(['10', '101', '250'])
  })

  it('lets an Agent rpc-service policy plugin bind selected services by service_id during deployment and updates published entries with service_id', async () => {
    const visibleServices = [
      { id: 12, kind: 'web', name: 'Emby Web', entry_agent_id: 'edge-a', entry: { frontend_url: 'https://media.example.com' } },
      { id: 18, kind: 'port', name: 'SSH Tunnel', entry_agent_id: 'edge-a', entry: { protocol: 'tcp', listen_port: 2222 } },
      { id: 24, kind: 'web', name: 'Other Node Web', entry_agent_id: 'edge-b', entry: { frontend_url: 'https://other.example.com' } }
    ]
    const wrapper = mountModal({
      pluginId: 'official.waf',
      services: visibleServices,
      packageDetail: {
        manifest: {
          id: 'official.waf',
          runtime: { kind: 'rpc-service', host_scope: 'agent' },
          extension_points: ['http.request']
        }
      }
    })
    await openModal(wrapper)

    // No targets selected yet -> bound services picker must stay hidden (never expose all agents' services).
    expect(wrapper.find('[data-test="deployment-bound-services"]').exists()).toBe(false)

    await wrapper.findAll('[data-test="deployment-agent"]')[0].setValue(true)
    await flushPromises()

    const serviceCheckboxes = wrapper.findAll('[data-test="deployment-service"]')
    expect(serviceCheckboxes).toHaveLength(1)
    expect(serviceCheckboxes[0].element.value).toBe('12')
    await serviceCheckboxes[0].setValue(true)
    await submitButton(wrapper).trigger('click')
    await flushPromises()

    expect(mocks.configurePlugin).toHaveBeenCalledWith('official.waf', expect.objectContaining({
      targets: ['edge-a'],
      bindings: [
        {
          consumer: { kind: 'http_rule', id: '12' },
          target_agent_id: 'edge-a'
        }
      ]
    }))
    wrapper.unmount()

    // Updating a published HTTP entry submits service_id (never rule_id).
    const updateWrapper = mountModal({
      pluginId: 'official.emby',
      intent: 'update',
      declaresHTTPBackend: true,
      instance: { id: 'emby-a', resource_group_id: 'default', targets: ['edge-a'], config: {} },
      publishedEntry: { service_id: 12, agent_id: 'edge-a', frontend_url: 'https://media.example.com' }
    })
    await openModal(updateWrapper)
    await updateWrapper.get('[data-test="deployment-domain"]').setValue('media-new.example.com')
    await submitButton(updateWrapper).trigger('click')
    await flushPromises()

    expect(mocks.publishPlugin).toHaveBeenCalledWith('official.emby', expect.objectContaining({
      service_id: 12,
      targets: ['edge-a'],
      frontend_url: 'https://media-new.example.com'
    }))
    expect(mocks.publishPlugin.mock.calls[0][1]).not.toHaveProperty('rule_id')
    updateWrapper.unmount()
  })

  it('enforces runtime eligibility, hides service picker on local-management face, prunes removed targets, and strips fence fields', async () => {
    const services = [
      { id: 12, kind: 'web', name: 'Emby Web A', entry_agent_id: 'edge-a', entry: { frontend_url: 'https://a.example.com' } },
      { id: 15, kind: 'web', name: 'Emby Web B', entry_agent_id: 'edge-b', entry: { frontend_url: 'https://b.example.com' } }
    ]

    // 1. wasm-policy plugin is ineligible for core consumer bindings.
    const wasmWrapper = mountModal({
      pluginId: 'official.wasm-waf',
      services,
      packageDetail: {
        manifest: {
          id: 'official.wasm-waf',
          runtime: { kind: 'wasm-policy', host_scope: 'agent' },
          extension_points: ['http.request']
        }
      }
    })
    await openModal(wasmWrapper)
    await wasmWrapper.findAll('[data-test="deployment-agent"]')[0].setValue(true)
    await flushPromises()
    expect(wasmWrapper.find('[data-test="deployment-bound-services"]').exists()).toBe(false)
    await submitButton(wasmWrapper).trigger('click')
    await flushPromises()
    expect(mocks.configurePlugin).toHaveBeenCalledWith('official.wasm-waf', expect.objectContaining({
      targets: ['edge-a'],
      bindings: []
    }))
    wasmWrapper.unmount()

    // 2. Control-plane-only rpc-service is ineligible for core consumer bindings.
    const cpWrapper = mountModal({
      pluginId: 'official.cp-policy',
      services,
      targetEligibility: { canonical_local_target_id: 'local', agent_targets_allowed: false },
      packageDetail: {
        manifest: {
          id: 'official.cp-policy',
          runtime: { kind: 'rpc-service', host_scope: 'control-plane' },
          extension_points: ['http.request']
        }
      }
    })
    await openModal(cpWrapper)
    expect(cpWrapper.find('[data-test="deployment-bound-services"]').exists()).toBe(false)
    cpWrapper.unmount()

    // 3. Dual-face rpc-service with host_scopes=['control-plane','agent']:
    //    hides picker on local-management face, prunes removed targets, and strips read-only consumer fences.
    mocks.configurePlugin.mockClear()
    const dualWrapper = mountModal({
      pluginId: 'official.dual-policy',
      services,
      targetEligibility: { canonical_local_target_id: 'local', agent_targets_allowed: true },
      faces: [{ face_id: 'local-management' }, { face_id: 'agent-execution' }],
      initialFace: 'local-management',
      packageDetail: {
        manifest: {
          id: 'official.dual-policy',
          runtime: { kind: 'rpc-service', host_scope: 'control-plane', host_scopes: ['control-plane', 'agent'] },
          extension_points: ['http.request']
        }
      },
      instance: {
        id: 'official.dual-policy-default',
        resource_group_id: 'default',
        targets: ['edge-a', 'edge-b'],
        policy_chains: [],
        bindings: [
          {
            consumer: { kind: 'http_rule', id: '12', resource_group_id: 'default', version: 'a'.repeat(64) },
            target_agent_id: 'edge-a'
          },
          {
            consumer: { kind: 'http_rule', id: '15', resource_group_id: 'default', version: 'b'.repeat(64) },
            target_agent_id: 'edge-b'
          }
        ],
        config: {}
      },
      instances: [{ id: 'official.dual-policy-default' }]
    })
    await openModal(dualWrapper)

    // On local-management face, bound services picker is hidden.
    expect(dualWrapper.find('[data-test="deployment-bound-services"]').exists()).toBe(false)

    // Switch to agent-execution face -> both targets are preselected -> remove edge-b and submit without touching service checkboxes.
    await dualWrapper.get('[data-test="plugin-deployment-face-agent"]').trigger('click')
    await flushPromises()
    expect(dualWrapper.findAll('[data-test="deployment-service"]')).toHaveLength(2)

    const targetInputs = dualWrapper.findAll('[data-test="deployment-agent"]')
    await targetInputs[1].setValue(false)
    await flushPromises()
    expect(dualWrapper.findAll('[data-test="deployment-service"]')).toHaveLength(1)

    await submitButton(dualWrapper).trigger('click')
    await flushPromises()

    expect(mocks.configurePlugin).toHaveBeenCalledWith('official.dual-policy', expect.objectContaining({
      targets: ['edge-a'],
      bindings: [
        {
          consumer: { kind: 'http_rule', id: '12' },
          target_agent_id: 'edge-a'
        }
      ]
    }))
    expect(mocks.configurePlugin.mock.calls[0][1].bindings[0].consumer).toEqual({ kind: 'http_rule', id: '12' })
    dualWrapper.unmount()
  })

  it('derives the empty-service blocker from per-component filtered service options', async () => {
    const wrapper = mountDeploy({
      props: {
        modelValue: false,
        pluginId: 'official.l4-policy',
        services: [
          { id: 12, kind: 'web', name: 'Emby Web', entry_agent_id: 'edge-a', entry: { frontend_url: 'https://media.example.com' } }
        ],
        document: {
          schema_version: 1,
          title: '端口策略配置',
          components: [
            {
              type: 'select',
              id: 'service_id',
              label: '目标端口服务',
              binding: '/service_id',
              options_source: 'port_service',
              required: true
            }
          ]
        },
        formEmpty: false,
        resourceGroups: [{ id: 'default', name: '默认组' }],
        agents: [{ id: 'edge-a', name: 'Edge A', status: 'online' }],
        currentLifecycle: 'active'
      },
      global: { stubs: { BaseModal: BaseModalStub } }
    })
    await openModal(wrapper)

    expect(submitButton(wrapper).attributes('disabled')).toBeDefined()
    expect(wrapper.get('[data-test="plugin-deploy-disabled-reason"]').text()).toContain('没有可见的服务')
    wrapper.unmount()
  })
})
