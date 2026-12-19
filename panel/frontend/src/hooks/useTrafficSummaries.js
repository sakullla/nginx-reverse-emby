import { computed, unref } from 'vue'
import { useQuery } from '@tanstack/vue-query'
import * as api from '../api'
import { useAuthState } from '../context/useAuthState'
import { normalizeIdList } from '../api/listContracts.js'

export const TRAFFIC_SUMMARIES_QUERY_KEY = 'traffic-summaries'

/**
 * Batch traffic summaries for the agents on the visible page (GET
 * /traffic-summaries, batches of ≤100 ids) instead of one traffic-summary
 * request per node. `agentIds` is a ref/getter/array; ids are de-duplicated
 * and sorted so the same page shares one cache entry. Returns the vue-query
 * result plus `summaries` (agentId → summary) and `summaryFor(agentId)`.
 */
export function useTrafficSummaries(agentIds, options = {}) {
  const { hasToken } = useAuthState()
  const ids = computed(() => {
    const raw = typeof agentIds === 'function' ? agentIds() : unref(agentIds)
    return normalizeIdList(raw).sort()
  })
  const query = useQuery({
    queryKey: computed(() => [TRAFFIC_SUMMARIES_QUERY_KEY, ids.value]),
    queryFn: () => api.fetchTrafficSummaries(ids.value),
    enabled: computed(() => Boolean(hasToken.value)
      && ids.value.length > 0
      && unref(options.trafficStatsEnabled) !== false
      && (options.enabled === undefined || Boolean(unref(options.enabled)))),
    refetchInterval: options.refetchInterval,
    placeholderData: (previous) => previous,
    shallow: true
  })
  const summaries = computed(() => query.data.value || {})
  function summaryFor(agentId) {
    const id = agentId == null ? '' : String(agentId).trim()
    return id ? summaries.value[id] || null : null
  }
  return Object.assign(query, { summaries, summaryFor })
}
