// @deprecated Rule-era hooks. L4 rules are port services now; use
// useServices/useService (hooks/useServices.js). Only read projections over
// /services remain for AgentDetailPage (F5) and the L4RulesPage/L4RuleForm
// files F3b deletes. The rule mutation hooks were removed with the rule API.
import { useQuery } from '@tanstack/vue-query'
import { unref } from 'vue'
import * as api from '../api'
import { useResourceListQuery } from './useResourceListQuery'
export { useDiagnoseL4Rule } from './useDiagnostics'

/** @deprecated Port services whose entry is on agentId, as L4 rules. Use useServices({ kind: 'port', agentId }). */
export function useL4Rules(agentId) {
  return useQuery({
    queryKey: ['services', 'legacy-l4-rules', agentId],
    queryFn: () => {
      const id = unref(agentId)
      if (!id) return []
      return api.fetchL4Rules(id)
    }
  })
}

/** @deprecated Paged port services as L4 rules. Use useServices({ kind: 'port' }). */
export function useL4RulesList(options = {}) {
  return useResourceListQuery({
    resourceKey: 'services-legacy-l4-rules',
    agentFilter: options.agentFilter,
    page: options.page,
    pageSize: options.pageSize,
    q: options.q,
    enabledFilter: options.enabledFilter,
    status: options.status,
    filters: options.filters,
    enabled: options.enabled,
    fetcher: (params) => api.fetchL4RulesPage(params)
  })
}
