import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { config } from '@vue/test-utils'
import { shallowRef } from 'vue'
import { createNodePickerStub, serveAgentOptions } from '../../test/nodePickerStub.js'

// NodePicker (vue-query backed) is stubbed with the test fleet everywhere.
const fleetRef = shallowRef([])
config.global.stubs = { ...config.global.stubs, NodePicker: createNodePickerStub(() => fleetRef.value) }
import PluginDetailPage from './PluginDetailPage.vue'
import { chooseMenuAction } from '../../components/plugins/pluginTestHelpers.js'

const mountedWrappers = []

afterEach(() => {
  while (mountedWrappers.length) {
    mountedWrappers.pop().unmount()
  }
  document.body.innerHTML = ''
})

const mocks = vi.hoisted(() => ({
  get: vi.fn(),
  post: vi.fn(),
  listFleet: vi.fn(),
  listServices: vi.fn(),
  fetchServicesPage: vi.fn(),
  fetchPluginUIRoutes: vi.fn(),
  refreshActor: vi.fn(),
  replace: vi.fn(),
  routeQuery: {},
  actor: { permissions: ['*'], visible_resource_groups: [] }
}))
vi.mock('../../api/client', () => ({ api: { get: mocks.get, post: mocks.post }, longRunningRequest: { timeout: 0 } }))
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
vi.mock('vue-router', () => ({
  useRoute: () => ({ params: { id: 'rpc.plugin' }, query: mocks.routeQuery }),
  useRouter: () => ({ push: vi.fn(), replace: mocks.replace })
}))
vi.mock('../../api/operations', () => ({ retryRevision: vi.fn() }))
vi.mock('../../context/useAccessControl', async (original) => {
  const actual = await original()
  return {
    ...actual,
    useAccessControl: () => ({
      actor: { value: mocks.actor },
      can: (permission) => mocks.actor.permissions.includes('*') || mocks.actor.permissions.includes(permission),
      refreshActor: mocks.refreshActor
    })
  }
})
vi.mock('../../components/DeleteConfirmDialog.vue', () => ({
  default: {
    name: 'DeleteConfirmDialog',
    props: ['show', 'title', 'message', 'name', 'confirmText', 'loading'],
    emits: ['confirm', 'cancel'],
    template: '<div v-if="show" class="delete-dialog-stub"><div class="delete-dialog-title">{{ title }}</div><button class="delete-dialog-confirm" @click="$emit(\'confirm\')">{{ confirmText }}</button><button class="delete-dialog-cancel" @click="$emit(\'cancel\')">取消</button></div>'
  }
}))
vi.mock('../../components/base/BaseModal.vue', () => ({
  default: {
    name: 'BaseModal',
    props: ['modelValue', 'title', 'subtitle', 'size', 'showFooter', 'closeOnClickModal', 'dataTest'],
    emits: ['update:modelValue', 'confirm'],
    template: '<div v-if="modelValue" class="base-modal-stub" :data-test="dataTest"><button type="button" class="modal__close" data-test="modal-close" @click="$emit(\'update:modelValue\', false)">关闭</button><slot /><slot name="footer" /></div>'
  }
}))

function buttonByText(wrapper, text) {
  return wrapper.findAll('button').find((button) => button.text() === text)
}

async function openConfigModal(wrapper) {
  await wrapper.findAll('button').find((button) => button.text() === '编辑配置').trigger('click')
  return wrapper.get('[data-test="plugin-instance-config-modal"]')
}

function visibleServices() {
  return [
    { id: 21, kind: 'web', name: 'media', entry_agent_id: 'edge-a', enabled: true, entry: { frontend_url: 'https://media.example.com' } },
    { id: 22, kind: 'web', name: 'tv', entry_agent_id: 'edge-b', enabled: true, entry: { frontend_url: 'https://tv.example.com' } }
  ]
}

function taskGuide(wrapper) {
  const guide = wrapper.find('[data-test="plugin-task-guide"]')
  if (guide.exists()) return guide
  const modal = wrapper.find('[data-test="plugin-deploy-modal"]')
  if (modal.exists()) return modal
  return wrapper
}

function findControl(root, testIds, labelPattern) {
  for (const id of testIds) {
    const node = root.find(`[data-test="${id}"]`)
    if (!node.exists()) continue
    if (['INPUT', 'SELECT', 'TEXTAREA'].includes(node.element.tagName)) return node
    const inner = node.find('input, select, textarea')
    return inner.exists() ? inner : node
  }
  if (!labelPattern) return null
  const label = root.findAll('label').find((node) => labelPattern.test(node.text()))
  if (!label) return null
  const inner = label.find('input, select, textarea')
  return inner.exists() ? inner : null
}

async function chooseTarget(guide, agentId) {
  const named = findControl(guide, ['plugin-guide-target', 'deployment-target', 'plugin-deploy-target'])
  if (named && named.element.tagName === 'SELECT') {
    await named.setValue(agentId)
    return
  }
  const match = guide.findAll('[data-test="plugin-guide-target"], [data-test="deployment-agent"], input[type="radio"], .plugin-deployment__agent input, .plugin-guide__agent input').find((input) => input.element.value === agentId)
  if (!match) throw new Error(`deployment target ${agentId} was not rendered`)
  if (match.element.type === 'checkbox' || match.element.type === 'radio') await match.setChecked(true)
  else await match.setValue(agentId)
}

async function fillPublishedEntry(guide, host, https) {
  const hostNode = findControl(guide, ['plugin-guide-domain', 'deployment-domain', 'deployment-frontend-host', 'plugin-publish-domain'], /入口域名|^域名$/)
  const urlNode = findControl(guide, ['deployment-frontend-url', 'plugin-publish-frontend-url'], /访问地址|frontend/)
  const httpsNode = findControl(guide, ['plugin-guide-https', 'deployment-https', 'plugin-publish-https'], /HTTPS|https/)
  if (hostNode) await hostNode.setValue(host)
  else if (urlNode) await urlNode.setValue(`${https ? 'https' : 'http'}://${host}`)
  else throw new Error('entry domain field was not rendered')
  if (!httpsNode) {
    if (urlNode) return
    throw new Error('HTTPS field was not rendered')
  }
  if (httpsNode.element.tagName === 'SELECT') {
    const options = Array.from(httpsNode.element.options || []).map((option) => option.value)
    if (options.some((value) => String(value).includes('://'))) await httpsNode.setValue(https ? 'https://' : 'http://')
    else await httpsNode.setValue(https ? 'https' : 'http')
    return
  }
  if (httpsNode.element.type === 'checkbox' || httpsNode.element.type === 'radio') await httpsNode.setValue(https)
  else await httpsNode.setValue(https)
}

function guideSubmitButton(guide) {
  const named = guide.find('[data-test="plugin-task-primary"]')
  if (named.exists()) return named
  return ['发布到域名', '部署并发布', '保存入口', '发布', '开始部署', '部署']
    .map((label) => buttonByText(guide, label))
    .find(Boolean) || guide.find('button.btn-primary, button.btn--primary')
}

function writePaths() {
  return mocks.post.mock.calls.map((call) => String(call[0] || ''))
}

function httpBackendManifest(overrides = {}) {
  return {
    id: 'rpc.plugin',
    name: 'RPC Plugin',
    description: '把媒体站发布到一个节点',
    extension_points: ['http.backend-provider'],
    http_backend_providers: [{ id: 'default', display_name: 'Default' }],
    ...overrides
  }
}

function productionDetail(overrides = {}) {
  return {
    plugin: { plugin_id: 'rpc.plugin', current_lifecycle: 'disabled', desired_lifecycle: 'disabled', active_source_kind: 'official' },
    package: {
      manifest: httpBackendManifest(),
      runtime: { kind: 'rpc-service' },
      artifacts: [],
      permissions: [],
      permission_diff: { added: [], removed: [] },
      config_schema: { type: 'object', properties: { mode: { type: 'string', title: '模式' } } }
    },
    faces: [
      { face_id: 'local-management', host_scope: 'control-plane' },
      { face_id: 'agent-execution', host_scope: 'agent' }
    ],
    target_eligibility: { canonical_local_target_id: 'local-control', agent_targets_allowed: true },
    instances: [],
    agent_statuses: [],
    published_entries: [],
    ...overrides
  }
}

function deployedInstance(overrides = {}) {
  return {
    id: 'rpc.plugin-default',
    resource_group_id: 'default',
    targets: ['edge-a'],
    policy_chains: [],
    bindings: [],
    config: { mode: 'observe' },
    config_version: 1,
    current_state: 'active',
    ...overrides
  }
}

function stubReads(detail) {
  mocks.get.mockImplementation(async (path) => {
    if (path.endsWith('/operations')) {
      return { data: { operations: [{ id: 'op-audit', kind: 'configure', status: 'succeeded', actor_id: 'admin', created_at: '2026-08-17T00:00:00Z' }] } }
    }
    if (path.includes('/access/resource-groups')) {
      return { data: { resource_groups: [{ id: 'default', name: '默认组' }, { id: 'group-a', name: '组 A' }] } }
    }
    if (path.includes('/services')) {
      return { data: { items: visibleServices(), total: visibleServices().length } }
    }
    if (path.includes('/logs')) return { data: { entries: [{ created_at: '2026-08-17T00:00:00Z', agent_id: 'edge-a', message: 'ready' }], next_cursor: '' } }
    return { data: detail }
  })
}

async function mountDetail(detail) {
  stubReads(detail)
  mocks.listFleet.mockResolvedValue([
    { id: 'edge-a', name: 'Edge A', status: 'online' },
    { id: 'edge-b', name: 'Edge B', status: 'online' }
  ])
  mocks.listServices.mockResolvedValue(visibleServices())
  mocks.fetchServicesPage.mockResolvedValue({ items: visibleServices(), total: 2 })
  mocks.fetchPluginUIRoutes.mockResolvedValue([])
  const wrapper = mount(PluginDetailPage, { global: { stubs: { RouterLink: { template: '<a><slot /></a>' } } } })
  mountedWrappers.push(wrapper)
  await flushPromises()
  return wrapper
}

async function openTaskGuide(wrapper, actionLabel) {
  const existing = wrapper.find('[data-test="plugin-task-guide"]')
  if (existing.exists() && ['开始部署', '发布到域名'].includes(actionLabel)) return existing
  if (actionLabel === '修改入口') {
    await chooseMenuAction(wrapper, 'plugin-entry-menu', 'edit')
    return taskGuide(wrapper)
  }
  const button = buttonByText(wrapper, actionLabel)
  if (!button) throw new Error(`${actionLabel} was not rendered`)
  await button.trigger('click')
  await flushPromises()
  return taskGuide(wrapper)
}

describe('PluginDetailPage production API projection', () => {
  beforeEach(() => {
    mocks.get.mockReset()
    mocks.post.mockReset()
    mocks.listFleet.mockReset()
    mocks.listServices.mockReset()
    mocks.fetchServicesPage.mockReset()
    mocks.fetchPluginUIRoutes.mockReset().mockResolvedValue([])
    mocks.refreshActor.mockReset()
    mocks.replace.mockReset()
    mocks.routeQuery = {}
    mocks.actor = { permissions: ['*'], visible_resource_groups: [] }
    mocks.listServices.mockResolvedValue(visibleServices())
    mocks.fetchServicesPage.mockResolvedValue({ items: visibleServices(), total: 2 })
  })

  it('saves a nested schema fallback form and blocks invalid configure posts', async () => {
    mocks.listFleet.mockResolvedValue([{ id: 'edge-a', name: 'Edge A', status: 'online' }])
    mocks.get.mockImplementation(async (path) => {
      if (path.endsWith('/operations')) return { data: { operations: [] } }
      if (path.includes('/access/resource-groups')) return { data: { resource_groups: [{ id: 'default', name: '默认组' }] } }
      return { data: {
        plugin: { plugin_id: 'rpc.plugin', current_lifecycle: 'active', active_source_kind: 'official' },
        package: {
          manifest: { id: 'rpc.plugin', name: 'RPC Plugin' }, runtime: { kind: 'rpc-service' }, artifacts: [], permissions: [], permission_diff: { added: [], removed: [] },
          config_schema: {
            type: 'object',
            required: ['region'],
            properties: {
              region: { type: 'string', title: '区域', minLength: 2 },
              sources: {
                type: 'array',
                title: '源',
                items: { type: 'object', required: ['host'], properties: { host: { type: 'string', title: '主机', minLength: 2 } } }
              }
            }
          }
        },
        instances: [{
          id: 'instance-a', resource_group_id: 'default', targets: ['edge-a'], policy_chains: [], bindings: [],
          config: { region: 'X', sources: [{ host: 'a' }] },
          config_version: 1, current_state: 'active'
        }],
        agent_statuses: []
      } }
    })
    mocks.post.mockResolvedValue({ data: { result: {} } })
    const wrapper = mount(PluginDetailPage, { global: { stubs: { RouterLink: { template: '<a><slot /></a>' } } } })
    mountedWrappers.push(wrapper)
    await flushPromises()

    const modal = await openConfigModal(wrapper)
    await modal.findAll('button').find((button) => button.text() === '保存配置').trigger('click')
    await flushPromises()
    expect(mocks.post).not.toHaveBeenCalled()
    expect(modal.text()).toContain('至少 2 个字符')

    const inputs = modal.findAll('.declarative-field input[type="text"]')
    await inputs[0].setValue('eu')
    await inputs[1].setValue('edge.example')
    await modal.findAll('button').find((button) => button.text() === '保存配置').trigger('click')
    await flushPromises()
    expect(mocks.post).toHaveBeenCalledWith('/plugins/rpc.plugin/configure', expect.objectContaining({
      config: { region: 'eu', sources: [{ host: 'edge.example' }] }
    }), { timeout: 0 })
  })
})

describe('PluginDetailPage task-center production API projection', () => {
  beforeEach(() => {
    mocks.get.mockReset()
    mocks.post.mockReset()
    mocks.listFleet.mockReset()
    mocks.listServices.mockReset()
    mocks.fetchServicesPage.mockReset()
    mocks.fetchPluginUIRoutes.mockReset().mockResolvedValue([])
    mocks.refreshActor.mockReset()
    mocks.replace.mockReset()
    mocks.routeQuery = {}
    mocks.actor = { permissions: ['*'], visible_resource_groups: [] }
    mocks.listServices.mockResolvedValue(visibleServices())
    mocks.fetchServicesPage.mockResolvedValue({ items: visibleServices(), total: 2 })
  })

  it('publishes one node and one enabled HTTP entry through the real plugin adapter', async () => {
    const published = {
      rule_id: 12,
      agent_id: 'edge-a',
      frontend_url: 'https://media.example.com',
      enabled: true,
      accessible: true
    }
    mocks.post.mockResolvedValue({
      data: {
        result: {
          instance: { ...deployedInstance(), bindings: [{ consumer: { kind: 'http_rule', id: '12' }, target_agent_id: 'edge-a' }] },
          published_entries: [published]
        }
      }
    })
    const wrapper = await mountDetail(productionDetail())
    const guide = await openTaskGuide(wrapper, '开始部署')
    await chooseTarget(guide, 'edge-a')
    await fillPublishedEntry(guide, 'media.example.com', true)
    const mode = guide.find('.declarative-field input[type="text"]')
    if (mode.exists()) await mode.setValue('observe')
    await guideSubmitButton(guide).trigger('click')
    await flushPromises()

    expect(writePaths()).toEqual(['/plugins/rpc.plugin/publish'])
    expect(mocks.post).toHaveBeenCalledWith('/plugins/rpc.plugin/publish', expect.objectContaining({
      targets: ['edge-a'],
      frontend_url: 'https://media.example.com'
    }), { timeout: 0 })
    const body = mocks.post.mock.calls[0][1]
    expect(body).not.toHaveProperty('provider_id')
    expect(body).not.toHaveProperty('backends')
    expect(body).not.toHaveProperty('rule_id')
    expect(writePaths().some((path) => path.includes('/rules') || path.endsWith('/configure'))).toBe(false)
  })
})
