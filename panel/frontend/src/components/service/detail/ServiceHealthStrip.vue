<template>
  <section
    class="svc-strip"
    :aria-label="t('serviceCenter.healthStrip.aria')"
    data-testid="service-health-strip"
  >
    <div class="svc-strip__access" data-testid="health-tile-access">
      <div class="svc-strip__heading">
        <h2 :data-tone="guidance.tone" :data-testid="pathHealthy ? 'overview-healthy-badge' : undefined">
          {{ guidance.title }}
        </h2>
        <slot name="actions" />
      </div>
      <p class="svc-strip__detail" data-testid="health-access-detail">{{ guidance.text }}</p>
      <slot />
    </div>

    <button
      type="button"
      class="svc-strip__traffic"
      :disabled="!trafficStatsEnabled"
      data-testid="health-tile-traffic"
      @click="$emit('activity')"
    >
      <div class="svc-strip__label-row">
        <span class="svc-strip__label">{{ trafficStatsEnabled ? t('serviceCenter.healthStrip.trafficCycle') : t('serviceCenter.healthStrip.trafficDisabled') }}</span>
        <span v-if="trafficStatsEnabled" class="svc-strip__trend-cue">
          {{ t('serviceCenter.healthStrip.viewTrend') }}
          <span class="i-ph-caret-right" aria-hidden="true"></span>
        </span>
      </div>
      <span class="svc-strip__metric" data-testid="health-traffic-total">
        {{ trafficText }}
      </span>
      <svg
        v-if="sparkPoints"
        class="svc-strip__spark"
        viewBox="0 0 100 24"
        preserveAspectRatio="none"
        aria-hidden="true"
        data-testid="health-traffic-spark"
      >
        <polygon class="svc-strip__spark-area" :points="sparkAreaPoints" />
        <polyline class="svc-strip__spark-line" :points="sparkPoints" />
      </svg>
    </button>
  </section>
</template>

<script setup>
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { resolveServiceTrafficState } from '../list/servicePresenter.js'
import { useTrafficSummary, useTrafficTrend } from '../../../hooks/useTraffic.js'
import { formatBytes, normalizeTrafficTrendPoints } from '../../../utils/trafficStats.js'
import { useI18n } from '../../../i18n'

const SPARK_DAYS = 14

const props = defineProps({
  service: { type: Object, required: true },
  guidance: { type: Object, required: true },
  pathHealthy: Boolean,
  trafficStatsEnabled: { type: Boolean, default: true }
})
defineEmits(['activity'])
const { t } = useI18n()

const entryAgentId = computed(() => (props.trafficStatsEnabled ? props.service?.entry_agent_id || null : null))
const summaryQuery = useTrafficSummary(entryAgentId)
const trafficState = computed(() => resolveServiceTrafficState(summaryQuery.data.value, props.service?.id, { enabled: props.trafficStatsEnabled }))
const trafficText = computed(() => {
  if (!props.trafficStatsEnabled) return '—'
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
  if (points.length < 2) return ''
  const values = points.map((item) => Number(item.accounted_bytes) || 0)
  const max = Math.max(1, ...values)
  const step = 100 / (values.length - 1)
  return values.map((value, index) => `${(index * step).toFixed(1)},${(22 - (value / max) * 20).toFixed(1)}`).join(' ')
})
const sparkAreaPoints = computed(() => (sparkPoints.value ? `0,24 ${sparkPoints.value} 100,24` : ''))

</script>

<style scoped>
.svc-strip {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(15rem, 30%);
  min-width: 0;
  border-radius: var(--radius-card);
  background: var(--color-bg-surface);
  box-shadow: var(--shadow-surface);
  overflow: hidden;
}

.svc-strip__access,
.svc-strip__traffic {
  display: grid;
  align-content: center;
  gap: var(--space-1);
  min-width: 0;
  padding: var(--space-4) var(--space-5);
  overflow-wrap: anywhere;
}

.svc-strip__access { grid-template-columns: minmax(0, 1fr); }

.svc-strip__heading,
.svc-strip__label-row {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--space-1) var(--space-4);
}

.svc-strip__heading h2 {
  margin: 0;
  font-size: var(--text-base);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.svc-strip__heading [data-tone="danger"] { color: var(--color-danger); }
.svc-strip__heading [data-tone="warning"] { color: var(--color-warning); }
.svc-strip__heading [data-tone="success"] { color: var(--color-success); }

.svc-strip__detail {
  margin: 0;
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  line-height: 1.6;
}

.svc-strip__traffic {
  grid-template-columns: minmax(0, auto) minmax(0, 1fr);
  align-items: center;
  column-gap: var(--space-3);
  border: 0;
  border-inline-start: 1px solid var(--color-border-subtle);
  background: transparent;
  color: var(--color-text-primary);
  font: inherit;
  text-align: start;
  cursor: pointer;
  transition: background-color var(--duration-fast) var(--ease-default);
}

.svc-strip__traffic:hover:not(:disabled) { background: var(--color-bg-subtle); }
.svc-strip__traffic:disabled { cursor: default; }
.svc-strip__traffic:focus-visible { outline-offset: -3px; }

.svc-strip__label-row {
  grid-column: 1 / -1;
  justify-content: space-between;
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
}

.svc-strip__trend-cue {
  display: inline-flex;
  align-items: center;
  gap: 2px;
  color: var(--color-primary);
}

.svc-strip__metric {
  font-size: var(--text-xl);
  font-weight: var(--font-semibold);
  letter-spacing: -0.025em;
  font-variant-numeric: tabular-nums;
}

.svc-strip__spark { width: 100%; min-width: 0; max-width: 9rem; height: 1.625rem; justify-self: end; }
.svc-strip__spark-area { fill: var(--color-primary-subtle); }
.svc-strip__spark-line {
  fill: none;
  stroke: var(--color-primary);
  stroke-width: 1.5;
  vector-effect: non-scaling-stroke;
}

@media (max-width: 700px) {
  .svc-strip { grid-template-columns: minmax(0, 1fr); }
  .svc-strip__access { padding: var(--space-3) var(--space-4); }
  .svc-strip__traffic {
    grid-template-columns: minmax(0, auto) minmax(0, 1fr) minmax(0, auto);
    min-height: 3rem;
    padding: var(--space-2) var(--space-4);
    border-inline-start: 0;
    border-block-start: 1px solid var(--color-border-subtle);
    column-gap: var(--space-2);
    font-size: var(--text-xs);
  }
  .svc-strip__label-row { display: contents; }
  .svc-strip__label { color: var(--color-text-secondary); }
  .svc-strip__metric { grid-column: 2; grid-row: 1; font-size: var(--text-base); }
  .svc-strip__trend-cue { grid-column: 3; grid-row: 1; }
  .svc-strip__spark { display: none; }
}
</style>
