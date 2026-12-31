const serviceKinds = new Set(['http_rule', 'l4_rule', 'service', 'web_service', 'port_service'])

function serviceId(id) {
  const value = Number(id)
  return Number.isSafeInteger(value) && value > 0 ? value : null
}

// Use the same service IDs as the instance editor. The first page of service
// options only supplies names. It is never the source of the impact count.
export function pluginImpact(detail, { instanceId, agentId, services = [], restricted = false } = {}) {
  if (!Array.isArray(detail?.instances)) return null
  const instances = detail.instances.filter(item => item?.id && (!instanceId || item.id === instanceId))
  if (instanceId && !instances.length) return null
  const instanceIDs = new Set(instances.map(instance => instance.id))
  const nodes = new Set()
  const related = new Map()
  const labels = new Map(services.map(service => [serviceId(service.id ?? service.service_id), service.name]))
  const policies = Array.isArray(detail.policy_services) ? detail.policy_services : null
  let partial = restricted || detail.policy_services_partial === true || (policies === null && instanceIDs.size > 0)
  function addService(rawId) {
    const id = serviceId(rawId)
    if (!id || (restricted && !labels.has(id))) {
      partial = true
      return
    }
    related.set(id, { id, name: String(labels.get(id) || '').trim() })
  }
  function addNode(value) {
    const id = String(value || '').trim()
    if (id && (!agentId || id === agentId)) nodes.add(id)
  }
  for (const instance of instances) {
    for (const id of [...(instance.targets || []), ...(instance.pending_targets || [])]) addNode(id)
    for (const binding of [...(instance.bindings || []), ...(instance.pending_bindings || [])]) {
      if (agentId && binding?.target_agent_id !== agentId) continue
      addNode(binding?.target_agent_id)
      if (serviceKinds.has(binding?.consumer?.kind)) addService(binding.consumer.id)
    }
  }
  if (agentId) addNode(agentId)
  for (const entry of detail.published_entries || []) {
    if (agentId && entry.agent_id !== agentId) continue
    if (restricted && (!instanceIDs.has(entry.instance_id) || !nodes.has(entry.agent_id))) continue
    if (instanceId && entry.instance_id !== instanceId) {
      // A published endpoint without an instance ID cannot be attributed to
      // one of several instances just because they share a target node.
      if (!entry.instance_id && nodes.has(entry.agent_id) && !related.has(serviceId(entry.service_id ?? entry.rule_id))) {
        partial = true
      }
      continue
    }
    addNode(entry.agent_id)
    addService(entry.service_id ?? entry.rule_id)
  }
  // The control plane verifies access to both the service and its entry
  // node. A WAF policy on a normal website has no instance binding. During
  // cutover the same site can appear on both the new and the old node.
  for (const policy of policies || []) {
    if (!instanceIDs.has(policy?.instance_id)) continue
    if (agentId && policy.agent_id !== agentId) continue
    const id = serviceId(policy.service_id)
    if (!id || !policy.agent_id) {
      partial = true
      continue
    }
    addNode(policy.agent_id)
    related.set(id, { id, name: String(policy.name || related.get(id)?.name || '').trim() })
  }
  return {
    instances: Array.from(instanceIDs),
    nodes: Array.from(nodes),
    services: Array.from(related.values()),
    partial
  }
}
