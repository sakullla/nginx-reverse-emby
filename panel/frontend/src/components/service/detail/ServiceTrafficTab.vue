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

      <!-- One figure; the lines of the chart carry received and sent. -->
      <div class="svc-traffic__usage" data-testid="service-traffic-metrics">
        <strong data-testid="service-traffic-accounted">{{ summaryValue('accounted_bytes') }}</strong>
        <span>{{ t('serviceCenter.healthStrip.trafficCycle') }}</span>
        <span v-if="sharePercent != null">{{ t('serviceCenter.traffic.ofNodeShare', { pct: sharePercent }) }}</span>
        <span v-if="hasDirections" data-testid="service-traffic-directions">
          {{ t('serviceCenter.traffic.cycleDirections', { rx: summaryValue('rx_bytes'), tx: summaryValue('tx_bytes') }) }}
        </span>
      </div>

      <TrafficTrendChart
        v-if="!trendQuery.isError.value || trendPoints.length"
        :points="trendPoints"
        :granularity="granularity"
        :as-table="showTable"
        :loading="trendQuery.isLoading.value"
        :empty-title="t('serviceCenter.traffic.emptyTitle')"
        :empty-description="t('serviceCenter.traffic.emptyDesc')"
      />
      <!-- Exact numbers and how they are counted belong to the table. -->
      <p v-if="showTable" class="svc-traffic__note" data-testid="service-traffic-scope-note">
        <span v-if="rangeLabel" data-testid="service-traffic-range-total">{{ t('serviceCenter.traffic.rangeTotal', { range: rangeLabel, total: rangeValue }) }}</span>
        <span>{{ t('serviceCenter.traffic.scopeNote', { node: entryAgentLabel, direction: directionLabel }) }}</span>
      </p>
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

const hasDirections = computed(() => bucket.value?.rx_bytes != null || bucket.value?.tx_bytes != null)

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
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2) var(--space-3);
}

.svc-traffic__title {
  margin: 0;
  font-size: var(--text-base);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.svc-traffic__controls {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  min-width: 0;
}

.svc-traffic__usage,
.svc-traffic__note {
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  gap: var(--space-1) var(--space-4);
  margin: 0;
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  font-variant-numeric: tabular-nums;
  overflow-wrap: anywhere;
}

.svc-traffic__usage strong {
  color: var(--color-text-primary);
  font-size: var(--text-xl);
  font-weight: var(--font-semibold);
  letter-spacing: -0.025em;
}
.svc-traffic__usage strong + span { margin-inline-start: calc(-1 * var(--space-2)); }
.svc-traffic__note { font-size: var(--text-xs); }

@container service-traffic (max-width: 23rem) {
  .svc-traffic__controls { width: 100%; }
  .svc-traffic__controls :deep(.base-segmented) { flex: 1; }
  .svc-traffic__controls :deep(.base-segmented__item) { flex: 1; padding-inline: var(--space-1-5); }
}
</style>
