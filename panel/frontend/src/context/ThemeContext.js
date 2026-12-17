import { computed, defineComponent, inject, onBeforeUnmount, provide, ref } from 'vue'

// Design system v2 theming.
//
// A preference is a colour mode (system / light / dark) plus an accent
// palette. The document receives the concrete scheme in data-theme
// ("light" | "dark") and the accent in data-accent. Retired palette ids
// from the previous design system are migrated on read.
export const themes = [
  { id: 'system', emoji: '🖥️', label: '跟随系统', scheme: 'auto' },
  { id: 'light', emoji: '☀️', label: '浅色', scheme: 'light' },
  { id: 'dark', emoji: '🌙', label: '深色', scheme: 'dark' },
]

export const accents = [
  { id: 'indigo', label: '靛蓝' },
  { id: 'sakura', label: '樱粉' },
  { id: 'green', label: '清新绿' },
  { id: 'ocean', label: '海蓝' },
]

export const DEFAULT_ACCENT = 'indigo'
export const SYSTEM_LIGHT_THEME = 'light'
export const SYSTEM_DARK_THEME = 'dark'

export const THEME_STORAGE_KEY = 'theme'
export const ACCENT_STORAGE_KEY = 'theme_accent'

const VALID_THEME_IDS = themes.map((t) => t.id)
const VALID_ACCENT_IDS = accents.map((a) => a.id)

// Retired theme ids → { mode, accent }. `accent: null` keeps the stored accent.
export const LEGACY_THEME_MAP = Object.freeze({
  business: { mode: 'light', accent: 'indigo' },
  'business-dark': { mode: 'dark', accent: 'indigo' },
  'fresh-green': { mode: 'light', accent: 'green' },
  'sakura-day': { mode: 'light', accent: 'sakura' },
  'sakura-night': { mode: 'dark', accent: 'sakura' },
  'neko-dark': { mode: 'dark', accent: 'ocean' },
  sakura: { mode: 'light', accent: 'sakura' },
  cyberpunk: { mode: 'light', accent: 'sakura' },
  midnight: { mode: 'dark', accent: 'sakura' },
})

const ThemeContextKey = Symbol('ThemeContext')

/**
 * Resolve a stored or requested theme id to a mode and (optionally) an
 * accent. Unknown values fall back to following the system.
 */
export function resolveThemePreference(value) {
  const raw = typeof value === 'string' ? value.trim() : ''
  if (VALID_THEME_IDS.includes(raw)) return { mode: raw, accent: null }
  const legacy = LEGACY_THEME_MAP[raw]
  if (legacy) return { ...legacy }
  return { mode: 'system', accent: null }
}

export function normalizeThemePreference(value) {
  return resolveThemePreference(value).mode
}

export function normalizeAccent(value) {
  return VALID_ACCENT_IDS.includes(value) ? value : DEFAULT_ACCENT
}

export function themeScheme(id) {
  if (id === 'light' || id === 'dark') return id
  const legacy = LEGACY_THEME_MAP[id]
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
 * Read the persisted preference, migrating retired ids in place so the
 * stored value always matches the v2 vocabulary afterwards.
 */
export function readThemePreference() {
  const storedTheme = readStorage(THEME_STORAGE_KEY)
  const storedAccent = readStorage(ACCENT_STORAGE_KEY)
  const resolved = resolveThemePreference(storedTheme)
  const accent = normalizeAccent(resolved.accent || storedAccent)
  if (storedTheme && LEGACY_THEME_MAP[storedTheme]) {
    writeStorage(THEME_STORAGE_KEY, resolved.mode)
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
    }

    // Accepts v2 mode ids and retired palette ids (mapped to mode + accent).
    function setTheme(id) {
      if (typeof id !== 'string') return
      if (!VALID_THEME_IDS.includes(id) && !LEGACY_THEME_MAP[id]) return
      const resolved = resolveThemePreference(id)
      currentThemeId.value = resolved.mode
      writeStorage(THEME_STORAGE_KEY, resolved.mode)
      if (resolved.accent) {
        currentAccent.value = resolved.accent
        writeStorage(ACCENT_STORAGE_KEY, resolved.accent)
      }
      apply()
    }

    function setAccent(id) {
      if (!VALID_ACCENT_IDS.includes(id)) return
      currentAccent.value = id
      writeStorage(ACCENT_STORAGE_KEY, id)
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
