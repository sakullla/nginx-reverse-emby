// Pure formatting helpers for the node detail page and its tabs.
// Functions that produce user-visible text take the i18n `t` (and `locale`).
import { reportedTrafficBucket } from '../../../utils/trafficStats.js'

export function listTags(tags) {
  if (!Array.isArray(tags)) return []
  return tags.map((tag) => String(tag || '').trim()).filter(Boolean)
}

// ---- Services --------------------------------------------------------------

export function serviceEntryAddress(service) {
  if (service?.kind === 'web') {
    return String(service.entry?.frontend_url || '').trim()
  }
  const protocol = String(service?.entry?.protocol || 'tcp').toLowerCase()
  const host = String(service?.entry?.listen_host || '0.0.0.0').trim()
  const start = service?.entry?.listen_port
  const end = service?.entry?.listen_port_end
  if (!start) return ''
  const portText = end && Number(end) > Number(start) ? `${start}-${end}` : String(start)
  return `${protocol}://${hostPort(host, portText)}`
}

export function servicePrimary(service) {
  const name = String(service?.name || '').trim()
  return name || serviceEntryAddress(service) || `#${service?.id}`
}

export function serviceEntrySubtitle(service) {
  const entry = serviceEntryAddress(service)
  const name = String(service?.name || '').trim()
  if (!entry || entry === name) return ''
  return entry
}

export function serviceBackend(service) {
  const backends = Array.isArray(service?.backends) ? service.backends : []
  if (!backends.length) return ''
  const first = backends[0]
  let addr = ''
  if (first?.url) addr = String(first.url).trim()
  else if (first?.host && first?.port) addr = hostPort(first.host, first.port)
  else if (first?.provider_id) addr = String(first.provider_id).trim()
  if (!addr) return ''
  return backends.length > 1 ? `${addr} +${backends.length - 1}` : addr
}

export function serviceStatus(service) {
  if (service?.status) return service.status
  return service?.enabled === false ? 'disabled' : 'active'
}

// Roles this node plays for a service.
export function serviceNodeRoles(service, agentId, t, listenerIds) {
  const id = String(agentId || '')
  const roles = new Set()
  if (String(service?.entry_agent_id || '') === id) roles.add('entry')
  if (String(service?.service_agent_id || '') === id) roles.add('service')
  for (const node of service?.nodes || []) {
    if (String(node?.agent_id || '') !== id) continue
    for (const role of node.roles || []) roles.add(String(role))
  }
  if (String(service?.cutover?.from_agent_id || '') === id) roles.add('retiring')
  if (listenerIds?.size && service.routing?.relay_layers?.some(layer => Array.isArray(layer) && layer.some(listener => listenerIds.has(String(listener))))) {
    roles.add('relay')
  }
  const result = []
  if (roles.has('entry')) {
    result.push({ key: 'entry', label: t('agents.detail.services.roleEntry'), tone: 'neutral' })
  }
  if (roles.has('service')) {
    result.push({ key: 'service', label: t('agents.detail.services.roleService'), tone: 'neutral' })
  }
  if (roles.has('relay')) {
    result.push({ key: 'relay', label: t('agents.detail.services.roleRelay'), tone: 'neutral' })
  }
  if (roles.has('retiring')) {
    result.push({ key: 'retiring', label: t('agents.detail.services.roleRetiring'), tone: 'info' })
  }
  if (roles.has('deleting') && serviceStatus(service) !== 'deleting') {
    result.push({ key: 'deleting', label: t('agents.detail.services.roleDeleting'), tone: 'info' })
  }
  if (!result.length) result.push({ key: 'other', label: t('agents.impact.other'), tone: 'neutral' })
  return result
}

// ---- Certificates ----------------------------------------------------------

export function formatIssuedAt(value, locale) {
  if (value == null || value === '') return ''
  try {
    const date = typeof value === 'number'
      ? new Date(value > 1e12 ? value : value * 1000)
      : new Date(value)
    if (Number.isNaN(date.getTime())) return ''
    return date.toLocaleString(locale, {
      year: 'numeric',
      month: '2-digit',
      day: '2-digit',
      hour: '2-digit',
      minute: '2-digit',
    })
  } catch {
    return ''
  }
}

export function certificatePrimary(cert) {
  return cert?.domain || cert?.name || cert?.id || '—'
}

export function certificateSecondary(cert, t, locale) {
  const parts = []
  const domain = String(cert?.domain || '').trim()
  const name = String(cert?.name || '').trim()
  if (domain && name && name !== domain) parts.push(name)
  const issued = formatIssuedAt(cert?.last_issue_at, locale)
  if (issued) parts.push(`${t('agents.detail.certStatus.issuedAt')} ${issued}`)
  return parts.join(' · ')
}

const CERT_STATUS_TONES = {
  active: 'success',
  pending: 'info',
  issuing: 'info',
  error: 'danger',
}

export function certificateStatusBadge(cert, t) {
  if (cert?.enabled === false) {
    return { label: t('agents.detail.certStatus.disabled'), tone: 'neutral' }
  }
  const raw = String(cert?.status || '').trim()
  if (raw && CERT_STATUS_TONES[raw]) {
    return { label: t(`agents.detail.certStatus.${raw}`), tone: CERT_STATUS_TONES[raw] }
  }
  return { label: raw || t('agents.detail.certStatus.unknown'), tone: 'neutral' }
}

// ---- Relay listeners -------------------------------------------------------

function normalizePort(port) {
  const value = Number(port)
  return Number.isInteger(value) && value > 0 ? value : null
}

function resolveListenerBindHosts(listener) {
  if (Array.isArray(listener?.bind_hosts) && listener.bind_hosts.length) {
    return listener.bind_hosts.map((item) => String(item || '').trim()).filter(Boolean)
  }
  const legacyHost = String(listener?.listen_host || '').trim()
  return legacyHost ? [legacyHost] : []
}

function hostPort(host, port) {
  if (host && port) {
    const address = host.includes(':') && !host.startsWith('[') ? `[${host}]` : host
    return `${address}:${port}`
  }
  if (host) return host
  if (port) return `:${port}`
  return ''
}

function listenerEndpoint(listener) {
  const publicHost = String(listener?.public_host || '').trim()
  const host = publicHost || resolveListenerBindHosts(listener)[0] || ''
  const port = normalizePort(listener?.public_port) ?? normalizePort(listener?.listen_port)
  return hostPort(host, port) || String(listener?.listen_addr || '').trim()
}

export function listenerPrimary(listener) {
  return listener?.name || listenerEndpoint(listener) || listener?.id || '—'
}

export function listenerListenAddr(listener) {
  return hostPort(resolveListenerBindHosts(listener)[0] || '', normalizePort(listener?.listen_port))
}

export function listenerPublicAddr(listener) {
  return hostPort(String(listener?.public_host || '').trim(), normalizePort(listener?.public_port))
}

export function listenerTransportLabel(listener) {
  const mode = String(listener?.transport_mode || '').trim()
  if (mode === 'quic') return 'QUIC'
  if (mode === 'tls_tcp' || mode === 'tcp' || mode === 'tls') return 'TLS/TCP'
  return ''
}

// ---- System ----------------------------------------------------------------

export function shortSha(value) {
  const sha = String(value || '').trim()
  if (!sha) return '—'
  return sha.length > 12 ? `${sha.slice(0, 12)}...` : sha
}

// Host metrics from GET /agents/:id/stats: either `metrics` or the nested host block.
export function metricsFromAgentStats(stats = {}) {
  if (stats?.metrics) return stats.metrics
  const host = stats?.host
  if (!host || typeof host !== 'object') return null

  const metrics = {}
  let hasMetric = false
  const setMetric = (key, value) => {
    if (value === undefined || value === null) return
    metrics[key] = value
    hasMetric = true
  }

  setMetric('cpu_usage_percent', host.cpu?.usage_percent)
  setMetric('cpu_used_cores', host.cpu?.used_cores)
  setMetric('cpu_total_cores', host.cpu?.total_cores)
  setMetric('memory_usage_percent', host.memory?.usage_percent)
  setMetric('memory_used_bytes', host.memory?.used_bytes)
  setMetric('memory_total_bytes', host.memory?.total_bytes)
  setMetric('disk_usage_percent', host.disk?.usage_percent)
  setMetric('disk_used_bytes', host.disk?.used_bytes)
  setMetric('disk_total_bytes', host.disk?.total_bytes)

  const networkTotal = host.network?.total
  if (networkTotal && typeof networkTotal === 'object' && Object.keys(networkTotal).length > 0) {
    metrics.network = { ...networkTotal }
    hasMetric = true
  }

  return hasMetric ? metrics : null
}

function hasMetricValue(value) {
  return value !== null && value !== undefined && value !== ''
}

export function metricsAreEmpty(metrics = {}) {
  const keys = [
    'cpu_usage_percent', 'cpu_used_cores',
    'memory_usage_percent', 'memory_used_bytes',
    'disk_usage_percent', 'disk_used_bytes',
  ]
  if (keys.some((key) => hasMetricValue(metrics[key]))) return false
  const net = metrics.network
  return !(net && (hasMetricValue(net.rx_bytes_per_second) || hasMetricValue(net.tx_bytes_per_second)))
}

// ---- DDNS ------------------------------------------------------------------

function normalizeDdnsFamily(family) {
  const fam = family || {}
  return {
    enabled: !!fam.enabled,
    source: fam.source === 'interface' ? 'interface' : 'public_api',
    interface: String(fam.interface || ''),
  }
}

export function normalizeDdnsForm(config) {
  const c = config || {}
  const ipv4 = normalizeDdnsFamily(c.ipv4)
  const ipv6 = normalizeDdnsFamily(c.ipv6)
  return {
    enabled: c.enabled === undefined || c.enabled === null ? (ipv4.enabled || ipv6.enabled) : !!c.enabled,
    domain: String(c.domain || ''),
    ipv4,
    ipv6,
  }
}

// ---- Traffic policy form -----------------------------------------------------

export const QUOTA_UNITS = [
  { value: 'B', label: 'B', factor: 1 },
  { value: 'KiB', label: 'KiB', factor: 1024 },
  { value: 'MiB', label: 'MiB', factor: 1024 ** 2 },
  { value: 'GiB', label: 'GiB', factor: 1024 ** 3 },
  { value: 'TiB', label: 'TiB', factor: 1024 ** 4 },
]

export function bytesToQuotaInput(bytes) {
  if (bytes == null) return { value: '', unit: 'GiB' }
  const number = Number(bytes)
  if (!Number.isFinite(number) || number < 0) return { value: '', unit: 'GiB' }
  let selectedUnit = QUOTA_UNITS[0]
  for (const unit of QUOTA_UNITS) {
    if (number >= unit.factor) selectedUnit = unit
  }
  const value = number / selectedUnit.factor
  return {
    value: Number.isInteger(value) ? String(value) : String(Number(value.toFixed(3))),
    unit: selectedUnit.value,
  }
}

// null = cleared quota (unlimited); undefined = invalid input.
export function quotaInputToBytes(value, unitValue) {
  const rawValue = String(value ?? '').trim()
  if (rawValue === '') return null
  if (!/^(?:\d+(?:\.\d*)?|\.\d+)$/.test(rawValue)) return undefined
  const number = Number(rawValue)
  const unit = QUOTA_UNITS.find((item) => item.value === unitValue)
  if (!Number.isFinite(number) || number < 0 || !unit) return undefined
  const bytes = number * unit.factor
  if (!Number.isSafeInteger(Math.round(bytes)) || (bytes < 0.5 && /[1-9]/.test(rawValue))) return undefined
  return Math.round(bytes)
}

export function normalizeTrafficBreakdownRows(rows, direction) {
  if (!Array.isArray(rows)) return []
  return rows.map((row) => ({
    scope_type: String(row?.scope_type || ''),
    scope_id: String(row?.scope_id ?? ''),
    ...reportedTrafficBucket(row, direction),
  })).filter((row) => row.accounted_bytes > 0 || row.rx_bytes > 0 || row.tx_bytes > 0)
}

export function isPositiveInteger(value) {
  const number = Number(value)
  return Number.isInteger(number) && number > 0
}

export function isBlankOrPositiveInteger(value) {
  if (value == null || value === '') return true
  return isPositiveInteger(value)
}

export function isIntegerInRange(value, min, max) {
  const number = Number(value)
  return Number.isInteger(number) && number >= min && number <= max
}
