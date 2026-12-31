// /dashboard/attention owns the complete, authorized service sets. The
// small /agents pages add names and counts, never service membership.
import { AGENT_CONFIG_BLOCKED_NEEDS_UPGRADE } from '../../api/serviceReferences'
import { ALL_AGENTS_FILTER } from '../../utils/agentFilter'

export const ATTENTION_GROUPS = Object.freeze(['impact', 'plan'])
export const ALL_CERTS_PATH = `/certs?agentId=${ALL_AGENTS_FILTER}`

function countOf(value) {
  return Number.isSafeInteger(value) && value > 0 ? value : 0
}

function agentPath(id, tab = '') {
  return `/agents/${encodeURIComponent(id)}${tab ? `?tab=${tab}` : ''}`
}

// A service can appear on multiple nodes and in several issue groups. Count
// its ID once, even across older clients that returned string IDs.
function uniqueReferences(items) {
  const refs = new Map()
  for (const ref of Array.isArray(items) ? items : []) {
    const id = String(ref?.id ?? '').trim()
    if (!id || id === '0') continue
    if (!refs.has(id) || !refs.get(id).name) refs.set(id, ref)
  }
  return [...refs.values()]
}

export function uniqueAffectedCount(items) {
  return uniqueReferences(items).length
}

function serviceLinks(refs) {
  const names = new Set()
  const repeated = new Set()
  for (const ref of refs) {
    if (names.has(ref.name)) repeated.add(ref.name)
    names.add(ref.name)
  }
  return refs.map(({ id, name }) => ({
    key: id,
    label: !name ? `#${id}` : repeated.has(name) ? `${name} · #${id}` : name,
    to: `/services/${encodeURIComponent(id)}`
  }))
}

// No total when a legacy response lacks IDs. An association is not proof
// that the service is down, or that the node caused a service failure.
export function relatedServices(items) {
  const current = items.filter(item => item.group === 'impact')
  if (current.some(item => !item.references)) return []
  return serviceLinks(uniqueReferences(current.flatMap(item => item.references)))
}

export function agentNeedsUpgrade(agent) {
  return agent?.needs_upgrade === true || agent?.config_blocked === AGENT_CONFIG_BLOCKED_NEEDS_UPGRADE
}

function nodeIssue(group, listed, names) {
  const ids = [...new Set((group?.agent_ids || []).filter(Boolean))]
  const rows = (listed?.nodes || []).filter(node => node?.id)
  const count = countOf(listed?.count ?? group?.count)
  // Polls can straddle a change. Never pair yesterday's affected services
  // or a single-object shortcut with a different set of nodes.
  const consistent = ids.length === count && rows.every(node => ids.includes(node.id))
  const references = consistent && Array.isArray(group?.affected_services) ? uniqueReferences(group.affected_services) : null
  const nodes = rows.length ? rows : consistent ? ids.filter(id => names.get(id)).map(id => ({ id, name: names.get(id) })) : []
  return {
    count,
    references,
    affected: references?.length ?? null,
    ids: consistent ? ids : rows.map(node => node.id),
    links: nodes.map(node => ({ key: node.id, label: node.name || node.id, to: agentPath(node.id) }))
  }
}

// Older summaries supplied a single list without per-group IDs. Use known
// memberships only, never classify a certificate or backend check as failed.
function legacyReferences(listed, statuses, impairedCount, blockedCount) {
  let impaired = listed.filter(ref => ['failed', 'degraded'].includes(statuses.get(ref.id)))
  let blocked = listed.filter(ref => statuses.get(ref.id) === 'blocked')
  if (listed.length === impairedCount + blockedCount) {
    if (impaired.length === impairedCount) blocked = listed.filter(ref => !impaired.includes(ref))
    else if (blocked.length === blockedCount) impaired = listed.filter(ref => !blocked.includes(ref))
  }
  return { impaired, blocked }
}

function serviceItems(summary, statuses) {
  if (!summary) return []
  const byStatus = summary.by_status || {}
  const failed = countOf(byStatus.failed)
  const degraded = countOf(byStatus.degraded)
  const listed = uniqueReferences(summary.attention)
  const legacy = legacyReferences(listed, statuses, failed + degraded, countOf(byStatus.blocked))
  const impaired = Array.isArray(summary.impaired) ? uniqueReferences(summary.impaired) : legacy.impaired
  const blocked = Array.isArray(summary.blocked) ? uniqueReferences(summary.blocked) : legacy.blocked
  const impairedCount = failed + degraded || impaired.length
  const blockedCount = countOf(byStatus.blocked) || blocked.length
  const items = []
  function add(key, group, tone, count, refs, status) {
    if (!count) return
    const links = serviceLinks(refs)
    const single = count === 1 && links.length === 1
    const parts = key === 'services' && failed && degraded
      ? [{ key: 'failed', count: failed, to: '/services?status=failed' }, { key: 'degraded', count: degraded, to: '/services?status=degraded' }]
      : []
    items.push({
      key, group, tone, count, parts,
      references: refs.length === count ? refs : null,
      serviceId: single ? refs[0].id : null,
      to: single ? links[0].to : `/services?status=${status}`,
      cta: 'services',
      links: parts.length && count > 3 ? [] : links
    })
  }

  // A legacy single-state link remains usable on an older panel. The
  // union always needs its own exact query, regardless of other issues.
  const status = Array.isArray(summary.impaired) || (failed && degraded) ? 'impaired' : failed ? 'failed' : 'degraded'
  add('services', 'impact', failed ? 'danger' : 'warning', impairedCount, impaired, status)
  if (listed.length > impairedCount + blockedCount) {
    const known = new Set([...impaired, ...blocked].map(ref => String(ref.id)))
    const rest = listed.filter(ref => !known.has(String(ref.id)))
    const count = listed.length - impairedCount - blockedCount
    // The attention filter is wider than this row. Name its actual total
    // on the button and expose each additional object independently.
    add('review', 'impact', 'warning', count, rest.length === count ? rest : [], 'attention')
    const review = items.at(-1)
    if (!review.serviceId && count !== listed.length) review.allCount = listed.length
  }
  add('undelivered', 'plan', 'warning', blockedCount, blocked, 'blocked')
  return items
}

// Dashboard expiry windows can vary by certificate lifetime. The
// certificates page's general expiry filter has a different population.
function certificateLinks(entries) {
  const links = new Map()
  for (const entry of entries) {
    const id = String(entry?.id ?? '')
    if (!/^[1-9]\d*$/.test(id) || !Number.isSafeInteger(Number(id)) || links.has(id)) continue
    const domain = String(entry.domain || '').trim()
    links.set(id, {
      key: id,
      label: domain ? `${domain} · #${id}` : `#${id}`,
      to: '/certs?search=' + encodeURIComponent('#id=' + id)
    })
  }
  return [...links.values()]
}

export function buildAttentionItems(attention, fleet = {}) {
  const names = fleet.names || new Map()
  const items = serviceItems(attention?.services, fleet.statuses || new Map())

  function addNodes(key, group, tone, summary, listed, filter) {
    const issue = nodeIssue(summary, listed, names)
    if (!issue.count) return
    const single = issue.count === 1 && issue.ids.length === 1
    const to = single ? agentPath(issue.ids[0]) : filter
    items.push({ ...issue, key, group, tone, to, cta: 'nodes', parts: [] })
  }
  addNodes('offline', 'impact', 'danger', attention?.offline, fleet.offline, '/agents?status=offline')
  addNodes('sync', 'plan', 'warning', attention?.sync_failed, fleet.sync, '/agents?status=failed')
  addNodes('upgrade', 'plan', 'warning', null, fleet.upgrade, '/agents?status=upgrade')

  // There is no blocked-traffic filter. Keep every quota link reachable.
  const blocked = nodeIssue(attention?.blocked, null, names)
  if (blocked.count) {
    const links = blocked.ids.map(id => ({ key: id, label: names.get(id) || id, to: agentPath(id, 'traffic') }))
    items.push({
      ...blocked, key: 'blocked', group: 'impact', tone: 'danger',
      to: blocked.count === 1 && links.length === 1 ? links[0].to : '',
      cta: 'quota', parts: [], links
    })
  }

  const certs = attention?.expiring_certs
  if (countOf(certs?.count)) {
    const entries = Array.isArray(certs.items) ? certs.items : []
    const links = certificateLinks(entries)
    const single = certs.count === 1 && links.length === 1
    const dates = entries.map(item => Date.parse(item?.not_after)).filter(Number.isFinite)
    items.push({
      key: 'certs', group: 'plan', tone: 'warning', count: certs.count,
      affected: uniqueAffectedCount(entries.flatMap(item => item?.affected_services || [])),
      expiresAt: dates.length ? Math.min(...dates) : null,
      to: single ? links[0].to : ALL_CERTS_PATH,
      cta: single ? 'certs' : 'allCerts', parts: [], links,
      allCertificates: !single
    })
  }
  return sortAttentionItems(items)
}

// Fixed within each group so live updates don't reshuffle controls.
const KEY_ORDER = ['services', 'review', 'offline', 'blocked', 'undelivered', 'sync', 'certs', 'upgrade']

export function sortAttentionItems(items) {
  return [...items].sort((left, right) => KEY_ORDER.indexOf(left.key) - KEY_ORDER.indexOf(right.key))
}
