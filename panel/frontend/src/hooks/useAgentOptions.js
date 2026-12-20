import { computed, ref, unref, watch } from 'vue'
import { useInfiniteQuery, useQuery, useQueryClient } from '@tanstack/vue-query'
import * as api from '../api'
import { useAuthState } from '../context/useAuthState'
import { OPTIONS_DEFAULT_PAGE_SIZE, normalizeIdList } from '../api/listContracts.js'
import { SEARCH_DEBOUNCE_MS, useDebouncedRef } from './useDebouncedRef'

/** Every /agents/options cache entry lives under this key root. */
export const AGENT_OPTIONS_QUERY_KEY = 'agent-options'
const DEFAULT_CACHE_FRESH_MS = 30_000
const LOCALLY_FILTERABLE_STATUSES = new Set(['', 'all', 'online', 'offline'])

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

function getNextOptionsPageParam(lastPage, allPages) {
  const loaded = allPages.reduce((sum, page) => sum + (page?.items?.length || 0), 0)
  return loaded < (Number(lastPage?.total) || 0) && (lastPage?.items?.length || 0) > 0 ? allPages.length + 1 : undefined
}

function isCompleteSinglePage(data, pageSize) {
  const pages = data?.pages
  if (!Array.isArray(pages) || pages.length !== 1) return false
  const firstPage = pages[0]
  if (!firstPage || !Array.isArray(firstPage.items)) return false
  const total = Number(firstPage.total)
  if (!Number.isFinite(total) || total < 0) return false
  return total <= pageSize && firstPage.items.length >= total
}

function isLocallyFilterableStatus(status) {
  return LOCALLY_FILTERABLE_STATUSES.has(status)
}

function matchesAgentOption(item, { q, status, tag }) {
  if (!item) return false
  if (status && status !== 'all') {
    const itemStatus = text(item.status).toLowerCase() || (item.online === false ? 'offline' : 'online')
    if (itemStatus !== status) return false
  }
  if (tag) {
    if (!Array.isArray(item.tags) || !item.tags.includes(tag)) return false
  }
  if (q) {
    if (q.startsWith('#id=')) {
      return text(item.id) === q.slice(4).trim()
    }
    const needle = q.toLowerCase()
    const fields = [item.id, item.name, item.host, ...(Array.isArray(item.tags) ? item.tags : [])]
    if (!fields.some((value) => value != null && String(value).toLowerCase().includes(needle))) return false
  }
  return true
}

function isFreshCacheQuery(query, staleTimeMs) {
  if (!query || query.state.status !== 'success' || query.state.isInvalidated) return false
  const updatedAt = Number(query.state.dataUpdatedAt) || 0
  if (!updatedAt) return false
  return Date.now() - updatedAt < staleTimeMs
}

function extractAgentOptionItems(data) {
  if (!data || typeof data !== 'object') return []
  if (Array.isArray(data.items)) return data.items
  if (Array.isArray(data.pages)) return data.pages.flatMap((page) => (Array.isArray(page?.items) ? page.items : []))
  return []
}

/**
 * Scan fresh cached /agents/options queries for specific agent ids so pickers
 * and workbench lookups can reuse already-loaded rows instead of issuing
 * redundant ?ids=... round-trips right after an option is selected.
 */
export function findCachedAgentOptions(queryClient, ids) {
  const result = new Map()
  if (!queryClient) return result
  const wanted = new Set(normalizeIdList(ids))
  if (!wanted.size) return result

  const defaultStale = Number(queryClient.getDefaultOptions?.()?.queries?.staleTime)
  const staleTimeMs = Number.isFinite(defaultStale) && defaultStale > 0 ? defaultStale : DEFAULT_CACHE_FRESH_MS
  const queries = queryClient.getQueryCache?.().findAll({ queryKey: [AGENT_OPTIONS_QUERY_KEY] }) || []

  for (const query of queries) {
    if (!isFreshCacheQuery(query, staleTimeMs)) continue
    const keyMeta = query.queryKey?.[query.queryKey.length - 1]
    if (keyMeta && typeof keyMeta === 'object' && (keyMeta.idsOnly || keyMeta.status === 'upgrade')) continue
    for (const item of extractAgentOptionItems(query.state.data)) {
      const id = text(item?.id)
      if (!id || !wanted.has(id) || result.has(id)) continue
      result.set(id, item)
      if (result.size === wanted.size) return result
    }
  }
  return result
}

/**
 * Prefetch the first page of /agents/options into the shared infinite query
 * cache (used on picker hover/focus intent and workbench mount). Respects
 * staleTime and deduplicates in-flight requests.
 */
export function prefetchAgentOptions(queryClient, options = {}) {
  if (!queryClient || typeof queryClient.prefetchInfiniteQuery !== 'function') return Promise.resolve()
  const pageSize = Number(unref(options.pageSize)) || OPTIONS_DEFAULT_PAGE_SIZE
  const params = {
    ...filterParams({ q: options.q, status: options.status, tag: options.tag, sort: options.sort }),
    pageSize
  }
  return queryClient.prefetchInfiniteQuery({
    queryKey: [AGENT_OPTIONS_QUERY_KEY, 'infinite', params],
    queryFn: ({ pageParam }) => api.fetchAgentOptions({ ...params, page: pageParam }),
    initialPageParam: 1,
    getNextPageParam: getNextOptionsPageParam
  }).catch(() => {})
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
 * (debounced 250ms), status and tag filters, pages of 50 (≤200). When the
 * unfiltered base scope fits in a single page (total <= pageSize), subsequent
 * status/tag/search refinements filter the cached page locally with zero
 * debounce and zero network round-trips while keeping server-side pagination
 * intact for larger fleets.
 */
export function useAgentOptions(options = {}) {
  const { hasToken } = useAuthState()
  const queryClient = useQueryClient()
  const rawSearch = computed(() => text(unref(options.q)))
  const rawStatus = computed(() => text(unref(options.status)).toLowerCase())
  const rawTag = computed(() => text(unref(options.tag)))
  const baseTag = computed(() => text(unref(options.baseTag)))
  const searchQuery = useDebouncedRef(() => rawSearch.value, options.debounceMs ?? SEARCH_DEBOUNCE_MS)
  const pageSize = computed(() => Number(unref(options.pageSize)) || OPTIONS_DEFAULT_PAGE_SIZE)

  const baseParams = computed(() => ({
    ...filterParams({ tag: baseTag.value, sort: options.sort }),
    pageSize: pageSize.value
  }))
  const serverParams = computed(() => ({
    ...filterParams({ q: searchQuery.value, status: rawStatus.value, tag: rawTag.value, sort: options.sort }),
    pageSize: pageSize.value
  }))

  const baseSinglePageReady = ref(false)
  function syncBaseReadyFromCache() {
    const cached = queryClient?.getQueryData?.([AGENT_OPTIONS_QUERY_KEY, 'infinite', baseParams.value])
    baseSinglePageReady.value = isCompleteSinglePage(cached, pageSize.value)
  }
  syncBaseReadyFromCache()
  watch(baseParams, syncBaseReadyFromCache)
  watch(() => unref(options.enabled), (enabled) => {
    if (enabled) syncBaseReadyFromCache()
  })

  const canFilterLocally = computed(() => (
    baseSinglePageReady.value && isLocallyFilterableStatus(rawStatus.value)
  ))
  const effectiveParams = computed(() => (canFilterLocally.value ? baseParams.value : serverParams.value))
  const isBaseQuery = computed(() => (
    canFilterLocally.value
    || (!searchQuery.value && (!rawStatus.value || rawStatus.value === 'all') && rawTag.value === baseTag.value)
  ))

  const query = useInfiniteQuery({
    queryKey: computed(() => [AGENT_OPTIONS_QUERY_KEY, 'infinite', effectiveParams.value]),
    queryFn: ({ pageParam }) => api.fetchAgentOptions({ ...effectiveParams.value, page: pageParam }),
    initialPageParam: 1,
    getNextPageParam: getNextOptionsPageParam,
    enabled: computed(() => Boolean(hasToken.value) && (options.enabled === undefined || Boolean(unref(options.enabled)))),
    placeholderData: (previous) => previous,
    shallow: true
  })

  watch([() => query.data?.value, () => query.isPlaceholderData?.value, isBaseQuery], ([data, isPlaceholder, onBase]) => {
    if (!onBase || isPlaceholder || !data) return
    baseSinglePageReady.value = isCompleteSinglePage(data, pageSize.value)
  }, { immediate: true })

  const rawItems = computed(() => (query.data?.value?.pages || []).flatMap((page) => page?.items || []))
  const serverTotal = computed(() => Number(query.data?.value?.pages?.[0]?.total) || 0)

  const items = computed(() => {
    if (!canFilterLocally.value) return rawItems.value
    return rawItems.value.filter((item) => matchesAgentOption(item, {
      q: rawSearch.value,
      status: rawStatus.value,
      tag: rawTag.value
    }))
  })
  const total = computed(() => (canFilterLocally.value ? items.value.length : serverTotal.value))
  const hasNextPage = computed(() => (canFilterLocally.value ? false : Boolean(query.hasNextPage?.value)))

  return {
    ...query,
    items,
    total,
    hasNextPage,
    searchQuery: computed(() => (canFilterLocally.value ? rawSearch.value : searchQuery.value)),
    isLocalFilter: canFilterLocally
  }
}

/** Resolve selected agent ids into option rows (chips, labels), reusing fresh cache hits first. */
export function useAgentOptionsByIds(ids, options = {}) {
  const { hasToken } = useAuthState()
  const queryClient = useQueryClient()
  const isEnabled = computed(() => options.enabled === undefined || Boolean(unref(options.enabled)))
  const wanted = computed(() => normalizeIdList(unref(ids)).sort())
  const cachedMap = computed(() => {
    // Re-evaluate when enabled flips on or the wanted id set changes.
    if (!isEnabled.value || !wanted.value.length) return new Map()
    return findCachedAgentOptions(queryClient, wanted.value)
  })
  const missingIds = computed(() => wanted.value.filter((id) => !cachedMap.value.has(id)))
  const lookup = computed(() => agentOptionsQueryOptions({
    ids: missingIds.value,
    pageSize: Math.min(Math.max(missingIds.value.length, 1), 200)
  }))
  const query = useQuery({
    queryKey: computed(() => lookup.value.queryKey),
    queryFn: () => lookup.value.queryFn(),
    enabled: computed(() => Boolean(hasToken.value) && isEnabled.value && missingIds.value.length > 0),
    placeholderData: (previous) => previous,
    shallow: true
  })
  const data = computed(() => {
    if (!wanted.value.length) return query.data?.value
    const fetchedById = new Map()
    for (const item of query.data?.value?.items || []) {
      const id = text(item?.id)
      if (id) fetchedById.set(id, item)
    }
    const items = []
    for (const id of wanted.value) {
      const item = fetchedById.get(id) || cachedMap.value.get(id)
      if (item) items.push(item)
    }
    if (!items.length && !query.data?.value) return undefined
    return { items, total: items.length, page: 1, page_size: items.length }
  })
  return { ...query, data }
}

/** Every agent id matching the filters (select all matching; ≤10000). */
export function fetchAllMatchingAgentIds(filters = {}) {
  return api.fetchAgentOptions({ ...filterParams(filters), idsOnly: true })
}
