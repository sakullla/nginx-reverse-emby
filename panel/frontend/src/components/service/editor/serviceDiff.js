import { formatServiceHostPort, serviceEntryLabel } from '../../../api/serviceModel.js'
import { isLoopbackHost } from '../serviceHosts.js'
import { safeChangeText } from '../../../utils/safeChangeText.js'
export { safeChangeText }

// Pure diff calculator and human-readable change formatter for Service editing
// (before/after ServiceInput).

function text(value) {
  return value == null ? '' : String(value).trim()
}

function stableValue(value) {
  if (value === undefined || value === null) return null
  if (Array.isArray(value)) return value.map(stableValue)
  if (typeof value === 'object') {
    const sorted = {}
    for (const key of Object.keys(value).sort()) {
      const next = stableValue(value[key])
      if (next !== null && next !== '' && !(Array.isArray(next) && next.length === 0)) {
        sorted[key] = next
      }
    }
    return Object.keys(sorted).length ? sorted : null
  }
  return value
}

function deepStableEqual(a, b) {
  if (a === b) return true
  if (a == null || b == null) return false
  if (typeof a !== typeof b) return false
  if (Array.isArray(a)) {
    if (!Array.isArray(b) || a.length !== b.length) return false
    for (let i = 0; i < a.length; i += 1) {
      if (!deepStableEqual(a[i], b[i])) return false
    }
    return true
  }
  if (typeof a === 'object') {
    if (Array.isArray(b)) return false
    const keysA = Object.keys(a)
    const keysB = Object.keys(b)
    if (keysA.length !== keysB.length) return false
    for (const key of keysA) {
      if (!Object.prototype.hasOwnProperty.call(b, key)) return false
      if (!deepStableEqual(a[key], b[key])) return false
    }
    return true
  }
  return false
}

function equalValues(a, b) {
  if (a === b) return true
  return deepStableEqual(stableValue(a), stableValue(b))
}

export function formatDiffValue(value, emptyLabel = '—') {
  if (value === undefined || value === null || value === '') return emptyLabel
  if (typeof value === 'boolean') return value ? 'true' : 'false'
  if (Array.isArray(value)) {
    if (value.length === 0) return emptyLabel
    if (value.every((item) => typeof item !== 'object')) return value.join(', ')
    return JSON.stringify(value)
  }
  if (typeof value === 'object') {
    const clean = stableValue(value)
    return clean ? JSON.stringify(clean) : emptyLabel
  }
  return String(value)
}

export const TRACKED_PATHS = Object.freeze([
  { key: 'name', labelKey: 'serviceFields.diffFields.name', get: (s) => s?.name, metaOnly: true },
  { key: 'tags', labelKey: 'serviceFields.diffFields.tags', get: (s) => s?.tags || [], metaOnly: true },
  { key: 'enabled', labelKey: 'serviceFields.diffFields.enabled', get: (s) => s?.enabled },
  { key: 'entry_agent_id', labelKey: 'serviceFields.diffFields.entryAgent', get: (s) => s?.entry_agent_id, isEntryChange: true, isNodeMove: true },
  { key: 'service_agent_id', labelKey: 'serviceFields.diffFields.serviceAgent', get: (s) => s?.service_agent_id || '' },
  { key: 'entry', labelKey: 'serviceFields.diffFields.entry', get: (s) => s?.entry, isEntryChange: true },
  { key: 'backends', labelKey: 'serviceFields.diffFields.backends', get: (s) => s?.backends || [] },
  { key: 'load_balancing', labelKey: 'serviceFields.diffFields.loadBalancing', get: (s) => s?.load_balancing },
  { key: 'routing', labelKey: 'serviceFields.diffFields.routing', get: (s) => s?.routing },
  { key: 'options.health_check', labelKey: 'serviceFields.diffFields.healthCheck', get: (s) => s?.options?.health_check },
  { key: 'options.basic_auth', labelKey: 'serviceFields.diffFields.basicAuth', get: (s) => s?.options?.basic_auth },
  { key: 'options.custom_headers', labelKey: 'serviceFields.diffFields.customHeaders', get: (s) => s?.options?.custom_headers },
  { key: 'options.response_headers', labelKey: 'serviceFields.diffFields.responseHeaders', get: (s) => s?.options?.response_headers },
  { key: 'options.security_headers', labelKey: 'serviceFields.diffFields.securityHeaders', get: (s) => s?.options?.security_headers },
  { key: 'options.cors', labelKey: 'serviceFields.diffFields.cors', get: (s) => s?.options?.cors },
  { key: 'options.upstream_tls', labelKey: 'serviceFields.diffFields.upstreamTls', get: (s) => s?.options?.upstream_tls },
  { key: 'options.timeouts', labelKey: 'serviceFields.diffFields.timeouts', get: (s) => s?.options?.timeouts },
  { key: 'options.pass_proxy_headers', labelKey: 'serviceFields.diffFields.passProxyHeaders', get: (s) => s?.options?.pass_proxy_headers },
  { key: 'options.proxy_redirect', labelKey: 'serviceFields.diffFields.proxyRedirect', get: (s) => s?.options?.proxy_redirect },
  { key: 'options.rillight_acceleration', labelKey: 'serviceFields.diffFields.rillightAcceleration', get: (s) => s?.options?.rillight_acceleration },
  { key: 'options.user_agent', labelKey: 'serviceFields.diffFields.userAgent', get: (s) => s?.options?.user_agent },
  { key: 'options.trusted_proxy_ranges', labelKey: 'serviceFields.diffFields.trustedProxyRanges', get: (s) => s?.options?.trusted_proxy_ranges },
  { key: 'options.tuning', labelKey: 'serviceFields.diffFields.proxyProtocol', get: (s) => s?.options?.tuning },
  { key: 'policy_ref', labelKey: 'serviceFields.diffFields.policyRef', get: (s) => s?.policy_ref },
  { key: 'egress_profile_id', labelKey: 'serviceFields.diffFields.egressProfile', get: (s) => s?.egress_profile_id ?? null },
  { key: 'access_log_enabled', labelKey: 'serviceFields.diffFields.accessLog', get: (s) => s?.access_log_enabled ?? null }
])

function entryAddressFingerprint(service = {}) {
  const entry = service?.entry || {}
  const kind = text(service?.kind).toLowerCase()
  if (kind === 'port' || (!kind && (entry.listen_port || entry.protocol))) {
    return {
      protocol: text(entry.protocol).toLowerCase() || 'tcp',
      listen_host: text(entry.listen_host) || '0.0.0.0',
      listen_port: Number(entry.listen_port) || 0,
      listen_port_end: Number(entry.listen_port_end) || 0,
      listen_mode: text(entry.listen_mode).toLowerCase() || 'tcp',
      sni_hosts: Array.isArray(entry.sni_hosts) ? [...entry.sni_hosts].map(text).filter(Boolean) : [],
      sni_default: entry.sni_default === true
    }
  }
  return {
    frontend_url: text(entry.frontend_url)
  }
}

/**
 * Compare original and candidate ServiceInput objects.
 * Returns { changes, hasChanges, hasEntryChange, hasNodeMove, hasPublicAddressChange, requiresConfirm, isMetaOnly }.
 */
export function computeServiceDiff(original, next) {
  const changes = []
  let hasEntryChange = false
  let hasNodeMove = false
  let hasRuntimeChange = false
  const hasPublicAddressChange = !equalValues(entryAddressFingerprint(original), entryAddressFingerprint(next))

  for (const field of TRACKED_PATHS) {
    const before = field.get(original)
    const after = field.get(next)
    if (equalValues(before, after)) continue
    changes.push({
      key: field.key,
      before,
      after,
      isEntryChange: Boolean(field.isEntryChange),
      isNodeMove: Boolean(field.isNodeMove),
      highRisk: Boolean(field.isNodeMove) || (field.key === 'entry' && hasPublicAddressChange),
      metaOnly: Boolean(field.metaOnly)
    })
    if (field.isEntryChange) hasEntryChange = true
    if (field.isNodeMove) hasNodeMove = true
    if (!field.metaOnly) hasRuntimeChange = true
  }

  return {
    changes,
    hasChanges: changes.length > 0,
    hasEntryChange,
    hasNodeMove,
    hasPublicAddressChange,
    requiresConfirm: hasNodeMove || hasPublicAddressChange,
    isMetaOnly: changes.length > 0 && !hasRuntimeChange
  }
}

function defaultT(key, params) {
  if (!params) return key
  return Object.entries(params).reduce((acc, [k, v]) => acc.replace(`{${k}}`, String(v)), key)
}

function resolveAgentName(agentId, agents = []) {
  const id = text(agentId)
  if (!id) return ''
  const found = (Array.isArray(agents) ? agents : []).find((agent) => text(agent?.id) === id)
  return text(found?.name) || id
}

function resolveEgressName(profileId, egressProfiles = []) {
  const id = Number(profileId)
  if (!Number.isInteger(id) || id <= 0) return ''
  const found = (Array.isArray(egressProfiles) ? egressProfiles : []).find((item) => Number(item?.id) === id)
  return text(found?.name) || `#${id}`
}

function formatBool(value, t) {
  return value ? t('serviceFields.common.enabled') : t('serviceFields.common.disabled')
}

function formatEntryValue(entry, t) {
  if (!entry || typeof entry !== 'object') return t('serviceFields.common.none')
  if (text(entry.frontend_url)) {
    const parts = [safeChangeText(entry.frontend_url)]
    if (entry.redirect_http_to_https) {
      parts.push(t('serviceFields.diffValues.redirectHttps', { status: Number(entry.redirect_http_status) === 308 ? 308 : 301 }))
    }
    if (entry.http3_enabled === true) parts.push(t('serviceFields.diffValues.http3On'))
    if (entry.http3_enabled === false) parts.push(t('serviceFields.diffValues.http3Off'))
    return parts.join(' · ')
  }
  const parts = [serviceEntryLabel({ kind: 'port', entry })]
  if (isLoopbackHost(entry.listen_host)) parts.push(t('serviceCenter.guide.loopbackLabel'))
  const mode = text(entry.listen_mode).toLowerCase()
  if (mode === 'tls_sni') {
    const hosts = Array.isArray(entry.sni_hosts) ? entry.sni_hosts.map(text).filter(Boolean) : []
    const hostSummary = hosts.length <= 2
      ? hosts.join(', ')
      : `${hosts.slice(0, 2).join(', ')} +${hosts.length - 2}`
    parts.push(t('serviceFields.diffValues.sniMode', { hosts: hostSummary || '—' }))
    if (entry.sni_default) parts.push(t('serviceFields.diffValues.sniDefault'))
  } else if (mode === 'proxy') {
    parts.push(t('serviceCenter.portModes.proxy'))
    if (entry.proxy_entry_auth?.enabled) parts.push(t('serviceFields.diffValues.proxyAuthOn'))
  }
  return parts.join(' · ')
}

function formatBackendsValue(backends, t) {
  const list = Array.isArray(backends) ? backends : []
  if (list.length === 0) return t('serviceFields.common.none')
  const labels = list.map((item) => {
    if (!item || typeof item !== 'object') return ''
    if (item.kind === 'plugin_provider' || item.plugin_provider) {
      const provider = item.plugin_provider || {}
      return t('serviceFields.diffValues.pluginBackend', {
        provider: text(provider.provider_id) || 'default',
        instance: text(provider.instance_id) || '—'
      })
    }
    if (text(item.url)) return safeChangeText(item.url)
    if (text(item.host)) return formatServiceHostPort(item.host, item.port)
    return ''
  }).filter(Boolean)
  if (labels.length === 0) return t('serviceFields.common.none')
  return labels.join(', ')
}

function formatRoutingValue(routing, t) {
  if (!routing || typeof routing !== 'object') return t('serviceFields.routing.pathModes.auto')
  const mode = text(routing.path_mode).toLowerCase() || 'auto'
  const modeKey = `serviceFields.routing.pathModes.${mode}`
  const modeLabel = t(modeKey)
  const parts = [modeLabel !== modeKey ? modeLabel : mode]
  const layers = Array.isArray(routing.relay_layers)
    ? routing.relay_layers.filter((layer) => Array.isArray(layer) && layer.length > 0)
    : []
  if (layers.length > 0) {
    parts.push(t('serviceFields.diffValues.hopsCount', { count: layers.length }))
  }
  if (routing.relay_obfs) {
    parts.push(t('serviceFields.diffValues.obfsOn'))
  }
  if (Number(routing.relay_listen_port) > 0) {
    parts.push(`:${routing.relay_listen_port}`)
  }
  if (text(routing.relay_public_host)) {
    parts.push(text(routing.relay_public_host))
  }
  return parts.join(' · ')
}

function formatHeadersList(headers, t) {
  const list = Array.isArray(headers) ? headers.filter((item) => text(item?.name)) : []
  if (list.length === 0) return t('serviceFields.common.none')
  const names = list.slice(0, 2).map((item) => text(item.name)).join(', ')
  const suffix = list.length > 2 ? ` +${list.length - 2}` : ''
  return t('serviceFields.diffValues.headersCount', { count: list.length, names: `${names}${suffix}` })
}

function formatSecurityHeaders(sec, t) {
  if (!sec || typeof sec !== 'object') return t('serviceFields.common.disabled')
  const parts = []
  if (sec.hsts) parts.push(sec.hsts_preload ? 'HSTS (Preload)' : 'HSTS')
  if (text(sec.x_frame_options)) parts.push(`X-Frame: ${text(sec.x_frame_options)}`)
  if (text(sec.referrer_policy)) parts.push(`Referrer: ${text(sec.referrer_policy)}`)
  return parts.length ? parts.join(' · ') : t('serviceFields.common.disabled')
}

function formatCorsValue(cors, t) {
  if (!cors || !cors.enabled) return t('serviceFields.common.disabled')
  const origins = Array.isArray(cors.allow_origins) ? cors.allow_origins.map(text).filter(Boolean) : []
  if (!origins.length) return t('serviceFields.diffValues.corsAllOrigins')
  const summary = origins.length <= 2 ? origins.join(', ') : `${origins[0]} +${origins.length - 1}`
  return t('serviceFields.diffValues.corsOrigins', { origins: summary })
}

function formatUpstreamTls(tls, t) {
  if (!tls || typeof tls !== 'object') return t('serviceFields.diffValues.defaultSetting')
  const parts = []
  if (tls.insecure_skip_verify) parts.push(t('serviceFields.diffValues.tlsInsecure'))
  if (text(tls.server_name)) parts.push(t('serviceFields.diffValues.tlsSni', { host: text(tls.server_name) }))
  return parts.length ? parts.join(' · ') : t('serviceFields.diffValues.defaultSetting')
}

function formatTimeouts(timeouts, t) {
  if (!timeouts || typeof timeouts !== 'object') return t('serviceFields.diffValues.defaultSetting')
  const parts = []
  if (Number(timeouts.dial_ms) > 0) parts.push(t('serviceFields.diffValues.timeoutDial', { ms: Number(timeouts.dial_ms) }))
  if (Number(timeouts.tls_handshake_ms) > 0) parts.push(t('serviceFields.diffValues.timeoutTls', { ms: Number(timeouts.tls_handshake_ms) }))
  if (Number(timeouts.response_header_ms) > 0) parts.push(t('serviceFields.diffValues.timeoutHeader', { ms: Number(timeouts.response_header_ms) }))
  return parts.length ? parts.join(' · ') : t('serviceFields.diffValues.defaultSetting')
}

function formatProxyProtocol(tuning, t) {
  const pp = tuning?.proxy_protocol
  if (!pp || (!pp.decode && !pp.send && !(pp.trusted_peers || []).length)) {
    return t('serviceFields.common.disabled')
  }
  const parts = []
  if (pp.decode) parts.push(t('serviceFields.diffValues.ppDecode'))
  if (pp.send) parts.push(t('serviceFields.diffValues.ppSend'))
  const peers = Array.isArray(pp.trusted_peers) ? pp.trusted_peers.map(text).filter(Boolean) : []
  if (peers.length) parts.push(t('serviceFields.diffValues.ppPeers', { count: peers.length }))
  return parts.join(' · ')
}

function formatFieldHumanValue(key, value, { t, agents, egressProfiles }) {
  const none = t('serviceFields.common.none')
  switch (key) {
    case 'name':
      return text(value) || none
    case 'tags': {
      const tags = Array.isArray(value) ? value.map(text).filter(Boolean) : []
      return tags.length ? tags.map((tag) => `#${tag}`).join(', ') : none
    }
    case 'enabled':
    case 'options.pass_proxy_headers':
    case 'options.proxy_redirect':
    case 'options.rillight_acceleration':
      return formatBool(Boolean(value), t)
    case 'entry_agent_id':
      return resolveAgentName(value, agents) || none
    case 'service_agent_id':
      return resolveAgentName(value, agents) || t('serviceFields.diffValues.sameAsEntry')
    case 'entry':
      return formatEntryValue(value, t)
    case 'backends':
      return formatBackendsValue(value, t)
    case 'load_balancing': {
      const strategy = text(value?.strategy).toLowerCase() || 'adaptive'
      const lbKey = `serviceCenter.lb.${strategy}`
      const localized = t(lbKey)
      return localized !== lbKey ? localized : strategy
    }
    case 'routing':
      return formatRoutingValue(value, t)
    case 'options.health_check':
      if (!value) return t('serviceFields.common.disabled')
      return [value.path, value.expected_status, `${value.interval_seconds}s / ${value.timeout_seconds}s`, `↓${value.failures} ↑${value.recoveries}`, value.isolate && t('serviceFields.diffFields.isolate')].filter(Boolean).join(' · ')
    case 'options.basic_auth': {
      if (!value || !value.enabled) return t('serviceFields.common.disabled')
      const count = Array.isArray(value.users) ? value.users.filter((u) => text(u?.username)).length : 0
      return `${t('serviceFields.common.enabled')} (${t('serviceFields.diffValues.usersCount', { count })})`
    }
    case 'options.custom_headers':
    case 'options.response_headers':
      return formatHeadersList(value, t)
    case 'options.security_headers':
      return formatSecurityHeaders(value, t)
    case 'options.cors':
      return formatCorsValue(value, t)
    case 'options.upstream_tls':
      return formatUpstreamTls(value, t)
    case 'options.timeouts':
      return formatTimeouts(value, t)
    case 'options.user_agent':
      return text(value) || t('serviceFields.upstream.userAgentPresetPass')
    case 'options.trusted_proxy_ranges': {
      const ranges = Array.isArray(value) ? value.map(text).filter(Boolean) : []
      if (!ranges.length) return none
      return ranges.length <= 2 ? ranges.join(', ') : t('serviceFields.diffValues.moreItems', { first: ranges[0], count: ranges.length - 1 })
    }
    case 'options.tuning':
      return formatProxyProtocol(value, t)
    case 'policy_ref': {
      const id = text(value?.id)
      if (!id) return none
      const hasOverlay = value?.overlay !== undefined && value?.overlay !== null && value?.overlay !== ''
      return hasOverlay ? `${id} (${t('serviceFields.diffValues.withOverlay')})` : id
    }
    case 'egress_profile_id':
      return resolveEgressName(value, egressProfiles) || t('serviceFields.routing.egressDefault')
    case 'access_log_enabled':
      if (value === true) return t('serviceFields.common.enabled')
      if (value === false) return t('serviceFields.common.disabled')
      return t('serviceFields.common.inherit')
    default:
      return formatDiffValue(value, none)
  }
}

const TRACKED_BY_KEY = new Map(TRACKED_PATHS.map((entry) => [entry.key, entry]))

/**
 * Convert a diff from computeServiceDiff() into localized human-readable change items
 * with friendly field names and concise values (never exposing raw dot-paths or JSON dumps).
 */
export function buildHumanReadableChanges(diff, { t = defaultT, agents = [], egressProfiles = [] } = {}) {
  const list = Array.isArray(diff?.changes) ? diff.changes : []
  return list.flatMap((change) => {
    const meta = TRACKED_BY_KEY.get(change.key)
    const label = meta?.labelKey ? t(meta.labelKey) : change.key
    if (change.key === 'backends') {
      const before = change.before || []
      const after = change.after || []
      return Array.from({ length: Math.max(before.length, after.length) }, (_, index) => index)
        .filter(index => !equalValues(before[index], after[index]))
        .map(index => ({
          key: 'backends[' + index + ']',
          label: label + ' #' + (index + 1),
          beforeText: formatBackendsValue([before[index]], t),
          afterText: formatBackendsValue([after[index]], t),
          isEntryChange: false, isNodeMove: false, highRisk: false, metaOnly: false
        }))
    }
    return {
      key: change.key,
      label,
      beforeText: formatFieldHumanValue(change.key, change.before, { t, agents, egressProfiles }),
      afterText: formatFieldHumanValue(change.key, change.after, { t, agents, egressProfiles }),
      isEntryChange: Boolean(change.isEntryChange),
      isNodeMove: Boolean(change.isNodeMove),
      highRisk: Boolean(change.highRisk),
      metaOnly: Boolean(change.metaOnly)
    }
  })
}
