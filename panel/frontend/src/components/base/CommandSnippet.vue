<template>
  <div
    class="cmd-snippet"
    :class="{
      'cmd-snippet--compact': compact,
      'cmd-snippet--wrap': wrap,
    }"
    data-testid="command-snippet"
  >
    <div v-if="label" class="cmd-snippet__header">
      <span class="cmd-snippet__label">{{ label }}</span>
    </div>
    <div class="cmd-snippet__row">
      <span v-if="prompt" class="cmd-snippet__prompt" aria-hidden="true">{{ prompt }}</span>
      <code class="cmd-snippet__code" :title="command">{{ command }}</code>
      <button
        type="button"
        class="cmd-snippet__copy"
        :class="{ 'cmd-snippet__copy--copied': state === 'copied' }"
        :aria-label="buttonLabel"
        :title="buttonLabel"
        :disabled="!copyable"
        :data-state="state"
        data-testid="command-snippet-copy"
        @click="handleCopy"
      >
        <span :class="state === 'copied' ? 'i-ph-check-bold' : 'i-ph-copy'" aria-hidden="true"></span>
        <span v-if="!compact" class="cmd-snippet__copy-text">
          {{ state === 'copied' ? t('ui.copy.copied') : t('ui.copy.copy') }}
        </span>
      </button>
    </div>
    <span class="visually-hidden" aria-live="polite">{{ announcement }}</span>
  </div>
</template>

<script setup>
import { computed, onBeforeUnmount, ref } from 'vue'
import { copyText, isCopyableText } from '../../utils/clipboard.js'
import { useI18n } from '../../i18n'

const props = defineProps({
  command: { type: String, required: true },
  label: { type: String, default: '' },
  prompt: { type: String, default: '$' },
  compact: { type: Boolean, default: false },
  wrap: { type: Boolean, default: false },
})

const emit = defineEmits(['copied', 'error'])
const { t } = useI18n()

const state = ref('idle')
let resetTimer = null

const text = computed(() => String(props.command || ''))
const copyable = computed(() => isCopyableText(text.value))
const buttonLabel = computed(() => {
  if (state.value === 'copied') return t('ui.copy.copied')
  return props.label ? t('ui.copy.copyNamed', { name: props.label }) : t('ui.copy.copy')
})
const announcement = computed(() => {
  if (state.value === 'copied') return t('ui.copy.copied')
  if (state.value === 'error') return t('ui.copy.failed')
  return ''
})

async function handleCopy() {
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
  resetTimer = setTimeout(() => { state.value = 'idle' }, 1800)
}

onBeforeUnmount(() => clearTimeout(resetTimer))
</script>

<style scoped>
.cmd-snippet {
  display: flex;
  flex-direction: column;
  min-width: 0;
  max-width: 100%;
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  background: var(--color-bg-sunken);
  overflow: hidden;
  box-sizing: border-box;
}

.cmd-snippet__header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: var(--space-1-5) var(--space-3);
  border-bottom: 1px solid var(--color-border-subtle);
  background: color-mix(in srgb, var(--color-bg-surface) 60%, var(--color-bg-sunken));
}

.cmd-snippet__label {
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  color: var(--color-text-tertiary);
}

.cmd-snippet__row {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  min-width: 0;
  padding: var(--space-2) var(--space-2) var(--space-2) var(--space-3);
}

.cmd-snippet--compact .cmd-snippet__row {
  padding: var(--space-1) var(--space-1-5) var(--space-1) var(--space-2-5);
}

.cmd-snippet__prompt {
  color: var(--color-primary);
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  user-select: none;
  flex-shrink: 0;
}

.cmd-snippet__code {
  flex: 1 1 auto;
  min-width: 0;
  overflow-x: auto;
  white-space: nowrap;
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  line-height: 1.5;
  color: var(--color-text-primary);
  scrollbar-width: thin;
  user-select: all;
}

.cmd-snippet--wrap .cmd-snippet__row {
  align-items: flex-start;
}

.cmd-snippet--wrap .cmd-snippet__prompt {
  line-height: 1.5;
  padding-top: 0.25rem;
}

.cmd-snippet--wrap .cmd-snippet__code {
  white-space: pre-wrap;
  word-break: break-all;
  overflow-x: visible;
  padding: 0.25rem 0;
}

.cmd-snippet__copy {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: var(--space-1);
  min-height: 1.75rem;
  padding: 0 var(--space-2);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-sm);
  background: var(--color-bg-surface);
  color: var(--color-text-secondary);
  font-family: var(--font-sans);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  cursor: pointer;
  flex-shrink: 0;
  transition:
    background-color var(--duration-fast) var(--ease-default),
    border-color var(--duration-fast) var(--ease-default),
    color var(--duration-fast) var(--ease-default);
}

.cmd-snippet--compact .cmd-snippet__copy {
  width: 1.75rem;
  padding: 0;
}

.cmd-snippet__copy:hover:not(:disabled) {
  background: var(--color-bg-hover);
  border-color: var(--color-border-strong);
  color: var(--color-text-primary);
}

.cmd-snippet__copy:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.cmd-snippet__copy--copied,
.cmd-snippet__copy--copied:hover:not(:disabled) {
  border-color: var(--color-success-border);
  background: var(--color-success-soft);
  color: var(--color-success-text);
}

.cmd-snippet__copy:disabled {
  opacity: 0.45;
  cursor: not-allowed;
}
</style>
