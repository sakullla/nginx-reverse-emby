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
          tabindex="-1"
        >
          <!-- 图标区域 -->
          <div class="delete-dialog__icon-wrapper">
            <div class="delete-dialog__icon">
              <svg width="28" height="28" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
                <polyline points="3 6 5 6 21 6"/>
                <path d="M19 6v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V6m3 0V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2"/>
                <line x1="10" y1="11" x2="10" y2="17"/>
                <line x1="14" y1="11" x2="14" y2="17"/>
              </svg>
            </div>
          </div>

          <!-- 标题 -->
          <h3 :id="titleId" class="delete-dialog__title">{{ resolvedTitle }}</h3>

          <!-- 内容 -->
          <p :id="descId" class="delete-dialog__message">
            <slot>{{ resolvedMessage }}</slot>
          </p>

          <!-- 高亮显示的名称 -->
          <div v-if="name" class="delete-dialog__highlight">
            <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
              <path d="M10 13a5 5 0 0 0 7.54.54l3-3a5 5 0 0 0-7.07-7.07l-1.72 1.71"/>
              <path d="M14 11a5 5 0 0 0-7.54-.54l-3 3a5 5 0 0 0 7.07 7.07l1.71-1.71"/>
            </svg>
            <span>{{ name }}</span>
          </div>

          <!-- 删除失败提示 -->
          <div v-if="error" class="delete-dialog__error" role="alert">
            <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
              <circle cx="12" cy="12" r="10"/>
              <line x1="12" y1="8" x2="12" y2="12"/>
              <line x1="12" y1="16" x2="12.01" y2="16"/>
            </svg>
            <span>{{ error }}</span>
          </div>

          <!-- 警告提示 -->
          <div class="delete-dialog__warning">
            <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
              <circle cx="12" cy="12" r="10"/>
              <line x1="12" y1="8" x2="12" y2="12"/>
              <line x1="12" y1="16" x2="12.01" y2="16"/>
            </svg>
            <span>{{ t('common.irreversibleWarning') }}</span>
          </div>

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
              :disabled="loading"
              @click="handleConfirm"
            >
              <span v-if="loading" class="delete-dialog__spinner"></span>
              <svg v-else width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
                <polyline points="3 6 5 6 21 6"/>
                <path d="M19 6v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V6m3 0V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2"/>
              </svg>
              {{ resolvedConfirmText }}
            </button>
          </div>
        </div>
      </div>
    </Transition>
  </Teleport>
</template>

<script setup>
import { computed, ref, watch, onUnmounted, useId } from 'vue'
import { useModalStack } from '../composables/useModalStack'
import { useI18n } from '../i18n'
import { translateZhText } from '../i18n/domTranslator'

const { locale, t } = useI18n()

const props = defineProps({
  show: { type: Boolean, required: true },
  title: { type: String, default: '' },
  message: { type: String, default: '' },
  name: { type: String, default: '' },
  confirmText: { type: String, default: '' },
  loading: { type: Boolean, default: false },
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
const { depth, register, unregister, isTopModal } = useModalStack('delete-confirm-dialog')
let previousActiveElement = null
let focusTimer = null

const overlayStyle = computed(() => {
  if (depth.value <= 0) return undefined
  return { zIndex: `calc(var(--z-modal) + ${depth.value * 10})` }
})

function clearFocusTimer() {
  if (focusTimer !== null) {
    clearTimeout(focusTimer)
    focusTimer = null
  }
}

const handleConfirm = () => {
  if (!props.loading) {
    emit('confirm')
  }
}

const handleCancel = () => {
  if (!props.loading) {
    emit('cancel')
  }
}

const FOCUSABLE_SELECTOR = 'a[href], button:not([disabled]), input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])'

const handleKeydown = (e) => {
  if (!isTopModal()) return
  if (e.key === 'Escape') {
    e.preventDefault()
    handleCancel()
    return
  }
  if (e.key !== 'Tab' || !dialogRef.value) return
  const focusables = dialogRef.value.querySelectorAll(FOCUSABLE_SELECTOR)
  if (!focusables.length) {
    e.preventDefault()
    return
  }
  const first = focusables[0]
  const last = focusables[focusables.length - 1]
  const active = document.activeElement
  if (!dialogRef.value.contains(active)) {
    e.preventDefault()
    first.focus()
  } else if (e.shiftKey && active === first) {
    e.preventDefault()
    last.focus()
  } else if (!e.shiftKey && active === last) {
    e.preventDefault()
    first.focus()
  }
}

// Register with the shared modal stack, focus the cancel button on open — the
// safe default for a destructive action — and return focus on close.
watch(() => props.show, (isOpen) => {
  if (isOpen) {
    register()
    previousActiveElement = document.activeElement
    clearFocusTimer()
    focusTimer = setTimeout(() => {
      focusTimer = null
      if (props.show && isTopModal()) {
        cancelBtnRef.value?.focus()
      }
    }, 50)
    document.addEventListener('keydown', handleKeydown)
  } else {
    clearFocusTimer()
    unregister()
    document.removeEventListener('keydown', handleKeydown)
    if (previousActiveElement instanceof HTMLElement && document.contains(previousActiveElement)) {
      previousActiveElement.focus()
    }
    previousActiveElement = null
  }
}, { immediate: true })

onUnmounted(() => {
  clearFocusTimer()
  unregister()
  document.removeEventListener('keydown', handleKeydown)
})
</script>

<style scoped>
/* 遮罩层 */
.delete-dialog-overlay {
  position: fixed;
  inset: 0;
  background: var(--color-overlay);
  backdrop-filter: blur(8px);
  -webkit-backdrop-filter: blur(8px);
  z-index: var(--z-modal);
  display: flex;
  align-items: center;
  justify-content: center;
  padding: var(--space-4);
  transition: opacity var(--duration-slow) var(--ease-default);
}

/* 对话框 */
.delete-dialog {
  background: var(--color-bg-surface-raised);
  border-radius: var(--radius-container-lg);
  box-shadow: var(--shadow-modal-deep);
  border: var(--border-width-thin) solid var(--color-border-subtle);
  width: min(420px, 90vw);
  max-width: 100%;
  padding: var(--space-6);
  text-align: center;
  transform-origin: center;
  transition: transform var(--duration-slow) var(--ease-bounce), opacity var(--duration-slow) var(--ease-default);
}

/* 图标区域 */
.delete-dialog__icon-wrapper {
  margin-bottom: var(--space-4);
}

.delete-dialog__icon {
  width: 64px;
  height: 64px;
  border-radius: 50%;
  background: var(--color-danger-50);
  color: var(--color-danger);
  display: flex;
  align-items: center;
  justify-content: center;
  margin: 0 auto;
  animation: iconPulse 2s ease-in-out infinite;
}

@keyframes iconPulse {
  0%, 100% { transform: scale(1); box-shadow: 0 0 0 0 var(--color-danger-50); }
  50% { transform: scale(1.05); box-shadow: 0 0 0 10px transparent; }
}

/* 标题 */
.delete-dialog__title {
  font-size: var(--text-xl);
  font-weight: var(--font-bold);
  color: var(--color-text-primary);
  margin: 0 0 var(--space-2);
  letter-spacing: -0.02em;
}

/* 消息文本 */
.delete-dialog__message {
  font-size: var(--text-base);
  color: var(--color-text-secondary);
  line-height: 1.5;
  margin: 0 0 var(--space-4);
}

/* 高亮显示的名称 */
.delete-dialog__highlight {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: var(--space-2);
  padding: var(--space-3) var(--space-4);
  background: var(--color-bg-subtle);
  border-radius: var(--radius-lg);
  margin-bottom: var(--space-4);
  font-family: var(--font-mono);
  font-size: var(--text-sm);
  color: var(--color-text-primary);
  word-break: break-all;
}

.delete-dialog__highlight svg {
  flex-shrink: 0;
  color: var(--color-text-tertiary);
}

/* 删除失败提示 */
.delete-dialog__error {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: var(--space-2);
  padding: var(--space-2) var(--space-3);
  margin-bottom: var(--space-3);
  background: var(--color-danger-50);
  border-radius: var(--radius-lg);
  font-size: var(--text-sm);
  color: var(--color-danger);
  word-break: break-all;
  text-align: left;
}

.delete-dialog__error svg {
  flex-shrink: 0;
}

/* 警告提示 */
.delete-dialog__warning {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: var(--space-2);
  padding: var(--space-3);
  background: var(--color-warning-50);
  border-radius: var(--radius-lg);
  margin-bottom: var(--space-5);
  font-size: var(--text-sm);
  color: var(--color-warning);
  font-weight: var(--font-medium);
}

.delete-dialog__warning svg {
  flex-shrink: 0;
  color: var(--color-warning);
}

/* 按钮区域 */
.delete-dialog__actions {
  display: flex;
  gap: var(--space-3);
  justify-content: center;
}

/* 按钮基础样式 */
.delete-dialog__btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: var(--space-2);
  padding: var(--space-2-5) var(--space-5);
  border-radius: var(--radius-lg);
  font-size: var(--text-base);
  font-weight: var(--font-semibold);
  cursor: pointer;
  transition: all var(--duration-fast) var(--ease-default);
  border: none;
  font-family: inherit;
  min-width: 100px;
}

.delete-dialog__btn:disabled {
  opacity: 0.48;
  cursor: not-allowed;
}

/* 取消按钮 */
.delete-dialog__btn--cancel {
  background: var(--color-bg-surface);
  color: var(--color-text-primary);
  border: var(--border-width-thin) solid var(--color-border-default);
}

.delete-dialog__btn--cancel:hover:not(:disabled) {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
  transform: translateY(-1px);
}

/* 确认删除按钮 - 使用 danger 色系 */
.delete-dialog__btn--confirm {
  background: var(--color-danger-solid);
  color: var(--color-danger-on-solid);
  box-shadow: var(--shadow-sm);
}

.delete-dialog__btn--confirm:hover:not(:disabled) {
  background: color-mix(in srgb, var(--color-danger-solid) 90%, black);
  transform: translateY(-1px);
  box-shadow: var(--shadow-md);
}

.delete-dialog__btn--confirm:active:not(:disabled) {
  transform: translateY(0);
}

/* 加载状态 */
.delete-dialog__btn--loading {
  position: relative;
  color: transparent;
}

.delete-dialog__spinner {
  position: absolute;
  width: 18px;
  height: 18px;
  border: 2px solid color-mix(in srgb, var(--color-danger-on-solid) 30%, transparent);
  border-top-color: var(--color-danger-on-solid);
  border-radius: 50%;
  animation: spin 0.8s linear infinite;
}

@keyframes spin {
  to { transform: rotate(360deg); }
}

/* 入场/离场动画 */
.dialog-enter-active,
.dialog-leave-active {
  transition: opacity var(--duration-slow) var(--ease-default);
}

.dialog-enter-active .delete-dialog,
.dialog-leave-active .delete-dialog {
  transition: transform var(--duration-slow) var(--ease-bounce), opacity var(--duration-slow) var(--ease-default);
}

.dialog-enter-from,
.dialog-leave-to {
  opacity: 0;
}

.dialog-enter-from .delete-dialog,
.dialog-leave-to .delete-dialog {
  opacity: 0;
  transform: scale(0.9) translateY(20px);
}

/* 移动端适配 */
@media (max-width: 640px) {
  .delete-dialog {
    padding: var(--space-5);
    width: min(360px, 92vw);
  }

  .delete-dialog__icon {
    width: 56px;
    height: 56px;
  }

  .delete-dialog__title {
    font-size: var(--text-lg);
  }

  .delete-dialog__message {
    font-size: var(--text-sm);
  }

  .delete-dialog__actions {
    flex-direction: column-reverse;
  }

  .delete-dialog__btn {
    width: 100%;
    min-width: auto;
  }
}

/* 减少动效偏好 */
@media (prefers-reduced-motion: reduce) {
  .delete-dialog-overlay,
  .delete-dialog,
  .delete-dialog__icon,
  .delete-dialog__btn,
  .delete-dialog__spinner {
    transition: none;
    animation: none;
  }
}
</style>
