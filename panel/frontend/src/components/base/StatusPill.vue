<template>
  <span
    class="status-pill"
    :class="[`status-pill--${tone}`, `status-pill--${size}`, { 'status-pill--pulse': pulsing }]"
    :data-status="status"
    :title="title || ($slots.default ? undefined : displayLabel)"
  >
    <StatusMark class="status-pill__mark" :tone="tone" outlined />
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
  gap: var(--space-1-5);
  min-width: 0;
  max-width: 100%;
  min-height: 1.375rem;
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  line-height: 1.4;
  white-space: nowrap;
}

.status-pill__label {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
}

.status-pill--sm {
  gap: var(--space-1);
  min-height: 1.25rem;
}

.status-pill__mark {
  --status-mark-size: 1rem;
  color: inherit;
}

.status-pill--sm .status-pill__mark {
  --status-mark-size: 0.9375rem;
}

.status-pill--pulse .status-pill__mark {
  animation: status-pill-pulse 1.6s var(--ease-default) 2;
}

.status-pill--success { color: var(--color-success-text); }
.status-pill--info { color: var(--color-info-text); }
.status-pill--warning { color: var(--color-warning-text); }
.status-pill--danger { color: var(--color-danger-text); }
.status-pill--neutral { color: var(--color-text-muted); }

@keyframes status-pill-pulse {
  50% { opacity: 0.5; }
}
</style>
