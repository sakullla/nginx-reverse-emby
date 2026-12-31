import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useDebouncedRef } from './useDebouncedRef'
import { AGENT_LIST_STATUSES, agentConditions } from '../api/listContracts'

const STORAGE_KEY = 'agent-list-view'

const AGENT_VIEWS = new Set(['list', 'monitor'])

/** Sort fields GET /agents (paged mode) understands. */
export const AGENT_SORT_FIELDS = Object.freeze([
  'status',
  'last_seen_at',
  'name',
  'services_count',
  'web_services_count',
  'port_services_count'
])

/**
 * Ascending status puts failed, then offline nodes first across all pages
 * (then online, then syncing).
 */
export const DEFAULT_AGENT_SORT = Object.freeze({ field: 'status', order: 'asc' })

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
  return AGENT_SORT_FIELDS.includes(mapped) ? mapped : DEFAULT_AGENT_SORT.field
}

/** Order a field starts with when the user picks it. */
export function defaultAgentSortOrder(field) {
  return field === 'status' || field === 'name' ? 'asc' : 'desc'
}

function normalizePage(value) {
  const page = Number(firstQueryValue(value))
  return Number.isSafeInteger(page) && page > 0 ? page : 1
}

function normalizeStatus(value) {
  const status = firstQueryValue(value).toLowerCase()
  return AGENT_LIST_STATUSES.includes(status) ? status : ''
}

function readConditions(query) {
  return agentConditions({
    connection: firstQueryValue(query.connection),
    sync: firstQueryValue(query.sync),
    upgrade: firstQueryValue(query.needs_upgrade),
    offline_for: firstQueryValue(query.offline_for)
  })
}

// A link without a usable sort gets the default sort whatever its order says.
// Links that name a field but no order keep meaning descending.
function readSort(query) {
  const raw = firstQueryValue(query.sort).trim()
  const field = LEGACY_SORT_FIELDS[raw] || raw
  if (!AGENT_SORT_FIELDS.includes(field)) return { ...DEFAULT_AGENT_SORT }
  const order = firstQueryValue(query.order).trim().toLowerCase()
  if (order === 'asc' || order === 'desc') return { field, order }
  return { field, order: field === 'status' ? 'asc' : 'desc' }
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

  const listPath = route.path
  function readView(query) {
    let preferred = ''
    try { preferred = localStorage.getItem(STORAGE_KEY) } catch { /* private browser */ }
    return normalizeAgentView(query.view || preferred, fallbackView)
  }

  const view = ref(readView(route.query))
  const page = ref(normalizePage(route.query.page))
  const statusFilter = ref(normalizeStatus(route.query.status))
  const conditions = ref(readConditions(route.query))
  const modeFilter = ref(firstQueryValue(route.query.mode))
  const tagFilter = ref(firstQueryValue(route.query.tag))
  const initialSort = readSort(route.query)
  const sortField = ref(initialSort.field)
  const sortOrder = ref(initialSort.order)
  const searchQuery = ref(firstQueryValue(route.query.search))
  const debouncedSearch = useDebouncedRef(() => searchQuery.value.trim(), debounceMs)

  watch(view, (value) => {
    const normalized = normalizeAgentView(value, fallbackView)
    if (value !== normalized) view.value = normalized
    try { localStorage.setItem(STORAGE_KEY, normalized) } catch { /* URL still works */ }
  })

  // Preserve the page across layout changes and polling. A new filter or
  // sort starts over when it reaches the request, including debounced search.
  watch([statusFilter, conditions, modeFilter, tagFilter, sortField, sortOrder, debouncedSearch], () => {
    page.value = 1
  }, { flush: 'sync' })

  // Also follow a new link to this list while it is already mounted. Apply
  // the requested page last, after changes that normally reset pagination.
  watch(() => route.query, (query) => {
    if (route.path !== listPath) return
    view.value = readView(query)
    statusFilter.value = normalizeStatus(query.status)
    const next = readConditions(query)
    if (Object.keys(next).some(key => conditions.value[key] !== next[key])) conditions.value = next
    modeFilter.value = firstQueryValue(query.mode)
    tagFilter.value = firstQueryValue(query.tag)
    const sort = readSort(query)
    sortField.value = sort.field
    sortOrder.value = sort.order
    const search = firstQueryValue(query.search)
    if (searchQuery.value.trim() !== search.trim()) {
      searchQuery.value = search
      debouncedSearch.cancel()
      debouncedSearch.value = search.trim()
    }
    page.value = normalizePage(query.page)
  })

  watch([statusFilter, conditions, modeFilter, tagFilter, sortField, sortOrder, searchQuery, view, page], () => {
    if (route.path !== listPath) return
    const query = { ...route.query }
    const urlSort = readSort(query)
    const entries = {
      status: statusFilter.value,
      connection: conditions.value.connection,
      sync: conditions.value.sync,
      needs_upgrade: conditions.value.upgrade,
      offline_for: conditions.value.offline_for,
      mode: modeFilter.value,
      tag: tagFilter.value,
      search: searchQuery.value.trim(),
      page: page.value > 1 ? String(page.value) : ''
    }
    if (Object.entries(entries).every(([key, value]) => firstQueryValue(query[key]) === value)
      && firstQueryValue(query.view) === view.value
      && urlSort.field === sortField.value
      && urlSort.order === sortOrder.value) return
    for (const [key, value] of Object.entries(entries)) {
      if (value) query[key] = value
      else delete query[key]
    }
    query.view = view.value
    query.sort = sortField.value
    query.order = sortOrder.value
    router.replace({ query })
  })

  const sortParam = computed(() => agentSortParam(sortField.value, sortOrder.value))

  /** Server-side filters and sort. Pagination uses the page ref directly. */
  const listParams = computed(() => ({
    q: debouncedSearch.value,
    status: statusFilter.value,
    ...Object.fromEntries(Object.entries(conditions.value).filter(([, value]) => value)),
    mode: modeFilter.value,
    tag: tagFilter.value,
    sort: sortParam.value
  }))

  const hasActiveFilters = computed(() =>
    !!statusFilter.value || Object.values(conditions.value).some(Boolean) ||
    !!modeFilter.value || !!tagFilter.value || !!searchQuery.value.trim()
  )

  function clearFilters() {
    statusFilter.value = ''
    conditions.value = readConditions({})
    modeFilter.value = ''
    tagFilter.value = ''
    searchQuery.value = ''
    debouncedSearch.cancel()
    debouncedSearch.value = ''
  }

  return {
    view,
    page,
    statusFilter,
    conditions,
    modeFilter,
    tagFilter,
    sortField,
    sortOrder,
    searchQuery,
    debouncedSearch,
    sortParam,
    listParams,
    hasActiveFilters,
    clearFilters
  }
}
