// Area: dashboard attention summary.
import { api, isDev, readDevMockFlags, sleep } from './_shared.js'
import { serviceNeedsAttention } from '../../serviceModel.js'
import { getAgentStatus } from '../../../utils/agentHelpers.js'
import { mockAgents } from './_agentFixtures.js'
import { mockRelayListenerById } from './relay.js'
import { mockCertsByAgent } from './certs.js'
import { mockTrafficAgents } from './traffic.js'
import { listMockServiceViews, mockServiceReference, mockServicesUsingDomain } from './services.js'

export async function fetchDashboardAttention() {
  if (isDev) {
    await sleep()
    const offlineIds = mockAgents.filter(a => getAgentStatus(a) === 'offline').map(a => a.id)
    const syncFailedIds = mockAgents.filter(a => getAgentStatus(a) === 'failed').map(a => a.id)
    const blockedIds = readDevMockFlags().trafficStatsEnabled === false ? [] : mockTrafficAgents().filter(a => a.blocked).map(a => a.agent_id)
    const now = Date.now()
    const threshold = now + 30 * 24 * 60 * 60 * 1000
    const expiringItems = []
    const seenCertIds = new Set()
    const allCertIds = new Set()
    for (const certs of Object.values(mockCertsByAgent)) {
      for (const cert of certs) {
        allCertIds.add(cert.id)
        if (seenCertIds.has(cert.id)) continue
        const time = cert?.not_after ? new Date(cert.not_after).getTime() : NaN
        if (Number.isFinite(time) && time > now && time <= threshold) {
          seenCertIds.add(cert.id)
          expiringItems.push({ id: cert.id, domain: cert.domain, not_after: cert.not_after, affected_services: mockServicesUsingDomain(cert.domain) })
        }
      }
    }
    // Service summary and the services affected by node problems.
    const views = listMockServiceViews()
    const servicesOn = (agentIds) => {
      const ids = new Set(agentIds)
      if (!ids.size) return []
      return views.filter(view =>
        ids.has(view.entry_agent_id) || ids.has(view.service_agent_id) ||
        view.nodes.some(node => ids.has(node.agent_id)) ||
        view.routing?.relay_layers?.flat().some(id => ids.has(mockRelayListenerById(id)?.agent_id))
      ).map(mockServiceReference)
    }
    const attention = views.filter(serviceNeedsAttention)
    const byStatus = {}
    for (const view of views) byStatus[view.status] = (byStatus[view.status] || 0) + 1
    return {
      ok: true,
      offline: { count: offlineIds.length, agent_ids: offlineIds, affected_services: servicesOn(offlineIds) },
      blocked: { count: blockedIds.length, agent_ids: blockedIds, affected_services: servicesOn(blockedIds) },
      expiring_certs: { count: expiringItems.length, items: expiringItems },
      sync_failed: { count: syncFailedIds.length, agent_ids: syncFailedIds, affected_services: servicesOn(syncFailedIds) },
      certs_total: allCertIds.size,
      services: {
        total: views.length,
        web: views.filter((view) => view.kind === 'web').length,
        port: views.filter((view) => view.kind === 'port').length,
        by_status: byStatus,
        impaired: attention.filter(view => ['failed', 'degraded'].includes(view.status)).map(mockServiceReference),
        blocked: attention.filter(view => view.status === 'blocked').map(mockServiceReference),
        attention: attention.map(mockServiceReference)
      }
    }
  }
  const { data } = await api.get('/dashboard/attention')
  return data
}
