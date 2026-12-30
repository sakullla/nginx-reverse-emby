import { afterEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import { pushModal, resetModalStack } from '../composables/useModalStack.js'
import StatusMessage from './StatusMessage.vue'
import { messageStore } from '../stores/messages'
import { setLocale } from '../i18n'
import { installDocumentI18n } from '../i18n/domTranslator.js'

let wrapper

afterEach(() => {
  wrapper?.unmount()
  wrapper = null
  resetModalStack()
  messageStore.clearAll()
  document.body.innerHTML = ''
  vi.useRealTimers()
  vi.restoreAllMocks()
  setLocale('zh-CN', { persist: false })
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

    // Moving focus within the same toast does not resume timer.
    toast.dispatchEvent(new FocusEvent('focusout', { bubbles: true, relatedTarget: closeBtn }))
    await nextTick()
    expect(resumeSpy).not.toHaveBeenCalled()

    // Moving focus outside the toast resumes timer.
    toast.dispatchEvent(new FocusEvent('focusout', { bubbles: true, relatedTarget: document.body }))
    await nextTick()
    expect(resumeSpy).toHaveBeenCalledWith(id)

    closeBtn.click()
    await nextTick()
    expect(messageStore.state.messages).toHaveLength(0)
  })

  it('clears old brief confirmations on opening a dialog while retaining warnings and new feedback', async () => {
    wrapper = mount(StatusMessage, { attachTo: document.body })
    messageStore.success('Saved')
    const warning = messageStore.warning('Review settings')
    await nextTick()
    pushModal('edit')
    const copied = messageStore.success('Copied')
    await nextTick()
    expect(messageStore.state.messages.map(item => item.id)).toEqual([warning, copied])
  })

  it('refreshes one confirmation on repeat without resuming a hovered or focused toast', async () => {
    vi.useFakeTimers()
    wrapper = mount(StatusMessage, { attachTo: document.body })
    const id = messageStore.success('已复制端口')
    await nextTick()
    vi.advanceTimersByTime(3600)
    expect(messageStore.success('已复制端口')).toBe(id)
    vi.advanceTimersByTime(3000)
    expect(messageStore.state.messages).toHaveLength(1)
    const toast = document.body.querySelector('[role="status"]')
    toast.dispatchEvent(new MouseEvent('mouseenter'))
    const close = toast.querySelector('button')
    close.focus()
    expect(messageStore.success('已复制端口')).toBe(id)
    toast.dispatchEvent(new MouseEvent('mouseleave'))
    vi.advanceTimersByTime(5100)
    expect(messageStore.state.messages).toHaveLength(1)
    close.blur()
    vi.advanceTimersByTime(4999)
    expect(messageStore.state.messages).toHaveLength(1)
    vi.advanceTimersByTime(1)
    expect(messageStore.state.messages).toHaveLength(0)
  })

  it('preserves distinct named confirmations and errors when they share text', async () => {
    wrapper = mount(StatusMessage, { attachTo: document.body })
    messageStore.success('已保存', '节点 A')
    messageStore.success('已保存', '节点 B')
    messageStore.error('连接超时')
    messageStore.error('连接超时')
    await nextTick()
    expect(document.body.querySelectorAll('[role="alert"]')).toHaveLength(2)
    document.body.querySelector('[role="status"] button').click()
    expect(messageStore.state.messages.map(item => item.title)).toEqual(['节点 B', '操作失败', '操作失败'])
  })

  it('translates the default toast titles in English mode through the document translator', async () => {
    setLocale('en-US', { persist: false })
    wrapper = mount(StatusMessage, { attachTo: document.body })
    const stop = installDocumentI18n(document.body)
    try {
      messageStore.success('ok')
      messageStore.error('bad')
      messageStore.info('note')
      messageStore.warning('careful')
      await nextTick()
      // MutationObserver callbacks run as microtasks.
      await new Promise((resolve) => setTimeout(resolve, 0))
      const titles = Array.from(document.body.querySelectorAll('.status-message__title')).map((el) => el.textContent.trim())
      expect(titles).toEqual(['Success', 'Operation failed', 'Notice', 'Warning'])
      expect(titles.join(' ')).not.toMatch(/[\u4e00-\u9fff]/)
    } finally {
      stop()
    }
  })
})
