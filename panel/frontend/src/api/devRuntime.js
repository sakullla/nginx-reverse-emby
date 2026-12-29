// DEV runtime: the mocked API (./devMocks) plus the pure helpers and the
// passthrough calls of the real runtime. Every mocked call is described to
// the capture request recorder (see ./devRequestLog.js).
import * as mocks from './devMocks/index.js'
import { withDevRequestLog } from './devRequestLog.js'

export { consumeAgentMonitorStream } from './agentMonitor'

// Keep pure query/envelope helpers from the real runtime client.
// Paginated list fetchers are provided by devMocks so DEV mode does not hit /panel-api.
export {
  buildListQueryParams,
  normalizeListPageResponse
} from './runtime.js'

export { fetchPluginUIRoutes, fetchPluginResourceGroups } from './runtime.js'

// The fan-out helpers send one request per node in production.
const fleetContext = () => ({ agentIds: mocks.mockAgentIds() })
const logged = (name) => withDevRequestLog(name, mocks[name], fleetContext)

export const verifyToken = logged('verifyToken')
export const fetchSystemInfo = logged('fetchSystemInfo')
export const exportBackup = logged('exportBackup')
export const importBackup = logged('importBackup')
export const exportBackupSelective = logged('exportBackupSelective')
export const importBackupPreview = logged('importBackupPreview')
export const fetchBackupResourceCounts = logged('fetchBackupResourceCounts')
export const fetchAgents = logged('fetchAgents')
// GET /agents/{id}, answered from the mock fleet.
export const fetchAgent = withDevRequestLog('fetchAgent', async (agentId) => {
  const agents = await mocks.fetchAgents()
  const found = (agents || []).find((agent) => String(agent?.id) === String(agentId))
  if (!found) {
    const error = new Error('agent not found')
    // Same shape as the real client's errors (err.status, err.response.status).
    error.status = 404
    error.response = { status: 404, data: { message: 'agent not found' } }
    throw error
  }
  return found
})
export const fetchAgentsPage = logged('fetchAgentsPage')
export const fetchAgentOptions = logged('fetchAgentOptions')
export const updateAgent = logged('updateAgent')
export const fetchAgentStats = logged('fetchAgentStats')
export const fetchEgressProfiles = logged('fetchEgressProfiles')
export const createEgressProfile = logged('createEgressProfile')
export const updateEgressProfile = logged('updateEgressProfile')
export const deleteEgressProfile = logged('deleteEgressProfile')
export const fetchHTTPBackendProviders = logged('fetchHTTPBackendProviders')
export const fetchServicesPage = logged('fetchServicesPage')
export const fetchAllServices = logged('fetchAllServices')
export const fetchService = logged('fetchService')
export const fetchServiceHistory = logged('fetchServiceHistory')
export const restoreService = logged('restoreService')
export { mcpAdmin } from './devMocks/areas/mcp.js'
export const previewService = logged('previewService')
export const preflightService = logged('preflightService')
export const createService = logged('createService')
export const updateService = logged('updateService')
export const patchService = logged('patchService')
export const deleteService = logged('deleteService')
export const retryService = logged('retryService')
export const diagnoseService = logged('diagnoseService')
export const completeServiceCutover = logged('completeServiceCutover')
export const cancelServiceCutover = logged('cancelServiceCutover')
export const batchServices = logged('batchServices')
// @deprecated rule-shaped reads over the mock services (removed by F3b)
export const fetchRules = logged('fetchRules')
export const fetchHttpRulesPage = logged('fetchHttpRulesPage')
export const fetchAllAgentsRules = logged('fetchAllAgentsRules')
export const fetchAllAgentsL4Rules = logged('fetchAllAgentsL4Rules')
export const fetchL4Rules = logged('fetchL4Rules')
export const fetchL4RulesPage = logged('fetchL4RulesPage')
export const fetchAgentTask = logged('fetchAgentTask')
export const applyConfig = logged('applyConfig')
export const deleteAgent = logged('deleteAgent')
export const renameAgent = logged('renameAgent')
export const checkHealth = logged('checkHealth')
export const fetchCertificates = logged('fetchCertificates')
export const fetchCertificatesPage = logged('fetchCertificatesPage')
export const createCertificate = logged('createCertificate')
export const updateCertificate = logged('updateCertificate')
export const deleteCertificate = logged('deleteCertificate')
export const issueCertificate = logged('issueCertificate')
export const fetchRelayListeners = logged('fetchRelayListeners')
export const fetchRelayListenersPage = logged('fetchRelayListenersPage')
export const fetchRelayListenerOptions = logged('fetchRelayListenerOptions')
export const createRelayListener = logged('createRelayListener')
export const updateRelayListener = logged('updateRelayListener')
export const deleteRelayListener = logged('deleteRelayListener')
export const fetchTrafficPolicy = logged('fetchTrafficPolicy')
export const updateTrafficPolicy = logged('updateTrafficPolicy')
export const fetchTrafficSummary = logged('fetchTrafficSummary')
export const fetchTrafficSummaries = logged('fetchTrafficSummaries')
export const fetchTrafficTrend = logged('fetchTrafficTrend')
export const calibrateTraffic = logged('calibrateTraffic')
export const cleanupTraffic = logged('cleanupTraffic')
export const fetchTrafficOverview = logged('fetchTrafficOverview')
export const fetchTrafficAggregate = logged('fetchTrafficAggregate')
export const fetchDashboardAttention = logged('fetchDashboardAttention')
export const fetchPluginCapabilitiesStatus = logged('fetchPluginCapabilitiesStatus')
export const fetchAlertChannels = logged('fetchAlertChannels')
export const createAlertChannel = logged('createAlertChannel')
export const updateAlertChannel = logged('updateAlertChannel')
export const deleteAlertChannel = logged('deleteAlertChannel')
export const testAlertChannel = logged('testAlertChannel')
export const testAlertChannelDraft = logged('testAlertChannelDraft')
export const fetchAlertMute = logged('fetchAlertMute')
export const updateAlertMute = logged('updateAlertMute')
export const clearAlertMute = logged('clearAlertMute')
export const fetchAlertDeliveries = logged('fetchAlertDeliveries')
export const retryAlertDelivery = logged('retryAlertDelivery')
export const clearAlertDeliveries = logged('clearAlertDeliveries')
export const fetchAlertRules = logged('fetchAlertRules')
export const fetchAlertRule = logged('fetchAlertRule')
export const createAlertRule = logged('createAlertRule')
export const updateAlertRule = logged('updateAlertRule')
export const deleteAlertRule = logged('deleteAlertRule')
export const testAlertRule = logged('testAlertRule')
