import { afterEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import BaseDrawer from './BaseDrawer.vue'
import ConfirmDialog from './ConfirmDialog.vue'
import WorkbenchSection from './WorkbenchSection.vue'
import { resetModalStack } from '../../composables/useModalStack'
import { setLocale } from '../../i18n'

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
  setLocale('zh-CN', { persist: false })
  document.body.innerHTML = ''
  vi.useRealTimers()
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

describe('BaseDrawer', () => {
  it('renders md/lg/xl desktop width classes, header-extra, and footer slots', async () => {
    const onConfirm = vi.fn()
    const wrapper = track(mount(BaseDrawer, {
      attachTo: document.body,
      props: {
        modelValue: true,
        title: 'HTTP Rule Workbench',
        subtitle: 'edge-1',
        size: 'xl',
        dataTest: 'http-rule-drawer',
        dataTestid: 'http-rule-drawer-id',
        onConfirm,
      },
      slots: {
        'header-extra': '<span class="extra-pill">Draft</span>',
        default: '<p class="drawer-content">Body content</p>',
        footer: '<button id="custom-save" type="button">Save Rule</button>',
      },
    }))
    await nextTick()

    const backdrop = document.querySelector('[data-test="http-rule-drawer"]')
    expect(backdrop).not.toBeNull()
    expect(backdrop.getAttribute('data-testid')).toBe('http-rule-drawer-id')

    const panel = backdrop.querySelector('.drawer')
    expect(panel.classList.contains('drawer--xl')).toBe(true)
    expect(panel.getAttribute('role')).toBe('dialog')
    expect(panel.getAttribute('aria-modal')).toBe('true')
    expect(backdrop.querySelector('.extra-pill').textContent).toBe('Draft')
    expect(backdrop.querySelector('#custom-save').textContent).toBe('Save Rule')

    await wrapper.setProps({ size: 'md' })
    expect(panel.classList.contains('drawer--md')).toBe(true)

    await wrapper.setProps({ size: 'lg' })
    expect(panel.classList.contains('drawer--lg')).toBe(true)
  })

  it('keeps the focused control and its validation visible as a keyboard opens in stages', async () => {
    const viewport = Object.assign(new EventTarget(), { scale: 1, height: 844, offsetTop: 0 })
    vi.stubGlobal('visualViewport', viewport)
    const wrapper = track(mount(BaseDrawer, {
      attachTo: document.body,
      props: { modelValue: true, title: 'Edit', mobileFull: true },
      slots: {
        default: `<div>
          <input aria-label="Target" aria-invalid="true" aria-describedby="target-error" />
          <p id="target-error" role="alert">Invalid name</p>
          <footer style="position: sticky; bottom: 0"><button>Save</button></footer>
        </div>`,
      },
    }))
    await nextTick()
    const input = document.querySelector('.drawer input')
    const error = document.querySelector('#target-error')
    const body = document.querySelector('.drawer__body')
    const footer = body.querySelector('footer')
    const backdrop = document.querySelector('.drawer-backdrop')
    body.scrollTop = 40
    vi.spyOn(body, 'getBoundingClientRect').mockImplementation(() => ({ top: 80, bottom: viewport.height - 20 }))
    vi.spyOn(input, 'getBoundingClientRect').mockImplementation(() => ({
      top: 450 - body.scrollTop, bottom: 494 - body.scrollTop, left: 50, width: 200,
    }))
    vi.spyOn(error, 'getBoundingClientRect').mockImplementation(() => ({ bottom: 520 - body.scrollTop }))
    vi.spyOn(footer, 'getBoundingClientRect').mockImplementation(() => ({ top: viewport.height - 90 }))
    Object.defineProperty(document, 'elementFromPoint', {
      configurable: true,
      value: () => footer.querySelector('button'),
    })
    input.focus()
    try {
      for (const height of [740, 590, 540, 490]) {
        viewport.height = height
        viewport.dispatchEvent(new Event('resize'))
        await nextTick()
        expect(backdrop.style.getPropertyValue('--overlay-height')).toBe(height + 'px')
        if (height >= 590) expect(body.scrollTop).toBe(40)
        expect(error.getBoundingClientRect().bottom).toBeLessThan(footer.getBoundingClientRect().top)
        expect(input.getBoundingClientRect().top).toBeGreaterThan(body.getBoundingClientRect().top)
      }
      body.scrollTop = 22 // Explicit user scroll must survive a pan or keyboard dismissal.
      viewport.offsetTop = 30
      viewport.dispatchEvent(new Event('scroll'))
      await nextTick()
      expect(backdrop.style.getPropertyValue('--overlay-top')).toBe('30px')
      viewport.height = 844
      viewport.dispatchEvent(new Event('resize'))
      await nextTick()
      expect(body.scrollTop).toBe(22)
      expect(document.activeElement).toBe(input)
      await wrapper.setProps({ modelValue: false })
    } finally {
      delete document.elementFromPoint
    }
  })

  it('integrates useModalStack with dynamic z-index and isolates Escape/Tab to ConfirmDialog stacked above BaseDrawer', async () => {
    const drawerUpdate = vi.fn()
    const confirmCancel = vi.fn()

    track(mount(BaseDrawer, {
      attachTo: document.body,
      props: {
        modelValue: true,
        title: 'Rule Workbench',
        dataTest: 'outer-drawer',
        'onUpdate:modelValue': drawerUpdate,
      },
      slots: {
        default: '<button id="drawer-btn" type="button">Action</button>',
      },
    }))
    await nextTick()

    const confirmWrapper = track(mount(ConfirmDialog, {
      attachTo: document.body,
      props: {
        modelValue: true,
        title: 'Discard changes?',
        message: 'Unsaved changes will be lost.',
        dataTest: 'stacked-confirm',
        onCancel: confirmCancel,
      },
    }))
    await nextTick()

    const confirmBackdrop = document.querySelector('[data-test="stacked-confirm"]')
    expect(confirmBackdrop).not.toBeNull()
    expect(confirmBackdrop.style.zIndex).toBe('calc(var(--z-modal) + 10)')

    // Escape closes ConfirmDialog only, leaving BaseDrawer open
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }))
    await nextTick()
    expect(confirmCancel).toHaveBeenCalledTimes(1)
    expect(drawerUpdate).not.toHaveBeenCalled()

    // Once ConfirmDialog closes, Escape now targets BaseDrawer
    await confirmWrapper.setProps({ modelValue: false })
    await nextTick()
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }))
    await nextTick()
    expect(drawerUpdate).toHaveBeenCalledWith(false)
  })

  it('assigns incremented z-index when a second BaseDrawer stacks over another BaseDrawer', async () => {
    track(mount(BaseDrawer, {
      attachTo: document.body,
      props: {
        modelValue: true,
        title: 'Outer Drawer',
        dataTest: 'drawer-one',
      },
    }))
    await nextTick()

    track(mount(BaseDrawer, {
      attachTo: document.body,
      props: {
        modelValue: true,
        title: 'Inner Drawer',
        dataTest: 'drawer-two',
      },
    }))
    await nextTick()

    const first = document.querySelector('[data-test="drawer-one"]')
    const second = document.querySelector('[data-test="drawer-two"]')
    expect(first.style.zIndex).toBe('')
    expect(second.style.zIndex).toBe('calc(var(--z-modal) + 10)')
  })

  it('traps Tab/Shift+Tab focus within visible controls and restores focus to opener on close', async () => {
    vi.useFakeTimers()
    const opener = document.createElement('button')
    opener.type = 'button'
    opener.textContent = 'Open Drawer'
    document.body.appendChild(opener)
    opener.focus()

    const wrapper = track(mount(BaseDrawer, {
      attachTo: document.body,
      props: {
        modelValue: true,
        title: 'Focus Trap Drawer',
        dataTest: 'focus-drawer',
      },
      slots: {
        default: {
          components: { WorkbenchSection },
          template: `
            <button id="visible-1" type="button">First</button>
            <WorkbenchSection title="Collapsed">
              <input id="hidden-input" type="text" />
            </WorkbenchSection>
            <button id="visible-2" type="button">Last</button>
          `,
        },
      },
    }))
    await nextTick()

    vi.advanceTimersByTime(60)
    const panel = document.querySelector('[data-test="focus-drawer"] .drawer')
    expect(document.activeElement).toBe(panel)

    const closeBtn = document.querySelector('[data-test="focus-drawer"] .drawer__close')
    const lastBtn = document.getElementById('visible-2')

    // Forward Tab from last visible button wraps to close button (skipping hidden-input)
    lastBtn.focus()
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Tab', bubbles: true, cancelable: true }))
    await nextTick()
    expect(document.activeElement).toBe(closeBtn)

    // Backward Shift+Tab from close button wraps to last visible button
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Tab', shiftKey: true, bubbles: true, cancelable: true }))
    await nextTick()
    expect(document.activeElement).toBe(lastBtn)

    // Closing drawer restores focus to opener
    await wrapper.setProps({ modelValue: false })
    await nextTick()
    expect(document.activeElement).toBe(opener)
  })

  it('passes preventScroll when focusing the drawer on open and restoring opener focus on close', async () => {
    vi.useFakeTimers()
    const opener = document.createElement('button')
    opener.type = 'button'
    opener.textContent = 'Open Drawer'
    document.body.appendChild(opener)
    opener.focus()
    const openerFocusSpy = vi.spyOn(opener, 'focus')

    const wrapper = track(mount(BaseDrawer, {
      attachTo: document.body,
      props: {
        modelValue: true,
        title: 'No Scroll Jump Drawer',
        dataTest: 'prevent-scroll-drawer',
      },
    }))
    await nextTick()

    const panel = document.querySelector('[data-test="prevent-scroll-drawer"] .drawer')
    const panelFocusSpy = vi.spyOn(panel, 'focus')
    vi.advanceTimersByTime(60)
    expect(panelFocusSpy).toHaveBeenCalledWith({ preventScroll: true })

    await wrapper.setProps({ modelValue: false })
    await nextTick()
    expect(openerFocusSpy).toHaveBeenCalledWith({ preventScroll: true })
  })

  it('awaits async beforeClose guard across escape, close, backdrop, and cancel reasons', async () => {
    const onUpdate = vi.fn()
    const onClose = vi.fn()
    const beforeClose = vi.fn()
      .mockResolvedValueOnce(false)
      .mockResolvedValueOnce(false)
      .mockResolvedValueOnce(true)

    track(mount(BaseDrawer, {
      attachTo: document.body,
      props: {
        modelValue: true,
        title: 'Guarded Drawer',
        showFooter: true,
        closeOnClickModal: false,
        beforeClose,
        'onUpdate:modelValue': onUpdate,
        onClose,
      },
    }))
    await nextTick()

    // Backdrop click ignored when closeOnClickModal is false
    document.querySelector('.drawer-backdrop').click()
    await nextTick()
    expect(beforeClose).not.toHaveBeenCalled()

    // Escape delegates to beforeClose even when closeOnClickModal is false
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }))
    await nextTick()
    await Promise.resolve()
    expect(beforeClose).toHaveBeenNthCalledWith(1, 'escape')
    expect(onUpdate).not.toHaveBeenCalled()

    // Cancel button in default footer delegates to beforeClose('cancel')
    document.querySelector('.drawer__footer .btn--secondary').click()
    await nextTick()
    await Promise.resolve()
    expect(beforeClose).toHaveBeenNthCalledWith(2, 'cancel')
    expect(onUpdate).not.toHaveBeenCalled()

    // Close button resolves true -> emits close and update:modelValue(false)
    document.querySelector('.drawer__close').click()
    await nextTick()
    await Promise.resolve()
    expect(beforeClose).toHaveBeenNthCalledWith(3, 'close')
    expect(onClose).toHaveBeenCalledWith('close')
    expect(onUpdate).toHaveBeenCalledWith(false)
  })

  it('blocks Escape when closeOnClickModal is false and no beforeClose is provided, and respects preventClose', async () => {
    const onUpdate = vi.fn()
    const wrapper = track(mount(BaseDrawer, {
      attachTo: document.body,
      props: {
        modelValue: true,
        title: 'Protected Drawer',
        closeOnClickModal: false,
        'onUpdate:modelValue': onUpdate,
      },
    }))
    await nextTick()

    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }))
    await nextTick()
    expect(onUpdate).not.toHaveBeenCalled()

    await wrapper.setProps({ closeOnClickModal: true, preventClose: true, showFooter: true })
    await nextTick()
    expect(document.querySelector('.drawer__close').disabled).toBe(true)
    document.querySelector('.drawer__close').click()
    document.querySelector('.drawer-backdrop').click()
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }))
    await nextTick()
    expect(onUpdate).not.toHaveBeenCalled()
  })

  it('renders built-in labels in en-US with zero leaked Chinese characters', async () => {
    setLocale('en-US', { persist: false })
    track(mount(BaseDrawer, {
      attachTo: document.body,
      props: {
        modelValue: true,
        title: 'Detail Inspector',
        subtitle: 'Inspect payload',
        showFooter: true,
        dataTest: 'en-drawer',
      },
      slots: {
        default: '<p>Clean English content</p>',
      },
    }))
    await nextTick()

    const backdrop = document.querySelector('[data-test="en-drawer"]')
    const closeBtn = backdrop.querySelector('.drawer__close')
    expect(closeBtn.getAttribute('aria-label')).toBe('Close')
    expect(backdrop.textContent).not.toMatch(/[\u4e00-\u9fff]/)
  })

  it('exposes resetBodyScroll to reset the scrollable drawer body to top', async () => {
    const wrapper = track(mount(BaseDrawer, {
      attachTo: document.body,
      props: {
        modelValue: true,
        title: 'Scrollable Drawer',
        dataTest: 'scroll-reset-drawer',
      },
      slots: {
        default: '<div style="height: 2000px">Long content</div>',
      },
    }))
    await nextTick()

    const body = document.querySelector('[data-test="scroll-reset-drawer"] .drawer__body')
    expect(body).not.toBeNull()
    body.scrollTop = 240
    expect(body.scrollTop).toBe(240)

    wrapper.vm.resetBodyScroll()
    expect(body.scrollTop).toBe(0)
  })
})
