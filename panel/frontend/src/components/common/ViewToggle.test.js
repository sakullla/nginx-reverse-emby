import { afterEach, beforeEach, describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import ViewToggle from './ViewToggle.vue'
import { setLocale } from '../../i18n'
import { collectLeakedChinese } from '../../test/zeroLeak'

describe('ViewToggle', () => {
  beforeEach(() => {
    setLocale('zh-CN', { persist: false })
  })

  afterEach(() => {
    setLocale('zh-CN', { persist: false })
  })

  it('switches between list and card without resetting the host layout preference', async () => {
    const wrapper = mount(ViewToggle, { props: { view: 'card' } })
    const list = wrapper.get('[aria-label="列表视图"]')
    const cards = wrapper.get('[aria-label="卡片视图"]')
    expect(list.attributes('aria-pressed')).toBe('false')
    expect(cards.attributes('aria-pressed')).toBe('true')
    await list.trigger('click')
    expect(wrapper.emitted('update:view')).toEqual([['list']])
    await wrapper.setProps({ view: 'list' })
    expect(cards.attributes('aria-pressed')).toBe('false')
    expect(list.attributes('aria-pressed')).toBe('true')
    await cards.trigger('click')
    expect(wrapper.emitted('update:view').at(-1)).toEqual(['card'])
    await wrapper.setProps({ cardValue: 'monitor' })
    await cards.trigger('click')
    expect(wrapper.emitted('update:view').at(-1)).toEqual(['monitor'])
    wrapper.unmount()
  })

  it('switches title and aria-label to English in en-US with zero leaked Chinese', async () => {
    setLocale('en-US', { persist: false })
    const wrapper = mount(ViewToggle, { props: { view: 'list' } })
    await nextTick()

    const list = wrapper.get('[aria-label="List View"]')
    const cards = wrapper.get('[aria-label="Card View"]')
    expect(cards.attributes('title')).toBe('Card View')
    expect(cards.attributes('aria-label')).toBe('Card View')
    expect(cards.attributes('aria-pressed')).toBe('false')

    expect(list.attributes('title')).toBe('List View')
    expect(list.attributes('aria-label')).toBe('List View')
    expect(list.attributes('aria-pressed')).toBe('true')
    expect(list.classes()).toContain('active')

    await cards.trigger('click')
    expect(wrapper.emitted('update:view')).toEqual([['card']])
    expect(collectLeakedChinese(wrapper.element)).toEqual([])
    wrapper.unmount()
  })
})
