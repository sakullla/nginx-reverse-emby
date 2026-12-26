import { useQuery, keepPreviousData } from '@tanstack/vue-query'
import { computed, unref } from 'vue'
import { fetchTrafficAggregate } from '../api'

export function useTrafficAggregate(agentId, enabled = true, granularity = 'day') {
  return useQuery({
    queryKey: computed(() => ['traffic-aggregate', unref(agentId) || null, unref(granularity)]),
    queryFn: ({ queryKey: [, node, period] }) => fetchTrafficAggregate(node, period),
    enabled: computed(() => Boolean(unref(enabled))),
    refetchInterval: 30_000,
    placeholderData: keepPreviousData
  })
}
