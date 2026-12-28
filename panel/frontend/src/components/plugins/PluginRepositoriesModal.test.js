import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import PluginRepositoriesModal from './PluginRepositoriesModal.vue'
import { chooseListMore } from './pluginTestHelpers.js'
import { messageStore } from '../../stores/messages'
import { resetModalStack } from '../../composables/useModalStack'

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
  risk_label: '需复核',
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
  url: 'https://git.example.com/official/market.git',
  risk_label: 'official',
  ref_kind: 'branch',
  ref_name: 'main'
}

const mounted = []
function mountModal(props = { modelValue: true }, { stubTeleport = true } = {}) {
  const wrapper = mount(PluginRepositoriesModal, {
    attachTo: document.body,
    props,
    global: {
      stubs: {
        RouterLink: { props: ['to'], template: '<a :href="to"><slot /></a>' },
        ...(stubTeleport ? { Teleport: true } : {})
      }
    }
  })
  mounted.push(wrapper)
  return wrapper
}

beforeEach(() => {
  fetchRepositorySources.mockReset().mockResolvedValue([customSource, officialSource])
  createRepositorySource.mockReset().mockResolvedValue(customSource)
  updateRepositorySource.mockReset().mockResolvedValue(customSource)
  deleteRepositorySource.mockReset().mockResolvedValue({ ok: true })
  refreshRepositorySource.mockReset().mockResolvedValue({ source_id: customSource.id })
})

afterEach(() => {
  while (mounted.length) mounted.pop().unmount()
  resetModalStack()
  document.body.innerHTML = ''
  messageStore.clearAll()
})

describe('PluginRepositoriesModal', () => {
  it('shows SkeletonList while loading and retryable ErrorState without fake preview sources on failure', async () => {
    let rejectLoad
    fetchRepositorySources.mockImplementationOnce(() => new Promise((_, reject) => { rejectLoad = reject }))

    const wrapper = mountModal({ modelValue: true })
    await wrapper.vm.$nextTick()

    expect(wrapper.find('.skeleton-list').exists()).toBe(true)
    expect(wrapper.find('.spinner').exists()).toBe(false)

    rejectLoad(new Error('500 control plane unavailable'))
    await flushPromises()

    expect(wrapper.find('.error-state-container').exists()).toBe(true)
    expect(wrapper.text()).toContain('读取失败')
    expect(wrapper.text()).toContain('500 control plane unavailable')
    expect(wrapper.text()).not.toContain('官方市场')
    expect(wrapper.text()).not.toContain('团队插件仓库')

    fetchRepositorySources.mockResolvedValueOnce([customSource, officialSource])
    const retryBtn = wrapper.findAll('button').find((btn) => btn.text().includes('重试'))
    expect(retryBtn).toBeTruthy()
    await retryBtn.trigger('click')
    await flushPromises()

    expect(wrapper.find('.error-state-container').exists()).toBe(false)
    expect(wrapper.text()).toContain('Team Plugins')
    expect(wrapper.text()).toContain('Official Market')
  })

  it('displays card failure summaries and supports per-source quick refresh with busy guard and marketplace sync', async () => {
    let resolveRefresh
    fetchRepositorySources.mockResolvedValueOnce([
      { ...customSource, last_result: 'failed', last_error: 'ssh auth failed' },
      officialSource
    ])
    refreshRepositorySource.mockImplementationOnce(() => new Promise((resolve) => { resolveRefresh = resolve }))

    const wrapper = mountModal({ modelValue: true })
    await flushPromises()

    expect(wrapper.get('[data-test="repository-card-error"]').text()).toContain('刷新失败：ssh auth failed')

    const quickBtn = wrapper.get('[data-test="repository-card-refresh-team-plugins"]')
    await quickBtn.trigger('click')
    await wrapper.vm.$nextTick()

    expect(wrapper.find('[data-test="repository-source-inspect"]').exists()).toBe(false)
    expect(quickBtn.attributes('disabled')).toBeDefined()

    // Duplicate click while refreshing is ignored.
    await quickBtn.trigger('click')
    expect(refreshRepositorySource).toHaveBeenCalledTimes(1)

    resolveRefresh({ source_id: 'team-plugins' })
    await flushPromises()

    expect(wrapper.emitted('updated')).toHaveLength(1)
    expect(messageStore.state.messages.map((item) => item.text).join('\n')).toContain('仓库源已刷新')
  })

  it('refreshes all sources from the top toolbar and emits updated for marketplace sync', async () => {
    const wrapper = mountModal({ modelValue: true })
    await flushPromises()

    await chooseListMore(wrapper, 'item-refresh-all')
    await flushPromises()

    expect(refreshRepositorySource).toHaveBeenCalledTimes(2)
    expect(refreshRepositorySource).toHaveBeenCalledWith('team-plugins')
    expect(refreshRepositorySource).toHaveBeenCalledWith('official-market')
    expect(fetchRepositorySources).toHaveBeenCalledTimes(2)
    expect(wrapper.emitted('updated')).toHaveLength(1)
    expect(messageStore.state.messages.map((item) => item.text).join('\n')).toContain('全部仓库源已刷新')
  })

  it('switches cleanly between list and inspect detail views with Nova BEM buttons', async () => {
    const wrapper = mountModal({ modelValue: true }, { stubTeleport: false })
    await flushPromises()

    expect(document.querySelector('.btn-primary, .btn-secondary, .btn-ghost, .btn-sm')).toBeNull()
    expect(document.querySelector('.modal__title').textContent).toBe('插件仓库')

    document.querySelectorAll('.repository-card')[0].click()
    await flushPromises()

    expect(document.querySelector('[data-test="repository-source-inspect"]')).not.toBeNull()
    expect(document.querySelector('.modal__title').textContent).toBe('Team Plugins')
    expect(Array.from(document.querySelectorAll('button')).some((btn) => btn.textContent?.includes('编辑'))).toBe(true)
    expect(Array.from(document.querySelectorAll('button')).some((btn) => btn.textContent?.includes('删除源'))).toBe(true)

    const backBtn = Array.from(document.querySelectorAll('button')).find((btn) => btn.textContent?.includes('返回'))
    backBtn.click()
    await flushPromises()

    expect(document.querySelector('[data-test="repository-source-inspect"]')).toBeNull()
    expect(document.querySelector('.modal__title').textContent).toBe('插件仓库')
  })

  it('stacks RepositorySourceForm and unsaved ConfirmDialog above the modal without closing parent on Escape', async () => {
    const wrapper = mountModal({ modelValue: true }, { stubTeleport: false })
    await flushPromises()

    const addBtn = Array.from(document.querySelectorAll('button')).find((btn) => btn.textContent?.includes('新增仓库源'))
    expect(addBtn).toBeTruthy()
    addBtn.click()
    await flushPromises()

    expect(document.querySelector('[data-test="repository-source-form"]')).not.toBeNull()

    const nameInput = document.querySelector('#repository-name')
    nameInput.value = 'Unsaved Repo'
    nameInput.dispatchEvent(new Event('input', { bubbles: true }))
    await flushPromises()

    // First Escape triggers unsaved guard on the child form, NOT closing PluginRepositoriesModal.
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }))
    await flushPromises()

    expect(document.querySelector('[data-test="repository-form-unsaved-confirm"]')).not.toBeNull()
    expect(wrapper.emitted('update:modelValue')).toBeUndefined()

    // Confirm discarding closes only the child form, leaving PluginRepositoriesModal open.
    const confirmDiscard = document.querySelector('[data-test="confirm-dialog-confirm"]')
    confirmDiscard.click()
    await flushPromises()

    expect(document.querySelector('[data-test="repository-source-form"]')).toBeNull()
    expect(document.querySelector('[data-test="plugin-repositories-modal"]')).not.toBeNull()
    expect(wrapper.emitted('update:modelValue')).toBeUndefined()
  })
})
