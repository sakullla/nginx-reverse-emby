import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { setLocale } from '../../../i18n'
import { collectLeakedChinese } from '../../../test/zeroLeak'
import ServiceSavedViews from './ServiceSavedViews.vue'
import { readSavedViews, saveView } from './savedViews.js'

// The panel is right-anchored to the "More" menu that opens it and must shift
// back inside the viewport (1rem inset) instead of being cut off at an edge.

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
  await wrapper.vm.open()
  await flushPromises()
  return wrapper
}

describe('ServiceSavedViews panel placement', () => {
  it('undoes deletion with the original filters and explains when updating the same name', async () => {
    saveView('Media', { kind: 'web', tag: 'home', page_size: '100' })
    const wrapper = await openPanel()
    const apply = wrapper.get('[data-testid="services-view-apply-Media"]')
    expect(apply.text()).toContain('100 条/页')
    expect(document.activeElement).toBe(apply.element)
    await wrapper.get('[data-testid="services-view-delete-Media"]').trigger('click')
    expect(readSavedViews()).toEqual([])
    await wrapper.get('[role="status"] button').trigger('click')
    expect(readSavedViews()[0]).toMatchObject({ name: 'Media', query: { kind: 'web', tag: 'home', page_size: '100' } })
    await wrapper.get('input').setValue('Media')
    expect(wrapper.get('[type="submit"]').text()).toBe('更新')
    await wrapper.get('form').trigger('submit')
    expect(readSavedViews()).toHaveLength(1)
    expect(readSavedViews()[0].query).toEqual({})
    wrapper.unmount()
  })

  it('keeps the draft and existing view on storage errors and allows retry', async () => {
    saveView('Keep', { status: 'failed' })
    const wrapper = await openPanel()
    const write = vi.spyOn(localStorage, 'setItem').mockImplementation(() => { throw new Error('quota') })
    await wrapper.get('[data-testid="services-view-delete-Keep"]').trigger('click')
    expect(wrapper.get('[role="alert"]').text()).toContain('存储权限')
    expect(wrapper.get('[data-testid="services-view-apply-Keep"]').exists()).toBe(true)
    await wrapper.get('input').setValue('New view')
    await wrapper.get('form').trigger('submit')
    expect(wrapper.get('input').element.value).toBe('New view')
    expect(wrapper.find('[data-testid="services-view-apply-New view"]').exists()).toBe(false)
    expect(wrapper.get('[role="alert"]').text()).toContain('可用空间')
    write.mockRestore()
    await wrapper.get('form').trigger('submit')
    expect(readSavedViews().map(({ name }) => name)).toEqual(['New view', 'Keep'])
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
    wrapper.unmount()
  })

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
    // Only a keyboard or button close asks for the focus back.
    document.body.dispatchEvent(new Event('pointerdown', { bubbles: true }))
    await flushPromises()
    expect(wrapper.find('[data-testid="services-saved-views-panel"]').exists()).toBe(false)
    await wrapper.vm.open()
    await flushPromises()
    expect(wrapper.get('[data-testid="services-saved-views-panel"]').attributes('style')).toBeUndefined()
    await wrapper.get('[data-testid="services-view-name"]').trigger('keydown', { key: 'Escape' })
    expect(wrapper.find('[data-testid="services-saved-views-panel"]').exists()).toBe(false)
    expect(wrapper.emitted('close')).toEqual([[false], [true]])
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
    await filteredWrapper.vm.open()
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
