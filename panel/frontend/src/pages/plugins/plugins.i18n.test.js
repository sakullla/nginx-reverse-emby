import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { config } from '@vue/test-utils'
import { shallowRef } from 'vue'
import { createNodePickerStub, serveAgentOptions } from '../../test/nodePickerStub.js'

// NodePicker (vue-query backed) is stubbed with the test fleet everywhere.
const fleetRef = shallowRef([])
config.global.stubs = { ...config.global.stubs, NodePicker: createNodePickerStub(() => fleetRef.value) }
import { collectLeakedChinese, useEnglishLocale } from '../../test/zeroLeak.js'
import PluginsPage from './PluginsPage.vue'
import PluginDetailPage from './PluginDetailPage.vue'
import PluginMarketplacePage from './PluginMarketplacePage.vue'
import PluginMarketplaceDetailPage from './PluginMarketplaceDetailPage.vue'
import PluginRepositoriesPage from './PluginRepositoriesPage.vue'
import PluginOperationTimeline from '../../components/operations/PluginOperationTimeline.vue'
import OperationStatus from '../../components/operations/OperationStatus.vue'
import OperationStatusList from '../../components/operations/OperationStatusList.vue'
import { useOperationsStore } from '../../stores/operations'

useEnglishLocale()

const mocks = vi.hoisted(() => ({
  fetchPlugins: vi.fn(),
  fetchPluginDetail: vi.fn(),
  fetchPluginOperations: vi.fn(),
  fetchPluginLogs: vi.fn(),
  fetchPluginPackageDetail: vi.fn(),
  listFleet: vi.fn(),
  listServices: vi.fn(),
  fetchServicesPage: vi.fn(),
  fetchPluginUIRoutes: vi.fn(),
  fetchResourceGroups: vi.fn(),
  fetchRepositorySources: vi.fn(),
  fetchRepositoryContents: vi.fn(),
  installPlugin: vi.fn(),
  upgradePlugin: vi.fn(),
  configurePlugin: vi.fn(),
  publishPlugin: vi.fn(),
  unpublishPlugin: vi.fn(),
  enablePlugin: vi.fn(),
  disablePlugin: vi.fn(),
  rollbackPlugin: vi.fn(),
  uninstallPlugin: vi.fn(),
  deletePluginInstance: vi.fn(),
  waitForPluginOperation: vi.fn(),
  invokePluginDynamicAction: vi.fn(),
  retryRevision: vi.fn(),
  rollbackRevision: vi.fn(),
  dismissOperation: vi.fn(),
  push: vi.fn(),
  replace: vi.fn(),
  routeParams: { id: 'official.waf', pluginId: 'official.waf' },
  routeQuery: {}
}))

vi.mock('vue-router', () => ({
  useRoute: () => ({ params: mocks.routeParams, query: mocks.routeQuery }),
  useRouter: () => ({ push: mocks.push, replace: mocks.replace })
}))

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

vi.mock('../../api/access', () => ({
  fetchResourceGroups: mocks.fetchResourceGroups
}))

vi.mock('../../api/plugins', () => ({
  fetchPlugins: mocks.fetchPlugins,
  fetchPluginDetail: mocks.fetchPluginDetail,
  fetchPluginOperations: mocks.fetchPluginOperations,
  fetchPluginLogs: mocks.fetchPluginLogs,
  fetchPluginPackageDetail: mocks.fetchPluginPackageDetail,
  installPlugin: mocks.installPlugin,
  upgradePlugin: mocks.upgradePlugin,
  configurePlugin: mocks.configurePlugin,
  publishPlugin: mocks.publishPlugin,
  unpublishPlugin: mocks.unpublishPlugin,
  enablePlugin: mocks.enablePlugin,
  disablePlugin: mocks.disablePlugin,
  rollbackPlugin: mocks.rollbackPlugin,
  uninstallPlugin: mocks.uninstallPlugin,
  deletePluginInstance: mocks.deletePluginInstance,
  waitForPluginOperation: mocks.waitForPluginOperation,
  invokePluginDynamicAction: mocks.invokePluginDynamicAction
}))

vi.mock('../../api/pluginRepositories', () => ({
  fetchRepositorySources: mocks.fetchRepositorySources,
  fetchRepositoryContents: mocks.fetchRepositoryContents,
  createRepositorySource: vi.fn(),
  updateRepositorySource: vi.fn(),
  deleteRepositorySource: vi.fn(),
  refreshRepositorySource: vi.fn()
}))

vi.mock('../../api/operations', async (original) => {
  const actual = await original()
  return {
    ...actual,
    retryRevision: mocks.retryRevision,
    rollbackRevision: mocks.rollbackRevision,
    dismissOperationStatus: mocks.dismissOperation
  }
})

// The operations tray names nodes via /agents/options?ids= and reads
// revisions via GET /agents/{id}; both are stubbed here.
vi.mock('../../hooks/useAgentOptions', () => ({
  useAgentOptionsByIds: () => ({ data: { value: { items: [{ id: 'edge-a', name: 'Edge A', status: 'online' }] } } })
}))
vi.mock('@tanstack/vue-query', async (importOriginal) => ({
  ...(await importOriginal()),
  useQueries: () => ({ value: [] })
}))
vi.mock('../../hooks/useAgents', () => ({
  useAgents: () => { throw new Error('must not load every node') }
}))

vi.mock('../../context/useAccessControl', async (original) => {
  const actual = await original()
  return {
    ...actual,
    useAccessControl: () => ({
      actor: { value: { permissions: ['*'], visible_resource_groups: [] } },
      can: () => true,
      refreshActor: vi.fn()
    })
  }
})

const ViewToggleStub = {
  props: ['view'],
  emits: ['update:view'],
  template: '<div class="view-toggle-stub"><button type="button" aria-label="Card view" @click="$emit(\'update:view\', \'card\')">Card</button><button type="button" aria-label="List view" @click="$emit(\'update:view\', \'list\')">List</button></div>'
}

const RouterLinkStub = {
  props: ['to'],
  template: '<a :href="typeof to === \'string\' ? to : \'\'"><slot /></a>'
}

const BaseModalStub = {
  props: ['modelValue', 'title', 'subtitle', 'size', 'showFooter', 'closeOnClickModal', 'dataTest'],
  emits: ['update:modelValue', 'confirm'],
  template: '<div v-if="modelValue" class="modal-stub" :data-test="dataTest"><h2>{{ title }}</h2><p v-if="subtitle">{{ subtitle }}</p><slot /><slot name="footer" /></div>'
}

const mounted = []

afterEach(() => {
  while (mounted.length) mounted.pop().unmount()
  useOperationsStore().reset()
  document.body.innerHTML = ''
})

const sampleSources = [
  {
    id: 'official',
    name: 'Official Catalog',
    kind: 'official',
    purpose: 'market',
    risk_label: 'official',
    url: 'https://example.com/official/market.git',
    ref_kind: 'tag',
    ref_name: 'v1.4.2',
    resolved_oid: 'abcdef1234567890',
    last_result: 'succeeded',
    last_completed_at: '2026-10-01T08:00:00Z'
  }
]

const sampleCatalogEntry = {
  id: 'official.waf',
  name: 'Web Firewall',
  version: '2.1.0',
  sha256: 'a'.repeat(64),
  description: 'Inspect inbound HTTP requests for common threats.',
  blob_size: 2411724,
  runtime: { kind: 'wasm-policy', abi: 'nre:policy/v1', host_scope: 'agent' },
  compatibility: { host: '>=1.0.0', agent: '>=1.0.0' },
  capabilities: ['http.request', 'http.waf'],
  artifacts: [{ os: 'any', arch: 'wasm32', sha256: 'b'.repeat(64), size: 2411724 }],
  signature_key_id: 'official-release'
}

const sampleDetail = {
  plugin: {
    plugin_id: 'official.waf',
    current_lifecycle: 'active',
    desired_lifecycle: 'active',
    active_version: '2.0.0',
    active_source_id: 'official',
    active_source_kind: 'official',
    active_source_risk_label: 'official',
    rollback_package_digest: 'sha256:rollback-prev',
    rollback_permissions: ['http.inspect', 'secret.use']
  },
  available_update: { version: '2.1.0', source_id: 'official', source_kind: 'official' },
  package: {
    version: '2.0.0',
    manifest: {
      id: 'official.waf',
      name: 'Web Firewall',
      description: 'Inspect inbound HTTP requests.',
      extension_points: ['http.request'],
      http_backend_providers: [{ id: 'default', display_name: 'Default' }]
    },
    runtime: { kind: 'wasm-policy', abi: 'nre:policy/v1', host_scope: 'agent' },
    artifacts: [],
    permissions: ['http.inspect'],
    permission_diff: { added: [], removed: [] },
    config_schema: {
      type: 'object',
      properties: {
        mode: { type: 'string', title: 'Mode' },
        service_id: { type: 'integer', title: 'Target Service' }
      }
    }
  },
  instances: [
    {
      id: 'inst-waf',
      resource_group_id: 'default',
      targets: ['edge-a'],
      policy_chains: [],
      bindings: [{ consumer: { kind: 'http_rule', id: '12' }, target_agent_id: 'edge-a' }],
      config: { mode: 'observe', service_id: 12 },
      config_version: 3,
      current_state: 'active'
    }
  ],
  agent_statuses: [
    {
      instance_id: 'inst-waf',
      agent_id: 'edge-a',
      target_scope: 'active',
      runtime_state: 'active',
      generation_id: 'gen-3',
      current_revision: 3,
      desired_revision: 3,
      operation_kind: 'configure',
      operation_status: 'succeeded',
      reported_at: '2026-10-01T08:00:00Z',
      runtime_budget: { memory_bytes: 67108864, timeout_ms: 2000 },
      runtime_details: { crash_count: 0, restart_count: 1 }
    }
  ],
  published_entries: [
    {
      service_id: 12,
      agent_id: 'edge-a',
      instance_id: 'inst-waf',
      frontend_url: 'https://media.example.com',
      enabled: true,
      accessible: true
    }
  ]
}

beforeEach(() => {
  mocks.routeParams = { id: 'official.waf', pluginId: 'official.waf' }
  mocks.routeQuery = {}
  mocks.fetchPlugins.mockReset().mockResolvedValue([
    {
      plugin_id: 'official.waf',
      active_version: '2.0.0',
      active_source_id: 'official',
      active_source_kind: 'official',
      current_lifecycle: 'active',
      summary: {
        name: 'Web Firewall',
        description: 'Inspect inbound HTTP requests.',
        has_http_backend: true,
        instance_count: 1,
        target_agent_count: 1,
        abnormal_agent_count: 0,
        published_entry_count: 1,
        accessible_entry_count: 1,
        first_published_url: 'https://media.example.com',
        available_update: { version: '2.1.0', source_id: 'official', source_kind: 'official' }
      }
    }
  ])
  mocks.fetchPluginDetail.mockReset().mockResolvedValue(sampleDetail)
  mocks.fetchPluginOperations.mockReset().mockResolvedValue([
    {
      id: 'op-1',
      kind: 'configure',
      status: 'succeeded',
      actor_id: 'admin',
      target_revision: 3,
      created_at: '2026-10-01T07:55:00Z',
      agent_results: { 'edge-a': { state: 'succeeded' } }
    }
  ])
  mocks.fetchPluginLogs.mockReset().mockResolvedValue({
    entries: [{ id: 1, agent_id: 'edge-a', level: 'info', message: 'ready', created_at: '2026-10-01T08:00:00Z' }],
    next_cursor: ''
  })
  mocks.fetchPluginPackageDetail.mockReset().mockResolvedValue({
    digest: sampleCatalogEntry.sha256,
    version: sampleCatalogEntry.version,
    runtime: sampleCatalogEntry.runtime,
    artifacts: sampleCatalogEntry.artifacts,
    signature: { algorithm: 'ed25519', key_id: 'official-release' },
    permissions: ['http.inspect', 'secret.use'],
    permission_diff: { added: ['http.inspect'], removed: [] },
    manifest: { id: 'official.waf', name: 'Web Firewall', description: sampleCatalogEntry.description }
  })
  mocks.listFleet.mockReset().mockResolvedValue([
    { id: 'edge-a', name: 'Edge A', status: 'online', desired_revision: 3, current_revision: 3 }
  ])
  mocks.listServices.mockReset().mockResolvedValue([
    { id: 12, kind: 'web', name: 'Emby Web', entry_agent_id: 'edge-a', entry: { frontend_url: 'https://media.example.com' } }
  ])
  mocks.fetchServicesPage.mockReset().mockResolvedValue({ items: [], total: 0 })
  mocks.fetchPluginUIRoutes.mockReset().mockResolvedValue([])
  mocks.fetchResourceGroups.mockReset().mockResolvedValue([{ id: 'default', name: 'Default Group' }])
  mocks.fetchRepositorySources.mockReset().mockResolvedValue(sampleSources)
  mocks.fetchRepositoryContents.mockReset().mockResolvedValue({ entries: [sampleCatalogEntry], directPlugin: null })
})

describe('Plugin pages and operations en-US zero-leak verification', () => {
  it('renders PluginsPage in en-US with zero leaked Chinese in card and table views', async () => {
    const wrapper = mount(PluginsPage, { global: { stubs: { RouterLink: RouterLinkStub, ViewToggle: ViewToggleStub } } })
    mounted.push(wrapper)
    await flushPromises()
    expect(collectLeakedChinese(wrapper.element)).toEqual([])

    const listBtn = wrapper.findAll('button').find((btn) => btn.attributes('aria-label')?.toLowerCase().includes('list'))
    if (listBtn) {
      await listBtn.trigger('click')
      await flushPromises()
      expect(collectLeakedChinese(wrapper.element)).toEqual([])
    }
  })

  it('renders PluginDetailPage across all workbench tabs and modals in en-US with zero leaked Chinese', async () => {
    const wrapper = mount(PluginDetailPage, {
      global: { stubs: { RouterLink: RouterLinkStub, BaseModal: BaseModalStub } }
    })
    mounted.push(wrapper)
    await flushPromises()
    expect(collectLeakedChinese(wrapper.element)).toEqual([])

    // Open deploy modal and check zero leaks.
    const deployBtn = wrapper.findAll('button').find((btn) => btn.text().trim() === 'Deploy')
    if (deployBtn) {
      await deployBtn.trigger('click')
      await flushPromises()
      expect(collectLeakedChinese(wrapper.element)).toEqual([])
    }

    // Open instance config modal and check zero leaks.
    const editBtn = wrapper.findAll('button').find((btn) => btn.text().trim() === 'Edit Configuration')
    if (editBtn) {
      await editBtn.trigger('click')
      await flushPromises()
      expect(collectLeakedChinese(wrapper.element)).toEqual([])
    }

    // Switch through workbench tabs.
    for (const tab of ['nodes', 'logs', 'maintenance']) {
      await wrapper.get(`[data-test="plugin-tab-${tab}"]`).trigger('click')
      await flushPromises()
      expect(collectLeakedChinese(wrapper.element)).toEqual([])
    }
  })

  it('renders PluginMarketplacePage and PluginMarketplaceDetailPage in en-US with zero leaked Chinese', async () => {
    const market = mount(PluginMarketplacePage, {
      global: { stubs: { RouterLink: RouterLinkStub, BaseModal: BaseModalStub, ViewToggle: ViewToggleStub } }
    })
    mounted.push(market)
    await flushPromises()
    expect(collectLeakedChinese(market.element)).toEqual([])

    // Open inspect modal.
    await market.get('[data-test="marketplace-package-official.waf"]').trigger('click')
    await flushPromises()
    expect(collectLeakedChinese(market.element)).toEqual([])

    mocks.routeQuery = { source: 'official' }
    const detail = mount(PluginMarketplaceDetailPage, {
      global: { stubs: { RouterLink: RouterLinkStub, BaseModal: BaseModalStub } }
    })
    mounted.push(detail)
    await flushPromises()
    expect(collectLeakedChinese(detail.element)).toEqual([])

    // Trigger install/update confirmation modal.
    await detail.get('[data-test="marketplace-detail-action"]').trigger('click')
    await flushPromises()
    expect(collectLeakedChinese(detail.element)).toEqual([])
  })

  it('renders PluginRepositoriesPage and operation status components in en-US with zero leaked Chinese', async () => {
    const repos = mount(PluginRepositoriesPage, {
      global: { stubs: { RouterLink: RouterLinkStub, BaseModal: BaseModalStub } }
    })
    mounted.push(repos)
    await flushPromises()
    expect(collectLeakedChinese(repos.element)).toEqual([])

    // Open create repository source modal.
    const addBtn = repos.findAll('button').find((btn) => btn.text().includes('Add Source'))
    if (addBtn) {
      await addBtn.trigger('click')
      await flushPromises()
      expect(collectLeakedChinese(repos.element)).toEqual([])
    }

    const timeline = mount(PluginOperationTimeline, {
      props: {
        operations: [
          {
            id: 'op-1',
            kind: 'configure',
            status: 'failed',
            actor_id: 'admin',
            target_revision: 3,
            error: 'checksum mismatch',
            created_at: '2026-10-01T08:00:00Z',
            agent_results: { 'edge-a': { state: 'failed', error: 'timeout' } }
          }
        ],
        agents: [{ id: 'edge-a', name: 'Edge A' }]
      }
    })
    mounted.push(timeline)
    expect(collectLeakedChinese(timeline.element)).toEqual([])

    const multiAgentOp = {
      operation_id: 'op-apply-1',
      ui_status: 'failed',
      apply_status: 'failed',
      agent_id: 'edge-a',
      desired_revision: 5,
      attempt_count: 2,
      error_code: 'APPLY_FAILED',
      error_message: 'reload failed',
      agents: [
        {
          agent_id: 'edge-a',
          apply_status: 'failed',
          desired_revision: 5,
          attempt_count: 2,
          error_code: 'APPLY_FAILED',
          error_message: 'reload failed'
        },
        {
          agent_id: 'edge-b',
          apply_status: 'failed',
          desired_revision: 5,
          attempt_count: 1,
          error_code: 'TIMEOUT',
          error_message: 'apply timed out'
        }
      ]
    }
    const statusComp = mount(OperationStatus, {
      props: {
        operation: multiAgentOp,
        agentNameById: new Map([
          ['edge-a', 'Edge A'],
          ['edge-b', 'Edge B']
        ])
      }
    })
    mounted.push(statusComp)
    expect(statusComp.text()).toContain('Edge A')
    expect(statusComp.text()).toContain('Edge B')
    expect(statusComp.findAll('.operation-status__agent')).toHaveLength(2)
    expect(collectLeakedChinese(statusComp.element)).toEqual([])

    const operationsStore = useOperationsStore()
    operationsStore.reset()
    operationsStore.record({
      operation_id: 'op-apply-list-1',
      agent_id: 'edge-a',
      apply_status: 'failed',
      desired_revision: 5,
      error_code: 'APPLY_FAILED',
      error_message: 'reload failed',
      agents: [
        {
          agent_id: 'edge-a',
          apply_status: 'failed',
          desired_revision: 5,
          attempt_count: 2,
          error_code: 'APPLY_FAILED',
          error_message: 'reload failed'
        }
      ]
    })
    const listComp = mount(OperationStatusList, {
      global: { stubs: { BaseModal: BaseModalStub } }
    })
    mounted.push(listComp)
    await flushPromises()
    expect(listComp.find('.operation-list').exists()).toBe(true)
    expect(listComp.text()).toContain('Edge A')
    expect(collectLeakedChinese(listComp.element)).toEqual([])

    // Trigger retry confirm dialog to verify OperationStatusList confirmation copy has zero Chinese leaks.
    const retryBtn = listComp.findAll('button').find((btn) => btn.text().trim() === 'Retry')
    expect(retryBtn).toBeTruthy()
    await retryBtn.trigger('click')
    await flushPromises()
    expect(listComp.find('[data-test="operation-confirm-dialog"]').exists()).toBe(true)
    expect(collectLeakedChinese(listComp.element)).toEqual([])
  })
})
