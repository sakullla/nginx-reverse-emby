// Recently picked keys per picker kind, persisted in localStorage under
// nre_picker_recent_<kind> (newest first, at most 8). One shared ref per kind
// keeps every mounted picker of that kind in sync.
import { ref } from 'vue'

export const RECENT_PICKS_LIMIT = 8
export const RECENT_PICKS_PREFIX = 'nre_picker_recent_'

const stores = new Map()

export function recentStorageKey(kind) {
  return `${RECENT_PICKS_PREFIX}${String(kind || 'default')}`
}

function storage() {
  try {
    return typeof globalThis !== 'undefined' && globalThis.localStorage ? globalThis.localStorage : null
  } catch {
    return null
  }
}

function validKey(value) {
  return (typeof value === 'string' && value !== '') || (typeof value === 'number' && Number.isFinite(value))
}

export function readRecentKeys(kind) {
  try {
    const raw = storage()?.getItem(recentStorageKey(kind))
    const parsed = raw ? JSON.parse(raw) : []
    return Array.isArray(parsed) ? parsed.filter(validKey).slice(0, RECENT_PICKS_LIMIT) : []
  } catch {
    return []
  }
}

function writeRecentKeys(kind, keys) {
  try {
    storage()?.setItem(recentStorageKey(kind), JSON.stringify(keys))
  } catch {
    // storage full or disabled: recent picks are a convenience only
  }
}

/** Newest-first merge of picked keys into the existing list, deduplicated. */
export function mergeRecentKeys(existing, picked, limit = RECENT_PICKS_LIMIT) {
  const incoming = (Array.isArray(picked) ? picked : [picked]).filter(validKey)
  const seen = new Set()
  const result = []
  for (const key of [...incoming.reverse(), ...existing]) {
    const id = String(key)
    if (seen.has(id)) continue
    seen.add(id)
    result.push(key)
    if (result.length >= limit) break
  }
  return result
}

export function useRecentPicks(kind) {
  const storeKey = recentStorageKey(kind)
  let keys = stores.get(storeKey)
  if (!keys) {
    keys = ref(readRecentKeys(kind))
    stores.set(storeKey, keys)
  }
  function remember(picked) {
    const next = mergeRecentKeys(keys.value, picked)
    keys.value = next
    writeRecentKeys(kind, next)
  }
  return { keys, remember }
}

/** Test helper: forget the in-memory copies (storage stays untouched). */
export function resetRecentPicksCache() {
  stores.clear()
}
