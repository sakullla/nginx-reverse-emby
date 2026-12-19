// Relay listener facts for a handful of services (delete impact, detail
// resources) without the per-node /relay-listeners fan-out or /services?all:
// one /relay-listeners/options?ids=… lookup for names, and one
// /services?relay_listener_id=… page per listener to find other services
// that share it. Only runs while `enabled` (an open modal or panel).
import { computed, unref } from 'vue'
import { useQuery } from '@tanstack/vue-query'
import * as api from '../../api'
import { useRelayListenerOptionsByIds } from '../../hooks/useRelayListenerOptions'
import { SERVICES_QUERY_KEY } from '../../hooks/useServices'
import { serviceRelayListenerIds } from './list/servicePresenter.js'

/** At most this many listeners are checked for sharing services. */
export const SHARED_LOOKUP_LIMIT = 50
/** Services listed per shared listener (enough to name a few and know "shared"). */
export const SHARED_LOOKUP_PAGE_SIZE = 20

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

  const sharedIds = computed(() => (unref(options.sharedFor) ? unref(options.sharedFor) : listenerIds.value).slice(0, SHARED_LOOKUP_LIMIT))
  // One query fetches the services page of every listener in parallel.
  const refsQuery = useQuery({
    queryKey: computed(() => [SERVICES_QUERY_KEY, 'relay-refs', { ids: sharedIds.value, page_size: SHARED_LOOKUP_PAGE_SIZE }]),
    queryFn: async () => {
      const pages = await Promise.all(sharedIds.value.map((id) => (
        api.fetchServicesPage({ relayListenerId: id, page: 1, pageSize: SHARED_LOOKUP_PAGE_SIZE }).catch(() => null)
      )))
      return pages.flatMap((page) => (Array.isArray(page?.items) ? page.items : []))
    },
    enabled: computed(() => enabled.value && sharedIds.value.length > 0),
    staleTime: 30_000,
    shallow: true
  })
  // Services that reference any of the listeners (the targets included).
  const referencingServices = computed(() => {
    const byId = new Map()
    const found = Array.isArray(refsQuery.data.value) ? refsQuery.data.value : []
    for (const item of [...found, ...list.value]) {
      if (item?.id != null && !byId.has(item.id)) byId.set(item.id, item)
    }
    return [...byId.values()]
  })
  const loading = computed(() => Boolean(optionsQuery.isFetching?.value) || Boolean(refsQuery.isFetching?.value))
  return { listenerIds, relayListeners, referencingServices, loading }
}
