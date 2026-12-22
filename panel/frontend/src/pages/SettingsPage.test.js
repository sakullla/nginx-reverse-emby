// @vitest-environment jsdom

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createMemoryHistory, createRouter } from 'vue-router'
import { defineComponent, h } from 'vue'
import SettingsPage from './SettingsPage.vue'
import NotificationsPage from './NotificationsPage.vue'
import SettingsGeneral from '../components/settings/SettingsGeneral.vue'
import SettingsAlerts from '../components/settings/SettingsAlerts.vue'
import TokenConfig from '../components/TokenConfig.vue'
import { ThemeProvider } from '../context/ThemeContext'
import * as alertsApi from '../api/alerts'
import { setLocale } from '../i18n'
import { collectLeakedChinese } from '../test/zeroLeak'

vi.mock('../api/alerts', async (importOriginal) => {
  const actual = await importOriginal()
  return {
    ...actual,
    fetchAlertChannels: vi.fn(),
    createAlertChannel: vi.fn(),
    updateAlertChannel: vi.fn(),
    deleteAlertChannel: vi.fn(),
    testAlertChannel: vi.fn(),
    fetchAlertDeliveries: vi.fn(),
    clearAlertDeliveries: vi.fn()
  }
})

const alertsStubs = {
  BaseDrawer: {
    props: ['modelValue', 'title', 'dataTestid'],
    emits: ['update:modelValue'],
    template: '<div v-if="modelValue" :data-testid="dataTestid || undefined"><slot /><div class="drawer-footer"><slot name="footer" /></div></div>'
  },
  ConfirmDialog: {
    props: ['modelValue', 'title', 'message', 'confirmText', 'loading', 'error', 'dataTest'],
    emits: ['update:modelValue', 'confirm', 'cancel'],
    template: '<div v-if="modelValue" :data-test="dataTest"><p>{{ message }}</p><p v-if="error" data-testid="confirm-error">{{ error }}</p><button type="button" data-test="confirm-dialog-confirm" @click="$emit(\'confirm\')">{{ confirmText }}</button><button type="button" data-test="confirm-dialog-cancel" @click="$emit(\'cancel\')">Cancel</button></div>'
  },
  DeleteConfirmDialog: {
    props: ['show', 'name', 'loading', 'error'],
    emits: ['confirm', 'cancel'],
    template: '<div v-if="show" data-testid="delete-confirm-dialog"><button type="button" data-testid="delete-confirm-btn" @click="$emit(\'confirm\')">Delete</button></div>'
  }
}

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
    setLocale('zh-CN', { persist: false })
  })

  afterEach(() => {
    setLocale('zh-CN', { persist: false })
  })

  it('defaults to preferences tab and renders all nav buttons with type="button"', async () => {
    const { wrapper } = await mountSettingsPage('/settings')

    expect(wrapper.find('[data-testid="panel-preferences"]').exists()).toBe(true)
    const navButtons = wrapper.findAll('.settings-nav__item')
    expect(navButtons).toHaveLength(6)
    for (const btn of navButtons) {
      expect(btn.attributes('type')).toBe('button')
    }
    expect(navButtons[0].classes()).toContain('active')
    expect(navButtons[0].attributes('aria-current')).toBe('page')
  })

  it('renders section navigation with Phosphor icons and switches the content column', async () => {
    const { wrapper } = await mountSettingsPage('/settings?tab=backup')

    const nav = wrapper.get('nav.settings-nav')
    expect(nav.attributes('aria-label')).toBe('设置')
    const items = nav.findAll('.settings-nav__item')
    expect(items.map((item) => item.attributes('data-testid'))).toEqual([
      'settings-nav-preferences',
      'settings-nav-backup',
      'settings-nav-egress',
      'settings-nav-alerts',
      'settings-nav-mcp',
      'settings-nav-about'
    ])
    for (const item of items) {
      expect(item.find('.settings-nav__icon [class^="i-ph-"]').exists()).toBe(true)
    }
    expect(wrapper.get('.settings-content').attributes('data-settings-tab')).toBe('backup')
    expect(wrapper.get('[data-testid="settings-nav-backup"]').attributes('aria-current')).toBe('page')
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

  it('builds SettingsGeneral from single-level SectionCards without nested bordered sub-cards', () => {
    const Host = defineComponent({
      setup() {
        return () => h(ThemeProvider, null, { default: () => h(SettingsGeneral) })
      }
    })
    const wrapper = mount(Host)

    expect(wrapper.findAll('.section-block')).toHaveLength(2)
    expect(wrapper.find('.settings-section').exists()).toBe(false)
    expect(wrapper.find('.section-block .section-block').exists()).toBe(false)
    expect(wrapper.find('[data-testid="pref-theme"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="pref-accent"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="pref-language"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="pref-dashboard.trafficView"]').exists()).toBe(true)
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
        stubs: alertsStubs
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
        stubs: alertsStubs
      }
    })
    await flushPromises()

    await wrapper.find('[data-testid="alert-edit-btn"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="channel-type-locked"]').exists()).toBe(true)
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

  it('renders NotificationsPage standalone heading sharing SettingsAlerts center', async () => {
    alertsApi.fetchAlertChannels.mockResolvedValue([])
    alertsApi.fetchAlertDeliveries.mockResolvedValue([])

    const wrapper = mount(NotificationsPage, {
      global: {
        stubs: alertsStubs
      }
    })
    await flushPromises()

    expect(wrapper.find('[data-testid="notifications-page"]').exists()).toBe(true)
    expect(wrapper.find('h1').text()).toBe('通知中心')
  })

  it('toggles channel enabled state inline with safe full PUT payload without secrets and rolls back on error', async () => {
    alertsApi.fetchAlertChannels.mockResolvedValue([
      {
        id: 'alch_tg',
        name: 'Ops Telegram',
        type: 'telegram',
        enabled: true,
        events: ['node.offline'],
        config: { chat_id: '-100999', api_base_url: 'https://api.telegram.org' },
        has_secret: true,
        secret_fields: ['bot_token'],
        cooldown_seconds: 300
      }
    ])
    alertsApi.fetchAlertDeliveries.mockResolvedValue([])
    alertsApi.updateAlertChannel
      .mockResolvedValueOnce({
        id: 'alch_tg',
        name: 'Ops Telegram',
        type: 'telegram',
        enabled: false,
        events: ['node.offline'],
        config: { chat_id: '-100999', api_base_url: 'https://api.telegram.org' },
        has_secret: true,
        secret_fields: ['bot_token'],
        cooldown_seconds: 300
      })
      .mockRejectedValueOnce(new Error('vault unavailable'))

    const wrapper = mount(SettingsAlerts, {
      global: {
        stubs: alertsStubs
      }
    })
    await flushPromises()

    const toggle = wrapper.get('[data-testid="alert-toggle-switch"]')
    expect(toggle.attributes('aria-checked')).toBe('true')

    // Disable succeeds and omits secrets
    await toggle.trigger('click')
    await flushPromises()

    expect(alertsApi.updateAlertChannel).toHaveBeenCalledTimes(1)
    const [calledId, calledPayload] = alertsApi.updateAlertChannel.mock.calls[0]
    expect(calledId).toBe('alch_tg')
    expect(calledPayload).toEqual({
      name: 'Ops Telegram',
      type: 'telegram',
      enabled: false,
      cooldown_seconds: 300,
      events: ['node.offline'],
      config: { chat_id: '-100999', api_base_url: 'https://api.telegram.org' }
    })
    expect('secrets' in calledPayload).toBe(false)
    expect(toggle.attributes('aria-checked')).toBe('false')
    expect(wrapper.get('[data-testid="alert-feedback"]').text()).toContain('已停用')

    // Re-enable fails -> rolls back to false
    await toggle.trigger('click')
    await flushPromises()

    expect(toggle.attributes('aria-checked')).toBe('false')
    expect(wrapper.get('[data-testid="alert-feedback"]').text()).toContain('vault unavailable')
  })

  it('supports visual channel type cards, cooldown presets, and themed event groups in create drawer', async () => {
    alertsApi.fetchAlertChannels.mockResolvedValue([])
    alertsApi.fetchAlertDeliveries.mockResolvedValue([])
    alertsApi.createAlertChannel.mockResolvedValue({ id: 'alch_new', name: 'TG Alert', type: 'telegram', enabled: true })

    const wrapper = mount(SettingsAlerts, {
      global: {
        stubs: alertsStubs
      }
    })
    await flushPromises()

    await wrapper.get('[data-testid="alert-create-btn"]').trigger('click')
    await flushPromises()

    const typeCards = wrapper.findAll('[data-testid="channel-type-card"]')
    expect(typeCards).toHaveLength(4)

    await wrapper.get('[data-testid="channel-type-card"][data-channel-type="telegram"]').trigger('click')
    await wrapper.get('[data-testid="cooldown-preset-btn"][data-cooldown="900"]').trigger('click')

    // Switch off "receive all events" to reveal the four themed groups
    await wrapper.get('[data-testid="alert-receive-all-toggle"]').trigger('click')
    expect(wrapper.findAll('[data-testid="alert-event-group"]')).toHaveLength(4)

    // Toggle off the "traffic" group (which starts fully selected)
    await wrapper.get('[data-testid="alert-event-group-toggle"][data-group="traffic"]').trigger('click')

    // Fill name, chat_id, bot_token
    const inputs = wrapper.findAll('input.alert-input')
    await inputs[0].setValue('TG Alert')
    await inputs[1].setValue('-100123456')
    await inputs[2].setValue('123456:secret-token')

    await wrapper.get('form').trigger('submit.prevent')
    await flushPromises()

    expect(alertsApi.createAlertChannel).toHaveBeenCalledWith(
      expect.objectContaining({
        name: 'TG Alert',
        type: 'telegram',
        cooldown_seconds: 900,
        config: expect.objectContaining({ chat_id: '-100123456' }),
        secrets: { bot_token: '123456:secret-token' }
      })
    )
    const sentEvents = alertsApi.createAlertChannel.mock.calls[0][0].events
    expect(sentEvents).toContain('node.offline')
    expect(sentEvents).toContain('service.backend_unhealthy')
    expect(sentEvents).toContain('service.backend_recovered')
    expect(sentEvents).not.toContain('traffic.quota_warning')
    expect(sentEvents).not.toContain('traffic.quota_blocked')
  })

  it('supports multi-filter delivery history, detail inspector drawer, and ConfirmDialog-guarded clear history', async () => {
    alertsApi.fetchAlertChannels.mockResolvedValue([
      {
        id: 'alch_1',
        name: 'Ops Webhook',
        type: 'webhook',
        enabled: true,
        events: [],
        config: { url: 'https://hooks.example.com/alerts', method: 'POST' },
        cooldown_seconds: 300
      }
    ])
    alertsApi.fetchAlertDeliveries.mockResolvedValue([
      {
        id: 42,
        channel_id: 'alch_1',
        channel_name: 'Ops Webhook',
        channel_type: 'webhook',
        event_type: 'cert.renewal_failed',
        title: '证书续签失败: app.example.com',
        summary: 'ACME HTTP-01 challenge failed',
        status: 'failed',
        attempts: 3,
        error_message: 'HTTP 502 Bad Gateway from upstream webhook receiver',
        created_at: '2026-12-16T10:00:00Z'
      }
    ])
    alertsApi.clearAlertDeliveries.mockResolvedValue({ ok: true, deleted: 1 })

    const wrapper = mount(SettingsAlerts, {
      global: {
        stubs: alertsStubs
      }
    })
    await flushPromises()

    // Filter by status = failed
    await wrapper.get('[data-testid="delivery-status-filter"] button[data-status="failed"]').trigger('click')
    await flushPromises()
    expect(alertsApi.fetchAlertDeliveries).toHaveBeenLastCalledWith(
      expect.objectContaining({ status: 'failed', limit: 50 })
    )

    // Filter by channel & event via BaseSelect update
    const channelSelect = wrapper.findComponent('[data-testid="delivery-channel-filter"]')
    channelSelect.vm.$emit('update:modelValue', 'alch_1')
    await flushPromises()
    expect(alertsApi.fetchAlertDeliveries).toHaveBeenLastCalledWith(
      expect.objectContaining({ status: 'failed', channel_id: 'alch_1', limit: 50 })
    )

    const eventSelect = wrapper.findComponent('[data-testid="delivery-event-filter"]')
    eventSelect.vm.$emit('update:modelValue', 'cert.renewal_failed')
    await flushPromises()
    expect(alertsApi.fetchAlertDeliveries).toHaveBeenLastCalledWith(
      expect.objectContaining({ status: 'failed', channel_id: 'alch_1', event_type: 'cert.renewal_failed', limit: 50 })
    )

    // Click row to open detail drawer and inspect error message
    await wrapper.get('[data-testid="alert-delivery-row"]').trigger('click')
    await flushPromises()
    const detailDrawer = wrapper.get('[data-testid="delivery-detail-drawer"]')
    expect(detailDrawer.text()).toContain('HTTP 502 Bad Gateway from upstream webhook receiver')
    expect(detailDrawer.find('[data-testid="delivery-copy-error-btn"]').exists()).toBe(true)
    expect(detailDrawer.find('[data-testid="delivery-copy-detail-btn"]').exists()).toBe(true)

    // Clear history opens ConfirmDialog and executes clearAlertDeliveries
    alertsApi.fetchAlertDeliveries.mockResolvedValueOnce([])
    await wrapper.get('[data-testid="delivery-clear-btn"]').trigger('click')
    await flushPromises()
    const confirmDialog = wrapper.get('[data-test="clear-deliveries-confirm"]')
    await confirmDialog.get('[data-test="confirm-dialog-confirm"]').trigger('click')
    await flushPromises()

    expect(alertsApi.clearAlertDeliveries).toHaveBeenCalledTimes(1)
    expect(wrapper.get('[data-testid="alert-feedback"]').text()).toContain('已清空 1 条投递历史记录')
  })

  it('guards against duplicate form submissions while saving is in flight', async () => {
    let resolveCreate
    alertsApi.fetchAlertChannels.mockResolvedValue([])
    alertsApi.fetchAlertDeliveries.mockResolvedValue([])
    alertsApi.createAlertChannel.mockImplementation(
      () => new Promise((resolve) => { resolveCreate = resolve })
    )

    const wrapper = mount(SettingsAlerts, {
      global: { stubs: alertsStubs }
    })
    await flushPromises()

    await wrapper.get('[data-testid="alert-create-btn"]').trigger('click')
    await flushPromises()

    const inputs = wrapper.findAll('input.alert-input')
    await inputs[0].setValue('Primary Webhook')
    await inputs[1].setValue('https://hooks.example.com/alerts')

    // Trigger two rapid form submissions (e.g. repeated Enter key presses)
    await wrapper.get('form').trigger('submit.prevent')
    await wrapper.get('form').trigger('submit.prevent')

    expect(alertsApi.createAlertChannel).toHaveBeenCalledTimes(1)

    resolveCreate({ id: 'alch_dup', name: 'Primary Webhook', type: 'webhook', enabled: true })
    await flushPromises()
  })

  it('reloads deliveries alongside channels when deleting the currently filtered channel', async () => {
    alertsApi.fetchAlertChannels
      .mockResolvedValueOnce([
        {
          id: 'alch_del',
          name: 'Temp Webhook',
          type: 'webhook',
          enabled: true,
          events: [],
          config: { url: 'https://hooks.example.com/temp', method: 'POST' },
          cooldown_seconds: 300
        }
      ])
      .mockResolvedValueOnce([])
    alertsApi.fetchAlertDeliveries.mockResolvedValue([])
    alertsApi.deleteAlertChannel.mockResolvedValue(undefined)

    const wrapper = mount(SettingsAlerts, {
      global: { stubs: alertsStubs }
    })
    await flushPromises()

    // Select channel in delivery filter
    const channelSelect = wrapper.findComponent('[data-testid="delivery-channel-filter"]')
    channelSelect.vm.$emit('update:modelValue', 'alch_del')
    await flushPromises()
    expect(alertsApi.fetchAlertDeliveries).toHaveBeenLastCalledWith(
      expect.objectContaining({ channel_id: 'alch_del', limit: 50 })
    )

    const deliveryCallsBeforeDelete = alertsApi.fetchAlertDeliveries.mock.calls.length

    // Delete that channel
    await wrapper.get('[data-testid="alert-delete-btn"]').trigger('click')
    await flushPromises()
    await wrapper.get('[data-testid="delete-confirm-btn"]').trigger('click')
    await flushPromises()

    expect(alertsApi.deleteAlertChannel).toHaveBeenCalledWith('alch_del')
    expect(alertsApi.fetchAlertChannels).toHaveBeenCalledTimes(2)
    expect(alertsApi.fetchAlertDeliveries).toHaveBeenCalledTimes(deliveryCallsBeforeDelete + 1)
    expect(alertsApi.fetchAlertDeliveries).toHaveBeenLastCalledWith(
      expect.objectContaining({ channel_id: '', limit: 50 })
    )
  })

  it('supports v2 accent palette switching in SettingsGeneral and renders en-US with zero leaked Chinese', async () => {
    localStorage.clear()
    setLocale('en-US', { persist: false })
    const Host = defineComponent({
      setup() {
        return () => h(ThemeProvider, null, { default: () => h(SettingsGeneral) })
      }
    })
    const wrapper = mount(Host)

    const orangeBtn = wrapper.get('[data-testid="accent-option-orange"]')
    await orangeBtn.trigger('click')
    expect(document.documentElement.getAttribute('data-accent')).toBe('orange')
    expect(wrapper.text()).toContain('Accent Colour')
    expect(wrapper.text()).toContain('By Service')
    expect(collectLeakedChinese(wrapper.element)).toEqual([])
  })

  it('renders SettingsPage navigation shell in en-US with zero leaked Chinese', async () => {
    setLocale('en-US', { persist: false })
    const { wrapper } = await mountSettingsPage('/settings')

    expect(wrapper.text()).toContain('System Settings')
    expect(wrapper.text()).toContain('Backup & Restore')
    expect(collectLeakedChinese(wrapper.element)).toEqual([])
  })

  it('renders TokenConfig in en-US with zero leaked Chinese and saves token on blur', async () => {
    setLocale('en-US', { persist: false })
    const wrapper = mount(TokenConfig)
    const input = wrapper.get('input[type="password"]')
    await input.setValue('demo-panel-token')
    await input.trigger('blur')

    expect(wrapper.text()).toContain('API Token Configuration')
    expect(wrapper.text()).toContain('Token is configured and saved')
    expect(collectLeakedChinese(wrapper.element)).toEqual([])
  })
})
