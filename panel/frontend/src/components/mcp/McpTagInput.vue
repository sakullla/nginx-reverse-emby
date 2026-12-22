<template>
  <div class="mcp-tags">
    <div v-if="tags.length" class="mcp-tags__list">
      <span
        v-for="tag in tags"
        :key="tag"
        class="mcp-tags__chip"
        :class="{ 'mcp-tags__chip--invalid': isTagInvalid(tag) }"
      >
        <code class="mcp-tags__chip-text">{{ tag }}</code>
        <button
          type="button"
          class="mcp-tags__chip-remove"
          :disabled="disabled"
          :aria-label="t('mcpCenter.grant.tagRemoveAria', { value: tag })"
          @click="removeTag(tag)"
        >
          ×
        </button>
      </span>
    </div>

    <div class="mcp-tags__input-row">
      <BaseInput
        v-model="pending"
        class="mcp-tags__input"
        size="sm"
        mono
        :placeholder="placeholder"
        :disabled="disabled || (restrictOnly && !remainingAllowed.length)"
        :invalid="hasInvalid"
        :data-testid="dataTestid || undefined"
        @update:model-value="handleInput"
        @keydown="handleKeydown"
        @blur="commitPending"
      />
      <BaseButton
        v-if="!restrictOnly"
        size="sm"
        variant="secondary"
        :disabled="disabled || !pending.trim()"
        @click="commitPending"
      >
        {{ t('mcpCenter.grant.tagAddBtn') }}
      </BaseButton>
    </div>

    <p v-if="invalidTags.length && invalidHint" class="mcp-tags__error" role="alert">
      {{ t('mcpCenter.grant.invalidTagPrefix') }}{{ invalidTags.join(', ') }} · {{ invalidHint }}
    </p>
  </div>
</template>

<script setup>
import { computed, ref, watch } from 'vue'
import { BaseButton, BaseInput } from '../base'
import { useI18n } from '../../i18n'
import { splitList } from '../settings/mcpModel'

const props = defineProps({
  modelValue: { type: String, default: '' },
  placeholder: { type: String, default: '' },
  validator: { type: Function, default: null },
  invalidHint: { type: String, default: '' },
  disabled: { type: Boolean, default: false },
  restrictTo: { type: Array, default: null },
  dataTestid: { type: String, default: '' }
})

const emit = defineEmits(['update:modelValue'])
const { t } = useI18n()

const tags = ref(splitList(props.modelValue))
const pending = ref('')
let lastEmitted = tags.value.join(', ')

const restrictOnly = computed(() => Array.isArray(props.restrictTo))
const allowedSet = computed(() => (restrictOnly.value ? new Set(props.restrictTo) : null))
const remainingAllowed = computed(() => {
  if (!restrictOnly.value) return []
  const current = new Set(tags.value)
  return props.restrictTo.filter((item) => !current.has(item))
})

watch(
  () => props.modelValue,
  (nextValue) => {
    const normalized = splitList(nextValue).join(', ')
    if (normalized === lastEmitted) return
    tags.value = splitList(nextValue)
    pending.value = ''
    lastEmitted = normalized
  }
)

function emitMerged(nextTags, nextPending = pending.value) {
  const merged = [...new Set([...nextTags, ...splitList(nextPending)])]
  lastEmitted = merged.join(', ')
  emit('update:modelValue', lastEmitted)
}

function handleInput(val) {
  pending.value = val
  if (/[,，\n]/.test(val)) {
    commitPending()
    return
  }
  emitMerged(tags.value, val)
}

function commitPending() {
  const incoming = splitList(pending.value)
  if (!incoming.length) return
  const filtered = restrictOnly.value
    ? incoming.filter((item) => allowedSet.value.has(item))
    : incoming
  const merged = [...new Set([...tags.value, ...filtered])]
  tags.value = merged
  pending.value = ''
  emitMerged(merged, '')
}

function handleKeydown(event) {
  if (event.key === 'Enter' || event.key === ',') {
    event.preventDefault()
    commitPending()
  } else if (event.key === 'Backspace' && !pending.value && tags.value.length) {
    removeTag(tags.value[tags.value.length - 1])
  }
}

function removeTag(target) {
  if (props.disabled) return
  tags.value = tags.value.filter((item) => item !== target)
  emitMerged(tags.value, pending.value)
}

function isTagInvalid(tag) {
  if (typeof props.validator !== 'function') return false
  return !props.validator(tag)
}

const invalidTags = computed(() => {
  if (typeof props.validator !== 'function') return []
  const all = [...new Set([...tags.value, ...splitList(pending.value)])]
  return all.filter((item) => !props.validator(item))
})

const hasInvalid = computed(() => invalidTags.value.length > 0)
</script>

<style scoped>
.mcp-tags {
  display: grid;
  gap: var(--space-2);
  min-width: 0;
}

.mcp-tags__list {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-1-5);
  min-width: 0;
}

.mcp-tags__chip {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  max-width: 100%;
  padding: 2px var(--space-1-5) 2px var(--space-2);
  border-radius: var(--radius-full);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-subtle);
  color: var(--color-text-primary);
  font-size: var(--text-xs);
}

.mcp-tags__chip--invalid {
  border-color: var(--color-danger-border);
  background: var(--color-danger-soft);
  color: var(--color-danger-text);
}

.mcp-tags__chip-text {
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  overflow-wrap: anywhere;
}

.mcp-tags__chip-remove {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 1.125rem;
  height: 1.125rem;
  border: 0;
  border-radius: var(--radius-full);
  background: transparent;
  color: inherit;
  cursor: pointer;
  font-size: var(--text-sm);
  line-height: 1;
}

.mcp-tags__chip-remove:hover:not(:disabled) {
  background: var(--color-bg-hover);
}

.mcp-tags__input-row {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  min-width: 0;
}

.mcp-tags__input {
  flex: 1 1 auto;
  min-width: 0;
}

.mcp-tags__error {
  margin: 0;
  font-size: var(--text-xs);
  color: var(--color-danger-text);
  line-height: 1.45;
}
</style>
