<template>
  <span
    class="status-pill"
    :class="[`status-pill--${tone}`, `status-pill--${size}`, { 'status-pill--pulse': pulsing }]"
    :data-status="status"
    :title="title || undefined"
  >
    <StatusMark class="status-pill__mark" :tone="tone" />
    <span class="status-pill__label"><slot>{{ displayLabel }}</slot></span>
  </span>
</template>

<script setup>
import { computed } from 'vue'
import { useI18n } from '../../i18n'
import { isKnownStatus, statusTone } from '../../utils/statusSemantics'
import StatusMark from './StatusMark.vue'

// Tones come from utils/statusSemantics. Unknown values render neutral with the
// raw value as label so new backend states stay visible.
const STATUS_I18N_KEY = Object.freeze({
  healthy: 'active',
})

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

const tone = computed(() => statusTone(props.status))
const pulsing = computed(() => (props.pulse === undefined ? tone.value === 'info' && props.status !== 'info' : props.pulse))
const displayLabel = computed(() => {
  if (props.label) return props.label
  if (isKnownStatus(props.status)) return t(`ui.status.${STATUS_I18N_KEY[props.status] || props.status}`)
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

.status-pill__mark {
  --status-mark-size: 0.625rem;
}

.status-pill--pulse .status-pill__mark {
  animation: status-pill-pulse 1.6s var(--ease-default) 2;
}

/* Normal and disabled states are a mark with neutral text; tinted capsules are
   reserved for failure, attention and in-progress states. */
.status-pill--success {
  --pill-bg: transparent;
  --pill-border: transparent;
  color: var(--color-text-secondary);
  padding-inline: 0.125rem;
}

.status-pill--info {
  --pill-bg: var(--color-info-soft);
  --pill-border: var(--color-info-border);
  color: var(--color-info-text);
}

.status-pill--warning {
  --pill-bg: var(--color-warning-soft);
  --pill-border: var(--color-warning-border);
  color: var(--color-warning-text);
}

.status-pill--danger {
  --pill-bg: var(--color-danger-soft);
  --pill-border: var(--color-danger-border);
  color: var(--color-danger-text);
}

.status-pill--neutral {
  --pill-bg: transparent;
  --pill-border: transparent;
  color: var(--color-text-muted);
  padding-inline: 0.125rem;
}

@keyframes status-pill-pulse {
  50% { opacity: 0.35; }
}
</style>
