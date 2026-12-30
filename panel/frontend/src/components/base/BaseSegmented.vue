<template>
  <div
    class="base-segmented"
    :class="[`base-segmented--${size}`, { 'base-segmented--block': block }]"
    role="radiogroup"
    :aria-label="ariaLabel || undefined"
    @keydown="handleKeydown"
  >
    <button
      v-for="(option, index) in options"
      :key="option.value"
      :ref="(el) => setItemRef(el, index)"
      type="button"
      role="radio"
      class="base-segmented__item"
      :class="{ 'base-segmented__item--active': isActive(option) }"
      :aria-checked="isActive(option) ? 'true' : 'false'"
      :tabindex="option.value === focusableValue ? 0 : -1"
      :disabled="Boolean(option.disabled)"
      :lang="option.locale"
      :data-locale="option.locale"
      :data-value="option.value"
      :data-testid="option.testId"
      :title="option.title || undefined"
      @click="select(option)"
    >
      <span v-if="option.iconClass" class="base-segmented__glyph" :class="option.iconClass" aria-hidden="true"></span>
      <span v-else-if="option.icon" class="base-segmented__icon" aria-hidden="true">{{ option.icon }}</span>
      <span class="base-segmented__label">{{ option.label }}</span>
      <span v-if="option.count !== undefined && option.count !== null" class="base-segmented__count">{{ option.count }}</span>
    </button>
  </div>
</template>

<script setup>
import { computed, onBeforeUpdate, ref } from 'vue'

const props = defineProps({
  modelValue: { type: [String, Number], default: '' },
  options: {
    type: Array,
    required: true,
    validator: (list) => Array.isArray(list) && list.every((item) => item && item.value !== undefined && typeof item.label === 'string'),
  },
  ariaLabel: { type: String, default: '' },
  size: {
    type: String,
    default: 'md',
    validator: (value) => ['sm', 'md'].includes(value),
  },
  block: { type: Boolean, default: false },
})

const emit = defineEmits(['update:modelValue', 'change'])

const itemRefs = ref([])
onBeforeUpdate(() => { itemRefs.value = [] })
function setItemRef(el, index) {
  if (el) itemRefs.value[index] = el
}

function isActive(option) {
  return option.value === props.modelValue
}

const focusableValue = computed(() => {
  const active = props.options.find((option) => isActive(option) && !option.disabled)
  if (active) return active.value
  return props.options.find((option) => !option.disabled)?.value
})

function select(option) {
  if (!option || option.disabled) return
  if (option.value !== props.modelValue) {
    emit('update:modelValue', option.value)
    emit('change', option.value)
  }
}

// Radio-group semantics: arrow keys move focus and selection together.
function handleKeydown(event) {
  const keys = ['ArrowRight', 'ArrowDown', 'ArrowLeft', 'ArrowUp', 'Home', 'End']
  if (!keys.includes(event.key)) return
  const enabled = props.options
    .map((option, index) => ({ option, index }))
    .filter(({ option }) => !option.disabled)
  if (!enabled.length) return
  event.preventDefault()
  const current = enabled.findIndex(({ option }) => option.value === focusableValue.value)
  let next = current
  if (event.key === 'Home') next = 0
  else if (event.key === 'End') next = enabled.length - 1
  else if (event.key === 'ArrowRight' || event.key === 'ArrowDown') next = (current + 1) % enabled.length
  else next = (current - 1 + enabled.length) % enabled.length
  const target = enabled[next]
  select(target.option)
  itemRefs.value[target.index]?.focus()
}
</script>

<style scoped>
.base-segmented {
  display: inline-flex;
  align-items: stretch;
  gap: 3px;
  padding: 3px;
  border: 1px solid transparent;
  border-radius: var(--radius-control);
  background: var(--color-segment-bg, var(--color-bg-sunken));
  max-width: 100%;
  min-width: 0;
  box-sizing: border-box;
  overflow-x: auto;
  scrollbar-width: none;
}

.base-segmented--block {
  display: flex;
  width: 100%;
}

.base-segmented--block .base-segmented__item {
  flex: 1;
}

.base-segmented__item {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: var(--space-1-5);
  min-height: calc(var(--control-height-md) - 8px);
  padding: 0 var(--space-3);
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--color-text-secondary);
  font: inherit;
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  white-space: nowrap;
  cursor: pointer;
  transition: background var(--duration-fast) var(--ease-default), color var(--duration-fast) var(--ease-default), box-shadow var(--duration-fast) var(--ease-default);
}

.base-segmented--sm .base-segmented__item {
  min-height: calc(var(--control-height-sm) - 8px);
  padding: 0 var(--space-2-5);
  font-size: var(--text-xs);
}

.base-segmented__item:hover:not(:disabled) {
  color: var(--color-text-primary);
}

.base-segmented__item--active {
  background: var(--color-segment-active-bg, var(--color-bg-surface));
  color: var(--color-primary);
  font-weight: var(--font-semibold);
  box-shadow: var(--shadow-sm), 0 0 0 1px var(--color-segment-active-border);
}

.base-segmented__item:focus-visible {
  outline: 2px solid var(--color-focus-ring);
  outline-offset: 0;
}

.base-segmented__item:disabled {
  opacity: 0.45;
  cursor: not-allowed;
}

.base-segmented__glyph { flex-shrink: 0; font-size: 1.0625rem; }

.base-segmented__count {
  color: var(--color-text-muted);
  font-size: var(--text-2xs);
  font-weight: var(--font-medium);
  font-variant-numeric: tabular-nums;
  line-height: 1;
}

.base-segmented__item--active .base-segmented__count {
  color: var(--color-primary);
}

@media (pointer: coarse) {
  .base-segmented__item {
    min-height: 2.125rem;
  }

  .base-segmented--sm .base-segmented__item {
    min-height: 1.875rem;
  }
}
</style>
