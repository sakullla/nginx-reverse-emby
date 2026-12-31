import { expect, it } from 'vitest'
import { keepScreenshot, screenshotNames } from './screenshots.mjs'

it('keeps representative desktop and phone states within the bilingual capture budget', () => {
  const planned = []
  for (const english of [false, true]) {
    for (const width of [1360, 900, 390]) {
      for (const mode of ['light', 'dark']) {
        for (const name of screenshotNames) {
          if (keepScreenshot(name, { english, width, mode })) planned.push(name)
        }
      }
    }
  }
  expect(planned.length).toBeLessThan(500)
  expect(planned.filter(name => name === 'services-list')).toHaveLength(12)
  expect(planned.filter(name => name === 'services-bulk-disable-failed')).toHaveLength(4)
  expect(planned.filter(name => name === 'service-delete-modal')).toHaveLength(2)

  const tablet = { english: true, width: 900, mode: 'dark' }
  expect(keepScreenshot('intermediate', tablet)).toBe(false)
  expect(keepScreenshot('intermediate', { ...tablet, focused: true })).toBe(true)
})
