<template>
  <BaseModal v-model="visible" :title="t('overview.traffic.modal.title', { label: scopeLabel })" size="lg">
    <div class="traffic-trend-modal">
      <div class="traffic-trend-modal__toolbar">
        <div class="traffic-trend-modal__range">
          <input v-model="dateFrom" type="date" class="traffic-trend-modal__date-input">
          <span class="traffic-trend-modal__range-sep">—</span>
          <input v-model="dateTo" type="date" class="traffic-trend-modal__date-input">
        </div>
        <label class="traffic-trend-modal__compare">
          <input v-model="compareEnabled" type="checkbox">
          <span>{{ t('overview.traffic.modal.comparePrev') }}</span>
        </label>
        <div class="traffic-trend-modal__granularity">
          <button
            v-for="opt in granularityOptions"
            :key="opt.value"
            class="traffic-trend-modal__mode"
            :class="{ 'traffic-trend-modal__mode--active': granularity === opt.value }"
            type="button"
            @click="granularity = opt.value"
          >
            {{ opt.label }}
          </button>
        </div>
      </div>
      <div v-if="trendQuery.isLoading.value" class="traffic-trend-modal__loading">
        <div class="spinner"></div>
      </div>
      <div v-else-if="trendPoints.length > 0" class="traffic-trend-modal__chart">
        <TrafficTrendChart
          :points="trendPoints"
          :prev-points="prevTrendPoints"
          :granularity="granularity"
          :quota-bytes="quotaBytes"
          :budget-bytes="budgetBytes"
        />
      </div>
      <div v-else class="traffic-trend-modal__empty">{{ t('overview.traffic.modal.empty') }}</div>
      <div v-if="stats.length" class="traffic-trend-modal__stats">
        <div v-for="s in stats" :key="s.label" class="traffic-trend-modal__stat">
          <span class="traffic-trend-modal__stat-label">{{ s.label }}</span>
          <span class="traffic-trend-modal__stat-value" :class="s.class">{{ s.value }}</span>
        </div>
      </div>
    </div>
  </BaseModal>
</template>

<script setup>
import { ref, computed, watch } from 'vue'
import BaseModal from '../base/BaseModal.vue'
import TrafficTrendChart from './TrafficTrendChart.vue'
import { useTrafficTrend } from '../../hooks/useTraffic.js'
import { normalizeTrafficTrendPoints, formatBytes, dailyBudget } from '../../utils/trafficStats.js'
import { dateInputToRFC3339, previousPeriodRange } from './trafficTrendHelpers.mjs'
import { useI18n } from '../../i18n/index.js'

const { t } = useI18n()

const props = defineProps({
  visible: { type: Boolean, default: false },
  agentId: { type: String, default: '' },
  scopeType: { type: String, default: '' },
  scopeId: { type: String, default: '' },
  scopeLabel: { type: String, default: '' },
  direction: { type: String, default: 'both' },
  quotaBytes: { type: Number, default: null }
})

const emit = defineEmits(['update:visible'])

const visible = computed({
  get: () => props.visible,
  set: (val) => emit('update:visible', val)
})

const granularityOptions = computed(() => [
  { value: 'hour', label: t('overview.traffic.granularityHour') },
  { value: 'day', label: t('overview.traffic.granularityDay') },
  { value: 'month', label: t('overview.traffic.granularityMonth') }
])
const granularity = ref('day')
const dateFrom = ref('')
const dateTo = ref('')
const compareEnabled = ref(false)

const trendParams = computed(() => ({
  granularity: granularity.value,
  from: dateInputToRFC3339(dateFrom.value) || undefined,
  to: dateInputToRFC3339(dateTo.value, true) || undefined,
  scope_type: props.scopeType,
  scope_id: String(props.scopeId)
}))

const prevParams = computed(() => {
  if (!compareEnabled.value) return null
  const { from, to } = previousPeriodRange(dateFrom.value, dateTo.value)
  if (!from || !to) return null
  return {
    granularity: granularity.value,
    from,
    to,
    scope_type: props.scopeType,
    scope_id: String(props.scopeId)
  }
})

const enabledAgentId = computed(() => props.visible ? props.agentId : null)
const prevEnabledAgentId = computed(() => props.visible && prevParams.value ? props.agentId : null)

const trendQuery = useTrafficTrend(enabledAgentId, trendParams)
const prevTrendQuery = useTrafficTrend(prevEnabledAgentId, prevParams)

const trendPoints = computed(() => normalizeTrafficTrendPoints(trendQuery.data.value ?? [], props.direction))
const prevTrendPoints = computed(() =>
  compareEnabled.value ? normalizeTrafficTrendPoints(prevTrendQuery.data.value ?? [], props.direction) : null
)

const totalAccounted = computed(() =>
  trendPoints.value.reduce((sum, p) => sum + (Number(p.accounted_bytes) || 0), 0)
)
const prevTotalAccounted = computed(() =>
  prevTrendPoints.value ? prevTrendPoints.value.reduce((sum, p) => sum + (Number(p.accounted_bytes) || 0), 0) : 0
)

const bucketCount = computed(() => trendPoints.value.length)
const dailyAvg = computed(() => {
  if (!bucketCount.value) return 0
  return Math.round(totalAccounted.value / bucketCount.value)
})

const momChange = computed(() => {
  if (!prevTotalAccounted.value) return null
  const change = ((totalAccounted.value - prevTotalAccounted.value) / prevTotalAccounted.value) * 100
  return Math.round(change * 10) / 10
})

const budgetBytes = computed(() => {
  if (!props.quotaBytes || granularity.value === 'month') return null
  return dailyBudget(props.quotaBytes, 30)
})

const stats = computed(() => {
  const items = []
  if (trendPoints.value.length) {
    items.push({ label: t('overview.traffic.modal.currentTotal'), value: formatBytes(totalAccounted.value) })
    if (compareEnabled.value && prevTrendPoints.value?.length) {
      items.push({ label: t('overview.traffic.modal.previousTotal'), value: formatBytes(prevTotalAccounted.value) })
      const mom = momChange.value
      const cls = mom != null && mom > 0 ? 'traffic-trend-modal__stat-value--up' : mom != null && mom < 0 ? 'traffic-trend-modal__stat-value--down' : ''
      items.push({ label: t('overview.traffic.modal.change'), value: mom != null ? `${mom > 0 ? '+' : ''}${mom}%` : '—', class: cls })
    }
    if (bucketCount.value > 1) {
      items.push({ label: t('overview.traffic.modal.average'), value: formatBytes(dailyAvg.value) })
    }
  }
  return items
})

watch(() => props.visible, (val) => {
  if (val) {
    granularity.value = 'day'
    dateFrom.value = ''
    dateTo.value = ''
    compareEnabled.value = false
  }
})
</script>

<style scoped>
.traffic-trend-modal__toolbar {
  display: flex;
  align-items: center;
  gap: 0.75rem;
  margin-bottom: 1rem;
  flex-wrap: wrap;
}
.traffic-trend-modal__range {
  display: flex;
  align-items: center;
  gap: 0.35rem;
}
.traffic-trend-modal__date-input {
  padding: 0.3rem 0.5rem;
  font-size: 0.8125rem;
  border: 1px solid var(--color-border-control);
  border-radius: var(--radius-md);
  background: var(--color-bg-surface);
  color: var(--color-text-primary);
  font-family: inherit;
}
.traffic-trend-modal__range-sep {
  color: var(--color-text-tertiary);
  font-size: 0.8125rem;
}
.traffic-trend-modal__compare {
  display: flex;
  align-items: center;
  gap: 0.35rem;
  font-size: 0.8125rem;
  color: var(--color-text-secondary);
  cursor: pointer;
  user-select: none;
}
.traffic-trend-modal__compare input {
  cursor: pointer;
}
.traffic-trend-modal__granularity {
  display: inline-flex;
  gap: var(--space-0-5);
  padding: var(--space-0-5);
  background: var(--color-bg-subtle);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-md);
  margin-left: auto;
}
.traffic-trend-modal__mode {
  min-width: 2.75rem;
  padding: 0.3rem 0.55rem;
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--color-text-tertiary);
  font-size: 0.75rem;
  font-weight: 600;
  cursor: pointer;
  font-family: inherit;
}
.traffic-trend-modal__mode--active {
  background: var(--color-segment-active-bg, var(--color-bg-surface));
  color: var(--color-text-primary);
  box-shadow: 0 0 0 1px var(--color-segment-active-border, var(--color-border-subtle));
}
.traffic-trend-modal__chart {
  /* Responsive modal chart host; TrafficTrendChart measures this box for Apex. */
  height: clamp(14rem, 42vw, 20rem);
  min-height: 0;
  overflow: hidden;
}
.traffic-trend-modal__chart :deep(.traffic-trend-chart) {
  height: 100%;
}
.traffic-trend-modal__loading {
  display: flex;
  justify-content: center;
  padding: 3rem;
}
.traffic-trend-modal__empty {
  text-align: center;
  color: var(--color-text-muted);
  padding: 3rem;
  font-size: 0.875rem;
}
.traffic-trend-modal__stats {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(120px, 1fr));
  gap: 0.75rem;
  margin-top: 0.75rem;
  padding-top: 0.75rem;
  border-top: 1px solid var(--color-border-subtle);
}
.traffic-trend-modal__stat {
  display: flex;
  flex-direction: column;
  gap: 0.15rem;
}
.traffic-trend-modal__stat-label {
  font-size: 0.75rem;
  color: var(--color-text-tertiary);
}
.traffic-trend-modal__stat-value {
  font-size: 0.9375rem;
  font-weight: 700;
  color: var(--color-text-primary);
  font-variant-numeric: tabular-nums;
}
.traffic-trend-modal__stat-value--up { color: var(--color-danger); }
.traffic-trend-modal__stat-value--down { color: var(--color-success); }
.spinner {
  width: 24px;
  height: 24px;
  border: 2px solid var(--color-border-default);
  border-top-color: var(--color-primary);
  border-radius: 50%;
  animation: spin 1s linear infinite;
}
@keyframes spin { to { transform: rotate(360deg); } }
</style>
