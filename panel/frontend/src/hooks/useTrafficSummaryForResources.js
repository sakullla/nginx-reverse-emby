import { computed, unref } from 'vue'
import { useQuery } from '@tanstack/vue-query'
import { fetchTrafficSummary } from '../api'
import { summaryBucketForObject } from '../utils/trafficStats.js'
import { useTrafficSummaries } from './useTrafficSummaries'

/**
 * Traffic for the rows of a resource list page, without one request per node.
 *
 * - Concrete agentId: one full summary of that node, so each row gets its own
 *   bucket (for example `relay_listeners`) and the node total.
 * - All-nodes view: one batched GET /traffic-summaries for the distinct nodes
 *   of the visible rows. It carries node totals only, so `trafficFor` returns
 *   null there and rows open the per-resource trend on demand.
 */
function resourceAgentId(resource) {
  const aid = resource?.agent_id ?? resource?.entry_agent_id
  return aid != null && String(aid).trim() ? String(aid) : null
}

export function useTrafficSummaryForResources({
  agentId,
  items,
  trafficStatsEnabled,
  mapName = 'services',
  refetchInterval = 30_000,
} = {}) {
  const statsOn = computed(() => unref(trafficStatsEnabled) !== false)

  const singleAgentId = computed(() => {
    const id = unref(agentId)
    if (id == null || id === '') return null
    return String(id)
  })

  const itemAgentIds = computed(() => {
    if (singleAgentId.value) return []
    const ids = new Set()
    for (const item of unref(items) || []) {
      const aid = resourceAgentId(item)
      if (aid) ids.add(aid)
    }
    return [...ids].sort()
  })

  const singleEnabled = computed(() => Boolean(singleAgentId.value) && statsOn.value)

  const singleQuery = useQuery({
    queryKey: computed(() => ['traffic-summary', singleAgentId.value]),
    queryFn: () => {
      const id = singleAgentId.value
      if (!id) return null
      return fetchTrafficSummary(id)
    },
    enabled: () => singleEnabled.value,
    refetchInterval,
    shallow: true,
  })

  const batch = useTrafficSummaries(itemAgentIds, {
    trafficStatsEnabled: statsOn,
    enabled: computed(() => !singleAgentId.value),
    refetchInterval,
  })

  function resolveAgentId(resource) {
    if (singleAgentId.value) return singleAgentId.value
    return resourceAgentId(resource)
  }

  function trafficFor(resource) {
    if (!statsOn.value || !singleEnabled.value) return null
    return summaryBucketForObject(singleQuery.data.value, mapName, resource?.id)
  }

  function nodeTotalFor(resource) {
    if (!statsOn.value) return 0
    const aid = resolveAgentId(resource)
    if (!aid) return 0
    if (singleAgentId.value) return Number(singleQuery.data.value?.used_bytes) || 0
    return Number(batch.summaryFor(aid)?.used_bytes) || 0
  }

  const agentNodeTotal = computed(() => {
    if (!singleAgentId.value) return 0
    return Number(singleQuery.data.value?.used_bytes) || 0
  })

  return {
    trafficSummaryData: singleQuery.data,
    agentNodeTotal,
    nodeTotalFor,
    trafficFor,
  }
}
