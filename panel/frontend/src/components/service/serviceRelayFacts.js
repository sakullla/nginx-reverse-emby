// Relay listener facts for a handful of services (delete impact, detail
// resources) without the per-node /relay-listeners fan-out or /services?all:
// one /relay-listeners/options?ids=… lookup for names, and one batched
// /services?relay_listener_id=a,b,c query (any of the listeners) for the
// services that share them. That query pages through only when more
// services match than fit one page, never one request per listener. Only
// runs while `enabled` (an open modal or panel).
import { computed, unref } from 'vue'
import { useQuery } from '@tanstack/vue-query'
import * as api from '../../api'
import { useRelayListenerOptionsByIds } from '../../hooks/useRelayListenerOptions'
import { SERVICES_QUERY_KEY } from '../../hooks/useServices'
import { SERVICE_LIST_MAX_PAGE_SIZE } from '../../api/serviceModel.js'
import { serviceRelayListenerIds } from './list/servicePresenter.js'

/** At most this many listener ids go into the one batched lookup. */
export const SHARED_LOOKUP_LIMIT = 200
/** Services per page of the batched lookup (the backend page maximum). */
export const SHARED_LOOKUP_PAGE_SIZE = SERVICE_LIST_MAX_PAGE_SIZE
/** Pages read at most when more services share the listeners than one page holds. */
export const SHARED_LOOKUP_MAX_PAGES = 5

/** /relay-listeners/options row → the listener shape the service views read. */
export function listenerFromOption(item) {
  if (!item || item.id == null) return null
  return {
    id: Number(item.id),
    name: item.name || '',
    agent_id: item.agent_id || '',
    agent_name: item.agent_name || '',
    public_host: item.host || '',
    listen_host: item.host || '',
    listen_port: item.port || '',
    enabled: item.enabled !== false,
    status: item.status || ''
  }
}

/**
 * Services using any of the listener ids: one /services request with the
 * comma list, then further pages only while total exceeds what was read
 * (bounded by SHARED_LOOKUP_MAX_PAGES). `complete` is false when the
 * listener ids or the matching services were cut off.
 */
export async function fetchServicesSharingListeners(listenerIds, { idsTruncated = false } = {}) {
  const ids = Array.isArray(listenerIds) ? listenerIds : []
  if (!ids.length) return { items: [], total: 0, complete: !idsTruncated }
  const items = []
  let total = 0
  for (let page = 1; page <= SHARED_LOOKUP_MAX_PAGES; page += 1) {
    const result = await api.fetchServicesPage({ relayListenerIds: ids, page, pageSize: SHARED_LOOKUP_PAGE_SIZE })
    const pageItems = Array.isArray(result?.items) ? result.items : []
    items.push(...pageItems)
    total = Number(result?.total) || items.length
    if (!pageItems.length || items.length >= total) break
  }
  return { items, total, complete: !idsTruncated && items.length >= total }
}

export function useServiceRelayFacts(services, options = {}) {
  const enabled = computed(() => options.enabled === undefined || Boolean(unref(options.enabled)))
  const list = computed(() => {
    const value = unref(services)
    return (Array.isArray(value) ? value : [value]).filter(Boolean)
  })
  const listenerIds = computed(() => {
    const ids = new Set()
    for (const service of list.value) {
      for (const id of serviceRelayListenerIds(service)) ids.add(id)
    }
    return [...ids].sort((a, b) => a - b)
  })
  const optionsQuery = useRelayListenerOptionsByIds(listenerIds, { enabled })
  const relayListeners = computed(() => (optionsQuery.data.value?.items || []).map(listenerFromOption).filter(Boolean))

  const wantedIds = computed(() => (unref(options.sharedFor) ? unref(options.sharedFor) : listenerIds.value))
  const sharedIds = computed(() => wantedIds.value.slice(0, SHARED_LOOKUP_LIMIT))
  // One batched query for every listener (paged only past one full page).
  const refsQuery = useQuery({
    queryKey: computed(() => [SERVICES_QUERY_KEY, 'relay-refs', { ids: sharedIds.value, page_size: SHARED_LOOKUP_PAGE_SIZE }]),
    queryFn: () => fetchServicesSharingListeners(sharedIds.value, { idsTruncated: wantedIds.value.length > sharedIds.value.length }),
    enabled: computed(() => enabled.value && sharedIds.value.length > 0),
    staleTime: 30_000,
    shallow: true
  })
  // Services that reference any of the listeners (the targets included).
  const referencingServices = computed(() => {
    const byId = new Map()
    const found = Array.isArray(refsQuery.data.value?.items) ? refsQuery.data.value.items : []
    for (const item of [...found, ...list.value]) {
      if (item?.id != null && !byId.has(item.id)) byId.set(item.id, item)
    }
    return [...byId.values()]
  })
  // False when the sharing lookup was cut off (more listeners or matching
  // services than the bounded lookup reads) or failed.
  const sharingComplete = computed(() => {
    if (!sharedIds.value.length) return true
    if (refsQuery.isError?.value) return false
    return refsQuery.data.value ? refsQuery.data.value.complete !== false : true
  })
  const loading = computed(() => Boolean(optionsQuery.isFetching?.value) || Boolean(refsQuery.isFetching?.value))
  const failed = computed(() => Boolean(optionsQuery.isError?.value || refsQuery.isError?.value))
  function retryFailed() {
    if (!enabled.value || !listenerIds.value.length || loading.value) return
    if (optionsQuery.isError?.value) optionsQuery.refetch()
    if (refsQuery.isError?.value) refsQuery.refetch()
  }
  return { listenerIds, relayListeners, referencingServices, sharingComplete, loading, failed, retryFailed }
}
