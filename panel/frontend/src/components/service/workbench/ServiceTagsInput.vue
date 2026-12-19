<template>
  <div
    class="svc-tags"
    :class="{ 'svc-tags--focused': focused, 'svc-tags--disabled': disabled }"
    data-testid="service-tags-input"
    @click="focusInput"
  >
    <span
      v-for="(tag, index) in chips"
      :key="`${tag}-${index}`"
      class="svc-tags__chip"
      data-testid="service-tag-chip"
    >
      <span class="svc-tags__chip-text">#{{ tag }}</span>
      <button
        v-if="!disabled"
        type="button"
        class="svc-tags__chip-remove"
        :aria-label="t('serviceFields.policyLogging.tagsRemoveAria', { tag })"
        data-testid="service-tag-remove"
        @click.stop="removeTag(index)"
      >
        ×
      </button>
    </span>

    <input
      :id="id || undefined"
      ref="inputRef"
      :value="inputText"
      type="text"
      class="svc-tags__input"
      :disabled="disabled"
      :placeholder="chips.length ? '' : resolvedPlaceholder"
      :aria-label="ariaLabel || t('serviceFields.policyLogging.tagsLabel')"
      autocomplete="off"
      @focus="focused = true"
      @blur="handleBlur"
      @input="handleInput"
      @keydown="handleKeydown"
    >
  </div>
</template>

<script setup>
import { computed, ref, watch } from 'vue'
import { useI18n } from '../../../i18n'

const props = defineProps({
  modelValue: { type: String, default: '' },
  placeholder: { type: String, default: '' },
  ariaLabel: { type: String, default: '' },
  disabled: { type: Boolean, default: false },
  id: { type: String, default: '' }
})

const emit = defineEmits(['update:modelValue'])

const { t } = useI18n()

const inputRef = ref(null)
const focused = ref(false)
const chips = ref([])
const inputText = ref('')
let lastEmitted = null

const resolvedPlaceholder = computed(() => (
  props.placeholder || t('serviceFields.policyLogging.tagsInputPlaceholder')
))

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

function serialize(chipList, pending = '') {
  const combined = [...chipList]
  const cleanPending = String(pending || '').trim()
  if (cleanPending && !combined.includes(cleanPending)) {
    combined.push(cleanPending)
  }
  return combined.join(', ')
}

function emitValue(chipList, pending = '') {
  const next = serialize(chipList, pending)
  lastEmitted = next
  emit('update:modelValue', next)
}

watch(
  () => props.modelValue,
  (val) => {
    const normalized = String(val ?? '')
    if (lastEmitted !== null && normalized === lastEmitted) {
      return
    }
    chips.value = parseTokens(normalized)
    inputText.value = ''
    lastEmitted = chips.value.join(', ')
  },
  { immediate: true }
)

function addTokens(tokens) {
  let changed = false
  const next = [...chips.value]
  for (const token of tokens) {
    const clean = String(token || '').trim()
    if (!clean || next.includes(clean)) continue
    next.push(clean)
    changed = true
  }
  if (changed) {
    chips.value = next
  }
  return next
}

function commitInput() {
  const raw = inputText.value
  if (!raw.trim()) {
    inputText.value = ''
    return
  }
  const next = addTokens(parseTokens(raw))
  inputText.value = ''
  emitValue(next, '')
}

function handleInput(event) {
  const raw = String(event?.target?.value ?? '')
  if (/[,，\r\n]/.test(raw)) {
    const endsWithSep = /[,，\r\n]\s*$/.test(raw)
    const parts = raw.split(/[,，\r\n]+/)
    if (endsWithSep) {
      const next = addTokens(parts)
      inputText.value = ''
      emitValue(next, '')
    } else {
      const next = addTokens(parts)
      inputText.value = ''
      emitValue(next, '')
    }
    return
  }
  inputText.value = raw
  emitValue(chips.value, raw)
}

function handleKeydown(event) {
  if (props.disabled) return
  if (event.key === 'Enter' || event.key === ',' || event.key === '，') {
    if (inputText.value.trim()) {
      event.preventDefault()
      commitInput()
    } else if (event.key === ',' || event.key === '，') {
      event.preventDefault()
    }
    return
  }
  if (event.key === 'Backspace' && !inputText.value && chips.value.length > 0) {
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
  emitValue(next, inputText.value)
}

function focusInput() {
  if (!props.disabled) inputRef.value?.focus?.()
}
</script>

<style scoped>
.svc-tags {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1-5);
  min-height: var(--control-height-md);
  padding: var(--space-1-5) var(--space-2-5);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-control);
  background: var(--color-bg-surface);
  cursor: text;
  transition: border-color var(--duration-fast) var(--ease-default), box-shadow var(--duration-fast) var(--ease-default);
  box-sizing: border-box;
  min-width: 0;
}

.svc-tags--focused {
  border-color: var(--color-border-focus);
  box-shadow: var(--shadow-focus);
}

.svc-tags--disabled {
  opacity: 0.65;
  cursor: not-allowed;
  background: var(--color-bg-subtle);
}

.svc-tags__chip {
  display: inline-flex;
  align-items: center;
  gap: 0.25rem;
  max-width: 100%;
  padding: 2px var(--space-2);
  border-radius: var(--radius-full);
  background: var(--color-primary-50);
  color: var(--color-primary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  line-height: 1.4;
}

.svc-tags__chip-text {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.svc-tags__chip-remove {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 1rem;
  height: 1rem;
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

.svc-tags__chip-remove:hover {
  opacity: 1;
  background: color-mix(in srgb, var(--color-primary) 16%, transparent);
}

.svc-tags__input {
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

.svc-tags__input::placeholder {
  color: var(--color-text-muted);
}
</style>
