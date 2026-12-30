// A target may have both the current configuration and a pending deployment.
export function uniqueAgentStatuses(statuses = []) {
  const byTarget = new Map()
  for (const status of statuses || []) {
    if (!status || typeof status !== 'object') continue
    const key = `${String(status.instance_id || '').trim()}\u0000${String(status.agent_id || '').trim()}`
    const current = byTarget.get(key)
    if (!current || targetScopePriority(status) >= targetScopePriority(current)) byTarget.set(key, status)
  }
  return Array.from(byTarget.values())
}

function targetScopePriority(status) {
  return String(status?.target_scope || '').trim().toLowerCase() === 'pending' ? 1 : 0
}

export function executionState(status, agent) {
  const agentState = String(agent?.status || '').trim().toLowerCase()
  if (status.available === false || ['offline', 'unreachable', 'disconnected'].includes(agentState)) return 'offline'
  const runtimeState = String(status.runtime_state || '').trim().toLowerCase()
  const currentState = String(status.current_state || '').trim().toLowerCase()
  // A single failed target can mark the whole operation or instance as failed.
  if (runtimeState) {
    if (executionTone(runtimeState) === 'danger') return runtimeState
  } else {
    for (const state of [status.last_apply_status, status.operation_status, currentState]) {
      const value = String(state || '').trim().toLowerCase()
      if (executionTone(value) === 'danger') return value
    }
  }
  if (desiredRevision(status) > (Number(status.current_revision) || 0)) return 'unsynced'
  return runtimeState || currentState
}

export function isFailureState(value) {
  return ['failed', 'degraded', 'crashed'].includes(value) || /(?:fail|error|crash)/.test(value)
}

export function executionTone(value) {
  if (value === 'offline' || isFailureState(value)) return 'danger'
  if (['active', 'ready', 'applied'].includes(value)) return 'success'
  return 'warning'
}

export function desiredRevision(status) {
  return Math.max(Number(status.desired_revision) || 0, Number(status.target_revision) || 0)
}
