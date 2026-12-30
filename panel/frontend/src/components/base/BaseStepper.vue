<template>
  <nav class="base-stepper" :class="`base-stepper--${orientation}`" :aria-label="ariaLabel || t('ui.stepper.label')">
    <ol class="base-stepper__list">
      <li
        v-for="(step, index) in steps"
        :key="step.id"
        class="base-stepper__step"
        :class="`base-stepper__step--${stateOf(index)}`"
        :data-step="step.id"
      >
        <component
          :is="canSelect(index) ? 'button' : 'div'"
          :type="canSelect(index) ? 'button' : undefined"
          class="base-stepper__trigger"
          :aria-current="stateOf(index) === 'current' ? 'step' : undefined"
          @click="canSelect(index) && $emit('select', step.id)"
        >
          <span class="base-stepper__marker" aria-hidden="true">
            <svg v-if="stateOf(index) === 'complete'" width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="3"><path d="m5 12 4.5 4.5L19 7" /></svg>
            <template v-else>{{ index + 1 }}</template>
          </span>
          <span class="base-stepper__text">
            <span class="base-stepper__label">{{ step.label }}</span>
            <span v-if="step.description" class="base-stepper__description">{{ step.description }}</span>
            <span class="visually-hidden">{{ t(`ui.stepper.${stateOf(index)}`) }}</span>
          </span>
        </component>
      </li>
    </ol>
  </nav>
</template>

<script setup>
import { computed } from 'vue'
import { useI18n } from '../../i18n'

const props = defineProps({
  steps: {
    type: Array,
    required: true,
    validator: (list) => Array.isArray(list) && list.every((step) => step && step.id !== undefined && typeof step.label === 'string'),
  },
  current: { type: [String, Number], default: 0 },
  orientation: {
    type: String,
    default: 'horizontal',
    validator: (value) => ['horizontal', 'vertical'].includes(value),
  },
  // Allow returning to completed steps by clicking them.
  clickable: { type: Boolean, default: false },
  ariaLabel: { type: String, default: '' },
})

defineEmits(['select'])
const { t } = useI18n()

const currentIndex = computed(() => {
  const byId = props.steps.findIndex((step) => step.id === props.current)
  if (byId >= 0) return byId
  const numeric = Number(props.current)
  return Number.isInteger(numeric) && numeric >= 0 && numeric < props.steps.length ? numeric : 0
})

function stateOf(index) {
  if (index < currentIndex.value) return 'complete'
  if (index === currentIndex.value) return 'current'
  return 'upcoming'
}

function canSelect(index) {
  return props.clickable && index < currentIndex.value
}
</script>

<style scoped>
.base-stepper__list {
  display: flex;
  gap: var(--space-2);
  margin: 0;
  padding: 0;
  list-style: none;
}

.base-stepper--vertical .base-stepper__list {
  flex-direction: column;
  gap: 0;
}

.base-stepper__step {
  position: relative;
  flex: 1;
  min-width: 0;
}

.base-stepper--horizontal .base-stepper__step:not(:last-child)::after {
  content: '';
  position: absolute;
  top: 0.8125rem;
  left: calc(1.625rem + var(--space-2));
  right: var(--space-2);
  height: 1px;
  background: var(--color-border-default);
  z-index: 0;
}

.base-stepper--horizontal .base-stepper__step--complete:not(:last-child)::after {
  background: var(--color-primary-300);
}

.base-stepper__trigger {
  position: relative;
  z-index: 1;
  display: flex;
  align-items: flex-start;
  gap: var(--space-2);
  width: 100%;
  padding: 0;
  border: 0;
  background: transparent;
  color: inherit;
  font: inherit;
  text-align: left;
}

button.base-stepper__trigger {
  cursor: pointer;
  border-radius: var(--radius-sm);
}

button.base-stepper__trigger:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.base-stepper--horizontal .base-stepper__trigger {
  flex-direction: column;
}

.base-stepper--vertical .base-stepper__trigger {
  padding: var(--space-2) 0;
}

.base-stepper__marker {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 1.625rem;
  height: 1.625rem;
  border: 1px solid var(--color-border-control);
  border-radius: var(--radius-full);
  background: var(--color-bg-surface);
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  font-variant-numeric: tabular-nums;
  flex-shrink: 0;
}

.base-stepper__step--current .base-stepper__marker {
  border-color: var(--color-primary);
  background: var(--color-primary);
  color: var(--color-on-primary);
  box-shadow: 0 0 0 3px var(--color-primary-100);
}

.base-stepper__step--complete .base-stepper__marker {
  border-color: var(--color-primary-300);
  background: var(--color-primary-subtle);
  color: var(--color-primary);
}

.base-stepper__text {
  display: grid;
  gap: 1px;
  min-width: 0;
  max-width: 100%;
  padding-right: var(--space-2);
}

.base-stepper__label {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
}

.base-stepper__step--current .base-stepper__label {
  color: var(--color-text-primary);
  font-weight: var(--font-semibold);
}

.base-stepper__description {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
}

@media (max-width: 640px) {
  .base-stepper--horizontal .base-stepper__description {
    display: none;
  }

  .base-stepper--horizontal .base-stepper__step:not(.base-stepper__step--current) .base-stepper__label {
    position: absolute;
    width: 1px;
    height: 1px;
    overflow: hidden;
    clip: rect(0 0 0 0);
  }
}
</style>
