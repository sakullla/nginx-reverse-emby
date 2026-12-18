// Capture scenario: application shell (avatar menu with appearance and
// language, global help drawer, collapsed sidebar, mobile "More" drawer) and
// the design system preview page.
export const steps = [
  {
    name: 'shell',
    order: 110,
    async run({ page, desktop, L, capture, open, closeDialog }) {
      await open('/', L('概览', 'Overview'))

      // Avatar menu: theme mode, accent, language, settings, sign out.
      const account = page.locator('[data-testid="topbar-account"]')
      await account.click()
      const menu = page.locator('[data-testid="topbar-account-menu"]')
      await menu.waitFor({ timeout: 5000 })
      await menu.locator('[data-testid="lang-option-en-US"]').waitFor()
      await capture('account-menu')
      await page.keyboard.press('Escape')
      await menu.waitFor({ state: 'hidden', timeout: 3000 })

      // Global help is available from the top bar on every page.
      await page.locator('[data-testid="help-entry-btn"]').click()
      await page.locator('[data-testid="help-drawer"]').waitFor({ timeout: 5000 })
      await capture('help-drawer')
      await closeDialog()

      if (desktop) {
        // Advanced group expanded in the full sidebar.
        const advanced = page.locator('.sidebar__nav:not(.sidebar__nav--collapsed) .nav-group__header')
        if ((await advanced.getAttribute('aria-expanded')) !== 'true') await advanced.click()
        await page.locator('#sidebar-group-advanced').waitFor()
        await capture('sidebar-advanced')
        await advanced.click()

        // Collapsed rail with the Advanced popup pinned open.
        await page.locator('.sidebar__collapse-btn').click()
        await page.locator('.sidebar--collapsed').waitFor()
        await page.locator('.sidebar__nav-icon-wrap button.sidebar__nav-icon').click()
        await page.locator('.sidebar__nav-icon-wrap--pinned').waitFor()
        await capture('sidebar-collapsed')
        await page.keyboard.press('Escape')
        await page.locator('.sidebar__collapse-btn').click()
        await page.locator('.sidebar:not(.sidebar--collapsed)').waitFor()
      } else {
        // Mobile/tablet: bottom bar "More" opens a bottom drawer with every entry.
        await page.locator('[data-testid="bottom-nav-more"]').click()
        const drawer = page.locator('[data-testid="more-drawer"]')
        await drawer.waitFor({ timeout: 5000 })
        await capture('mobile-more')
        await page.keyboard.press('Escape')
        await drawer.waitFor({ state: 'hidden', timeout: 3000 })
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
