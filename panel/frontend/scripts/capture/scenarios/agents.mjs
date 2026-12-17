// Capture scenario: nodes list and node detail.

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
    async run({ page, L, capture, open, visibleMenu, closeMenu }) {
      await open('/agents/local', L('本机 Agent', 'Local Agent'))
      await capture('agent-detail')
      await page.locator('[data-testid="detail-action-more"]').getByTitle(L('更多操作', 'More actions')).click()
      await visibleMenu().first().waitFor({ timeout: 4000 })
      await capture('agent-detail-more')
      await closeMenu()
    }
  }
]
