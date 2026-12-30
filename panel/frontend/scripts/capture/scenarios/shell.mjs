// Capture scenario: application shell (avatar menu with appearance and
// language, global help drawer, expanded secondary menus with plugin apps,
// collapsed icon rail flyout, mobile "More" drawer), the theme commands of the
// search palette and the design system preview page.
const THEME_IDS = ['blue', 'green', 'violet', 'orange', 'graphite']

// The navigation follows the chosen mode, not the system: light surfaces in
// light mode, dark ones in dark mode.
async function assertNavigationScheme(page, selector, mode) {
  const channels = await page.locator(selector).first().evaluate((el) => (
    getComputedStyle(el).backgroundColor.match(/[\d.]+/g).slice(0, 3).map(Number)
  ))
  const matches = mode === 'light' ? Math.min(...channels) > 200 : Math.max(...channels) < 80
  if (!matches) throw new Error(`${selector} is rgb(${channels.join(', ')}) in ${mode} mode`)
}

export const steps = [
  {
    name: 'shell',
    order: 110,
    async run({ page, theme, desktop, L, capture, open, closeDialog }) {
      const samplePluginRoutes = [
        { id: 'cloudflare-dns', label: L('多 DNS 凭证', 'Multi-DNS Credentials'), href: '/panel-api/plugins/cloudflare-dns/' },
        { id: 'docker-apps', label: L('Docker 应用', 'Docker Apps'), href: '/panel-api/plugins/docker-apps/' },
        { id: 'l4-tunnel', label: L('四层反向穿透', 'L4 Reverse Tunnel'), href: '/panel-api/plugins/l4-tunnel/' },
        { id: 'shadowsocks', label: L('Shadowsocks 账号', 'Shadowsocks Accounts'), href: '/panel-api/plugins/shadowsocks/' },
        { id: 'waf', label: L('WAF 与 IP 访问控制', 'WAF and IP access'), href: '/panel-api/plugins/waf/' }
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

        // Avatar menu: consolidated theme mode, accent, language, settings, sign out.
        const account = page.locator('[data-testid="topbar-account"]')
        await account.click()
        const menu = page.locator('[data-testid="topbar-account-menu"]')
        await menu.waitFor({ timeout: 5000 })
        await menu.locator('[data-theme-option="light"]').waitFor()
        for (const id of THEME_IDS) await menu.locator(`[data-accent-option="${id}"]`).waitFor()
        await menu.locator('[data-testid="lang-option-en-US"]').waitFor()
        await capture('account-menu')
        await page.keyboard.press('Escape')
        await menu.waitFor({ state: 'hidden', timeout: 3000 })

        // The search palette lists every theme.
        await page.locator('[data-testid="topbar-search"]').click()
        const palette = page.locator('.global-search-panel')
        await palette.locator('input[name="global-search"]').fill('> theme')
        for (const id of THEME_IDS) await palette.locator(`[data-theme-preset="${id}"]`).waitFor({ timeout: 3000 })
        await capture('search-themes')
        await page.keyboard.press('Escape')
        await palette.waitFor({ state: 'hidden', timeout: 3000 })

        // Global help is available from the top bar on every page.
        await page.locator('[data-testid="help-entry-btn"]').click()
        await page.locator('[data-testid="help-drawer"]').waitFor({ timeout: 5000 })
        await capture('help-drawer')
        await closeDialog()

        // Page notes that replaced the "i" icons next to page titles, and the
        // full list of feature notes in the glossary tab.
        await open('/logs', L('日志中心', 'Log Center'))
        await page.locator('[data-testid="help-entry-btn"]').click()
        await page.locator('[data-testid="help-page-notes"]').waitFor({ timeout: 5000 })
        await capture('help-drawer-notes')
        await page.locator('[data-testid="help-tab-glossary"]').click()
        const note = page.locator('[data-testid="help-note-pkiArchive"]')
        await note.locator('summary').click()
        await note.evaluate((el) => el.scrollIntoView({ block: 'center', behavior: 'instant' }))
        await capture('help-drawer-glossary-notes')
        await closeDialog()
        await open('/', L('概览', 'Overview'))

        if (desktop) {
          // Expanded domain-grouped sidebar with 5 plugin apps in their own section.
          await page.locator('#sidebar-group-infrastructure.nav-section__collapse--open').waitFor()
          await page.locator('#sidebar-group-pluginApps.nav-section__collapse--open').waitFor()
          await assertNavigationScheme(page, '.sidebar', theme.mode)
          await assertNavigationScheme(page, '.sidebar__nav-item--active', theme.mode)
          await capture('sidebar-advanced')

          // Keep a visible expand/collapse cue at rest, with extra emphasis on
          // interaction. Search stays in place between list and detail pages.
          const heading = page.locator('[data-nav-group-toggle="observe"]')
          const caretOpacity = () => heading.locator('.nav-section__chevron').evaluate((el) => Number(getComputedStyle(el).opacity))
          const restingOpacity = await caretOpacity()
          if (!(restingOpacity > 0 && restingOpacity < 1)) throw new Error('open sidebar group needs a subdued, visible caret')
          if (await heading.getAttribute('aria-expanded') !== 'true') throw new Error('open sidebar group did not announce its state')
          await heading.hover()
          await page.waitForTimeout(250)
          if (await caretOpacity() !== 1) throw new Error('sidebar caret is missing on hover')
          await heading.focus()
          await page.keyboard.press('Enter')
          await page.locator('#sidebar-group-observe:not(.nav-section__collapse--open)').waitFor({ state: 'attached', timeout: 3000 })
          await page.mouse.move(700, 500)
          await page.locator('[data-testid="topbar-search"]').focus()
          await page.waitForTimeout(250)
          if (await caretOpacity() !== 1) throw new Error('folded sidebar group lost its caret')
          if (await heading.getAttribute('aria-expanded') !== 'false') throw new Error('folded sidebar group did not announce its state')
          await heading.focus()
          await page.keyboard.press('Enter')
          await page.locator('#sidebar-group-observe.nav-section__collapse--open').waitFor()
          const searchLeft = async () => Math.round((await page.locator('[data-testid="topbar-search"]').boundingBox()).x)
          const listLeft = await searchLeft()
          await open('/services/new', L('发布服务', 'Publish Service'))
          if (await searchLeft() !== listLeft) throw new Error('top bar search moved between a list and a nested page')
          await open('/', L('概览', 'Overview'))

          // Collapsed icon rail with the Plugin Apps flyout pinned open.
          await page.locator('.sidebar__collapse-btn').click()
          await page.locator('.sidebar--collapsed').waitFor()
          await page.locator('button[data-nav-group="pluginApps"]').click()
          await page.locator('#sidebar-popup-pluginApps').waitFor()
          await assertNavigationScheme(page, '.sidebar__nav-icon--active', theme.mode)
          await assertNavigationScheme(page, '#sidebar-popup-pluginApps', theme.mode)
          await capture('sidebar-collapsed')
          await page.keyboard.press('Escape')
          await page.locator('#sidebar-popup-pluginApps').waitFor({ state: 'hidden', timeout: 3000 })
          await page.locator('.sidebar__collapse-btn').click()
          await page.locator('.sidebar:not(.sidebar--collapsed)').waitFor()
        } else {
          // Mobile/tablet: bottom bar "More" opens a bottom drawer with every entry.
          await page.locator('[data-testid="bottom-nav-more"]').click()
          const drawer = page.locator('[data-testid="more-drawer"]')
          await drawer.waitFor({ timeout: 5000 })
          await assertNavigationScheme(page, '[data-testid="bottom-nav"]', theme.mode)
          await assertNavigationScheme(page, '[data-testid="more-drawer"]', theme.mode)
          await assertNavigationScheme(page, '.more-sheet__item--active', theme.mode)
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
    async run({ page, L, capture, open, closeDialog, openListMore, closeListMore }) {
      await open('/design-system', L('设计系统样张', 'Design System'))
      await capture('design-system')

      // Shared list toolbar with the "More" menu, and an on-demand field hint.
      const lists = page.locator('[data-ds-section="data"]')
      await lists.evaluate((el) => el.scrollIntoView({ block: 'start', behavior: 'instant' }))
      await openListMore(lists)
      const box = await page.locator('[data-testid="list-more-panel"]').boundingBox()
      const viewport = page.viewportSize()
      if (box.x < 0 || box.y < 0 || box.x + box.width > viewport.width || box.y + box.height > viewport.height) {
        throw new Error('the list "More" menu leaves the viewport')
      }
      await capture('design-system-list-more')
      await closeListMore()
      const hinted = page.locator('[data-ds-section="actions"] .base-field').filter({ has: page.locator('[data-testid="field-hint"]') }).first()
      await hinted.locator('input').focus()
      await page.keyboard.press('Escape')
      await hinted.locator('[data-testid="field-hint"]').waitFor({ state: 'visible', timeout: 2000 })
      await capture('design-system-field-hint')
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
