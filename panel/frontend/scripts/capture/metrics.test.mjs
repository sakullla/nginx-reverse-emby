import { describe, expect, it } from 'vitest'
import { PHONE_VIEWPORT_HEIGHT, serviceFirstScreenProblems } from './metrics.mjs'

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
