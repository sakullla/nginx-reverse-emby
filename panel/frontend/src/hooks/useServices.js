import { computed, shallowRef, unref } from 'vue'
import { useMutation, useQuery, useQueryClient } from '@tanstack/vue-query'
import * as api from '../api'
import { SERVICE_TRANSITIONAL_STATUSES, buildServiceListParams, currentServiceSnapshot, normalizeServiceError, serviceReadBlocked } from '../api/serviceModel.js'
import { locale } from '../i18n/index.js'
import { messageStore } from '../stores/messages'

/** Query key roots: every service list lives under ['services'], one service under ['service', id]. */
export const SERVICES_QUERY_KEY = 'services'
export const SERVICE_QUERY_KEY = 'service'
/** Poll interval while a service settles (pending, deleting, cutover). */
export const SERVICE_SETTLING_REFETCH_MS = 3000

function bilingual(zh, en) {
  return locale.value === 'en-US' ? en : zh
}

function serviceIdOf(input) {
  if (input && typeof input === 'object') return input.id ?? input.serviceId ?? input.service_id
  return input
}

/**
 * Error text for a failed service write. Field errors stay with their
 * fields (forms render error.fieldErrors); the toast summarizes them.
 */
export function formatServiceMutationError(error) {
  const normalized = normalizeServiceError(error)
  const message = normalized?.response?.data?.message || normalized?.message || ''
  if (message.includes('master_cf_dns certificates') && message.includes('local master agent')) {
    const friendly = new Error(bilingual(
      '远程节点不能使用主控 DNS 证书，请改用“节点 HTTP-01”证书，或把入口放在本地主控节点。',
      'Remote nodes cannot use the master DNS certificate. Use a node HTTP-01 certificate or place the entry on the local master node.'
    ))
    return Object.assign(friendly, { code: normalized.code, status: normalized.status, fields: normalized.fields, fieldErrors: normalized.fieldErrors })
  }
  if (normalized?.forbidden) {
    const friendly = new Error(bilingual('没有权限操作该服务或它引用的资源', 'You do not have access to this service or a resource it uses'))
    return Object.assign(friendly, { code: normalized.code, status: normalized.status, fields: normalized.fields || [], fieldErrors: normalized.fieldErrors || {} })
  }
  return normalized
}

/** True when the error is reported next to its fields rather than as a toast. */
export function isServiceFieldError(error) {
  return Array.isArray(error?.fields) && error.fields.length > 0
}

function reportError(error, title, notify) {
  const formatted = formatServiceMutationError(error)
  if (notify === false) return formatted
  if (notify === 'auto' && isServiceFieldError(formatted)) return formatted
  messageStore.error(formatted, title)
  return formatted
}

function matchesBasicListFilters(service, params = {}) {
  if (!service || typeof service !== 'object') return false
  if (params.kind && params.kind !== service.kind) return false
  if (params.agent_id && params.agent_id !== service.entry_agent_id) return false
  if (params.via_agent_id || params.egress_profile_id || params.relay_listener_id) return false
  if (params.status || params.tag || params.q) return false
  return true
}

function upsertServiceInCache(qc, service, { insertIfMissing = false } = {}) {
  if (!service || service.id == null || service.id === '') return
  const serviceId = String(service.id)
  qc.setQueryData([SERVICE_QUERY_KEY, serviceId], service)

  const pageEntries = qc.getQueriesData({ queryKey: [SERVICES_QUERY_KEY, 'page'] })
  for (const [queryKey, data] of pageEntries) {
    if (!data || !Array.isArray(data.items)) continue
    const params = queryKey[2] || {}
    const index = data.items.findIndex((item) => String(item?.id) === serviceId)
    if (index >= 0) {
      const nextItems = data.items.slice()
      nextItems[index] = { ...nextItems[index], ...service }
      qc.setQueryData(queryKey, { ...data, items: nextItems })
      continue
    }
    const isFirstPage = params.page == null || Number(params.page) === 1
    // The API sorts by ascending ID by default. Do not guess the page for
    // a partial result or a name, traffic, status or recency sort.
    const byId = !params.sort || params.sort === 'id' || params.sort === '-id'
    const descending = params.sort === '-id'
    const complete = Number(data.total) === data.items.length
    if (insertIfMissing && isFirstPage && byId && (descending || complete) && matchesBasicListFilters(service, params)) {
      const pageSize = Number(data.page_size) || Number(params.page_size) || 0
      const merged = [...data.items, service].sort((a, b) => descending ? b.id - a.id : a.id - b.id)
      const nextItems = pageSize > 0 ? merged.slice(0, pageSize) : merged
      const nextCounts = data.counts && typeof data.counts === 'object'
        ? {
            ...data.counts,
            all: (Number(data.counts.all) || 0) + 1,
            ...(service.kind === 'web' || service.kind === 'port'
              ? { [service.kind]: (Number(data.counts[service.kind]) || 0) + 1 }
              : {})
          }
        : data.counts
      qc.setQueryData(queryKey, {
        ...data,
        items: nextItems,
        total: (Number(data.total) || data.items.length) + 1,
        ...(nextCounts ? { counts: nextCounts } : {})
      })
    }
  }

  const allEntries = qc.getQueriesData({ queryKey: [SERVICES_QUERY_KEY, 'all'] })
  for (const [queryKey, list] of allEntries) {
    if (!Array.isArray(list)) continue
    const params = queryKey[2] || {}
    const index = list.findIndex((item) => String(item?.id) === serviceId)
    if (index >= 0) {
      const nextList = list.slice()
      nextList[index] = { ...nextList[index], ...service }
      qc.setQueryData(queryKey, nextList)
    } else if (insertIfMissing && (!params.sort || ['id', '-id'].includes(params.sort)) && matchesBasicListFilters(service, params)) {
      const descending = params.sort === '-id'
      qc.setQueryData(queryKey, [...list, service].sort((a, b) => descending ? b.id - a.id : a.id - b.id))
    }
  }
}

function invalidateServices(qc, id) {
  qc.invalidateQueries({ queryKey: [SERVICES_QUERY_KEY] })
  if (id != null && id !== '') qc.invalidateQueries({ queryKey: [SERVICE_QUERY_KEY, String(id)] })
  // Agent summaries carry services_count; traffic and dashboards list services.
  qc.invalidateQueries({ queryKey: ['agents'] })
}

/**
 * Paged service list (GET /services).
 * @param {{ kind?, agentId?, viaAgentId?, egressProfileId?, relayListenerId?, status?, tag?, q?, page?, pageSize?, sort?, facets?, enabled?, refetchInterval?, settlingInterval? }} options refs or values
 * agentId matches the entry node only; viaAgentId any node on the path.
 * Returns the vue-query result whose data is { items, total, page, page_size, counts, facets };
 * items carry the cycle traffic {used_bytes, cycle_start, cycle_end} when stats are on.
 * Polls automatically while any listed item is settling (pending, deleting, cutover) unless
 * `refetchInterval` is explicitly supplied.
 */
export function useServices(options = {}) {
  const qc = useQueryClient()
  const params = computed(() => buildServiceListParams({
    kind: unref(options.kind),
    agentId: unref(options.agentId ?? options.agentFilter),
    viaAgentId: unref(options.viaAgentId),
    egressProfileId: unref(options.egressProfileId),
    relayListenerId: unref(options.relayListenerId),
    facets: unref(options.facets),
    status: unref(options.status),
    tag: unref(options.tag),
    q: unref(options.q),
    page: unref(options.page),
    pageSize: unref(options.pageSize),
    sort: unref(options.sort)
  }))
  const refetchInterval = options.refetchInterval === undefined
    ? (query) => (
        Array.isArray(query.state.data?.items) && query.state.data.items.some(serviceIsSettling)
          ? (options.settlingInterval || SERVICE_SETTLING_REFETCH_MS)
          : false
      )
    : options.refetchInterval
  return useQuery({
    queryKey: computed(() => [SERVICES_QUERY_KEY, 'page', params.value]),
    queryFn: ({ queryKey }) => authorizedList(qc, api.fetchServicesPage(serviceFetchParams(queryKey[2]))),
    enabled: computed(() => (options.enabled === undefined ? true : Boolean(unref(options.enabled)))),
    placeholderData: servicePlaceholder(qc),
    refetchOnMount: options.refetchOnMount ?? true,
    refetchInterval,
    shallow: true
  })
}

/** buildServiceListParams output → fetchServicesPage/fetchAllServices arguments. */
function serviceFetchParams(value) {
  return {
    kind: value.kind,
    agentId: value.agent_id,
    viaAgentId: value.via_agent_id,
    egressProfileId: value.egress_profile_id,
    relayListenerId: value.relay_listener_id,
    facets: value.facets,
    status: value.status,
    tag: value.tag,
    q: value.q,
    page: value.page,
    pageSize: value.page_size,
    sort: value.sort
  }
}

/**
 * Tag facets of the service list (GET /services?facets=tags with a
 * one-item page): [{ tag, count }] over every filter except tag, most used
 * first. Replaces deriving tag options from /services?all.
 */
export function useServiceFacets(options = {}) {
  const qc = useQueryClient()
  const params = computed(() => buildServiceListParams({
    kind: unref(options.kind),
    agentId: unref(options.agentId ?? options.agentFilter),
    viaAgentId: unref(options.viaAgentId),
    status: unref(options.status),
    q: unref(options.q),
    facets: ['tags'],
    page: 1,
    pageSize: 1
  }))
  const query = useQuery({
    queryKey: computed(() => [SERVICES_QUERY_KEY, 'facets', params.value]),
    queryFn: ({ queryKey }) => authorizedList(qc, api.fetchServicesPage(serviceFetchParams(queryKey[2]))),
    enabled: computed(() => (options.enabled === undefined ? true : Boolean(unref(options.enabled)))),
    placeholderData: servicePlaceholder(qc),
    refetchOnMount: options.refetchOnMount ?? true,
    shallow: true
  })
  const tags = computed(() => Object.entries(query.data.value?.facets?.tags || {})
    .map(([tag, count]) => ({ tag, count }))
    .sort((left, right) => right.count - left.count || left.tag.localeCompare(right.tag)))
  return Object.assign(query, { tags })
}

/** Every visible service matching the filters (pickers, search, counts by node). */
export function useAllServices(options = {}) {
  const qc = useQueryClient()
  const params = computed(() => buildServiceListParams({
    kind: unref(options.kind),
    agentId: unref(options.agentId ?? options.agentFilter),
    viaAgentId: unref(options.viaAgentId),
    egressProfileId: unref(options.egressProfileId),
    relayListenerId: unref(options.relayListenerId),
    status: unref(options.status),
    tag: unref(options.tag),
    q: unref(options.q),
    sort: unref(options.sort),
    all: true
  }))
  return useQuery({
    queryKey: computed(() => [SERVICES_QUERY_KEY, 'all', params.value]),
    queryFn: ({ queryKey }) => {
      const { page, pageSize, ...value } = serviceFetchParams(queryKey[2])
      void page
      void pageSize
      return authorizedList(qc, api.fetchAllServices(value))
    },
    enabled: computed(() => (options.enabled === undefined ? true : Boolean(unref(options.enabled)))),
    shallow: true
  })
}

/** True while the service changes on its own (pending, deleting, entry cutover). */
export function serviceIsSettling(service) {
  if (!service) return false
  return SERVICE_TRANSITIONAL_STATUSES.includes(service.status) || Boolean(service.cutover) || service.deletion?.pending === true
}

// A list replica can still return a row just withdrawn by the detail API.
// Reject that inconsistent refresh, including its counts. A later explicit
// retry starts a new read and may recover when permissions have changed.
const refreshingAccess = new WeakMap()

function accessRefresh(qc) {
  if (!refreshingAccess.has(qc)) refreshingAccess.set(qc, shallowRef(null))
  return refreshingAccess.get(qc)
}

// TanStack retains an observer's placeholder separately from the cache.
// Removing the option also retires the last page during a filter change.
function servicePlaceholder(qc) {
  const access = accessRefresh(qc)
  const keepPrevious = previous => previous
  return computed(() => access.value ? undefined : keepPrevious)
}

async function authorizedList(qc, request) {
  const withdrawn = accessRefresh(qc).value
  const data = await request
  const rows = Array.isArray(data) ? data : data?.items
  if (withdrawn && rows?.some(row => withdrawn.has(String(row?.id)))) {
    throw new Error(bilingual('服务访问范围已变更，请重新加载列表', 'Service access changed. Reload the list.'))
  }
  return data
}

// A single denied read invalidates totals and tag facets on every page, even
// pages that didn't contain this row. Clear them before the authorized read
// so a failed refresh cannot retain counts, selections or private labels.
function retireServiceSnapshot(qc, key) {
  qc.setQueryData(key, null)
  const access = accessRefresh(qc)
  const withdrawn = new Set(access.value)
  withdrawn.add(key[1])
  access.value = withdrawn
  qc.resetQueries({ queryKey: [SERVICES_QUERY_KEY] }).finally(() => {
    if (access.value === withdrawn) access.value = null
  })
}

function newestSnapshot(qc, key, service) {
  let selected = currentServiceSnapshot(service, qc.getQueryData(key))
  for (const [, cached] of qc.getQueriesData({ queryKey: [SERVICES_QUERY_KEY, 'page'] })) {
    const row = cached?.items?.find(item => String(item?.id) === key[1])
    selected = currentServiceSnapshot(selected, row)
  }
  return selected
}

export function refreshMonitoredRow(qc, service) {
  if (!service?.id) return
  qc.setQueriesData({ queryKey: [SERVICES_QUERY_KEY, 'page'] }, data => {
    const index = data?.items?.findIndex(item => String(item?.id) === String(service.id))
    if (!(index >= 0)) return undefined
    const old = data.items[index]
    if (old.revision !== service.revision || currentServiceSnapshot(service, old) !== service) return undefined
    const items = data.items.slice()
    items[index] = { ...old, ...service }
    return { ...data, items }
  })
  // Only the server can decide whether this row still belongs to a filter
  // and which other pages, totals or tag counts changed with the sample.
  qc.invalidateQueries({ queryKey: [SERVICES_QUERY_KEY] })
}

export async function readServiceSnapshot(qc, key) {
  try {
    const service = await api.fetchService(key[1])
    return newestSnapshot(qc, key, service)
  } catch (error) {
    if (serviceReadBlocked(error)) retireServiceSnapshot(qc, key)
    throw error
  }
}

/**
 * One service (GET /services/{id}). Polls while the service settles so
 * pending → active, cutover and deleting progress show without reloads.
 */
export function useService(id, options = {}) {
  const qc = useQueryClient()
  const serviceId = computed(() => {
    const value = unref(id)
    return value == null ? '' : String(value).trim()
  })
  return useQuery({
    queryKey: computed(() => [SERVICE_QUERY_KEY, serviceId.value]),
    queryFn: ({ queryKey }) => readServiceSnapshot(qc, queryKey),
    staleTime: 0,
    select: data => data ? newestSnapshot(qc, [SERVICE_QUERY_KEY, String(data.id)], data) : data,
    enabled: computed(() => Boolean(serviceId.value) && (options.enabled === undefined ? true : Boolean(unref(options.enabled)))),
    refetchInterval: query => {
      if (serviceReadBlocked(query.state.error)) return false
      if (serviceIsSettling(query.state.data)) return options.settlingInterval || SERVICE_SETTLING_REFETCH_MS
      return unref(options.refetchInterval) ?? false
    },
    retry: options.retry ?? ((count, error) => !serviceReadBlocked(error) && count < 2)
  })
}

/** Dry run (POST /services/preview). Variables: { input, id?, signal? }. Never toasts. */
export function useServicePreview() {
  return useMutation({
    mutationFn: ({ input, id, signal } = {}) => api.previewService(input, { id, signal }),
    onError: (error) => formatServiceMutationError(error)
  })
}

/** On-demand form preflight (POST /services/preflight). Variables: { input, signal? }. Never toasts. */
export function useServicePreflight() {
  return useMutation({
    mutationFn: ({ input, signal } = {}) => api.preflightService(input, { signal }),
    onError: (error) => formatServiceMutationError(error)
  })
}

/**
 * Create. Variables: { input, idempotencyKey? }. Field errors are left to
 * the form (notify "auto"); pass { notify: false } to silence every toast.
 */
export function useCreateService(options = {}) {
  const qc = useQueryClient()
  const notify = options.notify ?? 'auto'
  return useMutation({
    mutationFn: ({ input, idempotencyKey, ...options } = {}) => api.createService(input, { idempotencyKey, ...options }),
    onSuccess: (result) => {
      if (result?.service) upsertServiceInCache(qc, result.service, { insertIfMissing: true })
      invalidateServices(qc, result?.service?.id)
      if (notify !== false) messageStore.success(bilingual('服务已保存，等待生效', 'Service saved; waiting to take effect'))
    },
    onError: (error) => reportError(error, bilingual('创建服务失败', 'Failed to create service'), notify)
  })
}

/** Replace (PUT). Variables: { id, input, idempotencyKey? }. */
export function useUpdateService(options = {}) {
  const qc = useQueryClient()
  const notify = options.notify ?? 'auto'
  return useMutation({
    mutationFn: ({ id, input, idempotencyKey, ...options } = {}) => api.updateService(id, input, { idempotencyKey, ...options }),
    onSuccess: (result, variables) => {
      if (result?.service) upsertServiceInCache(qc, result.service, { insertIfMissing: false })
      invalidateServices(qc, variables?.id ?? result?.service?.id)
      if (notify !== false) messageStore.success(bilingual('服务已更新，等待生效', 'Service updated; waiting to take effect'))
    },
    onError: (error) => reportError(error, bilingual('更新服务失败', 'Failed to update service'), notify)
  })
}

/** Single fields (PATCH): { id, patch: { name?, tags?, enabled?, client_check? }, idempotencyKey? }. */
export function usePatchService(options = {}) {
  const qc = useQueryClient()
  const notify = options.notify ?? 'auto'
  return useMutation({
    mutationFn: ({ id, patch, idempotencyKey, ...options } = {}) => api.patchService(id, patch, { idempotencyKey, ...options }),
    onSuccess: (result, variables) => {
      if (result?.service) upsertServiceInCache(qc, result.service, { insertIfMissing: false })
      invalidateServices(qc, variables?.id)
    },
    onError: (error) => reportError(error, bilingual('修改服务失败', 'Failed to change service'), notify)
  })
}

function serviceActionMutation(run, failureTitle, successText, options = {}) {
  const qc = useQueryClient()
  const notify = options.notify ?? true
  return useMutation({
    mutationFn: (input) => {
      const id = serviceIdOf(input)
      const idempotencyKey = input && typeof input === 'object' ? input.idempotencyKey : undefined
      return run(id, { idempotencyKey, ...(input?.version && { version: input.version }), ...(input?.planToken && { planToken: input.planToken }) })
    },
    onSuccess: (_result, input) => {
      invalidateServices(qc, serviceIdOf(input))
      if (notify !== false && successText) messageStore.success(successText())
    },
    onError: (error) => reportError(error, failureTitle(), notify)
  })
}

/** Delete: variables id or { id, idempotencyKey }. The service stays "deleting" until every node applied it. */
export function useDeleteService(options = {}) {
  return serviceActionMutation(
    (id, opts) => api.deleteService(id, opts),
    () => bilingual('删除服务失败', 'Failed to delete service'),
    () => bilingual('已开始删除服务', 'Service deletion started'),
    options
  )
}

/** Retry the last failed apply / certificate issue. */
export function useRetryService(options = {}) {
  return serviceActionMutation(
    (id, opts) => api.retryService(id, opts),
    () => bilingual('重试失败', 'Retry failed'),
    () => bilingual('已重新提交', 'Retry submitted'),
    options
  )
}

/** Complete a parallel entry cutover (the old entry is retired). */
export function useCompleteServiceCutover(options = {}) {
  return serviceActionMutation(
    (id, opts) => api.completeServiceCutover(id, opts),
    () => bilingual('完成切换失败', 'Failed to complete the cutover'),
    () => bilingual('正在移除旧入口', 'Retiring the old entry'),
    options
  )
}

/** Cancel an entry cutover (the old entry keeps serving). */
export function useCancelServiceCutover(options = {}) {
  return serviceActionMutation(
    (id, opts) => api.cancelServiceCutover(id, opts),
    () => bilingual('取消切换失败', 'Failed to cancel the cutover'),
    () => bilingual('已取消切换', 'Cutover cancelled'),
    options
  )
}

/**
 * Diagnose (POST /services/{id}/diagnose). Resolves { task_id, agent_id, task };
 * poll it with useDiagnosticTask(agent_id, task_id).
 */
export function useDiagnoseService(options = {}) {
  const notify = options.notify ?? true
  return useMutation({
    mutationFn: (input) => api.diagnoseService(serviceIdOf(input)),
    onError: (error) => reportError(error, bilingual('启动诊断失败', 'Failed to start diagnostics'), notify)
  })
}

/** Batch enable/disable/delete: variables { action, ids }. Resolves { items, succeeded, failed }. */
export function useBatchServices(options = {}) {
  const qc = useQueryClient()
  const notify = options.notify ?? true
  return useMutation({
    mutationFn: ({ action, ids, idempotencyKey, ...options } = {}) => api.batchServices(action, ids, { idempotencyKey, ...options }),
    onSuccess: (result) => {
      invalidateServices(qc)
      for (const item of result?.items || []) qc.invalidateQueries({ queryKey: [SERVICE_QUERY_KEY, String(item.id)] })
      if (notify === false) return
      if (result?.failed > 0) {
        messageStore.warning(bilingual(
          `${result.succeeded} 个成功，${result.failed} 个失败`,
          `${result.succeeded} succeeded, ${result.failed} failed`
        ))
      } else {
        messageStore.success(bilingual(`已处理 ${result?.succeeded || 0} 个服务`, `${result?.succeeded || 0} services updated`))
      }
    },
    onError: (error) => reportError(error, bilingual('批量操作失败', 'Batch operation failed'), notify)
  })
}
