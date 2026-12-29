<template>
  <div
    class="agent-metric-tile"
    :data-variant="variant"
    :data-display-mode="effectiveDisplayMode"
    :data-metric="safeMetricKind || undefined"
  >
    <div v-if="hasNetwork || isRingMode" class="agent-metric-tile__header">
      <i v-if="icon" :class="[icon, 'agent-metric-tile__icon']" />
      <span class="agent-metric-tile__label" :class="{ 'visually-hidden': isCompact && hasNetwork }">{{ label }}</span>
    </div>

    <div v-if="hasNetwork" class="agent-metric-tile__network agent-metric-tile__network--stacked">
      <div class="agent-metric-tile__network-row" data-testid="agent-metric-tile-network-down" data-dir="down">
        <span class="visually-hidden">{{ t('agents.card.receive') }} </span>
        <span class="agent-metric-tile__network-arrow" aria-hidden="true">↓</span>
        <span class="agent-metric-tile__network-value" :title="String(networkDownValue)">{{ networkDownValue }}</span>
      </div>
      <div class="agent-metric-tile__network-row" data-testid="agent-metric-tile-network-up" data-dir="up">
        <span class="visually-hidden">{{ t('agents.card.send') }} </span>
        <span class="agent-metric-tile__network-arrow" aria-hidden="true">↑</span>
        <span class="agent-metric-tile__network-value" :title="String(networkUpValue)">{{ networkUpValue }}</span>
      </div>
    </div>

    <div
      v-else-if="isRingMode"
      class="agent-metric-tile__ring"
      data-testid="agent-metric-tile-metric-ring"
      :data-tone="safeTone"
      :data-metric="safeMetricKind || undefined"
      :title="isCompact ? formattedDisplayValue : undefined"
    >
      <div class="agent-metric-tile__ring-visual">
        <svg class="agent-metric-tile__ring-svg" aria-hidden="true" viewBox="0 0 36 36">
          <defs>
            <linearGradient
              :id="gradientId"
              gradientUnits="userSpaceOnUse"
              x1="4"
              y1="4"
              x2="32"
              y2="32"
            >
              <stop offset="0%" class="agent-metric-tile__ring-stop-start" />
              <stop offset="100%" class="agent-metric-tile__ring-stop-end" />
            </linearGradient>
          </defs>
          <circle
            class="agent-metric-tile__ring-track"
            cx="18"
            cy="18"
            :r="RING_RADIUS"
            fill="none"
            :stroke-width="RING_STROKE"
          />
          <circle
            class="agent-metric-tile__ring-progress"
            data-testid="agent-metric-tile-ring-progress"
            cx="18"
            cy="18"
            :r="RING_RADIUS"
            fill="none"
            :stroke="useGradientStroke ? `url(#${gradientId})` : undefined"
            :stroke-width="RING_STROKE"
            :stroke-dasharray="ringDashArray"
            :stroke-dashoffset="ringDashOffset"
            stroke-linecap="round"
            transform="rotate(-90 18 18)"
          />
        </svg>
        <span class="agent-metric-tile__ring-percent" data-testid="agent-metric-tile-ring-percent">
          {{ ringPercentLabel }}
        </span>
      </div>
      <div class="agent-metric-tile__ring-meta" :class="{ 'visually-hidden': isCompact }">
        <span
          class="agent-metric-tile__ring-value"
          data-testid="agent-metric-tile-ring-value"
          :title="formattedDisplayValue"
        >
          {{ formattedDisplayValue }}
        </span>
      </div>
    </div>

    <BaseMetricBar
      v-else
      :label="label"
      :value="hasPercent && String(displayValue).endsWith('%') ? null : displayValue"
      :unit="unit"
      :percent="percent"
      :tone="tone"
      class="agent-metric-tile__metric-bar"
      data-testid="agent-metric-tile-metric-bar"
    />
  </div>
</template>

<script setup>
import { computed, useId } from 'vue'
import BaseMetricBar from './base/BaseMetricBar.vue'
import { useI18n } from '../i18n/index.js'

const { t } = useI18n()
const gradientId = `agent-ring-grad-${useId()}`

const RING_RADIUS = 14
const RING_STROKE = 3.6
const RING_CIRCUMFERENCE = 2 * Math.PI * RING_RADIUS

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
  displayMode: {
    type: String,
    default: 'bar',
    validator: (v) => ['bar', 'ring'].includes(v),
  },
  networkDown: { type: [String, Number], default: null },
  networkUp: { type: [String, Number], default: null },
})

// Compact tiles show the percentage only; the amounts stay in the tooltip and
// for screen readers.
const isCompact = computed(() => props.variant === 'compact')

const hasNetwork = computed(() => props.networkDown != null || props.networkUp != null)

const isRingMode = computed(() => !hasNetwork.value && props.displayMode === 'ring')

const effectiveDisplayMode = computed(() => {
  if (hasNetwork.value) return 'network'
  return isRingMode.value ? 'ring' : 'bar'
})

const networkDownValue = computed(() => (props.networkDown == null ? '—' : props.networkDown))
const networkUpValue = computed(() => (props.networkUp == null ? '—' : props.networkUp))

const displayValue = computed(() => {
  if (props.value == null) return '—'
  return props.value
})

const formattedDisplayValue = computed(() => {
  if (props.value == null) return '—'
  const suffix = props.unit ? ` ${props.unit}` : ''
  return `${props.value}${suffix}`
})

const safeTone = computed(() =>
  ['success', 'warning', 'danger', 'neutral'].includes(props.tone) ? props.tone : 'neutral'
)

const safeMetricKind = computed(() =>
  ['cpu', 'memory', 'disk'].includes(props.metricKind) ? props.metricKind : ''
)

const useGradientStroke = computed(() => safeTone.value !== 'neutral')

const hasPercent = computed(() => props.percent != null && Number.isFinite(Number(props.percent)))

const clampedPercent = computed(() => {
  if (!hasPercent.value) return 0
  return Math.min(100, Math.max(0, Number(props.percent)))
})

const ringPercentLabel = computed(() => {
  if (!hasPercent.value) return '—'
  const n = clampedPercent.value
  return Number.isInteger(n) ? `${n}%` : `${Number(n.toFixed(1))}%`
})

const ringDashArray = computed(() => `${RING_CIRCUMFERENCE} ${RING_CIRCUMFERENCE}`)

const ringDashOffset = computed(() => {
  const progress = hasPercent.value ? clampedPercent.value : 0
  return RING_CIRCUMFERENCE * (1 - progress / 100)
})
</script>

<style scoped>
.agent-metric-tile {
  display: flex;
  flex-direction: column;
  gap: var(--space-1-5);
  min-width: 0;
}

.agent-metric-tile__header {
  display: flex;
  align-items: center;
  gap: var(--space-1-5);
  padding-bottom: var(--space-0-5);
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

.agent-metric-tile__network {
  display: flex;
  flex-direction: column;
  align-items: stretch;
  gap: var(--space-1);
  min-width: 0;
}

.agent-metric-tile__network--stacked {
  flex-direction: column;
}

.agent-metric-tile__network-row {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  min-width: 0;
}

.agent-metric-tile__network-arrow {
  font-size: var(--text-xs);
  font-weight: var(--font-bold);
  color: var(--color-text-muted);
  line-height: 1;
  flex-shrink: 0;
}

.agent-metric-tile__network-row[data-dir='down'] .agent-metric-tile__network-arrow {
  color: var(--color-proto-https-text);
}

.agent-metric-tile__network-row[data-dir='up'] .agent-metric-tile__network-arrow {
  color: var(--color-proto-http-text);
}

.agent-metric-tile__network-value {
  font-size: var(--text-sm);
  font-weight: var(--font-bold);
  color: var(--color-text-primary);
  line-height: 1.2;
  font-family: var(--font-mono);
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
  overflow: visible;
  min-width: 0;
}

.agent-metric-tile__ring {
  --ring-start: var(--color-meter);
  --ring-end: var(--color-chart-2);
  --ring-track: var(--color-meter-track);
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: var(--space-1-5);
  min-width: 0;
}

.agent-metric-tile__ring-meta {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: var(--space-0-5);
  min-width: 0;
  max-width: 100%;
}

.agent-metric-tile__ring-visual {
  position: relative;
  width: 4.25rem;
  height: 4.25rem;
  flex-shrink: 0;
}

.agent-metric-tile__ring-svg {
  width: 100%;
  height: 100%;
  display: block;
}

.agent-metric-tile__ring-track {
  stroke: var(--ring-track);
  transition: stroke var(--duration-fast) var(--ease-default);
}

.agent-metric-tile__ring-progress {
  transition: stroke-dashoffset var(--duration-slow) var(--ease-default),
    stroke var(--duration-fast) var(--ease-default);
}

.agent-metric-tile__ring[data-tone='neutral'] .agent-metric-tile__ring-progress {
  stroke: var(--ring-start);
}

.agent-metric-tile__ring-stop-start {
  stop-color: var(--ring-start);
}

.agent-metric-tile__ring-stop-end {
  stop-color: var(--ring-end);
}

/* Vivid metric-coded semantic rings in normal load, escalating to amber & rose. */
.agent-metric-tile__ring[data-tone='success'] {
  --ring-start: var(--color-meter);
  --ring-end: var(--color-chart-2);
  --ring-track: color-mix(in srgb, var(--color-meter) 15%, var(--color-meter-track));
}

.agent-metric-tile__ring[data-tone='success'][data-metric='cpu'] {
  --ring-start: var(--color-meter-cpu);
  --ring-end: var(--color-chart-3);
  --ring-track: color-mix(in srgb, var(--color-meter-cpu) 16%, var(--color-meter-track));
}

.agent-metric-tile__ring[data-tone='success'][data-metric='memory'] {
  --ring-start: var(--color-meter-mem);
  --ring-end: var(--color-chart-2);
  --ring-track: color-mix(in srgb, var(--color-meter-mem) 16%, var(--color-meter-track));
}

.agent-metric-tile__ring[data-tone='success'][data-metric='disk'] {
  --ring-start: var(--color-meter-disk);
  --ring-end: var(--color-chart-3);
  --ring-track: color-mix(in srgb, var(--color-meter-disk) 16%, var(--color-meter-track));
}

.agent-metric-tile__ring[data-tone='warning'] {
  --ring-start: var(--color-warning-solid);
  --ring-end: #ea580c;
  --ring-track: var(--color-warning-subtle);
}

.agent-metric-tile__ring[data-tone='danger'] {
  --ring-start: #f43f5e;
  --ring-end: var(--color-danger-solid);
  --ring-track: var(--color-danger-subtle);
}

.agent-metric-tile__ring[data-tone='neutral'] {
  --ring-start: var(--color-text-muted);
  --ring-end: var(--color-text-muted);
  --ring-track: var(--color-meter-track);
}

.agent-metric-tile__ring-percent {
  position: absolute;
  inset: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: var(--text-sm);
  font-weight: var(--font-bold);
  color: var(--color-text-primary);
  line-height: 1;
  font-variant-numeric: tabular-nums;
}

.agent-metric-tile__ring[data-tone='warning'] .agent-metric-tile__ring-percent {
  color: var(--color-warning-text);
}

.agent-metric-tile__ring[data-tone='danger'] .agent-metric-tile__ring-percent {
  color: var(--color-danger-text);
}

.agent-metric-tile__ring-value {
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  color: var(--color-text-secondary);
  line-height: 1.25;
  text-align: center;
  max-width: 100%;
  overflow-wrap: normal;
  word-break: normal;
  hyphens: none;
}

/* Metric-coded gradients for bar mode in normal load */
.agent-metric-tile[data-metric='cpu'] :deep(.base-metric-bar__fill--success) {
  background: linear-gradient(90deg, var(--color-meter-cpu) 0%, var(--color-chart-3) 100%);
}

.agent-metric-tile[data-metric='memory'] :deep(.base-metric-bar__fill--success) {
  background: linear-gradient(90deg, var(--color-meter-mem) 0%, var(--color-chart-2) 100%);
}

.agent-metric-tile[data-metric='disk'] :deep(.base-metric-bar__fill--success) {
  background: linear-gradient(90deg, var(--color-meter-disk) 0%, var(--color-chart-3) 100%);
}

.agent-metric-tile[data-variant="compact"] {
  text-align: center;
  align-items: center;
  gap: var(--space-1);
}

.agent-metric-tile[data-variant="compact"] .agent-metric-tile__label {
  font-weight: var(--font-medium);
  line-height: 1.4;
}

.agent-metric-tile[data-variant="compact"] .agent-metric-tile__ring { gap: var(--space-1); width: 100%; }
.agent-metric-tile[data-variant="compact"] .agent-metric-tile__ring-visual { width: 3.375rem; height: 3.375rem; }
.agent-metric-tile[data-variant="compact"] .agent-metric-tile__ring-percent { font-size: var(--text-xs); }
.agent-metric-tile[data-variant="compact"][data-display-mode='network'] {
  flex-direction: row;
  justify-content: center;
}

.agent-metric-tile[data-variant="compact"][data-display-mode='network'] .agent-metric-tile__header { padding: 0; }

.agent-metric-tile[data-variant="compact"] .agent-metric-tile__network {
  flex-flow: row wrap;
  justify-content: center;
  gap: var(--space-1-5) var(--space-2);
}

.agent-metric-tile[data-variant="compact"] .agent-metric-tile__network-row {
  padding: 0.1875rem 0.5625rem;
  border-radius: var(--radius-full);
  border: 1px solid var(--color-border-subtle);
  background: var(--color-bg-subtle);
}

.agent-metric-tile[data-variant="compact"] .agent-metric-tile__network-row[data-dir='down'] {
  background: var(--color-proto-https-bg);
  border-color: var(--color-proto-https-border);
}

.agent-metric-tile[data-variant="compact"] .agent-metric-tile__network-row[data-dir='up'] {
  background: var(--color-proto-http-bg);
  border-color: var(--color-proto-http-border);
}

.agent-metric-tile[data-variant="compact"] .agent-metric-tile__network-value {
  white-space: normal;
  overflow-wrap: anywhere;
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
}
</style>
