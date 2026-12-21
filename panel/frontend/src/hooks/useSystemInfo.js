import { inject } from 'vue'
import { useQuery } from '@tanstack/vue-query'
import * as panelApi from '../api'

export const systemInfoQuery = {
  queryKey: ['system-info'],
  queryFn: () => {
    if (typeof panelApi.fetchSystemInfo !== 'function') return Promise.resolve(null)
    return panelApi.fetchSystemInfo()
  }
}

export function useSystemInfo() {
  return useQuery(systemInfoQuery)
}

/**
 * Reactive system-info subscription that degrades gracefully when a component
 * is mounted outside VueQueryPlugin (e.g. isolated unit tests).
 */
export function useOptionalSystemInfo() {
  const client = inject('VUE_QUERY_CLIENT', null)
  if (!client || typeof client.defaultQueryOptions !== 'function') {
    return {
      data: { value: client?.getQueryData?.(['system-info']) ?? null }
    }
  }
  return useQuery(systemInfoQuery)
}
