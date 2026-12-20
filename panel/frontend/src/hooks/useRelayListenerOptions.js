import { computed, unref } from 'vue'
import { useInfiniteQuery, useQuery } from '@tanstack/vue-query'
import * as api from '../api'
import { useAuthState } from '../context/useAuthState'
import { OPTIONS_DEFAULT_PAGE_SIZE, normalizeIdList } from '../api/listContracts.js'
import { isAllAgentsFilter, normalizeAgentFilter } from '../utils/agentFilter.js'
import { SEARCH_DEBOUNCE_MS, useDebouncedRef } from './useDebouncedRef'

/** Every /relay-listeners/options cache entry lives under this key root. */
export const RELAY_LISTENER_OPTIONS_QUERY_KEY = 'relay-listener-options'

function text(value) {
  return value == null ? '' : String(value).trim()
}

function filterParams({ q, agentId, enabled, tag, excludeIds, sort } = {}) {
  const params = {}
  const query = text(unref(q))
  if (query) params.q = query
  const agent = normalizeAgentFilter(unref(agentId))
  if (agent && !isAllAgentsFilter(agent)) params.agentId = agent
  const enabledValue = unref(enabled)
  if (typeof enabledValue === 'boolean') params.enabled = enabledValue
  const tags = normalizeIdList(unref(tag)).sort()
  if (tags.length) params.tag = tags.join(',')
  const excluded = normalizeIdList(unref(excludeIds)).sort((a, b) => Number(a) - Number(b))
  if (excluded.length) params.excludeIds = excluded
  const sortValue = text(unref(sort))
  if (sortValue) params.sort = sortValue
  return params
}

function getNextOptionsPageParam(lastPage, allPages) {
  const loaded = allPages.reduce((sum, page) => sum + (page?.items?.length || 0), 0)
  return loaded < (Number(lastPage?.total) || 0) && (lastPage?.items?.length || 0) > 0 ? allPages.length + 1 : undefined
}

/** Prefetch page 1 of /relay-listeners/options into the shared infinite cache on picker intent. */
export function prefetchRelayListenerOptions(queryClient, options = {}) {
  if (!queryClient || typeof queryClient.prefetchInfiniteQuery !== 'function') return Promise.resolve()
  const pageSize = Number(unref(options.pageSize)) || OPTIONS_DEFAULT_PAGE_SIZE
  const params = {
    ...filterParams({ q: options.q, agentId: options.agentId, enabled: options.enabled, tag: options.tag, excludeIds: options.excludeIds, sort: options.sort }),
    pageSize
  }
  return queryClient.prefetchInfiniteQuery({
    queryKey: [RELAY_LISTENER_OPTIONS_QUERY_KEY, 'infinite', params],
    queryFn: ({ pageParam }) => api.fetchRelayListenerOptions({ ...params, page: pageParam }),
    initialPageParam: 1,
    getNextPageParam: getNextOptionsPageParam
  }).catch(() => {})
}

/**
 * Infinite /relay-listeners/options source for RelayListenerPicker:
 * server-side search (debounced 250ms) over id, name, host, port, node name
 * and tags; agentId, enabled, tag (CSV, any of) and excludeIds filters;
 * pages of 50 (≤200).
 * Returns the vue-query result plus `items`, `total` and `searchQuery`.
 */
export function useRelayListenerOptions(options = {}) {
  const { hasToken } = useAuthState()
  const searchQuery = useDebouncedRef(() => text(unref(options.q)), options.debounceMs ?? SEARCH_DEBOUNCE_MS)
  const pageSize = computed(() => Number(unref(options.pageSize)) || OPTIONS_DEFAULT_PAGE_SIZE)
  const params = computed(() => ({
    ...filterParams({ q: searchQuery.value, agentId: options.agentId, enabled: options.enabled, tag: options.tag, excludeIds: options.excludeIds, sort: options.sort }),
    pageSize: pageSize.value
  }))
  const query = useInfiniteQuery({
    queryKey: computed(() => [RELAY_LISTENER_OPTIONS_QUERY_KEY, 'infinite', params.value]),
    queryFn: ({ pageParam }) => api.fetchRelayListenerOptions({ ...params.value, page: pageParam }),
    initialPageParam: 1,
    getNextPageParam: getNextOptionsPageParam,
    enabled: computed(() => Boolean(hasToken.value) && (options.queryEnabled === undefined || Boolean(unref(options.queryEnabled)))),
    placeholderData: (previous) => previous,
    shallow: true
  })
  const items = computed(() => (query.data.value?.pages || []).flatMap((page) => page?.items || []))
  const total = computed(() => Number(query.data.value?.pages?.[0]?.total) || 0)
  return Object.assign(query, { items, total, searchQuery })
}

/** Resolve selected listener ids into option rows (chips, hop labels). */
export function useRelayListenerOptionsByIds(ids, options = {}) {
  const { hasToken } = useAuthState()
  const wanted = computed(() => normalizeIdList(unref(ids)).sort((a, b) => Number(a) - Number(b)))
  return useQuery({
    queryKey: computed(() => [RELAY_LISTENER_OPTIONS_QUERY_KEY, { ids: wanted.value }]),
    queryFn: () => api.fetchRelayListenerOptions({ ids: wanted.value, pageSize: Math.min(Math.max(wanted.value.length, 1), 200) }),
    enabled: computed(() => Boolean(hasToken.value) && wanted.value.length > 0 && (options.enabled === undefined || Boolean(unref(options.enabled)))),
    placeholderData: (previous) => previous,
    shallow: true
  })
}

/** Every listener id matching the filters (select all matching; ≤10000). */
export function fetchAllMatchingRelayListenerIds(filters = {}) {
  return api.fetchRelayListenerOptions({ ...filterParams(filters), idsOnly: true })
}
