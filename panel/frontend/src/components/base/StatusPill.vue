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
  healthy: 'success',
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

const STATUS_I18N_KEY = Object.freeze({
  healthy: 'active',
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
  if (STATUS_TONES[props.status]) return t(`ui.status.${STATUS_I18N_KEY[props.status] || props.status}`)
  return props.status
})
</script>

<style scoped>
.status-pill {
  display: inline-flex;
  align-items: center;
  gap: 0.375rem;
  min-height: 1.375rem;
  padding: 0.125rem 0.5625rem 0.125rem 0.4375rem;
  border: 1px solid var(--pill-border, transparent);
  border-radius: var(--radius-full);
  background: var(--pill-bg, transparent);
  box-sizing: border-box;
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  line-height: 1.2;
  white-space: nowrap;
  min-width: 0;
  max-width: 100%;
  transition:
    background-color var(--duration-fast) var(--ease-default),
    border-color var(--duration-fast) var(--ease-default),
    color var(--duration-fast) var(--ease-default);
}

.status-pill__label {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
}

.status-pill--sm {
  min-height: 1.25rem;
  padding: 0.0625rem 0.4375rem 0.0625rem 0.375rem;
  gap: 0.3125rem;
  font-size: var(--text-xs);
}

.status-pill__dot {
  position: relative;
  width: 6px;
  height: 6px;
  flex-shrink: 0;
  border-radius: var(--radius-full);
  background: var(--dot-color, currentColor);
}

.status-pill--pulse .status-pill__dot::after {
  content: '';
  position: absolute;
  inset: -3px;
  border-radius: inherit;
  background: var(--dot-color, currentColor);
  opacity: 0.32;
  animation: status-pill-pulse 1.6s var(--ease-default) 2 forwards;
}

/* Precision semantic hierarchy: healthy/normal states converge to crisp dot +
   neutral text; soft-tinted capsules are reserved for attention, failure and
   in-flight transitional states so anomalies stand out immediately. */
.status-pill--success {
  --dot-color: var(--color-success-solid);
  --pill-bg: transparent;
  --pill-border: transparent;
  color: var(--color-text-secondary);
  padding-inline: 0.125rem;
}

.status-pill--info {
  --dot-color: var(--color-info-solid);
  --pill-bg: var(--color-info-soft);
  --pill-border: var(--color-info-border);
  color: var(--color-info-text);
}

.status-pill--warning {
  --dot-color: var(--color-warning-solid);
  --pill-bg: var(--color-warning-soft);
  --pill-border: var(--color-warning-border);
  color: var(--color-warning-text);
}

.status-pill--danger {
  --dot-color: var(--color-danger-solid);
  --pill-bg: var(--color-danger-soft);
  --pill-border: var(--color-danger-border);
  color: var(--color-danger-text);
}

.status-pill--neutral {
  --dot-color: var(--color-text-muted);
  --pill-bg: transparent;
  --pill-border: transparent;
  color: var(--color-text-muted);
  padding-inline: 0.125rem;
}

@keyframes status-pill-pulse {
  0% { transform: scale(0.6); opacity: 0.5; }
  70%, 100% { transform: scale(1.6); opacity: 0; }
}
</style>
