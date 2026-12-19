import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import ServiceSavedViews from './ServiceSavedViews.vue'

// The panel is right-anchored to the trigger. On phones the trigger becomes
// icon-only and can sit left of the panel width, so the panel must shift back
// inside the viewport (1rem inset) instead of being cut off at the left edge.

const PANEL_WIDTH = 338

function stubPanelRect(left) {
  return vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(function rect() {
    if (this.classList?.contains('svc-views__panel')) {
      return { left, right: left + PANEL_WIDTH, top: 0, bottom: 200, width: PANEL_WIDTH, height: 200, x: left, y: 0 }
    }
    return { left: 0, right: 0, top: 0, bottom: 0, width: 0, height: 0, x: 0, y: 0 }
  })
}

let originalWidth

beforeEach(() => {
  localStorage.clear()
  originalWidth = window.innerWidth
  Object.defineProperty(window, 'innerWidth', { configurable: true, value: 390 })
})

afterEach(() => {
  vi.restoreAllMocks()
  Object.defineProperty(window, 'innerWidth', { configurable: true, value: originalWidth })
})

async function openPanel() {
  const wrapper = mount(ServiceSavedViews, { props: { query: {} }, attachTo: document.body })
  await wrapper.get('[data-testid="services-saved-views-trigger"]').trigger('click')
  await flushPromises()
  return wrapper
}

describe('ServiceSavedViews panel placement', () => {
  it('shifts a panel cut off at the left edge back inside the viewport', async () => {
    stubPanelRect(-48)
    const wrapper = await openPanel()
    const panel = wrapper.get('[data-testid="services-saved-views-panel"]')
    expect(panel.attributes('style')).toContain('translateX(64px)')
    wrapper.unmount()
  })

  it('shifts a panel overflowing the right edge back inside the viewport', async () => {
    stubPanelRect(60)
    const wrapper = await openPanel()
    const panel = wrapper.get('[data-testid="services-saved-views-panel"]')
    // 390 - 16 - (60 + 338) = -24
    expect(panel.attributes('style')).toContain('translateX(-24px)')
    wrapper.unmount()
  })

  it('leaves a panel that already fits untouched and resets on close', async () => {
    stubPanelRect(30)
    const wrapper = await openPanel()
    expect(wrapper.get('[data-testid="services-saved-views-panel"]').attributes('style')).toBeUndefined()
    await wrapper.get('[data-testid="services-saved-views-trigger"]').trigger('click')
    expect(wrapper.find('[data-testid="services-saved-views-panel"]').exists()).toBe(false)
    wrapper.unmount()
  })
})
