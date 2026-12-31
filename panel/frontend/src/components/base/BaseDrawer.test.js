import { afterEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import BaseDrawer from './BaseDrawer.vue'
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
})
