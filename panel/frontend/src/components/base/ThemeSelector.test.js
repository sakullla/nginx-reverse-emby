import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { h, nextTick } from 'vue'
import { ThemeProvider } from '../../context/ThemeContext'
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

  it('renders safely when mounted without ThemeProvider', () => {
    const standalone = mount(ThemeSelector)
    expect(standalone.find('.theme-selector').exists()).toBe(false)
    standalone.unmount()
  })
})
