// @vitest-environment node

import { describe, expect, it } from 'vitest'
import {
  alignSeriesByPosition,
  computeNiceByteAxis,
  dateInputToRFC3339,
  hostTotalForLast24h,
  previousPeriodRange
} from './trafficTrendHelpers.mjs'

describe('trafficTrendHelpers', () => {
  it('converts date input values to RFC3339 range boundaries', () => {
    expect(dateInputToRFC3339('2026-05-04')).toBe('2026-05-04T00:00:00.000Z')
    expect(dateInputToRFC3339('2026-05-04', true)).toBe('2026-05-04T23:59:59.999Z')
    expect(dateInputToRFC3339('')).toBe('')
  })

  it('computes previous period boundaries in RFC3339 format', () => {
    expect(previousPeriodRange('2026-05-04', '2026-05-10')).toEqual({
      from: '2026-04-27T00:00:00.000Z',
      to: '2026-05-03T23:59:59.999Z'
    })
  })

  it('compares complete billing cycles across months of unequal lengths', () => {
    expect(previousPeriodRange('2024-03-01', '2024-03-31', 'month')).toEqual({
      from: '2024-02-01T00:00:00.000Z',
      to: '2024-02-29T23:59:59.999Z'
    })
    expect(previousPeriodRange('2026-01-13', '2026-02-06', 'month', 15)).toEqual({
      from: '2025-10-15T00:00:00.000Z',
      to: '2025-12-14T23:59:59.999Z'
    })
    expect(previousPeriodRange('2026-03-02', '2026-03-01', 'month', 15)).toEqual({ from: '', to: '' })
  })

  it('aligns comparison series by bucket position instead of timestamp equality', () => {
    const current = [
      { bucket_start: '2026-05-04T00:00:00Z' },
      { bucket_start: '2026-05-05T00:00:00Z' }
    ]
    const previous = [
      { bucket_start: '2026-04-28T00:00:00Z', accounted_bytes: 100 },
      { bucket_start: '2026-04-29T00:00:00Z', accounted_bytes: 200 }
    ]

    expect(alignSeriesByPosition(current, previous)).toEqual([100, 200])
  })

  it('sums only host trend points from the last 24 hours', () => {
    const now = new Date('2026-05-04T12:00:00.000Z')
    const points = [
      { bucket_start: '2026-05-03T11:00:00.000Z', accounted_bytes: 100 },
      { bucket_start: '2026-05-03T12:00:00.000Z', accounted_bytes: 200 },
      { bucket_start: '2026-05-04T00:00:00.000Z', accounted_bytes: 300 }
    ]

    expect(hostTotalForLast24h(points, now)).toBe(500)
  })

  it('computes clean binary byte axis steps without non-round MiB/GiB fractions', () => {
    const MiB = 1024 ** 2
    const GiB = 1024 ** 3
    const TiB = 1024 ** 4

    expect(computeNiceByteAxis(143_100_000, 4)).toEqual({
      max: 200 * MiB,
      tickAmount: 4,
      step: 50 * MiB
    })
    expect(computeNiceByteAxis(143_100_000, 3)).toEqual({
      max: 150 * MiB,
      tickAmount: 3,
      step: 50 * MiB
    })
    expect(computeNiceByteAxis(1024 * MiB, 4)).toEqual({
      max: 1 * GiB,
      tickAmount: 4,
      step: 256 * MiB
    })
    expect(computeNiceByteAxis(1.5 * GiB, 4)).toEqual({
      max: 2 * GiB,
      tickAmount: 4,
      step: 512 * MiB
    })
    expect(computeNiceByteAxis(3 * GiB, 4)).toEqual({
      max: 4 * GiB,
      tickAmount: 4,
      step: 1 * GiB
    })
    expect(computeNiceByteAxis(1000, 4)).toEqual({
      max: 1000,
      tickAmount: 4,
      step: 250
    })
    expect(computeNiceByteAxis(5, 4)).toEqual({
      max: 8,
      tickAmount: 4,
      step: 2
    })
    for (const unit of [1024 ** 5, 1024 ** 6]) {
      expect(computeNiceByteAxis(3 * unit, 4)).toEqual({ max: 4 * unit, tickAmount: 4, step: unit })
    }
    expect(computeNiceByteAxis(3 * TiB, 4)).toEqual({
      max: 4 * TiB,
      tickAmount: 4,
      step: 1 * TiB
    })
    expect(computeNiceByteAxis(0, 4)).toEqual({
      max: undefined,
      tickAmount: 4,
      step: 0
    })
    expect(computeNiceByteAxis(-100, 3)).toEqual({
      max: undefined,
      tickAmount: 3,
      step: 0
    })
    expect(computeNiceByteAxis(Number.NaN)).toEqual({
      max: undefined,
      tickAmount: 4,
      step: 0
    })
  })
})
