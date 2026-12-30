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
  if (node.state === 'applied' && Number(node.applied_revision ?? 0) < Number(node.required_revision ?? 0)) return 'pending'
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
  if (check?.status === 'http_status' && Number.isInteger(code) && code > 0) {
    return `HTTP ${code}`
  }
  return translated(t, `serviceCenter.checks.states.${check?.status}`, check?.status || '—')
}

export function clientCheckState(clientCheck, t) {
  if (clientCheck?.stale) return { tone: 'warning', label: t('serviceCenter.clientCheck.stale') }
  if (!clientCheck?.confirmed) return { tone: 'neutral', label: t('serviceCenter.clientCheck.unconfirmed') }
  return { tone: 'success', label: t('serviceCenter.clientCheck.confirmed') }
}

const PROBE_OK = new Set(['ok', 'connected', 'ready'])
const PROBE_BAD = new Set(['failed', 'error', 'blocked', 'http_status'])

export function probeTimedOut(check = {}) {
  return check.status === 'timeout' || /timed?\s*out|deadline exceeded|超时/i.test(check.message || '')
}

// Ignore a direct probe when the service reaches the app through a relay.
// Retain the newest check per target, then prioritize actual failures over
// inconclusive checks and successes across multiple backends.
export function serviceProbe(service = {}) {
  const dial = service.path?.mode === 'relay' ? service.service_agent_id : service.entry_agent_id
  const checks = Array.isArray(service?.checks) ? service.checks : []
  const probes = new Map()
  for (const check of checks) {
    if (check?.kind !== 'probe' || check.stale || (dial && check.agent_id && check.agent_id !== dial)) continue
    const prior = probes.get(check.target)
    const time = Date.parse(check.checked_at) || 0
    if (prior && prior.time > time) continue
    const timeout = probeTimedOut(check)
    const failed = !timeout && PROBE_BAD.has(check.status)
    probes.set(check.target, { check, time, timeout, failed, ok: !timeout && PROBE_OK.has(check.status), agentId: check.agent_id || dial })
  }
  return [...probes.values()].sort((a, b) =>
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
  else if (PROBE_OK.has(status)) tone = 'success'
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
    const issue = state === 'applied' ? null : {
      kind: 'apply', state: state === 'pending' ? 'pending' : 'failed', agent_id: node.agent_id, node_index: index
    }
    nodes.set(node.agent_id, issue)
    if (issue) issues.push(issue)
  }
  const latest = new Map()
  const dial = service?.path?.mode === 'relay' ? service.service_agent_id : service?.entry_agent_id
  for (const [index, check] of (service?.checks || []).entries()) {
    if (check.stale || check.kind === 'client_check') continue
    if (check.kind === 'probe' && dial && check.agent_id && check.agent_id !== dial) continue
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
  for (const target of service?.health?.targets || []) {
    if (target.state === 'healthy' && !target.stale) continue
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
  if (service.health) {
    const { healthy = 0, unhealthy = 0, unknown = 0 } = service.health
    return { healthy, failed: unhealthy, unknown }
  }
  if (service.options?.health_check) return { healthy: 0, failed: 0, unknown: service.backends?.length || 0 }
  const dial = service.path?.mode === 'relay' ? service.service_agent_id : service.entry_agent_id
  const latest = new Map()
  for (const check of service.checks || []) {
    if (check.kind !== 'probe' || check.stale || (dial && check.agent_id && check.agent_id !== dial)) continue
    if ((Date.parse(latest.get(check.target)?.checked_at) || 0) > (Date.parse(check.checked_at) || 0)) continue
    latest.set(check.target, check)
  }
  const counts = { healthy: 0, failed: 0, unknown: 0 }
  for (const backend of service.backends || []) {
    const host = String(backend.host || '').replace(/^\[|\]$/g, '')
    const target = backend.url || (host && `${host.includes(':') ? '[' + host + ']' : host}:${backend.port}`)
    const check = latest.get(target)
    // A timeout settles nothing, as in serviceBackendEntries.
    if (probeTimedOut(check)) counts.unknown++
    else if (check?.healthy === true) counts.healthy++
    else if (check?.healthy === false || ['failed', 'error'].includes(check?.status)) counts.failed++
    else counts.unknown++
  }
  return counts
}
