// Shared i18n formatting helpers for structured backend codes returned by
// /services/preflight, ServiceView (listen_error, performance_hint,
// remediations), and /services/{id}/diagnose.
// Keeps zh-CN and en-US primary views free of raw English backend prose while
// safely falling back to backend text for unrecognized future codes.

import { safeChangeText } from './editor/serviceDiff.js'
import { parseServiceConflict } from './serviceConflict.js'

function text(value) {
  return value == null ? '' : String(value).trim()
}

function translateKey(t, key, params) {
  if (typeof t !== 'function' || !key) return ''
  const out = params ? t(key, params) : t(key)
  return out && out !== key ? out : ''
}

export function describeServiceIssue(issue, t) {
  const field = text(issue?.field)
  const raw = text(issue?.message)
  const localized = (key, args) => translateKey(t, 'serviceWizard.workbench.occupied.' + key, args)
  if (field.startsWith('entry.') || field === 'routing.relay_listen_port') {
    const conflict = parseServiceConflict(raw)
    if (conflict) {
      const { key, id, address } = conflict
      const message = localized(key, { id, address })
      if (message) return { field, message, serviceId: id }
    }
    const published = /^([\w.-]+) is already published on ([\w.-]+)$/.exec(raw)
    if (published) {
      const message = localized('published', { domain: published[1], node: published[2] })
      if (message) return { field, message }
    }
  }
  return { field, message: safeChangeText(raw) }
}

const PREFLIGHT_REASON_CODES = new Set([
  'cancelled',
  'not_started',
  'connection_refused',
  'timeout',
  'dns_failed',
  'tls_error',
  'probe_unavailable',
  'unreachable',
  'agent_offline',
  'udp_connectionless',
  'proxy_mode',
  'plugin_backend',
  'invalid_target'
])

/**
 * Localize ServicePreflightBackendResult.reason_code (falling back to
 * message/error only for unknown codes).
 */
export function formatPreflightBackendReason(result, t) {
  if (!result || typeof result !== 'object') return ''
  const code = text(result.reason_code).toLowerCase()
  if (code && PREFLIGHT_REASON_CODES.has(code)) {
    const localized = translateKey(t, `serviceWizard.workbench.preflight.reasons.${code}`)
    if (localized) return localized
  }
  return text(result.message) || text(result.error) || code
}

const LISTEN_ERROR_CODES = new Set([
  'windows_port_reserved_or_denied',
  'windows_port_in_use_http_sys',
  'windows_port_in_use',
  'port_in_use',
  'permission_denied'
])

/**
 * Localize ServiceListenError from its structured `code` and optional `port`.
 */
export function formatListenErrorSummary(listenError, t) {
  if (!listenError || typeof listenError !== 'object') return ''
  const code = text(listenError.code).toLowerCase()
  const rawPort = Number(listenError.port)
  const port = Number.isInteger(rawPort) && rawPort > 0 ? rawPort : 0
  if (code && LISTEN_ERROR_CODES.has(code)) {
    if (port > 0) {
      const withPort = translateKey(t, `serviceCenter.diagnostics.listenErrors.${code}Port`, { port })
      if (withPort) return withPort
    }
    const generic = translateKey(t, `serviceCenter.diagnostics.listenErrors.${code}`)
    if (generic) return generic
  }
  return text(listenError.summary) || text(listenError.raw_message)
}

/**
 * Localize ServicePerformanceHint from its structured `code`,
 * `recommended_mode`, and `observed_rtt_ms`.
 */
export function formatPerformanceHintMessage(hint, t) {
  if (!hint || typeof hint !== 'object') return ''
  const code = text(hint.code).toLowerCase()
  const rawRtt = Number(hint.observed_rtt_ms)
  const rtt = Number.isFinite(rawRtt) && rawRtt > 0 ? Math.round(rawRtt) : 0
  const rec = text(hint.recommended_mode).toLowerCase()

  if (code === 'relay_tcp_weak_network') {
    const key = rtt > 0
      ? 'serviceCenter.overview.performanceHints.relayTcpWeakNetwork'
      : 'serviceCenter.overview.performanceHints.relayTcpWeakNetworkNoRtt'
    const out = translateKey(t, key, { rtt })
    if (out) return out
  }
  if (code === 'high_latency_relay') {
    if (rec === 'relay_acceleration') {
      const key = rtt > 0
        ? 'serviceCenter.overview.performanceHints.highLatencyRelayAccel'
        : 'serviceCenter.overview.performanceHints.highLatencyRelayAccelNoRtt'
      const out = translateKey(t, key, { rtt })
      if (out) return out
    }
    const key = rtt > 0
      ? 'serviceCenter.overview.performanceHints.highLatencyRelay'
      : 'serviceCenter.overview.performanceHints.highLatencyRelayNoRtt'
    const out = translateKey(t, key, { rtt })
    if (out) return out
  }
  if (code === 'high_latency_direct') {
    const key = rtt > 0
      ? 'serviceCenter.overview.performanceHints.highLatencyDirect'
      : 'serviceCenter.overview.performanceHints.highLatencyDirectNoRtt'
    const out = translateKey(t, key, { rtt })
    if (out) return out
  }
  return text(hint.message)
}

function isWindowsPlatform(platform) {
  return text(platform).toLowerCase().startsWith('windows')
}

/**
 * Localize ServiceRemediation title from structured id/action.
 */
export function formatRemediationTitle(item, { service = null, t } = {}) {
  if (!item || typeof item !== 'object') return ''
  const id = text(item.id).toLowerCase()
  const action = text(item.action).toLowerCase()

  if (id === 'copy_firewall_command') {
    const key = isWindowsPlatform(service?.entry_agent_platform)
      ? 'serviceCenter.diagnostics.remediationTitles.copyFirewallWindows'
      : 'serviceCenter.diagnostics.remediationTitles.copyFirewall'
    const out = translateKey(t, key)
    if (out) return out
  }

  const byId = {
    retry_certificate: 'serviceCenter.diagnostics.remediationTitles.retryCertificate',
    inspect_listen_port: 'serviceCenter.diagnostics.remediationTitles.inspectListenPort',
    edit_listen_port: 'serviceCenter.diagnostics.remediationTitles.editListenPort',
    retry_apply: 'serviceCenter.diagnostics.remediationTitles.retryApply',
    edit_backends: 'serviceCenter.diagnostics.remediationTitles.editBackends',
    switch_relay_quic: 'serviceCenter.diagnostics.remediationTitles.switchRelayQuic',
    enable_relay_acceleration: 'serviceCenter.diagnostics.remediationTitles.enableRelayAcceleration'
  }
  if (id && byId[id]) {
    const out = translateKey(t, byId[id])
    if (out) return out
  }

  const byAction = {
    retry_certificate: 'serviceCenter.diagnostics.actions.retryCertificate',
    retry_apply: 'serviceCenter.diagnostics.actions.retryApply',
    edit_service: 'serviceCenter.diagnostics.actions.editService',
    copy_command: 'serviceCenter.diagnostics.actions.copyCommand',
    switch_relay_transport: 'serviceCenter.diagnostics.actions.switchQuic',
    enable_relay_acceleration: 'serviceCenter.diagnostics.actions.enableAccel'
  }
  if (action && byAction[action]) {
    const out = translateKey(t, byAction[action])
    if (out) return out
  }

  return text(item.title)
}

/**
 * Localize ServiceRemediation description from structured id/action,
 * delegating to listenError / performanceHint formatters when relevant.
 */
export function formatRemediationDescription(item, { listenError = null, performanceHint = null, t } = {}) {
  if (!item || typeof item !== 'object') return ''
  const id = text(item.id).toLowerCase()
  const action = text(item.action).toLowerCase()

  if (id === 'inspect_listen_port' && listenError) {
    const localized = formatListenErrorSummary(listenError, t)
    if (localized) return localized
  }
  if ((id === 'switch_relay_quic' || action === 'switch_relay_transport') && performanceHint) {
    const localized = formatPerformanceHintMessage(performanceHint, t)
    if (localized) return localized
  }
  if ((id === 'enable_relay_acceleration' || action === 'enable_relay_acceleration')
    && performanceHint?.recommended_mode === 'relay_acceleration') {
    const localized = formatPerformanceHintMessage(performanceHint, t)
    if (localized) return localized
  }

  const byId = {
    retry_certificate: 'serviceCenter.diagnostics.remediationDescs.retryCertificate',
    inspect_listen_port: 'serviceCenter.diagnostics.remediationDescs.inspectListenPort',
    edit_listen_port: 'serviceCenter.diagnostics.remediationDescs.editListenPort',
    retry_apply: 'serviceCenter.diagnostics.remediationDescs.retryApply',
    edit_backends: 'serviceCenter.diagnostics.remediationDescs.editBackends',
    switch_relay_quic: 'serviceCenter.diagnostics.remediationDescs.switchRelayQuic',
    enable_relay_acceleration: 'serviceCenter.diagnostics.remediationDescs.enableRelayAcceleration',
    copy_firewall_command: 'serviceCenter.diagnostics.remediationDescs.copyFirewall'
  }
  if (id && byId[id]) {
    const out = translateKey(t, byId[id])
    if (out) return out
  }

  const byAction = {
    retry_certificate: 'serviceCenter.diagnostics.remediationDescs.retryCertificate',
    retry_apply: 'serviceCenter.diagnostics.remediationDescs.retryApply',
    edit_service: 'serviceCenter.diagnostics.remediationDescs.editService',
    copy_command: 'serviceCenter.diagnostics.remediationDescs.copyFirewall',
    switch_relay_transport: 'serviceCenter.diagnostics.remediationDescs.switchRelayQuic',
    enable_relay_acceleration: 'serviceCenter.diagnostics.remediationDescs.enableRelayAcceleration'
  }
  if (action && byAction[action]) {
    const out = translateKey(t, byAction[action])
    if (out) return out
  }

  return text(item.description)
}
