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

const LEGACY_EXPORTS = [
  'verifyToken', 'fetchSystemInfo', 'exportBackup', 'importBackup', 'exportBackupSelective', 'importBackupPreview',
  'fetchBackupResourceCounts', 'fetchAgents', 'updateAgent', 'fetchAgentStats', 'fetchEgressProfiles',
  'createEgressProfile', 'updateEgressProfile', 'deleteEgressProfile', 'fetchRules', 'fetchHTTPBackendProviders',
  'fetchHttpRulesPage', 'createRule', 'updateRule', 'deleteRule', 'diagnoseRule', 'fetchAgentTask', 'applyConfig',
  'deleteAgent', 'renameAgent', 'fetchAllAgentsRules', 'fetchAllAgentsL4Rules', 'checkHealth', 'fetchL4Rules',
  'fetchL4RulesPage', 'createL4Rule', 'updateL4Rule', 'deleteL4Rule', 'diagnoseL4Rule', 'fetchCertificates',
  'fetchCertificatesPage', 'createCertificate', 'updateCertificate', 'deleteCertificate', 'issueCertificate',
  'fetchAllAgentsCertificates', 'fetchAllAgentsRelayListeners', 'fetchRelayListeners', 'fetchRelayListenersPage',
  'fetchAllRelayListeners', 'createRelayListener', 'updateRelayListener', 'deleteRelayListener', 'fetchTrafficPolicy',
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
  })

  it('serves cross-area data from the shared fixtures', async () => {
    const mocks = await loadIndex()
    const agents = await mocks.fetchAgents()
    expect(agents.length).toBeGreaterThan(3)
    const local = agents.find((agent) => agent.id === 'local')
    expect(local.http_rules_count).toBe((await mocks.fetchRules('local')).length)
    expect(local.l4_rules_count).toBe((await mocks.fetchL4Rules('local')).length)

    const stats = await mocks.fetchAgentStats('local')
    expect(Object.keys(stats.traffic.http_rules).length).toBe(local.http_rules_count)
    const listeners = await mocks.fetchAllRelayListeners()
    expect(listeners.some((listener) => listener.agent_name === local.name)).toBe(true)
    const attention = await mocks.fetchDashboardAttention()
    expect(attention.ok).toBe(true)
    expect(attention.certs_total).toBeGreaterThan(0)

    const aggregate = await mocks.fetchTrafficAggregate('local', 'day')
    expect(aggregate.top_rules.length).toBeGreaterThan(0)

    const diagnose = await mocks.diagnoseRule('local', 1)
    const task = await mocks.fetchAgentTask('local', diagnose.task_id)
    expect(task.ok).toBe(true)

    const created = await mocks.createRelayListener('local', { name: 'relay-x', listen_port: 9555 })
    expect(created.pin_set.length).toBeGreaterThan(0)
    const deleted = await mocks.deleteAgent('edge-2')
    expect(deleted.id).toBe('edge-2')
    expect(await mocks.fetchRules('edge-2')).toEqual([])
  })
})
