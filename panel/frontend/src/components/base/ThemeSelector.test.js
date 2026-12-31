import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { h, nextTick } from 'vue'
import { ThemeProvider } from '../../context/ThemeContext'
import { setLocale } from '../../i18n'
import ThemeSelector from './ThemeSelector.vue'

let wrapper

function mountSelector() {
  wrapper = mount(ThemeProvider, {
    attachTo: document.body,
    slots: {
      default: () => h('div', [
        h(ThemeSelector),
        h('button', { id: 'outside-btn', type: 'button' }, '外部按钮'),
      ]),
    },
  })
  return wrapper
}

beforeEach(() => {
  localStorage.clear()
  document.documentElement.removeAttribute('data-theme')
  document.documentElement.removeAttribute('data-accent')
})

afterEach(() => {
  wrapper?.unmount()
  wrapper = null
  document.body.innerHTML = ''
  vi.restoreAllMocks()
})

describe('ThemeSelector', () => {
  it('supports ArrowDown/ArrowUp/Home/End roving focus, active item focus on open, and Escape restore', async () => {
    localStorage.setItem('theme', 'business-dark')
    const w = mountSelector()
    const trigger = w.get('.theme-trigger')

    await trigger.trigger('click')
    await nextTick()

    const items = w.findAll('[role="menuitemradio"]')
    expect(items.length).toBeGreaterThan(2)
    expect(document.activeElement).toBe(items[2].element)
    expect(items[2].attributes('aria-checked')).toBe('true')

    await items[2].trigger('keydown', { key: 'ArrowDown' })
    expect(document.activeElement).toBe(items[3].element)

    await items[3].trigger('keydown', { key: 'Home' })
    expect(document.activeElement).toBe(items[0].element)

    await items[0].trigger('keydown', { key: 'End' })
    expect(document.activeElement).toBe(items.at(-1).element)

    await items.at(-1).trigger('keydown', { key: 'ArrowUp' })
    expect(document.activeElement).toBe(items.at(-2).element)

    await items.at(-2).trigger('keydown', { key: 'Escape' })
    await nextTick()
    expect(w.find('[role="menu"]').exists()).toBe(false)
    expect(document.activeElement).toBe(trigger.element)
  })

  it('closes when focus moves outside the selector', async () => {
    const w = mountSelector()
    const trigger = w.get('.theme-trigger')
    await trigger.trigger('click')
    await nextTick()
    expect(w.find('[role="menu"]').exists()).toBe(true)

    const outside = w.get('#outside-btn').element
    await w.get('.theme-selector').trigger('focusout', { relatedTarget: outside })
    await nextTick()
    expect(w.find('[role="menu"]').exists()).toBe(false)
  })

  it('groups mode and accent options and applies each choice with its own checked state', async () => {
    localStorage.setItem('theme', 'light')
    const w = mountSelector()
    await w.get('.theme-trigger').trigger('click')
    await nextTick()

    const groups = w.findAll('[role="group"]')
    expect(groups.map((group) => group.attributes('aria-label'))).toEqual(['外观模式', '主题配色'])
    expect(w.get('[data-theme-option="light"]').attributes('aria-checked')).toBe('true')
    expect(w.get('[data-accent-option="blue"]').attributes('aria-checked')).toBe('true')

    await w.get('[data-accent-option="green"]').trigger('click')
    await nextTick()
    expect(w.find('[role="menu"]').exists()).toBe(false)
    expect(document.documentElement.getAttribute('data-accent')).toBe('green')
    expect(document.documentElement.getAttribute('data-theme')).toBe('light')
    expect(document.activeElement).toBe(w.get('.theme-trigger').element)

    await w.get('.theme-trigger').trigger('click')
    await nextTick()
    expect(w.get('[data-accent-option="green"]').attributes('aria-checked')).toBe('true')
    await w.get('[data-theme-option="dark"]').trigger('click')
    expect(document.documentElement.getAttribute('data-theme')).toBe('dark')
    expect(localStorage.getItem('theme')).toBe('dark')
    expect(localStorage.getItem('theme_accent')).toBe('green')
  })

  it.each([
    ['zh-CN', ['靛蓝', '翠青', '极简紫', '暖琥珀', '石墨']],
    ['en-US', ['Indigo', 'Emerald', 'Violet', 'Amber', 'Graphite']],
  ])('lists the five themes by name in %s', async (locale, names) => {
    setLocale(locale, { persist: false })
    try {
      const w = mountSelector()
      await w.get('.theme-trigger').trigger('click')
      await nextTick()
      expect(w.findAll('[data-accent-option]').map((item) => item.text())).toEqual(names)
    } finally {
      setLocale('zh-CN', { persist: false })
    }
  })

  it('renders safely when mounted without ThemeProvider', () => {
    const standalone = mount(ThemeSelector)
    expect(standalone.find('.theme-selector').exists()).toBe(false)
    standalone.unmount()
  })
})
