import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import CopyField from './CopyField.vue'

afterEach(() => {
  vi.unstubAllGlobals()
  vi.useRealTimers()
})

describe('CopyField', () => {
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
    expect(button.attributes('aria-label')).toBe('已复制')
    expect(wrapper.get('[aria-live="polite"]').text()).toBe('已复制')

    vi.advanceTimersByTime(1700)
    await flushPromises()
    expect(button.attributes('aria-label')).toBe('复制入口地址')
  })

  it('disables copying for placeholder values', async () => {
    const wrapper = mount(CopyField, { props: { value: '' } })
    expect(wrapper.get('.copy-field__value').text()).toBe('—')
    expect(wrapper.get('button').attributes('disabled')).toBeDefined()
  })
})
