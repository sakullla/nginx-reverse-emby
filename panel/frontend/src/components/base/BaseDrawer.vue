<template>
  <Teleport to="body">
    <Transition name="drawer">
      <div
        v-if="modelValue"
        class="drawer-backdrop"
        :style="backdropStyle"
        :data-test="dataTest || undefined"
        :data-testid="dataTestid || undefined"
        @click.self="handleBackdropClick"
      >
        <div
          ref="drawerRef"
          class="drawer"
          :class="[
            drawerSizeClass,
            {
              'drawer--no-footer': !hasFooter,
              'drawer--flush': flush,
            },
          ]"
          tabindex="-1"
          :role="role"
          aria-modal="true"
          :aria-labelledby="titleId"
          :aria-describedby="ariaDescribedby || undefined"
          @click.stop
        >
          <header class="drawer__header">
            <div class="drawer__heading">
              <h3 :id="titleId" class="drawer__title">{{ title }}</h3>
              <p v-if="subtitle" class="drawer__subtitle">{{ subtitle }}</p>
            </div>
            <div class="drawer__header-actions">
              <slot name="header-extra" />
              <button
                type="button"
                class="drawer__close"
                :aria-label="t('common.close')"
                :disabled="preventClose"
                @click="requestClose('close')"
              >
                <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
                  <line x1="18" y1="6" x2="6" y2="18" />
                  <line x1="6" y1="6" x2="18" y2="18" />
                </svg>
              </button>
            </div>
          </header>

          <div class="drawer__body" :class="bodyClass">
            <slot />
          </div>

          <footer v-if="hasFooter" class="drawer__footer">
            <slot name="footer">
              <button
                type="button"
                class="btn btn--secondary"
                :disabled="preventClose"
                @click="requestClose('cancel')"
              >
                {{ t('common.cancel') }}
              </button>
              <button
                type="button"
                class="btn btn--primary"
                @click="confirm"
              >
                {{ t('common.confirm') }}
              </button>
            </slot>
          </footer>
        </div>
      </div>
    </Transition>
  </Teleport>
</template>

<script setup>
import { computed, onUnmounted, ref, useId, useSlots, watch } from 'vue'
import { useModalStack } from '../../composables/useModalStack'
import { useI18n } from '../../i18n'
import { useAutoI18n } from '../../i18n/domTranslator'

const { t } = useI18n()
const slots = useSlots()

const props = defineProps({
  modelValue: { type: Boolean, required: true },
  title: { type: String, required: true },
  subtitle: { type: String, default: '' },
  size: {
    type: String,
    default: 'lg',
    validator: (v) => ['md', 'lg', 'xl'].includes(v),
  },
  showFooter: { type: Boolean, default: undefined },
  closeOnClickModal: { type: Boolean, default: true },
  preventClose: { type: Boolean, default: false },
  beforeClose: { type: Function, default: null },
  flush: { type: Boolean, default: false },
  bodyClass: { type: String, default: '' },
  role: {
    type: String,
    default: 'dialog',
    validator: (v) => ['dialog', 'alertdialog'].includes(v),
  },
  ariaDescribedby: { type: String, default: '' },
  dataTest: { type: String, default: '' },
  dataTestid: { type: String, default: '' },
})

const emit = defineEmits(['update:modelValue', 'confirm', 'close'])

const drawerRef = ref(null)
useAutoI18n(drawerRef)
const titleId = `drawer-title-${useId()}`
const { depth, register, unregister, isTopModal } = useModalStack('base-drawer')

let previousActiveElement = null
let focusTimer = null
let isClosing = false

const drawerSizeClass = computed(() => `drawer--${props.size}`)

const hasFooter = computed(() => {
  if (props.showFooter === true) return true
  if (props.showFooter === false) return false
  return Boolean(slots.footer)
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
  emit('close', reason)
  emit('update:modelValue', false)
}

function handleBackdropClick() {
  if (props.closeOnClickModal && !props.preventClose) {
    requestClose('backdrop')
  }
}

function confirm() {
  emit('confirm')
}

const FOCUSABLE_SELECTOR = [
  'a[href]',
  'button:not([disabled])',
  'input:not([disabled]):not([type="hidden"])',
  'select:not([disabled])',
  'textarea:not([disabled])',
  '[tabindex]:not([tabindex="-1"])',
].join(', ')

function isElementVisibleForFocus(el, boundary) {
  let node = el
  while (node && node !== boundary) {
    if (node.hasAttribute && (node.hasAttribute('hidden') || node.getAttribute('aria-hidden') === 'true')) {
      return false
    }
    if (node.style && (node.style.display === 'none' || node.style.visibility === 'hidden')) {
      return false
    }
    node = node.parentElement
  }
  return true
}

function getFocusableElements(root) {
  if (!root) return []
  return Array.from(root.querySelectorAll(FOCUSABLE_SELECTOR))
    .filter((el) => isElementVisibleForFocus(el, root))
}

function handleKeydown(e) {
  if (!isTopModal()) return
  if (e.key === 'Escape') {
    if (props.preventClose || (!props.closeOnClickModal && typeof props.beforeClose !== 'function')) return
    e.preventDefault()
    requestClose('escape')
    return
  }
  if (e.key !== 'Tab' || !drawerRef.value) return
  const focusables = getFocusableElements(drawerRef.value)
  if (!focusables.length) {
    e.preventDefault()
    return
  }
  const first = focusables[0]
  const last = focusables[focusables.length - 1]
  const active = document.activeElement
  if (!drawerRef.value.contains(active)) {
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

watch(
  () => props.modelValue,
  (isOpen) => {
    if (isOpen) {
      register()
      previousActiveElement = document.activeElement
      clearFocusTimer()
      focusTimer = setTimeout(() => {
        focusTimer = null
        if (props.modelValue && isTopModal() && drawerRef.value && !drawerRef.value.contains(document.activeElement)) {
          drawerRef.value.focus({ preventScroll: true })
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
  },
  { immediate: true },
)

onUnmounted(() => {
  clearFocusTimer()
  unregister()
  document.removeEventListener('keydown', handleKeydown)
})

defineExpose({
  requestClose,
  drawerRef,
})
</script>

<style scoped>
.drawer-backdrop {
  position: fixed;
  inset: 0;
  z-index: var(--z-modal-backdrop);
  display: flex;
  justify-content: flex-end;
  align-items: stretch;
  background: var(--color-overlay);
  backdrop-filter: blur(4px) saturate(120%);
  -webkit-backdrop-filter: blur(4px) saturate(120%);
}

.drawer {
  position: relative;
  z-index: var(--z-modal);
  display: flex;
  flex-direction: column;
  height: 100vh;
  height: 100dvh;
  max-width: 100vw;
  background: var(--color-bg-surface-raised);
  border-left: 1px solid var(--color-border-default);
  box-shadow: var(--shadow-modal-deep);
  overflow: hidden;
  outline: none;
  box-sizing: border-box;
}

.drawer--md {
  width: min(540px, 100vw);
}

.drawer--lg {
  width: min(720px, 100vw);
}

.drawer--xl {
  width: min(92vw, 880px);
}

.drawer__header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: var(--space-3);
  padding: var(--space-4) var(--space-5);
  border-bottom: 1px solid var(--color-border-default);
  background: var(--color-bg-surface-raised);
  flex-shrink: 0;
}

.drawer__heading {
  min-width: 0;
  flex: 1 1 auto;
}

.drawer__title {
  margin: 0;
  font-size: var(--text-lg);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
  letter-spacing: -0.02em;
  line-height: 1.3;
  word-break: break-word;
}

.drawer__subtitle {
  margin: var(--space-1) 0 0;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  line-height: 1.45;
  word-break: break-word;
}

.drawer__header-actions {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  flex-shrink: 0;
}

.drawer__close {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: var(--control-height-sm);
  height: var(--control-height-sm);
  padding: 0;
  border: none;
  border-radius: var(--radius-md);
  background: transparent;
  color: var(--color-text-muted);
  cursor: pointer;
  flex-shrink: 0;
  transition:
    background-color var(--duration-fast) var(--ease-default),
    color var(--duration-fast) var(--ease-default),
    box-shadow var(--duration-fast) var(--ease-default);
}

.drawer__close:hover:not(:disabled) {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}

.drawer__close:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
  color: var(--color-primary);
}

.drawer__close:disabled {
  opacity: 0.45;
  cursor: not-allowed;
}

.drawer__body {
  flex: 1 1 auto;
  min-height: 0;
  padding: var(--space-5);
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
  overflow-y: auto;
  overflow-x: hidden;
  overflow-anchor: none;
  overscroll-behavior: contain;
  scrollbar-gutter: stable;
  box-sizing: border-box;
}

.drawer--flush .drawer__body {
  padding: 0;
  gap: 0;
}

.drawer__footer {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: var(--space-2);
  padding: var(--space-3) var(--space-5);
  padding-bottom: max(var(--space-3), env(safe-area-inset-bottom, 0px));
  border-top: 1px solid var(--color-border-default);
  background: var(--color-bg-subtle);
  flex-shrink: 0;
}

/* Desktop slide-over transitions */
.drawer-enter-active,
.drawer-leave-active {
  transition: opacity var(--duration-normal) var(--ease-default);
}

.drawer-enter-from,
.drawer-leave-to {
  opacity: 0;
  pointer-events: none;
}

.drawer-enter-active .drawer,
.drawer-leave-active .drawer {
  transition: transform var(--duration-slow) var(--ease-default);
}

.drawer-enter-from .drawer,
.drawer-leave-to .drawer {
  transform: translateX(100%);
}

/* Mobile bottom-sheet layout */
@media (max-width: 640px) {
  .drawer-backdrop {
    align-items: flex-end;
    justify-content: stretch;
    padding: 0;
    padding-top: max(var(--space-4), env(safe-area-inset-top, 0px));
  }

  .drawer,
  .drawer--md,
  .drawer--lg,
  .drawer--xl {
    width: 100%;
    max-width: 100%;
    height: auto;
    max-height: 96vh;
    max-height: 96dvh;
    border-left: none;
    border-top: 1px solid var(--color-border-default);
    border-radius: var(--radius-2xl) var(--radius-2xl) 0 0;
  }

  .drawer__header {
    padding: var(--space-3-5, 0.875rem) var(--space-4);
  }

  .drawer__title {
    font-size: var(--text-base);
  }

  .drawer__body {
    padding: var(--space-4);
    gap: var(--space-3);
  }

  .drawer--no-footer .drawer__body {
    padding-bottom: max(var(--space-5), env(safe-area-inset-bottom, 0px));
  }

  .drawer__footer {
    padding: var(--space-3) var(--space-4);
    padding-bottom: max(var(--space-3), env(safe-area-inset-bottom, 0px));
  }

  .drawer__footer > .btn,
  .drawer__footer > .btn--primary,
  .drawer__footer > .btn--secondary,
  .drawer__footer > .btn--danger {
    flex: 1 1 auto;
    justify-content: center;
  }

  .drawer-enter-from .drawer,
  .drawer-leave-to .drawer {
    transform: translateY(100%);
  }
}

@media (prefers-reduced-motion: reduce) {
  .drawer-enter-active,
  .drawer-leave-active,
  .drawer-enter-active .drawer,
  .drawer-leave-active .drawer {
    transition: none;
  }
}
</style>
