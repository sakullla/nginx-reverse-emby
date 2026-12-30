<template>
  <svg
    class="status-mark"
    :class="`status-mark--${resolvedTone}`"
    :data-tone="resolvedTone"
    :data-shape="shape"
    viewBox="0 0 12 12"
    aria-hidden="true"
    focusable="false"
  >
    <rect v-if="shape === 'square'" x="1.5" y="1.5" width="9" height="9" rx="1.5" />
    <path v-else-if="shape === 'triangle'" d="M6 .8 11.6 11H.4z" />
    <circle v-else-if="shape === 'ring'" class="status-mark__ring" cx="6" cy="6" r="4" />
    <circle v-else-if="shape === 'dot'" cx="6" cy="6" r="4" />
    <path v-else d="M2 5h8v2H2z" />
  </svg>
</template>

<script setup>
import { computed } from 'vue'
import { statusTone, toneShape } from '../../utils/statusSemantics'

// Status shape: square = affected, triangle = needs planning, ring = in
// progress, dot = normal, dash = disabled or unknown. Decorative; always place
// it next to the status text. Pass `tone` when the caller already resolved it
// (e.g. nodeStatusTone), otherwise `status`.
const props = defineProps({
  status: { type: String, default: 'unknown' },
  tone: { type: String, default: '' },
})

const TONES = ['success', 'warning', 'danger', 'info', 'neutral']
const resolvedTone = computed(() => {
  if (!props.tone) return statusTone(props.status)
  return TONES.includes(props.tone) ? props.tone : 'neutral'
})
const shape = computed(() => toneShape(resolvedTone.value))
</script>

<style scoped>
.status-mark {
  display: inline-block;
  flex-shrink: 0;
  width: var(--status-mark-size, 0.6875rem);
  height: var(--status-mark-size, 0.6875rem);
  color: var(--mark-color);
  fill: currentColor;
  vertical-align: -0.0625em;
}

.status-mark__ring {
  fill: none;
  stroke: currentColor;
  stroke-width: 2;
}

.status-mark--success { --mark-color: var(--color-success-mark); }
.status-mark--warning { --mark-color: var(--color-warning-mark); }
.status-mark--danger { --mark-color: var(--color-danger-mark); }
.status-mark--info { --mark-color: var(--color-info-mark); }
.status-mark--neutral { --mark-color: var(--color-neutral-mark); }
</style>
