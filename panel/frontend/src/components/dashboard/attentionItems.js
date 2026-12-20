// Overview attention items. Same six sources and deep links as the former
// AttentionBar chips (GET /dashboard/attention plus agents flagged as needing
// an upgrade), turned into rows sorted by severity: danger > warning > info.
import { AGENT_CONFIG_BLOCKED_NEEDS_UPGRADE } from '../../api/serviceReferences'

export const SEVERITY_RANK = Object.freeze({ danger: 0, warning: 1, info: 2 })

// When impact and severity tie, lead with the actionable service itself.
const KEY_ORDER = ['services', 'offline', 'blocked', 'sync', 'upgrade', 'certs']

const ATTENTION_SERVICE_STATUS_KEYS = ['failed', 'degraded', 'blocked']

function groupedServiceTarget(byStatus, keys) {
  if (!byStatus || typeof byStatus !== 'object') return '/services'
  const nonZero = keys.filter((key) => Number(byStatus[key]) > 0)
  return nonZero.length === 1 ? `/services?status=${encodeURIComponent(nonZero[0])}` : '/services?status=attention'
}

function agentTarget(group, fallback = '/agents') {
  const ids = group?.agent_ids || []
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

/**
 * Build the attention rows. Each row: { key, severity, count, affected, to }.
 * `attention` may be null (not loaded or failed); agent-derived upgrade rows
 * still show in that case. `upgradeCount` (the server's counts.upgrade) is
 * the upgrade row's count when given; `agents` then only supplies the link
 * target (one node), so a short loaded page never caps the count.
 */
export function buildAttentionItems(attention, agents = [], { upgradeCount = null } = {}) {
  const a = attention && typeof attention === 'object' ? attention : null
  const list = []

  const attentionServices = Array.isArray(a?.services?.attention) ? a.services.attention : []
  if (attentionServices.length > 0) {
    const to = attentionServices.length === 1 && attentionServices[0]?.id != null
      ? `/services/${encodeURIComponent(attentionServices[0].id)}`
      : groupedServiceTarget(a?.services?.by_status, ATTENTION_SERVICE_STATUS_KEYS)
    list.push({ key: 'services', severity: 'danger', count: attentionServices.length, affected: 0, to })
  }

  const upgradeAgents = (Array.isArray(agents) ? agents : []).filter(agentNeedsUpgrade)
  const serverUpgradeCount = Number(upgradeCount)
  const upgradeTotal = upgradeCount != null && Number.isFinite(serverUpgradeCount)
    ? Math.max(0, serverUpgradeCount)
    : upgradeAgents.length
  if (upgradeTotal > 0) {
    const ids = upgradeAgents.map((agent) => agent.id).filter(Boolean)
    const to = upgradeTotal === 1 && ids.length === 1 ? `/agents/${encodeURIComponent(ids[0])}` : '/agents'
    list.push({ key: 'upgrade', severity: 'warning', count: upgradeTotal, affected: 0, to })
  }

  if (a) {
    if (a.offline?.count > 0) {
      list.push({
        key: 'offline',
        severity: 'danger',
        count: a.offline.count,
        affected: uniqueAffectedCount(a.offline.affected_services),
        to: '/agents?status=offline'
      })
    }
    if (a.blocked?.count > 0) {
      list.push({
        key: 'blocked',
        severity: 'danger',
        count: a.blocked.count,
        affected: uniqueAffectedCount(a.blocked.affected_services),
        to: agentTarget(a.blocked)
      })
    }
    if (a.expiring_certs?.count > 0) {
      const certAffected = (a.expiring_certs.items || []).flatMap((item) => item?.affected_services || [])
      list.push({
        key: 'certs',
        severity: 'warning',
        count: a.expiring_certs.count,
        affected: uniqueAffectedCount(certAffected),
        to: '/certs?expiring=true'
      })
    }
    if (a.sync_failed?.count > 0) {
      list.push({
        key: 'sync',
        severity: 'danger',
        count: a.sync_failed.count,
        affected: uniqueAffectedCount(a.sync_failed.affected_services),
        to: agentTarget(a.sync_failed, '/agents?status=failed')
      })
    }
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

/** Highest severity among the items, or '' when there are none. */
export function topSeverity(items) {
  return items.length ? items[0].severity : ''
}
