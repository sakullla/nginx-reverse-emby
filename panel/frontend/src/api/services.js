// Service center API (/services). Services replace HTTP rules, L4 rules and
// access services: a web service publishes a frontend URL, a port service a
// TCP/UDP entry. Writes return the revision envelope (202) when they change
// runtime configuration; metadata-only writes (name, tags, client check)
// return the service directly. Pure helpers live in serviceModel.js.
import { api, longRunningRequest } from './client'
import { operationFromEnvelope } from './operations'
import { recordAcceptedOperation } from '../stores/operations'
import {
  buildServiceBatchInput,
  buildServiceListParams,
  normalizeServiceBatchResult,
  normalizeServiceError,
  normalizeServiceListResponse,
  normalizeServicePreflight,
  normalizeServicePreview,
  normalizeServiceView
} from './serviceModel.js'

export * from './serviceModel.js'

function text(value) {
  return value == null ? '' : String(value).trim()
}

function positiveInteger(value) {
  const number = Number(value)
  return Number.isInteger(number) && number > 0 ? number : null
}

function arrayOf(value) {
  return Array.isArray(value) ? value : []
}

function servicePath(id, suffix = '') {
  const value = text(id)
  if (!value) throw new Error('service id is required')
  return `/services/${encodeURIComponent(value)}${suffix}`
}

function writeConfig(options = {}) {
  const config = { ...longRunningRequest }
  const key = text(options.idempotencyKey)
  const headers = {}
  if (key) headers['Idempotency-Key'] = key
  if (options.version) headers['If-Match'] = JSON.stringify(text(options.version))
  if (options.planToken) headers['If-Service-Plan'] = text(options.planToken)
  if (Object.keys(headers).length) config.headers = headers
  return config
}

/**
 * Normalize a write response: { service, operation, service_operation, plan,
 * warnings, replayed, no_op }. The accepted revision operation (202) is
 * recorded in the operations store.
 */
export function normalizeServiceMutation(data = {}) {
  const operation = operationFromEnvelope(data)
  const service = normalizeServiceView(data?.service)
  recordAcceptedOperation(operation && service?.id ? { ...operation, service_id: String(service.id) } : operation)
  return {
    service: service || null,
    operation,
    service_operation: data?.service_operation || null,
    plan: data?.plan || null,
    warnings: arrayOf(data?.warnings),
    replayed: data?.replayed === true,
    no_op: data?.no_op === true
  }
}

function rethrowServiceError(error) {
  throw normalizeServiceError(error)
}

/** GET /services (paged). */
export async function fetchServicesPage(params = {}, { requireComplete = false } = {}) {
  try {
    const query = buildServiceListParams(params)
    const { data } = await api.get('/services', { params: query })
    // Dependency checks must not inherit the legacy list fallback that
    // fills in a missing collection or derives its total from this page.
    if (requireComplete) {
      const items = data?.services === undefined ? data?.items : data.services
      const offset = (query.page - 1) * query.page_size
      if (data?.ok === false || !Array.isArray(items) || !Number.isSafeInteger(data?.total) ||
        data.total < 0 || (data.page != null && data.page !== query.page) ||
        items.length !== Math.min(query.page_size, Math.max(0, data.total - offset))) {
        throw new Error('Incomplete service reference page')
      }
    }
    return normalizeServiceListResponse(data)
  } catch (error) {
    return rethrowServiceError(error)
  }
}

/** GET /services without paging: every visible service matching the filters. */
export async function fetchAllServices(params = {}) {
  try {
    const { data } = await api.get('/services', { params: buildServiceListParams({ ...params, all: true }) })
    return normalizeServiceListResponse(data).items
  } catch (error) {
    return rethrowServiceError(error)
  }
}

export async function fetchService(id) {
  try {
    const { data } = await api.get(servicePath(id))
    return normalizeServiceView(data?.service)
  } catch (error) {
    return rethrowServiceError(error)
  }
}

/** POST /services/preview: dry run, never persists. Pass { id } to preview an update. */
export async function previewService(input, options = {}) {
  const config = writeConfig(options)
  const id = positiveInteger(options.id)
  if (id) config.params = options.action ? { id, action: options.action } : { id }
  if (options.signal) config.signal = options.signal
  try {
    const { data } = await api.post('/services/preview', input || {}, config)
    return normalizeServicePreview(data)
  } catch (error) {
    return rethrowServiceError(error)
  }
}

export async function fetchServiceHistory(id) {
  try {
    const { data } = await api.get(servicePath(id, '/history'))
    return { ...data.history, can_restore: data.can_restore === true }
  } catch (error) {
    return rethrowServiceError(error)
  }
}

export async function restoreService(id, target, options = {}) {
  try {
    const preview = options.preview === true
    const { data } = await api.post(servicePath(id, '/restore'), { version: target, preview }, writeConfig(options))
    return preview ? normalizeServicePreview(data) : normalizeServiceMutation(data)
  } catch (error) {
    return rethrowServiceError(error)
  }
}

/** POST /services/preflight: non-blocking backend reachability + DNS lookup + OS firewall command. */
export async function preflightService(input, options = {}) {
  const config = { ...longRunningRequest }
  if (options.signal) config.signal = options.signal
  try {
    const { data } = await api.post('/services/preflight', input || {}, config)
    return normalizeServicePreflight(data)
  } catch (error) {
    return rethrowServiceError(error)
  }
}

export async function createService(input, options = {}) {
  try {
    const { data } = await api.post('/services', input || {}, writeConfig(options))
    return normalizeServiceMutation(data)
  } catch (error) {
    return rethrowServiceError(error)
  }
}

export async function updateService(id, input, options = {}) {
  try {
    const { data } = await api.put(servicePath(id), input || {}, writeConfig(options))
    return normalizeServiceMutation(data)
  } catch (error) {
    return rethrowServiceError(error)
  }
}

/** PATCH single fields: name, tags, enabled, client_check. */
export async function patchService(id, patch, options = {}) {
  try {
    const { data } = await api.patch(servicePath(id), patch || {}, writeConfig(options))
    return normalizeServiceMutation(data)
  } catch (error) {
    return rethrowServiceError(error)
  }
}

export async function deleteService(id, options = {}) {
  try {
    const { data } = await api.delete(servicePath(id), writeConfig(options))
    return normalizeServiceMutation(data)
  } catch (error) {
    return rethrowServiceError(error)
  }
}

export async function retryService(id, options = {}) {
  try {
    const { data } = await api.post(servicePath(id, '/retry'), {}, writeConfig(options))
    return normalizeServiceMutation(data)
  } catch (error) {
    return rethrowServiceError(error)
  }
}

export async function completeServiceCutover(id, options = {}) {
  try {
    const { data } = await api.post(servicePath(id, '/cutover/complete'), {}, writeConfig(options))
    return normalizeServiceMutation(data)
  } catch (error) {
    return rethrowServiceError(error)
  }
}

export async function cancelServiceCutover(id, options = {}) {
  try {
    const { data } = await api.post(servicePath(id, '/cutover/cancel'), {}, writeConfig(options))
    return normalizeServiceMutation(data)
  } catch (error) {
    return rethrowServiceError(error)
  }
}

/**
 * POST /services/{id}/diagnose. Returns { task_id, task, agent_id, remediations,
 * listen_error, protocol, udp_note } where agent_id is the entry node that runs
 * the diagnose task (poll it with fetchAgentTask).
 */
export async function diagnoseService(id) {
  try {
    const { data } = await api.post(servicePath(id, '/diagnose'), {}, longRunningRequest)
    const task = data?.task && typeof data.task === 'object' ? data.task : null
    return {
      ok: data?.ok !== false,
      task_id: text(data?.task_id || task?.id),
      agent_id: text(task?.agent_id),
      task,
      remediations: arrayOf(data?.remediations).map((item) => ({ ...item })),
      listen_error: data?.listen_error && typeof data.listen_error === 'object' ? { ...data.listen_error } : null,
      protocol: text(data?.protocol),
      udp_note: text(data?.udp_note)
    }
  } catch (error) {
    return rethrowServiceError(error)
  }
}

/** POST /services/batch { action, ids }. Items report their own ok/error/fields. */
export async function batchServices(action, ids, options = {}) {
  const body = buildServiceBatchInput(action, ids)
  if (options.versions) body.versions = options.versions
  if (options.planTokens) body.plan_tokens = options.planTokens
  try {
    const { data } = await api.post('/services/batch', body, writeConfig(options))
    return normalizeServiceBatchResult(data?.batch, body.action)
  } catch (error) {
    return rethrowServiceError(error)
  }
}
