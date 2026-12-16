import { computed, ref } from 'vue'
import zhCN from './locales/zh-CN'
import enUS from './locales/en-US'

export const LOCALE_STORAGE_KEY = 'nre_locale'
export const DEFAULT_LOCALE = 'zh-CN'
export const SUPPORTED_LOCALES = Object.freeze(['zh-CN', 'en-US'])

export const LOCALE_OPTIONS = Object.freeze([
  { value: 'zh-CN', label: '中文', fullLabel: '简体中文' },
  { value: 'en-US', label: 'EN', fullLabel: 'English' }
])

const MESSAGES = Object.freeze({
  'zh-CN': zhCN,
  'en-US': enUS
})

export function isTestEnvironment() {
  try {
    if (typeof import.meta !== 'undefined' && import.meta.env && import.meta.env.MODE === 'test') {
      return true
    }
  } catch {
    // ignore
  }
  try {
    if (typeof process !== 'undefined' && process.env && (process.env.VITEST || process.env.NODE_ENV === 'test')) {
      return true
    }
  } catch {
    // ignore
  }
  return false
}

export function normalizeLocale(raw) {
  if (typeof raw !== 'string') return null
  const normalized = raw.trim().toLowerCase()
  if (!normalized) return null
  if (normalized === 'en' || normalized.startsWith('en-') || normalized.startsWith('en_')) {
    return 'en-US'
  }
  if (normalized === 'zh' || normalized.startsWith('zh-') || normalized.startsWith('zh_')) {
    return 'zh-CN'
  }
  return null
}

function safeStorage() {
  try {
    return typeof globalThis !== 'undefined' && globalThis.localStorage ? globalThis.localStorage : null
  } catch {
    return null
  }
}

export function resolveLocale({
  storage = safeStorage(),
  browserLanguage,
  fallback = DEFAULT_LOCALE,
  isTestEnv = isTestEnvironment()
} = {}) {
  let stored = null
  try {
    stored = storage ? storage.getItem(LOCALE_STORAGE_KEY) : null
  } catch {
    stored = null
  }
  const fromStorage = normalizeLocale(stored)
  if (fromStorage) return fromStorage

  if (browserLanguage !== undefined) {
    return normalizeLocale(browserLanguage) || fallback
  }

  if (isTestEnv) {
    return fallback
  }

  const navLang = typeof navigator !== 'undefined'
    ? (navigator.language || (Array.isArray(navigator.languages) ? navigator.languages[0] : ''))
    : ''
  return normalizeLocale(navLang) || fallback
}

export function resolveInitialLocale(browserLanguage, storage = safeStorage()) {
  return resolveLocale({
    storage,
    browserLanguage,
    fallback: DEFAULT_LOCALE,
    isTestEnv: false
  })
}

function applyDocumentLang(code) {
  try {
    if (typeof document !== 'undefined' && document.documentElement) {
      document.documentElement.lang = code
    }
  } catch {
    // ignore in non-DOM environments
  }
}

function persistLocale(code, storage = safeStorage()) {
  try {
    if (storage) {
      storage.setItem(LOCALE_STORAGE_KEY, code)
    }
  } catch {
    // ignore storage quota/privacy errors
  }
}

const initialTestEnv = isTestEnvironment()
const initialResolved = resolveLocale({ isTestEnv: initialTestEnv })

export const locale = ref(initialResolved)

applyDocumentLang(initialResolved)
if (!initialTestEnv) {
  // Eagerly persist initial resolved locale on first visit so embedded
  // same-origin sakullla-plugins iframes reading localStorage.nre_locale stay in sync.
  persistLocale(initialResolved)
}

export function initLocale({ persist = true, browserLanguage, storage = safeStorage(), isTestEnv = isTestEnvironment() } = {}) {
  const resolved = resolveLocale({ storage, browserLanguage, isTestEnv })
  locale.value = resolved
  applyDocumentLang(resolved)
  if (persist) {
    persistLocale(resolved, storage)
  }
  return resolved
}

export function setLocale(nextLocale, { persist = true, storage = safeStorage() } = {}) {
  const normalized = normalizeLocale(nextLocale) || DEFAULT_LOCALE
  locale.value = normalized
  applyDocumentLang(normalized)
  if (persist) {
    persistLocale(normalized, storage)
  }
  return normalized
}

export function toggleLocale() {
  return setLocale(locale.value === 'en-US' ? 'zh-CN' : 'en-US')
}

function lookupPath(dict, key) {
  if (!dict || typeof key !== 'string') return undefined
  if (Object.prototype.hasOwnProperty.call(dict, key) && typeof dict[key] === 'string') {
    return dict[key]
  }
  const parts = key.split('.')
  let cur = dict
  for (let i = 0; i < parts.length; i += 1) {
    if (cur == null || typeof cur !== 'object') {
      return undefined
    }
    const rest = parts.slice(i).join('.')
    if (Object.prototype.hasOwnProperty.call(cur, rest) && typeof cur[rest] === 'string') {
      return cur[rest]
    }
    const part = parts[i]
    if (!Object.prototype.hasOwnProperty.call(cur, part)) {
      return undefined
    }
    cur = cur[part]
  }
  return typeof cur === 'string' ? cur : undefined
}

function interpolate(template, params) {
  if (!params || typeof params !== 'object') return template
  return template.replace(/\{(\w+)\}/g, (match, token) => (
    Object.prototype.hasOwnProperty.call(params, token) && params[token] !== undefined
      ? String(params[token])
      : match
  ))
}

export function t(key, params) {
  const active = locale.value
  const raw = lookupPath(MESSAGES[active], key) ?? lookupPath(MESSAGES[DEFAULT_LOCALE], key)
  if (raw === undefined) return String(key)
  return interpolate(raw, params)
}

export function useI18n() {
  const isEnglish = computed(() => locale.value === 'en-US')
  const isChinese = computed(() => locale.value === 'zh-CN')
  return {
    locale,
    isEnglish,
    isChinese,
    localeOptions: LOCALE_OPTIONS,
    setLocale,
    toggleLocale,
    t
  }
}

if (typeof window !== 'undefined' && typeof window.addEventListener === 'function' && !initialTestEnv) {
  window.addEventListener('storage', (event) => {
    if (event.key !== LOCALE_STORAGE_KEY) return
    const next = normalizeLocale(event.newValue)
    if (next && next !== locale.value) {
      locale.value = next
      applyDocumentLang(next)
    }
  })
}
