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
      <template v-else>
        <span>{{ label }}</span>
        <BaseButton variant="ghost" size="sm" data-testid="workbench-preset-reset" @click="$emit('clear')">
          {{ t('serviceWizard.workbench.presetReset') }}
        </BaseButton>
      </template>
    </div>
    <div v-if="effects.length" v-show="open" :id="panelId" class="preset-summary__details">
      <ul data-testid="workbench-preset-pills">
        <li v-for="effect in effects" :key="effect">{{ effect }}</li>
      </ul>
      <BaseButton variant="ghost" size="sm" data-testid="workbench-preset-reset" @click="$emit('clear')">
        {{ t('serviceWizard.workbench.presetReset') }}
      </BaseButton>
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
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
}

.preset-summary__row,
.preset-summary__details,
.preset-summary__details ul {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1) var(--space-2);
}

.preset-summary__toggle {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  min-height: var(--control-height-sm);
  padding: 0;
  border: 0;
  background: transparent;
  color: inherit;
  font: inherit;
  cursor: pointer;
}

.preset-summary__toggle:hover {
  color: var(--color-text-primary);
}

.preset-summary__toggle:focus-visible {
  outline: none;
  border-radius: var(--radius-sm);
  box-shadow: var(--shadow-focus);
}

.preset-summary__details ul {
  margin: 0;
  padding: 0;
  list-style: none;
}

.preset-summary__details li:not(:last-child)::after {
  content: '·';
  margin-inline-start: var(--space-2);
}
</style>
