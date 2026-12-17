// Maps common runtime, certificate, network and version-gate errors to
// actionable troubleshooting guidance (port, DNS, certificate, needs_upgrade,
// plus node offline and entry conflict).
import { locale as activeLocale, t as defaultT } from '../i18n'
import { getBrandDocsUrl } from '../constants/brand'

export const TROUBLESHOOTING_CATEGORIES = Object.freeze([
  'needs_upgrade',
  'certificate',
  'dns',
  'port',
  'offline',
  'conflict'
])

export const COMMON_TROUBLESHOOTING_IDS = Object.freeze([
  'port',
  'dns',
  'certificate',
  'needs_upgrade'
])

const GUIDE_SPECS = Object.freeze({
  needs_upgrade: {
    id: 'needs_upgrade',
    severity: 'warning',
    stepCount: 3,
    action: { labelKey: 'troubleshooting.actions.openNodes', to: '/agents' },
    docPath: 'operations/troubleshooting'
  },
  certificate: {
    id: 'certificate',
    severity: 'danger',
    stepCount: 3,
    action: { labelKey: 'troubleshooting.actions.openCerts', to: '/certs' },
    docPath: 'guides/certificates'
  },
  dns: {
    id: 'dns',
    severity: 'warning',
    stepCount: 3,
    action: { labelKey: 'troubleshooting.actions.openCerts', to: '/certs' },
    docPath: 'operations/troubleshooting'
  },
  port: {
    id: 'port',
    severity: 'warning',
    stepCount: 3,
    action: { labelKey: 'troubleshooting.actions.openServices', to: '/services' },
    docPath: 'operations/troubleshooting'
  },
  offline: {
    id: 'offline',
    severity: 'danger',
    stepCount: 3,
    action: { labelKey: 'troubleshooting.actions.openNodes', to: '/agents?status=offline' },
    docPath: 'guides/agents'
  },
  conflict: {
    id: 'conflict',
    severity: 'warning',
    stepCount: 2,
    action: { labelKey: 'troubleshooting.actions.openServices', to: '/services' },
    docPath: 'operations/troubleshooting'
  }
})

const PATTERNS = Object.freeze({
  needs_upgrade: [
    /\bneeds_upgrade\b/i,
    /\bservice_snapshot_v2\b/i,
    /\bversion[_\s-]?mismatch\b/i,
    /\bunsupported\s+(?:snapshot|protocol|schema)\b/i,
    /节点(?:需要|需)升级/,
    /需要升级/,
    /需升级/
  ],
  certificate: [
    /\bcert\.(?:renewal_failed|expiring)\b/i,
    /\bacme\b/i,
    /\blet'?s\s*encrypt\b/i,
    /\bhttp-01\b/i,
    /\bdns-01\b/i,
    /\bx509\b/i,
    /\bcertificate\b/i,
    /\btls\s+handshake\b/i,
    /证书(?:签发|续签|即将过期|过期|失败|异常|未就绪)/,
    /签发失败/,
    /续签失败/
  ],
  dns: [
    /\bnxdomain\b/i,
    /\bno\s+such\s+host\b/i,
    /\bservfail\b/i,
    /\bdns-01\b/i,
    /\bdns[_\s-]?(?:lookup|resolve|resolution|challenge|error|timeout|failed|record)\b/i,
    /\blookup\s+\S+.*(?:failed|no such host|timeout|server misbehaving)/i,
    /\bdomain\b.*(?:not\s+resolved|unresolvable|record)/i,
    /dns\s*未解析/i,
    /域名未解析/,
    /解析失败/,
    /解析超时/,
    /dns\s*校验/i
  ],
  port: [
    /\beconnrefused\b/i,
    /\bconnection\s+refused\b/i,
    /\baddress\s+already\s+in\s+use\b/i,
    /\beaddrinuse\b/i,
    /\bbind:\s*permission\s+denied\b/i,
    /\bi\/o\s+timeout\b/i,
    /\bconnect(?:ion)?\s+timed?\s*out\b/i,
    /\bport\b.*(?:closed|blocked|unreachable|in\s+use|refused|firewall)/i,
    /\bfirewall\b/i,
    /端口(?:未放行|不通|被占用|不可达|冲突|超时)/,
    /防火墙/,
    /连接被拒绝/,
    /连接超时/,
    /无法连通/
  ],
  offline: [
    /\bnode\.offline\b/i,
    /\bagent\s+(?:is\s+)?offline\b/i,
    /\bnode\s+(?:is\s+)?offline\b/i,
    /\bheartbeat\s+timeout\b/i,
    /节点离线/,
    /心跳超时/,
    /节点失联/
  ],
  conflict: [
    /\bservice_conflict\b/i,
    /\balready\s+(?:published|used\s+by\s+service)\b/i,
    /入口冲突/,
    /端口已被.*占用/
  ]
})

function extractSearchText(input) {
  if (!input) return ''
  if (typeof input === 'string') return input.trim()
  if (input instanceof Error) {
    return [input.code, input.message, input.response?.data?.code, input.response?.data?.message]
      .filter(Boolean)
      .join(' ')
  }
  if (typeof input === 'object') {
    const parts = [
      input.category,
      input.code,
      input.config_blocked,
      input.event_type,
      input.status_reason,
      input.reason,
      input.error_message,
      input.error,
      input.message,
      input.title,
      input.summary
    ]
    if (Array.isArray(input.fields)) {
      for (const field of input.fields) {
        if (field?.message) parts.push(field.message)
      }
    }
    return parts.filter(Boolean).join(' ')
  }
  return String(input)
}

function matchesCategory(category, haystack) {
  const regexes = PATTERNS[category]
  if (!regexes) return false
  return regexes.some((re) => re.test(haystack))
}

/**
 * Classify an error message, Error instance, service/node state, or alert
 * delivery into a troubleshooting category ID, or null if unrecognized.
 */
export function classifyTroubleshootingError(input) {
  if (!input) return null
  if (typeof input === 'object') {
    const explicit = String(input.category || '').trim().toLowerCase()
    if (GUIDE_SPECS[explicit]) return explicit
    if (String(input.config_blocked || '').trim().toLowerCase() === 'needs_upgrade' || input.needs_upgrade === true) {
      return 'needs_upgrade'
    }
  }
  const haystack = extractSearchText(input)
  if (!haystack) return null

  // Priority order: version gate first, then explicit DNS-only failures vs
  // certificate failures, then port/firewall, offline, and conflict.
  if (matchesCategory('needs_upgrade', haystack)) return 'needs_upgrade'
  const isCert = matchesCategory('certificate', haystack)
  const isDns = matchesCategory('dns', haystack)
  if (isCert) return 'certificate'
  if (isDns) return 'dns'
  if (matchesCategory('offline', haystack)) return 'offline'
  if (matchesCategory('conflict', haystack)) return 'conflict'
  if (matchesCategory('port', haystack)) return 'port'
  return null
}

/**
 * Return all matching troubleshooting category IDs in priority order.
 * Useful when an error involves multiple layers (e.g. ACME DNS-01 failure).
 */
export function classifyTroubleshootingCategories(input) {
  if (!input) return []
  const primary = classifyTroubleshootingError(input)
  const haystack = extractSearchText(input)
  const ids = []
  if (primary) ids.push(primary)
  for (const id of TROUBLESHOOTING_CATEGORIES) {
    if (ids.includes(id)) continue
    if (haystack && matchesCategory(id, haystack)) ids.push(id)
  }
  return ids
}

function buildGuide(id, { t = defaultT, locale = activeLocale.value } = {}) {
  const spec = GUIDE_SPECS[id]
  if (!spec) return null
  const prefix = `troubleshooting.guides.${id}`
  const titleKey = `${prefix}.title`
  const summaryKey = `${prefix}.summary`
  const stepKeys = Array.from({ length: spec.stepCount }, (_, index) => `${prefix}.steps.${index}`)
  const docsBase = getBrandDocsUrl(locale).replace(/\/$/, '')
  return {
    id: spec.id,
    severity: spec.severity,
    titleKey,
    summaryKey,
    stepKeys,
    title: t(titleKey),
    summary: t(summaryKey),
    steps: stepKeys.map((key) => t(key)),
    action: spec.action
      ? { labelKey: spec.action.labelKey, label: t(spec.action.labelKey), to: spec.action.to }
      : null,
    docUrl: `${docsBase}/${spec.docPath}`
  }
}

/** Get the primary localized troubleshooting guide for an error, or null. */
export function getTroubleshootingGuide(input, options = {}) {
  const id = typeof input === 'string' && GUIDE_SPECS[input]
    ? input
    : classifyTroubleshootingError(input)
  return id ? buildGuide(id, options) : null
}

/** Get all matching localized troubleshooting guides for an error. */
export function getTroubleshootingGuides(input, options = {}) {
  return classifyTroubleshootingCategories(input)
    .map((id) => buildGuide(id, options))
    .filter(Boolean)
}

/** List the core troubleshooting topics for the in-app Help drawer. */
export function listCommonTroubleshootingGuides(options = {}) {
  return COMMON_TROUBLESHOOTING_IDS
    .map((id) => buildGuide(id, options))
    .filter(Boolean)
}
