// Capture scenario: application shell (navigation, account/theme menus,
// collapsed sidebar, mobile "More") and the design system preview page.
export const steps = [
  {
    name: 'shell',
    order: 110,
    async run({ page, desktop, L, capture, open }) {
      await open('/', L('集群概览', 'Cluster Overview'))
      if (desktop) {
        await page.getByRole('button', { name: L('账号', 'Account') }).click()
        await page.getByRole('menu', { name: L('账号', 'Account') }).waitFor()
        await capture('account-menu')
        await page.keyboard.press('Escape')
        await page.locator('.theme-trigger').click()
        await page.getByRole('menu', { name: L('外观', 'Appearance') }).waitFor()
        await capture('theme-menu')
        await page.keyboard.press('Escape')
        await page.locator('.sidebar__collapse-btn').click()
        await page.locator('.sidebar--collapsed').waitFor()
        await page.locator('.sidebar__nav-icon-wrap button.sidebar__nav-icon').last().click()
        await capture('sidebar-collapsed')
        await page.keyboard.press('Escape')
        await page.locator('.sidebar__collapse-btn').click()
        await page.locator('.sidebar:not(.sidebar--collapsed)').waitFor()
      } else {
        await page.getByRole('button', { name: L('更多', 'More') }).click()
        await page.getByRole('menu').waitFor()
        await capture('mobile-more')
        await page.keyboard.press('Escape')
      }
    }
  },
  {
    name: 'design-system',
    order: 120,
    async run({ page, L, capture, open, closeDialog }) {
      await open('/design-system', L('设计系统样张', 'Design System'))
      await capture('design-system')
      await page.locator('[data-testid="ds-open-drawer"]').click()
      await page.getByRole('dialog').waitFor()
      await capture('design-system-drawer')
      await closeDialog()
      await page.locator('[data-testid="ds-open-modal"]').click()
      await page.getByRole('dialog').waitFor()
      await capture('design-system-modal')
      await closeDialog()
    }
  }
]
