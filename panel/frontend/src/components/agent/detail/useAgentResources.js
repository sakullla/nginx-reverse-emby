import { computed } from 'vue'
import { useResourceResult } from '../../../context/resourceAccess.js'
import { useAllServices } from '../../../hooks/useServices'
import { useCertificates } from '../../../hooks/useCertificates'
import { useRelayListeners } from '../../../hooks/useRelayListeners'

function stateFor(query) {
  const failed = Boolean(query.isError?.value || query.denied.value)
  const fetching = Boolean(query.isFetching?.value)
  const available = Array.isArray(query.data.value) && !query.isPlaceholderData?.value
  return {
    available,
    loading: !available && !failed,
    failed,
    fetching,
    items: available ? query.data.value : []
  }
}

export function useAgentResources(agentId) {
  const queries = {
    // via_agent_id also finds service-side, relay, retiring and deleting nodes.
    services: useResourceResult(useAllServices({ viaAgentId: agentId, enabled: computed(() => Boolean(agentId.value)) })),
    certificates: useResourceResult(useCertificates(agentId)),
    listeners: useResourceResult(useRelayListeners(agentId))
  }
  const resources = computed(() => Object.fromEntries(
    Object.entries(queries).map(([key, query]) => [key, stateFor(query)])
  ))
  function retryResource(key) {
    if (!resources.value[key]?.fetching) return queries[key]?.refetch?.()
  }
  function refreshResources() {
    return Object.keys(queries).map(retryResource)
  }

  return { resources, retryResource, refreshResources }
}
