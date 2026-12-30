// @vitest-environment node

import { afterAll, beforeAll, describe, expect, it, vi } from 'vitest'

let timeoutSpy

beforeAll(() => {
  timeoutSpy = vi.spyOn(globalThis, 'setTimeout').mockImplementation((callback, _delay, ...args) => {
    callback(...args)
    return 0
  })
  vi.stubGlobal('window', { setTimeout: globalThis.setTimeout })
})

afterAll(() => {
  timeoutSpy.mockRestore()
  vi.unstubAllGlobals()
})

vi.stubGlobal('localStorage', {
  getItem: vi.fn(() => null),
  setItem: vi.fn(),
  removeItem: vi.fn()
})

const REMOVED_EXPORTS = [
  'createRule', 'updateRule', 'deleteRule', 'diagnoseRule', 'createL4Rule', 'updateL4Rule', 'deleteL4Rule',
  'diagnoseL4Rule', 'fetchAccessServices', 'createAccessService',
  // per-agent fan-out helpers (T8)
  'fetchAllRelayListeners', 'fetchAllAgentsRelayListeners', 'fetchAllAgentsCertificates'
]

const LEGACY_EXPORTS = [
  'verifyToken', 'fetchSystemInfo', 'exportBackup', 'importBackup', 'exportBackupSelective', 'importBackupPreview',
  'fetchBackupResourceCounts', 'fetchAgents', 'updateAgent', 'fetchAgentStats', 'fetchEgressProfiles',
  'createEgressProfile', 'updateEgressProfile', 'deleteEgressProfile', 'fetchHTTPBackendProviders',
  'fetchServicesPage', 'fetchAllServices', 'fetchService', 'previewService', 'createService', 'updateService',
  'patchService', 'deleteService', 'retryService', 'diagnoseService', 'completeServiceCutover',
  'cancelServiceCutover', 'batchServices', 'fetchAgentTask', 'applyConfig', 'deleteAgent', 'renameAgent',
  // @deprecated rule-shaped reads over the mock services (removed by F3b)
  'fetchRules', 'fetchHttpRulesPage', 'fetchAllAgentsRules', 'fetchAllAgentsL4Rules', 'fetchL4Rules', 'fetchL4RulesPage',
  'checkHealth', 'fetchCertificates',
  'fetchCertificatesPage', 'createCertificate', 'updateCertificate', 'deleteCertificate', 'issueCertificate',
  'fetchRelayListeners', 'fetchRelayListenersPage',
  'createRelayListener', 'updateRelayListener', 'deleteRelayListener', 'fetchTrafficPolicy',
  'updateTrafficPolicy', 'fetchTrafficSummary', 'fetchTrafficTrend', 'calibrateTraffic', 'cleanupTraffic',
  'fetchTrafficOverview', 'fetchTrafficAggregate', 'fetchDashboardAttention'
]

async function loadIndex() {
  vi.resetModules()
  vi.stubEnv('DEV', true)
  return import('../index.js')
}

describe('dev mock areas', () => {
  it('keeps every mock API function reachable from the devMocks entry after the split', async () => {
    const mocks = await loadIndex()
    const missing = LEGACY_EXPORTS.filter((name) => typeof mocks[name] !== 'function')
    expect(missing).toEqual([])
    expect(REMOVED_EXPORTS.filter((name) => name in mocks)).toEqual([])
  })

  it('serves cross-area data from the shared fixtures', async () => {
    const mocks = await loadIndex()
    const agents = await mocks.fetchAgents()
    expect(agents.length).toBeGreaterThan(3)
    const local = agents.find((agent) => agent.id === 'local')
    const localWeb = await mocks.fetchAllServices({ kind: 'web', agentId: 'local' })
    const localPort = await mocks.fetchAllServices({ kind: 'port', agentId: 'local' })
    expect(local.services_count.web).toBe(localWeb.filter((service) => service.entry_agent_id === 'local').length)
    expect(local.services_count.port).toBe(localPort.filter((service) => service.entry_agent_id === 'local').length)
    expect(local.http_rules_count).toBe((await mocks.fetchRules('local')).length)
    expect(agents.some((agent) => agent.config_blocked === 'needs_upgrade' && agent.needs_upgrade)).toBe(true)

    const stats = await mocks.fetchAgentStats('local')
    expect(Object.keys(stats.traffic.services).length).toBe(local.services_total)
    const summary = await mocks.fetchTrafficSummary('local')
    expect(summary.services.every((bucket) => bucket.scope_type === 'service')).toBe(true)
    expect(summary).not.toHaveProperty('http_rules')
    const listeners = await mocks.fetchRelayListenerOptions({ agentId: 'local', pageSize: 200 })
    expect(listeners.items.some((listener) => listener.agent_name === local.name)).toBe(true)
    const attention = await mocks.fetchDashboardAttention()
    expect(attention.ok).toBe(true)
    // The overview and the certificate page count the same certificates.
    expect(attention.certs_total).toBeGreaterThan(0)
    expect(attention.certs_total).toBe((await mocks.fetchCertificatesPage({ page: 1, pageSize: 1 })).total)

    const aggregate = await mocks.fetchTrafficAggregate('local', 'day')
    expect(aggregate.top_rules.length).toBeGreaterThan(0)

    const certs = await mocks.fetchCertificates('local')
    expect(certs.find((cert) => cert.domain === 'media.example.com').used_by_services.length).toBeGreaterThan(0)

    const diagnose = await mocks.diagnoseService(localWeb[0].id)
    const task = await mocks.fetchAgentTask(diagnose.agent_id, diagnose.task_id)
    expect(task.ok).toBe(true)

    const created = await mocks.createRelayListener('local', { name: 'relay-x', listen_port: 9555 })
    expect(created.pin_set.length).toBeGreaterThan(0)
    const deleted = await mocks.deleteAgent('edge-2')
    expect(deleted.id).toBe('edge-2')
    expect(await mocks.fetchRules('edge-2')).toEqual([])
    expect((await mocks.fetchAllServices()).some((service) => service.entry_agent_id === 'edge-2')).toBe(false)
  })
})
