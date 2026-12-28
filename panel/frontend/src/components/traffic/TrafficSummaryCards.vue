<template>
  <div class="traffic-summary-cards" :class="{ 'traffic-summary-cards--loading': showLoading }">
    <div
      v-if="showLoading"
      class="traffic-summary-cards__loading"
      data-testid="traffic-summary-loading"
      role="status"
      aria-live="polite"
    >
      {{ t('overview.traffic.summary.loading') }}
    </div>
    <dl v-else class="traffic-summary-cards__grid">
      <div class="traffic-summary-card__metric">
        <dt class="traffic-summary-card__label">{{ t('overview.traffic.summary.totalTraffic') }}</dt>
        <dd class="traffic-summary-card__value" data-testid="traffic-summary-used">{{ formatBytes(displayedUsedBytes) }}</dd>
        <dd class="traffic-summary-card__sub" data-testid="traffic-summary-updown">
          <span data-testid="traffic-summary-down">↓ {{ formatBytes(summary.rx_bytes) }}</span>
          <span data-testid="traffic-summary-up">↑ {{ formatBytes(summary.tx_bytes) }}</span>
        </dd>
      </div>
      <div v-if="hasQuota" class="traffic-summary-card__metric">
        <dt class="traffic-summary-card__label">{{ t('overview.traffic.summary.remaining') }}</dt>
        <dd class="traffic-summary-card__value" data-testid="traffic-summary-remaining">{{ remainingDisplay }}</dd>
        <dd v-if="usedSub" class="traffic-summary-card__sub" data-testid="traffic-summary-used-sub">{{ usedSub }}</dd>
      </div>
      <div v-if="rateRows.length" class="traffic-summary-card__metric">
        <dt class="traffic-summary-card__label">{{ t('overview.traffic.summary.currentRate') }}</dt>
        <dd class="traffic-summary-card__value traffic-summary-card__value--rates">
          <span v-for="row in rateRows" :key="row.key" data-testid="traffic-summary-card-rate-row">{{ row.arrow }} {{ row.value }}</span>
        </dd>
      </div>
    </dl>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { agentTrafficBytes, formatBytes, formatPercentage, formatQuota, usagePercent } from '../../utils/trafficStats.js'
import { rate } from '../../utils/agentMetrics.js'
import { useI18n } from '../../i18n/index.js'

const { t } = useI18n()

const props = defineProps({
  summary: { type: Object, default: () => ({}) },
  networkMetrics: { type: Object, default: null },
  /** When true, show loading placeholder and never treat empty summary as unlimited. */
  loading: { type: Boolean, default: false }
})

const showLoading = computed(() => props.loading === true)

const displayedUsedBytes = computed(() => agentTrafficBytes(props.summary))

const percent = computed(() => usagePercent(displayedUsedBytes.value, props.summary.monthly_quota_bytes))

const hasQuota = computed(() => props.summary.monthly_quota_bytes != null && props.summary.monthly_quota_bytes !== '')

const usedSub = computed(() => {
  if (showLoading.value) return null
  if (!hasQuota.value) return null
  if (percent.value == null) return null
  return t('overview.traffic.summary.quotaSub', {
    pct: formatPercentage(percent.value),
    quota: formatQuota(props.summary.monthly_quota_bytes, t('overview.traffic.summary.unlimited'))
  })
})

const remainingDisplay = computed(() => {
  if (showLoading.value) return '—'
  if (props.summary.remaining_bytes != null && props.summary.remaining_bytes !== '') {
    return formatBytes(props.summary.remaining_bytes)
  }
  const used = displayedUsedBytes.value
  const quota = Number(props.summary.monthly_quota_bytes) || 0
  return formatBytes(Math.max(0, quota - used))
})

const rateRows = computed(() => {
  if (showLoading.value) return []
  const rx = props.networkMetrics?.rx_bytes_per_second
  const tx = props.networkMetrics?.tx_bytes_per_second
  const rows = []
  if (rx != null && rx !== '') {
    rows.push({ key: 'down', arrow: '↓', value: rate(rx) })
  }
  if (tx != null && tx !== '') {
    rows.push({ key: 'up', arrow: '↑', value: rate(tx) })
  }
  return rows
})
</script>

<style scoped>
.traffic-summary-cards {
  container-type: inline-size;
  min-height: 0;
}
.traffic-summary-cards__loading {
  color: var(--color-text-tertiary);
  font-size: var(--text-sm);
}
.traffic-summary-cards__grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: var(--space-4) clamp(1.5rem, 3vw, 2rem);
  margin: 0;
}
.traffic-summary-card__metric {
  display: grid;
  align-content: start;
  gap: var(--space-1);
  min-width: 0;
  overflow-wrap: anywhere;
}
.traffic-summary-card__metric dd { margin: 0; }
.traffic-summary-card__label,
.traffic-summary-card__sub {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
}
.traffic-summary-card__sub,
.traffic-summary-card__value--rates {
  display: flex;
  flex-wrap: wrap;
  gap: 0 var(--space-3);
}
.traffic-summary-card__value {
  color: var(--color-text-primary);
  font-size: var(--text-xl);
  font-weight: var(--font-semibold);
  font-variant-numeric: tabular-nums;
}
.traffic-summary-card__value--rates {
  align-items: center;
  min-height: calc(var(--text-xl) * 1.5);
  font-size: var(--text-base);
  font-weight: var(--font-medium);
}
@container (max-width: 34rem) {
  .traffic-summary-cards__grid { grid-template-columns: repeat(2, minmax(0, 1fr)); }
}
</style>
