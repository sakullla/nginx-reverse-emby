import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest'
import { defineComponent, h, nextTick } from 'vue'
import { mount } from '@vue/test-utils'

import { ThemeProvider, accents, normalizeThemePreference, resolveThemePreference, themes, useOptionalTheme, useTheme } from './ThemeContext.js'

const Harness = defineComponent({
  setup() {
    const { currentThemeId, resolvedTheme, setTheme, setAccent, themes } = useTheme()
    return () => h('div', [
      h('button', {
        id: 'theme-button',
        'data-current-theme': currentThemeId.value,
        'data-resolved-theme': resolvedTheme.value,
        'data-theme-count': themes.length,
        onClick: () => setTheme('dark')
      }),
      h('button', { id: 'accent-button', onClick: () => setAccent('sakura') }),
      h('button', { id: 'legacy-button', onClick: () => setTheme('neko-dark') })
    ])
  }
})

function mountProvider() {
  return mount(ThemeProvider, {
    slots: {
      default: () => h(Harness)
    }
  })
}

function stubScheme(dark) {
  const listeners = new Set()
  const media = {
    matches: dark,
    addEventListener: (_, fn) => listeners.add(fn),
    removeEventListener: (_, fn) => listeners.delete(fn)
  }
  vi.stubGlobal('matchMedia', vi.fn(() => media))
  return {
    flip(next) {
      media.matches = next
      listeners.forEach((fn) => fn({ matches: next }))
    }
  }
}

describe('ThemeContext', () => {
  beforeEach(() => {
    localStorage.clear()
    document.documentElement.removeAttribute('data-theme')
    document.documentElement.removeAttribute('data-accent')
  })

  afterEach(() => {
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
  })

  it('offers system/light/dark modes and accent variants', () => {
    expect(themes.map((theme) => theme.id)).toEqual(['system', 'light', 'dark'])
    expect(accents.map((accent) => accent.id)).toEqual(['indigo', 'sakura', 'green', 'ocean'])
  })

  it('follows the OS scheme by default without persisting', () => {
    const scheme = stubScheme(true)
    const wrapper = mountProvider()

    expect(wrapper.get('#theme-button').attributes('data-current-theme')).toBe('system')
    expect(document.documentElement.getAttribute('data-theme')).toBe('dark')
    expect(document.documentElement.getAttribute('data-accent')).toBe('indigo')
    expect(localStorage.getItem('theme')).toBeNull()

    scheme.flip(false)
    expect(document.documentElement.getAttribute('data-theme')).toBe('light')
  })

  it('keeps an existing v2 preference', () => {
    stubScheme(false)
    localStorage.setItem('theme', 'dark')
    localStorage.setItem('theme_accent', 'green')
    mountProvider()
    expect(document.documentElement.getAttribute('data-theme')).toBe('dark')
    expect(document.documentElement.getAttribute('data-accent')).toBe('green')
  })

  it.each([
    ['business', 'light', 'indigo'],
    ['business-dark', 'dark', 'indigo'],
    ['fresh-green', 'light', 'green'],
    ['sakura-day', 'light', 'sakura'],
    ['sakura-night', 'dark', 'sakura'],
    ['neko-dark', 'dark', 'ocean'],
    ['midnight', 'dark', 'sakura'],
  ])('maps the retired theme id %s to %s + %s and migrates storage', (legacy, mode, accent) => {
    stubScheme(false)
    localStorage.setItem('theme', legacy)
    const wrapper = mountProvider()

    expect(wrapper.get('#theme-button').attributes('data-current-theme')).toBe(mode)
    expect(document.documentElement.getAttribute('data-theme')).toBe(mode)
    expect(document.documentElement.getAttribute('data-accent')).toBe(accent)
    expect(localStorage.getItem('theme')).toBe(mode)
    expect(localStorage.getItem('theme_accent')).toBe(accent)
  })

  it('resolves preference ids without throwing on unknown values', () => {
    expect(normalizeThemePreference('neko-dark')).toBe('dark')
    expect(normalizeThemePreference('light')).toBe('light')
    expect(normalizeThemePreference('unknown')).toBe('system')
    expect(resolveThemePreference('sakura')).toEqual({ mode: 'light', accent: 'sakura' })
  })

  it('persists explicit mode and accent changes', async () => {
    stubScheme(false)
    const wrapper = mountProvider()

    await wrapper.get('#theme-button').trigger('click')
    await nextTick()
    expect(document.documentElement.getAttribute('data-theme')).toBe('dark')
    expect(localStorage.getItem('theme')).toBe('dark')

    await wrapper.get('#accent-button').trigger('click')
    expect(document.documentElement.getAttribute('data-accent')).toBe('sakura')
    expect(localStorage.getItem('theme_accent')).toBe('sakura')
  })

  it('accepts retired ids through setTheme for older call sites', async () => {
    stubScheme(false)
    const wrapper = mountProvider()
    await wrapper.get('#legacy-button').trigger('click')
    expect(document.documentElement.getAttribute('data-theme')).toBe('dark')
    expect(document.documentElement.getAttribute('data-accent')).toBe('ocean')
  })

  it('exports useOptionalTheme returning null outside ThemeProvider and context inside ThemeProvider', () => {
    stubScheme(false)
    let standaloneValue = 'unset'
    const Standalone = defineComponent({
      setup() {
        standaloneValue = useOptionalTheme()
        return () => h('div')
      }
    })
    const w1 = mount(Standalone)
    expect(standaloneValue).toBeNull()
    w1.unmount()

    let providedValue = null
    const Provided = defineComponent({
      setup() {
        providedValue = useOptionalTheme()
        return () => h('div')
      }
    })
    const w2 = mount(ThemeProvider, {
      slots: { default: () => h(Provided) }
    })
    expect(providedValue).not.toBeNull()
    expect(typeof providedValue.setTheme).toBe('function')
    expect(typeof providedValue.setAccent).toBe('function')
    w2.unmount()
  })
})
