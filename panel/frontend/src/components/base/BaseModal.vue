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
              <h3 :id="titleId" class="modal__title">{{ title }}</h3>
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
          <div class="modal__body">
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
import { ref, watch, onUnmounted, computed, useId } from 'vue'
import { useModalStack } from '../../composables/useModalStack'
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
useAutoI18n(modalRef)
const titleId = `modal-title-${useId()}`
const { depth, register, unregister, isTopModal } = useModalStack('base-modal')
let previousActiveElement = null
let focusTimer = null
let isClosing = false

const modalSizeClass = computed(() => {
  if (props.large) return 'modal--lg'
  return `modal--${props.size}`
})

const backdropStyle = computed(() => {
  if (depth.value <= 0) return undefined
  return { zIndex: `calc(var(--z-modal) + ${depth.value * 10})` }
})

function clearFocusTimer() {
  if (focusTimer !== null) {
    clearTimeout(focusTimer)
    focusTimer = null
  }
}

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

const FOCUSABLE_SELECTOR = 'a[href], button:not([disabled]), input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])'

// Only the top-most modal handles Escape and traps Tab focus.
const handleKeydown = (e) => {
  if (!isTopModal()) return
  if (e.key === 'Escape') {
    if (props.preventClose || (!props.closeOnClickModal && typeof props.beforeClose !== 'function')) return
    e.preventDefault()
    requestClose('escape')
    return
  }
  if (e.key !== 'Tab' || !modalRef.value) return
  const focusables = modalRef.value.querySelectorAll(FOCUSABLE_SELECTOR)
  if (!focusables.length) {
    e.preventDefault()
    return
  }
  const first = focusables[0]
  const last = focusables[focusables.length - 1]
  const active = document.activeElement
  if (!modalRef.value.contains(active)) {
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

// Register with the shared modal stack, manage key listeners, and restore focus
// to the element that opened this modal on close.
watch(() => props.modelValue, (isOpen) => {
  if (isOpen) {
    register()
    previousActiveElement = document.activeElement
    clearFocusTimer()
    focusTimer = setTimeout(() => {
      focusTimer = null
      if (props.modelValue && isTopModal() && modalRef.value && !modalRef.value.contains(document.activeElement)) {
        modalRef.value.focus({ preventScroll: true })
      }
    }, 50)
    document.addEventListener('keydown', handleKeydown)
  } else {
    clearFocusTimer()
    unregister()
    document.removeEventListener('keydown', handleKeydown)
    if (previousActiveElement instanceof HTMLElement && document.contains(previousActiveElement)) {
      previousActiveElement.focus({ preventScroll: true })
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
/* Modal structural styles now provided by utilities.css */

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
  font-size: var(--text-base);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
  margin: 0;
  letter-spacing: -0.02em;
  line-height: 1.3;
}

.modal__subtitle {
  font-size: var(--text-xs);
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
