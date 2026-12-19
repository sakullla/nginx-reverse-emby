import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useDebouncedRef } from './useDebouncedRef'

const STORAGE_KEY = 'agent-list-view'

const AGENT_VIEWS = new Set(['list', 'monitor'])

/** Sort fields GET /agents (paged mode) understands. */
export const AGENT_SORT_FIELDS = Object.freeze([
  'last_seen_at',
  'name',
  'services_count',
  'web_services_count',
  'port_services_count'
])

// @deprecated sort keys from older links map onto the service-count fields.
const LEGACY_SORT_FIELDS = Object.freeze({
  http_rules_count: 'web_services_count',
  l4_rules_count: 'port_services_count'
})

// Unknown or missing values fall back to the caller's default view.
export function normalizeAgentView(value, fallback = 'monitor') {
  const raw = Array.isArray(value) ? value[0] : value
  const normalized = String(raw || '').trim().toLowerCase()
  return AGENT_VIEWS.has(normalized) ? normalized : fallback
}

function firstQueryValue(value) {
  const raw = Array.isArray(value) ? value[0] : value
  return raw == null ? '' : String(raw)
}

export function normalizeAgentSortField(value) {
  const raw = firstQueryValue(value).trim()
  const mapped = LEGACY_SORT_FIELDS[raw] || raw
  return AGENT_SORT_FIELDS.includes(mapped) ? mapped : 'last_seen_at'
}

function normalizeSortOrder(value) {
  return firstQueryValue(value).trim().toLowerCase() === 'asc' ? 'asc' : 'desc'
}

/** sort field + order → the server's `sort` value (`field` or `-field`). */
export function agentSortParam(field, order) {
  const key = normalizeAgentSortField(field)
  return order === 'asc' ? key : `-${key}`
}

/**
 * URL-backed filter, sort and view state of the nodes list. Filtering,
 * sorting and paging happen on the server (GET /agents in paged mode); this
 * hook only owns the inputs: `listParams` is what the page sends, with the
 * search debounced (250ms) so typing does not fire one request per key.
 *
 * `defaultView` picks the view for first visits and unknown values: the nodes
 * page passes 'list' (compact rows) and keeps the card grid ('monitor') as the
 * optional view.
 */
export function useAgentFilters({ defaultView = 'monitor', debounceMs } = {}) {
  const route = useRoute()
  const router = useRouter()
  const fallbackView = AGENT_VIEWS.has(defaultView) ? defaultView : 'monitor'

  // View preference (monitor/list) from the URL, then the stored choice.
  const view = ref(normalizeAgentView(route.query.view || localStorage.getItem(STORAGE_KEY), fallbackView))
  watch(view, (v) => {
    const normalized = normalizeAgentView(v, fallbackView)
    if (normalized !== v) {
      view.value = normalized
      return
    }
    localStorage.setItem(STORAGE_KEY, normalized)
    syncQuery({ view: normalized })
  })

  const statusFilter = ref(firstQueryValue(route.query.status))
  const modeFilter = ref(firstQueryValue(route.query.mode))
  const tagFilter = ref(firstQueryValue(route.query.tag))
  const sortField = ref(normalizeAgentSortField(route.query.sort))
  const sortOrder = ref(normalizeSortOrder(route.query.order))
  const searchQuery = ref(firstQueryValue(route.query.search))
  const debouncedSearch = useDebouncedRef(() => searchQuery.value.trim(), debounceMs)

  function syncQuery(overrides = {}) {
    const query = { ...route.query }
    const entries = {
      status: statusFilter.value,
      mode: modeFilter.value,
      tag: tagFilter.value,
      search: searchQuery.value.trim()
    }
    for (const [key, value] of Object.entries(entries)) {
      if (value) query[key] = value
      else delete query[key]
    }
    query.view = view.value
    query.sort = sortField.value
    query.order = sortOrder.value
    Object.assign(query, overrides)
    router.replace({ query })
  }

  watch([statusFilter, modeFilter, tagFilter, sortField, sortOrder, searchQuery], () => {
    syncQuery()
  })

  const sortParam = computed(() => agentSortParam(sortField.value, sortOrder.value))

  /** Server-side list inputs (page and page size are owned by the page). */
  const listParams = computed(() => ({
    q: debouncedSearch.value,
    status: statusFilter.value,
    mode: modeFilter.value,
    tag: tagFilter.value,
    sort: sortParam.value
  }))

  const hasActiveFilters = computed(() =>
    !!statusFilter.value || !!modeFilter.value || !!tagFilter.value || !!searchQuery.value.trim()
  )

  function clearFilters() {
    statusFilter.value = ''
    modeFilter.value = ''
    tagFilter.value = ''
    searchQuery.value = ''
    debouncedSearch.cancel()
    debouncedSearch.value = ''
  }

  function toggleSortOrder() {
    sortOrder.value = sortOrder.value === 'asc' ? 'desc' : 'asc'
  }

  return {
    view,
    statusFilter,
    modeFilter,
    tagFilter,
    sortField,
    sortOrder,
    searchQuery,
    debouncedSearch,
    sortParam,
    listParams,
    hasActiveFilters,
    clearFilters,
    toggleSortOrder
  }
}
