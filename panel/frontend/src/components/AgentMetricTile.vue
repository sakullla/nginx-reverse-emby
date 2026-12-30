<template>
  <div
    class="agent-metric-tile"
    :data-variant="variant"
    :data-display-mode="effectiveDisplayMode"
    :data-metric="safeMetricKind || undefined"
    :data-tone="effectiveTone"
  >
    <div v-if="hasNetwork" class="agent-metric-tile__network" :class="{ 'agent-metric-tile__network--inline': isCompact }">
      <span v-if="!isCompact" class="agent-metric-tile__header">
        <i v-if="icon" :class="[icon, 'agent-metric-tile__icon']" />
        <span class="agent-metric-tile__label">{{ label }}</span>
      </span>
      <span v-else class="visually-hidden">{{ label }}</span>
      <span class="agent-metric-tile__network-row" data-testid="agent-metric-tile-network-down" data-dir="down">
        <span class="visually-hidden">{{ t('agents.card.receive') }} </span>
        <span class="agent-metric-tile__network-arrow" aria-hidden="true">↓</span>
        <span class="agent-metric-tile__network-value" :title="String(networkDownValue)">{{ networkDownValue }}</span>
      </span>
      <span class="agent-metric-tile__network-row" data-testid="agent-metric-tile-network-up" data-dir="up">
        <span class="visually-hidden">{{ t('agents.card.send') }} </span>
        <span class="agent-metric-tile__network-arrow" aria-hidden="true">↑</span>
        <span class="agent-metric-tile__network-value" :title="String(networkUpValue)">{{ networkUpValue }}</span>
      </span>
    </div>

    <div
      v-else-if="isCompact"
      class="agent-metric-tile__meter"
      :class="{ 'agent-metric-tile__meter--details': details }"
      data-testid="agent-metric-tile-compact-bar"
      :data-tone="effectiveTone"
      :data-metric="safeMetricKind || undefined"
      :title="compactTooltip"
    >
      <span class="agent-metric-tile__meter-label" data-testid="agent-metric-tile-label">{{ label }}</span>
      <span v-if="hasPercent" class="agent-metric-tile__meter-track" aria-hidden="true">
        <span
          class="agent-metric-tile__meter-fill"
          :class="`agent-metric-tile__meter-fill--${effectiveTone}`"
          data-testid="agent-metric-tile-fill"
          :style="{ width: `${clampedPercent}%` }"
        />
      </span>
      <span
        class="agent-metric-tile__meter-percent"
        :class="[`agent-metric-tile__meter-percent--${effectiveTone}`, { 'agent-metric-tile__meter-percent--wide': !hasPercent }]"
        data-testid="agent-metric-tile-percent"
      >
        {{ compactPercentLabel }}
      </span>
      <span
        v-if="hasPercent && hasDisplayValue"
        :class="details && !formattedDisplayValue.endsWith('%') ? 'agent-metric-tile__amount' : 'visually-hidden'"
        data-testid="agent-metric-tile-value"
      >
        {{ formattedDisplayValue }}
      </span>
    </div>

    <BaseMetricBar
      v-else
      :label="label"
      :value="barValue"
      :unit="unit"
      :percent="percent"
      :tone="baseBarTone"
      class="agent-metric-tile__metric-bar"
      data-testid="agent-metric-tile-metric-bar"
    />
  </div>
</template>

<script setup>
import { computed } from 'vue'
import BaseMetricBar from './base/BaseMetricBar.vue'
import { useI18n } from '../i18n/index.js'

const { t } = useI18n()

const props = defineProps({
  icon: { type: String, default: '' },
  label: { type: String, required: true },
  value: { type: [String, Number], default: null },
  unit: { type: String, default: '' },
  percent: { type: Number, default: null },
  tone: { type: String, default: 'neutral' },
  metricKind: {
    type: String,
    default: '',
    validator: (v) => ['', 'cpu', 'memory', 'disk'].includes(v),
  },
  variant: { type: String, default: 'default' },
  details: Boolean,
  displayMode: {
    type: String,
    default: 'bar',
    validator: (v) => ['bar'].includes(v),
  },
  networkDown: { type: [String, Number], default: null },
  networkUp: { type: [String, Number], default: null },
})

const isCompact = computed(() => props.variant === 'compact')
const hasNetwork = computed(() => props.networkDown != null || props.networkUp != null)

const effectiveDisplayMode = computed(() => (hasNetwork.value ? 'network' : 'bar'))

const networkDownValue = computed(() => (props.networkDown == null ? '--' : props.networkDown))
const networkUpValue = computed(() => (props.networkUp == null ? '--' : props.networkUp))

const hasDisplayValue = computed(() => (
  props.value != null && props.value !== '' && props.value !== '—' && props.value !== '--'
))

const formattedDisplayValue = computed(() => {
  if (props.value == null) return '--'
  const suffix = props.unit ? ` ${props.unit}` : ''
  return `${props.value}${suffix}`
})

// Without a percentage there is no bar: show the reading itself, or say that
// there is none. A real 0 keeps its bar and "0%".
const barValue = computed(() => {
  if (!hasDisplayValue.value) return hasPercent.value ? null : t('agents.table.noData')
  return hasPercent.value && String(props.value).endsWith('%') ? null : props.value
})

const compactTooltip = computed(() => {
  if (!hasDisplayValue.value) return undefined
  return formattedDisplayValue.value
})

const safeTone = computed(() =>
  ['primary', 'success', 'warning', 'danger', 'neutral'].includes(props.tone) ? props.tone : 'neutral'
)

const safeMetricKind = computed(() =>
  ['cpu', 'memory', 'disk'].includes(props.metricKind) ? props.metricKind : ''
)

const hasPercent = computed(() => props.percent != null && props.percent !== '' && Number.isFinite(Number(props.percent)))

const clampedPercent = computed(() => {
  if (!hasPercent.value) return 0
  return Math.min(100, Math.max(0, Number(props.percent)))
})

const effectiveTone = computed(() => {
  if (!hasPercent.value) return 'neutral'
  return safeTone.value === 'success' ? 'primary' : safeTone.value
})

const baseBarTone = computed(() => {
  if (!hasPercent.value) return 'neutral'
  if (safeTone.value === 'warning' || safeTone.value === 'danger') return safeTone.value
  return 'primary'
})

const compactPercentLabel = computed(() => {
  if (!hasPercent.value) return hasDisplayValue.value ? formattedDisplayValue.value : t('agents.table.noData')
  return `${Math.round(clampedPercent.value)}%`
})
</script>

<style scoped>
.agent-metric-tile {
  display: flex;
  flex-direction: column;
  gap: var(--space-1);
  min-width: 0;
}

.agent-metric-tile__header {
  display: flex;
  align-items: center;
  gap: var(--space-1-5);
}

.agent-metric-tile__icon {
  width: 0.875rem;
  height: 0.875rem;
  color: var(--color-text-secondary);
  flex-shrink: 0;
}

.agent-metric-tile__label {
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  color: var(--color-text-tertiary);
  line-height: 1;
}

.agent-metric-tile__meter {
  display: grid;
  grid-template-columns: 2.375rem minmax(0, 1fr) 2.5rem;
  align-items: center;
  gap: var(--space-2-5);
  min-width: 0;
  line-height: 1.2;
}

.agent-metric-tile__meter--details {
  grid-template-columns: 2.125rem minmax(0, 1fr) 2.25rem minmax(6rem, 38%);
  gap: var(--space-2);
  min-height: 1.125rem;
}

.agent-metric-tile__amount {
  text-align: right;
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
  font-variant-numeric: tabular-nums;
  overflow-wrap: anywhere;
}

.agent-metric-tile__meter--details .agent-metric-tile__meter-label {
  color: var(--color-text-secondary);
  font-family: var(--font-sans);
  font-size: var(--text-xs);
}

.agent-metric-tile__meter-label {
  font-family: var(--font-mono);
  font-size: 0.6875rem;
  font-weight: var(--font-medium);
  color: var(--color-text-muted);
  letter-spacing: 0.02em;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.agent-metric-tile__meter-track {
  position: relative;
  display: block;
  height: 6px;
  border-radius: var(--radius-full);
  background: var(--color-meter-track);
  overflow: hidden;
}

.agent-metric-tile__meter-fill {
  display: block;
  height: 100%;
  border-radius: inherit;
  transition:
    width var(--duration-normal) var(--ease-default),
    background-color var(--duration-fast) var(--ease-default);
}

.agent-metric-tile__meter-fill--primary,
.agent-metric-tile__meter-fill--success {
  background: var(--color-meter);
}

.agent-metric-tile__meter-fill--warning {
  background: var(--color-meter-warning);
}

.agent-metric-tile__meter-fill--danger {
  background: var(--color-meter-danger);
}

.agent-metric-tile__meter-percent {
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  font-variant-numeric: tabular-nums;
  color: var(--color-text-primary);
  text-align: right;
  white-space: nowrap;
}

.agent-metric-tile__meter-percent--wide {
  grid-column: 2 / -1;
}

.agent-metric-tile__meter-percent--warning {
  color: var(--color-warning-text);
}

.agent-metric-tile__meter-percent--danger {
  color: var(--color-danger-text);
}

.agent-metric-tile__meter-percent--neutral {
  font-family: var(--font-sans);
  color: var(--color-text-muted);
  font-weight: var(--font-medium);
}

.agent-metric-tile__network {
  display: inline-flex;
  flex-direction: column;
  align-items: flex-start;
  gap: var(--space-1);
  min-width: 0;
}

.agent-metric-tile__network--inline {
  flex-flow: row wrap;
  align-items: center;
  gap: var(--space-1) var(--space-2-5);
}

.agent-metric-tile__network-row {
  display: inline-flex;
  align-items: baseline;
  gap: 0.25rem;
  min-width: 0;
  white-space: nowrap;
}

.agent-metric-tile__network-arrow {
  font-family: var(--font-mono);
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-muted);
  line-height: 1;
  flex-shrink: 0;
}

.agent-metric-tile__network-row[data-dir="down"] .agent-metric-tile__network-arrow { color: var(--color-chart-2); }
.agent-metric-tile__network-row[data-dir="up"] .agent-metric-tile__network-arrow { color: var(--color-chart-3); }

.agent-metric-tile__network-value {
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  font-variant-numeric: tabular-nums;
  color: var(--color-text-secondary);
  line-height: 1.25;
  white-space: nowrap;
}

@media (prefers-reduced-motion: reduce) {
  .agent-metric-tile__meter-fill {
    transition: none;
  }
}
</style>
