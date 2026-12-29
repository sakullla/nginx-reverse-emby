// Page helpers shared by every scenario. One helper set per browser context.
import path from 'node:path'
import { baseURL, DEV_MOCK_FLAGS_KEY, isEnglishLocale, L, outDir } from './config.mjs'
import { json } from './fixtures.mjs'
import { findNestedBoxes } from './nested-boxes.mjs'

export function createHelpers({ page, theme, width, failures, overlayBoxes = [] }) {
  const desktop = width >= 1024

  async function settle() {
    // Let lazy route modules mount before checking their loading indicators.
    await page.waitForTimeout(500)
    await page.waitForFunction(() => {
      const busy = document.querySelectorAll('.spinner, .skeleton, [class*="skeleton"], [data-testid="traffic-trend-loading"]')
      // Static showcases (e.g. the design system page) mark permanent placeholders.
      // Charts with defer-until-visible intentionally stay in their loading placeholder
      // while completely below the viewport until scrolled into view.
      return [...busy].every((el) => {
        if (!el.getClientRects().length || el.closest('[data-capture-ignore-busy]')) return true
        if (el.matches('[data-testid="traffic-trend-loading"]')) {
          const rect = el.getBoundingClientRect()
          if (rect.top >= window.innerHeight || rect.bottom <= 0) return true
        }
        return false
      })
    }, undefined, { timeout: 8000 })
    // ApexCharts mounts its canvas before painting the series; wait until each
    // chart host has painted marks (or legitimately shows its empty state).
    await page.waitForFunction(() => {
      const hosts = [...document.querySelectorAll('.traffic-trend-chart')]
      return hosts.every((host) => {
        if (host.querySelector('[data-testid="traffic-trend-loading"]')) return false
        if (host.querySelector('[data-testid="traffic-trend-empty"]')) return true
        const canvas = host.querySelector('.apexcharts-canvas')
        return Boolean(canvas && canvas.querySelector('.apexcharts-series path, .apexcharts-series rect'))
      })
    }, undefined, { timeout: 5000 }).catch(() => {})
    await page.evaluate(() => document.fonts.ready)
  }

  async function capture(name) {
    await settle()
    await page.evaluate(({ mode, accent }) => {
      document.documentElement.dataset.theme = mode
      document.documentElement.dataset.accent = accent
    }, { mode: theme.mode, accent: theme.accent })
    const file = path.join(outDir, `${name}-${theme.slug}-${width}.png`)
    await page.screenshot({ path: file, animations: 'disabled' })
    const over = await page.evaluate(() => [...document.querySelectorAll('main, section, article, input, textarea, select, button, table')]
      .filter((el) => el.getClientRects().length && el.getBoundingClientRect().right > window.innerWidth + 1)
      .slice(0, 8)
      .map((el) => ({ tag: el.tagName, text: (el.textContent || '').replace(/\s+/g, ' ').trim().slice(0, 80) })))
    if (over.length) failures.push({ name, theme: theme.slug, width, over })
    const boxes = await findNestedBoxes(page)
    overlayBoxes.push(...boxes.map((box) => ({ name, theme: theme.slug, width, ...box })))
    // The "-end" shot shows the end of the open dialog or drawer, or else of the page.
    const scrolled = await page.evaluate(() => {
      const scrolls = (node) => node.scrollHeight > node.clientHeight + 40 && /auto|scroll/.test(getComputedStyle(node).overflowY)
      const overlay = [...document.querySelectorAll('[aria-modal="true"]')].filter((node) => node.getClientRects().length).at(-1)
      const el = overlay
        ? [overlay, ...overlay.querySelectorAll('*')].filter((node) => scrolls(node) && node.clientHeight > 160)
            .sort((a, b) => b.clientHeight * b.clientWidth - a.clientHeight * a.clientWidth)[0]
        : document.querySelector('.app-shell .content')
      if (!el || el.scrollHeight <= el.clientHeight + 40) return false
      window.__nreCaptureScroll = { el, top: overlay ? el.scrollTop : 0 }
      el.scrollTop = el.scrollHeight
      return true
    })
    if (scrolled) {
      await page.waitForTimeout(80)
      const endFile = path.join(outDir, `${name}-end-${theme.slug}-${width}.png`)
      await page.screenshot({ path: endFile, animations: 'disabled' })
      await page.evaluate(() => {
        const { el, top } = window.__nreCaptureScroll
        el.scrollTop = top
      })
    }
    console.log(file)
  }

  async function open(urlPath, readyText) {
    await page.goto(`${baseURL}${urlPath}`, { waitUntil: 'domcontentloaded' })
    await page.locator('main').getByText(readyText, { exact: false }).filter({ visible: true }).first().waitFor({ timeout: 20000 })
  }

  async function chooseLocalAgent() {
    const all = page.getByRole('button', { name: L('全部节点', 'All Nodes') })
    if (!(await all.count())) return
    await all.first().click()
    await page.getByRole('option', { name: isEnglishLocale ? /Local Agent|本机 Agent/ : /本机 Agent/ }).click()
  }

  async function chooseAllAgents() {
    const trigger = page.locator('.agent-search-select__trigger').first()
    if (!(await trigger.count())) return
    const allLabel = L('全部节点', 'All Nodes')
    if ((await trigger.textContent()).includes(allLabel)) return
    await trigger.click()
    await page.getByRole('option', { name: allLabel }).click()
    await trigger.filter({ hasText: allLabel }).waitFor({ timeout: 4000 })
  }

  const visibleMenu = () => page.locator('[data-testid="base-action-menu-panel"]:visible')

  async function openFirstMoreMenu(scope) {
    await scope.getByTitle(L('更多操作', 'More actions')).first().click()
    await visibleMenu().first().waitFor({ timeout: 4000 })
  }

  async function closeMenu() {
    await page.keyboard.press('Escape')
    await visibleMenu().first().waitFor({ state: 'hidden', timeout: 2000 }).catch(() => {})
  }

  // The "More" menu at the end of a list toolbar (components/common/ListMoreMenu.vue).
  const listMorePanel = () => page.locator('[data-testid="list-more-panel"]')

  async function openListMore(scope = page) {
    const trigger = scope.locator('[data-testid="list-more-trigger"]:visible').first()
    await trigger.scrollIntoViewIfNeeded()
    await page.waitForTimeout(120)
    await trigger.click()
    await listMorePanel().waitFor({ timeout: 4000 })
  }

  async function closeListMore() {
    await page.keyboard.press('Escape')
    await listMorePanel().waitFor({ state: 'hidden', timeout: 2000 })
  }

  // Pick one entry: 'bulk', 'view-<value>', 'sort-<value>', 'order-<value>' or 'item-<id>'.
  async function chooseListMore(entry, scope = page) {
    await openListMore(scope)
    await listMorePanel().locator(`[data-testid="list-more-${entry}"]`).click()
    await listMorePanel().waitFor({ state: 'hidden', timeout: 2000 })
  }

  // Enter bulk mode, select the first two rows, capture, then exit. Pages with
  // the "More" menu have no toggle of their own; pass '' as toggleTestId.
  async function captureBulk(name, toggleTestId, checkboxSelector) {
    const toggle = toggleTestId ? page.locator(`[data-testid="${toggleTestId}"]:visible`) : null
    if (toggle && await toggle.count()) await toggle.first().click()
    else await chooseListMore('bulk')
    const boxes = page.locator(checkboxSelector)
    await boxes.first().waitFor({ timeout: 4000 })
    await boxes.nth(0).check()
    await boxes.nth(1).check()
    await page.getByRole('toolbar', { name: L('批量操作', 'Bulk actions') }).waitFor({ timeout: 4000 })
    await capture(name)
    await page.getByRole('toolbar', { name: L('批量操作', 'Bulk actions') }).locator('[data-bulk-action="cancel"]').click()
    await boxes.first().waitFor({ state: 'detached', timeout: 4000 })
  }

  // DEV mock scenario switches (src/api/devMocks/areas/_scenarios.js):
  // emptyServices, allHealthy, singleNode. The fixtures read the flags once
  // when they are built, so the page is reloaded (or `urlPath` opened) after
  // writing them. Pass {} to restore the default fixtures. Flags persist in
  // this browser context until changed, so scenarios should reset them;
  // prefer withMockFlags() which always does.
  async function setMockFlags(flags = {}, { reload = true, urlPath = '' } = {}) {
    // A filtered run can start directly with an empty or healthy dashboard.
    // about:blank has no storage origin until the first navigation.
    if (page.url() === 'about:blank') {
      await page.goto(baseURL + (urlPath || '/'), { waitUntil: 'domcontentloaded' })
    }
    const active = Object.fromEntries(Object.entries(flags || {}).filter(([, value]) => value != null && value !== false))
    await page.evaluate(({ key, value }) => {
      if (value) localStorage.setItem(key, value)
      else localStorage.removeItem(key)
    }, { key: DEV_MOCK_FLAGS_KEY, value: Object.keys(active).length ? JSON.stringify(active) : '' })
    if (urlPath) {
      await page.goto(`${baseURL}${urlPath}`, { waitUntil: 'domcontentloaded' })
    } else if (reload) {
      await page.reload({ waitUntil: 'domcontentloaded' })
    }
  }

  async function clearMockFlags(options = {}) {
    await setMockFlags({}, options)
  }

  // Run `fn` with the given flags, then restore the default fixtures (without
  // a reload: the next open() navigates anyway).
  async function withMockFlags(flags, fn, { urlPath = '' } = {}) {
    await setMockFlags(flags, { urlPath })
    try {
      return await fn()
    } finally {
      await setMockFlags({}, { reload: false })
    }
  }

  async function closeDialog() {
    const dialog = page.getByRole('dialog').last()
    if (!(await dialog.isVisible().catch(() => false))) return
    await page.keyboard.press('Escape')
    try {
      await dialog.waitFor({ state: 'hidden', timeout: 1200 })
      return
    } catch {
      // Modals with closeOnClickModal=false and no beforeClose intentionally ignore Escape.
    }
    const closeBtn = dialog.getByRole('button', { name: L('关闭', 'Close') }).first()
    if (await closeBtn.isVisible().catch(() => false)) {
      await closeBtn.click()
    }
    await dialog.waitFor({ state: 'hidden', timeout: 4000 }).catch(() => {})
  }

  return {
    page,
    theme,
    width,
    desktop,
    L,
    isEnglishLocale,
    json,
    settle,
    capture,
    open,
    chooseLocalAgent,
    chooseAllAgents,
    visibleMenu,
    openFirstMoreMenu,
    closeMenu,
    openListMore,
    closeListMore,
    chooseListMore,
    captureBulk,
    closeDialog,
    setMockFlags,
    clearMockFlags,
    withMockFlags
  }
}
