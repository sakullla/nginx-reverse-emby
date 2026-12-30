const BINARY_BASE = 1024
const MAX_BINARY_UNIT_EXP = 6 // EiB, the largest unit in formatBytes
const NICE_BINARY_STEPS = [1, 2, 2.5, 5, 10, 20, 25, 50, 100, 200, 250, 500]
const BINARY_BRIDGE_STEPS = [256, 512]
const DECIMAL_NICE_MANTISSAS = [1, 2, 2.5, 5, 10]

export function computeNiceByteAxis(maxBytes, tickAmount = 4) {
  const safeTicks = Number.isInteger(tickAmount) && tickAmount > 0 ? tickAmount : 4
  const maxVal = Number(maxBytes)
  if (!Number.isFinite(maxVal) || maxVal <= 0) {
    return { max: undefined, tickAmount: safeTicks, step: 0 }
  }

  const rawStep = maxVal / safeTicks
  for (let exp = 0; exp < MAX_BINARY_UNIT_EXP; exp += 1) {
    const unitScale = BINARY_BASE ** exp
    const candidates = []
    for (const step of NICE_BINARY_STEPS) {
      if (exp === 0 && !Number.isInteger(step)) continue
      if (step * safeTicks < BINARY_BASE) {
        candidates.push(step)
      }
    }
    for (const bridge of BINARY_BRIDGE_STEPS) {
      if (bridge < BINARY_BASE) candidates.push(bridge)
    }
    candidates.sort((a, b) => a - b)

    for (const stepInUnit of candidates) {
      const stepBytes = stepInUnit * unitScale
      if (stepBytes >= rawStep) {
        return {
          max: stepBytes * safeTicks,
          tickAmount: safeTicks,
          step: stepBytes
        }
      }
    }
  }

  const largestUnit = BINARY_BASE ** MAX_BINARY_UNIT_EXP
  const rawUnitStep = rawStep / largestUnit
  const magnitude = 10 ** Math.floor(Math.log10(Math.max(rawUnitStep, 1)))
  for (const mantissa of DECIMAL_NICE_MANTISSAS) {
    const unitStep = mantissa * magnitude
    if (unitStep >= rawUnitStep) {
      const stepBytes = unitStep * largestUnit
      return {
        max: stepBytes * safeTicks,
        tickAmount: safeTicks,
        step: stepBytes
      }
    }
  }

  const fallbackStep = 10 * magnitude * largestUnit
  return {
    max: fallbackStep * safeTicks,
    tickAmount: safeTicks,
    step: fallbackStep
  }
}

export function dateInputToRFC3339(value, endOfDay = false) {
  if (!value) return ''
  const text = String(value).trim()
  if (!text) return ''
  const match = /^(\d{4})-(\d{2})-(\d{2})$/.exec(text)
  if (!match) {
    const date = new Date(text)
    return Number.isNaN(date.getTime()) ? '' : date.toISOString()
  }
  const [, year, month, day] = match
  const hours = endOfDay ? 23 : 0
  const minutes = endOfDay ? 59 : 0
  const seconds = endOfDay ? 59 : 0
  const milliseconds = endOfDay ? 999 : 0
  return new Date(Date.UTC(Number(year), Number(month) - 1, Number(day), hours, minutes, seconds, milliseconds)).toISOString()
}

export function previousPeriodRange(from, to, granularity = 'day', cycleStartDay = 1) {
  const start = parseDateInputStart(from)
  const end = parseDateInputEnd(to)
  if (!start || !end || end < start) return { from: '', to: '' }
  // The control plane expands monthly filters to entire billing cycles.
  // Subtract whole cycles to avoid overlapping the current one, including
  // when February or a non-calendar start date is involved.
  if (granularity === 'month') {
    const day = Number(cycleStartDay)
    if (!Number.isInteger(day) || day < 1 || day > 28) return { from: '', to: '' }
    const cycle = date => date.getUTCFullYear() * 12 + date.getUTCMonth() - Number(date.getUTCDate() < day)
    const first = cycle(start)
    const count = cycle(end) - first + 1
    const boundary = month => Date.UTC(Math.floor(month / 12), month % 12, day)
    return {
      from: new Date(boundary(first - count)).toISOString(),
      to: new Date(boundary(first) - 1).toISOString()
    }
  }
  const durationMs = end.getTime() - start.getTime() + 1
  const prevTo = new Date(start.getTime() - 1)
  const prevFrom = new Date(prevTo.getTime() - durationMs + 1)
  return {
    from: prevFrom.toISOString(),
    to: prevTo.toISOString()
  }
}

export function alignSeriesByPosition(currentPoints, comparisonPoints) {
  if (!Array.isArray(currentPoints)) return []
  if (!Array.isArray(comparisonPoints) || comparisonPoints.length === 0) {
    return currentPoints.map(() => null)
  }
  return currentPoints.map((_, index) => {
    const point = comparisonPoints[index]
    return point ? Number(point.accounted_bytes) || 0 : null
  })
}

export function hostTotalForLast24h(points, now = new Date()) {
  if (!Array.isArray(points)) return 0
  const end = now instanceof Date ? now.getTime() : new Date(now).getTime()
  if (!Number.isFinite(end)) return 0
  const start = end - 24 * 60 * 60 * 1000
  return points.reduce((sum, p) => {
    const bucketTime = new Date(p?.bucket_start || '').getTime()
    if (!Number.isFinite(bucketTime) || bucketTime < start || bucketTime > end) return sum
    return sum + (Number(p.accounted_bytes) || 0)
  }, 0)
}

function parseDateInputStart(value) {
  const iso = dateInputToRFC3339(value)
  if (!iso) return null
  const date = new Date(iso)
  return Number.isNaN(date.getTime()) ? null : date
}

function parseDateInputEnd(value) {
  const iso = dateInputToRFC3339(value, true)
  if (!iso) return null
  const date = new Date(iso)
  return Number.isNaN(date.getTime()) ? null : date
}
