import { computed, unref } from 'vue'
import { useInfiniteQuery, useQuery } from '@tanstack/vue-query'
import * as api from '../api'
import { useAuthState } from '../context/useAuthState'
import { isAllAgentsFilter, normalizeAgentFilter } from '../utils/agentFilter.js'
import { SEARCH_DEBOUNCE_MS, useDebouncedRef } from './useDebouncedRef'

/**
 * Certificate picker cache entries live under ['certificates', 'options', ...],
 * so certificate mutations (which invalidate ['certificates']) refresh them.
 */
export const CERTIFICATE_OPTIONS_QUERY_KEY = ['certificates', 'options']
/** GET /certificates caps page_size at 100. */
export const CERTIFICATE_OPTIONS_PAGE_SIZE = 50
const CERTIFICATE_OPTIONS_MAX_PAGE_SIZE = 100

function text(value) {
  return value == null ? '' : String(value).trim()
}

function scopeAgent(value) {
  const agent = normalizeAgentFilter(unref(value))
  return agent && !isAllAgentsFilter(agent) ? agent : ''
}

/** Certificates keyed by id, first occurrence kept (ids are global). */
function uniqueById(items) {
  const seen = new Set()
  const out = []
  for (const item of items) {
    const key = String(item?.id ?? '')
    if (!key || seen.has(key)) continue
    seen.add(key)
    out.push(item)
  }
  return out
}

function getNextOptionsPageParam(lastPage, allPages) {
  const loaded = allPages.reduce((sum, page) => sum + (page?.items?.length || 0), 0)
  return loaded < (Number(lastPage?.total) || 0) && (lastPage?.items?.length || 0) > 0 ? allPages.length + 1 : undefined
}

/** Prefetch page 1 of /certificates into the shared infinite cache on picker intent. */
export function prefetchCertificateOptions(queryClient, options = {}) {
  if (!queryClient || typeof queryClient.prefetchInfiniteQuery !== 'function') return Promise.resolve()
  const pageSize = Math.min(Number(unref(options.pageSize)) || CERTIFICATE_OPTIONS_PAGE_SIZE, CERTIFICATE_OPTIONS_MAX_PAGE_SIZE)
  const params = { pageSize, sort: 'domain' }
  const q = text(unref(options.q))
  if (q) params.q = q
  const agent = scopeAgent(options.agentId)
  if (agent) params.agentId = agent
  return queryClient.prefetchInfiniteQuery({
    queryKey: [...CERTIFICATE_OPTIONS_QUERY_KEY, 'infinite', params],
    queryFn: ({ pageParam }) => api.fetchCertificatesPage({ ...params, page: pageParam }),
    initialPageParam: 1,
    getNextPageParam: getNextOptionsPageParam
  }).catch(() => {})
}

/**
 * Infinite certificate source for CertificatePicker over the paged
 * GET /certificates: server-side search (debounced 250ms; "#id=N" is exact)
 * over id, domain, status, usage, node and tags, an optional node scope
 * (agentId), sorted by domain, pages of 50 (≤100).
 * Returns the vue-query result plus `items`, `total` and `searchQuery`.
 */
export function useCertificateOptions(options = {}) {
  const { hasToken } = useAuthState()
  const searchQuery = useDebouncedRef(() => text(unref(options.q)), options.debounceMs ?? SEARCH_DEBOUNCE_MS)
  const pageSize = computed(() => Math.min(Number(unref(options.pageSize)) || CERTIFICATE_OPTIONS_PAGE_SIZE, CERTIFICATE_OPTIONS_MAX_PAGE_SIZE))
  const params = computed(() => {
    const params = { pageSize: pageSize.value, sort: 'domain' }
    if (searchQuery.value) params.q = searchQuery.value
    const agent = scopeAgent(options.agentId)
    if (agent) params.agentId = agent
    return params
  })
  const query = useInfiniteQuery({
    queryKey: computed(() => [...CERTIFICATE_OPTIONS_QUERY_KEY, 'infinite', params.value]),
    queryFn: ({ pageParam }) => api.fetchCertificatesPage({ ...params.value, page: pageParam }),
    initialPageParam: 1,
    getNextPageParam: getNextOptionsPageParam,
    enabled: computed(() => Boolean(hasToken.value) && (options.queryEnabled === undefined || Boolean(unref(options.queryEnabled)))),
    placeholderData: (previous) => previous,
    shallow: true
  })
  const items = computed(() => uniqueById((query.data.value?.pages || []).flatMap((page) => page?.items || [])))
  const total = computed(() => Number(query.data.value?.pages?.[0]?.total) || 0)
  return Object.assign(query, { items, total, searchQuery })
}

/**
 * Resolve one selected certificate id into its row (chip and filter chip
 * labels) with an exact "#id=N" lookup on every node. data is the row or null.
 */
export function useCertificateOptionById(id, options = {}) {
  const { hasToken } = useAuthState()
  const wanted = computed(() => {
    const number = Number(unref(id))
    return Number.isInteger(number) && number > 0 ? number : null
  })
  return useQuery({
    queryKey: computed(() => [...CERTIFICATE_OPTIONS_QUERY_KEY, { id: wanted.value }]),
    queryFn: async () => {
      const page = await api.fetchCertificatesPage({ q: `#id=${wanted.value}`, page: 1, pageSize: 1 })
      return (page?.items || []).find((item) => String(item?.id) === String(wanted.value)) || null
    },
    enabled: computed(() => Boolean(hasToken.value) && wanted.value !== null && (options.enabled === undefined || Boolean(unref(options.enabled)))),
    shallow: true
  })
}
