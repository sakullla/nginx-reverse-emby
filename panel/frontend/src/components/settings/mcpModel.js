import { t as i18nTranslate } from '../../i18n'
import mcpCenterEn from '../../i18n/locales/modules/mcpCenter.en-US.js'
import mcpCenterZh from '../../i18n/locales/modules/mcpCenter.zh-CN.js'

export const ACTION_KEYS = Object.freeze([
  'read',
  'logs',
  'diagnose',
  'preview',
  'create',
  'update',
  'enable',
  'disable',
  'retry',
  'cutover',
  'restore'
])

export const READ_ONLY_ACTIONS = new Set(['read', 'logs'])
export const NON_WRITE_ACTIONS = new Set(['read', 'logs', 'diagnose', 'preview'])

export const SCOPE_KEYS = Object.freeze(['service_ids', 'agent_ids'])

export const AUDIT_STATUS_KEYS = Object.freeze([
  'ok',
  'saved',
  'accepted',
  'committed',
  'valid',
  'replayed',
  'issued',
  'completed',
  'enabled',
  'disabled',
  'revoked',
  'permission_denied',
  'invalid_arguments',
  'conflict',
  'rate_limited',
  'failed',
  'unavailable',
  'result_unknown'
])

export const AUDIT_ADMIN_ACTION_KEYS = Object.freeze([
  'issue',
  'restrict',
  'rotate',
  'revoke',
  'revoke_issuer',
  'settings',
  'admin'
])

const AUDIT_SUCCESS_STATUSES = new Set([
  'ok',
  'saved',
  'accepted',
  'committed',
  'valid',
  'replayed',
  'issued',
  'completed',
  'enabled',
  'applied',
  'healthy',
  'active',
  'succeeded'
])

const AUDIT_WARNING_STATUSES = new Set([
  'disabled',
  'revoked',
  'pending',
  'running',
  'degraded'
])

const AUDIT_DANGER_STATUSES = new Set([
  'permission_denied',
  'invalid_arguments',
  'conflict',
  'rate_limited',
  'failed',
  'unavailable',
  'result_unknown',
  'unhealthy'
])

export function auditStatusLabel(status, translate = i18nTranslate) {
  const value = String(status || '').trim().toLowerCase()
  return AUDIT_STATUS_KEYS.includes(value) ? translate('mcpCenter.audit.statuses.' + value) : (value || '—')
}

export function auditStatusTone(status) {
  const value = String(status || '').trim().toLowerCase()
  if (AUDIT_SUCCESS_STATUSES.has(value)) return 'success'
  if (AUDIT_DANGER_STATUSES.has(value)) return 'danger'
  if (AUDIT_WARNING_STATUSES.has(value)) return 'warning'
  return 'neutral'
}

export const WIZARD_CLIENTS = Object.freeze([
  { id: 'claude-code', i18nKey: 'claudeCode' },
  { id: 'claude-desktop', i18nKey: 'claudeDesktop' },
  { id: 'cursor', i18nKey: 'cursor' },
  { id: 'codex', i18nKey: 'codex' },
  { id: 'vscode', i18nKey: 'vscode' },
  { id: 'windsurf', i18nKey: 'windsurf' },
  { id: 'generic-http', i18nKey: 'genericHttp' }
])

export const PROMPT_STARTER_IDS = Object.freeze([
  'inspectHealth',
  'inspectNotifications',
  'diagnoseBackend',
  'safeChange'
])

export const DEFAULT_TOOL_CATALOG = Object.freeze([
  { name: 'alert_channels_list', action: 'read', write: false, network: false },
  { name: 'alerts_list', action: 'read', write: false, network: false },
  { name: 'certificates_list', action: 'read', write: false, network: false },
  { name: 'cutover_cancel', action: 'cutover', write: true, network: true },
  { name: 'cutover_complete', action: 'cutover', write: true, network: true },
  { name: 'diagnosis_get', action: 'diagnose', write: false, network: false },
  { name: 'nodes_list', action: 'read', write: false, network: false },
  { name: 'operation_get', action: 'read', write: false, network: false },
  { name: 'service_create', action: 'create', write: true, network: true },
  { name: 'service_diagnose', action: 'diagnose', write: false, network: true },
  { name: 'service_disable', action: 'disable', write: true, network: true },
  { name: 'service_enable', action: 'enable', write: true, network: true },
  { name: 'service_get', action: 'read', write: false, network: false },
  { name: 'service_history', action: 'read', write: false, network: false },
  { name: 'service_logs', action: 'logs', write: false, network: false },
  { name: 'service_migrate', action: 'cutover', write: true, network: true },
  { name: 'service_preview', action: 'preview', write: false, network: false },
  { name: 'service_restore', action: 'restore', write: true, network: true },
  { name: 'service_retry', action: 'retry', write: true, network: true },
  { name: 'service_update', action: 'update', write: true, network: true },
  { name: 'services_list', action: 'read', write: false, network: false },
  { name: 'telegram_bot_test', action: 'diagnose', write: false, network: true },
  { name: 'telegram_bots_list', action: 'read', write: false, network: false }
])

export function isLoopbackHost(hostname) {
  return ['127.0.0.1', 'localhost', '[::1]', '::1'].includes(String(hostname || '').toLowerCase())
}

export function isSecureOrigin(loc = typeof location !== 'undefined' ? location : null) {
  if (!loc) return true
  return loc.protocol === 'https:' || isLoopbackHost(loc.hostname)
}

export function splitList(value) {
  const entries = Array.isArray(value) ? value : String(value ?? '').split(/[,，\s]+/)
  return [...new Set(entries.map((item) => String(item ?? '').trim()).filter(Boolean))]
}

export function localTime(iso) {
  if (!iso) return ''
  const time = new Date(iso)
  if (Number.isNaN(time.getTime())) return ''
  return new Date(time.getTime() - time.getTimezoneOffset() * 60000).toISOString().slice(0, 16)
}

export function grantDraft(grant, allowed = ACTION_KEYS) {
  return {
    name: grant?.name || '',
    actions: [...(grant?.actions || allowed)],
    resource_scope: grant ? grant.resource_scope : 'all',
    service_ids: (grant?.service_ids || []).map(String),
    agent_ids: [...(grant?.agent_ids || [])],
    requests_per_minute: grant?.requests_per_minute || 60,
    max_diagnostics: grant?.max_diagnostics || 2,
    expires_at: localTime(grant?.expires_at)
  }
}

export function grantInput(draft) {
  const selected = draft.resource_scope === 'selected'
  const result = {
    name: String(draft.name || '').trim(),
    actions: [...new Set(draft.actions)],
    resource_scope: draft.resource_scope,
    service_ids: selected ? [...new Set(draft.service_ids.map(Number))] : [],
    agent_ids: selected ? [...new Set(draft.agent_ids)] : [],
    requests_per_minute: Number(draft.requests_per_minute),
    max_diagnostics: Number(draft.max_diagnostics)
  }
  if (draft.expires_at) {
    const parsed = new Date(draft.expires_at)
    if (!Number.isNaN(parsed.getTime())) result.expires_at = parsed.toISOString()
  }
  return result
}

function isSubset(values, allowed) {
  const set = new Set(allowed || [])
  return (values || []).every((item) => set.has(item))
}

function expandedField(nextGrant, existingClient) {
  if (!existingClient) return ''
  if (!isSubset(nextGrant.actions, existingClient.actions || [])) return 'actions'
  if (existingClient.resource_scope === 'selected' && nextGrant.resource_scope !== 'selected') return 'scope'
  for (const key of SCOPE_KEYS) {
    const previous = existingClient[key] || []
    const selected = nextGrant[key] || []
    if (previous.length && (!selected.length || !isSubset(selected, previous))) return key
  }
  if (nextGrant.requests_per_minute > (existingClient.requests_per_minute || 60)) return 'rpm'
  if (nextGrant.max_diagnostics > (existingClient.max_diagnostics || 2)) return 'diagnostics'
  if (existingClient.expires_at &&
    (!nextGrant.expires_at || new Date(nextGrant.expires_at) > new Date(existingClient.expires_at))) return 'expiry'
  return ''
}

export function isGrantNarrowing(nextGrant, existingClient) {
  return !expandedField(nextGrant, existingClient)
}

function resolveValidationMessage(key, params, translatorOrEn) {
  if (typeof translatorOrEn === 'function') {
    return translatorOrEn(`mcpCenter.grant.validation.${key}`, params)
  }
  if (typeof translatorOrEn === 'boolean') {
    const bundle = translatorOrEn ? mcpCenterEn : mcpCenterZh
    const raw = bundle.mcpCenter.grant.validation[key] || key
    if (!params) return raw
    return raw.replace(/\{(\w+)\}/g, (match, token) => (
      Object.prototype.hasOwnProperty.call(params, token) ? String(params[token]) : match
    ))
  }
  return i18nTranslate(`mcpCenter.grant.validation.${key}`, params)
}

export function grantProblem(g, existingClient, customExpiry = false) {
  if (!g.name) return { field: 'name', key: 'nameRequired' }
  if (!g.actions.length) return { field: 'actions', key: 'actionRequired' }
  if (!['selected', 'all'].includes(g.resource_scope)) return { field: 'scope', key: 'scopeRequired' }
  if (g.resource_scope === 'selected' && !g.service_ids.length && !g.agent_ids.length) {
    return { field: 'service_ids', key: 'scopeRequired' }
  }
  if (g.service_ids.some(id => !Number.isSafeInteger(id) || id < 1)) return { field: 'service_ids', key: 'serviceIdsPositive' }
  if (g.service_ids.length && g.actions.includes('create')) return { field: 'actions', key: 'pinnedCreate' }
  if ((customExpiry && !g.expires_at) || (g.expires_at && new Date(g.expires_at) <= new Date())) {
    return { field: 'expiry', key: 'futureExpiry' }
  }
  for (const [field, limit, max] of [['rpm', g.requests_per_minute, 6000], ['diagnostics', g.max_diagnostics, 16]]) {
    if (!Number.isInteger(limit) || limit < 1 || limit > max) return { field, key: 'limitsRange' }
  }
  const expanded = expandedField(g, existingClient)
  return expanded ? { field: expanded, key: 'cannotExpand' } : null
}

export function validateGrant(g, translatorOrEn, existingClient = null) {
  const issue = grantProblem(g, existingClient)
  return issue ? resolveValidationMessage(issue.key, null, translatorOrEn) : ''
}

export function classifyToolCategory(tool) {
  if (tool?.write) return 'mutations'
  if (tool?.network || tool?.action === 'diagnose' || tool?.action === 'preview') return 'diagnostics'
  return 'readonly'
}

export function toolCatalogList(settings) {
  const source = Array.isArray(settings?.tools) && settings.tools.length
    ? settings.tools
    : DEFAULT_TOOL_CATALOG
  return source.map((tool) => ({
    name: tool.name,
    action: tool.action,
    write: Boolean(tool.write),
    network: Boolean(tool.network),
    description: tool.description || '',
    category: classifyToolCategory(tool)
  }))
}

export function mcpTemplate(endpoint) {
  return `[mcp_servers.nre]
url = ${JSON.stringify(endpoint)}
bearer_token_env_var = "NRE_MCP_TOKEN"`
}

// Config templates ALWAYS reference the NRE_MCP_TOKEN env var and NEVER embed a plaintext secret.
export function buildClientConfig(clientId, endpoint) {
  switch (clientId) {
    case 'claude-code':
      return `claude mcp add --transport http nre ${JSON.stringify(endpoint)} \\
  --header "Authorization: Bearer \${NRE_MCP_TOKEN}"`
    case 'claude-desktop':
      return JSON.stringify(
        {
          mcpServers: {
            nre: {
              command: 'npx',
              args: [
                '-y',
                'mcp-remote',
                endpoint,
                '--header',
                'Authorization:Bearer ${NRE_MCP_TOKEN}'
              ]
            }
          }
        },
        null,
        2
      )
    case 'cursor':
      return JSON.stringify(
        {
          mcpServers: {
            nre: {
              url: endpoint,
              headers: {
                Authorization: 'Bearer ${env:NRE_MCP_TOKEN}'
              }
            }
          }
        },
        null,
        2
      )
    case 'vscode':
      return JSON.stringify(
        {
          inputs: [
            {
              type: 'promptString',
              id: 'nre-mcp-token',
              description: 'NRE MCP Bearer Token (NRE_MCP_TOKEN)',
              password: true
            }
          ],
          servers: {
            nre: {
              type: 'http',
              url: endpoint,
              headers: {
                Authorization: 'Bearer ${input:nre-mcp-token}'
              }
            }
          }
        },
        null,
        2
      )
    case 'windsurf':
      return JSON.stringify(
        {
          mcpServers: {
            nre: {
              serverUrl: endpoint,
              headers: {
                Authorization: 'Bearer ${env:NRE_MCP_TOKEN}'
              }
            }
          }
        },
        null,
        2
      )
    case 'generic-http':
      return `curl -X POST ${JSON.stringify(endpoint)} \\
  -H "Authorization: Bearer \${NRE_MCP_TOKEN}" \\
  -H "Content-Type: application/json" \\
  -H "Accept: application/json, text/event-stream" \\
  -H "MCP-Protocol-Version: 2025-11-25" \\
  -d '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"custom-client","version":"1.0"}}}'`
    case 'codex':
    default:
      return mcpTemplate(endpoint)
  }
}

export function buildEnvExportCommand(token) {
  const escaped = String(token || '').replace(/'/g, "'\"'\"'")
  return `export NRE_MCP_TOKEN='${escaped}'`
}

// Keep MCP independent of panel interceptors, sessions and cookies. A challenge
// proves routing only. Credentials are used solely for an explicit tool check.
export async function checkMcp(secret, signal) {
  const call = async (id, method, params, version) => {
    const headers = { 'Content-Type': 'application/json', Accept: 'application/json, text/event-stream' }
    if (secret) headers.Authorization = 'Bearer ' + secret
    if (version) headers['MCP-Protocol-Version'] = version
    const res = await fetch('/mcp', {
      method: 'POST',
      credentials: 'omit',
      redirect: 'error',
      cache: 'no-store',
      signal,
      headers,
      body: JSON.stringify({ jsonrpc: '2.0', id, method, params })
    })
    if (!secret && res.status === 401 && /^Bearer/i.test(res.headers.get('WWW-Authenticate') || '')) return { reachable: true }
    if (!res.ok || !secret) throw Object.assign(new Error(), { status: res.status })
    if (!id) return
    const data = await res.json()
    if (!data.result || data.id !== id) throw Object.assign(new Error(), { protocol: true })
    return data.result
  }
  const init = await call(1, 'initialize', { protocolVersion: '2025-11-25', capabilities: {}, clientInfo: { name: 'nre-panel', version: '1' } })
  if (!secret) return init
  await call(undefined, 'notifications/initialized', {}, init.protocolVersion)
  const result = await call(2, 'tools/list', {}, init.protocolVersion)
  return { version: init.protocolVersion, tools: result.tools.map((tool) => tool.name) }
}
