// Small, shared queries behind the overview and the help drawer's onboarding
// progress. They replace loading every node and every service: node counts
// come from one paged /agents request (its counts ignore the status filter),
// and the onboarding checks look at one short /services page.
import * as api from '../../api'
import { buildAgentListParams } from '../../api/listContracts.js'
import { SERVICES_QUERY_KEY } from '../../hooks/useServices'

/** Attention nodes shown on the overview before "N more". */
export const ATTENTION_NODES_PAGE_SIZE = 6
/** Services looked at for the onboarding "access confirmed" step. */
export const ONBOARDING_SERVICES_SAMPLE = 20

/**
 * One GET /agents page in paged mode, cached under the same key as
 * useAgentsPage so pages share it.
 */
export function agentsPageQueryOptions(params = {}) {
  const query = buildAgentListParams(params)
  return {
    queryKey: ['agents', 'page', query],
    queryFn: () => api.fetchAgentsPage({ ...query, pageSize: query.page_size }),
    shallow: true
  }
}

/** Offline nodes (first page) plus the fleet counts of every status. */
export function fleetCountsQueryOptions() {
  return agentsPageQueryOptions({ page: 1, pageSize: ATTENTION_NODES_PAGE_SIZE, status: 'offline' })
}

/** First services page used by the onboarding checks. */
export function onboardingServicesQueryOptions() {
  return {
    queryKey: [SERVICES_QUERY_KEY, 'onboarding-sample'],
    queryFn: () => api.fetchServicesPage({ page: 1, pageSize: ONBOARDING_SERVICES_SAMPLE }),
    shallow: true
  }
}

export function serviceAccessConfirmed(service) {
  return service?.client_check?.confirmed === true ||
    service?.state?.client_check?.confirmed === true ||
    (Array.isArray(service?.checks) && service.checks.some((check) => check?.kind === 'client_check' && check?.status === 'ok'))
}
