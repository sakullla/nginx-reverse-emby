<template>
  <div class="preset-summary">
    <div class="preset-summary__row">
      <button
        v-if="effects.length"
        type="button"
        class="preset-summary__toggle"
        :aria-expanded="open"
        :aria-controls="panelId"
        data-testid="workbench-preset-banner"
        @click="open = !open"
      >
        {{ label }}
        <span :class="open ? 'i-ph-caret-up' : 'i-ph-caret-down'" aria-hidden="true" />
      </button>
      <span v-else class="preset-summary__name">{{ label }}</span>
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
    <div v-if="effects.length" v-show="open" :id="panelId" class="preset-summary__details">
      <ul data-testid="workbench-preset-pills">
        <li v-for="effect in effects" :key="effect">{{ effect }}</li>
      </ul>
    </div>
  </div>
</template>

<script setup>
// The preset in effect: what it changed (web presets) and how to clear it.
import { ref, useId } from 'vue'
import { BaseButton } from '../../base'
import { useI18n } from '../../../i18n'

defineProps({
  label: { type: String, required: true },
  effects: { type: Array, default: () => [] }
})

defineEmits(['clear'])

const { t } = useI18n()
const open = ref(false)
const panelId = useId()
</script>

<style scoped>
.preset-summary {
  min-width: 0;
  padding: var(--space-1-5) var(--space-3);
  border: 1px solid var(--color-primary-200);
  border-radius: var(--radius-md);
  background: var(--color-primary-50);
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
}

.preset-summary__row,
.preset-summary__details,
.preset-summary__details ul {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1-5) var(--space-2);
}

.preset-summary__row {
  justify-content: space-between;
}

.preset-summary__name {
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.preset-summary__toggle {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  min-height: 2rem;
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
  padding-top: var(--space-1-5);
}

.preset-summary__details ul {
  margin: 0;
  padding: 0;
  list-style: none;
}

.preset-summary__details li {
  display: inline-flex;
  align-items: center;
  padding: 0.125rem var(--space-2);
  border-radius: var(--radius-full);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-surface);
  color: var(--color-text-secondary);
}

@container publisher (width < 18.5rem) {
  .preset-summary__reset-label { display: none; }
}
</style>
