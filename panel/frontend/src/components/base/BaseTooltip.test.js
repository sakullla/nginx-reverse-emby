import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import BaseTooltip from './BaseTooltip.vue'

let wrapper
afterEach(() => {
  wrapper?.unmount()
  document.body.innerHTML = ''
  vi.useRealTimers()
})

describe('BaseTooltip', () => {
  it('describes the focusable trigger and shows on focus, hides on Escape', async () => {
    wrapper = mount(BaseTooltip, {
      attachTo: document.body,
      props: { content: '提示用于补充说明' },
      slots: { default: '<button type="button">悬停</button>' },
    })
    const button = wrapper.get('button')
    const describedBy = button.attributes('aria-describedby')
    expect(describedBy).toBeTruthy()

    await button.trigger('focusin')
    await flushPromises()
    const tip = document.getElementById(describedBy)
    expect(tip.getAttribute('role')).toBe('tooltip')
    expect(tip.textContent).toBe('提示用于补充说明')

    await button.trigger('keydown', { key: 'Escape' })
    await flushPromises()
    expect(document.getElementById(describedBy)).toBeNull()
  })

  it('waits for the hover delay before showing', async () => {
    vi.useFakeTimers()
    wrapper = mount(BaseTooltip, {
      attachTo: document.body,
      props: { content: 'tip', delay: 200 },
      slots: { default: '<button type="button">x</button>' },
    })
    await wrapper.get('.base-tooltip-anchor').trigger('mouseenter')
    expect(document.querySelector('[role="tooltip"]')).toBeNull()
    vi.advanceTimersByTime(220)
    await flushPromises()
    expect(document.querySelector('[role="tooltip"]')).not.toBeNull()
    await wrapper.get('.base-tooltip-anchor').trigger('mouseleave')
    expect(document.querySelector('[role="tooltip"]')).toBeNull()
  })
})
