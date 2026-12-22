const actions = ['read', 'logs', 'diagnose', 'preview', 'create', 'update', 'enable', 'disable', 'retry', 'cutover', 'restore']
let enabled = false
const clients = []
const audit = []

export async function mcpAdmin(path, { method = 'GET', data, params = {} } = {}) {
  if (path === 'settings') {
    if (method === 'PUT') enabled = data.enabled
    return { enabled, endpoint: '/mcp', actions }
  }
  if (path === 'audit') {
    const items = audit.filter(item => Object.entries(params).every(([key, value]) => {
      if (!value || key.startsWith('page')) return true
      if (key === 'from') return item.created_at >= value
      if (key === 'to') return item.created_at <= value
      return String(item[key]) === String(value)
    }))
    return { items, total: items.length }
  }
  if (method === 'GET') return { items: [...clients] }
  const [, id, action] = path.split('/')
  const client = id ? clients.find(item => item.id === id) : { id: 'cli_' + (clients.length + 1), issuer_id: 'dev', created_at: new Date().toISOString() }
  if (!id) clients.push(client)
  Object.assign(client, data || {})
  client.effective_actions = client.actions
  if (action === 'revoke') client.revoked_at = new Date().toISOString()
  audit.unshift({ created_at: new Date().toISOString(), client_id: client.id, action: action || (id ? 'restrict' : 'issue'), status: 'saved', actor_id: 'dev' })
  return { client, token: !id || action === 'rotate' ? 'demo-only' : undefined }
}
