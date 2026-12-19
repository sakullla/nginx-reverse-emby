import { computed, unref } from 'vue'
import { useInfiniteQuery, useQuery } from '@tanstack/vue-query'
import * as api from '../api'
import { useAuthState } from '../context/useAuthState'
import { OPTIONS_DEFAULT_PAGE_SIZE, normalizeIdList } from '../api/listContracts.js'
import { SEARCH_DEBOUNCE_MS, useDebouncedRef } from './useDebouncedRef'

/** Every /agents/options cache entry lives under this key root. */
export const AGENT_OPTIONS_QUERY_KEY = 'agent-options'

function text(value) {
  return value == null ? '' : String(value).trim()
}

function filterParams({ q, status, tag, sort } = {}) {
  const params = {}
  const query = text(unref(q))
  if (query) params.q = query
  const statusValue = text(unref(status)).toLowerCase()
  if (statusValue && statusValue !== 'all') params.status = statusValue
  const tagValue = text(unref(tag))
  if (tagValue) params.tag = tagValue
  const sortValue = text(unref(sort))
  if (sortValue) params.sort = sortValue
  return params
}

/**
 * Query options for one /agents/options page (or an ids lookup). Shared by
 * the hooks below and by callers that fetch imperatively through the query
 * client (AgentProvider), so they share one cache.
 */
export function agentOptionsQueryOptions(params = {}) {
  const normalized = { ...params }
  if (normalized.ids != null) normalized.ids = normalizeIdList(normalized.ids).sort()
  return {
    queryKey: [AGENT_OPTIONS_QUERY_KEY, normalized],
    queryFn: () => api.fetchAgentOptions(normalized),
    shallow: true
  }
}

/**
 * Infinite /agents/options source for NodePicker: server-side search
 * (debounced 250ms), status and tag filters, pages of 50 (≤200). Returns the
 * vue-query result plus `items` (every loaded row), `total` and the
 * debounced `searchQuery` actually sent.
 */
export function useAgentOptions(options = {}) {
  const { hasToken } = useAuthState()
  const searchQuery = useDebouncedRef(() => text(unref(options.q)), options.debounceMs ?? SEARCH_DEBOUNCE_MS)
  const pageSize = computed(() => Number(unref(options.pageSize)) || OPTIONS_DEFAULT_PAGE_SIZE)
  const params = computed(() => ({
    ...filterParams({ q: searchQuery.value, status: options.status, tag: options.tag, sort: options.sort }),
    pageSize: pageSize.value
  }))
  const query = useInfiniteQuery({
    queryKey: computed(() => [AGENT_OPTIONS_QUERY_KEY, 'infinite', params.value]),
    queryFn: ({ pageParam }) => api.fetchAgentOptions({ ...params.value, page: pageParam }),
    initialPageParam: 1,
    getNextPageParam: (lastPage, allPages) => {
      const loaded = allPages.reduce((sum, page) => sum + (page?.items?.length || 0), 0)
      return loaded < (Number(lastPage?.total) || 0) && (lastPage?.items?.length || 0) > 0 ? allPages.length + 1 : undefined
    },
    enabled: computed(() => Boolean(hasToken.value) && (options.enabled === undefined || Boolean(unref(options.enabled)))),
    placeholderData: (previous) => previous,
    shallow: true
  })
  const items = computed(() => (query.data.value?.pages || []).flatMap((page) => page?.items || []))
  const total = computed(() => Number(query.data.value?.pages?.[0]?.total) || 0)
  return Object.assign(query, { items, total, searchQuery })
}

/** Resolve selected agent ids into option rows (chips, labels). */
export function useAgentOptionsByIds(ids, options = {}) {
  const { hasToken } = useAuthState()
  const wanted = computed(() => normalizeIdList(unref(ids)).sort())
  const lookup = computed(() => agentOptionsQueryOptions({ ids: wanted.value, pageSize: Math.min(Math.max(wanted.value.length, 1), 200) }))
  return useQuery({
    queryKey: computed(() => lookup.value.queryKey),
    queryFn: () => lookup.value.queryFn(),
    enabled: computed(() => Boolean(hasToken.value) && wanted.value.length > 0 && (options.enabled === undefined || Boolean(unref(options.enabled)))),
    placeholderData: (previous) => previous,
    shallow: true
  })
}

/** Every agent id matching the filters (select all matching; ≤10000). */
export function fetchAllMatchingAgentIds(filters = {}) {
  return api.fetchAgentOptions({ ...filterParams(filters), idsOnly: true })
}
