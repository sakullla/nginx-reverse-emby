// @vitest-environment jsdom

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import SettingsTelegram from './SettingsTelegram.vue'
import * as telegramApi from '../../api/telegram'
import { setLocale } from '../../i18n'
import { collectLeakedChinese } from '../../test/zeroLeak'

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

async function chooseBotAction(view, id) {
  await view.get('[data-testid="telegram-bot-actions"] button').trigger('click')
  await view.get('[data-testid="base-action-menu-item-' + id + '"]').trigger('click')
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

  it('denies non-system.admin actors without invoking telegram management APIs', async () => {
    permission.mockReturnValue(false)
    wrapper = mount(SettingsTelegram, { global: { stubs: uiStubs } })
    await flushPromises()

    expect(wrapper.find('[data-testid="telegram-denied"]').exists()).toBe(true)
    expect(telegramApi.fetchTelegramBots).not.toHaveBeenCalled()
    expect(telegramApi.fetchTelegramAudit).not.toHaveBeenCalled()
  })

  it('verifies a token, suggests the bot name and opens pairing after saving', async () => {
    telegramApi.fetchTelegramBots.mockResolvedValue({
      bots: [],
      overview: { total_bots: 0, running_bots: 0, error_bots: 0, total_bindings: 0, pending_pairings: 0 }
    })
    telegramApi.fetchTelegramAudit.mockResolvedValue({ events: [], total: 0, page: 1, limit: 20, total_pages: 1, has_more: false })
    telegramApi.verifyTelegramBotDraft.mockResolvedValue({
      ok: true,
      bot_user_id: 12345,
      bot_username: 'homelab_bot',
      bot_display_name: 'Homelab Ops',
      latency_ms: 88
    })
    telegramApi.createTelegramBot.mockResolvedValue({
      ...SAMPLE_BOT,
      id: 'tgbot_new',
      name: 'Homelab Bot',
      bot_username: 'homelab_bot'
    })

    wrapper = mount(SettingsTelegram, { global: { stubs: uiStubs } })
    await flushPromises()

    expect(wrapper.find('[data-testid="telegram-bots-empty"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="command-snippet"]').text()).toContain('/newbot')
    await wrapper.get('[data-testid="telegram-empty-create-btn"]').trigger('click')
    await flushPromises()

    await wrapper.get('[data-testid="telegram-bot-token-input"] input').setValue('123456:TEST-TOKEN')

    // Pre-save getMe verify
    await wrapper.get('[data-testid="telegram-bot-verify-btn"]').trigger('click')
    await flushPromises()
    expect(telegramApi.verifyTelegramBotDraft).toHaveBeenCalledWith(
      expect.objectContaining({
        api_base_url: 'https://api.telegram.org',
        secrets: { bot_token: '123456:TEST-TOKEN' }
      })
    )
    expect(wrapper.get('[data-testid="telegram-bot-verify-result"]').text()).toContain('@homelab_bot')

    const name = wrapper.get('[data-testid="telegram-bot-name-input"] input')
    expect(name.element.value).toBe('Homelab Ops')
    await name.setValue('Homelab Bot')
    // Negative test: webhook mode rejects non-HTTPS base URL
    await wrapper.get('[data-testid="telegram-mode-webhook"]').trigger('click')
    await wrapper.get('[data-testid="telegram-webhook-base-input"] input').setValue('http://insecure.local')
    await wrapper.get('[data-testid="telegram-bot-submit-btn"]').trigger('click')
    await flushPromises()
    expect(telegramApi.createTelegramBot).not.toHaveBeenCalled()
    expect(wrapper.get('[data-testid="telegram-bot-form-error"]').text()).toContain('HTTPS')

    // Switch back to Long Polling and submit
    await wrapper.get('[data-testid="telegram-mode-polling"]').trigger('click')
    await wrapper.get('[data-testid="telegram-bot-submit-btn"]').trigger('click')
    await flushPromises()

    expect(telegramApi.createTelegramBot).toHaveBeenCalledWith(
      expect.objectContaining({
        name: 'Homelab Bot',
        mode: 'polling',
        enabled: true,
        secrets: { bot_token: '123456:TEST-TOKEN' }
      })
    )
    expect(wrapper.get('[data-testid="telegram-feedback"]').text()).toContain('Homelab Bot')
    expect(telegramApi.fetchTelegramPairingCodes).toHaveBeenCalledWith('tgbot_new')
    expect(wrapper.find('[data-testid="telegram-bindings-drawer"]').exists()).toBe(true)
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

  it('supports card actions (toggle, test, sync commands, edit without secret echo, clone without secrets) and 409 delete conflict', async () => {
    telegramApi.toggleTelegramBot.mockResolvedValue({ ...SAMPLE_BOT, enabled: false })
    telegramApi.testTelegramBot.mockResolvedValue({
      ok: true,
      bot_username: 'nre_ops_bot',
      latency_ms: 42
    })
    telegramApi.syncTelegramBotCommands.mockResolvedValue(SAMPLE_BOT)
    const conflictErr = new Error('telegram bot tgbot_1 is still referenced by 1 alert channel(s)')
    conflictErr.status = 409
    conflictErr.code = 'telegram_bot_in_use'
    conflictErr.channels = [{ id: 'alch_tg_1', name: 'Ops Alert Group' }]
    telegramApi.deleteTelegramBot
      .mockRejectedValueOnce(conflictErr)
      .mockResolvedValueOnce(undefined)

    wrapper = mount(SettingsTelegram, { global: { stubs: uiStubs } })
    await flushPromises()

    expect(wrapper.findAll('[data-testid="telegram-bot-card"]')).toHaveLength(1)
    expect(wrapper.get('[data-testid="telegram-bot-bindings-btn"]').text()).toContain('1')
    expect(wrapper.find('[data-testid="telegram-bot-connection"]').exists()).toBe(false)
    await wrapper.get('[data-testid="telegram-bot-details"]').trigger('click')
    expect(wrapper.get('[data-testid="telegram-bot-connection"]').text()).toContain('Vault')
    await wrapper.get('[data-testid="telegram-bot-details"]').trigger('click')

    // Toggle
    await wrapper.get('[data-testid="telegram-bot-toggle"] [role="switch"]').trigger('click')
    await flushPromises()
    expect(telegramApi.toggleTelegramBot).toHaveBeenCalledWith('tgbot_1', false)

    // Test
    await chooseBotAction(wrapper, 'test')
    await flushPromises()
    expect(telegramApi.testTelegramBot).toHaveBeenCalledWith('tgbot_1')
    expect(wrapper.get('[data-testid="telegram-feedback"]').text()).toContain('@nre_ops_bot')

    // Sync commands
    await chooseBotAction(wrapper, 'sync')
    await flushPromises()
    expect(telegramApi.syncTelegramBotCommands).toHaveBeenCalledWith('tgbot_1')

    // Edit: Vault badge visible, token input empty (never echoes plaintext)
    await wrapper.get('[data-testid="telegram-bot-edit-btn"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="telegram-drawer-vault-badge"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="telegram-bot-token-input"] input').element.value).toBe('')

    // Clone: copies non-sensitive fields, clears secrets & no Vault badge
    await chooseBotAction(wrapper, 'clone')
    await flushPromises()
    expect(wrapper.find('[data-testid="telegram-drawer-vault-badge"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="telegram-bot-name-input"] input').element.value).toBe('Ops Main Bot (副本)')
    expect(wrapper.get('[data-testid="telegram-bot-token-input"] input').element.value).toBe('')

    // Delete 409 conflict displays affected alert channels and supports force delete
    await chooseBotAction(wrapper, 'delete')
    await flushPromises()
    await wrapper.get('[data-testid="telegram-confirm-delete-btn"]').trigger('click')
    await flushPromises()

    expect(telegramApi.deleteTelegramBot).toHaveBeenCalledWith('tgbot_1', { force: false })
    expect(wrapper.get('[data-testid="telegram-delete-conflict"]').text()).toContain('Ops Alert Group')

    await wrapper.get('[data-testid="telegram-force-delete-btn"]').trigger('click')
    await flushPromises()
    expect(telegramApi.deleteTelegramBot).toHaveBeenLastCalledWith('tgbot_1', { force: true })
    expect(wrapper.get('[data-testid="telegram-feedback"]').text()).toContain('Ops Main Bot')
  })

  it('manages one-click pairing codes, pending claim approval, and manual whitelist bindings', async () => {
    telegramApi.fetchTelegramPairingCodes.mockResolvedValue([
      {
        code: 'PAIR-111',
        bot_id: 'tgbot_1',
        status: 'pending',
        bind_command: '/bind PAIR-111',
        expires_at: new Date(Date.now() + 600000).toISOString()
      },
      {
        code: 'PAIR-222',
        bot_id: 'tgbot_1',
        status: 'claimed',
        bind_command: '/bind PAIR-222',
        claimed_chat_id: '-100888',
        claimed_chat_type: 'supergroup',
        claimed_chat_title: 'SRE On-Call',
        claimed_user_id: '777',
        claimed_username: 'alice',
        expires_at: new Date(Date.now() + 600000).toISOString()
      }
    ])
    telegramApi.fetchTelegramBindings.mockResolvedValue([
      {
        id: 'bind_1',
        bot_id: 'tgbot_1',
        chat_id: '1001',
        chat_type: 'private',
        chat_title: 'Admin DM',
        allowed_user_ids: [],
        role: 'operator',
        resource_groups: ['default'],
        enabled: true
      }
    ])
    telegramApi.createTelegramPairingCode.mockResolvedValue({
      code: 'PAIR-333',
      bind_command: '/bind PAIR-333',
      status: 'pending',
      expires_at: new Date(Date.now() + 600000).toISOString()
    })
    telegramApi.approveTelegramPairingCode.mockResolvedValue({
      binding: { id: 'bind_2', chat_id: '-100888', role: 'operator' },
      pairing_code: { code: 'PAIR-222', status: 'approved' }
    })
    telegramApi.createTelegramBinding.mockResolvedValue({
      id: 'bind_3',
      chat_id: '-100999',
      role: 'readonly'
    })

    wrapper = mount(SettingsTelegram, { global: { stubs: uiStubs } })
    await flushPromises()

    await wrapper.get('[data-testid="telegram-bot-bindings-btn"]').trigger('click')
    await flushPromises()

    expect(wrapper.findAll('[data-testid="telegram-pairing-code-item"]')).toHaveLength(1)
    expect(wrapper.findAll('[data-testid="telegram-claimed-card"]')).toHaveLength(1)
    expect(wrapper.findAll('[data-testid="telegram-binding-row"]')).toHaveLength(1)

    // Generate pairing code
    await wrapper.get('[data-testid="telegram-generate-pairing-btn"]').trigger('click')
    await flushPromises()
    expect(telegramApi.createTelegramPairingCode).toHaveBeenCalledWith('tgbot_1')

    // Select operator role and approve claimed pairing
    expect(fetchResourceGroups).not.toHaveBeenCalled()
    expect(wrapper.get('[data-testid="telegram-approve-role-readonly"]').element.checked).toBe(true)
    await wrapper.get('[data-testid="telegram-approve-role-operator"]').setValue()
    const selected = wrapper.get('[data-testid="telegram-claimed-card"] input[type="checkbox"]')
    expect(selected.element.checked).toBe(true)
    await selected.setValue(false)
    expect(wrapper.get('[data-testid="telegram-approve-pairing-btn"]').attributes('disabled')).toBeDefined()
    await selected.setValue(true)
    const others = wrapper.get('[data-testid="telegram-approve-allowed-users"] input')
    await others.setValue('777, 888')
    await others.trigger('keydown.enter')
    expect(wrapper.findAll('[data-testid="telegram-claimed-card"] input[type="checkbox"]')).toHaveLength(2)
    await wrapper.get('[data-testid="telegram-approve-pairing-btn"]').trigger('click')
    await flushPromises()

    expect(telegramApi.approveTelegramPairingCode).toHaveBeenCalledWith(
      'tgbot_1',
      'PAIR-222',
      expect.objectContaining({
        role: 'operator',
        allowed_user_ids: ['777', '888']
      })
    )

    // Manual add binding fallback
    await wrapper.get('[data-testid="telegram-manual-binding-toggle"]').trigger('click')
    await flushPromises()
    await wrapper.get('[data-testid="telegram-binding-chat-id-input"] input').setValue('-100999')
    await wrapper.get('[data-testid="telegram-binding-title-input"] input').setValue('Readonly Group')
    await wrapper.get('[data-testid="telegram-manual-binding-form"]').trigger('submit.prevent')
    await flushPromises()

    expect(telegramApi.createTelegramBinding).toHaveBeenCalledWith(
      'tgbot_1',
      expect.objectContaining({
        chat_id: '-100999',
        chat_title: 'Readonly Group',
        role: 'readonly'
      })
    )
  })

  it('refreshes a pending code, preserves the draft, then expires it without an approval', async () => {
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval', 'Date'] })
    try {
      const code = { code: 'TEST1111', status: 'pending', expires_at: new Date(Date.now() + 8000).toISOString() }
      telegramApi.fetchTelegramPairingCodes.mockResolvedValueOnce([code]).mockResolvedValue([{
        ...code, status: 'claimed', claimed_chat_type: 'group', claimed_chat_id: '-34', claimed_user_id: '99'
      }])
      wrapper = mount(SettingsTelegram, { global: { stubs: uiStubs } })
      await flushPromises()
      await wrapper.get('[data-testid="telegram-bot-bindings-btn"]').trigger('click')
      await flushPromises()
      expect(wrapper.find('[data-testid="telegram-pairing-code-item"]').exists()).toBe(true)
      await vi.advanceTimersByTimeAsync(3000)
      await wrapper.get('[data-testid="telegram-approve-role-operator"]').setValue()
      await vi.advanceTimersByTimeAsync(3000)
      expect(wrapper.get('[data-testid="telegram-approve-role-operator"]').element.checked).toBe(true)
      await vi.advanceTimersByTimeAsync(3000)
      expect(wrapper.find('[data-testid="telegram-approve-pairing-btn"]').exists()).toBe(false)
      expect(wrapper.text()).toContain('已过期')
      expect(telegramApi.approveTelegramPairingCode).not.toHaveBeenCalled()
    } finally {
      wrapper?.unmount()
      wrapper = null
      vi.useRealTimers()
    }
  })

  it('preserves a custom name but drops a suggestion when replacing the verified bot', async () => {
    telegramApi.verifyTelegramBotDraft.mockResolvedValue({ ok: true, bot_display_name: 'Suggested' })
    wrapper = mount(SettingsTelegram, { global: { stubs: uiStubs } })
    await flushPromises()
    await wrapper.get('[data-testid="telegram-create-btn"]').trigger('click')
    const token = wrapper.get('[data-testid="telegram-bot-token-input"] input')
    const name = wrapper.get('[data-testid="telegram-bot-name-input"] input')
    await token.setValue('first')
    await wrapper.get('[data-testid="telegram-bot-verify-btn"]').trigger('click')
    await flushPromises()
    expect(name.element.value).toBe('Suggested')
    await token.setValue('second')
    expect(name.element.value).toBe('')
    await name.setValue('Team bot')
    await token.setValue('third')
    expect(name.element.value).toBe('Team bot')
    expect(wrapper.find('[data-testid="telegram-bot-verify-result"]').exists()).toBe(false)
  })

  it('discards a stale verification when the drawer is closed and reopened', async () => {
    let finish
    telegramApi.verifyTelegramBotDraft.mockImplementationOnce(() => new Promise(resolve => { finish = resolve }))
    wrapper = mount(SettingsTelegram, { global: { stubs: uiStubs } })
    await flushPromises()
    await wrapper.get('[data-testid="telegram-create-btn"]').trigger('click')
    await wrapper.get('[data-testid="telegram-bot-token-input"] input').setValue('first')
    await wrapper.get('[data-testid="telegram-bot-submit-btn"]').trigger('click')
    await wrapper.get('.drawer-footer button').trigger('click')
    await wrapper.get('[data-testid="telegram-create-btn"]').trigger('click')
    await wrapper.get('[data-testid="telegram-bot-token-input"] input').setValue('second')
    finish({ ok: true, bot_display_name: 'Stale bot' })
    await flushPromises()
    expect(telegramApi.createTelegramBot).not.toHaveBeenCalled()
    expect(wrapper.get('[data-testid="telegram-bot-name-input"] input').element.value).toBe('')
    expect(wrapper.get('[data-testid="telegram-bot-token-input"] input').element.value).toBe('second')
  })

  it('keeps the most recent bot refresh when an older request finishes last', async () => {
    let resolveRefresh
    const old = { ...SAMPLE_BOT, name: 'Previous' }
    const next = { ...SAMPLE_BOT, name: 'Updated' }
    telegramApi.fetchTelegramBots.mockResolvedValueOnce({ bots: [old] })
      .mockReturnValueOnce(new Promise(resolve => { resolveRefresh = resolve }))
      .mockResolvedValueOnce({ bots: [next] })
    telegramApi.toggleTelegramBot.mockResolvedValueOnce(next)
    wrapper = mount(SettingsTelegram, { global: { stubs: uiStubs } })
    await flushPromises()
    await wrapper.get('[data-testid="telegram-refresh-btn"]').trigger('click')
    await wrapper.get('[data-testid="telegram-bot-toggle"] [role="switch"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="telegram-bot-details"]').text()).toBe('Updated')
    resolveRefresh({ bots: [old] })
    await flushPromises()
    expect(wrapper.get('[data-testid="telegram-bot-details"]').text()).toBe('Updated')
  })

  it('resets a claimed code to read-only if the chat or requester changes during refresh', async () => {
    const claim = {
      code: 'PAIR-A',
      status: 'claimed',
      claimed_chat_type: 'group',
      claimed_chat_id: '-483',
      claimed_user_id: '777',
      expires_at: new Date(Date.now() + 120000).toISOString()
    }
    telegramApi.fetchTelegramPairingCodes.mockResolvedValueOnce([claim])
      .mockResolvedValueOnce([{ ...claim, claimed_user_id: '999' }])
      .mockResolvedValueOnce([{ ...claim, claimed_user_id: '999', claimed_chat_id: '-300' }])
    wrapper = mount(SettingsTelegram, { global: { stubs: uiStubs } })
    await flushPromises()
    await wrapper.get('[data-testid="telegram-bot-bindings-btn"]').trigger('click')
    await flushPromises()
    const refresh = wrapper.get('[data-testid="telegram-bindings-refresh-btn"]')
    for (const field of ['999', '-300']) {
      await wrapper.get('[data-testid="telegram-approve-role-operator"]').setValue()
      await refresh.trigger('click')
      await flushPromises()
      expect(wrapper.get('[data-testid="telegram-claimed-card"]').text()).toContain(field)
      expect(wrapper.get('[data-testid="telegram-approve-role-readonly"]').element.checked).toBe(true)
      expect(wrapper.get('[data-testid="telegram-claimed-card"]').text()).not.toContain('777')
    }
  })

  it('retries a failed binding load without showing an empty authorization list', async () => {
    telegramApi.fetchTelegramBindings.mockRejectedValueOnce(new Error('Temporary failure'))
    wrapper = mount(SettingsTelegram, { global: { stubs: uiStubs } })
    await flushPromises()
    await wrapper.get('[data-testid="telegram-bot-bindings-btn"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="telegram-bindings-error"]').text()).toContain('Temporary failure')
    expect(wrapper.get('[data-testid="telegram-generate-pairing-btn"]').element.disabled).toBe(true)
    await wrapper.get('[data-testid="telegram-bindings-error"] button').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="telegram-bindings-error"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="telegram-generate-pairing-btn"]').element.disabled).toBe(false)
  })

  it('filters Telegram audit records and renders en-US with zero leaked Chinese', async () => {
    setLocale('en-US', { persist: false })
    telegramApi.fetchTelegramPairingCodes.mockResolvedValue([
      {
        code: 'PAIR-EN',
        bot_id: 'tgbot_1',
        status: 'claimed',
        bind_command: '/bind PAIR-EN',
        claimed_chat_id: '-100123',
        claimed_chat_type: 'group',
        claimed_chat_title: 'Ops Group',
        claimed_user_id: '42',
        claimed_username: 'opsadmin',
        expires_at: new Date(Date.now() + 600000).toISOString()
      }
    ])

    wrapper = mount(SettingsTelegram, { attachTo: document.body, global: { stubs: uiStubs } })
    await flushPromises()

    expect(telegramApi.fetchTelegramAudit).not.toHaveBeenCalled()
    await chooseBotAction(wrapper, 'audit')
    await flushPromises()
    expect(wrapper.findAll('[data-testid="telegram-audit-row"]')).toHaveLength(2)
    expect(collectLeakedChinese(wrapper.element)).toEqual([])

    // Filter audit by result=denied and keyword
    await wrapper.get('[data-testid="telegram-audit-filter-toggle"]').trigger('click')
    const resultSelect = wrapper.findComponent('[data-testid="telegram-audit-result-select"]')
    resultSelect.vm.$emit('update:modelValue', 'denied')
    await flushPromises()
    await wrapper.get('[data-testid="telegram-audit-keyword-input"] input').setValue('not_whitelisted')
    await flushPromises()
    await wrapper.get('[data-testid="telegram-audit-search-btn"]').trigger('click')
    await flushPromises()
    expect(telegramApi.fetchTelegramAudit).toHaveBeenLastCalledWith(
      expect.objectContaining({ result: 'denied', q: 'not_whitelisted', page: 1 })
    )

    // Check drawers in en-US for zero leaked Chinese
    await wrapper.get('[data-testid="telegram-create-btn"]').trigger('click')
    await flushPromises()
    await wrapper.get('[data-testid="telegram-mode-webhook"]').trigger('click')
    await flushPromises()
    expect(collectLeakedChinese(wrapper.element)).toEqual([])

    await wrapper.get('[data-testid="telegram-bot-bindings-btn"]').trigger('click')
    await flushPromises()
    await wrapper.get('[data-testid="telegram-manual-binding-toggle"]').trigger('click')
    await flushPromises()
    expect(collectLeakedChinese(wrapper.element)).toEqual([])
  })
})
