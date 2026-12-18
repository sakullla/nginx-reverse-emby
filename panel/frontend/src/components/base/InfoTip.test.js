import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { setLocale } from '../../i18n'
import InfoTip from './InfoTip.vue'

let wrapper
afterEach(() => {
  wrapper?.unmount()
  wrapper = null
  document.body.innerHTML = ''
  vi.useRealTimers()
  setLocale('zh-CN', { persist: false })
})

function mountTip(props = {}) {
  wrapper = mount(InfoTip, {
    attachTo: document.body,
    props: { content: '后端地址是入口节点能访问到的地址', ...props },
  })
  return wrapper
}

describe('InfoTip', () => {
  it('renders an accessible "i" button that is closed by default', () => {
    mountTip({ label: '后端地址说明' })
    const trigger = wrapper.get('[data-testid="info-tip-trigger"]')
    expect(trigger.attributes('type')).toBe('button')
    expect(trigger.attributes('aria-label')).toBe('后端地址说明')
    expect(trigger.attributes('aria-expanded')).toBe('false')
    expect(wrapper.find('[data-testid="info-tip-bubble"]').exists()).toBe(false)
  })

  it('falls back to a localized label', () => {
    setLocale('en-US', { persist: false })
    mountTip()
    expect(wrapper.get('[data-testid="info-tip-trigger"]').attributes('aria-label')).toBe('More info')
  })

  it('shows on keyboard focus as a tooltip that describes the trigger, and Escape closes it', async () => {
    mountTip()
    const trigger = wrapper.get('[data-testid="info-tip-trigger"]')
    await trigger.trigger('focus')
    await flushPromises()

    const bubble = wrapper.get('[data-testid="info-tip-bubble"]')
    expect(bubble.attributes('role')).toBe('tooltip')
    expect(bubble.text()).toContain('后端地址是入口节点能访问到的地址')
    expect(trigger.attributes('aria-describedby')).toBe(bubble.attributes('id'))
    expect(trigger.attributes('aria-expanded')).toBe('true')

    await trigger.trigger('keydown', { key: 'Escape' })
    await flushPromises()
    expect(wrapper.find('[data-testid="info-tip-bubble"]').exists()).toBe(false)
    expect(trigger.attributes('aria-expanded')).toBe('false')
  })

  it('pins on click (touch) and unpins on a second click', async () => {
    mountTip()
    const trigger = wrapper.get('[data-testid="info-tip-trigger"]')
    await trigger.trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="info-tip-bubble"]').exists()).toBe(true)

    await trigger.trigger('mouseleave')
    await flushPromises()
    expect(wrapper.find('[data-testid="info-tip-bubble"]').exists()).toBe(true)

    await trigger.trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="info-tip-bubble"]').exists()).toBe(false)
  })

  it('closes on an outside pointer press', async () => {
    mountTip()
    await wrapper.get('[data-testid="info-tip-trigger"]').trigger('click')
    await flushPromises()
    document.body.dispatchEvent(new Event('pointerdown', { bubbles: true }))
    await flushPromises()
    expect(wrapper.find('[data-testid="info-tip-bubble"]').exists()).toBe(false)
  })

  it('waits for the hover delay before showing', async () => {
    vi.useFakeTimers()
    mountTip({ delay: 200 })
    await wrapper.trigger('mouseenter')
    expect(wrapper.find('[data-testid="info-tip-bubble"]').exists()).toBe(false)
    vi.advanceTimersByTime(200)
    await flushPromises()
    expect(wrapper.find('[data-testid="info-tip-bubble"]').exists()).toBe(true)
  })

  it('offers a reachable "learn more" link inside a labelled dialog bubble', async () => {
    mountTip({ learnMoreHref: 'https://example.com/docs', label: '说明' })
    await wrapper.get('[data-testid="info-tip-trigger"]').trigger('click')
    await flushPromises()
    const bubble = wrapper.get('[data-testid="info-tip-bubble"]')
    expect(bubble.attributes('role')).toBe('dialog')
    expect(bubble.attributes('aria-label')).toBe('说明')
    const link = bubble.get('a')
    expect(link.attributes('href')).toBe('https://example.com/docs')
    expect(link.attributes('rel')).toBe('noopener noreferrer')
    expect(link.text()).toBe('了解更多')

    // Moving focus from the trigger to the link keeps the bubble open.
    await wrapper.get('.info-tip').trigger('focusout', { relatedTarget: link.element })
    await flushPromises()
    expect(wrapper.find('[data-testid="info-tip-bubble"]').exists()).toBe(true)
  })

  it('stays closed when there is nothing to show', async () => {
    mountTip({ content: '' })
    await wrapper.get('[data-testid="info-tip-trigger"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="info-tip-bubble"]').exists()).toBe(false)
  })
})
