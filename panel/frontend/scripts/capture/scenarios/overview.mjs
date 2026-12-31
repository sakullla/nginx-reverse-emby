// Capture scenario: overview in its three states (issues from the default
// fixtures, allHealthy, emptyServices with the onboarding checklist) and the
// global search.
import { DEV_MOCK_FLAGS_KEY } from '../config.mjs'

const ONBOARDING_PREF_KEY = 'pref:onboarding.checklist.v1'

// 1360x1000: every to-do row and all four key numbers fit without scrolling.
async function checkFirstScreen(page) {
  const { width, height } = page.viewportSize()
  if (width < 1360 || height < 1000) return
  const hidden = await page.evaluate(() => [...document.querySelectorAll('[data-testid="attention-list"] li, [data-testid="health-hero"] > li')]
    .filter((row) => row.getBoundingClientRect().bottom > window.innerHeight)
    .map((row) => row.textContent.trim()))
  if (hidden.length) throw new Error(`Overview rows below the first screen: ${hidden.join(' | ')}`)
}

export const steps = [
  {
    name: 'dashboard',
    order: 100,
    async run({ page, L, capture, open, closeDialog, openListMore, closeListMore, chooseListMore }) {
      // Default fixtures: offline nodes, failing services, expiring certificates.
      await open('/', L('概览', 'Overview'))
      await page.locator('[data-testid="attention-list"] [data-tone]').first().waitFor({ timeout: 5000 })
      await page.getByTestId('attention-link').first().waitFor({ timeout: 5000 })
      const toggleFlow = page.getByTestId('dashboard-toggle-flow')
      await toggleFlow.waitFor({ timeout: 5000 })
      if (await toggleFlow.getAttribute('aria-expanded') !== 'false' || await page.getByTestId('traffic-flow-chart').count()) {
        throw new Error('The overview must defer traffic topology until requested')
      }
      await checkFirstScreen(page)
      await capture('dashboard')
      await toggleFlow.click()
      await page.getByTestId('traffic-flow-chart').waitFor({ timeout: 15000 })

      // Traffic flow: a node with its routes highlighted, then the table.
      const flow = page.getByTestId('traffic-flow')
      await flow.scrollIntoViewIfNeeded()
      await flow.getByTestId('traffic-flow-node').first().getByRole('link').focus()
      await capture('dashboard-flow')
      await flow.getByTestId('traffic-flow-toggle').click()
      await flow.getByTestId('traffic-flow-table').waitFor({ timeout: 5000 })
      await capture('dashboard-flow-table')
      await flow.getByTestId('traffic-flow-toggle').click()

      // Everything beyond the total is reached from the trend's "More" menu.
      const traffic = page.getByTestId('dashboard-traffic')
      await openListMore(traffic)
      await capture('dashboard-traffic-menu')
      await closeListMore()
      await chooseListMore('item-details', traffic)
      await capture('dashboard-traffic-details')
      await chooseListMore('item-table', traffic)
      await traffic.locator('table').waitFor({ timeout: 5000 })
      await capture('dashboard-traffic-table')
      await chooseListMore('item-table', traffic)
      await chooseListMore('view-rules', traffic)
      await capture('dashboard-traffic-services')
      await chooseListMore('view-nodes', traffic)
      await chooseListMore('item-ranking', traffic)
      await page.getByTestId('top-node-item').first().waitFor({ timeout: 5000 })
      await capture('dashboard-traffic-ranking')
      await closeDialog()
      await chooseListMore('item-node', traffic)
      await page.getByRole('option').nth(1).click({ timeout: 5000 })
      await traffic.getByTestId('kpi-used').waitFor({ timeout: 5000 })
      await capture('dashboard-traffic-node')

      // Global search on every width
      await page.getByRole('button', { name: L('全局搜索', 'Global Search') }).click()
      await page.getByRole('dialog', { name: L('全局搜索', 'Global Search') }).waitFor({ timeout: 5000 })
      await page.getByRole('combobox').fill('emby')
      await page.waitForTimeout(700)
      await capture('search')
      await closeDialog()
    }
  },
  {
    name: 'dashboard-healthy',
    order: 101,
    async run({ page, L, capture, withMockFlags }) {
      await withMockFlags({ allHealthy: true }, async () => {
        await page.getByTestId('attention-clear').getByText(L('当前未发现需处理的异常', 'No issues reported that need action'), { exact: true }).waitFor({ timeout: 15000 })
        if (await page.getByTestId('attention-list').count()) throw new Error('A healthy overview must not list problems')
        await capture('dashboard-healthy')
      }, { urlPath: '/' })
    }
  },
  {
    name: 'dashboard-no-traffic',
    order: 101.5,
    async run({ page, L, capture, open, clearMockFlags }) {
      // setMockFlags() drops false values, so this switch is written directly.
      await open('/', L('概览', 'Overview'))
      await page.evaluate((key) => localStorage.setItem(key, JSON.stringify({ trafficStatsEnabled: false })), DEV_MOCK_FLAGS_KEY)
      try {
        await open('/', L('概览', 'Overview'))
        await page.getByTestId('attention-link').first().waitFor({ timeout: 10000 })
        await page.getByTestId('traffic-flow-off').waitFor({ timeout: 5000 })
        await capture('dashboard-no-traffic')
        if (await page.getByTestId('dashboard-traffic').count()) throw new Error('Traffic must be hidden when statistics are off')
      } finally {
        await clearMockFlags({ reload: false })
      }
    }
  },
  {
    name: 'dashboard-empty',
    order: 102,
    async run({ page, capture, closeDialog, withMockFlags }) {
      const clearOnboarding = () => page.evaluate((key) => localStorage.removeItem(key), ONBOARDING_PREF_KEY)
      await clearOnboarding().catch(() => {})
      try {
        await withMockFlags({ emptyServices: true }, async () => {
          // Zero services: the checklist is the first thing on the page.
          await page.locator('[data-testid="onboarding-checklist"]').waitFor({ timeout: 15000 })
          await page.locator('[data-testid="onboarding-add-web"]').waitFor({ timeout: 5000 })
          await capture('dashboard-empty')

          const details = page.locator('[data-testid="dashboard-toggle-details"]')
          await details.click()
          await page.locator('[data-testid="health-hero"]').waitFor({ timeout: 5000 })
          await capture('dashboard-empty-details')
          await details.click()

          // Skipping the checklist keeps a publish card on the page.
          await page.locator('[data-testid="onboarding-dismiss"]').click()
          await page.locator('[data-testid="dashboard-empty-services"]').waitFor({ timeout: 5000 })
          await capture('dashboard-empty-skipped')

          // Help (top bar) reopens the checklist.
          // The drawer slides in; let it settle and retry once if it was
          // re-rendered mid-animation.
          const reopenFromHelp = async () => {
            if (!(await page.locator('[data-testid="help-drawer"]').isVisible().catch(() => false))) {
              await page.locator('[data-testid="help-entry-btn"]').click()
            }
            await page.locator('[data-testid="help-drawer"]').waitFor({ timeout: 5000 })
            await page.waitForTimeout(400)
            await page.locator('[data-testid="help-reopen-onboarding"]').click({ timeout: 8000 })
          }
          try {
            await reopenFromHelp()
          } catch {
            await reopenFromHelp()
          }
          await page.locator('[data-testid="onboarding-checklist"]').waitFor({ timeout: 5000 })
          await closeDialog()
          await capture('onboarding')
        }, { urlPath: '/' })
      } finally {
        await clearOnboarding().catch(() => {})
      }
    }
  }
]
