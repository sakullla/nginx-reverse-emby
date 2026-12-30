<template>
  <button
    v-if="canCopy"
    v-bind="$attrs"
    ref="button"
    type="button"
    :class="[
      showLabel ? 'btn btn--secondary btn--sm' : ['copy-button', `copy-button--${size}`],
      { 'copy-button--copied': copied }
    ]"
    :title="buttonTitle"
    :aria-label="buttonTitle"
    :disabled="disabled"
    @click.stop="handleCopy"
    @keydown.enter.stop
    @keydown.space.stop
  >
    <span :class="copied ? 'i-ph-check-bold' : 'i-ph-copy'" class="copy-button__icon" aria-hidden="true"></span>
    <span v-if="showLabel">{{ buttonTitle }}</span>
  </button>
  <BaseModal
    v-if="allowManualCopy && manual && state === 'error'"
    :model-value="true"
    :title="t('ui.copy.errorTitle')"
    :subtitle="errorMessage || t('ui.copy.manual')"
    size="sm"
    fit-content-on-mobile
    @update:model-value="reset"
  >
    <textarea
      ref="manualField"
      class="copy-button__manual"
      rows="3"
      :value="normalizedValue"
      :aria-label="label || t('ui.copy.copy')"
      readonly
      spellcheck="false"
      @focus="$event.target.select()"
      @click.stop="$event.target.select()"
    ></textarea>
  </BaseModal>
</template>

<script setup>
import { computed, nextTick, ref } from 'vue'
import { useCopyFeedback } from '../../composables/useCopyFeedback'
import { useI18n } from '../../i18n'
import { messageStore } from '../../stores/messages.js'
import BaseModal from '../base/BaseModal.vue'

defineOptions({ inheritAttrs: false })

const props = defineProps({
  value: { type: [String, Number], default: '' },
  label: { type: String, default: '' },
  showLabel: { type: Boolean, default: false },
  successMessage: { type: String, default: '' },
  errorMessage: { type: String, default: '' },
  // A masked value must stay concealed when clipboard access fails.
  allowManualCopy: { type: Boolean, default: true },
  size: {
    type: String,
    default: 'xs',
    validator: (v) => ['xs', 'sm'].includes(v)
  },
  disabled: { type: Boolean, default: false }
})
const emit = defineEmits(['copied', 'error'])
const { t, isChinese } = useI18n()
const button = ref(null)
const manualField = ref(null)
const manual = ref(false)
const normalizedValue = computed(() => String(props.value ?? '').trim())
const { copyable: canCopy, state, copy, reset } = useCopyFeedback(normalizedValue)
const copied = computed(() => state.value === 'copied')
const buttonTitle = computed(() => copied.value ? t('ui.copy.copied') : props.label || t('ui.copy.copy'))

async function handleCopy() {
  if (props.disabled) return
  const result = await copy()
  if (!result || result.value !== normalizedValue.value) return
  if (result.ok) {
    messageStore.success(props.successMessage || t('common.copiedToClipboard'))
    emit('copied', result.value)
    return
  }
  const message = props.errorMessage || (isChinese.value && result.error) || t('ui.copy.failed')
  emit('error', message)
  // A delayed permission response must not steal focus from a new task.
  manual.value = props.allowManualCopy && button.value?.isConnected && [document.body, button.value].includes(document.activeElement)
  if (!manual.value) {
    messageStore.error(message, t('ui.copy.errorTitle'))
    return
  }
  await nextTick()
  manualField.value?.focus({ preventScroll: true })
  manualField.value?.select()
}
</script>

<style scoped>
.copy-button {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  border: none;
  background: transparent;
  color: var(--color-text-muted);
  cursor: pointer;
  border-radius: var(--radius-sm);
  padding: 0;
  flex-shrink: 0;
  vertical-align: middle;
  transition: background var(--duration-fast) var(--ease-default),
              color var(--duration-fast) var(--ease-default),
              transform var(--duration-fast) var(--ease-default);
}

.copy-button--xs {
  width: 24px;
  height: 24px;
}

.copy-button--sm {
  width: 28px;
  height: 28px;
}

.copy-button__icon {
  display: block;
  flex-shrink: 0;
  font-size: 0.94rem;
}

.copy-button__manual {
  display: block;
  box-sizing: border-box;
  padding: var(--space-3);
  width: 100%;
  border-radius: var(--radius-md);
  resize: vertical;
  border: 1px solid var(--color-border-default);
  color: var(--color-text-primary);
  background-color: var(--color-bg-subtle);
  font: var(--text-sm)/1.55 var(--font-mono);
  overflow-wrap: anywhere;
}

.copy-button:hover:not(:disabled) {
  background: var(--color-bg-hover);
  color: var(--color-primary);
}

.copy-button:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
  color: var(--color-primary);
}

.copy-button:active:not(:disabled) {
  transform: scale(0.94);
}

.copy-button:disabled {
  opacity: 0.48;
  cursor: not-allowed;
}

.copy-button--copied,
.copy-button--copied:hover:not(:disabled) {
  color: var(--color-success);
  background: var(--color-success-subtle);
}

@media (pointer: coarse) {
  .copy-button__manual { font-size: 1rem; }
  .copy-button--xs {
    width: 30px;
    height: 30px;
  }

  .copy-button--sm {
    width: 34px;
    height: 34px;
  }
}

@media (prefers-reduced-motion: reduce) {
  .copy-button {
    transition: none;
  }

  .copy-button:active:not(:disabled) {
    transform: none;
  }
}
</style>
