import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import PluginRepositoriesPage from './PluginRepositoriesPage.vue'
import { chooseListMore } from '../../components/plugins/pluginTestHelpers.js'
import { messageStore } from '../../stores/messages'

const {
  fetchRepositorySources,
  createRepositorySource,
  updateRepositorySource,
  deleteRepositorySource,
  refreshRepositorySource
} = vi.hoisted(() => ({
  fetchRepositorySources: vi.fn(),
  createRepositorySource: vi.fn(),
  updateRepositorySource: vi.fn(),
  deleteRepositorySource: vi.fn(),
  refreshRepositorySource: vi.fn()
}))

vi.mock('../../api/pluginRepositories', () => ({
  fetchRepositorySources,
  createRepositorySource,
  updateRepositorySource,
  deleteRepositorySource,
  refreshRepositorySource
}))

const routerState = vi.hoisted(() => ({ route: { query: {} } }))

vi.mock('vue-router', () => ({
  useRoute: () => routerState.route,
  useRouter: () => ({ push: vi.fn(), back: vi.fn(), options: { history: { state: {} } } }),
  RouterLink: { props: ['to'], template: '<a><slot /></a>' }
}))

vi.mock('../../components/DeleteConfirmDialog.vue', () => ({
  default: {
    name: 'DeleteConfirmDialog',
    props: ['show', 'title', 'message', 'name', 'confirmText', 'loading'],
    emits: ['confirm', 'cancel'],
    template: '<div v-if="show" class="delete-dialog-stub"><div class="delete-dialog-title">{{ title }}</div><div class="delete-dialog-message">{{ message }}</div><div class="delete-dialog-name">{{ name }}</div><button class="delete-dialog-confirm" @click="$emit(\'confirm\')">{{ confirmText }}</button><button class="delete-dialog-cancel" @click="$emit(\'cancel\')">取消</button></div>'
  }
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
      preventClose: { type: Boolean, default: false },
      beforeClose: { type: Function, default: null },
      role: { type: String, default: 'dialog' },
      ariaDescribedby: { type: String, default: '' },
      dataTest: { type: String, default: '' }
    },
    emits: ['update:modelValue'],
    template: '<div v-if="modelValue" class="modal-stub" :data-test="dataTest || undefined"><div class="modal-title">{{ title }}</div><div class="modal-body"><slot /></div><div v-if="showFooter" class="modal-footer"><slot name="footer" /></div></div>'
  }
}))

const customSource = {
  id: 'team-plugins',
  kind: 'custom',
  purpose: 'plugin',
  name: 'Team Plugins',
  url: 'https://git.example.com/team/plugins.git',
  ref_kind: 'tag',
  ref_name: 'v1.2.3',
  credential_configured: true,
  signer_key_id: 'team-release',
  signer_fingerprint: 'SHA256:team',
  refresh_interval_ns: 3600000000000,
  risk_label: 'custom-review-required',
  config_revision: 3,
  current_resolved_oid: '0123456789abcdef0123456789abcdef01234567',
  current_snapshot: 'snapshot-3',
  last_result: 'succeeded',
  last_error: '',
  last_completed_at: '2026-08-10T08:00:00Z'
}

const officialSource = {
  ...customSource,
  id: 'official-market',
  kind: 'official',
  purpose: 'market',
  name: 'Official Market',
  risk_label: 'official',
  ref_kind: 'branch',
  ref_name: 'main'
}

let wrapper

function buttonByText(text) {
  return wrapper.findAll('button').find((button) => button.text().includes(text))
}

async function openSource(name) {
  const card = wrapper.findAll('.repository-card').find((item) => item.text().includes(name))
  expect(card).toBeTruthy()
  await card.trigger('click')
  await flushPromises()
}

beforeEach(() => {
  routerState.route = { query: {} }
  fetchRepositorySources.mockReset().mockResolvedValue([customSource, officialSource])
  createRepositorySource.mockReset().mockResolvedValue(customSource)
  updateRepositorySource.mockReset().mockResolvedValue(customSource)
  deleteRepositorySource.mockReset().mockResolvedValue({ ok: true })
  refreshRepositorySource.mockReset().mockResolvedValue({ source_id: customSource.id, commit: customSource.current_resolved_oid })
})

afterEach(() => {
  wrapper?.unmount()
  wrapper = null
  messageStore.clearAll()
})

async function mountPage() {
  wrapper = mount(PluginRepositoriesPage, {
    global: { stubs: { RouterLink: { props: ['to'], template: '<a :href="to"><slot /></a>' } } }
  })
  await flushPromises()
  return wrapper
}

describe('PluginRepositoriesPage', () => {
  it('renders the unified PluginCenterChrome segmented header and Nova BEM primary action', async () => {
    await mountPage()
    expect(wrapper.find('h1').text()).toBe('插件仓库')
    const goMarket = wrapper.get('[data-test="repositories-go-marketplace"]')
    expect(goMarket.attributes('href')).toBe('/plugins/marketplace')
    expect(wrapper.get('[data-testid="plugin-center-tab-installed"]').attributes('href')).toBe('/plugins')
    expect(wrapper.get('[data-testid="plugin-center-tab-repositories"]').attributes('aria-current')).toBe('page')
    expect(wrapper.find('[data-testid="filter-toolbar"]').exists()).toBe(true)
    expect(buttonByText('新增仓库源').classes()).toContain('btn--primary')
    expect(wrapper.find('.btn-primary, .btn-secondary, .btn-ghost, .btn-sm').exists()).toBe(false)
  })

  it('lists sources as compact rows and filters them by name', async () => {
    await mountPage()
    expect(wrapper.findAll('.repository-card')).toHaveLength(2)
    await wrapper.get('[data-testid="filter-toolbar-search"]').setValue('official market')
    expect(wrapper.findAll('.repository-card')).toHaveLength(1)
    expect(wrapper.get('.repository-card').text()).toContain('Official Market')
    await wrapper.get('[data-testid="filter-toolbar-search"]').setValue('no-such-source')
    expect(wrapper.find('.repository-card').exists()).toBe(false)
    expect(wrapper.find('[data-test="repository-search-empty"]').exists()).toBe(true)
    await wrapper.get('[data-test="repository-search-empty"] button').trigger('click')
    expect(wrapper.findAll('.repository-card')).toHaveLength(2)
  })

  it('uses next-step empty copy and keeps the market as the install path', async () => {
    fetchRepositorySources.mockResolvedValueOnce([])
    await mountPage()

    expect(wrapper.text()).toContain('还没有仓库源')
    expect(wrapper.text()).toContain('去市场安装')
    expect(wrapper.findAll('a').some((link) => link.attributes('href') === '/plugins/marketplace')).toBe(true)
    expect(buttonByText('新增仓库源').exists()).toBe(true)
  })

  it('shows purpose, configured ref, full resolved OID, provenance risk and current state', async () => {
    await mountPage()
    await openSource('Team Plugins')

    expect(wrapper.text()).toContain('插件包')
    expect(wrapper.text()).toContain('当前可用')
    expect(wrapper.find('.repository-technical').exists()).toBe(true)
    expect(wrapper.find('.repository-technical').element.open).toBeFalsy()
    expect(wrapper.text()).toContain('标签 / v1.2.3')
    expect(wrapper.text()).toContain(customSource.current_resolved_oid)
    expect(wrapper.text()).toContain('自定义来源 · custom-review-required')
    expect(wrapper.text()).toContain('Git 凭据')
    expect(wrapper.text()).toContain('已配置')
    expect(wrapper.text()).not.toContain('team.waf')
    expect(wrapper.text()).not.toContain('wasm-policy')
    expect(wrapper.find('.repository-packages').exists()).toBe(false)
    expect(wrapper.find('.repository-package-list').exists()).toBe(false)
  })

  it('surfaces the durable refresh error on the card summary and in detail', async () => {
    fetchRepositorySources.mockResolvedValueOnce([{
      ...customSource,
      current_resolved_oid: '',
      current_snapshot: '',
      last_result: 'failed',
      last_error: 'credential rejected'
    }])
    await mountPage()

    expect(wrapper.get('[data-test="repository-card-error"]').text()).toContain('刷新失败：credential rejected')
    expect(wrapper.get('[data-testid="repository-filter-failed"]').text().replace(/\s+/g, '')).toBe('刷新异常1')

    await openSource('Team Plugins')
    expect(wrapper.text()).toContain('刷新失败')
    expect(wrapper.text()).toContain('最近刷新失败：credential rejected')
  })

  it('filters failures including those without error text and clears the filter after recovery', async () => {
    fetchRepositorySources.mockResolvedValueOnce([{ ...customSource, last_result: 'failed' }, officialSource])
    await mountPage()
    const filter = wrapper.get('[data-testid="repository-filter-failed"]')
    await filter.trigger('click')
    expect(filter.attributes('aria-checked')).toBe('true')
    expect(wrapper.findAll('.repository-card')).toHaveLength(1)
    expect(wrapper.get('.repository-card').text()).toContain('Team Plugins')
    expect(wrapper.get('[data-test="repository-card-error"]').text()).toContain('未返回失败原因')
    const retry = wrapper.get('[data-test="repository-card-refresh-team-plugins"]')
    expect(retry.text()).toContain('重试')
    await retry.trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="repository-filter-failed"]').exists()).toBe(false)
    expect(wrapper.findAll('.repository-card')).toHaveLength(2)
  })

  it('keeps a new selection when a previous quick refresh is still reloading the list', async () => {
    await mountPage()
    let resolveReload
    fetchRepositorySources.mockImplementationOnce(() => new Promise(resolve => { resolveReload = resolve }))
    await wrapper.get('[data-test="repository-card-refresh-team-plugins"]').trigger('click')
    await flushPromises()
    await openSource('Official Market')
    resolveReload([customSource, officialSource])
    await flushPromises()
    expect(wrapper.get('.modal-title').text()).toBe('Official Market')
    expect(buttonByText('删除源')).toBeUndefined()
  })

  it('preserves the list when reloading fails and supports retry without another refresh', async () => {
    await mountPage()
    fetchRepositorySources.mockRejectedValueOnce(new Error('read interrupted'))
    await chooseListMore(wrapper, 'item-refresh-all')
    await flushPromises()
    expect(wrapper.get('[role="alert"]').text()).toContain('read interrupted')
    expect(wrapper.findAll('.repository-card')).toHaveLength(2)
    await buttonByText('重试').trigger('click')
    await flushPromises()
    expect(wrapper.text()).not.toContain('read interrupted')
    expect(refreshRepositorySource).toHaveBeenCalledTimes(2)
  })

  it('supports single-source card quick refresh with re-entry guard and without opening inspect modal', async () => {
    let resolveRefresh
    refreshRepositorySource.mockImplementationOnce(() => new Promise((resolve) => { resolveRefresh = resolve }))
    await mountPage()

    const quickBtn = wrapper.get('[data-test="repository-card-refresh-team-plugins"]')
    await quickBtn.trigger('click')
    await wrapper.vm.$nextTick()

    expect(wrapper.find('[data-test="repository-source-inspect"]').exists()).toBe(false)
    expect(quickBtn.attributes('disabled')).toBeDefined()

    // Second click while busy must be ignored.
    await quickBtn.trigger('click')
    expect(refreshRepositorySource).toHaveBeenCalledTimes(1)
    expect(refreshRepositorySource).toHaveBeenCalledWith('team-plugins')

    resolveRefresh({ source_id: 'team-plugins', commit: customSource.current_resolved_oid })
    await flushPromises()
    expect(quickBtn.attributes('disabled')).toBeUndefined()
    expect(fetchRepositorySources).toHaveBeenCalledTimes(2)
    expect(messageStore.state.messages.map((item) => item.text).join('\n')).toContain('仓库源已刷新')
  })

  it('supports top refresh-all action across all sources and reports partial failures', async () => {
    refreshRepositorySource
      .mockResolvedValueOnce({ source_id: 'team-plugins' })
      .mockRejectedValueOnce(new Error('network timeout'))
    await mountPage()

    await chooseListMore(wrapper, 'item-refresh-all')
    await flushPromises()

    expect(refreshRepositorySource).toHaveBeenCalledTimes(2)
    expect(refreshRepositorySource).toHaveBeenCalledWith('team-plugins')
    expect(refreshRepositorySource).toHaveBeenCalledWith('official-market')
    expect(fetchRepositorySources).toHaveBeenCalledTimes(2)
    expect(messageStore.state.messages.map((item) => item.text).join('\n')).toContain('已刷新 1 个仓库源，1 个失败')
  })

  it('retries only failures matching a search and clears transient errors after recovery', async () => {
    refreshRepositorySource
      .mockRejectedValueOnce(new Error('timeout token=private-value'))
      .mockRejectedValueOnce(new Error('network offline'))
    await mountPage()
    await chooseListMore(wrapper, 'item-refresh-all')
    expect(wrapper.findAll('[data-test="repository-card-error"]')).toHaveLength(2)
    expect(wrapper.html()).not.toContain('private-value')
    const search = wrapper.get('[data-testid="filter-toolbar-search"]')
    await search.setValue('v1.2.3')
    expect(wrapper.get('[data-testid="repository-filter-failed"]').text()).toContain('1')
    await chooseListMore(wrapper, 'item-refresh-failed')
    await flushPromises()
    expect(refreshRepositorySource.mock.calls).toEqual([['team-plugins'], ['official-market'], ['team-plugins']])
    expect(wrapper.find('[data-test="repository-card-error"]').exists()).toBe(false)
    await search.setValue('')
    expect(wrapper.get('[data-test="repository-card-error"]').text()).toContain('network offline')
    await wrapper.get('[data-test="repository-card-refresh-official-market"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="repository-filter-failed"]').exists()).toBe(false)
  })

  it('keeps URLs with embedded credentials out of search, copy and edit', async () => {
    fetchRepositorySources.mockResolvedValueOnce([{ ...customSource, url: 'https://private-user@git.example.com/team.git' }])
    await mountPage()
    expect(wrapper.html()).not.toContain('private-user')
    const search = wrapper.get('[data-testid="filter-toolbar-search"]')
    await search.setValue('private-user')
    expect(wrapper.find('.repository-card').exists()).toBe(false)
    await search.setValue('')
    await openSource('Team Plugins')
    expect(wrapper.find('[data-test="repository-copy-url"]').exists()).toBe(false)
    await buttonByText('编辑').trigger('click')
    expect(wrapper.get('#repository-url').element.value).toBe('')
  })

  it('localizes a raw refresh result instead of echoing the API enum', async () => {
    fetchRepositorySources.mockResolvedValueOnce([{
      ...customSource,
      current_resolved_oid: '',
      current_snapshot: '',
      last_result: 'succeeded'
    }])
    await mountPage()
    await openSource('Team Plugins')

    expect(wrapper.text()).toContain('刷新成功')
    expect(wrapper.text()).not.toContain('succeeded')
  })

  it('shows SkeletonList while loading and ErrorState with retry instead of fake sources when reading fails', async () => {
    let rejectLoad
    fetchRepositorySources.mockImplementationOnce(() => new Promise((_, reject) => { rejectLoad = reject }))
    wrapper = mount(PluginRepositoriesPage, {
      global: { stubs: { RouterLink: { props: ['to'], template: '<a :href="to"><slot /></a>' } } }
    })
    await wrapper.vm.$nextTick()
    expect(wrapper.find('.skeleton-list').exists()).toBe(true)
    expect(wrapper.find('.spinner').exists()).toBe(false)

    rejectLoad(new Error('backend unavailable'))
    await flushPromises()

    expect(wrapper.find('.error-state-container').exists()).toBe(true)
    expect(wrapper.text()).toContain('读取失败')
    expect(wrapper.text()).toContain('backend unavailable')
    expect(wrapper.text()).not.toContain('官方市场')
    expect(wrapper.text()).not.toContain('团队插件仓库')

    fetchRepositorySources.mockResolvedValue([customSource, officialSource])
    await buttonByText('重试').trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('Team Plugins')
    expect(wrapper.text()).not.toContain('读取失败')
  })

  it('loads preview sources only through the explicit ?preview=1 entry', async () => {
    routerState.route = { query: { preview: '1' } }
    fetchRepositorySources.mockRejectedValue(new Error('backend unavailable'))
    await mountPage()

    expect(wrapper.text()).toContain('官方市场')
    expect(wrapper.text()).toContain('团队插件仓库')
  })

  it('routes action errors through the unified alert channel', async () => {
    refreshRepositorySource.mockRejectedValue(new Error('credential rejected'))
    await mountPage()
    await openSource('Team Plugins')
    await buttonByText('立即刷新').trigger('click')
    await flushPromises()

    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
    expect(messageStore.state.messages.map((item) => item.text).join('\n')).toContain('credential rejected')
  })

  it('keeps the create form visible when saving the first source fails', async () => {
    fetchRepositorySources.mockResolvedValueOnce([])
    createRepositorySource.mockRejectedValue(new Error('duplicate id'))
    await mountPage()

    await buttonByText('新增仓库源').trigger('click')
    expect(wrapper.findComponent({ name: 'RepositorySourceForm' }).exists()).toBe(true)

    wrapper.findComponent({ name: 'RepositorySourceForm' }).vm.$emit('save', {
      id: 'market-two',
      name: 'Market Two',
      url: 'https://git.example.com/market-two.git',
      purpose: 'market',
      ref_kind: 'branch',
      ref_name: 'main',
      signer_key_id: '',
      refresh_interval: ''
    })
    await flushPromises()

    expect(wrapper.findComponent({ name: 'RepositorySourceForm' }).exists()).toBe(true)
    expect(wrapper.get('[data-test="repository-error-submit"]').text()).toContain('duplicate id')
    expect(messageStore.state.messages).toHaveLength(0)
    expect(wrapper.text()).not.toContain('读取失败')
    expect(createRepositorySource).toHaveBeenCalled()
  })

  it('does not list plugin packages or market entries when inspecting a source', async () => {
    await mountPage()
    await openSource('Team Plugins')

    expect(wrapper.find('.repository-packages').exists()).toBe(false)
    expect(wrapper.find('.repository-package-list').exists()).toBe(false)
    expect(wrapper.find('.repository-package-row').exists()).toBe(false)
    expect(wrapper.text()).not.toContain('team.waf')
    expect(wrapper.text()).not.toContain('市场条目')
    expect(wrapper.text()).not.toContain('读取包投影失败')
    expect(wrapper.text()).not.toContain('当前快照没有可用包')
    expect(wrapper.text()).toContain('当前可用')
    expect(wrapper.text()).toContain('立即刷新')
  })

  it('keeps official sources immutable in the UI while allowing refresh', async () => {
    await mountPage()
    await openSource('Official Market')

    expect(wrapper.text()).toContain('官方来源')
    expect(buttonByText('编辑')).toBeUndefined()
    expect(buttonByText('删除源')).toBeUndefined()
    expect(wrapper.text()).not.toContain('official.waf')
    expect(wrapper.text()).not.toContain('市场条目')
    expect(wrapper.find('.repository-package-list').exists()).toBe(false)
    expect(buttonByText('关闭').classes()).toEqual(expect.arrayContaining(['btn--ghost', 'btn--sm']))
    expect(buttonByText('立即刷新').classes()).toEqual(expect.arrayContaining(['btn--primary', 'btn--sm']))

    await buttonByText('立即刷新').trigger('click')
    await flushPromises()
    expect(refreshRepositorySource).toHaveBeenCalledWith('official-market')
  })

  it('confirms deletion through DeleteConfirmDialog without uninstalling plugins', async () => {
    await mountPage()
    await openSource('Team Plugins')
    await buttonByText('删除源').trigger('click')

    expect(wrapper.find('.delete-dialog-stub').exists()).toBe(true)
    expect(wrapper.find('.delete-dialog-message').text()).toContain('不会卸载已经安装的插件')
    expect(wrapper.find('.delete-dialog-message').text()).toContain('将停止从该仓库源继续发现和刷新内容')
    await wrapper.find('.delete-dialog-confirm').trigger('click')
    await flushPromises()

    expect(deleteRepositorySource).toHaveBeenCalledWith('team-plugins')
  })

  it('routes create and edit form payloads through the stable API contract', async () => {
    await mountPage()
    await openSource('Team Plugins')
    await buttonByText('新增仓库源').trigger('click')
    const createPayload = {
      id: 'market-two',
      name: 'Market Two',
      url: 'https://git.example.com/market-two.git',
      purpose: 'market',
      ref_kind: 'branch',
      ref_name: 'main',
      signer_key_id: '',
      refresh_interval: ''
    }
    wrapper.findComponent({ name: 'RepositorySourceForm' }).vm.$emit('save', createPayload)
    await flushPromises()
    expect(createRepositorySource).toHaveBeenCalledWith(createPayload)

    await buttonByText('编辑').trigger('click')
    const editPayload = { name: 'Renamed source', ref_name: 'v1.2.4' }
    wrapper.findComponent({ name: 'RepositorySourceForm' }).vm.$emit('save', editPayload)
    await flushPromises()
    expect(updateRepositorySource).toHaveBeenCalledWith('team-plugins', { ...editPayload, config_revision: 3 })
  })
})
