// First-screen metrics recorded into report.json by capture-ui.mjs.
//
// serviceFirstScreen: opens /services with healthy services only (DEV mock flag
// allHealthy) and the default (list) view, then counts the service rows that are completely inside
// the viewport and records where the first row starts and ends. Targets (ADR-5,
// raised for R6): at least 14 complete rows at 1360x1000, and at 390px the first service row is
// completely visible - not just its top edge - within the viewport and within
// a real phone screen height (844px, iPhone 12-15) even though the capture
// viewport is taller.
//
// config.mjs is imported lazily so serviceFirstScreenProblems stays a pure
// function that unit tests can import without capture side effects.

export const SERVICE_ROWS_MIN_DESKTOP = 14
export const SERVICE_ROWS_DESKTOP_WIDTH = 1360
export const SERVICE_FIRST_ROW_MOBILE_WIDTH = 390
export const PHONE_VIEWPORT_HEIGHT = 844

const ROW_SELECTOR = '[data-testid="services-data-table"] [data-testid^="service-row-"]'

export async function measureServiceFirstScreen(page) {
  const { baseURL, DEV_MOCK_FLAGS_KEY } = await import('./config.mjs')
  await page.goto(`${baseURL}/services`, { waitUntil: 'domcontentloaded' })
  // The targets apply to rows without problems, in the default list view.
  const previousFlags = await page.evaluate(({ flagsKey }) => {
    const flags = localStorage.getItem(flagsKey)
    localStorage.setItem(flagsKey, JSON.stringify({ allHealthy: true }))
    localStorage.removeItem('nre_services_view_mode')
    return flags
  }, { flagsKey: DEV_MOCK_FLAGS_KEY })
  try {
    await page.reload({ waitUntil: 'domcontentloaded' })
    return await readServiceFirstScreen(page)
  } finally {
    await page.evaluate(({ flagsKey, flags }) => {
      if (flags == null) localStorage.removeItem(flagsKey)
      else localStorage.setItem(flagsKey, flags)
    }, { flagsKey: DEV_MOCK_FLAGS_KEY, flags: previousFlags })
  }
}

async function readServiceFirstScreen(page) {
  await page.locator(ROW_SELECTOR).first().waitFor({ timeout: 20000 })
  await page.waitForTimeout(300)
  await page.evaluate(() => document.fonts.ready)

  return await page.evaluate((selector) => {
    const rows = [...document.querySelectorAll(selector)]
      .filter((el) => /^service-row-\d+$/.test(el.dataset.testid) && el.getClientRects().length)
    const viewportHeight = window.innerHeight
    // The bottom navigation of narrow layouts covers the last rows.
    const nav = document.querySelector('[data-testid="bottom-nav"]')
    const limit = nav?.getClientRects().length ? nav.getBoundingClientRect().top : viewportHeight
    const visible = rows.filter((el) => {
      const rect = el.getBoundingClientRect()
      return rect.height > 0 && rect.top >= 0 && rect.bottom <= limit
    })
    const first = rows[0]?.getBoundingClientRect()
    return {
      viewport: { width: window.innerWidth, height: viewportHeight },
      renderedRows: rows.length,
      visibleRows: visible.length,
      firstRowTop: first ? Math.round(first.top) : null,
      firstRowBottom: first ? Math.round(first.bottom) : null,
      firstRowInViewport: Boolean(first && first.top >= 0 && first.top < viewportHeight),
      firstRowFullyVisible: Boolean(first && first.height > 0 && first.top >= 0 && first.bottom <= viewportHeight)
    }
  }, ROW_SELECTOR)
}

// Problems against the targets; empty when the measurement passes.
export function serviceFirstScreenProblems(metric, width) {
  const problems = []
  if (width >= SERVICE_ROWS_DESKTOP_WIDTH && metric.visibleRows < SERVICE_ROWS_MIN_DESKTOP) {
    problems.push(`expected >= ${SERVICE_ROWS_MIN_DESKTOP} complete service rows at ${width}px, got ${metric.visibleRows}`)
  }
  if (width <= SERVICE_FIRST_ROW_MOBILE_WIDTH) {
    const top = metric.firstRowTop
    const bottom = metric.firstRowBottom
    const viewportHeight = Number(metric.viewport?.height) || PHONE_VIEWPORT_HEIGHT
    const limit = Math.min(viewportHeight, PHONE_VIEWPORT_HEIGHT)
    if (top == null || bottom == null) {
      problems.push(`no service row rendered at ${width}px`)
    } else if (top < 0 || bottom > limit || bottom <= top) {
      problems.push(`first service row is not completely visible within ${limit}px at ${width}px (top=${top}, bottom=${bottom})`)
    }
  }
  return problems
}

// The services toolbar shows search, category, filters, list/card view switch
// and "More" (one line on wide screens), and the list at most five columns.
export const SERVICE_TOOLBAR_MAX_CONTROLS = 5
export const SERVICE_LIST_MAX_COLUMNS = 5
export const SERVICE_TOOLBAR_ONE_LINE_WIDTH = 900

export async function measureServiceToolbar(page) {
  return await page.evaluate(() => {
    const shown = (el) => {
      const rect = el.getBoundingClientRect()
      return rect.width > 1 && rect.height > 1 && getComputedStyle(el).visibility !== 'hidden'
    }
    const groups = '.filter-toolbar__search, [role="radiogroup"]'
    const bar = document.querySelector('[data-testid="services-filters"] .filter-toolbar__bar')
    const controls = [...(bar?.querySelectorAll(`${groups}, button, a, input, select`) || [])]
      .filter((el) => shown(el) && !el.parentElement.closest(groups))
    const middles = controls.map((el) => {
      const rect = el.getBoundingClientRect()
      return rect.top + rect.height / 2
    })
    const header = document.querySelector('[data-testid="services-list-columns"]')
    return {
      controls: controls.length,
      oneLine: middles.length > 0 && Math.max(...middles) - Math.min(...middles) < 8,
      columns: header ? [...header.children].filter(shown).length : 0
    }
  })
}

// Problems against the limits; empty when the measurement passes.
export function serviceToolbarProblems(metric, width) {
  const problems = []
  if (!metric.controls) problems.push(`no services toolbar rendered at ${width}px`)
  if (metric.controls > SERVICE_TOOLBAR_MAX_CONTROLS) {
    problems.push(`expected <= ${SERVICE_TOOLBAR_MAX_CONTROLS} toolbar controls at ${width}px, got ${metric.controls}`)
  }
  if (width >= SERVICE_TOOLBAR_ONE_LINE_WIDTH) {
    if (metric.controls && !metric.oneLine) problems.push(`the services toolbar wraps at ${width}px`)
    if (metric.columns < 1 || metric.columns > SERVICE_LIST_MAX_COLUMNS) {
      problems.push(`expected 1..${SERVICE_LIST_MAX_COLUMNS} list columns at ${width}px, got ${metric.columns}`)
    }
  }
  return problems
}

// Open popovers (menus, pickers, panels, tips) must stay inside the viewport
// horizontally. The capture overflow check misses content pushed off the left
// edge (it does not grow scrollWidth), so scenarios measure the rects of their
// open popovers with measurePopoverRects and check them with
// popoverViewportProblems.

// Bounding rects of the visible elements matching each selector.
export async function measurePopoverRects(page, selectors) {
  return await page.evaluate((list) => {
    const rects = []
    for (const selector of list) {
      for (const el of document.querySelectorAll(selector)) {
        if (!el.getClientRects().length) continue
        const style = getComputedStyle(el)
        if (style.visibility === 'hidden' || style.display === 'none') continue
        const rect = el.getBoundingClientRect()
        if (!rect.width || !rect.height) continue
        rects.push({ selector, left: Math.round(rect.left * 10) / 10, right: Math.round(rect.right * 10) / 10 })
      }
    }
    return { viewportWidth: window.innerWidth, rects }
  }, selectors)
}

// Problems for rects outside 0..viewportWidth (0.5px rounding tolerance);
// empty when every popover fits. `missing` lists selectors that must be open.
export function popoverViewportProblems(measure, { name = 'popover', width, required = [] } = {}) {
  const problems = []
  const viewportWidth = Number(measure?.viewportWidth) || Number(width) || 0
  const rects = Array.isArray(measure?.rects) ? measure.rects : []
  for (const selector of required) {
    if (!rects.some((rect) => rect.selector === selector)) {
      problems.push(`${name}: expected an open ${selector} at ${width ?? viewportWidth}px`)
    }
  }
  for (const rect of rects) {
    if (rect.left < -0.5 || rect.right > viewportWidth + 0.5) {
      problems.push(`${name}: ${rect.selector} spans x=${rect.left}..${rect.right} outside the 0..${viewportWidth} viewport`)
    }
  }
  return problems
}

// Long tasks (PerformanceObserver "longtask", ≥50ms main-thread blocks) are
// reported to the capture through the `__nreRecordLongTask` binding so they
// survive navigations inside a step. Passed to context.addInitScript.
export function installLongTaskObserver() {
  if (typeof PerformanceObserver === 'undefined' || window.__nreLongTaskObserver) return
  try {
    const observer = new PerformanceObserver((list) => {
      const report = window.__nreRecordLongTask
      if (typeof report !== 'function') return
      for (const entry of list.getEntries()) {
        const pending = report({ name: entry.name, startTime: Math.round(entry.startTime), duration: Math.round(entry.duration), path: location.pathname })
        if (pending && typeof pending.catch === 'function') pending.catch(() => {})
      }
    })
    observer.observe({ type: 'longtask', buffered: true })
    window.__nreLongTaskObserver = observer
  } catch {
    // longtask entries are unsupported in this browser; nothing to record.
  }
}
