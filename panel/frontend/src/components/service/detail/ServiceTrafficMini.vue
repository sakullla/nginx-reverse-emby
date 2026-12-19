<template>
  <SectionCard
    :title="t('serviceCenter.overview.trafficTitle')"
    heading-tag="h3"
    data-testid="overview-traffic"
  >
    <template #actions>
      <BaseButton variant="ghost" size="sm" data-testid="overview-traffic-more" @click="$emit('open')">
        {{ t('serviceCenter.overview.trafficMore') }}
      </BaseButton>
    </template>

    <div class="svc-traffic-mini">
      <div class="svc-traffic-mini__total">
        <span class="svc-traffic-mini__value" data-testid="overview-traffic-total">
          {{ recent.length ? formatBytes(total) : t('serviceCenter.traffic.noData') }}
        </span>
        <span class="svc-traffic-mini__label">{{ t('serviceCenter.overview.trafficRange', { days: DAYS }) }}</span>
      </div>

      <svg
        v-if="recent.length"
        class="svc-traffic-mini__chart"
        :viewBox="`0 0 ${DAYS * 12} 40`"
        preserveAspectRatio="none"
        role="img"
        :aria-label="t('serviceCenter.overview.trafficChartAria', { total: formatBytes(total) })"
      >
        <rect
          v-for="(bar, index) in bars"
          :key="index"
          class="svc-traffic-mini__bar"
          :x="index * 12 + 2"
          :y="40 - bar.height"
          width="8"
          :height="bar.height"
          rx="2"
        >
          <title>{{ bar.label }}</title>
        </rect>
      </svg>
      <p v-else-if="!trendQuery.isLoading.value" class="svc-traffic-mini__empty">{{ t('serviceCenter.traffic.emptyDesc') }}</p>
    </div>
  </SectionCard>
</template>

<script setup>
import { computed } from 'vue'
import { BaseButton, SectionCard } from '../../base'
import { useTrafficTrend } from '../../../hooks/useTraffic.js'
import { formatBytes, normalizeTrafficTrendPoints } from '../../../utils/trafficStats.js'
import { useI18n } from '../../../i18n'

const DAYS = 7

const props = defineProps({
  service: { type: Object, required: true }
})

defineEmits(['open'])

const { t } = useI18n()

const agentId = computed(() => props.service?.entry_agent_id || null)
// Same query key as the activity tab's default daily view, so the data is shared.
const trendParams = computed(() => ({
  granularity: 'day',
  scope_type: 'service',
  scope_id: String(props.service?.id || '')
}))
const trendQuery = useTrafficTrend(agentId, trendParams)

const points = computed(() => normalizeTrafficTrendPoints(trendQuery.data.value ?? [], 'both'))
const recent = computed(() => points.value.slice(-DAYS))
const total = computed(() => recent.value.reduce((sum, item) => sum + (Number(item.accounted_bytes) || 0), 0))

const bars = computed(() => {
  const max = Math.max(1, ...recent.value.map((item) => Number(item.accounted_bytes) || 0))
  const padded = [...Array(Math.max(0, DAYS - recent.value.length)).fill(null), ...recent.value]
  return padded.map((item) => {
    const value = Number(item?.accounted_bytes) || 0
    return {
      height: item ? Math.max(2, Math.round((value / max) * 38)) : 0,
      label: item ? `${String(item.bucket_start || '').slice(0, 10)} · ${formatBytes(value)}` : ''
    }
  })
})
</script>

<style scoped>
.svc-traffic-mini {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-end;
  justify-content: space-between;
  gap: var(--space-3) var(--space-4);
  min-width: 0;
}

.svc-traffic-mini__total {
  display: grid;
  gap: 2px;
  min-width: 0;
}

.svc-traffic-mini__value {
  color: var(--color-text-primary);
  font-size: var(--text-xl);
  font-weight: var(--font-semibold);
  font-variant-numeric: tabular-nums;
}

.svc-traffic-mini__label,
.svc-traffic-mini__empty {
  margin: 0;
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
}

.svc-traffic-mini__chart {
  flex: 1 1 9.5rem;
  max-width: 14rem;
  min-width: 7.5rem;
  height: 2.75rem;
}

.svc-traffic-mini__bar {
  fill: var(--color-primary);
  opacity: 0.78;
}
</style>
