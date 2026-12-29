<template>
  <div
    class="base-callout"
    :class="[`base-callout--${tone}`, { 'base-callout--compact': compact, 'base-callout--inline': inlineActions }]"
    :role="live ? (tone === 'danger' ? 'alert' : 'status') : 'note'"
  >
    <span class="base-callout__icon" aria-hidden="true">
      <slot name="icon">
        <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
          <template v-if="tone === 'success'"><circle cx="12" cy="12" r="9" /><path d="m8.5 12 2.5 2.5 4.5-5" /></template>
          <template v-else-if="tone === 'warning'"><path d="M12 3 2.5 20h19L12 3z" /><path d="M12 10v4M12 17h.01" /></template>
          <template v-else-if="tone === 'danger'"><circle cx="12" cy="12" r="9" /><path d="M12 8v5M12 16h.01" /></template>
          <template v-else><circle cx="12" cy="12" r="9" /><path d="M12 11v5M12 8h.01" /></template>
        </svg>
      </slot>
    </span>
    <div class="base-callout__body">
      <p v-if="title" class="base-callout__title">{{ title }}</p>
      <div v-if="$slots.default" class="base-callout__content"><slot /></div>
      <div v-if="$slots.actions" class="base-callout__actions"><slot name="actions" /></div>
    </div>
    <button
      v-if="dismissible"
      type="button"
      class="base-callout__dismiss"
      :aria-label="t('ui.dismiss')"
      @click="$emit('dismiss')"
    >
      <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M18 6 6 18M6 6l12 12" /></svg>
    </button>
  </div>
</template>

<script setup>
import { useI18n } from '../../i18n'

defineProps({
  tone: {
    type: String,
    default: 'info',
    validator: (value) => ['info', 'success', 'warning', 'danger', 'neutral'].includes(value),
  },
  title: { type: String, default: '' },
  dismissible: { type: Boolean, default: false },
  compact: { type: Boolean, default: false },
  inlineActions: { type: Boolean, default: false },
  // Announce to assistive tech when the callout appears in response to an action.
  live: { type: Boolean, default: false },
})

defineEmits(['dismiss'])

const { t } = useI18n()
</script>

<style scoped>
/* Refined semantic callouts with soft tinted surfaces, crisp borders and
   clear icon anchoring across all operational tones. */
.base-callout {
  --callout-ink: var(--color-info-text);
  --callout-bg: var(--color-info-50);
  --callout-border: var(--color-info-border);
  display: flex;
  align-items: flex-start;
  gap: var(--space-2-5);
  padding: var(--space-3) var(--space-3-5);
  border: 1px solid var(--callout-border);
  border-radius: var(--radius-lg);
  background: var(--callout-bg);
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  line-height: 1.55;
  box-sizing: border-box;
}

.base-callout--compact {
  padding: var(--space-2) var(--space-3);
  font-size: var(--text-xs);
}

.base-callout--info {
  --callout-ink: var(--color-info-text);
  --callout-bg: var(--color-info-50);
  --callout-border: var(--color-info-border);
}

.base-callout--success {
  --callout-ink: var(--color-success-text);
  --callout-bg: var(--color-success-50);
  --callout-border: var(--color-success-border);
}

.base-callout--warning {
  --callout-ink: var(--color-warning-text);
  --callout-bg: var(--color-warning-50);
  --callout-border: var(--color-warning-border);
}

.base-callout--danger {
  --callout-ink: var(--color-danger-text);
  --callout-bg: var(--color-danger-50);
  --callout-border: var(--color-danger-border);
}

.base-callout--neutral {
  --callout-ink: var(--color-text-tertiary);
  --callout-bg: var(--color-bg-subtle);
  --callout-border: var(--color-border-default);
}

.base-callout__icon {
  display: inline-flex;
  margin-top: 2px;
  color: var(--callout-ink);
  flex-shrink: 0;
}

.base-callout__body {
  flex: 1;
  min-width: 0;
  display: grid;
  gap: var(--space-1);
}

.base-callout__title {
  margin: 0;
  color: var(--color-text-primary);
  font-weight: var(--font-semibold);
}

.base-callout__content :deep(p) {
  margin: 0;
}

.base-callout__actions {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2);
  margin-top: var(--space-1-5);
}

.base-callout--inline { container: callout / inline-size; }

@container callout (min-width: 42rem) {
  .base-callout__body:has(.base-callout__actions:not(:empty)) {
    grid-template-columns: minmax(0, 1fr) fit-content(45%);
    column-gap: var(--space-4);
  }

  .base-callout__actions {
    grid-column: 2;
    grid-row: 1 / span 2;
    align-self: center;
    justify-content: flex-end;
    margin-top: 0;
  }
}

.base-callout__dismiss {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 24px;
  height: 24px;
  margin: -2px -4px 0 0;
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--color-text-tertiary);
  cursor: pointer;
}

.base-callout__dismiss:hover {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}
</style>
