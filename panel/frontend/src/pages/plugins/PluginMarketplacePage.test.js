import { reactive } from 'vue'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import PluginMarketplacePage from './PluginMarketplacePage.vue'
import { messageStore } from '../../stores/messages'

const mocks = vi.hoisted(() => ({
  fetchRepositorySources: vi.fn(), fetchRepositoryContents: vi.fn(), fetchPlugins: vi.fn(),
  fetchPluginDetail: vi.fn(), fetchPluginPackageDetail: vi.fn(), installPlugin: vi.fn(), upgradePlugin: vi.fn(), push: vi.fn(),
  replace: vi.fn(),
  refreshRepositorySource: vi.fn(), createRepositorySource: vi.fn(), updateRepositorySource: vi.fn(),
  deleteRepositorySource: vi.fn()
}))
const routeState = reactive({ query: {} })
vi.mock('vue-router', () => ({
  useRoute: () => routeState,
  useRouter: () => ({ push: mocks.push, replace: mocks.replace })
}))
vi.mock('../../context/useAccessControl', async original => ({
  ...await original(),
  useAccessControl: () => ({ actor: { value: { permissions: ['*'] } }, can: () => true })
}))
vi.mock('../../api/pluginRepositories', () => ({
  fetchRepositorySources: mocks.fetchRepositorySources,
  fetchRepositoryContents: mocks.fetchRepositoryContents,
  refreshRepositorySource: mocks.refreshRepositorySource,
  createRepositorySource: mocks.createRepositorySource,
  updateRepositorySource: mocks.updateRepositorySource,
  deleteRepositorySource: mocks.deleteRepositorySource
}))
vi.mock('../../api/plugins', () => ({
  fetchPlugins: mocks.fetchPlugins,
  fetchPluginDetail: mocks.fetchPluginDetail,
  fetchPluginPackageDetail: mocks.fetchPluginPackageDetail,
  installPlugin: mocks.installPlugin,
  upgradePlugin: mocks.upgradePlugin
}))
vi.mock('../../components/base/BaseModal.vue', () => ({
  default: {
    name: 'BaseModal',
    props: {
      modelValue: { type: Boolean, required: true },
      title: { type: String, default: '' },
      subtitle: { type: String, default: '' },
      size: { type: String, default: 'md' },
      showFooter: { type: Boolean, default: false },
      closeOnClickModal: { type: Boolean, default: true },
      dataTest: { type: String, default: '' }
    },
    emits: ['update:modelValue', 'confirm'],
    template: '<div v-if="modelValue" class="modal-stub" :data-test="dataTest"><div class="modal-title">{{ title }}</div><div class="modal-body"><slot /></div><div v-if="showFooter" class="modal-footer"><slot name="footer" /></div></div>'
  }
}))

const source = { id: 'community', name: 'Community', kind: 'custom', risk_label: 'untrusted', purpose: 'market' }
const entry = {
  id: 'official.waf', name: 'WAF', version: '1.2.0', sha256: 'a'.repeat(64),
  runtime: { kind: 'wasm-policy', abi: 'nre:policy/v1', host_scope: 'agent' },
  compatibility: { host: '*', agent: '*' },
  capabilities: ['http.waf'],
  artifacts: [{ sha256: 'b'.repeat(64), size: 42 }],
  signature_key_id: 'community-release'
}
const packageDetail = {
  digest: entry.sha256,
  version: entry.version,
  runtime: { kind: 'wasm-policy', abi: 'nre:policy/v1', host_scope: 'agent' },
  artifacts: [{ path: 'plugin.wasm', sha256: 'b'.repeat(64), size: 42, mode: 'readonly' }],
  resource_budget: { timeout_ms: 100, memory_bytes: 4096, concurrency: 1 },
  failure_policy: { on_error: 'fail-closed', core_fallback: 'block' },
  signature: { algorithm: 'ed25519', key_id: 'community-release' },
  permissions: ['http.inspect'], permission_diff: { added: ['http.inspect'], removed: [] },
  manifest: { id: entry.id, name: entry.name, extension_points: ['http.waf'], ui: '<script>packageCode()</script>' },
  config_schema: { type: 'object', properties: {} }
}

const mountedWrappers = []

function mountPage() {
  const wrapper = mount(PluginMarketplacePage, {
    global: { stubs: { RouterLink: { props: ['to'], template: '<a :href="to"><slot /></a>' } } }
  })
  mountedWrappers.push(wrapper)
  return wrapper
}

async function submitMarketEntry() {
  const wrapper = mountPage()
  await flushPromises()
  await wrapper.get(`[data-test="marketplace-card-action-${entry.id}"]`).trigger('click')
  await flushPromises()
  await wrapper.get('[data-test="marketplace-confirm-submit"]').trigger('click')
  await flushPromises()
  return wrapper
}

afterEach(() => {
  while (mountedWrappers.length) mountedWrappers.pop().unmount()
  messageStore.clearAll()
})

beforeEach(() => {
  localStorage.removeItem('view:plugin-marketplace')
  routeState.query = {}
  mocks.fetchRepositorySources.mockReset().mockResolvedValue([source])
  mocks.fetchRepositoryContents.mockReset().mockResolvedValue({ entries: [entry], directPlugin: null })
  mocks.fetchPlugins.mockReset().mockResolvedValue([])
  mocks.fetchPluginDetail.mockReset().mockResolvedValue({ plugin: { plugin_id: entry.id }, instances: [] })
  mocks.fetchPluginPackageDetail.mockReset().mockResolvedValue(packageDetail)
  mocks.installPlugin.mockReset().mockResolvedValue({ plugin_id: entry.id })
  mocks.upgradePlugin.mockReset().mockResolvedValue({})
  mocks.refreshRepositorySource.mockReset().mockResolvedValue({ source_id: source.id })
  mocks.createRepositorySource.mockReset().mockResolvedValue(source)
  mocks.updateRepositorySource.mockReset().mockResolvedValue(source)
  mocks.deleteRepositorySource.mockReset().mockResolvedValue({ ok: true })
  mocks.push.mockReset()
  mocks.replace.mockReset().mockImplementation(({ query = {} } = {}) => {
    routeState.query = { ...query }
  })
})

describe('PluginMarketplacePage', () => {
  it('rechecks changed permissions when another admin updates the installed version during review', async () => {
    mocks.fetchPlugins.mockResolvedValueOnce([{ plugin_id: entry.id, active_version: '1.0.0' }])
      .mockResolvedValue([{ plugin_id: entry.id, active_version: '1.1.0' }])
    mocks.fetchPluginPackageDetail.mockResolvedValueOnce({
      ...packageDetail, permission_diff: { added: [], removed: [] }
    }).mockResolvedValue(packageDetail)
    const wrapper = await submitMarketEntry()
    expect(mocks.fetchPluginPackageDetail).toHaveBeenCalledTimes(2)
    expect(mocks.upgradePlugin).not.toHaveBeenCalled()
    expect(wrapper.get('[data-test="marketplace-permission-added"]').text()).toContain('http.inspect')
    expect(wrapper.get('[data-test="marketplace-confirm-modal"]').text()).toContain('请重新核对权限')
    await wrapper.get('[data-test="marketplace-confirm-submit"]').trigger('click')
    await flushPromises()
    expect(mocks.upgradePlugin).toHaveBeenCalledTimes(1)
    expect(mocks.upgradePlugin).toHaveBeenCalledWith(entry.id, expect.objectContaining({
      confirmed_permissions: ['http.inspect']
    }))
  })
})
