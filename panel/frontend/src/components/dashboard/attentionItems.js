// Overview attention items: GET /dashboard/attention plus the offline, failed
// and upgrade pages of the node list, as rows sorted by severity
// (danger > warning > info).
import { AGENT_CONFIG_BLOCKED_NEEDS_UPGRADE } from '../../api/serviceReferences'

export const SEVERITY_RANK = Object.freeze({ danger: 0, warning: 1, info: 2 })

// When impact and severity tie, lead with the actionable service itself.
const KEY_ORDER = ['services', 'offline', 'blocked', 'sync', 'upgrade', 'certs']

const ATTENTION_SERVICE_STATUS_KEYS = ['failed', 'degraded', 'blocked']

export function attentionServiceCount(summary) {
  const listed = Array.isArray(summary?.attention) ? summary.attention.length : 0
  const total = ATTENTION_SERVICE_STATUS_KEYS.reduce((n, key) => n + (Number(summary?.by_status?.[key]) || 0), 0)
  return Math.max(listed, total)
}

function groupedServiceTarget(byStatus, keys) {
  if (!byStatus || typeof byStatus !== 'object') return '/services'
  const nonZero = keys.filter((key) => Number(byStatus[key]) > 0)
  return nonZero.length === 1 ? `/services?status=${encodeURIComponent(nonZero[0])}` : '/services?status=attention'
}

function agentTarget(ids, fallback) {
  return ids.length === 1 ? `/agents/${encodeURIComponent(ids[0])}` : fallback
}

export function uniqueAffectedCount(items) {
  if (!Array.isArray(items) || !items.length) return 0
  const ids = new Set()
  for (const item of items) {
    if (item?.id != null) ids.add(item.id)
  }
  return ids.size
}

export function agentNeedsUpgrade(agent) {
  return agent?.needs_upgrade === true || agent?.config_blocked === AGENT_CONFIG_BLOCKED_NEEDS_UPGRADE
}

// Two sources describe the same nodes: the attention summary (counts, ids and
// affected services) and the node list (counts and names). The larger count
// wins, so a failed or slightly older source never hides a problem.
function nodeIssue(group, listed, names) {
  const ids = Array.isArray(group?.agent_ids) ? group.agent_ids : []
  const rows = Array.isArray(listed?.nodes) ? listed.nodes : []
  const nodes = rows.length
    ? rows.filter((node) => node?.id).map((node) => ({ id: node.id, name: node.name || node.id }))
    : ids.filter((id) => names.get(id)).map((id) => ({ id, name: names.get(id) }))
  return {
    count: Math.max(Number(group?.count) || 0, Number(listed?.count) || 0, 0),
    affected: uniqueAffectedCount(group?.affected_services),
    ids: ids.length ? ids : nodes.map((node) => node.id),
    nodes
  }
}

/**
 * Build the attention rows: { key, severity, count, affected, to, nodes }.
 * `nodes` ({ id, name }) names the first affected nodes; `count` may be larger.
 *
 * `attention` may be null (not loaded or failed). `fleet` comes from the node
 * list: { offline, sync, upgrade } each { count, nodes }, and `names`, a Map
 * of node names for issues the node list cannot be filtered by.
 */
export function buildAttentionItems(attention, fleet = {}) {
  const a = attention && typeof attention === 'object' ? attention : null
  const names = fleet.names || new Map()
  const list = []

  const attentionServices = Array.isArray(a?.services?.attention) ? a.services.attention : []
  const serviceCount = attentionServiceCount(a?.services)
  if (serviceCount > 0) {
    const to = serviceCount === 1 && attentionServices[0]?.id != null
      ? `/services/${encodeURIComponent(attentionServices[0].id)}`
      : groupedServiceTarget(a?.services?.by_status, ATTENTION_SERVICE_STATUS_KEYS)
    list.push({ key: 'services', severity: 'danger', count: serviceCount, affected: 0, to, nodes: [] })
  }

  const addNodes = (key, severity, group, listed, fallback) => {
    const { count, affected, ids, nodes } = nodeIssue(group, listed, names)
    if (count > 0) {
      list.push({ key, severity, count, affected, to: count === 1 ? agentTarget(ids, fallback) : fallback, nodes })
    }
  }
  addNodes('offline', 'danger', a?.offline, fleet.offline, '/agents?status=offline')
  addNodes('blocked', 'danger', a?.blocked, null, '/agents')
  addNodes('sync', 'danger', a?.sync_failed, fleet.sync, '/agents?status=failed')
  addNodes('upgrade', 'warning', null, fleet.upgrade, '/agents?status=upgrade')

  if (a?.expiring_certs?.count > 0) {
    const certAffected = (a.expiring_certs.items || []).flatMap((item) => item?.affected_services || [])
    list.push({
      key: 'certs',
      severity: 'warning',
      count: a.expiring_certs.count,
      affected: uniqueAffectedCount(certAffected),
      to: '/certs?expiring=true',
      nodes: []
    })
  }

  return sortAttentionItems(list)
}

export function sortAttentionItems(items) {
  return [...items].sort((left, right) => {
    const bySeverity = (SEVERITY_RANK[left.severity] ?? 9) - (SEVERITY_RANK[right.severity] ?? 9)
    if (bySeverity) return bySeverity
    const impact = (row) => row.key === 'services' ? row.count : row.affected
    return impact(right) - impact(left) || KEY_ORDER.indexOf(left.key) - KEY_ORDER.indexOf(right.key)
  })
}
