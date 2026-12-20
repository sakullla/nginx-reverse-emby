// Shared labels for service node state, system checks and client
// confirmation (overview access summary + diagnostics health panel).

function translated(t, key, fallback) {
  const value = t(key)
  return value === key ? fallback : value
}

export function roleLabel(role, t) {
  return translated(t, `serviceCenter.nodeRoles.${role}`, role)
}

export function nodePillStatus(node = {}) {
  if (node.state === 'applied') return 'active'
  if (node.state === 'blocked' || node.blocked === 'needs_upgrade') return 'blocked'
  if (node.state === 'offline') return 'offline'
  if (node.state === 'failed') return 'failed'
  return 'pending'
}

export function nodeStateLabel(node = {}, t) {
  if (node.state === 'blocked' || node.blocked === 'needs_upgrade') return t('serviceCenter.nodeState.needsUpgrade')
  return translated(t, `serviceCenter.nodeState.${node.state}`, node.state)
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
    const timeout = check.status === 'timeout' || /timed?\s*out|deadline exceeded|超时/i.test(check.message || '')
    const failed = !timeout && PROBE_BAD.has(check.status)
    probes.set(check.target, { check, time, timeout, failed, agentId: check.agent_id || dial })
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
