import { useQuery } from '@tanstack/vue-query'
import { fetchDashboardAttention } from '../api'

export function useAttention(enabled = true) {
  return useQuery({
    queryKey: ['dashboard-attention'],
    queryFn: async () => {
      const data = await fetchDashboardAttention()
      // Treat an unsuccessful envelope like a network failure so a failed
      // refresh cannot replace the last successful snapshot with an empty one.
      if (!data?.ok || !Number.isInteger(data.services?.total)) throw new Error('Dashboard summary unavailable')
      return data
    },
    enabled,
    refetchInterval: 30_000,
    refetchOnMount: 'always',
    shallow: true
  })
}
