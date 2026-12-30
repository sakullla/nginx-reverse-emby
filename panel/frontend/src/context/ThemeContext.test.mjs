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

  it('SettingsGeneral theme studio previews omit aurora atmosphere glows and multi-hue gradients', () => {
    const source = fs.readFileSync(path.join(frontendRoot, 'src/components/settings/SettingsGeneral.vue'), 'utf8')
    expect(source).not.toContain('--gradient-atmosphere')
    expect(source).not.toContain('--gradient-brand')
    expect(source).not.toContain('--gradient-btn-primary')
    expect(source).toContain('background: var(--color-bg-canvas);')
    expect(source).toContain('background: var(--color-button-bg);')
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
// Design tokens (styles/themes.css): neutral
// architectural surfaces (zero pastel washes or aurora glows) + 4 refined
// accent presets × light/dark modes (8 combinations), WCAG AA >= 4.5:1
// contrast for text, sidebar, status, protocol, primary links & solid CTA
// buttons, plus sync checks with index.html and capture config.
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

describe('design tokens (themes.css)', () => {
  it.each(SCHEMES)('%s presets share calibrated neutral surfaces, disable aurora glows, use solid accents and keep 4 distinct 7-colour chart palettes', (scheme) => {
    const expectedCanvas = scheme === 'light' ? '#f5f7fc' : '#0c101a'
    const expectedSidebar = scheme === 'light' ? '#121b2e' : '#101521'
    const expectedSurface = scheme === 'light' ? '#ffffff' : '#161c2b'

    const primaries = new Set()
    const buttonBgs = new Set()
    const chartPalettes = new Set()

    for (const preset of PRESETS) {
      const map = tokens(scheme, preset)
      const canvas = rgbOf(map, '--color-bg-canvas')
      const surface = rgbOf(map, '--color-bg-surface')
      const sidebar = rgbOf(map, '--color-bg-sidebar')

      expect(resolve(map, 'var(--color-bg-canvas)').toLowerCase(), `${scheme}/${preset} neutral canvas`).toBe(expectedCanvas)
      expect(resolve(map, 'var(--color-bg-sidebar)').toLowerCase(), `${scheme}/${preset} neutral sidebar`).toBe(expectedSidebar)
      expect(resolve(map, 'var(--color-bg-surface)').toLowerCase(), `${scheme}/${preset} neutral surface`).toBe(expectedSurface)
      expect(resolve(map, 'var(--color-bg-atmosphere)').toLowerCase(), `${scheme}/${preset} atmosphere equals canvas`).toBe(expectedCanvas)
      expect(surface, `${scheme}/${preset} surface != canvas`).not.toEqual(canvas)
      expect(sidebar, `${scheme}/${preset} sidebar != canvas`).not.toEqual(canvas)
      expect(rgbOf(map, '--color-bg-panel'), `${scheme}/${preset} panel`).toEqual(surface)
      expect(rgbOf(map, '--color-bg-chrome'), `${scheme}/${preset} chrome`).toEqual(canvas)

      // Zero aurora wash and zero multi-hue gradients on brand / primary buttons
      expect(resolve(map, 'var(--gradient-atmosphere)').toLowerCase(), `${scheme}/${preset} no aurora glow`).toBe('none')
      for (const token of ['--gradient-brand', '--color-brand-bg', '--gradient-btn-primary', '--gradient-btn-primary-hover']) {
        const resolved = resolve(map, `var(${token})`).toLowerCase()
        expect(resolved, `${scheme}/${preset} ${token} is solid`).not.toContain('gradient(')
      }
      expect(resolve(map, 'var(--gradient-btn-primary)').toLowerCase(), `${scheme}/${preset} btn alias`).toBe(
        resolve(map, 'var(--color-button-bg)').toLowerCase()
      )
      expect(resolve(map, 'var(--gradient-btn-primary-hover)').toLowerCase(), `${scheme}/${preset} btn hover alias`).toBe(
        resolve(map, 'var(--color-button-hover-bg)').toLowerCase()
      )

      // Semantic success/warning/danger meter bars stay decoupled from accent presets,
      // while resource telemetry meters (--color-meter / cpu / mem / disk) follow --color-primary.
      expect(map['--color-meter-gradient'], `${scheme}/${preset} meter-gradient token`).toBe('var(--color-success-solid)')
      expect(resolve(map, 'var(--color-meter-gradient)').toLowerCase(), `${scheme}/${preset} meter-gradient resolves to success-solid`).toBe(
        resolve(map, 'var(--color-success-solid)').toLowerCase()
      )
      expect(resolve(map, 'var(--color-meter-warning-gradient)').toLowerCase(), `${scheme}/${preset} meter-warning-gradient`).toBe(
        resolve(map, 'var(--color-warning-solid)').toLowerCase()
      )
      expect(resolve(map, 'var(--color-meter-danger-gradient)').toLowerCase(), `${scheme}/${preset} meter-danger-gradient`).toBe(
        resolve(map, 'var(--color-danger-solid)').toLowerCase()
      )
      const expectedPrimary = resolve(map, 'var(--color-primary)').toLowerCase()
      for (const meterToken of ['--color-meter', '--color-meter-cpu', '--color-meter-mem', '--color-meter-disk']) {
        expect(resolve(map, `var(${meterToken})`).toLowerCase(), `${scheme}/${preset} ${meterToken}`).toBe(expectedPrimary)
      }
      if (preset === 'orange') {
        expect(resolve(map, 'var(--color-meter-gradient)').toLowerCase(), `${scheme}/orange health meter must not turn orange`).not.toBe(expectedPrimary)
      }

      primaries.add(expectedPrimary)
      buttonBgs.add(resolve(map, 'var(--color-button-bg)').toLowerCase())

      // Primary button & brand mark always use crisp white ink; --color-on-primary stays tied to --color-text-inverse
      expect(resolve(map, 'var(--color-button-ink)').toLowerCase(), `${scheme}/${preset} button-ink`).toBe('#ffffff')
      expect(resolve(map, 'var(--color-brand-ink)').toLowerCase(), `${scheme}/${preset} brand-ink`).toBe('#ffffff')
      expect(resolve(map, 'var(--color-on-primary)').toLowerCase(), `${scheme}/${preset} on-primary`).toBe(
        resolve(map, 'var(--color-text-inverse)').toLowerCase()
      )

      // 7-colour chart palette is complete and distinct per preset
      const palette = [1, 2, 3, 4, 5, 6, 7].map((idx) => resolve(map, `var(--color-chart-${idx})`).toLowerCase())
      expect(new Set(palette).size, `${scheme}/${preset} 7 unique chart colours`).toBe(7)
      chartPalettes.add(palette.join(','))

      // Restrained architectural elevations stay active
      expect(map['--shadow-surface']).not.toBe('0 0 0 0 transparent')
      expect(map['--shadow-surface-hover']).not.toBe('0 0 0 0 transparent')
      expect(map['--shadow-btn-primary']).toContain('inset 0 1px 0')
      expect(map['--shadow-tile']).toContain('0 0 0 1px var(--color-border-default)')
      expect(map['--shadow-popover']).toMatch(/0 0 0 1px var\(--color-border-default\)/)
      expect(map['--shadow-modal-deep']).toMatch(/0 0 0 1px var\(--color-border-default\)/)
      if (scheme === 'dark') {
        expect(map['--shadow-surface']).toContain('inset 0 1px 0')
      }
    }

    expect(primaries.size, `${scheme} 4 distinct accent primaries`).toBe(PRESETS.length)
    expect(buttonBgs.size, `${scheme} 4 distinct solid button accents`).toBe(PRESETS.length)
    expect(chartPalettes.size, `${scheme} 4 distinct 7-colour chart palettes`).toBe(PRESETS.length)
  })

  it.each(SCHEME_PRESETS)('%s/%s controls and keyboard focus ring stand out cleanly against surfaces', (scheme, preset) => {
    const map = tokens(scheme, preset)
    expect(contrast(map, '--color-border-control', '--color-bg-surface')).toBeGreaterThan(
      contrast(map, '--color-border-default', '--color-bg-surface')
    )
    expect(contrast(map, '--color-border-control', '--color-bg-surface')).toBeGreaterThanOrEqual(1.5)
    expect(contrast(map, '--color-focus-ring', '--color-bg-surface')).toBeGreaterThanOrEqual(3)
  })

  it.each(SCHEME_PRESETS)('%s/%s text tones meet WCAG AA on every page background', (scheme, preset) => {
    const map = tokens(scheme, preset)
    for (const bg of [...OPAQUE_BACKGROUNDS, '--color-bg-active']) {
      for (const fg of ['--color-text-primary', '--color-text-secondary', '--color-text-tertiary']) {
        expect(contrast(map, fg, bg), `${scheme}/${preset} ${fg} on ${bg}`).toBeGreaterThanOrEqual(AA)
      }
    }
    for (const bg of ['--color-bg-canvas', '--color-bg-surface', '--color-bg-surface-raised']) {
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

  it.each(SCHEME_PRESETS)('%s/%s protocol and category semantic badges meet WCAG AA', (scheme, preset) => {
    const map = tokens(scheme, preset)
    for (const proto of PROTOCOLS) {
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
    }
    // Existing consumers (BaseStepper, ResourcePicker, OnboardingChecklist) pair --color-on-primary over --color-primary
    expect(contrast(map, '--color-on-primary', '--color-primary'), `${scheme}/${preset} on-primary on primary`).toBeGreaterThanOrEqual(AA)
    expect(contrast(map, '--color-on-primary', '--color-primary-hover'), `${scheme}/${preset} on-primary on primary-hover`).toBeGreaterThanOrEqual(AA)

    // Solid primary buttons & brand mark pair --color-button-ink (#ffffff) over solid accents (>= 4.5:1)
    expect(contrast(map, '--color-button-ink', '--color-button-bg'), `${scheme}/${preset} button-ink on button-bg`).toBeGreaterThanOrEqual(AA)
    expect(contrast(map, '--color-button-ink', '--color-button-hover-bg'), `${scheme}/${preset} button-ink on button-hover-bg`).toBeGreaterThanOrEqual(AA)
    expect(contrast(map, '--color-brand-ink', '--color-brand-bg'), `${scheme}/${preset} brand-ink on brand-bg`).toBeGreaterThanOrEqual(AA)
  })
})

describe('accent ids stay in sync', () => {
  const accentIds = accents.map((accent) => accent.id)

  it('defines a light and a dark block for every accent without overriding neutral surfaces', () => {
    for (const id of accentIds) {
      for (const scheme of SCHEMES) {
        const block = accentBlock(scheme, id)
        expect(block['--color-primary'], `${scheme}/${id}`).toBeTruthy()
        expect(block['--color-button-bg'], `${scheme}/${id} button-bg`).toBeTruthy()
        expect(block['--color-chart-1'], `${scheme}/${id} chart-1`).toBeTruthy()
        expect(block['--color-bg-canvas'], `${scheme}/${id} does not tint canvas`).toBeUndefined()
        expect(block['--color-bg-sidebar'], `${scheme}/${id} does not tint sidebar`).toBeUndefined()
        expect(block['--gradient-atmosphere'], `${scheme}/${id} does not re-enable aurora`).toBeUndefined()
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
    // First paint and browser chrome use the unified neutral canvas of each scheme.
    for (const scheme of SCHEMES) {
      const canvas = resolve(tokens(scheme), 'var(--color-bg-canvas)')
      expect(html).toContain(`<meta name="theme-color" content="${canvas}" media="(prefers-color-scheme: ${scheme})">`)
      expect(html).toContain(`:where(html[data-theme="${scheme}"]){background:${canvas}}`)
      for (const preset of PRESETS) {
        expect(resolve(tokens(scheme, preset), 'var(--color-bg-canvas)')).toBe(canvas)
      }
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
