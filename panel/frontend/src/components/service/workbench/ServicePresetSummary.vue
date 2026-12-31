<template>
  <div class="preset-summary">
    <div class="preset-summary__row">
      <button
        type="button"
        class="preset-summary__toggle"
        :aria-expanded="expanded"
        data-testid="workbench-preset-banner"
        @click="$emit('toggle')"
      >
        {{ label }}
        <span :class="expanded ? 'i-ph-caret-up' : 'i-ph-caret-down'" aria-hidden="true" />
      </button>
      <BaseButton
        variant="ghost"
        size="sm"
        :aria-label="t('serviceWizard.workbench.presetReset')"
        :title="t('serviceWizard.workbench.presetReset')"
        data-testid="workbench-preset-reset"
        @click="$emit('clear')"
      >
        <span class="i-ph-arrow-counter-clockwise" aria-hidden="true"></span>
        <span class="preset-summary__reset-label">{{ t('serviceWizard.workbench.presetReset') }}</span>
      </BaseButton>
    </div>
    <p v-if="effects.length" class="preset-summary__details" data-testid="workbench-preset-pills" aria-live="polite">
      {{ effects.join(' · ') }}
    </p>
  </div>
</template>

<script setup>
// The preset in effect: what it changed (web presets) and how to clear it.
import { BaseButton } from '../../base'
import { useI18n } from '../../../i18n'

defineProps({
  label: { type: String, required: true },
  expanded: { type: Boolean, default: false },
  effects: { type: Array, default: () => [] }
})

defineEmits(['clear', 'toggle'])

const { t } = useI18n()
</script>

<style scoped>
.preset-summary {
  min-width: 0;
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  margin-top: calc(-1 * var(--space-3));
}

.preset-summary__row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1-5) var(--space-2);
  justify-content: space-between;
}

.preset-summary__toggle {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  min-height: 2.75rem;
  text-align: start;
  padding: 0;
  border: 0;
  background: transparent;
  color: var(--color-primary);
  font: inherit;
  font-weight: var(--font-medium);
  cursor: pointer;
}

.preset-summary__toggle:hover {
  color: var(--color-primary-hover);
}

.preset-summary__toggle:focus-visible {
  outline: none;
  border-radius: var(--radius-sm);
  box-shadow: var(--shadow-focus);
}

.preset-summary__details {
  margin: 0;
  line-height: 1.6;
  overflow-wrap: anywhere;
  text-wrap: pretty;
}

@container publisher (width < 25rem) {
  .preset-summary__reset-label { display: none; }
  .preset-summary__row :deep(.btn) { min-width: 2.75rem; min-height: 2.75rem; }
}
</style>
