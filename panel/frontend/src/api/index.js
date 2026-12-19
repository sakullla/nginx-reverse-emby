let implementationPromise

function loadImplementation() {
  if (!implementationPromise) {
    implementationPromise = import.meta.env.DEV
      ? import('./devRuntime.js')
      : import('./runtime.js')
  }
  return implementationPromise
}

// IMPORTANT: use static property access (`m.fetchSystemInfo`) rather than
// dynamic keys (`m[name]`). Production bundlers otherwise tree-shake the
// named exports of the lazily loaded runtime module, leaving
// `implementation[name]` undefined at runtime ("e is not a function").
export const verifyToken = (...args) => loadImplementation().then((m) => m.verifyToken(...args))
export const consumeAgentMonitorStream = (...args) => loadImplementation().then((m) => m.consumeAgentMonitorStream(...args))
export const fetchSystemInfo = (...args) => loadImplementation().then((m) => m.fetchSystemInfo(...args))
export const exportBackup = (...args) => loadImplementation().then((m) => m.exportBackup(...args))
export const importBackup = (...args) => loadImplementation().then((m) => m.importBackup(...args))
/** Full agent list. Pages use fetchAgentsPage (paged) or fetchAgentOptions (pickers). */
export const fetchAgents = (...args) => loadImplementation().then((m) => m.fetchAgents(...args))
export const fetchAgentsPage = (...args) => loadImplementation().then((m) => m.fetchAgentsPage(...args))
export const fetchAgentOptions = (...args) => loadImplementation().then((m) => m.fetchAgentOptions(...args))
export const updateAgent = (...args) => loadImplementation().then((m) => m.updateAgent(...args))
export const fetchAgentStats = (...args) => loadImplementation().then((m) => m.fetchAgentStats(...args))
export const fetchEgressProfiles = (...args) => loadImplementation().then((m) => m.fetchEgressProfiles(...args))
export const createEgressProfile = (...args) => loadImplementation().then((m) => m.createEgressProfile(...args))
export const updateEgressProfile = (...args) => loadImplementation().then((m) => m.updateEgressProfile(...args))
export const deleteEgressProfile = (...args) => loadImplementation().then((m) => m.deleteEgressProfile(...args))
/** @deprecated rule-shaped read over /services; removed with the last rule-era page (F3b). */
export const fetchRules = (...args) => loadImplementation().then((m) => m.fetchRules(...args))
export const fetchHTTPBackendProviders = (...args) => loadImplementation().then((m) => m.fetchHTTPBackendProviders(...args))
/** @deprecated rule-shaped read over /services; removed with the last rule-era page (F3b). */
export const fetchHttpRulesPage = (...args) => loadImplementation().then((m) => m.fetchHttpRulesPage(...args))
export const fetchAgentTask = (...args) => loadImplementation().then((m) => m.fetchAgentTask(...args))
export const applyConfig = (...args) => loadImplementation().then((m) => m.applyConfig(...args))
export const deleteAgent = (...args) => loadImplementation().then((m) => m.deleteAgent(...args))
export const renameAgent = (...args) => loadImplementation().then((m) => m.renameAgent(...args))
/** @deprecated rule-shaped read over /services; removed with the last rule-era page (F3b). */
export const fetchAllAgentsRules = (...args) => loadImplementation().then((m) => m.fetchAllAgentsRules(...args))
/** @deprecated rule-shaped read over /services; removed with the last rule-era page (F3b). */
export const fetchAllAgentsL4Rules = (...args) => loadImplementation().then((m) => m.fetchAllAgentsL4Rules(...args))
export const checkHealth = (...args) => loadImplementation().then((m) => m.checkHealth(...args))
/** @deprecated rule-shaped read over /services; removed with the last rule-era page (F3b). */
export const fetchL4Rules = (...args) => loadImplementation().then((m) => m.fetchL4Rules(...args))
/** @deprecated rule-shaped read over /services; removed with the last rule-era page (F3b). */
export const fetchL4RulesPage = (...args) => loadImplementation().then((m) => m.fetchL4RulesPage(...args))
export const fetchCertificates = (...args) => loadImplementation().then((m) => m.fetchCertificates(...args))
export const fetchCertificatesPage = (...args) => loadImplementation().then((m) => m.fetchCertificatesPage(...args))
export const createCertificate = (...args) => loadImplementation().then((m) => m.createCertificate(...args))
export const updateCertificate = (...args) => loadImplementation().then((m) => m.updateCertificate(...args))
export const deleteCertificate = (...args) => loadImplementation().then((m) => m.deleteCertificate(...args))
export const issueCertificate = (...args) => loadImplementation().then((m) => m.issueCertificate(...args))
/** @deprecated Per-agent fan-out; use fetchCertificatesPage. Deleted by T8 once unused. */
export const fetchAllAgentsCertificates = (...args) => loadImplementation().then((m) => m.fetchAllAgentsCertificates(...args))
/** @deprecated Per-agent fan-out; use fetchRelayListenersPage / fetchRelayListenerOptions. Deleted by T8 once unused. */
export const fetchAllAgentsRelayListeners = (...args) => loadImplementation().then((m) => m.fetchAllAgentsRelayListeners(...args))
export const fetchRelayListeners = (...args) => loadImplementation().then((m) => m.fetchRelayListeners(...args))
export const fetchRelayListenersPage = (...args) => loadImplementation().then((m) => m.fetchRelayListenersPage(...args))
export const fetchRelayListenerOptions = (...args) => loadImplementation().then((m) => m.fetchRelayListenerOptions(...args))
/** @deprecated GET /agents plus one request per agent; use fetchRelayListenerOptions. Deleted by T8 once unused. */
export const fetchAllRelayListeners = (...args) => loadImplementation().then((m) => m.fetchAllRelayListeners(...args))
export const createRelayListener = (...args) => loadImplementation().then((m) => m.createRelayListener(...args))
export const updateRelayListener = (...args) => loadImplementation().then((m) => m.updateRelayListener(...args))
export const deleteRelayListener = (...args) => loadImplementation().then((m) => m.deleteRelayListener(...args))
export const exportBackupSelective = (...args) => loadImplementation().then((m) => m.exportBackupSelective(...args))
export const importBackupPreview = (...args) => loadImplementation().then((m) => m.importBackupPreview(...args))
export const fetchBackupResourceCounts = (...args) => loadImplementation().then((m) => m.fetchBackupResourceCounts(...args))
export const fetchTrafficPolicy = (...args) => loadImplementation().then((m) => m.fetchTrafficPolicy(...args))
export const updateTrafficPolicy = (...args) => loadImplementation().then((m) => m.updateTrafficPolicy(...args))
export const fetchTrafficSummary = (...args) => loadImplementation().then((m) => m.fetchTrafficSummary(...args))
export const fetchTrafficSummaries = (...args) => loadImplementation().then((m) => m.fetchTrafficSummaries(...args))
export const fetchTrafficTrend = (...args) => loadImplementation().then((m) => m.fetchTrafficTrend(...args))
export const calibrateTraffic = (...args) => loadImplementation().then((m) => m.calibrateTraffic(...args))
export const cleanupTraffic = (...args) => loadImplementation().then((m) => m.cleanupTraffic(...args))
export const fetchTrafficOverview = (...args) => loadImplementation().then((m) => m.fetchTrafficOverview(...args))
export const fetchTrafficAggregate = (...args) => loadImplementation().then((m) => m.fetchTrafficAggregate(...args))
export const fetchDashboardAttention = (...args) => loadImplementation().then((m) => m.fetchDashboardAttention(...args))
export const fetchPluginUIRoutes = (...args) => loadImplementation().then((m) => m.fetchPluginUIRoutes(...args))
export const fetchPluginResourceGroups = (...args) => loadImplementation().then((m) => m.fetchPluginResourceGroups(...args))

// Service center (/services)
export const fetchServicesPage = (...args) => loadImplementation().then((m) => m.fetchServicesPage(...args))
export const fetchAllServices = (...args) => loadImplementation().then((m) => m.fetchAllServices(...args))
export const fetchService = (...args) => loadImplementation().then((m) => m.fetchService(...args))
export const previewService = (...args) => loadImplementation().then((m) => m.previewService(...args))
export const createService = (...args) => loadImplementation().then((m) => m.createService(...args))
export const updateService = (...args) => loadImplementation().then((m) => m.updateService(...args))
export const patchService = (...args) => loadImplementation().then((m) => m.patchService(...args))
export const deleteService = (...args) => loadImplementation().then((m) => m.deleteService(...args))
export const retryService = (...args) => loadImplementation().then((m) => m.retryService(...args))
export const diagnoseService = (...args) => loadImplementation().then((m) => m.diagnoseService(...args))
export const completeServiceCutover = (...args) => loadImplementation().then((m) => m.completeServiceCutover(...args))
export const cancelServiceCutover = (...args) => loadImplementation().then((m) => m.cancelServiceCutover(...args))
export const batchServices = (...args) => loadImplementation().then((m) => m.batchServices(...args))
