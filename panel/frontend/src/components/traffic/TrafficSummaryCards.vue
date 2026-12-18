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
    <div v-else class="traffic-summary-cards__grid">
      <div class="traffic-summary-card__metric traffic-summary-card__metric--primary">
        <div class="traffic-summary-card__header">
          <svg class="traffic-summary-card__icon" aria-hidden="true" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <circle cx="12" cy="12" r="10"/>
            <path d="M12 2a10 10 0 0 1 10 10H12V2z"/>
          </svg>
          <span class="traffic-summary-card__label">{{ t('overview.traffic.summary.totalTraffic') }}</span>
          <button
            type="button"
            class="traffic-summary-card__action"
            data-testid="traffic-summary-open-analysis"
            :disabled="showLoading"
            @click.stop="$emit('open-analysis')"
          >
            {{ t('overview.traffic.summary.analyze') }}
          </button>
        </div>
        <span class="traffic-summary-card__value" data-testid="traffic-summary-used">{{ formatBytes(displayedUsedBytes) }}</span>
        <span v-if="usedSub" class="traffic-summary-card__sub" data-testid="traffic-summary-used-sub">{{ usedSub }}</span>
      </div>
      <div class="traffic-summary-card__metric traffic-summary-card__metric--primary">
        <div class="traffic-summary-card__header">
          <svg class="traffic-summary-card__icon" aria-hidden="true" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <path d="M12 2v4"/>
            <path d="M12 18v4"/>
            <path d="M4.93 4.93l2.83 2.83"/>
            <path d="M16.24 16.24l2.83 2.83"/>
            <path d="M2 12h4"/>
            <path d="M18 12h4"/>
            <path d="M4.93 19.07l2.83-2.83"/>
            <path d="M16.24 7.76l2.83-2.83"/>
          </svg>
          <span class="traffic-summary-card__label">{{ t('overview.traffic.summary.remaining') }}</span>
          <button
            type="button"
            class="traffic-summary-card__action"
            data-testid="traffic-summary-open-management"
            :disabled="showLoading"
            @click.stop="$emit('open-management')"
          >
            {{ t('overview.traffic.summary.manage') }}
          </button>
        </div>
        <span class="traffic-summary-card__value" data-testid="traffic-summary-remaining">{{ remainingDisplay }}</span>
        <span v-if="remainingSub" class="traffic-summary-card__sub" data-testid="traffic-summary-remaining-sub">{{ remainingSub }}</span>
      </div>
      <div class="traffic-summary-card__metric traffic-summary-card__metric--secondary" data-testid="traffic-summary-updown">
        <div class="traffic-summary-card__header">
          <svg class="traffic-summary-card__icon" aria-hidden="true" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <polyline points="17 11 21 7 17 3"/>
            <line x1="21" y1="7" x2="9" y2="7"/>
            <polyline points="7 21 3 17 7 13"/>
            <line x1="15" y1="17" x2="3" y2="17"/>
          </svg>
          <span class="traffic-summary-card__label">{{ t('overview.traffic.summary.upDown') }}</span>
        </div>
        <span class="traffic-summary-card__value traffic-summary-card__value--rates">
          <span class="traffic-summary-card__rate-row" data-testid="traffic-summary-up">↑ {{ formatBytes(summary.tx_bytes) }}</span>
          <span class="traffic-summary-card__rate-row" data-testid="traffic-summary-down">↓ {{ formatBytes(summary.rx_bytes) }}</span>
        </span>
      </div>
      <div class="traffic-summary-card__metric traffic-summary-card__metric--secondary">
        <div class="traffic-summary-card__header">
          <svg class="traffic-summary-card__icon" aria-hidden="true" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <polyline points="22 12 18 12 15 21 9 3 6 12 2 12"/>
          </svg>
          <span class="traffic-summary-card__label">{{ t('overview.traffic.summary.currentRate') }}</span>
        </div>
        <span v-if="rateRows.length" class="traffic-summary-card__value traffic-summary-card__value--rates">
          <span
            v-for="row in rateRows"
            :key="row.key"
            class="traffic-summary-card__rate-row"
            data-testid="traffic-summary-card-rate-row"
          >
            <span class="traffic-summary-card__rate-arrow">{{ row.arrow }}</span>
            <span class="traffic-summary-card__rate-value">{{ row.value }}</span>
          </span>
        </span>
        <span v-else class="traffic-summary-card__value">—</span>
      </div>
    </div>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { agentTrafficBytes, formatBytes, formatQuota, usagePercent } from '../../utils/trafficStats.js'
import { rate } from '../../utils/agentMetrics.js'
import { useI18n } from '../../i18n/index.js'

const { t } = useI18n()

const props = defineProps({
  summary: { type: Object, default: () => ({}) },
  direction: { type: String, default: 'both' },
  networkMetrics: { type: Object, default: null },
  /** When true, show loading placeholder and never treat empty summary as unlimited. */
  loading: { type: Boolean, default: false }
})

defineEmits(['open-analysis', 'open-management'])

const showLoading = computed(() => props.loading === true)

const displayedUsedBytes = computed(() => agentTrafficBytes(props.summary))

const percent = computed(() => usagePercent(displayedUsedBytes.value, props.summary.monthly_quota_bytes))

const hasQuota = computed(() => props.summary.monthly_quota_bytes != null && props.summary.monthly_quota_bytes !== '')

const usedSub = computed(() => {
  if (showLoading.value) return null
  if (!hasQuota.value) return null
  if (percent.value == null) return null
  return t('overview.traffic.summary.quotaSub', {
    pct: percent.value,
    quota: formatQuota(props.summary.monthly_quota_bytes, t('overview.traffic.summary.unlimited'))
  })
})

const remainingDisplay = computed(() => {
  if (showLoading.value) return '—'
  if (!hasQuota.value) return t('overview.traffic.summary.unlimited')
  if (props.summary.remaining_bytes != null && props.summary.remaining_bytes !== '') {
    return formatBytes(props.summary.remaining_bytes)
  }
  const used = displayedUsedBytes.value
  const quota = Number(props.summary.monthly_quota_bytes) || 0
  return formatBytes(Math.max(0, quota - used))
})

const remainingSub = computed(() => {
  if (showLoading.value) return null
  if (!hasQuota.value) return t('overview.traffic.summary.noMonthlyQuota')
  return null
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
/* Sits inside a SectionCard: tinted tiles, no extra bordered container. */
.traffic-summary-cards {
  min-height: 0;
}
.traffic-summary-cards__loading {
  display: flex;
  align-items: center;
  justify-content: center;
  min-height: 4.5rem;
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  color: var(--color-text-tertiary);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
}
.traffic-summary-cards__grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: var(--space-3);
  align-items: stretch;
}
.traffic-summary-card__metric {
  display: grid;
  align-content: start;
  gap: var(--space-1);
  min-width: 0;
  padding: var(--space-3);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  text-align: left;
}
.traffic-summary-card__header {
  display: flex;
  align-items: center;
  gap: var(--space-1-5);
  min-width: 0;
}
.traffic-summary-card__icon {
  flex-shrink: 0;
  color: var(--color-text-tertiary);
}
.traffic-summary-card__metric--primary .traffic-summary-card__icon {
  color: var(--color-primary);
}
.traffic-summary-card__label {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
}
.traffic-summary-card__action {
  flex-shrink: 0;
  margin-left: auto;
  padding: var(--space-0-5) var(--space-1-5);
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--color-primary);
  font: inherit;
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  line-height: 1.2;
  cursor: pointer;
}
.traffic-summary-card__action:hover:not(:disabled) {
  background: var(--color-primary-50);
}
.traffic-summary-card__action:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}
.traffic-summary-card__action:disabled {
  color: var(--color-text-muted);
  cursor: not-allowed;
}
.traffic-summary-card__value {
  display: block;
  color: var(--color-text-primary);
  font-size: var(--text-base);
  font-weight: var(--font-semibold);
  font-variant-numeric: tabular-nums;
  line-height: 1.25;
}
.traffic-summary-card__metric--primary .traffic-summary-card__value {
  font-size: var(--text-xl);
}
.traffic-summary-card__metric--secondary .traffic-summary-card__value {
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
}
.traffic-summary-card__sub {
  display: block;
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  line-height: 1.35;
}
.traffic-summary-card__value--rates {
  display: grid;
  gap: 2px;
}
.traffic-summary-card__rate-row {
  display: flex;
  align-items: baseline;
  gap: var(--space-1);
  min-width: 0;
}
.traffic-summary-card__rate-arrow {
  flex-shrink: 0;
  color: var(--color-text-tertiary);
  font-weight: var(--font-bold);
}
.traffic-summary-card__rate-value {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-variant-numeric: tabular-nums;
}
@media (max-width: 900px) {
  .traffic-summary-cards__grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}
@media (max-width: 420px) {
  .traffic-summary-cards__grid {
    gap: var(--space-2);
  }
  .traffic-summary-card__metric {
    padding: var(--space-2-5);
  }
}
</style>
