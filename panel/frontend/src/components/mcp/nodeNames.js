// The options API normalizes a missing name to the ID. Prefer a real
// option name, then a name carried by a visible service's node state.
export function indexNodeNames(agents, t, services = []) {
  const names = new Map()
  function add(id, value) {
    const name = String(value || '').trim()
    if (id && name && name !== id && !names.has(id)) names.set(id, name)
  }
  for (const agent of agents) add(agent.id, agent.name)
  for (const service of services) {
    for (const node of service.nodes || []) add(node.agent_id, node.name)
    add(service.entry_agent_id, service.entry_agent_name)
    add(service.service_agent_id, service.service_agent_name)
  }
  // The embedded node can be registered with its literal default ID as
  // its name. Keep operator-specified names when present.
  const local = t('mcpCenter.scope.localNode')
  for (const agent of agents) {
    if (agent.mode === 'local') add(agent.id, local)
  }
  add('local', local)
  const counts = new Map()
  for (const name of names.values()) counts.set(name, (counts.get(name) || 0) + 1)
  for (const agent of agents) {
    const name = names.get(agent.id)
    const host = String(agent.host || agent.address || '').trim()
    if (counts.get(name) > 1 && host && host !== agent.id && host !== name) {
      names.set(agent.id, name + ' (' + host + ')')
    }
  }
  return names
}
