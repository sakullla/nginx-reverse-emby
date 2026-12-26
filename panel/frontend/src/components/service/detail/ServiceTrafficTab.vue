<template>
  <div class="svc-traffic" data-testid="service-traffic-tab">
    <BaseCallout
      v-if="!trafficStatsEnabled"
      tone="neutral"
      :title="t('serviceCenter.traffic.disabledTitle')"
      data-testid="service-traffic-disabled"
    >
      {{ t('serviceCenter.traffic.disabledDesc') }}
    </BaseCallout>

    <template v-else>
      <header class="svc-traffic__head">
        <h3 class="svc-traffic__title">{{ t('serviceCenter.traffic.title') }}</h3>
        <div class="svc-traffic__controls">
          <BaseSegmented
            v-model="granularity"
            :options="granularityOptions"
            :aria-label="t('serviceCenter.traffic.granularityAria')"
            size="sm"
            data-testid="service-traffic-granularity"
          />
          <TrafficTableToggle v-model="showTable" data-testid="service-traffic-table" />
        </div>
        <p class="svc-traffic__subtitle" data-testid="service-traffic-scope-note">
          {{ t('serviceCenter.traffic.scopeNote', { node: entryAgentLabel, direction: directionLabel }) }}
        </p>
      </header>

      <BaseCallout
        v-if="errorLabel"
        compact
        inline-actions
        live
        tone="warning"
        data-testid="service-traffic-error"
      >
        {{ errorLabel }}
        <template #actions>
          <BaseButton
            variant="secondary"
            size="sm"
            :loading="retrying"
            data-testid="service-traffic-retry"
            @click="retryFailed"
          >
            {{ t('common.retry') }}
          </BaseButton>
        </template>
      </BaseCallout>

      <dl class="svc-traffic__metrics" data-testid="service-traffic-metrics">
        <div class="svc-traffic__metric">
          <dt>{{ t('serviceCenter.traffic.accounted') }}</dt>
          <dd data-testid="service-traffic-accounted">{{ summaryValue('accounted_bytes') }}</dd>
          <span v-if="sharePercent != null" class="svc-traffic__metric-hint">
            {{ t('serviceCenter.traffic.ofNodeShare', { pct: sharePercent }) }}
          </span>
        </div>
        <div class="svc-traffic__metric">
          <dt>{{ t('serviceCenter.traffic.rx') }}</dt>
          <dd>{{ summaryValue('rx_bytes') }}</dd>
        </div>
        <div class="svc-traffic__metric">
          <dt>{{ t('serviceCenter.traffic.tx') }}</dt>
          <dd>{{ summaryValue('tx_bytes') }}</dd>
        </div>
        <div class="svc-traffic__metric">
          <dt>{{ t('serviceCenter.traffic.periodTotal') }}</dt>
          <dd data-testid="service-traffic-range-total">{{ rangeValue }}</dd>
          <span v-if="rangeLabel" class="svc-traffic__metric-hint">{{ rangeLabel }}</span>
        </div>
      </dl>

      <section v-if="!trendQuery.isError.value || trendPoints.length" class="svc-traffic__chart-card">
        <TrafficTrendChart
          :points="trendPoints"
          :granularity="granularity"
          :as-table="showTable"
          :loading="trendQuery.isLoading.value"
          :empty-title="t('serviceCenter.traffic.emptyTitle')"
          :empty-description="t('serviceCenter.traffic.emptyDesc')"
        />
      </section>
    </template>
  </div>
</template>

<script setup>
import { computed, ref } from 'vue'
import { BaseButton, BaseCallout, BaseSegmented } from '../../base'
import TrafficTableToggle from '../../traffic/TrafficTableToggle.vue'
import TrafficTrendChart from '../../traffic/TrafficTrendChart.vue'
import { useTrafficSummary, useTrafficTrend } from '../../../hooks/useTraffic.js'
import { formatBytes, formatTrafficPeriod, normalizeTrafficTrendPoints } from '../../../utils/trafficStats.js'
import { useI18n } from '../../../i18n'
import { findAgentName, resolveServiceTrafficState } from '../list/servicePresenter.js'

const props = defineProps({
  service: { type: Object, required: true },
  agents: { type: Array, default: () => [] },
  trafficStatsEnabled: { type: Boolean, default: true }
})

const { t } = useI18n()

const showTable = ref(false)
const granularity = ref('day')
const granularityOptions = computed(() => [
  { value: 'hour', label: t('serviceCenter.traffic.granularity.hour') },
  { value: 'day', label: t('serviceCenter.traffic.granularity.day') },
  { value: 'month', label: t('serviceCenter.traffic.granularity.month') }
])

const activeAgentId = computed(() => (props.trafficStatsEnabled ? props.service?.entry_agent_id : null))
const entryAgentLabel = computed(() => findAgentName(props.service?.entry_agent_id, props.agents) || '—')

const summaryQuery = useTrafficSummary(activeAgentId)

const trendParams = computed(() => ({
  granularity: granularity.value,
  scope_type: 'service',
  scope_id: String(props.service?.id || '')
}))
const trendQuery = useTrafficTrend(activeAgentId, trendParams)

const direction = computed(() => summaryQuery.data.value?.policy?.direction || summaryQuery.data.value?.direction || 'both')
const directionLabel = computed(() => {
  if (!summaryQuery.data.value) return '—'
  const key = `serviceCenter.traffic.directions.${direction.value}`
  const translated = t(key)
  return translated === key ? direction.value : translated
})

const trafficState = computed(() => resolveServiceTrafficState(
  summaryQuery.data.value,
  props.service?.id,
  { enabled: props.trafficStatsEnabled }
))

const bucket = computed(() => trafficState.value.bucket)
const sharePercent = computed(() => {
  const { bucket, nodeTotal } = trafficState.value
  if (bucket?.accounted_bytes == null || nodeTotal <= 0) return null
  const percent = bucket.accounted_bytes / nodeTotal * 100
  return percent > 0 && percent < 1 ? '<1' : Math.round(percent)
})

const trendPoints = computed(() => normalizeTrafficTrendPoints(trendQuery.data.value, direction.value))
const rangeLabel = computed(() => {
  const times = trendPoints.value.map(point => formatTrafficPeriod(point, granularity.value)).filter(Boolean).sort()
  const first = times[0]
  const last = times.at(-1)
  return first === last ? first : `${first} – ${last}`
})
const rangeValue = computed(() => {
  if (trendQuery.isLoading.value) return '…'
  if (!trendPoints.value.length) return trendQuery.isError.value ? '—' : t('serviceCenter.traffic.noData')
  return formatBytes(trendPoints.value.reduce((total, point) => total + point.accounted_bytes, 0))
})

function summaryValue(key) {
  if (bucket.value?.[key] != null) return formatBytes(bucket.value[key])
  if (summaryQuery.isLoading.value) return '…'
  return summaryQuery.isError.value ? '—' : t('serviceCenter.traffic.noData')
}

const errorLabel = computed(() => {
  if (summaryQuery.isError.value && trendQuery.isError.value) return t('overview.traffic.errorFallback')
  if (summaryQuery.isError.value) return t('serviceCenter.traffic.summaryFailed')
  if (trendQuery.isError.value) return t('serviceCenter.traffic.trendFailed')
  return ''
})
const retrying = computed(() => (summaryQuery.isError.value && summaryQuery.isFetching.value)
  || (trendQuery.isError.value && trendQuery.isFetching.value))

function retryFailed() {
  if (retrying.value) return
  if (summaryQuery.isError.value) summaryQuery.refetch()
  if (trendQuery.isError.value) trendQuery.refetch()
}
</script>

<style scoped>
.svc-traffic {
  container: service-traffic / inline-size;
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-4);
  min-width: 0;
}

.svc-traffic__head {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  align-items: center;
  gap: 2px var(--space-3);
}

.svc-traffic__title {
  margin: 0;
  font-size: var(--text-base);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.svc-traffic__subtitle,
.svc-traffic__metric dt,
.svc-traffic__metric-hint {
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  overflow-wrap: anywhere;
  margin: 0;
}

.svc-traffic__controls {
  grid-column: 2;
  grid-row: 1 / span 2;
  display: flex;
  align-items: center;
  gap: var(--space-2);
  min-width: 0;
}

.svc-traffic__metrics {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: var(--space-3) 0;
  margin: 0;
  padding: var(--space-3) 0;
  border-block: 1px solid var(--color-border-subtle);
}

.svc-traffic__metric {
  display: grid;
  align-content: start;
  gap: var(--space-1);
  padding-inline: var(--space-4);
  border-inline-start: 1px solid var(--color-border-subtle);
  font-variant-numeric: tabular-nums;
  min-width: 0;
}

.svc-traffic__metric:first-child {
  border: 0;
  padding-inline-start: 0;
}

.svc-traffic__metric:last-child { padding-inline-end: 0; }

.svc-traffic__metric dd {
  margin: 0;
  font-size: var(--text-lg);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
  overflow-wrap: anywhere;
}

.svc-traffic__metric-hint { font-size: var(--text-2xs); }
.svc-traffic__chart-card { min-width: 0; }

@container service-traffic (max-width: 43rem) {
  .svc-traffic__metrics {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .svc-traffic__metric:nth-child(odd) {
    padding-inline: 0 var(--space-2);
    border-inline-start: 0;
  }

  .svc-traffic__metric:nth-child(even) { padding-inline: var(--space-3) 0; }
  .svc-traffic__metric dd { font-size: var(--text-base); }
  .svc-traffic__controls { grid-row: 1; }
  .svc-traffic__subtitle { grid-column: 1 / -1; }
}

@container service-traffic (max-width: 23rem) {
  .svc-traffic__head { grid-template-columns: minmax(0, 1fr); }
  .svc-traffic__controls {
    grid-row: 3;
    grid-column: 1;
    margin-top: var(--space-2);
  }
  .svc-traffic__controls :deep(.base-segmented) { flex: 1; }
  .svc-traffic__controls :deep(.base-segmented__item) { flex: 1; padding-inline: var(--space-1-5); }
}
</style>
