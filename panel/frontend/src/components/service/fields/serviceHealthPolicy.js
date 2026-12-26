export function canMonitor(draft) {
  return draft.kind === 'web'
    ? draft.web_backend_mode === 'url'
    : ['tcp', 'tcp_udp'].includes(draft.protocol) && draft.listen_mode !== 'proxy' &&
      (!draft.port_range_enabled || draft.backend_port_mode !== 'offset')
}

export const HEALTH_POLICY_LIMITS = Object.freeze({
  interval_seconds: 86400,
  timeout_seconds: 300,
  failures: 100,
  recoveries: 100
})

export function healthPolicyIssue(draft, t) {
  const policy = draft.health_check
  if (!policy) return null
  const problem = (field, key, params) => ({ field, message: t('serviceFields.healthPolicy.' + key, params) })
  if (!canMonitor(draft)) return problem('enabled', 'disableUnsupported')

  const inRange = (value, min, max) => Number.isInteger(Number(value)) && Number(value) >= min && Number(value) <= max
  for (const [key, max] of Object.entries(HEALTH_POLICY_LIMITS)) {
    if (!inRange(policy[key], 1, max)) return problem(key, 'wholeNumber', { min: 1, max })
  }
  if (Number(policy.timeout_seconds) > Number(policy.interval_seconds)) {
    return problem('timeout_seconds', 'exceedsInterval', { interval: policy.interval_seconds })
  }
  if (draft.kind === 'web') {
    if (policy.path && (!/^\/(?!\/)/.test(policy.path) || /[?#\\\s]/.test(policy.path))) {
      return problem('path', 'invalidPath')
    }
    const status = policy.expected_status
    if (status !== '' && status != null && !inRange(status, 100, 599)) {
      return problem('expected_status', 'invalidStatus')
    }
  }
  if (policy.isolate && fixedTargets(draft) < 2) return problem('isolate', 'missingTargets')
  return null
}

export function fixedTargets(draft) {
  return draft.kind === 'web'
    ? draft.web_backends.filter(t => t.url?.trim()).length
    : draft.port_backends.filter(t => t.host?.trim() && Number(t.port) > 0).length
}
