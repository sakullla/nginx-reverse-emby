// Synthetic /panel-api fixtures. Shell-level endpoints live here; each
// scenario module may export `createFixtureState()` and `handleApi(ctx)` for
// its own domain so tasks only touch their own scenario file.
import { L } from './config.mjs'

export function json(route, body, status = 200) {
  return route.fulfill({
    status,
    contentType: 'application/json',
    body: JSON.stringify(body)
  })
}

export const fixtureAgents = [
  {
    id: 'local',
    name: '本机 Agent',
    status: 'online',
    desired_revision: 4,
    current_revision: 4,
    last_apply_status: 'success',
    services_count: { web: 2, port: 1 },
    config_blocked: ''
  },
  {
    id: 'edge-hk',
    name: '香港边缘节点',
    status: 'online',
    desired_revision: 4,
    current_revision: 3,
    last_apply_status: 'failed',
    services_count: { web: 1, port: 0 },
    // Lacks service_snapshot_v2: receives no new configuration until upgraded.
    config_blocked: 'needs_upgrade'
  }
]

function handleCore({ route, request, pathname }) {
  if (pathname === '/agents/monitor-stream') {
    return route.fulfill({
      status: 200,
      contentType: 'application/x-ndjson',
      body: `${JSON.stringify({ type: 'snapshot', payload: { agents: [] } })}\n`
    })
  }
  if (pathname === '/auth/me') {
    return json(route, {
      actor: {
        username: 'admin',
        display_name: L('管理员', 'Admin'),
        permissions: ['*'],
        visible_resource_groups: ['default'],
        bootstrap: false
      }
    })
  }
  if (pathname === '/auth/verify') return json(route, { ok: true })
  if (pathname === '/auth/logout' || pathname === '/auth/login') return json(route, { ok: true })
  if (pathname === '/plugin-ui-routes') return json(route, { routes: [] })
  if (pathname === '/plugin-resource-groups') {
    return json(route, { groups: [{ id: 'default', name: L('默认组', 'Default'), description: '' }] })
  }
  if (pathname === '/agents' && request.method() === 'GET') return json(route, { agents: fixtureAgents })
  if (pathname === '/revision-events') return json(route, { events: [], next_cursor: 0 })
  if (pathname.startsWith('/operations/')) {
    return json(route, { operation_id: 'op-1', apply_status: 'applied', completed_at: '2026-10-01T08:00:00Z', agents: [] })
  }
  return undefined
}

export function createFixtureState(scenarioModules) {
  const state = {}
  for (const module of scenarioModules) {
    if (typeof module.createFixtureState === 'function') state[module.name] = module.createFixtureState()
  }
  return state
}

export async function fulfillPanelApi(route, state, scenarioModules) {
  const request = route.request()
  const url = new URL(request.url())
  const pathname = url.pathname.replace(/^\/panel-api/, '') || '/'
  const ctx = { route, request, url, pathname, method: request.method(), json, L }
  const core = handleCore(ctx)
  if (core) return core
  for (const module of scenarioModules) {
    if (typeof module.handleApi !== 'function') continue
    const handled = module.handleApi({ ...ctx, state: state[module.name] })
    if (handled) return handled
  }
  if (request.method() === 'GET') return json(route, {})
  return json(route, { ok: true })
}
