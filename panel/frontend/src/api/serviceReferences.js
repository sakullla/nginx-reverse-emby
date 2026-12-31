// Normalizers for the cross-module service references the control plane
// returns since the service center: agent service counts and the
// needs_upgrade gate, per-service traffic buckets, certificate and alert
// service references, and the v2 backup report.
import { legacyRuleCountAliases } from './serviceLegacyAdapters.js'

export const AGENT_CONFIG_BLOCKED_NEEDS_UPGRADE = 'needs_upgrade'
/** Traffic summary bucket (scope_type "service") replacing http_rules/l4_rules. */
export const SERVICE_TRAFFIC_SCOPE_TYPE = 'service'
export const BACKUP_NOTE_V1_NO_ACCESS_SERVICES = 'v1_no_access_services'
/** Selective export keys understood by GET /system/backup/export?include=. */
export const BACKUP_EXPORT_KEYS = Object.freeze([
  'agents',
  'services',
  'egress_profiles',
  'relay_listeners',
  'certificates',
  'version_policies',
  'traffic_policies',
  'traffic_baselines',
  'alert_rules'
])

function text(value) {
  return value == null ? '' : String(value).trim()
}

function arrayOf(value) {
  return Array.isArray(value) ? value : []
}

function count(value) {
  const number = Number(value)
  return Number.isFinite(number) && number > 0 ? Math.trunc(number) : 0
}

/** { id, name, kind, entry_agent_id } as returned by every service reference. */
export function normalizeServiceReference(ref) {
  if (!ref || typeof ref !== 'object') return null
  const id = Number(ref.id)
  if (!Number.isInteger(id) || id <= 0) return null
  return {
    id,
    name: text(ref.name),
    kind: text(ref.kind).toLowerCase(),
    entry_agent_id: text(ref.entry_agent_id)
  }
}

export function normalizeServiceReferences(value) {
  return arrayOf(value).map(normalizeServiceReference).filter(Boolean)
}

/**
 * Agent summary: services_count {web, port} and config_blocked
 * ("needs_upgrade" when the node lacks service_snapshot_v2 and receives no
 * new configuration). needs_upgrade is derived for convenience.
 * http_rules_count / l4_rules_count are kept as @deprecated aliases of
 * services_count.web / .port for views not yet moved to services
 * (AgentTable, AgentFilterBar, AgentsPage, dashboard tiles; F4/F5 remove them).
 */
export function normalizeAgentSummary(agent) {
  if (!agent || typeof agent !== 'object' || Array.isArray(agent)) return agent
  const raw = agent.services_count && typeof agent.services_count === 'object' ? agent.services_count : null
  const servicesCount = raw
    ? { web: count(raw.web), port: count(raw.port) }
    : { web: count(agent.http_rules_count), port: count(agent.l4_rules_count) }
  const configBlocked = text(agent.config_blocked)
  return {
    ...agent,
    // Legacy consumers still expect numeric aliases. The node UI needs
    // to distinguish a missing (possibly restricted) count from zero.
    ...(!raw && agent.http_rules_count == null && agent.l4_rules_count == null ? { entry_count_unknown: true } : {}),
    services_count: servicesCount,
    services_total: servicesCount.web + servicesCount.port,
    config_blocked: configBlocked,
    needs_upgrade: configBlocked === AGENT_CONFIG_BLOCKED_NEEDS_UPGRADE,
    ...legacyRuleCountAliases(servicesCount)
  }
}

export function normalizeAgentList(agents) {
  return arrayOf(agents).map(normalizeAgentSummary)
}

/** Traffic summary with the services bucket guaranteed to be an array. */
export function normalizeTrafficSummary(summary) {
  if (!summary || typeof summary !== 'object') return summary
  return {
    ...summary,
    services: arrayOf(summary.services),
    relay_listeners: arrayOf(summary.relay_listeners)
  }
}

/** Certificate with used_by_services (service references). */
export function normalizeCertificate(cert) {
  if (!cert || typeof cert !== 'object' || Array.isArray(cert)) return cert
  return { ...cert, used_by_services: normalizeServiceReferences(cert.used_by_services) }
}

/** Alert delivery with affected_services (node, traffic and certificate events). */
export function normalizeAlertDelivery(delivery) {
  if (!delivery || typeof delivery !== 'object' || Array.isArray(delivery)) return delivery
  return { ...delivery, affected_services: normalizeServiceReferences(delivery.affected_services) }
}

/**
 * Details of a resource_in_use rejection (listener, certificate, agent
 * deletion): the services the caller may see and how many others are hidden.
 */
export function resourceInUseDetails(error) {
  const data = error?.response?.data && typeof error.response.data === 'object' ? error.response.data : {}
  if (text(data.code) !== 'resource_in_use') return null
  return {
    message: text(data.message),
    services: normalizeServiceReferences(data.services),
    hidden_services_count: count(data.hidden_services_count)
  }
}

/** Backup counts: services replaces http_rules/l4_rules (kept only for v1 packages). */
export function normalizeBackupCounts(counts) {
  const source = counts && typeof counts === 'object' ? counts : {}
  const normalized = { ...source }
  for (const key of ['agents', 'services', 'relay_listeners', 'certificates', 'version_policies']) {
    normalized[key] = count(source[key])
  }
  return normalized
}

/**
 * Import preview/result: summary.converted/unconvertible counts and the
 * report sections converted, unconvertible and notes ([{code, message}],
 * e.g. v1_no_access_services for v1 packages).
 */
export function normalizeBackupImportResult(data) {
  if (!data || typeof data !== 'object') return data
  const manifest = data.manifest && typeof data.manifest === 'object'
    ? { ...data.manifest, counts: normalizeBackupCounts(data.manifest.counts) }
    : data.manifest
  const summary = data.summary && typeof data.summary === 'object'
    ? { ...data.summary, converted: count(data.summary.converted), unconvertible: count(data.summary.unconvertible) }
    : data.summary
  const report = data.report && typeof data.report === 'object' ? data.report : {}
  return {
    ...data,
    manifest,
    summary,
    report: {
      ...report,
      imported: arrayOf(report.imported),
      skipped_conflict: arrayOf(report.skipped_conflict),
      skipped_invalid: arrayOf(report.skipped_invalid),
      skipped_missing_material: arrayOf(report.skipped_missing_material),
      converted: arrayOf(report.converted),
      unconvertible: arrayOf(report.unconvertible),
      notes: arrayOf(report.notes).map((note) => ({ code: text(note?.code), message: text(note?.message) }))
    },
    package_version: Number(manifest?.package_version) || 0
  }
}

/**
 * Selective export keys: the rule-era http_rules/l4_rules selections map to
 * services; unknown keys are dropped.
 */
export function normalizeBackupInclude(include) {
  const keys = []
  for (const raw of arrayOf(include)) {
    const key = text(raw)
    const mapped = key === 'http_rules' || key === 'l4_rules' ? 'services' : key
    if (BACKUP_EXPORT_KEYS.includes(mapped) && !keys.includes(mapped)) keys.push(mapped)
  }
  return keys
}
