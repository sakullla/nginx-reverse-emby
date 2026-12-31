// @vitest-environment jsdom

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import SettingsTelegram from './SettingsTelegram.vue'
import * as telegramApi from '../../api/telegram'
import { setLocale } from '../../i18n'

const permission = vi.hoisted(() => vi.fn())
const fetchResourceGroups = vi.hoisted(() => vi.fn())

vi.mock('../../context/useAccessControl', () => ({
  useAccessControl: () => ({
    actor: { value: { id: 'admin' } },
    can: permission,
    refreshActor: vi.fn()
  })
}))

vi.mock('../../api/access', () => ({
  fetchResourceGroups
}))

vi.mock('../../api/telegram', async (importOriginal) => {
  const actual = await importOriginal()
  return {
    ...actual,
    fetchTelegramBots: vi.fn(),
    createTelegramBot: vi.fn(),
    updateTelegramBot: vi.fn(),
    toggleTelegramBot: vi.fn(),
    deleteTelegramBot: vi.fn(),
    verifyTelegramBotDraft: vi.fn(),
    testTelegramBot: vi.fn(),
    syncTelegramBotCommands: vi.fn(),
    fetchTelegramBindings: vi.fn(),
    createTelegramBinding: vi.fn(),
    updateTelegramBinding: vi.fn(),
    deleteTelegramBinding: vi.fn(),
    fetchTelegramPairingCodes: vi.fn(),
    createTelegramPairingCode: vi.fn(),
    approveTelegramPairingCode: vi.fn(),
    rejectTelegramPairingCode: vi.fn(),
    fetchTelegramAudit: vi.fn()
  }
})

const uiStubs = {
  teleport: true,
  BaseDrawer: {
    props: ['modelValue', 'title', 'subtitle', 'dataTestid'],
    emits: ['update:modelValue'],
    template: '<div v-if="modelValue" :data-testid="dataTestid || undefined"><h3>{{ title }}</h3><p v-if="subtitle">{{ subtitle }}</p><slot /><div class="drawer-footer"><slot name="footer" /></div></div>'
  },
  BaseModal: {
    props: {
      modelValue: { type: Boolean, default: false },
      title: { type: String, default: '' },
      showFooter: { type: Boolean, default: false },
      dataTest: { type: String, default: '' }
    },
    emits: ['update:modelValue'],
    template: '<div v-if="modelValue" :data-test="dataTest || undefined"><h3>{{ title }}</h3><slot /><div v-if="showFooter" class="modal-footer"><slot name="footer" /></div></div>'
  },
  ConfirmDialog: {
    props: ['modelValue', 'title', 'message', 'confirmText', 'loading', 'error', 'dataTest'],
    emits: ['update:modelValue', 'confirm', 'cancel'],
    template: '<div v-if="modelValue" :data-test="dataTest"><p>{{ message }}</p><button type="button" data-test="confirm-dialog-confirm" @click="$emit(\'confirm\')">{{ confirmText }}</button><button type="button" data-test="confirm-dialog-cancel" @click="$emit(\'cancel\')">Cancel</button></div>'
  }
}

const SAMPLE_BOT = {
  id: 'tgbot_1',
  name: 'Ops Main Bot',
  enabled: true,
  mode: 'polling',
  api_base_url: 'https://api.telegram.org',
  webhook_base_url: '',
  proxy_summary: 'socks5://127.0.0.1:1080',
  unauthorized_reply: false,
  has_bot_token: true,
  has_webhook_secret: false,
  has_proxy_url: true,
  secret_fields: ['bot_token', 'proxy_url'],
  bot_user_id: 90001,
  bot_username: 'nre_ops_bot',
  bot_display_name: 'NRE Ops',
  binding_count: 2,
  pending_pairings: 1,
  alert_channel_count: 1,
  runtime: {
    state: 'running',
    last_activity_at: '2026-12-23T10:00:00Z'
  },
  created_at: '2026-12-20T08:00:00Z',
  updated_at: '2026-12-23T10:00:00Z'
}

const SAMPLE_OVERVIEW = {
  total_bots: 1,
  running_bots: 1,
  error_bots: 0,
  total_bindings: 2,
  pending_pairings: 1
}

const REVIEWED_BINDING = {
  id: 'bound', version: 'reviewed-access', chat_id: '-100321', chat_type: 'supergroup',
  chat_title: 'Ops', role: 'operator', allowed_user_ids: ['111'], enabled: true
}

function pairingForReviewedChat() {
  return {
    code: 'REPAIR', status: 'claimed', claimed_chat_id: REVIEWED_BINDING.chat_id, claimed_chat_type: 'supergroup',
    claimed_chat_title: 'Ops', claimed_user_id: '222', expires_at: new Date(Date.now() + 120000).toISOString()
  }
}

const SAMPLE_AUDIT = {
  events: [
    {
      id: 1,
      actor_id: 'telegram:555',
      action: 'telegram.bot.command',
      target_kind: 'telegram_bot',
      target_id: 'tgbot_1',
      result: 'succeeded',
      error_class: '',
      metadata: { command: '/status', chat_type: 'private' },
      created_at: '2026-12-23T10:05:00Z'
    },
    {
      id: 2,
      actor_id: 'telegram:999',
      action: 'telegram.bot.unauthorized',
      target_kind: 'telegram_bot',
      target_id: 'tgbot_1',
      result: 'denied',
      error_class: 'not_whitelisted',
      metadata: { chat_id: '***999' },
      created_at: '2026-12-23T10:06:00Z'
    }
  ],
  total: 2,
  page: 1,
  limit: 20,
  total_pages: 1,
  has_more: false
}

let wrapper

describe('SettingsTelegram', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    setLocale('zh-CN', { persist: false })
    permission.mockReturnValue(true)
    fetchResourceGroups.mockResolvedValue([
      { id: 'default', name: 'Default Group' },
      { id: 'media', name: 'Media Group' }
    ])
    telegramApi.fetchTelegramBots.mockResolvedValue({
      bots: [SAMPLE_BOT],
      overview: SAMPLE_OVERVIEW
    })
    telegramApi.fetchTelegramAudit.mockResolvedValue(SAMPLE_AUDIT)
    telegramApi.fetchTelegramBindings.mockResolvedValue([])
    telegramApi.fetchTelegramPairingCodes.mockResolvedValue([])
  })

  afterEach(() => {
    wrapper?.unmount()
    wrapper = null
    setLocale('zh-CN', { persist: false })
  })

  it('retains a failed draft and discards stale verification after credentials change', async () => {
    let resolveVerification
    telegramApi.verifyTelegramBotDraft.mockReturnValueOnce(new Promise((resolve) => { resolveVerification = resolve }))
      .mockResolvedValue({ ok: true, bot_display_name: 'Verified bot' })
    telegramApi.createTelegramBot.mockRejectedValueOnce(new Error('Save failed'))
    wrapper = mount(SettingsTelegram, { global: { stubs: uiStubs } })
    await flushPromises()
    await wrapper.get('[data-testid="telegram-create-btn"]').trigger('click')
    const token = wrapper.get('[data-testid="telegram-bot-token-input"] input')
    await token.setValue('test-first')
    await wrapper.get('[data-testid="telegram-bot-submit-btn"]').trigger('click')
    await token.setValue('test-second')
    resolveVerification({ ok: true, bot_display_name: 'Stale bot' })
    await flushPromises()
    expect(telegramApi.createTelegramBot).not.toHaveBeenCalled()
    expect(wrapper.text()).not.toContain('Stale bot')
    await token.trigger('keydown.enter')
    await flushPromises()
    expect(wrapper.get('[data-testid="telegram-bot-form-error"]').text()).toContain('Save failed')
    expect(wrapper.get('[data-testid="telegram-bot-name-input"] input').element.value).toBe('Verified bot')
    expect(token.element.value).toBe('test-second')
    expect(wrapper.text()).not.toContain('test-second')
  })

  it('drops a rejected approval even if refreshing fails and never silently approves the replacement binding', async () => {
    const latest = { ...REVIEWED_BINDING, version: 'replacement-access', role: 'readonly' }
    telegramApi.fetchTelegramBindings.mockResolvedValueOnce([REVIEWED_BINDING])
      .mockRejectedValueOnce(new Error('Refresh failed')).mockResolvedValue([latest])
    telegramApi.fetchTelegramPairingCodes.mockResolvedValue([pairingForReviewedChat()])
    telegramApi.approveTelegramPairingCode.mockRejectedValueOnce({ response: { status: 409 } })
    wrapper = mount(SettingsTelegram, { global: { stubs: uiStubs } })
    await flushPromises()
    await wrapper.get('[data-testid="telegram-bot-bindings-btn"]').trigger('click')
    await flushPromises()
    await wrapper.get('[data-testid="telegram-approve-role-operator"]').setValue()
    await wrapper.get('[data-testid="telegram-approve-pairing-btn"]').trigger('click')
    await flushPromises()
    expect(telegramApi.approveTelegramPairingCode.mock.calls[0][2].binding_version).toBe(REVIEWED_BINDING.version)
    expect(wrapper.find('[data-testid="telegram-approve-pairing-btn"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="telegram-binding-edit-btn"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="telegram-bindings-feedback"]').text()).toContain('重新核对')
    await wrapper.get('[data-testid="telegram-bindings-error"] button').trigger('click')
    await flushPromises()
    expect(telegramApi.approveTelegramPairingCode).toHaveBeenCalledTimes(1)
    expect(wrapper.get('[data-testid="telegram-approve-role-readonly"]').element.checked).toBe(true)
    await wrapper.get('[data-testid="telegram-approve-pairing-btn"]').trigger('click')
    await flushPromises()
    expect(telegramApi.approveTelegramPairingCode).toHaveBeenLastCalledWith(SAMPLE_BOT.id, 'REPAIR', {
      chat_title: 'Ops', role: 'readonly', binding_version: latest.version
    })
  })
})
