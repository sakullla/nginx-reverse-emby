import { describe, expect, it } from 'vitest'
import { PHONE_VIEWPORT_HEIGHT, popoverViewportProblems, serviceFirstScreenProblems, serviceToolbarProblems } from './metrics.mjs'

const metric = (overrides = {}) => ({
  viewport: { width: 390, height: 1000 },
  renderedRows: 40,
  visibleRows: 6,
  firstRowTop: 400,
  firstRowBottom: 540,
  ...overrides
})

describe('serviceFirstScreenProblems', () => {
  it('passes when the first row is completely visible on a phone-height screen at 390px', () => {
    expect(serviceFirstScreenProblems(metric(), 390)).toEqual([])
  })

  it('fails when only the top edge of the first row is inside the viewport at 390px', () => {
    const problems = serviceFirstScreenProblems(metric({ viewport: { width: 390, height: 844 }, firstRowTop: 800, firstRowBottom: 940 }), 390)
    expect(problems).toHaveLength(1)
    expect(problems[0]).toContain('not completely visible')
  })

  it('checks against a real phone height even when the capture viewport is taller', () => {
    expect(PHONE_VIEWPORT_HEIGHT).toBe(844)
    const problems = serviceFirstScreenProblems(metric({ firstRowTop: 760, firstRowBottom: 900 }), 390)
    expect(problems[0]).toContain('within 844px')
  })

  it('uses the capture viewport when it is shorter than a phone', () => {
    const problems = serviceFirstScreenProblems(metric({ viewport: { width: 390, height: 700 }, firstRowTop: 600, firstRowBottom: 740 }), 390)
    expect(problems[0]).toContain('within 700px')
  })

  it('fails when the first row starts above the viewport or no row rendered', () => {
    expect(serviceFirstScreenProblems(metric({ firstRowTop: -10, firstRowBottom: 120 }), 390)).toHaveLength(1)
    expect(serviceFirstScreenProblems(metric({ firstRowTop: null, firstRowBottom: null }), 390)[0]).toContain('no service row')
  })

  it('requires at least 14 complete rows at 1360px and ignores the mobile rule there', () => {
    expect(serviceFirstScreenProblems(metric({ viewport: { width: 1360, height: 1000 }, visibleRows: 14, firstRowTop: 300, firstRowBottom: 340 }), 1360)).toEqual([])
    expect(serviceFirstScreenProblems(metric({ viewport: { width: 1360, height: 1000 }, visibleRows: 15, firstRowTop: 300, firstRowBottom: 340 }), 1360)).toEqual([])
    expect(serviceFirstScreenProblems(metric({ viewport: { width: 1360, height: 1000 }, visibleRows: 13 }), 1360)[0]).toContain('>= 14')
  })

  it('enforces the exact 844px phone-height boundary at 390px', () => {
    expect(serviceFirstScreenProblems(metric({ firstRowTop: 720, firstRowBottom: 844 }), 390)).toEqual([])
    expect(serviceFirstScreenProblems(metric({ firstRowTop: 720, firstRowBottom: 845 }), 390)[0]).toContain('within 844px')
  })

  it('has no density row-count failures at intermediate widths (900px / 1024px)', () => {
    expect(serviceFirstScreenProblems(metric({ visibleRows: 0, firstRowTop: 2000, firstRowBottom: 2100 }), 900)).toEqual([])
    expect(serviceFirstScreenProblems(metric({ viewport: { width: 1024, height: 1000 }, visibleRows: 8, firstRowTop: 280, firstRowBottom: 336 }), 1024)).toEqual([])
  })
})

describe('serviceToolbarProblems', () => {
  const toolbar = (overrides = {}) => ({ controls: 5, oneLine: true, columns: 5, ...overrides })

  it('passes with up to five controls on one line and five columns', () => {
    expect(serviceToolbarProblems(toolbar(), 1360)).toEqual([])
    expect(serviceToolbarProblems(toolbar({ controls: 4, columns: 4 }), 900)).toEqual([])
  })

  it('fails on an extra control at every width and on a missing toolbar', () => {
    expect(serviceToolbarProblems(toolbar({ controls: 6 }), 1360)[0]).toContain('<= 5 toolbar controls')
    expect(serviceToolbarProblems(toolbar({ controls: 6 }), 390)).toHaveLength(1)
    expect(serviceToolbarProblems(toolbar({ controls: 0, oneLine: false }), 1360)[0]).toContain('no services toolbar')
  })

  it('fails on a wrapped toolbar or a sixth column on wide screens only', () => {
    expect(serviceToolbarProblems(toolbar({ oneLine: false }), 900)[0]).toContain('wraps')
    expect(serviceToolbarProblems(toolbar({ columns: 6 }), 1360)[0]).toContain('list columns')
    expect(serviceToolbarProblems(toolbar({ oneLine: false, columns: 0 }), 390)).toEqual([])
  })
})

describe('popoverViewportProblems', () => {
  const panel = '[data-testid="services-saved-views-panel"]'

  it('passes when every open popover is inside 0..viewport width', () => {
    expect(popoverViewportProblems({ viewportWidth: 390, rects: [{ selector: panel, left: 16, right: 354 }] }, { width: 390, required: [panel] })).toEqual([])
    expect(popoverViewportProblems({ viewportWidth: 390, rects: [{ selector: panel, left: 0, right: 390 }] }, { width: 390 })).toEqual([])
  })

  it('fails a panel cut off at the left edge (the T7-A4 saved-views regression)', () => {
    const problems = popoverViewportProblems({ viewportWidth: 390, rects: [{ selector: panel, left: -48, right: 290 }] }, { name: 'services-saved-views', width: 390 })
    expect(problems).toHaveLength(1)
    expect(problems[0]).toContain('x=-48..290')
    expect(problems[0]).toContain('services-saved-views')
  })

  it('fails a panel overflowing the right edge and tolerates sub-pixel rounding', () => {
    expect(popoverViewportProblems({ viewportWidth: 390, rects: [{ selector: panel, left: 60, right: 398 }] }, { width: 390 })).toHaveLength(1)
    expect(popoverViewportProblems({ viewportWidth: 390, rects: [{ selector: panel, left: -0.4, right: 390.4 }] }, { width: 390 })).toEqual([])
  })

  it('reports a required popover that is not open', () => {
    expect(popoverViewportProblems({ viewportWidth: 390, rects: [] }, { width: 390, required: [panel] })[0]).toContain('expected an open')
  })
})
