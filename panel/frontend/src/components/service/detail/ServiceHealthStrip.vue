<template>
  <section
    class="svc-strip"
    :class="{ 'svc-strip--single': !trafficStatsEnabled }"
    :data-tone="stripTone"
    :aria-label="t('serviceCenter.healthStrip.aria')"
    data-testid="service-health-strip"
  >
    <div class="svc-strip__access" data-testid="health-tile-access">
      <div class="svc-strip__head">
        <StatusMark class="svc-strip__mark" :tone="stripTone" />
        <h2 class="svc-strip__title" :data-tone="guidance.tone" :data-testid="pathHealthy ? 'overview-healthy-badge' : undefined">
          {{ guidance.label || guidance.title }}
        </h2>
      </div>
      <p class="svc-strip__detail" data-testid="health-access-detail">{{ detail || guidance.text }}</p>
      <time v-if="guidance.checkedAt" class="svc-strip__label" :datetime="guidance.checkedAt">
        {{ t('serviceCenter.guide.lastChecked', { time: formatServiceTimestamp(guidance.checkedAt, locale) }) }}
      </time>
      <slot />
    </div>

    <!-- The usage itself leads to the trend; without statistics there is no tile. -->
    <button
      v-if="trafficStatsEnabled"
      type="button"
      class="svc-strip__traffic"
      :title="t('serviceCenter.healthStrip.viewTrend')"
      data-testid="health-tile-traffic"
      @click="$emit('activity')"
    >
      <span class="svc-strip__label">
        <span class="svc-strip__label-icon i-ph-chart-line-up" aria-hidden="true"></span>
        {{ t('serviceCenter.healthStrip.trafficCycle') }}
        <span class="svc-strip__caret i-ph-caret-right" aria-hidden="true"></span>
      </span>
      <span class="svc-strip__metric" data-testid="health-traffic-total">{{ trafficText }}</span>
      <svg
        v-if="sparkPoints"
        class="svc-strip__spark"
        viewBox="0 0 100 24"
        preserveAspectRatio="none"
        aria-hidden="true"
        data-testid="health-traffic-spark"
      >
        <defs>
          <linearGradient :id="sparkGradId" x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stop-color="var(--color-chart-1)" stop-opacity="0.34" />
            <stop offset="100%" stop-color="var(--color-chart-1)" stop-opacity="0.02" />
          </linearGradient>
        </defs>
        <polygon class="svc-strip__spark-area" :fill="`url(#${sparkGradId})`" :points="sparkAreaPoints" />
        <polyline class="svc-strip__spark-line" :points="sparkPoints" />
      </svg>
    </button>
  </section>
</template>

<script setup>
import { computed, onBeforeUnmount, onMounted, ref, useId } from 'vue'
import { formatServiceTimestamp, resolveServiceTrafficState } from '../list/servicePresenter.js'
import { useTrafficSummary, useTrafficTrend } from '../../../hooks/useTraffic.js'
import { formatBytes, normalizeTrafficTrendPoints } from '../../../utils/trafficStats.js'
import { useI18n } from '../../../i18n'
import { StatusMark } from '../../base'

const SPARK_DAYS = 14

const props = defineProps({
  service: { type: Object, required: true },
  guidance: { type: Object, required: true },
  // More specific explanation than the one of the guidance.
  detail: { type: String, default: '' },
  pathHealthy: Boolean,
  trafficStatsEnabled: { type: Boolean, default: true }
})
defineEmits(['activity'])
const { t, locale } = useI18n()
const sparkGradId = `svc-strip-spark-${useId()}`

const stripTone = computed(() => {
  if (props.guidance?.tone === 'neutral' || ['disabled', 'unknown'].includes(props.guidance?.key)) return 'neutral'
  if (props.guidance?.tone === 'danger') return 'danger'
  if (props.guidance?.tone === 'warning') return 'warning'
  if (props.guidance?.tone === 'success' || props.pathHealthy) return 'success'
  return 'info'
})

const entryAgentId = computed(() => (props.trafficStatsEnabled ? props.service?.entry_agent_id || null : null))
const summaryQuery = useTrafficSummary(entryAgentId)
const trafficState = computed(() => resolveServiceTrafficState(summaryQuery.data.value, props.service?.id, { enabled: props.trafficStatsEnabled }))
const trafficText = computed(() => {
  const used = props.service?.traffic?.used_bytes
  if (used != null && used !== '' && Number.isFinite(Number(used))) return formatBytes(Number(used))
  if (trafficState.value.bucket?.accounted_bytes != null) return formatBytes(trafficState.value.bucket.accounted_bytes)
  if (summaryQuery.isLoading.value) return '…'
  if (summaryQuery.isError.value) return t('serviceCenter.traffic.unavailable')
  return t('serviceCenter.traffic.noData')
})

// The sparkline is secondary: it loads after the first paint.
const sparkReady = ref(false)
let sparkTimer = null
onMounted(() => {
  sparkTimer = setTimeout(() => { sparkReady.value = true }, 400)
})
onBeforeUnmount(() => {
  if (sparkTimer) clearTimeout(sparkTimer)
})
const sparkAgent = computed(() => (sparkReady.value ? entryAgentId.value : null))
const trendParams = computed(() => ({
  granularity: 'day',
  scope_type: 'service',
  scope_id: String(props.service?.id || '')
}))
const trendQuery = useTrafficTrend(sparkAgent, trendParams)
const sparkPoints = computed(() => {
  const direction = summaryQuery.data.value?.policy?.direction || summaryQuery.data.value?.direction
  const points = normalizeTrafficTrendPoints(trendQuery.data.value, direction).slice(-SPARK_DAYS)
  if (points.length < 2 || points.some(point => point.accounted_bytes == null)) return ''
  const values = points.map(point => point.accounted_bytes)
  const max = Math.max(1, ...values)
  const step = 100 / (values.length - 1)
  return values.map((value, index) => `${(index * step).toFixed(1)},${(22 - (value / max) * 20).toFixed(1)}`).join(' ')
})
const sparkAreaPoints = computed(() => (sparkPoints.value ? `0,24 ${sparkPoints.value} 100,24` : ''))

</script>

<style scoped>
.svc-strip {
  --strip-accent: var(--color-info-mark);
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(13rem, 25%);
  align-items: start;
  gap: var(--space-4) var(--space-6);
  min-width: 0;
  padding: var(--space-5);
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-subtle);
  border-left: 2.5px solid var(--strip-accent);
  border-radius: var(--radius-xl);
  box-sizing: border-box;
}

.svc-strip[data-tone="success"] { --strip-accent: var(--color-success-mark); }
.svc-strip[data-tone="warning"] { --strip-accent: var(--color-warning-mark); }
.svc-strip[data-tone="danger"] { --strip-accent: var(--color-danger-mark); }
.svc-strip[data-tone="neutral"] { --strip-accent: var(--color-neutral-mark); }

.svc-strip--single { grid-template-columns: minmax(0, 1fr); }

.svc-strip__access {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-1-5);
  min-width: 0;
  overflow-wrap: break-word;
  word-break: normal;
}

.svc-strip__head {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  min-width: 0;
}

.svc-strip__mark { --status-mark-size: 0.875rem; }

.svc-strip__title {
  margin: 0;
  font-size: var(--text-lg);
  font-weight: var(--font-semibold);
  line-height: var(--leading-tight);
  color: var(--color-text-primary);
}

.svc-strip__title[data-tone="danger"] { color: var(--color-danger-text); }
.svc-strip__title[data-tone="warning"] { color: var(--color-warning-text); }
.svc-strip__title[data-tone="success"] { color: var(--color-text-primary); }

.svc-strip__detail {
  margin: 0;
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  line-height: 1.6;
}

.svc-strip__traffic {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr);
  align-items: center;
  gap: var(--space-1-5) var(--space-3);
  min-width: 0;
  padding: var(--space-3) var(--space-3-5);
  border: 1px solid transparent;
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  color: var(--color-text-primary);
  font: inherit;
  text-align: start;
  cursor: pointer;
  transition:
    border-color var(--duration-fast) var(--ease-default),
    background-color var(--duration-fast) var(--ease-default);
}

.svc-strip__traffic:hover,
.svc-strip__traffic:focus-visible {
  border-color: var(--color-border-default);
  background: var(--color-bg-hover);
}

.svc-strip__traffic:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.svc-strip__label {
  grid-column: 1 / -1;
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  transition: color var(--duration-fast) var(--ease-default);
}

.svc-strip__label-icon {
  color: var(--color-text-tertiary);
  font-size: 0.875rem;
}

.svc-strip__traffic:hover .svc-strip__label { color: var(--color-primary); }

.svc-strip__metric {
  font-family: var(--font-mono);
  font-size: var(--text-xl);
  font-weight: var(--font-bold);
  letter-spacing: -0.025em;
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}

.svc-strip__spark { width: 100%; min-width: 0; max-width: 9rem; height: 1.75rem; justify-self: end; }
.svc-strip__spark-line {
  fill: none;
  stroke: var(--color-chart-1);
  stroke-width: 2;
  stroke-linecap: round;
  stroke-linejoin: round;
  vector-effect: non-scaling-stroke;
}

@media (max-width: 700px) {
  .svc-strip {
    grid-template-columns: minmax(0, 1fr);
    gap: var(--space-3);
    padding: var(--space-4);
  }
  .svc-strip__traffic {
    grid-template-columns: minmax(0, 1fr) auto;
    min-height: 2.5rem;
    padding: var(--space-2-5) var(--space-3);
  }
  .svc-strip__label { grid-column: auto; font-size: var(--text-sm); }
  .svc-strip__metric { font-size: var(--text-base); }
  .svc-strip__spark { display: none; }
}
</style>
