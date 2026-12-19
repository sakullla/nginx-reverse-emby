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

const OFFICIAL_CAPABILITY_ORDER = ['waf', 'ip-policy', 'rate-limit', 'cloudflare-dns']

function buildPluginCapabilityCatalog(L) {
  return {
    waf: {
      plugin_id: 'waf',
      display_name: L('Web 防火墙 (WAF)', 'Web Firewall (WAF)'),
      description: L(
        '为网站服务提供托管安全规则、观察/拦截模式与误报放行。',
        'Managed HTTP security rules, observe/block mode, and false-positive allowlists.'
      ),
      state: 'enabled',
      installed: true,
      enabled: true,
      active_version: '1.2.0',
      detail_route: '/plugins/waf',
      marketplace_route: '/plugins/marketplace/waf',
      marketplace_available: true,
      marketplace_installable: false,
      extension_points: ['http.request', 'ui.route'],
      policies: [
        {
          policy_id: 'policy:official.waf:default',
          label: L('默认防护策略', 'Default Protection'),
          kind: 'http.request'
        },
        {
          policy_id: 'policy:official.waf:strict',
          label: L('严格拦截策略', 'Strict Protection'),
          kind: 'http.request'
        }
      ]
    },
    'ip-policy': {
      plugin_id: 'ip-policy',
      display_name: L('IP 访问策略', 'IP Policy'),
      description: L(
        '使用 CIDR 网段、GeoIP 地区与可信来源控制网站与端口访问。',
        'Control HTTP and L4 access using CIDR ranges, GeoIP regions, and trusted sources.'
      ),
      state: 'enabled',
      installed: true,
      enabled: true,
      active_version: '1.1.0',
      detail_route: '/plugins/ip-policy',
      marketplace_route: '/plugins/marketplace/ip-policy',
      marketplace_available: true,
      marketplace_installable: false,
      extension_points: ['http.request', 'l4.accept', 'ui.route'],
      policies: [
        {
          policy_id: 'policy:official.ip-policy:allow-lan',
          label: L('仅放行内网与可信 IP', 'Allow LAN & Trusted IPs'),
          kind: 'http.request'
        },
        {
          policy_id: 'policy:official.ip-policy:l4-lan-only',
          label: L('仅限内网接入 (L4)', 'LAN Only (L4)'),
          kind: 'l4.accept'
        }
      ]
    },
    'rate-limit': {
      plugin_id: 'rate-limit',
      display_name: L('速率限制', 'Rate Limit'),
      description: L(
        '限制网站请求速率与新建端口连接速率，抵御突发与滥用。',
        'Limit HTTP request rates and new L4 connections to absorb traffic spikes.'
      ),
      state: 'not_installed',
      installed: false,
      enabled: false,
      detail_route: '/plugins/rate-limit',
      marketplace_route: '/plugins/marketplace/rate-limit',
      marketplace_available: true,
      marketplace_installable: true,
      install_candidate: {
        source_id: 'official',
        source_kind: 'official',
        plugin_id: 'rate-limit',
        version: '1.0.0',
        digest: 'sha256:capture-rate-limit-v1'
      },
      extension_points: ['http.request', 'l4.accept'],
      policies: []
    },
    'cloudflare-dns': {
      plugin_id: 'cloudflare-dns',
      display_name: L('多 DNS 凭证中心', 'Multi-DNS Credential Hub'),
      description: L(
        '统一管理 Cloudflare、阿里云、DNSPod 等 DNS-01 证书签发凭证。',
        'Manage DNS-01 provider credentials for automatic HTTPS certificates.'
      ),
      state: 'enabled',
      installed: true,
      enabled: true,
      active_version: '1.0.0',
      detail_route: '/plugins/cloudflare-dns',
      marketplace_route: '/plugins/marketplace/cloudflare-dns',
      marketplace_available: true,
      marketplace_installable: false,
      extension_points: ['dns.provider', 'ui.route'],
      providers: ['cloudflare', 'alidns', 'dnspod'],
      policies: []
    }
  }
}

function buildHttpBackendProviders(agentId, L) {
  if (agentId !== 'local') return []
  return [
    {
      kind: 'plugin_provider',
      instance_id: 'accelerator-sources',
      plugin_id: 'accelerator-sources',
      provider_id: 'default',
      display_name: L('加速源 (默认)', 'Accelerator Sources (Default)'),
      agent_id: 'local',
      ready_generation: 'capture-generation',
      state: 'active'
    },
    {
      kind: 'published_port',
      instance_id: 'local-port-offer',
      plugin_id: 'published-port-helper',
      display_name: L('本机发布端口 (8096)', 'Local Published Port (8096)'),
      agent_id: 'local',
      state: 'active',
      resource_id: 'res-emby-8096',
      port: 8096
    }
  ]
}

function handleCore({ route, request, url, pathname }) {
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
  if (pathname === '/plugins/capabilities/status' && request.method() === 'GET') {
    const catalog = buildPluginCapabilityCatalog(L)
    const rawIds = String(url.searchParams.get('ids') || '')
      .split(',')
      .map((id) => id.trim())
      .filter(Boolean)
    const requested = rawIds.length > 0 ? rawIds : OFFICIAL_CAPABILITY_ORDER
    const ext = String(url.searchParams.get('extension_point') || '').trim()
    const capabilities = []
    const seen = new Set()
    for (const id of requested) {
      if (seen.has(id) || !catalog[id]) continue
      seen.add(id)
      const entry = catalog[id]
      const policies = ext
        ? (entry.policies || []).filter((policy) => !policy.kind || policy.kind === ext)
        : (entry.policies || [])
      capabilities.push({ ...entry, policies })
    }
    return json(route, { capabilities, marketplace_available: true })
  }
  const providersMatch = pathname.match(/^\/agents\/([^/]+)\/http-backend-providers$/)
  if (providersMatch && request.method() === 'GET') {
    const agentId = decodeURIComponent(providersMatch[1])
    return json(route, { providers: buildHttpBackendProviders(agentId, L) })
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
