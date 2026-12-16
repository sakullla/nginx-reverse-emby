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

export function fetchAgentAccessLogs(agentId, params = {}) {
  const id = encodeURIComponent(String(agentId || '').trim())
  return api
    .get(`/agents/${id}/access-logs`, compactParams(params))
    .then(body)
    .then((data) => ({
      agent_id: data?.agent_id || String(agentId || '').trim(),
      entries: Array.isArray(data?.entries) ? data.entries : [],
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
      total: Number(data?.total ?? 0),
      truncated: Boolean(data?.truncated),
      enabled: data?.enabled !== false
    }))
    .catch(normalizeLogError)
}
