// Pure helpers for the server-side list contracts of 02 ADR-3/4/5 (no
// transport): query params and response normalizers for the paged /agents
// list, the /agents/options and /relay-listeners/options picker sources and
// the batch /traffic-summaries endpoint. Shared by the runtime client
// (runtime.js) and the DEV mocks.
import { normalizeAgentList } from './serviceReferences.js'

/** Panel statuses counted by GET /agents (paged) next to `all`. */
export const AGENT_LIST_STATUSES = Object.freeze(['online', 'offline', 'failed', 'pending', 'upgrade'])
/** Query parameters that switch GET /agents to the paged contract. */
export const AGENT_LIST_PARAM_KEYS = Object.freeze(['page', 'page_size', 'q', 'status', 'connection', 'sync', 'offline_for', 'upgrade', 'mode', 'tag', 'sort', 'facets'])
/**
 * Facets the paged lists (/agents, /certificates, /relay-listeners, like
 * /services) can aggregate: facets=tags → { tags: { tag: count } }, counted
 * over every active filter except the tag filter.
 */
export const LIST_FACETS = Object.freeze(['tags'])
/** Backend cap of GET /agents page_size in paged mode. */
export const AGENT_LIST_MAX_PAGE_SIZE = 100
/** Backend cap of the options endpoints' page_size. */
export const OPTIONS_MAX_PAGE_SIZE = 200
export const OPTIONS_DEFAULT_PAGE_SIZE = 50
/** Backend cap of ids_only results (select all matching). */
export const OPTIONS_MAX_IDS = 10000
/** Backend cap of agent ids per GET /traffic-summaries request. */
export const TRAFFIC_SUMMARIES_MAX_IDS = 100

const ALL_AGENT_FILTERS = new Set(['', '__all__', 'all', '*'])

function text(value) {
  return value == null ? '' : String(value).trim()
}

function positiveInteger(value) {
  const number = Number(value)
  return Number.isInteger(number) && number > 0 ? number : null
}

function nonNegativeNumber(value) {
  const number = Number(value)
  return Number.isFinite(number) && number >= 0 ? number : 0
}

function nullableBytes(value) {
  if (value == null || value === '') return null
  const number = Number(value)
  return Number.isFinite(number) ? number : null
}

function arrayOf(value) {
  return Array.isArray(value) ? value : []
}

/** Comma list or array → de-duplicated, trimmed id strings. */
export function normalizeIdList(value) {
  const raw = Array.isArray(value) ? value : text(value).split(',')
  return [...new Set(raw.map((item) => text(item)).filter(Boolean))]
}

/** 'tags', ['tags'] or 'tags,other' → the supported facets as a comma list ('' when none). */
export function listFacetsParam(value) {
  const raw = Array.isArray(value) ? value : text(value).split(',')
  const facets = [...new Set(raw.map((item) => text(item).toLowerCase()).filter((item) => LIST_FACETS.includes(item)))]
  return facets.join(',')
}

/** Normalize a facets object: { tags: { tag: count } } (counts > 0; absent facets omitted). */
export function normalizeListFacets(raw) {
  const facets = {}
  if (!raw || typeof raw !== 'object') return facets
  for (const [name, counts] of Object.entries(raw)) {
    const out = {}
    if (counts && typeof counts === 'object') {
      for (const [key, value] of Object.entries(counts)) {
        const tag = text(key)
        const number = Number(value)
        if (tag && Number.isFinite(number) && number > 0) out[tag] = Math.trunc(number)
      }
    }
    facets[name] = out
  }
  return facets
}

/** Tag facet → [{ tag, count }], most used first, then by name. */
export function tagFacetEntries(facets) {
  return Object.entries(facets?.tags || {})
    .map(([tag, count]) => ({ tag, count: Number(count) || 0 }))
    .sort((left, right) => right.count - left.count || left.tag.localeCompare(right.tag))
}

function pageParams(params, { defaultSize, maxSize }) {
  const page = positiveInteger(params.page) || 1
  const size = positiveInteger(params.pageSize != null ? params.pageSize : params.page_size) || defaultSize
  return { page, page_size: Math.min(size, maxSize) }
}

function sortParam(value) {
  const raw = text(value)
  return /^-?[a-z_]+$/i.test(raw) ? raw : ''
}

// The URL's upgrade=1 opens the old upgrade guide. Only the list API
// receives upgrade as a filter. Keep a deliberate "no" distinct from unset.
export function agentConditions(params = {}) {
  const connection = text(params.connection).toLowerCase()
  const sync = text(params.sync).toLowerCase()
  const upgrade = text(params.upgrade).toLowerCase()
  const seconds = Number(params.offlineFor ?? params.offline_for)
  return {
    connection: ['online', 'offline'].includes(connection) ? connection : '',
    sync: ['synced', 'failed', 'pending'].includes(sync) ? sync : '',
    upgrade: ['1', 'true'].includes(upgrade) ? '1' : ['0', 'false'].includes(upgrade) ? '0' : '',
    offline_for: Number.isSafeInteger(seconds) && seconds > 0 && seconds <= 9223372036 ? String(seconds) : ''
  }
}

/**
 * GET /agents paged-mode params: q, status, connection, sync, offline_for,
 * upgrade, mode, tag, sort (field or
 * -field), facets ('tags'), page and page_size (≤100). Always carries page
 * so the backend answers with the paged envelope.
 */
export function buildAgentListParams(params = {}) {
  const query = pageParams(params, { defaultSize: 20, maxSize: AGENT_LIST_MAX_PAGE_SIZE })
  const q = text(params.q)
  if (q) query.q = q
  const status = text(params.status).toLowerCase()
  if (status && status !== 'all') query.status = status
  for (const [key, value] of Object.entries(agentConditions(params))) {
    if (value) query[key] = value
  }
  const mode = text(params.mode)
  if (mode && mode !== 'all') query.mode = mode
  const tag = text(params.tag)
  if (tag) query.tag = tag
  const sort = sortParam(params.sort)
  if (sort) query.sort = sort
  const facets = listFacetsParam(params.facets)
  if (facets) query.facets = facets
  return query
}

function normalizeCounts(raw, keys) {
  const counts = { all: 0 }
  for (const key of keys) counts[key] = 0
  if (raw && typeof raw === 'object') {
    for (const [key, value] of Object.entries(raw)) counts[key] = nonNegativeNumber(value)
  }
  return counts
}

/**
 * Normalize { agents, total, page, page_size, counts, facets? } into
 * { items, total, page, page_size, counts } plus facets when the response
 * carries them (facets=tags).
 */
export function normalizeAgentsPageResponse(data = {}) {
  const raw = Array.isArray(data?.agents) ? data.agents : arrayOf(data?.items)
  const items = normalizeAgentList(raw)
  const total = Number(data?.total)
  const result = {
    items,
    total: Number.isFinite(total) && total >= 0 ? total : items.length,
    page: positiveInteger(data?.page) || 1,
    page_size: positiveInteger(data?.page_size) || Math.max(items.length, 1),
    counts: normalizeCounts(data?.counts, AGENT_LIST_STATUSES)
  }
  if (data?.facets && typeof data.facets === 'object') result.facets = normalizeListFacets(data.facets)
  return result
}

/**
 * GET /agents/options params: q, status, tag, ids (resolve selected values),
 * ids_only (every matching id) and page/page_size (≤200).
 */
export function buildAgentOptionsParams(params = {}) {
  const idsOnly = params.idsOnly === true || params.ids_only === true
  const query = idsOnly ? {} : pageParams(params, { defaultSize: OPTIONS_DEFAULT_PAGE_SIZE, maxSize: OPTIONS_MAX_PAGE_SIZE })
  const q = text(params.q)
  if (q) query.q = q
  const status = text(params.status).toLowerCase()
  if (status && status !== 'all') query.status = status
  const tag = text(params.tag)
  if (tag) query.tag = tag
  const ids = normalizeIdList(params.ids)
  if (ids.length) query.ids = ids.join(',')
  if (idsOnly) query.ids_only = 1
  const sort = sortParam(params.sort)
  if (sort) query.sort = sort
  return query
}

/** One /agents/options row. */
export function normalizeAgentOption(raw) {
  if (!raw || typeof raw !== 'object') return null
  const id = text(raw.id)
  if (!id) return null
  const status = text(raw.status).toLowerCase()
  return {
    id,
    name: text(raw.name) || id,
    platform: text(raw.platform),
    status,
    online: raw.online === undefined ? status !== 'offline' : raw.online === true,
    mode: text(raw.mode),
    tags: arrayOf(raw.tags).map(text).filter(Boolean),
    host: text(raw.host),
    last_seen: text(raw.last_seen)
  }
}

/**
 * GET /relay-listeners/options params: q, agent_id, enabled, tag (CSV,
 * any of), exclude_ids, ids, ids_only and page/page_size (≤200).
 */
export function buildRelayListenerOptionsParams(params = {}) {
  const idsOnly = params.idsOnly === true || params.ids_only === true
  const query = idsOnly ? {} : pageParams(params, { defaultSize: OPTIONS_DEFAULT_PAGE_SIZE, maxSize: OPTIONS_MAX_PAGE_SIZE })
  const q = text(params.q)
  if (q) query.q = q
  const agent = text(params.agentId != null ? params.agentId : params.agent_id)
  if (!ALL_AGENT_FILTERS.has(agent)) query.agent_id = agent
  const downloadFor = text(params.downloadForAgent ?? params.download_for_agent)
  if (downloadFor) query.download_for_agent = downloadFor
  if (typeof params.enabled === 'boolean') query.enabled = params.enabled
  const tags = normalizeIdList(params.tag)
  if (tags.length) query.tag = tags.join(',')
  const excluded = normalizeIdList(params.excludeIds != null ? params.excludeIds : params.exclude_ids)
  if (excluded.length) query.exclude_ids = excluded.join(',')
  const ids = normalizeIdList(params.ids)
  if (ids.length) query.ids = ids.join(',')
  if (idsOnly) query.ids_only = 1
  const sort = sortParam(params.sort)
  if (sort) query.sort = sort
  return query
}

/** One /relay-listeners/options row. */
export function normalizeRelayListenerOption(raw) {
  if (!raw || typeof raw !== 'object') return null
  const id = positiveInteger(raw.id)
  if (!id) return null
  const agentId = text(raw.agent_id)
  return {
    id,
    name: text(raw.name),
    agent_id: agentId,
    agent_name: text(raw.agent_name) || agentId,
    host: text(raw.host),
    port: positiveInteger(raw.port) || 0,
    enabled: raw.enabled !== false,
    status: text(raw.status).toLowerCase(),
    tags: arrayOf(raw.tags).map(text).filter(Boolean)
  }
}

/**
 * Normalize an options answer. Paged: { items, total, page, page_size };
 * ids_only: { ids, total, truncated }.
 */
export function normalizeOptionsResponse(data = {}, itemNormalizer, { idsOnly = false, idType = 'string' } = {}) {
  const total = Number(data?.total)
  if (idsOnly) {
    const ids = arrayOf(data?.ids)
      .map((id) => (idType === 'number' ? positiveInteger(id) : text(id)))
      .filter((id) => id !== null && id !== '')
    return {
      ids,
      total: Number.isFinite(total) && total >= 0 ? total : ids.length,
      truncated: data?.truncated === true || (Number.isFinite(total) && total > ids.length)
    }
  }
  const items = arrayOf(data?.items).map(itemNormalizer).filter(Boolean)
  return {
    items,
    total: Number.isFinite(total) && total >= 0 ? total : items.length,
    page: positiveInteger(data?.page) || 1,
    page_size: positiveInteger(data?.page_size) || Math.max(items.length, 1)
  }
}

/** One /traffic-summaries entry. */
export function normalizeTrafficSummaryLite(raw) {
  if (!raw || typeof raw !== 'object') return null
  return {
    used_bytes: nonNegativeNumber(raw.used_bytes),
    quota_bytes: nullableBytes(raw.quota_bytes),
    remaining_bytes: nullableBytes(raw.remaining_bytes),
    blocked: raw.blocked === true,
    direction: text(raw.direction) || 'both',
    cycle_start: text(raw.cycle_start),
    cycle_end: text(raw.cycle_end)
  }
}

/** { summaries: { agentId: entry } } → { agentId: normalized entry }. */
export function normalizeTrafficSummaries(data = {}) {
  const raw = data?.summaries && typeof data.summaries === 'object' ? data.summaries : (data && typeof data === 'object' ? data : {})
  const out = {}
  for (const [agentId, entry] of Object.entries(raw)) {
    const id = text(agentId)
    const summary = normalizeTrafficSummaryLite(entry)
    if (id && summary) out[id] = summary
  }
  return out
}

/** Split agent ids into /traffic-summaries batches of at most 100. */
export function chunkTrafficSummaryIds(agentIds) {
  const ids = normalizeIdList(agentIds)
  const chunks = []
  for (let index = 0; index < ids.length; index += TRAFFIC_SUMMARIES_MAX_IDS) {
    chunks.push(ids.slice(index, index + TRAFFIC_SUMMARIES_MAX_IDS))
  }
  return chunks
}
