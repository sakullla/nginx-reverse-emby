import { logNodeId } from '../logs/logScope.js'
import { serviceTimeContext } from '../service/detail/serviceContext.js'

// Only identifiers taken from the corresponding object and validated instants
// belong in navigation. Delivery titles, summaries and errors can hold secrets.
function positiveId(raw) {
  const value = String(raw ?? '')
  return /^[1-9]\d*$/.test(value) && Number.isSafeInteger(Number(value)) ? value : ''
}

// created_at belongs to the delivery attempt. Older histories cannot tell
// us when the alert happened, even if we know when it was sent.
export function incidentTimestamp(item) {
  const value = item?.fired_at || item?.occurred_at || item?.first_seen_at
  return serviceTimeContext({ alert_at: value }).alert_at || ''
}

export function incidentWindow(item, explicit = {}) {
  const source = item?.since && item?.until ? item : explicit
  const { since, until } = serviceTimeContext({ since: source.since, until: source.until })
  return serviceTimeContext({ since, until, alert_at: incidentTimestamp(item) })
}

function isNodeEvent(item) {
  return /^(node|traffic)\./.test(item?.event_type)
}

function nodeTarget(item) {
  return isNodeEvent(item) ? logNodeId(item.target_id) : ''
}

// A backend event is measured by the entry at that instant. Its service
// reference describes the current route, which may have changed since.
export function incidentBackendNode(item) {
  if (!['service.backend_unhealthy', 'service.backend_recovered'].includes(item?.event_type)) return null
  return logNodeId(item.agent_id)
}

function selectedNode(item, service) {
  const source = incidentBackendNode(item)
  if (source !== null) return source ? { agent_id: source } : { alert_scope: 'service' }
  const id = isNodeEvent(item) ? nodeTarget(item) : logNodeId(service?.entry_agent_id)
  return id ? { agent_id: id } : {}
}

export function incidentServiceLink(service, item, explicit) {
  const id = positiveId(service?.id)
  if (!id) return ''
  const path = '/services/' + id
  const window = incidentWindow(item, explicit)
  if (!window.since) return path
  return path + '?' + new URLSearchParams({ tab: 'diagnostics', ...selectedNode(item, service), ...window })
}

export function incidentLogLink(item, service, explicit) {
  const { since, until } = incidentWindow(item, explicit)
  const id = positiveId(service?.id)
  if (!since || !until || (service && !id)) return ''
  if ((!id || isNodeEvent(item)) && !nodeTarget(item)) return ''
  return '/logs?' + new URLSearchParams({
    tab: id ? 'access' : 'runtime',
    ...(id ? { service_id: id } : {}),
    ...selectedNode(item, service),
    since,
    until
  })
}

export function incidentCertificateLink(item, explicit) {
  const id = positiveId(item?.target_id)
  if (!id || !item.event_type?.startsWith('cert.')) return ''
  const refs = item.affected_services
  const serviceId = refs?.length === 1 && positiveId(refs[0]?.id)
  return '/certs?' + new URLSearchParams({
    search: '#id=' + id,
    ...(serviceId ? { service_id: serviceId } : {}),
    ...incidentWindow(item, explicit)
  })
}
