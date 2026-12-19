// DEV-only request log for the capture request recorder.
//
// In Vite development mode most API calls are answered in-process by the DEV
// mocks and never reach /panel-api, so the capture recorder
// (scripts/capture/requests.mjs, NRE_CAPTURE_RECORD_REQUESTS=1) could not see
// them. Each mocked call is therefore described as the HTTP request(s) the
// production runtime (runtime.js / services.js) would send for it, and
// reported through the `__nreRecordDevRequest` binding the capture exposes.
// Without that binding (normal development) nothing is recorded.
import { buildServiceListParams } from './serviceModel.js'
import { buildListQueryParams } from './runtime.js'
import {
  buildAgentListParams,
  buildAgentOptionsParams,
  buildRelayListenerOptionsParams,
  chunkTrafficSummaryIds
} from './listContracts.js'

function enc(value) {
  return encodeURIComponent(String(value ?? ''))
}

function record(method, path, query = {}) {
  return { method, path, query: query || {} }
}

function get(path, query) {
  return record('GET', path, query)
}

function agentPath(agentId, suffix) {
  return `/agents/${enc(agentId)}${suffix}`
}

function trafficQuery(agentId, granularity) {
  const query = {}
  if (agentId) query.agent_id = agentId
  if (granularity) query.granularity = granularity
  return query
}

function legacyServiceParams(kind, params = {}) {
  return buildServiceListParams({ kind, agentId: params.agentId ?? params.agentFilter, page: params.page, pageSize: params.pageSize, q: params.q, status: params.status, tags: params.tags })
}

/**
 * Descriptions of the mocked API functions: name → (args, context) →
 * [{ method, path, query }]. context.agentIds lists the mock fleet for the
 * fan-out helpers, which send one request per node in production.
 */
export const DEV_REQUEST_DESCRIPTORS = Object.freeze({
  verifyToken: () => [get('/auth/verify')],
  fetchSystemInfo: () => [get('/info')],
  exportBackup: () => [get('/system/backup/export')],
  importBackup: () => [record('POST', '/system/backup/import')],
  exportBackupSelective: () => [get('/system/backup/export')],
  importBackupPreview: () => [record('POST', '/system/backup/import/preview')],
  fetchBackupResourceCounts: () => [get('/system/backup/counts')],
  checkHealth: () => [get('/health')],
  fetchAgents: () => [get('/agents')],
  fetchAgentsPage: ([params]) => [get('/agents', buildAgentListParams(params || {}))],
  fetchAgentOptions: ([params]) => [get('/agents/options', buildAgentOptionsParams(params || {}))],
  updateAgent: ([agentId]) => [record('PATCH', agentPath(agentId, ''))],
  renameAgent: ([agentId]) => [record('PATCH', agentPath(agentId, ''))],
  deleteAgent: ([agentId]) => [record('DELETE', agentPath(agentId, ''))],
  applyConfig: ([agentId]) => [record('POST', agentPath(agentId, '/apply'))],
  fetchAgentStats: ([agentId]) => [get(agentPath(agentId, '/stats'))],
  fetchAgentTask: ([agentId, taskId]) => [get(agentPath(agentId, `/tasks/${enc(taskId)}`))],
  fetchHTTPBackendProviders: ([agentId]) => [get(agentPath(agentId, '/http-backend-providers'))],
  fetchEgressProfiles: () => [get('/egress-profiles')],
  createEgressProfile: () => [record('POST', '/egress-profiles')],
  updateEgressProfile: ([id]) => [record('PUT', `/egress-profiles/${enc(id)}`)],
  deleteEgressProfile: ([id]) => [record('DELETE', `/egress-profiles/${enc(id)}`)],
  fetchServicesPage: ([params]) => [get('/services', buildServiceListParams(params || {}))],
  fetchAllServices: ([params]) => [get('/services', buildServiceListParams({ ...(params || {}), all: true }))],
  fetchService: ([id]) => [get(`/services/${enc(id)}`)],
  previewService: ([, options]) => [record('POST', '/services/preview', options?.id ? { id: String(options.id) } : {})],
  createService: () => [record('POST', '/services')],
  updateService: ([id]) => [record('PUT', `/services/${enc(id)}`)],
  patchService: ([id]) => [record('PATCH', `/services/${enc(id)}`)],
  deleteService: ([id]) => [record('DELETE', `/services/${enc(id)}`)],
  retryService: ([id]) => [record('POST', `/services/${enc(id)}/retry`)],
  diagnoseService: ([id]) => [record('POST', `/services/${enc(id)}/diagnose`)],
  completeServiceCutover: ([id]) => [record('POST', `/services/${enc(id)}/cutover/complete`)],
  cancelServiceCutover: ([id]) => [record('POST', `/services/${enc(id)}/cutover/cancel`)],
  batchServices: () => [record('POST', '/services/batch')],
  fetchRules: ([agentId]) => [get('/services', buildServiceListParams({ kind: 'web', agentId, all: true }))],
  fetchL4Rules: ([agentId]) => [get('/services', buildServiceListParams({ kind: 'port', agentId, all: true }))],
  fetchAllAgentsRules: () => [get('/services', { kind: 'web' })],
  fetchAllAgentsL4Rules: () => [get('/services', { kind: 'port' })],
  fetchHttpRulesPage: ([params]) => [get('/services', legacyServiceParams('web', params))],
  fetchL4RulesPage: ([params]) => [get('/services', legacyServiceParams('port', params))],
  fetchCertificates: ([agentId]) => [get(agentPath(agentId, '/certificates'))],
  fetchCertificatesPage: ([params]) => [get('/certificates', buildListQueryParams(params || {}))],
  createCertificate: ([agentId]) => [record('POST', agentPath(agentId, '/certificates'))],
  updateCertificate: ([agentId, id]) => [record('PUT', agentPath(agentId, `/certificates/${enc(id)}`))],
  deleteCertificate: ([agentId, id]) => [record('DELETE', agentPath(agentId, `/certificates/${enc(id)}`))],
  issueCertificate: ([agentId, id]) => [record('POST', agentPath(agentId, `/certificates/${enc(id)}/issue`))],
  fetchAllAgentsCertificates: ([agentIds]) => (agentIds || []).map((agentId) => get(agentPath(agentId, '/certificates'))),
  fetchAllAgentsRelayListeners: ([agentIds]) => (agentIds || []).map((agentId) => get(agentPath(agentId, '/relay-listeners'))),
  fetchRelayListeners: ([agentId]) => [get(agentPath(agentId, '/relay-listeners'))],
  fetchRelayListenersPage: ([params]) => [get('/relay-listeners', buildListQueryParams(params || {}))],
  fetchRelayListenerOptions: ([params]) => [get('/relay-listeners/options', buildRelayListenerOptionsParams(params || {}))],
  fetchAllRelayListeners: (_, context) => [get('/agents'), ...(context.agentIds || []).map((agentId) => get(agentPath(agentId, '/relay-listeners')))],
  createRelayListener: ([agentId]) => [record('POST', agentPath(agentId, '/relay-listeners'))],
  updateRelayListener: ([agentId, id]) => [record('PUT', agentPath(agentId, `/relay-listeners/${enc(id)}`))],
  deleteRelayListener: ([agentId, id]) => [record('DELETE', agentPath(agentId, `/relay-listeners/${enc(id)}`))],
  fetchTrafficPolicy: ([agentId]) => [get(agentPath(agentId, '/traffic-policy'))],
  updateTrafficPolicy: ([agentId]) => [record('PATCH', agentPath(agentId, '/traffic-policy'))],
  fetchTrafficSummary: ([agentId]) => [get(agentPath(agentId, '/traffic-summary'))],
  fetchTrafficSummaries: ([agentIds]) => chunkTrafficSummaryIds(agentIds).map((ids) => get('/traffic-summaries', { agent_ids: ids.join(',') })),
  fetchTrafficTrend: ([agentId, params]) => [get(agentPath(agentId, '/traffic-trend'), Object.fromEntries(Object.entries(params || {}).filter(([, value]) => value != null && value !== '')))],
  calibrateTraffic: ([agentId]) => [record('POST', agentPath(agentId, '/traffic-calibration'))],
  cleanupTraffic: ([agentId]) => [record('POST', agentPath(agentId, '/traffic-cleanup'))],
  fetchTrafficOverview: ([agentId, granularity]) => [get('/traffic-overview', trafficQuery(agentId, granularity))],
  fetchTrafficAggregate: ([agentId, granularity]) => [get('/traffic-aggregate', trafficQuery(agentId, granularity))],
  fetchDashboardAttention: () => [get('/dashboard/attention')],
  fetchPluginCapabilitiesStatus: ([params]) => [get('/plugins/capabilities/status', params && typeof params === 'object' ? params : {})]
})

function stringifyQuery(query) {
  const out = {}
  for (const [key, value] of Object.entries(query || {})) {
    if (value === undefined || value === null || value === '') continue
    out[key] = String(value)
  }
  return out
}

/** Records for one mocked call, or [] when the function is not described. */
export function describeDevRequest(name, args = [], context = {}) {
  const describe = DEV_REQUEST_DESCRIPTORS[name]
  if (typeof describe !== 'function') return []
  try {
    return describe(args, context).map((item) => ({ ...item, query: stringifyQuery(item.query), source: 'dev-mock', fn: name }))
  } catch {
    return []
  }
}

function recorder() {
  if (typeof window === 'undefined') return null
  return typeof window.__nreRecordDevRequest === 'function' ? window.__nreRecordDevRequest : null
}

/**
 * Wrap a mocked API function so each call is reported to the capture
 * recorder. contextFor() supplies data the fan-out descriptors need.
 */
export function withDevRequestLog(name, fn, contextFor = () => ({})) {
  if (typeof fn !== 'function') return fn
  return function recordedDevRequest(...args) {
    const report = recorder()
    if (report) {
      for (const item of describeDevRequest(name, args, contextFor())) {
        try {
          const pending = report(item)
          if (pending && typeof pending.catch === 'function') pending.catch(() => {})
        } catch {
          // The recorder is diagnostics only; never break the call.
        }
      }
    }
    return fn.apply(this, args)
  }
}
