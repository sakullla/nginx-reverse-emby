import { computed, defineComponent, inject, onBeforeUnmount, provide, ref } from 'vue'

// A preference is a colour mode (system / light / dark) plus a theme. The
// document receives the concrete scheme in data-theme ("light" | "dark") and
// the theme in data-accent. Theme ids predate the full palettes and stay
// unchanged so stored preferences keep working. Retired palette and accent ids
// from earlier design systems are migrated on read.
//
// Keep in sync with the pre-paint script in index.html, the theme blocks in
// styles/themes.css and LEGACY_THEMES in scripts/capture/config.mjs;
// ThemeContext.test.mjs compares them.
export const themes = [
  { id: 'system', emoji: '🖥️', label: '跟随系统', scheme: 'auto' },
  { id: 'light', emoji: '☀️', label: '浅色', scheme: 'light' },
  { id: 'dark', emoji: '🌙', label: '深色', scheme: 'dark' },
]

// `canvas` is --color-bg-canvas of the theme, used for the browser chrome colour.
// All five accents share the same pure neutral light/dark canvas scale.
const NEUTRAL_CANVAS = Object.freeze({ light: '#ffffff', dark: '#101115' })
export const accents = [
  { id: 'blue', label: '靛蓝', canvas: NEUTRAL_CANVAS },
  { id: 'green', label: '翠青', canvas: NEUTRAL_CANVAS },
  { id: 'violet', label: '极简紫', canvas: NEUTRAL_CANVAS },
  { id: 'orange', label: '暖琥珀', canvas: NEUTRAL_CANVAS },
  { id: 'graphite', label: '石墨', canvas: NEUTRAL_CANVAS },
]

export const DEFAULT_ACCENT = 'blue'
export const SYSTEM_LIGHT_THEME = 'light'
export const SYSTEM_DARK_THEME = 'dark'

export const THEME_STORAGE_KEY = 'theme'
export const ACCENT_STORAGE_KEY = 'theme_accent'

const VALID_THEME_IDS = themes.map((t) => t.id)
const VALID_ACCENT_IDS = accents.map((a) => a.id)

// Retired accent ids → current accent. `indigo` was the stored default for
// everyone, and blue is the new default, so it maps to blue.
export const LEGACY_ACCENT_MAP = Object.freeze({
  indigo: 'blue',
  ocean: 'blue',
  sakura: 'orange',
})

// Retired theme ids → { mode, accent }.
export const LEGACY_THEME_MAP = Object.freeze({
  business: { mode: 'light', accent: 'blue' },
  'business-dark': { mode: 'dark', accent: 'blue' },
  'fresh-green': { mode: 'light', accent: 'green' },
  'sakura-day': { mode: 'light', accent: 'orange' },
  'sakura-night': { mode: 'dark', accent: 'orange' },
  'neko-dark': { mode: 'dark', accent: 'blue' },
  sakura: { mode: 'light', accent: 'orange' },
  cyberpunk: { mode: 'light', accent: 'orange' },
  midnight: { mode: 'dark', accent: 'orange' },
})

const ThemeContextKey = Symbol('ThemeContext')

// Stored values are arbitrary strings: `constructor` must not reach Object.prototype.
function own(map, key) {
  return typeof key === 'string' && Object.hasOwn(map, key) ? map[key] : undefined
}

/**
 * Resolve a stored or requested theme id to a mode and (optionally) an
 * accent. Unknown values fall back to following the system.
 */
export function resolveThemePreference(value) {
  const raw = typeof value === 'string' ? value.trim() : ''
  if (VALID_THEME_IDS.includes(raw)) return { mode: raw, accent: null }
  const legacy = own(LEGACY_THEME_MAP, raw)
  if (legacy) return { ...legacy }
  return { mode: 'system', accent: null }
}

export function normalizeThemePreference(value) {
  return resolveThemePreference(value).mode
}

/** Map a stored or requested accent id (current or retired) to a current id. */
export function normalizeAccent(value) {
  const raw = typeof value === 'string' ? value.trim() : ''
  if (VALID_ACCENT_IDS.includes(raw)) return raw
  return own(LEGACY_ACCENT_MAP, raw) || DEFAULT_ACCENT
}

export function themeScheme(id) {
  if (id === 'light' || id === 'dark') return id
  const legacy = own(LEGACY_THEME_MAP, id)
  if (legacy) return legacy.mode
  return 'light'
}

function readStorage(key) {
  try {
    return localStorage.getItem(key)
  } catch {
    return null
  }
}

function writeStorage(key, value) {
  try {
    localStorage.setItem(key, value)
  } catch {
    // Storage unavailable (private mode); the choice still applies this session.
  }
}

/**
 * Read the persisted preference, migrating retired theme and accent ids in
 * place so the stored values always match the current vocabulary afterwards.
 */
export function readThemePreference() {
  const storedTheme = readStorage(THEME_STORAGE_KEY)
  const storedAccent = readStorage(ACCENT_STORAGE_KEY)
  const resolved = resolveThemePreference(storedTheme)
  const accent = normalizeAccent(resolved.accent || storedAccent)
  if (own(LEGACY_THEME_MAP, storedTheme)) {
    writeStorage(THEME_STORAGE_KEY, resolved.mode)
    writeStorage(ACCENT_STORAGE_KEY, accent)
  } else if (own(LEGACY_ACCENT_MAP, storedAccent)) {
    writeStorage(ACCENT_STORAGE_KEY, accent)
  }
  return { mode: resolved.mode, accent }
}

function systemMedia() {
  return typeof window !== 'undefined' && typeof window.matchMedia === 'function'
    ? window.matchMedia('(prefers-color-scheme: dark)')
    : null
}

export const ThemeProvider = defineComponent({
  name: 'ThemeProvider',
  setup(props, { slots }) {
    const media = systemMedia()
    const systemDark = ref(Boolean(media?.matches))
    const initial = readThemePreference()
    const currentThemeId = ref(initial.mode)
    const currentAccent = ref(initial.accent)

    // Concrete scheme written to <html data-theme>.
    const resolvedTheme = computed(() => {
      if (currentThemeId.value === 'system') return systemDark.value ? SYSTEM_DARK_THEME : SYSTEM_LIGHT_THEME
      return currentThemeId.value
    })
    const resolvedScheme = computed(() => resolvedTheme.value)

    function apply() {
      const root = document.documentElement
      root.setAttribute('data-theme', resolvedTheme.value)
      root.setAttribute('data-accent', currentAccent.value)
      const canvas = accents.find((accent) => accent.id === currentAccent.value).canvas[resolvedTheme.value]
      document.querySelector('meta[name="theme-color"]')?.setAttribute('content', canvas)
    }

    // Accepts mode ids and retired palette ids (mapped to mode + accent).
    function setTheme(id) {
      if (typeof id !== 'string') return
      if (!VALID_THEME_IDS.includes(id) && !own(LEGACY_THEME_MAP, id)) return
      const resolved = resolveThemePreference(id)
      currentThemeId.value = resolved.mode
      writeStorage(THEME_STORAGE_KEY, resolved.mode)
      if (resolved.accent) {
        currentAccent.value = resolved.accent
        writeStorage(ACCENT_STORAGE_KEY, resolved.accent)
      }
      apply()
    }

    // Accepts current accent ids and retired ones (mapped).
    function setAccent(id) {
      if (!VALID_ACCENT_IDS.includes(id) && !own(LEGACY_ACCENT_MAP, id)) return
      const next = normalizeAccent(id)
      currentAccent.value = next
      writeStorage(ACCENT_STORAGE_KEY, next)
      apply()
    }

    function onSystemChange(event) {
      systemDark.value = Boolean(event.matches)
      apply()
    }

    media?.addEventListener?.('change', onSystemChange)
    onBeforeUnmount(() => media?.removeEventListener?.('change', onSystemChange))

    apply()

    provide(ThemeContextKey, {
      currentThemeId,
      currentAccent,
      resolvedTheme,
      resolvedScheme,
      setTheme,
      setAccent,
      themes,
      accents,
    })

    return () => slots.default?.()
  },
})

export function useOptionalTheme() {
  return inject(ThemeContextKey, null)
}

export function useTheme() {
  const ctx = useOptionalTheme()
  if (!ctx) throw new Error('useTheme must be used within ThemeProvider')
  return ctx
}
