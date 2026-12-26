// @vitest-environment node

import { describe, it, expect } from 'vitest'
import {
  usagePercent,
  dailyBudget,
  quotaColorThreshold,
  formatPercentage,
  formatQuota,
  formatRetentionHint,
  summaryBucketForObject,
  summarizeTrafficUsage,
  agentTrafficBytes
} from './trafficStats.js'

describe('formatQuota', () => {
  it('falls back to the Chinese unlimited label when no quota is set', () => {
    expect(formatQuota(null)).toBe('无限制')
    expect(formatQuota(undefined)).toBe('无限制')
    expect(formatQuota(1024 ** 3)).toBe('1.00 GiB')
  })
})

describe('formatRetentionHint', () => {
  it('keeps day-based retention readable without collapsing to zero months', () => {
    expect(formatRetentionHint(180, 'days')).toBe('约 6 个月')
    expect(formatRetentionHint(15, 'days')).toBe('约 15 天')
  })

  it('converts month-based retention to days or years and never reports zero', () => {
    expect(formatRetentionHint(3, 'months')).toBe('约 90 天')
    expect(formatRetentionHint(24, 'months')).toBe('约 2 年')
    expect(formatRetentionHint(6, 'months')).toBe('约 180 天')
  })

  it('uses the empty label for the permanent retention case', () => {
    expect(formatRetentionHint(null, 'months', '永久保留')).toBe('永久保留')
    expect(formatRetentionHint('', 'months', '永久保留')).toBe('永久保留')
    expect(formatRetentionHint(0, 'months', '永久保留')).toBe('永久保留')
  })

  it('omits the hint for other empty or invalid values', () => {
    expect(formatRetentionHint('', 'days')).toBe('')
    expect(formatRetentionHint(undefined, 'months')).toBe('')
  })
})

describe('summaryBucketForObject', () => {
  const summary = {
    http_rules: [{ scope_id: '7', accounted_bytes: 3072 }],
    l4_rules: [{ scope_id: '9', accounted_bytes: 12288 }],
    relay_listeners: [{ scope_id: '11', accounted_bytes: 49152 }]
  }

  it.each([
    ['http_rules', 7, 3072],
    ['l4_rules', '9', 12288],
    ['relay_listeners', 11, 49152]
  ])('selects %s usage by normalized resource id', (mapName, id, accountedBytes) => {
    expect(summaryBucketForObject(summary, mapName, id)?.accounted_bytes).toBe(accountedBytes)
  })
})

describe('agentTrafficBytes', () => {
  const hostGib = 20 * 1024 ** 3
  const groupGib = 360 * 1024 ** 3

  it('prefers this agent accounted_bytes over group used_bytes', () => {
    expect(agentTrafficBytes({
      used_bytes: groupGib,
      accounted_bytes: hostGib,
      host_total: { accounted_bytes: hostGib, rx_bytes: hostGib / 2, tx_bytes: hostGib / 2 }
    })).toBe(hostGib)
  })

  it('falls back to host_total when accounted_bytes is absent', () => {
    expect(agentTrafficBytes({
      used_bytes: groupGib,
      host_total: { accounted_bytes: hostGib }
    })).toBe(hostGib)
  })

  it('falls back to used_bytes when agent accounted fields are absent', () => {
    expect(agentTrafficBytes({ used_bytes: 300 })).toBe(300)
  })

  it('keeps a real zero accounted total instead of substituting group used_bytes', () => {
    expect(agentTrafficBytes({
      used_bytes: groupGib,
      accounted_bytes: 0
    })).toBe(0)
  })
})

describe('summarizeTrafficUsage', () => {
  it('distinguishes missing measurements, unlimited nodes and a zero-byte limit', () => {
    expect(summarizeTrafficUsage([])).toBeNull()
    expect(summarizeTrafficUsage(null)).toBeNull()
    expect(summarizeTrafficUsage([{ used_bytes: 42, quota_bytes: null }])).toMatchObject({
      used: 42, limited: 0, remaining: null, quota: null, percent: null, mixed: false
    })
    expect(summarizeTrafficUsage([{ used_bytes: 0, quota_bytes: 0 }])).toMatchObject({
      used: 0, remaining: 0, quota: 0, percent: 0, exceeded: 0
    })
    expect(summarizeTrafficUsage([{ used_bytes: 1, quota_bytes: 0 }])).toMatchObject({
      remaining: 0, percent: 100, exceeded: 1
    })
  })

  it('uses only capped nodes for percentages and sums their individual remaining budgets', () => {
    const result = summarizeTrafficUsage([
      { used_bytes: 5000, quota_bytes: null },
      { used_bytes: 150, quota_bytes: 100 },
      { used_bytes: 20, quota_bytes: 200, remaining_bytes: 120 },
      { used_bytes: 30, quota_bytes: 100, remaining_bytes: null }
    ])
    expect(result).toEqual({
      used: 5200, limitedUsed: 200, limited: 3, quota: 400,
      remaining: 190, mixed: true, exceeded: 1, percent: 50
    })
  })
})

describe('usagePercent', () => {
  it('returns null for unlimited quota', () => {
    expect(usagePercent(100, null)).toBeNull()
  })
  it('treats zero quota as a real quota', () => {
    expect(usagePercent(0, 0)).toBe(0)
    expect(usagePercent(100, 0)).toBe(100)
  })
  it('computes percentage correctly', () => {
    expect(usagePercent(50, 100)).toBe(50)
    expect(usagePercent(120, 100)).toBe(100)
  })
})

describe('dailyBudget', () => {
  it('returns null for unlimited quota', () => {
    expect(dailyBudget(null, 30)).toBeNull()
  })
  it('divides quota by days', () => {
    expect(dailyBudget(3000, 30)).toBe(100)
  })
})

describe('quotaColorThreshold', () => {
  it('returns success below 70', () => {
    expect(quotaColorThreshold(50)).toBe('success')
  })
  it('returns warning at 70-89', () => {
    expect(quotaColorThreshold(75)).toBe('warning')
  })
  it('returns danger at 90+', () => {
    expect(quotaColorThreshold(95)).toBe('danger')
  })
  it('returns neutral for non-finite', () => {
    expect(quotaColorThreshold(null)).toBe('neutral')
  })
})

describe('formatPercentage', () => {
  it('formats finite numbers', () => {
    expect(formatPercentage(75)).toBe('75%')
    expect(formatPercentage(usagePercent(0, 1000))).toBe('0%')
    expect(formatPercentage(usagePercent(1, 1000))).toBe('<1%')
    expect(formatPercentage(usagePercent(999, 1000))).toBe('>99%')
    expect(formatPercentage(usagePercent(1000, 1000))).toBe('100%')
  })
  it('returns fallback for non-finite', () => {
    expect(formatPercentage(null)).toBe('—')
    expect(formatPercentage(null, 'N/A')).toBe('N/A')
  })
})
