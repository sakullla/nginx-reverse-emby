// Dialogs and drawers that no page scenario opens on the way. None of the
// steps confirms its action, so the fixtures stay as they were.
import { captureScale } from '../fixtures.mjs'
import { pluginDetail } from './plugins.mjs'

const isDevServer = (page) => page.locator('script[src$="/@vite/client"]').count()

export const steps = [
  {
    // Bulk disable: checking, one impact expanded, and a service whose check fails.
    name: 'services-bulk-review',
    order: 306,
    async run({ page, L, capture, open, chooseListMore }) {
      if (captureScale === 'large') return
      await open('/services?kind=web', L('发布服务', 'Publish Service'))
      if (!await isDevServer(page)) return
      const reviewed = page.getByTestId('apply-service-action')
      const start = () => page.locator('[data-bulk-action="disable"]').click()

      await chooseListMore('bulk')
      const boxes = page.locator('[data-testid="resource-row-select"]:enabled')
      for (const index of [0, 1, 2]) await boxes.nth(index).check()
      await start()
      await page.locator('[data-testid="apply-service-action"]:enabled').waitFor({ timeout: 10000 })
      await capture('services-bulk-disable')
      await page.locator('.action-review__details summary').first().click()
      await page.getByTestId('service-impact').first().waitFor({ state: 'visible' })
      await capture('services-bulk-disable-impact')
      const ids = await page.locator('[data-testid^="service-review-"]').evaluateAll((rows) => rows.map((row) => row.dataset.testid.split('-').pop()))
      await page.keyboard.press('Escape')
      await reviewed.waitFor({ state: 'hidden', timeout: 4000 })

      // Change the same service store as the open page. Importing a mock leaf
      // directly can create a second module instance after Vite hot updates.
      const restore = await page.evaluate(async (id) => {
        const api = await import('/src/api/index.js')
        const { name } = await api.fetchService(id)
        await api.patchService(id, { name: `${name} 2` })
        return name
      }, ids[1])
      try {
        await start()
        await page.getByTestId('retry-service-review').waitFor({ timeout: 10000 })
        await page.locator('.action-review__details summary').first().click()
        await capture('services-bulk-disable-failed')
        await page.keyboard.press('Escape')
        await page.getByTestId('retry-service-review').waitFor({ state: 'hidden', timeout: 4000 })
      } finally {
        await page.evaluate(async ({ id, name }) => {
          const api = await import('/src/api/index.js')
          await api.patchService(id, { name })
        }, { id: ids[1], name: restore })
      }

      // One service: the same review without the list.
      await open('/services/1', 'Emby 家庭影院')
      if (await page.getByTestId('detail-enable-switch').count()) throw new Error('Disabling must stay in the management menu')
      await page.getByTestId('detail-more-menu').locator('.base-menu__trigger').click()
      await page.locator('[data-menu-item="toggle-enabled"]').click()
      await page.locator('[data-testid="apply-service-action"]:enabled').waitFor({ timeout: 10000 })
      await capture('service-disable-confirm')
      await page.keyboard.press('Escape')
      await reviewed.waitFor({ state: 'hidden', timeout: 4000 })
      const enabled = await page.evaluate(async () => {
        const api = await import('/src/api/index.js')
        return (await api.fetchService(1)).enabled
      })
      if (!enabled) throw new Error('Cancelling the single-service preview disabled the service')
    }
  },
  {
    name: 'services-discard',
    order: 307,
    async run({ page, L, capture, open }) {
      await open('/services', L('发布服务', 'Publish Service'))
      await page.getByTestId('services-create').click()
      await page.locator('[data-testid="frontend-host-input"] input').fill('draft.example.com')
      await page.getByTestId('service-workbench-drawer').locator('.drawer__close').click()
      await page.getByRole('alertdialog').waitFor({ timeout: 4000 })
      await capture('services-discard-confirm')
      await page.locator('[data-test="confirm-dialog-confirm"]').click()
      await page.getByTestId('service-workbench-drawer').waitFor({ state: 'hidden', timeout: 4000 })
    }
  },
  {
    name: 'pki-restore-confirm',
    order: 611,
    async run({ page, L, capture, open }) {
      await open('/pki', L('内部 PKI', 'Internal PKI'))
      await page.locator('[data-test="pki-tab-backup"]').click()
      await page.locator('[data-test="pki-backup-mode"] [data-value="import"]').click()
      await page.locator('[data-test="import-archive"]').setInputFiles({
        name: 'panel-2026-12-28.nre-pki',
        mimeType: 'application/octet-stream',
        buffer: Buffer.from('mock-pki-archive')
      })
      await page.locator('[data-test="import-passphrase"]').fill('capture-passphrase')
      await page.locator('[data-test="import-reason"]').fill(L('迁移到新主机', 'Moving to a new host'))
      await page.locator('.backup-card--import button[type="submit"]').click()
      await page.getByRole('alertdialog').waitFor({ timeout: 4000 })
      await capture('pki-restore-confirm')
      await page.locator('[data-test="confirm-dialog-cancel"]').click()
      await page.getByRole('alertdialog').waitFor({ state: 'hidden', timeout: 4000 })
    }
  },
  {
    // Refresh lives in "More"; its progress and result show above the list.
    name: 'notifications-refresh',
    order: 401,
    async run({ page, L, capture, open, chooseListMore, openListMore, closeListMore }) {
      await open('/notifications?view=deliveries', L('告警中心', 'Alert Center'))
      await page.getByTestId('alert-delivery-row').first().waitFor({ timeout: 8000 })
      await openListMore()
      await capture('notifications-more')
      if (await page.getByTestId('list-more-panel').isVisible()) await closeListMore()
      let release
      const held = new Promise((resolve) => { release = resolve })
      const hold = async (route) => { await held; await route.fallback() }
      const deliveries = /\/panel-api\/.*deliveries/
      await page.route(deliveries, hold)
      await page.evaluate(() => { window.__NRE_DISABLE_DEV_ALERT_MOCKS__ = true })
      const status = page.getByTestId('delivery-refresh-status')
      try {
        await chooseListMore('item-refresh')
        await status.getByText(L('正在刷新…', 'Refreshing…')).waitFor({ timeout: 4000 })
        await capture('notifications-refreshing')
        release()
        await status.getByText(L('已刷新', 'Refreshed'), { exact: true }).waitFor({ timeout: 4000 })
        await capture('notifications-refreshed')
      } finally {
        release()
        await page.unroute(deliveries, hold)
        await page.evaluate(() => { delete window.__NRE_DISABLE_DEV_ALERT_MOCKS__ }).catch(() => {})
      }
    }
  },
  {
    name: 'help-panels',
    order: 101,
    async run({ page, L, capture, open, closeDialog }) {
      await open('/certs', L('证书', 'Certificates'))
      await page.getByTestId('help-entry-btn').click()
      await page.getByTestId('help-tab-glossary').click()
      await page.getByTestId('help-glossary-section').waitFor()
      await capture('help-drawer-glossary')
      await page.getByTestId('help-tab-troubleshooting').click()
      await page.locator('.help-guide[open]').first().waitFor({ timeout: 4000 })
      await capture('help-drawer-troubleshooting')
      await closeDialog()
    }
  },
  {
    name: 'plugin-dialogs',
    order: 701,
    async run({ page, L, json, capture, open, closeDialog }) {
      const detail = pluginDetail('official.emby-helper')
      detail.package.declarative_ui = {
        schema_version: 1,
        title: L('播放设置', 'Playback'),
        components: [
          { type: 'notice', id: 'hint', label: L('保存后对新连接生效', 'Applies to new connections'), tone: 'info' },
          { type: 'text', id: 'server', label: L('服务器地址', 'Server address'), binding: '/server' },
          { type: 'multiselect', id: 'features', label: L('功能', 'Features'), binding: '/features', options: [
            { value: 'images', label: L('图片缓存', 'Image cache') }, { value: 'ranges', label: L('分段传输', 'Range requests') }
          ] },
          { type: 'section', id: 'limits', label: L('限制', 'Limits'), children: [
            { type: 'number', id: 'streams', label: L('最大并发', 'Max streams'), binding: '/streams', minimum: 1, maximum: 64 },
            { type: 'notice', id: 'risk', label: L('并发过高会占满上行带宽', 'Too many streams can fill the uplink'), tone: 'warning' }
          ] }
        ],
        actions: [{ type: 'submit', id: 'save', label: L('保存', 'Save') }]
      }
      detail.instances[0].config = { server: 'http://192.168.1.20:8096', features: ['images'], streams: 8 }
      const url = '**/panel-api/plugins/official.emby-helper'
      await page.route(url, (route) => json(route, detail))
      try {
        await open('/plugins/official.emby-helper', 'Emby 助手')
        await page.getByRole('button', { name: L('编辑配置', 'Edit Config') }).first().click()
        await page.locator('[data-test="plugin-instance-config-modal"]').waitFor({ timeout: 4000 })
        await capture('plugin-instance-config')
        const publish = page.locator('[data-test="plugin-config-section-tab-publish"]')
        if (await publish.count()) {
          await publish.click()
          await capture('plugin-instance-publish')
        }
        await closeDialog()
      } finally {
        await page.unroute(url)
      }
      await open('/plugins/marketplace', L('插件市场', 'Plugin Marketplace'))
      await page.locator('[data-testid="plugin-center-tab-repositories"]').click()
      await page.waitForURL(/\/plugins\/repositories/, { timeout: 5000 })
      await page.locator('[data-test="repositories-add-source"]').waitFor({ timeout: 5000 })
      await capture('marketplace-repositories')
    }
  }
]
