<template>
  <div class="traffic-summary-cards" :class="{ 'traffic-summary-cards--loading': loading }">
    <div v-if="loading" class="traffic-summary-cards__loading" data-testid="traffic-summary-loading" role="status">
      {{ t('overview.traffic.summary.loading') }}
    </div>
    <template v-else>
      <dl class="traffic-summary-cards__grid">
        <div>
          <dt>{{ t('agents.detail.overview.periodUsage') }}</dt>
          <dd data-testid="traffic-summary-used">{{ used == null ? '—' : formatBytes(used) }}</dd>
        </div>
        <div v-if="quota != null">
          <dt>{{ t('overview.traffic.summary.remaining') }}</dt>
          <dd data-testid="traffic-summary-remaining">{{ formatBytes(remaining) }}</dd>
        </div>
        <div v-else>
          <dt>{{ t('agents.trafficTools.policy.monthlyQuota') }}</dt>
          <dd class="traffic-summary-cards__limit">{{ noLimit ? t('agents.detail.traffic.unlimited') : '—' }}</dd>
        </div>
      </dl>
      <div v-if="rx != null || tx != null" class="traffic-summary-cards__io" data-testid="traffic-summary-updown">
        <div class="traffic-summary-cards__track" :class="{ 'has-both': rx > 0 && tx > 0 }" aria-hidden="true">
          <template v-if="rx != null && tx != null && rx + tx > 0">
            <span :style="{ flex: rx }"></span>
            <span :style="{ flex: tx }"></span>
          </template>
        </div>
        <div class="traffic-summary-cards__legend">
          <span data-testid="traffic-summary-down">
            <i aria-hidden="true"></i> RX {{ rx == null ? '—' : formatBytes(rx) }}
          </span>
          <span data-testid="traffic-summary-up">
            <i aria-hidden="true"></i> TX {{ tx == null ? '—' : formatBytes(tx) }}
          </span>
        </div>
      </div>
    </template>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { agentTrafficBytes, formatBytes, normalizeNullableBytes, quotaUsageBytes } from '../../utils/trafficStats'
import { useI18n } from '../../i18n'

const { t } = useI18n()
const props = defineProps({
  summary: { type: Object, default: () => ({}) },
  loading: Boolean
})

const used = computed(() => agentTrafficBytes(props.summary))
const quota = computed(() => normalizeNullableBytes(props.summary.monthly_quota_bytes ?? props.summary.quota_bytes))
const noLimit = computed(() => props.summary.monthly_quota_bytes === null || props.summary.quota_bytes === null)
const remaining = computed(() => normalizeNullableBytes(props.summary.remaining_bytes) ?? Math.max(0, quota.value - quotaUsageBytes(props.summary)))
// Show the host's measured directions separately. Depending on policy the
// accounted amount can be RX, TX, their sum, or the larger direction.
const rx = computed(() => normalizeNullableBytes(props.summary.host_total?.rx_bytes ?? props.summary.rx_bytes))
const tx = computed(() => normalizeNullableBytes(props.summary.host_total?.tx_bytes ?? props.summary.tx_bytes))
</script>

<style scoped>
.traffic-summary-cards {
  display: grid;
  gap: var(--space-3);
  font-variant-numeric: tabular-nums;
  min-width: 0;
}
.traffic-summary-cards__grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-3);
  margin: 0;
}
.traffic-summary-cards dt,
.traffic-summary-cards__loading,
.traffic-summary-cards__legend {
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  line-height: 1.5;
}
.traffic-summary-cards dd {
  margin: var(--space-1) 0 0;
  color: var(--color-text-primary);
  font-size: clamp(1.0625rem, 2.2vw, 1.4375rem);
  font-weight: var(--font-semibold);
  line-height: 1.3;
  letter-spacing: -0.025em;
  overflow-wrap: break-word;
  word-break: normal;
}
.traffic-summary-cards dd.traffic-summary-cards__limit { color: var(--color-text-secondary); }
.traffic-summary-cards__io { display: grid; gap: var(--space-2); }
.traffic-summary-cards__track {
  display: flex;
  height: 0.5rem;
  border-radius: var(--radius-full);
  background: var(--color-meter-track);
  overflow: hidden;
}
.traffic-summary-cards__track.has-both { gap: 2px; }
.traffic-summary-cards__track span:first-child,
.traffic-summary-cards__legend span:first-child i { background: var(--color-chart-2); }
.traffic-summary-cards__track span:last-child,
.traffic-summary-cards__legend span:last-child i { background: var(--color-chart-3); }
.traffic-summary-cards__legend {
  display: flex;
  flex-wrap: wrap;
  justify-content: space-between;
  gap: var(--space-1) var(--space-3);
}
.traffic-summary-cards__legend span {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
}
.traffic-summary-cards__legend i {
  width: 0.5rem;
  height: 0.5rem;
  border-radius: var(--radius-full);
}
</style>
