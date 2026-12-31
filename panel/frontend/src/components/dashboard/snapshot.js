// A failed poll can retain a usable snapshot. Access loss and removal
// are different: previous names, checks and traffic must disappear.
export function readableSnapshot(query) {
  const error = query.error?.value
  const status = error?.status ?? error?.response?.status
  return [401, 403, 404].includes(status) ? null : query.data.value
}

// Keep the date when a cached snapshot is from a different day.
export function snapshotTime(timestamp, locale) {
  if (!timestamp) return ''
  const date = new Date(timestamp)
  const sameDay = date.toDateString() === new Date().toDateString()
  return date.toLocaleString(locale, {
    ...(sameDay ? {} : { month: 'short', day: 'numeric' }),
    hour: '2-digit', minute: '2-digit', second: '2-digit', hourCycle: 'h23'
  })
}
