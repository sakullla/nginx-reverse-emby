import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import PluginInstanceConfigModal from './PluginInstanceConfigModal.vue'
import { openSelect, selectOption } from '../../test/selectHelpers.js'

const mocks = vi.hoisted(() => ({
  configurePlugin: vi.fn(),
  invokePluginDynamicAction: vi.fn(),
  publishPlugin: vi.fn(),
  fetchAllServices: vi.fn(),
  fetchServicesPage: vi.fn(),
  error: vi.fn(),
  success: vi.fn()
}))

vi.mock('../../api', () => ({
  fetchAllServices: mocks.fetchAllServices,
  fetchServicesPage: mocks.fetchServicesPage
}))

vi.mock('../../api/plugins', () => ({
  configurePlugin: mocks.configurePlugin,
  invokePluginDynamicAction: mocks.invokePluginDynamicAction,
  publishPlugin: mocks.publishPlugin
}))

vi.mock('../../stores/messages', () => ({
  messageStore: {
    error: mocks.error,
    success: mocks.success
  }
}))

const BaseModalStub = {
  props: ['modelValue', 'preventClose', 'beforeClose', 'dataTest', 'showFooter'],
  template: '<div v-if="modelValue" :data-test="dataTest || undefined" :data-prevent-close="String(Boolean(preventClose))"><slot /><div class="modal-footer-stub"><slot name="footer" /></div></div>'
}

const PluginDeclarativeUIStub = {
  emits: ['submit'],
  template: '<button data-test="save-config" @click="$emit(\'submit\', { config: { mode: \'observe\' }, secret_replacements: {} })">保存</button>'
}

function mountModal(targetEligibility, overrides = {}) {
  return mount(PluginInstanceConfigModal, {
    props: {
      modelValue: true,
      pluginId: 'official.plugin',
      instance: {
        id: 'official.plugin-default',
        resource_group_id: 'default',
        targets: ['edge-a'],
        policy_chains: [],
        bindings: []
      },
      document: { schema_version: 1, components: [] },
      configSchema: { type: 'object', properties: { mode: { type: 'string' } } },
      packageDetail: { manifest: { extension_points: [] } },
      agents: [{ id: 'edge-a', name: 'Edge A', status: 'online' }, { id: 'edge-b', name: 'Edge B', status: 'online' }],
      canWrite: true,
      targetEligibility,
      ...overrides
    },
    global: {
      stubs: {
        BaseModal: BaseModalStub,
        PluginDeclarativeUI: PluginDeclarativeUIStub
      }
    }
  })
}

describe('PluginInstanceConfigModal target authority', () => {
  afterEach(() => {
    document.body.innerHTML = ''
  })

  beforeEach(() => {
    vi.clearAllMocks()
    mocks.configurePlugin.mockResolvedValue({ id: 'official.plugin-default' })
  })

  it('saves a control-plane-only instance against the canonical local target', async () => {
    const wrapper = mountModal({ canonical_local_target_id: 'local-control', agent_targets_allowed: false })
    expect(wrapper.get('[data-test="plugin-config-local-target"]').text()).toContain('local-control')
    await wrapper.get('[data-test="save-config"]').trigger('click')
    await flushPromises()

    expect(mocks.configurePlugin).toHaveBeenCalledWith('official.plugin', expect.objectContaining({
      targets: ['local-control']
    }))
    expect(mocks.configurePlugin.mock.calls[0][1].targets).not.toContain('edge-a')
  })

  it('lets a dual-face instance change only its Agent execution targets', async () => {
    const wrapper = mountModal(
      { canonical_local_target_id: 'local-control', agent_targets_allowed: true },
      { faces: [{ face_id: 'local-management' }, { face_id: 'agent-execution' }] }
    )
    await wrapper.get('[data-test="plugin-config-face-agent"]').trigger('click')
    expect(wrapper.get('[data-test="plugin-config-dual-face-note"]').text()).toContain('本地管理面自动固定')
    const targets = wrapper.findAll('[data-test="plugin-config-agent-target"]')
    expect(targets).toHaveLength(2)
    expect(targets[0].element.checked).toBe(true)
    await targets[0].setValue(false)
    await targets[1].setValue(true)
    await wrapper.get('[data-test="plugin-save-agent-face"]').trigger('click')
    await flushPromises()

    expect(mocks.configurePlugin).toHaveBeenCalledWith('official.plugin', expect.objectContaining({
      targets: ['edge-b']
    }))
  })

  it('allows a dual-face instance to keep the Agent execution face undeployed', async () => {
    const wrapper = mountModal(
      { canonical_local_target_id: 'local-control', agent_targets_allowed: true },
      {
        faces: [{ face_id: 'local-management' }, { face_id: 'agent-execution' }],
        instance: { id: 'official.plugin-default', resource_group_id: 'default', targets: [], policy_chains: [], bindings: [] }
      }
    )
    await wrapper.get('[data-test="plugin-config-face-agent"]').trigger('click')
    await wrapper.get('[data-test="plugin-save-agent-face"]').trigger('click')
    await flushPromises()

    expect(mocks.configurePlugin).toHaveBeenCalledWith('official.plugin', expect.objectContaining({
      targets: []
    }))
  })

  it('keeps an HTTP-backed instance target fixed while editing configuration', async () => {
    const wrapper = mountModal(
      { canonical_local_target_id: 'local-control', agent_targets_allowed: true },
      {
        hasHTTPBackend: true,
        faces: [{ face_id: 'local-management' }, { face_id: 'agent-execution' }],
        packageDetail: { manifest: { extension_points: [], http_backend_providers: [{ id: 'default' }] } },
        publishedEntries: [{ rule_id: 1, agent_id: 'edge-a', frontend_url: 'https://example.test', enabled: true }]
      }
    )
    expect(wrapper.find('[data-test="plugin-config-face-switch"]').exists()).toBe(false)
    expect(wrapper.find('[data-test="plugin-config-agent-targets"]').exists()).toBe(false)

    await wrapper.get('[data-test="save-config"]').trigger('click')
    await flushPromises()

    expect(mocks.configurePlugin).toHaveBeenCalledWith('official.plugin', expect.objectContaining({
      targets: ['edge-a']
    }))
  })

  it('isolates published entries for two instances on the same Agent', () => {
    const wrapper = mountModal(
      { canonical_local_target_id: 'local-control', agent_targets_allowed: true },
      {
        hasHTTPBackend: true,
        publishedEntries: [
          { rule_id: 1, instance_id: 'official.plugin-default', agent_id: 'edge-a', frontend_url: 'https://owned.test', enabled: true },
          { rule_id: 2, instance_id: 'official.plugin-other', agent_id: 'edge-a', frontend_url: 'https://other.test', enabled: true }
        ]
      }
    )
    expect(wrapper.findAll('[data-test="plugin-published-entry"]')).toHaveLength(1)
    expect(wrapper.text()).toContain('https://owned.test')
    expect(wrapper.text()).not.toContain('https://other.test')
  })

  it('blocks a local save when the canonical target is missing', async () => {
    const wrapper = mountModal({ canonical_local_target_id: '', agent_targets_allowed: false })
    await wrapper.get('[data-test="save-config"]').trigger('click')
    await flushPromises()

    expect(mocks.configurePlugin).not.toHaveBeenCalled()
    expect(mocks.error).toHaveBeenCalledWith('本地管理面部署目标不可用，请刷新详情后重试。')
    expect(wrapper.get('[data-test="plugin-target-authority-error"]').text()).toContain('本地管理面部署目标不可用')
  })

  it('separates config and HTTP publish into tabs and aligns footer primary CTA with the active tab', async () => {
    const wrapper = mountModal(
      { canonical_local_target_id: 'local-control', agent_targets_allowed: true },
      {
        hasHTTPBackend: true,
        canPublish: true,
        packageDetail: { manifest: { extension_points: [], http_backend_providers: [{ id: 'default' }] } },
        publishedEntries: [{ rule_id: 1, instance_id: 'official.plugin-default', agent_id: 'edge-a', frontend_url: 'https://owned.test', enabled: true }]
      }
    )

    // Section tabs are rendered and default to config tab.
    expect(wrapper.find('[data-test="plugin-config-section-tabs"]').exists()).toBe(true)
    expect(wrapper.get('[data-test="plugin-config-section-tab-config"]').attributes('aria-selected')).toBe('true')
    expect(wrapper.get('[data-test="plugin-config-section"]').attributes('style') || '').not.toContain('display: none')
    expect(wrapper.get('[data-test="plugin-publish-section"]').attributes('style')).toContain('display: none')

    // Only one primary button in the entire modal, pinned in the footer for config save.
    expect(wrapper.findAll('.btn--primary, .btn-primary')).toHaveLength(1)
    expect(wrapper.find('.modal-footer-stub [data-test="plugin-config-submit"]').exists()).toBe(true)
    expect(wrapper.find('.modal-footer-stub [data-test="plugin-publish-submit"]').exists()).toBe(false)

    // Switching to HTTP publish tab switches visible panel and aligns footer CTA to publish.
    await wrapper.get('[data-test="plugin-config-section-tab-publish"]').trigger('click')
    expect(wrapper.get('[data-test="plugin-config-section-tab-publish"]').attributes('aria-selected')).toBe('true')
    expect(wrapper.get('[data-test="plugin-publish-section"]').attributes('style') || '').not.toContain('display: none')
    expect(wrapper.get('[data-test="plugin-config-section"]').attributes('style')).toContain('display: none')
    expect(wrapper.findAll('.btn--primary, .btn-primary')).toHaveLength(1)
    expect(wrapper.find('.modal-footer-stub [data-test="plugin-publish-submit"]').exists()).toBe(true)
    expect(wrapper.find('.modal-footer-stub [data-test="plugin-config-submit"]').exists()).toBe(false)

    // Clearing the domain shows visible disabled explanation in footer and inline FieldError on blur.
    const hostInput = wrapper.get('[data-test="plugin-publish-domain"]')
    await hostInput.setValue('')
    await hostInput.trigger('blur')
    expect(wrapper.get('[data-test="plugin-publish-host-error"]').text()).toContain('请填写一条有效的入口地址')
    expect(wrapper.get('[data-test="plugin-publish-disabled-reason"]').text()).toContain('请填写一条入口地址')
  })

  it('supports search, status filters, status dots, summary, clear-filters, and select-all in the Agent execution target picker', async () => {
    const wrapper = mountModal(
      { canonical_local_target_id: 'local-control', agent_targets_allowed: true },
      {
        faces: [{ face_id: 'local-management' }, { face_id: 'agent-execution' }],
        agents: [
          { id: 'edge-a', name: 'Edge Alpha', status: 'online' },
          { id: 'edge-b', name: 'Edge Beta', status: 'offline' },
          { id: 'edge-c', name: 'Edge Gamma', status: 'online' }
        ],
        instance: { id: 'official.plugin-default', resource_group_id: 'default', targets: ['edge-a'], policy_chains: [], bindings: [] }
      }
    )

    await wrapper.get('[data-test="plugin-config-face-agent"]').trigger('click')
    expect(wrapper.findAll('[data-test="plugin-config-agent-target"]')).toHaveLength(3)
    expect(wrapper.findAll('.plugin-agent-picker__dot--online')).toHaveLength(2)
    expect(wrapper.findAll('.plugin-agent-picker__dot--offline')).toHaveLength(1)
    expect(wrapper.get('[data-test="plugin-config-agent-summary"]').text()).toContain('已选 1 / 3')

    // Filter by offline status.
    await wrapper.get('[data-test="plugin-config-agent-filter-offline"]').trigger('click')
    expect(wrapper.findAll('[data-test="plugin-config-agent-target"]')).toHaveLength(1)

    // No-match state offers one-click filter reset.
    await wrapper.get('[data-test="plugin-config-agent-search"]').setValue('non-existent')
    expect(wrapper.findAll('[data-test="plugin-config-agent-target"]')).toHaveLength(0)
    await wrapper.get('[data-test="plugin-config-agent-clear-filters"]').trigger('click')
    expect(wrapper.findAll('[data-test="plugin-config-agent-target"]')).toHaveLength(3)

    // Filter back to all and search by name.
    await wrapper.get('[data-test="plugin-config-agent-filter-all"]').trigger('click')
    await wrapper.get('[data-test="plugin-config-agent-search"]').setValue('gamma')
    expect(wrapper.findAll('[data-test="plugin-config-agent-target"]')).toHaveLength(1)

    // Select all visible adds Edge Gamma without dropping Edge Alpha.
    await wrapper.get('[data-test="plugin-config-agent-select-all"]').trigger('click')
    await wrapper.get('[data-test="plugin-save-agent-face"]').trigger('click')
    await flushPromises()
    expect(mocks.configurePlugin).toHaveBeenCalledWith('official.plugin', expect.objectContaining({
      targets: ['edge-a', 'edge-c']
    }))
  })

  it('guards dirty cancel with ConfirmDialog and sets preventClose while saving', async () => {
    let resolveSave
    mocks.configurePlugin.mockImplementationOnce(() => new Promise((resolve) => { resolveSave = resolve }))
    const wrapper = mountModal(
      { canonical_local_target_id: 'local-control', agent_targets_allowed: true },
      { faces: [{ face_id: 'local-management' }, { face_id: 'agent-execution' }] }
    )

    // Clean cancel closes immediately.
    await wrapper.get('[data-test="plugin-modal-cancel"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-test="plugin-unsaved-confirm"]').exists()).toBe(false)
    expect(wrapper.emitted('update:modelValue')?.at(-1)).toEqual([false])

    // Reopen, switch to agent face, edit target, cancel -> ConfirmDialog opens.
    await wrapper.setProps({ modelValue: false })
    await wrapper.setProps({ modelValue: true })
    await wrapper.get('[data-test="plugin-config-face-agent"]').trigger('click')
    await wrapper.findAll('[data-test="plugin-config-agent-target"]')[1].setValue(true)

    const emittedCount = wrapper.emitted('update:modelValue')?.length || 0
    await wrapper.get('[data-test="plugin-modal-cancel"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-test="plugin-unsaved-confirm"]').exists()).toBe(true)
    expect(wrapper.emitted('update:modelValue')?.length || 0).toBe(emittedCount)

    // Continue editing closes confirm and keeps modal open.
    await wrapper.get('[data-test="confirm-dialog-cancel"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-test="plugin-unsaved-confirm"]').exists()).toBe(false)

    // Saving sets preventClose=true while busy.
    await wrapper.get('[data-test="plugin-save-agent-face"]').trigger('click')
    expect(wrapper.get('[data-test="plugin-instance-config-modal"]').attributes('data-prevent-close')).toBe('true')
    resolveSave({ id: 'official.plugin-default' })
    await flushPromises()
    expect(wrapper.get('[data-test="plugin-instance-config-modal"]').attributes('data-prevent-close')).toBe('false')
  })

  it('keeps config save and HTTP publish clearly separated across tabs for writers and admins', async () => {
    // Non-admin writer (canWrite=true, canPublish=false) on unpublished HTTP instance.
    const writerModal = mountModal(
      { canonical_local_target_id: 'local-control', agent_targets_allowed: true },
      {
        hasHTTPBackend: true,
        canWrite: true,
        canPublish: false,
        packageDetail: { manifest: { extension_points: [], http_backend_providers: [{ id: 'default' }] } },
        publishedEntries: []
      }
    )
    expect(writerModal.findAll('.btn--primary, .btn-primary')).toHaveLength(1)
    expect(writerModal.find('.modal-footer-stub [data-test="plugin-publish-submit"]').exists()).toBe(false)
    await writerModal.get('.modal-footer-stub [data-test="plugin-config-submit"]').trigger('click')
    await flushPromises()
    expect(mocks.configurePlugin).toHaveBeenCalledTimes(1)
    writerModal.unmount()

    // Admin (canWrite=true, canPublish=true) opening with intent=publish lands on publish tab,
    // and can switch to config tab to save config without invoking publishPlugin.
    mocks.configurePlugin.mockClear()
    const adminModal = mountModal(
      { canonical_local_target_id: 'local-control', agent_targets_allowed: true },
      {
        hasHTTPBackend: true,
        intent: 'publish',
        canWrite: true,
        canPublish: true,
        packageDetail: { manifest: { extension_points: [], http_backend_providers: [{ id: 'default' }] } },
        publishedEntries: []
      }
    )
    expect(adminModal.get('[data-test="plugin-config-section-tab-publish"]').attributes('aria-selected')).toBe('true')
    expect(adminModal.get('[data-test="plugin-config-section-tab-publish"]').text()).toContain('待发布')
    expect(adminModal.findAll('.btn--primary, .btn-primary')).toHaveLength(1)
    expect(adminModal.get('.modal-footer-stub [data-test="plugin-publish-submit"]').classes()).toContain('btn--primary')

    await adminModal.get('[data-test="plugin-config-section-tab-config"]').trigger('click')
    expect(adminModal.findAll('.btn--primary, .btn-primary')).toHaveLength(1)
    const configSave = adminModal.get('.modal-footer-stub [data-test="plugin-config-submit"]')
    expect(configSave.classes()).toContain('btn--primary')
    await configSave.trigger('click')
    await flushPromises()
    expect(mocks.configurePlugin).toHaveBeenCalledTimes(1)
    expect(mocks.publishPlugin).not.toHaveBeenCalled()
    adminModal.unmount()
  })

  it('does not mark declarative form dirty when opening and dismissing a declarative BaseSelect without changing selection', async () => {
    const wrapper = mount(PluginInstanceConfigModal, {
      props: {
        modelValue: true,
        pluginId: 'official.plugin',
        instance: {
          id: 'official.plugin-default',
          resource_group_id: 'default',
          targets: ['edge-a'],
          policy_chains: [],
          bindings: []
        },
        document: {
          schema_version: 1,
          title: '配置',
          components: [
            {
              type: 'select',
              id: 'mode',
              label: '模式',
              binding: '/mode',
              options: [
                { value: 'observe', label: '观察' },
                { value: 'block', label: '拦截' }
              ]
            }
          ],
          actions: [{ type: 'submit', id: 'save', label: '保存配置' }]
        },
        config: { mode: 'observe' },
        configSchema: { type: 'object', properties: { mode: { type: 'string' } } },
        packageDetail: { manifest: { extension_points: [] } },
        agents: [{ id: 'edge-a', name: 'Edge A', status: 'online' }],
        canWrite: true,
        targetEligibility: { canonical_local_target_id: 'local-control', agent_targets_allowed: false }
      },
      global: {
        stubs: {
          BaseModal: BaseModalStub
        }
      }
    })
    await flushPromises()

    // Open declarative BaseSelect and dismiss without changing value.
    const listbox = await openSelect(wrapper, '[data-test="declarative-select"]')
    expect(listbox).toBeTruthy()
    listbox.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
    await flushPromises()

    await wrapper.get('[data-test="plugin-modal-cancel"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-test="plugin-unsaved-confirm"]').exists()).toBe(false)
    expect(wrapper.emitted('update:modelValue')?.at(-1)).toEqual([false])

    // Reopen and change selection -> ConfirmDialog should open on cancel.
    await wrapper.setProps({ modelValue: false })
    await wrapper.setProps({ modelValue: true })
    await flushPromises()
    const emittedBefore = wrapper.emitted('update:modelValue')?.length || 0
    await selectOption(wrapper, '[data-test="declarative-select"]', 'block')
    await flushPromises()

    await wrapper.get('[data-test="plugin-modal-cancel"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-test="plugin-unsaved-confirm"]').exists()).toBe(true)
    expect(wrapper.emitted('update:modelValue')?.length || 0).toBe(emittedBefore)
    wrapper.unmount()
  })

  it('does not mark dirty when toggling secret visibility and preserves unsaved guard across section tabs', async () => {
    const wrapper = mount(PluginInstanceConfigModal, {
      props: {
        modelValue: true,
        pluginId: 'official.plugin',
        instance: {
          id: 'official.plugin-default',
          resource_group_id: 'default',
          targets: ['edge-a'],
          policy_chains: [],
          bindings: []
        },
        document: {
          schema_version: 1,
          title: '配置',
          components: [
            { type: 'text', id: 'mode', label: '模式', binding: '/mode' },
            { type: 'secret', id: 'token', label: '凭据', binding: '/token' }
          ],
          actions: [{ type: 'submit', id: 'save', label: '保存配置' }]
        },
        config: { mode: 'observe' },
        secretFields: [{ pointer: '/token', present: true }],
        configSchema: { type: 'object', properties: { mode: { type: 'string' }, token: { type: 'string', writeOnly: true } } },
        packageDetail: { manifest: { extension_points: [], http_backend_providers: [{ id: 'default' }] } },
        hasHTTPBackend: true,
        canWrite: true,
        canPublish: true,
        publishedEntries: [{ rule_id: 1, instance_id: 'official.plugin-default', agent_id: 'edge-a', frontend_url: 'https://owned.test', enabled: true }],
        agents: [{ id: 'edge-a', name: 'Edge A', status: 'online' }],
        targetEligibility: { canonical_local_target_id: 'local-control', agent_targets_allowed: true }
      },
      global: {
        stubs: {
          BaseModal: BaseModalStub
        }
      }
    })
    await flushPromises()

    // Toggling secret visibility is not a config edit -> clean cancel closes immediately.
    await wrapper.get('[data-test="declarative-secret-toggle"]').trigger('click')
    await wrapper.get('[data-test="plugin-modal-cancel"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-test="plugin-unsaved-confirm"]').exists()).toBe(false)
    expect(wrapper.emitted('update:modelValue')?.at(-1)).toEqual([false])

    // Reopen, edit text config, switch to publish tab, then cancel -> unsaved guard still catches it.
    await wrapper.setProps({ modelValue: false })
    await wrapper.setProps({ modelValue: true })
    await flushPromises()
    await wrapper.get('.declarative-field input[type="text"]').setValue('block')
    await wrapper.get('[data-test="plugin-config-section-tab-publish"]').trigger('click')
    await wrapper.get('[data-test="plugin-modal-cancel"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-test="plugin-unsaved-confirm"]').exists()).toBe(true)
    wrapper.unmount()
  })

  it('shows inline save error on dual-face agent-execution save failure and clears it on target edit or face switch', async () => {
    mocks.configurePlugin.mockRejectedValueOnce(new Error('agent target rejected'))
    const wrapper = mountModal(
      { canonical_local_target_id: 'local-control', agent_targets_allowed: true },
      { faces: [{ face_id: 'local-management' }, { face_id: 'agent-execution' }] }
    )

    await wrapper.get('[data-test="plugin-config-face-agent"]').trigger('click')
    await wrapper.get('[data-test="plugin-save-agent-face"]').trigger('click')
    await flushPromises()

    expect(wrapper.get('[data-test="plugin-config-save-error"]').text()).toContain('agent target rejected')

    // Editing targets clears the inline error.
    await wrapper.findAll('[data-test="plugin-config-agent-target"]')[1].setValue(true)
    await flushPromises()
    expect(wrapper.find('[data-test="plugin-config-save-error"]').exists()).toBe(false)

    // Failing again and switching back to local-management does not leak the agent-face error.
    mocks.configurePlugin.mockRejectedValueOnce(new Error('agent target rejected again'))
    await wrapper.get('[data-test="plugin-save-agent-face"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-test="plugin-config-save-error"]').text()).toContain('agent target rejected again')

    await wrapper.get('[data-test="plugin-config-face-local"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-test="plugin-config-save-error"]').exists()).toBe(false)
    wrapper.unmount()
  })

  it('selects services via fetchAllServices for policy config service_id and updates policy service bindings', async () => {
    mocks.fetchAllServices.mockReset().mockResolvedValue([
      { id: 12, kind: 'web', name: 'Emby Web', entry_agent_id: 'edge-a', entry: { frontend_url: 'https://media.example.com' } },
      { id: 18, kind: 'port', name: 'SSH Tunnel', entry_agent_id: 'edge-a', entry: { protocol: 'tcp', listen_port: 2222 } }
    ])

    // 1. Declarative config field with options_source: 'service' submits integer service_id.
    const configWrapper = mount(PluginInstanceConfigModal, {
      props: {
        modelValue: true,
        pluginId: 'official.waf',
        instance: {
          id: 'official.waf-default',
          resource_group_id: 'default',
          targets: ['edge-a'],
          policy_chains: [],
          bindings: []
        },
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
          ],
          actions: [{ type: 'submit', id: 'save', label: '保存配置' }]
        },
        config: { service_id: 12 },
        configSchema: {
          type: 'object',
          required: ['service_id'],
          properties: { service_id: { type: 'integer', title: '目标服务' } }
        },
        packageDetail: { manifest: { id: 'official.waf', extension_points: [] } },
        agents: [{ id: 'edge-a', name: 'Edge A', status: 'online' }],
        canWrite: true,
        targetEligibility: { canonical_local_target_id: 'local-control', agent_targets_allowed: true }
      },
      global: { stubs: { BaseModal: BaseModalStub } }
    })
    await flushPromises()

    expect(mocks.fetchAllServices).toHaveBeenCalled()
    await selectOption(configWrapper, '[data-test="declarative-select"]', '18')
    await configWrapper.get('[data-test="plugin-config-submit"]').trigger('click')
    await flushPromises()

    expect(mocks.configurePlugin).toHaveBeenCalledWith('official.waf', expect.objectContaining({
      config: expect.objectContaining({ service_id: 18 })
    }))
    configWrapper.unmount()

    // 2. Agent rpc-service policy plugin without service_id field uses bound services checkboxes.
    mocks.configurePlugin.mockClear()
    const bindWrapper = mount(PluginInstanceConfigModal, {
      props: {
        modelValue: true,
        pluginId: 'official.waf',
        instance: {
          id: 'official.waf-default',
          resource_group_id: 'default',
          targets: ['edge-a'],
          policy_chains: [],
          bindings: [{ consumer: { kind: 'http_rule', id: '12' }, target_agent_id: 'edge-a' }]
        },
        document: {
          schema_version: 1,
          title: '策略配置',
          components: [{ type: 'input', id: 'mode', label: '模式', binding: '/mode' }],
          actions: [{ type: 'submit', id: 'save', label: '保存配置' }]
        },
        config: { mode: 'observe' },
        configSchema: {
          type: 'object',
          properties: { mode: { type: 'string', title: '模式' } }
        },
        packageDetail: {
          manifest: {
            id: 'official.waf',
            runtime: { kind: 'rpc-service', host_scope: 'agent' },
            extension_points: ['http.request', 'l4.accept']
          }
        },
        agents: [{ id: 'edge-a', name: 'Edge A', status: 'online' }],
        canWrite: true,
        targetEligibility: { canonical_local_target_id: 'local-control', agent_targets_allowed: true }
      },
      global: { stubs: { BaseModal: BaseModalStub } }
    })
    await flushPromises()

    const boundCheckboxes = bindWrapper.findAll('[data-test="plugin-config-service"]')
    expect(boundCheckboxes).toHaveLength(2)
    expect(boundCheckboxes[0].element.checked).toBe(true)
    expect(boundCheckboxes[1].element.checked).toBe(false)
    await boundCheckboxes[1].setValue(true)

    await bindWrapper.get('[data-test="plugin-config-submit"]').trigger('click')
    await flushPromises()

    expect(mocks.configurePlugin).toHaveBeenCalledWith('official.waf', expect.objectContaining({
      bindings: [
        { consumer: { kind: 'http_rule', id: '12' }, target_agent_id: 'edge-a' },
        { consumer: { kind: 'l4_rule', id: '18' }, target_agent_id: 'edge-a' }
      ]
    }))
    bindWrapper.unmount()
  })

  it('enforces runtime eligibility, hides service picker on local-management face, prunes removed targets, and strips fence fields', async () => {
    const services = [
      { id: 12, kind: 'web', name: 'Emby A', entry_agent_id: 'edge-a', entry: { frontend_url: 'https://a.example.com' } },
      { id: 15, kind: 'web', name: 'Emby B', entry_agent_id: 'edge-b', entry: { frontend_url: 'https://b.example.com' } }
    ]

    // 1. wasm-policy plugin hides service bindings picker even with http.request extension point.
    const wasmWrapper = mountModal(
      { canonical_local_target_id: 'local-control', agent_targets_allowed: true },
      {
        services,
        packageDetail: {
          manifest: {
            id: 'official.wasm',
            runtime: { kind: 'wasm-policy', host_scope: 'agent' },
            extension_points: ['http.request']
          }
        }
      }
    )
    await flushPromises()
    expect(wasmWrapper.find('[data-test="plugin-config-bound-services"]').exists()).toBe(false)
    wasmWrapper.unmount()

    // 2. Dual-face rpc-service plugin: hidden on local-management face, visible on agent-execution face,
    //    and removing a target prunes its bindings while stripping read-only consumer fence fields.
    mocks.configurePlugin.mockClear()
    const dualWrapper = mountModal(
      { canonical_local_target_id: 'local-control', agent_targets_allowed: true },
      {
        services,
        faces: [{ face_id: 'local-management' }, { face_id: 'agent-execution' }],
        packageDetail: {
          manifest: {
            id: 'official.dual',
            runtime: { kind: 'rpc-service', host_scope: 'control-plane', host_scopes: ['control-plane', 'agent'] },
            extension_points: ['http.request']
          }
        },
        instance: {
          id: 'official.dual-default',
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
          ]
        }
      }
    )
    await flushPromises()

    // Hidden on local-management face.
    expect(dualWrapper.find('[data-test="plugin-config-bound-services"]').exists()).toBe(false)

    // Switch to agent-execution face -> both services visible.
    await dualWrapper.get('[data-test="plugin-config-face-agent"]').trigger('click')
    await flushPromises()
    expect(dualWrapper.findAll('[data-test="plugin-config-service"]')).toHaveLength(2)

    // Remove edge-b from targets without touching service checkboxes -> edge-b binding pruned & fences stripped.
    const targets = dualWrapper.findAll('[data-test="plugin-config-agent-target"]')
    await targets[1].setValue(false)
    await flushPromises()
    expect(dualWrapper.findAll('[data-test="plugin-config-service"]')).toHaveLength(1)

    await dualWrapper.get('[data-test="plugin-save-agent-face"]').trigger('click')
    await flushPromises()

    expect(mocks.configurePlugin).toHaveBeenCalledWith('official.plugin', expect.objectContaining({
      targets: ['edge-a'],
      bindings: [
        { consumer: { kind: 'http_rule', id: '12' }, target_agent_id: 'edge-a' }
      ]
    }))
    expect(mocks.configurePlugin.mock.calls[0][1].bindings[0].consumer).toEqual({ kind: 'http_rule', id: '12' })
    dualWrapper.unmount()
  })

  it('blocks saving when a required port_service field has no matching port services', async () => {
    const wrapper = mountModal(
      { canonical_local_target_id: 'local-control', agent_targets_allowed: true },
      {
        services: [
          { id: 12, kind: 'web', name: 'Emby Web', entry_agent_id: 'edge-a', entry: { frontend_url: 'https://media.example.com' } }
        ],
        document: {
          schema_version: 1,
          title: '端口策略',
          components: [
            {
              type: 'select',
              id: 'service_id',
              label: '目标端口服务',
              binding: '/service_id',
              options_source: 'port_service',
              required: true
            }
          ],
          actions: [{ type: 'submit', id: 'save', label: '保存配置' }]
        },
        config: {}
      }
    )
    await flushPromises()

    expect(wrapper.get('[data-test="plugin-service-empty"]').text()).toContain('没有可见的服务')
    await wrapper.get('[data-test="save-config"]').trigger('click')
    await flushPromises()

    expect(mocks.configurePlugin).not.toHaveBeenCalled()
    expect(wrapper.get('[data-test="plugin-config-save-error"]').text()).toContain('没有可见的服务')
    wrapper.unmount()
  })

  it('submits service_id instead of rule_id when updating a published entry from config modal', async () => {
    const wrapper = mountModal(
      { canonical_local_target_id: 'local-control', agent_targets_allowed: true },
      {
        hasHTTPBackend: true,
        canWrite: true,
        canPublish: true,
        intent: 'publish',
        packageDetail: { manifest: { extension_points: [], http_backend_providers: [{ id: 'default' }] } },
        publishedEntries: [
          { service_id: 12, agent_id: 'edge-a', frontend_url: 'https://media.example.com', enabled: true, accessible: true }
        ]
      }
    )
    await flushPromises()

    const editBtn = wrapper.findAll('button').find((button) => button.text().trim() === '修改入口')
    await editBtn.trigger('click')
    await wrapper.get('[data-test="plugin-publish-domain"]').setValue('media-v3.example.com')
    await wrapper.get('[data-test="plugin-publish-submit"]').trigger('click')
    await flushPromises()

    expect(mocks.publishPlugin).toHaveBeenCalledWith('official.plugin', expect.objectContaining({
      service_id: 12,
      targets: ['edge-a'],
      frontend_url: 'https://media-v3.example.com'
    }))
    expect(mocks.publishPlugin.mock.calls[0][1]).not.toHaveProperty('rule_id')
    wrapper.unmount()
  })
})
