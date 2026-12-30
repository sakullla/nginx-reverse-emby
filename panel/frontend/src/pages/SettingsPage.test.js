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
import { __resetPreferenceCacheForTests } from '../hooks/usePreference'
import * as alertsApi from '../api/alerts'
import * as telegramApi from '../api/telegram'
import { setLocale } from '../i18n'
import { collectLeakedChinese } from '../test/zeroLeak'

vi.mock('../api/telegram', async (importOriginal) => {
  const actual = await importOriginal()
  return {
    ...actual,
    fetchTelegramBots: vi.fn()
  }
})

vi.mock('../api/alerts', async (importOriginal) => {
  const actual = await importOriginal()
  return {
    ...actual,
    fetchAlertRules: vi.fn().mockResolvedValue([]),
    createAlertRule: vi.fn(),
    updateAlertRule: vi.fn(),
    deleteAlertRule: vi.fn(),
    testAlertRule: vi.fn(),
    fetchAlertChannels: vi.fn(),
    createAlertChannel: vi.fn(),
    updateAlertChannel: vi.fn(),
    deleteAlertChannel: vi.fn(),
    testAlertChannel: vi.fn(),
    testAlertChannelDraft: vi.fn(),
    fetchAlertMute: vi.fn(),
    updateAlertMute: vi.fn(),
    clearAlertMute: vi.fn(),
    fetchAlertDeliveries: vi.fn(),
    retryAlertDelivery: vi.fn(),
    clearAlertDeliveries: vi.fn()
  }
})

const alertsStubs = {
  BaseDrawer: {
    props: ['modelValue', 'title', 'subtitle', 'dataTestid'],
    emits: ['update:modelValue'],
    template: '<div v-if="modelValue" :data-testid="dataTestid || undefined"><h3>{{ title }}</h3><slot /><div class="drawer-footer"><slot name="footer" /></div></div>'
  },
  BaseModal: {
    props: ['modelValue', 'title', 'subtitle', 'dataTest'],
    emits: ['update:modelValue'],
    template: '<div v-if="modelValue" :data-test="dataTest || undefined"><h3>{{ title }}</h3><slot /><div class="modal-footer"><slot name="footer" /></div></div>'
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
      { path: '/settings', name: 'settings', component: { template: '<div />' } },
      { path: '/notifications', name: 'notifications', component: { template: '<div />' } },
      { path: '/egress-profiles', name: 'egress-profiles', component: { template: '<div />' } }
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
        SettingsTelegram: { template: '<div data-testid="panel-telegram">telegram</div>' },
        SettingsMCP: { template: '<div data-testid="panel-mcp">mcp</div>' },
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
    alertsApi.fetchAlertMute.mockResolvedValue({
      active: false,
      muted_until: '',
      reason: '',
      remaining_seconds: 0,
      updated_at: ''
    })
    telegramApi.fetchTelegramBots.mockResolvedValue({
      bots: [],
      overview: { total_bots: 0, running_bots: 0, error_bots: 0, total_bindings: 0, pending_pairings: 0 }
    })
  })

  afterEach(() => {
    setLocale('zh-CN', { persist: false })
  })

  it('defaults to preferences tab and renders 5 streamlined system settings nav buttons with type="button"', async () => {
    const { wrapper } = await mountSettingsPage('/settings')

    expect(wrapper.find('[data-testid="panel-preferences"]').exists()).toBe(true)
    const navButtons = wrapper.findAll('.settings-nav__item')
    expect(navButtons).toHaveLength(5)
    for (const btn of navButtons) {
      expect(btn.attributes('type')).toBe('button')
    }
    expect(navButtons[0].classes()).toContain('active')
    expect(navButtons[0].attributes('aria-current')).toBe('page')
    expect(wrapper.find('[data-testid="settings-nav-alerts"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="settings-nav-egress"]').exists()).toBe(false)
  })

  it('renders categorized section navigation with Phosphor icons and switches the content column', async () => {
    const { wrapper } = await mountSettingsPage('/settings?tab=backup')

    const nav = wrapper.get('nav.settings-nav')
    expect(nav.attributes('aria-label')).toBe('设置')
    expect(nav.find('[data-testid="settings-nav-group-appearance"]').text()).toContain('外观与偏好')
    expect(nav.find('[data-testid="settings-nav-group-operations"]').text()).toContain('数据与备份')
    expect(nav.find('[data-testid="settings-nav-group-integrations"]').text()).toContain('集成与接口')
    expect(nav.find('[data-testid="settings-nav-group-system"]').text()).toContain('系统信息')
    const items = nav.findAll('.settings-nav__item')
    expect(items.map((item) => item.attributes('data-testid'))).toEqual([
      'settings-nav-preferences',
      'settings-nav-backup',
      'settings-nav-telegram',
      'settings-nav-mcp',
      'settings-nav-about'
    ])
    for (const item of items) {
      expect(item.find('[class*="i-ph-"]').exists()).toBe(true)
      expect(item.text()).not.toBe('')
    }
    expect(wrapper.get('.settings-content').attributes('data-settings-tab')).toBe('backup')
    expect(wrapper.get('[data-testid="settings-nav-backup"]').attributes('aria-current')).toBe('page')
  })

  it('redirects legacy ?tab=alerts and ?tab=egress smoothly and falls back on unknown values', async () => {
    const { router: egressRouter } = await mountSettingsPage('/settings?tab=egress&agentId=edge-1')
    await flushPromises()
    expect(egressRouter.currentRoute.value.path).toBe('/egress-profiles')
    expect(egressRouter.currentRoute.value.query).toEqual({ agentId: 'edge-1' })

    const { router: alertsRouter } = await mountSettingsPage('/settings?tab=alerts&service_id=7')
    await flushPromises()
    expect(alertsRouter.currentRoute.value.path).toBe('/notifications')
    expect(alertsRouter.currentRoute.value.query).toEqual({ view: 'channels', service_id: '7' })

    const { wrapper: tgWrapper } = await mountSettingsPage('/settings?tab=telegram')
    expect(tgWrapper.find('[data-testid="panel-telegram"]').exists()).toBe(true)

    const { wrapper: mcpWrapper } = await mountSettingsPage('/settings?tab=mcp')
    expect(mcpWrapper.find('[data-testid="panel-mcp"]').exists()).toBe(true)

    const { wrapper: fallbackWrapper } = await mountSettingsPage('/settings?tab=unknown')
    expect(fallbackWrapper.find('[data-testid="panel-preferences"]').exists()).toBe(true)
  })

  it('syncs activeTab bidirectionally with route.query.tab', async () => {
    const { wrapper, router } = await mountSettingsPage('/settings')

    const telegramBtn = wrapper.findAll('.settings-nav__item').find((btn) => btn.text().includes('Telegram'))
    await telegramBtn.trigger('click')
    await flushPromises()

    expect(wrapper.find('[data-testid="panel-telegram"]').exists()).toBe(true)
    expect(router.currentRoute.value.query.tab).toBe('telegram')

    await router.push('/settings?tab=about')
    await flushPromises()

    expect(wrapper.find('[data-testid="panel-about"]').exists()).toBe(true)
    const aboutBtn = wrapper.findAll('.settings-nav__item').find((btn) => btn.text().includes('系统关于'))
    expect(aboutBtn.classes()).toContain('active')
  })

  it('keeps the selected settings panel when a route guard declines a switch', async () => {
    const { wrapper, router } = await mountSettingsPage('/settings?tab=backup&source=import')
    const stop = router.beforeEach(() => false)
    await wrapper.get('[data-testid="settings-nav-telegram"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('.settings-content').attributes('data-settings-tab')).toBe('backup')
    expect(wrapper.find('[data-testid="panel-backup"]').exists()).toBe(true)
    stop()
    await wrapper.get('[data-testid="settings-section-picker"] button').trigger('click')
    await flushPromises()
    document.body.querySelector('[role="option"][data-value="about"]').click()
    await flushPromises()
    expect(router.currentRoute.value.query).toEqual({ tab: 'about', source: 'import' })
    expect(wrapper.get('.settings-content').attributes('data-settings-tab')).toBe('about')
    wrapper.unmount()
  })

  it('saves preference changes when returning to settings after the first panel unmounts', async () => {
    localStorage.clear()
    __resetPreferenceCacheForTests()
    const Host = defineComponent({
      setup() {
        return () => h(ThemeProvider, null, { default: () => h(SettingsGeneral) })
      }
    })
    const first = mount(Host)
    await first.get('[data-testid="pref-dashboard.trafficView"] [data-value="rules"]').trigger('click')
    expect(localStorage.getItem('pref:dashboard.trafficView')).toBe('"rules"')
    first.unmount()
    const wrapper = mount(Host)
    const current = wrapper.get('[data-testid="pref-dashboard.trafficView"] [data-value="rules"]')
    expect(current.attributes('aria-checked')).toBe('true')
    await current.trigger('keydown', { key: 'ArrowLeft' })
    expect(localStorage.getItem('pref:dashboard.trafficView')).toBe('"nodes"')
    wrapper.unmount()
    __resetPreferenceCacheForTests()
  })

  it('updates theme and language immediately without resetting traffic preferences', async () => {
    const Host = defineComponent({
      setup() {
        return () => h(ThemeProvider, null, { default: () => h(SettingsGeneral) })
      }
    })
    const wrapper = mount(Host)

    await wrapper.get('[data-testid="pref-dashboard.trafficView"] [data-value="rules"]').trigger('click')
    await wrapper.get('[data-testid="theme-mode-dark"]').trigger('click')
    await wrapper.get('[data-testid="settings-lang-en-US"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="theme-mode-dark"]').attributes('aria-pressed')).toBe('true')
    expect(document.documentElement.dataset.theme).toBe('dark')
    const selected = wrapper.get('[data-testid="pref-dashboard.trafficView"] [aria-checked="true"]')
    expect(selected.text()).toContain('By Service')
    wrapper.unmount()
  })

  it('resets only appearance and retains the dashboard view and language', async () => {
    const Host = defineComponent({
      setup() {
        return () => h(ThemeProvider, null, { default: () => h(SettingsGeneral) })
      }
    })
    const wrapper = mount(Host)
    await wrapper.get('[data-testid="pref-dashboard.trafficView"] [data-value="rules"]').trigger('click')
    await wrapper.get('[data-testid="settings-lang-en-US"]').trigger('click')
    await wrapper.get('[data-testid="theme-mode-dark"]').trigger('click')
    await wrapper.get('[data-testid="accent-option-violet"]').trigger('click')
    await wrapper.get('[data-testid="reset-appearance"]').trigger('click')
    await flushPromises()
    expect(localStorage.getItem('theme')).toBe('system')
    expect(localStorage.getItem('theme_accent')).toBe('blue')
    expect(wrapper.get('[data-testid="settings-lang-en-US"]').attributes('aria-checked')).toBe('true')
    expect(wrapper.get('[data-testid="pref-dashboard.trafficView"] [data-value="rules"]').attributes('aria-checked')).toBe('true')
    wrapper.unmount()
  })

  it('renders SettingsAlerts channels with Vault redaction, test send, and delivery history', async () => {
    alertsApi.fetchAlertChannels.mockResolvedValue([
      {
        id: 'alch_1',
        name: 'Ops Webhook',
        type: 'webhook',
        enabled: true,
        events: ['node.offline', 'cert.renewal_failed'],
        config: { url: 'https://user:secret@hooks.example.com/alerts?token=secret', method: 'POST' },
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
    const channel = wrapper.get('[data-testid="alert-channel-card"]')
    expect(wrapper.get('[data-testid="alert-edit-btn"]').attributes('title')).toContain('hooks.example.com')
    expect(channel.html()).not.toContain('/alerts')
    expect(channel.html()).not.toContain('secret')
    expect(wrapper.find('[data-testid="alert-deliveries-section"]').exists()).toBe(false)

    await wrapper.get('[data-testid="alert-channel-menu"] button').trigger('click')
    await wrapper.get('[data-menu-item="test"]').trigger('click')
    await flushPromises()

    expect(alertsApi.testAlertChannel).toHaveBeenCalledWith('alch_1')
    expect(wrapper.find('[data-testid="alert-feedback"]').text()).toContain('测试通知已成功发送')
    await wrapper.get('[data-testid="alerts-view-switcher"] button[data-value="deliveries"]').trigger('click')
    expect(wrapper.findAll('[data-testid="alert-delivery-row"]')).toHaveLength(1)
    expect(wrapper.text()).toContain('节点离线: Edge-1')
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

    const router = createTestRouter()
    await router.push('/settings')
    const wrapper = mount(NotificationsPage, {
      global: {
        plugins: [router],
        stubs: alertsStubs
      }
    })
    await flushPromises()

    expect(wrapper.find('[data-testid="notifications-page"]').exists()).toBe(true)
    expect(wrapper.find('h1').text()).toBe('告警中心')
  })

  it('auto-focuses delivery history view when NotificationsPage opens with ?service_id= query', async () => {
    alertsApi.fetchAlertChannels.mockResolvedValue([
      { id: 'alch_1', name: 'Ops Hook', type: 'webhook', enabled: true, events: [], config: { url: 'https://hooks.example.com' } }
    ])
    alertsApi.fetchAlertDeliveries.mockResolvedValue([])

    const router = createRouter({
      history: createMemoryHistory(),
      routes: [
        { path: '/notifications', name: 'notifications', component: NotificationsPage },
        { path: '/services/:id', name: 'service-detail', component: { template: '<div />' } }
      ]
    })
    await router.push('/notifications?service_id=42')
    await router.isReady()

    const wrapper = mount(NotificationsPage, {
      global: { plugins: [router], stubs: alertsStubs }
    })
    await flushPromises()

    expect(wrapper.find('[data-testid="alert-channels-section"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="alert-deliveries-section"]').exists()).toBe(true)
    expect(alertsApi.fetchAlertDeliveries).toHaveBeenCalledWith(
      expect.objectContaining({ service_id: '42' })
    )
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

    const toggle = wrapper.get('[data-testid="alert-toggle-switch"] [role="switch"]')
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

    await wrapper.get('[data-testid="channel-type-card"][data-channel-type="telegram"] input').setValue()
    expect(wrapper.get('[data-testid="alert-rules"]').element.open).toBe(false)
    await wrapper.get('[data-testid="alert-rules-toggle"]').trigger('click')
    await wrapper.get('[data-testid="cooldown-preset-btn"][data-cooldown="900"] input').setValue()

    // Switch off "receive all events" to reveal the five themed groups (including MCP)
    await wrapper.get('[data-testid="alert-receive-all-toggle"] [role="switch"]').trigger('click')
    expect(wrapper.findAll('[data-testid="alert-event-group"]')).toHaveLength(5)

    // Toggle off the "traffic" group (which starts fully selected)
    await wrapper.get('[data-testid="alert-event-group-toggle"][data-group="traffic"]').setValue(false)

    // Fill name, chat_id, bot_token
    await wrapper.get('[data-testid="channel-name-input"] input').setValue('TG Alert')
    await wrapper.get('[data-testid="telegram-chat-id-input"] input').setValue('-100123456')
    await wrapper.get('[data-testid="telegram-bot-token-input"] input').setValue('123456:secret-token')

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

  it('never sends an empty custom event selection and restores a partial group across mode switches', async () => {
    alertsApi.fetchAlertChannels.mockResolvedValue([])
    alertsApi.fetchAlertDeliveries.mockResolvedValue([])
    alertsApi.createAlertChannel.mockResolvedValue({ id: 'alch_new' })
    const wrapper = mount(SettingsAlerts, { global: { stubs: alertsStubs } })
    await flushPromises()
    await wrapper.get('[data-testid="alert-create-btn"]').trigger('click')
    await wrapper.get('[data-testid="channel-name-input"] input').setValue('Operations')
    await wrapper.get('[data-testid="webhook-url-input"] input').setValue('https://example.test/alerts')
    await wrapper.get('[data-testid="alert-rules-toggle"]').trigger('click')
    const receiveAll = wrapper.get('[data-testid="alert-receive-all-toggle"] button')
    await receiveAll.trigger('click')
    await wrapper.get('[data-testid="alert-event-group-only"][data-group="node"]').trigger('click')
    const nodes = () => wrapper.get('[data-testid="alert-event-group-toggle"][data-group="node"]')
    await nodes().setValue(false)
    await wrapper.get('[data-testid="alert-rules-toggle"]').trigger('click')
    expect(wrapper.get('[data-testid="alert-rules"]').element.open).toBe(false)
    await wrapper.get('[data-testid="alert-draft-test-btn"]').trigger('click')
    expect(wrapper.get('[data-testid="alert-rules"]').element.open).toBe(true)
    await wrapper.get('form').trigger('submit.prevent')
    expect(wrapper.get('[data-testid="alert-events-error"]').text()).toContain('至少选择')
    expect(alertsApi.createAlertChannel).not.toHaveBeenCalled()
    expect(alertsApi.testAlertChannelDraft).not.toHaveBeenCalled()
    await wrapper.get('input[value="node.offline"]').setValue(true)
    expect(nodes().element.indeterminate).toBe(true)
    await receiveAll.trigger('click')
    await receiveAll.trigger('click')
    expect(nodes().element.indeterminate).toBe(true)
    await wrapper.get('form').trigger('submit.prevent')
    expect(alertsApi.createAlertChannel).toHaveBeenCalledWith(expect.objectContaining({ events: ['node.offline'] }))
    wrapper.unmount()
  })

  it('keeps Telegram draft fields across type changes, discards stale test responses and clears sensitive input on exit', async () => {
    alertsApi.fetchAlertChannels.mockResolvedValue([])
    alertsApi.fetchAlertDeliveries.mockResolvedValue([])
    telegramApi.fetchTelegramBots.mockResolvedValue({ bots: [{ id: 'bot-a', enabled: true, name: 'Ops' }] })
    let finishTest
    alertsApi.testAlertChannelDraft.mockImplementationOnce(() => new Promise((resolve) => { finishTest = resolve }))
    const wrapper = mount(SettingsAlerts, { global: { stubs: alertsStubs } })
    await flushPromises()
    const open = () => wrapper.get('[data-testid="alert-create-btn"]').trigger('click')
    const telegram = () => wrapper.get('[data-channel-type="telegram"] input').setValue()
    const token = () => wrapper.get('[data-testid="telegram-bot-token-input"] input')
    await open()
    await telegram()
    await wrapper.get('[data-testid="telegram-source-standalone"]').trigger('click')
    await wrapper.get('[data-testid="channel-name-input"] input').setValue('New channel')
    await wrapper.get('[data-testid="telegram-chat-id-input"] input').setValue('-1001')
    await token().setValue('test-value')
    await wrapper.get('[data-channel-type="smtp"] input').setValue()
    await telegram()
    expect(token().element.value).toBe('test-value')
    const send = wrapper.get('[data-testid="alert-draft-test-btn"]')
    await send.trigger('click')
    await send.trigger('click')
    expect(alertsApi.testAlertChannelDraft).toHaveBeenCalledTimes(1)
    await token().setValue('edited-value')
    finishTest({ status: 'sent' })
    await flushPromises()
    expect(wrapper.find('[data-testid="alert-draft-test-result"]').exists()).toBe(false)
    const cancel = wrapper.get('[data-testid="alert-cancel-btn"]')
    await cancel.trigger('click')
    await wrapper.get('[data-test="alert-unsaved-confirm"] [data-test="confirm-dialog-cancel"]').trigger('click')
    expect(token().element.value).toBe('edited-value')
    await cancel.trigger('click')
    await wrapper.get('[data-test="alert-unsaved-confirm"] [data-test="confirm-dialog-confirm"]').trigger('click')
    await open()
    await telegram()
    await wrapper.get('[data-testid="telegram-source-standalone"]').trigger('click')
    expect(token().element.value).toBe('')
    wrapper.unmount()
  })

  it('keeps failed mute lookups distinct from an inactive mute and scopes history to the selected channel', async () => {
    let resolveOld
    alertsApi.fetchAlertMute.mockRejectedValueOnce(new Error('Network error'))
    alertsApi.fetchAlertChannels.mockResolvedValue([
      { id: 'hook', name: 'Ops', type: 'webhook', config: { url: 'https://hooks.example.org/path' }, events: [] }
    ])
    alertsApi.fetchAlertDeliveries.mockImplementationOnce(() => new Promise((resolve) => { resolveOld = resolve }))
      .mockResolvedValueOnce([{ id: 3, channel_id: 'hook', title: 'Relevant delivery', status: 'sent' }])
    const wrapper = mount(SettingsAlerts, { global: { stubs: alertsStubs } })
    await flushPromises()
    expect(wrapper.get('[data-testid="alert-mute-btn"]').attributes('disabled')).toBeDefined()
    await wrapper.get('[data-testid="alerts-mute-error"] button').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="alert-mute-btn"]').attributes('disabled')).toBeUndefined()
    await wrapper.get('[data-testid="alert-channel-health"]').trigger('click')
    await flushPromises()
    expect(alertsApi.fetchAlertDeliveries).toHaveBeenLastCalledWith(expect.objectContaining({ channel_id: 'hook' }))
    resolveOld([{ id: 1, channel_id: 'other', title: 'Previous delivery', status: 'sent' }])
    await flushPromises()
    expect(wrapper.find('[data-testid="alert-channels-section"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="alert-delivery-row"]').text()).toContain('Relevant delivery')
    wrapper.unmount()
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
    await wrapper.get('[data-testid="alerts-view-switcher"] button[data-value="deliveries"]').trigger('click')
    await wrapper.get('[data-testid="delivery-status-filter"] button[data-value="failed"]').trigger('click')
    await flushPromises()
    expect(alertsApi.fetchAlertDeliveries).toHaveBeenLastCalledWith(
      expect.objectContaining({ status: 'failed', limit: 50 })
    )

    // Filter by channel & event via BaseSelect update
    await wrapper.get('[data-testid="filter-toolbar-trigger"]').trigger('click')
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
    await wrapper.get('[data-testid="list-more-trigger"]').trigger('click')
    document.querySelector('[data-testid="list-more-item-clear"]').click()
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

    await wrapper.get('[data-testid="channel-name-input"] input').setValue('Primary Webhook')
    await wrapper.get('[data-testid="webhook-url-input"] input').setValue('https://hooks.example.com/alerts')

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
    await wrapper.get('[data-testid="alerts-view-switcher"] button[data-value="deliveries"]').trigger('click')
    await wrapper.get('[data-testid="filter-toolbar-trigger"]').trigger('click')
    const channelSelect = wrapper.findComponent('[data-testid="delivery-channel-filter"]')
    channelSelect.vm.$emit('update:modelValue', 'alch_del')
    await flushPromises()
    expect(alertsApi.fetchAlertDeliveries).toHaveBeenLastCalledWith(
      expect.objectContaining({ channel_id: 'alch_del', limit: 50 })
    )

    const deliveryCallsBeforeDelete = alertsApi.fetchAlertDeliveries.mock.calls.length

    // Delete that channel
    await wrapper.get('[data-testid="alerts-view-switcher"] button[data-value="channels"]').trigger('click')
    await wrapper.get('[data-testid="alert-channel-menu"] button').trigger('click')
    await wrapper.get('[data-menu-item="delete"]').trigger('click')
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
    expect(wrapper.text()).toContain('Preferences')
    expect(wrapper.text()).toContain('Data & Backup')
    expect(wrapper.text()).toContain('Integrations')
    expect(wrapper.text()).toContain('System')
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

  it('supports global temporary mute modal, validation, active mute banner, and one-click unmute', async () => {
    alertsApi.fetchAlertChannels.mockResolvedValue([])
    alertsApi.fetchAlertDeliveries.mockResolvedValue([])
    const futureIso = new Date(Date.now() + 3600 * 1000).toISOString()
    alertsApi.updateAlertMute.mockResolvedValue({
      active: true,
      muted_until: futureIso,
      reason: '节点维护升级',
      remaining_seconds: 3600,
      updated_at: new Date().toISOString()
    })
    alertsApi.clearAlertMute.mockResolvedValue({
      active: false,
      muted_until: '',
      reason: '',
      remaining_seconds: 0,
      updated_at: ''
    })

    const wrapper = mount(SettingsAlerts, { global: { stubs: alertsStubs } })
    await flushPromises()

    expect(wrapper.find('[data-testid="alert-mute-banner"]').exists()).toBe(false)
    await wrapper.get('[data-testid="alert-mute-btn"]').trigger('click')
    await flushPromises()

    // Negative test: custom past timestamp is rejected client-side
    await wrapper.get('[data-testid="mute-preset-btn"][data-duration="custom"]').trigger('click')
    await wrapper.get('[data-testid="mute-custom-until-input"]').setValue('2020-01-01T00:00')
    await wrapper.get('[data-testid="mute-confirm-btn"]').trigger('click')
    expect(alertsApi.updateAlertMute).not.toHaveBeenCalled()
    expect(wrapper.get('[data-testid="mute-error"]').text()).toContain('晚于当前时间')

    // Positive test: select 1h preset + reason
    await wrapper.get('[data-testid="mute-preset-btn"][data-duration="3600"]').trigger('click')
    await wrapper.get('[data-testid="mute-reason-input"] input').setValue('节点维护升级')
    await wrapper.get('[data-testid="mute-confirm-btn"]').trigger('click')
    await flushPromises()

    expect(alertsApi.updateAlertMute).toHaveBeenCalledWith({
      duration_seconds: 3600,
      reason: '节点维护升级'
    })
    const banner = wrapper.get('[data-testid="alert-mute-banner"]')
    expect(banner.text()).toContain('节点维护升级')

    // An update that only changes the note must preserve the server's precise deadline.
    await wrapper.get('[data-testid="alert-mute-btn"]').trigger('click')
    await flushPromises()
    await wrapper.get('[data-testid="mute-reason-input"] input').setValue('维护延续')
    await wrapper.get('[data-testid="mute-confirm-btn"]').trigger('click')
    await flushPromises()
    expect(alertsApi.updateAlertMute).toHaveBeenLastCalledWith({ muted_until: futureIso, reason: '维护延续' })

    // Unmute
    await wrapper.get('[data-testid="alert-unmute-btn"]').trigger('click')
    await flushPromises()
    expect(alertsApi.clearAlertMute).toHaveBeenCalledTimes(1)
    expect(wrapper.find('[data-testid="alert-mute-banner"]').exists()).toBe(false)
  })

  it('supports empty-state scenario starters, focus view switcher, per-channel health, and channel cloning without leaking secrets', async () => {
    alertsApi.fetchAlertChannels.mockResolvedValue([])
    alertsApi.fetchAlertDeliveries.mockResolvedValue([])

    const emptyWrapper = mount(SettingsAlerts, { global: { stubs: alertsStubs } })
    await flushPromises()

    const starters = emptyWrapper.findAll('[data-testid="alert-empty-starter"]')
    expect(starters).toHaveLength(4)
    await emptyWrapper.get('[data-testid="alert-empty-starter"][data-channel-type="bark"]').trigger('click')
    await flushPromises()
    expect(emptyWrapper.find('[data-testid="bark-device-key-input"]').exists()).toBe(true)
    emptyWrapper.unmount()

    alertsApi.fetchAlertChannels.mockResolvedValue([
      {
        id: 'alch_fs',
        name: 'Feishu Ops',
        type: 'webhook',
        enabled: true,
        events: ['node.offline'],
        config: {
          preset: 'feishu',
          url: 'https://open.feishu.cn/open-apis/bot/v2/hook/abc',
          method: 'POST',
          headers: { 'X-Team': 'sre' }
        },
        has_secret: true,
        secret_fields: ['secret'],
        cooldown_seconds: 300,
        last_delivery: {
          id: 99,
          status: 'failed',
          event_type: 'node.offline',
          title: 'Node down',
          error_message: 'HTTP 500',
          created_at: '2026-12-22T10:00:00Z'
        }
      }
    ])

    const wrapper = mount(SettingsAlerts, { global: { stubs: alertsStubs } })
    await flushPromises()

    expect(wrapper.get('[data-testid="alert-edit-btn"]').attributes('title')).toContain('飞书')
    // A failed delivery names itself and leads to the reason without a menu.
    expect(wrapper.get('[data-testid="alert-channel-health"]').text()).toContain('失败')
    expect(wrapper.get('[data-testid="alert-channel-health"]').text()).toContain('查看原因')

    // Focus view switcher toggles sections
    await wrapper.get('[data-testid="alerts-view-switcher"] button[data-value="deliveries"]').trigger('click')
    expect(wrapper.find('[data-testid="alert-channels-section"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="alert-deliveries-section"]').exists()).toBe(true)

    await wrapper.get('[data-testid="alerts-view-switcher"] button[data-value="channels"]').trigger('click')
    expect(wrapper.find('[data-testid="alert-channels-section"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="alert-deliveries-section"]').exists()).toBe(false)

    // Clone opens create drawer with copied non-secret fields and no Vault badges
    await wrapper.get('[data-testid="alert-channel-menu"] button').trigger('click')
    await wrapper.get('[data-menu-item="clone"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="channel-type-locked"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="channel-name-input"] input').element.value).toBe('Feishu Ops (副本)')
    expect(wrapper.get('[data-testid="webhook-url-input"] input').element.value).toBe('https://open.feishu.cn/open-apis/bot/v2/hook/abc')
    expect(wrapper.find('[data-testid="alert-clear-secret-btn"]').exists()).toBe(false)
  })

  it('supports webhook 7 presets, custom header editor validation, clear_secrets, and pre-save draft testing', async () => {
    alertsApi.fetchAlertChannels.mockResolvedValue([
      {
        id: 'alch_wh',
        name: 'Ops Hook',
        type: 'webhook',
        enabled: true,
        events: [],
        config: {
          preset: 'generic',
          url: 'https://hooks.example.com/alerts',
          method: 'POST',
          headers: { 'X-Env': 'prod' }
        },
        has_secret: true,
        secret_fields: ['secret', 'bearer_token'],
        cooldown_seconds: 300
      }
    ])
    alertsApi.fetchAlertDeliveries.mockResolvedValue([])
    alertsApi.testAlertChannelDraft.mockResolvedValue({
      id: 0,
      status: 'sent',
      event_type: 'alert.test',
      title: 'Test'
    })
    alertsApi.updateAlertChannel.mockResolvedValue({
      id: 'alch_wh',
      name: 'Ops Hook',
      type: 'webhook',
      enabled: true
    })

    const wrapper = mount(SettingsAlerts, { global: { stubs: alertsStubs } })
    await flushPromises()

    await wrapper.get('[data-testid="alert-edit-btn"]').trigger('click')
    await flushPromises()

    // All 7 webhook presets rendered
    expect(wrapper.findAll('[data-testid="webhook-preset-card"]')).toHaveLength(7)
    await wrapper.get('[data-testid="webhook-preset-card"][data-preset="dingtalk"] input').setValue()
    const presetHint = wrapper.get('[data-testid="webhook-preset-hint"]')
    expect(presetHint.text()).toContain('钉钉')
    expect(presetHint.element.style.display).toBe('none')
    await wrapper.get('[data-testid="webhook-preset-card"][data-preset="dingtalk"] input').trigger('focusin')
    expect(presetHint.element.style.display).toBe('')

    // Add forbidden Authorization header -> blocked with validation error
    await wrapper.get('[data-testid="webhook-header-add-btn"]').trigger('click')
    const keyInputs = wrapper.findAll('[data-testid="webhook-header-key-input"] input')
    const valInputs = wrapper.findAll('[data-testid="webhook-header-value-input"] input')
    await keyInputs[1].setValue('Authorization')
    await valInputs[1].setValue('Bearer leaked')
    expect(wrapper.get('[data-testid="webhook-headers-error"]').text()).toContain('Authorization')
    await wrapper.get('[data-testid="alert-draft-test-btn"]').trigger('click')
    expect(alertsApi.testAlertChannelDraft).not.toHaveBeenCalled()

    // Fix custom header to valid X-Region
    await keyInputs[1].setValue('X-Region')
    await valInputs[1].setValue('hk-1')
    expect(wrapper.find('[data-testid="webhook-headers-error"]').exists()).toBe(false)

    // Mark stored signing secret for explicit clearing
    await wrapper.get('[data-testid="alert-clear-secret-btn"][data-secret-field="secret"]').trigger('click')

    // Run pre-save draft test without modifying saved channel
    await wrapper.get('[data-testid="alert-draft-test-btn"]').trigger('click')
    await flushPromises()

    expect(alertsApi.testAlertChannelDraft).toHaveBeenCalledWith(
      expect.objectContaining({
        channel_id: 'alch_wh',
        clear_secrets: ['secret'],
        config: expect.objectContaining({
          preset: 'dingtalk',
          headers: { 'X-Env': 'prod', 'X-Region': 'hk-1' }
        })
      })
    )
    expect(alertsApi.updateAlertChannel).not.toHaveBeenCalled()
    expect(wrapper.get('[data-testid="alert-draft-test-result"]').text()).toContain('测试发送成功')

    // Save channel persists clear_secrets & preset
    await wrapper.get('[data-testid="alert-submit-btn"]').trigger('click')
    await flushPromises()
    expect(alertsApi.updateAlertChannel).toHaveBeenCalledWith(
      'alch_wh',
      expect.objectContaining({
        clear_secrets: ['secret'],
        config: expect.objectContaining({
          preset: 'dingtalk',
          headers: { 'X-Env': 'prod', 'X-Region': 'hk-1' }
        })
      })
    )
  })

  it('supports delivery search, time range, suppressed filter, pagination, failed retry, edit-channel jump, and MCP shortcut', async () => {
    vi.useFakeTimers()
    try {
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
      const pagedDeliveries = [
        {
          id: 501,
          channel_id: 'alch_1',
          channel_name: 'Ops Webhook',
          channel_type: 'webhook',
          event_type: 'node.offline',
          severity: 'critical',
          title: 'Node Offline: edge-01',
          summary: 'Heartbeat missed',
          status: 'failed',
          attempts: 2,
          error_message: 'HTTP 503',
          created_at: '2026-12-22T12:00:00Z'
        },
        {
          id: 502,
          channel_id: 'alch_1',
          channel_name: 'Ops Webhook',
          channel_type: 'webhook',
          event_type: 'node.offline',
          severity: 'warning',
          title: 'Muted Alert: edge-02',
          summary: 'Maintenance window',
          status: 'suppressed',
          attempts: 0,
          created_at: '2026-12-22T11:30:00Z'
        }
      ]
      Object.defineProperty(pagedDeliveries, '__pageMeta', {
        value: { total: 80, page: 1, page_size: 50, has_more: true },
        enumerable: false
      })
      alertsApi.fetchAlertDeliveries.mockResolvedValue(pagedDeliveries)
      alertsApi.retryAlertDelivery.mockResolvedValue({
        id: 503,
        channel_id: 'alch_1',
        channel_name: 'Ops Webhook',
        channel_type: 'webhook',
        event_type: 'node.offline',
        title: 'Node Offline: edge-01',
        status: 'sent',
        attempts: 1,
        created_at: '2026-12-22T12:05:00Z'
      })

      const wrapper = mount(SettingsAlerts, { global: { stubs: alertsStubs } })
      await flushPromises()

      // Pagination rendered
      await wrapper.get('[data-testid="alerts-view-switcher"] button[data-value="deliveries"]').trigger('click')
      expect(wrapper.get('[data-testid="delivery-pagination"]').text()).toContain('80')
      await wrapper.get('[data-testid="delivery-next-page"]').trigger('click')
      await flushPromises()
      expect(alertsApi.fetchAlertDeliveries).toHaveBeenLastCalledWith(
        expect.objectContaining({ page: 2, limit: 50 })
      )

      // Search with debounce
      const searchInput = wrapper.get('[data-testid="filter-toolbar-search"]')
      await searchInput.setValue('edge-01')
      vi.advanceTimersByTime(300)
      await flushPromises()
      expect(alertsApi.fetchAlertDeliveries).toHaveBeenLastCalledWith(
        expect.objectContaining({ q: 'edge-01' })
      )

      // Time range segment sends `from` ISO timestamp
      await wrapper.get('[data-testid="filter-toolbar-trigger"]').trigger('click')
      wrapper.findComponent('[data-testid="delivery-time-filter"]').vm.$emit('update:modelValue', '24h')
      await flushPromises()
      expect(alertsApi.fetchAlertDeliveries).toHaveBeenLastCalledWith(
        expect.objectContaining({
          q: 'edge-01',
          from: expect.stringMatching(/^\d{4}-\d{2}-\d{2}T/)
        })
      )

      // Suppressed status filter
      await wrapper.get('[data-testid="delivery-status-filter"] button[data-value="suppressed"]').trigger('click')
      await flushPromises()
      expect(alertsApi.fetchAlertDeliveries).toHaveBeenLastCalledWith(
        expect.objectContaining({ status: 'suppressed' })
      )

      // Inline retry failed delivery
      await wrapper.get('[data-testid="delivery-retry-btn"]').trigger('click')
      await flushPromises()
      expect(alertsApi.retryAlertDelivery).toHaveBeenCalledWith(501)
      expect(wrapper.find('[data-testid="delivery-detail-drawer"]').exists()).toBe(false)
      expect(wrapper.get('[data-testid="alert-feedback"]').text()).toContain('Ops Webhook')

      // Detail drawer has MCP shortcut & Edit Channel jump
      await wrapper.get('[data-testid="alert-delivery-row"]').trigger('click')
      await flushPromises()
      const detail = wrapper.get('[data-testid="delivery-detail-drawer"]')
      expect(detail.find('[data-testid="delivery-open-mcp-link"]').exists()).toBe(true)
      expect(detail.get('[data-testid="delivery-open-mcp-link"]').attributes('href')).toBe('/settings?tab=mcp')

      await detail.get('[data-testid="delivery-edit-channel-btn"]').trigger('click')
      await flushPromises()
      expect(wrapper.find('[data-testid="alert-channel-drawer"]').exists()).toBe(true)
      expect(wrapper.find('[data-testid="channel-type-locked"]').exists()).toBe(true)
    } finally {
      vi.useRealTimers()
    }
  })

  it('renders redesigned SettingsAlerts (mute banner, preset drawer, mute modal, detail drawer) in en-US with zero leaked Chinese', async () => {
    setLocale('en-US', { persist: false })
    alertsApi.fetchAlertMute.mockResolvedValue({
      active: true,
      muted_until: new Date(Date.now() + 3600 * 1000).toISOString(),
      reason: 'Kernel upgrade',
      remaining_seconds: 3600,
      updated_at: new Date().toISOString()
    })
    alertsApi.fetchAlertChannels.mockResolvedValue([
      {
        id: 'alch_en',
        name: 'Ops Discord',
        type: 'webhook',
        enabled: true,
        events: ['node.offline'],
        config: {
          preset: 'discord',
          url: 'https://discord.com/api/webhooks/1/2',
          method: 'POST',
          headers: { 'X-Env': 'prod' }
        },
        has_secret: true,
        secret_fields: ['secret'],
        cooldown_seconds: 300,
        last_delivery: {
          id: 1,
          status: 'sent',
          event_type: 'node.offline',
          title: 'Node Offline',
          created_at: '2026-12-22T10:00:00Z'
        }
      }
    ])
    alertsApi.fetchAlertDeliveries.mockResolvedValue([
      {
        id: 2,
        channel_id: 'alch_en',
        channel_name: 'Ops Discord',
        channel_type: 'webhook',
        event_type: 'node.offline',
        severity: 'critical',
        title: 'Node Offline: edge-us',
        summary: 'Heartbeat missed',
        status: 'failed',
        attempts: 2,
        error_message: 'HTTP 502 Bad Gateway',
        created_at: '2026-12-22T10:05:00Z'
      }
    ])

    const wrapper = mount(SettingsAlerts, { global: { stubs: alertsStubs } })
    await flushPromises()

    expect(wrapper.find('[data-testid="alert-mute-banner"]').exists()).toBe(true)
    expect(collectLeakedChinese(wrapper.element)).toEqual([])

    await wrapper.get('[data-testid="alert-mute-btn"]').trigger('click')
    await flushPromises()
    expect(collectLeakedChinese(wrapper.element)).toEqual([])

    await wrapper.get('[data-testid="alert-edit-btn"]').trigger('click')
    await flushPromises()
    expect(collectLeakedChinese(wrapper.element)).toEqual([])

    await wrapper.get('[data-testid="alert-cancel-btn"]').trigger('click')
    await wrapper.get('[data-testid="alerts-view-switcher"] button[data-value="deliveries"]').trigger('click')
    await wrapper.get('[data-testid="alert-delivery-row"]').trigger('click')
    await flushPromises()
    expect(collectLeakedChinese(wrapper.element)).toEqual([])
  })

  it('renders BaseField labels without duplicated required/optional markers across all channel types and mute modal in zh-CN and en-US', async () => {
    for (const loc of ['zh-CN', 'en-US']) {
      setLocale(loc, { persist: false })
      alertsApi.fetchAlertChannels.mockResolvedValue([
        {
          id: 'alch_edit',
          name: 'Existing Hook',
          type: 'webhook',
          enabled: true,
          events: [],
          config: { preset: 'generic', url: 'https://hooks.example.com/alerts', method: 'POST' },
          has_secret: true,
          secret_fields: ['secret'],
          cooldown_seconds: 300
        }
      ])
      alertsApi.fetchAlertDeliveries.mockResolvedValue([])

      const wrapper = mount(SettingsAlerts, { global: { stubs: alertsStubs } })
      await flushPromises()

      // Check mute modal labels
      await wrapper.get('[data-testid="alert-mute-btn"]').trigger('click')
      await flushPromises()
      const muteLabels = wrapper.findAll('.base-field__label').map((el) => el.text().replace(/\s+/g, ' ').trim())
      for (const text of muteLabels) {
        expect(text).not.toMatch(/\*\s*\*/)
        expect(text).not.toMatch(/（可选）.*可选/)
        expect(text).not.toMatch(/\(optional\).*Optional/i)
      }

      // Check create drawer across all 4 channel types
      await wrapper.get('[data-testid="alert-create-btn"]').trigger('click')
      await flushPromises()
      for (const chType of ['webhook', 'telegram', 'smtp', 'bark']) {
        await wrapper.get(`[data-testid="channel-type-card"][data-channel-type="${chType}"] input`).setValue()
        await flushPromises()
        const sectionHeading = wrapper.get('.alert-drawer-section__title').text().trim()
        expect(sectionHeading).not.toContain('*')
        const fieldLabels = wrapper.findAll('[data-testid="alert-channel-drawer"] .base-field__label')
          .map((el) => el.text().replace(/\s+/g, ' ').trim())
        expect(fieldLabels.length).toBeGreaterThan(0)
        for (const text of fieldLabels) {
          expect(text).not.toMatch(/\*\s*\*/)
          expect(text).not.toMatch(/\*.*\*$/)
          expect(text).not.toMatch(/（可选）.*可选/)
          expect(text).not.toMatch(/\(optional\).*Optional/i)
        }
      }

      // Check locked edit mode heading has no trailing '*'
      await wrapper.get('[data-testid="alert-edit-btn"]').trigger('click')
      await flushPromises()
      expect(wrapper.find('[data-testid="channel-type-locked"]').exists()).toBe(true)
      expect(wrapper.get('.alert-drawer-section__title').text().trim()).not.toContain('*')

      wrapper.unmount()
    }
  })

  it('shows rule templates and channel setup for first use, preserving explicit history and service links', async () => {
    alertsApi.fetchAlertRules.mockResolvedValue([])
    alertsApi.fetchAlertChannels.mockResolvedValue([])
    alertsApi.fetchAlertDeliveries.mockResolvedValue([])
    const wrapper = mount(SettingsAlerts, { props: { embedded: false }, global: { stubs: alertsStubs } })
    await flushPromises()
    expect(wrapper.findAll('[data-testid="rule-empty-template"]')).toHaveLength(5)
    expect(wrapper.find('[data-testid="rules-no-channel-callout"]').exists()).toBe(true)
    await wrapper.get('[data-testid="alerts-view-switcher"] button[data-value="channels"]').trigger('click')
    expect(wrapper.get('[data-testid="alert-empty-starter"]').exists()).toBe(true)
    await wrapper.get('[data-testid="alerts-view-switcher"] button[data-value="deliveries"]').trigger('click')
    expect(wrapper.find('[data-testid="deliveries-empty"]').exists()).toBe(true)
    await wrapper.setProps({ initialView: 'channels' })
    await wrapper.setProps({ initialView: '', initialServiceId: '42' })
    await flushPromises()
    expect(wrapper.find('[data-testid="alert-deliveries-section"]').exists()).toBe(true)
    expect(alertsApi.fetchAlertDeliveries).toHaveBeenLastCalledWith(expect.objectContaining({ service_id: '42' }))
    expect(alertsApi.fetchAlertDeliveries).toHaveBeenCalledTimes(2)
  })

  it('recovers channel errors and supports back, forward and legacy links without reloading history on tab changes', async () => {
    alertsApi.fetchAlertChannels
      .mockRejectedValueOnce(new Error('channels backend timeout'))
      .mockResolvedValue([
        {
          id: 'alch_1',
          name: 'Ops Hook',
          type: 'webhook',
          enabled: true,
          events: [],
          config: { url: 'https://hooks.example.com/alerts', method: 'POST' },
          cooldown_seconds: 300
        }
      ])
    alertsApi.fetchAlertDeliveries.mockResolvedValue([])

    const router = createRouter({
      history: createMemoryHistory(),
      routes: [
        { path: '/notifications', name: 'notifications', component: NotificationsPage },
        { path: '/services/:id', name: 'service-detail', component: { template: '<div />' } }
      ]
    })
    await router.push('/notifications?service_id=42')
    await router.isReady()

    const wrapper = mount(NotificationsPage, {
      global: { plugins: [router], stubs: alertsStubs }
    })
    await flushPromises()

    // Focused on deliveries, but view switcher and channel error state are both accessible
    expect(wrapper.find('[data-testid="alerts-view-switcher"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="alerts-error"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="alerts-error"]').text()).toContain('channels backend timeout')

    // Retrying recovers the channel catalog for delivery filtering
    await wrapper.get('[data-testid="alerts-error"] button').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="alerts-error"]').exists()).toBe(false)
    expect(alertsApi.fetchAlertChannels).toHaveBeenCalledTimes(2)

    expect(wrapper.findAll('[data-testid="alerts-view-switcher"] button')).toHaveLength(3)
    await wrapper.get('[data-testid="alerts-view-switcher"] button[data-value="channels"]').trigger('click')
    await flushPromises()
    expect(router.currentRoute.value.query.view).toBe('channels')
    expect(wrapper.find('[data-testid="alert-channels-section"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="alert-deliveries-section"]').exists()).toBe(false)

    router.back()
    await flushPromises()
    expect(router.currentRoute.value.query).toEqual({ service_id: '42' })
    expect(wrapper.find('[data-testid="alert-channels-section"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="alert-deliveries-section"]').exists()).toBe(true)

    router.forward()
    await flushPromises()
    expect(wrapper.find('[data-testid="alert-channels-section"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="alert-deliveries-section"]').exists()).toBe(false)
    expect(alertsApi.fetchAlertDeliveries).toHaveBeenCalledTimes(1)

    await router.push('/notifications?view=all')
    await flushPromises()
    expect(wrapper.find('[data-testid="alert-rules-section"]').exists()).toBe(true)
    await router.push('/notifications')
    await flushPromises()
    expect(wrapper.find('[data-testid="alert-channels-section"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="alert-rules-section"]').exists()).toBe(true)
    expect(alertsApi.fetchAlertDeliveries).toHaveBeenCalledTimes(2)
  })

  it('cancels pending search debounce on filter change and ignores stale out-of-order delivery responses', async () => {
    vi.useFakeTimers()
    try {
      alertsApi.fetchAlertChannels.mockResolvedValue([])
      alertsApi.fetchAlertDeliveries.mockResolvedValueOnce([])

      const wrapper = mount(SettingsAlerts, { props: { initialView: 'deliveries' }, global: { stubs: alertsStubs } })
      await flushPromises()
      expect(alertsApi.fetchAlertDeliveries).toHaveBeenCalledTimes(1)

      let resolveSlowFailed
      let resolveFastSent
      alertsApi.fetchAlertDeliveries
        .mockImplementationOnce(() => new Promise((resolve) => { resolveSlowFailed = resolve }))
        .mockImplementationOnce(() => new Promise((resolve) => { resolveFastSent = resolve }))

      // Type in search (schedules 250ms debounce), then immediately switch status to failed
      const searchInput = wrapper.get('[data-testid="filter-toolbar-search"]')
      await searchInput.setValue('edge-01')
      await wrapper.get('[data-testid="delivery-status-filter"] button[data-value="failed"]').trigger('click')
      await flushPromises()

      // Debounce timer was cancelled, so advancing past 250ms must NOT trigger a redundant call
      vi.advanceTimersByTime(300)
      await flushPromises()
      expect(alertsApi.fetchAlertDeliveries).toHaveBeenCalledTimes(2)
      expect(alertsApi.fetchAlertDeliveries).toHaveBeenLastCalledWith(
        expect.objectContaining({ q: 'edge-01', status: 'failed' })
      )

      // Trigger a newer request (status=sent) while the earlier failed request is still in flight
      await wrapper.get('[data-testid="delivery-status-filter"] button[data-value="sent"]').trigger('click')
      expect(alertsApi.fetchAlertDeliveries).toHaveBeenCalledTimes(3)

      // Newer request resolves first
      const newerList = [
        {
          id: 902,
          channel_id: 'alch_1',
          channel_name: 'Ops Hook',
          channel_type: 'webhook',
          event_type: 'node.recovered',
          title: 'Fresh Sent Result',
          status: 'sent',
          attempts: 1,
          created_at: '2026-12-22T14:00:00Z'
        }
      ]
      Object.defineProperty(newerList, '__pageMeta', {
        value: { total: 1, page: 1, page_size: 50, has_more: false },
        enumerable: false
      })
      resolveFastSent(newerList)
      await flushPromises()
      expect(wrapper.text()).toContain('Fresh Sent Result')

      // Stale older request resolves later -> must be ignored
      const staleList = [
        {
          id: 901,
          channel_id: 'alch_1',
          channel_name: 'Ops Hook',
          channel_type: 'webhook',
          event_type: 'node.offline',
          title: 'Stale Failed Result',
          status: 'failed',
          attempts: 2,
          created_at: '2026-12-22T13:00:00Z'
        }
      ]
      Object.defineProperty(staleList, '__pageMeta', {
        value: { total: 99, page: 1, page_size: 50, has_more: true },
        enumerable: false
      })
      resolveSlowFailed(staleList)
      await flushPromises()

      expect(wrapper.text()).toContain('Fresh Sent Result')
      expect(wrapper.text()).not.toContain('Stale Failed Result')
      expect(wrapper.find('[data-testid="delivery-pagination"]').exists()).toBe(false)
    } finally {
      vi.useRealTimers()
    }
  })

  it('renders statically-scannable Phosphor icons for all channel types, empty starters, and webhook presets', async () => {
    alertsApi.fetchAlertChannels.mockResolvedValueOnce([
      {
        id: 'ch_wh',
        name: 'Feishu Hook',
        type: 'webhook',
        enabled: true,
        events: [],
        config: { preset: 'feishu', url: 'https://open.feishu.cn/open-apis/bot/v2/hook/demo-long-url' },
        cooldown_seconds: 300
      },
      {
        id: 'ch_tg',
        name: 'Ops TG',
        type: 'telegram',
        enabled: true,
        events: [],
        config: { chat_id: '-100123' },
        cooldown_seconds: 60
      },
      {
        id: 'ch_smtp',
        name: 'Ops SMTP',
        type: 'smtp',
        enabled: true,
        events: [],
        config: { host: 'smtp.example.com', port: 587, to: ['ops@example.com'] },
        cooldown_seconds: 600
      },
      {
        id: 'ch_bark',
        name: 'Ops Bark',
        type: 'bark',
        enabled: true,
        events: [],
        config: { server_url: 'https://api.day.app', group: 'NRE' },
        cooldown_seconds: 0
      }
    ])
    alertsApi.fetchAlertDeliveries.mockResolvedValue([])

    const wrapper = mount(SettingsAlerts, { global: { stubs: alertsStubs } })
    await flushPromises()

    const cardIcons = wrapper
      .findAll('[data-testid="alert-channel-card"] .alert-channel-card__icon span')
      .map((el) => el.attributes('class'))
    expect(cardIcons).toEqual([
      'i-ph-chats-circle',
      'i-ph-paper-plane-tilt',
      'i-ph-envelope-simple',
      'i-ph-bell-ringing'
    ])

    await wrapper.get('[data-testid="alert-create-btn"]').trigger('click')
    await flushPromises()

    const presetIcons = wrapper
      .findAll('[data-testid="webhook-preset-card"] .webhook-preset-card__icon')
      .map((el) => el.classes().find((c) => c.startsWith('i-ph-')))
    expect(presetIcons).toEqual([
      'i-ph-code',
      'i-ph-chats-circle',
      'i-ph-paper-plane-right',
      'i-ph-chat-teardrop-text',
      'i-ph-discord-logo',
      'i-ph-slack-logo',
      'i-ph-bell-simple-ringing'
    ])

    // Empty state starters also render channel icons
    alertsApi.fetchAlertChannels.mockResolvedValueOnce([])
    const emptyWrapper = mount(SettingsAlerts, { global: { stubs: alertsStubs } })
    await flushPromises()
    const starterIcons = emptyWrapper
      .findAll('[data-testid="alert-empty-starter"] .alerts-starter-card__icon span')
      .map((el) => el.attributes('class'))
    expect(starterIcons).toEqual([
      'i-ph-webhooks-logo',
      'i-ph-paper-plane-tilt',
      'i-ph-envelope-simple',
      'i-ph-bell-ringing'
    ])
  })

  it('supports managed Telegram Bot reuse, Forum topic validation, HTML/mute/inline actions, and MCP event group', async () => {
    telegramApi.fetchTelegramBots.mockResolvedValue({
      bots: [
        {
          id: 'tgbot_prod',
          name: 'Ops Primary Bot',
          bot_username: 'nre_prod_bot',
          enabled: true,
          mode: 'polling'
        }
      ],
      overview: { total_bots: 1, running_bots: 1, error_bots: 0, total_bindings: 1, pending_pairings: 0 }
    })
    alertsApi.fetchAlertChannels.mockResolvedValue([
      {
        id: 'alch_tg_managed',
        name: 'Ops Topic Channel',
        type: 'telegram',
        enabled: true,
        events: ['mcp.service_changed', 'mcp.client_revoked'],
        config: {
          bot_id: 'tgbot_prod',
          chat_id: '-100777888',
          message_thread_id: 42,
          parse_mode: 'html',
          disable_notification: false,
          mute_low_severity: true,
          disable_web_page_preview: true,
          inline_actions: true
        },
        has_secret: false,
        secret_fields: [],
        cooldown_seconds: 300
      }
    ])
    alertsApi.fetchAlertDeliveries.mockResolvedValue([])
    alertsApi.createAlertChannel.mockResolvedValue({ id: 'alch_new_tg', name: 'Managed TG', type: 'telegram', enabled: true })

    const wrapper = mount(SettingsAlerts, { global: { stubs: alertsStubs } })
    await flushPromises()

    const destination = wrapper.get('[data-testid="alert-edit-btn"]').attributes('title')
    expect(destination).toContain('Ops Primary Bot')
    expect(destination).toContain('#42')

    // Open create drawer and pick telegram -> defaults to managed bot mode when managed bots exist
    await wrapper.get('[data-testid="alert-create-btn"]').trigger('click')
    await flushPromises()
    await wrapper.get('[data-testid="channel-type-card"][data-channel-type="telegram"] input').setValue()
    await flushPromises()

    expect(wrapper.find('[data-testid="telegram-managed-bot-select"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="telegram-manage-bots-link"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="telegram-bot-token-input"]').exists()).toBe(false)

    // Fill name, chat_id, invalid topic id -> rejected
    await wrapper.get('[data-testid="channel-name-input"] input').setValue('Managed TG')
    await wrapper.get('[data-testid="telegram-chat-id-input"] input').setValue('-100999')
    expect(wrapper.get('[data-testid="telegram-options"]').element.open).toBe(false)
    await wrapper.get('[data-testid="telegram-options"] summary').trigger('click')
    await wrapper.get('[data-testid="telegram-thread-id-input"] input').setValue('0')
    await wrapper.get('[data-testid="telegram-options"] summary').trigger('click')
    await wrapper.get('form').trigger('submit.prevent')
    await flushPromises()
    expect(wrapper.get('[data-testid="telegram-options"]').element.open).toBe(true)
    expect(alertsApi.createAlertChannel).not.toHaveBeenCalled()

    // Fix topic id to positive integer 88, enable inline actions & mute_low_severity, switch to plain
    await wrapper.get('[data-testid="telegram-thread-id-input"] input').setValue('88')
    await wrapper.get('[data-testid="telegram-parse-mode"] button[data-value="plain"]').trigger('click')
    await wrapper.get('[data-testid="telegram-mute-low-severity-switch"] [role="switch"]').trigger('click')
    await wrapper.get('[data-testid="telegram-inline-actions-switch"] [role="switch"]').trigger('click')

    // Subscribe to MCP event group only
    await wrapper.get('[data-testid="alert-rules-toggle"]').trigger('click')
    await wrapper.get('[data-testid="alert-receive-all-toggle"] [role="switch"]').trigger('click')
    expect(wrapper.find('[data-testid="alert-event-group-toggle"][data-group="mcp"]').exists()).toBe(true)

    await wrapper.get('form').trigger('submit.prevent')
    await flushPromises()

    expect(alertsApi.createAlertChannel).toHaveBeenCalledWith(
      expect.objectContaining({
        name: 'Managed TG',
        type: 'telegram',
        config: expect.objectContaining({
          bot_id: 'tgbot_prod',
          chat_id: '-100999',
          message_thread_id: 88,
          parse_mode: 'plain',
          disable_notification: false,
          mute_low_severity: true,
          disable_web_page_preview: true,
          inline_actions: true
        })
      })
    )
    const sentEvents = alertsApi.createAlertChannel.mock.calls[0][0].events
    expect(sentEvents).toContain('mcp.service_changed')
    expect(sentEvents).toContain('mcp.client_revoked')
    expect(sentEvents).toContain('mcp.client_rotated')
    expect('secrets' in alertsApi.createAlertChannel.mock.calls[0][0]).toBe(false)

    // Verify en-US zero leaked Chinese for upgraded Telegram card & drawer (managed + standalone modes)
    wrapper.unmount()
    setLocale('en-US', { persist: false })
    const enWrapper = mount(SettingsAlerts, { global: { stubs: alertsStubs } })
    await flushPromises()
    expect(collectLeakedChinese(enWrapper.element)).toEqual([])
    await enWrapper.get('[data-testid="alert-create-btn"]').trigger('click')
    await flushPromises()
    await enWrapper.get('[data-testid="channel-type-card"][data-channel-type="telegram"] input').setValue()
    await flushPromises()
    expect(collectLeakedChinese(enWrapper.element)).toEqual([])
    await enWrapper.get('[data-testid="telegram-source-standalone"]').trigger('click')
    await flushPromises()
    expect(collectLeakedChinese(enWrapper.element)).toEqual([])
    enWrapper.unmount()
  })

  it('identifies the current settings section and renders zero Chinese leaks in en-US', async () => {
    setLocale('en-US', { persist: false })
    const { wrapper } = await mountSettingsPage('/settings?tab=preferences')
    await flushPromises()
    expect(wrapper.get('.settings-nav [aria-current="page"]').attributes('data-testid')).toBe('settings-nav-preferences')
    expect(collectLeakedChinese(wrapper.element)).toEqual([])
    wrapper.unmount()
  })
})
