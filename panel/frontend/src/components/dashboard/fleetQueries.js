// Small, shared queries behind the overview and the help drawer's onboarding
// progress. They replace loading every node and every service: node counts
// come from one paged /agents request (its counts ignore the status filter),
// and the onboarding checks look at one short /services page.
import { getAgentSyncStatus } from '../../utils/syncStatus'
import * as api from '../../api'
import { buildAgentListParams } from '../../api/listContracts.js'
import { SERVICE_LIST_MAX_PAGE_SIZE } from '../../api/serviceModel.js'
import { SERVICES_QUERY_KEY } from '../../hooks/useServices'

/** Attention nodes shown on the overview before "N more". */
export const ATTENTION_NODES_PAGE_SIZE = 6
/** Services looked at for the onboarding "access confirmed" step. */
export const ONBOARDING_SERVICES_SAMPLE = 20
/** Services summed for the overview's traffic flow (the server's page maximum). */
export const TRAFFIC_FLOW_PAGE_SIZE = SERVICE_LIST_MAX_PAGE_SIZE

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

/** The services with the most traffic: one page, never one request per node. */
export function trafficFlowQueryOptions() {
  return {
    queryKey: [SERVICES_QUERY_KEY, 'overview-traffic'],
    queryFn: () => api.fetchServicesPage({ page: 1, pageSize: TRAFFIC_FLOW_PAGE_SIZE, sort: '-traffic' }),
    shallow: true
  }
}

export function serviceAccessConfirmed(service) {
  const clientCheck = service?.client_check ?? service?.state?.client_check
  if (clientCheck) return clientCheck.confirmed === true && !clientCheck.stale
  return Array.isArray(service?.checks) && service.checks.some((check) =>
    check?.kind === 'client_check' && check.status === 'ok' && !check.stale
  )
}

// Upgrade is an overlapping count. Only block publishing when the available
// rows actually establish that every online node is waiting for an upgrade.
export function onboardingNodeIssue(counts, upgradeAgents = []) {
  if (!counts?.all) return 'join'
  const online = Number(counts.online) || 0
  if (online > 0) {
    if (online > Number(counts.upgrade || 0)) return ''
    const blocked = upgradeAgents.filter((node) => getAgentSyncStatus(node) === 'online').length
    if (blocked >= online || counts.upgrade === counts.all) return 'upgrade'
    return upgradeAgents.length < counts.upgrade ? 'check' : ''
  }
  if (Number(counts.offline) >= counts.all) return 'offline'
  if (counts.upgrade === counts.all) return 'upgrade'
  return 'check'
}
