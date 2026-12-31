<template>
  <Teleport to="body">
    <Transition name="modal">
      <div
        v-if="modelValue"
        class="modal-backdrop"
        :style="backdropStyle"
        :data-test="dataTest || undefined"
        @click.self="handleBackdropClick"
      >
        <div
          class="modal"
          :class="[modalSizeClass, { 'modal--fit-mobile': fitContentOnMobile }]"
          tabindex="-1"
          ref="modalRef"
          :role="role"
          aria-modal="true"
          :aria-labelledby="titleId"
          :aria-describedby="ariaDescribedby || undefined"
          @click.stop
        >
          <div class="modal__header">
            <div>
              <h2 :id="titleId" class="modal__title">{{ title }}</h2>
              <p v-if="subtitle" class="modal__subtitle">{{ subtitle }}</p>
            </div>
            <button
              type="button"
              class="modal__close"
              :aria-label="t('common.close')"
              :disabled="preventClose"
              @click="requestClose('close')"
            >
              <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
                <line x1="18" y1="6" x2="6" y2="18"/>
                <line x1="6" y1="6" x2="18" y2="18"/>
              </svg>
            </button>
          </div>
          <div ref="bodyRef" class="modal__body">
            <slot />
          </div>
          <div v-if="showFooter" class="modal__footer">
            <slot name="footer">
              <button type="button" class="btn btn--secondary" :disabled="preventClose" @click="requestClose('cancel')">{{ t('common.cancel') }}</button>
              <button type="button" class="btn btn--primary" @click="confirm">{{ t('common.confirm') }}</button>
            </slot>
          </div>
        </div>
      </div>
    </Transition>
  </Teleport>
</template>

<script setup>
import { ref, computed, useId } from 'vue'
import { useVisibleField } from './useVisibleField'
import { useDialogFocus } from '../../composables/useDialogFocus'
import { useI18n } from '../../i18n'
import { useAutoI18n } from '../../i18n/domTranslator'

const { t } = useI18n()

const props = defineProps({
  modelValue: { type: Boolean, required: true },
  title: { type: String, required: true },
  subtitle: { type: String, default: '' },
  size: {
    type: String,
    default: 'md',
    validator: (v) => ['sm', 'md', 'lg', 'xl'].includes(v)
  },
  large: { type: Boolean, default: false },
  showFooter: { type: Boolean, default: false },
  closeOnClickModal: { type: Boolean, default: true },
  preventClose: { type: Boolean, default: false },
  beforeClose: { type: Function, default: null },
  fitContentOnMobile: { type: Boolean, default: false },
  role: {
    type: String,
    default: 'dialog',
    validator: (v) => ['dialog', 'alertdialog'].includes(v)
  },
  ariaDescribedby: { type: String, default: '' },
  dataTest: { type: String, default: '' },
})

const emit = defineEmits(['update:modelValue', 'confirm'])
const modalRef = ref(null)
const bodyRef = ref(null)
useAutoI18n(modalRef)
const titleId = `modal-title-${useId()}`
const backdropStyle = useDialogFocus({
  name: 'base-modal',
  open: () => props.modelValue,
  panel: modalRef,
  onEscape: () => {
    if (props.closeOnClickModal || typeof props.beforeClose === 'function') requestClose('escape')
  }
})
useVisibleField(bodyRef, backdropStyle)

let isClosing = false

const modalSizeClass = computed(() => {
  if (props.large) return 'modal--lg'
  return `modal--${props.size}`
})

async function requestClose(reason = 'close') {
  if (props.preventClose || isClosing) return
  if (typeof props.beforeClose === 'function') {
    isClosing = true
    try {
      const allowed = await props.beforeClose(reason)
      if (allowed === false) return
    } finally {
      isClosing = false
    }
  }
  emit('update:modelValue', false)
}

const handleBackdropClick = () => {
  if (props.closeOnClickModal && !props.preventClose) {
    requestClose('backdrop')
  }
}

const confirm = () => {
  emit('confirm')
}
</script>

<style scoped>
.modal-backdrop {
  box-sizing: border-box;
  top: var(--overlay-top, 0);
  height: var(--overlay-height, 100dvh);
  transition-property: opacity;
  bottom: auto;
  overscroll-behavior: contain;
  animation: none;
}

.modal-backdrop > .modal {
  box-sizing: border-box;
  max-block-size: min(100%, 90dvh, 920px);
  animation: none;
}

.modal__header {
  border-bottom-color: var(--color-border-subtle);
}

.modal__header > div {
  min-width: 0;
  overflow-wrap: anywhere;
}

.modal__body {
  scroll-padding-block: var(--space-4);
}

.modal-enter-active,
.modal-leave-active {
  transition: opacity var(--duration-normal) var(--ease-default);
}

.modal-enter-from,
.modal-leave-to {
  opacity: 0;
  pointer-events: none;
}

.modal-enter-active .modal,
.modal-leave-active .modal {
  transition: transform var(--duration-normal) var(--ease-default),
              opacity var(--duration-normal) var(--ease-default);
}

.modal-enter-from .modal,
.modal-leave-to .modal {
  transform: translateY(8px) scale(0.98);
  opacity: 0;
}

.modal__title {
  font-size: var(--text-xl);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
  margin: 0;
  letter-spacing: -0.02em;
  line-height: 1.3;
}

.modal__subtitle {
  font-size: var(--text-sm);
  color: var(--color-text-tertiary);
  margin: var(--space-1) 0 0;
  line-height: 1.4;
}

.modal__close:hover {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}

.modal__close:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
  color: var(--color-primary);
}

.modal__close:disabled {
  opacity: 0.45;
  cursor: not-allowed;
}

@media (max-width: 640px) {
  .modal-backdrop {
    padding: var(--space-3);
    padding-top: max(var(--space-4), env(safe-area-inset-top, 0px));
    padding-bottom: max(var(--space-4), env(safe-area-inset-bottom, 0px));
    align-items: flex-end;
  }

  .modal {
    width: 100%;
    /* dvh tracks the visible viewport on mobile (collapsible URL/tool bars); vh is the fallback. */
    max-height: calc(100vh - var(--space-8));
    max-height: calc(100dvh - var(--space-8));
    border-radius: var(--radius-2xl);
  }

  .modal-backdrop > .modal {
    max-block-size: 100%;
  }

  .modal__header {
    padding: var(--space-3) var(--space-4);
  }

  .modal__close {
    width: var(--control-height-lg);
    height: var(--control-height-lg);
    margin-right: calc(-1 * var(--space-2));
  }

  .modal__body {
    scrollbar-gutter: auto;
  }

  .modal-enter-active .modal,
  .modal-leave-active .modal {
    transition: transform var(--duration-slow) var(--ease-bounce),
                opacity var(--duration-normal) var(--ease-default);
  }

  .modal-enter-from .modal,
  .modal-leave-to .modal {
    transform: translateY(24px);
    opacity: 0;
  }
}

@media (max-height: 480px) {
  .modal-backdrop {
    padding-block: max(var(--space-1), env(safe-area-inset-top)) max(var(--space-1), env(safe-area-inset-bottom));
  }
  .modal__header, .modal__footer { padding-block: var(--space-2); }
  .modal__header { max-height: 28dvh; overflow-y: auto; }
}

@media (max-width: 375px) and (max-height: 812px) {
  .modal-backdrop {
    padding: env(safe-area-inset-top, 0px) 0 env(safe-area-inset-bottom, 0px);
    align-items: flex-end;
  }

  .modal {
    width: 100%;
    height: auto;
    max-height: 100vh;
    max-height: 100dvh;
    border-radius: var(--radius-2xl) var(--radius-2xl) 0 0;
  }

  .modal--fit-mobile {
    height: auto;
  }
}

@media (prefers-reduced-motion: reduce) {
  .modal-enter-active,
  .modal-leave-active,
  .modal-enter-active .modal,
  .modal-leave-active .modal {
    transition: none;
  }
}
</style>
