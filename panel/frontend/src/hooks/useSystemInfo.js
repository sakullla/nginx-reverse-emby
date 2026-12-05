import { useQuery } from '@tanstack/vue-query'
import { fetchSystemInfo } from '../api'

export const systemInfoQuery = {
  queryKey: ['system-info'],
  queryFn: fetchSystemInfo
}

export function useSystemInfo() {
  return useQuery(systemInfoQuery)
}
