<template>
  <div
    ref="rootEl"
    class="traffic-trend-chart"
    :class="{ 'traffic-trend-chart--loading': loading }"
    :style="hostStyle"
  >
    <div
      v-if="showTable && hasData && !loading"
      class="traffic-trend-chart__data"
      :class="{ 'traffic-trend-chart__data--compact': series.length <= 4 }"
      tabindex="0"
      role="region"
      :aria-label="t('overview.traffic.table')"
    >
      <div v-if="loadFailed && !asTable" class="traffic-trend-chart__failure" role="status">
        <span class="i-ph-warning-circle" aria-hidden="true"></span>
        {{ t('common.chartUnavailable') }}
        <button type="button" @click="loadFailed = false">{{ t('common.retry') }}</button>
      </div>
      <table>
        <thead>
          <tr>
            <th scope="col">{{ t('overview.traffic.period') }}</th>
            <th v-for="column in series" :key="column.name" scope="col">{{ column.name }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="row in dataRows" :key="row.key">
            <th scope="row">{{ row.label }}</th>
            <td v-for="(cell, columnIndex) in row.values" :key="columnIndex" :title="cell.title">
              {{ cell.amount }}<span v-if="cell.unit" class="traffic-trend-chart__unit">{{ ' ' + cell.unit }}</span>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <apexchart
      v-else-if="hasData && !loading && canRender && (explicitHeight || measured)"
      :key="chartKey"
      type="area"
      :options="chartOptions"
      :series="series"
      :height="apexHeight"
      width="100%"
      @load-error="loadFailed = true"
    />
    <div
      v-else
      class="traffic-trend-chart__empty"
      :data-testid="loading || hasData ? 'traffic-trend-loading' : 'traffic-trend-empty'"
      :role="loading || hasData ? 'status' : undefined"
      :aria-live="loading || hasData ? 'polite' : undefined"
    >
      <span v-if="loading || hasData" class="traffic-trend-chart__empty-text">{{ t('common.loading') }}</span>
      <EmptyState
        v-else
        compact
        class="traffic-trend-chart__empty-state"
        :title="emptyTitle"
        :description="emptyDescription"
      >
        <template #icon>
          <svg width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
            <path d="M3 3v18h18"/>
            <path d="m7 15 4-4 3 3 5-6"/>
          </svg>
        </template>
      </EmptyState>
    </div>
  </div>
</template>

<script setup>
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { formatBytes, formatTrafficPeriod } from '../../utils/trafficStats.js'
import { computeNiceByteAxis } from './trafficTrendHelpers.mjs'
import { useI18n } from '../../i18n'
import EmptyState from '../base/EmptyState.vue'

const SHORT_EN_MONTHS = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec']

defineOptions({ name: 'TrafficTrendChart' })
const { locale, t } = useI18n()

const DEFAULT_CHART_HEIGHT = 260
const MIN_OBSERVED_HEIGHT = 120

const props = defineProps({
  asTable: { type: Boolean, default: false },
  deferUntilVisible: { type: Boolean, default: false },
  points: { type: Array, default: () => [] },
  /**
   * Optional multi-series mode for business/category view.
   * Each item: { name: string, points: Array<{bucket_start, accounted_bytes, ...}> }
   * When non-empty, replaces the fixed 用量/RX/TX series.
   */
  seriesPoints: { type: Array, default: null },
  prevPoints: { type: Array, default: null },
  /** Draw the total only. The data table keeps its RX and TX columns. */
  totalOnly: { type: Boolean, default: false },
  granularity: { type: String, default: 'day' },
  quotaBytes: { type: Number, default: null },
  budgetBytes: { type: Number, default: null },
  refreshKey: { type: [Number, String], default: '' },
  /** First-load placeholder; default false so Dashboard/other callers stay empty-vs-data only. */
  loading: { type: Boolean, default: false },
  /** Empty-state copy; callers can provide context-specific wording. */
  emptyTitle: { type: String, default: '暂无数据' },
  emptyDescription: { type: String, default: '' },
  /**
   * Optional height override for ApexCharts.
   * Prefer CSS on this host / parent for responsive sizing; when omitted, the
   * component measures its own box via ResizeObserver and passes pixels to Apex.
   * Avoid height="100%" of a content-sized parent — remounts can grow unbounded.
   */
  height: { type: [Number, String], default: null }
})

const rootEl = ref(null)
const loadFailed = ref(false)
const showTable = computed(() => props.asTable || loadFailed.value)
const canRender = ref(!props.deferUntilVisible || typeof IntersectionObserver !== 'function')
let visibilityObserver
let deferRenderHandle = null
const observedHeight = ref(0)
const observedWidth = ref(0)
let resizeObserver = null
// The chart wrapper defers its first render until the next tick. Mounting
// at the fallback height and immediately changing its key leaves that render
// pointing at a detached element when the user switches tabs.
const measured = ref(typeof ResizeObserver !== 'function')

function parseExplicitHeight(value) {
  if (value == null || value === '') return null
  const raw = Number(value)
  if (!Number.isFinite(raw) || raw <= 0) return null
  return Math.round(raw)
}

const explicitHeight = computed(() => parseExplicitHeight(props.height))

const hostStyle = computed(() => {
  // Only pin inline height when the caller forces a pixel size. Otherwise CSS
  // (this component default or parent container) owns the responsive height.
  if (explicitHeight.value != null) {
    return { height: `${explicitHeight.value}px` }
  }
  return undefined
})

function readHostHeight() {
  const el = rootEl.value
  if (!el || typeof el.getBoundingClientRect !== 'function') return 0
  const rectHeight = el.getBoundingClientRect().height
  if (Number.isFinite(rectHeight) && rectHeight > 0) return Math.round(rectHeight)
  const clientHeight = el.clientHeight
  return Number.isFinite(clientHeight) && clientHeight > 0 ? Math.round(clientHeight) : 0
}

function syncObservedHeight() {
  const next = readHostHeight()
  observedWidth.value = rootEl.value?.clientWidth || 0
  if (next > 0) {
    observedHeight.value = next
  }
}

// Series colours come from the theme chart tokens; re-read them when the
// theme or accent changes (ApexCharts needs concrete colour values).
const themeTick = ref(0)
let themeObserver = null
let themeSignature = ''

function readThemeSignature() {
  const el = document.documentElement
  return `${el.dataset.theme || ''}|${el.dataset.accent || ''}|${el.className || ''}`
}

function tokenColor(token, fallback) {
  void themeTick.value
  if (!token || typeof window === 'undefined' || typeof getComputedStyle !== 'function') return fallback
  const value = getComputedStyle(document.documentElement).getPropertyValue(token).trim()
  return value || fallback
}

onMounted(() => {
  if (typeof MutationObserver === 'function' && typeof document !== 'undefined') {
    themeSignature = readThemeSignature()
    themeObserver = new MutationObserver(() => {
      const next = readThemeSignature()
      if (next === themeSignature) return
      themeSignature = next
      themeTick.value += 1
    })
    themeObserver.observe(document.documentElement, { attributes: true, attributeFilter: ['data-theme', 'data-accent', 'class'] })
  }
  if (!canRender.value) {
    // The shell scrolls its own main element. Start drawing a little before
    // the chart reaches the screen so it is ready during a fast scroll.
    const scrollRoot = rootEl.value?.closest('main')
    visibilityObserver = new IntersectionObserver(entries => {
      if (entries.some(entry => entry.isIntersecting)) {
        visibilityObserver.disconnect()
        if (typeof requestAnimationFrame === 'function') {
          deferRenderHandle = requestAnimationFrame(() => {
            deferRenderHandle = null
            canRender.value = true
          })
        } else {
          canRender.value = true
        }
      }
    }, { root: scrollRoot, rootMargin: '420px 0px' })
    visibilityObserver.observe(rootEl.value)
  }
  syncObservedHeight()
  measured.value = true
  if (typeof ResizeObserver !== 'function' || !rootEl.value) return
  resizeObserver = new ResizeObserver(() => {
    syncObservedHeight()
  })
  resizeObserver.observe(rootEl.value)
})

onBeforeUnmount(() => {
  themeObserver?.disconnect()
  themeObserver = null
  visibilityObserver?.disconnect()
  if (deferRenderHandle != null && typeof cancelAnimationFrame === 'function') {
    cancelAnimationFrame(deferRenderHandle)
    deferRenderHandle = null
  }
  if (resizeObserver) {
    resizeObserver.disconnect()
    resizeObserver = null
  }
})

const apexHeight = computed(() => {
  if (explicitHeight.value != null) return explicitHeight.value
  if (observedHeight.value >= MIN_OBSERVED_HEIGHT) return observedHeight.value
  return DEFAULT_CHART_HEIGHT
})

const categorySeries = computed(() => {
  return Array.isArray(props.seriesPoints) ? props.seriesPoints.filter((item) => item && Array.isArray(item.points) && item.points.length > 0) : []
})

const hasData = computed(() => {
  if (categorySeries.value.length > 0) return true
  return Array.isArray(props.points) && props.points.length > 0
})

// Re-measure after loading/data swaps so the first paint after empty/loading
// still sees the CSS-sized host before Apex mounts.
watch(
  () => [props.loading, hasData.value, props.height],
  async () => {
    await nextTick()
    syncObservedHeight()
  }
)

const dataVersion = ref(0)

watch(
  () => props.points,
  (points, previousPoints) => {
    if (previousPoints && points !== previousPoints) {
      dataVersion.value += 1
    }
  }
)

const chartKey = computed(() => {
  const pointSignature = props.points.map((point) => [
    point?.bucket_start || '',
    point?.bucket_local_start || '',
    point?.accounted_bytes ?? '',
    point?.rx_bytes ?? '',
    point?.tx_bytes ?? ''
  ].join(':')).join('|')
  const categorySignature = categorySeries.value.map((item) => {
    const pts = (item.points || []).map((point) => [
      point?.bucket_start || '',
      point?.accounted_bytes ?? ''
    ].join(':')).join('|')
    return `${item.name || ''}=${pts}`
  }).join(';')
  const prevSignature = Array.isArray(props.prevPoints)
    ? props.prevPoints.map((point) => [
      point?.bucket_start || '',
      point?.bucket_local_start || '',
      point?.accounted_bytes ?? ''
    ].join(':')).join('|')
    : ''
  // apexHeight participates in the key so a post-mount height change remounts
  // the chart. vue3-apexcharts crashes ("null.destroy") when a prop update
  // reaches it before its async mount finishes — e.g. the ResizeObserver
  // reporting the modal host height right after open — leaving a blank chart.
  // Updating categorical ticks in place can also drop Apex's Y formatter.
  // Remount only when the tick layout changes.
  return `${themeTick.value}-${locale.value}-${isNarrow.value}-${tickIntervals.value}-${props.granularity}-${props.totalOnly}-${props.quotaBytes ?? ''}-${props.budgetBytes ?? ''}-${props.refreshKey}-${dataVersion.value}-${apexHeight.value}-${pointSignature}-${categorySignature}-${prevSignature}`
})

function localDateParts(value) {
  const match = String(value || '').match(/^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2})/)
  if (!match) return null
  return {
    year: Number(match[1]),
    month: Number(match[2]),
    day: Number(match[3]),
    hour: match[4],
    minute: match[5]
  }
}

function formatLabel(point) {
  const parts = localDateParts(point?.bucket_local_start || point?.bucket_start)
  if (!parts) return ''
  if (props.granularity === 'hour') {
    return `${parts.hour}:${parts.minute}`
  }
  const isEn = locale.value === 'en-US'
  if (props.granularity === 'month') {
    if (isEn) {
      const m = SHORT_EN_MONTHS[parts.month - 1] || String(parts.month)
      return `${m} ${String(parts.year).slice(-2)}`
    }
    return `${String(parts.year).slice(-2)}年${parts.month}月`
  }
  if (isEn) {
    const m = SHORT_EN_MONTHS[parts.month - 1] || String(parts.month)
    return `${m} ${parts.day}`
  }
  return `${parts.month}月${parts.day}日`
}

function formatChartBytes(value) {
  if (value == null || value === '') return ''
  try {
    const number = Number(value)
    if (!Number.isFinite(number)) return ''
    return formatBytes(number)
  } catch {
    return ''
  }
}

function formatAxisBytes(value) {
  const formatted = formatChartBytes(value)
  if (!formatted) return ''
  return formatted.replace(/(\.\d*?[1-9])0+(?=\s)|\.0+(?=\s)/, '$1')
}

function bucketKey(point) {
  return String(point?.bucket_start || '')
}

function uniqueBucketStarts(currentPoints) {
  const buckets = []
  if (!Array.isArray(currentPoints)) return buckets
  for (const point of currentPoints) {
    const key = bucketKey(point)
    if (key) buckets.push(key)
  }
  return [...new Set(buckets)].sort()
}

function buildBucketMap(points) {
  const map = new Map()
  if (!Array.isArray(points)) return map
  for (const point of points) {
    const key = bucketKey(point)
    if (!key) continue
    let entry = map.get(key)
    if (!entry) {
      entry = {
        bucket_start: key,
        bucket_local_start: String(point?.bucket_local_start || ''),
        rx_bytes: null,
        tx_bytes: null,
        accounted_bytes: null
      }
      map.set(key, entry)
    }
    for (const field of ['rx_bytes', 'tx_bytes', 'accounted_bytes']) {
      const value = point[field]
      if (value == null || value === '' || !Number.isFinite(Number(value))) continue
      entry[field] = (entry[field] ?? 0) + Number(value)
    }
  }
  return map
}

function alignToBuckets(bucketStarts, points) {
  const map = buildBucketMap(points)
  return bucketStarts.map((bucket) => map.get(bucket) || null)
}

function alignPrevSeries(bucketStarts, currentPoints, prevPoints) {
  if (!Array.isArray(currentPoints) || currentPoints.length === 0) {
    return []
  }
  const values = Array.isArray(prevPoints) ? prevPoints.map(point => point?.accounted_bytes ?? null) : []
  return bucketStarts.map((_, index) => (index < values.length ? values[index] : null))
}

const primaryPoints = computed(() => {
  if (categorySeries.value.length > 0) {
    // Use first category points only as label source fallback; buckets are unioned below.
    return categorySeries.value.flatMap((item) => item.points || [])
  }
  return props.points
})

const bucketStarts = computed(() => uniqueBucketStarts(primaryPoints.value))
const alignedPoints = computed(() => alignToBuckets(bucketStarts.value, props.points))
const labelSourcePoints = computed(() => {
  if (categorySeries.value.length > 0) {
    return alignToBuckets(bucketStarts.value, primaryPoints.value)
  }
  return alignedPoints.value
})

const labels = computed(() => {
  return labelSourcePoints.value.map(formatLabel)
})

const series = computed(() => {
  if (categorySeries.value.length > 0) {
    return categorySeries.value.map((item) => {
      const aligned = alignToBuckets(bucketStarts.value, item.points || [])
      return {
        name: item.name || item.category || t('overview.traffic.categoryFallback'),
        data: aligned.map((point) => point?.accounted_bytes ?? null)
      }
    })
  }

  const points = alignedPoints.value
  const datasets = []

  const isEn = locale.value === 'en-US'
  datasets.push({
    name: isEn ? 'Usage' : '用量',
    data: points.map((point) => point?.accounted_bytes ?? null)
  })

  if (!props.totalOnly || showTable.value) {
    datasets.push({ name: 'RX', data: points.map((point) => point?.rx_bytes ?? null) })
    datasets.push({ name: 'TX', data: points.map((point) => point?.tx_bytes ?? null) })
  }

  if (Array.isArray(props.prevPoints) && props.prevPoints.length > 0) {
    datasets.push({
      name: isEn ? 'Previous' : '上期',
      data: alignPrevSeries(bucketStarts.value, props.points, props.prevPoints)
    })
  }

  if (props.budgetBytes != null && props.budgetBytes > 0 && props.granularity !== 'month') {
    datasets.push({
      name: isEn ? 'Daily Budget' : '日均预算',
      data: bucketStarts.value.map(() => props.budgetBytes)
    })
  }

  if (props.quotaBytes != null && props.quotaBytes > 0 && props.granularity === 'month') {
    datasets.push({
      name: isEn ? 'Monthly Quota' : '月额度',
      data: bucketStarts.value.map(() => props.quotaBytes)
    })
  }

  return datasets
})

const dataRows = computed(() => labelSourcePoints.value.map((point, index) => ({
  key: bucketStarts.value[index],
  label: formatTrafficPeriod(point, props.granularity) || '—',
  values: series.value.map(item => {
    const bytes = item.data[index]
    const [amount, unit] = (formatChartBytes(bytes) || '—').split(' ')
    return { amount, unit, title: bytes == null ? undefined : bytes + ' B' }
  })
})).reverse())

// Apex measures categorical labels against every single data point. Space
// the labels independently so the first and latest periods remain legible.
const isNarrow = computed(() => observedWidth.value > 0 && observedWidth.value < 430)
const tickIntervals = computed(() => {
  const last = labels.value.length - 1
  if (last <= 0) return 0
  const room = Math.max(1, (observedWidth.value || 620) - (isNarrow.value ? 86 : 98))
  const spacing = props.granularity === 'hour' ? 48 : 60
  const stride = Math.ceil(spacing * last / room)
  return Math.max(1, Math.floor(last / stride))
})

const tickIndices = computed(() => {
  const intervals = tickIntervals.value
  if (!intervals) return new Set([0])
  const last = labels.value.length - 1
  return new Set(Array.from({ length: intervals + 1 }, (_, i) => Math.round(i * last / intervals)))
})

const maxSeriesValue = computed(() => {
  let max = 0
  for (const item of series.value) {
    for (const raw of item.data || []) {
      const value = Number(raw)
      if (Number.isFinite(value) && value > max) max = value
    }
  }
  return max
})

const CHART_PALETTE_TOKENS = [
  '--color-chart-1',
  '--color-chart-2',
  '--color-chart-3',
  '--color-chart-4',
  '--color-chart-5',
  '--color-chart-6',
  '--color-chart-7'
]

// `token` is the theme chart colour token. Outside a themed document (no
// computed value) the token reference itself is used, so no colour is hard-coded.
const seriesStyles = {
  '用量': { token: '--color-chart-1', width: 2.5, dashArray: 0, fillType: 'gradient', fillOpacity: 0.34, fillOpacityTo: 0.02 },
  Usage: { token: '--color-chart-1', width: 2.5, dashArray: 0, fillType: 'gradient', fillOpacity: 0.34, fillOpacityTo: 0.02 },
  '服务': { token: '--color-chart-1', width: 2.5, dashArray: 0, fillType: 'gradient', fillOpacity: 0.34, fillOpacityTo: 0.02 },
  Services: { token: '--color-chart-1', width: 2.5, dashArray: 0, fillType: 'gradient', fillOpacity: 0.34, fillOpacityTo: 0.02 },
  RX: { token: '--color-chart-2', width: 1.75, dashArray: 0, fillType: 'none', fillOpacity: 0, fillOpacityTo: 0 },
  TX: { token: '--color-chart-3', width: 1.75, dashArray: 0, fillType: 'none', fillOpacity: 0, fillOpacityTo: 0 },
  '上期': { token: '--color-chart-6', width: 2, dashArray: 0, fillType: 'gradient', fillOpacity: 0.16, fillOpacityTo: 0.01 },
  Previous: { token: '--color-chart-6', width: 2, dashArray: 0, fillType: 'gradient', fillOpacity: 0.16, fillOpacityTo: 0.01 },
  '日均预算': { token: '--color-chart-4', width: 1, dashArray: 6, fillType: 'none', fillOpacity: 0, fillOpacityTo: 0 },
  'Daily Budget': { token: '--color-chart-4', width: 1, dashArray: 6, fillType: 'none', fillOpacity: 0, fillOpacityTo: 0 },
  '月额度': { token: '--color-chart-5', width: 1, dashArray: 6, fillType: 'none', fillOpacity: 0, fillOpacityTo: 0 },
  'Monthly Quota': { token: '--color-chart-5', width: 1, dashArray: 6, fillType: 'none', fillOpacity: 0, fillOpacityTo: 0 },
  HTTP: { token: '--color-chart-1', width: 2.25, dashArray: 0, fillType: 'gradient', fillOpacity: 0.24, fillOpacityTo: 0.02 },
  L4: { token: '--color-chart-2', width: 2.25, dashArray: 0, fillType: 'gradient', fillOpacity: 0.24, fillOpacityTo: 0.02 },
  Relay: { token: '--color-chart-3', width: 2.25, dashArray: 0, fillType: 'gradient', fillOpacity: 0.24, fillOpacityTo: 0.02 }
}

const fallbackSeriesStyle = { token: '--color-text-muted', width: 1.5, dashArray: 4, fillType: 'none', fillOpacity: 0, fillOpacityTo: 0 }

const chartSeriesStyles = computed(() => {
  const isMultiCategory = categorySeries.value.length > 0
  return series.value.map((item, index) => {
    const knownStyle = seriesStyles[item.name]
    const style = knownStyle || (isMultiCategory
      ? {
          token: CHART_PALETTE_TOKENS[index % CHART_PALETTE_TOKENS.length],
          width: 2.25,
          dashArray: 0,
          fillType: 'gradient',
          fillOpacity: 0.24,
          fillOpacityTo: 0.02
        }
      : fallbackSeriesStyle)
    return { ...style, color: tokenColor(style.token, `var(${style.token})`) }
  })
})

const chartOptions = computed(() => {
  const narrow = isNarrow.value
  const ticks = tickIndices.value
  const yAxis = computeNiceByteAxis(maxSeriesValue.value, narrow ? 3 : 4)
  // Keep whole binary-unit ticks, but avoid a completely empty interval
  // above the line when rounding up to the nearest useful tick size.
  if (yAxis.tickAmount > 3 && yAxis.max - yAxis.step > maxSeriesValue.value * 1.04) {
    yAxis.tickAmount -= 1
    yAxis.max -= yAxis.step
  }
  return {
    chart: {
      type: 'area',
      toolbar: { show: false },
      animations: { enabled: false },
      parentHeightOffset: 0,
      fontFamily: 'inherit',
      foreColor: 'var(--color-text-secondary)'
    },
    colors: chartSeriesStyles.value.map((style) => style.color),
    stroke: {
      curve: 'smooth',
      lineCap: 'round',
      width: chartSeriesStyles.value.map((style) => style.width),
      dashArray: chartSeriesStyles.value.map((style) => style.dashArray)
    },
    fill: {
      type: chartSeriesStyles.value.map((style) => style.fillType),
      opacity: chartSeriesStyles.value.map((style) => style.fillOpacity),
      gradient: {
        type: 'vertical',
        shadeIntensity: 0,
        opacityFrom: chartSeriesStyles.value.map((style) => style.fillOpacity),
        opacityTo: chartSeriesStyles.value.map((style) => style.fillOpacityTo ?? 0),
        stops: [0, 100]
      }
    },
    dataLabels: { enabled: false },
    legend: {
      position: 'top',
      horizontalAlign: 'left',
      fontSize: '12px',
      itemMargin: { horizontal: 10, vertical: 2 },
      markers: { size: 5, strokeWidth: 0, offsetX: -2 }
    },
    tooltip: {
      shared: true,
      intersect: false,
      x: {
        formatter: (value, options) => {
          const point = labelSourcePoints.value[options?.dataPointIndex]
          return formatTrafficPeriod(point, props.granularity) || value
        }
      },
      y: {
        formatter: formatChartBytes
      }
    },
    xaxis: {
      categories: labels.value.map((label, index) => ticks.has(index) ? label : ''),
      tooltip: { enabled: false },
      crosshairs: {
        show: true,
        stroke: {
          color: 'var(--color-primary-300)',
          width: 1,
          dashArray: 3
        }
      },
      labels: {
        style: { fontSize: narrow ? '11px' : '12px' },
        rotate: 0,
        trim: false,
        hideOverlappingLabels: false
      },
      axisBorder: { show: false },
      axisTicks: { show: false }
    },
    yaxis: {
      tickAmount: yAxis.tickAmount,
      min: 0,
      ...(yAxis.max != null ? { max: yAxis.max, forceNiceScale: false } : {}),
      labels: {
        style: { fontSize: narrow ? '11px' : '12px' },
        offsetX: narrow ? -2 : -5,
        formatter: formatAxisBytes
      }
    },
    grid: {
      borderColor: 'var(--color-border-subtle)',
      strokeDashArray: 3,
      padding: { top: 0, right: 12, left: narrow ? 8 : 5, bottom: narrow ? 10 : 0 },
      xaxis: { lines: { show: false } },
      yaxis: { lines: { show: true } }
    },
    markers: {
      size: labels.value.length === 1 ? 5 : 0,
      strokeColors: tokenColor('--color-bg-surface', 'var(--color-bg-surface)'),
      strokeWidth: labels.value.length === 1 ? 2 : 0,
      discrete: series.value.length === 1 && labels.value.length > 1
        ? [{
            seriesIndex: 0,
            dataPointIndex: labels.value.length - 1,
            size: 4,
            strokeWidth: 2,
            fillColor: chartSeriesStyles.value[0].color,
            strokeColor: tokenColor('--color-bg-surface', 'var(--color-bg-surface)')
          }]
        : [],
      hover: { size: 5, sizeOffset: 2 }
    }
  }
})
</script>

<style scoped>
.traffic-trend-chart {
  position: relative;
  width: 100%;
  /* Responsive default host size. Parents may override with a fixed height or
     clamp(...). Apex gets measured pixels so remounts cannot grow the box. */
  height: clamp(10.5rem, 22vw, 13.75rem);
  min-height: 0;
  overflow: hidden;
}
.traffic-trend-chart :deep(.vue-apexcharts),
.traffic-trend-chart :deep(.apexcharts-canvas) {
  max-width: 100%;
  max-height: 100%;
}
.traffic-trend-chart :deep(.apexcharts-tooltip) {
  border: 1px solid var(--color-border-default) !important;
  border-radius: var(--radius-md) !important;
  background: var(--color-bg-surface-raised) !important;
  color: var(--color-text-primary) !important;
  box-shadow: var(--shadow-popover) !important;
}
.traffic-trend-chart :deep(.apexcharts-tooltip-title) {
  margin-bottom: 2px !important;
  padding: 5px 10px !important;
  border-bottom: 1px solid var(--color-border-subtle) !important;
  background: var(--color-bg-subtle) !important;
  color: var(--color-text-secondary) !important;
  font-family: var(--font-mono) !important;
  font-size: 11px !important;
  font-weight: 600 !important;
}
.traffic-trend-chart :deep(.apexcharts-tooltip-series-group) {
  padding: 3px 10px !important;
}
.traffic-trend-chart :deep(.apexcharts-tooltip-y-group) {
  font-family: var(--font-mono);
  font-variant-numeric: tabular-nums;
}
.traffic-trend-chart :deep(.apexcharts-yaxis-label),
.traffic-trend-chart :deep(.apexcharts-xaxis-label) {
  font-family: var(--font-mono);
  font-variant-numeric: tabular-nums;
}
.traffic-trend-chart__empty {
  display: flex;
  align-items: center;
  justify-content: center;
  height: 100%;
  min-height: 0;
}
.traffic-trend-chart__empty-state {
  padding: var(--space-3) var(--space-4);
  animation: none;
}
.traffic-trend-chart__empty-state :deep(.empty-state-icon) {
  width: 40px;
  height: 40px;
  margin-bottom: var(--space-2);
  border-radius: var(--radius-lg);
}
.traffic-trend-chart__empty-state :deep(.empty-state-icon svg) {
  width: 20px;
  height: 20px;
}
.traffic-trend-chart__empty-state :deep(.empty-state-title) {
  margin-bottom: var(--space-1);
  font-size: var(--text-sm);
}
.traffic-trend-chart__empty-state :deep(.empty-state-description) {
  margin-bottom: 0;
  font-size: var(--text-xs);
}
.traffic-trend-chart__empty-text {
  font-size: 0.875rem;
  color: var(--color-text-muted);
}

.traffic-trend-chart__failure {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  padding: var(--space-1) var(--space-3);
  color: var(--color-warning-text);
  font-size: var(--text-xs);
}

.traffic-trend-chart__failure button {
  margin-inline-start: auto;
  color: var(--color-primary);
  font: inherit;
  border: 0;
  background: none;
  min-height: var(--control-height-sm);
  cursor: pointer;
}

.traffic-trend-chart__data {
  container: chart-data / inline-size;
  height: 100%;
  overflow: auto;
  overscroll-behavior: contain;
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-lg);
}

.traffic-trend-chart__data:focus-visible { outline: none; box-shadow: var(--shadow-focus); }
.traffic-trend-chart__data table {
  width: 100%;
  border-spacing: 0;
  text-align: right;
  font-size: var(--text-xs);
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}

.traffic-trend-chart__data :is(th, td) {
  padding: var(--space-2-5) var(--space-3);
  border-bottom: 1px solid var(--color-border-subtle);
}
.traffic-trend-chart__data th { font-weight: var(--font-medium); }
.traffic-trend-chart__data thead th {
  position: sticky;
  top: 0;
  z-index: 1;
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
}
.traffic-trend-chart__data tr > th:first-child { position: sticky; left: 0; text-align: left; }
.traffic-trend-chart__data thead th:first-child { z-index: 2; }
.traffic-trend-chart__data tbody th { background: var(--color-bg-surface); color: var(--color-text-secondary); }
.traffic-trend-chart__data tbody tr:last-child :is(th, td) { border-bottom: 0; }
.traffic-trend-chart__data tbody tr:hover :is(th, td) { background: var(--color-bg-hover); }

@container chart-data (width < 27rem) {
  .traffic-trend-chart__data :is(th, td) { padding: var(--space-2) var(--space-1); }
  .traffic-trend-chart__data--compact table { table-layout: fixed; white-space: normal; overflow-wrap: break-word; word-break: normal; }
  .traffic-trend-chart__data--compact tr > th:first-child { width: 7em; }
}

@container chart-data (width < 19rem) {
  .traffic-trend-chart__data table { font-size: 0.6875rem; }
  .traffic-trend-chart__data :is(th, td) { padding-inline: var(--space-1); }
  .traffic-trend-chart__unit { display: block; color: var(--color-text-tertiary); }
}
</style>
