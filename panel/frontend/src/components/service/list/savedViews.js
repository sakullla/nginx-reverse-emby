// Saved filter views of the services list (localStorage
// nre_services_saved_views): name → list query.

export const SAVED_VIEWS_KEY = 'nre_services_saved_views'
export const SAVED_VIEWS_LIMIT = 20
/** URL query keys a view stores (page is never stored). */
export const SAVED_VIEW_QUERY_KEYS = Object.freeze(['kind', 'agent_id', 'via_agent_id', 'relay_listener_id', 'egress_profile_id', 'status', 'tag', 'q', 'sort', 'page_size'])

function text(value) {
  return value == null ? '' : String(value).trim()
}

function storage() {
  try {
    return globalThis.localStorage || null
  } catch {
    return null
  }
}

/** The view-relevant part of a route query (legacy agentId maps to agent_id). */
export function viewQueryFromRoute(query = {}) {
  const out = {}
  for (const key of SAVED_VIEW_QUERY_KEYS) {
    const raw = Array.isArray(query[key]) ? query[key][0] : query[key]
    const value = text(raw)
    if (value) out[key] = value
  }
  if (!out.agent_id) {
    const legacy = text(Array.isArray(query.agentId) ? query.agentId[0] : query.agentId)
    if (legacy) out.agent_id = legacy
  }
  return out
}

export function sameViewQuery(left = {}, right = {}) {
  return SAVED_VIEW_QUERY_KEYS.every((key) => text(left[key]) === text(right[key]))
}

function normalizeView(item) {
  if (!item || typeof item !== 'object') return null
  const name = text(item.name)
  if (!name) return null
  return {
    id: text(item.id) || `view-${name}`,
    name,
    query: viewQueryFromRoute(item.query || {})
  }
}

export function readSavedViews() {
  try {
    const raw = storage()?.getItem(SAVED_VIEWS_KEY)
    const parsed = raw ? JSON.parse(raw) : []
    return (Array.isArray(parsed) ? parsed : []).map(normalizeView).filter(Boolean).slice(0, SAVED_VIEWS_LIMIT)
  } catch {
    return []
  }
}

function writeSavedViews(views) {
  try {
    const store = storage()
    if (!store) return false
    store.setItem(SAVED_VIEWS_KEY, JSON.stringify(views))
    return true
  } catch {
    return false
  }
}

/** Save (or replace by name) a view; the newest view comes first. */
export function saveView(name, query, views = readSavedViews()) {
  const cleanName = text(name).slice(0, 40)
  if (!cleanName) return views
  const view = {
    id: `view-${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 6)}`,
    name: cleanName,
    query: viewQueryFromRoute(query)
  }
  const next = [view, ...views.filter((item) => item.name !== cleanName)].slice(0, SAVED_VIEWS_LIMIT)
  return writeSavedViews(next) ? next : views
}

export function deleteView(id, views = readSavedViews()) {
  const next = views.filter((item) => item.id !== id)
  return writeSavedViews(next) ? next : views
}
