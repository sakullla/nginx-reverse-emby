<template>
  <div class="copy-field" :class="{ 'copy-field--inline': inline, 'copy-field--mono': mono, 'copy-field--manual': state === 'error' }">
    <textarea
      v-if="state === 'error'"
      ref="manualField"
      class="copy-field__manual"
      readonly
      rows="2"
      :value="text"
      :aria-label="label || t('ui.copy.failed')"
      spellcheck="false"
      @focus="$event.target.select()"
      @keydown.esc.prevent.stop="cancelManual"
      @click.stop
    ></textarea>
    <span
      v-else
      class="copy-field__value"
      :class="{ 'copy-field__value--wrap': wrap }"
      :title="scrollable ? undefined : displayValue"
      :tabindex="scrollable ? 0 : undefined"
    >
      <template v-if="wrap">
        <template v-for="(part, index) in breakableUrl(displayValue)" :key="index"><wbr v-if="index" />{{ part }}</template>
      </template>
      <template v-else>{{ displayValue }}</template>
    </span>
    <button
      ref="copyButton"
      type="button"
      class="copy-field__button"
      :aria-label="buttonLabel"
      :title="buttonLabel"
      :disabled="!copyable"
      :data-state="state"
      @click.stop="copy"
    >
      <svg v-if="state === 'copied'" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" aria-hidden="true"><path d="m5 12 4.5 4.5L19 7" /></svg>
      <svg v-else width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" aria-hidden="true"><rect x="9" y="9" width="11" height="11" rx="2" /><path d="M5 15V6a2 2 0 0 1 2-2h8" /></svg>
      <span v-if="actionLabel">{{ state === 'copied' ? t('ui.copy.copied') : actionLabel }}</span>
    </button>
    <span :class="state === 'error' ? 'copy-field__hint' : 'visually-hidden'" aria-live="polite">{{ announcement }}</span>
  </div>
</template>

<script setup>
import { computed, nextTick, ref } from 'vue'
import { breakableUrl } from '../../utils/breakableUrl.js'
import { useCopyFeedback } from '../../composables/useCopyFeedback'
import { useI18n } from '../../i18n'
import { messageStore } from '../../stores/messages.js'

const props = defineProps({
  value: { type: [String, Number], default: '' },
  label: { type: String, default: '' },
  mono: { type: Boolean, default: true },
  inline: { type: Boolean, default: false },
  wrap: { type: Boolean, default: false },
  scrollable: Boolean,
  actionLabel: { type: String, default: '' },
  placeholder: { type: String, default: '—' },
  toast: { type: Boolean, default: true },
  successMessage: { type: String, default: '' },
})

const emit = defineEmits(['copied', 'error'])
const { t } = useI18n()

const manualField = ref(null)
const copyButton = ref(null)

const text = computed(() => (props.value === null || props.value === undefined ? '' : String(props.value)))
const { copyable, state, copy: copyValue, reset } = useCopyFeedback(text)
const displayValue = computed(() => (copyable.value ? text.value : props.placeholder))
const buttonLabel = computed(() => {
  if (state.value === 'copied') return t('ui.copy.copied')
  return props.actionLabel || (props.label ? t('ui.copy.copyNamed', { name: props.label }) : t('ui.copy.copy'))
})
const announcement = computed(() => {
  if (state.value === 'copied') return t('ui.copy.copied')
  if (state.value === 'error') return t('ui.copy.failed')
  return ''
})

async function copy() {
  const result = await copyValue()
  if (!result || result.value !== text.value) return
  if (result.ok) {
    if (props.toast) {
      messageStore.success(props.successMessage || t('common.copiedToClipboard'))
    }
    emit('copied', result.value)
  } else {
    emit('error', result.error)
    await nextTick()
    if (document.activeElement === copyButton.value || document.activeElement === document.body) {
      manualField.value?.focus({ preventScroll: true })
      manualField.value?.select()
    }
  }
}

function cancelManual() {
  reset()
  copyButton.value?.focus({ preventScroll: true })
}
</script>

<style scoped>
.copy-field {
  display: flex;
  align-items: center;
  gap: var(--space-1);
  min-width: 0;
  min-height: var(--control-height-md);
  padding: 0 var(--space-1) 0 var(--space-3);
  border: 1px solid var(--color-border-subtle);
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
  user-select: all;
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--color-text-primary);
  font-size: var(--text-sm);
}

.copy-field__value--wrap {
  white-space: normal;
  overflow-wrap: break-word;
  word-break: normal;
}

.copy-field__value[tabindex] {
  max-height: min(12rem, 28dvh);
  overflow-y: auto;
  scrollbar-width: thin;
  overscroll-behavior: contain;
}
.copy-field__value[tabindex]:focus-visible { outline: 2px solid var(--color-focus-ring); outline-offset: 2px; }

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

.copy-field__button:has(span) {
  width: auto;
  gap: var(--space-1-5);
  min-height: 2.25rem;
  font: var(--font-medium) var(--text-xs) var(--font-sans);
  padding-inline: var(--space-2);
}

.copy-field__button[data-state='copied'] {
  color: var(--color-success);
}

.copy-field__button:disabled {
  opacity: 0.4;
  cursor: not-allowed;
}

.copy-field--manual {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  padding: var(--space-1);
  min-width: 0;
  max-width: 100%;
  box-sizing: border-box;
}
.copy-field__manual {
  width: 100%;
  resize: vertical;
  min-width: 0;
  padding: var(--space-1-5);
  background: var(--color-bg-surface);
  border-radius: var(--radius-sm);
  border: 1px solid var(--color-border-default);
  color: var(--color-text-primary);
  font: var(--text-xs)/1.5 var(--font-mono);
  overflow-wrap: anywhere;
  box-sizing: border-box;
}
.copy-field__hint {
  grid-column: 1 / -1;
  font-size: var(--text-xs);
  color: var(--color-warning);
  white-space: normal;
}
@media (pointer: coarse) {
  .copy-field__button { min-width: 2.25rem; min-height: 2.25rem; }
  .copy-field__manual { font-size: 1rem; }
}
</style>
