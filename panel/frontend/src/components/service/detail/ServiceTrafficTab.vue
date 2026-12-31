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

    <SectionCard v-else :title="t('serviceCenter.traffic.title')">
      <template #actions>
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
      </template>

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

      <dl class="svc-traffic__usage" data-testid="service-traffic-metrics">
        <div>
          <dt><span class="i-ph-chart-line" aria-hidden="true"></span>{{ t('serviceCenter.healthStrip.trafficCycle') }}</dt>
          <dd data-testid="service-traffic-accounted">{{ summaryValue('accounted_bytes') }}</dd>
        </div>
        <div class="svc-traffic__rx">
          <dt><span class="i-ph-arrow-down-left" aria-hidden="true"></span>{{ t('overview.traffic.received') }} RX</dt>
          <dd data-testid="service-traffic-rx">{{ summaryValue('rx_bytes') }}</dd>
        </div>
        <div class="svc-traffic__tx">
          <dt><span class="i-ph-arrow-up-right" aria-hidden="true"></span>{{ t('overview.traffic.sent') }} TX</dt>
          <dd data-testid="service-traffic-tx">{{ summaryValue('tx_bytes') }}</dd>
        </div>
        <div>
          <dt>{{ t('serviceCenter.traffic.nodeShare') }}</dt>
          <dd data-testid="service-traffic-share">
            <span
              v-if="shareRatio != null && shareRatio <= 100"
              class="svc-traffic__share"
              :style="{ '--share': shareRatio + '%' }"
              aria-hidden="true"
            ></span>
            {{ sharePercent }}
          </dd>
        </div>
      </dl>

      <TrafficTrendChart
        v-if="!trendQuery.isError.value || trendPoints.length"
        :points="trendPoints"
        :granularity="granularity"
        :as-table="showTable"
        :loading="trendQuery.isLoading.value"
        :empty-title="t('serviceCenter.traffic.emptyTitle')"
        :empty-description="t('serviceCenter.traffic.emptyDesc')"
      />
      <p class="svc-traffic__note" data-testid="service-traffic-scope-note">
        <span v-if="rangeLabel" data-testid="service-traffic-range-total">{{ t('serviceCenter.traffic.rangeTotal', { range: rangeLabel, total: rangeValue }) }}</span>
        <span>{{ t('serviceCenter.traffic.scopeNote', { node: entryAgentLabel, direction: directionLabel }) }}</span>
      </p>
    </SectionCard>
  </div>
</template>

<script setup>
import { computed, ref } from 'vue'
import { BaseButton, BaseCallout, BaseSegmented, SectionCard } from '../../base'
import TrafficTableToggle from '../../traffic/TrafficTableToggle.vue'
import TrafficTrendChart from '../../traffic/TrafficTrendChart.vue'
import { useTrafficSummary, useTrafficTrend } from '../../../hooks/useTraffic.js'
import { formatBytes, formatTrafficPeriod, normalizeTrafficTrendPoints, trafficRangeTotal } from '../../../utils/trafficStats.js'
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
const shareRatio = computed(() => {
  const { bucket, nodeTotal } = trafficState.value
  if (bucket?.accounted_bytes == null || nodeTotal <= 0) return null
  return bucket.accounted_bytes / nodeTotal * 100
})
const sharePercent = computed(() => {
  if (shareRatio.value == null) return '—'
  if (shareRatio.value > 0 && shareRatio.value < 1) return '<1%'
  return Math.round(shareRatio.value) + '%'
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
  const total = trafficRangeTotal(trendPoints.value)
  return total == null ? '—' : formatBytes(total)
})

function summaryValue(key) {
  if (bucket.value?.[key] != null) return formatBytes(bucket.value[key])
  if (summaryQuery.isLoading.value) return '…'
  return summaryQuery.isError.value || key !== 'accounted_bytes' ? '—' : t('serviceCenter.traffic.noData')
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

.svc-traffic :deep(.section-block__header) {
  align-items: center;
  gap: var(--space-2) var(--space-3);
}

.svc-traffic__controls {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  min-width: 0;
}

.svc-traffic__usage {
  --metric-color: var(--color-chart-1);
  --gutter: var(--space-4);
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: var(--space-3) 0;
  margin: 0;
  padding-block: var(--space-3);
  border-radius: var(--radius-lg);
  border: 1px solid var(--color-border-subtle);
  background: var(--color-bg-subtle);
  overflow-wrap: break-word;
  word-break: normal;
}

.svc-traffic__usage > div {
  padding-inline: var(--gutter);
}

.svc-traffic__usage > div + div {
  border-inline-start: 1px solid var(--color-border-default);
}

.svc-traffic__rx { --metric-color: var(--color-chart-2); }
.svc-traffic__tx { --metric-color: var(--color-chart-3); }

.svc-traffic__usage dt,
.svc-traffic__usage dd {
  display: flex;
  align-items: center;
  gap: var(--space-1-5);
  margin: 0;
  min-width: 0;
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
}

.svc-traffic__usage dt > span {
  flex-shrink: 0;
  color: var(--metric-color);
  font-size: var(--text-sm);
}

.svc-traffic__usage dd {
  margin-top: var(--space-1);
  font-size: var(--text-xl);
  font-weight: var(--font-semibold);
  font-variant-numeric: tabular-nums;
  letter-spacing: -0.02em;
  line-height: 1.3;
  color: var(--color-text-primary);
}

.svc-traffic__share {
  width: 1em;
  height: 1em;
  border-radius: 50%;
  background: conic-gradient(var(--metric-color) var(--share), var(--color-border-default) 0);
  mask: radial-gradient(closest-side, transparent 64%, #000 67%);
}

.svc-traffic :deep(.traffic-trend-chart) { height: clamp(13rem, 21vw, 17.5rem); }

.svc-traffic__note {
  display: flex;
  flex-wrap: wrap;
  justify-content: space-between;
  gap: var(--space-1) var(--space-4);
  margin: 0;
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  font-variant-numeric: tabular-nums;
  overflow-wrap: break-word;
  word-break: normal;
}

@container service-traffic (width < 41rem) {
  .svc-traffic__usage { --gutter: var(--space-3); grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .svc-traffic__usage > div:nth-child(odd) { border-inline-start: 0; }
  .svc-traffic__usage dd { font-size: var(--text-lg); }
}

@container service-traffic (width < 27rem) {
  .svc-traffic :deep(.section-block__actions),
  .svc-traffic__controls { width: 100%; }
  .svc-traffic__controls :deep(.base-segmented) { flex: 1; }
  .svc-traffic__controls :deep(.base-segmented__item) { flex: 1; padding-inline: var(--space-1-5); }
}

@container service-traffic (width < 20rem) {
  .svc-traffic__usage { --gutter: var(--space-2); }
  .svc-traffic__usage dd { font-size: var(--text-base); }
}
</style>
