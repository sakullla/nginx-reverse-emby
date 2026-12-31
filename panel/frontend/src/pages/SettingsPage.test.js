// @vitest-environment jsdom

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import SettingsAlerts from '../components/settings/SettingsAlerts.vue'
import * as alertsApi from '../api/alerts'
import * as telegramApi from '../api/telegram'
import { setLocale } from '../i18n'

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
})
