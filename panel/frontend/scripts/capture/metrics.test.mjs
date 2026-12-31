import { expect, it } from 'vitest'
import { popoverViewportProblems, serviceFirstScreenProblems } from './metrics.mjs'

it('detects a partially hidden first service and a clipped filter on the phone', () => {
  const metric = { viewport: { width: 390, height: 1000 }, renderedRows: 40, firstRowTop: 720, firstRowBottom: 844 }
  expect(serviceFirstScreenProblems(metric, 390)).toEqual([])
  expect(serviceFirstScreenProblems({ ...metric, firstRowBottom: 845 }, 390)[0]).toContain('within 844px')

  const selector = '[data-testid="services-saved-views-panel"]'
  const open = { viewportWidth: 390, rects: [{ selector, left: -48, right: 290 }] }
  expect(popoverViewportProblems(open, { width: 390, required: [selector] })[0]).toContain('x=-48..290')
})
