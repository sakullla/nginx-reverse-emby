// Area: relay listeners.
import {
  api,
  isDev,
  longRunningRequest,
  paginateMockItems,
  resolveMockListAgentId,
  sleep
} from './_shared.js'
import { mockAgents } from './_agentFixtures.js'
import { fetchAgents } from './agents.js'
import { isMockSystemRelayCA, mockCertsByAgent } from './certs.js'
import { LOCAL_AGENT_ID, readMockScenario } from './_scenarios.js'

export async function fetchAllAgentsRelayListeners(agentIds) {
  if (isDev) {
    await sleep()
    return agentIds.map((agentId) => ({
      agentId,
      listeners: (mockRelayListenersByAgent[agentId] || []).map((item) => normalizeMockRelayListenerRecord(item))
    }))
  }
  const results = await Promise.allSettled(
    agentIds.map((agentId) =>
      api.get(`/agents/${encodeURIComponent(agentId)}/relay-listeners`).then(({ data }) => ({
        agentId,
        listeners: data.listeners || []
      }))
    )
  )
  return results
    .filter((r) => r.status === 'fulfilled')
    .map((r) => r.value)
}

const mockRelayListenersByAgent = {
  local: [
    {
      id: 1,
      agent_id: 'local',
      name: 'relay-a',
      bind_hosts: ['0.0.0.0', '127.0.0.1'],
      listen_port: 7443,
      public_host: 'relay-a.example.com',
      public_port: 7443,
      enabled: true,
      certificate_id: 3,
      certificate_source: 'auto_relay_ca',
      trust_mode_source: 'auto',
      tls_mode: 'pin_and_ca',
      transport_mode: 'tls_tcp',
      allow_transport_fallback: true,
      obfs_mode: 'early_window_v2',
      pin_set: [{ type: 'spki_sha256', value: 'derived-pin-a' }],
      trusted_ca_certificate_ids: [2],
      allow_self_signed: true,
      tags: ['relay', 'shared'],
      revision: 1
    },
  ],
  'edge-1': [
    {
      id: 2,
      agent_id: 'edge-1',
      name: 'relay-b',
      bind_hosts: ['0.0.0.0'],
      listen_port: 8443,
      public_host: 'relay-b.example.com',
      enabled: true,
      certificate_id: 2,
      certificate_source: 'auto_relay_ca',
      trust_mode_source: 'auto',
      tls_mode: 'pin_and_ca',
      transport_mode: 'quic',
      allow_transport_fallback: true,
      obfs_mode: 'off',
      pin_set: [{ type: 'spki_sha256', value: 'derived-pin-b' }],
      trusted_ca_certificate_ids: [4],
      allow_self_signed: true,
      tags: ['relay', 'shared'],
      revision: 3
    },
    {
      id: 4,
      agent_id: 'edge-1',
      name: 'relay-d',
      bind_hosts: ['0.0.0.0'],
      listen_port: 9443,
      public_host: 'relay-d.example.com',
      enabled: true,
      certificate_id: 2,
      certificate_source: 'auto_relay_ca',
      trust_mode_source: 'auto',
      tls_mode: 'pin_and_ca',
      transport_mode: 'tls_tcp',
      allow_transport_fallback: true,
      obfs_mode: 'off',
      pin_set: [{ type: 'spki_sha256', value: 'derived-pin-d' }],
      trusted_ca_certificate_ids: [4],
      allow_self_signed: true,
      tags: ['relay', 'shared'],
      revision: 1
    }
  ]
}

// Scenario flag singleNode (panel_dev_mock_flags): only the local listeners.
if (readMockScenario().singleNode) {
  for (const agentId of Object.keys(mockRelayListenersByAgent)) {
    if (agentId !== LOCAL_AGENT_ID) delete mockRelayListenersByAgent[agentId]
  }
}

let mockRelayListenerIdCounter = 5

function findMockRelayListenerCertificate(agentId, certificateId) {
  const certificates = mockCertsByAgent[agentId] || []
  if (certificateId != null) {
    const selected = certificates.find((cert) => Number(cert.id) === Number(certificateId))
    if (selected) return selected
  }
  return certificates.find((cert) => cert.usage === 'relay_tunnel' && cert.certificate_type === 'internal_ca')
    || certificates.find((cert) => cert.usage === 'relay_tunnel')
    || certificates[0]
    || null
}

function findMockRelayCA(agentId) {
  const certificates = mockCertsByAgent[agentId] || []
  return certificates.find((cert) => isMockSystemRelayCA(cert) || cert.usage === 'relay_ca')
    || (mockCertsByAgent.local || []).find((cert) => isMockSystemRelayCA(cert) || cert.usage === 'relay_ca')
    || null
}

function buildMockAutoPin(certificate) {
  const source = String(certificate?.domain || certificate?.id || 'relay').toLowerCase()
  const suffix = source
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '')
    .split('-')
    .filter(Boolean)
    .slice(-2)
    .join('-') || 'relay'
  return [{
    type: 'spki_sha256',
    value: `derived-pin-${suffix}`
  }]
}

function normalizeRelayPort(raw) {
  if (raw == null || String(raw).trim() === '') return null
  const value = Number(raw)
  if (!Number.isInteger(value) || value < 1 || value > 65535) return null
  return value
}

function normalizeRelayBindHosts(rawBindHosts, legacyListenHost) {
  const source = Array.isArray(rawBindHosts)
    ? rawBindHosts
    : [rawBindHosts ?? legacyListenHost ?? '0.0.0.0']
  const deduped = []
  const seen = new Set()
  for (const item of source) {
    const host = String(item || '').trim()
    if (!host || seen.has(host)) continue
    seen.add(host)
    deduped.push(host)
  }
  return deduped.length ? deduped : ['0.0.0.0']
}

function normalizeRelayTransportMode(value) {
  return value === 'quic' ? 'quic' : 'tls_tcp'
}

function normalizeRelayObfsMode(value, transportMode) {
  if (transportMode !== 'tls_tcp') return 'off'
  return value === 'early_window_v2' ? 'early_window_v2' : 'off'
}

function normalizeMockRelayListenerRecord(record = {}) {
  const {
    bind_hosts: rawBindHosts,
    listen_host: legacyListenHost,
    public_host: rawPublicHost,
    public_port: rawPublicPort,
    ...rest
  } = record
  const transportMode = normalizeRelayTransportMode(record.transport_mode)
  const normalized = {
    ...rest,
    bind_hosts: normalizeRelayBindHosts(rawBindHosts, legacyListenHost),
    transport_mode: transportMode,
    relay_acceleration: record.relay_acceleration === true,
    allow_transport_fallback: record.allow_transport_fallback !== false,
    obfs_mode: normalizeRelayObfsMode(record.obfs_mode, transportMode)
  }
  const publicHost = String(rawPublicHost || '').trim()
  const publicPort = normalizeRelayPort(rawPublicPort)
  if (publicHost) normalized.public_host = publicHost
  if (publicPort != null) normalized.public_port = publicPort
  return normalized
}

function normalizeMockRelayListenerPayload(agentId, payload = {}) {
  const normalizedRecord = normalizeMockRelayListenerRecord(payload)
  const certificateSource = payload.certificate_source === 'existing_certificate' ? 'existing_certificate' : 'auto_relay_ca'
  const trustModeSource = payload.trust_mode_source === 'custom' ? 'custom' : 'auto'
  const transportMode = normalizeRelayTransportMode(payload.transport_mode)
  const hasPublicPortInput = payload.public_port != null && String(payload.public_port).trim() !== ''
  if (hasPublicPortInput && normalizeRelayPort(payload.public_port) == null) {
    throw new Error('public_port must be an integer between 1 and 65535')
  }
  const pinSet = Array.isArray(payload.pin_set)
    ? payload.pin_set
      .map((entry) => ({
        type: String(entry?.type || '').trim(),
        value: String(entry?.value || '').trim()
      }))
      .filter((entry) => entry.type && entry.value)
    : []
  const trustedCa = Array.isArray(payload.trusted_ca_certificate_ids)
    ? [...new Set(payload.trusted_ca_certificate_ids
      .map((id) => Number(id))
      .filter((id) => Number.isInteger(id) && id > 0))]
    : []
  const certificate = certificateSource === 'existing_certificate' && payload.certificate_id == null
    ? null
    : findMockRelayListenerCertificate(agentId, payload.certificate_id)
  const relayCA = findMockRelayCA(agentId)
  const certificateId = certificate
    ? Number(certificate.id)
    : (payload.certificate_id == null ? null : Number(payload.certificate_id))
  const tlsMode = String(payload.tls_mode || 'pin_and_ca')
  if (!['pin_only', 'ca_only', 'pin_or_ca', 'pin_and_ca'].includes(tlsMode)) {
    throw new Error('tls_mode must be pin_only, ca_only, pin_or_ca, or pin_and_ca')
  }
  if (payload.enabled !== false && certificateSource === 'existing_certificate' && certificateId == null) {
    throw new Error('certificate_id is required when relay listener is enabled')
  }
  if (trustModeSource === 'custom') {
    if (tlsMode === 'pin_only' && !pinSet.length) {
      throw new Error('pin_only requires pin_set')
    }
    if (tlsMode === 'ca_only' && !trustedCa.length) {
      throw new Error('ca_only requires trusted_ca_certificate_ids')
    }
    if (tlsMode === 'pin_and_ca' && (!pinSet.length || !trustedCa.length)) {
      throw new Error('pin_and_ca requires both pin_set and trusted_ca_certificate_ids')
    }
    if (tlsMode === 'pin_or_ca' && !pinSet.length && !trustedCa.length) {
      throw new Error('pin_or_ca requires pin_set or trusted_ca_certificate_ids')
    }
  }
  const derivedPinSet = trustModeSource === 'auto'
    ? buildMockAutoPin(certificate)
    : pinSet
  const derivedTrustedCa = trustModeSource === 'auto'
    ? (relayCA ? [Number(relayCA.id)] : [])
    : trustedCa
  return {
    ...normalizedRecord,
    certificate_id: certificateId,
    certificate_source: certificateSource,
    trust_mode_source: trustModeSource,
    transport_mode: transportMode,
    allow_transport_fallback: payload.allow_transport_fallback !== false,
    obfs_mode: transportMode === 'tls_tcp'
      ? normalizeRelayObfsMode(payload.obfs_mode, transportMode)
      : 'off',
    pin_set: derivedPinSet,
    trusted_ca_certificate_ids: derivedTrustedCa,
    tls_mode: trustModeSource === 'auto' ? 'pin_and_ca' : tlsMode,
    allow_self_signed: trustModeSource === 'auto'
      ? true
      : payload.allow_self_signed === true
  }
}

function ensureDevRelayAgentExists(agentId) {
  const exists = mockAgents.some((agent) => String(agent.id) === String(agentId))
  if (!exists) {
    throw new Error(`Agent not found: ${agentId}`)
  }
}

export async function fetchRelayListeners(agentId) {
  if (isDev) {
    await sleep()
    ensureDevRelayAgentExists(agentId)
    return (mockRelayListenersByAgent[agentId] || []).map((item) => normalizeMockRelayListenerRecord(item))
  }
  const { data } = await api.get(`/agents/${encodeURIComponent(agentId)}/relay-listeners`)
  return data.listeners || []
}

export async function fetchAllRelayListeners() {
  if (isDev) {
    await sleep()
    const agentNameById = new Map(mockAgents.map((agent) => [String(agent.id), agent.name || agent.id]))
    return Object.entries(mockRelayListenersByAgent).flatMap(([agentId, listeners]) =>
      (listeners || []).map((listener) => ({
        ...normalizeMockRelayListenerRecord(listener),
        id: Number(listener.id),
        agent_id: String(listener.agent_id || agentId),
        agent_name: agentNameById.get(String(listener.agent_id || agentId)) || String(listener.agent_id || agentId)
      }))
    )
  }
  const agents = await fetchAgents()
  const activeAgents = Array.isArray(agents)
    ? agents.filter((agent) => String(agent?.id || '').trim())
    : []
  const agentNameById = new Map(
    activeAgents.map((agent) => [String(agent.id), agent.name || agent.id])
  )
  const results = await Promise.allSettled(
    activeAgents.map((agent) =>
      fetchRelayListeners(agent.id).then((listeners) =>
        (listeners || []).map((listener) => ({
          ...listener,
          id: Number(listener.id),
          agent_id: String(listener.agent_id || agent.id),
          agent_name: agentNameById.get(String(listener.agent_id || agent.id)) || String(listener.agent_id || agent.id)
        }))
      )
    )
  )
  return results
    .filter((item) => item.status === 'fulfilled')
    .flatMap((item) => item.value)
}

export async function createRelayListener(agentId, payload) {
  if (isDev) {
    await sleep()
    ensureDevRelayAgentExists(agentId)
    const normalizedPayload = normalizeMockRelayListenerPayload(agentId, payload)
    const item = {
      id: ++mockRelayListenerIdCounter,
      agent_id: agentId,
      revision: Date.now(),
      ...normalizedPayload
    }
    mockRelayListenersByAgent[agentId] = mockRelayListenersByAgent[agentId] || []
    mockRelayListenersByAgent[agentId].push(item)
    return normalizeMockRelayListenerRecord(item)
  }
  const { data } = await api.post(
    `/agents/${encodeURIComponent(agentId)}/relay-listeners`,
    payload,
    longRunningRequest
  )
  return data.listener
}

export async function updateRelayListener(agentId, id, payload) {
  if (isDev) {
    await sleep()
    ensureDevRelayAgentExists(agentId)
    const list = mockRelayListenersByAgent[agentId] || []
    const idx = list.findIndex((item) => String(item.id) === String(id))
    if (idx === -1) return null
    const normalizedPayload = normalizeMockRelayListenerPayload(agentId, { ...list[idx], ...payload })
    list[idx] = normalizeMockRelayListenerRecord({ ...list[idx], ...normalizedPayload })
    return normalizeMockRelayListenerRecord(list[idx])
  }
  const { data } = await api.put(
    `/agents/${encodeURIComponent(agentId)}/relay-listeners/${encodeURIComponent(id)}`,
    payload,
    longRunningRequest
  )
  return data.listener
}

export async function deleteRelayListener(agentId, id) {
  if (isDev) {
    await sleep()
    ensureDevRelayAgentExists(agentId)
    const list = mockRelayListenersByAgent[agentId] || []
    const idx = list.findIndex((item) => String(item.id) === String(id))
    if (idx === -1) return null
    return list.splice(idx, 1)[0]
  }
  const { data } = await api.delete(
    `/agents/${encodeURIComponent(agentId)}/relay-listeners/${encodeURIComponent(id)}`,
    longRunningRequest
  )
  return data.listener
}


function listMockRelayListeners(agentId) {
  const agentNameById = new Map(mockAgents.map((agent) => [String(agent.id), agent.name || agent.id]))
  if (agentId) {
    return (mockRelayListenersByAgent[agentId] || []).map((listener) => ({
      ...normalizeMockRelayListenerRecord(listener),
      id: Number(listener.id),
      agent_id: String(listener.agent_id || agentId),
      agent_name: agentNameById.get(String(listener.agent_id || agentId)) || String(listener.agent_id || agentId)
    }))
  }
  return Object.entries(mockRelayListenersByAgent).flatMap(([id, listeners]) =>
    (listeners || []).map((listener) => ({
      ...normalizeMockRelayListenerRecord(listener),
      id: Number(listener.id),
      agent_id: String(listener.agent_id || id),
      agent_name: agentNameById.get(String(listener.agent_id || id)) || String(listener.agent_id || id)
    }))
  )
}

export async function fetchRelayListenersPage(params = {}) {
  await sleep()
  const agentId = resolveMockListAgentId(params)
  return paginateMockItems(listMockRelayListeners(agentId), params)
}

export { mockRelayListenersByAgent }
