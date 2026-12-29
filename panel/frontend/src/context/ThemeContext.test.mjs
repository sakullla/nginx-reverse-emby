import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest'
import { defineComponent, h, nextTick } from 'vue'
import { mount } from '@vue/test-utils'

import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

import { DEFAULT_ACCENT, LEGACY_ACCENT_MAP, LEGACY_THEME_MAP, ThemeProvider, accents, normalizeAccent, normalizeThemePreference, resolveThemePreference, themes, useOptionalTheme, useTheme } from './ThemeContext.js'
import { AA, contrast as tokenContrast, parseThemeTokens, resolve, rgbOf } from '../styles/themeTokens.mjs'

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

  it('offers system/light/dark modes and the blue/violet/green/orange accents with blue as default', () => {
    expect(themes.map((theme) => theme.id)).toEqual(['system', 'light', 'dark'])
    expect(accents.map((accent) => accent.id)).toEqual(['blue', 'violet', 'green', 'orange'])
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
// Design tokens (styles/themes.css): neutral values, WCAG AA contrast for text
// and status pairs, and accent ids kept in sync with index.html, the
// SettingsGeneral swatches and the capture config.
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
const STATUSES = ['success', 'warning', 'danger', 'info']
const OPAQUE_BACKGROUNDS = [
  '--color-bg-canvas',
  '--color-bg-surface',
  '--color-bg-surface-raised',
  '--color-bg-sunken',
  '--color-bg-subtle',
  '--color-bg-hover'
]

const EXPECTED = {
  light: {
    '--color-bg-canvas': '#f8f9fb',
    '--color-bg-sidebar': '#e9edf2',
    '--color-bg-surface': '#ffffff',
    '--color-bg-surface-raised': '#ffffff',
    '--color-bg-sunken': '#e9ecf1',
    '--color-bg-subtle': '#f4f6f9',
    '--color-bg-hover': '#eef1f5',
    '--color-bg-active': '#e2e7ee',
    '--color-sidebar-text': '#36414f',
    '--color-sidebar-muted': '#546071',
    '--color-sidebar-strong': '#121a26',
    '--color-sidebar-hover': '#dfe5ec',
    '--color-sidebar-active-bg': '#ffffff',
    '--color-sidebar-active-text': '#121a26',
    '--color-sidebar-border': '#dbe1e8',
    '--color-border-default': '#e1e6ec',
    '--color-border-subtle': '#edf0f4',
    '--color-border-strong': '#c5cdd7',
    '--color-text-primary': '#121a26',
    '--color-text-secondary': '#36414f',
    '--color-text-tertiary': '#4d5968',
    '--color-text-muted': '#5c6877',
    '--color-primary': '#0d5ac6',
    '--color-primary-hover': '#0c4fae'
  },
  dark: {
    '--color-bg-canvas': '#111419',
    '--color-bg-sidebar': '#0c0e12',
    '--color-bg-surface': '#171b21',
    '--color-bg-surface-raised': '#1e232b',
    '--color-bg-sunken': '#0a0c10',
    '--color-bg-subtle': '#1b2027',
    '--color-bg-hover': '#232932',
    '--color-bg-active': '#2b323d',
    '--color-sidebar-text': '#c3cad4',
    '--color-sidebar-muted': '#8e98a7',
    '--color-sidebar-strong': '#eef1f5',
    '--color-sidebar-hover': '#171b21',
    '--color-sidebar-active-bg': '#20262f',
    '--color-sidebar-active-text': '#eef1f5',
    '--color-sidebar-border': 'rgba(214, 225, 240, 0.09)',
    '--color-border-default': 'rgba(214, 225, 240, 0.1)',
    '--color-border-subtle': 'rgba(214, 225, 240, 0.065)',
    '--color-border-strong': 'rgba(214, 225, 240, 0.22)',
    '--color-text-primary': '#eef1f5',
    '--color-text-secondary': '#c3cad4',
    '--color-text-tertiary': '#9ba5b3',
    '--color-text-muted': '#8e98a7',
    '--color-primary': '#7db0ff',
    '--color-primary-hover': '#a0c6ff'
  }
}

describe('design tokens (themes.css)', () => {
  it.each(SCHEMES)('%s scheme uses the v6 palette', (scheme) => {
    const map = tokens(scheme)
    for (const [token, value] of Object.entries(EXPECTED[scheme])) {
      expect(resolve(map, `var(${token})`).toLowerCase(), token).toBe(value)
    }
  })

  it.each(SCHEMES)('%s content surfaces step above the page canvas with refined elevation', (scheme) => {
    const map = tokens(scheme)
    const canvas = rgbOf(map, '--color-bg-canvas')
    const surface = rgbOf(map, '--color-bg-surface')
    expect(surface).not.toEqual(canvas)
    expect(rgbOf(map, '--color-bg-sidebar')).not.toEqual(canvas)
    for (const token of ['--color-bg-chrome', '--color-bg-atmosphere']) {
      expect(rgbOf(map, token), token).toEqual(canvas)
    }
    expect(rgbOf(map, '--color-bg-panel')).toEqual(surface)
    expect(map['--shadow-surface']).not.toBe('0 0 0 0 transparent')
    expect(map['--shadow-surface-hover']).not.toBe('0 0 0 0 transparent')
    if (scheme === 'dark') {
      expect(map['--shadow-surface']).toContain('inset 0 1px 0')
    }
    expect(map['--shadow-tile']).toContain('0 0 0 1px var(--color-border-default)')
    expect(map['--shadow-popover']).toMatch(/0 0 0 1px var\(--color-border-default\)/)
    expect(map['--shadow-modal-deep']).toMatch(/0 0 0 1px var\(--color-border-default\)/)
  })

  it.each(SCHEMES)('%s controls and the keyboard focus ring stand out from the shared surface', (scheme) => {
    const edge = (token) => tokenContrast(tokens(scheme), token, '--color-bg-surface')
    expect(edge('--color-border-control')).toBeGreaterThan(edge('--color-border-default'))
    expect(edge('--color-border-control')).toBeGreaterThanOrEqual(1.5)
    for (const { id } of accents) {
      expect(contrast(tokens(scheme, id), '--color-focus-ring', '--color-bg-surface'), id).toBeGreaterThanOrEqual(3)
    }
  })

  it.each(SCHEMES)('%s canvas and surface tones stay in the blue-grey family', (scheme) => {
    const map = tokens(scheme)
    for (const token of [...OPAQUE_BACKGROUNDS, '--color-bg-active', '--color-bg-sidebar', '--color-sidebar-hover', '--color-sidebar-active-bg']) {
      const [r, g, b] = rgbOf(map, token)
      expect(b, token).toBeGreaterThanOrEqual(g)
      expect(g, token).toBeGreaterThanOrEqual(r)
      // The darker surfaces allow more blue while retaining neutral contrast.
      expect(b - r, token).toBeLessThanOrEqual(scheme === 'light' ? 24 : 48)
    }
  })

  it('uses a soft light-grey sidebar in light mode and deep charcoal sidebar in dark mode', () => {
    const lightSidebar = rgbOf(tokens('light'), '--color-bg-sidebar')
    for (const channel of lightSidebar) {
      expect(channel).toBeGreaterThanOrEqual(220)
    }
    const darkSidebar = rgbOf(tokens('dark'), '--color-bg-sidebar')
    for (const channel of darkSidebar) {
      expect(channel).toBeGreaterThanOrEqual(12)
      expect(channel).toBeLessThanOrEqual(40)
    }
  })

  it.each(SCHEMES)('%s sidebar labels remain legible on the navigation rail', (scheme) => {
    const map = tokens(scheme)
    for (const bg of ['--color-bg-sidebar', '--color-sidebar-hover', '--color-sidebar-active-bg']) {
      for (const fg of ['--color-sidebar-text', '--color-sidebar-muted', '--color-sidebar-strong']) {
        expect(contrast(map, fg, bg), `${fg} on ${bg}`).toBeGreaterThanOrEqual(AA)
      }
    }
    expect(contrast(map, '--color-sidebar-active-text', '--color-sidebar-active-bg'), 'active-text on active-bg').toBeGreaterThanOrEqual(AA)
  })

  it('has no gradient left in the brand and accent tokens', () => {
    for (const scheme of SCHEMES) {
      const map = tokens(scheme)
      for (const token of ['--color-brand-bg', '--gradient-accent', '--gradient-accent-hover', '--gradient-accent-soft']) {
        expect(resolve(map, `var(${token})`), `${scheme} ${token}`).not.toMatch(/gradient/)
      }
    }
  })

  it.each(SCHEMES)('%s text tones meet WCAG AA on every page background', (scheme) => {
    const map = tokens(scheme)
    for (const bg of [...OPAQUE_BACKGROUNDS, '--color-bg-active']) {
      for (const fg of ['--color-text-primary', '--color-text-secondary', '--color-text-tertiary']) {
        expect(contrast(map, fg, bg), `${fg} on ${bg}`).toBeGreaterThanOrEqual(AA)
      }
    }
    for (const bg of ['--color-bg-canvas', '--color-bg-surface', '--color-bg-surface-raised']) {
      expect(contrast(map, '--color-text-muted', bg), `muted on ${bg}`).toBeGreaterThanOrEqual(AA)
    }
  })

  it.each(SCHEMES)('%s status colours have fg/bg/border tones with AA text', (scheme) => {
    const map = tokens(scheme)
    for (const status of STATUSES) {
      for (const tone of ['text', 'soft', 'border', 'solid', 'on-solid']) {
        expect(map[`--color-${status}-${tone}`] ?? map[`--color-${status}-${tone === 'text' ? '' : tone}`], `${status}-${tone}`).toBeTruthy()
      }
      const fg = `--color-${status}-text`
      for (const bg of OPAQUE_BACKGROUNDS) {
        expect(contrast(map, fg, bg), `${fg} on ${bg}`).toBeGreaterThanOrEqual(AA)
      }
      // Soft tone composited over every opaque page/card/subtle background.
      for (const under of OPAQUE_BACKGROUNDS) {
        expect(contrast(map, fg, `--color-${status}-soft`, under), `${fg} on soft over ${under}`).toBeGreaterThanOrEqual(AA)
      }
      expect(contrast(map, `--color-${status}-on-solid`, `--color-${status}-solid`), `${status} on-solid`).toBeGreaterThanOrEqual(AA)
    }
  })

  it.each(SCHEMES)('%s accents keep AA for accent text and text on accent fills', (scheme) => {
    for (const { id } of accents) {
      const map = tokens(scheme, id)
      for (const bg of OPAQUE_BACKGROUNDS) {
        expect(contrast(map, '--color-primary', bg), `${id} on ${bg}`).toBeGreaterThanOrEqual(AA)
      }
      for (const under of OPAQUE_BACKGROUNDS) {
        expect(contrast(map, '--color-primary', '--color-primary-subtle', under), `${id} on its soft tone over ${under}`).toBeGreaterThanOrEqual(AA)
      }
      expect(contrast(map, '--color-on-primary', '--color-primary'), `on-primary over ${id}`).toBeGreaterThanOrEqual(AA)
      expect(contrast(map, '--color-on-primary', '--color-primary-hover'), `on-primary over ${id} hover`).toBeGreaterThanOrEqual(AA)
    }
  })
})

describe('accent ids stay in sync', () => {
  const accentIds = accents.map((accent) => accent.id)

  it('defines a light and a dark block for every accent', () => {
    for (const id of accentIds) {
      for (const scheme of SCHEMES) {
        expect(accentBlock(scheme, id)['--color-primary'], `${scheme}/${id}`).toBeTruthy()
      }
    }
    expect(css).not.toMatch(/data-accent="(indigo|sakura|ocean)"/)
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

  it('index.html pre-paint script mirrors ThemeContext', () => {
    const html = fs.readFileSync(path.join(frontendRoot, 'index.html'), 'utf8')
    const list = /var accents = \[([^\]]+)\]/.exec(html)
    expect(list).toBeTruthy()
    expect(list[1].split(',').map((item) => item.trim().replace(/'/g, ''))).toEqual(accentIds)
    expect(html).toContain(`accent = '${DEFAULT_ACCENT}'`)
    for (const [legacy, target] of Object.entries(LEGACY_ACCENT_MAP)) {
      expect(html).toContain(`'${legacy}': '${target}'`)
    }
    for (const [legacy, { mode, accent }] of Object.entries(LEGACY_THEME_MAP)) {
      expect(html).toContain(`'${legacy}': ['${mode}', '${accent}']`)
    }
    // First paint and browser chrome use the page canvas of each scheme.
    for (const scheme of SCHEMES) {
      const canvas = resolve(tokens(scheme), 'var(--color-bg-canvas)')
      expect(html).toContain(`<meta name="theme-color" content="${canvas}" media="(prefers-color-scheme: ${scheme})">`)
      expect(html).toContain(`:where(html[data-theme="${scheme}"]){background:${canvas}}`)
    }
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
