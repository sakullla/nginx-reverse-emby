<template>
  <BaseModal v-model="visible" :title="t('overview.traffic.modal.title', { label: scopeLabel })" size="lg">
    <div class="traffic-trend-modal">
      <div class="traffic-trend-modal__toolbar">
        <div class="traffic-trend-modal__range">
          <label>
            {{ t('overview.traffic.modal.from') }}
            <input v-model="dateFrom" type="date" class="input-base traffic-trend-modal__date-input" :max="dateTo || undefined" :aria-invalid="invalidDates || undefined" />
          </label>
          <label>
            {{ t('overview.traffic.modal.to') }}
            <input v-model="dateTo" type="date" class="input-base traffic-trend-modal__date-input" :min="dateFrom || undefined" :aria-invalid="invalidDates || undefined" />
          </label>
        </div>
        <div class="traffic-trend-modal__presets">
          <BaseButton v-for="days in [7, 30]" :key="days" variant="ghost" size="sm" :data-testid="'trend-last-' + days" @click="selectDays(days)">
            {{ t('overview.traffic.modal.recent', { count: days }) }}
          </BaseButton>
          <BaseButton v-if="dateFrom || dateTo" variant="ghost" size="sm" data-testid="trend-reset" @click="resetRange">
            {{ t('overview.traffic.modal.reset') }}
          </BaseButton>
        </div>
      </div>
      <div class="traffic-trend-modal__toolbar">
        <label class="traffic-trend-modal__compare">
          <input v-model="compareEnabled" type="checkbox">
          {{ t('overview.traffic.modal.comparePrev') }}
        </label>
        <div class="traffic-trend-modal__modes">
          <TrafficTableToggle v-if="trendPoints.length && !invalidDates && !failed" v-model="asTable" />
          <BaseSegmented
            v-model="granularity"
            size="sm"
            :options="granularityOptions"
            :aria-label="t('overview.traffic.granularityAria')"
          />
        </div>
      </div>
      <p v-if="invalidDates" class="traffic-trend-modal__invalid" role="alert">{{ t('overview.traffic.modal.invalidDates') }}</p>
      <template v-else>
        <p v-if="rangeHint" class="traffic-trend-modal__hint">{{ rangeHint }}</p>
        <p v-if="compareEnabled" class="traffic-trend-modal__hint" role="status">{{ comparisonHint }}</p>
        <ErrorState
          v-if="failed"
          compact
          data-testid="trend-current-error"
          :title="t('agents.detail.traffic.trendError')"
          :retry-label="t('common.retry')"
          :retrying="trendQuery.isFetching?.value"
          @retry="trendQuery.refetch()"
        />
        <div v-else class="traffic-trend-modal__chart">
          <TrafficTrendChart
            :as-table="asTable"
            :loading="trendQuery.isLoading.value"
            :points="trendPoints"
            :prev-points="prevTrendPoints"
            :granularity="granularity"
            :quota-bytes="quotaBytes"
            :budget-bytes="budgetBytes"
            :empty-title="t('overview.traffic.modal.empty')"
          />
        </div>
        <ErrorState
          v-if="previousFailed"
          compact
          data-testid="trend-previous-error"
          :title="t('overview.traffic.modal.previousFailed')"
          :retry-label="t('common.retry')"
          :retrying="prevTrendQuery.isFetching?.value"
          @retry="prevTrendQuery.refetch()"
        />
      </template>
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
import BaseButton from '../base/BaseButton.vue'
import BaseModal from '../base/BaseModal.vue'
import BaseSegmented from '../base/BaseSegmented.vue'
import ErrorState from '../base/ErrorState.vue'
import TrafficTableToggle from './TrafficTableToggle.vue'
import { formatPanelDateTime, panelTimeZone } from '../../utils/panelDateTime.js'
import TrafficTrendChart from './TrafficTrendChart.vue'
import { useTrafficTrend } from '../../hooks/useTraffic.js'
import { normalizeTrafficTrendPoints, formatBytes, dailyBudget, trafficRangeTotal } from '../../utils/trafficStats.js'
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
  quotaBytes: { type: Number, default: null },
  cycleStartDay: { type: Number, default: 1 }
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
const asTable = ref(false)
const invalidDates = computed(() => Boolean(dateFrom.value && dateTo.value && dateFrom.value > dateTo.value))
const rangeHint = computed(() => {
  if (!dateFrom.value && !dateTo.value) return ''
  if (granularity.value === 'month') return t('overview.traffic.modal.monthHint', { day: props.cycleStartDay })
  if (granularity.value === 'hour') return t('overview.traffic.modal.hourHint')
  return t('overview.traffic.modal.timeZone', { zone: panelTimeZone.value })
})

function selectDays(count) {
  const today = granularity.value === 'hour'
    ? new Date().toISOString().slice(0, 10)
    : formatPanelDateTime(new Date()).slice(0, 10).replaceAll('/', '-')
  const start = new Date(dateInputToRFC3339(today))
  start.setUTCDate(start.getUTCDate() - count + 1)
  dateFrom.value = start.toISOString().slice(0, 10)
  dateTo.value = today
}

function resetRange() {
  dateFrom.value = ''
  dateTo.value = ''
  compareEnabled.value = false
}

const trendParams = computed(() => ({
  granularity: granularity.value,
  from: dateInputToRFC3339(dateFrom.value) || undefined,
  to: dateInputToRFC3339(dateTo.value, true) || undefined,
  scope_type: props.scopeType,
  scope_id: String(props.scopeId)
}))

const prevParams = computed(() => {
  if (!compareEnabled.value) return null
  const { from, to } = previousPeriodRange(dateFrom.value, dateTo.value, granularity.value, props.cycleStartDay)
  if (!from || !to) return null
  return {
    granularity: granularity.value,
    from,
    to,
    scope_type: props.scopeType,
    scope_id: String(props.scopeId)
  }
})

const enabledAgentId = computed(() => props.visible && !invalidDates.value ? props.agentId : null)
const prevEnabledAgentId = computed(() => props.visible && prevParams.value ? props.agentId : null)

const trendQuery = useTrafficTrend(enabledAgentId, trendParams)
const prevTrendQuery = useTrafficTrend(prevEnabledAgentId, prevParams)

const failed = computed(() => Boolean(trendQuery.isError?.value))
const previousFailed = computed(() => Boolean(prevEnabledAgentId.value && prevTrendQuery.isError?.value))
const trendPoints = computed(() => normalizeTrafficTrendPoints(trendQuery.data.value ?? [], props.direction))
const prevTrendPoints = computed(() =>
  prevEnabledAgentId.value && !previousFailed.value ? normalizeTrafficTrendPoints(prevTrendQuery.data.value ?? [], props.direction) : null
)
const comparisonHint = computed(() => {
  if (!prevParams.value) return t('overview.traffic.modal.pickDates')
  if (prevTrendQuery.isLoading.value) return t('common.loading')
  const { from, to } = prevParams.value
  const label = t('overview.traffic.modal.previousRange', { from: from.slice(0, 10), to: to.slice(0, 10) })
  if (previousFailed.value || prevTrendPoints.value?.length) return label
  return label + ' · ' + t('overview.traffic.modal.previousEmpty')
})

const totalAccounted = computed(() => trafficRangeTotal(trendPoints.value))
const prevTotalAccounted = computed(() => trafficRangeTotal(prevTrendPoints.value))

const bucketCount = computed(() => trendPoints.value.length)
const bucketAverage = computed(() => {
  if (totalAccounted.value == null) return null
  return Math.round(totalAccounted.value / bucketCount.value)
})

const momChange = computed(() => {
  if (!prevTotalAccounted.value || totalAccounted.value == null) return null
  const change = ((totalAccounted.value - prevTotalAccounted.value) / prevTotalAccounted.value) * 100
  return Math.round(change * 10) / 10
})

const budgetBytes = computed(() => {
  if (!props.quotaBytes || granularity.value !== 'day') return null
  return dailyBudget(props.quotaBytes, 30)
})

const stats = computed(() => {
  const items = []
  if (trendPoints.value.length && !invalidDates.value && !failed.value && !trendQuery.isLoading.value) {
    items.push({ label: t('overview.traffic.modal.currentTotal'), value: totalAccounted.value == null ? '—' : formatBytes(totalAccounted.value) })
    if (compareEnabled.value && prevTrendPoints.value?.length) {
      items.push({ label: t('overview.traffic.modal.previousTotal'), value: prevTotalAccounted.value == null ? '—' : formatBytes(prevTotalAccounted.value) })
      const mom = momChange.value
      const cls = mom != null && mom > 0 ? 'traffic-trend-modal__stat-value--up' : mom != null && mom < 0 ? 'traffic-trend-modal__stat-value--down' : ''
      items.push({ label: t('overview.traffic.modal.change'), value: mom != null ? `${mom > 0 ? '+' : ''}${mom}%` : '—', class: cls })
    }
    if (bucketCount.value > 1) {
      items.push({ label: t('overview.traffic.modal.average'), value: bucketAverage.value == null ? '—' : formatBytes(bucketAverage.value) })
    }
  }
  return items
})

watch(() => props.visible, (val) => {
  if (val) {
    granularity.value = 'day'
    resetRange()
    asTable.value = false
  }
})
</script>

<style scoped>
.traffic-trend-modal { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--space-3); }
.traffic-trend-modal__toolbar,
.traffic-trend-modal__presets,
.traffic-trend-modal__modes,
.traffic-trend-modal__compare {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--space-2);
}
.traffic-trend-modal__toolbar { justify-content: space-between; align-items: end; }
.traffic-trend-modal__range {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-2);
  flex: 1 1 20rem;
  max-width: 24rem;
}
.traffic-trend-modal__range label,
.traffic-trend-modal__hint,
.traffic-trend-modal__invalid {
  margin: 0;
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
}
.traffic-trend-modal__range label { display: grid; min-width: 0; gap: var(--space-1); }
.traffic-trend-modal__date-input {
  min-width: 0;
  width: 100%;
  font: inherit;
  font-variant-numeric: tabular-nums;
  padding-inline: var(--space-2);
}
.traffic-trend-modal__presets { gap: var(--space-1); }
.traffic-trend-modal__compare {
  min-height: 2.375rem;
  font-size: var(--text-sm);
  color: var(--color-text-secondary);
  cursor: pointer;
}
.traffic-trend-modal__compare input { margin: 0; accent-color: var(--color-primary); cursor: pointer; }
.traffic-trend-modal__invalid { color: var(--color-danger-text); }
.traffic-trend-modal__date-input[aria-invalid=true] { border-color: var(--color-danger); }
.traffic-trend-modal__chart {
  /* Responsive modal chart host; TrafficTrendChart measures this box for Apex. */
  height: clamp(14rem, 42vw, 20rem);
  min-height: 0;
  overflow: hidden;
}
.traffic-trend-modal__chart :deep(.traffic-trend-chart) {
  height: 100%;
}
.traffic-trend-modal__stats {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(120px, 1fr));
  gap: 0.75rem;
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
@media (max-width: 640px) {
  .traffic-trend-modal { gap: var(--space-2); }
  .traffic-trend-modal__range { max-width: none; }
  .traffic-trend-modal__presets { gap: 0; }
  .traffic-trend-modal__presets button { padding-inline: var(--space-1-5); font-size: var(--text-xs); }
  .traffic-trend-modal__modes { gap: var(--space-1); }
  .traffic-trend-modal__chart { height: clamp(12rem, 29dvh, 16rem); }
  .traffic-trend-modal__stats { grid-template-columns: repeat(2, minmax(0, 1fr)); }
}
@media (max-width: 360px) {
  .traffic-trend-modal__date-input { padding-inline: var(--space-1); }
}
</style>
