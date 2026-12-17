// Area: HTTP rules.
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

const serviceTypes = [
  { name: 'emby', port: 8096, tags: ['emby', 'media'] },
  { name: 'jellyfin', port: 8096, tags: ['jellyfin', 'media'] },
  { name: 'plex', port: 32400, tags: ['plex', 'media'] },
  { name: 'navidrome', port: 4533, tags: ['music', 'navidrome'] },
  { name: 'nextcloud', port: 8443, tags: ['cloud', 'nextcloud'] },
  { name: 'gitea', port: 3000, tags: ['git', 'gitea'] },
  { name: 'jenkins', port: 8080, tags: ['ci', 'jenkins'] },
  { name: 'grafana', port: 3000, tags: ['monitor', 'grafana'] },
  { name: 'prometheus', port: 9090, tags: ['monitor', 'prometheus'] },
  { name: 'portainer', port: 9443, tags: ['docker', 'portainer'] },
  { name: 'traefik', port: 8080, tags: ['proxy', 'traefik'] },
  { name: 'minio', port: 9001, tags: ['storage', 'minio'] },
  { name: 'vaultwarden', port: 80, tags: ['password', 'vaultwarden'] },
  { name: 'homeassistant', port: 8123, tags: ['iot', 'home'] },
  { name: 'pihole', port: 80, tags: ['dns', 'pihole'] },
  { name: 'syncthing', port: 8384, tags: ['sync', 'syncthing'] },
  { name: 'code-server', port: 8080, tags: ['ide', 'vscode'] },
  { name: 'uptime-kuma', port: 3001, tags: ['monitor', 'uptime'] },
  { name: 'wikijs', port: 3000, tags: ['wiki', 'docs'] },
  { name: 'bookstack', port: 80, tags: ['wiki', 'bookstack'] },
]

const domains = [
  'homelab.mydomain.com',
  'services.internal.company.io',
  'infra.production.aws.cloud',
  'apps.staging.devops.net',
  'cluster.k8s.platform.local'
]

const envPrefixes = ['prod', 'staging', 'dev', 'test', '']

function generateMockRules(count) {
  const rules = []
  for (let i = 1; i <= count; i++) {
    const svc = serviceTypes[i % serviceTypes.length]
    const domain = domains[i % domains.length]
    const env = envPrefixes[i % envPrefixes.length]
    const instance = Math.floor(i / serviceTypes.length) || ''
    const envPrefix = env ? `${env}.` : ''
    const subdomain = `${svc.name}${instance}.${envPrefix}proxy`
    const ip = `192.168.${Math.floor(i / 50) + 1}.${(i % 50) + 10}`
    const rule = {
      id: i,
      frontend_url: `https://${subdomain}.${domain}`,
      backends: [{ url: `http://${ip}:${svc.port}` }],
      load_balancing: { strategy: 'adaptive' },
      enabled: i % 7 !== 0,
      tags: [...svc.tags, i % 3 === 0 ? 'https' : 'http'],
      proxy_redirect: true,
      pass_proxy_headers: true,
      user_agent: '',
      custom_headers: [],
      relay_layers: [],
      relay_obfs: false
    }
    if (i === 1) {
      rule.redirect_http_to_https = true
      rule.redirect_http_status = 301
      rule.http3_enabled = true
      rule.rillight_acceleration = true
      rule.security_headers = {
        hsts: true,
        hsts_max_age: 31536000,
        hsts_include_subdomains: true,
        hsts_preload: false,
        x_frame_options: 'SAMEORIGIN',
        referrer_policy: 'strict-origin-when-cross-origin'
      }
    } else if (i === 2) {
      rule.redirect_http_to_https = true
      rule.redirect_http_status = 308
      rule.http3_enabled = true
      rule.basic_auth = {
        enabled: true,
        realm: 'Admin Portal',
        users: [{ username: 'ops', has_password: true }]
      }
      rule.cors = {
        enabled: true,
        allow_origins: ['https://app.example.com'],
        allow_methods: ['GET', 'POST', 'OPTIONS'],
        allow_headers: ['Authorization', 'Content-Type'],
        expose_headers: [],
        max_age: 600,
        allow_credentials: false
      }
    } else if (i === 3) {
      rule.http3_enabled = false
      rule.upstream_tls = {
        insecure_skip_verify: true,
        server_name: 'origin.internal'
      }
      rule.timeouts = {
        dial_ms: 5000,
        tls_handshake_ms: 5000,
        response_header_ms: 15000
      }
    }
    rules.push(rule)
  }
  return rules
}

function normalizeHttpBackends(rule = {}) {
  if (Array.isArray(rule.backends) && rule.backends.length > 0) {
    return rule.backends
      .map((backend) => {
        if (backend?.kind === 'plugin_provider') {
          const instanceId = String(backend?.plugin_provider?.instance_id || '').trim()
          const providerId = String(backend?.plugin_provider?.provider_id || '').trim()
          if (!instanceId || !providerId) return null
          return {
            kind: 'plugin_provider',
            plugin_provider: { instance_id: instanceId, provider_id: providerId }
          }
        }
        const url = String(backend?.url || '').trim()
        return url ? { url } : null
      })
      .filter(Boolean)
  }
  return []
}

function normalizeHttpRule(rule = {}) {
  const egressProfileID = normalizeEgressProfileID(rule)
  return {
    ...rule,
    backends: normalizeHttpBackends(rule),
    load_balancing: {
      strategy: normalizeLoadBalancingStrategy(rule.load_balancing?.strategy)
    },
    relay_obfs: rule.relay_obfs === true,
    egress_profile_id: egressProfileID
  }
}

function normalizeHttpRulePayloadObject(payload = {}, options = {}) {
  const includeRelayDefaults = options.includeRelayDefaults === true
  const { backend_url, relay_chain, ...rest } = payload
  const normalizedPayload = {
    ...rest,
    frontend_url: String(payload.frontend_url || '').trim(),
    backends: normalizeHttpBackends(payload),
    load_balancing: {
      strategy: normalizeLoadBalancingStrategy(payload.load_balancing?.strategy)
    },
    tags: payload.tags != null ? payload.tags : undefined,
    enabled: payload.enabled !== false,
    rillight_acceleration: payload.rillight_acceleration === true,
    proxy_redirect: payload.proxy_redirect !== false,
    pass_proxy_headers: payload.pass_proxy_headers === true,
    user_agent: String(payload.user_agent || ''),
    custom_headers: Array.isArray(payload.custom_headers) ? payload.custom_headers : []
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

// Seed HTTP rules for every mock agent so "全部节点" and regional filters
// show non-empty lists. IDs are unique across agents for list-key stability.
const mockRulesByAgent = (() => {
  const byAgent = {}
  let nextId = 1
  mockAgents.forEach((agent, agentIndex) => {
    const count = Math.max(
      0,
      Number(agent.http_rules_count) || (agent.id === 'local' ? 100 : agent.id === 'edge-1' ? 30 : agent.id === 'edge-2' ? 15 : 0)
    )
    // Keep the original denser fixtures for the three hand-tuned agents.
    const ruleCount = agent.id === 'local'
      ? 100
      : agent.id === 'edge-1'
        ? 30
        : agent.id === 'edge-2'
          ? 15
          : Math.max(count, 3)
    const desired = Number(agent.desired_revision) || 1
    const current = Number(agent.current_revision) || desired
    byAgent[agent.id] = generateMockRules(ruleCount).map((rule, index) => {
      const id = nextId++
      // Shift domains a bit per agent so multi-agent lists look distinct.
      const rotated = {
        ...rule,
        id,
        agent_id: agent.id,
        frontend_url: rule.frontend_url.replace(
          '://',
          `://${agent.id.replace(/[^a-z0-9-]/gi, '-')}.`
        ),
        revision: index < Math.ceil(ruleCount * 0.8) ? current : Math.max(1, current - 1)
      }
      // Preserve the original revision scenarios for the three core agents.
      if (agent.id === 'local') {
        rotated.revision = index < 80 ? 5 : 4
      } else if (agent.id === 'edge-1') {
        rotated.revision = rule.enabled && index < 8 ? 3 : 2
      } else if (agent.id === 'edge-2') {
        rotated.revision = rule.enabled && index < 5 ? 2 : 1
      } else if (agentIndex % 7 === 2) {
        // pending agents: some rules still on previous revision
        rotated.revision = index % 3 === 0 ? Math.max(1, desired - 1) : desired
      }
      return rotated
    })
    agent.http_rules_count = byAgent[agent.id].length
  })
  return byAgent
})()

export async function fetchRules(agentId) {
  if (isDev) {
    await sleep()
    return (mockRulesByAgent[agentId] || []).map((rule) => normalizeHttpRule(rule))
  }
  const { data } = await api.get(`/agents/${encodeURIComponent(agentId)}/rules`)
  return (data.rules || []).map((rule) => normalizeHttpRule(rule))
}

export async function fetchHTTPBackendProviders(agentId) {
  if (isDev) {
    await sleep()
    return agentId === 'local'
      ? [{
          instance_id: 'accelerator-sources',
          plugin_id: 'accelerator-sources',
          provider_id: 'default',
          display_name: '加速源',
          agent_id: 'local',
          ready_generation: 'dev-generation',
          state: 'active'
        }]
      : []
  }
  const { data } = await api.get(`/agents/${encodeURIComponent(agentId)}/http-backend-providers`)
  return data.providers || []
}

export async function createRule(agentId, payloadOrFrontend) {
  const payload = normalizeHttpRulePayloadObject(payloadOrFrontend && typeof payloadOrFrontend === 'object' && !Array.isArray(payloadOrFrontend)
    ? payloadOrFrontend
    : {}, { includeRelayDefaults: true })
  if (isDev) {
    await sleep()
    const nextRule = normalizeHttpRule({
      id: Date.now(),
      ...payload
    })
    mockRulesByAgent[agentId] = mockRulesByAgent[agentId] || []
    mockRulesByAgent[agentId].push(nextRule)
    return nextRule
  }
  const { data } = await api.post(
    `/agents/${encodeURIComponent(agentId)}/rules`,
    payload,
    longRunningRequest
  )
  return normalizeHttpRule(data.rule)
}

export async function updateRule(agentId, id, payloadOrFrontend) {
  const payload = normalizeHttpRulePayloadObject(payloadOrFrontend && typeof payloadOrFrontend === 'object' && !Array.isArray(payloadOrFrontend)
    ? payloadOrFrontend
    : {}, { includeRelayDefaults: false })
  if (isDev) {
    await sleep()
    const list = mockRulesByAgent[agentId] || []
    const index = list.findIndex((rule) => rule.id === id)
    if (index !== -1) {
      const nextRule = normalizeHttpRule({ ...list[index], ...payload })
      list[index] = nextRule
      return nextRule
    }
    return null
  }
  const { data } = await api.put(
    `/agents/${encodeURIComponent(agentId)}/rules/${id}`,
    payload,
    longRunningRequest
  )
  return normalizeHttpRule(data.rule)
}

export async function deleteRule(agentId, id) {
  if (isDev) {
    await sleep()
    const list = mockRulesByAgent[agentId] || []
    const index = list.findIndex((rule) => rule.id === id)
    if (index === -1) return null
    return list.splice(index, 1)[0]
  }
  const { data } = await api.delete(
    `/agents/${encodeURIComponent(agentId)}/rules/${id}`,
    longRunningRequest
  )
  return data.rule
}

export async function diagnoseRule(agentId, ruleId) {
  if (isDev) {
    await sleep(250)
    const task = buildMockDiagnosticResult('http', Number(ruleId))
    task.agent_id = String(agentId)
    task.state = 'running'
    queueMockDiagnosticCompletion(agentId, task)
    return { ok: true, task_id: task.id, task }
  }
  const { data } = await api.post(`/agents/${encodeURIComponent(agentId)}/rules/${encodeURIComponent(ruleId)}/diagnose`, {}, longRunningRequest)
  return data
}

export async function fetchAllAgentsRules(agentIds) {
  if (isDev) {
    await sleep()
    return agentIds.map((agentId) => ({
      agentId,
      rules: (mockRulesByAgent[agentId] || []).map((rule) => normalizeHttpRule(rule))
    }))
  }
  const results = await Promise.allSettled(
    agentIds.map((agentId) =>
      api.get(`/agents/${encodeURIComponent(agentId)}/rules`).then(({ data }) => ({
        agentId,
        rules: (data.rules || []).map((rule) => normalizeHttpRule(rule))
      }))
    )
  )
  return results
    .filter((r) => r.status === 'fulfilled')
    .map((r) => r.value)
}

function listMockHttpRules(agentId) {
  if (agentId) {
    return (mockRulesByAgent[agentId] || []).map((rule) => ({
      ...normalizeHttpRule(rule),
      agent_id: String(rule.agent_id || agentId)
    }))
  }
  return Object.entries(mockRulesByAgent).flatMap(([id, rules]) =>
    (rules || []).map((rule) => ({
      ...normalizeHttpRule(rule),
      agent_id: String(rule.agent_id || id)
    }))
  )
}

export async function fetchHttpRulesPage(params = {}) {
  await sleep()
  const agentId = resolveMockListAgentId(params)
  return paginateMockItems(listMockHttpRules(agentId), params)
}

export { mockRulesByAgent, normalizeHttpRule }
