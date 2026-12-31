import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { config } from '@vue/test-utils'
import { shallowRef } from 'vue'
import { createNodePickerStub, enabledPickerChoices, pickStubNode, serveAgentOptions } from '../../test/nodePickerStub.js'

// NodePicker (vue-query backed) is stubbed with the test fleet everywhere.
const fleetRef = shallowRef([])
config.global.stubs = { ...config.global.stubs, NodePicker: createNodePickerStub(() => fleetRef.value) }
import { redactPluginProjection } from '../../api/pluginSecurity.js'
import PluginDetailPage from './PluginDetailPage.vue'
import { actionMenuEntry, chooseMenuAction, openFilterPanel } from '../../components/plugins/pluginTestHelpers.js'
import { messageStore } from '../../stores/messages'
import { getSelectOptions, getSelectValue, selectOption } from '../../test/selectHelpers.js'

// Node filter: NodePicker (stubbed over the fleet) plus a control-plane toggle.
async function agentChoices(root) {
  await openFilterPanel(root)
  const choices = [
    { value: '', label: root.findComponent({ name: 'NodePicker' }).props('placeholder') },
    ...enabledPickerChoices(root, 'plugin-log-agent-option')
  ]
  const controlPlane = root.find('[data-test="plugin-log-control-plane"]')
  if (controlPlane.exists()) choices.push({ value: 'control-plane', label: '控制面' })
  return choices
}
async function pickAgent(root, id) {
  await openFilterPanel(root)
  if (id === 'control-plane') await root.get('[data-test="plugin-log-control-plane"]').setValue(true)
  else await pickStubNode(root, 'plugin-log-agent-option', id)
}
async function agentValue(root) {
  await openFilterPanel(root)
  const controlPlane = root.find('[data-test="plugin-log-control-plane"]')
  if (controlPlane.exists() && controlPlane.element.checked) return 'control-plane'
  return root.findComponent({ name: 'NodePicker' }).props('modelValue') || ''
}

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

function withHTTPBackend(detail, providers = [{ id: 'default', display_name: 'Default' }]) {
  return {
    ...detail,
    package: {
      ...detail.package,
      manifest: { ...detail.package.manifest, http_backend_providers: providers }
    }
  }
}

function undeployedDetail(overrides = {}) {
  return makeDetail({
    plugin: { ...makeDetail().plugin, current_lifecycle: 'disabled', desired_lifecycle: 'disabled', ...(overrides.plugin || {}) },
    instances: [],
    published_entries: [],
    agent_statuses: [],
    ...overrides
  })
}

function unpublishedHTTPDetail(overrides = {}) {
  return withHTTPBackend(makeDetail({
    instances: [makeInstance({ bindings: [] })],
    published_entries: [],
    ...overrides
  }))
}

function publishedHTTPDetail(overrides = {}) {
  const entry = {
    rule_id: 12,
    agent_id: 'edge-a',
    frontend_url: 'https://media.example.com',
    enabled: true,
    accessible: true,
    ...(overrides.entry || {})
  }
  const rest = { ...overrides }
  delete rest.entry
  return withHTTPBackend(makeDetail({
    instances: [makeInstance({ bindings: [{ consumer: { kind: 'http_rule', id: String(entry.rule_id) }, target_agent_id: entry.agent_id }] })],
    published_entries: [entry],
    ...rest
  }))
}

function buttonByText(wrapper, text) {
  return wrapper.findAll('button').find((button) => button.text() === text)
}

function pagePrimaryButtons(wrapper) {
  return wrapper.findAll('button.btn--primary').filter((button) => {
    const modal = button.element.closest('[data-test="plugin-deploy-modal"], [data-test="plugin-instance-config-modal"], .base-modal-stub, .delete-dialog-stub')
    return !modal && button.isVisible()
  })
}

function taskGuide(wrapper) {
  const modal = wrapper.find('[data-test="plugin-deploy-modal"]')
  if (modal.exists()) return modal
  const guide = wrapper.find('[data-test="plugin-task-guide"]')
  if (guide.exists()) return guide
  return wrapper
}

async function openGuide(wrapper, actionText = '开始部署') {
  const existing = taskGuide(wrapper)
  if (existing !== wrapper && (existing.attributes('data-test') === 'plugin-deploy-modal' || existing.attributes('data-test') === 'plugin-task-guide')) {
    return existing
  }
  const button = buttonByText(wrapper, actionText) || wrapper.find('[data-test="plugin-task-primary"]')
  expect(button && (button.exists?.() ?? true)).toBeTruthy()
  await button.trigger('click')
  await flushPromises()
  return wrapper.get('[data-test="plugin-deploy-modal"]')
}

function deployModal(wrapper) {
  return wrapper.find('[data-test="plugin-deploy-modal"]')
}

function configModal(wrapper) {
  return wrapper.find('[data-test="plugin-instance-config-modal"]')
}

function modalButton(modal, text) {
  return modal.findAll('button').find((button) => button.text() === text)
}

function guideSubmit(guide) {
  return ['发布到域名', '保存入口', '开始部署', '部署并发布', '发布', '部署']
    .map((label) => buttonByText(guide, label))
    .find(Boolean) || guide.find('[data-test="plugin-task-primary"]')
}

function findControl(root, testIds) {
  for (const id of testIds) {
    const node = root.find(`[data-test="${id}"]`)
    if (!node.exists()) continue
    if (['INPUT', 'SELECT', 'TEXTAREA'].includes(node.element.tagName)) return node
    const inner = node.find('input, select, textarea')
    return inner.exists() ? inner : node
  }
  return null
}

async function selectTarget(guide, agentId) {
  const named = findControl(guide, ['plugin-guide-target', 'deployment-target', 'deployment-agent', 'plugin-deploy-target'])
  if (named && named.element.tagName === 'SELECT') {
    await named.setValue(agentId)
    return
  }
  const match = guide.findAll('[data-test="plugin-guide-target"], [data-test="deployment-agent"], input[type="radio"], .plugin-deployment__agent input')
    .find((input) => input.element.value === agentId)
  if (!match) throw new Error(`deployment target ${agentId} was not rendered`)
  if (match.element.type === 'checkbox' || match.element.type === 'radio') await match.setChecked(true)
  else await match.setValue(agentId)
}

async function fillDomain(guide, { host, https = true }) {
  const hostNode = findControl(guide, ['plugin-guide-domain', 'deployment-frontend-host', 'deployment-domain', 'plugin-publish-domain'])
  const urlNode = findControl(guide, ['deployment-frontend-url', 'plugin-publish-frontend-url'])
  const httpsNode = findControl(guide, ['plugin-guide-https', 'deployment-https', 'plugin-publish-https'])
  if (hostNode) await hostNode.setValue(host)
  else if (urlNode) await urlNode.setValue(`${https ? 'https' : 'http'}://${host}`)
  else throw new Error('entry domain field was not rendered')
  if (!httpsNode) {
    if (urlNode) return
    throw new Error('HTTPS field was not rendered')
  }
  if (httpsNode.element.tagName === 'SELECT') await httpsNode.setValue(https ? 'https' : 'http')
  else if (httpsNode.element.type === 'checkbox' || httpsNode.element.type === 'radio') await httpsNode.setChecked(https)
  else await httpsNode.setValue(https)
}

function expectNoProviderOrRuleDetour(wrapper) {
  expect(wrapper.text()).not.toContain('到 HTTP 规则添加')
  expect(wrapper.text()).not.toContain('选择插件提供商')
}

async function openConfigModal(wrapper) {
  await buttonByText(wrapper, '编辑配置').trigger('click')
  return wrapper.get('[data-test="plugin-instance-config-modal"]')
}

const maintenanceLabels = ['回滚', '卸载', '导出脱敏诊断']

async function openTab(wrapper, tabId) {
  await wrapper.get(`[data-test="plugin-tab-${tabId}"]`).trigger('click')
  await flushPromises()
  if (tabId === 'nodes') return wrapper.get('[data-test="plugin-agent-status-panel"]')
  if (tabId === 'logs') return wrapper.get('[data-test="plugin-logs-panel"]')
  if (tabId === 'audit') return wrapper.get('[data-test="plugin-audit-panel"]')
  if (tabId === 'maintenance') return wrapper.get('[data-test="plugin-maintenance-panel"]')
  return wrapper.get('[data-test="plugin-overview-panel"]')
}

function pluginDetails(wrapper) {
  return wrapper.get('[data-test="plugin-details"]')
}

function firstScreenRoot(wrapper) {
  const clone = wrapper.element.cloneNode(true)
  clone.querySelectorAll('[data-test="plugin-deploy-modal"], [data-test="plugin-instance-config-modal"], .base-modal-stub, .delete-dialog-stub').forEach((node) => node.remove())
  return clone
}

function firstScreenText(wrapper) {
  return firstScreenRoot(wrapper).textContent || ''
}

function firstScreenButtons(wrapper) {
  return wrapper.findAll('button').filter((button) => {
    const hidden = button.element.closest('[data-test="plugin-deploy-modal"], [data-test="plugin-instance-config-modal"], .base-modal-stub, .delete-dialog-stub')
    return !hidden && button.isVisible()
  })
}

function expectMaintenanceOnlyInMaintenanceTab(wrapper, { expectAgentStatus = true } = {}) {
  const screen = firstScreenText(wrapper)
  for (const label of maintenanceLabels) {
    expect(firstScreenButtons(wrapper).some((button) => button.text() === label)).toBe(false)
  }
  expect(screen).not.toContain('导出脱敏诊断')
  expect(screen).not.toMatch(/运行日志/)
  expect(screen).not.toMatch(/生命周期操作与审计|操作时间线/)
  expect(wrapper.find('[data-test="plugin-workbench-tabs"]').exists()).toBe(true)
  expect(wrapper.find('[data-test="plugin-tab-overview"]').attributes('aria-selected')).toBe('true')
  expect(wrapper.find('[data-test="plugin-tab-nodes"]').exists()).toBe(expectAgentStatus)
  expect(wrapper.find('[data-test="plugin-tab-logs"]').exists()).toBe(true)
  expect(wrapper.find('[data-test="plugin-tab-maintenance"]').exists()).toBe(true)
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
  it('refreshes plugin state in the background and stops after unmount', async () => {
    vi.useFakeTimers()
    try {
      const wrapper = await mountPage()
      expect(mocks.fetchPluginDetail).toHaveBeenCalledTimes(1)

      await vi.advanceTimersByTimeAsync(5000)
      await flushPromises()
      expect(mocks.fetchPluginDetail).toHaveBeenCalledTimes(2)
      expect(wrapper.find('.plugin-detail-page__loading').exists()).toBe(false)

      wrapper.unmount()
      await vi.advanceTimersByTimeAsync(5000)
      expect(mocks.fetchPluginDetail).toHaveBeenCalledTimes(2)
    } finally {
      vi.useRealTimers()
    }
  })

  it('keeps the chosen instance while a poll completes and accepts a single confirmation', async () => {
    vi.useFakeTimers()
    try {
      const original = makeDetail({ instances: [makeInstance({ id: 'waf-a', bindings: [] })] })
      const wrapper = await mountPage(original)
      let resolvePoll
      mocks.fetchPluginDetail.mockImplementationOnce(() => new Promise(resolve => { resolvePoll = resolve }))
      await vi.advanceTimersByTimeAsync(5000)
      await chooseMenuAction(wrapper, 'plugin-instance-menu', 'delete')
      resolvePoll(makeDetail({ instances: [makeInstance({ id: 'new-instance', bindings: [] })] }))
      await flushPromises()
      const confirm = wrapper.get('.delete-dialog-confirm')
      await Promise.all([confirm.trigger('click'), confirm.trigger('click')])
      await flushPromises()
      expect(mocks.deletePluginInstance).toHaveBeenCalledTimes(1)
      expect(mocks.deletePluginInstance).toHaveBeenCalledWith('official.waf', 'waf-a')
    } finally {
      vi.useRealTimers()
    }
  })

  it('ignores an older poll when manual refresh has already shown a newer version', async () => {
    vi.useFakeTimers()
    try {
      const wrapper = await mountPage()
      let resolvePoll
      mocks.fetchPluginDetail.mockImplementationOnce(() => new Promise(resolve => { resolvePoll = resolve }))
      await vi.advanceTimersByTimeAsync(5000)
      const fresh = makeDetail()
      fresh.package.version = '2.7.0'
      mocks.fetchPluginDetail.mockResolvedValueOnce(fresh)
      await chooseMenuAction(wrapper, 'plugin-header-menu', 'refresh')
      await flushPromises()
      expect(pluginDetails(wrapper).text()).toContain('v2.7.0')
      resolvePoll(makeDetail())
      await flushPromises()
      expect(pluginDetails(wrapper).text()).toContain('v2.7.0')
    } finally {
      vi.useRealTimers()
    }
  })

  it('retries the newest target revision when the Agent projection is stale', async () => {
    const detail = makeDetail({ agent_statuses: [{
      instance_id: 'waf-a', agent_id: 'edge-a', target_scope: 'active', runtime_state: 'failed',
      desired_revision: 1, target_revision: 2, current_revision: 1, operation_kind: 'configure', operation_status: 'failed'
    }] })
    const wrapper = await mountPage(detail)
    const statusPanel = await openTab(wrapper, 'nodes')
    await buttonByText(statusPanel, '重试节点同步').trigger('click')
    await flushPromises()
    expect(mocks.retryRevision).toHaveBeenCalledWith(
      expect.objectContaining({ agent_id: 'edge-a', desired_revision: 2 }),
      expect.objectContaining({ agent_id: 'edge-a', desired_revision: 2 })
    )
  })

  it('surfaces an in-progress upgrade in the task center instead of the next deploy step', async () => {
    const wrapper = await mountPage(publishedHTTPDetail({
      plugin: {
        ...makeDetail().plugin,
        current_lifecycle: 'upgrading',
        pending_operation_id: 'op-upgrade',
        pending_kind: 'upgrade'
      }
    }))
    expect(wrapper.get('[data-test="plugin-task-status"]').text()).toBe('正在升级')
    expect(wrapper.get('[data-test="plugin-task-center"] .plugin-task__hint').text()).toContain('新版本正在应用到节点')
    expect(wrapper.find('[data-test="plugin-task-primary"]').exists()).toBe(false)
    expect(pagePrimaryButtons(wrapper)).toHaveLength(0)
  })

  it('shows start-deploy as the first-screen primary action when the plugin is not deployed', async () => {
    const wrapper = await mountPage(undeployedDetail())
    expect(wrapper.find('main').exists()).toBe(false)
    expect(wrapper.find('.page-header').exists()).toBe(true)
    expect(wrapper.find('h1').text()).toBe('WAF')
    expect(wrapper.get('[data-test="plugin-task-status"]').text()).toBe('尚未部署')
    expect(wrapper.get('.plugin-task__hint').text()).toContain('选择节点即可开始部署')
    expect(pagePrimaryButtons(wrapper).map((button) => button.text())).toEqual(['开始部署'])
    expect(wrapper.find('[data-test="plugin-task-uninstall"]').exists()).toBe(false)
    expect(wrapper.find('[data-test="plugin-instances"]').exists()).toBe(false)
    expect(firstScreenText(wrapper)).not.toContain('模式')
    expect(wrapper.find('[data-test="plugin-task-center"] .declarative-field').exists()).toBe(false)
    expectMaintenanceOnlyInMaintenanceTab(wrapper)
    expect(wrapper.get('[data-test="plugin-lifecycle-enable"]').classes()).not.toContain('btn--primary')
    expect(await actionMenuEntry(wrapper, 'plugin-header-menu', 'refresh')).toBeTruthy()
    expect(await actionMenuEntry(wrapper, 'plugin-header-menu', 'disable')).toBeNull()
    const maint = await openTab(wrapper, 'maintenance')
    expect(buttonByText(maint, '回滚')?.classes() || []).not.toContain('btn--primary')
    expect(buttonByText(maint, '导出脱敏诊断')?.classes() || []).not.toContain('btn--primary')
    expect(buttonByText(maint, '卸载').classes()).toContain('btn--danger')
  })

  it('switches instances with BaseTabs instead of a native select', async () => {
    const detail = makeDetail()
    detail.instances = [
      makeInstance({ id: 'waf-a', resource_group_id: 'group-a', bindings: [], config: { mode: 'observe' } }),
      makeInstance({ id: 'waf-b', resource_group_id: 'group-b', targets: ['edge-b'], bindings: [], config: { mode: 'block' }, config_version: 2 })
    ]
    const wrapper = await mountPage(detail)
    const tablist = wrapper.find('[data-test="plugin-instance-tabs"]')
    expect(tablist.exists()).toBe(true)
    expect(tablist.text()).toContain('group-a')
    expect(tablist.text()).toContain('group-b')
    expect(wrapper.find('select option[value="waf-a"]').exists()).toBe(false)
  })

  it('submits host-schema config with caller-owned binding fields and redacts errors', async () => {
    const wrapper = await mountPage()
    expect(wrapper.text()).not.toContain('raw-token')
    expect(configModal(wrapper).exists()).toBe(false)
    expect(wrapper.find('[data-test="plugin-task-center"] .declarative-field').exists()).toBe(false)
    expect(wrapper.find('.instance-facts .declarative-field').exists()).toBe(false)
    const modal = await openConfigModal(wrapper)
    await modal.get('.declarative-field input[type="text"]').setValue('block')
    await modalButton(modal, '保存配置').trigger('click')
    await flushPromises()
    expect(mocks.configurePlugin).toHaveBeenCalledWith('official.waf', {
      instance_id: 'waf-a', resource_group_id: 'group-a', targets: ['edge-a'], policy_chains: [],
      bindings: [{ consumer: { kind: 'http_rule', id: '1' }, target_agent_id: 'edge-a' }], config: { mode: 'block' }, secret_replacements: {}
    })
  })

  it('omits projected http_rule bindings when saving config after HTTP publish', async () => {
    const wrapper = await mountPage(publishedHTTPDetail())
    const modal = await openConfigModal(wrapper)
    expect(modal.find('[data-test="plugin-publish-needed"]').exists()).toBe(false)
    expect(modal.text()).not.toContain('还差发布')
    expect(modal.get('[data-test="plugin-published-entry"]').text()).toContain('https://media.example.com')
    await modal.get('.declarative-field input[type="text"]').setValue('block')
    await modalButton(modal, '保存配置').trigger('click')
    await flushPromises()
    expect(mocks.configurePlugin).toHaveBeenCalledWith('official.waf', {
      instance_id: 'waf-a', resource_group_id: 'group-a', targets: ['edge-a'], policy_chains: [],
      bindings: [], config: { mode: 'block' }, secret_replacements: {}
    })
    expect(mocks.publishPlugin).not.toHaveBeenCalled()
  })

  it('deploys a non-HTTP plugin to exactly one selected node', async () => {
    mocks.configurePlugin.mockResolvedValue({ id: 'official.waf-default' })
    const wrapper = await mountPage(undeployedDetail())
    expect(deployModal(wrapper).exists()).toBe(false)
    const guide = await openGuide(wrapper)

    expect(findControl(guide, ['plugin-guide-domain', 'deployment-frontend-host', 'deployment-domain'])).toBeNull()
    expect(findControl(guide, ['plugin-guide-https', 'deployment-https'])).toBeNull()
    expect(guide.text()).not.toContain('选择全部')
    expect(guide.findAll('.plugin-deployment__agent input[type="checkbox"]').length).toBeGreaterThan(0)
    const groupSelect = findControl(guide, ['plugin-guide-resource-group', 'deployment-resource-group'])
    expect(groupSelect).toBeTruthy()
    expect(guide.find('select').exists()).toBe(false)
    expect(getSelectValue(guide, '[data-test="deployment-resource-group"]')).toBe('default')
    await selectTarget(guide, 'edge-a')
    await guide.get('.declarative-field input[type="text"]').setValue('block')
    await guideSubmit(guide).trigger('click')
    await flushPromises()

    expect(mocks.configurePlugin).toHaveBeenCalledWith('official.waf', {
      instance_id: 'official.waf-default',
      resource_group_id: 'default',
      targets: ['edge-a'],
      policy_chains: [],
      bindings: [],
      config: { mode: 'block' },
      secret_replacements: {}
    })
    expect(mocks.publishPlugin).not.toHaveBeenCalled()
    expect(mocks.enablePlugin).toHaveBeenCalledWith('official.waf')
    expect(wrapper.text()).not.toContain('待发布')
  })

  it('deploys a non-HTTP plugin to every selected node', async () => {
    mocks.configurePlugin.mockResolvedValue({ id: 'official.waf-default' })
    const wrapper = await mountPage(undeployedDetail())
    const guide = await openGuide(wrapper)
    await selectTarget(guide, 'edge-a')
    await selectTarget(guide, 'edge-b')
    await guide.get('.declarative-field input[type="text"]').setValue('block')
    await guideSubmit(guide).trigger('click')
    await flushPromises()
    expect(mocks.configurePlugin).toHaveBeenCalledWith('official.waf', expect.objectContaining({
      targets: ['edge-a', 'edge-b']
    }))
  })

  it('publishes an HTTP-backend plugin with one node, one domain, and HTTPS from the same guide', async () => {
    mocks.publishPlugin.mockResolvedValue({
      instance: { id: 'official.waf-default' },
      published_entries: [{ rule_id: 12, agent_id: 'edge-a', frontend_url: 'https://media.example.com', enabled: true, accessible: true }]
    })
    const wrapper = await mountPage(withHTTPBackend(undeployedDetail()))
    const guide = await openGuide(wrapper)
    expect(guide.text()).not.toContain('全选')
    expect(guide.findAll('.plugin-deployment__agent input[type="radio"]').length).toBeGreaterThan(0)
    expect(guide.findAll('.plugin-deployment__agent input[type="checkbox"]').length).toBe(0)
    expectNoProviderOrRuleDetour(guide)
    await selectTarget(guide, 'edge-a')
    await fillDomain(guide, { host: 'media.example.com', https: true })
    await guide.get('.declarative-field input[type="text"]').setValue('block')
    await guideSubmit(guide).trigger('click')
    await flushPromises()

    expect(mocks.publishPlugin).toHaveBeenCalledTimes(1)
    expect(mocks.publishPlugin).toHaveBeenCalledWith('official.waf', expect.objectContaining({
      instance_id: 'official.waf-default',
      resource_group_id: 'default',
      targets: ['edge-a'],
      policy_chains: [],
      frontend_url: 'https://media.example.com',
      config: { mode: 'block' }
    }))
    expect(mocks.publishPlugin.mock.calls[0][1]).not.toHaveProperty('provider_id')
    expect(mocks.publishPlugin.mock.calls[0][1]).not.toHaveProperty('rule_id')
    expect(mocks.configurePlugin).not.toHaveBeenCalled()
    expect(mocks.enablePlugin).not.toHaveBeenCalled()
  })

  it('does not let an HTTP-backend plugin select more than one node', async () => {
    mocks.publishPlugin.mockResolvedValue({
      instance: { id: 'official.waf-default' },
      published_entries: [{ rule_id: 12, agent_id: 'edge-b', frontend_url: 'https://media.example.com', enabled: true, accessible: true }]
    })
    const wrapper = await mountPage(withHTTPBackend(undeployedDetail()))
    const guide = await openGuide(wrapper)
    await selectTarget(guide, 'edge-a')
    await selectTarget(guide, 'edge-b')
    await fillDomain(guide, { host: 'media.example.com', https: true })
    await guide.get('.declarative-field input[type="text"]').setValue('block')
    await guideSubmit(guide).trigger('click')
    await flushPromises()
    expect(mocks.publishPlugin).toHaveBeenCalledTimes(1)
    expect(mocks.publishPlugin).toHaveBeenCalledWith('official.waf', expect.objectContaining({
      targets: ['edge-b'],
      frontend_url: 'https://media.example.com'
    }))
  })

  it('publishes a complete frontend URL including port and path', async () => {
    const frontendURL = 'https://doh.hk.966733.xyz:9998/XEIYeThAtsNTjcjwPQhcmc5dEp5U66'
    mocks.publishPlugin.mockResolvedValue({
      instance: { id: 'official.waf-default' },
      published_entries: [{ rule_id: 12, agent_id: 'edge-a', frontend_url: frontendURL, enabled: true, accessible: true }]
    })
    const wrapper = await mountPage(withHTTPBackend(undeployedDetail()))
    const guide = await openGuide(wrapper)
    await selectTarget(guide, 'edge-a')
    await fillDomain(guide, { host: frontendURL, https: true })
    await guide.get('.declarative-field input[type="text"]').setValue('block')
    await guideSubmit(guide).trigger('click')
    await flushPromises()
    expect(mocks.publishPlugin).toHaveBeenCalledWith('official.waf', expect.objectContaining({
      targets: ['edge-a'],
      frontend_url: frontendURL
    }))
  })

  it('keeps the HTTP publish submit disabled until a node and domain are present', async () => {
    const wrapper = await mountPage(withHTTPBackend(undeployedDetail()))
    const guide = await openGuide(wrapper)
    await guide.get('.declarative-field input[type="text"]').setValue('block')
    expect(guideSubmit(guide).attributes('disabled')).toBeDefined()
    await selectTarget(guide, 'edge-a')
    expect(guideSubmit(guide).attributes('disabled')).toBeDefined()
    await fillDomain(guide, { host: 'media.example.com', https: false })
    expect(guideSubmit(guide).attributes('disabled')).toBeUndefined()
    await guideSubmit(guide).trigger('click')
    await flushPromises()
    expect(mocks.publishPlugin).toHaveBeenCalledWith('official.waf', expect.objectContaining({
      targets: ['edge-a'],
      frontend_url: 'http://media.example.com'
    }))
  })

  it('prompts for a domain when an HTTP-backend plugin is deployed but unpublished', async () => {
    const wrapper = await mountPage(unpublishedHTTPDetail())
    expect(wrapper.get('[data-test="plugin-task-status"]').text()).toBe('待发布')
    expect(wrapper.get('.plugin-task__hint').text()).toContain('填写入口域名')
    expect(wrapper.text()).not.toContain('已可用')
    expect(pagePrimaryButtons(wrapper).some((button) => button.text() === '发布到域名')).toBe(true)
    const guide = await openGuide(wrapper, '发布到域名')
    expect(findControl(guide, ['plugin-guide-domain', 'deployment-frontend-host', 'deployment-domain'])).toBeTruthy()
    expect(findControl(guide, ['plugin-guide-https', 'deployment-https'])).toBeTruthy()
    expectNoProviderOrRuleDetour(wrapper)
  })

  it('does not treat a deployed non-HTTP plugin as waiting to publish a domain', async () => {
    const wrapper = await mountPage(makeDetail({ instances: [makeInstance({ bindings: [] })], published_entries: [] }))
    expect(wrapper.get('[data-test="plugin-task-status"]').text()).toBe('已可用')
    expect(wrapper.text()).not.toContain('待发布')
    expect(buttonByText(wrapper, '发布到域名')).toBeUndefined()
    expect(wrapper.find('[data-test="plugin-guide-domain"]').exists()).toBe(false)
  })

  it('still shows undeployed or unpublished after leaving the guide without submitting', async () => {
    const undeployed = await mountPage(withHTTPBackend(undeployedDetail()))
    const deployGuide = await openGuide(undeployed)
    await selectTarget(deployGuide, 'edge-a')
    await fillDomain(deployGuide, { host: 'draft.example.com' })
    undeployed.unmount()

    const againUndeployed = await mountPage(withHTTPBackend(undeployedDetail()))
    expect(againUndeployed.get('[data-test="plugin-task-status"]').text()).toBe('尚未部署')
    expect(againUndeployed.text()).not.toContain('已可用')
    expect(buttonByText(againUndeployed, '开始部署')).toBeTruthy()

    const unpublished = await mountPage(unpublishedHTTPDetail())
    const publishGuide = await openGuide(unpublished, '发布到域名')
    await fillDomain(publishGuide, { host: 'draft.example.com' })
    unpublished.unmount()

    const againUnpublished = await mountPage(unpublishedHTTPDetail())
    expect(againUnpublished.get('[data-test="plugin-task-status"]').text()).toBe('待发布')
    expect(againUnpublished.text()).not.toContain('已可用')
    expect(mocks.publishPlugin).not.toHaveBeenCalled()
    expect(mocks.configurePlugin).not.toHaveBeenCalled()
  })

  it('shows the published entry and updates the original rule from the detail page', async () => {
    const wrapper = await mountPage(publishedHTTPDetail())
    expect(wrapper.get('[data-test="plugin-task-status"]').text()).toBe('已可用')
    const entries = wrapper.get('[data-test="plugin-published-entries"]')
    expect(entries.text()).toContain('HTTP 入口')
    expect(entries.get('[data-test="plugin-published-entry"]').text()).toContain('https://media.example.com')
    // Reachable on the only node: neither is repeated at the entry.
    expect(entries.get('[data-test="plugin-published-entry"]').text()).not.toContain('可访问')
    expect(wrapper.get('[data-test="plugin-targets"]').text()).toContain('Edge A')
    expect(entries.get('[data-test="plugin-published-entry"]').text()).not.toContain('edge-a')
    expect(entries.find('a.plugin-http-entry__url').attributes('href')).toBe('https://media.example.com')
    expectNoProviderOrRuleDetour(wrapper)

    await chooseMenuAction(wrapper, 'plugin-entry-menu', 'edit')
    const guide = taskGuide(wrapper)
    await fillDomain(guide, { host: 'media-v2.example.com', https: true })
    await guideSubmit(guide).trigger('click')
    await flushPromises()
    expect(mocks.publishPlugin).toHaveBeenCalledWith('official.waf', expect.objectContaining({
      service_id: 12,
      targets: ['edge-a'],
      frontend_url: 'https://media-v2.example.com'
    }))
    expect(mocks.configurePlugin).not.toHaveBeenCalled()
  })

  it('publishes another domain as a separate entry without requiring the rules page', async () => {
    const wrapper = await mountPage(publishedHTTPDetail())
    await buttonByText(wrapper, '发布新域名').trigger('click')
    await flushPromises()
    const guide = taskGuide(wrapper)
    // Publish offers only the installed node; NodePicker disables the others.
    expect(guide.findAll('[data-test="deployment-agent"]').filter((input) => !input.element.disabled).map((input) => input.element.value)).toEqual(['edge-a'])
    await selectTarget(guide, 'edge-a')
    await fillDomain(guide, { host: 'alt.example.com', https: true })
    await guideSubmit(guide).trigger('click')
    await flushPromises()
    expect(mocks.publishPlugin).toHaveBeenCalledWith('official.waf', expect.objectContaining({
      targets: ['edge-a'],
      frontend_url: 'https://alt.example.com'
    }))
    expect(mocks.publishPlugin.mock.calls[0][1]).not.toHaveProperty('rule_id')
    expectNoProviderOrRuleDetour(guide)
  })

  it('confirms deletion of one published HTTP entry without opening the rules page', async () => {
    const wrapper = await mountPage(publishedHTTPDetail())
    mocks.fetchPluginDetail.mockResolvedValue(unpublishedHTTPDetail())
    await chooseMenuAction(wrapper, 'plugin-entry-menu', 'remove')
    expect(wrapper.find('.delete-dialog-title').text()).toBe('确认删除入口')
    expect(wrapper.find('.delete-dialog-stub').text()).toContain('https://media.example.com')
    expect(mocks.unpublishPlugin).not.toHaveBeenCalled()
    await wrapper.find('.delete-dialog-confirm').trigger('click')
    await flushPromises()
    expect(mocks.unpublishPlugin).toHaveBeenCalledWith('official.waf', {
      service_id: 12,
      targets: ['edge-a']
    })
    expect(mocks.publishPlugin).not.toHaveBeenCalled()
    expect(mocks.deletePluginInstance).not.toHaveBeenCalled()
    expectNoProviderOrRuleDetour(wrapper)
    expect(wrapper.get('[data-test="plugin-task-status"]').text()).toBe('待发布')
  })

  it('marks a published entry that is not yet reachable instead of calling it available', async () => {
    const wrapper = await mountPage(publishedHTTPDetail({
      entry: { accessible: false, enabled: true, frontend_url: 'https://media.example.com' }
    }))
    expect(wrapper.get('[data-test="plugin-task-status"]').text()).toBe('已发布但还不能访问')
    expect(wrapper.get('[data-test="plugin-published-entry"]').text()).toContain('https://media.example.com')
    expect(wrapper.get('[data-test="plugin-published-entry"]').text()).toContain('还不能访问')
    expect(wrapper.get('[data-test="plugin-task-status"]').text()).not.toContain('已可用')
  })

  it('confirms uninstall through DeleteConfirmDialog and navigates away', async () => {
    const detail = makeDetail()
    detail.plugin.current_lifecycle = 'disabled'
    const wrapper = await mountPage(detail)
    expectMaintenanceOnlyInMaintenanceTab(wrapper)
    const maint = await openTab(wrapper, 'maintenance')
    await buttonByText(maint, '卸载').trigger('click')
    expect(wrapper.find('.delete-dialog-stub').exists()).toBe(true)
    await wrapper.find('.delete-dialog-confirm').trigger('click')
    await flushPromises()
    expect(mocks.disablePlugin).not.toHaveBeenCalled()
    expect(mocks.uninstallPlugin).toHaveBeenCalledWith('official.waf')
    expect(mocks.push).toHaveBeenCalledWith('/plugins')
  })

  it('uninstalls an undeployed applying plugin from maintenance without disabling first', async () => {
    const wrapper = await mountPage(makeDetail({
      plugin: { ...makeDetail().plugin, current_lifecycle: 'applying', desired_lifecycle: 'enabled' },
      instances: [],
      published_entries: [],
      agent_statuses: []
    }))
    const uninstall = (await openTab(wrapper, 'maintenance')).get('[data-test="plugin-uninstall"]')
    expect(uninstall.attributes('disabled')).toBeUndefined()
    await uninstall.trigger('click')
    expect(wrapper.find('.delete-dialog-title').text()).toBe('确认卸载插件')
    await wrapper.find('.delete-dialog-confirm').trigger('click')
    await flushPromises()
    expect(mocks.disablePlugin).not.toHaveBeenCalled()
    expect(mocks.uninstallPlugin).toHaveBeenCalledWith('official.waf')
    expect(mocks.push).toHaveBeenCalledWith('/plugins')
  })

  it('disables an active plugin before uninstalling it', async () => {
    const wrapper = await mountPage(makeDetail())
    const maint = await openTab(wrapper, 'maintenance')
    const uninstall = buttonByText(maint, '卸载')
    expect(uninstall.attributes('disabled')).toBeUndefined()
    await uninstall.trigger('click')
    expect(wrapper.find('.delete-dialog-title').text()).toBe('确认卸载插件')
    expect(wrapper.text()).toContain('会先停用')
    await wrapper.find('.delete-dialog-confirm').trigger('click')
    await flushPromises()
    expect(mocks.disablePlugin).toHaveBeenCalledWith('official.waf')
    expect(mocks.uninstallPlugin).toHaveBeenCalledWith('official.waf')
    expect(mocks.push).toHaveBeenCalledWith('/plugins')
  })

  it('lets users cancel while policy usage refreshes and only confirms after the list settles', async () => {
    const detail = makeDetail({ instances: [makeInstance({ bindings: [] })] })
    const wrapper = await mountPage(detail)
    const pending = Promise.withResolvers()
    mocks.fetchPluginDetail.mockReturnValueOnce(pending.promise)
    const maint = await openTab(wrapper, 'maintenance')
    await buttonByText(maint, '卸载').trigger('click')
    await wrapper.get('[data-test="plugin-impact"] button').trigger('click')
    await flushPromises()
    const confirm = wrapper.get('.delete-dialog-confirm')
    expect(confirm.attributes('disabled')).toBeDefined()
    expect(wrapper.get('.delete-dialog-cancel').attributes('disabled')).toBeUndefined()
    await confirm.trigger('click')
    expect(mocks.disablePlugin).not.toHaveBeenCalled()
    pending.resolve({ ...detail, policy_services: [{ instance_id: 'waf-a', service_id: 100, name: 'Site', agent_id: 'edge-a' }] })
    await flushPromises()
    expect(wrapper.get('[data-test="plugin-impact"]').text()).toContain('Site')
    expect(confirm.attributes('disabled')).toBeUndefined()
    await wrapper.get('.delete-dialog-cancel').trigger('click')
    expect(mocks.disablePlugin).not.toHaveBeenCalled()
    expect(mocks.uninstallPlugin).not.toHaveBeenCalled()
  })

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

  it('keeps uninstall available after a pending-operation conflict and humanizes the error', async () => {
    mocks.uninstallPlugin.mockRejectedValue(new Error('plugin state conflict: another plugin operation is already pending'))
    const detail = makeDetail()
    detail.plugin.current_lifecycle = 'disabled'
    detail.plugin.pending_operation_id = 'op-upgrade'
    const wrapper = await mountPage(detail)
    const maint = await openTab(wrapper, 'maintenance')
    await buttonByText(maint, '卸载').trigger('click')
    await wrapper.find('.delete-dialog-confirm').trigger('click')
    await flushPromises()
    expect(wrapper.find('.plugin-alert').exists()).toBe(false)
    expect(messageStore.state.messages.map((item) => item.text).join('\n')).toContain('未完成的操作')
    expect(wrapper.find('.delete-dialog-stub').exists()).toBe(true)
    expect(mocks.push).not.toHaveBeenCalled()
  })

  it('surfaces a failed deploy via toast and modal inline error without polluting the page', async () => {
    mocks.configurePlugin.mockRejectedValue(new Error('address already in use'))
    const wrapper = await mountPage(undeployedDetail())
    const guide = await openGuide(wrapper)
    await selectTarget(guide, 'edge-a')
    await guide.get('.declarative-field input[type="text"]').setValue('block')
    await guideSubmit(guide).trigger('click')
    await flushPromises()
    expect(wrapper.find('.plugin-alert').exists()).toBe(false)
    expect(firstScreenText(wrapper)).not.toContain('address already in use')
    expect(guide.get('[data-test="plugin-deploy-submit-error"]').text()).toContain('address already in use')
    expect(messageStore.state.messages.map((item) => item.text).join('\n')).toContain('address already in use')
  })

  it('confirms deletion of only the selected deployment instance', async () => {
    const wrapper = await mountPage(makeDetail({
      instances: [
        makeInstance({ bindings: [] }),
        makeInstance({ id: 'waf-b', targets: ['edge-b'], bindings: [], config: { mode: 'block' } })
      ]
    }))
    await chooseMenuAction(wrapper, 'plugin-instance-menu', 'delete')
    expect(wrapper.find('.delete-dialog-title').text()).toBe('确认删除部署实例')
    await wrapper.find('.delete-dialog-confirm').trigger('click')
    await flushPromises()
    expect(mocks.deletePluginInstance).toHaveBeenCalledWith('official.waf', 'waf-a')
    expect(mocks.uninstallPlugin).not.toHaveBeenCalled()
    expect(mocks.push).not.toHaveBeenCalled()
  })

  it('links enable/disable availability to lifecycle state and gates disable behind DeleteConfirmDialog', async () => {
    const disabledDetail = makeDetail({
      plugin: { ...makeDetail().plugin, current_lifecycle: 'disabled', desired_lifecycle: 'disabled' }
    })
    const wrapper = await mountPage(disabledDetail)
    expect(wrapper.get('[data-test="plugin-lifecycle-enable"]').attributes('disabled')).toBeUndefined()
    expect(await actionMenuEntry(wrapper, 'plugin-header-menu', 'refresh')).toBeTruthy()
    expect(await actionMenuEntry(wrapper, 'plugin-header-menu', 'disable')).toBeNull()

    mocks.fetchPluginDetail.mockResolvedValue(makeDetail())
    await wrapper.get('[data-test="plugin-lifecycle-enable"]').trigger('click')
    await flushPromises()
    expect(mocks.enablePlugin).toHaveBeenCalledWith('official.waf')
    expect(wrapper.find('[data-test="plugin-lifecycle-enable"]').exists()).toBe(false)

    await chooseMenuAction(wrapper, 'plugin-header-menu', 'disable')
    expect(mocks.disablePlugin).not.toHaveBeenCalled()
    expect(wrapper.find('.delete-dialog-stub').exists()).toBe(true)
    expect(wrapper.find('.delete-dialog-title').text()).toBe('确认停用插件')
    await wrapper.find('.delete-dialog-confirm').trigger('click')
    await flushPromises()
    expect(mocks.disablePlugin).toHaveBeenCalledWith('official.waf')
  })

  it('cancels dangerous lifecycle actions without writing', async () => {
    const detail = makeDetail()
    detail.plugin.rollback_package_digest = 'sha256:rollback-digest'
    const wrapper = await mountPage(detail)

    await chooseMenuAction(wrapper, 'plugin-header-menu', 'disable')
    await wrapper.find('.delete-dialog-cancel').trigger('click')
    expect(mocks.disablePlugin).not.toHaveBeenCalled()
    expect(wrapper.find('.delete-dialog-stub').exists()).toBe(false)

    await chooseMenuAction(wrapper, 'plugin-instance-menu', 'delete')
    await wrapper.find('.delete-dialog-cancel').trigger('click')
    expect(mocks.deletePluginInstance).not.toHaveBeenCalled()

    const maint = await openTab(wrapper, 'maintenance')
    await buttonByText(maint, '回滚').trigger('click')
    await wrapper.find('.delete-dialog-cancel').trigger('click')
    expect(mocks.rollbackPlugin).not.toHaveBeenCalled()
  })

  it('requires confirmation before rolling back and explains rollback permissions in Chinese', async () => {
    const detail = makeDetail()
    detail.plugin.rollback_package_digest = 'sha256:rollback-digest'
    detail.plugin.rollback_permissions = ['http.inspect:archive', 'storage.read:archive']
    detail.package.permissions = ['http.respond:current']
    const wrapper = await mountPage(detail)

    const maint = await openTab(wrapper, 'maintenance')
    const preview = maint.get('[data-test="plugin-rollback-permissions"]')
    expect(preview.text()).toContain('检查 HTTP 请求（archive）')
    expect(preview.text()).toContain('读取插件存储（archive）')
    expect(preview.text()).toContain('http.inspect:archive')
    expect(preview.text()).toContain('storage.read:archive')

    await buttonByText(maint, '回滚').trigger('click')
    expect(mocks.rollbackPlugin).not.toHaveBeenCalled()
    expect(wrapper.find('.delete-dialog-title').text()).toBe('确认回滚插件')
    expect(wrapper.find('.delete-dialog-stub').text()).toContain('检查 HTTP 请求（archive）')
    expect(wrapper.find('.delete-dialog-stub').text()).toContain('读取插件存储（archive）')
    expect(wrapper.find('.delete-dialog-stub').text()).toContain('http.inspect:archive')
    expect(wrapper.find('.delete-dialog-stub').text()).toContain('storage.read:archive')
    expect(wrapper.find('.delete-dialog-stub').text()).not.toContain('http.respond:current')
    await wrapper.find('.delete-dialog-confirm').trigger('click')
    await flushPromises()
    expect(mocks.rollbackPlugin).toHaveBeenCalledWith('official.waf', ['http.inspect:archive', 'storage.read:archive'])
  })

  it('promotes lifecycle controls in header and organizes nodes, logs, and maintenance into workbench tabs', async () => {
    const wrapper = await mountPage(undeployedDetail())
    expect(pagePrimaryButtons(wrapper).map((button) => button.text())).toEqual(['开始部署'])
    expectMaintenanceOnlyInMaintenanceTab(wrapper)
    expect(wrapper.find('[data-test="plugin-lifecycle-enable"]').exists()).toBe(true)
    expect(await actionMenuEntry(wrapper, 'plugin-header-menu', 'refresh')).toBeTruthy()
    expect(await actionMenuEntry(wrapper, 'plugin-header-menu', 'disable')).toBeNull()

    const nodes = await openTab(wrapper, 'nodes')
    expect(nodes.text()).toMatch(/节点执行状态/)

    const logs = await openTab(wrapper, 'logs')
    expect(logs.text()).toMatch(/运行日志|操作时间线|生命周期/)

    const maint = await openTab(wrapper, 'maintenance')
    for (const label of maintenanceLabels) {
      expect(buttonByText(maint, label)).toBeTruthy()
    }
    expect(maint.find('[data-test="plugin-danger-zone"]').exists()).toBe(true)
    expect(maint.find('.plugin-technical').exists()).toBe(false)
    expect(maint.text()).not.toContain('插件包与风险')
  })

  it('submits the selected visible resource group and does not require an instance id field', async () => {
    mocks.configurePlugin.mockResolvedValue({ id: 'official.waf-default' })
    const wrapper = await mountPage(undeployedDetail())
    const guide = await openGuide(wrapper)
    await selectOption(guide, '[data-test="deployment-resource-group"]', 'team')
    await selectTarget(guide, 'edge-a')
    await guide.get('.declarative-field input[type="text"]').setValue('block')
    await guideSubmit(guide).trigger('click')
    await flushPromises()
    expect(mocks.configurePlugin).toHaveBeenCalledWith('official.waf', expect.objectContaining({
      instance_id: 'official.waf-default',
      resource_group_id: 'team',
      targets: ['edge-a'],
      policy_chains: [],
      bindings: []
    }))
  })

  it('keeps an installed plugin with no visible instances and opens the deploy guide on demand', async () => {
    const wrapper = await mountPage(undeployedDetail({ instances: [], agent_statuses: [] }))
    expect(wrapper.get('[data-test="plugin-task-status"]').text()).toBe('尚未部署')
    expect(deployModal(wrapper).exists()).toBe(false)
    expectMaintenanceOnlyInMaintenanceTab(wrapper)
    const modal = await openGuide(wrapper)
    expect(modal.exists()).toBe(true)
    expect(modal.attributes('data-test')).toBe('plugin-deploy-modal')
  })

  it('shows only instances from groups the current actor can see', async () => {
    mocks.actor = { permissions: ['resource.read'], visible_resource_groups: ['group-a'] }
    const detail = makeDetail()
    detail.instances = [
      makeInstance({ bindings: [], config: { mode: 'observe' } }),
      makeInstance({ id: 'waf-b', resource_group_id: 'group-b', targets: ['edge-b'], bindings: [], config: { mode: 'block' }, config_version: 2 })
    ]
    const wrapper = await mountPage(detail)
    expect(wrapper.text()).toContain('group-a')
    expect(wrapper.text()).not.toContain('group-b')
    expect(wrapper.text()).not.toContain('waf-b')
    expect(wrapper.find('input[data-test="deployment-resource-group"]').exists()).toBe(false)
  })

  it('blocks deploy when no visible resource group or agent is selected', async () => {
    mocks.fetchResourceGroups.mockResolvedValue([])
    mocks.listFleet.mockResolvedValue([])
    const wrapper = await mountPage(undeployedDetail())
    const guide = await openGuide(wrapper)
    expect(guide.text()).toContain('当前身份没有可见的资源组，无法部署。')
    expect(guideSubmit(guide).attributes('disabled')).toBeDefined()
    await guideSubmit(guide).trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('当前身份没有可见的资源组，无法部署。')
    expect(mocks.configurePlugin).not.toHaveBeenCalled()
    expect(mocks.publishPlugin).not.toHaveBeenCalled()
  })

  it('does not let a resource writer submit publish or reopen the published entry form', async () => {
    mocks.actor = { permissions: ['resource.write'], visible_resource_groups: ['group-a'] }
    const unpublished = await mountPage(unpublishedHTTPDetail())
    expect(unpublished.get('[data-test="plugin-task-status"]').text()).toBe('待发布')
    expect(unpublished.text()).toContain('需要管理员权限才能部署或发布')
    const publish = buttonByText(unpublished, '发布到域名')
    expect(publish.attributes('disabled')).toBeDefined()
    await publish.trigger('click')
    expect(mocks.publishPlugin).not.toHaveBeenCalled()
    unpublished.unmount()

    const published = await mountPage(publishedHTTPDetail())
    expect(published.get('[data-test="plugin-published-entry"]').text()).toContain('https://media.example.com')
    expect(buttonByText(published, '修改入口')).toBeUndefined()
    expect(published.find('[data-test="plugin-delete-entry"]').exists()).toBe(false)
    expect(buttonByText(published, '发布新域名')).toBeUndefined()
    const modal = await openConfigModal(published)
    expect(modal.find('[data-test="plugin-publish-needed"]').exists()).toBe(false)
    expect(modal.find('[data-test="plugin-publish-submit"]').exists()).toBe(false)
    await modal.get('.declarative-field input[type="text"]').setValue('block')
    await modalButton(modal, '保存配置').trigger('click')
    await flushPromises()
    expect(mocks.configurePlugin).toHaveBeenCalled()
    expect(mocks.publishPlugin).not.toHaveBeenCalled()
    expect(mocks.unpublishPlugin).not.toHaveBeenCalled()
  })

  it('lets a resource writer save a schema fallback form without declarative UI', async () => {
    mocks.actor = { permissions: ['resource.write'], visible_resource_groups: ['group-a'] }
    const wrapper = await mountPage()
    expect(wrapper.text()).not.toContain('当前身份只有只读权限')
    const modal = await openConfigModal(wrapper)
    await modal.get('.declarative-field input[type="text"]').setValue('block')
    await modalButton(modal, '保存配置').trigger('click')
    await flushPromises()
    expect(mocks.configurePlugin).toHaveBeenCalledWith('official.waf', expect.objectContaining({
      instance_id: 'waf-a',
      config: { mode: 'block' }
    }))
  })

  it('lets a resource writer save a plugin that already has declarative UI', async () => {
    mocks.actor = { permissions: ['resource.write'], visible_resource_groups: ['group-a'] }
    const detail = makeDetail({
      package: {
        ...makeDetail().package,
        declarative_ui: {
          schema_version: 1,
          title: 'WAF',
          components: [{ type: 'text', id: 'mode', label: '模式', binding: '/mode' }],
          actions: [{ type: 'submit', id: 'save', label: '保存配置' }]
        }
      }
    })
    const wrapper = await mountPage(detail)
    const modal = await openConfigModal(wrapper)
    await modal.get('.declarative-field input[type="text"]').setValue('block')
    await modalButton(modal, '保存配置').trigger('click')
    await flushPromises()
    expect(mocks.configurePlugin).toHaveBeenCalledWith('official.waf', expect.objectContaining({
      config: { mode: 'block' }
    }))
  })

  it('keeps configuration closed for members without write permission', async () => {
    mocks.actor = { permissions: ['resource.read'], visible_resource_groups: ['group-a'] }
    const wrapper = await mountPage()
    expect(wrapper.text()).toContain('当前身份只有只读权限')
    expect(buttonByText(wrapper, '编辑配置')).toBeUndefined()
    expect(configModal(wrapper).exists()).toBe(false)
    expect(mocks.configurePlugin).not.toHaveBeenCalled()
  })

  it('lets a readonly actor see the next task without submitting deploy or publish', async () => {
    mocks.actor = { permissions: ['resource.read'], visible_resource_groups: ['group-a'] }
    const undeployed = await mountPage(withHTTPBackend(undeployedDetail()))
    expect(undeployed.get('[data-test="plugin-task-status"]').text()).toBe('尚未部署')
    expect(undeployed.text()).toContain('需要管理员权限才能部署或发布')
    const start = buttonByText(undeployed, '开始部署')
    if (start) {
      expect(start.attributes('disabled')).toBeDefined()
      await start.trigger('click')
    }
    expect(mocks.configurePlugin).not.toHaveBeenCalled()
    expect(mocks.publishPlugin).not.toHaveBeenCalled()

    const unpublished = await mountPage(unpublishedHTTPDetail())
    expect(unpublished.get('[data-test="plugin-task-status"]').text()).toBe('待发布')
    expect(unpublished.text()).toContain('需要管理员权限才能部署或发布')
    const publish = buttonByText(unpublished, '发布到域名')
    if (publish) {
      expect(publish.attributes('disabled')).toBeDefined()
      await publish.trigger('click')
    }
    expect(mocks.publishPlugin).not.toHaveBeenCalled()
  })

  it('does not call configurePlugin when visible schema validation fails', async () => {
    const detail = makeDetail({
      package: {
        ...makeDetail().package,
        config_schema: {
          type: 'object',
          required: ['mode', 'port'],
          properties: {
            mode: { type: 'string', title: '模式', minLength: 2, pattern: '^[a-z]+$' },
            port: { type: 'number', title: '端口', minimum: 1, maximum: 65535 },
            sources: {
              type: 'array',
              items: {
                type: 'object',
                required: ['host'],
                properties: { host: { type: 'string', title: '主机', minLength: 2 } }
              }
            }
          }
        }
      },
      instances: [makeInstance({
        config: { mode: 'X', port: 0, sources: [{ host: 'a' }] }
      })]
    })
    const wrapper = await mountPage(detail)
    const modal = await openConfigModal(wrapper)
    await modalButton(modal, '保存配置').trigger('click')
    await flushPromises()
    expect(mocks.configurePlugin).not.toHaveBeenCalled()
    expect(modal.text()).toMatch(/至少 2 个字符|格式不匹配/)
    expect(modal.text()).toContain('不能小于 1')
  })

  it('saves nested objects and arrays from the schema fallback form', async () => {
    const detail = makeDetail({
      package: {
        ...makeDetail().package,
        config_schema: {
          type: 'object',
          properties: {
            credentials: { type: 'object', title: '凭据', properties: { region: { type: 'string', title: '区域' } } },
            sources: {
              type: 'array',
              title: '源',
              items: { type: 'object', properties: { host: { type: 'string', title: '主机' } } }
            }
          }
        }
      },
      instances: [makeInstance({
        config: { credentials: { region: 'us' }, sources: [{ host: 'a.example' }] }
      })]
    })
    const wrapper = await mountPage(detail)
    const modal = await openConfigModal(wrapper)
    await modal.get('.declarative-section input[type="text"]').setValue('eu')
    await modal.findAll('button').find((button) => button.text() === '+ 添加').trigger('click')
    const itemInputs = modal.findAll('.declarative-array-item input[type="text"]')
    await itemInputs[1].setValue('b.example')
    await modalButton(modal, '保存配置').trigger('click')
    await flushPromises()
    expect(mocks.configurePlugin).toHaveBeenCalledWith('official.waf', expect.objectContaining({
      config: { credentials: { region: 'eu' }, sources: [{ host: 'a.example' }, { host: 'b.example' }] }
    }))
  })

  it('saves an empty required array when the schema does not declare minItems', async () => {
    const detail = makeDetail({
      package: {
        ...makeDetail().package,
        config_schema: {
          type: 'object',
          required: ['apps'],
          properties: {
            apps: {
              type: 'array',
              maxItems: 128,
              items: {
                type: 'object',
                required: ['image', 'rule_ref'],
                properties: {
                  image: { type: 'string', minLength: 1 },
                  rule_ref: { type: 'string', minLength: 1 }
                }
              }
            }
          }
        }
      },
      instances: [makeInstance({ config: {} })]
    })
    const wrapper = await mountPage(detail)
    const modal = await openConfigModal(wrapper)
    await modalButton(modal, '保存配置').trigger('click')
    await flushPromises()
    expect(modal.text()).not.toContain('此项为必填')
    expect(mocks.configurePlugin).toHaveBeenCalledWith('official.waf', expect.objectContaining({
      config: { apps: [] }
    }))
  })

  it('opens the requested deployment once, without submitting or leaving an action in the URL', async () => {
    mocks.routeQuery = { action: 'deploy', source: 'list' }
    const wrapper = await mountPage(undeployedDetail())
    expect(deployModal(wrapper).exists()).toBe(true)
    expect(mocks.replace).toHaveBeenCalledWith({ query: { source: 'list' } })
    expect(mocks.configurePlugin).not.toHaveBeenCalled()
    expect(mocks.publishPlugin).not.toHaveBeenCalled()
  })

  it('ignores stale publish shortcuts and requests without deployment rights', async () => {
    mocks.routeQuery = { action: 'publish' }
    const first = await mountPage(undeployedDetail())
    expect(deployModal(first).exists()).toBe(false)
    mocks.actor = { permissions: ['resource.read'], visible_resource_groups: ['group-a'] }
    mocks.routeQuery = { action: 'deploy' }
    const viewer = await mountPage(undeployedDetail())
    expect(deployModal(viewer).exists()).toBe(false)
    expect(mocks.configurePlugin).not.toHaveBeenCalled()
    expect(mocks.publishPlugin).not.toHaveBeenCalled()
  })

  it('opens the undeployed primary action into the deploy modal instead of an inline config form', async () => {
    const wrapper = await mountPage(undeployedDetail())
    expect(deployModal(wrapper).exists()).toBe(false)
    expect(wrapper.find('[data-test="plugin-task-guide"]').exists()).toBe(false)
    expect(wrapper.find('.declarative-field').exists()).toBe(false)
    expect(firstScreenText(wrapper)).toContain('选择节点即可开始部署')
    expect(firstScreenText(wrapper)).toContain('尚未部署')

    const guide = await openGuide(wrapper)
    expect(guide.attributes('data-test')).toBe('plugin-deploy-modal')
    expect(guide.find('.declarative-field input[type="text"]').exists()).toBe(true)
    expect(wrapper.find('[data-test="plugin-task-center"] .declarative-field').exists()).toBe(false)
  })

  it('does not write when the instance config modal is cancelled after editing', async () => {
    const wrapper = await mountPage()
    expect(wrapper.find('.instance-facts .declarative-field').exists()).toBe(false)
    const modal = await openConfigModal(wrapper)
    await modal.get('.declarative-field input[type="text"]').setValue('block')
    await modal.get('[data-test="plugin-modal-cancel"]').trigger('click')
    await flushPromises()
    expect(configModal(wrapper).exists()).toBe(false)
    expect(mocks.configurePlugin).not.toHaveBeenCalled()
    expect(mocks.publishPlugin).not.toHaveBeenCalled()
  })

  it('does not write when the deploy modal is cancelled', async () => {
    const wrapper = await mountPage(undeployedDetail())
    const guide = await openGuide(wrapper)
    await selectTarget(guide, 'edge-a')
    await guide.get('.declarative-field input[type="text"]').setValue('block')
    await guide.get('[data-test="plugin-modal-cancel"]').trigger('click')
    await flushPromises()
    expect(deployModal(wrapper).exists()).toBe(false)
    expect(mocks.configurePlugin).not.toHaveBeenCalled()
    expect(mocks.publishPlugin).not.toHaveBeenCalled()
    expect(mocks.enablePlugin).not.toHaveBeenCalled()
  })

  it('limits deploy pickers to visible resource groups and agents', async () => {
    mocks.actor = { permissions: ['resource.write'], visible_resource_groups: ['team'] }
    mocks.fetchResourceGroups.mockResolvedValue([
      { id: 'default', name: '默认组' },
      { id: 'team', name: '团队组' },
      { id: 'hidden', name: '隐藏组' }
    ])
    const writerPage = await mountPage(undeployedDetail())
    expect(writerPage.text()).toContain('需要管理员权限才能部署或发布')
    expect(buttonByText(writerPage, '开始部署')?.attributes('disabled') || 'missing').not.toBeUndefined()
    writerPage.unmount()

    mocks.actor = { permissions: ['*'], visible_resource_groups: [] }
    const wrapper = await mountPage(undeployedDetail())
    const guide = await openGuide(wrapper)
    const groupSelect = findControl(guide, ['plugin-guide-resource-group', 'deployment-resource-group'])
    expect(groupSelect).toBeTruthy()
    expect((await getSelectOptions(guide, '[data-test="deployment-resource-group"]')).map((option) => option.value)).toEqual(['default', 'team', 'hidden'])
    const targets = guide.findAll('[data-test="plugin-guide-target"], [data-test="deployment-agent"]')
    expect(targets.map((input) => input.element.value).sort()).toEqual(['edge-a', 'edge-b'])
    expect(guide.findAll('.plugin-deployment__agent input[type="checkbox"]').length).toBe(2)
    expect(guide.find('input[data-test="deployment-resource-group"]').exists()).toBe(false)
  })

  it('lets the deploy modal search nodes server-side through NodePicker instead of loading every node', async () => {
    mocks.listFleet.mockResolvedValue([
      { id: 'hangzhou', name: '阿里云-杭州', status: 'online' },
      { id: 'core', name: 'core', status: 'offline' },
      { id: 'debian', name: 'debian-jnp12', status: 'online' }
    ])
    const wrapper = await mountPage(undeployedDetail())
    const guide = await openGuide(wrapper)
    expect(guide.find('.plugin-deployment__agent-grid').exists()).toBe(false)
    const picker = guide.findComponent({ name: 'NodePicker' })
    expect(picker.exists()).toBe(true)
    expect(picker.props('kind')).toBe('plugin_target')
    expect(picker.props('multiple')).toBe(true)
  })

  it('reuses the page services when a modal opens right after load, and refetches once they are stale', async () => {
    const schema = { type: 'object', properties: { rule_ref: { type: 'string', title: '规则' } } }
    mocks.listServices.mockResolvedValue([
      { id: 12, kind: 'web', name: 'media', entry_agent_id: 'edge-a', entry: { frontend_url: 'https://media.example.com' } }
    ])
    const now = vi.spyOn(Date, 'now')
    let clock = 1_000_000
    now.mockImplementation(() => clock)
    try {
      const wrapper = await mountPage(makeDetail({
        package: { ...makeDetail().package, config_schema: schema },
        instances: [makeInstance({ config: {} })]
      }))
      expect(mocks.listServices).toHaveBeenCalledTimes(1)
      const modal = await openConfigModal(wrapper)
      await flushPromises()
      expect(mocks.listServices).toHaveBeenCalledTimes(1)
      expect(modal.exists()).toBe(true)
      await modalButton(modal, '取消').trigger('click')
      await flushPromises()

      clock += 31_000
      await openConfigModal(wrapper)
      await flushPromises()
      expect(mocks.listServices).toHaveBeenCalledTimes(2)
    } finally {
      now.mockRestore()
    }
  })

  it('renders rule_ref as a select of host HTTP rules and blocks an empty required value', async () => {
    const schema = {
      type: 'object',
      required: ['rule_ref'],
      properties: {
        rule_ref: { type: 'string', title: '规则', minLength: 1, maxLength: 128 },
        note: { type: 'string', title: '备注' }
      }
    }
    const visibleServices = [
      { id: 12, kind: 'web', name: 'media', entry_agent_id: 'edge-a', entry: { frontend_url: 'https://media.example.com' } },
      { id: 13, kind: 'web', name: 'tv', entry_agent_id: 'edge-b', entry: { frontend_url: 'https://tv.example.com' } }
    ]
    mocks.listServices.mockResolvedValue(visibleServices)

    const undeployed = await mountPage(undeployedDetail({
      package: { ...makeDetail().package, config_schema: schema }
    }))
    const deploy = await openGuide(undeployed)
    await flushPromises()
    const deployRule = deploy.findAll('.declarative-field').find((field) => field.text().includes('规则'))
    expect(deployRule).toBeTruthy()
    expect(deployRule.find('[data-test="declarative-select"]').exists()).toBe(true)
    expect(deployRule.find('select').exists()).toBe(false)
    expect(deployRule.find('input[type="text"]').exists()).toBe(false)
    expect((await getSelectOptions(deployRule, '[data-test="declarative-select"]')).map((option) => option.value)).toEqual([
      'https://media.example.com',
      'https://tv.example.com'
    ])
    undeployed.unmount()

    // The modal reuses the services the page loaded (fresh for 30 s), so
    // the empty list is in place before the page mounts.
    mocks.listServices.mockResolvedValue([])
    const empty = await mountPage(makeDetail({
      package: { ...makeDetail().package, config_schema: schema },
      instances: [makeInstance({ config: {} })]
    }))
    const emptyModal = await openConfigModal(empty)
    await flushPromises()
    expect(emptyModal.text()).toMatch(/当前没有可见的服务/)
    await modalButton(emptyModal, '保存配置').trigger('click')
    await flushPromises()
    expect(mocks.configurePlugin).not.toHaveBeenCalled()
    empty.unmount()

    mocks.listServices.mockResolvedValue(visibleServices)
    const wrapper = await mountPage(makeDetail({
      package: { ...makeDetail().package, config_schema: schema },
      instances: [makeInstance({ config: {} })]
    }))
    const modal = await openConfigModal(wrapper)
    await flushPromises()
    const ruleField = modal.findAll('.declarative-field').find((field) => field.text().includes('规则'))
    expect(ruleField).toBeTruthy()
    expect(ruleField.find('[data-test="declarative-select"]').exists()).toBe(true)
    expect(ruleField.find('select').exists()).toBe(false)
    expect(ruleField.find('input[type="text"]').exists()).toBe(false)
    expect((await getSelectOptions(ruleField, '[data-test="declarative-select"]')).map((option) => option.value)).toEqual([
      'https://media.example.com',
      'https://tv.example.com'
    ])
    await selectOption(ruleField, '[data-test="declarative-select"]', 'https://media.example.com')
    await modalButton(modal, '保存配置').trigger('click')
    await flushPromises()
    expect(mocks.configurePlugin).toHaveBeenCalledWith('official.waf', expect.objectContaining({
      config: expect.objectContaining({ rule_ref: 'https://media.example.com' })
    }))
  })

  it('keeps maintenance and audit details in dedicated tabs after deployment', async () => {
    const wrapper = await mountPage()
    expect(wrapper.get('[data-test="plugin-task-status"]').text()).toBe('已可用')
    expect(firstScreenButtons(wrapper).some((button) => button.text() === '编辑配置')).toBe(true)
    expect(wrapper.find('[data-test="plugin-task-center"] .declarative-field').exists()).toBe(false)
    expect((await actionMenuEntry(wrapper, 'plugin-instance-menu', 'delete')).textContent.trim()).toBe('删除实例')
    expectMaintenanceOnlyInMaintenanceTab(wrapper)

    const nodes = await openTab(wrapper, 'nodes')
    expect(nodes.text()).toContain('节点执行状态')

    const logs = await openTab(wrapper, 'logs')
    expect(logs.text()).toMatch(/运行日志/)
    expect(wrapper.find('[data-test="plugin-audit-panel"]').exists()).toBe(false)
    const audit = await openTab(wrapper, 'audit')
    expect(audit.attributes('role')).toBe('tabpanel')
    expect(mocks.replace).toHaveBeenLastCalledWith({ query: { tab: 'audit' } })
    expect(wrapper.find('[data-test="plugin-logs-panel"]').exists()).toBe(false)

    const maint = await openTab(wrapper, 'maintenance')
    expect(buttonByText(maint, '导出脱敏诊断')).toBeTruthy()
  })

  it('keeps an execution-face deploy action available after the first instance', async () => {
    const base = makeDetail()
    const wrapper = await mountPage({
      ...base,
      faces: [{ face_id: 'agent-execution', host_scope: 'agent' }]
    })

    expect(buttonByText(wrapper, '部署')).toBeTruthy()
    await buttonByText(wrapper, '部署').trigger('click')
    await flushPromises()
    expect(deployModal(wrapper).exists()).toBe(true)
  })

  it('does not expose deployment for a local-management-only plugin', async () => {
    const base = makeDetail()
    const wrapper = await mountPage({
      ...base,
      instances: [],
      faces: [{ face_id: 'local-management', host_scope: 'control-plane' }]
    })

    expect(buttonByText(wrapper, '开始部署')).toBeFalsy()
    expect(buttonByText(wrapper, '部署')).toBeFalsy()
  })

  it('does not offer a second instance for a plugin that owns a global control-plane surface', async () => {
    const base = makeDetail()
    const wrapper = await mountPage({
      ...base,
      package: {
        ...base.package,
        manifest: { ...base.package.manifest, extension_points: ['ui.route', 'resource.group'] }
      },
      faces: [
        { face_id: 'local-management', host_scope: 'control-plane' },
        { face_id: 'agent-execution', host_scope: 'agent' }
      ],
      target_eligibility: { canonical_local_target_id: 'local', agent_targets_allowed: true }
    })
    expect(buttonByText(wrapper, '部署')).toBeFalsy()
    expect(buttonByText(wrapper, '部署到节点')).toBeTruthy()
    expect(buttonByText(wrapper, '编辑配置')).toBeTruthy()

    await buttonByText(wrapper, '部署到节点').trigger('click')
    await flushPromises()
    const modal = wrapper.get('[data-test="plugin-deploy-modal"]')
    expect(modal.get('[data-test="plugin-deployment-face-agent"]').attributes('aria-selected')).toBe('true')
    expect(modal.findAll('[data-test="deployment-agent"]').find((input) => input.element.value === 'edge-a').element.checked).toBe(true)
    await modalButton(modal, '部署 Agent 执行面').trigger('click')
    await flushPromises()
    expect(mocks.configurePlugin).toHaveBeenCalledWith('official.waf', expect.objectContaining({
      instance_id: 'waf-a',
      targets: ['edge-a']
    }))
    expect(mocks.deletePluginInstance).not.toHaveBeenCalled()
  })

  it('projects pending Agent targets and blocks another deployment while they are applying', async () => {
    const base = makeDetail()
    const wrapper = await mountPage({
      ...base,
      package: {
        ...base.package,
        manifest: { ...base.package.manifest, extension_points: ['ui.route', 'resource.group'] }
      },
      faces: [
        { face_id: 'local-management', host_scope: 'control-plane' },
        { face_id: 'agent-execution', host_scope: 'agent' }
      ],
      target_eligibility: { canonical_local_target_id: 'local', agent_targets_allowed: true },
      instances: [makeInstance({
        targets: ['edge-a'],
        pending_operation_id: 'op-configure',
        pending_targets: ['edge-a', 'edge-b'],
        current_state: 'applying'
      })]
    })

    const face = wrapper.get('[data-test="plugin-face-agent-execution"]')
    expect(face.text()).toContain('Edge A、Edge B')
    const deploy = wrapper.get('[data-test="plugin-deploy-execution-face"]')
    expect(deploy.text()).toBe('节点变更应用中…')
    expect(deploy.attributes('disabled')).toBeDefined()
  })

  it.each([1, 500])('keeps all %i other targets when removing one execution face', async count => {
    const otherTargets = Array.from({ length: count }, (_, i) => i ? 'edge-' + i : 'edge-b')
    const wrapper = await mountPage(redactPluginProjection(makeDetail({
      package: {
        ...makeDetail().package,
        manifest: { ...makeDetail().package.manifest, extension_points: ['ui.route', 'resource.group'] },
        config_schema: {
          type: 'object',
          properties: {
            mode: { type: 'string' },
            status: { type: 'string', readOnly: true },
            generation: { type: 'string', hostInjected: true }
          }
        }
      },
      faces: [
        { face_id: 'local-management', host_scope: 'control-plane' },
        { face_id: 'agent-execution', host_scope: 'agent' }
      ],
      instances: [makeInstance({ targets: ['edge-a', ...otherTargets], bindings: [], config: { mode: 'block', status: 'ready', generation: 'old-generation' } })],
      agent_statuses: [{
        instance_id: 'waf-a', agent_id: 'edge-a', target_scope: 'active', runtime_state: 'active',
        desired_revision: 1, current_revision: 1
      }]
    })))
    const statusPanel = await openTab(wrapper, 'nodes')
    await chooseMenuAction(statusPanel, 'plugin-agent-menu', 'uninstall')
    expect(wrapper.find('.delete-dialog-title').text()).toBe('确认卸载节点执行面')
    await wrapper.find('.delete-dialog-confirm').trigger('click')
    await flushPromises()
    expect(mocks.configurePlugin).toHaveBeenCalledWith('official.waf', expect.objectContaining({
      instance_id: 'waf-a',
      targets: otherTargets,
      config: { mode: 'block' }
    }))
    expect(mocks.deletePluginInstance).not.toHaveBeenCalled()
    expect(mocks.uninstallPlugin).not.toHaveBeenCalled()
  })

  it('does not offer a deploy action for an undeployed control-plane managed plugin', async () => {
    const wrapper = await mountPage(undeployedDetail({
      package: {
        ...makeDetail().package,
        manifest: { id: 'shadowsocks-server', name: 'Shadowsocks 服务', extension_points: ['ui.route', 'resource.group'] }
      }
    }))
    expect(buttonByText(wrapper, '开始部署')).toBeFalsy()
    expect(buttonByText(wrapper, '部署')).toBeFalsy()
    expect(buttonByText(wrapper, '部署到节点')).toBeFalsy()
    expect(wrapper.get('[data-test="plugin-task-status"]').text()).toBe('尚未部署')
  })

  it('opens the in-page management href in the current window instead of the published frontend url', async () => {
    mocks.fetchPluginUIRoutes.mockResolvedValue([
      { id: 'official.waf', label: 'WAF', href: '/panel-api/plugins/official.waf/' }
    ])
    const wrapper = await mountPage(publishedHTTPDetail())
    const manage = wrapper.get('.page-header [data-test="plugin-open-manage"]')
    expect(manage.text()).toBe('打开管理页')
    expect(manage.attributes('href')).toBe('/panel-api/plugins/official.waf/')
    expect(manage.attributes('href')).not.toBe('https://media.example.com')
    expect(manage.attributes('target')).toBeUndefined()
    const entry = wrapper.get('[data-test="plugin-published-entry"] a.plugin-http-entry__url')
    expect(entry.attributes('href')).toBe('https://media.example.com')
    expect(entry.attributes('target')).toBe('_blank')
  })

  it('resolves the management href from ui_route_id when it differs from plugin id', async () => {
    mocks.fetchPluginUIRoutes.mockResolvedValue([
      { id: 'docker-app', href: '/panel-api/plugins/docker-app/' }
    ])
    const wrapper = await mountPage(makeDetail({
      plugin: { ...makeDetail().plugin, plugin_id: 'official.docker-app' },
      package: {
        ...makeDetail().package,
        manifest: { ...makeDetail().package.manifest, ui_route_id: 'docker-app', extension_points: ['ui.route'] }
      }
    }))
    expect(wrapper.get('[data-test="plugin-open-manage"]').attributes('href')).toBe('/panel-api/plugins/docker-app/')
    expect(wrapper.find('[data-test="plugin-published-entries"]').exists()).toBe(false)
  })

  it('hides the management entry when the plugin has no ui route', async () => {
    const wrapper = await mountPage(publishedHTTPDetail())
    expect(wrapper.find('[data-test="plugin-open-manage"]').exists()).toBe(false)
    expect(wrapper.find('[data-test="plugin-manage-open"]').exists()).toBe(false)
  })

  it('hides the management entry when ui routes fail to load', async () => {
    mocks.fetchPluginUIRoutes.mockRejectedValue(new Error('ui routes unavailable'))
    const wrapper = await mountPage(makeDetail())
    expect(wrapper.find('[data-test="plugin-open-manage"]').exists()).toBe(false)
    expect(wrapper.find('[data-test="plugin-overview-panel"]').exists()).toBe(true)
  })

  it('passes selected instance targets into logs and omits unrelated fleet agents', async () => {
    mocks.fetchPluginLogs.mockResolvedValue({
      entries: [{ agent_id: 'edge-a', level: 'info', message: 'hello', created_at: '2026-08-01T00:00:00Z' }],
      next_cursor: ''
    })
    const wrapper = await mountPage()
    expect(mocks.fetchPluginLogs).not.toHaveBeenCalled()
    const logsPanel = await openTab(wrapper, 'logs')
    const logs = logsPanel.get('.plugin-log-viewer')
    const options = await agentChoices(logs)
    expect(options.find((option) => option.value === 'edge-a')?.label).toBe('Edge A')
    expect(options.some((option) => option.value === 'edge-b')).toBe(false)
    expect(options.some((option) => option.value === 'control-plane')).toBe(false)
    expect(logs.get('.plugin-log-list strong').text()).toBe('Edge A')
    expect(logs.get('.plugin-log-list li > span').text()).toBe('hello')
    await pickAgent(logs, 'edge-a')
    await flushPromises()
    expect(mocks.fetchPluginLogs).toHaveBeenLastCalledWith('official.waf', 'waf-a', expect.objectContaining({ agentID: 'edge-a', limit: 50 }))
  })

  it('limits log agent filters to the selected instance targets', async () => {
    mocks.fetchPluginLogs.mockResolvedValue({ entries: [], next_cursor: '' })
    const wrapper = await mountPage(makeDetail({
      instances: [
        makeInstance({ id: 'waf-a', resource_group_id: 'group-a', bindings: [], config: { mode: 'observe' } }),
        makeInstance({ id: 'waf-b', resource_group_id: 'group-b', targets: ['edge-b'], bindings: [], config: { mode: 'block' }, config_version: 2 })
      ]
    }))
    const logsPanel = await openTab(wrapper, 'logs')
    expect((await agentChoices(logsPanel)).map((option) => option.value)).toEqual(['', 'edge-a'])
    expect(logsPanel.get('.plugin-log-viewer').text()).toContain('暂无宿主持久化运行日志。')

    await wrapper.get('[data-test="plugin-logs-instance-tabs"] button:last-child').trigger('click')
    await flushPromises()
    const nextOptions = await agentChoices(logsPanel)
    expect(nextOptions.map((option) => option.value)).toEqual(['', 'edge-b'])
    expect(nextOptions.some((option) => option.value === 'control-plane')).toBe(false)
  })

  it('does not keep the previous instance log filter after switching tabs', async () => {
    mocks.fetchPluginLogs.mockImplementation(async (_pluginId, instanceId, options = {}) => {
      if (instanceId === 'waf-a') {
        return {
          entries: [{
            agent_id: options.agentID || 'edge-a',
            level: 'info',
            message: options.agentID ? 'filtered-a' : 'from-a',
            created_at: '2026-08-01T00:00:00Z'
          }],
          next_cursor: ''
        }
      }
      return {
        entries: [{ agent_id: 'edge-b', level: 'info', message: 'from-b', created_at: '2026-08-03T00:00:00Z' }],
        next_cursor: ''
      }
    })
    const wrapper = await mountPage(makeDetail({
      instances: [
        makeInstance({ id: 'waf-a', resource_group_id: 'group-a', bindings: [], config: { mode: 'observe' } }),
        makeInstance({ id: 'waf-b', resource_group_id: 'group-b', targets: ['edge-b'], bindings: [], config: { mode: 'block' }, config_version: 2 })
      ]
    }))
    const logsPanel = await openTab(wrapper, 'logs')
    await pickAgent(logsPanel, 'edge-a')
    await flushPromises()
    expect(mocks.fetchPluginLogs).toHaveBeenLastCalledWith('official.waf', 'waf-a', expect.objectContaining({ agentID: 'edge-a' }))

    await wrapper.get('[data-test="plugin-logs-instance-tabs"] button:last-child').trigger('click')
    await flushPromises()
    expect(mocks.fetchPluginLogs).toHaveBeenLastCalledWith('official.waf', 'waf-b', expect.objectContaining({ agentID: '' }))
    expect(await agentValue(logsPanel)).toBe('')
    const nextOptions = await agentChoices(logsPanel)
    expect(nextOptions.map((option) => option.value)).toEqual(['', 'edge-b'])
    expect(nextOptions.some((option) => option.value === 'edge-a')).toBe(false)
    expect(logsPanel.get('.plugin-log-viewer').text()).toContain('from-b')
    expect(logsPanel.get('.plugin-log-viewer').text()).not.toContain('from-a')
    expect(logsPanel.get('.plugin-log-viewer').text()).not.toContain('filtered-a')
  })

  it('falls back to agent id in logs when the agent has no name', async () => {
    mocks.listFleet.mockResolvedValue([{ id: 'edge-a', status: 'online' }])
    mocks.fetchPluginLogs.mockResolvedValue({
      entries: [
        { agent_id: 'edge-a', level: 'info', message: 'hello', created_at: '2026-08-02T00:00:00Z' },
        { agent_id: 'ghost', level: 'info', message: 'unknown', created_at: '2026-08-01T00:00:00Z' }
      ],
      next_cursor: ''
    })
    const wrapper = await mountPage()
    const logsPanel = await openTab(wrapper, 'logs')
    const logs = logsPanel.get('.plugin-log-viewer')
    const options = await agentChoices(logs)
    expect(options.find((option) => option.value === 'edge-a')?.label).toBe('edge-a')
    // An id that is not a known node is not offered by NodePicker, yet its rows still read the id.
    expect(options.some((option) => option.value === 'ghost')).toBe(false)
    expect(options.some((option) => option.value === 'control-plane')).toBe(false)
    expect(logs.findAll('.plugin-log-list strong').map((node) => node.text())).toEqual(['edge-a', 'ghost'])
  })

  it('filters host control-plane logs from the named agent dropdown', async () => {
    mocks.fetchPluginLogs.mockResolvedValue({
      entries: [{ agent_id: 'control-plane', level: 'info', message: 'http: Accept error', created_at: '2026-08-24T06:55:53Z' }],
      next_cursor: ''
    })
    const wrapper = await mountPage()
    const logsPanel = await openTab(wrapper, 'logs')
    const logs = logsPanel.get('.plugin-log-viewer')
    const options = await agentChoices(logs)
    expect(options.find((option) => option.value === 'control-plane')?.label).toBe('控制面')
    expect(options.some((option) => option.value === 'edge-b')).toBe(false)
    expect(logs.get('.plugin-log-list strong').text()).toBe('控制面')
    await pickAgent(logs, 'control-plane')
    await flushPromises()
    expect(mocks.fetchPluginLogs).toHaveBeenLastCalledWith('official.waf', 'waf-a', expect.objectContaining({ agentID: 'control-plane', limit: 50 }))
  })

  it('shows SkeletonList while loading and ErrorState with retry on initial load failure', async () => {
    let rejectLoad
    mocks.fetchPluginDetail.mockImplementationOnce(() => new Promise((_, reject) => { rejectLoad = reject }))
    const wrapper = mount(PluginDetailPage, {
      global: { stubs: { RouterLink: { props: ['to'], template: '<a :href="to"><slot /></a>' } } }
    })
    mountedWrappers.push(wrapper)
    expect(wrapper.find('main').exists()).toBe(false)
    expect(wrapper.find('.skeleton-list').exists()).toBe(true)
    expect(wrapper.find('.spinner').exists()).toBe(false)

    rejectLoad(new Error('detail service down'))
    await flushPromises()
    expect(wrapper.find('.error-state-container').exists()).toBe(true)
    expect(wrapper.text()).toContain('读取失败')
    expect(wrapper.text()).toContain('detail service down')
  })

  it('shows an explicit empty log body instead of a blank row', async () => {
    mocks.fetchPluginLogs.mockResolvedValue({
      entries: [{ agent_id: 'edge-a', level: 'info', message: '', created_at: '2026-08-01T00:00:00Z' }],
      next_cursor: ''
    })
    const wrapper = await mountPage()
    const logsPanel = await openTab(wrapper, 'logs')
    const row = logsPanel.get('.plugin-log-list li')
    expect(row.get('.plugin-log-level').text()).toBe('info')
    expect(row.get('strong').text()).toBe('Edge A')
    expect(row.get('header + span').text()).toBe('无日志正文')
  })

  it('deduplicates background polling errors into a gentle retry banner without spamming error toasts', async () => {
    vi.useFakeTimers()
    try {
      const wrapper = await mountPage()
      expect(wrapper.find('[data-test="plugin-poll-error"]').exists()).toBe(false)

      mocks.fetchPluginDetail.mockRejectedValue(new Error('network error'))
      await vi.advanceTimersByTimeAsync(5000)
      await flushPromises()
      expect(wrapper.get('[data-test="plugin-poll-error"]').text()).toContain('暂时连不上服务')
      expect(messageStore.state.messages).toHaveLength(0)

      await vi.advanceTimersByTimeAsync(5000)
      await flushPromises()
      expect(wrapper.findAll('[data-test="plugin-poll-error"]')).toHaveLength(1)
      expect(messageStore.state.messages).toHaveLength(0)

      mocks.fetchPluginDetail.mockResolvedValue(makeDetail())
      await wrapper.get('[data-test="plugin-poll-retry"]').trigger('click')
      await flushPromises()
      expect(wrapper.find('[data-test="plugin-poll-error"]').exists()).toBe(false)
    } finally {
      vi.useRealTimers()
    }
  })

  it('syncs workbench tabs with URL query, handles invalid/hidden tabs, and renders badges', async () => {
    mocks.routeQuery = { tab: 'invalid-tab' }
    mocks.fetchPluginOperations.mockResolvedValue([
      { id: 'op-run', kind: 'upgrade', status: 'running', created_at: '2026-08-02T00:00:00Z' }
    ])
    const wrapper = await mountPage(makeDetail({
      available_update: { version: '2.0.0', source_id: 'official', source_kind: 'official' },
      agent_statuses: [
        { instance_id: 'waf-a', agent_id: 'edge-a', target_scope: 'active', runtime_state: 'failed', desired_revision: 2, current_revision: 1 }
      ]
    }))
    expect(wrapper.get('[data-test="plugin-tab-overview"]').attributes('aria-selected')).toBe('true')
    expect(wrapper.get('[data-test="plugin-tab-nodes"]').text()).toContain('1')
    expect(wrapper.get('[data-test="plugin-tab-audit"]').text()).toContain('1')
    expect(wrapper.get('[data-test="plugin-available-update"]').text()).toContain('可升级至 v2.0.0')

    await openTab(wrapper, 'nodes')
    expect(mocks.replace).toHaveBeenCalledWith({ query: { tab: 'nodes' } })

    await openTab(wrapper, 'overview')
    expect(mocks.replace).toHaveBeenLastCalledWith({ query: {} })
    wrapper.unmount()

    mocks.routeQuery = { tab: 'nodes' }
    const localOnly = await mountPage(makeDetail({
      faces: [{ face_id: 'local-management', host_scope: 'control-plane' }]
    }))
    expect(localOnly.find('[data-test="plugin-tab-nodes"]').exists()).toBe(false)
    expect(localOnly.get('[data-test="plugin-tab-overview"]').attributes('aria-selected')).toBe('true')
  })

  it('opens the failing instance from the overview without first loading unrelated logs', async () => {
    const wrapper = await mountPage(makeDetail({
      instances: [
        makeInstance({ id: 'waf-a', targets: ['edge-a'] }),
        makeInstance({ id: 'waf-b', targets: ['edge-b'], bindings: [] })
      ],
      agent_statuses: [
        { instance_id: 'waf-a', agent_id: 'edge-a', runtime_state: 'active' },
        { instance_id: 'waf-b', agent_id: 'edge-b', runtime_state: 'failed', runtime_error_code: 'CONFIG_INVALID' }
      ]
    }))
    const progress = wrapper.get('[data-test="plugin-rollout"]')
    expect(progress.text()).toContain('1/2')
    expect(progress.text()).toContain('Edge B')
    expect(progress.text()).toContain('CONFIG_INVALID')
    expect(mocks.fetchPluginLogs).not.toHaveBeenCalled()
    await progress.get('[data-test="plugin-first-issue-logs"]').trigger('click')
    await flushPromises()
    expect(mocks.fetchPluginLogs).toHaveBeenCalledTimes(1)
    expect(mocks.fetchPluginLogs).toHaveBeenCalledWith('official.waf', 'waf-b', expect.objectContaining({ agentID: 'edge-b' }))
    expect(wrapper.get('[data-testid="filter-chip-agent"]').text()).toContain('Edge B')
  })

  it('opens issues across visible instances and takes the affected node into its own logs', async () => {
    mocks.routeQuery = { tab: 'nodes', scope: 'all', state: 'issues' }
    const wrapper = await mountPage(makeDetail({
      instances: [
        makeInstance({ id: 'waf-a', targets: ['edge-a'] }),
        makeInstance({ id: 'waf-b', targets: ['edge-b'], bindings: [] })
      ],
      agent_statuses: [
        { instance_id: 'waf-a', agent_id: 'edge-a', runtime_state: 'active' },
        { instance_id: 'waf-b', agent_id: 'edge-b', runtime_state: 'failed', runtime_error_code: 'CONFIG_INVALID' }
      ]
    }))
    expect(wrapper.get('[data-test="plugin-agent-execution-status"]').text()).toContain('Edge B')
    expect(wrapper.findAll('[data-test="plugin-agent-execution-status"]')).toHaveLength(1)
    expect(mocks.fetchPluginLogs).not.toHaveBeenCalled()
    await wrapper.get('[data-test="plugin-agent-logs"]').trigger('click')
    await flushPromises()
    expect(mocks.fetchPluginLogs).toHaveBeenCalledTimes(1)
    expect(mocks.fetchPluginLogs).toHaveBeenCalledWith('official.waf', 'waf-b', expect.objectContaining({ agentID: 'edge-b' }))
    expect(mocks.replace).toHaveBeenLastCalledWith({ query: { tab: 'logs' } })
    expect(wrapper.get('[data-testid="filter-chip-agent"]').text()).toContain('Edge B')
    await wrapper.get('[data-test="plugin-logs-instance-tabs"] button:first-child').trigger('click')
    await flushPromises()
    expect(mocks.fetchPluginLogs).toHaveBeenLastCalledWith('official.waf', 'waf-a', expect.objectContaining({ agentID: '' }))
  })

  it('retains the overview when history cannot load and retries without losing the selected instance', async () => {
    mocks.fetchPluginOperations.mockRejectedValueOnce(new Error('temporary error'))
    const wrapper = await mountPage(publishedHTTPDetail())
    expect(wrapper.get('[data-test="plugin-published-entry"]').text()).toContain('https://media.example.com')
    await wrapper.get('[data-test="plugin-partial-error"] button').trigger('click')
    await flushPromises()
    expect(mocks.fetchPluginOperations).toHaveBeenCalledTimes(2)
    expect(wrapper.find('[data-test="plugin-partial-error"]').exists()).toBe(false)
    await wrapper.get('[data-test="plugin-view-targets"]').trigger('click')
    expect(mocks.replace).toHaveBeenLastCalledWith({ query: { tab: 'nodes' } })
  })

  it('resolves a node beyond the first options page and searches its status without refetching', async () => {
    const targets = Array.from({ length: 201 }, (_, i) => 'node-' + i)
    mocks.listFleet.mockResolvedValue(targets.map((id, i) => ({ id, name: 'Site ' + i, status: 'online' })))
    const wrapper = await mountPage(makeDetail({
      instances: [makeInstance({ targets, bindings: [] })],
      agent_statuses: targets.map(agent_id => ({ instance_id: 'waf-a', agent_id, runtime_state: 'active' }))
    }))
    const nodes = await openTab(wrapper, 'nodes')
    expect(nodes.findAll('[data-test="plugin-agent-execution-status"]')).toHaveLength(20)
    const calls = mocks.listFleet.mock.calls.length
    await nodes.get('[data-testid="filter-toolbar-search"]').setValue('Site 200')
    expect(nodes.findAll('[data-test="plugin-agent-execution-status"]')).toHaveLength(1)
    expect(nodes.get('.agent-status__name').text()).toBe('Site 200')
    expect(mocks.listFleet).toHaveBeenCalledTimes(calls)
  })

  it('filters agent execution statuses by selected instance by default and lets users switch to all instances', async () => {
    const wrapper = await mountPage(makeDetail({
      instances: [
        makeInstance({ id: 'waf-a', resource_group_id: 'group-a', targets: ['edge-a'] }),
        makeInstance({ id: 'waf-b', resource_group_id: 'group-b', targets: ['edge-b'] })
      ],
      agent_statuses: [
        { instance_id: 'waf-a', agent_id: 'edge-a', target_scope: 'active', runtime_state: 'active', desired_revision: 1, current_revision: 1 },
        { instance_id: 'waf-b', agent_id: 'edge-b', target_scope: 'active', runtime_state: 'failed', desired_revision: 2, current_revision: 1 }
      ]
    }))

    const nodes = await openTab(wrapper, 'nodes')
    expect(nodes.findAll('[data-test="plugin-agent-execution-status"]')).toHaveLength(1)
    expect(nodes.text()).toContain('Edge A')
    expect(nodes.text()).not.toContain('Edge B')

    await nodes.get('[data-testid="plugin-agent-scope-all"]').trigger('click')
    await flushPromises()
    expect(nodes.findAll('[data-test="plugin-agent-execution-status"]')).toHaveLength(2)
    expect(nodes.text()).toContain('Edge A')
    expect(nodes.text()).toContain('Edge B')
  })

  it('provides a manual copy field on clipboard failure without changing another entry', async () => {
    mocks.copyText.mockResolvedValueOnce({ ok: false })
    const wrapper = await mountPage(publishedHTTPDetail())
    const entries = wrapper.get('[data-test="plugin-published-entries"]')
    await entries.get('[data-test="plugin-copy-entry"]').trigger('click')
    await flushPromises()
    expect(entries.get('textarea[readonly]').element.value).toBe('https://media.example.com')
    mocks.copyText.mockResolvedValueOnce({ ok: true })
    await entries.get('[data-test="plugin-copy-entry"]').trigger('click')
    await flushPromises()
    expect(entries.find('textarea').exists()).toBe(false)
  })

  it('keeps credentials out of published entry actions and hidden copy text', async () => {
    const wrapper = await mountPage(publishedHTTPDetail({ entry: { frontend_url: 'https://private-user@media.example.com' } }))
    const item = wrapper.get('[data-test="plugin-published-entry"]')
    expect(item.html()).not.toContain('private-user')
    expect(item.find('a.plugin-http-entry__url').exists()).toBe(false)
    expect(item.find('[data-test="plugin-copy-entry"]').exists()).toBe(false)
  })

  it('copies published HTTP entry URL and avoids legacy btn-* classes across workbench tabs', async () => {
    const wrapper = await mountPage(publishedHTTPDetail({
      plugin: { ...makeDetail().plugin, rollback_package_digest: 'sha256:rb' }
    }))
    await wrapper.get('[data-test="plugin-copy-entry"]').trigger('click')
    await flushPromises()
    expect(mocks.copyText).toHaveBeenCalledWith('https://media.example.com')
    expect(wrapper.find('.btn-primary, .btn-secondary, .btn-ghost, .btn-sm').exists()).toBe(false)

    await openTab(wrapper, 'nodes')
    expect(wrapper.find('.btn-primary, .btn-secondary, .btn-ghost, .btn-sm').exists()).toBe(false)

    await openTab(wrapper, 'logs')
    expect(wrapper.find('.btn-primary, .btn-secondary, .btn-ghost, .btn-sm').exists()).toBe(false)

    await openTab(wrapper, 'maintenance')
    expect(wrapper.find('.btn-primary, .btn-secondary, .btn-ghost, .btn-sm').exists()).toBe(false)
  })

  it('states one status in the header and only entry and targets in the overview', async () => {
    const wrapper = await mountPage(publishedHTTPDetail())
    const overview = wrapper.get('[data-test="plugin-overview-panel"]')
    expect(wrapper.findAll('[data-test="plugin-task-status"]')).toHaveLength(1)
    expect(wrapper.find('[data-test="plugin-task-center"]').exists()).toBe(false)
    expect(overview.findAll('section').map((section) => section.attributes('data-test'))).toEqual(['plugin-published-entries', 'plugin-instances'])
    expect(overview.text()).not.toContain('已可用')
    expect(overview.find('[data-test="plugin-target-state"]').exists()).toBe(false)
    const details = pluginDetails(wrapper)
    expect(details.element.open).toBeFalsy()
    expect(details.text()).toContain('waf-a')
  })

  it('keeps the version in the collapsed details and only the available update in the header', async () => {
    const wrapper = await mountPage(publishedHTTPDetail({ available_update: { version: '1.1.0', source_id: 'official', source_kind: 'official' } }))
    const header = wrapper.get('.page-header')
    expect(header.text()).not.toContain('v1.0.0')
    expect(header.get('[data-test="plugin-available-update"]').text()).toContain('v1.1.0')
    expect(pluginDetails(wrapper).element.open).toBeFalsy()
    expect(pluginDetails(wrapper).text()).toContain('插件版本v1.0.0')

    const undeployed = await mountPage(undeployedDetail())
    expect(undeployed.get('.page-header').text()).not.toContain('v1.0.0')
    expect(pluginDetails(undeployed).text()).toBe('详细信息插件版本v1.0.0')
  })

  const dualFaces = [
    { face_id: 'local-management', host_scope: 'control-plane' },
    { face_id: 'agent-execution', host_scope: 'agent' }
  ]

  it.each([
    ['with', ['ui.route', 'resource.group'], []],
    ['without', [], ['开始部署']]
  ])('states a dual-face plugin %s a management surface as undeployed only once', async (_, extensionPoints, deployButtons) => {
    const base = undeployedDetail()
    const wrapper = await mountPage({
      ...base,
      package: { ...base.package, manifest: { ...base.package.manifest, extension_points: extensionPoints } },
      faces: dualFaces,
      target_eligibility: { canonical_local_target_id: 'local', agent_targets_allowed: true }
    })
    expect(wrapper.get('[data-test="plugin-task-status"]').text()).toBe('尚未部署')
    expect(wrapper.find('[data-test="plugin-instances"]').exists()).toBe(false)
    expect(firstScreenText(wrapper).match(/尚未部署/g)).toHaveLength(1)
    expect(firstScreenButtons(wrapper).map((button) => button.text()).filter((text) => text.includes('部署'))).toEqual(deployButtons)
  })

  // Same names and shapes as the plugin list.
  it.each([
    ['every node failed', {}, ['failed'], '异常', 'square'],
    ['some nodes failed', {}, ['failed', 'active'], '已降级', 'triangle'],
    ['every node works', {}, ['active', 'active'], '已可用', 'dot'],
    ['disabling is requested', { desired_lifecycle: 'disabled' }, ['failed'], '已停用', 'dash'],
    ['a change is in progress', { pending_operation_id: 'op', pending_kind: 'configure' }, ['failed'], '处理中', 'ring'],
    ['a change is being applied', { current_lifecycle: 'applying' }, ['active'], '处理中', 'ring'],
    ['a rollback is running', { current_lifecycle: 'rolling_back' }, ['active'], '处理中', 'ring'],
    ['an upgrade is running', { pending_operation_id: 'op', pending_kind: 'upgrade' }, ['failed'], '正在升级', 'ring']
  ])('names the plugin state in the header when %s', async (_, plugin, runtimeStates, status, shape) => {
    const base = makeDetail()
    const wrapper = await mountPage({
      ...base,
      plugin: { ...base.plugin, ...plugin },
      agent_statuses: runtimeStates.map((state, index) => ({ instance_id: 'waf-a', agent_id: `edge-${index}`, available: true, runtime_state: state }))
    })
    const badge = wrapper.get('[data-test="plugin-task-status"]')
    expect(badge.text()).toBe(status)
    expect(badge.get('[data-shape]').attributes('data-shape')).toBe(shape)
  })

  it.each([
    ['repeats nothing when the header already says it', { current_lifecycle: 'degraded' }, 'degraded', '已降级', null],
    ['names a face problem the header does not show', { current_lifecycle: 'active' }, 'degraded', '已可用', '管理面降级'],
    ['names a face problem hidden behind an upgrade', { current_lifecycle: 'degraded', pending_kind: 'upgrade', pending_operation_id: 'op-upgrade' }, 'degraded', '正在升级', '管理面降级']
  ])('compares the face state with the shown status: %s', async (_, plugin, currentState, status, faceState) => {
    const base = makeDetail()
    const wrapper = await mountPage({
      ...base,
      plugin: { ...base.plugin, ...plugin },
      faces: dualFaces,
      instances: [makeInstance({ current_state: currentState })]
    })
    expect(wrapper.get('[data-test="plugin-task-status"]').text()).toBe(status)
    const states = wrapper.findAll('[data-test="plugin-target-state"]')
    expect(states.map((state) => state.text())).toEqual(faceState ? [faceState] : [])
    if (faceState) expect(states[0].attributes('data-tone')).toBe('warning')
  })

  it('names the node of an entry when several nodes are involved', async () => {
    const wrapper = await mountPage(publishedHTTPDetail({
      instances: [makeInstance({ targets: ['edge-a', 'edge-b'], bindings: [] })]
    }))
    expect(wrapper.get('[data-test="plugin-published-entry"]').text()).toContain('Edge A')
  })
})
