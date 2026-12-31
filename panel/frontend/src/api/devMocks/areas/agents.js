// Area: agents (list, paged list, options, rename, update, apply, delete).
import { api, isDev, longRunningRequest, mockTagFacet, parseMockIdList, sleep, wantsMockTagFacet } from './_shared.js'
import { mockAgents } from './_agentFixtures.js'
import { removeMockServicesOfAgent } from './services.js'
import { normalizeAgentList, normalizeAgentSummary } from '../../serviceReferences.js'
import { AGENT_LIST_STATUSES, normalizeAgentOption } from '../../listContracts.js'
import { agentSyncStatus, getAgentStatus } from '../../../utils/agentHelpers.js'
import { withServiceUsage } from './serviceUsage.js'

/** Ids of the mock fleet (the DEV request log describes per-node fan-out with them). */
export function mockAgentIds() {
  return mockAgents.map((agent) => agent.id)
}

export const MAX_AGENT_OPTIONS_PAGE_SIZE = 200
export const MAX_AGENT_OPTION_IDS = 10000

/** Panel status of an agent, as service.AgentListStatus computes it. */
export function mockAgentListStatus(agent) {
  return getAgentStatus(agent)
}

function matchesConditions(agent, params, now) {
  if (params.connection && agent.status !== params.connection) return false
  if (params.upgrade && agentMatchesStatus(agent, 'upgrade') !== (String(params.upgrade) === '1')) return false
  if (params.offline_for) {
    const last = Date.parse(agent.last_seen_at)
    if (agent.status !== 'offline' || !Number.isFinite(last) || now - last < params.offline_for * 1000) return false
  }
  if (!params.sync) return true
  const sync = agentSyncStatus(agent)
  return params.sync === 'synced' ? sync === 'online' && agent.current_revision > 0 : sync === params.sync
}

function agentMatchesStatus(agent, status) {
  if (status === 'upgrade') return Boolean(String(agent?.config_blocked || '').trim())
  return mockAgentListStatus(agent) === status
}

function agentHost(agent) {
  if (agent?.ddns_domain) return agent.ddns_domain
  if (agent?.agent_url) {
    try {
      return new URL(agent.agent_url).hostname
    } catch {
      // fall through to the reported address
    }
  }
  return agent?.last_seen_ip || ''
}

function agentMatchesQuery(agent, q) {
  if (!q) return true
  if (q.startsWith('#id=')) return agent.id === q.slice(4).trim()
  const needle = q.toLowerCase()
  return [agent.id, agent.name, agent.agent_url, agent.ddns_domain, agent.last_seen_ip, ...(agent.tags || [])]
    .some((value) => value && String(value).toLowerCase().includes(needle))
}

const AGENT_SORTS = {
  name: (a, b) => String(a.name || '').toLowerCase().localeCompare(String(b.name || '').toLowerCase()),
  id: (a, b) => a.id.localeCompare(b.id),
  status: (a, b) => mockAgentListStatus(a).localeCompare(mockAgentListStatus(b)),
  web_services_count: (a, b) => (a.services_count?.web || 0) - (b.services_count?.web || 0),
  port_services_count: (a, b) => (a.services_count?.port || 0) - (b.services_count?.port || 0),
  services_count: (a, b) => ((a.services_count?.web || 0) + (a.services_count?.port || 0)) - ((b.services_count?.web || 0) + (b.services_count?.port || 0)),
  last_seen_at: (a, b) => (a.is_local ? Infinity : Date.parse(a.last_seen_at || '') || 0) - (b.is_local ? Infinity : Date.parse(b.last_seen_at || '') || 0)
}

function byNameThenId(a, b) {
  return AGENT_SORTS.name(a, b) || a.id.localeCompare(b.id)
}

/**
 * Mirrors service.FilterAgentList: q/mode/tag/ids filter first, counts (all
 * plus each status and upgrade) follow every filter except status, then the
 * status filter, sort (field or -field; ties by name) and paging apply.
 * facets=tags counts tags over every filter except tag.
 */
function filterMockAgents(params = {}, { defaultPageSize = 20, maxPageSize = 100, defaultSort = '' } = {}) {
  const q = String(params.q ?? '').trim()
  const status = String(params.status ?? '').trim().toLowerCase()
  const mode = String(params.mode ?? '').trim()
  const tag = String(params.tag ?? '').trim()
  const ids = parseMockIdList(params.ids)
  const wanted = ids.length ? new Set(ids) : null
  const counts = Object.fromEntries(['all', ...AGENT_LIST_STATUSES].map((key) => [key, 0]))
  const matched = []
  const facetAgents = []
  const now = Date.now()
  for (const agent of mockAgents) {
    if (wanted && !wanted.has(agent.id)) continue
    if (mode && agent.mode !== mode) continue
    if (!matchesConditions(agent, params, now)) continue
    if (!agentMatchesQuery(agent, q)) continue
    if (!status || agentMatchesStatus(agent, status)) facetAgents.push(agent)
    if (tag && !(agent.tags || []).includes(tag)) continue
    counts.all += 1
    counts[mockAgentListStatus(agent)] += 1
    if (String(agent.config_blocked || '').trim()) counts.upgrade += 1
    if (status && !agentMatchesStatus(agent, status)) continue
    matched.push(agent)
  }
  const order = String(params.sort || defaultSort).trim()
  const compare = AGENT_SORTS[order.replace(/^-/, '')]
  if (compare) {
    const desc = order.startsWith('-')
    matched.sort((a, b) => (desc ? compare(b, a) : compare(a, b)) || byNameThenId(a, b))
  }
  const pageNum = Number(params.page)
  const page = Number.isInteger(pageNum) && pageNum > 0 ? pageNum : 1
  const sizeNum = Number(params.pageSize ?? params.page_size)
  const pageSize = Math.min(Number.isInteger(sizeNum) && sizeNum > 0 ? sizeNum : defaultPageSize, maxPageSize)
  const start = (page - 1) * pageSize
  const result = { matched, items: matched.slice(start, start + pageSize), total: matched.length, page, page_size: pageSize, counts }
  if (wantsMockTagFacet(params.facets)) result.facets = { tags: mockTagFacet(facetAgents) }
  return result
}

/** GET /agents in paged mode: { items, total, page, page_size, counts } (+ facets with facets=tags). */
export async function fetchAgentsPage(params = {}) {
  await sleep(250)
  const result = filterMockAgents(params)
  const page = {
    items: normalizeAgentList(withServiceUsage(result.items, 'agent')),
    total: result.total,
    page: result.page,
    page_size: result.page_size,
    counts: result.counts
  }
  if (result.facets) page.facets = result.facets
  return page
}

function agentOption(agent) {
  const platform = agent.platform || (agent.runtime_package_platform ? `${agent.runtime_package_platform}/${agent.runtime_package_arch || 'amd64'}` : '')
  return {
    id: agent.id,
    name: agent.name || agent.id,
    platform,
    status: mockAgentListStatus(agent),
    online: String(agent.status || '').toLowerCase() !== 'offline',
    mode: agent.mode || '',
    tags: Array.isArray(agent.tags) ? [...agent.tags] : [],
    host: agentHost(agent),
    last_seen: agent.last_seen_at || ''
  }
}

/**
 * GET /agents/options: { items:[{id,name,status,online,mode,tags,host,
 * last_seen}], total, page, page_size } sorted by name; ids=a,b resolves
 * selected agents; ids_only returns { ids, total, truncated } (≤10000).
 */
export async function fetchAgentOptions(params = {}) {
  await sleep(150)
  if (params.idsOnly === true || params.ids_only === true || params.ids_only === '1') {
    const result = filterMockAgents({ ...params, page: 1, pageSize: mockAgents.length || 1 }, { maxPageSize: Number.MAX_SAFE_INTEGER, defaultSort: 'name' })
    const ids = result.matched.slice(0, MAX_AGENT_OPTION_IDS).map((agent) => agent.id)
    return { ids, total: result.total, truncated: result.total > ids.length }
  }
  const result = filterMockAgents(params, { defaultPageSize: 50, maxPageSize: MAX_AGENT_OPTIONS_PAGE_SIZE, defaultSort: 'name' })
  return { items: result.items.map((agent) => normalizeAgentOption(agentOption(agent))), total: result.total, page: result.page, page_size: result.page_size }
}

/** Full agent list (GET /agents without list params). Pages use fetchAgentsPage/fetchAgentOptions. */
export async function fetchAgents() {
  if (isDev) {
    await sleep()
    return normalizeAgentList(withServiceUsage(mockAgents, 'agent'))
  }
  const { data } = await api.get('/agents')
  return normalizeAgentList(data.agents)
}

export async function applyConfig(agentId) {
  if (isDev) {
    await sleep(1200)
    if (agentId === 'local') {
      return { ok: true, message: 'applied' }
    }
    return { ok: true, message: 'waiting for heartbeat' }
  }
  const { data } = await api.post(
    `/agents/${encodeURIComponent(agentId)}/apply`,
    {},
    longRunningRequest
  )
  return data
}

export async function deleteAgent(agentId) {
  if (isDev) {
    await sleep()
    const index = mockAgents.findIndex((agent) => agent.id === agentId)
    if (index !== -1) {
      const removed = mockAgents.splice(index, 1)[0]
      removeMockServicesOfAgent(agentId)
      return removed
    }
    return null
  }
  const { data } = await api.delete(`/agents/${encodeURIComponent(agentId)}`)
  return data.agent
}

export async function renameAgent(agentId, newName) {
  if (isDev) {
    await sleep()
    const agent = mockAgents.find((a) => a.id === agentId)
    if (agent) agent.name = newName
    return agent
  }
  const { data } = await api.patch(`/agents/${encodeURIComponent(agentId)}`, { name: newName })
  return data.agent
}

export async function updateAgent(agentId, payload = {}) {
  if (isDev) {
    await sleep()
    const agent = mockAgents.find((a) => a.id === agentId)
    if (!agent) throw new Error('节点不存在')
    if (Object.prototype.hasOwnProperty.call(payload, 'name')) {
      agent.name = String(payload.name || '').trim()
    }
    if (Object.prototype.hasOwnProperty.call(payload, 'outbound_proxy_url')) {
      agent.outbound_proxy_url = String(payload.outbound_proxy_url || '').trim()
    }
    if (Object.prototype.hasOwnProperty.call(payload, 'download_relay_listener_id')) {
      agent.download_relay_listener_id = Number(payload.download_relay_listener_id) || 0
    }
    if (Object.hasOwn(payload, 'desired_version') && agent.version_lock_supported) {
      agent.desired_version = payload.desired_version
      agent.desired_revision++
      agent.desired_package_sha256 = agent.desired_version ? agent.runtime_package_sha256 : 'b607011f'.repeat(8)
      agent.package_sync_status = agent.desired_package_sha256 === agent.runtime_package_sha256 ? 'aligned' : 'pending'
    }
    if (Array.isArray(payload.tags)) agent.tags = [...payload.tags]
    if (payload.ddns_config) {
      const config = payload.ddns_config
      agent.ddns_config = { ...config, ipv4: { ...config.ipv4 }, ipv6: { ...config.ipv6 } }
      agent.ddns_domain = String(config.domain || '').trim()
    }
    if (Object.prototype.hasOwnProperty.call(payload, 'traffic_stats_interval')) {
      agent.traffic_stats_interval = String(payload.traffic_stats_interval || '').trim()
    }
    return normalizeAgentSummary({ ...agent })
  }
  const { data } = await api.patch(`/agents/${encodeURIComponent(agentId)}`, payload)
  return data.agent
}
