// Capture scenario: installed plugins, plugin detail, marketplace and repositories.

const plugins = [
  {
    plugin_id: 'official.emby-helper',
    name: 'Emby 助手',
    version: '1.4.2',
    current_lifecycle: 'active',
    runtime_kind: 'rpc-service',
    active_source_kind: 'official',
    active_source_risk_label: '低'
  },
  {
    plugin_id: 'official.waf',
    name: '网站防火墙',
    version: '2.1.0',
    current_lifecycle: 'installed',
    runtime_kind: 'wasm-policy',
    active_source_kind: 'official',
    active_source_risk_label: '低'
  }
]

const sources = [
  {
    id: 'official',
    name: '官方市场',
    kind: 'official',
    purpose: 'market',
    risk_label: 'official',
    url: 'https://example.com/official/market.git',
    ref_kind: 'tag',
    ref_name: 'v1.4.2',
    last_result: 'succeeded',
    last_error: '',
    last_completed_at: '2026-10-01T08:00:00Z'
  },
  {
    id: 'community',
    name: '社区仓库',
    kind: 'custom',
    purpose: 'plugin',
    risk_label: 'community',
    url: 'https://example.com/community/plugins.git',
    ref_kind: 'branch',
    ref_name: 'main',
    last_result: 'succeeded',
    last_error: '',
    last_completed_at: '2026-09-28T03:12:00Z'
  }
]

const catalog = {
  official: [
    { id: 'official.emby-helper', name: 'Emby 助手', version: '1.4.2', sha256: 'preview-emby-helper', description: '媒体访问入口' },
    { id: 'official.waf', name: '网站防火墙', version: '2.1.0', sha256: 'preview-waf', description: '入口请求检查' }
  ],
  community: [
    { id: 'community.ddns', name: '动态域名', version: '0.9.1', sha256: 'preview-ddns', description: '公网地址自动更新' }
  ]
}

export function pluginDetail(id) {
  const summary = plugins.find((item) => item.plugin_id === id) ?? {
    plugin_id: id,
    name: id,
    version: '1.0.0',
    current_lifecycle: 'installed'
  }
  const deployed = summary.plugin_id === 'official.emby-helper'
  return {
    plugin: {
      ...summary,
      active_source_id: summary.active_source_kind === 'official' ? 'official' : 'community',
      ...(deployed ? {
        rollback_package_digest: 'sha256:rollback-emby-helper',
        rollback_permissions: ['http.outbound', 'secret.use']
      } : {})
    },
    ...(deployed ? {
      available_update: {
        version: '1.5.0',
        source_id: 'official',
        source_kind: 'official'
      }
    } : {}),
    package: {
      version: summary.version,
      manifest: {
        name: summary.name,
        description: deployed ? '把 Emby 发布到选定节点。' : '检查进入站点的请求。',
        http_backend_providers: deployed ? [{ id: 'default', display_name: '默认' }] : []
      }
    },
    instances: deployed ? [{ id: 'inst-emby', resource_group_id: 'default', targets: ['local'], config_version: 4, current_state: 'active' }] : [],
    agent_statuses: deployed ? [{
      instance_id: 'inst-emby',
      agent_id: 'local',
      target_scope: 'active',
      runtime_state: 'active',
      generation_id: 'gen-emby-4',
      current_revision: 4,
      desired_revision: 4,
      operation_kind: 'configure',
      operation_status: 'succeeded',
      reported_at: '2026-10-01T08:00:00Z',
      runtime_budget: { memory_bytes: 134217728, timeout_ms: 5000 },
      runtime_details: { crash_count: 0, restart_count: 1 }
    }] : [],
    published_entries: deployed ? [{
      rule_id: 12,
      agent_id: 'local',
      instance_id: 'inst-emby',
      frontend_url: 'https://media.example.com',
      enabled: true,
      accessible: true
    }] : []
  }
}

function pluginFixtureLogs(cursor) {
  if (cursor === 'cursor-older-1') {
    return {
      entries: [
        {
          id: 98,
          agent_id: 'control-plane',
          level: 'info',
          message: 'plugin instance inst-emby bootstrapped',
          created_at: '2026-10-01T07:50:00Z'
        }
      ],
      next_cursor: ''
    }
  }
  return {
    entries: [
      {
        id: 101,
        agent_id: 'local',
        level: 'info',
        message: 'emby helper proxy ready on https://media.example.com',
        created_at: '2026-10-01T08:00:12Z'
      },
      {
        id: 100,
        agent_id: 'local',
        level: 'warning',
        message: 'upstream latency above 250ms, keeping warm pool',
        created_at: '2026-10-01T07:58:40Z'
      },
      {
        id: 99,
        agent_id: 'control-plane',
        level: 'info',
        message: 'revision 4 synced to target local',
        created_at: '2026-10-01T07:55:00Z'
      }
    ],
    next_cursor: 'cursor-older-1'
  }
}

const pluginFixtureOperations = [
  {
    id: 'op-emby-configure',
    kind: 'configure',
    status: 'succeeded',
    actor_id: 'admin',
    target_revision: 4,
    created_at: '2026-10-01T07:55:00Z',
    completed_at: '2026-10-01T07:55:08Z',
    agent_results: {
      local: { state: 'succeeded' }
    }
  },
  {
    id: 'op-emby-upgrade-prev',
    kind: 'upgrade',
    status: 'failed',
    actor_id: 'admin',
    target_revision: 3,
    error: 'upstream checksum mismatch, kept active version',
    created_at: '2026-09-29T12:10:00Z',
    completed_at: '2026-09-29T12:10:19Z',
    agent_results: {
      local: { state: 'failed' }
    }
  }
]

export function handleApi({ route, request, url, pathname, method, json }) {
  if (pathname === '/plugins' && method === 'GET') return json(route, { plugins })
  if (pathname === '/plugins/package-detail') {
    const selection = request.postDataJSON() || {}
    const entry = Object.values(catalog).flat().find((item) => item.id === selection.plugin_id)
    return json(route, {
      package: {
        digest: entry?.sha256,
        version: entry?.version,
        manifest: { id: entry?.id, name: entry?.name },
        permissions: ['http.outbound', 'secret.use', 'dns.manage']
      }
    })
  }
  if (/^\/plugins\/[^/]+\/instances\/[^/]+\/logs$/.test(pathname) && method === 'GET') {
    return json(route, pluginFixtureLogs(url.searchParams.get('cursor') || ''))
  }
  if (/^\/plugins\/[^/]+\/operations$/.test(pathname)) return json(route, { operations: pluginFixtureOperations })
  const pluginMatch = pathname.match(/^\/plugins\/([^/]+)$/)
  if (pluginMatch && method === 'GET') return json(route, pluginDetail(decodeURIComponent(pluginMatch[1])))
  if (pathname === '/marketplace/sources' && method === 'GET') return json(route, { sources })
  const entriesMatch = pathname.match(/^\/marketplace\/sources\/([^/]+)\/entries$/)
  if (entriesMatch) {
    const id = decodeURIComponent(entriesMatch[1])
    return json(route, { entries: catalog[id] ?? [], direct_plugin: null })
  }
  return undefined
}

export const steps = [
  {
    name: 'plugins',
    order: 700,
    async run({ page, L, json, capture, open, closeDialog }) {
      await open('/plugins', L('已安装插件', 'Installed Plugins'))
      await capture('plugins')
      await open('/plugins/official.emby-helper', 'Emby 助手')
      await capture('plugin-detail')
      await page.locator('[data-test="plugin-tab-nodes"]').click()
      await page.locator('[data-test="plugin-agent-status-panel"]').waitFor({ timeout: 4000 })
      await capture('plugin-detail-nodes')
      await page.locator('[data-test="plugin-tab-logs"]').click()
      await page.locator('[data-test="plugin-logs-panel"]').waitFor({ timeout: 4000 })
      await page.locator('.plugin-log-list li').first().waitFor({ timeout: 4000 })
      await capture('plugin-detail-logs')
      await page.locator('[data-test="plugin-tab-maintenance"]').click()
      await page.locator('[data-test="plugin-maintenance-panel"]').waitFor({ timeout: 4000 })
      await capture('plugin-detail-maintenance')
      await open('/plugins/marketplace', L('插件市场', 'Plugin Marketplace'))
      await capture('marketplace')
      await page.getByRole('button', { name: L('列表视图', 'List View') }).click()
      await capture('marketplace-list')
      await page.getByRole('button', { name: L('卡片视图', 'Card View') }).click()
      await page.locator('[data-test="marketplace-package-community.ddns"]').click()
      await capture('marketplace-inspect')
      await page.locator('[data-test="marketplace-inspect-action"]').click()
      await page.locator('[data-test="marketplace-confirm-submit"]').waitFor()
      await capture('marketplace-install')
      let pendingInstall = false
      let installedDDNS = false
      const ddns = { plugin_id: 'community.ddns', name: '动态域名', active_version: '0.9.1' }
      await page.route('**/panel-api/plugins', (route) => json(route, {
        plugins: [...plugins, ...(pendingInstall ? [{ ...ddns, pending_operation_id: 'op-configure', pending_kind: 'configure' }] : installedDDNS ? [ddns] : [])]
      }))
      await page.route('**/panel-api/plugins/install', (route) => json(route, { message: '暂时连不上服务，请稍后重试。' }, 503))
      await page.locator('[data-test="marketplace-confirm-submit"]').click()
      await page.locator('[data-test="marketplace-action-error"]').waitFor()
      await capture('marketplace-install-error')
      await page.unroute('**/panel-api/plugins/install')
      await page.route('**/panel-api/plugins/install', (route) => {
        pendingInstall = true
        return json(route, { message: 'plugin state conflict', details: 'another plugin operation is already pending' }, 409)
      })
      await page.locator('[data-test="marketplace-confirm-submit"]').click()
      await page.locator('[data-test="marketplace-pending-status"]').waitFor()
      await capture('marketplace-pending')
      await page.route('**/panel-api/plugins/community.ddns', (route) => {
        const detail = pluginDetail(ddns.plugin_id)
        detail.plugin = { ...detail.plugin, ...ddns, pending_operation_id: 'op-configure', pending_kind: 'configure' }
        detail.package.manifest.name = ddns.name
        return json(route, detail)
      })
      await page.route('**/panel-api/plugins/community.ddns/operations', (route) => json(route, {
        operations: [{ id: 'op-configure', kind: 'configure', status: 'running', created_at: '2026-10-01T08:00:00Z', agent_results: { local: { state: 'running' } } }]
      }))
      await page.locator('[data-test="marketplace-pending-detail"]').click()
      await page.locator('[data-test="plugin-pending-progress"]').waitFor()
      await capture('plugin-operation-progress')
      await open('/plugins/marketplace', L('插件市场', 'Plugin Marketplace'))
      await page.locator('[data-test="marketplace-card-action-community.ddns"]').click()
      await page.locator('[data-test="marketplace-pending-status"]').waitFor()
      pendingInstall = false
      installedDDNS = true
      await page.locator('[data-test="marketplace-pending-refresh"]').click()
      await page.locator('[data-test="marketplace-pending-status"]').waitFor({ state: 'hidden' })
      await capture('marketplace-operation-complete')
      await closeDialog()
      await page.unroute('**/panel-api/plugins')
      await page.unroute('**/panel-api/plugins/install')
      await page.unroute('**/panel-api/plugins/community.ddns')
      await page.unroute('**/panel-api/plugins/community.ddns/operations')
      await open('/plugins/marketplace/official.waf?source=official', '网站防火墙')
      await capture('marketplace-detail')
      await open('/plugins/repositories', L('插件仓库', 'Plugin Repositories'))
      await capture('repositories')
    }
  }
]
