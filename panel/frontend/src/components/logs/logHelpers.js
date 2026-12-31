import { logNodeId, upstreamAddress } from './logScope.js'
import { getAgentStatus } from '../../utils/agentHelpers.js'
import { agentOptionsQueryOptions } from '../../hooks/useAgentOptions.js'
import { serviceTimeContext } from '../service/detail/serviceContext.js'

export const PRESET_MS = Object.freeze({
  '15m': 15 * 60 * 1000,
  '1h': 60 * 60 * 1000,
  '6h': 6 * 60 * 60 * 1000,
  '24h': 24 * 60 * 60 * 1000
})

export const CLIENT_PAGE_SIZE_OPTIONS = Object.freeze([
  { value: 20, label: '20' },
  { value: 50, label: '50' },
  { value: 100, label: '100' }
])

export const AUDIT_PAGE_SIZE_OPTIONS = Object.freeze([
  { value: 20, label: '20' },
  { value: 50, label: '50' },
  { value: 100, label: '100' },
  { value: 200, label: '200' }
])

export function safeApiFn(mod, key) {
  try {
    const fn = mod?.[key]
    return typeof fn === 'function' ? fn : null
  } catch {
    return null
  }
}

export function isAgentOnline(agent) {
  return getAgentStatus(agent) === 'online'
}

export function isAgentReachable(agent) {
  return Boolean(agent && (agent.is_local || isAgentOnline(agent)))
}

export function toRFC3339(raw) {
  const val = String(raw || '').trim()
  if (!val) return ''
  const parsed = new Date(val)
  if (Number.isNaN(parsed.getTime())) return ''
  return parsed.toISOString()
}

export function logTimeOptions(t) {
  return [
    { key: 'all', value: '', label: t('logs.timeShortAll') },
    ...Object.keys(PRESET_MS).map(value => ({ key: value, value, label: t('logs.timeShort' + value) })),
    { key: 'custom', value: 'custom', label: t('logs.timeShortCustom') }
  ]
}

/** The auto-refresh entry of the panels' "More" menu; none without a state. */
export function autoRefreshItems(t, state, disabled = false) {
  if (!state) return []
  return [{ id: 'auto-refresh', label: t('logs.startRefresh'), checked: state === 'on', disabled }]
}

export function logTimeLabel(t, filter) {
  if (filter.timeRange !== 'custom') {
    return logTimeOptions(t).find(item => item.value === filter.timeRange)?.label || ''
  }
  const since = filter.since?.replace('T', ' ')
  const until = filter.until?.replace('T', ' ')
  if (since && until) {
    const end = since.slice(0, 10) === until.slice(0, 10) ? until.slice(11) : until
    return [since, end].join(' – ')
  }
  return t(since ? 'logs.sinceTime' : 'logs.untilTime', { time: since || until })
}

export function resolveTimeWindow(filter) {
  const preset = String(filter?.timeRange || '').trim()
  if (!preset) return { since: '', until: '' }
  if (preset === 'custom') {
    return {
      since: toRFC3339(filter.since),
      until: toRFC3339(filter.until)
    }
  }
  const offsetMs = PRESET_MS[preset]
  if (!offsetMs) return { since: '', until: '' }
  const now = new Date()
  return {
    since: new Date(now.getTime() - offsetMs).toISOString(),
    until: now.toISOString()
  }
}

export function formatLogTime(raw, locale) {
  if (!raw) return '—'
  const date = new Date(raw)
  if (Number.isNaN(date.getTime())) return String(raw)
  return date.toLocaleString(locale)
}

// Keep the list compact and unambiguous across locales. The full local
// timestamp, including the year, is available in the inspector.
export function shortLogTime(raw) {
  if (!raw) return '—'
  const date = new Date(raw)
  if (Number.isNaN(date.getTime())) return String(raw)
  const two = n => String(n).padStart(2, '0')
  const year = date.getFullYear() === new Date().getFullYear() ? '' : date.getFullYear() + '-'
  return `${year}${two(date.getMonth() + 1)}-${two(date.getDate())} ${two(date.getHours())}:${two(date.getMinutes())}:${two(date.getSeconds())}`
}

export function formatBytes(n, { mbDecimals = 1 } = {}) {
  if (n == null) return '—'
  const val = Number(n)
  if (!Number.isFinite(val)) return '—'
  if (val >= 1024 * 1024) return `${(val / (1024 * 1024)).toFixed(mbDecimals)} MB`
  if (val >= 1024) return `${(val / 1024).toFixed(1)} KB`
  return `${val} B`
}

export function formatBytePair(inBytes, outBytes) {
  if (!inBytes && !outBytes) return '—'
  return `↓${formatBytes(inBytes || 0)} / ↑${formatBytes(outBytes || 0)}`
}

export function formatAccessTarget(entry) {
  if (entry?.host && entry?.path) return `${entry.host}${entry.path}`
  return entry?.host || entry?.path || upstreamAddress(entry, true) || '—'
}

export function isAccessErrorEntry(entry) {
  const status = Number(entry?.status || 0)
  const outcome = String(entry?.outcome || '').toLowerCase()
  return (
    status >= 400 ||
    outcome === 'error' ||
    outcome === 'denied' ||
    outcome === 'blocked' ||
    outcome === 'unauthorized' ||
    Boolean(entry?.error)
  )
}

export function accessStatusTone(entry) {
  const status = Number(entry?.status || 0)
  const outcome = String(entry?.outcome || '').toLowerCase()
  if (status >= 500 || outcome === 'error') return 'danger'
  if (status >= 400 || outcome === 'denied' || outcome === 'blocked' || outcome === 'unauthorized') return 'warning'
  if (entry?.error) return 'danger'
  if (status >= 300 && status < 400) return 'neutral'
  if (status >= 200 && status < 300) return 'success'
  return outcome === 'ok' ? 'success' : 'neutral'
}

export function runtimeLevelTone(level) {
  switch (String(level || '').toLowerCase()) {
    case 'error':
      return 'danger'
    case 'warn':
    case 'warning':
      return 'warning'
    default:
      return 'neutral'
  }
}

export function auditResultTone(result) {
  const r = String(result || '').toLowerCase()
  if (r === 'succeeded' || r === 'ok' || r === 'allowed') return 'success'
  if (r === 'denied') return 'warning'
  if (r === 'failed' || r === 'error') return 'danger'
  return 'neutral'
}

export function formatAuditResultLabel(result, t) {
  const r = String(result || '').toLowerCase()
  if (r === 'succeeded') return t('common.succeeded')
  if (r === 'failed') return t('common.failed')
  if (r === 'denied') return t('common.denied')
  return result || t('common.unknown')
}

export function latencyClass(ms, prefix = 'logs-latency') {
  const n = Number(ms || 0)
  if (n >= 3000) return `${prefix}--danger`
  if (n >= 1000) return `${prefix}--warn`
  return ''
}

export function positiveIntString(raw) {
  if (raw == null) return ''
  const trimmed = String(raw).trim()
  if (!trimmed) return ''
  const num = Number(trimmed)
  if (!Number.isInteger(num) || num <= 0) return ''
  return String(num)
}

/**
 * Extracts the service ID from an access log entry.
 * Prefers service_id (v2 agents) and falls back to rule_id (pre-v2 agents sharing the same ID pool).
 */
export function getEntryServiceId(entry) {
  if (!entry || typeof entry !== 'object') return ''
  const fromService = positiveIntString(entry.service_id)
  if (fromService) return fromService
  return positiveIntString(entry.rule_id)
}

/**
 * Human-readable entry hint for a service (stripped frontend_url or PROTO :port[-end]).
 */
export function formatServiceEntryHint(service) {
  if (!service || typeof service !== 'object') return ''
  const entry = service.entry && typeof service.entry === 'object' ? service.entry : {}
  const kind = String(service.kind || '').trim().toLowerCase()
  const rawUrl = String(entry.frontend_url || service.frontend_url || '').trim()
  if (kind === 'web' || rawUrl) {
    if (rawUrl) {
      return rawUrl.replace(/^https?:\/\//i, '').replace(/\/+$/, '')
    }
  }
  const proto = String(entry.protocol || service.protocol || 'tcp').toUpperCase()
  const startPort = Number(entry.listen_port ?? service.listen_port ?? 0)
  const endPort = Number(entry.listen_port_end ?? service.listen_port_end ?? 0)
  if (startPort > 0) {
    const portPart = endPort > startPort ? `${startPort}-${endPort}` : `${startPort}`
    return `${proto} :${portPart}`
  }
  return ''
}

/**
 * Primary display name for a service in log tables, filters, and drawers.
 */
export function formatServiceLabel(service) {
  if (!service || typeof service !== 'object') return ''
  const name = String(service.name || '').trim()
  if (name) return name
  const entryHint = formatServiceEntryHint(service)
  if (entryHint) return entryHint
  const id = positiveIntString(service.id)
  return id ? `#${id}` : ''
}

/**
 * Protocol group ('http' | 'l4') matching the access log protocol filter.
 */
export function serviceProtocolGroup(service) {
  const kind = String(service?.kind || '').trim().toLowerCase()
  if (kind === 'port') return 'l4'
  if (kind === 'web') return 'http'
  if (service?.entry?.listen_port || service?.listen_port) return 'l4'
  return 'http'
}

/**
 * Checks whether a service is associated with a given agentId (entry, service, or active node).
 */
export function serviceMatchesAgent(service, agentId) {
  const target = String(agentId || '').trim()
  if (!target) return true
  if (!service || typeof service !== 'object') return false
  const entryAgent = String(service.entry_agent_id || '').trim()
  const serviceAgent = String(service.service_agent_id || '').trim()
  const nodes = Array.isArray(service.nodes) ? service.nodes : []
  if (!entryAgent && !serviceAgent && !nodes.length) return true
  if (entryAgent === target || serviceAgent === target) return true
  return nodes.some((node) => String(node?.agent_id || '').trim() === target)
}

/**
 * Builds a lookup map keyed by String(service.id).
 */
export function buildServiceLookupMap(services = []) {
  const map = new Map()
  if (!Array.isArray(services)) return map
  for (const svc of services) {
    const id = positiveIntString(svc?.id)
    if (!id) continue
    map.set(id, {
      id,
      kind: String(svc.kind || '').trim().toLowerCase(),
      name: formatServiceLabel(svc),
      entryHint: formatServiceEntryHint(svc),
      protocolGroup: serviceProtocolGroup(svc),
      raw: svc
    })
  }
  return map
}

/**
 * Resolves an audit event to its numeric service ID string (e.g. '12') or '' if unrelated.
 * Mirrors backend auditEventServiceID:
 *  - explicit ev.service_id (from auditEventView)
 *  - target_kind === 'service' with numeric target_id
 *  - legacy target_kind === 'http_rule' | 'l4_rule' with '<agent>:<id>' or '<id>'
 */
export function resolveAuditServiceId(ev) {
  if (!ev || typeof ev !== 'object') return ''
  const explicit = positiveIntString(ev.service_id)
  if (explicit) return explicit

  const kind = String(ev.target_kind || '').trim().toLowerCase()
  let targetId = String(ev.target_id || '').trim()
  if (!targetId) return ''

  if (kind === 'service') {
    return positiveIntString(targetId)
  }
  if (kind === 'http_rule' || kind === 'l4_rule') {
    const colonIdx = targetId.lastIndexOf(':')
    if (colonIdx >= 0) {
      targetId = targetId.slice(colonIdx + 1)
    }
    return positiveIntString(targetId)
  }
  return ''
}

export function isLegacyRuleAuditTarget(ev) {
  const kind = String(ev?.target_kind || '').trim().toLowerCase()
  return (kind === 'http_rule' || kind === 'l4_rule') && Boolean(resolveAuditServiceId(ev))
}

// Audit rows are panel-wide. A default log node is not evidence that the
// audit target belongs to that node.
export function auditIncidentNode(entry, incident) {
  if (!entry || !incident?.agentId || resolveAuditServiceId(entry) !== incident.serviceId) return ''
  if (entry.target_kind === 'service' && entry.target_id && String(entry.target_id) !== incident.serviceId) return ''
  if (isLegacyRuleAuditTarget(entry) && String(entry.target_id).includes(':') &&
      entry.target_id !== incident.agentId + ':' + incident.serviceId) return ''
  return incident.agentId
}

// A service-only incident must not acquire the current entry just because
// the user visited an audit row in the same window.
export function auditIncidentTime(entry, incident, window) {
  if (window?.since && incident?.needsNode && resolveAuditServiceId(entry) === incident.serviceId) {
    return { ...window, alert_scope: 'service' }
  }
  return window
}

export function auditResourceKinds(t) {
  return [
    { value: '', label: t('logs.allResources') },
    { value: 'service', label: t('logs.kindService') },
    { value: 'certificate', label: t('logs.kindCert') },
    { value: 'relay_listener', label: t('logs.kindRelay') },
    { value: 'egress_profile', label: t('logs.kindEgress') },
    { value: 'agent', label: t('logs.kindAgent') },
    { value: 'alert_channel', label: t('logs.kindAlertChannel') },
    { value: 'alert_delivery', label: t('logs.kindAlertDelivery') },
    { value: 'plugin', label: t('logs.kindPlugin') },
    { value: 'pki', label: t('logs.kindPki') },
    { value: 'system', label: t('logs.kindSystem') },
    { value: 'http_rule', label: t('logs.legacyKindHttpRule') },
    { value: 'l4_rule', label: t('logs.legacyKindL4Rule') }
  ]
}

export function formatAuditTarget(ev) {
  if (ev?.target_kind && ev?.target_id) return `${ev.target_kind}:${ev.target_id}`
  return ev?.target_kind || ev?.target_id || '—'
}

export function formatMetadataPreview(meta) {
  if (!meta || typeof meta !== 'object' || Object.keys(meta).length === 0) return '—'
  try {
    const serialized = JSON.stringify(meta)
    return serialized.length > 140 ? `${serialized.slice(0, 140)}…` : serialized
  } catch {
    return '—'
  }
}

export function serviceDetailPath(serviceId, context, agentId) {
  const path = `/services/${encodeURIComponent(String(serviceId))}`
  const window = serviceTimeContext(context)
  const node = logNodeId(agentId)
  if (!window.since && !node) return path
  return path + '?' + new URLSearchParams({ ...window, ...(node ? { agent_id: node } : {}) })
}

export function resolveServiceHref(router, serviceId, context, agentId) {
  const path = serviceDetailPath(serviceId, context, agentId)
  try {
    return router?.resolve?.(path)?.href || path
  } catch {
    return path
  }
}

export function isInteractiveEventTarget(target) {
  return Boolean(target?.closest?.('a, button, input, select, textarea, [role="button"], [role="link"]'))
}

export function shouldInspectRow(event) {
  if (isInteractiveEventTarget(event.target)) return false
  if (event.type === 'keydown') {
    event.preventDefault()
    return !event.repeat
  }
  const selection = window.getSelection?.()
  return !selection || selection.isCollapsed || !event.currentTarget?.contains(selection.anchorNode)
}

export function navigateToService(router, event, serviceId, context, agentId) {
  const id = positiveIntString(serviceId)
  if (!id) return false
  if (event && (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey || (typeof event.button === 'number' && event.button !== 0))) {
    event.stopPropagation?.()
    return false
  }
  event?.preventDefault?.()
  event?.stopPropagation?.()
  router?.push?.(serviceDetailPath(id, context, agentId))?.catch?.(() => {})
  return true
}

// Removable filter chip shown under the logs FilterToolbar ("Status: 4xx").
export function logFilterChip(t, key, label, value) {
  return { key, label: t('logs.filterChip', { label, value }) }
}

// ---------------------------------------------------------------------------
// Node lookups without the full /agents list. The log panels pick nodes with
// NodePicker (GET /agents/options); these helpers turn option rows into the
// small agent shape the panels read (id, name, status, is_local) and pick
// the node a page opens with.
// ---------------------------------------------------------------------------

/** /agents/options row → { id, name, status, is_local } for the log panels. */
export function logNodeFromOption(option) {
  const id = String(option?.id || '').trim()
  if (!id) return null
  const offline = option?.online === false || String(option?.status || '').toLowerCase() === 'offline'
  return {
    id,
    name: String(option?.name || id),
    status: offline ? 'offline' : 'online',
    is_local: id === 'local',
    host: option?.host || ''
  }
}

/** How long an ids lookup read through the query client stays fresh. */
const LOG_NODE_LOOKUP_STALE_MS = 30_000

/**
 * Resolve node ids into log node rows (one /agents/options?ids= request).
 * With a queryClient the lookup goes through the shared
 * agentOptionsQueryOptions cache entry, the same one NodePicker's
 * useAgentOptionsByIds reads for its selected chip, so the page and the
 * picker never request the same ids twice.
 */
export async function fetchLogNodes(api, ids = [], { queryClient = null } = {}) {
  const wanted = [...new Set((ids || []).map((id) => String(id || '').trim()).filter(Boolean))].sort()
  const fetchAgentOptions = safeApiFn(api, 'fetchAgentOptions')
  if (!wanted.length || !fetchAgentOptions) return []
  const params = { ids: wanted, pageSize: Math.min(Math.max(wanted.length, 1), 200) }
  const page = queryClient && typeof queryClient.fetchQuery === 'function'
    ? await queryClient.fetchQuery({
      ...agentOptionsQueryOptions(params),
      queryFn: () => fetchAgentOptions(params),
      staleTime: LOG_NODE_LOOKUP_STALE_MS
    })
    : await fetchAgentOptions(params)
  return (page?.items || []).map(logNodeFromOption).filter(Boolean)
}

/**
 * The node a log view opens with: the local node, else the first online
 * node, else the first node (by name). At most three one-row requests.
 */
export async function resolvePreferredLogNode(api, { queryClient = null } = {}) {
  const fetchAgentOptions = safeApiFn(api, 'fetchAgentOptions')
  if (!fetchAgentOptions) return null
  const [local] = await fetchLogNodes(api, ['local'], { queryClient })
  if (local) return local
  for (const params of [{ status: 'online', page: 1, pageSize: 1 }, { page: 1, pageSize: 1 }]) {
    const page = await fetchAgentOptions(params)
    const row = logNodeFromOption(page?.items?.[0])
    if (row) return row
  }
  return null
}

/** Rows the access log window holds; filters and metrics apply within it. */
export const LOG_WINDOW_LIMIT = 200
