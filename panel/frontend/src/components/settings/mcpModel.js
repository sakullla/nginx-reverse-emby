export const actionNames = {
  read: ['读取服务与历史', 'Read services & history'],
  logs: ['脱敏日志', 'Redacted logs'],
  diagnose: ['主动诊断', 'Run diagnostics'],
  preview: ['离线预览', 'Offline preview'],
  create: ['创建', 'Create'],
  update: ['修改', 'Edit'],
  enable: ['启用', 'Enable'],
  disable: ['停用', 'Disable'],
  retry: ['重试', 'Retry'],
  cutover: ['入口切换', 'Cutover'],
  restore: ['恢复版本', 'Restore']
}

export const scopeLabels = {
  service_ids: ['服务 ID', 'Service IDs', '12, 34'],
  resource_groups: ['资源组 ID', 'Resource group IDs', 'default'],
  agent_ids: ['节点 ID', 'Node IDs', 'local, edge-1'],
  domains: ['入口域名', 'Entry domains', '*.example.com'],
  ports: ['入口端口', 'Entry ports', '8000-8100, 9000'],
  destinations: ['后端目的范围', 'Backend destinations', 'media.example.com:8096, 10.0.0.0/24:8000-8100']
}

export function localTime(iso) {
  if (!iso) return ''
  const time = new Date(iso)
  return new Date(time.getTime() - time.getTimezoneOffset() * 60000).toISOString().slice(0, 16)
}

export function grantDraft(grant) {
  const draft = {
    name: grant?.name || '', actions: [...(grant?.actions || ['read'])],
    requests_per_minute: grant?.requests_per_minute || 60, max_diagnostics: grant?.max_diagnostics || 2,
    expires_at: localTime(grant?.expires_at)
  }
  for (const key of Object.keys(scopeLabels)) draft[key] = (grant?.[key] || []).join(', ')
  return draft
}

export function grantInput(draft) {
  const result = {
    name: draft.name.trim(), actions: [...draft.actions],
    requests_per_minute: Number(draft.requests_per_minute), max_diagnostics: Number(draft.max_diagnostics)
  }
  for (const key of Object.keys(scopeLabels)) {
    const list = draft[key].split(/[,，\s]+/).filter(Boolean)
    result[key] = key === 'service_ids' ? list.map(Number) : list
  }
  if (draft.expires_at) result.expires_at = new Date(draft.expires_at).toISOString()
  return result
}

export function validateGrant(g, en) {
  if (!g.name || !g.actions.length) return en ? 'Enter a name and select at least one action.' : '请填写名称并至少选择一个操作。'
  if (!g.service_ids.length && !g.resource_groups.length) return en ? 'Select services or resource groups.' : '至少填写一个服务或资源组。'
  if (g.service_ids.some(id => !Number.isSafeInteger(id) || id < 1)) return en ? 'Service IDs must be positive integers.' : '服务 ID 必须为正整数。'
  if (g.actions.includes('create') && !g.resource_groups.length) return en ? 'Creation requires a resource group.' : '创建服务需要指定资源组。'
  if (g.actions.some(a => !['read', 'logs'].includes(a)) && (!g.agent_ids.length || !g.destinations.length || !(g.domains.length + g.ports.length))) {
    return en ? 'Specify nodes, destinations and allowed entry domains or ports.' : '请填写节点、后端目的范围和允许的入口域名或端口。'
  }
  if (g.expires_at && new Date(g.expires_at) <= new Date()) return en ? 'Choose a future expiry.' : '到期时间必须晚于当前时间。'
  if (![g.requests_per_minute, g.max_diagnostics].every(n => Number.isInteger(n) && n > 0) || g.requests_per_minute > 6000 || g.max_diagnostics > 16) {
    return en ? 'Check request and diagnostic limits.' : '请核对请求和诊断上限。'
  }
  return ''
}

export function mcpTemplate(endpoint) {
  return `[mcp_servers.nre]
url = ${JSON.stringify(endpoint)}
bearer_token_env_var = "NRE_MCP_TOKEN"`
}

// Keep MCP independent of panel interceptors, sessions and cookies. A challenge
// proves routing only. Credentials are used solely for an explicit tool check.
export async function checkMcp(secret, signal) {
  const call = async (id, method, params, version) => {
    const headers = { 'Content-Type': 'application/json', Accept: 'application/json, text/event-stream' }
    if (secret) headers.Authorization = 'Bearer ' + secret
    if (version) headers['MCP-Protocol-Version'] = version
    const res = await fetch('/mcp', {
      method: 'POST', credentials: 'omit', redirect: 'error', cache: 'no-store', signal, headers,
      body: JSON.stringify({ jsonrpc: '2.0', id, method, params })
    })
    if (!secret && res.status === 401 && /^Bearer/i.test(res.headers.get('WWW-Authenticate') || '')) return { reachable: true }
    if (!res.ok || !secret) throw Object.assign(new Error(), { status: res.status })
    if (!id) return
    const data = await res.json()
    if (!data.result || data.id !== id) throw new Error()
    return data.result
  }
  const init = await call(1, 'initialize', { protocolVersion: '2025-11-25', capabilities: {}, clientInfo: { name: 'nre-panel', version: '1' } })
  if (!secret) return init
  await call(undefined, 'notifications/initialized', {}, init.protocolVersion)
  const result = await call(2, 'tools/list', {}, init.protocolVersion)
  return { version: init.protocolVersion, tools: result.tools.map(tool => tool.name) }
}
