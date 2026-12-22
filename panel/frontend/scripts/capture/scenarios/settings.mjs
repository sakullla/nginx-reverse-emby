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

export function createFixtureState() {
  return {
    setupRequired: false
  }
}

export function handleApi({ route, pathname, method, json, state }) {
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
    name: 'mcp-settings',
    order: 905,
    async run({ page, capture, open, closeDialog, L }) {
      await open('/settings?tab=mcp', L('系统设置', 'System Settings'))
      if (!await page.locator('script[src$="/@vite/client"]').count()) return
      await page.getByTestId('mcp-hero-card').waitFor({ timeout: 8000 })
      const mcpSwitch = page.getByTestId('mcp-switch').getByRole('switch')
      if ((await mcpSwitch.getAttribute('aria-checked')) !== 'true') {
        await mcpSwitch.click()
      }
      await capture('mcp-settings')

      // Interactive multi-client connection wizard
      const wizard = page.getByTestId('mcp-connect-wizard')
      await wizard.scrollIntoViewIfNeeded()
      await wizard.locator('[data-test="mcp-wizard-tab-cursor"]').click()
      await capture('mcp-connect-wizard')

      // 20-tool capability catalog & prompt starters
      const catalog = page.getByTestId('mcp-tool-catalog')
      await catalog.scrollIntoViewIfNeeded()
      await capture('mcp-tool-catalog')

      // Wide visual authorization builder drawer (role preset + service selector + auto-fill boundaries)
      const add = page.getByTestId('mcp-add')
      await add.scrollIntoViewIfNeeded()
      await add.click()
      const grantDrawer = page.getByTestId('mcp-grant-drawer')
      await grantDrawer.waitFor({ timeout: 4000 })
      await grantDrawer.locator('.mcp-picker__option').first().waitFor({ timeout: 4000 })
      await page.getByTestId('mcp-name').locator('input').fill('Codex Diagnostics')
      await page.getByTestId('mcp-preset-diagnostics').click()
      await page.getByTestId('mcp-service_ids').locator('input').fill('1, 2')
      const autoFill = page.getByTestId('mcp-autofill-boundaries')
      await autoFill.click()
      await capture('mcp-new-grant')
      await page.getByTestId('mcp-grant-save').click()
      // Never capture a one-time credential.
      await page.getByTestId('mcp-forget').waitFor({ timeout: 4000 })
      await page.getByTestId('mcp-forget').click()
      await page.getByTestId('mcp-issued').waitFor({ state: 'hidden', timeout: 4000 }).catch(() => {})
      await page.getByTestId('mcp-clients-card').scrollIntoViewIfNeeded()
      await page.getByTestId('mcp-restrict').first().waitFor({ timeout: 4000 })
      await capture('mcp-clients')

      // Structured audit detail drawer (prefer rich service_update diff row)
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
      await page.locator('[data-testid="setup-mode-custom"]').check()
      await page.locator('[data-testid="setup-custom-fields"]').waitFor({ timeout: 4000 })
      await capture('setup-custom')
      await page.locator('[data-testid="setup-mode-auto"]').check()
      await page.locator('[data-testid="setup-code-input"]').fill('0123456789abcdef0123456789abcdef')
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
    async run({ page, theme, L, capture }) {
      await page.goto(`${baseURL}/login`, { waitUntil: 'domcontentloaded' })
      await page.evaluate(() => localStorage.removeItem('panel_token'))
      await page.reload({ waitUntil: 'domcontentloaded' })
      await page.getByRole('heading', { name: /NRE/ }).waitFor()
      await capture('login')
      await page.locator('.token-help__toggle').click()
      await page.locator('#token-help-panel').waitFor({ timeout: 4000 })
      await capture('login-help')
      await page.locator('.token-help__toggle').click()
      await page.getByRole('button', { name: L('连接', 'Connect') }).click()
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
      // Section navigation: vertical list on desktop, wrapping segments below 768px.
      for (const tab of [
        { slug: '备份恢复', id: 'backup' },
        { slug: '网络出口', id: 'egress' },
        { slug: '告警通知', id: 'alerts' },
        { slug: '系统关于', id: 'about' }
      ]) {
        await page.locator(`[data-testid="settings-nav-${tab.id}"]`).click()
        await page.locator(`.settings-content[data-settings-tab="${tab.id}"]`).waitFor({ timeout: 4000 })
        await capture(`settings-${tab.slug}`)
        if (tab.slug === '备份恢复') {
          const toggle = page.locator('[data-testid="migration-report-toggle"]')
          if (await toggle.isVisible().catch(() => false)) {
            await toggle.click()
            await capture('settings-迁移报告详情')
          }
          await page.locator('[aria-controls="panel-import"]').click()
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
        }
      }
    }
  }
]
