import { computed, unref } from 'vue'
import { useQuery } from '@tanstack/vue-query'
import * as api from '../../api'
import { useAuthState } from '../../context/useAuthState'

export const AGENT_DETAIL_REFETCH_MS = 10_000

export function agentDetailQueryKey(agentId) {
  return ['agents', 'detail', String(agentId || '')]
}

/**
 * One node (GET /agents/{id}), polled every 10s while mounted. A 404 resolves
 * to null (node not found) instead of an error. Shares the
 * ['agents', 'detail', id] key with the operations tray, and agent mutations
 * invalidate it through the ['agents'] prefix.
 */
export function useAgentDetail(agentIdRef) {
  const { hasToken } = useAuthState()
  const agentId = computed(() => String(unref(agentIdRef) || '').trim())
  return useQuery({
    queryKey: computed(() => agentDetailQueryKey(agentId.value)),
    queryFn: async () => {
      try {
        return (await api.fetchAgent(agentId.value)) || null
      } catch (err) {
        if (err?.status === 404) return null
        throw err
      }
    },
    refetchInterval: () => (hasToken.value ? AGENT_DETAIL_REFETCH_MS : false),
    enabled: computed(() => Boolean(hasToken.value && agentId.value)),
    shallow: true
  })
}
