import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { defineComponent } from 'vue'
import { useMarketplaceCatalog } from './useMarketplaceCatalog.js'
import { setLocale } from '../i18n/index.js'
import { CJK_RE } from '../test/zeroLeak.js'

const mocks = vi.hoisted(() => ({
  routerPush: vi.fn(async () => undefined),
  fetchRepositorySources: vi.fn(),
  fetchRepositoryContents: vi.fn(),
  refreshRepositorySource: vi.fn(),
  fetchPlugins: vi.fn(),
  fetchPluginPackageDetail: vi.fn(),
  installPlugin: vi.fn(),
  upgradePlugin: vi.fn(),
  messageSuccess: vi.fn(),
  messageError: vi.fn()
}))

vi.mock('vue-router', () => ({
  useRouter: () => ({ push: mocks.routerPush })
}))

vi.mock('../api/pluginRepositories', () => ({
  fetchRepositorySources: (...args) => mocks.fetchRepositorySources(...args),
  fetchRepositoryContents: (...args) => mocks.fetchRepositoryContents(...args),
  refreshRepositorySource: (...args) => mocks.refreshRepositorySource(...args)
}))

vi.mock('../api/plugins', () => ({
  fetchPlugins: (...args) => mocks.fetchPlugins(...args),
  fetchPluginPackageDetail: (...args) => mocks.fetchPluginPackageDetail(...args),
  installPlugin: (...args) => mocks.installPlugin(...args),
  upgradePlugin: (...args) => mocks.upgradePlugin(...args)
}))

vi.mock('../stores/messages', () => ({
  messageStore: {
    success: (...args) => mocks.messageSuccess(...args),
    error: (...args) => mocks.messageError(...args)
  }
}))

const sampleSource = { id: 'official', kind: 'official', name: 'Official Catalog' }
const sampleItem = {
  source: sampleSource,
  plugin: {
    id: 'waf',
    name: 'WAF',
    version: '1.2.0',
    sha256: 'sha256-120'
  }
}

function mountCatalog() {
  let state
  const Host = defineComponent({
    setup() {
      state = useMarketplaceCatalog()
      return {}
    },
    template: '<div />'
  })
  const wrapper = mount(Host)
  return { wrapper, state }
}

describe('useMarketplaceCatalog i18n behavior', () => {
  const wrappers = []

  beforeEach(() => {
    vi.clearAllMocks()
    setLocale('zh-CN', { persist: false })
    mocks.fetchRepositorySources.mockResolvedValue([sampleSource])
    mocks.fetchRepositoryContents.mockResolvedValue({ entries: [sampleItem.plugin] })
    mocks.refreshRepositorySource.mockResolvedValue({ ok: true })
    mocks.fetchPlugins.mockResolvedValue([])
    mocks.fetchPluginPackageDetail.mockResolvedValue({ permissions: ['http.inspect'] })
    mocks.installPlugin.mockResolvedValue({ ok: true })
    mocks.upgradePlugin.mockResolvedValue({ ok: true })
  })

  afterEach(() => {
    while (wrappers.length) {
      wrappers.pop().unmount()
    }
    setLocale('zh-CN', { persist: false })
  })

  it('keeps default zh-CN messages for catalog refresh, install, and error translation', async () => {
    const { wrapper, state } = mountCatalog()
    wrappers.push(wrapper)
    await flushPromises()

    expect(state.downloadSteps.value.map((s) => s.label)).toEqual([
      '连接市场源',
      '下载签名包',
      '校验完整性',
      '读取权限'
    ])

    await state.refreshCatalog()
    expect(mocks.messageSuccess).toHaveBeenLastCalledWith('市场目录已更新')

    mocks.fetchPluginPackageDetail.mockRejectedValueOnce(new Error('Request failed with status code 502'))
    await state.startCardAction(sampleItem)
    expect(state.actionError.value).toBe('暂时连不上服务，请稍后重试。')

    mocks.fetchPluginPackageDetail.mockResolvedValueOnce({ permissions: ['http.inspect'] })
    await state.startCardAction(sampleItem)
    await state.applyPackage()
    expect(mocks.messageSuccess).toHaveBeenLastCalledWith('插件已安装')
  })

  it('produces zero Chinese leaks in en-US across load, refresh, error mapping, and apply flows', async () => {
    setLocale('en-US', { persist: false })

    // 1. Load source failure
    mocks.fetchRepositorySources.mockRejectedValueOnce({})
    const { wrapper, state } = mountCatalog()
    wrappers.push(wrapper)
    await flushPromises()
    expect(state.error.value).toBe('Failed to load plugin marketplace. Please retry.')
    expect(CJK_RE.test(state.error.value)).toBe(false)

    // 2. Refresh when initial source list was empty and fetching sources fails
    mocks.fetchRepositorySources.mockRejectedValueOnce({})
    await state.refreshCatalog()
    expect(mocks.messageError).toHaveBeenLastCalledWith('Failed to load repository sources')

    // 3. Partial content load failure
    mocks.fetchRepositorySources.mockResolvedValue([sampleSource])
    mocks.fetchRepositoryContents.mockRejectedValueOnce({})
    await state.load()
    expect(state.error.value).toBe('Official Catalog: Failed to load catalog')
    expect(CJK_RE.test(state.error.value)).toBe(false)

    // 4. Refresh per-source failure & success
    mocks.fetchRepositoryContents.mockResolvedValue({ entries: [sampleItem.plugin] })
    mocks.refreshRepositorySource.mockRejectedValueOnce({})
    await state.refreshCatalog()
    expect(mocks.messageError).toHaveBeenLastCalledWith('Official Catalog: Failed to refresh repository source')

    mocks.refreshRepositorySource.mockResolvedValueOnce({ ok: true })
    await state.refreshCatalog()
    expect(mocks.messageSuccess).toHaveBeenLastCalledWith('Marketplace catalog updated')

    // 5. Reactive downloadSteps
    expect(state.downloadSteps.value.map((s) => s.label)).toEqual([
      'Connect to marketplace source',
      'Download signed package',
      'Verify integrity',
      'Read permissions'
    ])

    // 6. humanLoadError scenarios on download
    const downloadErrors = [
      new Error('refresh lease busy'),
      new Error('operation already pending'),
      Object.assign(new Error('plugin state conflict'), { status: 409 }),
      new Error('request timed out'),
      new Error('Network Error'),
      {}
    ]
    for (const err of downloadErrors) {
      mocks.fetchPluginPackageDetail.mockRejectedValueOnce(err)
      await state.startCardAction(sampleItem)
      expect(state.actionError.value.length).toBeGreaterThan(0)
      expect(CJK_RE.test(state.actionError.value), state.actionError.value).toBe(false)
    }

    // 7. Pending same upgrade conflict & refreshOperationStatus failure
    mocks.fetchPlugins.mockResolvedValue([
      {
        plugin_id: 'waf',
        active_version: '1.1.0',
        pending_operation_id: 'op-1',
        pending_kind: 'upgrade',
        pending_target_digest: 'sha256-120'
      }
    ])
    await state.load()
    state.showCatalogItem(sampleItem)
    state.confirmVisible.value = true
    mocks.fetchPlugins.mockRejectedValueOnce({})
    await state.refreshOperationStatus()
    expect(state.actionError.value).toBe('Failed to refresh plugin status. Please retry.')
    expect(CJK_RE.test(state.actionError.value)).toBe(false)

    // 8. Submit timeout + install/upgrade/pending success messages
    mocks.fetchPlugins.mockResolvedValue([])
    await state.load()
    mocks.fetchPluginPackageDetail.mockResolvedValueOnce({ permissions: ['http.inspect'] })
    await state.startCardAction(sampleItem)
    expect(state.detailPrepared.value).toBe(true)

    mocks.installPlugin.mockRejectedValueOnce(new Error('timeout of 30000ms exceeded'))
    await state.applyPackage()
    expect(state.actionError.value).toContain('Timed out waiting for submission result')
    expect(CJK_RE.test(state.actionError.value)).toBe(false)

    mocks.installPlugin.mockResolvedValueOnce({ pending_operation_id: 'op-9' })
    await state.applyPackage()
    expect(mocks.messageSuccess).toHaveBeenLastCalledWith('Operation submitted. View progress in details.')

    // Upgrade flow
    mocks.fetchPlugins.mockResolvedValue([{ plugin_id: 'waf', active_version: '1.0.0' }])
    await state.load()
    mocks.fetchPluginPackageDetail.mockResolvedValueOnce({ permissions: ['http.inspect'] })
    await state.startCardAction(sampleItem)
    mocks.upgradePlugin.mockResolvedValueOnce({ ok: true })
    await state.applyPackage()
    expect(mocks.messageSuccess).toHaveBeenLastCalledWith('Plugin upgraded')

    for (const [msg] of mocks.messageSuccess.mock.calls) {
      expect(CJK_RE.test(msg), msg).toBe(false)
    }
    for (const [msg] of mocks.messageError.mock.calls) {
      expect(CJK_RE.test(msg), msg).toBe(false)
    }
  })
})
