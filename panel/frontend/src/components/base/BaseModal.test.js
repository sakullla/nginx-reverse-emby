import { afterEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import { parse } from '@vue/compiler-sfc'
import BaseModal from './BaseModal.vue'
import DeleteConfirmDialog from '../DeleteConfirmDialog.vue'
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
  vi.useRealTimers()
  vi.restoreAllMocks()
})

describe('BaseModal', () => {
  it('skips hidden, inert and non-tabbable controls and leaves consumed Escape presses to the field', async () => {
    const close = vi.fn()
    track(mount(BaseModal, {
      attachTo: document.body,
      props: { modelValue: true, title: 'Edit', 'onUpdate:modelValue': close },
      slots: {
        default: `<input id="editable">
          <div hidden><button>hidden</button></div>
          <input type="hidden">
          <div inert><input></div>
          <button tabindex="-1">skip</button>`
      }
    }))
    await nextTick()
    const field = document.getElementById('editable')
    const dialog = document.querySelector('[role="dialog"]')
    dialog.focus()
    dialog.dispatchEvent(new KeyboardEvent('keydown', { key: 'Tab', shiftKey: true, bubbles: true, cancelable: true }))
    expect(document.activeElement).toBe(field)
    field.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', isComposing: true, bubbles: true }))
    const consumed = new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true })
    consumed.preventDefault()
    field.dispatchEvent(consumed)
    expect(close).not.toHaveBeenCalled()
    field.dispatchEvent(new KeyboardEvent('keydown', { key: 'Tab', bubbles: true, cancelable: true }))
    expect(document.activeElement).toBe(dialog.querySelector('.modal__close'))
  })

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

  it('blocks Escape when closeOnClickModal is false without beforeClose, and delegates when beforeClose is provided', async () => {
    const protectedClose = vi.fn()
    const w1 = track(mount(BaseModal, {
      attachTo: document.body,
      props: {
        modelValue: true,
        title: '受保护弹窗',
        closeOnClickModal: false,
        'onUpdate:modelValue': protectedClose,
      },
    }))
    await nextTick()

    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }))
    await nextTick()
    expect(protectedClose).not.toHaveBeenCalled()
    w1.unmount()

    const guardedClose = vi.fn()
    const beforeClose = vi.fn().mockResolvedValueOnce(false).mockResolvedValueOnce(true)
    track(mount(BaseModal, {
      attachTo: document.body,
      props: {
        modelValue: true,
        title: '带守卫的表单弹窗',
        closeOnClickModal: false,
        beforeClose,
        'onUpdate:modelValue': guardedClose,
      },
    }))
    await nextTick()

    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }))
    await nextTick()
    await Promise.resolve()
    expect(beforeClose).toHaveBeenCalledWith('escape')
    expect(guardedClose).not.toHaveBeenCalled()

    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }))
    await nextTick()
    await Promise.resolve()
    expect(guardedClose).toHaveBeenCalledWith(false)
  })

  it('isolates Escape, Tab focus trap, and z-index when DeleteConfirmDialog stacks over BaseModal', async () => {
    const outerClose = vi.fn()
    const deleteCancel = vi.fn()

    track(mount(BaseModal, {
      attachTo: document.body,
      props: {
        modelValue: true,
        title: '流量管理',
        dataTest: 'outer-base-modal',
        'onUpdate:modelValue': outerClose,
      },
      slots: {
        default: '<button id="outer-action" type="button">校准归零</button>',
      },
    }))
    await nextTick()

    const deleteWrapper = track(mount(DeleteConfirmDialog, {
      attachTo: document.body,
      props: {
        show: true,
        title: '确认删除',
        message: '确认执行此操作？',
        onCancel: deleteCancel,
      },
    }))
    await nextTick()

    const overlay = document.querySelector('.delete-dialog-overlay')
    expect(overlay).not.toBeNull()
    expect(overlay.style.zIndex).toBe('calc(var(--z-modal) + 10)')

    const cancelBtn = document.querySelector('.delete-dialog__btn--cancel')
    const confirmBtn = document.querySelector('.delete-dialog__btn--confirm')
    expect(cancelBtn.getAttribute('type')).toBe('button')
    expect(confirmBtn.getAttribute('type')).toBe('button')

    // Tab wraps within DeleteConfirmDialog and does not escape to underlying BaseModal
    confirmBtn.focus()
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Tab', bubbles: true, cancelable: true }))
    await nextTick()
    expect(document.activeElement).toBe(cancelBtn)

    // Escape closes only DeleteConfirmDialog, leaving BaseModal open
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }))
    await nextTick()
    expect(deleteCancel).toHaveBeenCalledTimes(1)
    expect(outerClose).not.toHaveBeenCalled()

    // Once DeleteConfirmDialog closes, Escape now closes the underlying BaseModal
    await deleteWrapper.setProps({ show: false })
    await nextTick()
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }))
    await nextTick()
    expect(outerClose).toHaveBeenCalledWith(false)
  })

  it('passes preventScroll when focusing the modal on open and restoring opener focus on close', async () => {
    vi.useFakeTimers()
    const opener = document.createElement('button')
    opener.type = 'button'
    opener.textContent = 'Open Modal'
    document.body.appendChild(opener)
    opener.focus()
    const openerFocusSpy = vi.spyOn(opener, 'focus')

    const wrapper = track(mount(BaseModal, {
      attachTo: document.body,
      props: {
        modelValue: true,
        title: 'No Scroll Jump Modal',
        dataTest: 'prevent-scroll-modal',
      },
    }))
    await nextTick()

    const panel = document.querySelector('[data-test="prevent-scroll-modal"] .modal')
    const panelFocusSpy = vi.spyOn(panel, 'focus')
    vi.advanceTimersByTime(60)
    expect(panelFocusSpy).toHaveBeenCalledWith({ preventScroll: true })

    await wrapper.setProps({ modelValue: false })
    await nextTick()
    expect(openerFocusSpy).toHaveBeenCalledWith({ preventScroll: true })
  })
})
