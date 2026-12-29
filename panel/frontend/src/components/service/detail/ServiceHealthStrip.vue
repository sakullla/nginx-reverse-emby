<template>
  <section
    class="svc-strip"
    :class="{ 'svc-strip--single': !trafficStatsEnabled }"
    :aria-label="t('serviceCenter.healthStrip.aria')"
    data-testid="service-health-strip"
  >
    <div class="svc-strip__access" data-testid="health-tile-access">
      <h2 class="svc-strip__title" :data-tone="guidance.tone" :data-testid="pathHealthy ? 'overview-healthy-badge' : undefined">
        {{ guidance.title }}
      </h2>
      <p class="svc-strip__detail" data-testid="health-access-detail">{{ detail || guidance.text }}</p>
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
  // More specific explanation than the one of the guidance.
  detail: { type: String, default: '' },
  pathHealthy: Boolean,
  trafficStatsEnabled: { type: Boolean, default: true }
})
defineEmits(['activity'])
const { t } = useI18n()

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
  grid-template-columns: minmax(0, 1fr) minmax(12.5rem, 24%);
  align-items: start;
  gap: var(--space-4) var(--space-6);
  min-width: 0;
  padding: var(--space-5);
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-xl);
  box-shadow: var(--shadow-surface);
  box-sizing: border-box;
}

.svc-strip--single { grid-template-columns: minmax(0, 1fr); }

.svc-strip__access {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-1);
  min-width: 0;
  overflow-wrap: anywhere;
}

.svc-strip__title {
  margin: 0;
  font-size: var(--text-lg);
  font-weight: var(--font-semibold);
  line-height: var(--leading-tight);
  color: var(--color-text-primary);
}

.svc-strip__title[data-tone="danger"] { color: var(--color-danger); }
.svc-strip__title[data-tone="warning"] { color: var(--color-warning); }
.svc-strip__title[data-tone="success"] { color: var(--color-success); }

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
  gap: var(--space-1) var(--space-3);
  min-width: 0;
  padding: var(--space-3) var(--space-3-5);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  color: var(--color-text-primary);
  font: inherit;
  text-align: start;
  cursor: pointer;
  transition: border-color var(--duration-fast) var(--ease-default), background-color var(--duration-fast) var(--ease-default);
}

.svc-strip__traffic:hover,
.svc-strip__traffic:focus-visible {
  border-color: var(--color-border-strong);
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
  transition: color var(--duration-fast) var(--ease-default);
}

.svc-strip__traffic:hover .svc-strip__label { color: var(--color-primary); }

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
