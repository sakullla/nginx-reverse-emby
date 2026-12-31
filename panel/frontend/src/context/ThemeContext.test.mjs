import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { expect, it } from 'vitest'
import { AA, contrast, parseThemeTokens, resolve } from '../styles/themeTokens.mjs'
import { readThemePreference } from './ThemeContext.js'

it('preserves the first paint and readable primary actions when migrating a dark palette', () => {
  const html = readFileSync(join(import.meta.dirname, '../../index.html'), 'utf8')
  const css = readFileSync(join(import.meta.dirname, '../styles/themes.css'), 'utf8')
  localStorage.setItem('theme', 'sakura-night')
  try {
    const page = new DOMParser().parseFromString(html, 'text/html')
    const boot = page.querySelector('head script').textContent
    new Function('document', 'window', 'localStorage', boot)(page, window, localStorage)

    const { mode, accent } = readThemePreference()
    expect(mode).toBe('dark')
    expect(accent).toBe('orange')
    expect(localStorage.getItem('theme')).toBe(mode)
    expect(localStorage.getItem('theme_accent')).toBe(accent)

    const root = page.documentElement
    expect(root.dataset.theme).toBe(mode)
    expect(root.dataset.accent).toBe(accent)
    const colors = parseThemeTokens(css).tokens(mode, accent)
    const canvas = resolve(colors, 'var(--color-bg-canvas)')
    expect(root.style.getPropertyValue('--boot-canvas')).toBe(canvas)
    expect(page.querySelector('meta[name="theme-color"]').content).toBe(canvas)
    expect(contrast(colors, '--color-button-ink', '--color-button-bg')).toBeGreaterThanOrEqual(AA)
  } finally {
    localStorage.removeItem('theme')
    localStorage.removeItem('theme_accent')
  }
})
