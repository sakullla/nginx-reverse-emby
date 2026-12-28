// @vitest-environment jsdom

import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { fetchTelegramBindings } from '../../api/telegram'
import AlertChannelDrawer from './AlertChannelDrawer.vue'

vi.mock('../../api/telegram', () => ({ fetchTelegramBindings: vi.fn() }))

const managedBots = [
  { id: 'one', name: 'Primary', enabled: true, binding_count: 1 },
  { id: 'two', name: 'Backup', enabled: true, binding_count: 2 }
]
let drawer

async function openTelegramChannel(editingChannel = null) {
  drawer = mount(AlertChannelDrawer, {
    props: { modelValue: true, initialType: 'telegram', managedBots, editingChannel },
    global: { stubs: { teleport: true } }
  })
  await flushPromises()
  await drawer.get('[data-testid="channel-name-input"] input').setValue('Production')
  return {
    chat: () => drawer.get('[data-testid="telegram-chat-id-input"] input'),
    topic: drawer.get('[data-testid="telegram-thread-id-input"] input'),
    save: drawer.get('[data-testid="alert-submit-btn"]')
  }
}

describe('Telegram alert recipients', () => {
  afterEach(() => {
    drawer?.unmount()
    fetchTelegramBindings.mockReset()
  })

  it('discards late results from the previous bot and waits for an explicit recipient', async () => {
    let resolveFirst
    fetchTelegramBindings.mockReturnValueOnce(new Promise(resolve => { resolveFirst = resolve }))
      .mockResolvedValueOnce([
        { bot_id: 'two', enabled: true, chat_id: '-222', chat_title: 'Night shift' },
        { bot_id: 'two', enabled: false, chat_id: '333' },
        { bot_id: 'one', enabled: true, chat_id: '-444' }
      ])
    const { chat, topic, save } = await openTelegramChannel()
    expect(fetchTelegramBindings).toHaveBeenCalledWith('one')
    await chat().setValue('-111')
    await drawer.get('[data-testid="telegram-options"] summary').trigger('click')
    await topic.setValue('42')
    drawer.getComponent('[data-testid="telegram-managed-bot-select"]').vm.$emit('update:modelValue', 'two')
    await flushPromises()
    expect(fetchTelegramBindings).toHaveBeenLastCalledWith('two')
    resolveFirst([{ bot_id: 'one', enabled: true, chat_id: '-111' }])
    await flushPromises()
    expect(drawer.find('[data-testid="telegram-chat-id-input"]').exists()).toBe(false)
    const recipient = drawer.get('[data-testid="alert-chat-picker"] button')
    expect(recipient.attributes('data-value')).toBe('')
    expect(topic.element.value).toBe('')

    await save.trigger('click')
    expect(drawer.emitted('submit')).toBeUndefined()
    await recipient.trigger('click')
    const chats = drawer.findAll('[role="option"]')
    expect(chats).toHaveLength(1)
    expect(chats[0].text()).toContain('Night shift')
    await chats[0].trigger('click')
    expect(recipient.attributes('data-value')).toBe('-222')
    await drawer.get('[data-testid="alert-chat-mode"]').trigger('click')
    expect(chat().element.value).toBe('-222')
    await chat().setValue('-555')
    await topic.setValue('67')
    await drawer.get('[data-testid="alert-chat-mode"]').trigger('click')
    await drawer.get('[data-testid="alert-chat-picker"] button').trigger('click')
    await drawer.findAll('[role="option"]').find(option => option.text().includes('Night shift')).trigger('click')
    expect(topic.element.value).toBe('')
    await save.trigger('click')
    const [[payload]] = drawer.emitted('submit')
    expect(payload.config).toMatchObject({ chat_id: '-222', bot_id: 'two' })
    expect(payload.config).not.toHaveProperty('message_thread_id')
    expect(payload).not.toHaveProperty('secrets')
  })

  it('keeps a manually entered recipient and topic when a failed lookup is retried', async () => {
    fetchTelegramBindings.mockRejectedValueOnce(new Error('offline'))
      .mockResolvedValueOnce([{ bot_id: 'one', enabled: true, chat_id: '-111' }])
    const { chat, topic, save } = await openTelegramChannel()
    await chat().setValue('-999')
    await drawer.get('[data-testid="telegram-options"] summary').trigger('click')
    await topic.setValue('13')
    await drawer.get('[data-testid="alert-chat-retry"]').trigger('click')
    await flushPromises()
    expect(chat().element.value).toBe('-999')
    expect(drawer.find('[data-testid="alert-chat-mode"]').exists()).toBe(true)
    await save.trigger('click')
    expect(drawer.emitted('submit')[0][0].config).toMatchObject({
      chat_id: '-999', bot_id: 'one', message_thread_id: 13
    })
  })

  it('keeps the configured topic visible and intact for existing channels', async () => {
    fetchTelegramBindings.mockResolvedValueOnce([{ bot_id: 'one', enabled: true, chat_id: '-111', chat_title: 'Ops' }])
    const { topic, save } = await openTelegramChannel({
      id: 'tg', type: 'telegram', config: { bot_id: 'one', chat_id: '-111', message_thread_id: 42 }
    })
    expect(drawer.get('[data-testid="telegram-options"]').element.open).toBe(true)
    expect(topic.element.value).toBe('42')
    await save.trigger('click')
    expect(drawer.emitted('submit')[0][0].config).toMatchObject({
      chat_id: '-111', bot_id: 'one', message_thread_id: 42
    })
  })
})

describe('Alert channel defaults', () => {
  afterEach(() => { drawer?.unmount() })

  function open(props = {}) {
    drawer = mount(AlertChannelDrawer, {
      props: { modelValue: true, ...props },
      global: { stubs: { teleport: true } }
    })
    return id => drawer.get(`[data-testid="${id}"]`)
  }

  it('asks for the device key only and keeps the Bark defaults in a closed group', async () => {
    const get = open({ initialType: 'bark' })
    await flushPromises()
    expect(drawer.find('[data-testid="info-tip-trigger"]').exists()).toBe(false)
    expect(get('bark-options').element.open).toBe(false)
    expect(get('alert-rules').element.open).toBe(false)
    expect(get('alert-rules').find('[data-testid="channel-enabled-switch"]').exists()).toBe(true)

    await get('channel-name-input').get('input').setValue('Phone')
    await get('bark-device-key-input').get('input').setValue('key')
    await get('bark-server-url-input').get('input').setValue('nope')
    await get('alert-submit-btn').trigger('click')
    expect(drawer.emitted('submit')).toBeUndefined()
    expect(get('bark-options').element.open).toBe(true)

    await get('bark-server-url-input').get('input').setValue('https://api.day.app')
    await get('alert-submit-btn').trigger('click')
    expect(drawer.emitted('submit')[0][0]).toMatchObject({ enabled: true, config: { server_url: 'https://api.day.app', group: 'NRE' } })
  })

  it('shows the state of a disabled channel next to its name and opens changed options', async () => {
    const get = open({
      editingChannel: { id: 'b', name: 'Phone', type: 'bark', enabled: false, config: { sound: 'alarm' }, secret_fields: ['device_key'] }
    })
    await flushPromises()
    expect(get('alert-rules').find('[data-testid="channel-enabled-switch"]').exists()).toBe(false)
    const toggle = get('channel-enabled-switch').get('[role="switch"]')
    expect(toggle.attributes('aria-checked')).toBe('false')
    expect(get('bark-options').element.open).toBe(true)
    await toggle.trigger('click')
    await get('alert-submit-btn').trigger('click')
    expect(drawer.emitted('submit')[0][0].enabled).toBe(true)
  })
})
