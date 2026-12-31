import { computed, unref } from 'vue'
import { useQuery } from '@tanstack/vue-query'
import * as api from '../api'
import { useAuthState } from '../context/useAuthState'
import { buildAgentListParams } from '../api/listContracts.js'

/**
 * Server-paged agent list (GET /agents with list params): q, status, mode,
 * tag, sort, page, pageSize and facets ('tags'). Data is { items, total,
 * page, page_size, counts: { all, online, offline, failed, pending, upgrade } }
 * plus facets: { tags: { tag: count } } with facets 'tags'; counts follow
 * every filter except status, the tag facet every filter except tag. Only
 * the visible page polls (pass refetchInterval). Cached under
 * ['agents', 'page', params], so agent mutations that invalidate ['agents']
 * refresh it.
 */
export function useAgentsPage(options = {}) {
  const { hasToken } = useAuthState()
  const params = computed(() => buildAgentListParams({
    page: unref(options.page),
    pageSize: unref(options.pageSize),
    q: unref(options.q),
    status: unref(options.status),
    connection: unref(options.connection),
    offline_for: unref(options.offlineFor),
    sync: unref(options.sync),
    upgrade: unref(options.upgrade),
    mode: unref(options.mode),
    tag: unref(options.tag),
    sort: unref(options.sort),
    facets: unref(options.facets)
  }))
  return useQuery({
    queryKey: computed(() => ['agents', 'page', params.value]),
    queryFn: () => api.fetchAgentsPage({ ...params.value, pageSize: params.value.page_size }),
    enabled: computed(() => Boolean(hasToken.value) && (options.enabled === undefined || Boolean(unref(options.enabled)))),
    refetchInterval: options.refetchInterval,
    placeholderData: (previous) => previous,
    shallow: true
  })
}
