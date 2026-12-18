// First-screen metrics recorded into report.json by capture-ui.mjs.
//
// serviceFirstScreen: opens /services with the default fixtures and the
// default (list) view, then counts the service rows that are completely inside
// the viewport and records where the first row starts. Targets (ADR-5):
// at least 10 complete rows at 1360x1000, and at 390px the first service row
// starts inside the viewport.
import { baseURL, DEV_MOCK_FLAGS_KEY } from './config.mjs'

export const SERVICE_ROWS_MIN_DESKTOP = 10
export const SERVICE_ROWS_DESKTOP_WIDTH = 1360
export const SERVICE_FIRST_ROW_MOBILE_WIDTH = 390

const ROW_SELECTOR = '[data-testid="services-data-table"] [data-testid^="service-row-"]'

export async function measureServiceFirstScreen(page) {
  await page.goto(`${baseURL}/services`, { waitUntil: 'domcontentloaded' })
  // Default fixtures and the default list view, regardless of earlier steps.
  const reset = await page.evaluate(({ flagsKey }) => {
    const changed = localStorage.getItem(flagsKey) != null || localStorage.getItem('nre_services_view_mode') != null
    localStorage.removeItem(flagsKey)
    localStorage.removeItem('nre_services_view_mode')
    return changed
  }, { flagsKey: DEV_MOCK_FLAGS_KEY })
  if (reset) await page.reload({ waitUntil: 'domcontentloaded' })
  await page.locator(ROW_SELECTOR).first().waitFor({ timeout: 20000 })
  await page.waitForTimeout(300)
  await page.evaluate(() => document.fonts.ready)

  return await page.evaluate((selector) => {
    const rows = [...document.querySelectorAll(selector)]
      .filter((el) => /^service-row-\d+$/.test(el.dataset.testid) && el.getClientRects().length)
    const viewportHeight = window.innerHeight
    const visible = rows.filter((el) => {
      const rect = el.getBoundingClientRect()
      return rect.height > 0 && rect.top >= 0 && rect.bottom <= viewportHeight
    })
    const first = rows[0]?.getBoundingClientRect()
    return {
      viewport: { width: window.innerWidth, height: viewportHeight },
      renderedRows: rows.length,
      visibleRows: visible.length,
      firstRowTop: first ? Math.round(first.top) : null,
      firstRowBottom: first ? Math.round(first.bottom) : null,
      firstRowInViewport: Boolean(first && first.top >= 0 && first.top < viewportHeight)
    }
  }, ROW_SELECTOR)
}

// Problems against the targets; empty when the measurement passes.
export function serviceFirstScreenProblems(metric, width) {
  const problems = []
  if (width >= SERVICE_ROWS_DESKTOP_WIDTH && metric.visibleRows < SERVICE_ROWS_MIN_DESKTOP) {
    problems.push(`expected >= ${SERVICE_ROWS_MIN_DESKTOP} complete service rows at ${width}px, got ${metric.visibleRows}`)
  }
  if (width <= SERVICE_FIRST_ROW_MOBILE_WIDTH && !metric.firstRowInViewport) {
    problems.push(`first service row is not inside the viewport at ${width}px (top=${metric.firstRowTop})`)
  }
  return problems
}
