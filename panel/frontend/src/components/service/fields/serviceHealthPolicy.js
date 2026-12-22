export function canMonitor(draft) {
  return draft.kind === 'web'
    ? draft.web_backend_mode === 'url'
    : ['tcp', 'tcp_udp'].includes(draft.protocol) && draft.listen_mode !== 'proxy' &&
      (!draft.port_range_enabled || draft.backend_port_mode !== 'offset')
}

export function healthPolicyError(draft, en) {
  const p = draft.health_check
  if (!p) return ''
  if (!canMonitor(draft)) return en ? 'Disable monitoring for this target type.' : '当前目标不支持周期检查，请关闭后再保存。'
  const range = (v, lo, hi) => Number.isInteger(Number(v)) && Number(v) >= lo && Number(v) <= hi
  if (!range(p.interval_seconds, 1, 86400) || !range(p.timeout_seconds, 1, Math.min(300, p.interval_seconds)) ||
    !range(p.failures, 1, 100) || !range(p.recoveries, 1, 100)) {
    return en ? 'Use whole numbers within the limits. Timeout cannot exceed the interval.' : '请输入范围内的整数，超时不能超过检查间隔。'
  }
  if (draft.kind === 'web') {
    if (p.path && (!/^\/(?!\/)/.test(p.path) || /[?#\\\s]/.test(p.path))) return en ? 'Use a relative path such as /health without a query.' : '请输入不带查询参数的相对路径，例如 /health。'
    if (p.expected_status && !range(p.expected_status, 100, 599)) return en ? 'Enter a status from 100 to 599 or leave blank.' : '预期状态可留空，或填写 100 至 599。'
  }
  if (p.isolate && fixedTargets(draft) < 2) return en ? 'Isolation requires at least two fixed targets.' : '隔离至少需要两个固定目标。'
  return ''
}

export function fixedTargets(draft) {
  return draft.kind === 'web'
    ? draft.web_backends.filter(t => t.url?.trim()).length
    : draft.port_backends.filter(t => t.host?.trim() && Number(t.port) > 0).length
}
