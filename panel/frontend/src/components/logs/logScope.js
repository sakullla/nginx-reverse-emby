import { serviceTimeContext } from '../service/detail/serviceContext.js'

const pad = value => String(value).padStart(2, '0')

function utcOffset(date) {
  const minutes = -date.getTimezoneOffset()
  if (!minutes) return 'UTC'
  const absolute = Math.abs(minutes)
  const remainder = absolute % 60
  return 'UTC' + (minutes > 0 ? '+' : '−') + Math.floor(absolute / 60) + (remainder ? ':' + pad(remainder) : '')
}

function clock(date) {
  const seconds = date.getSeconds()
  const milliseconds = date.getMilliseconds()
  return pad(date.getHours()) + ':' + pad(date.getMinutes()) +
    (seconds || milliseconds ? ':' + pad(seconds) : '') +
    (milliseconds ? '.' + String(milliseconds).padStart(3, '0') : '')
}

// The table and the date controls both use local time. Display both offsets
// when crossing a daylight saving change, including repeated wall times.
export function formatLogWindow(window, locale) {
  const start = new Date(window?.since)
  const end = new Date(window?.until)
  if (!Number.isFinite(start.getTime()) || !Number.isFinite(end.getTime())) return ''
  const sameDay = start.toDateString() === end.toDateString()
  const sameZone = start.getTimezoneOffset() === end.getTimezoneOffset()
  const format = new Intl.DateTimeFormat(locale, { year: 'numeric', month: 'short', day: 'numeric' })
  return format.format(start) + '  ' + clock(start) + (sameZone ? '' : ' ' + utcOffset(start)) +
    ' – ' + (sameDay ? '' : format.format(end) + '  ') + clock(end) + '  ·  ' + utcOffset(end)
}

export function logNodeId(value) {
  return typeof value === 'string' && /^[\p{L}\p{N}_.&:-]{1,190}$/u.test(value) &&
    value !== '.' && value !== '..' ? value : ''
}

export function parseLogLink(query = {}) {
  const { agent_id, service_id, since, until, alert_at, alert_scope } = query
  const validAgent = logNodeId(agent_id)
  const validService = typeof service_id === 'string' && /^[1-9]\d*$/.test(service_id) &&
    Number.isSafeInteger(Number(service_id))
  const bounds = serviceTimeContext({ since, until })
  const alert = serviceTimeContext({ alert_at })
  // Invalid explicit bounds must not broaden a linked query to all time.
  const invalidTime = (since !== undefined || until !== undefined)
    ? !bounds.since || bounds.since === bounds.until
    : alert_at !== undefined && !alert.alert_at
  const scoped = alert_scope === 'service'
  const badScope = alert_scope !== undefined && (!scoped || !validService || agent_id !== undefined)
  const error = badScope || (service_id !== undefined && !validService) ? 'logs.missingService'
    : agent_id !== undefined && !validAgent ? 'logs.missingNode'
    : invalidTime || (scoped && !bounds.since && !alert.since) ? 'logs.invalidWindow' : ''
  return {
    needsNode: scoped,
    agentId: validAgent ? agent_id : '',
    serviceId: validService ? service_id : '',
    window: { ...alert, ...bounds },
    error,
    // Retain the original timestamp encoding across tab changes. Rewriting
    // it would remount the page and discard its in-memory filters.
    query: {
      ...(scoped ? { alert_scope } : {}),
      ...(validAgent ? { agent_id } : {}),
      ...(validService ? { service_id } : {}),
      ...(bounds.since ? { since, until } : {}),
      ...(alert.alert_at ? { alert_at } : {})
    }
  }
}

export function checkLogResponse(response, { agentId, since, until, matches }) {
  if (agentId && response?.agent_id && response.agent_id !== agentId) {
    throw Object.assign(new Error(), { code: 'wrong_log_node' })
  }
  if (response?.expired) throw Object.assign(new Error(), { code: 'logs_expired' })

  // Older agents may ignore newer query fields. Don't present a broader
  // response as evidence about a specific service, node or incident.
  const rows = response?.entries || response?.audit_events
  if (!Array.isArray(rows) || (!matches && !since && !until)) return
  const start = Date.parse(since)
  const end = Date.parse(until)
  if (rows.some(row => {
    if (matches && !matches(row)) return true
    if (!since && !until) return false
    const at = Date.parse(row?.timestamp || row?.created_at)
    return !Number.isFinite(at) || at < start || at > end
  })) throw Object.assign(new Error(), { code: 'wrong_log_scope' })
}

// A refresh timeout leaves the previous sample useful. A revoked permission,
// deleted object, wrong node or expired window invalidates that sample.
export function queryFailure(error, t, fallback) {
  const status = error?.response?.status ?? error?.status
  const code = error?.response?.data?.code || error?.code
  if (status === 401 || status === 403 || error?.forbidden) return { discard: true, message: t('logs.permissionDenied') }
  if (status === 410 || code === 'logs_expired' || code === 'log_expired') return { discard: true, message: t('logs.expired') }
  if (status === 404) return { discard: true, message: t('logs.targetUnavailable') }
  if (code === 'wrong_log_scope') return { discard: true, message: t('logs.wrongScope') }
  if (code === 'wrong_log_node') return { discard: true, message: t('logs.wrongNode') }
  return { message: error?.serverMessage || error?.response?.data?.message || error?.message || t(fallback) }
}

// Never derive the selected backend from configuration or from an error
// string. The log's upstream may be an origin URL containing credentials.
export function upstreamAddress(entry, withProtocol = false) {
  const value = String(entry?.upstream || '').trim()
  if (!value) return ''
  try {
    const hasScheme = value.includes('://')
    const url = new URL(hasScheme ? value : 'http://' + value)
    if (!url.host) return ''
    return withProtocol && hasScheme ? url.protocol + '//' + url.host : url.host
  } catch {
    return ''
  }
}
