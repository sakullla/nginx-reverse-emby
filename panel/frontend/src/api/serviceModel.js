// Pure service center model helpers (no transport): list query params,
// view/list/preview normalization, error enrichment and input building.
// Shared by the runtime client (services.js) and the DEV mocks.

export const SERVICE_KINDS = Object.freeze(['web', 'port'])
export const SERVICE_PROTOCOLS = Object.freeze(['tcp', 'udp', 'tcp_udp'])
export const SERVICE_STATUSES = Object.freeze(['active', 'pending', 'degraded', 'failed', 'disabled', 'blocked', 'deleting'])
export const SERVICE_ATTENTION_STATUS = 'attention'
export const SERVICE_BATCH_ACTIONS = Object.freeze(['enable', 'disable', 'delete'])
export const SERVICE_SORT_KEYS = Object.freeze(['id', 'name', 'updated_at', 'status', 'traffic'])
export const SERVICE_PATH_MODES = Object.freeze(['auto', 'direct', 'relay', 'custom'])
export const SERVICE_CUTOVER_MODES = Object.freeze(['replace', 'parallel'])
/** Backend clamps page_size to this value (service.MaxListPageSize). */
export const SERVICE_LIST_MAX_PAGE_SIZE = 100
/** Statuses that change on their own; detail views poll while they last. */
export const SERVICE_TRANSITIONAL_STATUSES = Object.freeze(['pending', 'deleting'])

const ALL_AGENT_FILTERS = new Set(['', '__all__', 'all', '*'])

function text(value) {
  return value == null ? '' : String(value).trim()
}

function positiveInteger(value) {
  const number = Number(value)
  return Number.isInteger(number) && number > 0 ? number : null
}

function arrayOf(value) {
  return Array.isArray(value) ? value : []
}

/** Idempotency-Key value for one user intent (reuse it when retrying the same submit). */
export function newServiceIdempotencyKey() {
  if (globalThis.crypto?.randomUUID) return `svc:${globalThis.crypto.randomUUID()}`
  const bytes = new Uint8Array(16)
  if (globalThis.crypto?.getRandomValues) {
    globalThis.crypto.getRandomValues(bytes)
  } else {
    for (let index = 0; index < bytes.length; index += 1) bytes[index] = Math.floor(Math.random() * 256)
  }
  return `svc:${Array.from(bytes, (value) => value.toString(16).padStart(2, '0')).join('')}`
}

function normalizeSort(value) {
  const raw = text(value)
  if (!raw) return ''
  const key = raw.replace(/^-/, '')
  return SERVICE_SORT_KEYS.includes(key) ? raw : ''
}

/** Facets GET /services can aggregate (facets=tags → { tags: { tag: count } }). */
export const SERVICE_LIST_FACETS = Object.freeze(['tags'])

function positiveId(value) {
  const number = Number(value)
  return Number.isFinite(number) && number > 0 ? String(Math.trunc(number)) : ''
}

/**
 * Query params for GET /services. Unset dimensions are omitted; kind "all"
 * and the all-agents filter mean no filter. page_size is clamped to the
 * backend maximum. Omitting page/page_size (all: true) lists every service.
 *
 * agentId (agent_id) selects the entry node only; viaAgentId (via_agent_id)
 * selects services whose path uses the node anywhere. relayListenerId and/or
 * relayListenerIds (relay_listener_id, a comma list) select the services
 * using any of the relay listeners. facets ('tags' or
 * ['tags']) asks for tag counts over the other filters.
 */
export function buildServiceListParams({
  kind,
  agentId,
  agentFilter,
  viaAgentId,
  via_agent_id: viaAgentIdAlias,
  egressProfileId,
  relayListenerId,
  relayListenerIds,
  facets,
  status,
  tag,
  tags,
  q,
  page,
  pageSize,
  page_size: pageSizeAlias,
  sort,
  all = false
} = {}) {
  const params = {}
  const kindValue = text(kind).toLowerCase()
  if (SERVICE_KINDS.includes(kindValue)) params.kind = kindValue
  const agent = text(agentId != null ? agentId : agentFilter)
  if (!ALL_AGENT_FILTERS.has(agent)) params.agent_id = agent
  const via = text(viaAgentId != null ? viaAgentId : viaAgentIdAlias)
  if (!ALL_AGENT_FILTERS.has(via)) params.via_agent_id = via
  const egress = positiveId(egressProfileId)
  if (egress) params.egress_profile_id = egress
  const listeners = [...new Set([relayListenerId, ...(Array.isArray(relayListenerIds) ? relayListenerIds : [])]
    .map(positiveId)
    .filter(Boolean))]
  if (listeners.length) params.relay_listener_id = listeners.join(',')
  const statusValue = text(status).toLowerCase()
  if (statusValue) params.status = statusValue
  const tagValue = text(tag) || (Array.isArray(tags) ? text(tags.find((item) => text(item))) : '')
  if (tagValue) params.tag = tagValue
  const query = text(q)
  if (query) params.q = query
  const sortValue = normalizeSort(sort)
  if (sortValue) params.sort = sortValue
  const facetList = (Array.isArray(facets) ? facets : text(facets).split(','))
    .map((item) => text(item).toLowerCase())
    .filter((item) => SERVICE_LIST_FACETS.includes(item))
  if (facetList.length) params.facets = [...new Set(facetList)].join(',')
  if (!all) {
    params.page = positiveInteger(page) || 1
    const size = positiveInteger(pageSize != null ? pageSize : pageSizeAlias) || 20
    params.page_size = Math.min(size, SERVICE_LIST_MAX_PAGE_SIZE)
  }
  return params
}

/** Normalize one service view (GET /services, /services/{id}). */
export function normalizeServiceView(raw) {
  if (!raw || typeof raw !== 'object' || Array.isArray(raw)) return raw
  const id = positiveInteger(raw.id)
  const rawPath = raw.path && typeof raw.path === 'object' ? { ...raw.path } : { requested: '', mode: '', summary: '', determined: false }
  const observedRtt = raw.observed_rtt_ms ?? rawPath.observed_rtt_ms
  const numericRtt = observedRtt != null && Number.isFinite(Number(observedRtt)) ? Number(observedRtt) : undefined
  const perfHint = raw.performance_hint && typeof raw.performance_hint === 'object'
    ? { ...raw.performance_hint }
    : (rawPath.performance_hint && typeof rawPath.performance_hint === 'object' ? { ...rawPath.performance_hint } : undefined)
  if (numericRtt !== undefined) rawPath.observed_rtt_ms = numericRtt
  if (perfHint) rawPath.performance_hint = perfHint
  const view = {
    ...raw,
    id: id || raw.id,
    kind: text(raw.kind).toLowerCase(),
    name: text(raw.name),
    entry_agent_id: text(raw.entry_agent_id),
    entry_agent_platform: text(raw.entry_agent_platform),
    service_agent_id: text(raw.service_agent_id),
    enabled: raw.enabled === true,
    status: text(raw.status).toLowerCase(),
    status_reason: text(raw.status_reason),
    tags: arrayOf(raw.tags).map((tag) => text(tag)).filter(Boolean),
    entry: raw.entry && typeof raw.entry === 'object' ? { ...raw.entry } : {},
    backends: arrayOf(raw.backends).map((backend) => ({ ...backend })),
    load_balancing: raw.load_balancing && typeof raw.load_balancing === 'object' ? { ...raw.load_balancing } : {},
    routing: raw.routing && typeof raw.routing === 'object' ? { ...raw.routing } : {},
    options: raw.options && typeof raw.options === 'object' ? { ...raw.options } : {},
    path: rawPath,
    nodes: arrayOf(raw.nodes).map((node) => ({ ...node, roles: arrayOf(node?.roles) })),
    checks: arrayOf(raw.checks).map((check) => ({ ...check, stale: check?.stale === true })),
    remediations: arrayOf(raw.remediations).map((item) => ({ ...item }))
  }
  if (numericRtt !== undefined) view.observed_rtt_ms = numericRtt
  else delete view.observed_rtt_ms
  if (perfHint) view.performance_hint = perfHint
  else delete view.performance_hint
  if (raw.listen_error && typeof raw.listen_error === 'object') view.listen_error = { ...raw.listen_error }
  else delete view.listen_error
  return view
}

function normalizeServiceTraffic(raw) {
  if (!raw || typeof raw !== 'object') return null
  const used = Number(raw.used_bytes)
  return {
    used_bytes: Number.isFinite(used) && used >= 0 ? used : 0,
    cycle_start: text(raw.cycle_start),
    cycle_end: text(raw.cycle_end)
  }
}

function normalizeCountMap(raw) {
  const out = {}
  if (!raw || typeof raw !== 'object') return out
  for (const [key, value] of Object.entries(raw)) {
    const name = text(key)
    const number = Number(value)
    if (name && Number.isFinite(number) && number > 0) out[name] = Math.trunc(number)
  }
  return out
}

/** Normalize the facets object: { tags: { tag: count } } (absent facets are omitted). */
export function normalizeServiceFacets(raw) {
  const facets = {}
  if (!raw || typeof raw !== 'object') return facets
  for (const [name, counts] of Object.entries(raw)) facets[name] = normalizeCountMap(counts)
  return facets
}

/**
 * Normalize the list envelope into { items, total, page, page_size, counts, facets }.
 * Items keep the per-page traffic {used_bytes, cycle_start, cycle_end} when the
 * backend includes it (omitted while traffic stats are disabled).
 */
export function normalizeServiceListResponse(data = {}) {
  const raw = Array.isArray(data?.services) ? data.services : (Array.isArray(data?.items) ? data.items : [])
  const items = raw.map((item) => {
    const view = normalizeServiceView(item)
    if (!view || typeof view !== 'object') return view
    const traffic = normalizeServiceTraffic(item?.traffic)
    if (traffic) view.traffic = traffic
    else delete view.traffic
    return view
  })
  const total = Number(data?.total)
  const page = Number(data?.page)
  const pageSize = Number(data?.page_size)
  const counts = data?.counts && typeof data.counts === 'object' ? data.counts : {}
  return {
    items,
    total: Number.isFinite(total) && total >= 0 ? total : items.length,
    page: Number.isInteger(page) && page > 0 ? page : 1,
    page_size: Number.isInteger(pageSize) && pageSize > 0 ? pageSize : Math.max(items.length, 1),
    counts: {
      all: Number(counts.all) || 0,
      web: Number(counts.web) || 0,
      port: Number(counts.port) || 0,
      attention: Number(counts.attention) || 0,
      ...(counts.impaired != null ? { impaired: Number(counts.impaired) || 0 } : {})
    },
    facets: normalizeServiceFacets(data?.facets)
  }
}

/** Normalize the preview answer: { valid, errors[{field,message}], plan }. */
export function normalizeServicePreview(data = {}) {
  const preview = data?.preview && typeof data.preview === 'object' ? data.preview : data
  return {
    valid: preview?.valid === true,
    ...(preview?.version && { version: text(preview.version) }),
    ...(preview?.impact && { impact: preview.impact }),
    ...(preview?.plan_token && { plan_token: text(preview.plan_token) }),
    errors: arrayOf(preview?.errors).map((item) => ({ field: text(item?.field), message: text(item?.message) })),
    plan: preview?.plan && typeof preview.plan === 'object' ? preview.plan : null
  }
}

/** Normalize POST /services/preflight response (non-blocking backend & DNS checks + OS firewall command). */
export function normalizeServicePreflight(data = {}) {
  const raw = data?.preflight && typeof data.preflight === 'object' ? data.preflight : data
  const normalizeBackend = (row) => row && typeof row === 'object'
    ? {
        index: Number.isInteger(row.index) ? row.index : 0,
        checked_at: text(row.checked_at || raw.checked_at),
        healthy: typeof row.healthy === 'boolean' ? row.healthy : null,
        checked: row.checked === true,
        agent_id: text(row.agent_id),
        agent_name: text(row.agent_name),
        mode: text(row.mode).toLowerCase(),
        target: text(row.target),
        reachable: row.reachable === true,
        status: text(row.status).toLowerCase(),
        reason_code: text(row.reason_code),
        http_status_code: Number(row.http_status_code) || 0,
        latency_ms: Number(row.latency_ms) || 0,
        elapsed_ms: Number(row.elapsed_ms) || 0,
        tls_warning: text(row.tls_warning),
        error: text(row.error),
        message: text(row.message)
      }
    : null
  const backends = arrayOf(raw?.backends).map(normalizeBackend).filter(Boolean)
  const backend = normalizeBackend(raw?.backend) || backends[0] || null
  const dns = raw?.dns && typeof raw.dns === 'object'
    ? {
        checked: raw.dns.checked === true,
        domain: text(raw.dns.domain),
        status: text(raw.dns.status).toLowerCase(),
        resolved_ips: arrayOf(raw.dns.resolved_ips).map(text).filter(Boolean),
        cname: text(raw.dns.cname),
        expected_ips: arrayOf(raw.dns.expected_ips).map(text).filter(Boolean),
        expected_host: text(raw.dns.expected_host),
        suggested_type: text(raw.dns.suggested_type),
        suggested_value: text(raw.dns.suggested_value),
        message: text(raw.dns.message),
        error: text(raw.dns.error)
      }
    : null
  return {
    entry_agent_id: text(raw?.entry_agent_id),
    entry_agent_name: text(raw?.entry_agent_name),
    entry_agent_platform: text(raw?.entry_agent_platform),
    service_agent_id: text(raw?.service_agent_id),
    service_agent_name: text(raw?.service_agent_name),
    firewall_command: text(raw?.firewall_command),
    backend,
    backends: backends.length || !backend ? backends : [backend],
    dns,
    blocking: raw?.blocking === true,
    checked_at: text(raw?.checked_at)
  }
}

/**
 * Enrich a request error with the service center contract:
 * - code: validation_failed | service_conflict | resource_in_use | quota_exceeded | ...
 * - fields: [{ field, message }] and fieldErrors: { field: message }
 * - conflict (409), forbidden (403), notFound (404)
 * - services / hiddenServicesCount for resource_in_use rejections
 * The original Error instance is returned so callers keep the message.
 */
export function normalizeServiceError(error) {
  if (!error || typeof error !== 'object') return error
  const data = error.response?.data && typeof error.response.data === 'object' ? error.response.data : {}
  const status = Number(error.status ?? error.response?.status) || 0
  const fields = arrayOf(data.fields).map((item) => ({ field: text(item?.field), message: text(item?.message) }))
    .filter((item) => item.field || item.message)
  const fieldErrors = {}
  for (const item of fields) {
    if (item.field && !fieldErrors[item.field]) fieldErrors[item.field] = item.message
  }
  error.status = status || error.status
  error.code = text(data.code) || error.code || ''
  error.fields = fields
  error.fieldErrors = fieldErrors
  error.conflict = status === 409 || error.code === 'service_conflict'
  error.forbidden = status === 403
  error.notFound = status === 404
  error.services = arrayOf(data.services).map((ref) => ({ ...ref }))
  error.hiddenServicesCount = Number(data.hidden_services_count) || 0
  return error
}

/** Validated batch body { action, ids } (unique positive IDs). */
export function buildServiceBatchInput(action, ids) {
  const value = text(action).toLowerCase()
  if (!SERVICE_BATCH_ACTIONS.includes(value)) throw new Error('service batch action is invalid')
  const list = [...new Set(arrayOf(ids).map((id) => positiveInteger(id)).filter(Boolean))]
  if (list.length === 0) throw new Error('service ids are required')
  return { action: value, ids: list }
}

/**
 * Normalize a batch answer: { action, items[{ id, ok, error, fields, service,
 * operation }], succeeded, failed }. Item operations are service operations
 * ({ id, kind, agents }), not revision envelopes.
 */
export function normalizeServiceBatchResult(batch = {}, action = '') {
  const source = batch && typeof batch === 'object' ? batch : {}
  const items = arrayOf(source.items).map((item) => ({
    id: Number(item?.id) || 0,
    ok: item?.ok === true,
    error: text(item?.error),
    fields: arrayOf(item?.fields),
    service: item?.service ? normalizeServiceView(item.service) : null,
    operation: item?.operation || null
  }))
  return {
    action: text(source.action) || text(action),
    items,
    succeeded: items.filter((item) => item.ok).length,
    failed: items.filter((item) => !item.ok).length
  }
}

function cloneJSON(value) {
  return value == null ? value : JSON.parse(JSON.stringify(value))
}

/**
 * Build a complete PUT input from a service view (for edits that start from
 * the stored service). Control-plane state (status, nodes, checks, state,
 * revision, managed listener) is not part of the input. Basic auth users are
 * sent without passwords so the stored hashes are kept, and rule-era values
 * in options.legacy_unmapped are preserved verbatim.
 */
export function serviceInputFromView(view = {}) {
  const options = cloneJSON(view.options || {}) || {}
  if (options.basic_auth) {
    options.basic_auth = {
      enabled: options.basic_auth.enabled === true,
      realm: text(options.basic_auth.realm),
      users: arrayOf(options.basic_auth.users).map((user) => ({ username: text(user?.username) })).filter((user) => user.username)
    }
  }
  options.proxy_redirect = view.options?.proxy_redirect === true
  options.pass_proxy_headers = view.options?.pass_proxy_headers === true
  const routing = cloneJSON(view.routing || {}) || {}
  delete routing.managed_listener_id
  const input = {
    kind: text(view.kind),
    name: text(view.name),
    entry_agent_id: text(view.entry_agent_id),
    enabled: view.enabled === true,
    tags: arrayOf(view.tags).map((tag) => text(tag)).filter(Boolean),
    entry: cloneJSON(view.entry || {}) || {},
    backends: cloneJSON(arrayOf(view.backends)),
    load_balancing: cloneJSON(view.load_balancing || {}) || {},
    routing,
    options
  }
  if (text(view.service_agent_id)) input.service_agent_id = text(view.service_agent_id)
  if (view.policy_ref) input.policy_ref = cloneJSON(view.policy_ref)
  if (view.egress_profile_id != null) input.egress_profile_id = view.egress_profile_id
  if (view.access_log_enabled != null) input.access_log_enabled = view.access_log_enabled === true
  return input
}

/** Entry node plus every node that runs part of the service. */
export function serviceAgentIds(view = {}) {
  const ids = new Set()
  if (text(view.entry_agent_id)) ids.add(text(view.entry_agent_id))
  if (text(view.service_agent_id)) ids.add(text(view.service_agent_id))
  for (const node of arrayOf(view.nodes)) {
    if (text(node?.agent_id)) ids.add(text(node.agent_id))
  }
  return [...ids]
}

export function serviceReadBlocked(error) {
  return Boolean(error?.forbidden || error?.notFound || [401, 403, 404].includes(Number(error?.status ?? error?.response?.status)))
}

function sampleTime(view) {
  let result = 0
  for (const rows of [view.health?.targets, view.checks]) {
    for (const row of rows || []) result = Math.max(result, Date.parse(row?.checked_at) || 0)
  }
  return result
}

// List and detail queries may complete out of order. Only prefer the other
// response with positive evidence for the same object. On ties the caller's
// current request wins, including expiry and redaction at the same timestamp.
export function currentServiceSnapshot(current, other) {
  if (!current || !other || String(current.id) !== String(other.id)) return current
  const revision = Number(current.revision)
  const candidate = Number(other.revision)
  if (revision > 0 && candidate > 0 && revision !== candidate) return candidate > revision ? other : current
  const updated = Date.parse(current.updated_at)
  const alternative = Date.parse(other.updated_at)
  if (updated && alternative && updated !== alternative) return alternative > updated ? other : current
  const checked = sampleTime(current)
  const previous = sampleTime(other)
  return checked > 0 && previous > checked ? other : current
}

export function serviceIssuanceFailure(view) {
  return view?.checks?.find(check => check?.kind === 'certificate_issuance' && !check.stale && check.status === 'failed')
}

// The control plane records both healthy and unhealthy samples while it
// waits for a threshold. Do not call a server error a failed policy when
// the policy accepts that response or its threshold has not been met.
export function unexpectedServerError(target) {
  return !target?.stale && target?.reason === 'unexpected_status' && target.status_code >= 500 && target.status_code <= 599 &&
    target.protocol === 'http' && Date.parse(target.checked_at) > 0
}

export function serviceMonitorExpired(view) {
  const health = view?.health
  return Boolean(health?.stale || (health?.agent_id && view.entry_agent_id && health.agent_id !== view.entry_agent_id))
}

export function serviceMonitorTargets(view) {
  const targets = new Map()
  for (const item of view?.health?.targets || []) {
    const index = Number(item?.backend)
    if (item?.backend == null || !Number.isInteger(index) || index < 0 ||
      (view.backends?.length && index >= view.backends.length)) continue
    const old = serviceMonitorExpired(view) ||
      (item.service_id && view.id && Number(item.service_id) !== Number(view.id)) ||
      (item.revision && view.revision && Number(item.revision) !== Number(view.revision)) ||
      (item.protocol && view.kind && item.protocol !== (view.kind === 'port' ? 'tcp' : 'http'))
    const target = old ? { backend: index, stale: true, state: 'unknown', reason: 'stale' } : item
    const previous = targets.get(index)
    if (!previous || (previous.stale && !target.stale) ||
      (Boolean(previous.stale) === Boolean(target.stale) && (Date.parse(target.checked_at) || 0) >= (Date.parse(previous.checked_at) || 0))) {
      targets.set(index, target)
    }
  }
  return targets
}

export function serviceProbeTarget(backend) {
  return text(backend?.url) || (backend?.host && backend?.port ? formatServiceHostPort(backend.host, backend.port) : '')
}

export function probeTimedOut(check = {}) {
  return check.status === 'timeout' || check.reason_code === 'timeout' || /timed?\s*out|deadline exceeded|超时/i.test(check.message || '')
}

const PROBE_OK = new Set(['ok', 'connected', 'ready', 'http_status'])
const PROBE_FAILED = new Set(['failed', 'error', 'blocked', 'network_error'])

// One-off checks describe a connection, never ongoing health. For older
// responses where stale is missing, reject evidence from a different
// revision, protocol, target or node before choosing the most recent row.
export function serviceProbeReadings(view = {}, { latency = false, expired = false } = {}) {
  const readings = new Map()
  const mode = view.path?.mode || view.routing?.path_mode
  if ((!latency && (view.health || view.options?.health_check)) || mode === 'custom' ||
    (view.kind === 'port' && (view.entry?.protocol === 'udp' || view.entry?.listen_mode === 'proxy'))) return readings
  const dial = mode === 'relay' ? view.service_agent_id : view.entry_agent_id
  const configured = view.backends?.length ? new Set(view.backends.map(serviceProbeTarget)) : null
  for (const [index, check] of (view.checks || []).entries()) {
    if (check?.kind !== 'probe' || Boolean(check.stale) !== expired) continue
    if (expired && (!check.published_revision || !check.target)) continue
    if (dial && check.agent_id && check.agent_id !== dial) continue
    if (check.mode && view.kind && check.mode !== (view.kind === 'port' ? 'tcp' : 'http')) continue
    if (check.published_revision && view.revision && Number(check.published_revision) !== Number(view.revision)) continue
    if (configured && check.target && !configured.has(check.target)) continue
    const time = Date.parse(check.checked_at) || 0
    const prior = readings.get(check.target)
    if (prior && prior.time > time) continue
    const timeout = probeTimedOut(check)
    const code = Number(check.http_status_code || /^HTTP ([1-5]\d\d)$/i.exec(check.message)?.[1]) || 0
    const failed = !timeout && (PROBE_FAILED.has(check.status) || check.healthy === false || (code >= 500 && code <= 599))
    const ok = !timeout && !failed && (PROBE_OK.has(check.status) || check.healthy === true)
    readings.set(check.target, { check, time, index, code, timeout, failed, ok, agentId: check.agent_id || dial })
  }
  return readings
}

export function serviceNeedsAttention(view = {}) {
  if (!view) return false
  const status = text(view.status).toLowerCase()
  if (['disabled', 'deleting', 'deleted'].includes(status) || view.enabled === false || view.deletion?.pending) return false
  if (['failed', 'degraded', 'blocked'].includes(status)) return true
  if (text(view.certificate?.state || view.state?.certificate?.state).toLowerCase() === 'error' ||
    text(view.cutover?.last_error || view.state?.cutover?.last_error) || serviceIssuanceFailure(view)) return true
  if (view.health) {
    if (!view.health.targets?.length) return !serviceMonitorExpired(view) && Number(view.health.unhealthy) > 0
    return [...serviceMonitorTargets(view).values()].some(target => !target.stale && (target.state === 'unhealthy' || unexpectedServerError(target)))
  }
  return [...serviceProbeReadings(view).values()].some(row => row.failed)
}

/** Format a port protocol string cleanly (tcp -> TCP, udp -> UDP, tcp_udp -> TCP+UDP). */
export function formatServiceProtocol(protocol) {
  const value = text(protocol).toLowerCase()
  if (value === 'tcp_udp') return 'TCP+UDP'
  if (value === 'udp') return 'UDP'
  return 'TCP'
}

/** Keep IPv6 unambiguous when displaying a port or a range. */
export function formatServiceHostPort(host, port) {
  const name = text(host)
  if (!name || !port) return name || text(port)
  const address = name.includes(':') ? `[${name.replace(/^\[|\]$/g, '')}]` : name
  return `${address}:${port}`
}

/** Human readable entry: frontend URL (web) or protocol host:port[-end] (port). */
export function serviceEntryLabel(view = {}) {
  const entry = view.entry || {}
  if (view.kind === 'web') return text(entry.frontend_url)
  const host = text(entry.listen_host) || '0.0.0.0'
  const port = Number(entry.listen_port) || 0
  const end = Number(entry.listen_port_end) || 0
  const protocol = formatServiceProtocol(entry.protocol)
  if (!port) return protocol
  const ports = end > port ? `${port}-${end}` : port
  return `${protocol} ${formatServiceHostPort(host, ports)}`
}
