// Capture scenario: initial setup wizard, sign-in, and settings tabs.
import { baseURL, captureLocale } from '../config.mjs'

const sampleMigrationRecord = {
  version: 1,
  migrated_at: '2026-12-17T06:30:00Z',
  backups: {
    archive: '/data/backups/pre-service-center-20261217.tar.gz',
    database: '/data/backups/pre-service-center-20261217.db'
  },
  traffic_scopes_rewritten: 42,
  traffic_scopes_merged: 3,
  report: {
    version: 1,
    http_rules: 3,
    l4_rules: 2,
    access_services: 1,
    services: 4,
    web_services: 2,
    port_services: 2,
    converted: [
      {
        service_id: 11,
        kind: 'web',
        name: 'Emby Media',
        entry_agent_id: 'edge-hk',
        source_kind: 'http_rule',
        source_agent_id: 'edge-hk',
        source_id: 11,
        access_service_id: 'as-1',
        path_mode: 'relay'
      },
      {
        service_id: 12,
        kind: 'port',
        name: 'Minecraft',
        entry_agent_id: 'local',
        source_kind: 'l4_rule',
        source_agent_id: 'local',
        source_id: 12,
        path_mode: 'direct'
      }
    ],
    merged: [
      {
        access_service_id: 'as-1',
        name: 'Emby Media',
        service_id: 11,
        rule_ids: [11, 13],
        cutover: false,
        managed_listener_id: 7
      }
    ],
    managed_listeners: [{ listener_id: 7, service_id: 11 }],
    reassigned: [],
    unmapped: [
      {
        service_id: 12,
        source: 'l4_rule:local:12',
        field: 'proxy_egress_mode',
        value: '"socks"',
        reason: 'kept in options.legacy_unmapped'
      }
    ],
    skipped: [],
    warnings: []
  }
}

function createTelegramFixtureBots() {
  return [
    {
      id: 'tg-ops-main',
      name: 'Ops Primary Bot',
      bot_username: 'nre_ops_bot',
      bot_display_name: 'NRE Ops Bot',
      enabled: true,
      mode: 'polling',
      has_bot_token: true,
      has_webhook_secret: false,
      has_proxy_url: false,
      api_base_url: 'https://api.telegram.org',
      unauthorized_reply: false,
      binding_count: 2,
      pending_pairings: 1,
      alert_channel_count: 1,
      runtime: {
        state: 'running',
        last_activity_at: '2026-12-23T09:12:00Z'
      }
    },
    {
      id: 'tg-webhook-edge',
      name: 'Edge Webhook Bot',
      bot_username: 'nre_edge_webhook_bot',
      bot_display_name: 'NRE Edge Alert',
      enabled: true,
      mode: 'webhook',
      has_bot_token: true,
      has_webhook_secret: true,
      has_proxy_url: true,
      proxy_summary: 'socks5://10.0.0.2:1080',
      api_base_url: 'https://api.telegram.org',
      webhook_base_url: 'https://panel.example.com',
      unauthorized_reply: true,
      binding_count: 1,
      pending_pairings: 0,
      alert_channel_count: 0,
      runtime: {
        state: 'webhook_ready',
        webhook_url: 'https://panel.example.com/panel-api/telegram/webhook/tg-webhook-edge',
        last_activity_at: '2026-12-23T08:40:00Z'
      }
    }
  ]
}

function createTelegramFixtureBindings() {
  return {
    'tg-ops-main': [
      {
        id: 'bind-1',
        version: 'fixture-ops-group',
        bot_id: 'tg-ops-main',
        chat_id: '-1001928374650',
        chat_type: 'supergroup',
        chat_title: 'SRE On-Call Group',
        role: 'operator',
        allowed_user_ids: ['100200300'],
        enabled: true
      },
      {
        id: 'bind-2',
        version: 'fixture-ops-private',
        bot_id: 'tg-ops-main',
        chat_id: '551029384',
        chat_type: 'private',
        chat_title: '@alice_ops',
        role: 'readonly',
        allowed_user_ids: [],
        enabled: true
      }
    ],
    'tg-webhook-edge': [
      {
        id: 'bind-3',
        version: 'fixture-edge',
        bot_id: 'tg-webhook-edge',
        chat_id: '882910334',
        chat_type: 'private',
        chat_title: '@edge_watch',
        role: 'readonly',
        allowed_user_ids: [],
        enabled: true
      }
    ]
  }
}

function createTelegramFixturePairings() {
  return {
    'tg-ops-main': [
      {
        code: 'NRE-7429',
        bind_command: '/bind NRE-7429',
        status: 'pending',
        expires_at: '2030-01-01T10:10:00Z'
      },
      {
        code: 'NRE-5810',
        status: 'claimed',
        claimed_chat_id: '-1002049581122',
        claimed_chat_type: 'supergroup',
        claimed_chat_title: 'Homelab Media Ops',
        claimed_user_id: '7741209',
        claimed_username: 'bob_homelab',
        expires_at: '2030-01-01T10:05:00Z'
      }
    ],
    'tg-webhook-edge': []
  }
}

function createTelegramFixtureAudit() {
  return [
    {
      id: 'tgaud-1',
      action: 'telegram.bot.command',
      result: 'allowed',
      target_id: 'tg-ops-main',
      actor_id: 'tg:100200300',
      created_at: '2026-12-23T09:12:00Z',
      metadata: { command: '/status', chat_id: '-1001928374650' }
    },
    {
      id: 'tgaud-2',
      action: 'telegram.bot.confirm_executed',
      result: 'allowed',
      target_id: 'tg-ops-main',
      actor_id: 'tg:100200300',
      created_at: '2026-12-23T09:05:00Z',
      metadata: { op: 'mcp.revoke', client_id: 'cli_legacy_codex' }
    },
    {
      id: 'tgaud-3',
      action: 'telegram.bot.pairing_claimed',
      result: 'allowed',
      target_id: 'tg-ops-main',
      actor_id: 'tg:7741209',
      created_at: '2026-12-23T08:50:00Z',
      metadata: { code: 'NRE-5810', chat_title: 'Homelab Media Ops' }
    },
    {
      id: 'tgaud-4',
      action: 'telegram.bot.unauthorized',
      result: 'denied',
      error_class: 'not_whitelisted',
      target_id: 'tg-webhook-edge',
      actor_id: 'tg:999111222',
      created_at: '2026-12-23T08:15:00Z',
      metadata: { command: '/services' }
    }
  ]
}

function buildTelegramOverview(bots) {
  return {
    total_bots: bots.length,
    running_bots: bots.filter((b) => b.enabled && ['running', 'webhook_ready'].includes(b.runtime?.state)).length,
    error_bots: bots.filter((b) => b.runtime?.state === 'error').length,
    total_bindings: bots.reduce((sum, b) => sum + (Number(b.binding_count) || 0), 0),
    pending_pairings: bots.reduce((sum, b) => sum + (Number(b.pending_pairings) || 0), 0)
  }
}

export function createFixtureState() {
  return {
    setupRequired: false,
    telegramEmpty: false,
    telegramBots: createTelegramFixtureBots(),
    telegramBindings: createTelegramFixtureBindings(),
    telegramPairings: createTelegramFixturePairings(),
    telegramAudit: createTelegramFixtureAudit()
  }
}

export function handleApi({ route, request, url, pathname, method, json, state }) {
  if (pathname === '/telegram/bots' && method === 'GET') {
    const bots = state?.telegramEmpty ? [] : (state?.telegramBots || [])
    return json(route, { ok: true, bots, overview: buildTelegramOverview(bots) })
  }
  if (pathname === '/telegram/bots/verify' && method === 'POST') {
    return json(route, {
      ok: true,
      result: {
        ok: true,
        bot_user_id: 718293045,
        bot_username: 'nre_verified_bot',
        bot_display_name: 'NRE Verified Bot',
        latency_ms: 118
      }
    })
  }
  if (pathname === '/telegram/bots' && method === 'POST') {
    const payload = request.postDataJSON() || {}
    const created = {
      id: `tg-bot-${(state?.telegramBots?.length || 0) + 1}`,
      name: payload.name || 'New Telegram Bot',
      bot_username: 'nre_new_bot',
      bot_display_name: payload.name || 'New Telegram Bot',
      enabled: payload.enabled !== false,
      mode: payload.mode || 'polling',
      has_bot_token: true,
      has_webhook_secret: payload.mode === 'webhook',
      has_proxy_url: Boolean(payload.secrets?.proxy_url),
      api_base_url: payload.api_base_url || 'https://api.telegram.org',
      webhook_base_url: payload.webhook_base_url || '',
      binding_count: 0,
      pending_pairings: 0,
      alert_channel_count: 0,
      runtime: { state: payload.mode === 'webhook' ? 'webhook_ready' : 'running', last_activity_at: new Date().toISOString() }
    }
    state?.telegramBots?.push(created)
    return json(route, { ok: true, bot: created }, 201)
  }
  const tgBindingsMatch = pathname.match(/^\/telegram\/bots\/([^/]+)\/bindings$/)
  if (tgBindingsMatch && method === 'GET') {
    const botId = decodeURIComponent(tgBindingsMatch[1])
    return json(route, { ok: true, bindings: state?.telegramBindings?.[botId] || [] })
  }
  const tgPairingsMatch = pathname.match(/^\/telegram\/bots\/([^/]+)\/pairing-codes$/)
  if (tgPairingsMatch && method === 'GET') {
    const botId = decodeURIComponent(tgPairingsMatch[1])
    return json(route, { ok: true, pairing_codes: state?.telegramPairings?.[botId] || [] })
  }
  if (tgPairingsMatch && method === 'POST') {
    const botId = decodeURIComponent(tgPairingsMatch[1])
    const created = {
      code: 'NRE-9031',
      bind_command: '/bind NRE-9031',
      status: 'pending',
      expires_at: '2030-01-01T10:20:00Z'
    }
    if (state?.telegramPairings) {
      state.telegramPairings[botId] = [created, ...(state.telegramPairings[botId] || [])]
    }
    return json(route, { ok: true, pairing_code: created }, 201)
  }
  const tgBotTestMatch = pathname.match(/^\/telegram\/bots\/([^/]+)\/test$/)
  if (tgBotTestMatch && method === 'POST') {
    const botId = decodeURIComponent(tgBotTestMatch[1])
    const bot = state?.telegramBots?.find((b) => b.id === botId)
    return json(route, {
      ok: true,
      result: {
        ok: true,
        bot_username: bot?.bot_username || 'nre_ops_bot',
        latency_ms: 94
      }
    })
  }
  const tgBotSyncMatch = pathname.match(/^\/telegram\/bots\/([^/]+)\/sync-commands$/)
  if (tgBotSyncMatch && method === 'POST') {
    const botId = decodeURIComponent(tgBotSyncMatch[1])
    const bot = state?.telegramBots?.find((b) => b.id === botId)
    return json(route, { ok: true, bot: bot || { id: botId } })
  }
  if (pathname === '/telegram/audit' && method === 'GET') {
    const botFilter = (url?.searchParams?.get('bot_id') || '').trim()
    const actionFilter = (url?.searchParams?.get('action') || '').trim()
    const resultFilter = (url?.searchParams?.get('result') || '').trim()
    const events = (state?.telegramAudit || []).filter((item) => {
      if (botFilter && item.target_id !== botFilter) return false
      if (actionFilter && item.action !== actionFilter) return false
      if (resultFilter && item.result !== resultFilter) return false
      return true
    })
    return json(route, { ok: true, events, total: events.length, page: 1, limit: 20, total_pages: 1, has_more: false })
  }
  if (pathname === '/setup/status' && method === 'GET') {
    const required = Boolean(state?.setupRequired)
    return json(route, { ok: true, setup_required: required, completed: !required })
  }
  if (pathname === '/setup/complete' && method === 'POST') {
    if (state) state.setupRequired = false
    return json(route, {
      ok: true,
      setup_required: false,
      completed: true,
      panel_token: 'nre_panel_demo_9f8e7d6c5b4a3210fedcba9876543210',
      register_token: 'nre_reg_demo_0123456789abcdef0123456789abcdef'
    })
  }
  if (pathname === '/info' && method === 'GET') {
    return json(route, {
      ok: true,
      role: 'master',
      local_apply_runtime: 'go-agent',
      default_agent_id: 'local',
      local_agent_enabled: true,
      app_version: '2.0.0',
      build_time: '2026-12-17T00:00:00Z',
      go_version: 'go1.25.0',
      online_agents: 2,
      total_agents: 2,
      started_at: '2026-12-16T08:00:00Z',
      data_dir: '/data',
      traffic_stats_enabled: true,
      timezone: 'Asia/Shanghai',
      service_center_migration: sampleMigrationRecord
    })
  }
  return undefined
}

export const steps = [
  {
    name: 'telegram-settings',
    order: 904,
    async run({ page, state, capture, open, closeDialog, L }) {
      state.settings.telegramEmpty = true
      try {
        await open('/settings?tab=telegram', L('系统设置', 'System Settings'))
        await page.getByTestId('telegram-bots-empty').waitFor({ timeout: 8000 })
        await capture('telegram-settings-empty')
      } finally {
        state.settings.telegramEmpty = false
      }

      await open('/settings?tab=telegram', L('系统设置', 'System Settings'))
      await page.getByTestId('telegram-bot-card').first().waitFor({ timeout: 8000 })
      await capture('telegram-settings')
      const details = page.getByTestId('telegram-bot-details').first()
      await details.click()
      await page.getByTestId('telegram-bot-actions').first().getByRole('button').click()
      await page.getByTestId('base-action-menu-item-audit').waitFor()
      await capture('telegram-bot-actions')
      await page.keyboard.press('Escape')
      await details.click()
      await page.getByTestId('telegram-audit-toggle').click()
      await page.getByTestId('telegram-audit-row').first().waitFor({ timeout: 8000 })
      await capture('telegram-audit')
      await page.getByTestId('telegram-audit-filter-toggle').click()
      await page.getByTestId('telegram-audit-row').first().locator('summary').click()
      await capture('telegram-audit-detail')
      await page.getByTestId('telegram-audit-toggle').click()

      // Create / Webhook Bot workbench drawer
      await page.getByTestId('telegram-create-btn').click()
      await page.getByTestId('telegram-bot-drawer').waitFor({ timeout: 4000 })
      await capture('telegram-bot-quick-start')
      await page.getByTestId('telegram-advanced-toggle').click()
      await page.getByTestId('telegram-mode-webhook').click()
      await page.getByTestId('telegram-webhook-base-input').locator('input').fill('https://panel.example.com')
      await capture('telegram-bot-drawer')
      await page.keyboard.press('Escape')
      await page.locator('[data-test="telegram-unsaved-confirm"] [data-test="confirm-dialog-confirm"]').click()
      await page.getByTestId('telegram-bot-drawer').waitFor({ state: 'hidden' })

      // Pairing wizard & authorized whitelist drawer
      await page.getByTestId('telegram-bot-bindings-btn').first().click()
      await page.getByTestId('telegram-bindings-drawer').waitFor({ timeout: 4000 })
      await page.getByTestId('telegram-claimed-card').first().waitFor({ timeout: 4000 })
      await page.getByTestId('telegram-binding-row').first().waitFor({ timeout: 4000 })
      await capture('telegram-bindings-drawer')
      await page.getByTestId('telegram-approve-role-operator').first().check()
      const people = page.getByTestId('telegram-approve-allowed-users').locator('input')
      await people.fill('10312, 10315')
      await people.press('Enter')
      await capture('telegram-group-operators')
      await closeDialog()
    }
  },
  {
    name: 'mcp-settings',
    order: 905,
    async run({ page, capture, open, closeDialog, L }) {
      await open('/settings?tab=mcp', L('系统设置', 'System Settings'))
      if (!await page.locator('script[src$="/@vite/client"]').count()) return
      await page.getByTestId('mcp-hero-card').waitFor({ timeout: 8000 })
      const state = page.getByTestId('mcp-state')
      await state.waitFor()
      if ((await state.getAttribute('data-enabled')) !== 'true') {
        await page.getByTestId('mcp-enable').click()
        const confirm = page.locator('[data-test="confirm-dialog-confirm"]')
        await confirm.or(page.getByTestId('mcp-add')).first().waitFor()
        if (await confirm.isVisible()) await confirm.click()
      }
      await page.getByTestId('mcp-add').waitFor()
      await page.getByTestId('mcp-client-details').first().waitFor()
      await capture('mcp-settings')
      await page.getByTestId('mcp-client-details').first().click()
      await page.getByTestId('mcp-restrict').first().waitFor()
      await page.locator('.client-node').first().waitFor()
      await capture('mcp-client-access')
      await page.getByTestId('mcp-client-details').first().click()

      // Interactive multi-client connection wizard
      await page.getByTestId('mcp-connect-toggle').click()
      const wizard = page.getByTestId('mcp-connect-wizard')
      await wizard.scrollIntoViewIfNeeded()
      await wizard.getByTestId('mcp-wizard-client').getByRole('button').click()
      await page.locator('[role="option"][data-value="cursor"]').click()
      await capture('mcp-connect-wizard')
      await wizard.getByTestId('mcp-open-verify').click()
      await wizard.getByTestId('mcp-verify-input').waitFor()
      await capture('mcp-verify-token')

      // Inspect the tasks exposed by the notification and diagnostic tools.
      await page.getByTestId('mcp-catalog-toggle').click()
      const catalog = page.getByTestId('mcp-tool-catalog')
      await catalog.scrollIntoViewIfNeeded()
      await page.getByTestId('mcp-tool-notifications').locator('summary').click()
      await page.getByTestId('mcp-operation-notifications-bots').waitFor({ timeout: 4000 })
      await page.getByTestId('mcp-operation-notifications-channels').waitFor({ timeout: 4000 })
      await page.getByTestId('mcp-tool-diagnose').locator('summary').click()
      await page.getByTestId('mcp-operation-diagnose-telegram').waitFor({ timeout: 4000 })
      await capture('mcp-tool-catalog')
      await page.getByTestId('mcp-prompt-toggle').click()
      await page.getByTestId('mcp-prompt-inspectNotifications').locator('summary').click()
      await capture('mcp-prompts')
      await page.getByTestId('mcp-clients-toggle').click()

      // Default grant and selection of a fixed set of services.
      const add = page.getByTestId('mcp-add')
      await add.scrollIntoViewIfNeeded()
      await add.click()
      const grantDrawer = page.getByTestId('mcp-grant-drawer')
      await grantDrawer.waitFor({ timeout: 4000 })
      await capture('mcp-default-grant')
      await page.getByTestId('mcp-preset-managed').click()
      await capture('mcp-managed-grant')
      await page.getByTestId('mcp-name').locator('input').fill('Codex Diagnostics')
      await page.getByTestId('mcp-preset-custom').click()
      await page.getByTestId('mcp-scope-selected').click()
      const services = grantDrawer.getByTestId('mcp-service_ids')
      // The grant picker waits for every page of services and nodes.
      await services.locator('.mcp-picker__option').first().waitFor()
      await services.getByTestId('mcp-picker-select-all').click()
      await capture('mcp-new-grant')
      await grantDrawer.getByTestId('mcp-tab-agent_ids').click()
      const nodes = grantDrawer.getByTestId('mcp-agent_ids')
      await nodes.locator('.mcp-picker__option').first().waitFor()
      await nodes.evaluate(el => el.scrollIntoView({ block: 'center', behavior: 'instant' }))
      await capture('mcp-grant-nodes')
      await page.getByTestId('mcp-grant-save').click()
      // Never capture a one-time credential.
      await page.getByTestId('mcp-forget').waitFor({ timeout: 4000 })
      await page.getByTestId('mcp-forget').click()
      await page.getByTestId('mcp-issued').waitFor({ state: 'hidden', timeout: 4000 }).catch(() => {})
      await page.getByTestId('mcp-clients-card').scrollIntoViewIfNeeded()
      await page.getByTestId('mcp-client-details').first().waitFor({ timeout: 4000 })
      await capture('mcp-clients')

      // Structured audit detail drawer (prefer rich service_update diff row)
      await page.getByTestId('mcp-audit-toggle').click()
      await page.getByTestId('mcp-audit-inspect').first().waitFor()
      await capture('mcp-activity')
      await page.getByTestId('mcp-audit-filter-toggle').click()
      await capture('mcp-activity-filters')
      await page.getByTestId('mcp-audit-filter-toggle').click()
      const richInspect = page.getByTestId('mcp-audit-row-aud_001').getByTestId('mcp-audit-inspect')
      const inspectBtn = (await richInspect.count()) ? richInspect : page.getByTestId('mcp-audit-inspect').first()
      await inspectBtn.scrollIntoViewIfNeeded()
      await inspectBtn.click()
      await page.getByTestId('mcp-audit-detail-drawer').waitFor({ timeout: 4000 })
      await capture('mcp-audit-detail')
      await closeDialog()
    }
  },
  {
    name: 'setup',
    order: 5,
    async run({ page, theme, state, capture }) {
      state.settings.setupRequired = true
      await page.goto(`${baseURL}/setup`, { waitUntil: 'domcontentloaded' })
      await page.locator('[data-testid="setup-form-card"]').waitFor({ timeout: 20000 })
      await capture('setup')
      await page.locator('details:has([data-testid="setup-docker-snippet"]) summary').click()
      await page.locator('[data-testid="setup-docker-snippet"]').waitFor({ state: 'visible' })
      await capture('setup-code-help')
      await page.locator('[data-testid="setup-mode-custom"]').check()
      await page.locator('[data-testid="setup-custom-fields"]').waitFor({ timeout: 4000 })
      await capture('setup-custom')
      await page.getByTestId('setup-code-input').fill('0123456789abcdef0123456789abcdef')
      await page.getByTestId('setup-register-token-input').fill('short')
      await page.getByTestId('setup-submit').click()
      await page.locator('[data-testid="setup-register-token-input"][aria-invalid="true"]:focus').waitFor({ timeout: 4000 })
      await capture('setup-custom-error')
      await page.locator('[data-testid="setup-mode-auto"]').check()
      await page.locator('[data-testid="setup-submit"]').click()
      await page.locator('[data-testid="setup-complete-card"]').waitFor({ timeout: 10000 })
      await capture('setup-done')
      state.settings.setupRequired = false
      await page.evaluate(({ mode, accent, activeLocale }) => {
        localStorage.setItem('panel_token', 'admin')
        localStorage.setItem('theme', mode)
        localStorage.setItem('theme_accent', accent)
        localStorage.setItem('nre_locale', activeLocale)
      }, { mode: theme.mode, accent: theme.accent, activeLocale: captureLocale })
    }
  },
  {
    name: 'login',
    order: 10,
    async run({ page, theme, capture }) {
      await page.goto(`${baseURL}/login`, { waitUntil: 'domcontentloaded' })
      await page.evaluate(() => localStorage.removeItem('panel_token'))
      await page.reload({ waitUntil: 'domcontentloaded' })
      await page.getByRole('heading', { name: /NRE/ }).waitFor()
      await capture('login')
      await page.locator('.token-help__toggle').click()
      await page.locator('#token-help-panel').waitFor({ timeout: 4000 })
      await capture('login-help')
      await page.locator('.token-help__toggle').click()
      await page.locator('.login-form button[type="submit"]').click()
      await page.getByRole('alert').waitFor()
      await capture('login-error')
      await page.evaluate(({ mode, accent, activeLocale }) => {
        localStorage.setItem('panel_token', 'admin')
        localStorage.setItem('theme', mode)
        localStorage.setItem('theme_accent', accent)
        localStorage.setItem('nre_locale', activeLocale)
      }, { mode: theme.mode, accent: theme.accent, activeLocale: captureLocale })
    }
  },
  {
    name: 'settings',
    order: 900,
    async run({ page, L, capture, open }) {
      await open('/settings', L('系统设置', 'System Settings'))
      await page.evaluate((record) => {
        window.__NRE_CAPTURE_MIGRATION_RECORD__ = record
      }, sampleMigrationRecord)
      await capture('settings')
      // Switch sections using the same visible control as the user.
      for (const tab of [
        { slug: '备份恢复', id: 'backup' },
        { slug: '系统关于', id: 'about' }
      ]) {
        const picker = page.getByTestId('settings-section-picker')
        if (await picker.isVisible()) {
          await picker.getByRole('button').click()
          if (tab.id === 'backup') await capture('settings-sections')
          await page.locator(`[role="option"][data-value="${tab.id}"]`).click()
        } else {
          await page.getByTestId(`settings-nav-${tab.id}`).click()
        }
        await page.locator(`.settings-content[data-settings-tab="${tab.id}"]`).waitFor({ timeout: 4000 })
        await capture(`settings-${tab.slug}`)
        if (tab.slug === '备份恢复') {
          const toggle = page.locator('[data-testid="migration-report-toggle"]')
          if (await toggle.isVisible().catch(() => false)) {
            await toggle.click()
            await capture('settings-迁移报告详情')
            await toggle.click()
          }
          await page.locator('[aria-controls="panel-import"]').click()
          await capture('settings-选择备份')
          await page.locator('[data-testid="backup-file-input"]').setInputFiles({
            name: 'legacy-v1-backup.tar.gz',
            mimeType: 'application/gzip',
            buffer: Buffer.from('mock-v1-archive')
          })
          await page.locator('[data-testid="backup-preview-btn"]').click()
          await page.locator('[data-testid="import-preview"]').waitFor({ timeout: 10000 })
          await capture('settings-导入预览v1')
          await page.locator('[data-testid="backup-confirm-btn"]').click()
          await page.locator('[data-testid="backup-conversion-report"]').waitFor({ timeout: 10000 })
          await capture('settings-导入转换报告')
          await page.locator('[data-testid="backup-conversion-report"] summary').click()
          await page.locator('[data-testid="conversion-unconvertible-section"]').waitFor()
          await capture('settings-导入转换明细')
        }
      }
    }
  }
]
