<template>
  <span
    class="base-badge"
    :class="[
      `base-badge--${tone}`,
      tone === 'neutral' ? `base-badge--${subtone}` : null,
      `base-badge--${resolvedShape}`,
      `base-badge--${size}`,
      mono ? 'base-badge--mono' : null,
    ]"
  >
    <StatusMark v-if="dot && isStatusTone" class="base-badge__dot" :tone="tone" />
    <i v-else-if="dot" class="base-badge__dot base-badge__dot--plain" aria-hidden="true" />
    <slot />
  </span>
</template>

<script setup>
import { computed } from 'vue'
import StatusMark from './StatusMark.vue'

const STATUS_TONES = ['success', 'warning', 'danger', 'info', 'neutral']

const PROTOCOL_TONES = new Set([
  'https',
  'http',
  'tcp',
  'udp',
  'sni',
  'quic',
  'proxy',
  'relay',
])

const props = defineProps({
  tone: {
    type: String,
    default: 'neutral',
    validator: (v) => [
      'success',
      'warning',
      'danger',
      'info',
      'primary',
      'neutral',
      'https',
      'http',
      'tcp',
      'udp',
      'sni',
      'quic',
      'proxy',
      'relay',
    ].includes(v),
  },
  subtone: {
    type: String,
    default: 'muted',
    validator: (v) => ['muted', 'secondary'].includes(v),
  },
  shape: {
    type: String,
    default: null,
    validator: (v) => v == null || ['pill', 'square'].includes(v),
  },
  size: {
    type: String,
    default: 'sm',
    validator: (v) => ['sm', 'md'].includes(v),
  },
  mono: { type: Boolean, default: false },
  dot: { type: Boolean, default: false },
})

// Status tones draw the shared status shape; accent and protocol badges a plain dot.
const isStatusTone = computed(() => STATUS_TONES.includes(props.tone))

const resolvedShape = computed(() => {
  if (props.shape) return props.shape
  return PROTOCOL_TONES.has(props.tone) ? 'square' : 'pill'
})
</script>

<style scoped>
.base-badge {
  display: inline-flex;
  align-items: center;
  gap: 0.3rem;
  line-height: 1;
  font-weight: var(--font-medium);
  white-space: nowrap;
  min-width: 0;
  max-width: 100%;
  border: 1px solid transparent;
  box-sizing: border-box;
  transition: background var(--duration-fast) var(--ease-default),
              border-color var(--duration-fast) var(--ease-default),
              color var(--duration-fast) var(--ease-default);
}

.base-badge__dot {
  --status-mark-size: 0.625rem;
}

.base-badge__dot--plain {
  display: inline-block;
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: currentColor;
  flex-shrink: 0;
}

/* Status colours pair a soft tint, 1px hairline and AA semantic text. */
.base-badge--success {
  background: var(--color-success-soft);
  border-color: var(--color-success-border);
  color: var(--color-success-text);
}

.base-badge--info {
  background: var(--color-info-soft);
  border-color: var(--color-info-border);
  color: var(--color-info-text);
}

.base-badge--warning {
  background: var(--color-warning-soft);
  border-color: var(--color-warning-border);
  color: var(--color-warning-text);
}

.base-badge--danger {
  background: var(--color-danger-soft);
  border-color: var(--color-danger-border);
  color: var(--color-danger-text);
}

.base-badge--primary {
  background: var(--color-primary-subtle);
  border-color: var(--color-primary-200);
  color: var(--color-primary);
}

/* Unified protocol & category micro-tags: restrained neutral monospace */
.base-badge--https,
.base-badge--http,
.base-badge--tcp,
.base-badge--udp,
.base-badge--sni,
.base-badge--quic,
.base-badge--proxy,
.base-badge--relay {
  background: var(--color-bg-subtle);
  border-color: var(--color-border-default);
  color: var(--color-text-secondary);
  font-family: var(--font-mono);
  font-variant-numeric: tabular-nums;
  border-radius: var(--radius-xs);
  letter-spacing: 0.01em;
}

/* Default for labels and tags */
.base-badge--neutral {
  background: var(--color-bg-subtle);
  border-color: var(--color-border-default);
  color: var(--color-text-secondary);
}

.base-badge--neutral.base-badge--muted {
  background: var(--color-bg-subtle);
  border-color: var(--color-border-subtle);
  color: var(--color-text-muted);
}

.base-badge--neutral.base-badge--secondary {
  color: var(--color-text-secondary);
}

.base-badge--pill {
  border-radius: var(--radius-full);
}

.base-badge--square {
  border-radius: var(--radius-xs);
}

.base-badge--sm {
  height: 1.25rem;
  font-size: var(--text-xs);
  padding: 0 var(--space-1-5);
}

.base-badge--md {
  height: 1.375rem;
  font-size: var(--text-xs);
  padding: 0 var(--space-2);
}

.base-badge--mono {
  font-family: var(--font-mono);
  font-variant-numeric: tabular-nums;
  font-weight: var(--font-medium);
  letter-spacing: 0;
}

.base-badge.tag-badge {
  border-radius: var(--radius-pill);
}
</style>
