// Area: dashboard attention summary.
import { api, isDev, sleep } from './_shared.js'
import { mockAgents } from './_agentFixtures.js'
import { mockCertsByAgent } from './certs.js'
import { ALL_MOCK_AGENTS } from './traffic.js'

export async function fetchDashboardAttention() {
  if (isDev) {
    await sleep()
    const offlineIds = mockAgents.filter(a => a.status !== 'online').map(a => a.id)
    const syncFailedIds = mockAgents.filter((a) => {
      if (a.status !== 'online') return false
      const failed = a.last_apply_status && a.last_apply_status !== 'success'
      if (!failed) return false
      if (a.desired_revision > a.current_revision && (a.last_apply_revision || 0) < a.desired_revision) return false
      return true
    }).map(a => a.id)
    const blockedIds = ALL_MOCK_AGENTS.filter(a => a.blocked).map(a => a.agent_id)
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
          expiringItems.push({ id: cert.id, domain: cert.domain, not_after: cert.not_after })
        }
      }
    }
    return {
      ok: true,
      offline: { count: offlineIds.length, agent_ids: offlineIds },
      blocked: { count: blockedIds.length, agent_ids: blockedIds },
      expiring_certs: { count: expiringItems.length, items: expiringItems },
      sync_failed: { count: syncFailedIds.length, agent_ids: syncFailedIds },
      certs_total: allCertIds.size
    }
  }
  const { data } = await api.get('/dashboard/attention')
  return data
}
