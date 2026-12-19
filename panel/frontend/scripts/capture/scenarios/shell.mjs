// Capture scenario: application shell (avatar menu with appearance and
// language, global help drawer, expanded secondary menus with plugin apps,
// collapsed icon rail flyout, mobile "More" drawer) and the design system
// preview page.
export const steps = [
  {
    name: 'shell',
    order: 110,
    async run({ page, desktop, L, capture, open, closeDialog }) {
      const samplePluginRoutes = [
        { id: 'cloudflare-dns', label: L('多 DNS 凭证', 'Multi-DNS Credentials'), href: '/panel-api/plugins/cloudflare-dns/' },
        { id: 'docker-apps', label: L('Docker 应用', 'Docker Apps'), href: '/panel-api/plugins/docker-apps/' },
        { id: 'l4-tunnel', label: L('四层反向穿透', 'L4 Reverse Tunnel'), href: '/panel-api/plugins/l4-tunnel/' },
        { id: 'shadowsocks', label: L('Shadowsocks 账号', 'Shadowsocks Accounts'), href: '/panel-api/plugins/shadowsocks/' },
        { id: 'waf', label: L('Web 防火墙', 'Web Firewall'), href: '/panel-api/plugins/waf/' }
      ]
      const routePattern = '**/panel-api/plugin-ui-routes'
      const handlePluginRoutes = (route) => route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({ routes: samplePluginRoutes })
      })
      await page.route(routePattern, handlePluginRoutes)

      try {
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
          // Expanded secondary trees: Plugins (with 5 apps) + Advanced.
          const pluginsToggle = page.locator('[data-nav-group-toggle="plugins"]')
          const advancedToggle = page.locator('[data-nav-group-toggle="advanced"]')
          if ((await pluginsToggle.getAttribute('aria-expanded')) !== 'true') await pluginsToggle.click()
          if ((await advancedToggle.getAttribute('aria-expanded')) !== 'true') await advancedToggle.click()
          await page.locator('#sidebar-group-plugins.nav-group__collapse--open').waitFor()
          await page.locator('#sidebar-group-advanced.nav-group__collapse--open').waitFor()
          await capture('sidebar-advanced')
          await advancedToggle.click()
          await pluginsToggle.click()

          // Collapsed rail with the Plugins flyout pinned open.
          await page.locator('.sidebar__collapse-btn').click()
          await page.locator('.sidebar--collapsed').waitFor()
          await page.locator('button[data-nav-group="plugins"]').click()
          await page.locator('#sidebar-popup-plugins').waitFor()
          await capture('sidebar-collapsed')
          await page.keyboard.press('Escape')
          await page.locator('#sidebar-popup-plugins').waitFor({ state: 'hidden', timeout: 3000 })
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
      } finally {
        await page.unroute(routePattern, handlePluginRoutes)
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
