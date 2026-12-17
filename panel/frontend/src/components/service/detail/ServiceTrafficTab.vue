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
      <div class="svc-traffic__head">
        <div class="svc-traffic__scope">
          <h4 class="svc-traffic__title">{{ t('serviceCenter.traffic.title') }}</h4>
          <p class="svc-traffic__subtitle" data-testid="service-traffic-scope-note">
            {{ t('serviceCenter.traffic.scopeNote', { node: entryAgentLabel, direction: directionLabel }) }}
          </p>
        </div>

        <BaseSegmented
          v-model="granularity"
          :options="granularityOptions"
          :aria-label="t('serviceCenter.traffic.granularityAria')"
          size="sm"
          data-testid="service-traffic-granularity"
        />
      </div>

      <!-- Summary cards: explicitly show No Data when missing, never fake 0 (R10) -->
      <div class="svc-traffic__metrics" data-testid="service-traffic-metrics">
        <div class="svc-traffic__metric">
          <span class="svc-traffic__metric-label">{{ t('serviceCenter.traffic.accounted') }}</span>
          <strong class="svc-traffic__metric-value" data-testid="service-traffic-accounted">
            {{ hasBucket ? formatBytes(bucket.accounted_bytes) : t('serviceCenter.traffic.noData') }}
          </strong>
          <span v-if="hasBucket && sharePercent != null" class="svc-traffic__metric-hint">
            {{ t('serviceCenter.traffic.ofNodeShare', { pct: sharePercent }) }}
          </span>
        </div>

        <div class="svc-traffic__metric">
          <span class="svc-traffic__metric-label">{{ t('serviceCenter.traffic.rx') }}</span>
          <strong class="svc-traffic__metric-value">
            {{ hasBucket ? formatBytes(bucket.rx_bytes) : t('serviceCenter.traffic.noData') }}
          </strong>
        </div>

        <div class="svc-traffic__metric">
          <span class="svc-traffic__metric-label">{{ t('serviceCenter.traffic.tx') }}</span>
          <strong class="svc-traffic__metric-value">
            {{ hasBucket ? formatBytes(bucket.tx_bytes) : t('serviceCenter.traffic.noData') }}
          </strong>
        </div>

        <div class="svc-traffic__metric">
          <span class="svc-traffic__metric-label">{{ t('serviceCenter.traffic.periodTotal') }}</span>
          <strong class="svc-traffic__metric-value">
            {{ trendPoints.length ? formatBytes(trendTotal) : t('serviceCenter.traffic.noData') }}
          </strong>
        </div>
      </div>

      <section class="svc-traffic__chart-card">
        <TrafficTrendChart
          :points="trendPoints"
          :granularity="granularity"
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
import { BaseCallout, BaseSegmented } from '../../base'
import TrafficTrendChart from '../../traffic/TrafficTrendChart.vue'
import { useTrafficSummary, useTrafficTrend } from '../../../hooks/useTraffic.js'
import { formatBytes, normalizeTrafficTrendPoints } from '../../../utils/trafficStats.js'
import { useI18n } from '../../../i18n'
import { findAgentName, resolveServiceTrafficState } from '../list/servicePresenter.js'

const props = defineProps({
  service: { type: Object, required: true },
  agents: { type: Array, default: () => [] },
  trafficStatsEnabled: { type: Boolean, default: true }
})

const { t } = useI18n()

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
  const key = `serviceCenter.traffic.directions.${direction.value}`
  const translated = t(key)
  return translated === key ? direction.value : translated
})

const trafficState = computed(() => resolveServiceTrafficState(
  summaryQuery.data.value,
  props.service?.id,
  { enabled: props.trafficStatsEnabled }
))

const hasBucket = computed(() => trafficState.value.state === 'ready' && Boolean(trafficState.value.bucket))
const bucket = computed(() => trafficState.value.bucket)

const sharePercent = computed(() => {
  if (!hasBucket.value) return null
  const nodeTotal = trafficState.value.nodeTotal
  if (!nodeTotal || nodeTotal <= 0) return null
  return Math.round((bucket.value.accounted_bytes / nodeTotal) * 100)
})

const trendPoints = computed(() => normalizeTrafficTrendPoints(trendQuery.data.value ?? [], direction.value))
const trendTotal = computed(() => trendPoints.value.reduce((acc, item) => acc + (Number(item.accounted_bytes) || 0), 0))
</script>

<style scoped>
.svc-traffic {
  display: grid;
  gap: var(--space-4);
  min-width: 0;
}

.svc-traffic__head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: var(--space-3);
}

.svc-traffic__scope {
  display: grid;
  gap: 2px;
}

.svc-traffic__title {
  margin: 0;
  font-size: var(--text-base);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.svc-traffic__subtitle {
  margin: 0;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.svc-traffic__metrics {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: var(--space-3);
}

.svc-traffic__metric {
  display: grid;
  gap: 4px;
  padding: var(--space-3-5, 0.875rem);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-card);
  background: var(--color-bg-surface);
  min-width: 0;
}

.svc-traffic__metric-label {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.svc-traffic__metric-value {
  font-family: var(--font-mono);
  font-size: var(--text-lg);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
  font-variant-numeric: tabular-nums;
}

.svc-traffic__metric-hint {
  font-size: var(--text-2xs);
  color: var(--color-text-tertiary);
}

.svc-traffic__chart-card {
  padding: var(--space-4);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-card);
  background: var(--color-bg-surface);
  min-width: 0;
}

@media (max-width: 900px) {
  .svc-traffic__metrics {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

@media (max-width: 520px) {
  .svc-traffic__metrics {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
