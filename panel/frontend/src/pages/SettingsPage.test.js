// @vitest-environment jsdom

import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createMemoryHistory, createRouter } from 'vue-router'
import { defineComponent, h } from 'vue'
import SettingsPage from './SettingsPage.vue'
import SettingsGeneral from '../components/settings/SettingsGeneral.vue'
import SettingsAlerts from '../components/settings/SettingsAlerts.vue'
import { ThemeProvider } from '../context/ThemeContext'
import * as alertsApi from '../api/alerts'

vi.mock('../api/alerts', async (importOriginal) => {
  const actual = await importOriginal()
  return {
    ...actual,
    fetchAlertChannels: vi.fn(),
    createAlertChannel: vi.fn(),
    updateAlertChannel: vi.fn(),
    deleteAlertChannel: vi.fn(),
    testAlertChannel: vi.fn(),
    fetchAlertDeliveries: vi.fn()
  }
})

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
        SettingsAlerts: { template: '<div data-testid="panel-alerts">alerts</div>' },
        SettingsAbout: { template: '<div data-testid="panel-about">about</div>' }
      }
    }
  })

  return { wrapper, router }
}

describe('SettingsPage', () => {
  beforeEach(() => {
    vi.clearAllMocks()
  })

  it('defaults to preferences tab and renders all nav buttons with type="button"', async () => {
    const { wrapper } = await mountSettingsPage('/settings')

    expect(wrapper.find('[data-testid="panel-preferences"]').exists()).toBe(true)
    const navButtons = wrapper.findAll('.settings-nav__item')
    expect(navButtons).toHaveLength(5)
    for (const btn of navButtons) {
      expect(btn.attributes('type')).toBe('button')
    }
    expect(navButtons[0].classes()).toContain('active')
    expect(navButtons[0].attributes('aria-current')).toBe('page')
  })

  it('initializes activeTab from route.query.tab including alerts and falls back on unknown values', async () => {
    const { wrapper } = await mountSettingsPage('/settings?tab=egress')
    expect(wrapper.find('[data-testid="panel-egress"]').exists()).toBe(true)

    const { wrapper: alertsWrapper } = await mountSettingsPage('/settings?tab=alerts')
    expect(alertsWrapper.find('[data-testid="panel-alerts"]').exists()).toBe(true)

    const { wrapper: fallbackWrapper } = await mountSettingsPage('/settings?tab=unknown')
    expect(fallbackWrapper.find('[data-testid="panel-preferences"]').exists()).toBe(true)
  })

  it('syncs activeTab bidirectionally with route.query.tab', async () => {
    const { wrapper, router } = await mountSettingsPage('/settings')

    const alertsBtn = wrapper.findAll('.settings-nav__item').find((btn) => btn.text().includes('告警通知'))
    await alertsBtn.trigger('click')
    await flushPromises()

    expect(wrapper.find('[data-testid="panel-alerts"]').exists()).toBe(true)
    expect(router.currentRoute.value.query.tab).toBe('alerts')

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

  it('renders SettingsAlerts channels with Vault redaction, test send, and delivery history', async () => {
    alertsApi.fetchAlertChannels.mockResolvedValue([
      {
        id: 'alch_1',
        name: 'Ops Webhook',
        type: 'webhook',
        enabled: true,
        events: ['node.offline', 'cert.renewal_failed'],
        config: { url: 'https://hooks.example.com/alerts', method: 'POST' },
        has_secret: true,
        secret_fields: ['secret'],
        cooldown_seconds: 300
      }
    ])
    alertsApi.fetchAlertDeliveries.mockResolvedValue([
      {
        id: 10,
        channel_id: 'alch_1',
        channel_name: 'Ops Webhook',
        channel_type: 'webhook',
        event_type: 'node.offline',
        title: '节点离线: Edge-1',
        summary: 'Edge-1 心跳超时',
        status: 'sent',
        attempts: 1,
        created_at: '2026-12-15T15:00:00Z'
      }
    ])
    alertsApi.testAlertChannel.mockResolvedValue({
      id: 11,
      channel_id: 'alch_1',
      channel_name: 'Ops Webhook',
      channel_type: 'webhook',
      event_type: 'alert.test',
      title: 'NRE 告警测试通知',
      status: 'sent',
      attempts: 1,
      created_at: '2026-12-15T15:05:00Z'
    })

    const wrapper = mount(SettingsAlerts, {
      global: {
        stubs: {
          BaseModal: { template: '<div v-if="modelValue"><slot /></div>', props: ['modelValue'] },
          DeleteConfirmDialog: { template: '<div />' }
        }
      }
    })
    await flushPromises()

    expect(wrapper.findAll('[data-testid="alert-channel-card"]')).toHaveLength(1)
    expect(wrapper.find('[data-testid="alert-vault-badge"]').text()).toContain('Vault')
    expect(wrapper.findAll('[data-testid="alert-delivery-row"]')).toHaveLength(1)
    expect(wrapper.text()).toContain('节点离线: Edge-1')

    await wrapper.find('[data-testid="alert-test-btn"]').trigger('click')
    await flushPromises()

    expect(alertsApi.testAlertChannel).toHaveBeenCalledWith('alch_1')
    expect(wrapper.find('[data-testid="alert-feedback"]').text()).toContain('测试通知已成功发送')
    expect(alertsApi.fetchAlertDeliveries).toHaveBeenCalledTimes(2)
  })

  it('preserves existing webhook custom headers when editing a channel in SettingsAlerts', async () => {
    alertsApi.fetchAlertChannels.mockResolvedValue([
      {
        id: 'alch_hdr',
        name: 'Custom Header Hook',
        type: 'webhook',
        enabled: true,
        events: ['node.offline'],
        config: {
          url: 'https://hooks.example.com/alerts',
          method: 'POST',
          headers: { 'X-Tenant': 'ops', 'X-Env': 'prod' }
        },
        has_secret: true,
        secret_fields: ['secret'],
        cooldown_seconds: 300
      }
    ])
    alertsApi.fetchAlertDeliveries.mockResolvedValue([])
    alertsApi.updateAlertChannel.mockResolvedValue({
      id: 'alch_hdr',
      name: 'Custom Header Hook',
      type: 'webhook',
      enabled: true
    })

    const wrapper = mount(SettingsAlerts, {
      global: {
        stubs: {
          BaseModal: { template: '<div v-if="modelValue"><slot /></div>', props: ['modelValue'] },
          DeleteConfirmDialog: { template: '<div />' }
        }
      }
    })
    await flushPromises()

    await wrapper.find('[data-testid="alert-edit-btn"]').trigger('click')
    await flushPromises()
    await wrapper.find('form').trigger('submit.prevent')
    await flushPromises()

    expect(alertsApi.updateAlertChannel).toHaveBeenCalledWith(
      'alch_hdr',
      expect.objectContaining({
        config: expect.objectContaining({
          url: 'https://hooks.example.com/alerts',
          headers: { 'X-Tenant': 'ops', 'X-Env': 'prod' }
        })
      })
    )
  })
})
