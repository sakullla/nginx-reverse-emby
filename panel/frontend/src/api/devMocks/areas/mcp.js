const actions = ['read', 'logs', 'diagnose', 'preview', 'create', 'update', 'enable', 'disable', 'retry', 'cutover', 'restore']

const tools = [
  { name: 'alert_channels_list', action: 'read', write: false, network: false, description: 'Read configured alert channel summaries, redacted targets, cooldowns, event counts and recent delivery health without credentials. Permission: read. No network probes or configuration changes.' },
  { name: 'alerts_list', action: 'read', write: false, network: false, description: 'Read visible recent alert deliveries. Filter by status, event_type, service_id or query. Permission: read. No network probes or configuration changes.' },
  { name: 'certificates_list', action: 'read', write: false, network: false, description: 'Read visible certificate metadata, expiration and service bindings without certificate or key material. Permission: read. No network probes or configuration changes.' },
  { name: 'cutover_cancel', action: 'cutover', write: true, network: true, description: 'Cancel a parallel migration. Permission: cutover. Direct change, may contact agents.' },
  { name: 'cutover_complete', action: 'cutover', write: true, network: true, description: 'Retire the previous entry. Connections may end. Permission: cutover. Direct change, may contact agents.' },
  { name: 'diagnosis_get', action: 'diagnose', write: false, network: false, description: 'Read diagnostic status for this service. Permission: diagnose. No network probes or configuration changes.' },
  { name: 'nodes_list', action: 'read', write: false, network: false, description: 'Read visible nodes with status, version, capabilities and revision sync state. Permission: read. No network probes or configuration changes.' },
  { name: 'operation_get', action: 'read', write: false, network: false, description: 'Look up one of this client\'s writes by request_id or operation_id (including receipt_id). Permission: read. No network probes or configuration changes.' },
  { name: 'service_create', action: 'create', write: true, network: true, description: 'Publish web or port. Permission: create. Direct change, may contact agents.' },
  { name: 'service_diagnose', action: 'diagnose', write: false, network: true, description: 'Diagnose the configured service targets. Permission: diagnose. Dispatches a constrained probe. No configuration changes.' },
  { name: 'service_disable', action: 'disable', write: true, network: true, description: 'Stop publishing. Active connections may end. Permission: disable. Direct change, may contact agents.' },
  { name: 'service_enable', action: 'enable', write: true, network: true, description: 'Enable an existing service. Permission: enable. Direct change, may contact agents.' },
  { name: 'service_get', action: 'read', write: false, network: false, description: 'Read service version, nodes, certificate, traffic and health. Permission: read. No network probes or configuration changes.' },
  { name: 'service_history', action: 'read', write: false, network: false, description: 'Read safe change summaries. Permission: read. No network probes or configuration changes.' },
  { name: 'service_logs', action: 'logs', write: false, network: false, description: 'Read bounded, sanitized evidence. Times use RFC3339. Permission: logs. No network probes or configuration changes.' },
  { name: 'service_migrate', action: 'cutover', write: true, network: true, description: 'Move the entry using parallel or replace mode. Permission: cutover. Direct change, may contact agents.' },
  { name: 'service_preview', action: 'preview', write: false, network: false, description: 'Offline preview. Return plan_token to bind the write to this plan. Permission: preview. No network probes or configuration changes.' },
  { name: 'service_restore', action: 'restore', write: true, network: true, description: 'Apply an accessible historical configuration as a new change. Permission: restore. Direct change, may contact agents.' },
  { name: 'service_retry', action: 'retry', write: true, network: true, description: 'Retry applying the same configuration. Permission: retry. Direct change, may contact agents.' },
  { name: 'service_update', action: 'update', write: true, network: true, description: 'Update supplied fields only. Use service_migrate to move the entry. Permission: update. Direct change, may contact agents.' },
  { name: 'services_list', action: 'read', write: false, network: false, description: 'Search visible services. Disambiguate names by service_id. Permission: read. No network probes or configuration changes.' },
  { name: 'telegram_bot_test', action: 'diagnose', write: false, network: true, description: 'Run a read-only getMe connectivity probe for a managed Telegram bot without changing configuration or sending messages. Permission: diagnose. Dispatches a constrained probe. No configuration changes.' },
  { name: 'telegram_bots_list', action: 'read', write: false, network: false, description: 'Read managed Telegram bot status, mode, binding counts and alert references without credentials or chat details. Permission: read. No network probes or configuration changes.' }
]

let enabled = true

const now = Date.now()
const hoursAgo = (hours) => new Date(now - hours * 3600 * 1000).toISOString()
const daysFromNow = (days) => new Date(now + days * 24 * 3600 * 1000).toISOString()

const clients = [
  {
    id: 'cli_claude_ops',
    name: 'Claude Code Ops',
    issuer_id: 'admin',
    actions: ['read', 'logs', 'diagnose', 'preview', 'update', 'retry'],
    effective_actions: ['read', 'logs', 'diagnose', 'preview', 'update', 'retry'],
    service_ids: [1, 2],
    resource_groups: ['default'],
    agent_ids: ['local', 'edge-1'],
    domains: ['media.example.com', 'jf.example.com'],
    ports: [],
    destinations: ['127.0.0.1:8096', '192.168.10.24:8096'],
    requests_per_minute: 120,
    max_diagnostics: 4,
    created_at: hoursAgo(72),
    last_used_at: hoursAgo(0.4),
    expires_at: daysFromNow(14)
  },
  {
    id: 'cli_cursor_ro',
    name: 'Cursor Read-Only Observer',
    issuer_id: 'admin',
    actions: ['read'],
    effective_actions: ['read'],
    service_ids: [],
    resource_groups: ['default'],
    agent_ids: [],
    domains: [],
    ports: [],
    destinations: [],
    requests_per_minute: 60,
    max_diagnostics: 2,
    created_at: hoursAgo(120),
    last_used_at: hoursAgo(3),
    expires_at: daysFromNow(28)
  },
  {
    id: 'cli_legacy_codex',
    name: 'Codex Staging (Revoked)',
    issuer_id: 'admin',
    actions: ['read', 'diagnose'],
    effective_actions: [],
    service_ids: [1],
    resource_groups: ['default'],
    agent_ids: ['local'],
    domains: ['media.example.com'],
    ports: [],
    destinations: ['127.0.0.1:8096'],
    requests_per_minute: 60,
    max_diagnostics: 2,
    created_at: hoursAgo(360),
    last_used_at: hoursAgo(180),
    revoked_at: hoursAgo(96)
  }
]

const audit = [
  {
    id: 'aud_001',
    created_at: hoursAgo(0.4),
    actor_id: 'admin',
    client_id: 'cli_claude_ops',
    service_id: 1,
    tool: 'service_update',
    action: 'update',
    receipt_id: 'rcpt_9f2a1c04',
    operation_id: 'op_rev_1042',
    source_receipt_id: 'rcpt_plan_81c3',
    decision: 'allowed',
    status: 'accepted',
    fields: 'backends, strategy, timeouts',
    before: 'strategy=round_robin; backends=127.0.0.1:8096',
    after: 'strategy=adaptive; backends=127.0.0.1:8096,[2001:db8:1:2:3:4:5:6]:8096'
  },
  {
    id: 'aud_002',
    created_at: hoursAgo(0.6),
    actor_id: 'admin',
    client_id: 'cli_claude_ops',
    service_id: 1,
    tool: 'service_diagnose',
    action: 'diagnose',
    receipt_id: 'rcpt_8d10e4a1',
    operation_id: 'task_diag_204',
    decision: 'allowed',
    status: 'ok',
    fields: 'service_id=1'
  },
  {
    id: 'aud_003',
    created_at: hoursAgo(1.5),
    actor_id: 'admin',
    client_id: 'cli_cursor_ro',
    tool: 'alerts_list',
    action: 'read',
    decision: 'allowed',
    status: 'ok',
    fields: 'status=failed, page=1'
  },
  {
    id: 'aud_004',
    created_at: hoursAgo(2.2),
    actor_id: 'admin',
    client_id: 'cli_cursor_ro',
    tool: 'nodes_list',
    action: 'read',
    decision: 'allowed',
    status: 'ok',
    fields: 'page=1, page_size=20'
  },
  {
    id: 'aud_005',
    created_at: hoursAgo(3.1),
    actor_id: 'admin',
    client_id: 'cli_cursor_ro',
    tool: 'certificates_list',
    action: 'read',
    decision: 'allowed',
    status: 'ok',
    fields: 'page=1, page_size=20'
  },
  {
    id: 'aud_006',
    created_at: hoursAgo(8.5),
    actor_id: 'admin',
    client_id: 'cli_cursor_ro',
    service_id: 2,
    tool: 'service_disable',
    action: 'disable',
    decision: 'denied',
    status: 'permission_denied',
    fields: 'service_id=2'
  },
  {
    id: 'aud_007',
    created_at: hoursAgo(72),
    actor_id: 'admin',
    client_id: 'cli_claude_ops',
    tool: '',
    action: 'issue',
    decision: 'allowed',
    status: 'issued',
    fields: 'read,logs,diagnose,preview,update,retry'
  }
]

let nextClientSeq = clients.length + 1
let nextAuditSeq = audit.length + 1

export async function mcpAdmin(path, { method = 'GET', data, params = {} } = {}) {
  if (path === 'settings') {
    if (method === 'PUT') {
      enabled = Boolean(data?.enabled)
      audit.unshift({
        id: `aud_dev_${nextAuditSeq++}`,
        created_at: new Date().toISOString(),
        actor_id: 'admin',
        client_id: '',
        tool: '',
        action: 'settings',
        decision: 'allowed',
        status: enabled ? 'enabled' : 'disabled'
      })
    }
    return { enabled, endpoint: '/mcp', actions: [...actions], tools: tools.map((item) => ({ ...item })) }
  }
  if (path === 'audit') {
    const filtered = audit.filter((item) => Object.entries(params).every(([key, value]) => {
      if (value === '' || value === null || value === undefined || key.startsWith('page')) return true
      if (key === 'from') return item.created_at >= value
      if (key === 'to') return item.created_at <= value
      if (key === 'operation_id') {
        return [item.operation_id, item.receipt_id, item.source_receipt_id].some((v) => String(v || '') === String(value))
      }
      return String(item[key] ?? '') === String(value)
    }))
    const page = Math.max(1, Number(params.page) || 1)
    const pageSize = Math.min(100, Math.max(1, Number(params.page_size) || 20))
    const start = (page - 1) * pageSize
    return {
      items: filtered.slice(start, start + pageSize).map((item) => ({ ...item })),
      total: filtered.length,
      page,
      page_size: pageSize
    }
  }
  if (method === 'GET') {
    return { items: clients.map((item) => ({ ...item })) }
  }
  const [, id, action] = path.split('/')
  const client = id
    ? clients.find((item) => item.id === id)
    : {
      id: `cli_dev_${nextClientSeq++}`,
      issuer_id: 'admin',
      created_at: new Date().toISOString()
    }
  if (!client) {
    const err = new Error('not found')
    err.status = 404
    throw err
  }
  if (!id) clients.unshift(client)
  Object.assign(client, data || {})
  client.effective_actions = client.revoked_at ? [] : [...(client.actions || [])]
  if (action === 'revoke') {
    client.revoked_at = new Date().toISOString()
    client.effective_actions = []
  }
  const auditAction = action || (id ? 'restrict' : 'issue')
  audit.unshift({
    id: `aud_dev_${nextAuditSeq++}`,
    created_at: new Date().toISOString(),
    client_id: client.id,
    tool: '',
    action: auditAction,
    decision: 'allowed',
    status: auditAction === 'issue' ? 'issued' : 'completed',
    actor_id: 'admin',
    fields: client.actions?.join(',') || ''
  })
  return {
    client: { ...client },
    token: !id || action === 'rotate' ? `nre_mcp_dev_demo_${client.id}_${Date.now().toString(36)}` : undefined
  }
}
