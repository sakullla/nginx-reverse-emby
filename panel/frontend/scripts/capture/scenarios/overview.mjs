// Capture scenario: overview dashboard, onboarding checklist, help drawer, and global search.
export const steps = [
  {
    name: 'dashboard',
    order: 100,
    async run({ page, L, capture, open, closeDialog }) {
      await open('/', L('集群概览', 'Cluster Overview'))
      await capture('dashboard')

      // Open Help drawer -> capture -> reopen onboarding checklist -> capture
      await page.locator('[data-testid="help-entry-btn"]').click()
      await page.locator('[data-testid="help-drawer"]').waitFor({ timeout: 5000 })
      await capture('help-drawer')
      await page.locator('[data-testid="help-reopen-onboarding"]').click()
      await page.locator('[data-testid="onboarding-checklist"]').waitFor({ timeout: 5000 })
      await capture('onboarding')
      await page.locator('[data-testid="onboarding-dismiss"]').click()
      await page.locator('[data-testid="onboarding-checklist"]').waitFor({ state: 'hidden', timeout: 5000 })

      // Open Global Search on every width and search for a service
      await page.getByRole('button', { name: L('全局搜索', 'Global Search') }).click()
      await page.getByRole('dialog', { name: L('全局搜索', 'Global Search') }).waitFor({ timeout: 5000 })
      await page.getByRole('combobox').fill('emby')
      await page.waitForTimeout(700)
      await capture('search')
      await closeDialog()
    }
  }
]
