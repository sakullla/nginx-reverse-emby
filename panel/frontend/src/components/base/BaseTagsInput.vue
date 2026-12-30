<template>
  <div
    class="base-tags"
    :class="{ 'base-tags--focused': focused, 'base-tags--disabled': disabled }"
    data-testid="tags-input"
    @click="focusInput"
  >
    <span
      v-for="(tag, index) in chips"
      :key="`${tag}-${index}`"
      class="base-tags__chip"
      data-testid="tag-chip"
    >
      <span class="base-tags__chip-text" :title="tag">#{{ tag }}</span>
      <button
        v-if="!disabled"
        type="button"
        class="base-tags__chip-remove"
        :aria-label="t('common.removeTag', { tag })"
        data-testid="tag-remove"
        @click.stop="removeTag(index); focusInput()"
      >
        ×
      </button>
    </span>

    <input
      :id="id || undefined"
      :data-testid="inputTestId || undefined"
      ref="inputRef"
      :value="inputText"
      type="text"
      class="base-tags__input"
      :disabled="disabled"
      :placeholder="chips.length || disabled ? '' : placeholder || t('common.tagsPlaceholder')"
      :aria-label="ariaLabel || t('common.tagsLabel')"
      autocomplete="off"
      @focus="focused = true"
      @blur="handleBlur"
      @input="handleInput"
      @paste="handlePaste"
      @compositionend="handleInput"
      @keydown="handleKeydown"
    >
  </div>
</template>

<script setup>
import { ref, watch } from 'vue'
import { useI18n } from '../../i18n'

const props = defineProps({
  modelValue: { type: [Array, String], default: () => [] },
  placeholder: { type: String, default: '' },
  ariaLabel: { type: String, default: '' },
  inputTestId: { type: String, default: '' },
  disabled: { type: Boolean, default: false },
  id: { type: String, default: '' }
})

const emit = defineEmits(['update:modelValue'])

const { t } = useI18n()

const inputRef = ref(null)
const focused = ref(false)
const chips = ref([])
const inputText = ref('')
let lastEmitted

function parseTokens(raw) {
  const result = []
  const seen = new Set()
  for (const part of String(raw || '').split(/[,，\r\n]+/)) {
    const clean = part.trim()
    if (!clean || seen.has(clean)) continue
    seen.add(clean)
    result.push(clean)
  }
  return result
}

function emitValue() {
  // Include uncommitted text so save and unsaved-change guards see the same tags.
  const next = [...chips.value]
  const pending = inputText.value.trim()
  if (pending && !next.includes(pending)) next.push(pending)
  const value = Array.isArray(props.modelValue) ? next : next.join(', ')
  lastEmitted = JSON.stringify(value)
  emit('update:modelValue', value)
}

watch(
  () => props.modelValue,
  (value) => {
    if (JSON.stringify(value) === lastEmitted) return
    chips.value = Array.isArray(value) ? [...value] : parseTokens(value)
    inputText.value = ''
    lastEmitted = undefined
  },
  { immediate: true }
)

function commitInput() {
  if (!inputText.value) return
  chips.value = [...new Set([...chips.value, ...parseTokens(inputText.value)])]
  inputText.value = ''
  emitValue()
}

function handleInput(event) {
  if (props.disabled) return
  inputText.value = event.target.value
  if (event.isComposing) return
  if (/[,，\r\n]/.test(inputText.value)) {
    commitInput()
    return
  }
  emitValue()
}

// A one-line input strips line breaks before the input event. Keep pasted
// lists separate and respect any text already selected in the field.
function handlePaste(event) {
  if (props.disabled || event.isComposing) return
  const text = event.clipboardData?.getData('text/plain')
  if (!text || !/[\r\n]/.test(text)) return
  const { value, selectionStart, selectionEnd } = event.target
  event.preventDefault()
  inputText.value = value.slice(0, selectionStart) + text + value.slice(selectionEnd)
  commitInput()
}

function handleKeydown(event) {
  if (props.disabled || event.isComposing || event.keyCode === 229) return
  if (event.key === 'Enter' || event.key === ',' || event.key === '，') {
    event.preventDefault()
    commitInput()
    return
  }
  if (event.key === 'Backspace' && !inputText.value && chips.value.length > 0) {
    event.preventDefault()
    removeTag(chips.value.length - 1)
  }
}

function handleBlur() {
  focused.value = false
  commitInput()
}

function removeTag(index) {
  if (props.disabled) return
  const next = chips.value.filter((_, idx) => idx !== index)
  chips.value = next
  emitValue()
}

function focusInput() {
  if (!props.disabled) inputRef.value?.focus?.()
}
</script>

<style scoped>
.base-tags {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1-5);
  min-height: var(--control-height-md);
  padding: var(--space-1) var(--space-2-5);
  border: 1px solid var(--color-border-control);
  border-radius: var(--radius-control);
  background: var(--color-bg-surface);
  box-shadow: var(--shadow-xs);
  cursor: text;
  transition: border-color var(--duration-fast) var(--ease-default), box-shadow var(--duration-fast) var(--ease-default);
  box-sizing: border-box;
  min-width: 0;
}

.base-tags--focused,
.base-tags:focus-within {
  border-color: var(--color-border-focus);
  box-shadow: var(--shadow-focus);
}

.base-tags--disabled {
  opacity: 0.65;
  cursor: not-allowed;
  background: var(--color-bg-subtle);
}

.base-tags__chip {
  display: inline-flex;
  align-items: center;
  gap: 0.25rem;
  max-width: 100%;
  padding: 1px 2px 1px var(--space-2);
  border-radius: var(--radius-sm);
  background: var(--color-bg-hover);
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  line-height: 1.4;
}

.base-tags__chip-text {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.base-tags__chip-remove {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex: 0 0 1.375rem;
  width: 1.375rem;
  height: 1.375rem;
  padding: 0;
  border: 0;
  border-radius: var(--radius-full);
  background: transparent;
  color: inherit;
  font-size: 0.875rem;
  line-height: 1;
  cursor: pointer;
  opacity: 0.75;
}

.base-tags__chip-remove:focus-visible {
  outline: 2px solid var(--color-focus-ring);
}

.base-tags__chip-remove:hover {
  opacity: 1;
  background: color-mix(in srgb, var(--color-primary) 16%, transparent);
}

.base-tags__input {
  flex: 1 1 7.5rem;
  min-width: 5rem;
  padding: 2px 0;
  border: 0;
  outline: none;
  background: transparent;
  color: var(--color-text-primary);
  font: inherit;
  font-size: var(--text-sm);
  line-height: 1.4;
}

.base-tags__input::placeholder {
  color: var(--color-text-muted);
}

@media (pointer: coarse) {
  .base-tags__chip-remove { flex-basis: 1.875rem; width: 1.875rem; height: 1.875rem; }
  .base-tags__input { font-size: 1rem; }
}
</style>
