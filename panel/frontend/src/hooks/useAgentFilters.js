import { computed, onScopeDispose, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { getAgentStatus } from '../utils/agentHelpers.js'

const STORAGE_KEY = 'agent-list-view'

const AGENT_VIEWS = new Set(['list', 'monitor'])

// Unknown or missing values fall back to the caller's default view.
function normalizeAgentView(value, fallback = 'monitor') {
  const raw = Array.isArray(value) ? value[0] : value
  const normalized = String(raw || '').trim().toLowerCase()
  return AGENT_VIEWS.has(normalized) ? normalized : fallback
}

function lastSeenAtMinuteTime(agent) {
  const time = new Date(agent.last_seen_at || 0).getTime()
  return Number.isNaN(time) ? 0 : Math.floor(time / 60000)
}

function lastSeenAtRecencyRank(agent, nowMs) {
  const time = new Date(agent.last_seen_at || 0).getTime()
  if (Number.isNaN(time)) return 0
  const minutesAgo = Math.floor((nowMs - time) / 60000)
  if (minutesAgo < 1) return 4
  if (minutesAgo < 5) return 3
  if (minutesAgo < 15) return 2
  if (minutesAgo < 60) return 1
  return 0
}

// services_count {web, port} replaces http_rules_count / l4_rules_count;
// the legacy fields are read only when an agent lacks services_count.
function webServicesCount(agent) {
  return Number(agent?.services_count?.web ?? agent?.http_rules_count) || 0
}

function portServicesCount(agent) {
  return Number(agent?.services_count?.port ?? agent?.l4_rules_count) || 0
}

function totalServicesCount(agent) {
  return webServicesCount(agent) + portServicesCount(agent)
}

function arraysShallowEqual(a, b) {
  if (a === b) return true
  if (!a || !b || a.length !== b.length) return false
  for (let i = 0; i < a.length; i++) {
    if (a[i] !== b[i]) return false
  }
  return true
}

// `defaultView` picks the view for first visits and unknown values: the nodes
// page passes 'list' (compact rows) and keeps the card grid ('monitor') as the
// optional view.
export function useAgentFilters(agentsRef, { defaultView = 'monitor' } = {}) {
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

  // Filters
  const statusFilter = ref(route.query.status || '')
  const modeFilter = ref(route.query.mode || '')
  const tagFilter = ref(route.query.tag || '')

  // Sort
  const sortField = ref(route.query.sort || 'last_seen_at')
  const sortOrder = ref(route.query.order || 'desc')

  // Search
  const searchQuery = ref(Array.isArray(route.query.search) ? route.query.search[0] : (route.query.search || ''))

  // Reactive wall-clock for time-dependent recency buckets.
  // Updated every minute so last_seen_at ordering stays fresh while the page is open.
  const now = ref(Date.now())
  const nowInterval = setInterval(() => {
    now.value = Date.now()
  }, 60000)
  onScopeDispose(() => clearInterval(nowInterval))

  // Sync filters/sort to URL query
  function syncQuery(overrides = {}) {
    const query = { ...route.query }

    // Remove cleared filter keys so stale values don't persist
    if (!statusFilter.value) delete query.status
    else query.status = statusFilter.value

    if (!modeFilter.value) delete query.mode
    else query.mode = modeFilter.value

    if (!tagFilter.value) delete query.tag
    else query.tag = tagFilter.value

    if (!searchQuery.value.trim()) delete query.search
    else query.search = searchQuery.value.trim()

    query.view = view.value
    query.sort = sortField.value
    query.order = sortOrder.value

    Object.assign(query, overrides)

    // Remove empty values
    Object.keys(query).forEach(key => {
      if (!query[key] && key !== 'sort' && key !== 'order' && key !== 'view') {
        delete query[key]
      }
    })
    router.replace({ query })
  }

  watch([statusFilter, modeFilter, tagFilter, sortField, sortOrder, searchQuery], () => {
    syncQuery()
  }, { deep: true })

  // Available tags from all agents
  const availableTags = computed(() => {
    const agents = agentsRef.value || []
    const tagSet = new Set()
    agents.forEach(a => {
      if (Array.isArray(a.tags)) {
        a.tags.forEach(tag => tagSet.add(tag))
      }
    })
    return Array.from(tagSet).sort()
  })

  // Filtered + sorted agents
  let previousFilteredAgents = []
  const filteredAgents = computed(() => {
    let result = [...(agentsRef.value || [])]

    // Apply search
    const raw = searchQuery.value.trim()
    if (raw) {
      const idMatch = raw.match(/^#id=(\S+)$/)
      if (idMatch) {
        result = result.filter(a => String(a.id) === idMatch[1])
      } else {
        const q = raw.toLowerCase()
        result = result.filter(a =>
          String(a.name || '').toLowerCase().includes(q) ||
          String(a.agent_url || '').toLowerCase().includes(q) ||
          String(a.ddns_domain || '').toLowerCase().includes(q) ||
          String(a.last_seen_ip || '').toLowerCase().includes(q) ||
          (a.tags || []).some(tag => String(tag).toLowerCase().includes(q))
        )
      }
    }

    // Apply status filter
    if (statusFilter.value) {
      result = result.filter(a => getAgentStatus(a) === statusFilter.value)
    }

    // Apply mode filter
    if (modeFilter.value) {
      result = result.filter(a => a.mode === modeFilter.value)
    }

    // Apply tag filter
    if (tagFilter.value) {
      result = result.filter(a => (a.tags || []).includes(tagFilter.value))
    }

    // Apply sort. Primary key follows direction; name/id ties always stay
    // ascending so equal last-seen / rule-count rows never reshuffle.
    const direction = sortOrder.value === 'asc' ? 1 : -1
    result.sort((a, b) => {
      let comparison = 0
      switch (sortField.value) {
        case 'name':
          comparison = String(a.name || '').localeCompare(String(b.name || ''), undefined, {
            numeric: true,
            sensitivity: 'base'
          })
          break
        case 'services_count':
          comparison = totalServicesCount(a) - totalServicesCount(b)
          break
        // web/port service counts; http_rules_count / l4_rules_count are the
        // @deprecated sort keys AgentFilterBar still sends (F5 renames them).
        case 'web_services_count':
        case 'http_rules_count':
          comparison = webServicesCount(a) - webServicesCount(b)
          break
        case 'port_services_count':
        case 'l4_rules_count':
          comparison = portServicesCount(a) - portServicesCount(b)
          break
        case 'last_seen_at':
        default:
          if (view.value === 'monitor') {
            comparison = lastSeenAtRecencyRank(a, now.value) - lastSeenAtRecencyRank(b, now.value)
          } else {
            comparison = lastSeenAtMinuteTime(a) - lastSeenAtMinuteTime(b)
          }
          if (comparison === 0) {
            comparison = totalServicesCount(a) - totalServicesCount(b)
          }
          break
      }
      if (comparison !== 0) return comparison * direction

      const byName = String(a.name || '').localeCompare(String(b.name || ''), undefined, {
        numeric: true,
        sensitivity: 'base'
      })
      if (byName !== 0) return byName
      return String(a.id || '').localeCompare(String(b.id || ''), undefined, {
        numeric: true,
        sensitivity: 'base'
      })
    })

    if (arraysShallowEqual(previousFilteredAgents, result)) {
      return previousFilteredAgents
    }
    previousFilteredAgents = result
    return result
  })

  const hasActiveFilters = computed(() =>
    !!statusFilter.value || !!modeFilter.value || !!tagFilter.value || !!searchQuery.value.trim()
  )

  function clearFilters() {
    statusFilter.value = ''
    modeFilter.value = ''
    tagFilter.value = ''
    searchQuery.value = ''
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
    availableTags,
    filteredAgents,
    hasActiveFilters,
    clearFilters,
    toggleSortOrder
  }
}
