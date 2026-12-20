import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { setLocale } from '../../../i18n'
import { collectLeakedChinese } from '../../../test/zeroLeak'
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
  setLocale('zh-CN', { persist: false })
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

  it('shows a helpful hint when no filters are active and previews active filters when present', async () => {
    stubPanelRect(30)
    const emptyWrapper = await openPanel()
    expect(emptyWrapper.find('[data-testid="services-view-no-filters-hint"]').exists()).toBe(true)
    expect(emptyWrapper.find('[data-testid="services-view-current-summary"]').exists()).toBe(false)
    expect(emptyWrapper.find('[data-testid="services-view-name"]').exists()).toBe(true)
    expect(emptyWrapper.find('[data-testid="services-view-save"]').exists()).toBe(true)
    emptyWrapper.unmount()

    const filteredWrapper = mount(ServiceSavedViews, {
      props: { query: { kind: 'web', q: 'emby' }, labels: {} },
      attachTo: document.body
    })
    await filteredWrapper.get('[data-testid="services-saved-views-trigger"]').trigger('click')
    await flushPromises()
    expect(filteredWrapper.find('[data-testid="services-view-no-filters-hint"]').exists()).toBe(false)
    expect(filteredWrapper.get('[data-testid="services-view-current-summary"]').text()).toContain('emby')
    filteredWrapper.unmount()

    setLocale('en-US', { persist: false })
    const enWrapper = await openPanel()
    expect(enWrapper.get('[data-testid="services-view-no-filters-hint"]').text()).toContain('No filters active')
    expect(collectLeakedChinese(enWrapper.element)).toEqual([])
    enWrapper.unmount()
  })
})
