import { ACTION_KEYS as actions, OPS_ACTIONS, MODERN_VERSION, LEGACY_VERSIONS } from '../../../components/mcp/catalog'

function operation(name, action = 'read', network = false, write = false) {
  return { name, action, network, write, description: '' }
}

function tool(name, operations = []) {
  return {
    name,
    actions: operations.length ? [...new Set(operations.map(op => op.action))] : ['read'],
    description: '',
    network: operations.some(op => op.network),
    write: operations.some(op => op.write),
    operations
  }
}

const changes = [
  ['service_create', 'create'],
  ['service_update', 'update'],
  ['service_enable', 'enable'],
  ['service_disable', 'disable'],
  ['service_delete', 'delete'],
  ['service_retry', 'retry'],
  ['service_migrate', 'cutover'],
  ['cutover_complete', 'cutover'],
  ['cutover_cancel', 'cutover'],
  ['service_restore', 'restore'],
  ['node_retry', 'node_retry'],
  ['certificate_create', 'certificate_create'],
  ['certificate_update', 'certificate_update'],
  ['certificate_renew', 'certificate_renew'],
  ['alert_channel_test', 'alert_send'],
  ['alert_delivery_retry', 'alert_send'],
  ['alert_mute_set', 'alert_mute'],
  ['alert_mute_clear', 'alert_mute'],
  ['telegram_bot_sync', 'telegram_sync']
]

export const tools = [
  tool('ops_overview'),
  tool('services', [operation('list'), operation('get'), operation('history'), operation('logs', 'logs')]),
  tool('infrastructure', ['nodes', 'node', 'certificates', 'certificate'].map(name => operation(name))),
  tool('notifications', ['alerts', 'channels', 'mute', 'bots'].map(name => operation(name))),
  tool('diagnose', [
    operation('service', 'diagnose', true),
    operation('result', 'diagnose'),
    operation('telegram', 'diagnose', true)
  ]),
  tool('preview', changes.map(([name, action]) => operation(name, action === 'delete' || OPS_ACTIONS.includes(action) ? action : 'preview'))),
  tool('apply', changes.map(([name, action]) => operation(name, action, true, true))),
  tool('operation_get')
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
    resource_scope: 'selected',
    agent_ids: ['local', 'edge-1'],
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
    resource_scope: 'all',
    agent_ids: [],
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
    resource_scope: 'selected',
    agent_ids: ['local'],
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
    return {
      enabled,
      endpoint: '/mcp',
      actions: [...actions],
      tools: structuredClone(tools),
      protocol_versions: [MODERN_VERSION, ...LEGACY_VERSIONS]
    }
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
