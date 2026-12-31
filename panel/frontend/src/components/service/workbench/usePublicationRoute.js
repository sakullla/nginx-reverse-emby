import { computed } from 'vue'
import { useRelayListenerOptionsByIds } from '../../../hooks/useRelayListenerOptions'

// A custom path can have several listeners at its last hop. They are
// alternatives, not successive hops. Reuse the picker's single batch lookup.
export function usePublicationRoute(draft, agents, currentPath) {
  const lastListeners = computed(() => draft.path_mode === 'custom' ? draft.relay_layers?.at(-1) || [] : [])
  const lookup = useRelayListenerOptionsByIds(lastListeners)
  const agentName = id => {
    const name = agents.value.find(agent => agent.id === id)?.name || id
    return agents.value.some(agent => agent.id !== id && agent.name === name) ? `${name} (${id})` : name
  }
  return computed(() => {
    const entry = draft.entry_agent_id
    let viaRelay = false
    let nodes = []
    if (draft.path_mode === 'custom') {
      viaRelay = true
      const rows = new Map((lookup.data.value?.items || []).map(row => [String(row.id), row]))
      const listeners = lastListeners.value.map(id => rows.get(String(id)))
      if (listeners.length && listeners.every(item => item?.agent_id) && draft.relay_layers.every(layer => layer.length)) {
        const owners = new Map(listeners.map(item => [item.agent_id, item.agent_name || agentName(item.agent_id)]))
        nodes = [...owners].map(([id, name]) => ({
          id,
          name: owners.size > 1 && name !== id && !name.endsWith(`(${id})`) ? `${name} (${id})` : name
        }))
      }
    } else {
      // Older auto paths can use an entirely different node. A saved path
      // only describes that configuration, never an edited route.
      const service = draft.service_agent_id || entry
      const auto = draft.path_mode === 'auto' && service !== entry
      const mode = auto ? currentPath.value?.mode : draft.path_mode
      viaRelay = mode === 'relay'
      const id = viaRelay ? service : (!auto || mode === 'direct' ? entry : '')
      if (id) nodes = [{ id, name: agentName(id) }]
    }
    return { entry: agentName(entry), nodes, viaRelay, label: nodes.map(node => node.name).join(' / ') }
  })
}
