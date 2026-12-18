// Capture configuration from environment variables.
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

export const frontendRoot = fileURLToPath(new URL('../..', import.meta.url))
export const outDir = process.env.NRE_CAPTURE_OUT ?? path.join(frontendRoot, 'docs', 'verification', 'ui')
export const baseURL = (process.env.NRE_CAPTURE_URL ?? 'http://localhost:5173').replace(/\/$/, '')
// Themes are colour modes ("light", "dark") optionally with an accent ("dark:sakura").
// Retired palette ids (business, sakura-night, …) are accepted and mapped.
export const themes = (process.env.NRE_CAPTURE_THEMES ?? 'light,dark').split(',').map((item) => item.trim()).filter(Boolean)
export const defaultAccent = (process.env.NRE_CAPTURE_ACCENT ?? 'indigo').trim() || 'indigo'
export const widths = (process.env.NRE_CAPTURE_WIDTHS ?? '1360,900,390').split(',').map((item) => Number(item.trim())).filter((item) => item > 0)
export const captureLocale = (process.env.NRE_CAPTURE_LOCALE ?? 'zh-CN').trim() || 'zh-CN'
export const isEnglishLocale = captureLocale.toLowerCase().startsWith('en')
export const L = (zh, en) => (isEnglishLocale ? en : zh)
// localStorage key holding the DEV mock scenario flags (see helpers.setMockFlags).
export const DEV_MOCK_FLAGS_KEY = 'panel_dev_mock_flags'
export const onlySteps = new Set(
  (process.env.NRE_CAPTURE_STEPS ?? '').split(',').map((item) => item.trim()).filter(Boolean)
)

const LEGACY_THEMES = {
  business: ['light', 'indigo'],
  'business-dark': ['dark', 'indigo'],
  'fresh-green': ['light', 'green'],
  'sakura-day': ['light', 'sakura'],
  'sakura-night': ['dark', 'sakura'],
  'neko-dark': ['dark', 'ocean']
}

export function resolveTheme(raw) {
  if (LEGACY_THEMES[raw]) {
    const [mode, accent] = LEGACY_THEMES[raw]
    return { mode, accent, slug: raw }
  }
  const [mode, accent] = raw.split(':')
  return {
    mode: mode === 'dark' ? 'dark' : 'light',
    accent: accent || defaultAccent,
    slug: raw.replace(/[^a-z0-9-]+/gi, '-')
  }
}

fs.mkdirSync(outDir, { recursive: true })
