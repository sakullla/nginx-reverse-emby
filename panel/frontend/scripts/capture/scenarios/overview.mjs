// Capture scenario: overview dashboard and global search.
export const steps = [
  {
    name: 'dashboard',
    order: 100,
    async run({ page, desktop, L, capture, open, closeDialog }) {
      await open('/', L('集群概览', 'Cluster Overview'))
      await capture('dashboard')
      if (!desktop) return
      await page.getByRole('button', { name: L('全局搜索', 'Global Search') }).click()
      await page.getByRole('dialog', { name: L('全局搜索', 'Global Search') }).waitFor()
      await page.getByRole('combobox').fill('emby')
      await page.waitForTimeout(700)
      await capture('search')
      await closeDialog()
    }
  }
]
