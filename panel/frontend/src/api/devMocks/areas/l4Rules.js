// Area: L4 rules.
import {
  api,
  applyEgressProfileID,
  isDev,
  longRunningRequest,
  normalizeEgressProfileID,
  normalizeLoadBalancingStrategy,
  normalizeRelayLayers,
  paginateMockItems,
  resolveMockListAgentId,
  sleep
} from './_shared.js'
import { mockAgents } from './_agentFixtures.js'
import { buildMockDiagnosticResult, queueMockDiagnosticCompletion } from './tasks.js'

function normalizeL4Backends(rule = {}) {
  if (Array.isArray(rule.backends) && rule.backends.length > 0) {
    return rule.backends
      .map((backend) => ({
        host: String(backend?.host || '').trim(),
        port: Number(backend?.port)
      }))
      .filter((backend) => backend.host && Number.isInteger(backend.port) && backend.port > 0)
  }
  return []
}

function normalizeL4Rule(rule = {}) {
  const rawMode = String(rule.listen_mode || 'tcp').trim().toLowerCase()
  const listenMode = rawMode === 'proxy'
    ? 'proxy'
    : (rawMode === 'tls_sni' ? 'tls_sni' : 'tcp')
  const sniHosts = listenMode === 'tls_sni' && Array.isArray(rule.sni_hosts)
    ? rule.sni_hosts.map((host) => String(host || '').trim()).filter(Boolean)
    : []
  const egressProfileID = normalizeEgressProfileID(rule)
  return {
    ...rule,
    backends: normalizeL4Backends(rule),
    load_balancing: {
      strategy: normalizeLoadBalancingStrategy(rule.load_balancing?.strategy)
    },
    relay_obfs: rule.relay_obfs === true,
    listen_mode: listenMode,
    sni_hosts: sniHosts,
    sni_default: listenMode === 'tls_sni' && rule.sni_default === true,
    proxy_entry_auth: listenMode === 'proxy'
      ? {
          enabled: rule.proxy_entry_auth?.enabled === true,
          username: String(rule.proxy_entry_auth?.username || ''),
          password: String(rule.proxy_entry_auth?.password || '')
        }
      : { enabled: false, username: '', password: '' },
    egress_profile_id: egressProfileID
  }
}

function normalizeL4RulePayload(payload = {}, options = {}) {
  const includeRelayDefaults = options.includeRelayDefaults === true
  const {
    upstream_host,
    upstream_port,
    relay_chain,
    ...rest
  } = payload
  const normalizedPayload = {
    ...rest,
    backends: normalizeL4Backends(payload),
    load_balancing: {
      strategy: normalizeLoadBalancingStrategy(payload.load_balancing?.strategy)
    }
  }
  if (Array.isArray(payload.relay_layers)) {
    normalizedPayload.relay_layers = normalizeRelayLayers(payload.relay_layers)
  } else if (includeRelayDefaults) {
    normalizedPayload.relay_layers = []
  }
  if (payload.relay_obfs != null) {
    normalizedPayload.relay_obfs = payload.relay_obfs === true
  } else if (includeRelayDefaults) {
    normalizedPayload.relay_obfs = false
  }
  return applyEgressProfileID(normalizedPayload, payload)
}

// L4 Rules — seed every mock agent so multi-agent list pages are non-empty.
const L4_SERVICE_TEMPLATES = [
  { protocol: 'tcp', port: 25565, tags: ['game'], strategy: 'round_robin', backendHost: 'game' },
  { protocol: 'udp', port: 3478, tags: ['rtc'], strategy: 'random', backendHost: 'voice' },
  { protocol: 'tcp', port: 3306, tags: ['db', 'mysql'], strategy: 'adaptive', backendHost: 'mysql' },
  { protocol: 'tcp', port: 6379, tags: ['cache', 'redis'], strategy: 'round_robin', backendHost: 'redis' },
  { protocol: 'udp', port: 53, tags: ['dns'], strategy: 'random', backendHost: 'dns' },
  { protocol: 'tcp', port: 22, tags: ['ssh'], strategy: 'adaptive', backendHost: 'bastion' },
  { protocol: 'tcp', port: 1883, tags: ['mqtt', 'iot'], strategy: 'round_robin', backendHost: 'mqtt' },
  { protocol: 'tcp', port: 9092, tags: ['kafka'], strategy: 'adaptive', backendHost: 'kafka' }
]

function generateMockL4Rules(agentId, count, startId) {
  const rules = []
  for (let i = 0; i < count; i++) {
    const tpl = L4_SERVICE_TEMPLATES[i % L4_SERVICE_TEMPLATES.length]
    const port = tpl.port + Math.floor(i / L4_SERVICE_TEMPLATES.length)
    const backendPort = port
    rules.push({
      id: startId + i,
      agent_id: agentId,
      protocol: tpl.protocol,
      listen_host: '0.0.0.0',
      listen_port: port,
      backends: [
        { host: `10.${(i % 20) + 1}.${(i % 50) + 10}.20`, port: backendPort },
        { host: `${tpl.backendHost}.${agentId}.example`, port: backendPort }
      ],
      load_balancing: { strategy: tpl.strategy },
      relay_layers: [],
      relay_obfs: false,
      enabled: i % 6 !== 0,
      tags: [tpl.protocol.toUpperCase(), `:${port}`, ...tpl.tags, agentId]
    })
  }
  return rules
}

const mockL4RulesByAgent = (() => {
  const byAgent = {}
  let nextId = 1
  mockAgents.forEach((agent) => {
    // Keep the original hand-tuned fixtures for the two core agents.
    if (agent.id === 'local') {
      byAgent.local = [
        {
          id: nextId++,
          agent_id: 'local',
          protocol: 'tcp',
          listen_host: '0.0.0.0',
          listen_port: 25565,
          backends: [
            { host: '192.168.1.20', port: 25565 },
            { host: 'game-backup.ddns.example', port: 25565 }
          ],
          load_balancing: { strategy: 'round_robin' },
          relay_layers: [],
          relay_obfs: false,
          enabled: true,
          tags: ['TCP', ':25565', 'game']
        },
        {
          id: nextId++,
          agent_id: 'local',
          protocol: 'tcp',
          listen_mode: 'tls_sni',
          listen_host: '0.0.0.0',
          listen_port: 8443,
          sni_hosts: ['stream.example.com', '*.media.example.com'],
          sni_default: false,
          backends: [
            { host: '192.168.1.30', port: 8443 }
          ],
          load_balancing: { strategy: 'adaptive' },
          relay_layers: [],
          relay_obfs: false,
          enabled: true,
          tags: ['TCP', ':8443', 'tls-sni', 'media']
        },
        {
          id: nextId++,
          agent_id: 'local',
          protocol: 'tcp',
          listen_mode: 'proxy',
          listen_host: '0.0.0.0',
          listen_port: 1080,
          proxy_entry_auth: {
            enabled: true,
            username: 'ops-proxy',
            password: ''
          },
          backends: [],
          load_balancing: { strategy: 'adaptive' },
          relay_layers: [],
          relay_obfs: false,
          enabled: true,
          tags: ['TCP', ':1080', 'proxy']
        },
        ...generateMockL4Rules('local', 2, nextId)
      ]
      nextId += 2
    } else if (agent.id === 'edge-1') {
      byAgent['edge-1'] = [
        {
          id: nextId++,
          agent_id: 'edge-1',
          protocol: 'udp',
          listen_host: '0.0.0.0',
          listen_port: 27015,
          backends: [
            { host: '10.0.0.20', port: 27015 },
            { host: 'game-edge.ddns.example', port: 27015 }
          ],
          load_balancing: { strategy: 'random' },
          relay_layers: [],
          relay_obfs: false,
          enabled: true,
          tags: ['UDP', ':27015', 'game']
        },
        ...generateMockL4Rules('edge-1', 1, nextId)
      ]
      nextId += 1
    } else {
      const count = Math.max(Number(agent.l4_rules_count) || 0, 1)
      byAgent[agent.id] = generateMockL4Rules(agent.id, count, nextId)
      nextId += count
    }
    agent.l4_rules_count = byAgent[agent.id].length
  })
  return byAgent
})()
let mockL4IdCounter = Object.values(mockL4RulesByAgent).reduce(
  (max, rules) => Math.max(max, ...rules.map((rule) => Number(rule.id) || 0)),
  0
)

export async function fetchAllAgentsL4Rules(agentIds) {
  if (isDev) {
    await sleep()
    return agentIds.map((agentId) => ({
      agentId,
      l4Rules: (mockL4RulesByAgent[agentId] || []).map((rule) => normalizeL4Rule(rule))
    }))
  }
  const results = await Promise.allSettled(
    agentIds.map((agentId) =>
      api.get(`/agents/${encodeURIComponent(agentId)}/l4-rules`).then(({ data }) => ({
        agentId,
        l4Rules: (data.rules || []).map((rule) => normalizeL4Rule(rule))
      }))
    )
  )
  return results
    .filter((r) => r.status === 'fulfilled')
    .map((r) => r.value)
}

export async function fetchL4Rules(agentId) {
  if (isDev) { await sleep(); return (mockL4RulesByAgent[agentId] || []).map((rule) => normalizeL4Rule(rule)) }
  const { data } = await api.get(`/agents/${encodeURIComponent(agentId)}/l4-rules`)
  return (data.rules || []).map((rule) => normalizeL4Rule(rule))
}

export async function createL4Rule(agentId, payload) {
  const normalizedPayload = normalizeL4RulePayload(payload, { includeRelayDefaults: true })
  if (isDev) {
    await sleep()
    const item = normalizeL4Rule({ ...normalizedPayload, id: ++mockL4IdCounter })
    mockL4RulesByAgent[agentId] = mockL4RulesByAgent[agentId] || []
    mockL4RulesByAgent[agentId].push(item)
    return item
  }
  const { data } = await api.post(`/agents/${encodeURIComponent(agentId)}/l4-rules`, normalizedPayload, longRunningRequest)
  return normalizeL4Rule(data.rule)
}

export async function updateL4Rule(agentId, id, payload) {
  const normalizedPayload = normalizeL4RulePayload(payload)
  if (isDev) {
    await sleep()
    const list = mockL4RulesByAgent[agentId] || []
    const idx = list.findIndex((r) => r.id === id)
    if (idx !== -1) {
      list[idx] = normalizeL4Rule({ ...list[idx], ...normalizedPayload })
      return list[idx]
    }
    return null
  }
  const { data } = await api.put(`/agents/${encodeURIComponent(agentId)}/l4-rules/${id}`, normalizedPayload, longRunningRequest)
  return normalizeL4Rule(data.rule)
}

export async function deleteL4Rule(agentId, id) {
  if (isDev) {
    await sleep()
    const list = mockL4RulesByAgent[agentId] || []
    const idx = list.findIndex((r) => r.id === id)
    if (idx !== -1) return list.splice(idx, 1)[0]
    return null
  }
  const { data } = await api.delete(`/agents/${encodeURIComponent(agentId)}/l4-rules/${id}`, longRunningRequest)
  return data.rule
}

export async function diagnoseL4Rule(agentId, ruleId) {
  if (isDev) {
    await sleep(250)
    const task = buildMockDiagnosticResult('l4_tcp', Number(ruleId))
    task.agent_id = String(agentId)
    task.state = 'running'
    queueMockDiagnosticCompletion(agentId, task)
    return { ok: true, task_id: task.id, task }
  }
  const { data } = await api.post(`/agents/${encodeURIComponent(agentId)}/l4-rules/${encodeURIComponent(ruleId)}/diagnose`, {}, longRunningRequest)
  return data
}

function listMockL4Rules(agentId) {
  if (agentId) {
    return (mockL4RulesByAgent[agentId] || []).map((rule) => ({
      ...normalizeL4Rule(rule),
      agent_id: String(rule.agent_id || agentId)
    }))
  }
  return Object.entries(mockL4RulesByAgent).flatMap(([id, rules]) =>
    (rules || []).map((rule) => ({
      ...normalizeL4Rule(rule),
      agent_id: String(rule.agent_id || id)
    }))
  )
}

export async function fetchL4RulesPage(params = {}) {
  await sleep()
  const agentId = resolveMockListAgentId(params)
  return paginateMockItems(listMockL4Rules(agentId), params)
}

export { mockL4RulesByAgent, normalizeL4Rule }
