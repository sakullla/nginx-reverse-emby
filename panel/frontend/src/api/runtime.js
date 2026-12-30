import { api, longRunningRequest } from './client'
import { operationFromEnvelope, preserveMutationEnvelope } from './operations'
import { recordAcceptedOperation } from '../stores/operations'
import { fetchAllServices, fetchServicesPage } from './services.js'
import { groupRulesByAgent, serviceToHttpRule, serviceToL4Rule } from './serviceLegacyAdapters.js'
import {
  normalizeAgentList,
  normalizeBackupCounts,
  normalizeBackupImportResult,
  normalizeBackupInclude,
  normalizeCertificate,
  normalizeTrafficSummary
} from './serviceReferences.js'
import {
  buildAgentListParams,
  buildAgentOptionsParams,
  buildRelayListenerOptionsParams,
  chunkTrafficSummaryIds,
  listFacetsParam,
  normalizeAgentOption,
  normalizeAgentsPageResponse,
  normalizeIdList,
  normalizeListFacets,
  normalizeOptionsResponse,
  normalizeRelayListenerOption,
  normalizeTrafficSummaries
} from './listContracts.js'
export { mcpAdmin } from './mcp.js'
export { consumeAgentMonitorStream } from './agentMonitor'
export {
  fetchServicesPage,
  fetchAllServices,
  fetchService,
  fetchServiceHistory,
  restoreService,
  previewService,
  preflightService,
  createService,
  updateService,
  patchService,
  deleteService,
  retryService,
  diagnoseService,
  completeServiceCutover,
  cancelServiceCutover,
  batchServices
} from './services.js'

function mutationResource(data, resourceKey, normalizer) {
  const result = preserveMutationEnvelope(data, resourceKey, normalizer)
  recordAcceptedOperation(result?.operation)
  return result
}

function mutationEnvelope(data) {
  const operation = operationFromEnvelope(data)
  recordAcceptedOperation(operation)
  return operation ? { ...data, operation } : data
}

function normalizeEgressProfilePayload(payload = {}) {
  const requestedType = String(payload.type || 'direct').trim().toLowerCase()
  const type = requestedType === 'socks' || requestedType === 'http' ? requestedType : 'direct'
  const normalized = {
    name: String(payload.name || '').trim(),
    type,
    enabled: payload.enabled !== false,
    description: String(payload.description || '').trim(),
    proxy_url: ''
  }
  if (type === 'socks' || type === 'http') {
    normalized.proxy_url = String(payload.proxy_url || '').trim()
  }
  return normalized
}

function parseDownloadFilename(contentDisposition, fallback = 'nre-backup.tar.gz') {
  const value = String(contentDisposition || '')
  const encodedMatch = value.match(/filename\*=UTF-8''([^;]+)/i)
  if (encodedMatch?.[1]) {
    try {
      return decodeURIComponent(encodedMatch[1])
    } catch {
      return fallback
    }
  }
  const plainMatch = value.match(/filename="?([^";]+)"?/i)
  return plainMatch?.[1] || fallback
}

const RELAY_OWNERSHIP_VALUES = Object.freeze({ manual: 'manual', managed: 'service_managed', service_managed: 'service_managed' })

/**
 * Build query params for control-plane list endpoints (T1/T2 contract).
 * Empty / all-agents filter omits agent_id so the backend returns every node.
 * page defaults to 1, page_size to 20 (clamped server-side to max 100).
 * Optional enabled (boolean) and status (string) are omitted when unset.
 * Optional filter dimensions (tags, certificate/egress/relay ids, sync,
 * referenced) are only sent when they carry a value.
 * Server-side list extensions (02 ADR-3): sort (field or -field) for
 * /relay-listeners and /certificates, ownership (manual | service_managed;
 * "managed" is accepted) and exclude_ids for /relay-listeners, and
 * expiring_within_days for /certificates. facets ('tags' or ['tags']) asks
 * /certificates and /relay-listeners for the tag counts over every filter
 * except tags.
 */
export function buildListQueryParams({ agentId, agentFilter, page, pageSize, q, enabled, status, tags, certificateId, egressProfileId, relayListenerId, sync, referenced, sort, ownership, excludeIds, expiringWithinDays, facets } = {}) {
  const params = {}
  const rawAgent = agentId != null ? agentId : agentFilter
  if (rawAgent != null && rawAgent !== '' && rawAgent !== '__all__' && rawAgent !== 'all' && rawAgent !== '*') {
    params.agent_id = String(rawAgent).trim()
  }
  const pageNum = Number(page)
  params.page = Number.isInteger(pageNum) && pageNum > 0 ? pageNum : 1
  const sizeNum = Number(pageSize)
  params.page_size = Number.isInteger(sizeNum) && sizeNum > 0 ? sizeNum : 20
  const query = q == null ? '' : String(q).trim()
  if (query) params.q = query
  if (typeof enabled === 'boolean') {
    params.enabled = enabled
  }
  const statusValue = status == null ? '' : String(status).trim()
  if (statusValue) params.status = statusValue
  if (Array.isArray(tags) && tags.length) {
    params.tags = tags.map((tag) => String(tag).trim()).filter(Boolean).join(',')
  }
  for (const [key, value] of [['certificate_id', certificateId], ['egress_profile_id', egressProfileId], ['relay_listener_id', relayListenerId]]) {
    const num = Number(value)
    if (Number.isFinite(num) && num > 0) params[key] = String(Math.trunc(num))
  }
  const syncValue = sync == null ? '' : String(sync).trim()
  if (syncValue) params.sync = syncValue
  if (typeof referenced === 'boolean') {
    params.referenced = referenced
  }
  const sortValue = sort == null ? '' : String(sort).trim()
  if (/^-?[a-z_]+$/i.test(sortValue)) params.sort = sortValue
  const ownershipValue = RELAY_OWNERSHIP_VALUES[String(ownership ?? '').trim().toLowerCase()]
  if (ownershipValue) params.ownership = ownershipValue
  const excluded = normalizeIdList(excludeIds)
  if (excluded.length) params.exclude_ids = excluded.join(',')
  const expiring = Number(expiringWithinDays)
  if (Number.isFinite(expiring) && expiring > 0) params.expiring_within_days = String(Math.trunc(expiring))
  const facetList = listFacetsParam(facets)
  if (facetList) params.facets = facetList
  return params
}

/**
 * Normalize a paginated list envelope into { items, total, page, page_size }
 * plus facets ({ tags: { tag: count } }) when the response carries them.
 * collectionKey is the backend array field: rules | certificates | listeners | profiles.
 */
export function normalizeListPageResponse(data = {}, collectionKey, itemNormalizer) {
  const rawItems = Array.isArray(data?.[collectionKey])
    ? data[collectionKey]
    : Array.isArray(data?.items)
      ? data.items
      : []
  const items = typeof itemNormalizer === 'function'
    ? rawItems.map((item) => itemNormalizer(item))
    : rawItems.map((item) => ({ ...item }))
  const total = Number(data?.total)
  const page = Number(data?.page)
  const pageSize = Number(data?.page_size)
  const result = {
    items,
    total: Number.isFinite(total) && total >= 0 ? total : items.length,
    page: Number.isInteger(page) && page > 0 ? page : 1,
    page_size: Number.isInteger(pageSize) && pageSize > 0 ? pageSize : 20
  }
  if (data?.facets && typeof data.facets === 'object') result.facets = normalizeListFacets(data.facets)
  return result
}

async function fetchResourcePage(path, collectionKey, params = {}, itemNormalizer) {
  const query = buildListQueryParams(params)
  const { data } = await api.get(path, { params: query })
  return normalizeListPageResponse(data, collectionKey, itemNormalizer)
}

// ---------------------------------------------------------------------------
// @deprecated rule-shaped reads over /services. The rule APIs were removed;
// these project service views into the HTTP/L4 rule shapes for the pages
// that have not moved to services yet (see serviceLegacyAdapters.js for the
// owning tasks). New code uses fetchServicesPage/fetchAllServices.
// ---------------------------------------------------------------------------

const LEGACY_SERVICE_STATUSES = new Set(['active', 'pending', 'degraded', 'failed', 'disabled', 'blocked', 'deleting'])

function legacyServicePageParams(kind, params = {}) {
  const status = String(params.status || '').trim().toLowerCase()
  return {
    kind,
    agentId: params.agentId != null ? params.agentId : params.agentFilter,
    page: params.page,
    pageSize: params.pageSize,
    q: params.q,
    status: LEGACY_SERVICE_STATUSES.has(status) ? status : undefined,
    tags: params.tags
  }
}

function entryServicesOf(services, agentId) {
  const id = String(agentId || '').trim()
  return services.filter((service) => service.entry_agent_id === id)
}

/** @deprecated Use fetchServicesPage({ kind: 'web' }). Removed by F3b. */
export async function fetchHttpRulesPage(params = {}) {
  const page = await fetchServicesPage(legacyServicePageParams('web', params))
  return { ...page, items: page.items.map(serviceToHttpRule) }
}

/** @deprecated Use fetchServicesPage({ kind: 'port' }). Removed by F3b. */
export async function fetchL4RulesPage(params = {}) {
  const page = await fetchServicesPage(legacyServicePageParams('port', params))
  return { ...page, items: page.items.map(serviceToL4Rule) }
}

/** @deprecated Web services whose entry is on agentId, as HTTP rules. Removed by F5/F8. */
export async function fetchRules(agentId) {
  const services = await fetchAllServices({ kind: 'web', agentId })
  return entryServicesOf(services, agentId).map(serviceToHttpRule)
}

/** @deprecated Port services whose entry is on agentId, as L4 rules. Removed by F5/F8. */
export async function fetchL4Rules(agentId) {
  const services = await fetchAllServices({ kind: 'port', agentId })
  return entryServicesOf(services, agentId).map(serviceToL4Rule)
}

/** @deprecated [{ agentId, rules }] grouped by entry agent. Removed by F4/F7. */
export async function fetchAllAgentsRules(agentIds) {
  if (!Array.isArray(agentIds) || agentIds.length === 0) return []
  const services = await fetchAllServices({ kind: 'web' })
  return groupRulesByAgent(services.map(serviceToHttpRule), agentIds, 'rules')
}

/** @deprecated [{ agentId, l4Rules }] grouped by entry agent. Removed by F4. */
export async function fetchAllAgentsL4Rules(agentIds) {
  if (!Array.isArray(agentIds) || agentIds.length === 0) return []
  const services = await fetchAllServices({ kind: 'port' })
  return groupRulesByAgent(services.map(serviceToL4Rule), agentIds, 'l4Rules')
}

export async function fetchCertificatesPage(params = {}) {
  // Always include page so /certificates uses the paginated ListPage path
  // (legacy full list is only returned when no list query params are present).
  return fetchResourcePage('/certificates', 'certificates', params, normalizeCertificate)
}

export async function fetchRelayListenersPage(params = {}) {
  return fetchResourcePage('/relay-listeners', 'listeners', params)
}

export async function verifyToken(token) {
  const { data } = await api.get('/auth/verify', {
    headers: { 'X-Panel-Token': token }
  })
  return data.ok
}

export async function fetchSystemInfo() {
  const { data } = await api.get('/info')
  return data
}

export async function exportBackup() {
  const response = await api.get('/system/backup/export', {
    responseType: 'blob',
    timeout: 0
  })
  return {
    blob: response.data,
    filename: parseDownloadFilename(response.headers['content-disposition'])
  }
}

export async function importBackup(file) {
  const formData = new FormData()
  formData.append('file', file)
  const { data } = await api.post('/system/backup/import', formData, {
    timeout: 0
  })
  return normalizeBackupImportResult(data)
}

/** Full agent list (GET /agents without list params). Pages use fetchAgentsPage/fetchAgentOptions. */
export async function fetchAgents() {
  const { data } = await api.get('/agents')
  return normalizeAgentList(data.agents)
}

/** One agent (GET /agents/{id}): detail pages and operation tracking. */
export async function fetchAgent(agentId) {
  const { data } = await api.get(`/agents/${encodeURIComponent(agentId)}`)
  return normalizeAgentSummaryValue(data?.agent)
}

/**
 * GET /agents in paged mode (any of page, page_size, q, status, mode, tag,
 * sort): { items, total, page, page_size, counts: { all, online, offline,
 * failed, pending, upgrade } }. Counts follow every filter except status.
 */
export async function fetchAgentsPage(params = {}) {
  const { data } = await api.get('/agents', { params: buildAgentListParams(params) })
  return normalizeAgentsPageResponse(data)
}

/**
 * GET /agents/options: picker rows { items:[{ id, name, status, online,
 * mode, tags, host, last_seen }], total, page, page_size }. Pass ids to
 * resolve selected agents and idsOnly: true for { ids, total, truncated }
 * of every match (select all matching, capped at 10000).
 */
export async function fetchAgentOptions(params = {}) {
  const idsOnly = params.idsOnly === true || params.ids_only === true
  const { data } = await api.get('/agents/options', { params: buildAgentOptionsParams(params) })
  return normalizeOptionsResponse(data, normalizeAgentOption, { idsOnly })
}

/**
 * GET /relay-listeners/options: picker rows { items:[{ id, name, agent_id,
 * agent_name, host, port, enabled, status, tags }], total, page, page_size }.
 * Filters: q, agentId, enabled, excludeIds, ids; idsOnly: true returns
 * { ids, total, truncated }.
 */
export async function fetchRelayListenerOptions(params = {}) {
  const idsOnly = params.idsOnly === true || params.ids_only === true
  const { data } = await api.get('/relay-listeners/options', { params: buildRelayListenerOptionsParams(params) })
  return normalizeOptionsResponse(data, normalizeRelayListenerOption, { idsOnly, idType: 'number' })
}

/**
 * GET /traffic-summaries?agent_ids=a,b: lightweight cycle summaries for the
 * given agents, { agentId: { used_bytes, quota_bytes, remaining_bytes,
 * blocked, direction, cycle_start, cycle_end } }. Ids are sent in batches of
 * at most 100; agents the actor cannot see are absent.
 */
export async function fetchTrafficSummaries(agentIds = []) {
  const chunks = chunkTrafficSummaryIds(agentIds)
  const results = await Promise.all(chunks.map((ids) => api.get('/traffic-summaries', { params: { agent_ids: ids.join(',') } })))
  return Object.assign({}, ...results.map(({ data }) => normalizeTrafficSummaries(data)))
}

export async function fetchEgressProfiles() {
  const { data } = await api.get('/egress-profiles')
  return data.profiles || []
}

export async function createEgressProfile(payload) {
  const { data } = await api.post('/egress-profiles', normalizeEgressProfilePayload(payload))
  return mutationResource(data, 'profile')
}

export async function updateEgressProfile(id, payload) {
  const { data } = await api.put(`/egress-profiles/${encodeURIComponent(id)}`, normalizeEgressProfilePayload(payload))
  return mutationResource(data, 'profile')
}

export async function deleteEgressProfile(id) {
  const { data } = await api.delete(`/egress-profiles/${encodeURIComponent(id)}`)
  return mutationResource(data, 'profile')
}

export async function fetchAgentStats(agentId) {
  const { data } = await api.get(`/agents/${encodeURIComponent(agentId)}/stats`)
  return data.stats
}

export async function updateAgent(agentId, payload) {
  const path = `/agents/${encodeURIComponent(agentId)}`
  const changingVersion = typeof payload?.desired_version === 'string' &&
    typeof payload.expected_desired_version === 'string' &&
    payload.desired_version !== payload.expected_desired_version
  try {
    const { data } = changingVersion
      ? await api.patch(path, payload, { timeout: 90_000 })
      : await api.patch(path, payload)
    return mutationResource(data, 'agent', normalizeAgentSummaryValue)
  } catch (error) {
    // A proxy may lose the reply after the revision has committed. A single
    // read can confirm a version-only edit, never a mixed or secret edit.
    const uncertain = error?.status
      ? [408, 502, 503, 504].includes(error.status)
      : /timeout|timed out|network error|failed to fetch|econnaborted/i.test(error?.message || '')
    if (!changingVersion || Object.keys(payload).length !== 2 || !uncertain) throw error
    const response = await api.get(path, { timeout: 30_000 }).catch(() => null)
    const current = response?.data?.agent
    if (current?.id === agentId && current.version_lock_supported === true && current.desired_version === payload.desired_version) {
      return normalizeAgentSummaryValue(current)
    }
    throw Object.assign(new Error('Agent version change could not be confirmed', { cause: error }), { code: 'agent_version_unconfirmed' })
  }
}

function normalizeAgentSummaryValue(agent) {
  return agent && typeof agent === 'object' ? normalizeAgentList([agent])[0] : agent
}

export async function fetchHTTPBackendProviders(agentId) {
  const { data } = await api.get(`/agents/${encodeURIComponent(agentId)}/http-backend-providers`)
  return data.providers || []
}

export async function fetchAgentTask(agentId, taskId) {
  const { data } = await api.get(`/agents/${encodeURIComponent(agentId)}/tasks/${encodeURIComponent(taskId)}`)
  return data
}

export async function applyConfig(agentId) {
  const { data } = await api.post(
    `/agents/${encodeURIComponent(agentId)}/apply`,
    {},
    longRunningRequest
  )
  return mutationEnvelope(data)
}

export async function deleteAgent(agentId) {
  const { data } = await api.delete(`/agents/${encodeURIComponent(agentId)}`)
  return mutationResource(data, 'agent')
}

export async function renameAgent(agentId, newName) {
  const { data } = await api.patch(`/agents/${encodeURIComponent(agentId)}`, { name: newName })
  return mutationResource(data, 'agent')
}

export async function checkHealth() {
  const { data } = await api.get('/health')
  return data
}

export async function fetchCertificates(agentId) {
  const { data } = await api.get(`/agents/${encodeURIComponent(agentId)}/certificates`)
  return (data.certificates || []).map(normalizeCertificate)
}

export async function createCertificate(agentId, payload) {
  const { data } = await api.post(`/agents/${encodeURIComponent(agentId)}/certificates`, payload, longRunningRequest)
  return mutationResource(data, 'certificate', normalizeCertificate)
}

export async function updateCertificate(agentId, id, payload) {
  const { data } = await api.put(`/agents/${encodeURIComponent(agentId)}/certificates/${id}`, payload, longRunningRequest)
  return mutationResource(data, 'certificate', normalizeCertificate)
}

export async function deleteCertificate(agentId, id) {
  const { data } = await api.delete(`/agents/${encodeURIComponent(agentId)}/certificates/${id}`, longRunningRequest)
  return mutationResource(data, 'certificate', normalizeCertificate)
}

export async function issueCertificate(agentId, id) {
  const { data } = await api.post(`/agents/${encodeURIComponent(agentId)}/certificates/${id}/issue`, {}, longRunningRequest)
  return mutationResource(data, 'certificate', normalizeCertificate)
}

export async function fetchRelayListeners(agentId) {
  const { data } = await api.get(`/agents/${encodeURIComponent(agentId)}/relay-listeners`)
  return data.listeners || []
}

export async function createRelayListener(agentId, payload) {
  const { data } = await api.post(
    `/agents/${encodeURIComponent(agentId)}/relay-listeners`,
    payload,
    longRunningRequest
  )
  return mutationResource(data, 'listener')
}

export async function updateRelayListener(agentId, id, payload) {
  const { data } = await api.put(
    `/agents/${encodeURIComponent(agentId)}/relay-listeners/${encodeURIComponent(id)}`,
    payload,
    longRunningRequest
  )
  return mutationResource(data, 'listener')
}

export async function deleteRelayListener(agentId, id) {
  const { data } = await api.delete(
    `/agents/${encodeURIComponent(agentId)}/relay-listeners/${encodeURIComponent(id)}`,
    longRunningRequest
  )
  return mutationResource(data, 'listener')
}

export async function exportBackupSelective(include) {
  const params = new URLSearchParams()
  const keys = normalizeBackupInclude(include)
  // An empty include falls back to a full archive on the control plane.
  if (!keys.length) throw new Error('Select at least one backup resource')
  params.set('include', keys.join(','))
  const response = await api.get(`/system/backup/export?${params.toString()}`, {
    responseType: 'blob',
    timeout: 0
  })
  return {
    blob: response.data,
    filename: parseDownloadFilename(response.headers['content-disposition'])
  }
}

export async function importBackupPreview(file) {
  const formData = new FormData()
  formData.append('file', file)
  const { data } = await api.post('/system/backup/import/preview', formData, {
    timeout: 0
  })
  return normalizeBackupImportResult(data)
}

export async function fetchBackupResourceCounts() {
  const { data } = await api.get('/system/backup/counts')
  return { ...data, counts: data?.counts ? normalizeBackupCounts(data.counts) : null }
}

export async function fetchTrafficPolicy(agentId) {
  const { data } = await api.get(`/agents/${encodeURIComponent(agentId)}/traffic-policy`)
  return data.policy
}

export async function updateTrafficPolicy(agentId, patch) {
  const { data } = await api.patch(`/agents/${encodeURIComponent(agentId)}/traffic-policy`, patch)
  return mutationResource(data, 'policy')
}

export async function fetchTrafficSummary(agentId) {
  const { data } = await api.get(`/agents/${encodeURIComponent(agentId)}/traffic-summary`)
  return normalizeTrafficSummary(data.summary)
}

export async function fetchTrafficTrend(agentId, params = {}) {
  const query = new URLSearchParams()
  Object.entries(params || {}).forEach(([key, value]) => {
    if (value != null && value !== '') query.set(key, value)
  })
  const suffix = query.toString() ? `?${query.toString()}` : ''
  const { data } = await api.get(`/agents/${encodeURIComponent(agentId)}/traffic-trend${suffix}`)
  return data.points || []
}

export async function calibrateTraffic(agentId, payload) {
  const { data } = await api.post(`/agents/${encodeURIComponent(agentId)}/traffic-calibration`, payload)
  return mutationResource(data, 'summary')
}

export async function cleanupTraffic(agentId) {
  const { data } = await api.post(`/agents/${encodeURIComponent(agentId)}/traffic-cleanup`)
  return mutationResource(data, 'result')
}

export async function fetchTrafficOverview(agentId, granularity) {
  const params = new URLSearchParams()
  if (agentId) params.set('agent_id', agentId)
  if (granularity) params.set('granularity', granularity)
  const suffix = params.toString() ? `?${params.toString()}` : ''
  const { data } = await api.get(`/traffic-overview${suffix}`)
  return data
}

export async function fetchTrafficAggregate(agentId, granularity) {
  const params = new URLSearchParams()
  if (agentId) params.set('agent_id', agentId)
  if (granularity) params.set('granularity', granularity)
  const suffix = params.toString() ? `?${params.toString()}` : ''
  const { data } = await api.get(`/traffic-aggregate${suffix}`)
  return data
}

export async function fetchDashboardAttention() {
  const { data } = await api.get('/dashboard/attention')
  return data
}

export async function fetchPluginUIRoutes() {
  const { data } = await api.get('/plugin-ui-routes')
  return Array.isArray(data?.routes)
    ? data.routes.map((route) => ({
      id: String(route?.id || ''),
      label: String(route?.label || route?.id || ''),
      group: String(route?.group || ''),
      href: String(route?.href || '')
    })).filter((route) => route.id && route.href)
    : []
}

export async function fetchPluginResourceGroups() {
  const { data } = await api.get('/plugin-resource-groups')
  return Array.isArray(data?.groups)
    ? data.groups.map((group) => ({
      id: String(group?.id || ''),
      plugin_id: String(group?.plugin_id || ''),
      ref: String(group?.ref || ''),
      label: String(group?.label || group?.id || ''),
      description: String(group?.description || ''),
      status: String(group?.status || ''),
      ui_route_id: String(group?.ui_route_id || ''),
      ui_href: String(group?.ui_href || '')
    })).filter((group) => group.id && group.ref)
    : []
}
