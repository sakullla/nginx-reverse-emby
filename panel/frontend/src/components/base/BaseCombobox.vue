<template>
  <div ref="rootRef" class="base-combobox" :class="{ 'base-combobox--invalid': invalid, 'base-combobox--disabled': disabled }">
    <input
      :id="inputId"
      ref="inputRef"
      class="base-combobox__input"
      :class="{ 'base-combobox__input--mono': mono }"
      type="text"
      role="combobox"
      autocomplete="off"
      aria-autocomplete="list"
      :aria-expanded="open ? 'true' : 'false'"
      :aria-controls="listId"
      :aria-activedescendant="open && activeOption ? optionId(activeIndex) : undefined"
      :aria-invalid="invalid ? 'true' : undefined"
      :aria-label="ariaLabel || undefined"
      :aria-describedby="ariaDescribedby || undefined"
      :placeholder="placeholder"
      :disabled="disabled"
      :value="query"
      @input="onInput"
      @keydown="onKeydown"
      @focus="onFocus"
      @blur="onBlur"
      @click="openList"
    />
    <button
      v-if="clearable && hasValue && !disabled"
      type="button"
      class="base-combobox__clear"
      :aria-label="t('ui.combobox.clear')"
      tabindex="-1"
      @mousedown.prevent
      @click="clear"
    >
      <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" aria-hidden="true"><path d="M18 6 6 18M6 6l12 12" /></svg>
    </button>
    <svg class="base-combobox__chevron" width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="m6 9 6 6 6-6" /></svg>
    <Teleport to="body">
      <div v-show="open" class="base-combobox__popup" :style="popupStyle" @mousedown.prevent>
        <ul :id="listId" class="base-combobox__list" role="listbox" :aria-label="ariaLabel || undefined">
          <li
            v-for="(option, index) in filtered"
            :id="optionId(index)"
            :key="option.value"
            role="option"
            class="base-combobox__option"
            :class="{
              'base-combobox__option--active': index === activeIndex,
              'base-combobox__option--selected': option.value === modelValue,
            }"
            :aria-selected="option.value === modelValue ? 'true' : 'false'"
            :aria-disabled="option.disabled ? 'true' : undefined"
            :data-value="option.value"
            @mouseenter="activeIndex = index"
            @click="select(option)"
          >
            <span class="base-combobox__option-label">{{ option.label }}</span>
            <span v-if="option.description" class="base-combobox__option-description">{{ option.description }}</span>
          </li>
        </ul>
        <p v-if="!filtered.length" class="base-combobox__empty">{{ emptyText || t('ui.combobox.empty') }}</p>
      </div>
    </Teleport>
  </div>
</template>

<script setup>
import { computed, nextTick, onBeforeUnmount, ref, useId, watch } from 'vue'
import { useAnchorTracking } from '../../composables/useAnchorTracking'
import { useI18n } from '../../i18n'

const props = defineProps({
  modelValue: { type: [String, Number], default: '' },
  options: {
    type: Array,
    default: () => [],
    validator: (list) => Array.isArray(list) && list.every((item) => item && item.value !== undefined && typeof item.label === 'string'),
  },
  placeholder: { type: String, default: '' },
  // Free text: every keystroke updates the model and options act as suggestions.
  allowCustom: { type: Boolean, default: false },
  clearable: { type: Boolean, default: false },
  disabled: { type: Boolean, default: false },
  invalid: { type: Boolean, default: false },
  mono: { type: Boolean, default: false },
  emptyText: { type: String, default: '' },
  ariaLabel: { type: String, default: '' },
  ariaDescribedby: { type: String, default: '' },
  id: { type: String, default: '' },
})

const emit = defineEmits(['update:modelValue', 'select', 'search'])
const { t } = useI18n()

const uid = useId()
const inputId = props.id || `base-combobox-${uid}`
const listId = `${inputId}-listbox`
const rootRef = ref(null)
const inputRef = ref(null)
const open = ref(false)
const activeIndex = ref(-1)
const popupStyle = ref({})
const query = ref('')
const filtering = ref(false)

const selectedOption = computed(() => props.options.find((option) => option.value === props.modelValue) || null)
const hasValue = computed(() => props.modelValue !== '' && props.modelValue !== null && props.modelValue !== undefined)

function labelForValue() {
  if (selectedOption.value) return selectedOption.value.label
  return props.allowCustom && hasValue.value ? String(props.modelValue) : ''
}

query.value = labelForValue()
watch(() => [props.modelValue, props.options], () => {
  if (!filtering.value || !open.value) query.value = labelForValue()
})

const filtered = computed(() => {
  const needle = filtering.value ? query.value.trim().toLowerCase() : ''
  if (!needle) return props.options
  return props.options.filter((option) => [option.label, option.value, option.description]
    .some((part) => part !== undefined && part !== null && String(part).toLowerCase().includes(needle)))
})

const activeOption = computed(() => filtered.value[activeIndex.value] || null)

function optionId(index) {
  return `${listId}-option-${index}`
}

function position() {
  const el = rootRef.value
  if (!el || typeof el.getBoundingClientRect !== 'function') return
  const rect = el.getBoundingClientRect()
  const below = window.innerHeight - rect.bottom
  const style = {
    position: 'fixed',
    left: `${Math.round(rect.left)}px`,
    width: `${Math.round(rect.width)}px`,
    zIndex: 'var(--z-popover)',
  }
  if (below < 220 && rect.top > below) style.bottom = `${Math.round(window.innerHeight - rect.top + 4)}px`
  else style.top = `${Math.round(rect.bottom + 4)}px`
  popupStyle.value = style
}

function firstEnabledIndex(from = 0, step = 1) {
  const list = filtered.value
  if (!list.length) return -1
  for (let i = 0; i < list.length; i += 1) {
    const index = (((from + i * step) % list.length) + list.length) % list.length
    if (!list[index].disabled) return index
  }
  return -1
}

function openList() {
  if (props.disabled || open.value) return
  position()
  open.value = true
  const selectedIndex = filtered.value.findIndex((option) => option.value === props.modelValue)
  activeIndex.value = selectedIndex >= 0 ? selectedIndex : firstEnabledIndex(0)
}

function closeList() {
  open.value = false
  activeIndex.value = -1
  filtering.value = false
}

function onInput(event) {
  query.value = event.target.value
  filtering.value = true
  emit('search', query.value)
  if (props.allowCustom) emit('update:modelValue', query.value)
  if (!open.value) {
    position()
    open.value = true
  }
  activeIndex.value = firstEnabledIndex(0)
}

function select(option) {
  if (!option || option.disabled) return
  emit('update:modelValue', option.value)
  emit('select', option)
  query.value = option.label
  closeList()
  nextTick(() => inputRef.value?.focus())
}

function clear() {
  emit('update:modelValue', '')
  query.value = ''
  filtering.value = false
  inputRef.value?.focus()
}

function moveActive(step) {
  if (!open.value) {
    openList()
    return
  }
  activeIndex.value = firstEnabledIndex(activeIndex.value + step, step)
}

function onKeydown(event) {
  if (event.key === 'ArrowDown') {
    event.preventDefault()
    moveActive(1)
  } else if (event.key === 'ArrowUp') {
    event.preventDefault()
    moveActive(-1)
  } else if (event.key === 'Enter') {
    if (open.value && activeOption.value) {
      event.preventDefault()
      select(activeOption.value)
    }
  } else if (event.key === 'Escape') {
    if (open.value) {
      event.preventDefault()
      event.stopPropagation()
      closeList()
      if (!props.allowCustom) query.value = labelForValue()
    }
  } else if (event.key === 'Tab') {
    closeList()
  }
}

function onFocus() {
  filtering.value = false
}

function onBlur() {
  closeList()
  if (!props.allowCustom) query.value = labelForValue()
}

function onViewportChange() {
  if (open.value) position()
}

useAnchorTracking(open, () => rootRef.value, position)

watch(open, (value) => {
  if (typeof window === 'undefined') return
  if (value) {
    window.addEventListener('resize', onViewportChange)
    window.addEventListener('scroll', onViewportChange, true)
  } else {
    window.removeEventListener('resize', onViewportChange)
    window.removeEventListener('scroll', onViewportChange, true)
  }
})

onBeforeUnmount(() => {
  window.removeEventListener('resize', onViewportChange)
  window.removeEventListener('scroll', onViewportChange, true)
})

defineExpose({ focus: () => inputRef.value?.focus() })
</script>

<style scoped>
.base-combobox {
  position: relative;
  display: flex;
  align-items: center;
  width: 100%;
}

.base-combobox__input {
  width: 100%;
  min-height: var(--control-height-md);
  padding: var(--space-2) 3.25rem var(--space-2) var(--space-3);
  border: 1px solid var(--color-border-control);
  border-radius: var(--radius-control);
  background: var(--color-bg-surface);
  box-shadow: var(--shadow-xs);
  color: var(--color-text-primary);
  font: inherit;
  font-size: var(--text-sm);
  outline: none;
  box-sizing: border-box;
  transition: border-color var(--duration-fast) var(--ease-default), box-shadow var(--duration-fast) var(--ease-default);
}

.base-combobox__input--mono {
  font-family: var(--font-mono);
  font-variant-numeric: tabular-nums;
  font-size: var(--text-xs);
}

.base-combobox__input:focus {
  border-color: var(--color-border-focus);
  box-shadow: var(--shadow-focus);
}

.base-combobox--invalid .base-combobox__input {
  border-color: var(--color-danger);
}

.base-combobox--invalid .base-combobox__input:focus {
  box-shadow: var(--shadow-focus-danger);
}

.base-combobox__input:disabled {
  opacity: 0.5;
  cursor: not-allowed;
  background: var(--color-bg-subtle);
}

.base-combobox__chevron {
  position: absolute;
  right: var(--space-3);
  color: var(--color-text-tertiary);
  pointer-events: none;
}

.base-combobox__clear {
  position: absolute;
  right: 1.875rem;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 20px;
  height: 20px;
  border: 0;
  border-radius: var(--radius-full);
  background: var(--color-bg-active);
  color: var(--color-text-secondary);
  cursor: pointer;
}

.base-combobox__popup {
  max-height: 16rem;
  overflow-y: auto;
  padding: var(--space-1);
  border: 0;
  border-radius: var(--radius-lg);
  background: var(--color-bg-surface-raised);
  box-shadow: var(--shadow-popover);
  box-sizing: border-box;
}

.base-combobox__list {
  margin: 0;
  padding: 0;
  list-style: none;
}

.base-combobox__option {
  display: grid;
  gap: 1px;
  padding: var(--space-1-5) var(--space-2-5);
  border-radius: var(--radius-sm);
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  cursor: pointer;
}

.base-combobox__option--active {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}

.base-combobox__option--selected .base-combobox__option-label {
  color: var(--color-primary);
  font-weight: var(--font-medium);
}

.base-combobox__option[aria-disabled='true'] {
  opacity: 0.45;
  cursor: not-allowed;
}

.base-combobox__option-description {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
}

.base-combobox__empty {
  margin: 0;
  padding: var(--space-2) var(--space-2-5);
  color: var(--color-text-tertiary);
  font-size: var(--text-sm);
}
</style>
