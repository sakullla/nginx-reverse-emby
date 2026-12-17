// Capture scenario: nodes list, filters, upgrade gate, and node detail.

export const steps = [
  {
    name: 'agents',
    order: 200,
    async run({ page, desktop, L, capture, open, closeDialog }) {
      await open('/agents', L('节点管理', 'Nodes'))
      await capture('agents')
      await page.getByRole('button', { name: L('筛选', 'Filter') }).click()
      await page.getByRole('button', { name: L('离线', 'Offline'), exact: true }).waitFor({ timeout: 4000 })
      await capture('agents-filter')
      await page.getByRole('button', { name: L('离线', 'Offline'), exact: true }).click()
      await page.keyboard.press('Escape')
      await page.waitForTimeout(200)
      await capture('agents-offline')
      await open('/agents', L('节点管理', 'Nodes'))
      if (!desktop) return
      const guideBtn = page.locator('[data-testid="agents-upgrade-guide-btn"]')
      if (await guideBtn.isVisible().catch(() => false)) {
        await guideBtn.click()
        await page.getByRole('dialog').waitFor()
        await capture('agents-upgrade-guide')
        await closeDialog()
      }
      await page.getByTitle(L('列表视图', 'List View')).click()
      await page.waitForTimeout(200)
      await capture('agents-list')
      await page.getByTitle(L('监控视图', 'Monitor View')).click()
      await page.getByRole('button', { name: L('加入节点', 'Add Node') }).click()
      await page.getByRole('dialog').waitFor()
      await capture('agents-join')
      await closeDialog()
    }
  },
  {
    name: 'agent-detail',
    order: 210,
    async run({ page, L, capture, open }) {
      await open('/agents/local', L('本机 Agent', 'Local Agent'))
      await capture('agent-detail')
      await page.locator('[data-testid="detail-action-more"] button').first().click()
      await page.locator('[data-testid="detail-action-more"] [role="menu"]').waitFor({ timeout: 4000 })
      await capture('agent-detail-more')
      await page.keyboard.press('Escape')
      await page.waitForTimeout(150)

      // Node gated by needs_upgrade: verify badge & callout banner across themes/widths.
      await open('/agents/us-east-01', L('美东-01', 'us-east-01'))
      await capture('agent-detail-upgrade')
    }
  }
]
