<template>
  <BaseModal
    :model-value="modelValue"
    :title="resolvedTitle"
    size="sm"
    role="alertdialog"
    :show-footer="true"
    :close-on-click-modal="closeOnClickModal"
    :prevent-close="loading"
    :aria-describedby="hasDescription ? descId : undefined"
    :data-test="dataTest"
    @update:model-value="handleModalUpdate"
  >
    <div class="confirm-dialog">
      <p v-if="hasDescription" :id="descId" class="confirm-dialog__message">
        <slot>{{ resolvedMessage }}</slot>
      </p>
      <div v-if="detail" class="confirm-dialog__detail">
        {{ detail }}
      </div>
      <div v-if="error" class="confirm-dialog__error" role="alert">
        {{ error }}
      </div>
    </div>

    <template #footer>
      <BaseButton
        ref="cancelBtnRef"
        variant="secondary"
        :disabled="loading"
        data-test="confirm-dialog-cancel"
        @click="handleCancel"
      >
        {{ resolvedCancelText }}
      </BaseButton>
      <BaseButton
        :variant="confirmVariant"
        :loading="loading"
        :disabled="loading"
        data-test="confirm-dialog-confirm"
        @click="handleConfirm"
      >
        {{ resolvedConfirmText }}
      </BaseButton>
    </template>
  </BaseModal>
</template>

<script setup>
import { computed, nextTick, ref, useId, useSlots, watch } from 'vue'
import BaseButton from './BaseButton.vue'
import BaseModal from './BaseModal.vue'
import { useI18n } from '../../i18n'
import { translateZhText } from '../../i18n/domTranslator'

const { locale, t } = useI18n()

const props = defineProps({
  modelValue: { type: Boolean, required: true },
  title: { type: String, default: '' },
  message: { type: String, default: '' },
  detail: { type: String, default: '' },
  confirmText: { type: String, default: '' },
  cancelText: { type: String, default: '' },
  tone: {
    type: String,
    default: 'primary',
    validator: (value) => ['primary', 'danger', 'warning'].includes(value),
  },
  loading: { type: Boolean, default: false },
  error: { type: String, default: '' },
  closeOnClickModal: { type: Boolean, default: true },
  dataTest: { type: String, default: 'confirm-dialog' },
})

const emit = defineEmits(['update:modelValue', 'confirm', 'cancel'])

const slots = useSlots()
const cancelBtnRef = ref(null)
const descId = `confirm-dialog-desc-${useId()}`

const resolvedTitle = computed(() => {
  if (!props.title) return t('common.confirmAction')
  return locale.value === 'en-US' ? translateZhText(props.title) : props.title
})
const resolvedMessage = computed(() => (
  locale.value === 'en-US' ? translateZhText(props.message) : props.message
))
const resolvedConfirmText = computed(() => {
  if (!props.confirmText) return t('common.confirm')
  return locale.value === 'en-US' ? translateZhText(props.confirmText) : props.confirmText
})
const resolvedCancelText = computed(() => {
  if (!props.cancelText) return t('common.cancel')
  return locale.value === 'en-US' ? translateZhText(props.cancelText) : props.cancelText
})

const hasDescription = computed(() => Boolean(props.message || slots.default))
const confirmVariant = computed(() => (props.tone === 'danger' ? 'danger' : 'primary'))

function handleModalUpdate(nextOpen) {
  if (nextOpen) {
    emit('update:modelValue', true)
    return
  }
  if (props.loading) return
  emit('update:modelValue', false)
  emit('cancel')
}

function handleCancel() {
  if (props.loading) return
  emit('update:modelValue', false)
  emit('cancel')
}

function handleConfirm() {
  if (props.loading) return
  emit('confirm')
}

watch(
  () => props.modelValue,
  async (isOpen) => {
    if (!isOpen) return
    await nextTick()
    const el = cancelBtnRef.value?.$el || cancelBtnRef.value
    if (el && typeof el.focus === 'function') {
      el.focus({ preventScroll: true })
    }
  },
  { immediate: true }
)
</script>

<style scoped>
.confirm-dialog {
  display: flex;
  flex-direction: column;
  gap: var(--space-3);
}

.confirm-dialog__message {
  margin: 0;
  font-size: var(--text-sm);
  color: var(--color-text-secondary);
  line-height: 1.55;
}

.confirm-dialog__detail {
  padding: var(--space-2-5) var(--space-3);
  border-radius: var(--radius-md);
  border: 1px solid var(--color-border-subtle);
  background: var(--color-bg-subtle);
  color: var(--color-text-primary);
  font-size: var(--text-xs);
  font-family: var(--font-mono);
  word-break: break-all;
}

.confirm-dialog__error {
  padding: var(--space-2) var(--space-3);
  border-radius: var(--radius-md);
  border: 1px solid color-mix(in srgb, var(--color-danger) 24%, transparent);
  background: var(--color-danger-50);
  color: var(--color-danger);
  font-size: var(--text-xs);
  line-height: 1.45;
  word-break: break-word;
}
</style>
