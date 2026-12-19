<template>
  <span
    class="status-pill"
    :class="[`status-pill--${tone}`, `status-pill--${size}`, { 'status-pill--pulse': pulsing }]"
    :data-status="status"
    :title="title || undefined"
  >
    <span class="status-pill__dot" aria-hidden="true"></span>
    <span class="status-pill__label"><slot>{{ displayLabel }}</slot></span>
  </span>
</template>

<script setup>
import { computed } from 'vue'
import { useI18n } from '../../i18n'

// Lifecycle states of services plus generic health states. Unknown values
// render neutral with the raw value as label so new backend states stay visible.
const STATUS_TONES = Object.freeze({
  active: 'success',
  online: 'success',
  success: 'success',
  pending: 'info',
  deleting: 'info',
  info: 'info',
  degraded: 'warning',
  blocked: 'warning',
  warning: 'warning',
  failed: 'danger',
  offline: 'danger',
  danger: 'danger',
  disabled: 'neutral',
  unknown: 'neutral',
  neutral: 'neutral',
})

const PULSING = new Set(['pending', 'deleting'])

const props = defineProps({
  status: { type: String, default: 'unknown' },
  label: { type: String, default: '' },
  title: { type: String, default: '' },
  size: {
    type: String,
    default: 'md',
    validator: (value) => ['sm', 'md'].includes(value),
  },
  pulse: { type: Boolean, default: undefined },
})

const { t } = useI18n()

const tone = computed(() => STATUS_TONES[props.status] || 'neutral')
const pulsing = computed(() => (props.pulse === undefined ? PULSING.has(props.status) : props.pulse))
const displayLabel = computed(() => {
  if (props.label) return props.label
  if (STATUS_TONES[props.status]) return t(`ui.status.${props.status}`)
  return props.status
})
</script>

<style scoped>
.status-pill {
  display: inline-flex;
  align-items: center;
  gap: 0.375rem;
  height: 1.375rem;
  padding: 0 var(--space-2-5) 0 var(--space-2);
  border: 1px solid transparent;
  border-radius: var(--radius-full);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  line-height: 1;
  white-space: nowrap;
  flex-shrink: 0;
}

.status-pill--sm {
  height: 1.25rem;
  padding: 0 var(--space-2) 0 var(--space-1-5);
  font-size: var(--text-xs);
}

.status-pill__dot {
  position: relative;
  width: 6px;
  height: 6px;
  border-radius: var(--radius-full);
  background: currentColor;
  flex-shrink: 0;
}

.status-pill--pulse .status-pill__dot::after {
  content: '';
  position: absolute;
  inset: -3px;
  border-radius: inherit;
  background: currentColor;
  opacity: 0.35;
  animation: status-pill-pulse 1.6s var(--ease-default) infinite;
}

.status-pill--success {
  color: var(--color-success-solid);
  background: var(--color-success-soft);
  border-color: var(--color-success-border);
}

.status-pill--info {
  color: var(--color-info-solid);
  background: var(--color-info-soft);
  border-color: var(--color-info-border);
}

.status-pill--warning {
  color: var(--color-warning-solid);
  background: var(--color-warning-soft);
  border-color: var(--color-warning-border);
}

.status-pill--danger {
  color: var(--color-danger-solid);
  background: var(--color-danger-soft);
  border-color: var(--color-danger-border);
}

.status-pill--neutral {
  color: var(--color-text-muted);
  background: var(--color-bg-subtle);
  border-color: var(--color-border-default);
}

.status-pill__label {
  color: var(--color-text-primary);
}

.status-pill--neutral .status-pill__label {
  color: var(--color-text-secondary);
}

@keyframes status-pill-pulse {
  0% { transform: scale(0.6); opacity: 0.5; }
  70%, 100% { transform: scale(1.6); opacity: 0; }
}
</style>
