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
  min-height: 1.375rem;
  box-sizing: border-box;
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  line-height: 1.35;
  min-width: 0;
  overflow-wrap: anywhere;
}

.status-pill--sm {
  min-height: 1.25rem;
  font-size: var(--text-xs);
}

.status-pill__dot {
  position: relative;
  width: 7px;
  height: 7px;
  flex-shrink: 0;
  border-radius: var(--radius-full);
  background: var(--dot-color, currentColor);
}

.status-pill--pulse .status-pill__dot::after {
  content: '';
  position: absolute;
  inset: -3px;
  border-radius: inherit;
  background: currentColor;
  opacity: 0.35;
  animation: status-pill-pulse 1.6s var(--ease-default) 2 forwards;
}

.status-pill--success {
  --dot-color: var(--color-success-solid);
  color: var(--color-text-secondary);
}

.status-pill--info {
  --dot-color: var(--color-info-solid);
  color: var(--color-info-text);
}

.status-pill--warning {
  --dot-color: var(--color-warning-solid);
  color: var(--color-warning-text);
}

.status-pill--danger {
  --dot-color: var(--color-danger-solid);
  color: var(--color-danger-text);
}

.status-pill--neutral {
  color: var(--color-text-muted);
}

.status-pill--neutral .status-pill__label {
  color: var(--color-text-secondary);
}

@keyframes status-pill-pulse {
  0% { transform: scale(0.6); opacity: 0.5; }
  70%, 100% { transform: scale(1.6); opacity: 0; }
}
</style>
