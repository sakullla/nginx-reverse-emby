import { computed } from 'vue'

/**
 * Test stand-in for components/certs/useInfraNodeScope.js over a plain
 * agent list (the real composable asks /agents/options for the chosen node
 * and the node total). `getAgents` returns the current test agents.
 *
 *   vi.mock('../components/certs/useInfraNodeScope.js', async () => {
 *     const { createInfraNodeScopeStub } = await import('../test/infraNodeScopeStub.js')
 *     return { useInfraNodeScope: createInfraNodeScopeStub(() => agentsData) }
 *   })
 */
export function createInfraNodeScopeStub(getAgents) {
  return ({ route, selectedAgentId } = {}) => {
    const agents = () => getAgents() || []
    const agentFilter = computed(() => {
      const raw = String(route?.query?.agentId || selectedAgentId?.value || '').trim()
      return !raw || raw === '__all__' ? '__all__' : raw
    })
    const agentId = computed(() => (agentFilter.value === '__all__' ? null : agentFilter.value))
    const agentById = (id) => agents().find((agent) => String(agent.id) === String(id)) || null
    return {
      agentFilter,
      agentId,
      hasNodes: computed(() => agents().length > 0),
      nodeTotal: computed(() => agents().length),
      canFilterByNode: computed(() => agents().length !== 1),
      scopeValue: computed(() => (agents().length !== 1 && agentId.value) || ''),
      selectedAgent: computed(() => (agentId.value ? (agentById(agentId.value) || { id: agentId.value }) : null)),
      agentById,
      resolveCreateOwner: () => {
        if (agentId.value) return { agentId: agentId.value, needsSelection: false }
        if (agents().length === 1) return { agentId: String(agents()[0].id), needsSelection: false }
        return { agentId: null, needsSelection: agents().length > 0 }
      }
    }
  }
}
