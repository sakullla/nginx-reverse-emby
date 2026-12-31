// Pure presentation helpers for the Service Center list and detail views.
// Keeps formatting, traffic no-data rules, delete-impact computation and
// connectivity hints deterministic and testable without Vue or transport.
import {
  formatServiceHostPort, formatServiceProtocol, serviceEntryLabel, serviceNeedsAttention,
  serviceIssuanceFailure, serviceMonitorExpired, serviceMonitorTargets, serviceProbeReadings, serviceProbeTarget, unexpectedServerError
} from '../../../api/serviceModel.js'
import { agentTrafficBytes, formatBytes, reportedTrafficBucket } from '../../../utils/trafficStats.js'
import { nodeSyncState, offlineRetiringNode, routeMode, serviceProbe, serviceBackendCounts, serviceIssues } from '../detail/serviceHealth.js'
import { parseWebClientAddress } from '../fields/serviceAddress.js'
import { safeChangeText } from '../editor/serviceDiff.js'
import { isLoopbackEntry, isLoopbackHost, isWildcardHost, normalizedHost } from '../serviceHosts.js'

export { serviceNeedsAttention }

function text(value) {
  return value == null ? '' : String(value).trim()
}

export function isHttpUrl(value) {
  try {
    const url = new URL(text(value))
    return (url.protocol === 'http:' || url.protocol === 'https:') && Boolean(url.hostname)
  } catch {
    return false
  }
}

export function safeHttpHref(value) {
  const raw = text(value)
  return isHttpUrl(raw) ? raw : ''
}

export function serviceDisplayName(service = {}, t) {
  const name = text(service?.name)
  if (name) return name
  const entry = service?.kind === 'port' ? serviceClientAddress(service, [], t).display : serviceEntryLabel(service)
  if (entry) return entry
  if (service?.id != null && service.id !== '') {
    return t ? t('serviceShell.detail.title', { id: service.id }) : `#${service.id}`
  }
  return t ? t('serviceCenter.common.unnamed') : 'Service'
}

export function serviceKindLabel(service = {}, t) {
  const kind = text(service?.kind).toLowerCase()
  if (kind === 'port') return t('serviceCenter.kinds.port')
  return t('serviceCenter.kinds.web')
}

export function servicePortModeLabel(service = {}, t) {
  if (service?.kind !== 'port') return ''
  const mode = text(service?.entry?.listen_mode).toLowerCase() || 'tcp'
  const proto = formatServiceProtocol(service?.entry?.protocol)
  if (mode === 'tls_sni') return t('serviceCenter.portModes.tlsSni')
  if (mode === 'proxy') return t('serviceCenter.portModes.proxy')
  const start = Number(service?.entry?.listen_port) || 0
  const end = Number(service?.entry?.listen_port_end) || 0
  if (end > start) return t('serviceCenter.portModes.range', { proto })
  return proto
}

/**
 * Compact protocol/mode micro-badge for list rows, cards, topology and quick inspect.
 * For port services, label stays identical to servicePortModeLabel so existing text
 * like "TCP host:25565" never duplicates the protocol.
 */
export function serviceProtocolBadge(service = {}, t) {
  if (service?.kind === 'port') {
    const mode = text(service?.entry?.listen_mode).toLowerCase() || 'tcp'
    const rawProto = text(service?.entry?.protocol).toLowerCase()
    const label = servicePortModeLabel(service, t)
    const tone = mode === 'tls_sni' ? 'info' : (mode === 'proxy' ? 'primary' : 'neutral')
    const proto = mode === 'tls_sni'
      ? 'sni'
      : mode === 'proxy'
        ? 'proxy'
        : rawProto === 'udp'
          ? 'udp'
          : 'tcp'
    return { label, tone, mode, proto }
  }
  const url = text(service?.entry?.frontend_url).toLowerCase()
  if (url.startsWith('https://')) {
    return { label: 'HTTPS', tone: 'info', mode: 'https', proto: 'https' }
  }
  if (url.startsWith('http://')) {
    return { label: 'HTTP', tone: 'warning', mode: 'http', proto: 'http' }
  }
  return { label: t ? t('serviceCenter.kinds.web') : 'Web', tone: 'neutral', mode: 'web', proto: 'web' }
}

const REDUNDANT_SERVICE_TAGS = new Set([
  'tcp', 'udp', 'tcp_udp', 'tcp+udp', 'http', 'https', 'tls-sni', 'tls_sni', 'proxy', 'range'
])

/**
 * Filter out redundant protocol/mode tags (and tags that merely repeat the
 * service name) so compact rows keep service names readable.
 */
export function serviceDisplayTags(service = {}, max = 1) {
  const raw = Array.isArray(service?.tags) ? [...new Set(service.tags.map(text).filter(Boolean))] : []
  const lowerName = text(service?.name).toLowerCase()
  const filtered = raw.filter((tag) => {
    const lower = tag.toLowerCase()
    if (REDUNDANT_SERVICE_TAGS.has(lower)) return false
    if (lowerName && lower === lowerName) return false
    return true
  })
  return {
    visible: filtered.slice(0, max),
    hidden: filtered.slice(max),
    all: filtered
  }
}

/**
 * Present the forwarding transport mode from ServiceView.path.
 */
export function serviceTransportInfo(service = {}, t) {
  const path = service?.path || {}
  const mode = text(path.transport_mode || (path.mode === 'direct' ? 'direct' : '')).toLowerCase()
  const accelerated = path.relay_acceleration === true
  const labelKey = mode ? `serviceCenter.overview.transportModes.${mode}` : ''
  const baseLabel = labelKey ? t(labelKey) : ''
  const resolvedBase = baseLabel && baseLabel !== labelKey ? baseLabel : ''
  const label = resolvedBase
    ? (accelerated ? `${resolvedBase} · ${t('serviceCenter.overview.transportModes.accelerated')}` : resolvedBase)
    : ''
  const tone = mode === 'quic' || accelerated ? 'success' : (mode === 'tls_tcp' || mode === 'mixed' ? 'primary' : 'neutral')
  return {
    mode,
    accelerated,
    label,
    tone
  }
}

const HIGH_LATENCY_MS = 150

/**
 * Latency of the last hop: the time the node that connects to the backend
 * needed to reach it (`observed_rtt_ms` is measured by the backend probe).
 * Nothing measures the hop between the nodes, so never show it there.
 * Null without a measurement, without a current successful probe (a health
 * report does not measure it) or while the backends are not confirmed. Next to
 * a route, use `latency` of serviceRouteHops, which also covers the nodes.
 */
export function serviceBackendLatency(service = {}, t) {
  const ms = Math.round(Number(service?.observed_rtt_ms ?? service?.path?.observed_rtt_ms))
  if (!(ms > 0 && ms < Infinity)) return null
  const entries = serviceBackendEntries(service, t)
  if (!entries.length || entries.some((entry) => entry.state !== 'healthy' || entry.unexpected)) return null
  const measurements = [...serviceProbeReadings(service, { latency: true }).values()]
  if (!measurements.length || measurements.some(row => !row.ok)) return null
  return { hop: 'backend', ms, high: ms >= HIGH_LATENCY_MS, label: t('serviceCenter.overview.rttLabel') }
}

export function serviceEntrySummary(service = {}) {
  const label = serviceEntryLabel(service)
  if (service?.kind === 'port' && service?.entry?.listen_mode === 'tls_sni') {
    const hosts = Array.isArray(service.entry.sni_hosts) ? service.entry.sni_hosts.filter(Boolean) : []
    if (hosts.length) {
      return `${label} (${hosts.slice(0, 2).join(', ')}${hosts.length > 2 ? ` +${hosts.length - 2}` : ''})`
    }
  }
  return label
}

// Listen addresses belong to configuration. Clients need the entry machine,
// never the Relay host (which may be on the other end of the tunnel).
export function serviceClientAddress(service = {}, agents = [], t) {
  const entry = service.entry || {}
  if (service.kind !== 'port') {
    const parsed = parseWebClientAddress(entry.frontend_url)
    const address = parsed ? text(entry.frontend_url) : ''
    if (parsed && isLoopbackHost(parsed.host)) return { display: address, copy: address, loopback: true }
    return { display: address, copy: address }
  }
  const agent = agents.find((item) => item.id === service.entry_agent_id)
  const listen = text(entry.listen_host)
  const wildcard = isWildcardHost(listen)
  const candidate = normalizedHost(wildcard ? agent?.public_host : listen)
  const loopback = isLoopbackHost(candidate)
  const host = wildcard && loopback ? '' : candidate
  const start = Number(entry.listen_port) || 0
  const end = Number(entry.listen_port_end) || 0
  if (!Number.isInteger(start) || start < 1 || start > 65535) return { display: '', copy: '', host: '' }
  const ports = Number.isInteger(end) && end > start && end <= 65535 ? `${start}-${end}` : String(start)
  const copy = host && start ? `${host}:${ports}` : ''
  const fallback = t ? t('serviceCenter.guide.missingHost', { ports }) : ports
  const names = entry.listen_mode === 'tls_sni' && Array.isArray(entry.sni_hosts) ? entry.sni_hosts.filter(Boolean) : []
  const suffix = names.length ? ` (${names.slice(0, 2).join(', ')}${names.length > 2 ? ` +${names.length - 2}` : ''})` : ''
  return { display: (copy || fallback) + suffix, copy, host, ports, loopback: !wildcard && loopback }
}

// List and search shortcuts may copy the port alone. Never use this value
// as a working client URL or for a connectivity check.
export function serviceListAccess(service, agents) {
  const address = serviceClientAddress(service, agents)
  if (!address.copy && address.ports) return { ...address, copy: address.ports, portOnly: true }
  return address
}

export function serviceCertificateRoute(service, timeContext = {}) {
  const cert = service.certificate || service.state?.certificate
  const search = cert?.certificate_id ? `#id=${cert.certificate_id}` : cert?.domain
  return { path: '/certs', query: { ...timeContext, service_id: String(service.id), agentId: service.entry_agent_id, search } }
}

export function serviceAgentRoute(service, id, timeContext = {}) {
  if (Object.keys(timeContext).length) {
    return { path: '/agents/' + encodeURIComponent(id), query: { ...timeContext, service_id: String(service.id) } }
  }
  return `/agents/${encodeURIComponent(id)}?service_id=${encodeURIComponent(service.id)}`
}

export function serviceBackendLabel(backend, t) {
  if (!backend || typeof backend !== 'object') return ''
  if (backend.kind === 'plugin_provider' || backend.plugin_provider) {
    const provider = backend.plugin_provider || {}
    const name = text(provider.provider_id) || (t ? t('serviceCenter.common.pluginBackend') : 'Plugin')
    const instance = text(provider.instance_id)
    return instance ? `${name} · ${instance}` : name
  }
  if (text(backend.url)) return safeChangeText(backend.url)
  return text(backend.host) ? formatServiceHostPort(backend.host, backend.port) : ''
}

export function serviceBackendLabels(service = {}, t) {
  const backends = Array.isArray(service?.backends) ? service.backends : []
  return backends.map(backend => serviceBackendLabel(backend, t)).filter(Boolean)
}

function validCheckTime(value) {
  return typeof value === 'string' && !value.startsWith('0001-') && Number.isFinite(Date.parse(value)) ? value : ''
}

/**
 * Structured backend list with per-backend health state for topology cards
 * and the quick inspect drawer. `source` tells a health report (`health`) from
 * a one-time connection probe (`probe`); `timeout` marks an unanswered probe.
 */
export function serviceBackendEntries(service = {}, t) {
  const backends = Array.isArray(service?.backends) ? service.backends : []
  if (!backends.length) return []

  const healthByIndex = serviceMonitorTargets(service)
  const probes = serviceProbeReadings(service)
  return backends.map((backend, index) => {
    const label = serviceBackendLabel(backend, t)
    if (!label) return null
    const healthTarget = healthByIndex.get(index)
    if (healthTarget) {
      const state = healthTarget.stale
        ? 'unknown'
        : healthTarget.state === 'healthy'
          ? 'healthy'
          : healthTarget.state === 'unhealthy'
            ? 'unhealthy'
            : 'unknown'
      const reasonKey = healthTarget.reason ? `serviceCenter.monitoring.states.${healthTarget.reason}` : ''
      const translatedReason = reasonKey && t ? (t(reasonKey) === reasonKey ? healthTarget.reason : t(reasonKey)) : (healthTarget.reason || '')
      const detail = [
        !healthTarget.stale && healthTarget.status_code ? `HTTP ${healthTarget.status_code}` : '',
        !healthTarget.stale && state === 'unhealthy' ? translatedReason : ''
      ].filter(Boolean).join(' · ')
      return {
        index, label, state, detail, isolated: !healthTarget.stale && Boolean(healthTarget.isolated), source: 'health', timeout: false,
        unexpected: unexpectedServerError(healthTarget), stale: Boolean(healthTarget.stale), checkedAt: validCheckTime(healthTarget.checked_at)
      }
    }

    const probe = probes.get(serviceProbeTarget(backend))
    if (probe) {
      const state = probe.failed ? 'unhealthy' : probe.ok ? 'healthy' : 'unknown'
      const detail = probe.code ? 'HTTP ' + probe.code : probe.failed ? safeChangeText(probe.check.message || '') : ''
      return { index, label, state, detail, isolated: false, source: 'probe', timeout: probe.timeout, checkedAt: validCheckTime(probe.check.checked_at) }
    }

    return { index, label, state: 'unknown', detail: '', isolated: false, source: '', timeout: false }
  }).filter(Boolean)
}

export function serviceBackendSegments(service = {}, t) {
  if (service?.kind === 'port' && service?.entry?.listen_mode === 'proxy') {
    return [{ text: t('serviceCenter.common.proxyEntryNoBackend'), tone: 'neutral' }]
  }
  const labels = serviceBackendLabels(service, t)
  if (!labels.length) return [{ text: t('serviceCenter.common.noBackend'), tone: 'neutral' }]
  if (labels.length === 1) return [{ text: labels[0], tone: 'neutral' }]
  const { healthy, failed, unknown } = serviceBackendCounts(service)
  const hasHealthMonitoring = Boolean(service?.health || service?.options?.health_check)
  if (!hasHealthMonitoring && failed === 0 && healthy === 0) {
    return [{
      text: t('serviceCenter.common.multipleBackends', { first: labels[0], count: labels.length }),
      tone: 'neutral'
    }]
  }
  const segments = []
  if (failed) segments.push({ text: t('serviceCenter.guide.failedCount', { count: failed }), tone: 'danger' })
  if (unknown) segments.push({ text: t('serviceCenter.guide.unknownCount', { count: unknown }), tone: 'warning' })
  if (healthy) segments.push({ text: t('serviceCenter.guide.healthyCount', { count: healthy }), tone: 'neutral' })
  if (!segments.length) {
    segments.push({ text: t('serviceCenter.guide.unknownCount', { count: labels.length }), tone: 'warning' })
  }
  return segments
}

export function serviceBackendsSummary(service = {}, t) {
  return serviceBackendSegments(service, t).map((segment) => segment.text).join(' · ')
}

export function findAgentName(agentId, agents = []) {
  const id = text(agentId)
  if (!id) return ''
  const found = (Array.isArray(agents) ? agents : []).find((agent) => text(agent?.id) === id)
  return text(found?.name) || id
}

/** Display name of a node of the service, from its node payload (no /agents lookup). */
export function serviceNodeName(service = {}, agentId, agents = []) {
  const id = text(agentId)
  if (!id) return ''
  const nodes = Array.isArray(service?.nodes) ? service.nodes : []
  const node = nodes.find((item) => text(item?.agent_id) === id)
  if (text(node?.name)) return text(node.name)
  return findAgentName(id, agents)
}

/** Human-readable entry → service node path label for list rows and cards. */
export function serviceNodesRouteText(service = {}, agents = []) {
  const entry = serviceNodeName(service, service?.entry_agent_id, agents) || '—'
  const sid = text(service?.service_agent_id)
  if (!sid || sid === text(service?.entry_agent_id) || routeMode(service) === 'direct') return entry
  const target = serviceNodeName(service, sid, agents)
  return target ? `${entry} → ${target}` : entry
}

/** Number of relay hops on the service path (custom layers, or 1 for automatic relay). */
export function serviceRelayHopCount(service = {}) {
  const layers = Array.isArray(service?.routing?.relay_layers) ? service.routing.relay_layers : []
  const filled = layers.filter((layer) => Array.isArray(layer) && layer.some((id) => Number(id) > 0)).length
  if (filled > 0) return filled
  const mode = text(service?.path?.mode || service?.routing?.path_mode).toLowerCase()
  return mode === 'relay' || mode === 'custom' ? 1 : 0
}

/** Short path badge for the dense list: 直连, Relay ×N, or the automatic path label. */
export function servicePathBadge(service = {}, t) {
  const info = servicePathInfo(service, t)
  const hops = serviceRelayHopCount(service)
  if (hops > 0 && (info.mode === 'relay' || info.mode === 'custom')) {
    return { label: t('serviceCenter.path.relayHops', { count: hops }), tone: 'primary', mode: info.mode, relay: true }
  }
  if (info.mode === 'direct') return { label: t('serviceCenter.path.direct'), tone: 'neutral', mode: 'direct', relay: false }
  return { label: info.label, tone: info.tone, mode: info.mode, relay: false }
}

/** Current-cycle traffic carried by GET /services items; null when absent (stats off or no data). */
export function serviceCycleTraffic(service = {}) {
  const traffic = service?.traffic
  if (!traffic || typeof traffic !== 'object') return null
  const raw = traffic.used_bytes
  if (typeof raw !== 'number' && !(typeof raw === 'string' && raw.trim())) return null
  const usedBytes = Number(raw)
  if (!Number.isFinite(usedBytes) || usedBytes < 0) return null
  return { usedBytes, cycleStart: text(traffic.cycle_start), cycleEnd: text(traffic.cycle_end) }
}

// Entry nodes can have different cycle start days. Use one linear comparison
// only when all measured services on this page cover the same interval.
export function servicePageTrafficPeak(services = []) {
  let windowStart = ''
  let windowEnd = ''
  let count = 0
  let peak = 0
  for (const service of services) {
    const traffic = serviceCycleTraffic(service)
    if (!traffic) continue
    if (!traffic.cycleStart || !traffic.cycleEnd) return null
    if (count && (windowStart !== traffic.cycleStart || windowEnd !== traffic.cycleEnd)) return null
    windowStart = traffic.cycleStart
    windowEnd = traffic.cycleEnd
    peak = Math.max(peak, traffic.usedBytes)
    count++
  }
  return count > 1 && peak > 0 && Date.parse(windowStart) < Date.parse(windowEnd) ? peak : null
}

/** Whole days from now until an ISO date (negative when past); null when unknown. */
export function daysUntil(iso, now = Date.now()) {
  const time = Date.parse(text(iso))
  if (!Number.isFinite(time)) return null
  return Math.floor((time - now) / 86_400_000)
}

export function servicePathInfo(service = {}, t) {
  const path = service?.path || {}
  const mode = text(path.mode || service?.routing?.path_mode || 'auto').toLowerCase()
  const keyMap = {
    direct: 'serviceCenter.path.direct',
    relay: 'serviceCenter.path.relay',
    custom: 'serviceCenter.path.custom',
    auto: 'serviceCenter.path.auto'
  }
  const label = t(keyMap[mode] || 'serviceCenter.path.auto')
  const determined = path.determined !== false
  const tone = mode === 'relay' || mode === 'custom' ? 'primary' : (determined ? 'neutral' : 'warning')
  return {
    mode,
    label,
    determined,
    reason: text(path.reason),
    summary: text(path.summary),
    tone
  }
}

export function isHttpsWebService(service = {}) {
  return service?.kind === 'web' && text(service?.entry?.frontend_url).toLowerCase().startsWith('https://')
}

export function serviceCertificateInfo(service = {}, t) {
  if (!isHttpsWebService(service)) {
    return { applicable: false, state: 'none', label: '', detail: '', tone: 'neutral', expiry: '' }
  }
  const cert = service?.certificate || service?.state?.certificate || null
  const state = text(cert?.state).toLowerCase() || 'unknown'
  const expiry = text(cert?.not_after)
  if (state === 'ready') {
    return {
      applicable: true,
      state: 'ready',
      label: expiry ? t('serviceCenter.certificate.expiresAt', { date: formatShortDate(expiry) }) : t('serviceCenter.certificate.ready'),
      detail: text(cert?.domain),
      tone: 'success',
      expiry
    }
  }
  if (state === 'error' || state === 'failed') {
    return {
      applicable: true,
      state: 'error',
      label: t('serviceCenter.certificate.failed'),
      detail: text(cert?.last_error),
      tone: 'danger',
      expiry
    }
  }
  if (state === 'issuing' || state === 'pending') {
    return {
      applicable: true,
      state: 'pending',
      label: t('serviceCenter.certificate.preparing'),
      detail: text(cert?.domain),
      tone: 'primary',
      expiry
    }
  }
  return {
    applicable: true,
    state: 'unknown',
    label: t('serviceCenter.guide.certUnknown'),
    detail: text(cert?.domain),
    tone: 'neutral',
    expiry
  }
}

const CERT_EXPIRING_SOON_DAYS = 14

/**
 * Unified certificate badge presentation for both ServiceListRow and ServiceCard.
 * Highlights expired (<0d) as danger and expiring-soon (<14d) as warning with days tooltip.
 */
export function serviceCertificateDisplay(service = {}, t, now = Date.now()) {
  const info = serviceCertificateInfo(service, t)
  if (!info.applicable || info.state === 'unknown') {
    return { ...info, applicable: false, tone: 'neutral', text: '', title: '', days: null }
  }
  const days = info.state === 'ready' ? daysUntil(info.expiry, now) : null
  let tone = info.tone
  let shortText = info.label
  let daysHint = ''
  if (info.state === 'ready') {
    shortText = info.expiry ? formatShortDate(info.expiry) : t('serviceCenter.certificate.ready')
    if (days !== null) {
      if (days < 0) {
        tone = 'danger'
        daysHint = t('serviceCenter.certificate.expired')
      } else if (days < CERT_EXPIRING_SOON_DAYS) {
        tone = 'warning'
        daysHint = t('serviceCenter.certificate.expiresInDays', { days })
      }
    }
  }
  const parts = [`${t('serviceCenter.fields.certificate')}: ${info.label}`]
  if (daysHint) parts.push(daysHint)
  if (info.detail) parts.push(info.detail)
  return {
    ...info,
    tone,
    text: shortText,
    title: parts.join(' — '),
    days
  }
}

/**
 * Certificate problem to show under the service name: failed, expired or
 * about to expire. Null when the certificate is fine, still being issued, or
 * when serviceAttentionSummary already reports it.
 */
export function serviceCertificateNotice(service = {}, t, now = Date.now()) {
  const cert = serviceCertificateDisplay(service, t, now)
  if (!cert.applicable) return null
  const issuance = serviceIssuanceFailure(service)
  if (!issuance && !['danger', 'warning'].includes(cert.tone)) return null
  const { key } = serviceGuidance(service, t)
  if (['certError', 'deleting', 'disabled'].includes(key)) return null
  if (issuance && key !== 'issuance' && cert.state === 'ready' && cert.tone !== 'danger') {
    return {
      tone: 'warning',
      reason: t(issuance.certificate_id ? 'serviceCenter.guide.issuanceTitle' : 'serviceCenter.guide.issuanceRestricted'),
      issuance,
      action: issuance.certificate_id ? { key: 'issuance', label: t('serviceCenter.actions.fixCertificate') } : null
    }
  }
  if (!['danger', 'warning'].includes(cert.tone)) return null
  return {
    tone: cert.tone,
    reason: certificateReason(cert, t),
    action: { key: 'certificate', label: t('serviceCenter.actions.fixCertificate') }
  }
}

/** Names the backend that failed its periodic check, when it is a single one. */
export function serviceBackendFailureText(service = {}, t) {
  const failing = [...serviceMonitorTargets(service).values()].filter((target) => target.state === 'unhealthy' && !target.stale)
  if (failing.length !== 1) return ''
  const [target] = failing
  const label = serviceBackendLabel(service.backends?.[target.backend], t)
  if (!label) return ''
  const key = `serviceCenter.monitoring.states.${target.reason}`
  const known = target.reason && t(key) !== key ? t(key) : target.reason
  const reason = [known, target.status_code ? `HTTP ${target.status_code}` : ''].filter(Boolean).join(' · ')
  return t(reason ? 'serviceCenter.guide.backendHealthReason' : 'serviceCenter.guide.backendHealthTarget', { target: label, reason })
}

function certificateReason(cert, t) {
  if (cert.state !== 'ready') return t('serviceCenter.guide.certErrorTitle')
  if (cert.days < 0) return t('serviceCenter.certificate.expiredNotice')
  if (cert.days < 1) return t('serviceCenter.certificate.expiresTodayNotice')
  return t('serviceCenter.certificate.expiringNotice', { count: cert.days })
}

export function formatShortDate(iso) {
  const raw = text(iso)
  if (!raw) return ''
  const match = raw.match(/^(\d{4}-\d{2}-\d{2})/)
  return match ? match[1] : raw
}

export function formatServiceTimestamp(iso, localeValue = 'zh-CN') {
  const raw = text(iso)
  if (!raw) return '—'
  const date = new Date(raw)
  if (Number.isNaN(date.getTime())) return raw
  try {
    return new Intl.DateTimeFormat(localeValue === 'en-US' ? 'en-US' : 'zh-CN', {
      year: 'numeric',
      month: '2-digit',
      day: '2-digit',
      hour: '2-digit',
      minute: '2-digit',
      second: '2-digit',
      hour12: false
    }).format(date)
  } catch {
    return raw
  }
}

/**
 * Strictly distinguish missing/disabled traffic from a real 0-byte bucket (R10).
 * Preserve missing directions when only a partial report is available.
 */
export function resolveServiceTrafficState(rawSummary, serviceId, { enabled = true } = {}) {
  if (!enabled) return { state: 'disabled', bucket: null, nodeTotal: 0 }
  if (!rawSummary || typeof rawSummary !== 'object') {
    return { state: 'no_data', bucket: null, nodeTotal: 0 }
  }
  const buckets = Array.isArray(rawSummary.services) ? rawSummary.services : []
  const found = buckets.find((item) => String(item?.scope_id) === String(serviceId))
  const nodeTotal = agentTrafficBytes(rawSummary) ?? 0
  const direction = rawSummary.policy?.direction || rawSummary.direction || 'both'
  const bucket = reportedTrafficBucket(found, direction)
  if (bucket.rx_bytes == null && bucket.tx_bytes == null && bucket.accounted_bytes == null) {
    return { state: 'no_data', bucket: null, nodeTotal }
  }
  return { state: 'ready', bucket, nodeTotal }
}

export function formatTrafficDisplay(trafficState, t) {
  if (!trafficState || trafficState.state === 'disabled') return ''
  if (trafficState.state !== 'ready' || trafficState.bucket?.accounted_bytes == null) return t('serviceCenter.traffic.noData')
  return formatBytes(trafficState.bucket.accounted_bytes)
}

export function serviceHasNeedsUpgrade(service = {}) {
  const nodes = Array.isArray(service?.nodes) ? service.nodes : []
  if (service?.status === 'blocked' && !nodes.length) return true
  return nodes.some((node) => node?.state === 'blocked' || node?.blocked === 'needs_upgrade')
}

export function serviceNeedsUpgradeNodes(service = {}) {
  const nodes = Array.isArray(service?.nodes) ? service.nodes : []
  return nodes.filter((node) => node?.state === 'blocked' || node?.blocked === 'needs_upgrade')
}

export function serviceCanRetry(service = {}) {
  if (!service || service.status === 'disabled' || (service.enabled === false && service.status !== 'deleting')) return false
  if (['failed', 'degraded', 'pending', 'deleting'].includes(service.status)) return true
  if (service.certificate?.state === 'error' || service.state?.certificate?.state === 'error') return true
  if (serviceIssuanceFailure(service)?.certificate_id) return true
  if (service.cutover?.last_error) return true
  return false
}

// Health policy state and the latest observation can differ before the
// threshold. Keep the policy state intact while exposing the actual response.
export function serviceBackendFindings(service = {}, t) {
  const entries = serviceBackendEntries(service, t)
  const failures = entries.filter(row => row.state === 'unhealthy')
  const warnings = entries.filter(row => row.unexpected && row.state !== 'unhealthy')
  const focus = failures[0] || warnings[0]
  const counts = serviceBackendCounts(service)
  const failed = Math.max(counts.failed, failures.length)
  const total = Math.max(entries.length, counts.healthy + counts.failed + counts.unknown, failed)
  return { entries, failures, warnings, focus, failed, total, unknown: counts.unknown }
}

function backendGuidance(service, t, guide) {
  const { failed, warnings, total, focus } = serviceBackendFindings(service, t)
  if (!failed && !warnings.length) return null
  const count = failed || warnings.length
  const code = /^HTTP (\d{3})/.exec(focus?.detail || '')?.[1]
  const key = focus?.source === 'probe' ? 'probe' : 'backendHealth'
  const node = serviceNodeName(service, routeMode(service) === 'relay' ? service.service_agent_id : service.entry_agent_id)
  const alarm = guide(key, failed ? 'danger' : 'warning', { count, node, target: focus?.label })
  if (total > 1 || !failed) {
    alarm.title = t(failed ? 'serviceCenter.guide.backendAlert' : 'serviceCenter.guide.backendWarning', { total, count })
  } else if (code) {
    alarm.title = t('serviceCenter.guide.serverResponse', { code })
  }
  if (code) {
    alarm.text = t(failed ? 'serviceCenter.guide.backendReport' : 'serviceCenter.guide.backendThreshold', {
      target: focus.label, code
    })
  }
  if (!code && focus?.source === 'health') alarm.text = serviceBackendFailureText(service, t) || alarm.text
  return { ...alarm, focus, checkedAt: focus?.checkedAt || '' }
}

function changeFailure(service, failed, t, guide) {
  const result = failed ? guide('applyError', 'danger', { node: failed.name || failed.agent_id }) : guide('cutoverError', 'danger')
  const oldEntry = service.cutover?.old_entry_serving
  const current = Number(failed?.current_revision)
  if (oldEntry || (current > 0 && current < Number(failed?.required_revision))) {
    result.title = t('serviceCenter.guide.oldActive')
    result.tone = 'warning'
    const revision = current > 0 ? t('serviceCenter.guide.runningRevision', { node: failed.name || failed.agent_id, revision: current }) : ''
    result.text = [failed && result.text, oldEntry && t('serviceCenter.guide.oldEntryStillServing'), revision].filter(Boolean).join(' ')
  }
  return result
}

// Configuration, internal probes and client confirmations prove different
// things. Keep the same evidence order in the result, list and detail.
export function serviceGuidance(service, t, locale) {
  const { status, cutover, client_check: client } = service
  // The entry being replaced no longer counts once the new route works.
  const retiring = offlineRetiringNode(service)
  const nodes = (Array.isArray(service.nodes) ? service.nodes : []).filter(n => !retiring || n.agent_id !== retiring.agent_id)
  const cert = serviceCertificateInfo(service, t)
  const guide = (key, tone, values = {}) => ({
    key,
    tone,
    title: t('serviceCenter.guide.' + key + 'Title'),
    text: t('serviceCenter.guide.' + key + 'Body', values)
  })
  if (status === 'deleting' || status === 'deleted' || service.deletion?.pending) return guide('deleting', 'info')
  if (status === 'disabled' || service.enabled === false) return guide('disabled', 'info')
  // An offline node cannot be upgraded either: bring it back first.
  const offline = nodes.find(n => n.state === 'offline' || n.online === false || n.state === 'missing')
  if (offline) {
    const node = offline.name || offline.agent_id
    return { ...guide('offline', 'danger', { node }), node: offline, reason: t('serviceCenter.guide.offlineReason', { node }) }
  }
  if (serviceHasNeedsUpgrade({ status, nodes })) return guide('upgrade', 'warning')
  const failed = nodes.find(n => n.state === 'failed')
  if (failed) return { ...changeFailure(service, failed, t, guide), node: failed }
  if (cert.state === 'error' || (cert.state === 'ready' && daysUntil(cert.expiry) < 0)) {
    return { ...guide('certError', 'danger'), checkedAt: validCheckTime((service.certificate || service.state?.certificate)?.checked_at) }
  }
  if (cutover?.last_error) return changeFailure(service, null, t, guide)
  const backend = service.health || service.checks?.some(check => check?.kind === 'probe')
    ? backendGuidance(service, t, guide) : null
  if (backend) return backend
  const issuance = serviceIssuanceFailure(service)
  if (issuance && cert.state === 'ready') {
    const result = guide('issuance', 'warning')
    if (!issuance.certificate_id) result.text = t('serviceCenter.guide.issuanceRestricted')
    return { ...result, checkedAt: validCheckTime(issuance.checked_at), issuance }
  }
  if (!retiring && (status === 'failed' || status === 'blocked')) return guide('failure', 'danger')
  const waiting = nodes.find(n => nodeSyncState(n) === 'pending')
  if (waiting) return guide('waiting', 'info', { node: waiting.name || waiting.agent_id })
  if (cert.state === 'pending') return guide('certificate', 'info')
  const monitoring = service.health || service.options?.health_check
  if (monitoring) {
    const monitor = serviceMonitorTargets(service)
    if (serviceMonitorExpired(service) || [...monitor.values()].some(target => target.stale)) {
      return { ...guide('backendUnknown', 'warning'), title: t('serviceCenter.guide.backendStale'), text: t('serviceCenter.guide.backendStaleBody') }
    }
    const { unknown } = serviceBackendCounts(service)
    if (unknown) {
      const awaiting = [...monitor.values()].filter(target => target.state === 'unknown')
      if (awaiting.length === unknown && awaiting.every(target => target.reason === 'pending')) {
        return { ...guide('backendUnknown', 'info', { count: unknown }), firstSample: true,
          title: t('serviceCenter.guide.firstCheck'), text: t('serviceCenter.guide.firstCheckBody') }
      }
      return guide('backendUnknown', 'warning', { count: unknown })
    }
  }
  const probe = monitoring ? null : serviceProbe(service)
  if (probe?.failed || probe?.timeout) {
    return guide(probe.timeout ? 'timeout' : 'probe', probe.timeout ? 'warning' : 'danger', {
      node: serviceNodeName(service, probe.agentId) || t('serviceCenter.fields.entryNode'),
      target: safeChangeText(probe.check.target || '') || serviceBackendsSummary(service, t)
    })
  }
  if (retiring) {
    const body = cutover.awaiting_completion ? 'oldEntryOfflineBody' : 'oldEntryOfflineAutoBody'
    return { ...guide('oldEntryOffline', 'warning'), text: t('serviceCenter.guide.' + body, { node: text(retiring.name) || retiring.agent_id }) }
  }
  if (status === 'degraded' || serviceIssues(service).some(issue => issue.state === 'failed')) return guide('partial', 'warning')
  if (cutover) {
    if (cutover.mode === 'replace') return guide('automatic', 'info')
    if (cutover.mode === 'parallel' && cutover.old_entry_serving && cutover.new_entry_ready && cutover.awaiting_completion) {
      return guide('cutover', 'info')
    }
    return guide('switching', 'info')
  }
  if (status === 'pending') return guide('saved', 'info')
  if (status !== 'active') return guide('unknown', 'info')
  if (client?.confirmed && !client.stale) {
    return guide('confirmed', 'success', { time: formatServiceTimestamp(client.confirmed_at, locale) })
  }
  if (!monitoring && !probe && serviceProbeReadings(service, { expired: true }).size) {
    return { ...guide('unverified', 'info'), title: t('serviceCenter.guide.backendStale'), text: t('serviceCenter.guide.backendStaleBody'), expired: true }
  }
  const verification = guide(client?.stale ? 'stale' : 'unverified', 'info')
  return isLoopbackEntry(service) ? { ...verification, text: t('serviceCenter.guide.loopbackHint') } : verification
}

// All compact surfaces use the same primary conclusion. The raw status
// stays available for exact filtering and in the detail's configuration facts.
export function serviceHeadline(service = {}, t, locale) {
  const guidance = serviceGuidance(service, t, locale)
  const { key } = guidance
  let label = guidance.title
  let tone = guidance.tone
  let action = 'inspectAction'
  if (key === 'unverified') {
    const complete = service.backends?.length && serviceMonitorTargets(service).size === service.backends.length &&
      serviceBackendCounts(service).healthy === service.backends.length
    if (guidance.expired) tone = 'warning'
    else if (complete) {
      label = t('serviceCenter.guide.monitorSuccess')
      tone = 'success'
    } else {
      label = t('serviceCenter.guide.synced')
      tone = 'neutral'
    }
  } else if (key === 'confirmed') label = t('serviceCenter.guide.verified')
  else if (['waiting', 'saved'].includes(key)) label = t('serviceCenter.guide.needsSync')
  else if (['disabled', 'deleting'].includes(key)) {
    label = t('serviceCenter.status.' + key)
    tone = 'neutral'
  }
  if (['waiting', 'saved', 'switching', 'automatic', 'certificate', 'deleting'].includes(key)) action = 'progressAction'
  else if (['certError', 'issuance', 'upgrade', 'cutover'].includes(key)) action = 'resolveAction'
  else if (tone === 'warning' || tone === 'danger') action = 'troubleshootAction'
  return { ...guidance, tone, label, actionLabel: t('serviceCenter.guide.' + action) }
}

// Only offer client verification after the current configuration has taken effect.
// The setup guide and the publish result must agree, even on partial API responses.
export function servicePublicationState(service, t, locale) {
  const guide = serviceGuidance(service, t, locale)
  if (!['confirmed', 'unverified', 'stale'].includes(guide.key)) return { guide, ready: false }
  if (service.listen_error) {
    return {
      guide: { key: 'failure', tone: 'danger', title: t('serviceCenter.guide.failureTitle'), text: t('serviceCenter.guide.failureBody') },
      ready: false
    }
  }
  if (serviceCertificateInfo(service, t).state === 'unknown' || service.nodes?.some(node => nodeSyncState(node) !== 'applied')) {
    return {
      guide: { key: 'unknown', tone: 'info', title: t('serviceCenter.guide.unknownTitle'), text: t('serviceCenter.guide.unknownBody') },
      ready: false
    }
  }
  return { guide, ready: true }
}

export function serviceAttentionSummary(service = {}, t) {
  if (!service) return null
  const guide = serviceGuidance(service, t)
  const notice = (key, label, reason = guide.title, tab = '') => ({
    tone: guide.tone, reason, action: key ? { key, label: t(label), ...(tab ? { tab } : {}) } : null
  })
  switch (guide.key) {
    case 'upgrade':
      return notice('upgrade', 'serviceCenter.needsUpgrade.viewGuide', t('serviceCenter.needsUpgrade.cardNotice'))
    case 'deleting':
      return notice(null, null, t('serviceCenter.deleting.cardNotice'))
    case 'cutover':
      return notice('detail', 'serviceCenter.actions.manageCutover', t('serviceCenter.cutover.cardParallelNotice'))
    case 'oldEntryOffline':
      return notice('detail', service.cutover.awaiting_completion ? 'serviceCenter.actions.manageCutover' : 'serviceCenter.guide.progress')
    case 'automatic':
      return notice(null, null, t('serviceCenter.cutover.cardReplaceNotice'))
    case 'switching':
      return notice('detail', 'serviceCenter.guide.progress')
    case 'waiting':
    case 'certificate':
      return service.cutover ? notice('detail', 'serviceCenter.guide.progress') : null
    case 'issuance':
      return notice(guide.issuance?.certificate_id ? 'issuance' : null, 'serviceCenter.actions.fixCertificate')
    case 'certError': {
      // Renewal happens on the certificate itself; a retry only helps issuing.
      const cert = serviceCertificateDisplay(service, t)
      if (cert.state === 'ready' || (service.certificate || service.state?.certificate)?.certificate_id) return notice('certificate', 'serviceCenter.actions.fixCertificate', certificateReason(cert, t))
      return serviceCanRetry(service) ? notice('retry', 'serviceCenter.actions.retry') : notice('certificate', 'serviceCenter.actions.fixCertificate')
    }
    case 'cutoverError':
    case 'applyError':
    case 'failure':
      return serviceCanRetry(service) ? notice('retry', 'serviceCenter.actions.retry') : notice('detail', 'serviceWizard.actions.viewService')
    case 'offline':
      return notice('detail', 'serviceWizard.actions.viewService', guide.reason)
    case 'backendHealth':
    case 'backendUnknown':
      return notice('detail', 'serviceCenter.detail.tabs.diagnostics', guide.title, 'diagnostics')
    case 'timeout':
    case 'partial':
    case 'probe':
      return notice('diagnose', 'serviceCenter.actions.diagnose')
    default:
      return null
  }
}

/**
 * What a service that is still taking effect is waiting for. Returns null when
 * nothing is pending or when serviceAttentionSummary already reports a problem.
 * `nodes` lists the nodes that have not applied the change yet.
 */
export function serviceWaitingNotice(service = {}, t) {
  if (!service) return null
  const { key } = serviceGuidance(service, t)
  const notice = (name, values = {}, nodes = []) => ({ key, tone: 'info', nodes, reason: t(`serviceCenter.waiting.${name}`, values) })
  if (key === 'certificate') return notice('certificate')
  if (key === 'saved') return notice('saved')
  if (key !== 'waiting') return null
  const nodes = service.nodes
    .filter((node) => nodeSyncState(node) === 'pending')
    .map((node) => ({ id: text(node.agent_id), name: text(node.name) || text(node.agent_id) }))
  return nodes.length > 1
    ? notice('nodes', { node: nodes[0].name, count: nodes.length }, nodes)
    : notice('node', { node: nodes[0].name }, nodes)
}

/** True when the environment has at most one registered node. */
export function isSingleNodeCluster(agents = []) {
  const list = Array.isArray(agents) ? agents.filter((agent) => text(agent?.id)) : []
  return list.length <= 1
}

/**
 * Single-node zero-noise rule for the service workbench first screen:
 * hide entry/service node and relay concepts when there is at most one online
 * node and the draft does not already use cross-node or custom relay routing.
 */
export function shouldHideRoutingOnFirstScreen(agents = [], draft = null) {
  const list = Array.isArray(agents) ? agents.filter((agent) => text(agent?.id)) : []
  const onlineCount = list.filter((agent) => agent.status === 'online').length
  if (onlineCount > 1) return false
  if (!draft) return true
  const entryId = text(draft.entry_agent_id)
  const serviceId = text(draft.service_agent_id)
  if (serviceId && serviceId !== entryId) return false
  const pathMode = text(draft.path_mode).toLowerCase() || 'auto'
  if (pathMode === 'relay' || pathMode === 'custom') return false
  if (Array.isArray(draft.relay_layers) && draft.relay_layers.some((layer) => Array.isArray(layer) && layer.length > 0)) {
    return false
  }
  if (Number(draft.egress_profile_id) > 0) return false
  return true
}

export function serviceCheckTone(check = {}) {
  if (check?.stale) return 'warning'
  if (check?.kind === 'probe' && check.http_status_code >= 500 && check.http_status_code <= 599) return check.status === 'failed' ? 'danger' : 'warning'
  const status = text(check?.status).toLowerCase()
  if (status === 'ok' || status === 'connected' || status === 'ready') return 'success'
  if (status === 'failed' || status === 'error') return 'danger'
  if (status === 'blocked') return 'warning'
  if (status === 'pending') return 'info'
  return 'neutral'
}

export function serviceCanDiagnose(service) {
  if (!service?.id || service.enabled === false || service.deletion?.pending || ['disabled', 'deleting'].includes(service.status)) return false
  if (service.kind === 'web') return true
  return service.kind === 'port' && ['tcp', 'tcp_udp'].includes(text(service.entry?.protocol).toLowerCase())
}

export function serviceConnectivityCommand(service = {}, agents = []) {
  if (service?.kind === 'web') {
    if (isLoopbackEntry(service)) return ''
    const url = safeHttpHref(service?.entry?.frontend_url)
    return url ? `curl -I ${url}` : ''
  }
  const proto = text(service?.entry?.protocol).toLowerCase() || 'tcp'
  const port = Number(service?.entry?.listen_port) || 0
  if (!port) return ''
  const { host, loopback } = serviceClientAddress(service, agents)
  if (!host || loopback) return ''
  const ncHost = host.replace(/^\[(.+)\]$/, '$1')
  if (proto === 'udp') return `nc -zvu ${ncHost} ${port}`
  if (service?.entry?.listen_mode === 'tls_sni') {
    const sni = Array.isArray(service.entry.sni_hosts) ? service.entry.sni_hosts[0] : ''
    if (sni) return `openssl s_client -connect ${host}:${port} -servername ${sni}`
  }
  return `nc -zv ${ncHost} ${port}`
}

export function serviceRelayListenerIds(service = {}) {
  const ids = new Set()
  const managed = Number(service?.routing?.managed_listener_id)
  if (Number.isInteger(managed) && managed > 0) ids.add(managed)
  const layers = Array.isArray(service?.routing?.relay_layers) ? service.routing.relay_layers : []
  for (const layer of layers) {
    if (!Array.isArray(layer)) continue
    for (const id of layer) {
      const num = Number(id)
      if (Number.isInteger(num) && num > 0) ids.add(num)
    }
  }
  return [...ids]
}

/**
 * Find services referencing a Relay listener ID by scanning `allServices`
 * and falling back to any `listener.referenced_by_services` entries.
 */
export function findListenerReferencingServices(listenerId, { allServices = [], listener = null, excludeServiceIds = [] } = {}) {
  const lid = Number(listenerId)
  if (!Number.isInteger(lid) || lid <= 0) return []
  const excluded = new Set(
    (Array.isArray(excludeServiceIds) ? excludeServiceIds : [excludeServiceIds])
      .map((id) => Number(id))
      .filter((id) => Number.isInteger(id) && id > 0)
  )
  const byId = new Map()
  const servicesList = Array.isArray(allServices) ? allServices : []
  for (const svc of servicesList) {
    const sid = Number(svc?.id)
    if (!Number.isInteger(sid) || sid <= 0 || excluded.has(sid)) continue
    if (serviceRelayListenerIds(svc).includes(lid)) {
      byId.set(sid, {
        id: sid,
        name: text(svc.name) || serviceEntryLabel(svc) || `#${sid}`,
        service: svc
      })
    }
  }
  const fallbackRefs = Array.isArray(listener?.referenced_by_services) ? listener.referenced_by_services : []
  for (const ref of fallbackRefs) {
    const sid = Number(ref?.id ?? ref)
    if (!Number.isInteger(sid) || sid <= 0 || excluded.has(sid) || byId.has(sid)) continue
    byId.set(sid, {
      id: sid,
      name: text(ref?.name) || `#${sid}`,
      service: ref && typeof ref === 'object' ? ref : null
    })
  }
  return [...byId.values()]
}

function serviceDomain(service) {
  try {
    return new URL(text(service?.entry?.frontend_url)).hostname
  } catch {
    return ''
  }
}

/**
 * Compute deletion impact for single or batch service delete confirmation (R9):
 * - stopped: entries that will stop accepting traffic
 * - cleaned: service-dedicated resources (e.g. managed Relay listener not shared)
 * - retained: shared resources kept intact with clear reasons
 */
export function computeDeleteImpact(servicesInput, { agents = [], relayListeners = [], allServices = [], t } = {}) {
  const services = Array.isArray(servicesInput) ? servicesInput.filter(Boolean) : (servicesInput ? [servicesInput] : [])
  const stopped = []
  const cleaned = []
  const retained = []
  const seenCleaned = new Set()
  const seenRetained = new Set()
  let hasUnknownRelayListener = false

  const addCleaned = (item) => {
    const key = `${item.kind}:${item.id || ''}`
    if (seenCleaned.has(key)) return
    seenCleaned.add(key)
    cleaned.push(item)
  }

  const addRetained = (item) => {
    const key = `${item.kind}:${item.id || item.label || ''}:${item.reason}`
    if (seenRetained.has(key)) return
    seenRetained.add(key)
    retained.push(item)
  }

  for (const service of services) {
    stopped.push({
      serviceId: service.id,
      serviceName: serviceDisplayName(service, t),
      entry: serviceEntryLabel(service) || serviceDisplayName(service, t),
      agentId: service.entry_agent_id,
      agentName: findAgentName(service.entry_agent_id, agents)
    })

    if (service.cutover?.from_agent_id && service.cutover.from_agent_id !== service.entry_agent_id) {
      stopped.push({
        serviceId: service.id,
        serviceName: serviceDisplayName(service, t),
        entry: serviceEntryLabel(service),
        agentId: service.cutover.from_agent_id,
        agentName: findAgentName(service.cutover.from_agent_id, agents)
      })
    }

    // If the control plane already computed deletion impact (status=deleting), prefer it.
    if (Array.isArray(service.deletion?.retained) && service.deletion.retained.length) {
      for (const item of service.deletion.retained) {
        addRetained({
          kind: text(item?.kind) || 'resource',
          id: text(item?.id),
          reason: text(item?.reason) || t('serviceCenter.delete.retainedGeneric')
        })
      }
      continue
    }

    const managedId = Number(service?.routing?.managed_listener_id) || 0
    const allListenerIds = serviceRelayListenerIds(service)

    if (allListenerIds.length === 0 && (service?.routing?.path_mode === 'relay' || service?.routing?.path_mode === 'custom')) {
      hasUnknownRelayListener = true
    }

    for (const lid of allListenerIds) {
      const listener = (Array.isArray(relayListeners) ? relayListeners : []).find((item) => Number(item?.id) === lid)
      const isDedicated = managedId > 0
        && lid === managedId
        && (listener?.managed_by_service_id == null || Number(listener.managed_by_service_id) === Number(service.id))
      const otherRefs = findListenerReferencingServices(lid, {
        allServices,
        listener,
        excludeServiceIds: [service.id]
      })

      if (isDedicated && otherRefs.length === 0) {
        addCleaned({
          kind: 'relay_listener',
          id: String(lid),
          label: listener?.name ? `${listener.name} (#${lid})` : `#${lid}`,
          reason: t('serviceCenter.delete.cleanedDedicatedListener')
        })
      } else {
        addRetained({
          kind: 'relay_listener',
          id: listener?.name ? `${listener.name} (#${lid})` : `#${lid}`,
          reason: t('serviceCenter.delete.retainedSharedListener')
        })
      }
    }

    if (isHttpsWebService(service)) {
      const domain = text(service.certificate?.domain || service.state?.certificate?.domain)
      // Without a certificate domain, say whose certificate it is; the
      // service domain is not the certificate's own name.
      const host = domain ? '' : serviceDomain(service)
      addRetained({
        kind: 'certificate',
        id: domain,
        label: host ? t('serviceCenter.delete.retainedCertificateOf', { domain: host }) : '',
        reason: t('serviceCenter.delete.retainedSharedCertificate')
      })
    }
  }

  addRetained({
    kind: 'agent',
    id: '',
    reason: t('serviceCenter.delete.retainedNodes')
  })

  if (hasUnknownRelayListener && !retained.some((item) => item.kind === 'relay_listener')) {
    addRetained({
      kind: 'relay_listener',
      id: '',
      reason: t('serviceCenter.delete.retainedSharedListener')
    })
  }

  return { stopped, cleaned, retained }
}
