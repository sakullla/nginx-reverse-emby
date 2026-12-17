<template>
  <div class="copy-field" :class="{ 'copy-field--inline': inline, 'copy-field--mono': mono }">
    <span class="copy-field__value" :title="displayValue">{{ displayValue }}</span>
    <button
      type="button"
      class="copy-field__button"
      :aria-label="buttonLabel"
      :title="buttonLabel"
      :disabled="!copyable"
      :data-state="state"
      @click="copy"
    >
      <svg v-if="state === 'copied'" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" aria-hidden="true"><path d="m5 12 4.5 4.5L19 7" /></svg>
      <svg v-else width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" aria-hidden="true"><rect x="9" y="9" width="11" height="11" rx="2" /><path d="M5 15V6a2 2 0 0 1 2-2h8" /></svg>
    </button>
    <span class="visually-hidden" aria-live="polite">{{ announcement }}</span>
  </div>
</template>

<script setup>
import { computed, onBeforeUnmount, ref } from 'vue'
import { copyText, isCopyableText } from '../../utils/clipboard.js'
import { useI18n } from '../../i18n'

const props = defineProps({
  value: { type: [String, Number], default: '' },
  label: { type: String, default: '' },
  mono: { type: Boolean, default: true },
  inline: { type: Boolean, default: false },
  placeholder: { type: String, default: '—' },
})

const emit = defineEmits(['copied', 'error'])
const { t } = useI18n()

const state = ref('idle')
let resetTimer = null

const text = computed(() => (props.value === null || props.value === undefined ? '' : String(props.value)))
const copyable = computed(() => isCopyableText(text.value))
const displayValue = computed(() => (copyable.value ? text.value : props.placeholder))
const buttonLabel = computed(() => {
  if (state.value === 'copied') return t('ui.copy.copied')
  return props.label ? t('ui.copy.copyNamed', { name: props.label }) : t('ui.copy.copy')
})
const announcement = computed(() => {
  if (state.value === 'copied') return t('ui.copy.copied')
  if (state.value === 'error') return t('ui.copy.failed')
  return ''
})

async function copy() {
  if (!copyable.value) return
  const result = await copyText(text.value)
  clearTimeout(resetTimer)
  if (result?.ok) {
    state.value = 'copied'
    emit('copied', text.value)
  } else {
    state.value = 'error'
    emit('error', result?.error)
  }
  resetTimer = setTimeout(() => { state.value = 'idle' }, 1600)
}

onBeforeUnmount(() => clearTimeout(resetTimer))
</script>

<style scoped>
.copy-field {
  display: flex;
  align-items: center;
  gap: var(--space-1);
  min-width: 0;
  min-height: var(--control-height-md);
  padding: 0 var(--space-1) 0 var(--space-3);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-md);
  background: var(--color-bg-subtle);
}

.copy-field--inline {
  display: inline-flex;
  min-height: 0;
  padding: 0;
  border: 0;
  background: transparent;
  max-width: 100%;
}

.copy-field__value {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--color-text-primary);
  font-size: var(--text-sm);
}

.copy-field--mono .copy-field__value {
  font-family: var(--font-mono);
  font-size: var(--text-xs);
}

.copy-field__button {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: var(--control-height-icon-sm);
  height: var(--control-height-icon-sm);
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--color-text-tertiary);
  cursor: pointer;
  flex-shrink: 0;
  transition: background var(--duration-fast) var(--ease-default), color var(--duration-fast) var(--ease-default);
}

.copy-field__button:hover:not(:disabled) {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}

.copy-field__button:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.copy-field__button[data-state='copied'] {
  color: var(--color-success);
}

.copy-field__button:disabled {
  opacity: 0.4;
  cursor: not-allowed;
}
</style>
