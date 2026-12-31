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
    {
      id: 'official.emby-helper',
      name: 'Emby 助手',
      version: '1.4.2',
      sha256: 'e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855',
      description: '提供 Emby 媒体访问入口与常用回源优化能力。',
      blob_size: 4613734,
      runtime: { kind: 'rpc-service', abi: 'nre:http/v1', host_scope: 'agent' },
      compatibility: { host: '>=1.0.0', agent: '>=1.0.0' },
      capabilities: ['http.backend-provider'],
      artifacts: [{ os: 'linux', arch: 'amd64', sha256: '4a1b2c3d4e5f6a7b8c9d0e1f2a3b4c5d', size: 4613734 }],
      signature_key_id: 'official-release-2026'
    },
    {
      id: 'official.waf',
      name: '网站防火墙',
      version: '2.1.0',
      sha256: '9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08',
      description: '检查进入站点的 HTTP 请求，拦截常见注入、扫描与异常并发流量。',
      blob_size: 2411724,
      runtime: { kind: 'wasm-policy', abi: 'nre:policy/v1', host_scope: 'agent' },
      compatibility: { host: '>=1.0.0', agent: '>=1.0.0' },
      capabilities: ['http.request', 'http.waf'],
      artifacts: [{ os: 'any', arch: 'wasm32', sha256: '8c6976e5b5410415bde908bd4dee15dfb167a9c873fc4bb8a81f6f2ab448a918', size: 2411724 }],
      signature_key_id: 'official-release-2026'
    }
  ],
  community: [
    {
      id: 'community.ddns',
      name: '动态域名',
      version: '0.9.1',
      sha256: '6b86b273ff34fce19d6b804eff5a3f5747ada4eaa22f1d49c01e52ddb7875b4b',
      description: '公网地址变化时自动更新 DNS 记录。',
      blob_size: 1363148,
      runtime: { kind: 'rpc-service', abi: 'nre:control/v1', host_scope: 'control-plane' },
      compatibility: { host: '>=1.0.0' },
      capabilities: ['dns.manage'],
      artifacts: [{ os: 'linux', arch: 'amd64', sha256: 'd4735e3a265e16eee03f59718b9b5d03', size: 1363148 }],
      signature_key_id: 'community-release'
    }
  ]
}

const servicesFixture = [
  {
    id: 12,
    kind: 'web',
    name: 'Emby 主站',
    entry_agent_id: 'local',
    service_agent_id: 'local',
    enabled: true,
    status: 'active',
    entry: { frontend_url: 'https://media.example.com' }
  },
  {
    id: 18,
    kind: 'port',
    name: 'SSH 跳板',
    entry_agent_id: 'local',
    service_agent_id: 'local',
    enabled: true,
    status: 'active',
    entry: { protocol: 'tcp', listen_port: 2222 }
  }
]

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
    policy_services: [],
    published_entries: deployed ? [{
      service_id: 12,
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
  // The deploy dialog needs a group to deploy into; other pages keep their own answer.
  if (pathname === '/access/resource-groups' && method === 'GET' && new URL(request.frame().url()).pathname.startsWith('/plugins')) {
    return json(route, { resource_groups: [{ id: 'default', name: 'Default' }] })
  }
  if (pathname === '/plugins/package-detail') {
    const selection = request.postDataJSON() || {}
    const entry = Object.values(catalog).flat().find((item) => item.id === selection.plugin_id)
    return json(route, {
      package: {
        digest: entry?.sha256,
        version: entry?.version,
        manifest: {
          id: entry?.id,
          name: entry?.name,
          description: entry?.description,
          compatibility: entry?.compatibility,
          extension_points: entry?.capabilities
        },
        runtime: entry?.runtime,
        artifacts: entry?.artifacts,
        signature: { key_id: entry?.signature_key_id, algorithm: 'ed25519' },
        permissions: entry?.id === 'official.waf' ? ['http.inspect', 'http.respond'] : ['http.outbound', 'secret.use', 'dns.manage']
      }
    })
  }
  if (/^\/plugins\/[^/]+\/instances\/[^/]+\/logs$/.test(pathname) && method === 'GET') {
    const agentID = url.searchParams.get('agent_id')
    const logs = pluginFixtureLogs(url.searchParams.get('cursor') || '')
    return json(route, agentID ? { ...logs, entries: logs.entries.filter((entry) => entry.agent_id === agentID) } : logs)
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

// Pick a node inside the filter panel: the panel must stay open, and the chip
// and the request must follow the choice.
async function captureLogNodeFilter({ page, capture }) {
  await page.locator('[data-testid="filter-toolbar-trigger"]').click()
  await capture('plugin-detail-logs-filter')
  const request = page.waitForRequest((item) => /\/instances\/[^/]+\/logs\?.*agent_id=local/.test(item.url()), { timeout: 6000 })
  await page.locator('.plugin-log-viewer__filter .node-picker button').first().click()
  await page.getByRole('option', { name: /Local Agent|本机 Agent/ }).first().click()
  await request
  await page.locator('[data-testid="filter-toolbar-done"]').waitFor({ timeout: 2000 })
  await page.locator('[data-testid="filter-toolbar-done"]').click()
  await page.locator('[data-testid="filter-chip-agent"]').waitFor({ timeout: 4000 })
  await page.waitForFunction(() => document.querySelectorAll('.plugin-log-list > li').length === 2, null, { timeout: 4000 })
  await capture('plugin-detail-logs-filtered')
  await page.locator('[data-testid="filter-chip-agent"] button').click()
  await page.locator('[data-testid="filter-chip-agent"]').waitFor({ state: 'detached', timeout: 4000 })
}

export const steps = [
  {
    name: 'plugins',
    order: 700,
    async run({ page, L, json, capture, open, closeDialog, chooseListMore }) {
      await page.route('**/panel-api/services*', (route) => {
        if (route.request().method() === 'GET') {
          return json(route, { items: servicesFixture, total: servicesFixture.length, page: 1, page_size: 100 })
        }
        return route.fallback()
      })
      try {
        await open('/plugins', L('已安装插件', 'Installed Plugins'))
        await capture('plugins')
        await chooseListMore('view-card')
        await capture('plugins-cards')
        await chooseListMore('view-list')
        await open('/plugins/official.emby-helper', 'Emby 助手')
        await capture('plugin-detail')
        await page.locator('[data-test="plugin-details"] summary').click()
        await capture('plugin-detail-facts')
        await page.locator('[data-test="plugin-tab-nodes"]').click()
        await page.locator('[data-test="plugin-agent-status-panel"]').waitFor({ timeout: 4000 })
        await capture('plugin-detail-nodes')
        await page.locator('[data-test="plugin-agent-details-toggle"]').first().click()
        await capture('plugin-detail-nodes-expanded')
        await page.locator('[data-test="plugin-tab-logs"]').click()
        await page.locator('[data-test="plugin-logs-panel"]').waitFor({ timeout: 4000 })
        await page.locator('.plugin-log-list li').first().waitFor({ timeout: 4000 })
        await capture('plugin-detail-logs')
        await captureLogNodeFilter({ page, capture })
        await page.locator('[data-test="plugin-tab-audit"]').click()
        await page.locator('.plugin-operation-timeline li').first().waitFor({ timeout: 4000 })
        await capture('plugin-detail-audit')
        await page.locator('[data-test="plugin-tab-maintenance"]').click()
        await page.locator('[data-test="plugin-maintenance-panel"]').waitFor({ timeout: 4000 })
        await capture('plugin-detail-maintenance')
        await open('/plugins/official.waf', '网站防火墙')
        await page.locator('[data-test="plugin-task-primary"]').waitFor({ timeout: 4000 })
        await capture('plugin-detail-undeployed')
        await page.locator('[data-test="plugin-task-primary"]').click()
        await page.locator('[data-test="plugin-deploy-modal"]').waitFor({ timeout: 4000 })
        await capture('plugin-deploy')
        await page.locator('[data-test="plugin-modal-cancel"]').click()
        await page.locator('[data-test="plugin-deploy-modal"]').waitFor({ state: 'hidden', timeout: 4000 })
        await open('/plugins/marketplace', L('插件市场', 'Plugin Marketplace'))
        await capture('marketplace-list')
        await chooseListMore('view-card')
        await capture('marketplace')
        await page.locator('[data-test="marketplace-package-community.ddns"]').click()
        await capture('marketplace-inspect')
        await page.locator('[data-test="marketplace-inspect-permissions"]').click()
        await page.locator('.permission-review .permission-list').waitFor()
        await capture('marketplace-permissions')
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
        await page.locator('[data-test="marketplace-confirm-submit"]').waitFor({ state: 'visible', timeout: 4000 })
        await capture('marketplace-operation-complete')
        await closeDialog()
        await page.unroute('**/panel-api/plugins')
        await page.unroute('**/panel-api/plugins/install')
        await page.unroute('**/panel-api/plugins/community.ddns')
        await page.unroute('**/panel-api/plugins/community.ddns/operations')
        await open('/plugins/marketplace/official.waf?source=official', '网站防火墙')
        await capture('marketplace-detail')
        await page.locator('[data-test="marketplace-detail-inspect-permissions"]').click()
        await page.locator('.permission-review .permission-list').waitFor()
        await page.locator('details.marketplace-technical summary').click()
        await capture('marketplace-technical')
        await open('/plugins/repositories', L('插件仓库', 'Plugin Repositories'))
        await capture('repositories')
        await page.locator('[data-test="repositories-add-source"]').click()
        await page.locator('[data-test="repository-source-form"]').waitFor()
        await capture('repositories-add')
        await closeDialog()
      } finally {
        await page.unroute('**/panel-api/services*')
        await page.unroute('**/panel-api/plugins').catch(() => {})
        await page.unroute('**/panel-api/plugins/install').catch(() => {})
        await page.unroute('**/panel-api/plugins/community.ddns').catch(() => {})
        await page.unroute('**/panel-api/plugins/community.ddns/operations').catch(() => {})
      }
    }
  }
]
