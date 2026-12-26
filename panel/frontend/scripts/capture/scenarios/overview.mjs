// Capture scenario: overview in its three states (issues from the default
// fixtures, allHealthy, emptyServices with the onboarding checklist) and the
// global search.
const ONBOARDING_PREF_KEY = 'pref:onboarding.checklist.v1'

export const steps = [
  {
    name: 'dashboard',
    order: 100,
    async run({ page, L, capture, open, closeDialog }) {
      // Default fixtures: offline nodes, failing services, expiring certificates.
      await open('/', L('概览', 'Overview'))
      await page.locator('[data-testid="health-hero"][data-state="attention"]').waitFor({ timeout: 10000 })
      await page.locator('[data-testid="attention-list"] [data-severity]').first().waitFor({ timeout: 5000 })
      await capture('dashboard')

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
        await page.locator('[data-testid="health-hero"][data-state="clear"]').waitFor({ timeout: 15000 })
        await page.getByTestId('health-hero').getByText(L('运行正常', 'All healthy'), { exact: true }).waitFor({ timeout: 5000 })
        await page.getByTestId('health-stat-nodes').getByText(L('全部在线并已同步', 'All online and synced')).waitFor({ timeout: 5000 })
        await capture('dashboard-healthy')
      }, { urlPath: '/' })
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
