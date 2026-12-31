import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { config } from '@vue/test-utils'
import { shallowRef } from 'vue'
import { createNodePickerStub, serveAgentOptions } from '../../test/nodePickerStub.js'

// NodePicker (vue-query backed) is stubbed with the test fleet everywhere.
const fleetRef = shallowRef([])
config.global.stubs = { ...config.global.stubs, NodePicker: createNodePickerStub(() => fleetRef.value) }
import PluginDetailPage from './PluginDetailPage.vue'
import { messageStore } from '../../stores/messages'

const mocks = vi.hoisted(() => ({
  fetchPluginDetail: vi.fn(), fetchPluginOperations: vi.fn(), configurePlugin: vi.fn(), publishPlugin: vi.fn(), unpublishPlugin: vi.fn(),
  enablePlugin: vi.fn(), disablePlugin: vi.fn(), rollbackPlugin: vi.fn(), uninstallPlugin: vi.fn(), deletePluginInstance: vi.fn(),
  invokePluginDynamicAction: vi.fn(), fetchPluginLogs: vi.fn(), listFleet: vi.fn(), listServices: vi.fn(),
  fetchServicesPage: vi.fn(), fetchPluginUIRoutes: vi.fn(), fetchResourceGroups: vi.fn(), retryRevision: vi.fn(), push: vi.fn(), replace: vi.fn(), refreshActor: vi.fn(),
  waitForPluginOperation: vi.fn(), copyText: vi.fn(),
  routeQuery: {},
  actor: { permissions: ['*'], visible_resource_groups: [] }
}))
vi.mock('vue-router', () => ({
  useRoute: () => ({ params: { id: 'official.waf' }, query: mocks.routeQuery }),
  useRouter: () => ({ push: mocks.push, replace: mocks.replace })
}))
vi.mock('../../utils/clipboard.js', async importOriginal => ({ ...await importOriginal(), copyText: mocks.copyText }))
vi.mock('../../api', () => ({
  // Nodes resolve through /agents/options over the test fleet (listFleet).
  fetchAgentOptions: async (params) => {
    fleetRef.value = (await mocks.listFleet()) || []
    return serveAgentOptions(() => fleetRef.value)(params)
  },
  fetchAgents: () => { throw new Error('plugin pages must not load every node') },
  // Plugin service selects read one /services page (listServices holds the rows).
  fetchServicesPage: async (...args) => {
    const items = (await mocks.listServices(...args)) || []
    return { items, total: items.length, page: 1, page_size: 200 }
  },
  fetchAllServices: () => { throw new Error('plugins must not load every service') },
  fetchPluginUIRoutes: mocks.fetchPluginUIRoutes
}))
vi.mock('../../api/access', () => ({ fetchResourceGroups: mocks.fetchResourceGroups }))
vi.mock('../../api/plugins', () => ({
  fetchPluginDetail: mocks.fetchPluginDetail, fetchPluginOperations: mocks.fetchPluginOperations, configurePlugin: mocks.configurePlugin,
  publishPlugin: mocks.publishPlugin, unpublishPlugin: mocks.unpublishPlugin,
  enablePlugin: mocks.enablePlugin, disablePlugin: mocks.disablePlugin, rollbackPlugin: mocks.rollbackPlugin, uninstallPlugin: mocks.uninstallPlugin, deletePluginInstance: mocks.deletePluginInstance,
  invokePluginDynamicAction: mocks.invokePluginDynamicAction, fetchPluginLogs: mocks.fetchPluginLogs,
  waitForPluginOperation: mocks.waitForPluginOperation
}))
vi.mock('../../api/operations', () => ({ retryRevision: mocks.retryRevision }))
vi.mock('../../context/useAccessControl', async (original) => {
  const actual = await original()
  return {
    ...actual,
    useAccessControl: () => ({
      actor: { value: mocks.actor },
      can: (permission) => (mocks.actor.permissions || []).includes('*') || (mocks.actor.permissions || []).includes(permission),
      refreshActor: mocks.refreshActor
    })
  }
})
vi.mock('../../components/DeleteConfirmDialog.vue', () => ({
  default: {
    name: 'DeleteConfirmDialog',
    props: ['show', 'title', 'message', 'name', 'confirmText', 'loading', 'confirmDisabled'],
    emits: ['confirm', 'cancel'],
    template: '<div v-if="show" class="delete-dialog-stub"><div class="delete-dialog-title">{{ title }}</div><div class="delete-dialog-message">{{ message }}</div><slot name="details" /><div v-if="name" class="delete-dialog-name">{{ name }}</div><button class="delete-dialog-confirm" :disabled="confirmDisabled" @click="$emit(\'confirm\')">{{ confirmText }}</button><button class="delete-dialog-cancel" @click="$emit(\'cancel\')">取消</button></div>'
  }
}))
vi.mock('../../components/base/BaseModal.vue', () => ({
  default: {
    name: 'BaseModal',
    props: ['modelValue', 'title', 'subtitle', 'size', 'showFooter', 'closeOnClickModal', 'dataTest'],
    emits: ['update:modelValue', 'confirm'],
    template: '<div v-if="modelValue" class="base-modal-stub" :data-test="dataTest"><button type="button" class="base-modal-close" data-test="plugin-modal-cancel" @click="$emit(\'update:modelValue\', false)">取消</button><slot /><slot name="footer" /></div>'
  }
}))

function makeInstance(overrides = {}) {
  return {
    id: 'waf-a', resource_group_id: 'group-a', targets: ['edge-a'], policy_chains: [],
    bindings: [{ consumer: { kind: 'http_rule', id: '1', resource_group_id: 'group-a', version: 'a'.repeat(64) }, target_agent_id: 'edge-a' }],
    config: { mode: 'observe' }, config_version: 1, current_state: 'active',
    ...overrides
  }
}

function makeDetail(overrides = {}) {
  return {
    plugin: { plugin_id: 'official.waf', current_lifecycle: 'active', state_version: 2, active_source_kind: 'official', active_source_risk_label: 'official' },
    package: { version: '1.0.0', manifest: { id: 'official.waf', name: 'WAF' }, runtime: { kind: 'wasm-policy', abi: 'nre:policy/v1' }, artifacts: [], permissions: [], permission_diff: { added: [], removed: [] }, config_schema: { type: 'object', properties: { mode: { type: 'string', title: '模式' } } } },
    instances: [makeInstance()],
    published_entries: [],
    agent_statuses: [],
    ...overrides
  }
}

function buttonByText(wrapper, text) {
  return wrapper.findAll('button').find((button) => button.text() === text)
}

async function openTab(wrapper, tabId) {
  await wrapper.get(`[data-test="plugin-tab-${tabId}"]`).trigger('click')
  await flushPromises()
  if (tabId === 'nodes') return wrapper.get('[data-test="plugin-agent-status-panel"]')
  if (tabId === 'logs') return wrapper.get('[data-test="plugin-logs-panel"]')
  if (tabId === 'audit') return wrapper.get('[data-test="plugin-audit-panel"]')
  if (tabId === 'maintenance') return wrapper.get('[data-test="plugin-maintenance-panel"]')
  return wrapper.get('[data-test="plugin-overview-panel"]')
}

const mountedWrappers = []

afterEach(() => {
  while (mountedWrappers.length) {
    mountedWrappers.pop().unmount()
  }
  messageStore.clearAll()
  document.body.innerHTML = ''
})

beforeEach(() => {
  mocks.fetchPluginDetail.mockReset().mockResolvedValue(makeDetail())
  mocks.fetchPluginOperations.mockReset().mockResolvedValue([{ id: 'op', kind: 'configure', status: 'failed', error: 'token=raw-token', agent_results: {} }])
  mocks.configurePlugin.mockReset().mockResolvedValue({})
  mocks.publishPlugin.mockReset().mockResolvedValue({ instance: { id: 'official.waf-default' }, published_entries: [] })
  mocks.unpublishPlugin.mockReset().mockResolvedValue({ instance: { id: 'official.waf-default' }, published_entries: [] })
  mocks.enablePlugin.mockReset().mockResolvedValue({})
  mocks.disablePlugin.mockReset().mockResolvedValue({})
  mocks.rollbackPlugin.mockReset().mockResolvedValue({})
  mocks.uninstallPlugin.mockReset().mockResolvedValue({})
  mocks.deletePluginInstance.mockReset().mockResolvedValue(true)
  mocks.waitForPluginOperation.mockReset().mockResolvedValue({ status: 'succeeded' })
  mocks.invokePluginDynamicAction.mockReset()
  mocks.fetchPluginLogs.mockReset().mockResolvedValue({ entries: [], next_cursor: '' })
  mocks.listFleet.mockReset().mockResolvedValue([
    { id: 'edge-a', name: 'Edge A', status: 'online', desired_revision: 1, current_revision: 1, last_apply_status: 'success' },
    { id: 'edge-b', name: 'Edge B', status: 'online', desired_revision: 2, current_revision: 2, last_apply_status: 'success' }
  ])
  mocks.fetchResourceGroups.mockReset().mockResolvedValue([
    { id: 'default', name: '默认组' },
    { id: 'team', name: '团队组' }
  ])
  mocks.listServices.mockReset().mockResolvedValue([])
  mocks.fetchServicesPage.mockReset().mockResolvedValue({ items: [], total: 0 })
  mocks.fetchPluginUIRoutes.mockReset().mockResolvedValue([])
  mocks.retryRevision.mockReset().mockResolvedValue({})
  mocks.push.mockReset()
  mocks.replace.mockReset()
  mocks.copyText.mockReset().mockResolvedValue({ ok: true })
  mocks.routeQuery = {}
  mocks.refreshActor.mockReset()
  mocks.actor = { permissions: ['*'], visible_resource_groups: [] }
})

async function mountPage(detail = makeDetail()) {
  mocks.fetchPluginDetail.mockResolvedValue(detail)
  const wrapper = mount(PluginDetailPage, { global: { stubs: { RouterLink: { template: '<a><slot /></a>' } } } })
  mountedWrappers.push(wrapper)
  await flushPromises()
  return wrapper
}

describe('PluginDetailPage', () => {
  it('waits for the disable operation before submitting uninstall', async () => {
    let finishDisable
    mocks.disablePlugin.mockResolvedValue({ pending_operation_id: 'op-disable' })
    mocks.waitForPluginOperation.mockReturnValue(new Promise((resolve) => { finishDisable = resolve }))
    const wrapper = await mountPage(makeDetail())
    const maint = await openTab(wrapper, 'maintenance')
    await buttonByText(maint, '卸载').trigger('click')
    await wrapper.find('.delete-dialog-confirm').trigger('click')
    await flushPromises()
    expect(mocks.waitForPluginOperation).toHaveBeenCalledWith('official.waf', 'op-disable')
    expect(mocks.uninstallPlugin).not.toHaveBeenCalled()
    finishDisable({ status: 'succeeded' })
    await flushPromises()
    expect(mocks.uninstallPlugin).toHaveBeenCalledWith('official.waf')
  })
})
