import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest'
import { defineComponent, h, nextTick } from 'vue'
import { mount } from '@vue/test-utils'

import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

import { DEFAULT_ACCENT, LEGACY_ACCENT_MAP, LEGACY_THEME_MAP, ThemeProvider, accents, normalizeAccent, normalizeThemePreference, resolveThemePreference, themes, useOptionalTheme, useTheme } from './ThemeContext.js'
import { AA, contrast as tokenContrast, parseColor, parseThemeTokens, resolve, rgbOf } from '../styles/themeTokens.mjs'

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
      h('button', { id: 'accent-button', onClick: () => setAccent('violet') }),
      h('button', { id: 'legacy-accent-button', onClick: () => setAccent('sakura') }),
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
    document.head.innerHTML = '<meta name="theme-color" content="">'
  })

  afterEach(() => {
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
  })

  it('keeps the selected accent and theme previews in sync when the system switches schemes', async () => {
    const scheme = stubScheme(false)
    const { default: SettingsGeneral } = await import('../components/settings/SettingsGeneral.vue')
    const wrapper = mount(ThemeProvider, { slots: { default: () => h(SettingsGeneral) } })
    try {
      await wrapper.get('[data-testid="theme-mode-system"]').trigger('click')
      const choices = wrapper.findAll('[data-accent-option]')
      expect(choices.map(option => option.attributes('data-accent-option'))).toEqual(accents.map(accent => accent.id))
      await wrapper.get('[data-accent-option="green"]').trigger('click')
      expect(document.documentElement.dataset.accent).toBe('green')
      expect(wrapper.get('[data-accent-option="green"]').attributes('aria-pressed')).toBe('true')
      expect(wrapper.get('[data-accent-option="blue"]').attributes('aria-pressed')).toBe('false')
      expect(wrapper.get('[data-testid="theme-mode-light"] [data-accent]').attributes('data-accent')).toBe('green')
      expect(wrapper.get('[data-testid="theme-mode-dark"] [data-accent]').attributes('data-accent')).toBe('green')
      for (const option of choices) {
        expect(option.get('[data-accent]').attributes('data-accent')).toBe(option.attributes('data-accent-option'))
        expect(option.get('[data-theme]').attributes('data-theme')).toBe('light')
      }
      scheme.flip(true)
      await nextTick()
      expect(document.documentElement.dataset.theme).toBe('dark')
      expect(document.documentElement.dataset.accent).toBe('green')
      for (const option of choices) {
        expect(option.get('[data-theme]').attributes('data-theme')).toBe('dark')
      }
    } finally {
      wrapper.unmount()
    }
  })

  it('SettingsGeneral theme studio previews omit aurora atmosphere glows and multi-hue gradients', () => {
    const source = fs.readFileSync(path.join(frontendRoot, 'src/components/settings/SettingsGeneral.vue'), 'utf8')
    expect(source).not.toContain('--gradient-atmosphere')
    expect(source).not.toContain('--gradient-brand')
    expect(source).not.toContain('--gradient-btn-primary')
    expect(source).toContain('background: var(--color-bg-canvas);')
    expect(source).toContain('background: var(--color-button-bg);')
  })

  it('offers system/light/dark modes and five themes with blue (Indigo) as default', () => {
    expect(themes.map((theme) => theme.id)).toEqual(['system', 'light', 'dark'])
    expect(accents.map((accent) => accent.id)).toEqual(['blue', 'green', 'violet', 'orange', 'graphite'])
    expect(DEFAULT_ACCENT).toBe('blue')
  })

  it('maps retired accent ids onto the current accents', () => {
    expect(LEGACY_ACCENT_MAP).toEqual({ indigo: 'blue', ocean: 'blue', sakura: 'orange' })
    expect(normalizeAccent('indigo')).toBe('blue')
    expect(normalizeAccent('ocean')).toBe('blue')
    expect(normalizeAccent('sakura')).toBe('orange')
    expect(normalizeAccent('green')).toBe('green')
    expect(normalizeAccent('violet')).toBe('violet')
    expect(normalizeAccent('unknown')).toBe('blue')
    expect(normalizeAccent(null)).toBe('blue')
    const accentIds = accents.map((accent) => accent.id)
    for (const legacy of Object.values(LEGACY_THEME_MAP)) {
      expect(accentIds).toContain(legacy.accent)
    }
  })

  it.each([
    ['indigo', 'blue'],
    ['ocean', 'blue'],
    ['sakura', 'orange'],
    ['green', 'green']
  ])('migrates a stored theme_accent %s to %s', (stored, expected) => {
    stubScheme(false)
    localStorage.setItem('theme', 'light')
    localStorage.setItem('theme_accent', stored)
    mountProvider()
    expect(document.documentElement.getAttribute('data-theme')).toBe('light')
    expect(document.documentElement.getAttribute('data-accent')).toBe(expected)
    expect(localStorage.getItem('theme_accent')).toBe(expected)
    expect(localStorage.getItem('theme')).toBe('light')
  })

  it.each([null, '', 'unknown', 'constructor', '__proto__', 'toString', 'hasOwnProperty'])('falls back to blue for the stored accent %s', (stored) => {
    stubScheme(false)
    localStorage.setItem('theme', 'light')
    if (stored !== null) localStorage.setItem('theme_accent', stored)
    mountProvider()
    expect(document.documentElement.getAttribute('data-accent')).toBe('blue')
    expect(normalizeAccent(stored)).toBe('blue')
    expect(resolveThemePreference(stored)).toEqual({ mode: 'system', accent: null })
  })

  it.each(accents.map((accent) => accent.id))('keeps the stored theme id %s unchanged', (id) => {
    stubScheme(false)
    localStorage.setItem('theme_accent', id)
    mountProvider()
    expect(document.documentElement.getAttribute('data-accent')).toBe(id)
    expect(localStorage.getItem('theme_accent')).toBe(id)
  })

  it('updates theme-color when the theme, the mode or the system scheme changes', async () => {
    const scheme = stubScheme(false)
    const color = () => document.querySelector('meta[name="theme-color"]').content
    const canvas = (id) => accents.find((accent) => accent.id === id).canvas
    const wrapper = mountProvider()
    expect(color()).toBe(canvas('blue').light)
    scheme.flip(true)
    expect(color()).toBe(canvas('blue').dark)
    scheme.flip(false)
    await wrapper.get('#accent-button').trigger('click')
    expect(color()).toBe(canvas('violet').light)
    await wrapper.get('#theme-button').trigger('click')
    expect(color()).toBe(canvas('violet').dark)
  })

  it('follows the OS scheme by default without persisting', () => {
    const scheme = stubScheme(true)
    const wrapper = mountProvider()

    expect(wrapper.get('#theme-button').attributes('data-current-theme')).toBe('system')
    expect(document.documentElement.getAttribute('data-theme')).toBe('dark')
    expect(document.documentElement.getAttribute('data-accent')).toBe('blue')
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
    ['business', 'light', 'blue'],
    ['business-dark', 'dark', 'blue'],
    ['fresh-green', 'light', 'green'],
    ['sakura-day', 'light', 'orange'],
    ['sakura-night', 'dark', 'orange'],
    ['neko-dark', 'dark', 'blue'],
    ['midnight', 'dark', 'orange'],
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
    expect(resolveThemePreference('sakura')).toEqual({ mode: 'light', accent: 'orange' })
  })

  it('persists explicit mode and accent changes', async () => {
    stubScheme(false)
    const wrapper = mountProvider()

    await wrapper.get('#theme-button').trigger('click')
    await nextTick()
    expect(document.documentElement.getAttribute('data-theme')).toBe('dark')
    expect(localStorage.getItem('theme')).toBe('dark')

    await wrapper.get('#accent-button').trigger('click')
    expect(document.documentElement.getAttribute('data-accent')).toBe('violet')
    expect(localStorage.getItem('theme_accent')).toBe('violet')

    await wrapper.get('#legacy-accent-button').trigger('click')
    expect(document.documentElement.getAttribute('data-accent')).toBe('orange')
    expect(localStorage.getItem('theme_accent')).toBe('orange')
  })

  it('accepts retired ids through setTheme for older call sites', async () => {
    stubScheme(false)
    const wrapper = mountProvider()
    await wrapper.get('#legacy-button').trigger('click')
    expect(document.documentElement.getAttribute('data-theme')).toBe('dark')
    expect(document.documentElement.getAttribute('data-accent')).toBe('blue')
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

// ---------------------------------------------------------------------------
// Design tokens (styles/themes.css): five themes × light/dark, each a complete
// palette. Text pairs reach 4.5:1, shapes, focus rings and control borders 3:1.
// ---------------------------------------------------------------------------
const frontendRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../..')
const css = fs.readFileSync(path.join(frontendRoot, 'src/styles/themes.css'), 'utf8')
const parsedTokens = parseThemeTokens(css)
const accentBlock = parsedTokens.accentBlock
const tokens = (scheme, accent = DEFAULT_ACCENT) => parsedTokens.tokens(scheme, accent)
function contrast(map, fg, bg, under) {
  return tokenContrast(map, fg, bg, under)
}

const SCHEMES = ['light', 'dark']
const PRESETS = accents.map((accent) => accent.id)
const SCHEME_PRESETS = SCHEMES.flatMap((scheme) => PRESETS.map((preset) => [scheme, preset]))
const STATUSES = ['success', 'warning', 'danger', 'info']
const PROTOCOLS = ['https', 'http', 'tcp', 'udp', 'sni', 'quic', 'proxy', 'relay']
const OPAQUE_BACKGROUNDS = [
  '--color-bg-canvas',
  '--color-bg-surface',
  '--color-bg-surface-raised',
  '--color-bg-sunken',
  '--color-bg-subtle',
  '--color-bg-hover'
]
const GRAPHIC = 3

// OKLab distance: about 0.02 is just noticeable, 0.045 clearly different.
function distance(map, a, b) {
  const lab = (token) => {
    const [r, g, bl] = rgbOf(map, token).map((c) => {
      const v = c / 255
      return v <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4
    })
    const l = Math.cbrt(0.4122214708 * r + 0.5363325363 * g + 0.0514459929 * bl)
    const m = Math.cbrt(0.2119034982 * r + 0.6806995451 * g + 0.1073969566 * bl)
    const n = Math.cbrt(0.0883024619 * r + 0.2817188376 * g + 0.6299787005 * bl)
    return [
      0.2104542553 * l + 0.793617785 * m - 0.0040720468 * n,
      1.9779984951 * l - 2.428592205 * m + 0.4505937099 * n,
      0.0259040371 * l + 0.7827717662 * m - 0.808675766 * n
    ]
  }
  const [x, y] = [lab(a), lab(b)]
  return Math.hypot(...x.map((v, i) => v - y[i]))
}

describe('design tokens (themes.css)', () => {
  it('shares neutral roles, keeps each palette complete and falls back to blue', () => {
    const keys = Object.keys(tokens('light')).sort()
    const overrides = Object.keys(accentBlock('light', DEFAULT_ACCENT)).sort()
    expect(overrides.length).toBeGreaterThan(0)
    for (const token of overrides) expect(token).toMatch(/^--color-(primary|button-|chart-)/)
    for (const part of ['text-primary', 'bg-canvas', 'bg-surface', 'bg-sidebar', 'sidebar-active-bg', 'border-control', 'primary', 'button-bg', 'button-ink', 'chart-7', ...STATUSES.flatMap((status) => [status, `${status}-mark`, `${status}-solid`])]) {
      expect(keys).toContain(`--color-${part}`)
    }
    expect(keys).toContain('--shadow-color')
    for (const [scheme, preset] of SCHEME_PRESETS) {
      expect(Object.keys(accentBlock(scheme, preset)).sort()).toEqual(overrides)
      for (const key of keys) expect(tokens(scheme, preset)[key], key).toBeDefined()
    }
    for (const scheme of SCHEMES) {
      const fallback = parsedTokens.tokens(scheme)
      for (const [token, value] of Object.entries(accentBlock(scheme, DEFAULT_ACCENT))) {
        expect(fallback[token], `${scheme} ${token}`).toBe(value)
      }
    }
  })

  it.each(SCHEMES)('%s themes share a pure neutral canvas/sidebar while differing in primary, button and chart accent', (scheme) => {
    const expectedNeutral = scheme === 'dark'
      ? { '--color-bg-canvas': '#101115', '--color-bg-sidebar': '#14151a', '--color-bg-surface': '#17191e', '--color-bg-surface-raised': '#1c1e24' }
      : { '--color-bg-canvas': '#ffffff', '--color-bg-sidebar': '#f7f8fa', '--color-bg-surface': '#ffffff', '--color-bg-surface-raised': '#ffffff' }
    for (const [token, expectedValue] of Object.entries(expectedNeutral)) {
      const values = new Set(PRESETS.map((preset) => resolve(tokens(scheme, preset), `var(${token})`)))
      expect([...values], token).toEqual([expectedValue])
    }
    for (const token of ['--color-primary', '--color-button-bg', '--color-chart-1']) {
      expect(new Set(PRESETS.map((preset) => resolve(tokens(scheme, preset), `var(${token})`))).size, token).toBe(PRESETS.length)
    }
  })

  it.each(SCHEME_PRESETS)('%s/%s keeps chart colours apart from each other and from status colours', (scheme, preset) => {
    const map = tokens(scheme, preset)
    const charts = [1, 2, 3, 4, 5, 6, 7].map((index) => `--color-chart-${index}`)
    const status = STATUSES.flatMap((name) => [`--color-${name}`, `--color-${name}-mark`])
    charts.forEach((chart, index) => {
      expect(contrast(map, chart, '--color-bg-surface'), chart).toBeGreaterThanOrEqual(GRAPHIC)
      for (const other of [...charts.slice(index + 1), ...status]) {
        expect(distance(map, chart, other), `${chart} vs ${other}`).toBeGreaterThan(0.045)
      }
    })
  })

  it.each(PRESETS)('light/%s has a light sidebar whose current item is dark text on a light surface', (preset) => {
    const map = tokens('light', preset)
    for (const token of ['--color-bg-sidebar', '--color-sidebar-hover', '--color-sidebar-active-bg', '--color-nav-selected']) {
      expect(Math.min(...rgbOf(map, token)), token).toBeGreaterThan(200)
    }
    expect(Math.max(...rgbOf(map, '--color-sidebar-active-text'))).toBeLessThan(90)
  })

  it.each(SCHEME_PRESETS)('%s/%s current navigation item does not use the button colour', (scheme, preset) => {
    const map = tokens(scheme, preset)
    for (const token of ['--color-sidebar-active-bg', '--color-nav-selected']) {
      expect(resolve(map, `var(${token})`)).not.toBe(resolve(map, 'var(--color-button-bg)'))
      expect(map[token]).not.toContain('button')
    }
    expect(contrast(map, '--color-nav-selected-text', '--color-nav-selected')).toBeGreaterThanOrEqual(AA)
    expect(contrast(map, '--color-nav-indicator', '--color-nav-selected')).toBeGreaterThanOrEqual(3)
  })

  it.each(SCHEME_PRESETS)('%s/%s meters use the chart colour and status colours only for warning and danger', (scheme, preset) => {
    const map = tokens(scheme, preset)
    expect(map['--color-meter']).toBe('var(--color-chart-1)')
    expect(map['--color-meter-warning']).toBe('var(--color-warning-mark)')
    expect(map['--color-meter-danger']).toBe('var(--color-danger-mark)')
  })

  it.each(SCHEME_PRESETS)('%s/%s control borders, focus rings, marks and switches reach 3:1', (scheme, preset) => {
    const map = tokens(scheme, preset)
    for (const bg of ['--color-bg-surface', '--color-bg-surface-raised', '--color-bg-canvas', '--color-bg-subtle', '--color-bg-sunken']) {
      for (const token of ['--color-border-control', '--color-border-control-hover', '--color-border-focus', '--color-focus-ring', '--color-switch-on', '--color-switch-off']) {
        expect(contrast(map, token, bg), `${token} on ${bg}`).toBeGreaterThanOrEqual(GRAPHIC)
      }
    }
    for (const bg of OPAQUE_BACKGROUNDS) {
      for (const status of [...STATUSES, 'neutral']) {
        expect(contrast(map, `--color-${status}-mark`, bg), `${status} mark on ${bg}`).toBeGreaterThanOrEqual(GRAPHIC)
      }
    }
    for (const track of ['--color-switch-on', '--color-switch-off']) {
      expect(contrast(map, '--color-switch-thumb', track), `thumb on ${track}`).toBeGreaterThanOrEqual(GRAPHIC)
    }
  })

  it.each(SCHEME_PRESETS)('%s/%s text tones meet WCAG AA on every page background', (scheme, preset) => {
    const map = tokens(scheme, preset)
    for (const bg of [...OPAQUE_BACKGROUNDS, '--color-bg-active']) {
      for (const fg of ['--color-text-primary', '--color-text-secondary', '--color-text-tertiary']) {
        expect(contrast(map, fg, bg), `${scheme}/${preset} ${fg} on ${bg}`).toBeGreaterThanOrEqual(AA)
      }
    }
    for (const bg of OPAQUE_BACKGROUNDS) {
      expect(contrast(map, '--color-text-muted', bg), `${scheme}/${preset} muted on ${bg}`).toBeGreaterThanOrEqual(AA)
    }
  })

  it.each(SCHEME_PRESETS)('%s/%s sidebar labels and active item meet WCAG AA', (scheme, preset) => {
    const map = tokens(scheme, preset)
    for (const bg of ['--color-bg-sidebar', '--color-sidebar-hover']) {
      for (const fg of ['--color-sidebar-text', '--color-sidebar-muted', '--color-sidebar-strong']) {
        expect(contrast(map, fg, bg), `${scheme}/${preset} ${fg} on ${bg}`).toBeGreaterThanOrEqual(AA)
      }
    }
    expect(contrast(map, '--color-sidebar-alert-text', '--color-sidebar-alert-bg')).toBeGreaterThanOrEqual(AA)
    for (const bg of ['--color-bg-sidebar', '--color-sidebar-active-bg']) {
      expect(contrast(map, '--color-sidebar-focus', bg), 'keyboard focus').toBeGreaterThanOrEqual(3)
    }
    expect(
      contrast(map, '--color-sidebar-active-text', '--color-sidebar-active-bg'),
      `${scheme}/${preset} active-text on active-bg`
    ).toBeGreaterThanOrEqual(AA)
  })

  it.each(SCHEME_PRESETS)('%s/%s status colours have fg/bg/border/solid tones with WCAG AA text', (scheme, preset) => {
    const map = tokens(scheme, preset)
    for (const status of STATUSES) {
      for (const tone of ['text', 'soft', 'border', 'solid', 'on-solid']) {
        expect(map[`--color-${status}-${tone}`] ?? map[`--color-${status}-${tone === 'text' ? '' : tone}`], `${status}-${tone}`).toBeTruthy()
      }
      const fg = `--color-${status}-text`
      for (const bg of OPAQUE_BACKGROUNDS) {
        expect(contrast(map, fg, bg), `${scheme}/${preset} ${fg} on ${bg}`).toBeGreaterThanOrEqual(AA)
      }
      for (const under of OPAQUE_BACKGROUNDS) {
        expect(contrast(map, fg, `--color-${status}-soft`, under), `${scheme}/${preset} ${fg} on soft over ${under}`).toBeGreaterThanOrEqual(AA)
      }
      expect(contrast(map, `--color-${status}-on-solid`, `--color-${status}-solid`), `${scheme}/${preset} ${status} on-solid`).toBeGreaterThanOrEqual(AA)
    }
  })

  it.each(SCHEME_PRESETS)('%s/%s protocol tags are neutral and meet WCAG AA', (scheme, preset) => {
    const map = tokens(scheme, preset)
    for (const proto of PROTOCOLS) {
      expect(map[`--color-proto-${proto}-text`]).toBe('var(--color-text-secondary)')
      expect(map[`--color-proto-${proto}-bg`]).toBe('var(--color-bg-sunken)')
      const fg = `--color-proto-${proto}-text`
      const bg = `--color-proto-${proto}-bg`
      expect(map[`--color-proto-${proto}-border`], `${scheme}/${preset} proto-${proto}-border`).toBeTruthy()
      for (const under of ['--color-bg-surface', '--color-bg-canvas']) {
        expect(contrast(map, fg, bg, under), `${scheme}/${preset} proto-${proto} over ${under}`).toBeGreaterThanOrEqual(AA)
      }
    }
  })

  it.each(SCHEME_PRESETS)('%s/%s primary links, on-primary chips and solid buttons meet WCAG AA', (scheme, preset) => {
    const map = tokens(scheme, preset)
    for (const bg of OPAQUE_BACKGROUNDS) {
      expect(contrast(map, '--color-primary', bg), `${scheme}/${preset} primary on ${bg}`).toBeGreaterThanOrEqual(AA)
    }
    for (const under of OPAQUE_BACKGROUNDS) {
      expect(contrast(map, '--color-primary', '--color-primary-subtle', under), `${scheme}/${preset} primary on soft over ${under}`).toBeGreaterThanOrEqual(AA)
      expect(contrast(map, '--color-primary', '--color-primary-100', under), `${scheme}/${preset} primary on 100 over ${under}`).toBeGreaterThanOrEqual(AA)
    }
    const tintSteps = ['--color-primary-50', '--color-primary-subtle', '--color-primary-100', '--color-primary-200', '--color-primary-300']
    const tintAlphas = tintSteps.map((token) => parseColor(resolve(map, `var(${token})`)).a)
    for (let i = 1; i < tintAlphas.length; i++) {
      expect(tintAlphas[i], `${scheme}/${preset} ${tintSteps[i]} > ${tintSteps[i - 1]}`).toBeGreaterThan(tintAlphas[i - 1])
    }
    // Existing consumers (BaseStepper, ResourcePicker, OnboardingChecklist) pair --color-on-primary over --color-primary
    expect(contrast(map, '--color-on-primary', '--color-primary'), `${scheme}/${preset} on-primary on primary`).toBeGreaterThanOrEqual(AA)
    expect(contrast(map, '--color-on-primary', '--color-primary-hover'), `${scheme}/${preset} on-primary on primary-hover`).toBeGreaterThanOrEqual(AA)

    expect(contrast(map, '--color-button-ink', '--color-button-bg'), `${scheme}/${preset} button-ink on button-bg`).toBeGreaterThanOrEqual(AA)
    expect(contrast(map, '--color-button-ink', '--color-button-hover-bg'), `${scheme}/${preset} button-ink on button-hover-bg`).toBeGreaterThanOrEqual(AA)
    expect(contrast(map, '--color-brand-ink', '--color-brand-bg'), `${scheme}/${preset} brand-ink on brand-bg`).toBeGreaterThanOrEqual(AA)
  })
})

describe('accent ids stay in sync', () => {
  const accentIds = accents.map((accent) => accent.id)

  it('has no blocks for unknown or retired accents', () => {
    const blocks = [...css.matchAll(/\[data-theme="(?:light|dark)"\]\[data-accent="([^"]+)"\]/g)].map((match) => match[1])
    expect(new Set(blocks)).toEqual(new Set(accentIds))
    expect(blocks).toHaveLength(accentIds.length * SCHEMES.length)
  })

  it('parses a CRLF checkout of themes.css the same as LF', () => {
    const lf = css.replace(/\r\n?/g, '\n')
    const crlf = parseThemeTokens(lf.replace(/\n/g, '\r\n'))
    const plain = parseThemeTokens(lf)
    for (const scheme of SCHEMES) {
      for (const id of accentIds) {
        expect(crlf.tokens(scheme, id), `${scheme}/${id}`).toEqual(plain.tokens(scheme, id))
      }
    }
  })

  it('ThemeContext canvas values match themes.css', () => {
    for (const { id, canvas } of accents) {
      for (const scheme of SCHEMES) {
        expect(canvas[scheme], `${scheme}/${id}`).toBe(resolve(tokens(scheme, id), 'var(--color-bg-canvas)'))
      }
    }
  })

  // Run the inline script itself, so the first paint is compared by result.
  function prePaint(theme, accent, systemDark = false) {
    const html = fs.readFileSync(path.join(frontendRoot, 'index.html'), 'utf8')
    const page = new DOMParser().parseFromString(html, 'text/html')
    const stored = { theme, theme_accent: accent }
    const script = page.querySelector('head script').textContent
    new Function('document', 'window', 'localStorage', script)(
      page,
      { matchMedia: () => ({ matches: systemDark }) },
      { getItem: (key) => stored[key] ?? null }
    )
    const root = page.documentElement
    return {
      mode: root.dataset.theme,
      accent: root.dataset.accent,
      background: root.style.getPropertyValue('--boot-canvas'),
      themeColor: page.querySelector('meta[name="theme-color"]').content
    }
  }

  it.each([
    ...accentIds, ...Object.keys(LEGACY_ACCENT_MAP), null, '', 'unknown', 'constructor', '__proto__', 'toString'
  ])('index.html paints the stored accent %s like ThemeContext', (stored) => {
    for (const scheme of SCHEMES) {
      const accent = normalizeAccent(stored)
      const canvas = resolve(tokens(scheme, accent), 'var(--color-bg-canvas)')
      expect(prePaint(scheme, stored)).toEqual({ mode: scheme, accent, background: canvas, themeColor: canvas })
    }
  })

  it.each([
    ...Object.keys(LEGACY_THEME_MAP), 'system', null, '', 'unknown', 'constructor', '__proto__'
  ])('index.html resolves the stored theme %s like ThemeContext', (stored) => {
    for (const systemDark of [false, true]) {
      const expected = resolveThemePreference(stored)
      const mode = expected.mode === 'system' ? (systemDark ? 'dark' : 'light') : expected.mode
      expect(prePaint(stored, 'green', systemDark)).toMatchObject({ mode, accent: expected.accent || 'green' })
    }
  })

  it('index.html uses the default theme colour before the script runs', () => {
    const html = fs.readFileSync(path.join(frontendRoot, 'index.html'), 'utf8')
    const canvas = resolve(tokens('light'), 'var(--color-bg-canvas)')
    expect(html.match(/<meta name="theme-color"[^>]*>/g)).toEqual([`<meta name="theme-color" content="${canvas}">`])
    expect(html).toContain(':where(html){background:var(--boot-canvas)}')
  })

  it('capture config maps retired ids the same way', async () => {
    const config = fs.readFileSync(path.join(frontendRoot, 'scripts/capture/config.mjs'), 'utf8')
    expect(config).toContain(`?? '${DEFAULT_ACCENT}'`)
    for (const [legacy, target] of Object.entries(LEGACY_ACCENT_MAP)) {
      expect(config).toMatch(new RegExp(`${legacy}: '${target}'`))
    }
    for (const [legacy, entry] of Object.entries(LEGACY_THEME_MAP)) {
      const quoted = new RegExp(`'?${legacy}'?: \\['(light|dark)', '(\\w+)'\\]`).exec(config)
      if (!quoted) continue
      expect([quoted[1], quoted[2]], legacy).toEqual([entry.mode, entry.accent])
    }
  })
})
