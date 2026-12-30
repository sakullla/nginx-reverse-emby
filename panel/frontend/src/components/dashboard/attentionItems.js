// Overview attention items: GET /dashboard/attention plus the offline, failed
// and upgrade pages of the node list, as rows in two groups:
//   impact  affects access now: failing services, offline and blocked nodes
//   plan    needs planning: undelivered changes, sync failures, renewals, upgrades
import { AGENT_CONFIG_BLOCKED_NEEDS_UPGRADE } from '../../api/serviceReferences'
import { ALL_AGENTS_FILTER } from '../../utils/agentFilter'

export const ATTENTION_GROUPS = Object.freeze(['impact', 'plan'])
// The overview counts the certificates of every node. Without a scope the
// certificate page falls back to the remembered node.
export const ALL_CERTS_PATH = `/certs?agentId=${ALL_AGENTS_FILTER}`

function countOf(value) {
  return Math.max(0, Number(value) || 0)
}

function agentPath(id, tab = '') {
  return `/agents/${encodeURIComponent(id)}${tab ? `?tab=${tab}` : ''}`
}

function servicePath(id) {
  return `/services/${encodeURIComponent(id)}`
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
  const rows = Array.isArray(listed?.nodes) ? listed.nodes.filter((node) => node?.id) : []
  const nodes = rows.length
    ? rows.map((node) => ({ id: node.id, name: node.name || node.id }))
    : ids.filter((id) => names.get(id)).map((id) => ({ id, name: names.get(id) }))
  return {
    count: Math.max(countOf(group?.count), countOf(listed?.count)),
    affected: uniqueAffectedCount(group?.affected_services),
    ids: ids.length ? ids : nodes.map((node) => node.id),
    links: nodes.map((node) => ({ key: node.id, label: node.name, to: agentPath(node.id) }))
  }
}

// The summary lists the services of all three problem states without saying
// which is which. `statuses` (id -> status) tells them apart where known; once
// it accounts for a whole group, the remaining services are the other group.
function serviceItems(summary, statuses) {
  const byStatus = summary?.by_status || {}
  const listed = Array.isArray(summary?.attention) ? summary.attention.filter((item) => item?.id != null) : []
  const degraded = countOf(byStatus.degraded)
  const undelivered = countOf(byStatus.blocked)
  // A summary without counts still lists the services: treat them as failing.
  const failed = Math.max(countOf(byStatus.failed), listed.length - degraded - undelivered)
  const failing = failed + degraded
  const known = (keys) => listed.filter((item) => keys.includes(statuses.get(item.id)))
  const without = (rows) => listed.filter((item) => !rows.includes(item))
  let failingRows = known(['failed', 'degraded'])
  let undeliveredRows = known(['blocked'])
  if (!undelivered) failingRows = listed
  else if (!failing) undeliveredRows = listed
  else if (listed.length === failing + undelivered) {
    if (failingRows.length === failing) undeliveredRows = without(failingRows)
    else if (undeliveredRows.length === undelivered) failingRows = without(undeliveredRows)
  }
  const linksOf = (rows) => rows.map((item) => ({ key: item.id, label: item.name || `#${item.id}`, to: servicePath(item.id) }))
  const items = []

  if (failing > 0) {
    const links = linksOf(failingRows)
    const both = failed > 0 && degraded > 0
    // No filter covers "failed or degraded" alone: "attention" also lists
    // undelivered changes, so then the button opens the failed ones and the
    // degraded ones have their own link.
    const status = both ? (undelivered ? 'failed' : 'attention') : (failed ? 'failed' : 'degraded')
    items.push({
      key: 'services',
      group: 'impact',
      tone: failed ? 'danger' : 'warning',
      count: failing,
      affected: 0,
      to: failing === 1 && links.length === 1 ? links[0].to : `/services?status=${status}`,
      cta: both && undelivered ? 'failedServices' : 'services',
      parts: both
        ? [{ key: 'failed', count: failed, to: '/services?status=failed' }, { key: 'degraded', count: degraded, to: '/services?status=degraded' }]
        : [],
      // A few names help; next to two counts a sample of many does not.
      links: both && failing > 3 ? [] : links
    })
  }
  if (undelivered > 0) {
    const links = linksOf(undeliveredRows)
    items.push({
      key: 'undelivered',
      group: 'plan',
      tone: 'warning',
      count: undelivered,
      affected: 0,
      to: undelivered === 1 && links.length === 1 ? links[0].to : '/services?status=blocked',
      cta: 'services',
      parts: [],
      links
    })
  }
  return items
}

/**
 * Build the attention rows in display order:
 * { key, group, tone, count, affected, to, cta, parts, links }.
 * `links` ({ key, label, to }) names the first affected nodes or services;
 * `count` may be larger. `to` is empty when no page shows exactly this set.
 *
 * `attention` may be null (not loaded or failed). `fleet` comes from the node
 * list: { offline, sync, upgrade } each { count, nodes }; `names` (Map) holds
 * names of nodes the list cannot be filtered by, and `statuses` (Map) known
 * service states.
 */
export function buildAttentionItems(attention, fleet = {}) {
  const a = attention && typeof attention === 'object' ? attention : null
  const names = fleet.names || new Map()
  const list = serviceItems(a?.services, fleet.statuses || new Map())

  const addNodes = (key, group, tone, summary, listed, filter) => {
    const { count, affected, ids, links } = nodeIssue(summary, listed, names)
    if (count > 0) {
      const to = count === 1 && ids.length === 1 ? agentPath(ids[0]) : filter
      list.push({ key, group, tone, count, affected, to, cta: 'nodes', parts: [], links })
    }
  }
  addNodes('offline', 'impact', 'danger', a?.offline, fleet.offline, '/agents?status=offline')
  addNodes('sync', 'plan', 'warning', a?.sync_failed, fleet.sync, '/agents?status=failed')
  addNodes('upgrade', 'plan', 'warning', null, fleet.upgrade, '/agents?status=upgrade')

  // The node list has no filter for blocked traffic: every node is linked.
  const blocked = nodeIssue(a?.blocked, null, names)
  if (blocked.count > 0) {
    const links = blocked.ids.map((id) => ({ key: id, label: names.get(id) || id, to: agentPath(id, 'traffic') }))
    list.push({
      key: 'blocked',
      group: 'impact',
      tone: 'danger',
      count: blocked.count,
      affected: blocked.affected,
      to: links.length === 1 ? links[0].to : '',
      cta: 'quota',
      parts: [],
      links
    })
  }

  const certs = a?.expiring_certs
  if (countOf(certs?.count) > 0) {
    const items = Array.isArray(certs.items) ? certs.items : []
    const dates = items.map((item) => Date.parse(item?.not_after)).filter(Number.isFinite)
    list.push({
      key: 'certs',
      group: 'plan',
      tone: 'warning',
      count: countOf(certs.count),
      affected: uniqueAffectedCount(items.flatMap((item) => item?.affected_services || [])),
      expiresAt: dates.length ? Math.min(...dates) : null,
      to: `${ALL_CERTS_PATH}&expiring=true`,
      cta: 'certs',
      parts: [],
      links: []
    })
  }

  return sortAttentionItems(list)
}

// Fixed order: rows do not change places while the numbers refresh.
const KEY_ORDER = ['services', 'offline', 'blocked', 'undelivered', 'sync', 'certs', 'upgrade']

export function sortAttentionItems(items) {
  return [...items].sort((left, right) => KEY_ORDER.indexOf(left.key) - KEY_ORDER.indexOf(right.key))
}
