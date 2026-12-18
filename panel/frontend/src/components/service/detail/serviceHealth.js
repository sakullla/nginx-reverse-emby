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

/**
 * One-line reachability summary for the overview, from the most recent
 * backend probe check. Returns null when no probe was recorded.
 */
export function serviceReachability(service = {}, t) {
  const checks = Array.isArray(service?.checks) ? service.checks : []
  const probes = checks.filter((check) => check?.kind === 'probe')
  if (!probes.length) return null
  const latest = [...probes].sort((a, b) => String(b.checked_at || '').localeCompare(String(a.checked_at || '')))[0]
  const status = String(latest.status || '')
  let tone = 'neutral'
  if (PROBE_OK.has(status)) tone = 'success'
  else if (PROBE_BAD.has(status)) tone = 'danger'
  else if (status === 'pending') tone = 'primary'
  return {
    tone,
    label: checkStatusLabel(latest, t),
    stale: Boolean(latest.stale),
    checkedAt: latest.checked_at || '',
    message: latest.message || ''
  }
}
