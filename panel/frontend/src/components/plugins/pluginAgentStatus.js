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
  const current = String(agent?.status || '').trim().toLowerCase()
  const agentState = current || String(status.connection_status || '').trim().toLowerCase()
  if (status.available === false || ['offline', 'unreachable', 'disconnected'].includes(agentState)) return 'offline'
  const runtimeState = String(status.runtime_state || '').trim().toLowerCase()
  const currentState = String(status.current_state || '').trim().toLowerCase()
  // A single failed target can mark the whole operation or instance as failed.
  if (runtimeState) {
    if (isExecutionIssue(runtimeState)) return runtimeState
  } else {
    for (const state of [status.last_apply_status, status.operation_status, currentState]) {
      const value = String(state || '').trim().toLowerCase()
      if (isExecutionIssue(value)) return value
    }
  }
  if (agentState === 'unknown') return 'pending'
  if (desiredRevision(status) > (Number(status.current_revision) || 0)) return 'unsynced'
  return runtimeState || currentState
}

export function isFailureState(value) {
  return ['failed', 'degraded', 'crashed'].includes(value) || /(?:fail|error|crash)/.test(value)
}

export function isExecutionIssue(value) {
  return value === 'offline' || isFailureState(value)
}

const READY_STATES = new Set(['active', 'ready', 'applied'])
// An empty state means that the node has not reported yet.
const IN_PROGRESS_STATES = new Set(['', 'pending', 'preparing', 'starting', 'running', 'applying', 'draining'])

/** List group of a target: issue, ready or waiting. Colours come from executionTone. */
export function executionGroup(value) {
  if (isExecutionIssue(value)) return 'issue'
  return READY_STATES.has(value) ? 'ready' : 'waiting'
}

export function executionTone(value) {
  if (value === 'degraded' || value === 'unsynced') return 'warning'
  if (isExecutionIssue(value)) return 'danger'
  if (READY_STATES.has(value)) return 'success'
  return IN_PROGRESS_STATES.has(value) ? 'info' : 'neutral'
}

// A single node may host several instances. Every reported execution must
// be ready before that node can count as ready, including a pending target
// that supersedes an older successful report for the same instance.
export function countPluginNodes(statuses = [], agents = new Map()) {
  const nodes = new Map()
  const issues = []
  for (const status of uniqueAgentStatuses(statuses)) {
    const id = String(status?.agent_id || '').trim()
    const group = executionGroup(executionState(status, agents.get(id)))
    if (group === 'issue') issues.push(status)
    if (!id) continue
    const previous = nodes.get(id)
    if (!previous || group === 'issue' || (group === 'waiting' && previous === 'ready')) nodes.set(id, group)
  }
  const counts = { issue: 0, ready: 0, waiting: 0 }
  for (const group of nodes.values()) counts[group]++
  return { total: nodes.size, abnormal: counts.issue, ready: counts.ready, waiting: counts.waiting, issues }
}

/**
 * The unfinished change of a plugin: 'upgrading', 'pending' or ''. A plugin
 * that is only being switched off already counts as disabled.
 */
export function pluginChange({ lifecycle, desiredLifecycle, pendingKind, pendingOperationId }) {
  if (lifecycle === 'upgrading' || (pendingOperationId && pendingKind === 'upgrade')) return 'upgrading'
  if (pendingOperationId) return 'pending'
  return desiredLifecycle !== 'disabled' && ['applying', 'rolling_back'].includes(lifecycle) ? 'pending' : ''
}

/**
 * The state that overrides the deployment step in both the plugin list and the
 * detail page: 'abnormal' = no node works, 'degraded' = it still works on some
 * nodes, 'disabled', or '' when there is nothing to report. A change in
 * progress comes first, see pluginChange.
 */
export function pluginCondition({ lifecycle, desiredLifecycle, nodes = 0, abnormalNodes = 0 }) {
  if (lifecycle === 'failed' || lifecycle === 'crashed') return 'abnormal'
  if (lifecycle === 'degraded') return 'degraded'
  if (lifecycle === 'disabled' || desiredLifecycle === 'disabled') return 'disabled'
  if (abnormalNodes <= 0) return ''
  return abnormalNodes < nodes ? 'degraded' : 'abnormal'
}

export function desiredRevision(status) {
  return Math.max(Number(status.desired_revision) || 0, Number(status.target_revision) || 0)
}
