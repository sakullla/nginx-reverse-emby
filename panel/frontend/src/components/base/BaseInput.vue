<template>
  <div class="base-input" :class="[`base-input--${size}`, { 'base-input--mono': mono }]">
    <label v-if="label" :for="inputId" class="base-input__label">
      {{ label }}
      <span v-if="required" class="base-input__required" aria-hidden="true">*</span>
    </label>
    <input
      ref="input"
      :id="inputId"
      :type="inputType"
      :value="modelValue"
      :placeholder="placeholder"
      :disabled="disabled"
      :required="required"
      :inputmode="inputmode || undefined"
      :autocomplete="autocomplete || undefined"
      :min="min"
      :max="max"
      :maxlength="maxlength"
      :aria-label="ariaLabel || undefined"
      :aria-invalid="error || invalid ? 'true' : undefined"
      :aria-describedby="describedBy"
      @keydown="guardComposition"
      @input="handleInput"
      @focus="handleFocus"
      @blur="handleBlur"
    />
    <FieldError v-if="error" :id="`${inputId}-error`">{{ error }}</FieldError>
  </div>
</template>

<script setup>
import { computed, ref, useId } from 'vue'
import FieldError from './FieldError.vue'

const props = defineProps({
  modelValue: {
    type: [String, Number],
    default: ''
  },
  inputType: {
    type: String,
    default: 'text',
    validator: (value) => ['text', 'password', 'email', 'url', 'number', 'search', 'tel'].includes(value)
  },
  size: {
    type: String,
    default: 'md',
    validator: (value) => ['sm', 'md', 'lg'].includes(value)
  },
  mono: {
    type: Boolean,
    default: false
  },
  // For use inside BaseField, which renders the label and error itself.
  invalid: {
    type: Boolean,
    default: false
  },
  ariaDescribedby: {
    type: String,
    default: ''
  },
  ariaLabel: { type: String, default: '' },
  min: { type: [Number, String], default: undefined },
  max: { type: [Number, String], default: undefined },
  maxlength: { type: [Number, String], default: undefined },
  inputmode: {
    type: String,
    default: ''
  },
  autocomplete: {
    type: String,
    default: ''
  },
  label: {
    type: String,
    default: ''
  },
  id: {
    type: String,
    default: ''
  },
  error: {
    type: String,
    default: ''
  },
  placeholder: {
    type: String,
    default: ''
  },
  disabled: {
    type: Boolean,
    default: false
  },
  required: {
    type: Boolean,
    default: false
  }
})

const emit = defineEmits(['update:modelValue', 'focus', 'blur'])

const generatedId = `base-input-${useId()}`
const input = ref(null)
const inputId = computed(() => props.id || generatedId)
const describedBy = computed(() => [
  props.ariaDescribedby,
  props.error && `${inputId.value}-error`
].filter(Boolean).join(' ') || undefined)

defineExpose({
  focus: (options) => input.value?.focus(options),
  select: () => input.value?.select()
})

function guardComposition(event) {
  if (event.isComposing || event.keyCode === 229) event.stopPropagation()
}

const handleInput = (event) => {
  emit('update:modelValue', event.target.value)
}

const handleFocus = (event) => {
  emit('focus', event)
}

const handleBlur = (event) => {
  emit('blur', event)
}
</script>

<style scoped>
.base-input {
  display: flex;
  min-width: 0;
  flex-direction: column;
  gap: var(--space-1-5);
}

.base-input__label {
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  color: var(--color-text-primary);
}

.base-input__required {
  color: var(--color-danger);
}

input {
  width: 100%;
  min-width: 0;
  min-height: var(--control-height-md);
  padding: var(--space-1-5) var(--space-3);
  border-radius: var(--radius-control);
  border: 1px solid var(--color-border-control);
  background: var(--color-bg-surface);
  box-shadow: var(--shadow-xs);
  font-size: var(--text-base);
  line-height: 1.45;
  color: var(--color-text-primary);
  outline: none;
  font-family: inherit;
  box-sizing: border-box;
  transition: border-color var(--duration-fast) var(--ease-default),
              box-shadow var(--duration-fast) var(--ease-default),
              background-color var(--duration-fast) var(--ease-default);
}

.base-input--sm input {
  min-height: var(--control-height-sm);
  padding: var(--space-1) var(--space-2-5);
  font-size: var(--text-sm);
}

.base-input--lg input {
  min-height: var(--control-height-lg);
  font-size: var(--text-base);
}

.base-input--mono input {
  font-family: var(--font-mono);
  font-variant-numeric: tabular-nums;
  font-size: var(--text-sm);
}

input:hover:not(:focus):not(:disabled) {
  border-color: var(--color-border-control-hover);
}

input:focus {
  border-color: var(--color-primary);
  box-shadow: var(--shadow-focus);
}

input[aria-invalid='true'] {
  border-color: var(--color-danger);
  background: var(--color-danger-50);
}

input[aria-invalid='true']:focus {
  border-color: var(--color-danger);
  box-shadow: var(--shadow-focus-danger);
}

input::placeholder {
  color: var(--color-text-muted);
}

input:disabled {
  color: var(--color-text-muted);
  cursor: not-allowed;
  background: var(--color-bg-subtle);
}

@media (pointer: coarse) {
  .base-input input {
    min-height: 2.625rem;
    font-size: var(--text-md);
  }
}
</style>
