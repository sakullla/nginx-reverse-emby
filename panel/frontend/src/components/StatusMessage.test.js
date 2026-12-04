import { afterEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import StatusMessage from './StatusMessage.vue'
import { messageStore } from '../stores/messages'

let wrapper

afterEach(() => {
  wrapper?.unmount()
  wrapper = null
  messageStore.clearAll()
  document.body.innerHTML = ''
  vi.restoreAllMocks()
})

describe('StatusMessage', () => {
  it('sets type="button" on close button and pauses/resumes timer on focusin and focusout', async () => {
    const pauseSpy = vi.spyOn(messageStore, 'pauseTimer')
    const resumeSpy = vi.spyOn(messageStore, 'resumeTimer')

    wrapper = mount(StatusMessage, { attachTo: document.body })
    const id = messageStore.info('配置已保存')
    await nextTick()

    const toast = document.body.querySelector('.status-message')
    expect(toast).not.toBeNull()

    const closeBtn = toast.querySelector('.status-message__close')
    expect(closeBtn.getAttribute('type')).toBe('button')

    toast.dispatchEvent(new FocusEvent('focusin', { bubbles: true }))
    await nextTick()
    expect(pauseSpy).toHaveBeenCalledWith(id)
    expect(toast.querySelector('.status-message__progress').style.animationPlayState).toBe('paused')

    // Moving focus within the same toast does not resume timer.
    toast.dispatchEvent(new FocusEvent('focusout', { bubbles: true, relatedTarget: closeBtn }))
    await nextTick()
    expect(resumeSpy).not.toHaveBeenCalled()

    // Moving focus outside the toast resumes timer.
    toast.dispatchEvent(new FocusEvent('focusout', { bubbles: true, relatedTarget: document.body }))
    await nextTick()
    expect(resumeSpy).toHaveBeenCalledWith(id)
    expect(toast.querySelector('.status-message__progress').style.animationPlayState).toBe('running')

    closeBtn.click()
    await nextTick()
    expect(messageStore.state.messages).toHaveLength(0)
  })
})
