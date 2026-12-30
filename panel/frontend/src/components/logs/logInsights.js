// A long TCP or UDP session is not a slow HTTP response. Missing durations
// stay out of the sample, while an explicitly measured zero is valid.
function isHttpRequest(entry) {
  const protocol = String(entry?.protocol || '').trim().toLowerCase()
  return protocol ? ['http', 'https'].includes(protocol) : Boolean(entry?.method || Number(entry?.status))
}

export function httpDuration(entry) {
  return isHttpRequest(entry) ? measuredDuration(entry) : null
}

function measuredDuration(entry) {
  const raw = entry?.duration_ms
  if (raw == null || raw === '') return null
  const ms = Number(raw)
  return Number.isFinite(ms) && ms >= 0 ? ms : null
}

export function isSlowRequest(entry) {
  return httpDuration(entry) >= 1000
}

export function accessSample(entries) {
  const statuses = { '2xx': 0, '3xx': 0, '4xx': 0, '5xx': 0 }
  const durations = []
  let slow = 0
  let http = 0
  for (const entry of entries) {
    if (!isHttpRequest(entry)) continue
    http++
    const status = Math.floor(Number(entry?.status) / 100) + 'xx'
    if (Object.hasOwn(statuses, status)) statuses[status]++
    const ms = measuredDuration(entry)
    if (ms == null) continue
    durations.push(ms)
    if (ms >= 1000) slow++
  }
  durations.sort((a, b) => a - b)
  const measured = durations.length
  return {
    statuses,
    http,
    measured,
    slow,
    max: durations.at(-1) ?? null,
    p95: measured < 20 ? null : durations[Math.ceil(measured * 0.95) - 1]
  }
}

export function orderByResponseTime(entries) {
  return [...entries].sort((a, b) => (httpDuration(b) ?? -1) - (httpDuration(a) ?? -1))
}

export function logDuration(ms) {
  if (ms == null || ms === '' || !Number.isFinite(Number(ms)) || Number(ms) < 0) return '—'
  if (ms < 10000) return ms + ' ms'
  if (ms < 60000) return +(ms / 1000).toFixed(1) + ' s'
  const seconds = Math.floor(ms / 1000)
  const minutes = Math.floor(seconds / 60)
  const hours = Math.floor(minutes / 60)
  return hours ? hours + 'h ' + minutes % 60 + 'm' : minutes + 'm ' + seconds % 60 + 's'
}

export function countBy(entries, field) {
  const counts = new Map()
  for (const entry of entries) {
    const key = String(entry?.[field] || '').trim().toLowerCase()
    if (key) counts.set(key, (counts.get(key) || 0) + 1)
  }
  return counts
}
