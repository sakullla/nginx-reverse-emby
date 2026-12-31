import { serviceMonitorExpired, serviceMonitorTargets, serviceProbeReadings, serviceProbeTarget, unexpectedServerError } from '../../../api/serviceModel.js'
export { probeTimedOut } from '../../../api/serviceModel.js'

// Shared labels for service node state, system checks and client
// confirmation (overview access summary + diagnostics health panel).

function translated(t, key, fallback) {
  const value = t(key)
  return value === key ? fallback : value
}

export function roleLabel(role, t) {
  return translated(t, `serviceCenter.nodeRoles.${role}`, role)
}

// Old revisions and last-known apply results can coexist with an offline node.
export function nodeSyncState(node) {
  if (!node) return 'unknown'
  if (node.state === 'blocked' || node.blocked === 'needs_upgrade') return 'blocked'
  if (node.state === 'missing' || node.state === 'failed') return node.state
  if (node.online === false) return 'offline'
  if (node.state === 'applied' && Number(node.current_revision ?? node.applied_revision ?? 0) < Number(node.required_revision ?? 0)) return 'pending'
  return node.state || 'unknown'
}

function text(value) {
  return value == null ? '' : String(value).trim()
}

// A node that is offline and needs an upgrade cannot serve either way.
export function serviceNodes(service) {
  const nodes = Array.isArray(service?.nodes) ? service.nodes.filter(Boolean) : []
  return nodes.map((node) => (
    node.online === false && nodeSyncState(node) === 'blocked' ? { ...node, state: 'offline', blocked: '' } : node
  ))
}

/** The node that accepts traffic; null when the payload does not report it. */
export function routeEntryNode(service = {}) {
  const id = text(service.entry_agent_id)
  return serviceNodes(service).find((node) => text(node.agent_id) === id) || null
}

export const routeMode = (service) => text(service.path?.mode || service.routing?.path_mode).toLowerCase()

/**
 * Nodes between the entry and the backend on the current route. A direct
 * route has none, although the service may still name a service node; the
 * entry being replaced counts only when it also relays the new route.
 */
export function routeRelayNodes(service = {}) {
  if (routeMode(service) === 'direct') return []
  const entry = text(service.entry_agent_id)
  const target = text(service.service_agent_id)
  const previous = text(service.cutover?.from_agent_id)
  return serviceNodes(service).filter((node) => {
    const id = text(node.agent_id)
    if (!id || id === entry) return false
    const roles = Array.isArray(node.roles) ? node.roles : []
    if (roles.includes('relay') || roles.includes('service')) return true
    // Payloads without roles, and nodes that only report a pending deletion.
    if (!roles.length) return id === target || id !== previous
    return id === target && roles.every((role) => role === 'deleting')
  })
}

/**
 * The entry being replaced, when it is down while every node of the current
 * route applied the configuration; else null. It no longer affects access.
 */
export function offlineRetiringNode(service = {}) {
  const { cutover } = service
  const id = text(cutover?.from_agent_id)
  if (!id || id === text(service.entry_agent_id) || cutover.new_entry_ready === false) return null
  const entry = routeEntryNode(service)
  const route = [entry, ...routeRelayNodes(service)]
  if (!entry || route.some((node) => nodeSyncState(node) !== 'applied' || text(node.agent_id) === id)) return null
  return serviceNodes(service).find((node) => text(node.agent_id) === id && ['offline', 'missing'].includes(nodeSyncState(node))) || null
}

export function nodePillStatus(node) {
  const state = nodeSyncState(node)
  if (state === 'applied') return 'active'
  if (state === 'missing') return 'failed'
  return state
}

export function nodeStateLabel(node, t) {
  const state = nodeSyncState(node)
  if (state === 'blocked') return t('serviceCenter.nodeState.needsUpgrade')
  return translated(t, 'serviceCenter.nodeState.' + state, state)
}

export function checkKindLabel(kind, t) {
  return translated(t, `serviceCenter.checks.kinds.${kind}`, kind)
}

export function checkStatusLabel(check = {}, t) {
  const code = Number(check?.http_status_code)
  if ((check?.kind === 'probe' || check?.status === 'http_status') && Number.isInteger(code) && code >= 100 && code <= 599) {
    return `HTTP ${code}`
  }
  return translated(t, `serviceCenter.checks.states.${check?.status}`, check?.status || '—')
}

export function clientCheckState(clientCheck, t) {
  if (clientCheck?.stale) return { tone: 'warning', label: t('serviceCenter.clientCheck.stale') }
  if (!clientCheck?.confirmed) return { tone: 'neutral', label: t('serviceCenter.clientCheck.unconfirmed') }
  return { tone: 'success', label: t('serviceCenter.clientCheck.confirmed') }
}

// Prefer a real failure over an inconclusive timeout or successful connection.
export function serviceProbe(service = {}) {
  return [...serviceProbeReadings(service).values()].sort((a, b) =>
    Number(b.failed) - Number(a.failed) || Number(b.timeout) - Number(a.timeout) || b.time - a.time
  )[0] || null
}

export function serviceReachability(service = {}, t) {
  const probe = serviceProbe(service)
  if (!probe) return null
  const { check, timeout, failed } = probe
  const status = check.status
  let tone = 'neutral'
  if (timeout) tone = 'warning'
  else if (probe.ok) tone = 'success'
  else if (failed) tone = 'danger'
  else if (status === 'pending') tone = 'primary'
  return {
    tone,
    label: timeout ? t('serviceCenter.guide.timeoutTitle') : checkStatusLabel(check, t),
    checkedAt: check.checked_at || ''
  }
}

// Older agents and synthetic fixtures lack pre-grouped issues. Keep this
// fallback aligned with BuildServiceIssues, referencing evidence by index.
export function serviceIssues(service = {}) {
  if (Array.isArray(service?.issues)) return service.issues
  const issues = []
  const nodes = new Map()
  for (const [index, node] of (service?.nodes || []).entries()) {
    const state = nodeSyncState(node)
    const issue = ['applied', 'unknown'].includes(state) ? null : {
      kind: 'apply', state: state === 'pending' ? 'pending' : 'failed', agent_id: node.agent_id, node_index: index
    }
    nodes.set(node.agent_id, issue)
    if (issue) issues.push(issue)
  }
  const latest = new Map()
  for (const { check, failed, index } of serviceProbeReadings(service || {}).values()) {
    if (failed) issues.push({ kind: 'probe', state: 'failed', agent_id: check.agent_id, check_index: index })
  }
  for (const [index, check] of (service?.checks || []).entries()) {
    if (check.stale || check.kind === 'client_check') continue
    if (check.kind === 'probe') continue
    const issue = nodes.get(check.agent_id)
    if (check.kind === 'apply' && nodes.has(check.agent_id)) {
      if (issue) issue.check_index = index
      continue
    }
    if (check.kind === 'cutover' && check.status === 'pending' && issue) continue
    const key = JSON.stringify([check.kind, check.agent_id, check.target])
    const time = Date.parse(check.checked_at) || 0
    if ((latest.get(key)?.time || 0) <= time) latest.set(key, { check, index, time })
  }
  for (const { check, index } of latest.values()) {
    if (!['failed', 'blocked', 'pending', 'error', 'timeout'].includes(check.status)) continue
    issues.push({
      kind: check.kind, state: check.status === 'pending' ? 'pending' : 'failed',
      agent_id: check.agent_id, check_index: index
    })
  }
  for (const target of serviceMonitorTargets(service).values()) {
    if (target.state === 'healthy' && !target.stale && !unexpectedServerError(target)) continue
    issues.push({
      kind: 'backend_health', agent_id: service.health.agent_id, backend: target.backend,
      state: target.stale ? 'stale' : target.state === 'unhealthy' ? 'failed' : 'pending'
    })
  }
  return issues
}

// A network reply does not establish application health. Count explicit
// health results separately from failed connections and unverified targets.
export function serviceBackendCounts(service = {}) {
  const backends = service.backends || []
  const targets = serviceMonitorTargets(service)
  if (serviceMonitorExpired(service)) return { healthy: 0, failed: 0, unknown: backends.length }
  // Some older responses include counts for the complete service but only
  // the affected targets. The aggregate does not identify a missing row.
  if (service.health && (!backends.length || targets.size < backends.length)) {
    const { healthy = 0, unhealthy = 0, unknown = 0 } = service.health
    if (!backends.length || (healthy + unhealthy + unknown === backends.length &&
      ![...targets.values()].some(target => target.stale))) {
      return { healthy, failed: unhealthy, unknown }
    }
  }
  const monitored = Boolean(service.health || service.options?.health_check)
  const probes = serviceProbeReadings(service)
  const counts = { healthy: 0, failed: 0, unknown: 0 }
  for (const [index, backend] of backends.entries()) {
    if (monitored) {
      const target = targets.get(index)
      if (!target || target.stale) counts.unknown++
      else if (target.state === 'unhealthy') counts.failed++
      else if (target.state === 'healthy') counts.healthy++
      else counts.unknown++
      continue
    }
    const probe = probes.get(serviceProbeTarget(backend))
    if (probe?.failed) counts.failed++
    else if (probe?.ok && probe.check.healthy === true) counts.healthy++
    else counts.unknown++
  }
  return counts
}
