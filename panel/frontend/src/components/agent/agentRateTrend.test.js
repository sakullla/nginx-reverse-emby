// @vitest-environment node

import { expect, it } from 'vitest'
import { nextRateSamples, ratePaths } from './agentRateTrend'

const sample = (seconds, rx = 200, tx = 50) => ({
  rate_available: true,
  rate_window_seconds: 5,
  rate_calculated_at: new Date(seconds * 1000).toISOString(),
  rx_bytes_per_second: rx,
  tx_bytes_per_second: tx
})

it('uses the network measurement time and the same rate scale for both directions', () => {
  let samples = nextRateSamples([], sample(0))
  expect(ratePaths(samples)).toBeNull()
  expect(nextRateSamples(samples, sample(0, 999))).toBe(samples)
  samples = nextRateSamples(samples, sample(2, 100, 0))
  samples = nextRateSamples(samples, sample(10, 50, 50))
  expect(ratePaths(samples)).toEqual({
    peakRx: 200,
    peakTx: 50,
    seconds: 10,
    rx: '1.0,2.0 18.6,12.0 89.0,17.0',
    tx: '1.0,17.0 18.6,22.0 89.0,17.0'
  })
  expect(nextRateSamples(samples, sample(6))).toBe(samples)
})

it('drops unavailable measurements and never joins samples across an interruption', () => {
  const first = nextRateSamples([], sample(0))
  for (const network of [
    null,
    sample(5, null),
    sample(5, 1, NaN),
    { ...sample(5), rate_available: false },
    { ...sample(5), rate_calculated_at: '' }
  ]) expect(nextRateSamples(first, network)).toEqual([])
  const afterPause = nextRateSamples(first, sample(40, 0, 0))
  expect(afterPause).toHaveLength(1)
  expect(ratePaths(nextRateSamples(afterPause, sample(45, 0, 0)))).toMatchObject({
    peakRx: 0, peakTx: 0, rx: '1.0,22.0 89.0,22.0'
  })
})

it('keeps a bounded window even on a long-running monitor', () => {
  let samples = []
  for (let i = 0; i < 500; i++) samples = nextRateSamples(samples, sample(i))
  expect(samples).toHaveLength(30)
  for (let i = 1; i < 30; i++) {
    samples = nextRateSamples(samples, { ...sample(499 + i * 20), rate_window_seconds: 20 })
  }
  expect(samples).toHaveLength(16)
  expect(ratePaths(samples).seconds).toBe(300)
})
