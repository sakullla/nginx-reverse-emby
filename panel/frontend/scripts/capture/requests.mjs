// Request recorder helpers for capture-ui.mjs (NRE_CAPTURE_RECORD_REQUESTS=1).
//
// Every /panel-api request of a scenario step is recorded as
// { method, path, query, source, t } where `source` is "network" (seen by the
// browser) or "dev-mock" (answered in-process by the DEV mocks and described
// by src/api/devRequestLog.js as the request production would send). Each
// step then gets derived flags:
//
// - perAgentFanout: two or more requests to /agents/{id}/(relay-listeners|
//   traffic-summary|certificates) in one step (one request per node);
// - duplicates: the same method and URL (path + sorted query) requested two
//   or more times in one step;
// - duplicatesWithinLoad: the same, counted within one document load. Steps
//   that open several pages naturally repeat the per-load bootstrap requests
//   (/auth/verify, /info, ...); this flag only shows real duplicates.
//
// Pure module: no Playwright or Node APIs, so unit tests import it directly.

export const PANEL_API_PREFIX = '/panel-api'
export const PER_AGENT_FANOUT_RE = /^\/agents\/([^/]+)\/(relay-listeners|traffic-summary|certificates)$/

function text(value) {
  return value == null ? '' : String(value)
}

/** Sorted, stringified query object (empty values dropped). */
export function normalizeQuery(query) {
  const entries = query instanceof URLSearchParams
    ? [...query.entries()]
    : Object.entries(query || {})
  const out = {}
  for (const [key, value] of entries.sort(([left], [right]) => left.localeCompare(right))) {
    if (value === undefined || value === null || value === '') continue
    out[key] = text(value)
  }
  return out
}

/**
 * Parse a browser request URL into { path, query } relative to /panel-api,
 * or null when it is not a panel API request.
 */
export function parsePanelApiUrl(rawUrl) {
  let url
  try {
    url = new URL(rawUrl, 'http://capture.local')
  } catch {
    return null
  }
  const index = url.pathname.indexOf(PANEL_API_PREFIX)
  if (index === -1) return null
  const rest = url.pathname.slice(index + PANEL_API_PREFIX.length)
  if (rest && !rest.startsWith('/')) return null
  return { path: rest || '/', query: normalizeQuery(url.searchParams) }
}

/** Normalize one record from either source. */
export function normalizeRequestRecord(raw = {}) {
  let path = text(raw.path)
  let query = normalizeQuery(raw.query)
  if (!path && raw.url) {
    const parsed = parsePanelApiUrl(raw.url)
    if (parsed) {
      path = parsed.path
      query = parsed.query
    }
  }
  const record = {
    method: text(raw.method || 'GET').toUpperCase(),
    path: path || '/',
    query,
    source: raw.source === 'dev-mock' ? 'dev-mock' : 'network'
  }
  if (Number.isFinite(raw.t)) record.t = Math.round(raw.t)
  if (Number.isInteger(raw.load)) record.load = raw.load
  if (raw.fn) record.fn = text(raw.fn)
  return record
}

/** method + path + sorted query, the identity used for duplicates. */
export function requestKey(record) {
  const query = new URLSearchParams(normalizeQuery(record.query)).toString()
  return `${text(record.method).toUpperCase()} ${record.path}${query ? `?${query}` : ''}`
}

/** Per-agent fan-out in one step: { flagged, count, agents, kinds }. */
export function perAgentFanout(records = []) {
  const agents = new Set()
  const kinds = new Set()
  let count = 0
  for (const record of records) {
    const match = PER_AGENT_FANOUT_RE.exec(record.path)
    if (!match) continue
    count += 1
    agents.add(decodeURIComponent(match[1]))
    kinds.add(match[2])
  }
  return { flagged: count >= 2, count, agents: [...agents].sort(), kinds: [...kinds].sort() }
}

/** Requests sent two or more times in one step: [{ key, count }], most repeated first. */
export function duplicateRequests(records = []) {
  const counts = new Map()
  for (const record of records) {
    const key = requestKey(record)
    counts.set(key, (counts.get(key) || 0) + 1)
  }
  return [...counts.entries()]
    .filter(([, count]) => count >= 2)
    .map(([key, count]) => ({ key, count }))
    .sort((left, right) => right.count - left.count || left.key.localeCompare(right.key))
}

/** Duplicates counted within each document load: [{ key, count, load }]. */
export function duplicateRequestsWithinLoad(records = []) {
  const byLoad = new Map()
  for (const record of records) {
    const load = Number.isInteger(record.load) ? record.load : 0
    if (!byLoad.has(load)) byLoad.set(load, [])
    byLoad.get(load).push(record)
  }
  return [...byLoad.entries()]
    .sort(([left], [right]) => left - right)
    .flatMap(([load, group]) => duplicateRequests(group).map((item) => ({ ...item, load })))
}

/** Long-task summary of one step: { count, totalMs, maxMs }. */
export function summarizeLongTasks(entries = []) {
  let total = 0
  let max = 0
  for (const entry of entries) {
    const duration = Number(entry?.duration) || 0
    total += duration
    if (duration > max) max = duration
  }
  return { count: entries.length, totalMs: Math.round(total), maxMs: Math.round(max) }
}

/**
 * Report entry of one step: every request plus the derived flags. Records
 * are sorted by time so the report reads in request order.
 */
export function summarizeStepRequests(rawRecords = []) {
  const requests = rawRecords.map(normalizeRequestRecord).sort((left, right) => (left.t ?? 0) - (right.t ?? 0))
  const fanout = perAgentFanout(requests)
  const duplicates = duplicateRequests(requests)
  const loads = new Set(requests.map((record) => (Number.isInteger(record.load) ? record.load : 0)))
  return {
    total: requests.length,
    documentLoads: loads.size,
    perAgentFanout: fanout.flagged,
    perAgentFanoutRequests: fanout.count,
    perAgentFanoutAgents: fanout.agents.length,
    duplicates,
    duplicatesWithinLoad: duplicateRequestsWithinLoad(requests),
    requests
  }
}

/**
 * Collector for one browser context: add() records, take() returns and
 * clears the records of the current step. `now` is injectable for tests.
 */
export function createRequestCollector({ now = () => Date.now() } = {}) {
  let records = []
  let startedAt = now()
  let load = 0
  return {
    start() {
      records = []
      startedAt = now()
    },
    /** A new document started loading (main-frame navigation request). */
    newLoad() {
      load += 1
    },
    add(raw) {
      const record = normalizeRequestRecord({ ...raw, t: now() - startedAt, load })
      records.push(record)
      return record
    },
    addUrl(method, url, source = 'network') {
      const parsed = parsePanelApiUrl(url)
      if (!parsed) return null
      return this.add({ method, ...parsed, source })
    },
    take() {
      const taken = records
      records = []
      startedAt = now()
      return taken
    },
    size() {
      return records.length
    }
  }
}
