import { afterEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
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
})
