<template>
  <div class="base-switch" :class="[`base-switch--${size}`, { 'base-switch--disabled': disabled, 'base-switch--hinted': hint }]">
    <button
      :id="switchId"
      type="button"
      role="switch"
      class="base-switch__control"
      :aria-checked="modelValue ? 'true' : 'false'"
      :aria-labelledby="label ? labelId : undefined"
      :aria-label="!label && ariaLabel ? ariaLabel : undefined"
      :aria-describedby="[description && descriptionId, hint && hintId].filter(Boolean).join(' ') || undefined"
      :disabled="disabled"
      :data-state="modelValue ? 'on' : 'off'"
      @click="toggle"
    >
      <span class="base-switch__thumb" aria-hidden="true"></span>
    </button>
    <div v-if="label || description || hint" class="base-switch__text">
      <span :id="labelId" class="base-switch__label" @click="toggle">{{ label }}</span>
      <span v-if="description" :id="descriptionId" class="base-switch__description">{{ description }}</span>
    </div>
    <FieldHint v-if="hint" :id="hintId" class="base-switch__hint" :text="hint" />
  </div>
</template>

<script setup>
import { useId } from 'vue'
import FieldHint from './FieldHint.vue'

const props = defineProps({
  modelValue: { type: Boolean, default: false },
  label: { type: String, default: '' },
  ariaLabel: { type: String, default: '' },
  description: { type: String, default: '' },
  // Explanation shown under the switch only while it has focus (FieldHint).
  hint: { type: String, default: '' },
  disabled: { type: Boolean, default: false },
  size: {
    type: String,
    default: 'md',
    validator: (value) => ['sm', 'md'].includes(value),
  },
  id: { type: String, default: '' },
})

const emit = defineEmits(['update:modelValue', 'change'])

const uid = useId()
const switchId = props.id || `base-switch-${uid}`
const labelId = `${switchId}-label`
const descriptionId = `${switchId}-description`
const hintId = `${switchId}-hint`

function toggle() {
  if (props.disabled) return
  const next = !props.modelValue
  emit('update:modelValue', next)
  emit('change', next)
}
</script>

<style scoped>
.base-switch {
  display: inline-flex;
  align-items: flex-start;
  gap: var(--space-2-5);
}

.base-switch__control {
  --switch-w: 2.25rem;
  --switch-h: 1.3125rem;
  --switch-pad: 2px;
  position: relative;
  flex-shrink: 0;
  width: var(--switch-w);
  height: var(--switch-h);
  padding: 0;
  border: 1px solid transparent;
  box-sizing: border-box;
  border-radius: var(--radius-full);
  background: color-mix(in srgb, var(--color-text-muted) 50%, var(--color-bg-surface));
  cursor: pointer;
  touch-action: manipulation;
  transition: background var(--duration-fast) var(--ease-default), border-color var(--duration-fast) var(--ease-default);
}

.base-switch--sm .base-switch__control {
  --switch-w: 1.875rem;
  --switch-h: 1.125rem;
}

.base-switch__control::after {
  content: '';
  position: absolute;
  inset: -0.3125rem -2px;
  border-radius: inherit;
}

.base-switch__thumb {
  position: absolute;
  top: var(--switch-pad);
  left: var(--switch-pad);
  width: calc(var(--switch-h) - 2 * var(--switch-pad) - 2px);
  height: calc(var(--switch-h) - 2 * var(--switch-pad) - 2px);
  border-radius: var(--radius-full);
  background: #ffffff;
  box-shadow: 0 1px 2px rgb(0 0 0 / 0.25);
  transition: transform var(--duration-normal) var(--ease-default);
}

.base-switch__control[aria-checked='true'] {
  background: var(--color-primary);
  border-color: var(--color-primary);
}

.base-switch__control[aria-checked='true'] .base-switch__thumb {
  transform: translateX(calc(var(--switch-w) - var(--switch-h)));
}

.base-switch__control:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.base-switch__control:disabled {
  cursor: not-allowed;
  opacity: 0.5;
}

/* The hint takes its own line under the control, aligned with the label. */
.base-switch--hinted { flex-wrap: wrap; }
.base-switch--hinted .base-switch__text { flex: 1; }

.base-switch__hint {
  flex: 1 0 100%;
  box-sizing: border-box;
  margin-top: calc(-1 * var(--space-2));
  padding-left: calc(2.25rem + var(--space-2-5));
}

.base-switch--sm .base-switch__hint {
  padding-left: calc(1.875rem + var(--space-2-5));
}

.base-switch__text {
  display: grid;
  gap: 2px;
  min-width: 0;
}

.base-switch__label {
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  line-height: var(--switch-h, 1.25rem);
  cursor: pointer;
  overflow-wrap: anywhere;
}

.base-switch--disabled .base-switch__label {
  cursor: not-allowed;
  color: var(--color-text-muted);
}

.base-switch__description {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  line-height: 1.5;
}

@media (pointer: coarse) {
  .base-switch__control::after {
    inset-block: -0.5rem;
  }
}
</style>
