// Area: traffic statistics, policies, trends and aggregates.
import { api, isDev, sleep } from './_shared.js'
import { mockAgents } from './_agentFixtures.js'
import { mockServicesOnAgent } from './services.js'
import { mockRelayListenersByAgent } from './relay.js'
import { readMockScenario } from './_scenarios.js'
import { scaleTrafficBytes } from '../../../../scripts/capture/scale.mjs'

const scaleScenario = readMockScenario().scale
const MOCK_CYCLE_START = '2026-05-01T00:00:00Z'
const MOCK_CYCLE_END = '2026-06-01T00:00:00Z'

function mockTransfer(agentId) {
  if (scaleScenario) return scaleTrafficBytes(agentId)
  if (agentId === 'local') return { rx_bytes: 4_625_219_584, tx_bytes: 9_219_637_248 }
  // A busy node that is offline, so the overview shows an interrupted route.
  if (agentId === 'eu-01') return { rx_bytes: 2_310_000_000, tx_bytes: 5_640_000_000 }
  const seed = [...agentId].reduce((sum, char) => sum * 31 + char.charCodeAt(0) >>> 0, 42)
  const rng = createSeededRandom(seed)
  return {
    rx_bytes: Math.round(512_000_000 + rng() * 1_150_000_000),
    tx_bytes: Math.round(950_000_000 + rng() * 3_250_000_000)
  }
}

function getMockStats(agentId) {
  const { rx_bytes: rx, tx_bytes: tx } = mockTransfer(agentId)
  const services = mockServicesOnAgent(agentId)
  const relayListeners = mockRelayListenersByAgent[agentId] || []
  // Falling shares that together stay within the base.
  const bucketMap = (items, rxBase, txBase) => {
    const weights = items.map((_, index) => 1 / (index + 1) ** 1.1)
    const whole = weights.reduce((sum, weight) => sum + weight, 0)
    return Object.fromEntries(items.map((item, index) => [
      String(item.id),
      {
        rx_bytes: Math.floor(rxBase * weights[index] / whole),
        tx_bytes: Math.floor(txBase * weights[index] / whole)
      }
    ]))
  }
  return {
    activeConnections: agentId === 'local' ? '12' : '4',
    totalRequests: agentId === 'local' ? '8.4K' : '1.3K',
    status: '正常 (Mock)',
    traffic: {
      total: { rx_bytes: rx, tx_bytes: tx },
      http: { rx_bytes: Math.floor(rx * 0.62), tx_bytes: Math.floor(tx * 0.66) },
      l4: { rx_bytes: Math.floor(rx * 0.25), tx_bytes: Math.floor(tx * 0.22) },
      relay: { rx_bytes: Math.floor(rx * 0.13), tx_bytes: Math.floor(tx * 0.12) },
      services: bucketMap(services, Math.floor(rx * 0.87), Math.floor(tx * 0.88)),
      relay_listeners: bucketMap(relayListeners, Math.floor(rx * 0.13), Math.floor(tx * 0.12))
    }
  }
}

const blockedFixture = readMockScenario().allHealthy ? '' : 'edge-2'
const mockTrafficPolicies = Object.fromEntries(mockAgents.map((agent) => [
  agent.id,
  {
    agent_id: agent.id,
    direction: agent.id === 'edge-1' ? 'max' : 'both',
    cycle_start_day: 1,
    monthly_quota_bytes: agent.id === 'edge-1' ? 2 * 1024 ** 4 : agent.id === blockedFixture ? 1024 ** 3 : null,
    block_when_exceeded: agent.id === 'edge-1' || agent.id === blockedFixture,
    hourly_retention_days: 180,
    daily_retention_months: 24,
    monthly_retention_months: null
  }
]))

function trafficAccountedBytes(bucket, direction = 'both') {
  const rx = Number(bucket?.rx_bytes) || 0
  const tx = Number(bucket?.tx_bytes) || 0
  switch (direction) {
    case 'rx':
      return rx
    case 'tx':
      return tx
    case 'max':
      return Math.max(rx, tx)
    case 'both':
    default:
      return rx + tx
  }
}

function scopeTypeLabel(scopeType) {
  switch (scopeType) {
    case 'service':
      return 'Service'
    case 'relay_listener':
      return 'Relay'
    default:
      return scopeType
  }
}

function ensureMockTrafficPolicy(agentId) {
  const id = String(agentId || 'local')
  if (!mockTrafficPolicies[id]) {
    mockTrafficPolicies[id] = {
      agent_id: id,
      direction: 'both',
      cycle_start_day: 1,
      monthly_quota_bytes: null,
      block_when_exceeded: false,
      hourly_retention_days: 180,
      daily_retention_months: 24,
      monthly_retention_months: null
    }
  }
  return mockTrafficPolicies[id]
}

function buildMockTrafficSummary(agentId) {
  const id = String(agentId || 'local')
  const policy = ensureMockTrafficPolicy(id)
  const stats = getMockStats(id)
  const total = stats.traffic.total
  const usedBytes = trafficAccountedBytes(total, policy.direction)
  const quota = policy.monthly_quota_bytes
  const remainingBytes = quota == null ? null : Math.max(0, quota - usedBytes)
  const toBreakdown = (scopeType, entries) => Object.entries(entries || {}).map(([scopeID, bucket]) => ({
    scope_type: scopeType,
    scope_id: scopeID,
    rx_bytes: bucket.rx_bytes,
    tx_bytes: bucket.tx_bytes,
    accounted_bytes: trafficAccountedBytes(bucket, policy.direction)
  }))
  return {
    agent_id: id,
    policy: { ...policy },
    cycle_start: MOCK_CYCLE_START,
    cycle_end: MOCK_CYCLE_END,
    rx_bytes: total.rx_bytes,
    tx_bytes: total.tx_bytes,
    accounted_bytes: usedBytes,
    used_bytes: usedBytes,
    monthly_quota_bytes: quota,
    quota_percent: quota ? Math.min(100, (usedBytes / quota) * 100) : 0,
    remaining_bytes: remainingBytes,
    over_quota: quota != null && usedBytes > quota,
    blocked: policy.block_when_exceeded && quota != null && usedBytes > quota,
    aggregates: [
      { scope_type: 'total', scope_id: 'total', ...total, accounted_bytes: usedBytes },
      { scope_type: 'http', scope_id: 'http', ...stats.traffic.http, accounted_bytes: trafficAccountedBytes(stats.traffic.http, policy.direction) },
      { scope_type: 'l4', scope_id: 'l4', ...stats.traffic.l4, accounted_bytes: trafficAccountedBytes(stats.traffic.l4, policy.direction) },
      { scope_type: 'relay', scope_id: 'relay', ...stats.traffic.relay, accounted_bytes: trafficAccountedBytes(stats.traffic.relay, policy.direction) }
    ],
    // Per-service breakdown (scope_type "service"); replaces http_rules/l4_rules.
    services: toBreakdown('service', stats.traffic.services),
    relay_listeners: toBreakdown('relay_listener', stats.traffic.relay_listeners)
  }
}

function buildMockTrafficTrend(agentId, params = {}) {
  const policy = ensureMockTrafficPolicy(agentId)
  const granularity = params.granularity || 'day'
  const hour = 3600000
  const unit = granularity === 'hour' ? hour : hour * 24
  const start = Date.parse(params.from)
  const end = Date.parse(params.to)
  const last = Number.isFinite(end) ? end : Date.parse('2026-05-03T00:00:00Z')
  const requested = Number.isFinite(start) && Number.isFinite(end)
  const month = granularity === 'month'
  const cycle = time => {
    const date = new Date(time)
    return date.getUTCFullYear() * 12 + date.getUTCMonth() - Number(date.getUTCDate() < policy.cycle_start_day)
  }
  const span = month ? cycle(last) - cycle(start) : Math.floor(last / unit) - Math.floor(start / unit)
  const defaultCount = granularity === 'hour' ? 24 : month ? 6 : 14
  // Bound the fixture in case a partially edited date spans many years.
  const count = requested ? Math.max(0, Math.min(span + 1, 1000)) : defaultCount
  return Array.from({ length: count }, (_, index) => {
    const offset = count - index - 1
    const bucketMonth = cycle(last) - offset
    const stamp = month
      ? Date.UTC(Math.floor(bucketMonth / 12), bucketMonth % 12, policy.cycle_start_day)
      : (Math.floor(last / unit) - offset) * unit
    const bucketStart = new Date(stamp).toISOString()
    const scale = requested ? 2 + Math.abs(Math.round(9 * Math.sin(stamp / unit * 0.41))) : index + 1
    const point = {
      agent_id: String(agentId || 'local'),
      scope_type: params.scope_type || '',
      scope_id: params.scope_id || '',
      bucket_start: bucketStart,
      rx_bytes: scale * 1024 * 1024 * 17,
      tx_bytes: scale * 1024 * 1024 * 31
    }
    return {
      ...point,
      accounted_bytes: trafficAccountedBytes(point, policy.direction)
    }
  })
}

export async function fetchAgentStats(agentId) {
  if (isDev) {
    await sleep()
    return getMockStats(agentId)
  }
  const { data } = await api.get(`/agents/${encodeURIComponent(agentId)}/stats`)
  return data.stats
}

export async function fetchTrafficPolicy(agentId) {
  if (isDev) {
    await sleep()
    return { ...ensureMockTrafficPolicy(agentId) }
  }
  const { data } = await api.get(`/agents/${encodeURIComponent(agentId)}/traffic-policy`)
  return data.policy
}

export async function updateTrafficPolicy(agentId, patch = {}) {
  if (isDev) {
    await sleep()
    const current = ensureMockTrafficPolicy(agentId)
    mockTrafficPolicies[String(agentId || 'local')] = {
      ...current,
      ...patch,
      agent_id: String(agentId || current.agent_id || 'local')
    }
    return { ...mockTrafficPolicies[String(agentId || 'local')] }
  }
  const { data } = await api.patch(`/agents/${encodeURIComponent(agentId)}/traffic-policy`, patch)
  return data.policy
}

export async function fetchTrafficSummary(agentId) {
  if (isDev) {
    await sleep()
    return buildMockTrafficSummary(agentId)
  }
  const { data } = await api.get(`/agents/${encodeURIComponent(agentId)}/traffic-summary`)
  return data.summary
}

/** Lightweight per-agent summary, the /traffic-summaries entry shape. */
function buildMockTrafficSummaryLite(agentId) {
  const summary = buildMockTrafficSummary(agentId)
  return {
    used_bytes: summary.used_bytes,
    quota_bytes: summary.monthly_quota_bytes,
    remaining_bytes: summary.remaining_bytes,
    blocked: summary.blocked === true,
    direction: summary.policy?.direction || 'both',
    cycle_start: summary.cycle_start,
    cycle_end: summary.cycle_end
  }
}

/**
 * GET /traffic-summaries?agent_ids=a,b (at most 100 ids per request):
 * { [agentId]: { used_bytes, quota_bytes, remaining_bytes, blocked,
 * direction, cycle_start, cycle_end } }. Unknown agents are left out, as the
 * backend leaves out agents the actor cannot see.
 */
export async function fetchTrafficSummaries(agentIds = []) {
  await sleep(200)
  const known = new Set(mockAgents.map((agent) => String(agent.id)))
  const summaries = {}
  for (const raw of Array.isArray(agentIds) ? agentIds : []) {
    const id = String(raw || '').trim()
    if (!id || !known.has(id) || summaries[id]) continue
    summaries[id] = buildMockTrafficSummaryLite(id)
  }
  return summaries
}

/** Cycle traffic of one service (its entry node's service bucket), as /services items carry it. */
export function mockServiceTrafficUsage(service) {
  const agentId = String(service?.entry_agent_id || '')
  if (!agentId) return null
  const policy = ensureMockTrafficPolicy(agentId)
  const bucket = getMockStats(agentId).traffic.services[String(service.id)]
  return {
    used_bytes: bucket ? trafficAccountedBytes(bucket, policy.direction) : 0,
    cycle_start: MOCK_CYCLE_START,
    cycle_end: MOCK_CYCLE_END
  }
}

export async function fetchTrafficTrend(agentId, params = {}) {
  if (isDev) {
    await sleep()
    return buildMockTrafficTrend(agentId, params)
  }
  const query = new URLSearchParams()
  Object.entries(params || {}).forEach(([key, value]) => {
    if (value != null && value !== '') query.set(key, value)
  })
  const suffix = query.toString() ? `?${query.toString()}` : ''
  const { data } = await api.get(`/agents/${encodeURIComponent(agentId)}/traffic-trend${suffix}`)
  return data.points || []
}

export async function calibrateTraffic(agentId, payload = {}) {
  if (isDev) {
    await sleep()
    const summary = buildMockTrafficSummary(agentId)
    const usedBytes = Number(payload.used_bytes)
    if (Number.isFinite(usedBytes) && usedBytes >= 0) {
      summary.used_bytes = usedBytes
      summary.accounted_bytes = usedBytes
      summary.quota_percent = summary.monthly_quota_bytes ? Math.min(100, (usedBytes / summary.monthly_quota_bytes) * 100) : 0
      summary.remaining_bytes = summary.monthly_quota_bytes == null ? null : Math.max(0, summary.monthly_quota_bytes - usedBytes)
      summary.over_quota = summary.monthly_quota_bytes != null && usedBytes > summary.monthly_quota_bytes
      summary.blocked = summary.policy.block_when_exceeded && summary.over_quota
    }
    return summary
  }
  const { data } = await api.post(`/agents/${encodeURIComponent(agentId)}/traffic-calibration`, payload)
  return data.summary
}

export async function cleanupTraffic(agentId) {
  if (isDev) {
    await sleep()
    return {
      agent_id: String(agentId || 'local'),
      deleted_rows: 42,
      hourly_before: '2026-02-02T00:00:00Z',
      daily_before: '2024-05-01T00:00:00Z'
    }
  }
  const { data } = await api.post(`/agents/${encodeURIComponent(agentId)}/traffic-cleanup`)
  return data.result
}

function createSeededRandom(seed) {
  let s = seed
  return () => {
    s = (s * 16807 + 0) % 2147483647
    return (s - 1) / 2147483646
  }
}

function scaleTrendPoint(point, factor) {
  return {
    ...point,
    rx_bytes: Math.round((Number(point?.rx_bytes) || 0) * factor),
    tx_bytes: Math.round((Number(point?.tx_bytes) || 0) * factor),
    accounted_bytes: Math.round((Number(point?.accounted_bytes) || 0) * factor)
  }
}

// Keep rankings, quota warnings and picker destinations on the same fixture
// fleet. Resolve on demand so removed nodes disappear from the dashboard.
export function mockTrafficAgents() {
  return mockAgents.map(({ id, name }) => {
    const policy = ensureMockTrafficPolicy(id)
    const quota = policy.monthly_quota_bytes
    const used = trafficAccountedBytes(mockTransfer(id), policy.direction)
    return {
      agent_id: id,
      name,
      used_bytes: used,
      quota_bytes: quota,
      remaining_bytes: quota == null ? null : Math.max(0, quota - used),
      direction: policy.direction,
      cycle_start: MOCK_CYCLE_START,
      cycle_end: MOCK_CYCLE_END,
      blocked: policy.block_when_exceeded && quota != null && used > quota
    }
  })
}

export async function fetchTrafficOverview(agentId, granularity) {
  if (isDev) {
    await sleep()
    const seed = agentId ? agentId.split('').reduce((s, c) => s + c.charCodeAt(0), 0) : 42
    let trend
    if (granularity === 'month') {
      const rng = createSeededRandom(seed)
      trend = Array.from({ length: 12 }, (_, i) => {
        const month = String(i + 1).padStart(2, '0')
        return {
          bucket_start: `2026-${month}-01T00:00:00Z`,
          rx_bytes: Math.round(rng() * 800000000 + 200000000),
          tx_bytes: Math.round(rng() * 600000000 + 100000000),
          accounted_bytes: Math.round(rng() * 1000000000 + 500000000)
        }
      })
    } else if (granularity === 'day') {
      const rng = createSeededRandom(seed)
      trend = Array.from({ length: 30 }, (_, i) => {
        const day = String(i + 1).padStart(2, '0')
        return {
          bucket_start: `2026-05-${day}T00:00:00Z`,
          rx_bytes: Math.round(rng() * 80000000 + 20000000),
          tx_bytes: Math.round(rng() * 60000000 + 10000000),
          accounted_bytes: Math.round(rng() * 100000000 + 50000000)
        }
      })
    } else {
      const rng = createSeededRandom(seed)
      trend = Array.from({ length: 24 }, (_, i) => {
        const hour = String(i).padStart(2, '0')
        return {
          bucket_start: `2026-05-05T${hour}:00:00Z`,
          rx_bytes: Math.round(rng() * 80000000 + 20000000),
          tx_bytes: Math.round(rng() * 60000000 + 10000000),
          accounted_bytes: Math.round(rng() * 100000000 + 50000000)
        }
      })
    }
    const agents = mockTrafficAgents().filter(agent => !agentId || agent.agent_id === agentId)
    if (!agents.length) trend = []
    return {
      ok: true,
      agents,
      trend
    }
  }
  const params = new URLSearchParams()
  if (agentId) params.set('agent_id', agentId)
  if (granularity) params.set('granularity', granularity)
  const suffix = params.toString() ? `?${params.toString()}` : ''
  const { data } = await api.get(`/traffic-overview${suffix}`)
  return data
}

export async function fetchTrafficAggregate(agentId, granularity) {
  if (isDev) {
    await sleep()
    const overview = await fetchTrafficOverview(agentId, granularity)
    const selectedAgents = overview.agents || []
    const topRules = selectedAgents.flatMap((agent) => {
      const summary = buildMockTrafficSummary(agent.agent_id)
      const serviceNames = new Map(mockServicesOnAgent(agent.agent_id).map((service) => [String(service.id), service.name]))
      return [
        ...(summary.services || []),
        ...(summary.relay_listeners || [])
      ].map((rule) => {
        const serviceName = rule.scope_type === 'service' ? serviceNames.get(String(rule.scope_id)) : ''
        const label = serviceName || `${scopeTypeLabel(rule.scope_type)} #${rule.scope_id}`
        return {
          ...rule,
          key: `${agent.agent_id}:${rule.scope_type}:${rule.scope_id}`,
          agent_id: agent.agent_id,
          label: agentId ? label : `${agent.name || agent.agent_id} / ${label}`
        }
      })
    }).sort((a, b) => (b.accounted_bytes || 0) - (a.accounted_bytes || 0)).slice(0, 10)
    const topNodes = [...selectedAgents]
      .sort((a, b) => (b.used_bytes || 0) - (a.used_bytes || 0))
      .slice(0, 5)
      .map((agent) => ({
        agent_id: agent.agent_id,
        name: agent.name,
        used_bytes: agent.used_bytes,
        quota_bytes: agent.quota_bytes
      }))
    const categoryTrend = [
      { category: 'service', points: (overview.trend || []).map((p) => scaleTrendPoint(p, 0.85)) },
      { category: 'relay_listener', points: (overview.trend || []).map((p) => scaleTrendPoint(p, 0.15)) }
    ]
    return {
      ...overview,
      category_trend: categoryTrend,
      top_rules: topRules,
      top_nodes: topNodes
    }
  }
  const params = new URLSearchParams()
  if (agentId) params.set('agent_id', agentId)
  if (granularity) params.set('granularity', granularity)
  const suffix = params.toString() ? `?${params.toString()}` : ''
  const { data } = await api.get(`/traffic-aggregate${suffix}`)
  return data
}
