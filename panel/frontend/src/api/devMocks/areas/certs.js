// Area: certificates.
import {
  api,
  isDev,
  longRunningRequest,
  paginateMockItems,
  resolveMockListAgentId,
  sleep,
  SYSTEM_RELAY_CA_TAG,
  SYSTEM_RELAY_TUNNEL_TAG
} from './_shared.js'
import { mockAgents } from './_agentFixtures.js'
import { mockServicesUsingDomain } from './services.js'
import { LOCAL_AGENT_ID, makeCertificateHealthy, readMockScenario } from './_scenarios.js'

// Certificates (per-agent, like HTTP/L4). Ids are unique across nodes, as in
// the backend: the overview counts certificates by id.
const MOCK_CERT_NOT_AFTER_FAR = new Date(Date.now() + 90 * 24 * 60 * 60 * 1000).toISOString()
const MOCK_CERT_NOT_AFTER_NEAR = new Date(Date.now() + 7 * 24 * 60 * 60 * 1000).toISOString()
const MOCK_CERT_NOT_AFTER_PAST = new Date(Date.now() - 5 * 24 * 60 * 60 * 1000).toISOString()

const mockCertsByAgent = {
  local: [
    { id: 1, domain: 'media.example.com', enabled: true, scope: 'domain', issuer_mode: 'master_cf_dns', usage: 'https', certificate_type: 'acme', self_signed: false, status: 'active', last_issue_at: new Date().toISOString(), not_after: MOCK_CERT_NOT_AFTER_FAR, last_error: '', tags: ['media', 'streaming'] },
    { id: 2, domain: '__relay-ca.internal', enabled: true, scope: 'domain', issuer_mode: 'local_http01', usage: 'relay_ca', certificate_type: 'internal_ca', self_signed: true, status: 'active', last_issue_at: new Date().toISOString(), not_after: MOCK_CERT_NOT_AFTER_FAR, last_error: '', tags: ['system', SYSTEM_RELAY_CA_TAG] },
    { id: 3, domain: 'relay-local.local.relay.internal', enabled: true, scope: 'domain', issuer_mode: 'local_http01', usage: 'relay_tunnel', certificate_type: 'internal_ca', self_signed: false, status: 'active', last_issue_at: new Date().toISOString(), not_after: MOCK_CERT_NOT_AFTER_NEAR, last_error: '', tags: ['relay', 'listener:1', SYSTEM_RELAY_TUNNEL_TAG] }
  ],
  'edge-1': [
    { id: 4, domain: 'media.example.com', enabled: true, scope: 'domain', issuer_mode: 'master_cf_dns', usage: 'https', certificate_type: 'acme', self_signed: false, status: 'active', last_issue_at: new Date().toISOString(), not_after: MOCK_CERT_NOT_AFTER_FAR, last_error: '', tags: ['media'] },
    { id: 5, domain: 'relay-edge-1.relay.internal', enabled: true, scope: 'domain', issuer_mode: 'local_http01', usage: 'relay_tunnel', certificate_type: 'internal_ca', self_signed: false, status: 'active', last_issue_at: new Date().toISOString(), not_after: MOCK_CERT_NOT_AFTER_NEAR, last_error: '', tags: ['relay', 'listener:2', SYSTEM_RELAY_TUNNEL_TAG] },
    { id: 6, domain: 'relay-uploaded.example.com', enabled: true, scope: 'domain', issuer_mode: 'local_http01', usage: 'relay_tunnel', certificate_type: 'uploaded', self_signed: true, status: 'active', last_issue_at: new Date().toISOString(), not_after: MOCK_CERT_NOT_AFTER_PAST, last_error: '', tags: ['relay', 'uploaded'] },
    { id: 7, domain: '__relay-ca.internal', enabled: true, scope: 'domain', issuer_mode: 'local_http01', usage: 'relay_ca', certificate_type: 'internal_ca', self_signed: true, status: 'active', last_issue_at: new Date().toISOString(), not_after: MOCK_CERT_NOT_AFTER_FAR, last_error: '', tags: ['system', SYSTEM_RELAY_CA_TAG] }
  ],
  'edge-2': [
    { id: 8, domain: 'media.example.com', enabled: true, scope: 'domain', issuer_mode: 'local_http01', usage: 'mixed', certificate_type: 'acme', self_signed: false, status: 'error', last_issue_at: '', not_after: MOCK_CERT_NOT_AFTER_NEAR, last_error: 'ACME challenge failed', tags: ['media'] }
  ]
}
let mockCertIdCounter = 10

// Scenario flags (panel_dev_mock_flags): singleNode keeps the local node's
// certificates; allHealthy makes every certificate issued and far from expiry.
{
  const scenario = readMockScenario()
  if (scenario.singleNode) {
    for (const agentId of Object.keys(mockCertsByAgent)) {
      if (agentId !== LOCAL_AGENT_ID) delete mockCertsByAgent[agentId]
    }
  }
  if (scenario.allHealthy) {
    for (const certs of Object.values(mockCertsByAgent)) {
      certs.forEach((certificate) => makeCertificateHealthy(certificate, MOCK_CERT_NOT_AFTER_FAR))
    }
  }
}

// Certificates list the web services served under their domain.
function withUsedByServices(cert) {
  const services = cert.usage === 'relay_ca' || cert.usage === 'relay_tunnel' ? [] : mockServicesUsingDomain(cert.domain)
  return { ...cert, used_by_services: services, related_services_count: services.length }
}

function hasMockCertificateTag(certificate, tag) {
  return Array.isArray(certificate?.tags) && certificate.tags.includes(tag)
}

function isMockSystemRelayCA(certificate) {
  return hasMockCertificateTag(certificate, SYSTEM_RELAY_CA_TAG)
}

function isMockSystemManagedRelayListenerPayload(payload) {
  return payload?.usage === 'relay_tunnel' && payload?.certificate_type === 'internal_ca'
}

function mockAgentNameMap() {
  return new Map(mockAgents.map((agent) => [String(agent.id), agent.name || agent.id]))
}

function decorateMockCertificate(cert, fallbackAgentId, agentNameById = mockAgentNameMap()) {
  const resolvedAgentId = String(cert.agent_id || fallbackAgentId || '')
  return {
    ...withUsedByServices(cert),
    agent_id: resolvedAgentId,
    agent_name: cert.agent_name || agentNameById.get(resolvedAgentId) || resolvedAgentId
  }
}

export async function fetchCertificates(agentId) {
  if (isDev) { await sleep(); return listMockCertificates(agentId) }
  const { data } = await api.get(`/agents/${encodeURIComponent(agentId)}/certificates`)
  return data.certificates || []
}

// List and edit responses contain metadata only, even after a local upload.
function certificateMetadata(payload) {
  const item = { ...payload }
  delete item.certificate_pem
  delete item.private_key_pem
  delete item.ca_pem
  return item
}

export async function createCertificate(agentId, payload) {
  if (isDev) {
    await sleep()
    const isSystemManagedRelayListener = isMockSystemManagedRelayListenerPayload(payload)
    const tags = Array.isArray(payload.tags) ? [...payload.tags] : []
    if (isSystemManagedRelayListener && !tags.includes(SYSTEM_RELAY_TUNNEL_TAG)) {
      tags.push(SYSTEM_RELAY_TUNNEL_TAG)
    }
    const item = {
      ...certificateMetadata(payload),
      tags,
      id: ++mockCertIdCounter,
      status: payload.certificate_type === 'uploaded' || isSystemManagedRelayListener ? 'active' : 'pending',
      last_issue_at: payload.certificate_type === 'uploaded' || isSystemManagedRelayListener ? new Date().toISOString() : '',
      last_error: ''
    }
    mockCertsByAgent[agentId] = mockCertsByAgent[agentId] || []
    mockCertsByAgent[agentId].push(item)
    return item
  }
  const { data } = await api.post(`/agents/${encodeURIComponent(agentId)}/certificates`, payload, longRunningRequest)
  return data.certificate
}

export async function updateCertificate(agentId, id, payload) {
  if (isDev) {
    await sleep()
    const list = mockCertsByAgent[agentId] || []
    const idx = list.findIndex((c) => c.id === id)
    if (idx !== -1) {
      if (isMockSystemRelayCA(list[idx])) {
        return list[idx]
      }
      const next = { ...list[idx], ...certificateMetadata(payload) }
      if (isMockSystemManagedRelayListenerPayload(next)) {
        const tags = Array.isArray(next.tags) ? [...next.tags] : []
        if (!tags.includes(SYSTEM_RELAY_TUNNEL_TAG)) {
          tags.push(SYSTEM_RELAY_TUNNEL_TAG)
        }
        next.tags = tags
        next.status = 'active'
        next.last_issue_at = next.last_issue_at || new Date().toISOString()
        next.last_error = ''
      }
      list[idx] = next
      return list[idx]
    }
    return null
  }
  const { data } = await api.put(`/agents/${encodeURIComponent(agentId)}/certificates/${id}`, payload, longRunningRequest)
  return data.certificate
}

export async function deleteCertificate(agentId, id) {
  if (isDev) {
    await sleep()
    const list = mockCertsByAgent[agentId] || []
    const idx = list.findIndex((c) => c.id === id)
    if (idx !== -1 && isMockSystemRelayCA(list[idx])) return null
    if (idx !== -1) return list.splice(idx, 1)[0]
    return null
  }
  const { data } = await api.delete(`/agents/${encodeURIComponent(agentId)}/certificates/${id}`, longRunningRequest)
  return data.certificate
}

export async function issueCertificate(agentId, id) {
  if (isDev) {
    await sleep(800)
    const list = mockCertsByAgent[agentId] || []
    const idx = list.findIndex((c) => c.id === id)
    if (idx !== -1) { list[idx] = { ...list[idx], status: 'active', last_issue_at: new Date().toISOString(), last_error: '' }; return list[idx] }
    return null
  }
  const { data } = await api.post(`/agents/${encodeURIComponent(agentId)}/certificates/${id}/issue`, {}, longRunningRequest)
  return data.certificate
}

function listMockCertificates(agentId) {
  const agentNameById = mockAgentNameMap()
  if (agentId) {
    return (mockCertsByAgent[agentId] || []).map((cert) => decorateMockCertificate(cert, agentId, agentNameById))
  }
  return Object.entries(mockCertsByAgent).flatMap(([id, certs]) =>
    (certs || []).map((cert) => decorateMockCertificate(cert, id, agentNameById))
  )
}

const CERT_SORT_ACCESSORS = Object.freeze({
  id: (item) => Number(item.id),
  domain: (item) => item.domain,
  not_after: (item) => Date.parse(item.not_after || '') || 0,
  status: (item) => item.status,
  last_issue_at: (item) => Date.parse(item.last_issue_at || '') || 0,
  agent_name: (item) => item.agent_name || item.agent_id || ''
})

const DAY_MS = 24 * 60 * 60 * 1000

/**
 * expiring_within_days as service.matchesExpiringWithinDays: certificates
 * already expired or with at most N whole days left (expiry before now +
 * N + 1 days); N = 0 is an active filter. Certificates without a valid
 * not_after never match. Unset (null, '', non-numeric or negative) means no
 * filter.
 */
export function expiringWithin(days, now = Date.now()) {
  if (days == null || String(days).trim() === '') return null
  const value = Number(days)
  if (!Number.isInteger(value) || value < 0) return null
  const limit = now + (value + 1) * DAY_MS
  return (item) => {
    const time = Date.parse(item?.not_after || '')
    return Number.isFinite(time) && time < limit
  }
}

/**
 * GET /certificates (paged): q (or "#id=N"), agent_id, enabled, status,
 * tags, plus sort (field or -field) and expiring_within_days (expired or
 * expiring within N days), all applied before total and paging; facets=tags
 * adds the tag counts over every filter except tags.
 */
export async function fetchCertificatesPage(params = {}) {
  await sleep()
  const agentId = resolveMockListAgentId(params)
  const expiring = expiringWithin(params.expiringWithinDays ?? params.expiring_within_days)
  const referenced = params.referenced == null || params.referenced === '' ? null : String(params.referenced) === 'true'
  return paginateMockItems(listMockCertificates(agentId), {
    ...params,
    filter: item => (!expiring || expiring(item)) && (referenced === null || (item.related_services_count > 0) === referenced),
    sortAccessors: CERT_SORT_ACCESSORS
  })
}

export { mockCertsByAgent, isMockSystemRelayCA }
