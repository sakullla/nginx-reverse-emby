// Area: service center (/services). Web services publish a frontend URL, port
// services a TCP/UDP entry. Seeds cover every mock agent and the observable
// states the UI distinguishes (active, pending, degraded, failed, disabled,
// blocked by needs_upgrade, parallel cutover, deleting).
import { isDev, readDevMockFlags, sleep } from './_shared.js'
import { mockAgents } from './_agentFixtures.js'
import { makeServiceHealthy, readMockScenario } from './_scenarios.js'
import { buildMockDiagnosticResult, queueMockDiagnosticCompletion } from './tasks.js'
import { mockRelayListenerById } from './relay.js'
import { mockServiceTrafficUsage } from './traffic.js'
import { defaultScaleFixtures } from '../../../../scripts/capture/scale.mjs'
import {
  SERVICE_ATTENTION_STATUS,
  SERVICE_KINDS,
  SERVICE_LIST_MAX_PAGE_SIZE,
  buildServiceBatchInput,
  buildServiceListParams,
  normalizeServiceError,
  normalizeServicePreflight,
  normalizeServiceView,
  serviceNeedsAttention
} from '../../serviceModel.js'
import { groupRulesByAgent, serviceToHttpRule, serviceToL4Rule } from '../../serviceLegacyAdapters.js'

const WEB_TEMPLATES = [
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
  { name: 'bookstack', port: 80, tags: ['wiki', 'bookstack'] }
]

const WEB_DOMAINS = [
  'homelab.mydomain.com',
  'services.internal.company.io',
  'infra.production.aws.cloud',
  'apps.staging.devops.net',
  'cluster.k8s.platform.local'
]

const PORT_TEMPLATES = [
  { protocol: 'tcp', port: 25565, tags: ['game'], strategy: 'round_robin', backendHost: 'game' },
  { protocol: 'udp', port: 3478, tags: ['rtc'], strategy: 'random', backendHost: 'voice' },
  { protocol: 'tcp', port: 3306, tags: ['db', 'mysql'], strategy: 'adaptive', backendHost: 'mysql' },
  { protocol: 'tcp', port: 6379, tags: ['cache', 'redis'], strategy: 'round_robin', backendHost: 'redis' },
  { protocol: 'udp', port: 53, tags: ['dns'], strategy: 'random', backendHost: 'dns' },
  { protocol: 'tcp', port: 22, tags: ['ssh'], strategy: 'adaptive', backendHost: 'bastion' },
  { protocol: 'tcp', port: 1883, tags: ['mqtt', 'iot'], strategy: 'round_robin', backendHost: 'mqtt' },
  { protocol: 'tcp', port: 9092, tags: ['kafka'], strategy: 'adaptive', backendHost: 'kafka' }
]

const SEED_TIME = '2026-12-01T08:00:00Z'
const PORT_RANGE_LIMIT = 1000

function nowISO() {
  return new Date().toISOString()
}

function clone(value) {
  return value == null ? value : JSON.parse(JSON.stringify(value))
}

function text(value) {
  return value == null ? '' : String(value).trim()
}

// Agent lookups go through an index (the scale fleet has 5000 nodes); it is
// rebuilt whenever the fleet array changes length or an id moved.
let agentIndex = new Map()
let agentIndexLength = -1

function agentById(agentId) {
  if (agentIndexLength !== mockAgents.length) {
    agentIndex = new Map(mockAgents.map((agent) => [agent.id, agent]))
    agentIndexLength = mockAgents.length
  }
  const agent = agentIndex.get(agentId)
  if (agent && agent.id === agentId) return agent
  agentIndexLength = -1
  return mockAgents.find((item) => item.id === agentId) || null
}

function webCount(agent) {
  if (agent.id === 'local') return 100
  if (agent.id === 'edge-1') return 30
  if (agent.id === 'edge-2') return 15
  return Math.max(Number(agent.services_count?.web) || 0, 3)
}

function portCount(agent) {
  return Math.max(Number(agent.services_count?.port) || 0, 1)
}

function webSeed(index, agent, id) {
  const template = WEB_TEMPLATES[index % WEB_TEMPLATES.length]
  const domain = WEB_DOMAINS[index % WEB_DOMAINS.length]
  const instance = Math.floor(index / WEB_TEMPLATES.length) || ''
  const host = `${agent.id.replace(/[^a-z0-9-]/gi, '-')}.${template.name}${instance}.proxy.${domain}`
  const https = index % 3 !== 1
  const backendIP = `192.168.${Math.floor(index / 50) + 1}.${(index % 50) + 10}`
  const service = {
    id,
    kind: 'web',
    name: `${template.name}${instance ? `-${instance}` : ''}`,
    entry_agent_id: agent.id,
    enabled: index % 7 !== 6,
    tags: [...template.tags, https ? 'https' : 'http'],
    entry: { frontend_url: `${https ? 'https' : 'http'}://${host}` },
    backends: [{ url: `http://${backendIP}:${template.port}` }],
    load_balancing: { strategy: 'adaptive' },
    routing: { path_mode: 'auto' },
    options: { proxy_redirect: true, pass_proxy_headers: true },
    revision: 1,
    state: https
      ? { certificate: { state: 'ready', domain: host, not_after: '2027-06-01', checked_at: SEED_TIME } }
      : {},
    created_at: SEED_TIME,
    updated_at: SEED_TIME
  }
  if (index === 0 && https) {
    service.entry.redirect_http_to_https = true
    service.entry.redirect_http_status = 301
    service.entry.http3_enabled = true
    service.options.rillight_acceleration = true
    service.options.security_headers = { hsts: true, hsts_max_age: 31536000, hsts_include_subdomains: true, x_frame_options: 'SAMEORIGIN' }
  } else if (index === 2) {
    service.options.basic_auth = { enabled: true, realm: 'Admin Portal', users: [{ username: 'ops' }] }
    service.options.cors = { enabled: true, allow_origins: ['https://app.example.com'], allow_methods: ['GET', 'POST', 'OPTIONS'], max_age: 600 }
  } else if (index === 3) {
    service.options.upstream_tls = { insecure_skip_verify: true, server_name: 'origin.internal' }
    service.options.timeouts = { dial_ms: 5000, tls_handshake_ms: 5000, response_header_ms: 15000 }
  }
  return service
}

function portSeed(index, agent, id) {
  const template = PORT_TEMPLATES[index % PORT_TEMPLATES.length]
  const port = template.port + Math.floor(index / PORT_TEMPLATES.length)
  return {
    id,
    kind: 'port',
    name: `${template.backendHost}-${port}`,
    entry_agent_id: agent.id,
    enabled: index % 6 !== 5,
    tags: [template.protocol.toUpperCase(), ...template.tags],
    entry: { protocol: template.protocol, listen_host: '0.0.0.0', listen_port: port, listen_mode: 'tcp' },
    backends: [
      { host: `10.${(index % 20) + 1}.${(index % 50) + 10}.20`, port },
      { host: `${template.backendHost}.${agent.id}.example`, port }
    ],
    load_balancing: { strategy: template.strategy },
    routing: { path_mode: 'auto' },
    options: {},
    revision: 1,
    state: {},
    created_at: SEED_TIME,
    updated_at: SEED_TIME
  }
}

// Hand-tuned services on the local node: every port entry form and the
// orchestration states the detail page shows.
function localSpecialServices(nextId) {
  return [
    {
      id: nextId(),
      kind: 'web',
      name: 'Emby 家庭影院',
      entry_agent_id: 'local',
      enabled: true,
      tags: ['media', 'emby'],
      entry: { frontend_url: 'https://media.example.com', redirect_http_to_https: true, redirect_http_status: 301 },
      backends: [{ url: 'http://127.0.0.1:8096' }, { url: 'http://[2001:db8:1:2:3:4:5:6]:8096' }],
      load_balancing: { strategy: 'adaptive' },
      routing: { path_mode: 'auto' },
      options: { proxy_redirect: true, health_check: { path: '/health', interval_seconds: 30, timeout_seconds: 3, failures: 3, recoveries: 2, isolate: true } },
      revision: 3,
      state: {
        certificate: { state: 'ready', certificate_id: 1, domain: 'media.example.com', checked_at: SEED_TIME },
        client_check: { confirmed: true, confirmed_at: SEED_TIME }
      },
      created_at: SEED_TIME,
      updated_at: SEED_TIME
    },
    {
      id: nextId(),
      kind: 'web',
      name: 'Jellyfin 平滑切换',
      entry_agent_id: 'edge-1',
      service_agent_id: 'local',
      enabled: true,
      tags: ['media', 'jellyfin'],
      entry: { frontend_url: 'https://jf.example.com' },
      backends: [{ url: 'http://192.168.10.24:8096' }],
      load_balancing: { strategy: 'adaptive' },
      routing: { path_mode: 'relay', relay_layers: [[1]], managed_listener_id: 1, relay_listen_port: 40001 },
      options: { proxy_redirect: true },
      revision: 4,
      state: {
        cutover: {
          mode: 'parallel',
          phase: 'waiting',
          started_at: SEED_TIME,
          previous: { config: { entry_agent_id: 'local', entry: { frontend_url: 'https://jf.example.com' } } }
        }
      },
      created_at: SEED_TIME,
      updated_at: SEED_TIME
    },
    {
      id: nextId(),
      kind: 'web',
      name: '证书签发失败',
      entry_agent_id: 'local',
      enabled: true,
      tags: ['https'],
      entry: { frontend_url: 'https://broken-cert.example.com' },
      backends: [{ url: 'http://127.0.0.1:3000' }],
      load_balancing: { strategy: 'adaptive' },
      routing: { path_mode: 'auto' },
      options: { proxy_redirect: true },
      revision: 2,
      state: { certificate: { state: 'error', domain: 'broken-cert.example.com', last_error: 'ACME DNS challenge failed', checked_at: SEED_TIME } },
      created_at: SEED_TIME,
      updated_at: SEED_TIME
    },
    {
      id: nextId(),
      kind: 'web',
      name: '正在删除',
      entry_agent_id: 'local',
      enabled: true,
      tags: [],
      entry: { frontend_url: 'http://retired.example.com' },
      backends: [{ url: 'http://127.0.0.1:9000' }],
      load_balancing: { strategy: 'adaptive' },
      routing: { path_mode: 'relay', relay_layers: [[2]] },
      options: {},
      revision: 2,
      state: {
        deletion: {
          pending: true,
          requested_at: SEED_TIME,
          retained: [{ kind: 'relay_listener', id: '2', reason: 'shared listener is used by other services' }]
        }
      },
      created_at: SEED_TIME,
      updated_at: SEED_TIME
    },
    {
      id: nextId(),
      kind: 'port',
      name: 'Minecraft 服务器',
      entry_agent_id: 'local',
      enabled: true,
      tags: ['TCP', 'game'],
      entry: { protocol: 'tcp', listen_host: '0.0.0.0', listen_port: 25565, listen_mode: 'tcp' },
      backends: [{ host: '192.168.1.20', port: 25565 }, { host: 'game-backup.ddns.example', port: 25565 }],
      load_balancing: { strategy: 'round_robin' },
      routing: { path_mode: 'auto' },
      options: {},
      revision: 1,
      state: {},
      created_at: SEED_TIME,
      updated_at: SEED_TIME
    },
    {
      id: nextId(),
      kind: 'port',
      name: '媒体 TLS 分流',
      entry_agent_id: 'local',
      enabled: true,
      tags: ['TCP', 'tls-sni', 'media'],
      entry: { protocol: 'tcp', listen_host: '0.0.0.0', listen_port: 8443, listen_mode: 'tls_sni', sni_hosts: ['stream.example.com', '*.media.example.com'] },
      backends: [{ host: '192.168.1.30', port: 8443 }],
      load_balancing: { strategy: 'adaptive' },
      routing: { path_mode: 'auto' },
      options: {},
      revision: 1,
      state: {},
      created_at: SEED_TIME,
      updated_at: SEED_TIME
    },
    {
      id: nextId(),
      kind: 'port',
      name: '代理入口',
      entry_agent_id: 'local',
      enabled: true,
      tags: ['TCP', 'proxy'],
      entry: { protocol: 'tcp', listen_host: '0.0.0.0', listen_port: 1080, listen_mode: 'proxy', proxy_entry_auth: { enabled: true, username: 'ops-proxy' } },
      backends: [],
      load_balancing: { strategy: 'adaptive' },
      routing: { path_mode: 'direct' },
      options: {},
      revision: 1,
      state: {},
      created_at: SEED_TIME,
      updated_at: SEED_TIME
    },
    {
      id: nextId(),
      kind: 'port',
      name: '端口段转发',
      entry_agent_id: 'local',
      enabled: true,
      tags: ['UDP', 'range'],
      entry: { protocol: 'udp', listen_host: '0.0.0.0', listen_port: 30000, listen_port_end: 30100, listen_mode: 'tcp', backend_port_mode: 'offset' },
      backends: [{ host: '10.0.0.40', port: 30000 }],
      load_balancing: { strategy: 'adaptive' },
      routing: { path_mode: 'auto' },
      options: {},
      revision: 1,
      state: {},
      created_at: SEED_TIME,
      updated_at: SEED_TIME
    }
  ]
}

// Stored services (control-plane rows); views are derived on read.
const mockServices = (() => {
  // scale: the deterministic 1000-service set of scripts/capture/scale.mjs.
  if (readMockScenario().scale) return applyServiceScenario(defaultScaleFixtures().services.map(clone))
  const services = []
  let counter = 0
  const nextId = () => ++counter
  services.push(...localSpecialServices(nextId))
  for (const agent of mockAgents) {
    const web = webCount(agent)
    for (let index = 0; index < web; index += 1) services.push(webSeed(index, agent, nextId()))
  }
  for (const agent of mockAgents) {
    const port = portCount(agent)
    for (let index = 0; index < port; index += 1) services.push(portSeed(index, agent, nextId()))
  }
  return applyServiceScenario(services)
})()

// Scenario flags (panel_dev_mock_flags): emptyServices clears the list,
// singleNode keeps services whose nodes all still exist, allHealthy settles
// every service into the active state.
function applyServiceScenario(services) {
  const scenario = readMockScenario()
  if (scenario.emptyServices) return []
  let result = services
  if (scenario.singleNode) {
    const agentIds = new Set(mockAgents.map((agent) => agent.id))
    result = result.filter((service) => serviceNodeIds(service).every((id) => agentIds.has(id)))
  }
  if (scenario.allHealthy) result.forEach(makeServiceHealthy)
  return result
}

let mockServiceIdCounter = mockServices.reduce((max, service) => Math.max(max, service.id), 0)
const mockIdempotentResults = new Map()

function refreshAgentServiceCounts() {
  const counts = new Map()
  for (const service of mockServices) {
    const entry = counts.get(service.entry_agent_id) || { web: 0, port: 0 }
    if (service.kind === 'web' || service.kind === 'port') entry[service.kind] += 1
    counts.set(service.entry_agent_id, entry)
  }
  for (const agent of mockAgents) {
    agent.services_count = counts.get(agent.id) || { web: 0, port: 0 }
  }
}
refreshAgentServiceCounts()

function serviceNodeIds(service) {
  const ids = [service.entry_agent_id]
  if (service.service_agent_id && service.service_agent_id !== service.entry_agent_id) ids.push(service.service_agent_id)
  const previous = service.state?.cutover?.previous?.config?.entry_agent_id
  if (previous && !ids.includes(previous)) ids.push(previous)
  return ids
}

function nodeState(service, agentId) {
  const agent = agentById(agentId)
  const roles = []
  if (agentId === service.entry_agent_id) roles.push('entry')
  if (agentId === service.service_agent_id) roles.push('service')
  if (agentId === service.state?.cutover?.previous?.config?.entry_agent_id) roles.push('retiring')
  if (service.state?.deletion?.pending) roles.push('deleting')
  const required = Number(agent?.desired_revision) || 1
  const applied = Number(agent?.current_revision) || required
  let state = 'applied'
  let blocked = ''
  if (!agent) state = 'missing'
  else if (agent.config_blocked) {
    state = 'blocked'
    blocked = agent.config_blocked
  } else if (agent.status !== 'online') state = 'offline'
  else if (agent.last_apply_status && agent.last_apply_status !== 'success' && applied >= required) state = 'failed'
  else if (applied < required || service.state?.mock_pending) state = 'pending'
  return {
    agent_id: agentId,
    name: agent?.name || agentId,
    roles,
    required_revision: required,
    applied_revision: state === 'applied' ? required : applied,
    state,
    online: agent?.status === 'online',
    blocked,
    message: state === 'failed' ? (agent?.last_apply_message || '') : ''
  }
}

function deriveStatus(service, nodes) {
  if (service.state?.deletion?.pending) return { status: 'deleting', reason: 'waiting for every node to apply the deletion' }
  if (!service.enabled) return { status: 'disabled', reason: '' }
  if (nodes.some((node) => node.state === 'blocked')) return { status: 'blocked', reason: 'entry node needs an upgrade (needs_upgrade)' }
  if (nodes.some((node) => node.state === 'failed')) return { status: 'failed', reason: nodes.find((node) => node.state === 'failed').message || 'apply failed' }
  if (service.state?.certificate?.state === 'error') return { status: 'degraded', reason: `certificate: ${service.state.certificate.last_error}` }
  if (service.state?.cutover) return { status: 'pending', reason: 'entry cutover in progress' }
  if (nodes.some((node) => node.state === 'pending' || node.state === 'offline')) return { status: 'pending', reason: 'waiting for nodes to apply' }
  return { status: 'active', reason: '' }
}

function agentPlatform(agent) {
  if (!agent) return ''
  if (agent.platform) return String(agent.platform)
  if (agent.runtime_package_platform) return `${agent.runtime_package_platform}/${agent.runtime_package_arch || 'amd64'}`
  return ''
}

function isWindowsPlatform(platform) {
  return String(platform || '').toLowerCase().startsWith('windows')
}

function buildMockFirewallCommand(service, platform) {
  const specs = []
  if (service.kind === 'web') {
    const raw = text(service.entry?.frontend_url)
    let port = 0
    try {
      const parsed = new URL(raw)
      port = Number(parsed.port) || (parsed.protocol === 'https:' ? 443 : 80)
    } catch {
      port = 0
    }
    if (port > 0) {
      specs.push({ proto: 'TCP', ports: String(port) })
      if (service.entry?.http3_enabled) specs.push({ proto: 'UDP', ports: String(port) })
      if (service.entry?.redirect_http_to_https && port !== 80) specs.push({ proto: 'TCP', ports: '80' })
    }
  } else if (service.kind === 'port' && Number(service.entry?.listen_port) > 0) {
    const start = Number(service.entry.listen_port)
    const end = Number(service.entry.listen_port_end) || 0
    const ports = end > start ? `${start}-${end}` : String(start)
    const proto = text(service.entry?.protocol).toLowerCase() || 'tcp'
    if (proto === 'udp') specs.push({ proto: 'UDP', ports })
    else if (proto === 'tcp_udp') {
      specs.push({ proto: 'TCP', ports })
      specs.push({ proto: 'UDP', ports })
    } else specs.push({ proto: 'TCP', ports })
  }
  if (!specs.length) return ''
  if (isWindowsPlatform(platform)) {
    return specs
      .map((s) => `New-NetFirewallRule -DisplayName "NRE-Service-${service.id || 0}-${s.proto}-${s.ports}" -Direction Inbound -Protocol ${s.proto} -LocalPort ${s.ports} -Action Allow`)
      .join('; ')
  }
  return specs
    .map((s) => `sudo ufw allow ${s.ports.replace('-', ':')}/${s.proto.toLowerCase()}`)
    .join(' && ')
}

function pathView(service) {
  const requested = service.routing?.path_mode || 'auto'
  const relay = Array.isArray(service.routing?.relay_layers) && service.routing.relay_layers.length > 0
  const udp = service.kind === 'port' && service.entry?.protocol === 'udp'
  const mode = requested === 'auto' ? (relay ? 'relay' : 'direct') : requested
  const summary = mode === 'relay'
    ? `${service.entry_agent_id} → relay → ${service.service_agent_id || service.entry_agent_id}`
    : `${service.entry_agent_id} → backend`
  let transportMode = mode === 'direct' ? 'direct' : 'tls_tcp'
  let relayAcceleration = false
  let primaryListener = null
  if (mode === 'relay' || mode === 'custom') {
    for (const layer of service.routing?.relay_layers || []) {
      for (const id of layer) {
        const row = mockRelayListenerById(id)
        if (!row) continue
        if (!primaryListener) primaryListener = row
        if (row.transport_mode) transportMode = String(row.transport_mode).toLowerCase()
        if (row.relay_acceleration) relayAcceleration = true
      }
    }
  }
  const observedRtt = Number(service.state?.observed_rtt_ms) || (mode === 'relay' ? 185 : 14)
  let performanceHint = null
  if (observedRtt >= 150 && (mode === 'relay' || mode === 'custom') && transportMode === 'tls_tcp' && !relayAcceleration) {
    performanceHint = {
      code: 'relay_tcp_weak_network',
      severity: 'warning',
      observed_rtt_ms: observedRtt,
      recommended_mode: 'quic',
      listener_id: primaryListener?.id || 0,
      listener_agent_id: primaryListener?.agent_id || '',
      message: `High latency (${observedRtt}ms) observed over TLS-TCP relay; switching the relay listener to QUIC or enabling multi-channel relay acceleration can improve weak-network stability.`
    }
  }
  return {
    requested,
    mode,
    transport_mode: transportMode,
    relay_acceleration: relayAcceleration,
    observed_rtt_ms: observedRtt,
    ...(performanceHint ? { performance_hint: performanceHint } : {}),
    summary,
    determined: !(requested === 'auto' && udp),
    reason: requested === 'auto' && udp ? 'UDP reachability cannot be probed; direct path is used' : ''
  }
}

function buildMockRemediations(view) {
  const list = []
  if (view.certificate?.state === 'error') {
    list.push({
      id: 'retry_certificate',
      action: 'retry_certificate',
      priority: 'primary',
      title: 'Retry certificate issuance',
      description: 'Re-run certificate issuance after verifying DNS and port 80/DNS credentials.',
      params: { service_id: view.id, certificate_id: view.certificate.certificate_id || 0 }
    })
  }
  if (view.nodes?.some((n) => n.state === 'failed')) {
    list.push({
      id: 'retry_apply',
      action: 'retry_apply',
      priority: 'primary',
      title: 'Retry configuration push',
      description: 'Re-push the service configuration to affected nodes.',
      params: { service_id: view.id }
    })
  }
  if (view.performance_hint?.recommended_mode === 'quic') {
    list.push({
      id: 'switch_relay_quic',
      action: 'switch_relay_transport',
      priority: 'secondary',
      title: 'Switch relay to QUIC',
      description: view.performance_hint.message,
      params: { service_id: view.id, listener_id: view.performance_hint.listener_id, agent_id: view.performance_hint.listener_agent_id, transport_mode: 'quic' }
    })
    list.push({
      id: 'enable_relay_acceleration',
      action: 'enable_relay_acceleration',
      priority: 'secondary',
      title: 'Enable multi-channel relay acceleration',
      description: 'Enable bonded multi-channel acceleration for high-latency or lossy links.',
      params: { service_id: view.id, listener_id: view.performance_hint.listener_id, agent_id: view.performance_hint.listener_agent_id, relay_acceleration: true }
    })
  }
  const fwCmd = buildMockFirewallCommand(view, view.entry_agent_platform)
  if (fwCmd && view.enabled && view.status !== 'deleting') {
    list.push({
      id: 'copy_firewall_command',
      action: 'copy_command',
      priority: 'secondary',
      title: isWindowsPlatform(view.entry_agent_platform) ? 'Copy Windows Defender Firewall command' : 'Copy firewall allow command',
      description: 'Allow inbound traffic on the entry node firewall.',
      command: fwCmd
    })
  }
  return list
}

function present(service) {
  const nodes = serviceNodeIds(service).map((agentId) => nodeState(service, agentId))
  const { status, reason } = deriveStatus(service, nodes)
  const checkedAt = service.updated_at || SEED_TIME
  const checks = nodes.map((node) => ({
    kind: 'apply',
    agent_id: node.agent_id,
    status: node.state === 'applied' ? 'ok' : (node.state === 'blocked' ? 'blocked' : (node.state === 'failed' ? 'failed' : 'pending')),
    message: node.message,
    checked_at: checkedAt,
    stale: !node.online
  }))
  if (service.state?.certificate) {
    checks.push({
      kind: 'certificate',
      agent_id: service.entry_agent_id,
      target: service.state.certificate.domain,
      status: service.state.certificate.state === 'ready' ? 'ok' : 'failed',
      message: service.state.certificate.last_error || '',
      checked_at: service.state.certificate.checked_at || checkedAt
    })
  }
  const firstBackend = service.backends?.[0]
  if (firstBackend) {
    const udp = service.kind === 'port' && service.entry?.protocol === 'udp'
    checks.push({
      kind: 'probe',
      agent_id: service.service_agent_id || service.entry_agent_id,
      target: firstBackend.url || `${firstBackend.host}:${firstBackend.port}`,
      status: udp ? 'untested' : 'ok',
      message: udp ? 'UDP cannot be probed' : 'reachable',
      checked_at: checkedAt,
      stale: service.state?.mock_changed === true
    })
  }
  if (service.state?.client_check) {
    checks.push({
      kind: 'client_check',
      status: service.state.client_check.confirmed ? 'ok' : 'untested',
      message: service.state.client_check.note || '',
      checked_at: service.state.client_check.confirmed_at || ''
    })
  }
  const cutover = service.state?.cutover
  const entryAgent = agentById(service.entry_agent_id)
  const entryPlatform = agentPlatform(entryAgent)
  const path = pathView(service)
  const view = {
    ...clone(service),
    version: mockVersion(service),
    entry_agent_platform: entryPlatform,
    observed_rtt_ms: path.observed_rtt_ms,
    ...(path.performance_hint ? { performance_hint: path.performance_hint } : {}),
    status,
    status_reason: reason,
    path,
    nodes: nodes.map((n) => ({ ...n, platform: agentPlatform(agentById(n.agent_id)) })),
    checks
  }
  if (service.options?.health_check) {
    const sample = { checked_at: SEED_TIME, last_success: SEED_TIME, changed_at: SEED_TIME, latency_ms: 8, state: 'healthy', status_code: 200 }
    const targets = service.backends.map((_, backend) => {
      const failed = backend === 1 && !readMockScenario().allHealthy
      const current = failed ? { ...sample, state: 'unhealthy', reason: 'unexpected_status', status_code: 503, started_at: SEED_TIME, last_failure: SEED_TIME } : sample
      return { ...current, backend, isolated: failed && service.options.health_check.isolate, event_id: failed ? 'health-demo-1' : '', timeline: [current] }
    })
    const unhealthy = targets.filter(item => item.state === 'unhealthy').length
    view.health = { targets, agent_id: service.entry_agent_id, healthy: targets.length - unhealthy, unhealthy, unknown: 0, state: unhealthy ? 'degraded' : 'healthy' }
  }
  delete view.state?.mock_pending
  delete view.state?.mock_changed
  if (service.state?.certificate) view.certificate = clone(service.state.certificate)
  if (service.state?.client_check) view.client_check = { ...clone(service.state.client_check), stale: service.state?.mock_changed === true }
  if (service.state?.deletion) view.deletion = clone(service.state.deletion)
  if (cutover) {
    view.cutover = {
      mode: cutover.mode,
      phase: cutover.phase || 'waiting',
      from_agent_id: cutover.previous?.config?.entry_agent_id || '',
      to_agent_id: service.entry_agent_id,
      new_entry_ready: cutover.mode === 'parallel',
      old_entry_serving: true,
      awaiting_completion: cutover.mode === 'parallel',
      last_error: cutover.last_error || '',
      started_at: cutover.started_at || ''
    }
  }
  view.remediations = buildMockRemediations(view)
  return normalizeServiceView(view)
}

function listViews() {
  return mockServices.map(present)
}

// via_agent_id: the service path uses the node anywhere (entry, service
// node, cutover/retiring nodes or a relay hop), the old agent_id meaning.
function serviceUsesAgent(view, agentId) {
  if (view.entry_agent_id === agentId || view.service_agent_id === agentId) return true
  if (view.nodes.some((node) => node.agent_id === agentId)) return true
  for (const layer of view.routing?.relay_layers || []) {
    for (const listenerId of layer) {
      if (mockRelayListenerById(listenerId)?.agent_id === agentId) return true
    }
  }
  return false
}

function serviceSearchText(view) {
  const values = [
    view.name,
    String(view.id),
    view.entry?.frontend_url,
    view.entry_agent_id,
    view.service_agent_id,
    view.entry?.protocol,
    view.entry?.listen_mode,
    view.entry?.listen_host
  ]
  for (const node of view.nodes || []) {
    if (node?.name) values.push(node.name)
    if (node?.agent_id) values.push(node.agent_id)
  }
  const listenPort = Number(view.entry?.listen_port) || 0
  const listenPortEnd = Number(view.entry?.listen_port_end) || 0
  if (listenPort > 0) values.push(String(listenPort))
  if (listenPortEnd > 0) {
    values.push(String(listenPortEnd))
    if (listenPort > 0 && listenPortEnd > listenPort) values.push(`${listenPort}-${listenPortEnd}`)
  }
  values.push(...(view.entry?.sni_hosts || []), ...(view.tags || []))
  for (const backend of view.backends || []) {
    values.push(backend.url, backend.host)
    const port = Number(backend.port) || 0
    if (port > 0) {
      values.push(String(port))
      if (text(backend.host)) values.push(`${text(backend.host)}:${port}`)
    }
    if (backend.plugin_provider) {
      values.push(backend.plugin_provider.provider_id, backend.plugin_provider.instance_id)
    }
  }
  return values.map((value) => text(value)).filter(Boolean).join('\0').toLowerCase()
}

function serviceMatchesQuery(view, q) {
  const tokens = text(q).toLowerCase().split(/\s+/).filter(Boolean)
  if (!tokens.length) return true
  const haystack = serviceSearchText(view)
  return tokens.every((token) => haystack.includes(token))
}

function sortViews(views, order) {
  const raw = text(order)
  const desc = raw.startsWith('-')
  const key = raw.replace(/^-/, '')
  const compare = {
    name: (a, b) => a.name.toLowerCase().localeCompare(b.name.toLowerCase()) || a.id - b.id,
    updated_at: (a, b) => text(a.updated_at).localeCompare(text(b.updated_at)) || a.id - b.id,
    status: (a, b) => a.status.localeCompare(b.status) || a.id - b.id
  }[key] || ((a, b) => a.id - b.id)
  return [...views].sort((a, b) => (desc ? compare(b, a) : compare(a, b)))
}

function serviceUsesRelayListener(view, listenerId) {
  const id = Number(listenerId)
  return (view.routing?.relay_layers || []).some((layer) => layer.some((item) => Number(item) === id))
    || Number(view.routing?.managed_listener_id) === id
}

function mockTrafficStatsEnabled() {
  return readDevMockFlags().trafficStatsEnabled !== false
}

// Mirrors ServiceService.ListPage (02 ADR-3):
// - agent_id matches the entry node only; via_agent_id any path node;
// - counts (all/web/port/attention) follow every filter except kind;
// - facets=tags counts tags over every filter except tag;
// - filters apply before paging; page_size 0 (omitted) lists everything;
// - page items carry traffic {used_bytes, cycle_start, cycle_end} when enabled.
function queryServices(params = {}) {
  const query = buildServiceListParams(params)
  const views = listViews()
  const q = text(query.q).toLowerCase()
  // relay_listener_id is one id or a comma list (any of the listeners).
  const listenerFilter = text(query.relay_listener_id).split(',').map((item) => item.trim()).filter(Boolean)
  const matches = (view, { skipKind = false, skipTag = false } = {}) => {
    if (!skipKind && query.kind && view.kind !== query.kind) return false
    if (query.agent_id && view.entry_agent_id !== query.agent_id) return false
    if (query.via_agent_id && !serviceUsesAgent(view, query.via_agent_id)) return false
    if (query.egress_profile_id && Number(view.egress_profile_id) !== Number(query.egress_profile_id)) return false
    if (listenerFilter.length && !listenerFilter.some((id) => serviceUsesRelayListener(view, id))) return false
    if (query.status) {
      if (query.status === SERVICE_ATTENTION_STATUS) {
        if (!serviceNeedsAttention(view)) return false
      } else if (query.status === 'impaired') {
        if (!['failed', 'degraded'].includes(view.status)) return false
      } else if (view.status !== query.status) {
        return false
      }
    }
    if (!skipTag && query.tag && !view.tags.includes(query.tag)) return false
    if (q && !serviceMatchesQuery(view, q)) return false
    return true
  }
  const counts = { all: 0, web: 0, port: 0, attention: 0, impaired: 0 }
  for (const view of views) {
    if (!matches(view, { skipKind: true })) continue
    counts.all += 1
    counts[view.kind] = (counts[view.kind] || 0) + 1
    if (serviceNeedsAttention(view)) counts.attention += 1
    if (view.status === 'failed' || view.status === 'degraded') counts.impaired += 1
  }
  const trafficEnabled = mockTrafficStatsEnabled()
  const matched = views.filter((view) => matches(view))
  const isTrafficSort = query.sort === 'traffic' || query.sort === '-traffic'
  let trafficById = null
  let filtered
  if (isTrafficSort && trafficEnabled) {
    trafficById = new Map(matched.map((view) => [view.id, mockServiceTrafficUsage(view)]))
    const desc = query.sort.startsWith('-')
    filtered = [...matched].sort((a, b) => {
      const left = Number(trafficById.get(a.id)?.used_bytes) || 0
      const right = Number(trafficById.get(b.id)?.used_bytes) || 0
      if (left !== right) return desc ? right - left : left - right
      return a.id - b.id
    })
  } else {
    const effectiveSort = isTrafficSort ? '' : query.sort
    filtered = sortViews(matched, effectiveSort)
  }
  const page = query.page || 1
  const pageSize = query.page_size ? Math.min(query.page_size, SERVICE_LIST_MAX_PAGE_SIZE) : Math.max(filtered.length, 1)
  const start = (page - 1) * pageSize
  const items = filtered.slice(start, start + pageSize).map((view) => {
    if (!trafficEnabled) return { ...view }
    const traffic = trafficById ? trafficById.get(view.id) : mockServiceTrafficUsage(view)
    return traffic ? { ...view, traffic } : { ...view }
  })
  const result = { items, total: filtered.length, page, page_size: pageSize, counts }
  const facets = String(query.facets || '').split(',').map(text).filter(Boolean)
  if (facets.includes('tags')) {
    const tags = {}
    for (const view of views) {
      if (!matches(view, { skipTag: true })) continue
      for (const tag of view.tags) tags[tag] = (tags[tag] || 0) + 1
    }
    result.facets = { tags }
  }
  return result
}

function mockHttpError(status, code, message, extra = {}) {
  const error = new Error(message)
  error.status = status
  error.code = code
  error.response = { status, data: { ok: false, code, message, ...extra } }
  return normalizeServiceError(error)
}

function notFound() {
  return mockHttpError(404, 'not_found', 'service not found')
}

function findStored(id) {
  const service = mockServices.find((item) => String(item.id) === String(id))
  if (!service) throw notFound()
  return service
}

function frontendHost(url) {
  try {
    return new URL(url).host.toLowerCase()
  } catch {
    return ''
  }
}

function portRange(entry = {}) {
  const start = Number(entry.listen_port) || 0
  const end = Number(entry.listen_port_end) || start
  return [start, Math.max(start, end)]
}

// Field validation and entry conflicts, as servicespec reports them.
function validateInput(input = {}, excludeId = null) {
  const errors = []
  const conflicts = []
  const kind = text(input.kind)
  if (!SERVICE_KINDS.includes(kind)) errors.push({ field: 'kind', message: 'kind must be web or port' })
  const entryAgent = text(input.entry_agent_id)
  const agent = agentById(entryAgent)
  if (!entryAgent) errors.push({ field: 'entry_agent_id', message: 'entry node is required' })
  else if (!agent) errors.push({ field: 'entry_agent_id', message: 'entry node does not exist' })
  else if (agent.status !== 'online') errors.push({ field: 'entry_agent_id', message: 'entry node is offline' })
  const entry = input.entry || {}
  const backends = Array.isArray(input.backends) ? input.backends : []
  const others = mockServices.filter((service) => String(service.id) !== String(excludeId) && service.entry_agent_id === entryAgent && service.kind === kind)
  if (kind === 'web') {
    const url = text(entry.frontend_url)
    if (!/^https?:\/\/[^\s/]+/i.test(url)) errors.push({ field: 'entry.frontend_url', message: 'frontend URL must be an http(s) URL' })
    if (backends.length === 0) errors.push({ field: 'backends', message: 'at least one backend is required' })
    backends.forEach((backend, index) => {
      if (backend?.kind === 'plugin_provider') return
      if (!/^https?:\/\/[^\s/]+/i.test(text(backend?.url))) errors.push({ field: `backends[${index}].url`, message: 'backend URL must be an http(s) URL' })
    })
    if ((entry.redirect_http_to_https || entry.http3_enabled) && !url.toLowerCase().startsWith('https://')) {
      errors.push({ field: 'entry.redirect_http_to_https', message: 'redirect and HTTP/3 require an https frontend URL' })
    }
    const host = frontendHost(url)
    if (host && others.some((service) => frontendHost(service.entry?.frontend_url) === host)) {
      conflicts.push({ field: 'entry.frontend_url', message: `${host} is already published on ${entryAgent}` })
    }
  } else if (kind === 'port') {
    const protocol = text(entry.protocol).toLowerCase()
    const mode = text(entry.listen_mode).toLowerCase() || 'tcp'
    const [start, end] = portRange(entry)
    if (!['tcp', 'udp', 'tcp_udp'].includes(protocol)) errors.push({ field: 'entry.protocol', message: 'protocol must be tcp, udp or tcp_udp' })
    if (!(start >= 1 && start <= 65535)) errors.push({ field: 'entry.listen_port', message: 'listen port must be 1-65535' })
    if (end - start + 1 > PORT_RANGE_LIMIT) errors.push({ field: 'entry.listen_port_end', message: `a port range covers at most ${PORT_RANGE_LIMIT} ports` })
    if (mode === 'tls_sni' && protocol !== 'tcp') errors.push({ field: 'entry.listen_mode', message: 'tls_sni requires tcp' })
    if (mode === 'proxy' && protocol === 'tcp_udp') errors.push({ field: 'entry.protocol', message: 'proxy mode does not support tcp_udp' })
    if (mode === 'tls_sni' && !(entry.sni_hosts || []).length && !entry.sni_default) errors.push({ field: 'entry.sni_hosts', message: 'tls_sni needs at least one SNI host' })
    if (mode !== 'proxy' && backends.length === 0) errors.push({ field: 'backends', message: 'at least one backend is required' })
    const protocolsOverlap = (a, b) => {
      const setA = a === 'tcp_udp' ? ['tcp', 'udp'] : [a]
      const setB = b === 'tcp_udp' ? ['tcp', 'udp'] : [b]
      return setA.some((p) => setB.includes(p))
    }
    const overlapping = others.find((service) => {
      if (!protocolsOverlap(text(service.entry?.protocol).toLowerCase(), protocol)) return false
      const [otherStart, otherEnd] = portRange(service.entry)
      if (otherEnd < start || otherStart > end) return false
      // tls_sni entries share a port when their hosts differ.
      if (mode === 'tls_sni' && service.entry?.listen_mode === 'tls_sni') {
        const hosts = new Set(entry.sni_hosts || [])
        return (service.entry.sni_hosts || []).some((item) => hosts.has(item))
      }
      return true
    })
    if (overlapping && start) {
      conflicts.push({ field: 'entry.listen_port', message: `${protocol}/${start} is already used by service #${overlapping.id}` })
    }
  }
  return { errors, conflicts }
}

function buildPlan(input, previous) {
  const entryAgent = text(input.entry_agent_id)
  const serviceAgent = text(input.service_agent_id) || entryAgent
  const requested = text(input.routing?.path_mode) || 'auto'
  const udp = input.kind === 'port' && text(input.entry?.protocol).toLowerCase() === 'udp'
  const mode = requested === 'auto' ? (serviceAgent !== entryAgent ? 'relay' : 'direct') : requested
  const plan = {
    service: { ...clone(input), id: previous?.id || 0 },
    path: {
      requested,
      mode,
      determined: !(requested === 'auto' && udp),
      reason: requested === 'auto' && udp ? 'UDP reachability cannot be probed; the direct path is used' : '',
      summary: mode === 'relay' ? `${entryAgent} → relay(${serviceAgent}) → backend` : `${entryAgent} → backend`,
      entry_agent_id: entryAgent,
      service_agent_id: serviceAgent,
      dial_agent_id: mode === 'relay' ? serviceAgent : entryAgent
    },
    probes: [],
    warnings: udp ? ['UDP reachability cannot be probed'] : []
  }
  if (mode === 'relay') {
    plan.listener = {
      action: 'create',
      agent_id: serviceAgent,
      name: `svc-${previous?.id || 'new'}-relay`,
      listen_port: Number(input.routing?.relay_listen_port) || 40000 + ((previous?.id || mockServiceIdCounter + 1) % 1000),
      public_host: text(input.routing?.relay_public_host) || `${serviceAgent}.nodes.example.com`,
      tls_mode: 'pin_or_ca',
      transport_mode: 'tls_tcp',
      shared: false
    }
  }
  const url = text(input.entry?.frontend_url)
  if (input.kind === 'web' && url.toLowerCase().startsWith('https://')) {
    const domain = frontendHost(url).replace(/:\d+$/, '')
    const reuse = domain === 'media.example.com'
    plan.certificate = reuse
      ? { action: 'reuse', domain, certificate_id: 1, state: 'ready' }
      : { action: 'issue', domain, issuer_mode: 'local_http01', state: 'pending' }
  }
  if (previous && previous.entry_agent_id !== entryAgent) {
    plan.cutover = {
      mode: text(input.cutover_mode) || 'replace',
      from_agent_id: previous.entry_agent_id,
      to_agent_id: entryAgent,
      same_node: false
    }
  }
  return plan
}

function rejectInvalid(errors, conflicts) {
  if (conflicts.length) {
    throw mockHttpError(409, 'service_conflict', conflicts.map((item) => item.message).join('; '), { fields: [...conflicts, ...errors] })
  }
  if (errors.length) {
    throw mockHttpError(400, 'validation_failed', errors.map((item) => item.message).join('; '), { fields: errors })
  }
}

let mockOperationCounter = 0

// Revision-producing writes answer like the 202 envelope: an accepted
// operation on the affected nodes; metadata writes have no operation.
function mutationResult(service, { plan = null, revision = true } = {}) {
  service.version = 'mock-' + service.id + '-' + ++mockVersionCounter
  const view = present(service)
  if (!revision) {
    return { service: view, operation: null, service_operation: null, plan, warnings: plan?.warnings || [], replayed: false, no_op: false }
  }
  mockOperationCounter += 1
  const agents = view.nodes.map((node) => ({ agent_id: node.agent_id, desired_revision: node.required_revision + 1 }))
  return {
    service: view,
    operation: null,
    service_operation: { id: `mock-op-${mockOperationCounter}`, kind: 'service', status: 'pending', agents },
    plan,
    warnings: plan?.warnings || [],
    replayed: false,
    no_op: false
  }
}

// Pending writes settle after a short delay, like an agent applying them.
function settleLater(service, apply) {
  const timer = globalThis.setTimeout || ((callback) => callback())
  timer(() => {
    apply?.()
    if (service.state) {
      delete service.state.mock_pending
    }
    refreshAgentServiceCounts()
  }, 2500)
}

function withIdempotency(options, run) {
  const key = text(options?.idempotencyKey)
  if (key && mockIdempotentResults.has(key)) {
    return { ...mockIdempotentResults.get(key), replayed: true }
  }
  const result = run()
  if (key) mockIdempotentResults.set(key, result)
  return result
}

function storedFromInput(input, previous) {
  const service = {
    ...(previous ? clone(previous) : {}),
    kind: text(input.kind),
    name: text(input.name) || (input.kind === 'web' ? frontendHost(input.entry?.frontend_url) : `${text(input.entry?.protocol) || 'tcp'}-${input.entry?.listen_port || ''}`),
    entry_agent_id: text(input.entry_agent_id),
    service_agent_id: text(input.service_agent_id) || undefined,
    enabled: input.enabled !== false,
    tags: Array.isArray(input.tags) ? input.tags.map(text).filter(Boolean) : [],
    entry: clone(input.entry || {}),
    backends: clone(Array.isArray(input.backends) ? input.backends : []),
    load_balancing: clone(input.load_balancing || { strategy: 'adaptive' }),
    routing: { ...clone(input.routing || {}), path_mode: text(input.routing?.path_mode) || 'auto' },
    options: clone(input.options || {}),
    updated_at: nowISO()
  }
  if (service.options?.basic_auth?.users) {
    service.options.basic_auth.users = service.options.basic_auth.users.map((user) => ({ username: text(user?.username) }))
  }
  if (input.egress_profile_id != null) service.egress_profile_id = input.egress_profile_id
  if (input.policy_ref) service.policy_ref = clone(input.policy_ref)
  if (input.access_log_enabled != null) service.access_log_enabled = input.access_log_enabled === true
  return service
}

async function mockLatency(ms = 300) {
  if (isDev) await sleep(ms)
}

export async function fetchServicesPage(params = {}) {
  await mockLatency()
  return queryServices(params)
}

export async function fetchAllServices(params = {}) {
  await mockLatency()
  return queryServices({ ...params, all: true }).items
}

export async function fetchService(id) {
  await mockLatency(200)
  return present(findStored(id))
}

let mockVersionCounter = 0
const historyRows = new Map()

function mockVersion(service) {
  return service.version || 'mock-' + service.id + '-base'
}

function mockHistoryRow(service, source = 'panel') {
  const config = clone(service)
  delete config.state
  delete config.options?.basic_auth
  delete config.options?.custom_headers
  delete config.options?.response_headers
  return {
    version: mockVersion(service), action: 'service.update', source, actor: 'demo', created_at: service.updated_at || SEED_TIME,
    status: 'applied', changed_fields: ['name'], restorable: true, config,
    nodes: [{ agent_id: service.entry_agent_id, revision: service.revision, state: 'applied' }]
  }
}

function mockHistory(service) {
  if (!historyRows.has(service.id)) {
    const previous = mockHistoryRow(service, 'mcp')
    previous.config.name += ' (v1)'
    previous.version += '-previous'
    historyRows.set(service.id, [previous])
  }
  return historyRows.get(service.id)
}

function beforeMockChange(stored, options) {
  if (options.version && options.version !== mockVersion(stored)) throw mockHttpError(409, 'service_version_conflict', 'Version changed')
  mockHistory(stored).unshift(mockHistoryRow(stored))
}

export async function fetchServiceHistory(id) {
  const stored = findStored(id)
  const current = { ...mockHistoryRow(stored), restorable: false, reason: 'current_version' }
  return { current_version: mockVersion(stored), items: [current, ...mockHistory(stored)], can_restore: true }
}

export async function restoreService(id, version, options = {}) {
  const stored = findStored(id)
  const target = version === 'unpublished' ? { enabled: false } : mockHistory(stored).find(row => row.version === version)?.config
  if (!target) throw notFound()
  if (options.preview) return previewService(target, { id, action: 'patch', version: options.version })
  if (version === 'unpublished') return patchService(id, target, options)
  return updateService(id, target, options)
}

export async function previewService(input = {}, options = {}) {
  await mockLatency(500)
  const previous = options.id ? findStored(options.id) : null
  if (options.version && options.version !== mockVersion(previous)) throw mockHttpError(409, 'service_version_conflict', 'Version changed')
  if (options.action) {
    input = { ...previous, ...input }
    if (['enable', 'disable'].includes(options.action)) input.enabled = options.action === 'enable'
  }
  const { errors, conflicts } = validateInput(input, previous?.id)
  const all = [...conflicts, ...errors]
  if (all.length) return { valid: false, errors: all, plan: null }
  return {
    valid: true, errors: [], plan: buildPlan(input, previous), plan_token: 'preview-demo',
    version: previous ? mockVersion(previous) : '',
    impact: {
      before: previous ? mockHistoryRow(previous).config : null, after: input,
      affected_agents: [input.entry_agent_id], connection_impact: previous?.enabled && !input.enabled
    }
  }
}

export async function preflightService(input = {}, options = {}) {
  if (options?.signal?.aborted) {
    const err = new Error('aborted')
    err.name = 'AbortError'
    throw err
  }
  await mockLatency(350)
  if (options?.signal?.aborted) {
    const err = new Error('aborted')
    err.name = 'AbortError'
    throw err
  }
  const kind = text(input.kind).toLowerCase() || 'web'
  const entryAgentId = text(input.entry_agent_id) || 'local'
  const entryAgent = agentById(entryAgentId)
  const serviceAgentId = text(input.service_agent_id) || entryAgentId
  const serviceAgent = agentById(serviceAgentId) || entryAgent
  const platform = agentPlatform(entryAgent)
  const checkBackend = input.check_backend !== false
  const checkDns = input.check_dns === true || (input.check_dns !== false && kind === 'web' && Boolean(text(input.entry?.frontend_url)))

  function probe(first, index) {
    let backend = null
    const probeAgent = text(input.routing?.path_mode).toLowerCase() === 'direct' ? entryAgent : serviceAgent
    const probeAgentId = probeAgent?.id || entryAgentId
    if (kind === 'port') {
      const mode = text(input.entry?.listen_mode).toLowerCase() || 'tcp'
      const proto = text(input.entry?.protocol).toLowerCase() || 'tcp'
      const target = first?.host && first?.port ? `${text(first.host)}:${first.port}` : ''
      if (mode === 'proxy') {
        backend = { checked: false, agent_id: probeAgentId, agent_name: probeAgent?.name || probeAgentId, mode: 'proxy', reachable: false, status: 'unsupported', reason_code: 'proxy_mode', message: 'Proxy entry forwards dynamically to client-requested destinations and has no fixed backend to probe.' }
      } else if (!target) {
        backend = { checked: false, agent_id: probeAgentId, agent_name: probeAgent?.name || probeAgentId, mode: proto, reachable: false, status: 'untested', reason_code: 'invalid_target', message: 'Provide a valid backend host and port before running a reachability test.' }
      } else if (proto === 'udp') {
        backend = { checked: false, agent_id: probeAgentId, agent_name: probeAgent?.name || probeAgentId, mode: 'udp', target, reachable: false, status: 'unsupported', reason_code: 'udp_connectionless', message: 'UDP is connectionless and cannot verify application liveness with a handshake; target host and port format are valid.' }
      } else if (String(first.host).includes('refused') || Number(first.port) === 1) {
        backend = { checked: true, agent_id: probeAgentId, agent_name: probeAgent?.name || probeAgentId, mode: 'tcp', target, reachable: false, status: 'unreachable', reason_code: 'connection_refused', error: 'dial tcp: connection refused', message: 'Connection refused by backend host/port; confirm the backend service is listening.' }
      } else if (String(first.host).includes('timeout')) {
        backend = { checked: true, agent_id: probeAgentId, agent_name: probeAgent?.name || probeAgentId, mode: 'tcp', target, reachable: false, status: 'unreachable', reason_code: 'timeout', error: 'i/o timeout', message: 'Probe timed out waiting for the backend to respond.' }
      } else {
        backend = {
          checked: true,
          agent_id: probeAgentId,
          agent_name: probeAgent?.name || probeAgentId,
          mode: 'tcp',
          target,
          reachable: true,
          status: 'reachable',
          latency_ms: 8,
          message: proto === 'tcp_udp'
            ? 'Backend accepted connection in 8ms. (TCP side probed; UDP is connectionless.)'
            : 'Backend accepted connection in 8ms.'
        }
      }
    } else {
      const target = text(first?.url)
      if (!target) {
        backend = { checked: false, agent_id: probeAgentId, agent_name: probeAgent?.name || probeAgentId, mode: 'http', reachable: false, status: 'untested', reason_code: 'invalid_target', message: 'Provide a valid http:// or https:// backend URL before running a reachability test.' }
      } else if (target.includes('refused')) {
        backend = { checked: true, agent_id: probeAgentId, agent_name: probeAgent?.name || probeAgentId, mode: 'http', target, reachable: false, status: 'unreachable', reason_code: 'connection_refused', error: 'connection refused', message: 'Connection refused by backend host/port; confirm the backend service is listening.' }
      } else if (target.includes('timeout')) {
        backend = { checked: true, agent_id: probeAgentId, agent_name: probeAgent?.name || probeAgentId, mode: 'http', target, reachable: false, status: 'unreachable', reason_code: 'timeout', error: 'context deadline exceeded', message: 'Probe timed out waiting for the backend to respond.' }
      } else {
        backend = { checked: true, agent_id: probeAgentId, agent_name: probeAgent?.name || probeAgentId, mode: 'http', target, reachable: true, status: 'reachable', http_status_code: target.includes('unavailable') ? 503 : (target.includes('auth') ? 401 : 200), latency_ms: 12 }
      }
    }
    if (backend.http_status_code && input.expected_http_status) {
      backend.healthy = backend.http_status_code === input.expected_http_status
    }
    return { ...backend, index, checked_at: nowISO() }
  }
  const targets = input.backends?.length ? input.backends : [{}]
  const backends = checkBackend
    ? targets.flatMap((target, index) => input.backend_index == null || input.backend_index === index ? [probe(target, index)] : [])
    : []

  let dns = null
  if (checkDns) {
    const rawUrl = text(input.entry?.frontend_url)
    const domain = frontendHost(rawUrl).replace(/:\d+$/, '')
    const expectedIp = entryAgent?.last_seen_ip || ''
    if (!domain) {
      dns = { checked: true, status: 'invalid_domain', resolved_ips: [], expected_ips: [], message: 'Enter a valid website URL or domain name before checking DNS.' }
    } else if (/^\d{1,3}(\.\d{1,3}){3}$/.test(domain) || domain.includes(':')) {
      dns = { checked: true, domain, status: 'ip_literal', resolved_ips: [domain], expected_ips: [], message: 'Frontend address is an IP literal; DNS resolution is not required.' }
    } else if (domain.includes('unresolved') || domain.includes('unconfigured')) {
      dns = {
        checked: true,
        domain,
        status: 'unresolved',
        resolved_ips: [],
        expected_ips: expectedIp ? [expectedIp] : [],
        suggested_type: expectedIp ? 'A' : '',
        suggested_value: expectedIp,
        message: expectedIp
          ? `Domain ${domain} does not resolve yet; point an A record to ${expectedIp}.`
          : `Domain ${domain} does not resolve yet, and the entry node has no reported public IP.`
      }
    } else if (domain.includes('mismatch')) {
      dns = {
        checked: true,
        domain,
        status: 'mismatch',
        resolved_ips: ['203.0.113.99'],
        expected_ips: expectedIp ? [expectedIp] : ['198.51.100.10'],
        suggested_type: 'A',
        suggested_value: expectedIp || '198.51.100.10',
        message: `Domain ${domain} currently resolves to 203.0.113.99, which does not match entry node address ${expectedIp || '198.51.100.10'}.`
      }
    } else if (!expectedIp) {
      dns = {
        checked: true,
        domain,
        status: 'entry_ip_unknown',
        resolved_ips: ['198.51.100.10'],
        expected_ips: [],
        message: `Domain ${domain} resolves to 198.51.100.10, but the entry node has no reported address to compare against.`
      }
    } else {
      dns = {
        checked: true,
        domain,
        status: 'matched',
        resolved_ips: [expectedIp],
        expected_ips: [expectedIp],
        message: `Domain ${domain} resolves to the entry node address.`
      }
    }
  }

  return normalizeServicePreflight({
    preflight: {
      entry_agent_id: entryAgentId,
      entry_agent_name: entryAgent?.name || entryAgentId,
      entry_agent_platform: platform,
      service_agent_id: serviceAgentId,
      service_agent_name: serviceAgent?.name || serviceAgentId,
      firewall_command: buildMockFirewallCommand({ kind, entry: input.entry || {} }, platform),
      backend: backends[0] || null,
      backends,
      dns,
      blocking: false,
      checked_at: nowISO()
    }
  })
}

export async function createService(input = {}, options = {}) {
  await mockLatency(600)
  return withIdempotency(options, () => {
    const { errors, conflicts } = validateInput(input)
    rejectInvalid(errors, conflicts)
    const plan = buildPlan(input, null)
    const service = {
      ...storedFromInput(input, null),
      id: ++mockServiceIdCounter,
      revision: 1,
      state: { mock_pending: true },
      created_at: nowISO()
    }
    mockServices.push(service)
    refreshAgentServiceCounts()
    settleLater(service)
    return mutationResult(service, { plan })
  })
}

export async function updateService(id, input = {}, options = {}) {
  await mockLatency(600)
  return withIdempotency(options, () => {
    const stored = findStored(id)
    const { errors, conflicts } = validateInput(input, stored.id)
    rejectInvalid(errors, conflicts)
    beforeMockChange(stored, options)
    const plan = buildPlan(input, stored)
    const previousConfig = clone(stored)
    const next = storedFromInput(input, stored)
    Object.assign(stored, next, {
      revision: (Number(stored.revision) || 0) + 1,
      state: { ...(stored.state || {}), mock_pending: true, mock_changed: true }
    })
    if (plan.cutover) {
      stored.state.cutover = { mode: plan.cutover.mode, phase: 'waiting', started_at: nowISO(), previous: { config: previousConfig } }
      if (plan.cutover.mode === 'replace') {
        settleLater(stored, () => { delete stored.state.cutover })
      }
    } else {
      settleLater(stored)
    }
    refreshAgentServiceCounts()
    return mutationResult(stored, { plan })
  })
}

export async function patchService(id, patch = {}, options = {}) {
  await mockLatency(300)
  return withIdempotency(options, () => {
    const stored = findStored(id)
    beforeMockChange(stored, options)
    let revision = false
    if (patch.name != null) stored.name = text(patch.name)
    if (Array.isArray(patch.tags)) stored.tags = patch.tags.map(text).filter(Boolean)
    if (patch.enabled != null && (patch.enabled === true) !== stored.enabled) {
      stored.enabled = patch.enabled === true
      stored.revision = (Number(stored.revision) || 0) + 1
      stored.state = { ...(stored.state || {}), mock_pending: true }
      settleLater(stored)
      revision = true
    }
    if (patch.client_check) {
      stored.state = {
        ...(stored.state || {}),
        mock_changed: false,
        client_check: { confirmed: patch.client_check.confirmed === true, confirmed_at: nowISO(), note: text(patch.client_check.note) }
      }
    }
    stored.updated_at = nowISO()
    return mutationResult(stored, { revision })
  })
}

export async function deleteService(id, options = {}) {
  await mockLatency(400)
  return withIdempotency(options, () => {
    const stored = findStored(id)
    beforeMockChange(stored, options)
    stored.state = {
      ...(stored.state || {}),
      deletion: { pending: true, requested_at: nowISO(), retained: [] }
    }
    const result = mutationResult(stored)
    settleLater(stored, () => {
      const index = mockServices.indexOf(stored)
      if (index !== -1) mockServices.splice(index, 1)
    })
    return result
  })
}

export async function retryService(id, options = {}) {
  await mockLatency(400)
  return withIdempotency(options, () => {
    const stored = findStored(id)
    beforeMockChange(stored, options)
    stored.state = { ...(stored.state || {}), mock_pending: true }
    if (stored.state.certificate?.state === 'error') {
      stored.state.certificate = { ...stored.state.certificate, state: 'issuing', last_error: '' }
    }
    settleLater(stored, () => {
      if (stored.state?.certificate?.state === 'issuing') stored.state.certificate.state = 'ready'
    })
    return mutationResult(stored)
  })
}

function requireCutover(stored) {
  if (!stored.state?.cutover) {
    throw mockHttpError(400, 'invalid_argument', 'service has no entry cutover in progress')
  }
}

export async function completeServiceCutover(id, options = {}) {
  await mockLatency(400)
  return withIdempotency(options, () => {
    const stored = findStored(id)
    beforeMockChange(stored, options)
    requireCutover(stored)
    stored.state.cutover = { ...stored.state.cutover, phase: 'retiring' }
    settleLater(stored, () => { delete stored.state.cutover })
    return mutationResult(stored)
  })
}

export async function cancelServiceCutover(id, options = {}) {
  await mockLatency(400)
  return withIdempotency(options, () => {
    const stored = findStored(id)
    beforeMockChange(stored, options)
    requireCutover(stored)
    const previous = stored.state.cutover.previous?.config
    if (previous?.entry_agent_id) stored.entry_agent_id = previous.entry_agent_id
    if (previous?.entry) stored.entry = clone(previous.entry)
    delete stored.state.cutover
    stored.state.mock_pending = true
    settleLater(stored)
    refreshAgentServiceCounts()
    return mutationResult(stored)
  })
}

export async function diagnoseService(id) {
  await mockLatency(250)
  const stored = findStored(id)
  if (!stored.enabled) throw mockHttpError(400, 'invalid_argument', 'service is disabled')
  const proto = text(stored.entry?.protocol).toLowerCase()
  if (stored.kind === 'port' && proto !== 'tcp' && proto !== 'tcp_udp') {
    throw mockHttpError(400, 'invalid_argument', 'only tcp and tcp_udp port services support diagnostics')
  }
  const view = present(stored)
  const task = buildMockDiagnosticResult(stored.kind === 'web' ? 'http' : 'l4_tcp', Number(stored.id))
  task.agent_id = stored.entry_agent_id
  task.state = 'running'
  task.payload = { ...task.payload, service_id: stored.id, kind: stored.kind === 'web' ? 'http' : 'l4' }
  queueMockDiagnosticCompletion(stored.entry_agent_id, task)
  return {
    ok: true,
    task_id: task.id,
    agent_id: stored.entry_agent_id,
    task,
    remediations: view.remediations || [],
    listen_error: view.listen_error || null,
    protocol: stored.kind === 'port' ? proto : '',
    udp_note: stored.kind === 'port' && proto === 'tcp_udp'
      ? 'TCP side is actively probed; UDP is connectionless so only configuration sync and listener state are checked.'
      : ''
  }
}

export async function batchServices(action, ids, options = {}) {
  const body = buildServiceBatchInput(action, ids)
  const items = []
  for (const id of body.ids) {
    try {
      let result
      const version = options.versions?.[id]
      if (body.action === 'delete') result = await deleteService(id, { version })
      else result = await patchService(id, { enabled: body.action === 'enable' }, { version, planToken: options.planTokens?.[id] })
      items.push({ id, ok: true, error: '', fields: [], service: result.service, operation: result.service_operation })
    } catch (error) {
      items.push({ id, ok: false, error: error.message, fields: error.fields || [], service: null, operation: null })
    }
  }
  return {
    action: body.action,
    items,
    succeeded: items.filter((item) => item.ok).length,
    failed: items.filter((item) => !item.ok).length
  }
}

export async function fetchHTTPBackendProviders(agentId) {
  await mockLatency()
  return text(agentId) === 'local'
    ? [
        {
          kind: 'plugin_provider',
          instance_id: 'accelerator-sources',
          plugin_id: 'accelerator-sources',
          provider_id: 'default',
          display_name: 'Accelerator Sources (Default)',
          agent_id: 'local',
          ready_generation: 'dev-generation',
          state: 'active'
        },
        {
          kind: 'published_port',
          instance_id: 'local-port-offer',
          plugin_id: 'published-port-helper',
          display_name: 'Local Published Port (8096)',
          agent_id: 'local',
          state: 'active',
          resource_id: 'res-emby-8096',
          port: 8096
        }
      ]
    : []
}

// ---------------------------------------------------------------------------
// @deprecated rule-shaped reads (see api/serviceLegacyAdapters.js).
// ---------------------------------------------------------------------------

function entryViews(kind, agentId) {
  return listViews().filter((view) => view.kind === kind && view.entry_agent_id === text(agentId))
}

/** @deprecated Removed with the last rule-era page (F3b). */
export async function fetchRules(agentId) {
  await mockLatency()
  return entryViews('web', agentId).map(serviceToHttpRule)
}

/** @deprecated Removed with the last rule-era page (F3b). */
export async function fetchL4Rules(agentId) {
  await mockLatency()
  return entryViews('port', agentId).map(serviceToL4Rule)
}

/** @deprecated Removed with the last rule-era page (F3b). */
export async function fetchAllAgentsRules(agentIds) {
  await mockLatency()
  return groupRulesByAgent(listViews().filter((view) => view.kind === 'web').map(serviceToHttpRule), agentIds, 'rules')
}

/** @deprecated Removed with the last rule-era page (F3b). */
export async function fetchAllAgentsL4Rules(agentIds) {
  await mockLatency()
  return groupRulesByAgent(listViews().filter((view) => view.kind === 'port').map(serviceToL4Rule), agentIds, 'l4Rules')
}

function legacyPage(kind, params, project) {
  const page = queryServices({ ...params, kind })
  return { ...page, items: page.items.map(project) }
}

/** @deprecated Removed with the last rule-era page (F3b). */
export async function fetchHttpRulesPage(params = {}) {
  await mockLatency()
  return legacyPage('web', params, serviceToHttpRule)
}

/** @deprecated Removed with the last rule-era page (F3b). */
export async function fetchL4RulesPage(params = {}) {
  await mockLatency()
  return legacyPage('port', params, serviceToL4Rule)
}

/** Services whose entry is on agentId (traffic, agent and certificate mocks). */
function mockServicesOnAgent(agentId) {
  return mockServices.filter((service) => service.entry_agent_id === agentId)
}

/** Drop every service whose entry is on a deleted agent. */
function removeMockServicesOfAgent(agentId) {
  for (let index = mockServices.length - 1; index >= 0; index -= 1) {
    if (mockServices[index].entry_agent_id === agentId) mockServices.splice(index, 1)
  }
  refreshAgentServiceCounts()
}

/** { id, name, kind, entry_agent_id } references, as the backend reports them. */
function mockServiceReference(service) {
  return { id: service.id, name: service.name, kind: service.kind, entry_agent_id: service.entry_agent_id }
}

/** Web services served under a certificate domain (exact or wildcard). */
function mockServicesUsingDomain(domain) {
  const value = text(domain).toLowerCase()
  if (!value) return []
  const wildcard = value.startsWith('*.') ? value.slice(1) : ''
  return mockServices.filter((service) => {
    if (service.kind !== 'web') return false
    const host = frontendHost(service.entry?.frontend_url).replace(/:\d+$/, '')
    return host === value || (wildcard && host.endsWith(wildcard))
  }).map(mockServiceReference)
}

/** Present every stored service (dashboard attention summary). */
function listMockServiceViews() {
  return listViews()
}

export {
  mockServices,
  mockServicesOnAgent,
  removeMockServicesOfAgent,
  mockServiceReference,
  mockServicesUsingDomain,
  listMockServiceViews,
  refreshAgentServiceCounts
}
