// Deterministic scale fixtures: 5000 agents, 5000 relay listeners and 1000
// services by default, built from a seeded PRNG so every run (and every
// consumer) sees exactly the same data for the same options.
//
// Shared by the DEV mocks (flag `scale` in localStorage panel_dev_mock_flags,
// see src/api/devMocks/areas/_scenarios.js) and by the capture fixtures
// (NRE_CAPTURE_SCALE=large, see scripts/capture/fixtures.mjs). Pure module:
// no Node or browser APIs, so Vite can bundle it into the DEV mocks.
//
// Shapes follow the DEV mock stores: agents as in _agentFixtures.js, relay
// listeners as stored relay listener records (grouped by agent with
// listenersByAgent), services as stored service rows (views are derived on
// read by the mocks).

export const SCALE_DEFAULTS = Object.freeze({
  agents: 5000,
  listeners: 5000,
  services: 1000,
  seed: 20261219,
  // Fixed reference time so the generated timestamps are reproducible.
  now: Date.parse('2026-12-19T08:00:00Z')
})

/** mulberry32: small, fast and deterministic 32-bit PRNG returning [0, 1). */
export function createPrng(seed) {
  let state = (Number(seed) >>> 0) || 1
  return function next() {
    state = (state + 0x6D2B79F5) >>> 0
    let value = state
    value = Math.imul(value ^ (value >>> 15), value | 1)
    value ^= value + Math.imul(value ^ (value >>> 7), value | 61)
    return ((value ^ (value >>> 14)) >>> 0) / 4294967296
  }
}

function pick(random, list) {
  return list[Math.floor(random() * list.length) % list.length]
}

function chance(random, probability) {
  return random() < probability
}

function intBetween(random, min, max) {
  return min + Math.floor(random() * (max - min + 1))
}

const REGIONS = Object.freeze([
  { prefix: 'hk', name: '香港', domain: 'hk.nodes.example.net' },
  { prefix: 'sg', name: '新加坡', domain: 'sg.nodes.example.net' },
  { prefix: 'jp', name: '东京', domain: 'jp.nodes.example.net' },
  { prefix: 'kr', name: '首尔', domain: 'kr.nodes.example.net' },
  { prefix: 'tw', name: '台北', domain: 'tw.nodes.example.net' },
  { prefix: 'us-west', name: '美西', domain: 'usw.nodes.example.net' },
  { prefix: 'us-east', name: '美东', domain: 'use.nodes.example.net' },
  { prefix: 'ca', name: '加拿大', domain: 'ca.nodes.example.net' },
  { prefix: 'de', name: '法兰克福', domain: 'de.nodes.example.net' },
  { prefix: 'uk', name: '伦敦', domain: 'uk.nodes.example.net' },
  { prefix: 'fr', name: '巴黎', domain: 'fr.nodes.example.net' },
  { prefix: 'nl', name: '阿姆斯特丹', domain: 'nl.nodes.example.net' },
  { prefix: 'cn-bj', name: '北京', domain: 'bj.nodes.example.net' },
  { prefix: 'cn-sh', name: '上海', domain: 'sh.nodes.example.net' },
  { prefix: 'cn-gz', name: '广州', domain: 'gz.nodes.example.net' },
  { prefix: 'cn-cd', name: '成都', domain: 'cd.nodes.example.net' },
  { prefix: 'au', name: '悉尼', domain: 'au.nodes.example.net' },
  { prefix: 'in', name: '孟买', domain: 'in.nodes.example.net' },
  { prefix: 'br', name: '圣保罗', domain: 'br.nodes.example.net' },
  { prefix: 'za', name: '约翰内斯堡', domain: 'za.nodes.example.net' }
])

const AGENT_ROLE_TAGS = Object.freeze(['edge', 'core', 'relay', 'media', 'backup', 'gpu', 'iplc', 'bgp'])
const WEB_TEMPLATES = Object.freeze([
  { name: 'emby', port: 8096, tags: ['emby', 'media'] },
  { name: 'jellyfin', port: 8096, tags: ['jellyfin', 'media'] },
  { name: 'plex', port: 32400, tags: ['plex', 'media'] },
  { name: 'navidrome', port: 4533, tags: ['music'] },
  { name: 'nextcloud', port: 8443, tags: ['cloud'] },
  { name: 'gitea', port: 3000, tags: ['git'] },
  { name: 'grafana', port: 3000, tags: ['monitor'] },
  { name: 'vaultwarden', port: 80, tags: ['password'] },
  { name: 'homeassistant', port: 8123, tags: ['iot'] },
  { name: 'wiki', port: 3000, tags: ['docs'] }
])
const PORT_TEMPLATES = Object.freeze([
  { protocol: 'tcp', port: 25565, tags: ['game'], host: 'game' },
  { protocol: 'udp', port: 3478, tags: ['rtc'], host: 'voice' },
  { protocol: 'tcp', port: 3306, tags: ['db'], host: 'mysql' },
  { protocol: 'tcp', port: 6379, tags: ['cache'], host: 'redis' },
  { protocol: 'tcp', port: 22, tags: ['ssh'], host: 'bastion' },
  { protocol: 'udp', port: 51820, tags: ['vpn'], host: 'wg' }
])
const WEB_DOMAINS = Object.freeze(['scale.example.com', 'media.example.org', 'apps.example.net', 'svc.example.io'])

function pad(value, size) {
  return String(value).padStart(size, '0')
}

/** Stable agent id for index i (0 is the local master node). */
export function scaleAgentId(index) {
  return index === 0 ? 'local' : `node-${pad(index, 4)}`
}

function buildAgent(index, random, now) {
  const id = scaleAgentId(index)
  const region = REGIONS[index % REGIONS.length]
  const local = index === 0
  const roleTag = pick(random, AGENT_ROLE_TAGS)
  const tags = local ? ['local'] : [region.prefix, roleTag]
  if (!local && chance(random, 0.15)) tags.push(pick(random, AGENT_ROLE_TAGS.filter((tag) => tag !== roleTag)))
  const offline = !local && chance(random, 0.12)
  const master = !local && chance(random, 0.2)
  const revision = intBetween(random, 1, 40)
  const pending = !offline && chance(random, 0.06)
  const failed = !offline && !pending && chance(random, 0.04)
  const blocked = !local && chance(random, 0.02)
  const lastSeenMs = offline ? now - intBetween(random, 2, 72 * 60) * 60 * 1000 : now - intBetween(random, 0, 25) * 1000
  const agent = {
    id,
    name: local ? '本机 Agent' : `${region.name}-${pad(Math.floor(index / REGIONS.length) + 1, 3)}`,
    agent_url: master ? `http://${id}.${region.domain}:8080` : '',
    version: blocked ? '0.9.4' : '1.0.0',
    runtime_package_version: '1.0.0',
    runtime_package_platform: 'linux',
    runtime_package_arch: index % 3 === 0 ? 'arm64' : 'amd64',
    runtime_package_sha256: `scale-runtime-${id}`,
    desired_package_sha256: `scale-runtime-${id}`,
    package_sync_status: 'aligned',
    tags,
    mode: local ? 'local' : (master ? 'master' : 'pull'),
    status: offline ? 'offline' : 'online',
    is_local: local,
    outbound_proxy_url: '',
    last_seen_at: new Date(lastSeenMs).toISOString(),
    last_seen_ip: `10.${Math.floor(index / 250) % 250}.${index % 250}.${10 + (index % 7)}`,
    services_count: { web: 0, port: 0 },
    desired_revision: revision,
    current_revision: pending ? revision - 1 : revision,
    last_apply_revision: pending ? revision - 1 : revision,
    last_apply_status: failed ? 'failed' : 'success',
    last_apply_message: failed ? 'nginx config test failed' : ''
  }
  if (blocked) agent.config_blocked = 'needs_upgrade'
  return agent
}

function buildListener(index, agent, random) {
  const id = index + 1
  const transport = chance(random, 0.2) ? 'quic' : 'tls_tcp'
  const port = 20000 + (index % 40000)
  const region = agent.tags[0] || 'relay'
  return {
    id,
    agent_id: agent.id,
    name: `relay-${region}-${pad(id, 4)}`,
    bind_hosts: ['0.0.0.0'],
    listen_port: port,
    public_host: `${agent.id}.relay.example.net`,
    public_port: port,
    enabled: !chance(random, 0.08),
    certificate_id: null,
    certificate_source: 'auto_relay_ca',
    trust_mode_source: 'auto',
    tls_mode: 'pin_and_ca',
    transport_mode: transport,
    allow_transport_fallback: true,
    obfs_mode: transport === 'tls_tcp' && chance(random, 0.3) ? 'early_window_v2' : 'off',
    pin_set: [{ type: 'spki_sha256', value: `scale-pin-${id}` }],
    trusted_ca_certificate_ids: [],
    allow_self_signed: true,
    tags: chance(random, 0.5) ? ['relay', region] : ['relay'],
    revision: 1
  }
}

function buildService(index, random, context) {
  const { agents, listeners, entryPool, seedTime } = context
  const id = index + 1
  const entry = agents[entryPool[Math.floor(random() * entryPool.length) % entryPool.length]]
  const web = chance(random, 0.7)
  const enabled = !chance(random, 0.08)
  const base = {
    id,
    entry_agent_id: entry.id,
    enabled,
    load_balancing: { strategy: pick(random, ['adaptive', 'round_robin', 'random']) },
    options: {},
    revision: intBetween(random, 1, 6),
    state: {},
    created_at: seedTime,
    updated_at: seedTime
  }
  let service
  if (web) {
    const template = pick(random, WEB_TEMPLATES)
    const https = chance(random, 0.75)
    const host = `${template.name}-${pad(id, 4)}.${pick(random, WEB_DOMAINS)}`
    service = {
      ...base,
      kind: 'web',
      name: `${template.name}-${pad(id, 4)}`,
      tags: [...template.tags, https ? 'https' : 'http'],
      entry: { frontend_url: `${https ? 'https' : 'http'}://${host}` },
      backends: [{ url: `http://192.168.${(id >> 8) & 255}.${id & 255}:${template.port}` }],
      options: { proxy_redirect: true, pass_proxy_headers: true }
    }
    if (https) {
      service.state.certificate = chance(random, 0.04)
        ? { state: 'error', domain: host, last_error: 'ACME DNS challenge failed', checked_at: seedTime }
        : { state: 'ready', domain: host, checked_at: seedTime }
    }
  } else {
    const template = pick(random, PORT_TEMPLATES)
    const port = template.port + (id % 500)
    service = {
      ...base,
      kind: 'port',
      name: `${template.host}-${pad(id, 4)}`,
      tags: [template.protocol.toUpperCase(), ...template.tags],
      entry: { protocol: template.protocol, listen_host: '0.0.0.0', listen_port: port, listen_mode: 'tcp' },
      backends: [{ host: `10.${(id >> 8) & 255}.${id & 255}.20`, port }]
    }
  }
  // About a third of the services go through 1-3 relay hops on listeners of
  // other nodes; the last hop's node dials the backend.
  if (chance(random, 0.35) && listeners.length) {
    const hops = intBetween(random, 1, 3)
    const layers = []
    const used = new Set()
    for (let hop = 0; hop < hops; hop += 1) {
      let listener = null
      for (let attempt = 0; attempt < 8 && !listener; attempt += 1) {
        const candidate = listeners[Math.floor(random() * listeners.length) % listeners.length]
        if (candidate.agent_id !== entry.id && !used.has(candidate.id)) listener = candidate
      }
      if (!listener) break
      used.add(listener.id)
      layers.push([listener.id])
    }
    if (layers.length) {
      const last = listeners[layers[layers.length - 1][0] - 1]
      service.routing = { path_mode: 'relay', relay_layers: layers }
      service.service_agent_id = last.agent_id
    }
  }
  if (!service.routing) service.routing = { path_mode: chance(random, 0.5) ? 'auto' : 'direct' }
  return service
}

/**
 * Deterministic traffic for one key (agent or service id): rx/tx bytes for
 * the current cycle. Independent of generation order so lookups stay stable
 * when the mocks mutate their stores.
 */
export function scaleTrafficBytes(key, seed = SCALE_DEFAULTS.seed) {
  let hash = (Number(seed) >>> 0) ^ 0x811C9DC5
  const value = String(key)
  for (let index = 0; index < value.length; index += 1) {
    hash = Math.imul(hash ^ value.charCodeAt(index), 0x01000193) >>> 0
  }
  const random = createPrng(hash)
  const scale = 1024 * 1024
  const rx = Math.round((random() * 4000 + 20) * scale)
  const tx = Math.round((random() * 2500 + 10) * scale)
  return { rx_bytes: rx, tx_bytes: tx }
}

/**
 * Generate the scale data set. Options override SCALE_DEFAULTS (agents,
 * listeners, services, seed, now). The same options always produce the same
 * result.
 */
export function generateScaleFixtures(options = {}) {
  const config = { ...SCALE_DEFAULTS, ...options }
  const agentCount = Math.max(1, Math.trunc(config.agents))
  const listenerCount = Math.max(0, Math.trunc(config.listeners))
  const serviceCount = Math.max(0, Math.trunc(config.services))
  const random = createPrng(config.seed)
  const now = Number(config.now) || SCALE_DEFAULTS.now
  const seedTime = new Date(now - 30 * 24 * 3600 * 1000).toISOString()

  const agents = Array.from({ length: agentCount }, (_, index) => buildAgent(index, random, now))

  // Listeners spread over the fleet; relay-tagged nodes host more of them.
  const listeners = []
  for (let index = 0; index < listenerCount; index += 1) {
    const agentIndex = agentCount === 1 ? 0 : 1 + Math.floor(random() * (agentCount - 1))
    listeners.push(buildListener(index, agents[agentIndex], random))
  }

  // Service entries concentrate on a few hundred nodes, like real fleets.
  const entryPool = Array.from({ length: Math.min(agentCount, 300) }, (_, index) => index)
  const services = Array.from({ length: serviceCount }, (_, index) => buildService(index, random, { agents, listeners, entryPool, seedTime }))

  // Relay listeners that serve exactly one service are owned by it.
  const listenerUse = new Map()
  for (const service of services) {
    for (const layer of service.routing?.relay_layers || []) {
      for (const listenerId of layer) listenerUse.set(listenerId, [...(listenerUse.get(listenerId) || []), service.id])
    }
  }
  for (const [listenerId, serviceIds] of listenerUse) {
    if (serviceIds.length === 1 && random() < 0.5) listeners[listenerId - 1].managed_by_service_id = serviceIds[0]
  }

  // services_count follows the entry node.
  const agentIndex = new Map(agents.map((agent, index) => [agent.id, index]))
  for (const service of services) {
    const agent = agents[agentIndex.get(service.entry_agent_id)]
    agent.services_count[service.kind] += 1
  }

  return {
    config: { agents: agentCount, listeners: listenerCount, services: serviceCount, seed: config.seed, now },
    agents,
    listeners,
    services
  }
}

/** Relay listeners grouped by agent id, the DEV mock store layout. */
export function listenersByAgent(listeners) {
  const grouped = {}
  for (const listener of listeners || []) {
    if (!grouped[listener.agent_id]) grouped[listener.agent_id] = []
    grouped[listener.agent_id].push(listener)
  }
  return grouped
}

let cached = null

/** Default-size data set, generated once per process. */
export function defaultScaleFixtures() {
  if (!cached) cached = generateScaleFixtures()
  return cached
}
