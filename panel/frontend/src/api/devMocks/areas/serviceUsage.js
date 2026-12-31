import { listMockServiceViews } from './services.js'
import { mockRelayListenerById } from './relay.js'

// Aggregate the same DEV services that the exact list queries return. A
// service with several roles or multiple hops on a node still counts once.
export function withServiceUsage(items, kind) {
  const counts = new Map(items.map(item => [String(item.id), 0]))
  if (!counts.size) return []
  const owners = new Map()
  for (const service of listMockServiceViews()) {
    const routing = service.routing || {}
    const relays = routing.relay_layers?.flat() || []
    if (kind === 'relay' && routing.managed_listener_id) owners.set(String(routing.managed_listener_id), service)
    const ids = kind === 'agent'
      ? [service.entry_agent_id, service.service_agent_id,
          ...service.nodes.map(node => node.agent_id),
          ...relays.map(id => mockRelayListenerById(id)?.agent_id)]
      : kind === 'relay' ? [...relays, routing.managed_listener_id] : [service.egress_profile_id]
    for (const id of new Set(ids.filter(Boolean).map(String))) {
      if (counts.has(id)) counts.set(id, counts.get(id) + 1)
    }
  }
  return items.map(item => {
    const owner = owners.get(String(item.id))
    const managed = owner && item.managed_by_service == null && !item.managed_by_service_id
      ? { managed_by_service: true, managed_by_service_id: owner.id, managed_by_service_name: owner.name } : {}
    return { ...item, ...managed, related_services_count: counts.get(String(item.id)) }
  })
}
