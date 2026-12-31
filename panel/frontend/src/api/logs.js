import { api } from './client'

const body = (response) => response.data

function compactParams(params = {}) {
  const next = {}
  for (const [key, value] of Object.entries(params || {})) {
    if (value == null) continue
    const str = String(value).trim()
    if (str !== '') {
      next[key] = str
    }
  }
  return Object.keys(next).length ? { params: next } : undefined
}

function normalizeLogError(error) {
  const data = error?.response?.data
  if (data && typeof data === 'object') {
    if (data.code && !error.code) error.code = data.code
    if (data.agent_offline != null) error.agent_offline = Boolean(data.agent_offline)
    if (data.message && !error.serverMessage) error.serverMessage = data.message
  }
  throw error
}

// Access logs are filtered by service_id. rule_id is the deprecated alias the
// backend still accepts; it is translated so callers never send both.
export function accessLogQueryParams(params = {}) {
  const { rule_id: ruleId, ...rest } = params || {}
  const serviceId = rest.service_id != null && String(rest.service_id).trim() !== ''
    ? rest.service_id
    : ruleId
  if (serviceId != null && String(serviceId).trim() !== '') rest.service_id = serviceId
  else delete rest.service_id
  return rest
}

// Entries carry service_id; entries from agents that predate the service
// center only have rule_id (same ID pool). rule_id is mirrored from
// service_id as a @deprecated alias for LogsPage until F8 moves it to
// service_id.
export function normalizeAccessLogEntry(entry) {
  if (!entry || typeof entry !== 'object' || Array.isArray(entry)) return entry
  const present = (value) => value != null && value !== ''
  const serviceId = present(entry.service_id) ? entry.service_id : entry.rule_id
  if (!present(serviceId)) return entry
  return { ...entry, service_id: serviceId, rule_id: present(entry.rule_id) ? entry.rule_id : serviceId }
}

export function fetchAgentAccessLogs(agentId, params = {}) {
  const id = encodeURIComponent(String(agentId || '').trim())
  return api
    .get(`/agents/${id}/access-logs`, compactParams(accessLogQueryParams(params)))
    .then(body)
    .then((data) => ({
      agent_id: data?.agent_id || String(agentId || '').trim(),
      entries: Array.isArray(data?.entries) ? data.entries.map(normalizeAccessLogEntry) : [],
      ...(data?.expired === true ? { expired: true } : {}),
      total: Number(data?.total ?? 0),
      truncated: Boolean(data?.truncated),
      enabled: data?.enabled !== false
    }))
    .catch(normalizeLogError)
}

export function fetchAgentRuntimeLogs(agentId, params = {}) {
  const id = encodeURIComponent(String(agentId || '').trim())
  return api
    .get(`/agents/${id}/logs`, compactParams(params))
    .then(body)
    .then((data) => ({
      agent_id: data?.agent_id || String(agentId || '').trim(),
      entries: Array.isArray(data?.entries) ? data.entries : [],
      ...(data?.expired === true ? { expired: true } : {}),
      total: Number(data?.total ?? 0),
      truncated: Boolean(data?.truncated),
      enabled: data?.enabled !== false
    }))
    .catch(normalizeLogError)
}
