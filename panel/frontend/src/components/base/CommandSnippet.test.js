import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import CommandSnippet from './CommandSnippet.vue'
import * as clipboard from '../../utils/clipboard.js'

describe('CommandSnippet', () => {
  afterEach(() => {
    vi.restoreAllMocks()
  })

  it('renders command, optional label and prompt, and copies on click', async () => {
    const spy = vi.spyOn(clipboard, 'copyText').mockResolvedValue({ ok: true })
    const wrapper = mount(CommandSnippet, {
      props: {
        command: 'docker logs nginx-reverse-emby',
        label: 'Docker Logs',
      },
    })

    expect(wrapper.text()).toContain('Docker Logs')
    expect(wrapper.text()).toContain('docker logs nginx-reverse-emby')
    expect(wrapper.find('.cmd-snippet__prompt').text()).toBe('$')

    await wrapper.get('[data-testid="command-snippet-copy"]').trigger('click')
    expect(spy).toHaveBeenCalledWith('docker logs nginx-reverse-emby')
    expect(wrapper.emitted('copied')).toEqual([['docker logs nginx-reverse-emby']])
    expect(wrapper.get('[data-testid="command-snippet-copy"]').attributes('data-state')).toBe('copied')
  })

  it('supports compact mode and hiding the prompt', () => {
    const wrapper = mount(CommandSnippet, {
      props: {
        command: 'API_TOKEN=secret',
        prompt: '',
        compact: true,
        wrap: true,
      },
    })

    expect(wrapper.find('.cmd-snippet__prompt').exists()).toBe(false)
    expect(wrapper.classes()).toContain('cmd-snippet--compact')
    expect(wrapper.classes()).toContain('cmd-snippet--wrap')
  })

  it('copies a private command without leaking it into markup or the copied event', async () => {
    const copy = vi.spyOn(clipboard, 'copyText').mockResolvedValue({ ok: true })
    const wrapper = mount(CommandSnippet, {
      props: { command: 'join --token demo-token-a', sensitive: true }
    })
    expect(wrapper.html()).not.toContain('demo-token')
    await wrapper.get('[data-testid="command-snippet-copy"]').trigger('click')
    await flushPromises()
    expect(copy).toHaveBeenCalledWith('join --token demo-token-a')
    expect(wrapper.emitted('copied')).toEqual([[]])
    expect(wrapper.html()).not.toContain('demo-token')

    await wrapper.get('[data-testid="command-snippet-toggle"]').trigger('click')
    expect(wrapper.get('code').text()).toContain('demo-token-a')
    expect(wrapper.get('code').attributes('title')).toBeUndefined()
    await wrapper.setProps({ command: 'join --token demo-token-b' })
    expect(wrapper.html()).not.toContain('demo-token')
    expect(wrapper.get('[data-testid="command-snippet-toggle"]').attributes('aria-expanded')).toBe('false')
    wrapper.unmount()
  })

  it('checks validity at click time and ignores a pending copy of a previous command', async () => {
    let resolve
    const copy = vi.spyOn(clipboard, 'copyText').mockReturnValue(new Promise(done => { resolve = done }))
    const wrapper = mount(CommandSnippet, {
      props: { command: 'previous', sensitive: true }
    })
    const button = wrapper.get('[data-testid="command-snippet-copy"]')
    await button.trigger('click')
    await wrapper.setProps({ command: 'next', beforeCopy: () => false })
    resolve({ ok: true })
    await flushPromises()
    expect(wrapper.emitted('copied')).toBeUndefined()
    expect(button.attributes('data-state')).toBe('idle')
    await button.trigger('click')
    expect(copy).toHaveBeenCalledTimes(1)
    await wrapper.get('[data-testid="command-snippet-toggle"]').trigger('click')
    expect(wrapper.find('code').exists()).toBe(false)
    wrapper.unmount()
  })
})
