import { afterEach, describe, expect, it, vi } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createMemoryHistory, createRouter } from 'vue-router'
import SettingsDataMgmt from './SettingsDataMgmt.vue'

vi.mock('../../api', () => ({
  fetchBackupResourceCounts: vi.fn(() => Promise.resolve({
    counts: {
      agents: 1,
      http_rules: 2,
      l4_rules: 0,
      relay_listeners: 1,
      certificates: 0,
      version_policies: 1
    }
  }))
}))

describe('SettingsDataMgmt', () => {
  it('renders backup/restore task chrome and tabbed import/export interface', async () => {
    const wrapper = mount(SettingsDataMgmt)
    await flushPromises()

    expect(wrapper.text()).toContain('备份恢复')
    expect(wrapper.text()).toContain('导出当前配置做备份')
    expect(wrapper.find('[aria-controls="panel-export"]').text()).toContain('导出备份')
    expect(wrapper.find('[aria-controls="panel-import"]').text()).toContain('导入恢复')
  })

  it('shows export panel by default', async () => {
    const wrapper = mount(SettingsDataMgmt)
    await flushPromises()

    const exportPanel = wrapper.find('#panel-export')
    expect(exportPanel.exists()).toBe(true)
    expect(exportPanel.attributes('hidden')).toBeUndefined()
    expect(exportPanel.text()).toContain('导出全部备份')

    const importPanel = wrapper.find('#panel-import')
    expect(importPanel.attributes('hidden')).toBeDefined()
  })

  it('switches to import panel when import tab is clicked', async () => {
    const wrapper = mount(SettingsDataMgmt)
    await flushPromises()

    const importTab = wrapper.find('[aria-controls="panel-import"]')
    await importTab.trigger('click')
    await wrapper.vm.$nextTick()

    expect(importTab.classes()).toContain('active')

    const exportPanel = wrapper.find('#panel-export')
    expect(exportPanel.attributes('hidden')).toBeDefined()

    const importPanel = wrapper.find('#panel-import')
    expect(importPanel.attributes('hidden')).toBeUndefined()
    expect(importPanel.text()).toContain('备份文件')
  })

  afterEach(() => {
    delete window.__NRE_PANEL_BASE__
  })

  it('navigates to /pki via SPA router on normal click while keeping base-aware href', async () => {
    window.__NRE_PANEL_BASE__ = '/panel/sub/'
    const router = createRouter({
      history: createMemoryHistory(),
      routes: [
        { path: '/settings', name: 'settings', component: { template: '<div />' } },
        { path: '/pki', name: 'pki', component: { template: '<div />' } }
      ]
    })
    await router.push('/settings')
    await router.isReady()
    const pushSpy = vi.spyOn(router, 'push')

    const wrapper = mount(SettingsDataMgmt, {
      global: {
        plugins: [router],
        stubs: { ExportPanel: true, ImportWizard: true }
      }
    })
    await flushPromises()

    const link = wrapper.get('.pki-backup-boundary a')
    expect(link.attributes('href')).toBe('/panel/sub/pki')

    // Modifier clicks keep native browser behavior (e.g. open in new tab).
    let preventedOnCtrlClick = null
    const stopJsdomNav = (event) => {
      preventedOnCtrlClick = event.defaultPrevented
      event.preventDefault()
    }
    wrapper.element.addEventListener('click', stopJsdomNav, { once: true })
    await link.trigger('click', { button: 0, ctrlKey: true })
    expect(preventedOnCtrlClick).toBe(false)
    expect(pushSpy).not.toHaveBeenCalled()

    // Normal click navigates via SPA router without full page reload.
    await link.trigger('click', { button: 0 })
    await flushPromises()
    expect(pushSpy).toHaveBeenCalledWith('/pki')
    expect(router.currentRoute.value.path).toBe('/pki')
  })
})
