import { afterEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import { parse } from '@vue/compiler-sfc'
import BaseModal from './BaseModal.vue'
import baseModalSource from './BaseModal.vue?raw'
import { resetModalStack } from '../../composables/useModalStack'

const mounted = []

function track(wrapper) {
  mounted.push(wrapper)
  return wrapper
}

afterEach(() => {
  while (mounted.length) {
    mounted.pop().unmount()
  }
  resetModalStack()
  document.body.innerHTML = ''
  vi.restoreAllMocks()
})

describe('BaseModal', () => {
  it('isolates Escape and Tab focus trapping to the top-most stacked modal', async () => {
    const outerClose = vi.fn()
    const innerClose = vi.fn()

    track(mount(BaseModal, {
      attachTo: document.body,
      props: {
        modelValue: true,
        title: '外层弹窗',
        dataTest: 'outer-modal',
        'onUpdate:modelValue': outerClose,
      },
      slots: {
        default: '<button id="outer-btn-1" type="button">外层1</button><button id="outer-btn-2" type="button">外层2</button>',
      },
    }))
    await nextTick()

    track(mount(BaseModal, {
      attachTo: document.body,
      props: {
        modelValue: true,
        title: '内层确认',
        dataTest: 'inner-modal',
        'onUpdate:modelValue': innerClose,
      },
      slots: {
        default: '<button id="inner-btn-1" type="button">内层1</button><button id="inner-btn-2" type="button">内层2</button>',
      },
    }))
    await nextTick()

    const innerBtn2 = document.getElementById('inner-btn-2')
    const innerCloseBtn = document.querySelector('[data-test="inner-modal"] .modal__close')
    innerBtn2.focus()
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Tab', bubbles: true, cancelable: true }))
    await nextTick()
    expect(document.activeElement).toBe(innerCloseBtn)

    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }))
    await nextTick()
    expect(innerClose).toHaveBeenCalledWith(false)
    expect(outerClose).not.toHaveBeenCalled()
  })

  it('respects preventClose across Escape, close button, and backdrop clicks', async () => {
    const onUpdate = vi.fn()
    track(mount(BaseModal, {
      attachTo: document.body,
      props: {
        modelValue: true,
        title: '忙碌中弹窗',
        preventClose: true,
        showFooter: true,
        'onUpdate:modelValue': onUpdate,
      },
    }))
    await nextTick()

    const closeBtn = document.querySelector('.modal__close')
    expect(closeBtn.getAttribute('type')).toBe('button')
    expect(closeBtn.disabled).toBe(true)

    const footerButtons = Array.from(document.querySelectorAll('.modal__footer button'))
    expect(footerButtons.every((btn) => btn.getAttribute('type') === 'button')).toBe(true)

    closeBtn.click()
    document.querySelector('.modal-backdrop').click()
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }))
    await nextTick()

    expect(onUpdate).not.toHaveBeenCalled()
  })

  it('awaits beforeClose and keeps the modal open when it resolves to false', async () => {
    const onUpdate = vi.fn()
    const beforeClose = vi.fn().mockResolvedValueOnce(false).mockResolvedValueOnce(true)

    track(mount(BaseModal, {
      attachTo: document.body,
      props: {
        modelValue: true,
        title: '表单弹窗',
        beforeClose,
        'onUpdate:modelValue': onUpdate,
      },
    }))
    await nextTick()

    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }))
    await nextTick()
    await Promise.resolve()
    expect(beforeClose).toHaveBeenCalledWith('escape')
    expect(onUpdate).not.toHaveBeenCalled()

    document.querySelector('.modal__close').click()
    await nextTick()
    await Promise.resolve()
    expect(beforeClose).toHaveBeenCalledWith('close')
    expect(onUpdate).toHaveBeenCalledWith(false)
  })

  it('sets mobile <=375x812 modal height to auto while preserving max-height contracts', () => {
    const { descriptor } = parse(baseModalSource)
    const css = descriptor.styles.map((s) => s.content).join('\n')
    const smallViewportBlock = css.slice(css.indexOf('@media (max-width: 375px) and (max-height: 812px)'))

    expect(smallViewportBlock).toContain('height: auto;')
    expect(smallViewportBlock).not.toContain('height: 100%;')
    expect(smallViewportBlock).toContain('max-height: 100vh;')
    expect(smallViewportBlock).toContain('max-height: 100dvh;')
  })
})
