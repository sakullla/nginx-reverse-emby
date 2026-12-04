// @vitest-environment jsdom

import { describe, expect, it } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createMemoryHistory, createRouter } from 'vue-router'
import { defineComponent, h } from 'vue'
import SettingsPage from './SettingsPage.vue'
import SettingsGeneral from '../components/settings/SettingsGeneral.vue'
import { ThemeProvider } from '../context/ThemeContext'

function createTestRouter() {
  return createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/settings', name: 'settings', component: { template: '<div />' } }
    ]
  })
}

async function mountSettingsPage(initialPath = '/settings') {
  const router = createTestRouter()
  await router.push(initialPath)
  await router.isReady()

  const wrapper = mount(SettingsPage, {
    global: {
      plugins: [router],
      stubs: {
        SettingsGeneral: { template: '<div data-testid="panel-preferences">preferences</div>' },
        SettingsDataMgmt: { template: '<div data-testid="panel-backup">backup</div>' },
        SettingsNetworkEgress: { template: '<div data-testid="panel-egress">egress</div>' },
        SettingsAbout: { template: '<div data-testid="panel-about">about</div>' }
      }
    }
  })

  return { wrapper, router }
}

describe('SettingsPage', () => {
  it('defaults to preferences tab and renders all nav buttons with type="button"', async () => {
    const { wrapper } = await mountSettingsPage('/settings')

    expect(wrapper.find('[data-testid="panel-preferences"]').exists()).toBe(true)
    const navButtons = wrapper.findAll('.settings-nav__item')
    expect(navButtons).toHaveLength(4)
    for (const btn of navButtons) {
      expect(btn.attributes('type')).toBe('button')
    }
    expect(navButtons[0].classes()).toContain('active')
    expect(navButtons[0].attributes('aria-current')).toBe('page')
  })

  it('initializes activeTab from route.query.tab and falls back on unknown values', async () => {
    const { wrapper } = await mountSettingsPage('/settings?tab=egress')
    expect(wrapper.find('[data-testid="panel-egress"]').exists()).toBe(true)

    const { wrapper: fallbackWrapper } = await mountSettingsPage('/settings?tab=unknown')
    expect(fallbackWrapper.find('[data-testid="panel-preferences"]').exists()).toBe(true)
  })

  it('syncs activeTab bidirectionally with route.query.tab', async () => {
    const { wrapper, router } = await mountSettingsPage('/settings')

    const backupBtn = wrapper.findAll('.settings-nav__item').find((btn) => btn.text().includes('备份恢复'))
    await backupBtn.trigger('click')
    await flushPromises()

    expect(wrapper.find('[data-testid="panel-backup"]').exists()).toBe(true)
    expect(router.currentRoute.value.query.tab).toBe('backup')

    await router.push('/settings?tab=about')
    await flushPromises()

    expect(wrapper.find('[data-testid="panel-about"]').exists()).toBe(true)
    const aboutBtn = wrapper.findAll('.settings-nav__item').find((btn) => btn.text().includes('系统关于'))
    expect(aboutBtn.classes()).toContain('active')
  })

  it('renders user-facing behavior copy without developer placeholder text in SettingsGeneral', () => {
    const Host = defineComponent({
      setup() {
        return () => h(ThemeProvider, null, { default: () => h(SettingsGeneral) })
      }
    })
    const wrapper = mount(Host)

    expect(wrapper.text()).not.toContain('可扩展本地偏好')
    expect(wrapper.text()).not.toContain('挂载到此区')
    expect(wrapper.text()).toContain('本地界面偏好')
  })
})
