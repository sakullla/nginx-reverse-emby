<template>
  <Teleport to="body">
    <Transition name="dialog">
      <div v-if="show" class="delete-dialog-overlay" :style="overlayStyle" @click.self="handleCancel">
        <div
          ref="dialogRef"
          class="delete-dialog"
          role="alertdialog"
          aria-modal="true"
          :aria-labelledby="titleId"
          :aria-describedby="descId"
          :aria-busy="loading"
          tabindex="-1"
        >
          <!-- 标题 -->
          <h3 :id="titleId" class="delete-dialog__title">{{ resolvedTitle }}</h3>

          <!-- 内容 -->
          <p :id="descId" class="delete-dialog__message">
            <slot>{{ resolvedMessage }}</slot>
          </p>

          <p v-if="name" class="delete-dialog__highlight">{{ name }}</p>
          <slot name="details" />

          <p v-if="irreversible" class="delete-dialog__warning">{{ t('common.irreversibleWarning') }}</p>
          <p v-if="error" class="delete-dialog__error" role="alert">{{ error }}</p>

          <!-- 按钮区域 -->
          <div class="delete-dialog__actions">
            <button
              ref="cancelBtnRef"
              type="button"
              class="delete-dialog__btn delete-dialog__btn--cancel"
              :disabled="loading"
              @click="handleCancel"
            >
              {{ t('common.cancel') }}
            </button>
            <button
              type="button"
              class="delete-dialog__btn delete-dialog__btn--confirm"
              :class="{ 'delete-dialog__btn--loading': loading }"
              :disabled="loading || confirmDisabled"
              @click="handleConfirm"
            >
              <span v-if="loading" class="delete-dialog__spinner" aria-hidden="true"></span>
              {{ resolvedConfirmText }}
            </button>
          </div>
        </div>
      </div>
    </Transition>
  </Teleport>
</template>

<script setup>
import { computed, ref, useId } from 'vue'
import { useDialogFocus } from '../composables/useDialogFocus'
import { useI18n } from '../i18n'
import { translateZhText } from '../i18n/domTranslator'

const { locale, t } = useI18n()

const props = defineProps({
  show: { type: Boolean, required: true },
  title: { type: String, default: '' },
  message: { type: String, default: '' },
  name: { type: String, default: '' },
  confirmText: { type: String, default: '' },
  irreversible: { type: Boolean, default: true },
  loading: { type: Boolean, default: false },
  confirmDisabled: { type: Boolean, default: false },
  error: { type: String, default: '' }
})

const resolvedTitle = computed(() => {
  if (!props.title) return t('common.confirmDelete')
  return locale.value === 'en-US' ? translateZhText(props.title) : props.title
})
const resolvedMessage = computed(() => {
  if (!props.message) return t('common.confirmDeleteMessage')
  return locale.value === 'en-US' ? translateZhText(props.message) : props.message
})
const resolvedConfirmText = computed(() => {
  if (!props.confirmText) return t('common.confirmDelete')
  return locale.value === 'en-US' ? translateZhText(props.confirmText) : props.confirmText
})

const emit = defineEmits(['confirm', 'cancel'])

const dialogRef = ref(null)
const cancelBtnRef = ref(null)
const uid = useId()
const titleId = `delete-dialog-title-${uid}`
const descId = `delete-dialog-desc-${uid}`
const handleConfirm = () => {
  if (!props.loading && !props.confirmDisabled) {
    emit('confirm')
  }
}

const handleCancel = () => {
  if (!props.loading) {
    emit('cancel')
  }
}

const overlayStyle = useDialogFocus({
  name: 'delete-confirm-dialog',
  open: () => props.show,
  panel: dialogRef,
  initialFocus: cancelBtnRef,
  onEscape: handleCancel
})
</script>

<style scoped>
.delete-dialog-overlay {
  position: fixed;
  inset: var(--overlay-top, 0) 0 auto;
  height: var(--overlay-height, 100dvh);
  z-index: var(--z-modal);
  display: grid;
  place-items: center;
  grid-template-rows: minmax(0, 1fr);
  grid-template-columns: minmax(0, 1fr);
  padding: max(var(--space-4), env(safe-area-inset-top)) var(--space-4) max(var(--space-4), env(safe-area-inset-bottom));
  box-sizing: border-box;
  background: var(--color-overlay);
  backdrop-filter: blur(3px);
}

.delete-dialog {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-3);
  width: min(430px, 100%);
  max-height: 100%;
  overflow-y: auto;
  overscroll-behavior: contain;
  box-sizing: border-box;
  padding: var(--space-5) var(--space-5) 0;
  background: var(--color-bg-surface-raised);
  color: var(--color-text-primary);
  border-radius: var(--radius-container-lg);
  box-shadow: var(--shadow-modal-deep);
  overflow-wrap: anywhere;
}

.delete-dialog__title {
  margin: 0;
  font-size: var(--text-xl);
  line-height: 1.35;
}

.delete-dialog p {
  margin: 0;
  line-height: 1.6;
}

.delete-dialog__message {
  color: var(--color-text-secondary);
  white-space: pre-line;
}

.delete-dialog__highlight {
  font-family: var(--font-mono);
  font-size: var(--text-sm);
  user-select: all;
}

.delete-dialog__warning { color: var(--color-warning-text); font-size: var(--text-sm); }
.delete-dialog__error { color: var(--color-danger-text); font-size: var(--text-sm); white-space: pre-line; }

.delete-dialog__actions {
  position: sticky;
  bottom: 0;
  display: flex;
  justify-content: flex-end;
  gap: var(--space-2);
  padding: var(--space-4) 0 var(--space-5);
  border-top: 1px solid var(--color-border-subtle);
  background: var(--color-bg-surface-raised);
}

.delete-dialog__btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: var(--space-2);
  min-width: 5rem;
  min-height: var(--control-height-md);
  padding: var(--space-2) var(--space-4);
  border: 1px solid var(--color-border-control);
  border-radius: var(--radius-control);
  font-size: var(--text-base);
  font-weight: var(--font-medium);
  cursor: pointer;
  transition: background-color var(--duration-fast) var(--ease-default);
}

.delete-dialog__btn--cancel {
  background: var(--color-bg-surface);
  color: var(--color-text-primary);
}
.delete-dialog__btn--cancel:hover:not(:disabled) { background: var(--color-bg-hover); }

.delete-dialog__btn--confirm {
  background: var(--color-danger-solid);
  color: var(--color-danger-on-solid);
  border-color: transparent;
  box-shadow: var(--shadow-xs);
}
.delete-dialog__btn--confirm:hover:not(:disabled) { background: color-mix(in srgb, var(--color-danger-solid) 92%, black); }
.delete-dialog__btn--confirm:focus-visible { outline-color: var(--color-danger); }
.delete-dialog__btn:disabled { opacity: 0.6; cursor: not-allowed; }

.delete-dialog__spinner {
  width: var(--space-3-5);
  height: var(--space-3-5);
  border: 2px solid color-mix(in srgb, currentColor 30%, transparent);
  border-top-color: currentColor;
  border-radius: 50%;
  animation: spin 0.8s linear infinite;
}
@keyframes spin { to { transform: rotate(360deg); } }

.dialog-enter-active,
.dialog-leave-active { transition: opacity var(--duration-normal) var(--ease-default); }
.dialog-enter-from,
.dialog-leave-to { opacity: 0; pointer-events: none; }
.dialog-enter-active .delete-dialog { animation: scaleIn var(--duration-normal) var(--ease-default); }

@media (max-width: 640px), (pointer: coarse) {
  .delete-dialog { padding: var(--space-4) var(--space-4) 0; }
  .delete-dialog__actions { padding-block: var(--space-3) var(--space-4); }
  .delete-dialog__btn { flex: 1; min-width: 0; min-height: 2.75rem; padding: var(--space-2); }
}
</style>
