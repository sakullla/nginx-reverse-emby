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

  it('renders localized labels in zh-CN by default and emits update:view', async () => {
    const wrapper = mount(ViewToggle, { props: { view: 'card' } })
    const buttons = wrapper.findAll('button.view-toggle__btn')
    expect(buttons).toHaveLength(2)

    expect(buttons[0].attributes('title')).toBe('卡片视图')
    expect(buttons[0].attributes('aria-label')).toBe('卡片视图')
    expect(buttons[0].attributes('aria-pressed')).toBe('true')
    expect(buttons[0].classes()).toContain('active')

    expect(buttons[1].attributes('title')).toBe('列表视图')
    expect(buttons[1].attributes('aria-label')).toBe('列表视图')
    expect(buttons[1].attributes('aria-pressed')).toBe('false')

    await buttons[1].trigger('click')
    expect(wrapper.emitted('update:view')).toEqual([['list']])

    await buttons[0].trigger('click')
    expect(wrapper.emitted('update:view')).toEqual([['list'], ['card']])
  })

  it('switches title and aria-label to English in en-US with zero leaked Chinese', async () => {
    setLocale('en-US', { persist: false })
    const wrapper = mount(ViewToggle, { props: { view: 'list' } })
    await nextTick()

    const buttons = wrapper.findAll('button.view-toggle__btn')
    expect(buttons[0].attributes('title')).toBe('Card View')
    expect(buttons[0].attributes('aria-label')).toBe('Card View')
    expect(buttons[0].attributes('aria-pressed')).toBe('false')

    expect(buttons[1].attributes('title')).toBe('List View')
    expect(buttons[1].attributes('aria-label')).toBe('List View')
    expect(buttons[1].attributes('aria-pressed')).toBe('true')
    expect(buttons[1].classes()).toContain('active')

    expect(collectLeakedChinese(wrapper.element)).toEqual([])
  })
})
