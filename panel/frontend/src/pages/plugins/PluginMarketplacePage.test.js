import { reactive } from 'vue'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import PluginMarketplacePage from './PluginMarketplacePage.vue'
import PluginMarketplaceInspectModal from '../../components/plugins/PluginMarketplaceInspectModal.vue'
import { chooseListMore, listMoreEntry } from '../../components/plugins/pluginTestHelpers.js'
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

function buttonByText(wrapper, text) {
  return wrapper.findAll('button').find((button) => button.text().includes(text))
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

function statusSegment(wrapper, value) {
  return wrapper.get(`.filter-toolbar__segments [data-value="${value}"]`)
}

function statusCount(wrapper, value) {
  return statusSegment(wrapper, value).get('.base-segmented__count').text()
}

async function openFilters(wrapper) {
  if (!wrapper.find('[data-testid="filter-toolbar-panel"]').exists()) {
    await wrapper.get('[data-testid="filter-toolbar-trigger"]').trigger('click')
  }
}

function packageItems(wrapper) {
  return wrapper.findAll('.resource-row, .marketplace-card')
}

function detailHref() {
  return `/plugins/marketplace/${encodeURIComponent(entry.id)}?source=${encodeURIComponent(source.id)}`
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
  it('starts reading package entries before a slow installation status arrives and cancels on exit', async () => {
    const status = Promise.withResolvers()
    mocks.fetchPlugins.mockReturnValueOnce(status.promise)
    const wrapper = mountPage()
    await flushPromises()
    expect(mocks.fetchRepositoryContents).toHaveBeenCalledTimes(1)
    expect(wrapper.find('[data-test^="marketplace-card-action-"]').exists()).toBe(false)
    const { signal, marketplace } = mocks.fetchPlugins.mock.calls[0][0]
    expect(marketplace).toBe(true)
    expect(signal.aborted).toBe(false)
    wrapper.unmount()
    expect(signal.aborted).toBe(true)
    status.resolve([])
    await flushPromises()
    expect(mocks.installPlugin).not.toHaveBeenCalled()
  })

  it.each(['install', 'upgrade'])('confirms a lost %s reply only from the newly read active package', async (action) => {
    const isUpgrade = action === 'upgrade'
    const before = isUpgrade ? [{ plugin_id: entry.id, active_version: '1.0.0' }] : []
    const current = {
      plugin_id: entry.id, active_package_digest: entry.sha256, active_source_id: source.id, active_version: entry.version
    }
    mocks.fetchPlugins.mockResolvedValueOnce(before).mockResolvedValueOnce(before).mockResolvedValue([current])
    const submit = isUpgrade ? mocks.upgradePlugin : mocks.installPlugin
    submit.mockRejectedValue(new Error('Network Error'))
    const wrapper = await submitMarketEntry()
    expect(mocks.fetchPlugins).toHaveBeenCalledTimes(3)
    expect(submit).toHaveBeenCalledTimes(1)
    expect(mocks.push).toHaveBeenCalledWith(`/plugins/${entry.id}`)
    expect(wrapper.find('[data-test="marketplace-action-error"]').exists()).toBe(false)
    expect(wrapper.find('[data-test="marketplace-confirm-submit"]').exists()).toBe(false)
  })

  it.each([
    ['different digest', { active_package_digest: 'b'.repeat(64) }, 504],
    ['malformed digest', { active_package_digest: 123 }, 502],
    ['different source', { active_source_id: 'other' }, 502],
    ['different version', { active_version: '1.1.0' }, 504],
    ['missing source', { active_source_id: undefined }, 503],
    ['missing version', { active_version: undefined }, 503],
    ['explicit denial', {}, 403]
  ])('does not report success after a %s', async (_, override, status) => {
    const current = {
      plugin_id: entry.id, active_package_digest: entry.sha256, active_source_id: source.id, active_version: entry.version, ...override
    }
    mocks.fetchPlugins.mockResolvedValueOnce([]).mockResolvedValueOnce([]).mockResolvedValue([current])
    mocks.installPlugin.mockRejectedValue(Object.assign(new Error('Request failed'), { status }))
    const wrapper = await submitMarketEntry()
    expect(mocks.push).not.toHaveBeenCalled()
    expect(mocks.installPlugin).toHaveBeenCalledTimes(1)
    expect(mocks.fetchPlugins).toHaveBeenCalledTimes(status === 403 ? 2 : 3)
    const error = wrapper.get('[data-test="marketplace-action-error"]').text()
    expect(error).toContain(status === 403 ? 'Request failed' : '请先刷新状态')
  })

  it('retains a pending operation instead of reporting a timeout or repeating a submission', async () => {
    mocks.fetchPlugins.mockResolvedValueOnce([]).mockResolvedValueOnce([]).mockResolvedValue([{
      plugin_id: entry.id, pending_operation_id: 'operation', pending_kind: 'install', pending_target_digest: entry.sha256
    }])
    mocks.installPlugin.mockRejectedValue(new Error('timeout of 360000ms exceeded'))
    const wrapper = await submitMarketEntry()
    expect(wrapper.find('[data-test="marketplace-pending-status"]').exists()).toBe(true)
    expect(wrapper.find('[data-test="marketplace-action-error"]').exists()).toBe(false)
    expect(mocks.push).not.toHaveBeenCalled()
    expect(mocks.installPlugin).toHaveBeenCalledTimes(1)
  })

  it('does not start another read or imply a submission when the final status read times out', async () => {
    mocks.fetchPlugins.mockResolvedValueOnce([]).mockRejectedValue(new Error('timeout of 60000ms exceeded'))
    const wrapper = await submitMarketEntry()
    expect(mocks.fetchPlugins).toHaveBeenCalledTimes(2)
    expect(mocks.installPlugin).not.toHaveBeenCalled()
    expect(wrapper.get('[data-test="marketplace-action-error"]').text()).toContain('未提交')
  })

  it('cancels a slow preflight without writing when its late reply arrives', async () => {
    const status = Promise.withResolvers()
    mocks.fetchPlugins.mockResolvedValueOnce([]).mockReturnValueOnce(status.promise)
    const wrapper = await submitMarketEntry()
    const { signal } = mocks.fetchPlugins.mock.calls[1][0]
    expect(wrapper.get('[data-test="marketplace-submission-status"]').text()).toContain('尚未提交')
    await buttonByText(wrapper, '取消').trigger('click')
    expect(signal.aborted).toBe(true)
    expect(wrapper.get(`[data-test="marketplace-card-action-${entry.id}"]`).attributes('disabled')).toBeUndefined()
    status.resolve([])
    await flushPromises()
    expect(wrapper.find('[data-test="marketplace-confirm-modal"]').exists()).toBe(false)
    expect(mocks.installPlugin).not.toHaveBeenCalled()
    expect(mocks.upgradePlugin).not.toHaveBeenCalled()
  })

  it('keeps a subsequent write locked when a cancelled status request finishes late', async () => {
    const first = Promise.withResolvers()
    const second = Promise.withResolvers()
    mocks.fetchPlugins.mockResolvedValueOnce([]).mockReturnValueOnce(first.promise).mockResolvedValue([])
    mocks.installPlugin.mockReturnValueOnce(second.promise)
    const wrapper = await submitMarketEntry()
    await buttonByText(wrapper, '取消').trigger('click')
    await wrapper.get(`[data-test="marketplace-card-action-${entry.id}"]`).trigger('click')
    await flushPromises()
    await wrapper.get('[data-test="marketplace-confirm-submit"]').trigger('click')
    await flushPromises()
    expect(mocks.installPlugin).toHaveBeenCalledTimes(1)
    first.resolve([])
    await flushPromises()
    expect(buttonByText(wrapper, '取消').attributes('disabled')).toBeDefined()
    expect(wrapper.get('[data-test="marketplace-confirm-submit"]').attributes('disabled')).toBeDefined()
    second.resolve({ plugin_id: entry.id })
    await flushPromises()
    expect(mocks.installPlugin).toHaveBeenCalledTimes(1)
    expect(mocks.push).toHaveBeenCalledTimes(1)
  })

  it('keeps the operation locked during submission and confirmation of a lost reply', async () => {
    const submit = Promise.withResolvers()
    const status = Promise.withResolvers()
    mocks.installPlugin.mockReturnValueOnce(submit.promise)
    mocks.fetchPlugins.mockResolvedValueOnce([]).mockResolvedValueOnce([]).mockReturnValueOnce(status.promise)
    const wrapper = await submitMarketEntry()
    const message = () => wrapper.get('[data-test="marketplace-submission-status"]').text()
    expect(message()).toContain('提交中')
    expect(buttonByText(wrapper, '取消').attributes('disabled')).toBeDefined()
    submit.reject(new Error('Network Error'))
    await flushPromises()
    expect(message()).toContain('正在确认提交结果')
    await wrapper.get('[data-test="marketplace-confirm-submit"]').trigger('click')
    status.reject(new Error('Network Error'))
    await flushPromises()
    expect(mocks.installPlugin).toHaveBeenCalledTimes(1)
    expect(wrapper.get('[data-test="marketplace-action-error"]').text()).toContain('请先刷新状态')
    expect(mocks.push).not.toHaveBeenCalled()
  })

  it('stays on the current page when a submission finishes after leaving the market', async () => {
    const result = Promise.withResolvers()
    mocks.installPlugin.mockReturnValueOnce(result.promise)
    const wrapper = await submitMarketEntry()
    expect(mocks.installPlugin).toHaveBeenCalledTimes(1)
    wrapper.unmount()
    result.resolve({ plugin_id: entry.id })
    await flushPromises()
    expect(mocks.push).not.toHaveBeenCalled()
  })

  it('renders the unified PluginCenterChrome segmented switcher and catalog refresh action', async () => {
    const wrapper = mountPage()
    await flushPromises()
    expect(wrapper.find('h1').text()).toBe('插件市场')
    expect(wrapper.find('[data-testid="info-tip-trigger"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="plugin-center-tab-installed"]').attributes('href')).toBe('/plugins')
    expect(wrapper.get('[data-testid="plugin-center-tab-marketplace"]').attributes('aria-current')).toBe('page')
    expect(wrapper.get('[data-testid="plugin-center-tab-repositories"]').attributes('href')).toBe('/plugins/repositories')
    expect(wrapper.get('[data-test="marketplace-catalog-refresh"]').attributes('aria-label')).toContain('更新')
    expect(wrapper.get('[data-test="marketplace-catalog-updated-at"]').text()).toBe('尚未更新')
  })

  it('opens an in-page repository modal from the empty catalog state', async () => {
    mocks.fetchRepositoryContents.mockResolvedValue({ entries: [], directPlugin: null })
    const wrapper = mountPage()
    await flushPromises()
    const contentsCalls = mocks.fetchRepositoryContents.mock.calls.length
    await wrapper.get('[data-test="marketplace-repositories-empty"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('h1').text()).toBe('插件市场')
    expect(wrapper.get('[data-test="plugin-repositories-modal"]').exists()).toBe(true)
    expect(wrapper.find('.modal-title').text()).toBe('插件仓库')
    expect(wrapper.text()).toContain('Community')
    expect(mocks.push).not.toHaveBeenCalled()
    // The repository name button is the single Tab stop for each row.
    expect(wrapper.get('.repository-card').attributes('tabindex')).toBe('-1')
    await wrapper.find('.repository-card').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-test="repository-source-inspect"]').exists()).toBe(true)
    expect(wrapper.find('.repository-packages').exists()).toBe(false)
    expect(wrapper.find('.repository-package-list').exists()).toBe(false)
    expect(wrapper.text()).not.toContain('市场条目')
    expect(mocks.fetchRepositoryContents).toHaveBeenCalledTimes(contentsCalls)
    expect(mocks.push).not.toHaveBeenCalled()
  })

  it('refreshes each catalog source then reloads the catalog', async () => {
    mocks.fetchRepositorySources.mockResolvedValue([{ ...source, last_completed_at: '2026-08-10T08:00:00Z' }])
    const wrapper = mountPage()
    await flushPromises()
    expect(wrapper.get('[data-test="marketplace-catalog-updated-at"]').text()).toBe('2026/08/10 08:00:00')
    const contentsCalls = mocks.fetchRepositoryContents.mock.calls.length
    await wrapper.get('[data-test="marketplace-catalog-refresh"]').trigger('click')
    await flushPromises()
    expect(mocks.refreshRepositorySource).toHaveBeenCalledWith(source.id)
    expect(mocks.fetchRepositoryContents.mock.calls.length).toBeGreaterThan(contentsCalls)
    expect(wrapper.get('[data-test="marketplace-catalog-updated-at"]').text()).toBe('2026/08/10 08:00:00')
    expect(wrapper.get(`[data-test="marketplace-card-action-${entry.id}"]`).exists()).toBe(true)
  })

  it('keeps successful catalog sources and the last completed time when one refresh fails', async () => {
    const official = {
      id: 'official',
      name: 'Official',
      kind: 'official',
      purpose: 'market',
      last_completed_at: '2026-08-10T08:00:00Z'
    }
    const community = { ...source, last_completed_at: '2026-08-09T08:00:00Z' }
    mocks.fetchRepositorySources.mockResolvedValue([official, community])
    mocks.fetchRepositoryContents.mockImplementation(async (id) => (
      id === official.id
        ? { entries: [{ ...entry, id: 'official.helper', name: 'Helper' }], directPlugin: null }
        : { entries: [entry], directPlugin: null }
    ))
    mocks.refreshRepositorySource
      .mockResolvedValueOnce({ source_id: official.id })
      .mockRejectedValueOnce(new Error('community refresh failed'))
    const wrapper = mountPage()
    await flushPromises()
    expect(wrapper.text()).toContain('Helper')
    expect(wrapper.text()).toContain('WAF')
    expect(wrapper.get('[data-test="marketplace-catalog-updated-at"]').text()).toBe('2026/08/10 08:00:00')
    await wrapper.get('[data-test="marketplace-catalog-refresh"]').trigger('click')
    await flushPromises()
    expect(mocks.refreshRepositorySource).toHaveBeenCalledWith(official.id)
    expect(mocks.refreshRepositorySource).toHaveBeenCalledWith(community.id)
    expect(wrapper.text()).toContain('Helper')
    expect(wrapper.text()).toContain('WAF')
    expect(wrapper.get('[data-test="marketplace-catalog-updated-at"]').text()).toBe('2026/08/10 08:00:00')
    expect(wrapper.get('[data-test="marketplace-catalog-updated-at"]').text()).not.toBe('尚未更新')
    expect(messageStore.state.messages.map((item) => item.text).join('\n')).toContain('community refresh failed')
  })

  it('shows SkeletonList while loading', () => {
    const wrapper = mountPage()
    expect(wrapper.find('main').exists()).toBe(false)
    expect(wrapper.find('.skeleton-list').exists()).toBe(true)
    expect(wrapper.find('.spinner').exists()).toBe(false)
  })

  it('renders the catalog name from the signed package instead of unnamed fallback', async () => {
    mocks.fetchRepositoryContents.mockResolvedValue({
      entries: [{ id: 'cloudflare-dns', name: 'Cloudflare DNS', version: '0.1.5', sha256: 'd'.repeat(64), description: '按域名后缀解析 Cloudflare DNS Token' }],
      directPlugin: null
    })
    const wrapper = mountPage()
    await flushPromises()
    expect(wrapper.get('.marketplace-name-button').text()).toBe('Cloudflare DNS')
    expect(wrapper.text()).not.toContain('未命名插件')
    expect(wrapper.text()).not.toContain('cloudflare-dns')
  })

  it('keeps the plugin id when the catalog has not projected a display name', async () => {
    mocks.fetchRepositoryContents.mockResolvedValue({
      entries: [{ id: 'accelerator-sources', version: '0.1.0', sha256: 'e'.repeat(64), description: '为零配置发布的自有域名提供 Docker、GitHub 与 Hugging Face 加速' }],
      directPlugin: null
    })
    const wrapper = mountPage()
    await flushPromises()
    expect(wrapper.get('.marketplace-name-button').text()).toBe('accelerator-sources')
    expect(wrapper.text()).not.toContain('未命名插件')
  })

  it('opens an in-page inspect modal from the card instead of navigating to marketplace detail', async () => {
    const wrapper = mountPage()
    await flushPromises()
    expect(wrapper.find(`a[href="${detailHref()}"]`).exists()).toBe(false)
    await wrapper.get(`[data-test="marketplace-package-${entry.id}"]`).trigger('click')
    await flushPromises()
    expect(wrapper.find('h1').text()).toBe('插件市场')
    const inspect = wrapper.get('[data-test="marketplace-inspect-modal"]')
    expect(inspect.find('.modal-title').text()).toBe('WAF')
    expect(inspect.get('[data-test="marketplace-inspect-version"]').text()).toBe('1.2.0')
    expect(inspect.text()).toContain('未安装')
    expect(inspect.text()).toContain('非官方来源')
    expect(inspect.find('[data-test="marketplace-inspect-installed"]').exists()).toBe(false)
    expect(inspect.get('[data-test="marketplace-inspect-detail-link"]').text()).toBe('独立详情页')
    expect(inspect.get('[data-test="marketplace-inspect-detail-link"]').attributes('href')).toBe(detailHref())
    expect(inspect.get('[data-test="marketplace-inspect-action"]').text()).toBe('安装')
    expect(mocks.push).not.toHaveBeenCalled()
    expect(mocks.fetchPluginPackageDetail).not.toHaveBeenCalled()
    await inspect.get('[data-test="marketplace-inspect-action"]').trigger('click')
    await flushPromises()
    const confirm = wrapper.get('[data-test="marketplace-confirm-modal"]')
    expect(confirm.find('.modal-title').text()).toBe('确认安装插件')
    expect(wrapper.find('[data-test="marketplace-inspect-modal"]').exists()).toBe(false)
    expect(confirm.text()).toContain('http.inspect')
    expect(confirm.text()).toContain('确认前请核对来源、签名和授权范围')
    expect(wrapper.find('h1').text()).toBe('插件市场')
    expect(mocks.push).not.toHaveBeenCalled()
  })

  it('previews declared requirements, checks current references once for upgrade and never submits on cancel', async () => {
    const pending = Promise.withResolvers()
    mocks.fetchPluginDetail.mockReturnValueOnce(pending.promise)
    mocks.fetchPlugins.mockResolvedValue([{ plugin_id: entry.id, active_version: '1.0.0' }])
    mocks.fetchRepositoryContents.mockResolvedValue({ entries: [{
      ...entry,
      compatibility: { host: '>=1.1', agent: '>=1.0' },
      artifacts: [{ goos: 'linux', goarch: 'amd64' }, { os: 'linux', arch: 'arm64' }, { mode: 'wasm' }]
    }] })
    const wrapper = mountPage()
    await flushPromises()
    await wrapper.get('[data-test="marketplace-package-official.waf"]').trigger('click')
    await flushPromises()
    const requirements = wrapper.get('[data-test="plugin-requirements"]').text()
    expect(requirements).toContain('>=1.1')
    expect(requirements).toContain('>=1.0')
    expect(requirements).toContain('linux/amd64')
    expect(requirements).toContain('linux/arm64')
    expect(requirements).toContain('WebAssembly')
    expect(mocks.fetchPluginDetail).not.toHaveBeenCalled()
    await wrapper.get('[data-test="marketplace-inspect-action"]').trigger('click')
    await flushPromises()
    const submit = wrapper.get('[data-test="marketplace-confirm-submit"]')
    expect(submit.attributes('disabled')).toBeDefined()
    pending.resolve({
      plugin: { plugin_id: entry.id },
      instances: [{ id: 'waf-main', targets: ['edge-a'] }],
      published_entries: [{ instance_id: 'waf-main', service_id: 97, agent_id: 'edge-a' }],
      policy_services: [{ instance_id: 'waf-main', service_id: 108, name: 'Media', agent_id: 'edge-a' }]
    })
    await flushPromises()
    expect(submit.attributes('disabled')).toBeUndefined()
    const scope = wrapper.get('[data-test="plugin-impact"]')
    expect(scope.get('summary').text()).toContain('2 个关联服务')
    expect(scope.findAll('a').map(item => item.attributes('href'))).toEqual(['/services/97', '/services/108'])
    expect(scope.text()).toContain('Media')
    expect(mocks.fetchPluginDetail).toHaveBeenCalledTimes(1)
    await buttonByText(wrapper.get('[data-test="marketplace-confirm-modal"]'), '取消').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-test="plugin-impact"]').exists()).toBe(false)
    expect(mocks.upgradePlugin).not.toHaveBeenCalled()
    expect(mocks.installPlugin).not.toHaveBeenCalled()
  })

  it('keeps permission errors in the preview and lets users retry without submitting', async () => {
    mocks.fetchPluginPackageDetail.mockRejectedValueOnce(new Error('request timed out'))
    const wrapper = mountPage()
    await flushPromises()
    await wrapper.get(`[data-test="marketplace-package-${entry.id}"]`).trigger('click')
    const preview = wrapper.get('[data-test="marketplace-inspect-modal"]')
    await preview.get('[data-test="marketplace-inspect-permissions"]').trigger('click')
    await flushPromises()
    expect(preview.get('[role="alert"]').text()).toContain('读取插件包超时')
    expect(messageStore.state.messages).toHaveLength(0)
    expect(preview.find('.permission-review .permission-list').exists()).toBe(false)
    await preview.get('[data-test="marketplace-inspect-permissions"]').trigger('click')
    await flushPromises()
    expect(preview.find('[role="alert"]').exists()).toBe(false)
    expect(preview.get('.permission-review .permission-list').text()).toContain('http.inspect')
    expect(mocks.installPlugin).not.toHaveBeenCalled()
  })

  it('keeps install, update and open on the card from opening the inspect modal', async () => {
    const wrapper = mountPage()
    await flushPromises()
    await wrapper.get(`[data-test="marketplace-card-action-${entry.id}"]`).trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-test="marketplace-inspect-modal"]').exists()).toBe(false)
    expect(wrapper.get('[data-test="marketplace-confirm-modal"]').find('.modal-title').text()).toBe('确认安装插件')
    expect(mocks.push).not.toHaveBeenCalled()
  })

  it('shows visible install text on the card and opens confirm immediately while package detail is loading', async () => {
    let resolveDetail
    mocks.fetchPluginPackageDetail.mockReturnValue(new Promise((resolve) => { resolveDetail = resolve }))
    const wrapper = mountPage()
    await flushPromises()
    const action = wrapper.get(`[data-test="marketplace-card-action-${entry.id}"]`)
    expect(action.text()).toBe('安装')
    expect(action.element.tagName).toBe('BUTTON')
    await action.trigger('click')
    expect(wrapper.find('.modal-title').text()).toBe('确认安装插件')
    const loading = wrapper.get('[data-test="marketplace-detail-loading"]')
    expect(loading.text()).toContain('正在准备签名包')
    expect(loading.get('[role="progressbar"]').attributes('aria-label')).toContain('正在准备签名包')
    expect(loading.text()).toContain('已等待 0 秒')
    expect(loading.find('[role="progressbar"]').exists()).toBe(true)
    expect(buttonByText(wrapper, '下载中…').attributes('disabled')).toBeDefined()
    resolveDetail(packageDetail)
    await flushPromises()
    expect(wrapper.find('[data-test="marketplace-detail-loading"]').exists()).toBe(false)
    expect(buttonByText(wrapper, '确认安装').attributes('disabled')).toBeUndefined()
  })

  it('shows download size and elapsed time on the confirm progress bar', async () => {
    vi.useFakeTimers()
    mocks.fetchRepositoryContents.mockResolvedValue({
      entries: [{ ...entry, blob_size: 12 * 1024 * 1024 }],
      directPlugin: null
    })
    let resolveDetail
    mocks.fetchPluginPackageDetail.mockReturnValue(new Promise((resolve) => { resolveDetail = resolve }))
    const wrapper = mountPage()
    await flushPromises()
    await wrapper.get(`[data-test="marketplace-card-action-${entry.id}"]`).trigger('click')
    await vi.advanceTimersByTimeAsync(2000)
    const loading = wrapper.get('[data-test="marketplace-detail-loading"]')
    expect(loading.text()).toContain('正在准备签名包（约 12 MB）')
    expect(loading.text()).toContain('已等待 2 秒')
    expect(loading.text()).toContain('校验完整性')
    resolveDetail(packageDetail)
    await flushPromises()
    vi.useRealTimers()
    wrapper.unmount()
  })

  it('explains a package-detail timeout on the confirm dialog', async () => {
    mocks.fetchPluginPackageDetail.mockRejectedValue(Object.assign(new Error('timeout of 180000ms exceeded'), { code: 'ECONNABORTED' }))
    const wrapper = mountPage()
    await flushPromises()
    await wrapper.get(`[data-test="marketplace-card-action-${entry.id}"]`).trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-test="marketplace-action-error"]').text()).toContain('读取插件包超时')
    expect(messageStore.state.messages).toHaveLength(0)
    expect(buttonByText(wrapper, '重试下载')).toBeTruthy()
    expect(buttonByText(wrapper, '重试下载').attributes('disabled')).toBeUndefined()
  })

  it('uses permissions from a successful retry instead of the failed preview', async () => {
    mocks.fetchPluginPackageDetail
      .mockRejectedValueOnce(new Error('temporary download failure'))
      .mockResolvedValueOnce(packageDetail)
    const wrapper = mountPage()
    await flushPromises()
    await wrapper.get(`[data-test="marketplace-card-action-${entry.id}"]`).trigger('click')
    await flushPromises()
    await buttonByText(wrapper, '重试下载').trigger('click')
    await flushPromises()
    expect(mocks.installPlugin).not.toHaveBeenCalled()
    await buttonByText(wrapper, '确认安装').trigger('click')
    await flushPromises()
    expect(mocks.installPlugin).toHaveBeenCalledWith(expect.objectContaining({
      plugin_id: entry.id,
      confirmed_permissions: ['http.inspect']
    }))
  })

  it('does not attach a completed package download to a different selected card', async () => {
    const helper = { ...entry, id: 'official.helper', name: 'Helper', sha256: 'd'.repeat(64) }
    mocks.fetchRepositoryContents.mockResolvedValue({ entries: [entry, helper], directPlugin: null })
    let resolveDetail
    mocks.fetchPluginPackageDetail.mockReturnValue(new Promise((resolve) => { resolveDetail = resolve }))
    const wrapper = mountPage()
    await flushPromises()
    await wrapper.get(`[data-test="marketplace-card-action-${entry.id}"]`).trigger('click')
    await wrapper.get(`[data-test="marketplace-package-${helper.id}"]`).trigger('click')
    resolveDetail(packageDetail)
    await flushPromises()
    const inspect = wrapper.get('[data-test="marketplace-inspect-modal"]')
    expect(inspect.find('.modal-title').text()).toBe('Helper')
    expect(inspect.text()).not.toContain('http.inspect')
    expect(inspect.text()).toContain('确认安装前会下载并校验插件包')
  })

  it('rechecks installed state immediately before choosing install versus upgrade', async () => {
    mocks.fetchPlugins
      .mockResolvedValueOnce([])
      .mockResolvedValueOnce([{ plugin_id: entry.id, active_version: '1.1.0', active_package_digest: 'c'.repeat(64) }])
    const wrapper = mountPage()
    await flushPromises()
    await wrapper.get(`[data-test="marketplace-card-action-${entry.id}"]`).trigger('click')
    await flushPromises()
    await buttonByText(wrapper, '确认安装').trigger('click')
    await flushPromises()
    expect(mocks.installPlugin).not.toHaveBeenCalled()
    expect(mocks.upgradePlugin).toHaveBeenCalledWith(entry.id, expect.objectContaining({
      plugin_id: entry.id,
      confirmed_permissions: ['http.inspect']
    }))
  })

  it('does not reinstall a package that became current while its detail was downloading', async () => {
    mocks.fetchPlugins
      .mockResolvedValueOnce([])
      .mockResolvedValueOnce([{ plugin_id: entry.id, active_version: entry.version, active_package_digest: entry.sha256 }])
    const wrapper = mountPage()
    await flushPromises()
    await wrapper.get(`[data-test="marketplace-card-action-${entry.id}"]`).trigger('click')
    await flushPromises()
    await buttonByText(wrapper, '确认安装').trigger('click')
    await flushPromises()
    expect(mocks.installPlugin).not.toHaveBeenCalled()
    expect(mocks.upgradePlugin).not.toHaveBeenCalled()
    expect(mocks.push).toHaveBeenCalledWith(`/plugins/${encodeURIComponent(entry.id)}`)
  })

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

  it('installs from the card action after permission confirm and does not submit on cancel', async () => {
    const wrapper = mountPage()
    await flushPromises()
    const action = wrapper.get(`[data-test="marketplace-card-action-${entry.id}"]`)
    expect(action.text()).toBe('安装')
    await action.trigger('click')
    await flushPromises()
    expect(wrapper.find('.modal-title').text()).toBe('确认安装插件')
    await buttonByText(wrapper, '取消').trigger('click')
    expect(wrapper.find('.modal-stub').exists()).toBe(false)
    expect(mocks.installPlugin).not.toHaveBeenCalled()
    await action.trigger('click')
    await flushPromises()
    expect(wrapper.find('.modal-title').text()).toBe('确认安装插件')
    expect(mocks.fetchPluginPackageDetail).toHaveBeenCalledTimes(1)
    await buttonByText(wrapper, '确认安装').trigger('click')
    await flushPromises()
    expect(mocks.installPlugin).toHaveBeenCalledWith(expect.objectContaining({
      source_id: 'community', plugin_id: entry.id, digest: entry.sha256,
      confirmed_permissions: ['http.inspect'], risk_accepted: true
    }))
    expect(mocks.push).toHaveBeenCalledWith(`/plugins/${encodeURIComponent(entry.id)}`)
  })

  it('labels an installed package as open on the card and navigates to installed detail', async () => {
    mocks.fetchPlugins.mockResolvedValue([{ plugin_id: entry.id, active_version: entry.version, active_package_digest: entry.sha256 }])
    const wrapper = mountPage()
    await flushPromises()
    const action = wrapper.get(`[data-test="marketplace-card-action-${entry.id}"]`)
    expect(action.text()).toBe('打开')
    expect(action.classes()).toContain('btn--secondary')
    expect(action.classes()).not.toContain('btn--ghost')
    await action.trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-test="marketplace-inspect-modal"]').exists()).toBe(false)
    expect(wrapper.find('[data-test="marketplace-confirm-modal"]').exists()).toBe(false)
    expect(mocks.installPlugin).not.toHaveBeenCalled()
    expect(mocks.push).toHaveBeenCalledWith(`/plugins/${encodeURIComponent(entry.id)}`)
    expect(mocks.push).not.toHaveBeenCalledWith(detailHref())
  })

  it('opens installed detail from inspect open, and offers the standalone detail link in the footer', async () => {
    mocks.fetchPlugins.mockResolvedValue([{ plugin_id: entry.id, active_version: entry.version, active_package_digest: entry.sha256 }])
    const wrapper = mountPage()
    await flushPromises()
    await wrapper.get(`[data-test="marketplace-package-${entry.id}"]`).trigger('click')
    await flushPromises()
    const inspect = wrapper.get('[data-test="marketplace-inspect-modal"]')
    expect(inspect.find('[data-test="marketplace-inspect-installed"]').exists()).toBe(false)
    expect(inspect.get('[data-test="marketplace-inspect-detail-link"]').attributes('href')).toBe(detailHref())
    expect(inspect.get('[data-test="marketplace-inspect-action"]').text()).toBe('打开')
    await inspect.get('[data-test="marketplace-inspect-action"]').trigger('click')
    await flushPromises()
    expect(mocks.installPlugin).not.toHaveBeenCalled()
    expect(mocks.push).toHaveBeenCalledWith(`/plugins/${encodeURIComponent(entry.id)}`)
    expect(mocks.push).not.toHaveBeenCalledWith('/plugins')
    expect(mocks.push).not.toHaveBeenCalledWith(detailHref())
  })

  it('shows a visible update action for an upgradable package', async () => {
    mocks.fetchPlugins.mockResolvedValue([{ plugin_id: entry.id, active_version: '1.1.0', active_package_digest: 'c'.repeat(64) }])
    const wrapper = mountPage()
    await flushPromises()
    const action = wrapper.get(`[data-test="marketplace-card-action-${entry.id}"]`)
    expect(action.text()).toBe('更新')
    expect(wrapper.get('[data-test="marketplace-catalog-refresh"]').attributes('aria-label')).toContain('更新')
    await action.trigger('click')
    await flushPromises()
    expect(wrapper.find('.modal-title').text()).toBe('确认升级插件')
    expect(mocks.refreshRepositorySource).not.toHaveBeenCalled()
    await buttonByText(wrapper, '确认升级').trigger('click')
    await flushPromises()
    expect(mocks.upgradePlugin).toHaveBeenCalledWith(entry.id, expect.objectContaining({
      source_id: 'community', plugin_id: entry.id, digest: entry.sha256,
      confirmed_permissions: ['http.inspect'], risk_accepted: true
    }))
    expect(mocks.push).toHaveBeenCalledWith(`/plugins/${encodeURIComponent(entry.id)}`)
  })

  it('shows an empty state when the market has no packages', async () => {
    mocks.fetchRepositoryContents.mockResolvedValue({ entries: [], directPlugin: null })
    const wrapper = mountPage()
    await flushPromises()
    expect(wrapper.text()).toContain('暂无插件')
    expect(wrapper.text()).toContain('下一步')
    expect(wrapper.get('[data-testid="plugin-center-tab-repositories"]').attributes('href')).toBe('/plugins/repositories')
    expect(wrapper.get('[data-test="marketplace-repositories-empty"]').text()).toBe('插件仓库')
    await wrapper.get('[data-test="marketplace-repositories-empty"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-test="plugin-repositories-modal"]').exists()).toBe(true)
    expect(mocks.push).not.toHaveBeenCalled()
  })

  it('points a control-plane UI to management without a separate node deployment', async () => {
    mocks.fetchPlugins.mockResolvedValue([{ plugin_id: entry.id, active_version: '1.1.0' }])
    mocks.fetchPluginPackageDetail.mockResolvedValue({
      ...packageDetail,
      runtime: { kind: 'rpc-service', host_scope: 'control-plane' },
      manifest: { ...packageDetail.manifest, extension_points: ['ui.route', 'http.request'] }
    })
    const wrapper = mountPage()
    await flushPromises()
    await wrapper.get(`[data-test="marketplace-card-action-${entry.id}"]`).trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-test="marketplace-confirm-next"]').text()).toContain('管理页')
  })

  it('does not advertise an upgrade when the version is unchanged but the catalog digest was rebuilt', async () => {
    mocks.fetchPlugins.mockResolvedValue([{
      plugin_id: entry.id,
      active_version: entry.version,
      active_package_digest: 'c'.repeat(64)
    }])
    const wrapper = mountPage()
    await flushPromises()

    expect(wrapper.text()).toContain('已安装')
    expect(wrapper.get(`[data-test="marketplace-package-${entry.id}"]`).text()).not.toContain('可升级')
    expect(wrapper.get(`[data-test="marketplace-card-action-${entry.id}"]`).text()).toBe('打开')
  })

  it('stays on the market and does not navigate when install fails', async () => {
    mocks.installPlugin.mockRejectedValue(new Error('source rejected'))
    const wrapper = mountPage()
    await flushPromises()
    await wrapper.get(`[data-test="marketplace-card-action-${entry.id}"]`).trigger('click')
    await flushPromises()
    await buttonByText(wrapper, '确认安装').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-test="marketplace-action-error"]').text()).toContain('source rejected')
    expect(messageStore.state.messages).toHaveLength(0)
    expect(wrapper.find('.modal-title').text()).toBe('确认安装插件')
    expect(buttonByText(wrapper, '重试安装')).toBeTruthy()
    expect(mocks.push).not.toHaveBeenCalled()
  })

  it('shows known pending work without downloading or submitting, and resumes after refreshing', async () => {
    mocks.fetchPlugins.mockResolvedValue([{
      plugin_id: entry.id, active_package_digest: 'c'.repeat(64),
      pending_operation_id: 'op-configure', pending_kind: 'configure'
    }])
    const wrapper = mountPage()
    await flushPromises()
    const action = wrapper.get(`[data-test="marketplace-card-action-${entry.id}"]`)
    expect(action.text()).toBe('查看进度')
    await action.trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-test="marketplace-pending-status"]').text()).toContain('配置更新正在处理')
    expect(wrapper.find('[data-test="marketplace-confirm-submit"]').exists()).toBe(false)
    expect(wrapper.get('[data-test="marketplace-pending-detail"]').attributes('href')).toBe(`/plugins/${encodeURIComponent(entry.id)}`)
    expect(mocks.fetchPluginPackageDetail).not.toHaveBeenCalled()
    expect(mocks.upgradePlugin).not.toHaveBeenCalled()
    expect(mocks.installPlugin).not.toHaveBeenCalled()
    mocks.fetchPlugins.mockResolvedValue([{ plugin_id: entry.id, active_package_digest: 'c'.repeat(64) }])
    await wrapper.get('[data-test="marketplace-pending-refresh"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-test="marketplace-pending-status"]').exists()).toBe(false)
    expect(mocks.fetchPluginPackageDetail).toHaveBeenCalledTimes(1)
    await wrapper.get('[data-test="marketplace-confirm-submit"]').trigger('click')
    await flushPromises()
    expect(mocks.upgradePlugin).toHaveBeenCalledTimes(1)
    expect(mocks.push).toHaveBeenCalledWith(`/plugins/${encodeURIComponent(entry.id)}`)
  })

  it('allows a pending status check to be cancelled without locking the next package', async () => {
    const helper = { ...entry, id: 'other.plugin', name: 'Other' }
    mocks.fetchRepositoryContents.mockResolvedValue({ entries: [entry, helper] })
    mocks.fetchPlugins.mockResolvedValue([{ plugin_id: entry.id, pending_operation_id: 'op-upgrade', pending_kind: 'upgrade' }])
    const wrapper = mountPage()
    await flushPromises()
    let release
    mocks.fetchPlugins.mockReturnValueOnce(new Promise(resolve => { release = resolve }))
    await wrapper.get(`[data-test="marketplace-card-action-${entry.id}"]`).trigger('click')
    await wrapper.get('[data-test="marketplace-pending-refresh"]').trigger('click')
    await buttonByText(wrapper, '关闭').trigger('click')
    await wrapper.get('[data-test="marketplace-card-action-other.plugin"]').trigger('click')
    await flushPromises()
    const submit = wrapper.get('[data-test="marketplace-confirm-submit"]')
    expect(submit.attributes('disabled')).toBeUndefined()
    release([{ plugin_id: helper.id, pending_operation_id: 'stale' }])
    await flushPromises()
    expect(wrapper.find('[data-test="marketplace-pending-status"]').exists()).toBe(false)
    expect(submit.text()).toBe('确认安装')
  })

  it('does not infer the cause of a conflict from another plugin being busy', async () => {
    const helper = {
      ...entry,
      id: 'official.emby-helper',
      name: 'Emby 助手',
      version: '1.4.2',
      sha256: 'd'.repeat(64)
    }
    mocks.fetchRepositoryContents.mockResolvedValue({ entries: [entry, helper], directPlugin: null })
    mocks.fetchPlugins.mockResolvedValue([
      { plugin_id: entry.id, active_package_digest: 'c'.repeat(64), pending_operation_id: 'op-upgrade', pending_kind: 'upgrade', pending_target_digest: entry.sha256 },
      { plugin_id: helper.id, active_package_digest: 'e'.repeat(64) }
    ])
    mocks.fetchPluginPackageDetail.mockImplementation(async (selection) => ({
      ...packageDetail,
      digest: selection.digest,
      version: selection.version,
      manifest: { ...packageDetail.manifest, id: selection.plugin_id, name: selection.plugin_id === helper.id ? helper.name : entry.name }
    }))
    mocks.upgradePlugin.mockRejectedValue(new Error('plugin state conflict: another plugin operation is already pending'))
    const wrapper = mountPage()
    await flushPromises()
    await wrapper.get(`[data-test="marketplace-card-action-${helper.id}"]`).trigger('click')
    await flushPromises()
    await buttonByText(wrapper, '确认升级').trigger('click')
    await flushPromises()
    const text = wrapper.get('[data-test="marketplace-action-error"]').text()
    expect(text).toContain('服务端报告有操作尚未结束')
    expect(text).not.toContain('另一个插件的升级')
    expect(text).not.toContain('打开详情查看进度')
    expect(wrapper.find('[data-test="marketplace-pending-detail"]').exists()).toBe(false)
    expect(mocks.upgradePlugin).toHaveBeenCalledWith(helper.id, expect.objectContaining({
      plugin_id: helper.id, digest: helper.sha256
    }))
    expect(mocks.push).not.toHaveBeenCalled()
  })

  it('does not treat a marketplace refresh conflict as this plugin being broken', async () => {
    mocks.fetchPlugins.mockResolvedValue([{ plugin_id: entry.id, active_package_digest: 'c'.repeat(64) }])
    mocks.upgradePlugin.mockRejectedValue(new Error('plugin state conflict: official marketplace branch changed concurrently'))
    const wrapper = mountPage()
    await flushPromises()
    await wrapper.get(`[data-test="marketplace-card-action-${entry.id}"]`).trigger('click')
    await flushPromises()
    await buttonByText(wrapper, '确认升级').trigger('click')
    await flushPromises()
    const text = wrapper.get('[data-test="marketplace-action-error"]').text()
    expect(text).toContain('市场目录刚刷新或正在刷新')
    expect(text).toContain('这个插件本身正常')
    expect(wrapper.find('[data-test="marketplace-pending-detail"]').exists()).toBe(false)
  })

  it('blocks a duplicate upgrade when pending work appears before final submission', async () => {
    mocks.fetchPlugins
      .mockResolvedValueOnce([{ plugin_id: entry.id, active_package_digest: 'c'.repeat(64) }])
      .mockResolvedValue([{
        plugin_id: entry.id,
        active_package_digest: 'c'.repeat(64),
        pending_operation_id: 'op-upgrade',
        pending_kind: 'upgrade',
        pending_target_digest: entry.sha256
      }])
    const wrapper = mountPage()
    await flushPromises()
    await wrapper.get(`[data-test="marketplace-card-action-${entry.id}"]`).trigger('click')
    await flushPromises()
    await buttonByText(wrapper, '确认升级').trigger('click')
    await flushPromises()
    expect(mocks.upgradePlugin).not.toHaveBeenCalled()
    expect(wrapper.get('[data-test="marketplace-pending-status"]').text()).toContain('升级正在处理')
    expect(wrapper.find('[data-test="marketplace-confirm-submit"]').exists()).toBe(false)
    expect(mocks.push).not.toHaveBeenCalled()
  })

  it('keeps server-side pending conflicts visible and prevents repeated submissions', async () => {
    mocks.fetchPlugins.mockResolvedValueOnce([{ plugin_id: entry.id, active_package_digest: 'c'.repeat(64) }])
      .mockResolvedValueOnce([{ plugin_id: entry.id, active_package_digest: 'c'.repeat(64) }])
      .mockResolvedValue([{ plugin_id: entry.id, active_package_digest: 'c'.repeat(64), pending_operation_id: 'op-configure', pending_kind: 'configure' }])
    mocks.upgradePlugin.mockRejectedValue(new Error('plugin state conflict: another plugin operation is already pending'))
    const wrapper = mountPage()
    await flushPromises()
    await wrapper.get(`[data-test="marketplace-card-action-${entry.id}"]`).trigger('click')
    await flushPromises()
    await wrapper.get('[data-test="marketplace-confirm-submit"]').trigger('click')
    await flushPromises()
    expect(mocks.upgradePlugin).toHaveBeenCalledTimes(1)
    expect(wrapper.get('[data-test="marketplace-pending-status"]').text()).toContain('未完成的操作')
    expect(wrapper.find('[data-test="marketplace-action-error"]').exists()).toBe(false)
    expect(wrapper.find('[data-test="marketplace-confirm-submit"]').exists()).toBe(false)
    expect(wrapper.get('[data-test="marketplace-pending-detail"]').exists()).toBe(true)
    await wrapper.get('[data-test="marketplace-pending-refresh"]').trigger('click')
    await flushPromises()
    expect(mocks.upgradePlugin).toHaveBeenCalledTimes(1)
    expect(mocks.push).not.toHaveBeenCalled()
  })

  it('does not mutate from stale installed data if the final status refresh fails', async () => {
    const wrapper = mountPage()
    await flushPromises()
    await wrapper.get(`[data-test="marketplace-card-action-${entry.id}"]`).trigger('click')
    await flushPromises()
    mocks.fetchPlugins.mockRejectedValue(new Error('status unavailable'))
    await wrapper.get('[data-test="marketplace-confirm-submit"]').trigger('click')
    await flushPromises()
    expect(mocks.installPlugin).not.toHaveBeenCalled()
    expect(mocks.upgradePlugin).not.toHaveBeenCalled()
    expect(wrapper.get('[data-test="marketplace-action-error"]').text()).toContain('status unavailable')
  })

  it('keeps known pending status and reports a failed refresh without offering retry installation', async () => {
    mocks.fetchPlugins.mockResolvedValue([{ plugin_id: entry.id, pending_operation_id: 'op-configure', pending_kind: 'configure' }])
    const wrapper = mountPage()
    await flushPromises()
    await wrapper.get(`[data-test="marketplace-card-action-${entry.id}"]`).trigger('click')
    mocks.fetchPlugins.mockRejectedValue(new Error('status unavailable'))
    await wrapper.get('[data-test="marketplace-pending-refresh"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-test="marketplace-action-error"]').text()).toContain('status unavailable')
    expect(wrapper.find('[data-test="marketplace-confirm-submit"]').exists()).toBe(false)
    expect(mocks.installPlugin).not.toHaveBeenCalled()
  })

  it('reports submission timeouts without claiming the package download failed', async () => {
    mocks.installPlugin.mockRejectedValue(new Error('timeout exceeded'))
    const wrapper = mountPage()
    await flushPromises()
    await wrapper.get(`[data-test="marketplace-card-action-${entry.id}"]`).trigger('click')
    await flushPromises()
    await wrapper.get('[data-test="marketplace-confirm-submit"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-test="marketplace-action-error"]').text()).toContain('等待提交结果超时')
    expect(wrapper.text()).not.toContain('读取插件包超时')
  })

  it('reports catalog load failures instead of presenting synthetic installable packages', async () => {
    mocks.fetchRepositorySources.mockRejectedValue(new Error('catalog unavailable'))
    const wrapper = mountPage()
    await flushPromises()
    expect(wrapper.text()).toContain('catalog unavailable')
    expect(wrapper.find('.error-state-container').exists()).toBe(true)
    expect(wrapper.find('[data-test^="marketplace-card-action-"]').exists()).toBe(false)
    mocks.fetchRepositorySources.mockResolvedValue([source])
    await buttonByText(wrapper, '重试').trigger('click')
    await flushPromises()
    expect(wrapper.find(`[data-test="marketplace-card-action-${entry.id}"]`).exists()).toBe(true)
  })

  it('combines search with installed and update filters and clears an empty result', async () => {
    const other = { ...entry, id: 'other', name: 'Other', sha256: 'd'.repeat(64) }
    mocks.fetchRepositoryContents.mockResolvedValue({ entries: [entry, other], directPlugin: null })
    mocks.fetchPlugins.mockResolvedValue([{ plugin_id: entry.id, active_version: '1.0.0' }])
    const wrapper = mountPage()
    await flushPromises()
    await statusSegment(wrapper, 'updates').trigger('click')
    expect(wrapper.find(`[data-test="marketplace-package-${entry.id}"]`).exists()).toBe(true)
    expect(wrapper.find('[data-test="marketplace-package-other"]').exists()).toBe(false)
    await wrapper.get('input[type="search"]').setValue('Other')
    expect(wrapper.find('[data-test="marketplace-filter-empty"].empty-state-container').exists()).toBe(true)
    expect(wrapper.text()).toContain('没有匹配的插件')
    await wrapper.get('[data-test="marketplace-clear-filters"]').trigger('click')
    expect(packageItems(wrapper)).toHaveLength(2)
    await statusSegment(wrapper, 'installed').trigger('click')
    expect(packageItems(wrapper)).toHaveLength(1)
  })

  it('opens an installation completed elsewhere without downloading or resubmitting', async () => {
    mocks.fetchPlugins.mockResolvedValue([{ plugin_id: entry.id, pending_operation_id: 'op-install', pending_kind: 'install' }])
    const wrapper = mountPage()
    await flushPromises()
    await wrapper.get(`[data-test="marketplace-card-action-${entry.id}"]`).trigger('click')
    mocks.fetchPlugins.mockResolvedValue([{ plugin_id: entry.id, active_version: entry.version }])
    await wrapper.get('[data-test="marketplace-pending-refresh"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-test="marketplace-confirm-submit"]').text()).toBe('打开插件')
    await wrapper.get('[data-test="marketplace-confirm-submit"]').trigger('click')
    await flushPromises()
    expect(mocks.fetchPluginPackageDetail).not.toHaveBeenCalled()
    expect(mocks.installPlugin).not.toHaveBeenCalled()
    expect(mocks.upgradePlugin).not.toHaveBeenCalled()
    expect(mocks.push).toHaveBeenCalledWith(`/plugins/${encodeURIComponent(entry.id)}`)
  })

  it('handles an HTTP conflict without a detailed server message using refreshed pending state', async () => {
    mocks.fetchPlugins.mockResolvedValueOnce([]).mockResolvedValueOnce([])
      .mockResolvedValue([{ plugin_id: entry.id, pending_operation_id: 'op-install', pending_kind: 'install' }])
    mocks.installPlugin.mockRejectedValue(Object.assign(new Error('Request failed with status code 409'), { status: 409 }))
    const wrapper = mountPage()
    await flushPromises()
    await wrapper.get(`[data-test="marketplace-card-action-${entry.id}"]`).trigger('click')
    await flushPromises()
    await wrapper.get('[data-test="marketplace-confirm-submit"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-test="marketplace-pending-status"]').text()).toContain('未完成的操作')
    expect(wrapper.find('[data-test="marketplace-action-error"]').exists()).toBe(false)
    expect(wrapper.text()).not.toContain('status code 409')
    expect(wrapper.find('[data-test="marketplace-confirm-submit"]').exists()).toBe(false)
  })

  it('preserves available catalog entries and reports a source that could not be read', async () => {
    mocks.fetchRepositorySources.mockResolvedValue([source, { id: 'broken', name: '离线仓库', kind: 'custom' }])
    mocks.fetchRepositoryContents.mockImplementation(async (id) => {
      if (id === 'broken') throw new Error('source unavailable')
      return { entries: [entry], directPlugin: null }
    })
    const wrapper = mountPage()
    await flushPromises()
    expect(wrapper.find(`[data-test="marketplace-package-${entry.id}"]`).exists()).toBe(true)
    expect(wrapper.get('.marketplace-load-error').text()).toContain('离线仓库：source unavailable')
  })

  it('requires another confirmation after retrying a failed permission download', async () => {
    mocks.fetchPluginPackageDetail.mockRejectedValueOnce(new Error('network error'))
      .mockResolvedValueOnce({ ...packageDetail, permissions: ['http.outbound', 'secret.use', 'vendor.custom'] })
    const wrapper = mountPage()
    await flushPromises()
    await wrapper.get(`[data-test="marketplace-card-action-${entry.id}"]`).trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-test="marketplace-confirm-submit"]').text()).toBe('重试下载')
    await wrapper.get('[data-test="marketplace-confirm-submit"]').trigger('click')
    await flushPromises()
    expect(mocks.installPlugin).not.toHaveBeenCalled()
    expect(wrapper.get('.permission-list').text()).toContain('访问外部 HTTP 服务')
    expect(wrapper.get('.permission-list').text()).toContain('vendor.custom')
    expect(wrapper.get('[data-test="marketplace-confirm-submit"]').text()).toBe('确认安装')
    await wrapper.get('[data-test="marketplace-confirm-submit"]').trigger('click')
    await flushPromises()
    expect(mocks.installPlugin).toHaveBeenCalledWith(expect.objectContaining({ confirmed_permissions: ['http.outbound', 'secret.use', 'vendor.custom'] }))
  })

  it('shows compact rows by default with a visible install action and switches to cards', async () => {
    const wrapper = mountPage()
    await flushPromises()
    expect(wrapper.find('.plugin-marketplace-catalog').exists()).toBe(false)
    expect(localStorage.getItem('view:plugin-marketplace')).toBe('list')
    const table = wrapper.get('[data-test="marketplace-table"]')
    expect(table.text()).toContain('WAF')
    expect(table.text()).toContain('安装')
    expect(table.find(`a[href="${detailHref()}"]`).exists()).toBe(false)
    expect(table.find(`[data-test="marketplace-detail-link-${entry.id}"]`).exists()).toBe(false)
    const action = table.get(`[data-test="marketplace-card-action-${entry.id}"]`)
    expect(action.text()).toBe('安装')
    expect(action.classes()).toContain('btn--sm')
    expect(action.classes()).toContain('btn--primary')
    await action.trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-test="marketplace-inspect-modal"]').exists()).toBe(false)
    expect(wrapper.get('[data-test="marketplace-confirm-modal"]').find('.modal-title').text()).toBe('确认安装插件')
    expect(mocks.push).not.toHaveBeenCalled()
    await buttonByText(wrapper, '取消').trigger('click')
    // The title button is the single Tab stop; the clickable row stays out of the tab order.
    expect(table.get(`[data-test="marketplace-package-${entry.id}"]`).attributes('tabindex')).toBe('-1')
    await table.get(`[data-test="marketplace-package-${entry.id}"]`).trigger('click')
    await flushPromises()
    expect(wrapper.find('h1').text()).toBe('插件市场')
    expect(mocks.push).not.toHaveBeenCalled()
    const inspect = wrapper.get('[data-test="marketplace-inspect-modal"]')
    expect(inspect.find('.modal-title').text()).toBe('WAF')
    expect(inspect.find('[data-test="marketplace-inspect-installed"]').exists()).toBe(false)
    expect(inspect.get('[data-test="marketplace-inspect-detail-link"]').attributes('href')).toBe(detailHref())
    wrapper.getComponent(PluginMarketplaceInspectModal).vm.$emit('update:modelValue', false)
    await flushPromises()
    expect(wrapper.find('[data-test="marketplace-inspect-modal"]').exists()).toBe(false)

    await chooseListMore(wrapper, 'view-card')
    expect(wrapper.find('.plugin-marketplace-catalog').exists()).toBe(true)
    expect(wrapper.find('[data-test="marketplace-table"]').exists()).toBe(false)
    expect(wrapper.findAll('.marketplace-card')).toHaveLength(1)
  })

  it('places the view choice in the More menu, opens rows from the keyboard, and paginates large catalogs', async () => {
    const many = Array.from({ length: 23 }, (_, idx) => ({
      ...entry,
      id: `official.pkg-${String(idx + 1).padStart(2, '0')}`,
      name: `Plugin ${String(idx + 1).padStart(2, '0')}`,
      sha256: String(idx + 1).padStart(64, '0')
    }))
    mocks.fetchRepositoryContents.mockResolvedValue({ entries: many, directPlugin: null })
    const wrapper = mountPage()
    await flushPromises()

    expect((await listMoreEntry(wrapper, 'view-list')).getAttribute('aria-checked')).toBe('true')
    expect(packageItems(wrapper)).toHaveLength(20)
    expect(wrapper.text()).toContain('第 1 / 2 页')

    await wrapper.findAll('.list-pagination__btn').find((btn) => btn.text() === '下一页').trigger('click')
    expect(packageItems(wrapper)).toHaveLength(3)
    expect(wrapper.text()).toContain('第 2 / 2 页')

    // Each row name is a real button, so Tab + Enter opens the inspect modal.
    const nameButton = wrapper.get('[data-test="marketplace-table"] .marketplace-name-button')
    expect(nameButton.element.tagName).toBe('BUTTON')
    await nameButton.trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-test="marketplace-inspect-modal"]').exists()).toBe(true)
  })

  it('shows live status counts, filters by official/custom/specific source, and syncs filters with URL query', async () => {
    vi.useFakeTimers()
    const official = { id: 'official', name: '官方市场', kind: 'official', purpose: 'market' }
    const mirror = { id: 'mirror', name: '内网镜像', kind: 'custom', purpose: 'market' }
    const officialPkg = { ...entry, id: 'official.core', name: '核心插件', version: '2.0.0', sha256: '1'.repeat(64) }
    const communityPkg = { ...entry, id: 'community.waf', name: 'WAF', version: '1.2.0', sha256: '2'.repeat(64) }
    const mirrorPkg = { ...entry, id: 'mirror.helper', name: '镜像助手', version: '1.0.0', sha256: '3'.repeat(64) }

    mocks.fetchRepositorySources.mockResolvedValue([official, source, mirror])
    mocks.fetchRepositoryContents.mockImplementation(async (id) => {
      if (id === official.id) return { entries: [officialPkg], directPlugin: null }
      if (id === mirror.id) return { entries: [mirrorPkg], directPlugin: null }
      return { entries: [communityPkg], directPlugin: null }
    })
    mocks.fetchPlugins.mockResolvedValue([
      { plugin_id: officialPkg.id, active_version: '1.0.0', active_package_digest: '9'.repeat(64) },
      { plugin_id: communityPkg.id, active_version: '1.2.0', active_package_digest: communityPkg.sha256 }
    ])

    const wrapper = mountPage()
    await flushPromises()

    expect(statusCount(wrapper, 'all')).toBe('3')
    expect(statusCount(wrapper, 'installed')).toBe('2')
    expect(statusCount(wrapper, 'updates')).toBe('1')

    await openFilters(wrapper)
    await wrapper.get('[data-test="marketplace-source-filter"]').setValue('official')
    expect(packageItems(wrapper)).toHaveLength(1)
    expect(wrapper.find(`[data-test="marketplace-package-${officialPkg.id}"]`).exists()).toBe(true)
    expect(statusCount(wrapper, 'all')).toBe('1')
    expect(statusCount(wrapper, 'updates')).toBe('1')
    expect(routeState.query).toEqual({ source: 'official' })
    expect(wrapper.get('[data-testid="filter-chip-source"]').text()).toContain('来源：官方来源')

    await wrapper.get('[data-test="marketplace-source-filter"]').setValue('custom')
    expect(packageItems(wrapper)).toHaveLength(2)
    expect(statusCount(wrapper, 'all')).toBe('2')
    expect(statusCount(wrapper, 'installed')).toBe('1')
    expect(statusCount(wrapper, 'updates')).toBe('0')
    expect(routeState.query).toEqual({ source: 'custom' })

    await wrapper.get('[data-test="marketplace-source-filter"]').setValue('source:mirror')
    expect(packageItems(wrapper)).toHaveLength(1)
    expect(wrapper.find(`[data-test="marketplace-package-${mirrorPkg.id}"]`).exists()).toBe(true)
    expect(routeState.query).toEqual({ source: 'source:mirror' })
    expect(wrapper.get('[data-testid="filter-chip-source"]').text()).toContain('内网镜像')

    await statusSegment(wrapper, 'updates').trigger('click')
    expect(routeState.query).toEqual({ status: 'updates', source: 'source:mirror' })
    expect(wrapper.find('[data-test="marketplace-filter-empty"]').exists()).toBe(true)

    await wrapper.get('[data-test="marketplace-clear-filters"]').trigger('click')
    expect(routeState.query).toEqual({})
    expect(packageItems(wrapper)).toHaveLength(3)

    await wrapper.get('input[type="search"]').setValue('镜像')
    await vi.advanceTimersByTimeAsync(350)
    expect(routeState.query).toEqual({ q: '镜像' })
    expect(packageItems(wrapper)).toHaveLength(1)

    await openFilters(wrapper)
    await wrapper.get('[data-test="marketplace-source-filter"]').setValue('official')
    await wrapper.get('[data-testid="filter-chip-source"] button').trigger('click')
    expect(routeState.query).toEqual({ q: '镜像' })

    vi.useRealTimers()
    wrapper.unmount()
  })

  it('restores search, status, and source filters from initial URL query parameters', async () => {
    const official = { id: 'official', name: '官方市场', kind: 'official', purpose: 'market' }
    const officialPkg = { ...entry, id: 'official.core', name: '核心插件', version: '2.0.0', sha256: '1'.repeat(64) }
    routeState.query = { q: '核心', status: 'updates', source: 'official' }
    mocks.fetchRepositorySources.mockResolvedValue([official, source])
    mocks.fetchRepositoryContents.mockImplementation(async (id) => (
      id === official.id
        ? { entries: [officialPkg], directPlugin: null }
        : { entries: [entry], directPlugin: null }
    ))
    mocks.fetchPlugins.mockResolvedValue([{ plugin_id: officialPkg.id, active_version: '1.0.0' }])

    const wrapper = mountPage()
    await flushPromises()

    expect(wrapper.get('input[type="search"]').element.value).toBe('核心')
    expect(statusSegment(wrapper, 'updates').attributes('aria-checked')).toBe('true')
    await openFilters(wrapper)
    expect(wrapper.get('[data-test="marketplace-source-filter"]').element.value).toBe('official')
    expect(packageItems(wrapper)).toHaveLength(1)
    expect(wrapper.find(`[data-test="marketplace-package-${officialPkg.id}"]`).exists()).toBe(true)
  })

  it('identifies the exact repository before opening a package and keeps size in the preview', async () => {
    const sizedEntry = { ...entry, blob_size: Math.round(2.5 * 1024 * 1024) }
    mocks.fetchRepositoryContents.mockResolvedValue({ entries: [sizedEntry], directPlugin: null })
    mocks.fetchPlugins.mockResolvedValue([{ plugin_id: entry.id, active_version: '1.0.0', active_package_digest: 'c'.repeat(64) }])

    const wrapper = mountPage()
    await flushPromises()

    const expectMarks = (item) => {
      expect(item.get('[data-test="marketplace-status-upgrade"]').text()).toContain('可升级')
      expect(item.get('[data-test="marketplace-unofficial-source"]').text()).toBe('非官方来源')
      expect(item.text()).toContain('Community')
      expect(item.text()).not.toContain('2.5 MB')
    }
    expectMarks(wrapper.get('[data-test="marketplace-table"]'))
    await chooseListMore(wrapper, 'view-card')
    const card = wrapper.get(`[data-test="marketplace-package-${entry.id}"]`)
    expectMarks(card)

    await card.trigger('click')
    await flushPromises()
    const inspect = wrapper.get('[data-test="marketplace-inspect-modal"]')
    expect(inspect.get('[data-test="marketplace-inspect-version"]').text()).toBe('v1.0.0 → v1.2.0')
    expect(inspect.get('[data-test="marketplace-inspect-source-name"]').text()).toBe('Community')
    expect(inspect.get('[data-test="marketplace-inspect-size"]').text()).toBe('2.5 MB')
    expect(inspect.get('[data-test="marketplace-inspect-category"]').text()).toBe('安全策略')
  })

  it('shows upgrade version diff and highlighted Chinese permission_diff in confirm modal without legacy btn-* classes', async () => {
    mocks.fetchPlugins.mockResolvedValue([{ plugin_id: entry.id, active_version: '1.1.0', active_package_digest: 'c'.repeat(64) }])
    mocks.fetchPluginPackageDetail.mockResolvedValue({
      ...packageDetail,
      permissions: ['http.inspect', 'http.outbound'],
      permission_diff: { added: ['http.outbound'], removed: ['dns.manage'] }
    })

    const wrapper = mountPage()
    await flushPromises()
    await wrapper.get(`[data-test="marketplace-card-action-${entry.id}"]`).trigger('click')
    await flushPromises()

    const confirm = wrapper.get('[data-test="marketplace-confirm-modal"]')
    expect(confirm.get('[data-test="marketplace-confirm-version-diff"]').text()).toBe('v1.1.0 → v1.2.0')
    const diff = confirm.get('[data-test="marketplace-confirm-permission-diff"]')
    expect(diff.get('[data-test="marketplace-permission-added"]').text()).toContain('新增')
    expect(diff.get('[data-test="marketplace-permission-added"]').text()).toContain('访问外部 HTTP 服务')
    expect(diff.get('[data-test="marketplace-permission-added"]').text()).toContain('http.outbound')
    expect(diff.get('[data-test="marketplace-permission-removed"]').text()).toContain('移除')
    expect(diff.get('[data-test="marketplace-permission-removed"]').text()).toContain('管理 DNS 记录')
    expect(diff.get('[data-test="marketplace-permission-removed"]').text()).toContain('dns.manage')
    const retained = confirm.get('[data-test="marketplace-retained-permissions"]')
    expect(retained.element.open).toBe(false)
    expect(retained.get('summary').text()).toContain('1 项')
    expect(retained.get('.permission-list').text()).toContain('http.inspect')
    expect(retained.text()).not.toContain('http.outbound')
    expect(confirm.find('.btn-primary, .btn-secondary, .btn-ghost, .btn-sm').exists()).toBe(false)
    await confirm.get('[data-test="marketplace-confirm-submit"]').trigger('click')
    await flushPromises()
    expect(mocks.upgradePlugin).toHaveBeenCalledWith(entry.id, expect.objectContaining({
      confirmed_permissions: ['http.inspect', 'http.outbound']
    }))
  })

  it.each(['new install', 'missing comparison'])('shows the full permission list for a %s', async (scenario) => {
    if (scenario === 'missing comparison') {
      mocks.fetchPlugins.mockResolvedValue([{ plugin_id: entry.id, active_version: '1.0.0' }])
      mocks.fetchPluginPackageDetail.mockResolvedValue({ ...packageDetail, permission_diff: undefined })
    }
    const wrapper = mountPage()
    await flushPromises()
    await wrapper.get(`[data-test="marketplace-card-action-${entry.id}"]`).trigger('click')
    await flushPromises()
    const confirm = wrapper.get('[data-test="marketplace-confirm-modal"]')
    expect(confirm.find('[data-test="marketplace-retained-permissions"]').exists()).toBe(false)
    expect(confirm.find('[data-test="marketplace-confirm-permission-diff"]').exists()).toBe(false)
    expect(confirm.get('.permission-list').text()).toContain('http.inspect')
  })

  it('keeps preparation indeterminate and ignores a cancelled package that resolves after the next one', async () => {
    vi.useFakeTimers()
    const next = { ...entry, id: 'other', name: 'Other' }
    mocks.fetchRepositoryContents.mockResolvedValue({ entries: [entry, next] })
    let resolveFirst
    mocks.fetchPluginPackageDetail
      .mockReturnValueOnce(new Promise((resolve) => { resolveFirst = resolve }))
      .mockResolvedValueOnce({ ...packageDetail, permissions: ['dns.manage'] })
    const wrapper = mountPage()
    try {
      await flushPromises()
      await wrapper.get(`[data-test="marketplace-card-action-${entry.id}"]`).trigger('click')
      await vi.advanceTimersByTimeAsync(10000)
      const waiting = wrapper.get('[data-test="marketplace-detail-loading"]')
      expect(waiting.text()).toContain('已等待 10 秒')
      expect(waiting.get('[role="progressbar"]').attributes('aria-valuenow')).toBeUndefined()
      expect(wrapper.get('[data-test="marketplace-confirm-submit"]').attributes('disabled')).toBeDefined()
      expect(wrapper.find('.permission-list').exists()).toBe(false)

      await buttonByText(wrapper, '取消').trigger('click')
      await wrapper.get('[data-test="marketplace-card-action-other"]').trigger('click')
      await flushPromises()
      expect(mocks.fetchPluginPackageDetail).toHaveBeenCalledTimes(2)
      expect(wrapper.get('.permission-list').text()).toContain('dns.manage')
      resolveFirst(packageDetail)
      await flushPromises()
      expect(wrapper.get('.permission-list').text()).not.toContain('http.inspect')
      await buttonByText(wrapper, '确认安装').trigger('click')
      await flushPromises()
      expect(mocks.installPlugin).toHaveBeenCalledWith(expect.objectContaining({
        plugin_id: next.id, confirmed_permissions: ['dns.manage']
      }))
    } finally {
      vi.useRealTimers()
      wrapper.unmount()
    }
  })

  it('renders Chinese permission descriptions and clean BEM footer actions in PluginMarketplaceInspectModal', () => {
    const inspectWrapper = mount(PluginMarketplaceInspectModal, {
      props: {
        modelValue: true,
        item: { source, plugin: entry },
        detail: {
          ...packageDetail,
          permissions: ['http.inspect', 'dns.manage'],
          permission_diff: { added: ['dns.manage'], removed: ['http.outbound'] }
        },
        detailPrepared: true,
        source,
        title: entry.name,
        version: entry.version,
        installedVersion: '1.0.0',
        packageSize: '1.5 MB',
        status: '可升级',
        category: '安全策略',
        sourceLabel: '非官方来源',
        purpose: '测试用途',
        isUpgrade: true,
        requiredPermissions: ['http.inspect', 'dns.manage'],
        actionLabel: '更新'
      },
      global: { stubs: { RouterLink: { props: ['to'], template: '<a :href="to"><slot /></a>' } } }
    })

    expect(inspectWrapper.get('[data-test="marketplace-inspect-version"]').text()).toBe('v1.0.0 → v1.2.0')
    expect(inspectWrapper.get('[data-test="marketplace-inspect-source-name"]').text()).toBe('Community')
    expect(inspectWrapper.get('[data-test="marketplace-inspect-size"]').text()).toBe('1.5 MB')
    const permissionsText = inspectWrapper.get('.permission-review .permission-list').text()
    expect(permissionsText).toContain('检查 HTTP 请求')
    expect(permissionsText).toContain('http.inspect')
    expect(permissionsText).toContain('管理 DNS 记录')
    expect(permissionsText).toContain('dns.manage')
    const summaryText = inspectWrapper.get('.package-summary__permissions').text()
    expect(summaryText).toContain('管理 DNS 记录')
    expect(summaryText).toContain('访问外部 HTTP 服务')
    expect(inspectWrapper.find('[data-test="marketplace-inspect-installed"]').exists()).toBe(false)
    expect(inspectWrapper.get('[data-test="marketplace-inspect-detail-link"]').attributes('href')).toBe(detailHref())
    expect(inspectWrapper.find('.btn-primary, .btn-secondary, .btn-ghost, .btn-sm').exists()).toBe(false)
  })

  it('finds DNS providers under network even when hosted on the control plane', async () => {
    const dns = {
      ...entry,
      id: 'names',
      name: 'Name manager',
      description: 'Manage records',
      capabilities: ['dns.manage'],
      runtime: { kind: 'rpc-service', host_scope: 'control-plane' },
      sha256: 'd'.repeat(64)
    }
    mocks.fetchRepositoryContents.mockResolvedValue({ entries: [entry, dns], directPlugin: null })
    const wrapper = mountPage()
    await flushPromises()
    await openFilters(wrapper)
    await wrapper.get('[data-test="marketplace-category-filter"]').setValue('network')
    expect(routeState.query).toEqual({ category: 'network' })
    expect(packageItems(wrapper)).toHaveLength(1)
    expect(wrapper.find('[data-test="marketplace-package-names"]').exists()).toBe(true)
    await wrapper.get('[data-testid="filter-chip-category"] button').trigger('click')
    expect(packageItems(wrapper)).toHaveLength(2)
  })

  it('filters by capability category, sorts packages, and supports pre-inspecting permissions in the inspect modal', async () => {
    const httpPkg = {
      ...entry,
      id: 'official.emby',
      name: 'Emby 助手',
      capabilities: ['http.backend-provider'],
      runtime: { kind: 'rpc-service', host_scope: 'agent' },
      blob_size: 4000,
      sha256: '1'.repeat(64)
    }
    const wafPkg = {
      ...entry,
      id: 'official.waf',
      name: 'Alpha WAF',
      capabilities: ['http.waf'],
      runtime: { kind: 'wasm-policy', host_scope: 'agent' },
      blob_size: 1000,
      sha256: '2'.repeat(64)
    }
    mocks.fetchRepositoryContents.mockResolvedValue({ entries: [httpPkg, wafPkg], directPlugin: null })
    const wrapper = mountPage()
    await flushPromises()
    expect(wrapper.get('[data-test="marketplace-package-official.waf"] [data-test="marketplace-package-version"]').text()).toBe(`v${entry.version}`)

    await openFilters(wrapper)
    await wrapper.get('[data-test="marketplace-category-filter"]').setValue('security')
    expect(packageItems(wrapper)).toHaveLength(1)
    expect(wrapper.find('[data-test="marketplace-package-official.waf"]').exists()).toBe(true)
    expect(routeState.query).toEqual({ category: 'security' })
    expect(statusCount(wrapper, 'all')).toBe('1')

    await wrapper.get('[data-testid="filter-chip-category"] button').trigger('click')
    expect(packageItems(wrapper)).toHaveLength(2)

    await chooseListMore(wrapper, 'sort-name')
    expect(wrapper.findAll('.marketplace-name-button').map((el) => el.text())).toEqual(['Alpha WAF', 'Emby 助手'])
    expect(routeState.query).toEqual({ sort: 'name' })

    // Open inspect modal and pre-inspect permissions on demand without opening confirm modal.
    await wrapper.get('[data-test="marketplace-package-official.waf"]').trigger('click')
    await flushPromises()
    expect(mocks.fetchPluginPackageDetail).not.toHaveBeenCalled()
    await wrapper.get('[data-test="marketplace-inspect-permissions"]').trigger('click')
    await flushPromises()
    expect(mocks.fetchPluginPackageDetail).toHaveBeenCalledTimes(1)
    expect(wrapper.get('[data-test="marketplace-inspect-modal"] .permission-list').text()).toContain('http.inspect')
    expect(wrapper.find('[data-test="marketplace-confirm-modal"]').exists()).toBe(false)
  })
})
