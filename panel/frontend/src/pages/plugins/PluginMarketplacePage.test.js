import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import PluginMarketplacePage from './PluginMarketplacePage.vue'
import { messageStore } from '../../stores/messages'

const mocks = vi.hoisted(() => ({
  fetchRepositorySources: vi.fn(), fetchRepositoryContents: vi.fn(), fetchPlugins: vi.fn(),
  fetchPluginPackageDetail: vi.fn(), installPlugin: vi.fn(), upgradePlugin: vi.fn(), push: vi.fn(),
  refreshRepositorySource: vi.fn(), createRepositorySource: vi.fn(), updateRepositorySource: vi.fn(),
  deleteRepositorySource: vi.fn()
}))
vi.mock('vue-router', () => ({ useRouter: () => ({ push: mocks.push }) }))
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

function mountPage() {
  return mount(PluginMarketplacePage, {
    global: { stubs: { RouterLink: { props: ['to'], template: '<a :href="to"><slot /></a>' } } }
  })
}

function buttonByText(wrapper, text) {
  return wrapper.findAll('button').find((button) => button.text().includes(text))
}

function detailHref() {
  return `/plugins/marketplace/${encodeURIComponent(entry.id)}?source=${encodeURIComponent(source.id)}`
}

afterEach(() => {
  messageStore.clearAll()
})

beforeEach(() => {
  localStorage.removeItem('view:plugin-marketplace')
  mocks.fetchRepositorySources.mockReset().mockResolvedValue([source])
  mocks.fetchRepositoryContents.mockReset().mockResolvedValue({ entries: [entry], directPlugin: null })
  mocks.fetchPlugins.mockReset().mockResolvedValue([])
  mocks.fetchPluginPackageDetail.mockReset().mockResolvedValue(packageDetail)
  mocks.installPlugin.mockReset().mockResolvedValue({ plugin_id: entry.id })
  mocks.upgradePlugin.mockReset().mockResolvedValue({})
  mocks.refreshRepositorySource.mockReset().mockResolvedValue({ source_id: source.id })
  mocks.createRepositorySource.mockReset().mockResolvedValue(source)
  mocks.updateRepositorySource.mockReset().mockResolvedValue(source)
  mocks.deleteRepositorySource.mockReset().mockResolvedValue({ ok: true })
  mocks.push.mockReset()
})

describe('PluginMarketplacePage', () => {
  it('renders the shared page header with a back link and repository action', async () => {
    const wrapper = mountPage()
    await flushPromises()
    expect(wrapper.find('.page-title').text()).toBe('插件市场')
    expect(wrapper.find('.page-subtitle').text()).toContain('部署')
    expect(wrapper.find('.page-subtitle').text()).toContain('下一步')
    expect(wrapper.find('.page-subtitle').text()).toContain('发布')
    expect(wrapper.find('.back-link').attributes('href')).toBe('/plugins')
    expect(wrapper.find('a[href="/plugins/repositories"]').exists()).toBe(false)
    const repoButton = wrapper.get('[data-test="marketplace-repositories"]')
    expect(repoButton.element.tagName).toBe('BUTTON')
    expect(repoButton.text()).toBe('插件仓库')
    expect(repoButton.classes()).toContain('btn--secondary')
    expect(wrapper.get('[data-test="marketplace-catalog-refresh"]').text()).toBe('更新')
    expect(wrapper.get('[data-test="marketplace-catalog-updated-at"]').text()).toBe('尚未更新')
  })

  it('opens an in-page repository modal instead of navigating to the repositories page', async () => {
    const wrapper = mountPage()
    await flushPromises()
    const contentsCalls = mocks.fetchRepositoryContents.mock.calls.length
    await wrapper.get('[data-test="marketplace-repositories"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('.page-title').text()).toBe('插件市场')
    expect(wrapper.get('[data-test="plugin-repositories-modal"]').exists()).toBe(true)
    expect(wrapper.find('.modal-title').text()).toBe('插件仓库')
    expect(wrapper.text()).toContain('Community')
    expect(mocks.push).not.toHaveBeenCalled()
    expect(wrapper.find('a[href="/plugins/repositories"]').exists()).toBe(false)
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
    expect(wrapper.get('.marketplace-card__name').text()).toBe('Cloudflare DNS')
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
    expect(wrapper.get('.marketplace-card__name').text()).toBe('accelerator-sources')
    expect(wrapper.text()).not.toContain('未命名插件')
  })

  it('opens an in-page inspect modal from the card instead of navigating to marketplace detail', async () => {
    const wrapper = mountPage()
    await flushPromises()
    expect(wrapper.find(`a[href="${detailHref()}"]`).exists()).toBe(false)
    await wrapper.get(`[data-test="marketplace-package-${entry.id}"]`).trigger('click')
    await flushPromises()
    expect(wrapper.find('.page-title').text()).toBe('插件市场')
    const inspect = wrapper.get('[data-test="marketplace-inspect-modal"]')
    expect(inspect.find('.modal-title').text()).toBe('WAF')
    expect(inspect.get('[data-test="marketplace-inspect-version"]').text()).toBe('1.2.0')
    expect(inspect.text()).toContain('未安装')
    expect(inspect.text()).toContain('非官方来源')
    expect(inspect.text()).toContain('安装后把插件部署到一个节点即可在该节点上使用。')
    expect(inspect.get('[data-test="marketplace-inspect-next"]').text()).toContain('下一步：部署到一个节点')
    expect(inspect.get('[data-test="marketplace-inspect-installed"]').text()).toBe('已安装插件')
    expect(inspect.get('[data-test="marketplace-inspect-installed"]').attributes('href')).toBe('/plugins')
    expect(inspect.get('[data-test="marketplace-inspect-installed"]').attributes('href')).not.toBe(`/plugins/${encodeURIComponent(entry.id)}`)
    expect(inspect.get('[data-test="marketplace-inspect-action"]').text()).toBe('安装')
    expect(mocks.push).not.toHaveBeenCalled()
    expect(wrapper.find(`a[href="${detailHref()}"]`).exists()).toBe(false)
    expect(mocks.fetchPluginPackageDetail).not.toHaveBeenCalled()
    await inspect.get('[data-test="marketplace-inspect-action"]').trigger('click')
    await flushPromises()
    const confirm = wrapper.get('[data-test="marketplace-confirm-modal"]')
    expect(confirm.find('.modal-title').text()).toBe('确认安装插件')
    expect(wrapper.find('[data-test="marketplace-inspect-modal"]').exists()).toBe(false)
    expect(confirm.text()).toContain('http.inspect')
    expect(confirm.text()).toContain('确认即同意授予上列能力')
    expect(wrapper.find('.page-title').text()).toBe('插件市场')
    expect(mocks.push).not.toHaveBeenCalled()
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
    expect(loading.text()).toContain('正在连接市场源')
    expect(loading.text()).toContain('下载签名包')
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
    expect(loading.text()).toContain('正在下载签名包（约 12 MB）')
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
    await action.trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-test="marketplace-inspect-modal"]').exists()).toBe(false)
    expect(wrapper.find('[data-test="marketplace-confirm-modal"]').exists()).toBe(false)
    expect(mocks.installPlugin).not.toHaveBeenCalled()
    expect(mocks.push).toHaveBeenCalledWith(`/plugins/${encodeURIComponent(entry.id)}`)
    expect(mocks.push).not.toHaveBeenCalledWith(detailHref())
  })

  it('opens installed detail from inspect open, and sends 已安装插件 to the installed list', async () => {
    mocks.fetchPlugins.mockResolvedValue([{ plugin_id: entry.id, active_version: entry.version, active_package_digest: entry.sha256 }])
    const wrapper = mountPage()
    await flushPromises()
    await wrapper.get(`[data-test="marketplace-package-${entry.id}"]`).trigger('click')
    await flushPromises()
    const inspect = wrapper.get('[data-test="marketplace-inspect-modal"]')
    expect(inspect.get('[data-test="marketplace-inspect-installed"]').attributes('href')).toBe('/plugins')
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
    expect(wrapper.get('[data-test="marketplace-catalog-refresh"]').text()).toBe('更新')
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
    expect(wrapper.find('a[href="/plugins/repositories"]').exists()).toBe(false)
    const repositoryButtons = wrapper.findAll('button').filter((button) => button.text() === '插件仓库')
    expect(repositoryButtons.length).toBeGreaterThanOrEqual(2)
    await wrapper.get('[data-test="marketplace-repositories-empty"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-test="plugin-repositories-modal"]').exists()).toBe(true)
    expect(mocks.push).not.toHaveBeenCalled()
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
    await wrapper.get('[data-test="marketplace-filter-updates"]').trigger('click')
    expect(wrapper.find(`[data-test="marketplace-package-${entry.id}"]`).exists()).toBe(true)
    expect(wrapper.find('[data-test="marketplace-package-other"]').exists()).toBe(false)
    await wrapper.get('input[type="search"]').setValue('Other')
    expect(wrapper.find('[data-test="marketplace-filter-empty"].empty-state-container').exists()).toBe(true)
    expect(wrapper.text()).toContain('没有匹配的插件')
    await wrapper.get('[data-test="marketplace-clear-filters"]').trigger('click')
    expect(wrapper.findAll('.marketplace-card')).toHaveLength(2)
    await wrapper.get('[data-test="marketplace-filter-installed"]').trigger('click')
    expect(wrapper.findAll('.marketplace-card')).toHaveLength(1)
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

  it('switches the catalog to a list table with a visible install action and a name link', async () => {
    const wrapper = mountPage()
    await flushPromises()
    expect(wrapper.find('.plugin-marketplace-catalog').exists()).toBe(true)
    await wrapper.get('button[title="列表视图"]').trigger('click')
    expect(wrapper.find('.plugin-marketplace-catalog').exists()).toBe(false)
    const table = wrapper.get('[data-test="marketplace-table"]')
    expect(table.text()).toContain('WAF')
    expect(table.text()).toContain('安装')
    expect(table.find(`a[href="${detailHref()}"]`).exists()).toBe(false)
    expect(table.find(`[data-test="marketplace-detail-link-${entry.id}"]`).exists()).toBe(false)
    const action = table.get(`[data-test="marketplace-card-action-${entry.id}"]`)
    expect(action.text()).toBe('安装')
    expect(action.classes()).toContain('btn-sm')
    expect(action.classes()).toContain('btn-primary')
    await action.trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-test="marketplace-inspect-modal"]').exists()).toBe(false)
    expect(wrapper.get('[data-test="marketplace-confirm-modal"]').find('.modal-title').text()).toBe('确认安装插件')
    expect(mocks.push).not.toHaveBeenCalled()
    await buttonByText(wrapper, '取消').trigger('click')
    await table.get('tbody tr').trigger('click')
    await flushPromises()
    expect(wrapper.find('.page-title').text()).toBe('插件市场')
    expect(mocks.push).not.toHaveBeenCalled()
    const inspect = wrapper.get('[data-test="marketplace-inspect-modal"]')
    expect(inspect.find('.modal-title').text()).toBe('WAF')
    expect(inspect.get('[data-test="marketplace-inspect-installed"]').attributes('href')).toBe('/plugins')
    expect(wrapper.find(`a[href="${detailHref()}"]`).exists()).toBe(false)
  })

  it('places ViewToggle in toolbar trailing slot, supports keyboard table rows, and paginates large catalogs', async () => {
    const many = Array.from({ length: 23 }, (_, idx) => ({
      ...entry,
      id: `official.pkg-${String(idx + 1).padStart(2, '0')}`,
      name: `Plugin ${String(idx + 1).padStart(2, '0')}`,
      sha256: String(idx + 1).padStart(64, '0')
    }))
    mocks.fetchRepositoryContents.mockResolvedValue({ entries: many, directPlugin: null })
    const wrapper = mountPage()
    await flushPromises()

    expect(wrapper.find('.marketplace-toolbar__trailing .view-toggle').exists()).toBe(true)
    expect(wrapper.findAll('.marketplace-card')).toHaveLength(20)
    expect(wrapper.text()).toContain('第 1 / 2 页')

    await wrapper.findAll('.list-pagination__btn').find((btn) => btn.text() === '下一页').trigger('click')
    expect(wrapper.findAll('.marketplace-card')).toHaveLength(3)
    expect(wrapper.text()).toContain('第 2 / 2 页')

    await wrapper.get('button[title="列表视图"]').trigger('click')
    const firstRow = wrapper.get('[data-test="marketplace-table"] tbody tr')
    expect(firstRow.attributes('tabindex')).toBe('0')
    await firstRow.trigger('keydown', { key: 'Enter' })
    await flushPromises()
    expect(wrapper.find('[data-test="marketplace-inspect-modal"]').exists()).toBe(true)
  })
})
