// Shared helpers for the DEV mock runtime: axios client for non-mock calls,
// latency simulation, mock flags, payload normalizers and list pagination.
import axios from 'axios'
import { clearAuthToken } from '../../authState.js'


const isDev = import.meta.env.DEV
const sleep = (ms = 500) => new Promise((resolve) => setTimeout(resolve, ms))
const SYSTEM_RELAY_CA_TAG = 'system:relay-ca'
const SYSTEM_RELAY_TUNNEL_TAG = 'system:auto-relay-tunnel'
const SUPPORTED_LOAD_BALANCING_STRATEGIES = new Set(['adaptive', 'round_robin', 'random'])

function isEnglishLocale() {
  try {
    return typeof localStorage !== 'undefined' && localStorage.getItem('nre_locale') === 'en-US'
  } catch {
    return false
  }
}

function readDevMockFlags() {
  if (!isDev || typeof window === 'undefined') return {}
  try {
    return JSON.parse(localStorage.getItem('panel_dev_mock_flags') || '{}')
  } catch {
    return {}
  }
}

function createDevUnauthorizedError() {
  return new Error('401 Unauthorized')
}

const api = axios.create({
  baseURL: '/panel-api',
  timeout: 10000,
  headers: {
    'Content-Type': 'application/json'
  }
})

const longRunningRequest = {
  timeout: 0
}

api.interceptors.request.use((config) => {
  if (!config.headers['X-Panel-Token']) {
    const token = localStorage.getItem('panel_token')
    if (token) {
      config.headers['X-Panel-Token'] = token
    }
  }
  return config
})

api.interceptors.response.use(
  (response) => response,
  (error) => {
    const status = error.response?.status
    if (status === 401) {
      clearAuthToken()
    }
    const message = error.response?.data?.message || error.message || '请求失败'
    const details = error.response?.data?.details
    const err = new Error(details ? `${message}: ${details}` : message)
    err.response = error.response
    err.status = status
    return Promise.reject(err)
  }
)

function normalizeLoadBalancingStrategy(value) {
  const strategy = String(value || '').trim().toLowerCase()
  return SUPPORTED_LOAD_BALANCING_STRATEGIES.has(strategy) ? strategy : 'adaptive'
}

function normalizeRelayLayers(value) {
  if (!Array.isArray(value)) return []
  return value
    .map((layer) => Array.isArray(layer)
      ? layer.map((id) => Number(id)).filter((id) => Number.isInteger(id) && id > 0)
      : [])
    .filter((layer) => layer.length > 0)
}

function normalizeEgressProfileID(payload = {}) {
  const id = Number(payload.egress_profile_id)
  return Number.isInteger(id) && id > 0 ? id : undefined
}

function normalizeExplicitEgressProfileID(payload = {}) {
  if (!Object.prototype.hasOwnProperty.call(payload, 'egress_profile_id')) return undefined
  if (payload.egress_profile_id === '' || payload.egress_profile_id == null) return undefined
  const id = Number(payload.egress_profile_id)
  return Number.isInteger(id) && id >= 0 ? id : undefined
}

function applyEgressProfileID(normalizedPayload, payload = {}) {
  const explicitID = normalizeExplicitEgressProfileID(payload)
  if (explicitID != null) {
    normalizedPayload.egress_profile_id = explicitID
    return normalizedPayload
  }
  const id = normalizeEgressProfileID(payload)
  if (id) {
    normalizedPayload.egress_profile_id = id
  } else {
    delete normalizedPayload.egress_profile_id
  }
  return normalizedPayload
}

// ---------------------------------------------------------------------------
// Paginated list APIs used by resource list pages in DEV mode.
// These keep the SPA off /panel-api/* when no control plane is running.
// ---------------------------------------------------------------------------

function resolveMockListAgentId(params = {}) {
  const raw = params.agentId != null ? params.agentId : params.agentFilter
  if (raw == null || raw === '' || raw === '__all__' || raw === 'all' || raw === '*') {
    return null
  }
  return String(raw).trim() || null
}

function resolveMockListPagination(params = {}) {
  const pageNum = Number(params.page)
  const sizeNum = Number(params.pageSize)
  return {
    page: Number.isInteger(pageNum) && pageNum > 0 ? pageNum : 1,
    pageSize: Number.isInteger(sizeNum) && sizeNum > 0 ? sizeNum : 20,
    q: params.q == null ? '' : String(params.q).trim().toLowerCase()
  }
}

/**
 * Build a search haystack for mock list filtering.
 * Mirrors backend matchesListQuery field coverage and deliberately omits
 * technical defaults (e.g. L4 listen_mode always "tcp") that would make
 * protocol search match every row.
 */
function mockItemSearchText(item) {
  if (!item || typeof item !== 'object') return ''
  const parts = []
  const push = (value) => {
    if (value == null || value === '') return
    if (Array.isArray(value)) {
      value.forEach(push)
      return
    }
    if (typeof value === 'object') return
    parts.push(String(value))
  }

  push(item.id)
  push(item.name)
  push(item.domain)
  push(item.protocol)
  push(item.listen_host)
  push(item.listen_port)
  push(item.frontend_url)
  push(item.public_host)
  push(item.public_port)
  push(item.bind_hosts)
  push(item.agent_id)
  push(item.agent_name)
  push(item.status)
  push(item.usage)
  push(item.interface_name)
  push(item.addresses)
  push(item.tags)
  if (Array.isArray(item.backends)) {
    for (const backend of item.backends) {
      push(backend?.host)
      push(backend?.port)
      push(backend?.url)
    }
  }
  return parts.join(' ').toLowerCase()
}

function mockItemMatchesQuery(item, q) {
  if (!q) return true
  return mockItemSearchText(item).includes(q)
}

/** Comma list or array of ids → trimmed, de-duplicated strings. */
function parseMockIdList(value) {
  const raw = Array.isArray(value) ? value : String(value ?? '').split(',')
  return [...new Set(raw.map((item) => String(item ?? '').trim()).filter(Boolean))]
}

/**
 * Sort by `field` or `-field` with the given accessors; ties keep the id
 * order. Unknown fields keep the input order.
 */
function sortMockItems(items, order, accessors = {}) {
  const raw = String(order || '').trim()
  if (!raw) return items
  const desc = raw.startsWith('-')
  const accessor = accessors[raw.replace(/^-/, '')]
  if (typeof accessor !== 'function') return items
  const compare = (left, right) => {
    const a = accessor(left)
    const b = accessor(right)
    if (typeof a === 'number' && typeof b === 'number') return a - b
    return String(a ?? '').toLowerCase().localeCompare(String(b ?? '').toLowerCase())
  }
  return [...items].sort((left, right) => {
    const primary = desc ? compare(right, left) : compare(left, right)
    if (primary) return primary
    return String(left?.id ?? '').localeCompare(String(right?.id ?? ''), undefined, { numeric: true })
  })
}

/**
 * Exact id search: q "#id=N" matches the item id only (handled server-side
 * by the backend list endpoints so total and paging stay correct).
 */
function mockExactIdQuery(q) {
  const match = /^#id=(\S+)$/i.exec(String(q || '').trim())
  return match ? match[1] : null
}

/** facets ('tags', ['tags'] or 'tags,x') asks for the tag facet. */
function wantsMockTagFacet(value) {
  const raw = Array.isArray(value) ? value : String(value ?? '').split(',')
  return raw.some((item) => String(item ?? '').trim().toLowerCase() === 'tags')
}

/** Tag counts over the items (each tag once per item), like service.TagFacet. */
function mockTagFacet(items) {
  const counts = {}
  for (const item of items || []) {
    for (const tag of new Set(Array.isArray(item?.tags) ? item.tags : [])) {
      const value = String(tag ?? '').trim()
      if (value) counts[value] = (counts[value] || 0) + 1
    }
  }
  return counts
}

/**
 * Filters (q or "#id=N", enabled, status, params.filter, then tags — any
 * of, exact), sorts and pages mock list items. With facets=tags the result
 * carries facets.tags, counted over every filter except tags (as the
 * backend list endpoints do).
 */
function paginateMockItems(items, params = {}) {
  const { page, pageSize, q } = resolveMockListPagination(params)
  let filtered = Array.isArray(items) ? items : []
  const exactId = mockExactIdQuery(q)
  if (exactId != null) {
    filtered = filtered.filter((item) => String(item?.id) === exactId)
  } else if (q) {
    filtered = filtered.filter((item) => mockItemMatchesQuery(item, q))
  }
  if (typeof params.enabled === 'boolean') {
    filtered = filtered.filter((item) => Boolean(item?.enabled) === params.enabled)
  }
  const status = params.status == null ? '' : String(params.status).trim().toLowerCase()
  if (status) {
    filtered = filtered.filter((item) => String(item?.status || '').trim().toLowerCase() === status)
  }
  if (typeof params.filter === 'function') {
    filtered = filtered.filter(params.filter)
  }
  const facets = wantsMockTagFacet(params.facets) ? { tags: mockTagFacet(filtered) } : null
  const tags = parseMockIdList(params.tags)
  if (tags.length) {
    filtered = filtered.filter((item) => Array.isArray(item?.tags) && item.tags.some((tag) => tags.includes(String(tag))))
  }
  if (params.sort && params.sortAccessors) {
    filtered = sortMockItems(filtered, params.sort, params.sortAccessors)
  }
  const total = filtered.length
  const start = (page - 1) * pageSize
  const result = {
    items: filtered.slice(start, start + pageSize),
    total,
    page,
    page_size: pageSize
  }
  if (facets) result.facets = facets
  return result
}

export {
  isDev,
  isEnglishLocale,
  sleep,
  SYSTEM_RELAY_CA_TAG,
  SYSTEM_RELAY_TUNNEL_TAG,
  readDevMockFlags,
  createDevUnauthorizedError,
  api,
  longRunningRequest,
  normalizeLoadBalancingStrategy,
  normalizeRelayLayers,
  normalizeEgressProfileID,
  applyEgressProfileID,
  resolveMockListAgentId,
  resolveMockListPagination,
  mockItemSearchText,
  mockExactIdQuery,
  parseMockIdList,
  sortMockItems,
  wantsMockTagFacet,
  mockTagFacet,
  paginateMockItems
}
