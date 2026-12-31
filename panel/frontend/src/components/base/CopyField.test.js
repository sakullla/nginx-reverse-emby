import { afterEach, describe, expect, it, vi } from 'vitest'
import * as clipboard from '../../utils/clipboard.js'
import { flushPromises, mount } from '@vue/test-utils'
import { messageStore } from '../../stores/messages.js'
import CopyField from './CopyField.vue'

afterEach(() => {
  messageStore.clearAll()
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
  vi.useRealTimers()
})

describe('CopyField', () => {
  it('selects the complete value for manual copying on denial and returns focus on Escape', async () => {
    vi.spyOn(clipboard, 'copyText').mockResolvedValue({ ok: false, error: 'denied' })
    const value = 'https://example.com/long/path?q=one'
    const wrapper = mount(CopyField, { attachTo: document.body, props: { value } })
    const button = wrapper.get('button')
    button.element.focus()
    await button.trigger('click')
    await flushPromises()
    const input = wrapper.get('textarea')
    expect(document.activeElement).toBe(input.element)
    expect(input.element.readOnly).toBe(true)
    expect(input.element.selectionEnd - input.element.selectionStart).toBe(value.length)
    expect(wrapper.get('[aria-live]').text()).toBe('复制失败，请手动复制')
    await input.trigger('keydown', { key: 'Escape' })
    expect(document.activeElement).toBe(button.element)
    expect(wrapper.find('textarea').exists()).toBe(false)
    wrapper.unmount()
  })

  it('ignores a late clipboard reply after a different value has been shown', async () => {
    let finish
    vi.spyOn(clipboard, 'copyText').mockImplementation(() => new Promise(resolve => { finish = resolve }))
    const wrapper = mount(CopyField, { props: { value: 'old' } })
    await wrapper.get('button').trigger('click')
    await wrapper.setProps({ value: 'new' })
    finish({ ok: true })
    await flushPromises()
    expect(wrapper.emitted('copied')).toBeUndefined()
    expect(wrapper.get('button').attributes('data-state')).toBe('idle')
    wrapper.unmount()
  })

  it('preserves the full value including URL punctuation when copying a wrapping address', async () => {
    const write = vi.spyOn(clipboard, 'copyText').mockResolvedValue({ ok: true })
    const value = 'https://media.edge.example.com:8443/video?a=1&b=2'
    const wrapper = mount(CopyField, { props: { value, wrap: true } })
    expect(wrapper.get('.copy-field__value').element.textContent).toBe(value)
    await wrapper.get('button').trigger('click')
    await flushPromises()
    expect(write).toHaveBeenCalledWith(value)
    expect(wrapper.emitted('copied')).toEqual([[value]])
    wrapper.unmount()
  })

  it('copies the value, announces success and resets', async () => {
    vi.useFakeTimers()
    const writeText = vi.fn(async () => undefined)
    vi.stubGlobal('navigator', { clipboard: { writeText } })
    const wrapper = mount(CopyField, { props: { value: 'https://emby.example.com', label: '入口地址' } })
    const button = wrapper.get('button')
    expect(button.attributes('aria-label')).toBe('复制入口地址')

    await button.trigger('click')
    await flushPromises()
    expect(writeText).toHaveBeenCalledWith('https://emby.example.com')
    expect(wrapper.emitted('copied')).toEqual([['https://emby.example.com']])
    expect(messageStore.state.messages).toHaveLength(1)
    expect(messageStore.state.messages[0]).toMatchObject({ type: 'success', text: '已复制到剪贴板' })
    expect(button.attributes('aria-label')).toBe('已复制')
    expect(wrapper.get('[aria-live="polite"]').text()).toBe('已复制')

    vi.advanceTimersByTime(1700)
    await flushPromises()
    expect(button.attributes('aria-label')).toBe('复制入口地址')
  })

  it('supports custom successMessage and opting out of toast notifications', async () => {
    vi.spyOn(clipboard, 'copyText').mockResolvedValue({ ok: true })
    const custom = mount(CopyField, { props: { value: '192.168.0.109:27383', successMessage: '地址已复制' } })
    await custom.get('button').trigger('click')
    await flushPromises()
    expect(messageStore.state.messages.map((m) => m.text)).toEqual(['地址已复制'])
    custom.unmount()

    messageStore.clearAll()
    const silent = mount(CopyField, { props: { value: '192.168.0.109:27383', toast: false } })
    await silent.get('button').trigger('click')
    await flushPromises()
    expect(messageStore.state.messages).toHaveLength(0)
    silent.unmount()
  })

  it('disables copying for placeholder values', async () => {
    const wrapper = mount(CopyField, { props: { value: '' } })
    expect(wrapper.get('.copy-field__value').text()).toBe('—')
    expect(wrapper.get('button').attributes('disabled')).toBeDefined()
  })
})
