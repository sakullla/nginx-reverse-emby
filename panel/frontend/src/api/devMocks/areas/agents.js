// Area: agents (list, rename, update, apply, delete).
import { api, isDev, longRunningRequest, sleep } from './_shared.js'
import { mockAgents } from './_agentFixtures.js'
import { removeMockServicesOfAgent } from './services.js'
import { normalizeAgentList, normalizeAgentSummary } from '../../serviceReferences.js'

export async function fetchAgents() {
  if (isDev) {
    await sleep()
    return normalizeAgentList(mockAgents)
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
    if (Object.prototype.hasOwnProperty.call(payload, 'traffic_stats_interval')) {
      agent.traffic_stats_interval = String(payload.traffic_stats_interval || '').trim()
    }
    return normalizeAgentSummary({ ...agent })
  }
  const { data } = await api.patch(`/agents/${encodeURIComponent(agentId)}`, payload)
  return data.agent
}
