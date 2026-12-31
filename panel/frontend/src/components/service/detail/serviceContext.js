// Only carry known time fields across service, notification, log and
// certificate links. Never forward the parent route's arbitrary query values.
function iso(value) {
  if (typeof value !== 'string' || !/^\d{4}-\d{2}-\d{2}T/.test(value)) return ''
  const time = Date.parse(value)
  return Number.isFinite(time) ? new Date(time).toISOString() : ''
}

export function serviceTimeContext(query = {}) {
  const alert = iso(query?.alert_at)
  const since = iso(query?.since)
  const until = iso(query?.until)
  const result = alert ? { alert_at: alert } : {}
  if (query?.alert_scope === 'service' && (alert || (since && until && since < until))) {
    result.alert_scope = 'service'
  }
  if (since && until && since < until) return { ...result, since, until }
  if (alert) {
    const at = Date.parse(alert)
    const span = 15 * 60 * 1000
    return { ...result, since: new Date(at - span).toISOString(), until: new Date(at + span).toISOString() }
  }
  return result
}

export function serviceDetailLocation(id, tab, check) {
  const location = { name: 'service-detail', params: { id: String(id) } }
  if (tab) location.query = { tab }
  if (tab === 'diagnostics' && check === 'client') location.query.check = check
  return location
}

export function deliveryServiceLink(id, delivery) {
  const path = '/services/' + encodeURIComponent(id)
  const context = serviceTimeContext({ alert_at: delivery?.fired_at || delivery?.occurred_at || delivery?.first_seen_at })
  if (!context.alert_at) return path
  return path + '?' + new URLSearchParams({ tab: 'diagnostics', ...context }).toString()
}

export function localLogTime(value) {
  const instant = iso(value)
  if (!instant) return ''
  const date = new Date(instant)
  return new Date(date.getTime() - date.getTimezoneOffset() * 60000).toISOString().slice(0, 19)
}
