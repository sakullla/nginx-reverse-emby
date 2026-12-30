import { redactText } from '../../utils/redactText'
import { t as i18nTranslate } from '../../i18n'
import mcpCenterEn from '../../i18n/locales/modules/mcpCenter.en-US.js'
import mcpCenterZh from '../../i18n/locales/modules/mcpCenter.zh-CN.js'
import { SERVICE_ACTIONS, OPS_ACTIONS, TOOL_NAMES, MODERN_VERSION, LEGACY_VERSIONS } from '../mcp/catalog'

export { ACTION_KEYS, SERVICE_ACTIONS, OPS_ACTIONS } from '../mcp/catalog'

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
  'sent',
  'synced',
  'muted',
  'active',
  'enabled',
  'disabled',
  'revoked',
  'permission_denied',
  'invalid_arguments',
  'conflict',
  'rate_limited',
  'failed',
  'delivery_failed',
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
  'sent',
  'synced',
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
  'muted',
  'permission_denied',
  'degraded'
])

const AUDIT_INFO_STATUSES = new Set(['pending', 'running'])

const AUDIT_DANGER_STATUSES = new Set([
  'delivery_failed',
  'invalid_arguments',
  'conflict',
  'rate_limited',
  'failed',
  'unavailable',
  'result_unknown',
  'unhealthy'
])

export function mcpAuditText(value) {
  return redactText(value).replace(/\bnre_mcp_[a-z0-9._-]+/gi, '[REDACTED]')
}

export function auditStatusLabel(status, translate = i18nTranslate) {
  const value = String(status || '').trim().toLowerCase()
  return AUDIT_STATUS_KEYS.includes(value) ? translate('mcpCenter.audit.statuses.' + value) : (value || '—')
}

export function auditStatusTone(status) {
  const value = String(status || '').trim().toLowerCase()
  if (AUDIT_SUCCESS_STATUSES.has(value)) return 'success'
  if (AUDIT_DANGER_STATUSES.has(value)) return 'danger'
  if (AUDIT_WARNING_STATUSES.has(value)) return 'warning'
  if (AUDIT_INFO_STATUSES.has(value)) return 'info'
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

export function isLoopbackHost(hostname) {
  return ['127.0.0.1', 'localhost', '[::1]', '::1'].includes(String(hostname || '').toLowerCase())
}

export function isSecureOrigin(loc = typeof location !== 'undefined' ? location : null) {
  if (!loc) return true
  return loc.protocol === 'https:' || isLoopbackHost(loc.hostname)
}

export function isInactiveClient(client, now) {
  return Boolean(client.revoked_at || (client.expires_at && !(Date.parse(client.expires_at) > now)))
}

export function activeClientActions(client, now, globalEnabled) {
  if (!globalEnabled || isInactiveClient(client, now)) return []
  return Array.isArray(client.effective_actions) ? client.effective_actions : []
}

export function isExpiringClient(client, now) {
  if (!client.expires_at || isInactiveClient(client, now)) return false
  return Date.parse(client.expires_at) - now <= 7 * 86400000
}

// IDs disambiguate repeated client names without crowding every option.
export function clientChoices(clients) {
  const counts = new Map()
  for (const client of clients) counts.set(client.name, (counts.get(client.name) || 0) + 1)
  return clients.map(({ id, name }) => ({
    value: id,
    label: name && counts.get(name) > 1 ? name + ' · ' + id : name || id
  }))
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

export function mcpInstant(value) {
  if (!value) return ''
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return ''
  // A datetime-local value in a missing DST hour must not silently advance.
  const input = String(value)
  if (!/(Z|[+-]\d\d:\d\d)$/i.test(input) && localTime(date) !== input.slice(0, 16)) return ''
  return date.toISOString()
}

export function grantDraft(grant, allowed = SERVICE_ACTIONS) {
  return {
    name: grant?.name || '',
    actions: grant ? [...(grant.actions || [])] : allowed.filter(id => SERVICE_ACTIONS.includes(id)),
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
  if (draft.expires_at) result.expires_at = mcpInstant(draft.expires_at)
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
  if (/\p{Cc}/u.test(g.name) || new TextEncoder().encode(g.name).length > 128) {
    return { field: 'name', key: 'nameInvalid' }
  }
  if (!g.actions.length) return { field: 'actions', key: 'actionRequired' }
  if (g.actions.includes('delete') && (!g.actions.includes('read') || !g.actions.includes('preview'))) {
    return { field: 'actions', key: 'deleteDependencies' }
  }
  if (!['selected', 'all'].includes(g.resource_scope)) return { field: 'scope', key: 'scopeRequired' }
  if (g.resource_scope === 'selected' && !g.service_ids.length && !g.agent_ids.length) {
    return { field: 'service_ids', key: 'scopeRequired' }
  }
  if (g.actions.some(id => OPS_ACTIONS.includes(id))) {
    if (g.resource_scope !== 'all') return { field: 'scope', key: 'opsScope' }
    if (!g.actions.includes('read') || !g.actions.includes('preview')) return { field: 'actions', key: 'opsDependencies' }
  }
  if (g.service_ids.some(id => !Number.isSafeInteger(id) || id < 1)) return { field: 'service_ids', key: 'serviceIdsPositive' }
  if (g.service_ids.length && g.actions.includes('create')) return { field: 'actions', key: 'pinnedCreate' }
  if ((customExpiry && !g.expires_at) || (g.expires_at != null && !(Date.parse(g.expires_at) > Date.now()))) {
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

export function toolCatalogList(settings, client = null) {
  if (!Array.isArray(settings?.tools)) return []
  const site = !client || client.resource_scope === 'all'
  const pinned = Boolean(client?.service_ids?.length)
  const allowed = new Set((settings.actions || []).filter(action =>
    !client || client.effective_actions?.includes(action)
  ))
  const ownWrites = SERVICE_ACTIONS.some(action => allowed.has(action) && !NON_WRITE_ACTIONS.has(action))
  const permitted = action => allowed.has(action) &&
    (!OPS_ACTIONS.includes(action) || (site && allowed.has('read') && allowed.has('preview')))
  return TOOL_NAMES.flatMap(name => {
    const tool = settings.tools.find(item => item.name === name)
    if (!tool || (name === 'preview' && !allowed.has('preview'))) return []
    const operations = (tool.operations || []).filter(op => {
      if (!permitted(op.action)) return false
      if (name === 'notifications' && op.name !== 'alerts') return site
      if (name === 'diagnose' && op.name === 'telegram') return site
      if (name === 'preview' && op.name === 'service_create' && pinned) return false
      return true
    })
    const actions = (tool.actions || []).filter(action => permitted(action) &&
      (!tool.operations?.length || operations.some(op => op.action === action)))
    if (!actions.length && !(name === 'operation_get' && ownWrites)) return []
    if (!operations.length && name !== 'ops_overview' && name !== 'operation_get') return []
    const category = tool.write ? 'mutations' : (name === 'diagnose' || name === 'preview' ? 'diagnostics' : 'readonly')
    return [{ ...tool, actions, operations, category }]
  })
}

export function mcpTemplate(endpoint) {
  return `[mcp_servers.nre]
url = ${JSON.stringify(endpoint)}
bearer_token_env_var = "NRE_MCP_TOKEN"`
}

const CLIENT_INFO = { name: 'nre-panel', version: '1' }

function requestMeta() {
  return {
    'io.modelcontextprotocol/protocolVersion': MODERN_VERSION,
    'io.modelcontextprotocol/clientInfo': CLIENT_INFO,
    'io.modelcontextprotocol/clientCapabilities': {}
  }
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
  -H "MCP-Protocol-Version: ${MODERN_VERSION}" \\
  -H "MCP-Method: server/discover" \\
  -d '${JSON.stringify({ jsonrpc: '2.0', id: 1, method: 'server/discover', params: { _meta: requestMeta() } })}'`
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
  let requestId = 0
  function protocolError() {
    return Object.assign(new Error(), { protocol: true })
  }
  const call = async (method, params, version) => {
    const id = method === 'notifications/initialized' ? undefined : ++requestId
    const headers = { 'Content-Type': 'application/json', Accept: 'application/json, text/event-stream' }
    if (secret) headers.Authorization = 'Bearer ' + secret
    if (version) headers['MCP-Protocol-Version'] = version
    if (version === MODERN_VERSION) {
      headers['MCP-Method'] = method
      params = { ...params, _meta: requestMeta() }
    }
    const res = await fetch('/mcp', {
      method: 'POST',
      credentials: 'omit',
      redirect: 'error',
      cache: 'no-store',
      signal,
      headers,
      body: JSON.stringify({ jsonrpc: '2.0', id, method, params })
    })
    if (!secret && res.status === 401 && /^Bearer\b/i.test(res.headers.get('WWW-Authenticate') || '')) return { reachable: true }
    const discovery = method === 'server/discover'
    if (!secret || (!res.ok && !(discovery && res.status === 400))) {
      throw Object.assign(new Error(), { status: res.status })
    }
    if (!id) return
    // Earlier Go SDKs can reject an unknown protocol header before parsing JSON-RPC.
    if (discovery && res.status === 400 && res.headers?.get('Content-Type')?.startsWith('text/plain')) {
      if (/^(Bad Request: )?Unsupported protocol version\b/i.test(await res.text())) return null
      throw protocolError()
    }
    const data = await res.json().catch(() => { throw protocolError() })
    if (data?.id !== id || data.jsonrpc !== '2.0') throw protocolError()
    if (discovery && data.error?.code === -32601) return null
    if (discovery && data.error?.code === -32022) {
      const supported = data.error.data?.supported
      if (Array.isArray(supported) && !supported.includes(MODERN_VERSION) && supported.some(v => LEGACY_VERSIONS.includes(v))) return null
    }
    if (!res.ok || !data.result || data.error) throw protocolError()
    return data.result
  }

  const discovery = await call('server/discover', {}, MODERN_VERSION)
  if (!secret) return discovery
  let version = MODERN_VERSION
  const supported = discovery?.supportedVersions
  if (discovery && !Array.isArray(supported)) throw protocolError()
  if (!supported?.includes(MODERN_VERSION)) {
    if (supported && !supported.some(v => LEGACY_VERSIONS.includes(v))) throw protocolError()
    const init = await call('initialize', { protocolVersion: LEGACY_VERSIONS[0], capabilities: {}, clientInfo: CLIENT_INFO })
    if (!LEGACY_VERSIONS.includes(init.protocolVersion)) throw protocolError()
    version = init.protocolVersion
    await call('notifications/initialized', {}, version)
  }

  const tools = []
  const cursors = new Set()
  let cursor
  do {
    const page = await call('tools/list', { cursor }, version)
    if (!Array.isArray(page.tools) || page.tools.some(tool => typeof tool?.name !== 'string')) throw protocolError()
    for (const tool of page.tools) {
      const operations = tool.inputSchema?.properties?.operation?.enum ?? []
      if (!Array.isArray(operations) || operations.some(op => typeof op !== 'string')) throw protocolError()
      tools.push({ name: tool.name, operations })
    }
    cursor = page.nextCursor
    if (cursor && (typeof cursor !== 'string' || cursors.has(cursor))) throw protocolError()
    cursors.add(cursor)
  } while (cursor)
  return { version, tools }
}
