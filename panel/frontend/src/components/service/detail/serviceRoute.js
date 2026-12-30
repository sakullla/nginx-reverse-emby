// State of every hop on the access route of a service. A hop is `ok` only when
// there is current evidence for it; configuration alone proves nothing, so a
// hop without evidence stays `unknown`.
//
//   ok        confirmed by a client check, a health report or a fresh probe
//   failed    a node, the certificate or a backend on this hop is broken
//   waiting   the change is still on its way (sync, certificate, upgrade)
//   disabled  the service is switched off
//   unknown   nothing has confirmed or refuted it yet
import { serviceBackendEntries, serviceBackendLatency, serviceCertificateDisplay, servicePathInfo, serviceRelayListenerIds } from '../list/servicePresenter.js'
import { nodeSyncState } from './serviceHealth.js'

export const ROUTE_TONES = Object.freeze({
  ok: 'success',
  failed: 'danger',
  waiting: 'info',
  disabled: 'neutral',
  unknown: 'neutral'
})

const NODE_FAULTS = { offline: 'nodeOffline', failed: 'nodeFailed', missing: 'nodeMissing' }
const NODE_WAITS = { pending: 'nodePending', blocked: 'nodeUpgrade' }

function text(value) {
  return value == null ? '' : String(value).trim()
}

// A node that is offline and needs an upgrade cannot serve either way.
function serviceNodes(service) {
  const nodes = Array.isArray(service?.nodes) ? service.nodes.filter(Boolean) : []
  return nodes.map((node) => (
    node.online === false && nodeSyncState(node) === 'blocked' ? { ...node, state: 'offline', blocked: '' } : node
  ))
}

/** The node that accepts traffic; null when the payload does not report it. */
export function routeEntryNode(service = {}) {
  const id = text(service.entry_agent_id)
  return serviceNodes(service).find((node) => text(node.agent_id) === id) || null
}

const routeMode = (service) => text(service.path?.mode || service.routing?.path_mode).toLowerCase()

/**
 * Nodes between the entry and the backend on the current route. A direct
 * route has none, although the service may still name a service node; the
 * entry being replaced counts only when it also relays the new route.
 */
export function routeRelayNodes(service = {}) {
  if (routeMode(service) === 'direct') return []
  const entry = text(service.entry_agent_id)
  const target = text(service.service_agent_id)
  const previous = text(service.cutover?.from_agent_id)
  return serviceNodes(service).filter((node) => {
    const id = text(node.agent_id)
    if (!id || id === entry) return false
    const roles = Array.isArray(node.roles) ? node.roles : []
    if (roles.includes('relay') || roles.includes('service')) return true
    // Payloads without roles, and nodes that only report a pending deletion.
    if (!roles.length) return id === target || id !== previous
    return id === target && roles.every((role) => role === 'deleting')
  })
}

/** True when traffic passes another node or a Relay before the backend. */
export function routeHasRelay(service = {}) {
  const mode = routeMode(service)
  if (mode === 'direct') return false
  const target = text(service.service_agent_id)
  return ['relay', 'custom'].includes(mode)
    || serviceRelayListenerIds(service).length > 0
    || Boolean(target && target !== text(service.entry_agent_id) && routeRelayNodes(service).length)
}

/** The node on the route that needs a look first, or null. */
export function routeProblemNode(nodes = []) {
  return nodes.find((node) => NODE_FAULTS[nodeSyncState(node)])
    || nodes.find((node) => NODE_WAITS[nodeSyncState(node)])
    || null
}

const hop = (state, reason, values = {}) => ({ state, reason, values })

function serviceHop(service) {
  if (service.status === 'deleting' || service.deletion?.pending) return hop('waiting', 'deleting')
  if (service.status === 'disabled' || service.enabled === false) return hop('disabled', 'disabled')
  return null
}

function nodeHop(nodes, table, state) {
  for (const node of nodes) {
    const reason = table[nodeSyncState(node)]
    if (reason) return hop(state, reason)
  }
  return null
}

const nodesHop = (nodes) => nodeHop(nodes, NODE_FAULTS, 'failed') || nodeHop(nodes, NODE_WAITS, 'waiting')

function clientConfirmed(service) {
  return service.client_check?.confirmed === true && service.client_check.stale !== true
}

function publicHop(service, cert, entryNodes) {
  const fault = nodeHop(entryNodes, NODE_FAULTS, 'failed')
  if (fault) return fault
  if (cert.state === 'error') return hop('failed', 'certError')
  if (cert.state === 'ready' && cert.tone === 'danger') return hop('failed', 'certExpired')
  const wait = nodeHop(entryNodes, NODE_WAITS, 'waiting')
  if (wait) return wait
  if (cert.state === 'pending') return hop('waiting', 'certPending')
  // Only a client outside the network proves that the entry is reachable.
  if (clientConfirmed(service)) return hop('ok', 'confirmed')
  return hop('unknown', service.client_check?.stale ? 'stale' : 'unverified')
}

// Periodic checks run on the entry node and use the configured route, so any
// answer proves the hop between the nodes and silence casts doubt on it. A
// one-time probe is sent by the service node itself and says nothing about it.
function relayConfirmed(service) {
  const { health } = service
  const agent = text(health?.agent_id)
  const recent = !agent || agent === text(service.entry_agent_id)
    ? (health?.targets || []).filter((target) => !target.stale && ['healthy', 'unhealthy'].includes(target.state))
    : []
  if (recent.length) return recent.some((target) => target.state === 'healthy' || target.status_code > 0)
  return clientConfirmed(service)
}

function relayHop(service, nodes) {
  const blocked = nodesHop(nodes)
  if (blocked) return blocked
  if (relayConfirmed(service)) return hop('ok', 'connected')
  return hop('unknown', servicePathInfo(service, (key) => key).determined ? 'untested' : 'undetermined')
}

function backendHop(service, nodes, entries) {
  const blocked = nodesHop(nodes)
  if (blocked) return blocked
  if (service.kind === 'port' && service.entry?.listen_mode === 'proxy') return hop('unknown', 'clientTarget')
  const count = entries.length
  if (!count) return hop('unknown', 'noBackend')
  const failed = entries.filter((entry) => entry.state === 'unhealthy').length
  if (failed) return count === 1 ? hop('failed', 'backendFailed') : hop('failed', 'backendsFailed', { failed, count })
  const open = entries.filter((entry) => entry.state !== 'healthy')
  if (!open.length) return hop('ok', 'connected')
  if (open.every((entry) => entry.timeout)) return hop('unknown', 'timeout')
  return count === 1 ? hop('unknown', 'untested') : hop('unknown', 'backendsUntested', { open: open.length, count })
}

/**
 * Hops of the current route in order, each `{ id, state, tone, label }`:
 * `public` (client → entry node), `relay` (entry → service node, only when
 * present) and `backend` (last node → backend). A confirmed `backend` hop also
 * carries `latency`, see serviceBackendLatency; every other hop has null.
 */
export function serviceRouteHops(service = {}, t) {
  const cert = serviceCertificateDisplay(service, t)
  const entryNode = routeEntryNode(service)
  const entryNodes = entryNode ? [entryNode] : []
  const relayNodes = routeRelayNodes(service)
  const hasRelay = routeHasRelay(service)
  const whole = serviceHop(service)
  const hops = [
    ['public', whole || publicHop(service, cert, entryNodes)],
    ...(hasRelay ? [['relay', whole || relayHop(service, [...entryNodes, ...relayNodes])]] : []),
    ['backend', whole || backendHop(service, hasRelay ? relayNodes : entryNodes, serviceBackendEntries(service, t))]
  ]
  return hops.map(([id, { state, reason, values }]) => ({
    id,
    state,
    reason,
    tone: ROUTE_TONES[state],
    label: t(`serviceCenter.topology.hops.${reason}`, values),
    latency: id === 'backend' && state === 'ok' ? serviceBackendLatency(service, t) : null
  }))
}

/** The entry being replaced during a cutover, or null. */
export function serviceRetiringEntry(service = {}, t) {
  const id = text(service.cutover?.from_agent_id)
  if (!id || id === text(service.entry_agent_id)) return null
  const node = serviceNodes(service).find((item) => text(item.agent_id) === id)
  const fault = node ? NODE_FAULTS[nodeSyncState(node)] : ''
  if (fault) return { id, state: 'failed', tone: ROUTE_TONES.failed, label: t(`serviceCenter.topology.hops.${fault}`) }
  const serving = service.cutover.old_entry_serving === true
  const state = serving ? 'unknown' : 'waiting'
  return { id, state, tone: ROUTE_TONES[state], label: t(serving ? 'serviceCenter.cutover.oldServing' : 'serviceCenter.cutover.oldStopping') }
}
