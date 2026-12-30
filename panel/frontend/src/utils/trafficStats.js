import { locale } from '../i18n/index.js'

function normalizeBytes(value) {
  const number = Number(value)
  return Number.isFinite(number) ? Math.max(0, number) : 0
}

function normalizePositiveInteger(value, fallback) {
  const number = Number(value)
  return Number.isInteger(number) && number > 0 ? number : fallback
}

export function normalizeNullableBytes(value) {
  if (typeof value !== 'number' && (typeof value !== 'string' || !value.trim())) return null
  const number = Number(value)
  return Number.isFinite(number) && number >= 0 ? number : null
}

function normalizeNullablePositiveInteger(value) {
  if (value == null || value === '') return null
  const number = Number(value)
  return Number.isInteger(number) && number > 0 ? number : null
}

export function normalizeTrafficBucket(value) {
  return {
    rx_bytes: normalizeBytes(value?.rx_bytes),
    tx_bytes: normalizeBytes(value?.tx_bytes)
  }
}

export function normalizeTrafficSummaryBucket(value) {
  const bucket = normalizeTrafficBucket(value)
  return {
    ...bucket,
    accounted_bytes: Number.isFinite(Number(value?.accounted_bytes))
      ? normalizeBytes(value.accounted_bytes)
      : bucket.rx_bytes + bucket.tx_bytes
  }
}

export function accountedBytes(bytes, direction = 'both') {
  const bucket = normalizeTrafficBucket(bytes)
  switch (String(direction || 'both').toLowerCase()) {
    case 'rx':
      return bucket.rx_bytes
    case 'tx':
      return bucket.tx_bytes
    case 'max':
      return Math.max(bucket.rx_bytes, bucket.tx_bytes)
    case 'both':
    default:
      return bucket.rx_bytes + bucket.tx_bytes
  }
}

// Keep a node's measured usage separate from used_bytes, which can include
// a calibration or the usage of a shared quota. Older summaries and the
// lightweight batch endpoint may only supply used_bytes.
export function agentTrafficBytes(summary) {
  if (!summary || typeof summary !== 'object') return null
  const direction = String(summary.policy?.direction || summary.direction || 'both').toLowerCase()
  return normalizeNullableBytes(summary.accounted_bytes)
    ?? reportedTrafficBucket(summary.host_total, direction).accounted_bytes
    ?? reportedTrafficBucket(summary, direction).accounted_bytes
    ?? normalizeNullableBytes(summary.used_bytes)
}

export function quotaUsageBytes(summary) {
  return normalizeNullableBytes(summary?.used_bytes) ?? agentTrafficBytes(summary)
}

export function normalizeTrafficPolicy(policy = {}) {
  const direction = ['rx', 'tx', 'both', 'max'].includes(String(policy.direction || '').toLowerCase())
    ? String(policy.direction).toLowerCase()
    : 'both'
  const cycleStartDay = normalizePositiveInteger(policy.cycle_start_day, 1)
  return {
    direction,
    cycle_start_day: cycleStartDay <= 28 ? cycleStartDay : 1,
    monthly_quota_bytes: normalizeNullableBytes(policy.monthly_quota_bytes),
    block_when_exceeded: policy.block_when_exceeded === true,
    hourly_retention_days: normalizePositiveInteger(policy.hourly_retention_days, 180),
    daily_retention_months: normalizePositiveInteger(policy.daily_retention_months, 24),
    monthly_retention_months: normalizeNullablePositiveInteger(policy.monthly_retention_months)
  }
}

export function bucketForObject(stats, mapName, id) {
  const key = String(id)
  return normalizeTrafficBucket(stats?.traffic?.[mapName]?.[key])
}

export function summaryBucketForObject(summary, mapName, id) {
  const key = String(id)
  const buckets = Array.isArray(summary?.[mapName]) ? summary[mapName] : []
  return normalizeTrafficSummaryBucket(buckets.find((bucket) => String(bucket?.scope_id) === key))
}

export function formatBytes(value) {
  const units = ['B', 'KiB', 'MiB', 'GiB', 'TiB', 'PiB', 'EiB']
  let size = normalizeBytes(value)
  let unitIndex = 0
  while (size >= 1024 && unitIndex < units.length - 1) {
    size /= 1024
    unitIndex += 1
  }
  if (unitIndex === 0) return `${Math.round(size)} ${units[unitIndex]}`
  return `${size.toFixed(size >= 10 ? 1 : 2)} ${units[unitIndex]}`
}

export function formatQuota(value, unlimitedLabel) {
  const bytes = normalizeNullableBytes(value)
  if (bytes == null) {
    if (unlimitedLabel !== undefined) return unlimitedLabel
    return locale.value === 'en-US' ? 'Unlimited' : '无限制'
  }
  return formatBytes(bytes)
}

// An absent counter is different from a measured zero. Only derive a total
// when the accounting policy's inputs were actually reported.
export function reportedTrafficBucket(point, direction = 'both') {
  const rx = normalizeNullableBytes(point?.rx_bytes)
  const tx = normalizeNullableBytes(point?.tx_bytes)
  const bucket = { rx_bytes: rx, tx_bytes: tx, accounted_bytes: normalizeNullableBytes(point?.accounted_bytes) }
  if (bucket.accounted_bytes == null && (rx != null || direction === 'tx') && (tx != null || direction === 'rx')) {
    bucket.accounted_bytes = accountedBytes(bucket, direction)
  }
  return bucket
}

export function normalizeTrafficTrendPoint(point = {}, direction = 'both') {
  return {
    bucket_start: String(point.bucket_start || ''),
    bucket_local_start: String(point.bucket_local_start || ''),
    ...reportedTrafficBucket(point, direction)
  }
}

export function trafficRangeTotal(points) {
  if (!points?.length || points.some(point => point.accounted_bytes == null)) return null
  return points.reduce((sum, point) => sum + point.accounted_bytes, 0)
}

// Keep the node's local calendar boundaries when a bucket supplies them.
export function formatTrafficPeriod(point, granularity = 'day') {
  const iso = String(point?.bucket_local_start || point?.bucket_start || '')
  if (!/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}/.test(iso)) return ''
  const end = granularity === 'hour' ? 16 : granularity === 'month' ? 7 : 10
  return iso.slice(0, end).replace('T', ' ')
}

export function normalizeTrafficTrendPoints(points = [], direction = 'both') {
  return Array.isArray(points)
    ? points.filter((point) => point && typeof point === 'object').map((point) => normalizeTrafficTrendPoint(point, direction))
    : []
}

// Traffic totals include every node. Only nodes with a quota participate
// in the percentage and remaining capacity, including a zero-byte limit.
export function summarizeTrafficUsage(agents = []) {
  if (!Array.isArray(agents) || !agents.length) return null
  let used = 0
  let limitedUsed = 0
  let limited = 0
  let exceeded = 0
  let quota = 0
  let remaining = 0
  for (const agent of agents) {
    const bytes = normalizeBytes(agent.used_bytes)
    used += bytes
    const limit = normalizeNullableBytes(agent.quota_bytes)
    if (limit == null) continue
    limited++
    if (bytes > limit) exceeded++
    quota += limit
    limitedUsed += bytes
    remaining += normalizeNullableBytes(agent.remaining_bytes) ?? Math.max(0, limit - bytes)
  }
  return {
    used,
    limitedUsed,
    limited,
    exceeded,
    mixed: limited > 0 && limited < agents.length,
    quota: limited ? quota : null,
    remaining: limited ? remaining : null,
    percent: limited ? usagePercent(limitedUsed, quota) : null
  }
}

export function usagePercent(used, quota) {
  const u = normalizeBytes(used)
  const q = normalizeNullableBytes(quota)
  if (q == null) return null
  if (q === 0) return u > 0 ? 100 : 0
  return Math.min(100, (u / q) * 100)
}

export function dailyBudget(quotaBytes, cycleDays) {
  const q = normalizeNullableBytes(quotaBytes)
  const days = normalizePositiveInteger(cycleDays, 30)
  if (q == null || days <= 0) return null
  return Math.round(q / days)
}

export function quotaColorThreshold(percent) {
  if (percent == null) return 'neutral'
  const p = Number(percent)
  if (!Number.isFinite(p)) return 'neutral'
  if (p >= 90) return 'danger'
  if (p >= 70) return 'warning'
  return 'success'
}

export function formatPercentage(value, fallback = '—') {
  if (value == null) return fallback
  const p = Number(value)
  if (!Number.isFinite(p)) return fallback
  if (p > 0 && p < 1) return '<1%'
  if (p > 99 && p < 100) return '>99%'
  return `${Math.round(p)}%`
}

/**
 * 保留期数值的人性化提示：换算到更易读的单位，避免出现“约 0 个月 / 约 0 年”。
 * unit = 'days' 时，不足 30 天按天显示，否则折算为月；
 * unit = 'months' 时，不足 12 个月按天显示，否则折算为年。
 * 空值或非法值返回 emptyLabel（月汇总留空表示永久时传入相应文案）。
 */
export function formatRetentionHint(value, unit, emptyLabel = '') {
  const amount = Number(value)
  if (!Number.isFinite(amount) || amount <= 0) return emptyLabel
  const en = locale.value === 'en-US'
  if (unit === 'days') {
    if (amount < 30) {
      const n = Math.round(amount)
      return en ? `~${n} day${n === 1 ? '' : 's'}` : `约 ${n} 天`
    }
    const m = Math.round(amount / 30)
    return en ? `~${m} month${m === 1 ? '' : 's'}` : `约 ${m} 个月`
  }
  if (amount < 12) {
    const d = Math.round(amount * 30)
    return en ? `~${d} days` : `约 ${d} 天`
  }
  const y = Math.round(amount / 12)
  return en ? `~${y} year${y === 1 ? '' : 's'}` : `约 ${y} 年`
}
