// @deprecated Rule-era hooks. HTTP rules are web services now; use
// useServices/useService (hooks/useServices.js). Only read projections over
// /services remain so the pages that still render HTTP rules keep working:
// AgentDetailPage (F5) and the RulesPage/RuleForm files F3b deletes.
// The rule mutation hooks were removed together with the rule API.
import { useQuery } from '@tanstack/vue-query'
import { unref } from 'vue'
import * as api from '../api'
import { useResourceListQuery } from './useResourceListQuery'
import { formatServiceMutationError } from './useServices.js'
export { useDiagnoseRule } from './useDiagnostics'

/** @deprecated Web services whose entry is on agentId, as HTTP rules. Use useServices({ kind: 'web', agentId }). */
export function useRules(agentId) {
  return useQuery({
    queryKey: ['services', 'legacy-http-rules', agentId],
    queryFn: () => {
      const id = unref(agentId)
      if (!id) return []
      return api.fetchRules(id)
    }
  })
}

/** @deprecated Paged web services as HTTP rules. Use useServices({ kind: 'web' }). */
export function useRulesList(options = {}) {
  return useResourceListQuery({
    resourceKey: 'services-legacy-http-rules',
    agentFilter: options.agentFilter,
    page: options.page,
    pageSize: options.pageSize,
    q: options.q,
    enabledFilter: options.enabledFilter,
    status: options.status,
    filters: options.filters,
    enabled: options.enabled,
    fetcher: (params) => api.fetchHttpRulesPage(params)
  })
}

/** @deprecated Use formatServiceMutationError from hooks/useServices.js. */
export const formatRuleMutationError = formatServiceMutationError
