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

export const ACTION_GROUPS = Object.freeze([
  { id: 'observation', actions: ['read', 'logs'] },
  { id: 'diagnostics', actions: ['diagnose', 'preview'] },
  { id: 'mutations', actions: ['create', 'update', 'enable', 'disable', 'retry', 'cutover', 'restore'] }
])

export const READ_ONLY_ACTIONS = new Set(['read', 'logs'])
export const NON_WRITE_ACTIONS = new Set(['read', 'logs', 'diagnose', 'preview'])

export const SCOPE_KEYS = Object.freeze([
  'service_ids',
  'resource_groups',
  'agent_ids',
  'domains',
  'ports',
  'destinations'
])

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

export function auditStatusTone(status) {
  const value = String(status || '').trim().toLowerCase()
  if (AUDIT_SUCCESS_STATUSES.has(value)) return 'success'
  if (AUDIT_DANGER_STATUSES.has(value)) return 'danger'
  if (AUDIT_WARNING_STATUSES.has(value)) return 'warning'
  return 'neutral'
}

export const ROLE_PRESETS = Object.freeze([
  {
    id: 'readonly',
    i18nKey: 'readonly',
    actions: ['read'],
    requests_per_minute: 60,
    max_diagnostics: 2
  },
  {
    id: 'diagnostics',
    i18nKey: 'diagnostics',
    actions: ['read', 'logs', 'diagnose', 'preview'],
    requests_per_minute: 120,
    max_diagnostics: 4
  },
  {
    id: 'operations',
    i18nKey: 'operations',
    actions: ['read', 'logs', 'diagnose', 'preview', 'update', 'enable', 'disable', 'retry', 'restore'],
    requests_per_minute: 120,
    max_diagnostics: 4
  },
  {
    id: 'restrictedAdmin',
    i18nKey: 'restrictedAdmin',
    actions: ['read', 'logs', 'diagnose', 'preview', 'create', 'update', 'enable', 'disable', 'retry', 'cutover', 'restore'],
    requests_per_minute: 180,
    max_diagnostics: 6
  }
])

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

// Retained as key-driven maps sourced from i18n modules for backward compatibility.
export const actionNames = Object.fromEntries(
  ACTION_KEYS.map((key) => [
    key,
    [mcpCenterZh.mcpCenter.actions[key], mcpCenterEn.mcpCenter.actions[key]]
  ])
)

export const scopeLabels = Object.fromEntries(
  SCOPE_KEYS.map((key) => [
    key,
    [
      mcpCenterZh.mcpCenter.scope[key].label,
      mcpCenterEn.mcpCenter.scope[key].label,
      mcpCenterEn.mcpCenter.scope[key].placeholder
    ]
  ])
)

export function isLoopbackHost(hostname) {
  return ['127.0.0.1', 'localhost', '[::1]', '::1'].includes(String(hostname || '').toLowerCase())
}

export function isSecureOrigin(loc = typeof location !== 'undefined' ? location : null) {
  if (!loc) return true
  return loc.protocol === 'https:' || isLoopbackHost(loc.hostname)
}

export function splitList(value) {
  if (Array.isArray(value)) {
    return [...new Set(value.map((item) => String(item ?? '').trim()).filter(Boolean))]
  }
  return [...new Set(String(value ?? '').split(/[,，\s]+/).map((item) => item.trim()).filter(Boolean))]
}

export function localTime(iso) {
  if (!iso) return ''
  const time = new Date(iso)
  if (Number.isNaN(time.getTime())) return ''
  return new Date(time.getTime() - time.getTimezoneOffset() * 60000).toISOString().slice(0, 16)
}

export function grantDraft(grant) {
  const draft = {
    name: grant?.name || '',
    actions: [...(grant?.actions || ['read'])],
    requests_per_minute: grant?.requests_per_minute || 60,
    max_diagnostics: grant?.max_diagnostics || 2,
    expires_at: localTime(grant?.expires_at)
  }
  for (const key of SCOPE_KEYS) {
    draft[key] = (grant?.[key] || []).join(', ')
  }
  return draft
}

export function grantInput(draft) {
  const result = {
    name: String(draft?.name || '').trim(),
    actions: [...new Set(Array.isArray(draft?.actions) ? draft.actions : [])],
    requests_per_minute: Number(draft?.requests_per_minute),
    max_diagnostics: Number(draft?.max_diagnostics)
  }
  for (const key of SCOPE_KEYS) {
    const list = splitList(draft?.[key])
    result[key] = key === 'service_ids' ? list.map(Number) : list
  }
  if (draft?.expires_at) {
    const parsed = new Date(draft.expires_at)
    if (!Number.isNaN(parsed.getTime())) {
      result.expires_at = parsed.toISOString()
    }
  }
  return result
}

function isIPv4(host) {
  const parts = host.split('.')
  if (parts.length !== 4) return false
  return parts.every((part) => /^(0|[1-9]\d{0,2})$/.test(part) && Number(part) <= 255)
}

function isIPv6(host) {
  if (!host.includes(':') || /[^0-9a-fA-F:.]/.test(host)) return false
  try {
    const u = new URL(`http://[${host}]`)
    return Boolean(u.hostname)
  } catch {
    return false
  }
}

export function isLiteralIP(host) {
  return isIPv4(host) || isIPv6(host)
}

export function isValidDomainHost(host) {
  if (!host || host.length > 253 || isLiteralIP(host)) return false
  const labels = host.split('.')
  return labels.every(
    (label) => label.length >= 1 && label.length <= 63 && /^[A-Za-z0-9](?:[A-Za-z0-9-]*[A-Za-z0-9])?$/.test(label)
  )
}

export function validateDomainEntry(raw) {
  const value = String(raw || '').trim()
  if (!value) return false
  const stripped = value.startsWith('*.') ? value.slice(2) : value
  return isValidDomainHost(stripped)
}

export function validatePortEntry(raw) {
  const value = String(raw || '').trim()
  if (!value) return false
  const parts = value.split('-')
  if (parts.length > 2) return false
  const left = parts[0]
  const right = parts.length === 2 ? parts[1] : left
  if (!/^[1-9]\d{0,4}$/.test(left) || !/^[1-9]\d{0,4}$/.test(right)) return false
  const from = Number(left)
  const to = Number(right)
  return from >= 1 && to >= from && to <= 65535
}

function isValidCIDR(host) {
  const idx = host.indexOf('/')
  if (idx <= 0 || idx !== host.lastIndexOf('/')) return false
  const addr = host.slice(0, idx)
  const bitsRaw = host.slice(idx + 1)
  if (!/^(0|[1-9]\d{0,2})$/.test(bitsRaw)) return false
  const bits = Number(bitsRaw)
  if (isIPv4(addr)) return bits >= 0 && bits <= 32
  if (isIPv6(addr)) return bits >= 0 && bits <= 128
  return false
}

export function validateDestinationEntry(raw) {
  const value = String(raw || '').trim()
  if (!value) return false
  let host = ''
  let ports = ''
  if (value.startsWith('[')) {
    const close = value.indexOf(']:')
    if (close < 2) return false
    host = value.slice(1, close)
    ports = value.slice(close + 2)
  } else {
    const colon = value.lastIndexOf(':')
    if (colon <= 0) return false
    host = value.slice(0, colon)
    ports = value.slice(colon + 1)
  }
  if (!validatePortEntry(ports)) return false
  return isValidDomainHost(host) || isLiteralIP(host) || isValidCIDR(host)
}

function isSubset(values, allowed) {
  const set = new Set(allowed || [])
  return (values || []).every((item) => set.has(item))
}

export function isGrantNarrowing(nextGrant, existingClient) {
  if (!existingClient) return true
  const oldActions = existingClient.actions || []
  const oldServices = existingClient.service_ids || []
  const oldGroups = existingClient.resource_groups || []
  const oldAgents = existingClient.agent_ids || []
  const oldDomains = existingClient.domains || []
  const oldPorts = existingClient.ports || []
  const oldDestinations = existingClient.destinations || []

  if (!isSubset(nextGrant.actions, oldActions)) return false
  if (oldServices.length > 0 && (!nextGrant.service_ids.length || !isSubset(nextGrant.service_ids, oldServices))) return false
  if (oldGroups.length > 0 && (!nextGrant.resource_groups.length || !isSubset(nextGrant.resource_groups, oldGroups))) return false
  if (nextGrant.actions.includes('create') && !isSubset(nextGrant.resource_groups, oldGroups)) return false
  if (oldAgents.length > 0 && !nextGrant.agent_ids.length) return false
  if (!isSubset(nextGrant.agent_ids, oldAgents)) return false
  if (!isSubset(nextGrant.domains, oldDomains)) return false
  if (!isSubset(nextGrant.ports, oldPorts)) return false
  if (!isSubset(nextGrant.destinations, oldDestinations)) return false
  if (nextGrant.requests_per_minute > (existingClient.requests_per_minute || 60)) return false
  if (nextGrant.max_diagnostics > (existingClient.max_diagnostics || 2)) return false
  if (existingClient.expires_at) {
    if (!nextGrant.expires_at) return false
    if (new Date(nextGrant.expires_at) > new Date(existingClient.expires_at)) return false
  }
  return true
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

export function validateGrant(g, translatorOrEn, existingClient = null) {
  const msg = (key, params) => resolveValidationMessage(key, params, translatorOrEn)
  if (!g.name || !g.actions.length) return msg('nameAndAction')
  if (!g.service_ids.length && !g.resource_groups.length) return msg('scopeRequired')
  if (g.service_ids.some((id) => !Number.isSafeInteger(id) || id < 1)) return msg('serviceIdsPositive')
  if (g.actions.includes('create') && !g.resource_groups.length) return msg('createNeedsGroup')

  for (const domain of g.domains) {
    if (!validateDomainEntry(domain)) return msg('invalidDomain', { value: domain })
  }
  for (const port of g.ports) {
    if (!validatePortEntry(port)) return msg('invalidPort', { value: port })
  }
  for (const dest of g.destinations) {
    if (!validateDestinationEntry(dest)) return msg('invalidDestination', { value: dest })
  }

  if (
    g.actions.some((action) => !READ_ONLY_ACTIONS.has(action)) &&
    (!g.agent_ids.length || !g.destinations.length || !(g.domains.length + g.ports.length))
  ) {
    return msg('networkRequired')
  }
  if (g.expires_at && new Date(g.expires_at) <= new Date()) return msg('futureExpiry')
  if (
    ![g.requests_per_minute, g.max_diagnostics].every((n) => Number.isInteger(n) && n > 0) ||
    g.requests_per_minute > 6000 ||
    g.max_diagnostics > 16
  ) {
    return msg('limitsRange')
  }
  if (existingClient && !isGrantNarrowing(g, existingClient)) {
    return msg('cannotExpand')
  }
  return ''
}

function formatHostForDestination(rawHost) {
  const clean = String(rawHost || '').trim().replace(/^\[|\]$/g, '')
  if (!clean) return ''
  return clean.includes(':') ? `[${clean}]` : clean
}

export function deriveBoundariesFromServices(services = []) {
  const agentIds = new Set()
  const resourceGroups = new Set()
  const domains = new Set()
  const ports = new Set()
  const destinations = new Set()

  for (const service of services) {
    if (!service || typeof service !== 'object') continue
    if (service.entry_agent_id) agentIds.add(String(service.entry_agent_id).trim())
    if (service.service_agent_id) agentIds.add(String(service.service_agent_id).trim())
    if (Array.isArray(service.nodes)) {
      for (const node of service.nodes) {
        if (node?.agent_id) agentIds.add(String(node.agent_id).trim())
      }
    }
    if (service.resource_group_id) resourceGroups.add(String(service.resource_group_id).trim())

    const entry = service.entry || {}
    if (entry.frontend_url) {
      try {
        const parsed = new URL(entry.frontend_url)
        const host = parsed.hostname.replace(/^\[|\]$/g, '')
        if (isValidDomainHost(host)) domains.add(host)
        if (parsed.port) {
          const p = Number(parsed.port)
          if (Number.isInteger(p) && p > 0 && p <= 65535 && p !== 80 && p !== 443) {
            ports.add(String(p))
          }
        }
      } catch {
        // ignore unparseable frontend URL
      }
    }
    const listenPort = Number(entry.listen_port)
    const listenPortEnd = Number(entry.listen_port_end)
    const hasPortRange =
      Number.isInteger(listenPort) &&
      listenPort > 0 &&
      Number.isInteger(listenPortEnd) &&
      listenPortEnd > listenPort &&
      listenPortEnd <= 65535
    const isOffsetPortRange = hasPortRange && entry.backend_port_mode === 'offset'
    const offsetSpan = isOffsetPortRange ? listenPortEnd - listenPort : 0

    if (Number.isInteger(listenPort) && listenPort > 0 && listenPort <= 65535) {
      if (hasPortRange) {
        ports.add(`${listenPort}-${listenPortEnd}`)
      } else {
        ports.add(String(listenPort))
      }
    }

    if (Array.isArray(service.backends)) {
      for (const backend of service.backends) {
        if (!backend || typeof backend !== 'object') continue
        if (backend.url) {
          try {
            const parsed = new URL(backend.url)
            const host = formatHostForDestination(parsed.hostname)
            const port = parsed.port || (parsed.protocol === 'https:' ? '443' : '80')
            const candidate = `${host}:${port}`
            if (validateDestinationEntry(candidate)) destinations.add(candidate)
          } catch {
            // ignore unparseable backend URL
          }
        } else if (backend.host && backend.port) {
          const host = formatHostForDestination(backend.host)
          const basePort = Number(backend.port)
          let candidate = `${host}:${backend.port}`
          if (isOffsetPortRange && Number.isInteger(basePort) && basePort > 0 && basePort <= 65535) {
            const endPort = Math.min(65535, basePort + offsetSpan)
            candidate = endPort > basePort ? `${host}:${basePort}-${endPort}` : `${host}:${basePort}`
          }
          if (validateDestinationEntry(candidate)) destinations.add(candidate)
        }
      }
    }
  }

  return {
    agent_ids: [...agentIds],
    resource_groups: [...resourceGroups],
    domains: [...domains],
    ports: [...ports],
    destinations: [...destinations]
  }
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
