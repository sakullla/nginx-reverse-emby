<template>
  <Teleport to="body">
    <TransitionGroup
      name="toast"
      tag="div"
      class="status-message-container"
    >
      <div
        v-for="msg in messages"
        :key="msg.id"
        class="status-message"
        :class="['status-message--' + msg.type, { 'status-message--brief': msg.brief }]"
        :data-id="msg.id"
        :role="msg.type === 'error' ? 'alert' : 'status'"
        :aria-live="msg.type === 'error' ? 'assertive' : 'polite'"
        @mouseenter="handleMouseEnter(msg.id)"
        @mouseleave="handleMouseLeave(msg.id)"
        @focusin="handleFocusIn(msg.id)"
        @focusout="(e) => handleFocusOut(msg.id, e)"
      >
        <span class="status-message__icon" :class="icons[msg.type] || icons.info" aria-hidden="true"></span>
        <div class="status-message__content">
          <span v-if="msg.title" class="status-message__title" :class="{ 'visually-hidden': msg.brief }">{{ msg.title }}</span>
          <span v-if="msg.text" class="status-message__text">{{ msg.text }}</span>
          <div v-if="msg.actions?.length" class="status-message__actions">
            <button
              v-for="action in msg.actions"
              :key="action.id"
              type="button"
              class="status-message__action"
              :class="`status-message__action--${action.variant || 'secondary'}`"
              :data-testid="action.testId || undefined"
              @click="handleAction(msg, action)"
            >
              {{ action.label }}
            </button>
          </div>
        </div>
        <button type="button" class="status-message__close" :aria-label="t('common.close')" @click="remove(msg.id)">
          <span class="i-ph-x" aria-hidden="true"></span>
        </button>
      </div>
    </TransitionGroup>
  </Teleport>
</template>

<script setup>
import { computed, getCurrentInstance, watch } from 'vue'
import { hasOpenModal } from '../composables/useModalStack.js'
import { useI18n } from '../i18n'
import { messageStore } from '../stores/messages'

const { t } = useI18n()
const instance = getCurrentInstance()
const icons = {
  success: 'i-ph-check-circle-bold',
  error: 'i-ph-x-circle-bold',
  warning: 'i-ph-warning-bold',
  info: 'i-ph-info-bold'
}

const messages = computed(() => messageStore.state.messages)
const hoveredIds = new Set()
const focusedIds = new Set()

const remove = (id) => {
  hoveredIds.delete(id)
  focusedIds.delete(id)
  messageStore.remove(id)
}

async function handleAction(msg, action) {
  if (typeof action.onClick === 'function') {
    await action.onClick({ id: msg.id, dismiss: () => remove(msg.id) })
  }
  if (action.to) {
    const router = instance?.proxy?.$router || instance?.appContext?.config?.globalProperties?.$router
    if (router?.push) {
      await router.push(action.to)
    }
  }
  if (action.dismissOnClick) {
    remove(msg.id)
  }
}

// A confirmation left over from the previous task can cover the heading
// and close button of the next dialog, especially on short screens.
// Actionable or explicit keepAcrossModalClose toasts survive modal transitions.
watch(hasOpenModal, (open) => {
  if (!open) return
  for (const msg of [...messages.value]) {
    if (msg.brief && msg.type === 'success' && !msg.keepAcrossModalClose && !msg.actions?.length && !focusedIds.has(msg.id)) {
      remove(msg.id)
    }
  }
}, { flush: 'sync' })

function resumeTimer(id) {
  if (!hoveredIds.has(id) && !focusedIds.has(id)) messageStore.resumeTimer(id)
}

const handleMouseEnter = (id) => {
  hoveredIds.add(id)
  messageStore.pauseTimer(id)
}

const handleMouseLeave = (id) => {
  hoveredIds.delete(id)
  resumeTimer(id)
}

const handleFocusIn = (id) => {
  focusedIds.add(id)
  messageStore.pauseTimer(id)
}

const handleFocusOut = (id, event) => {
  if (event.currentTarget?.contains(event.relatedTarget)) return
  focusedIds.delete(id)
  resumeTimer(id)
}
</script>

<style scoped>
.status-message-container {
  position: fixed;
  top: max(var(--space-4), env(safe-area-inset-top, 0px));
  right: max(var(--space-4), env(safe-area-inset-right, 0px));
  z-index: var(--z-toast, 9999);
  display: flex;
  flex-direction: column;
  align-items: flex-end;
  gap: var(--space-2);
  pointer-events: none;
  width: min(26rem, calc(100vw - 2 * var(--space-4)));
}

.status-message {
  display: flex;
  align-items: flex-start;
  max-width: 100%;
  gap: var(--space-2-5);
  padding: var(--space-3) var(--space-3) var(--space-3) var(--space-4);
  border-radius: var(--radius-card);
  background: var(--color-bg-surface-raised);
  color: var(--color-text-primary);
  box-shadow: var(--shadow-popover);
  pointer-events: auto;
}

.status-message__icon {
  flex: none;
  font-size: 1.1875rem;
  margin-block: 1px;
  color: var(--color-primary);
}

.status-message--success .status-message__icon { color: var(--color-success-solid); }
.status-message--error .status-message__icon { color: var(--color-danger-solid); }
.status-message--warning .status-message__icon { color: var(--color-warning-solid); }

.status-message__content {
  min-width: 0;
  display: grid;
  gap: var(--space-1);
  max-height: min(17rem, 40dvh);
  overflow: auto;
  overflow-wrap: break-word;
  word-break: normal;
  font-size: var(--text-sm);
  line-height: 1.55;
}
.status-message__title { font-weight: var(--font-semibold); }
.status-message__text { white-space: pre-line; color: var(--color-text-secondary); }
.status-message__actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1-5);
  margin-top: var(--space-1-5);
}
.status-message__action {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-height: 1.75rem;
  padding: 0 var(--space-2-5);
  border-radius: var(--radius-sm);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-surface);
  color: var(--color-text-primary);
  font: inherit;
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  cursor: pointer;
  transition: background-color var(--duration-fast) var(--ease-default),
              border-color var(--duration-fast) var(--ease-default),
              color var(--duration-fast) var(--ease-default);
}
.status-message__action:hover {
  background: var(--color-bg-hover);
  border-color: var(--color-border-strong);
}
.status-message__action:focus-visible {
  outline: 2px solid var(--color-focus-ring);
  outline-offset: 1px;
}
.status-message__action--primary {
  background: var(--color-primary-subtle);
  border-color: var(--color-primary-200);
  color: var(--color-primary);
  font-weight: var(--font-semibold);
}
.status-message__action--primary:hover {
  background: var(--color-primary-100);
  border-color: var(--color-primary-300);
}
.status-message__action--ghost {
  background: transparent;
  border-color: transparent;
  color: var(--color-text-secondary);
}
.status-message__action--ghost:hover {
  background: var(--color-bg-hover);
  border-color: transparent;
  color: var(--color-text-primary);
}
.status-message--brief { align-items: center; padding-block: var(--space-2); }
.status-message--brief .status-message__text { color: var(--color-text-primary); }

.status-message__close {
  display: grid;
  place-items: center;
  flex: none;
  width: 2rem;
  height: 2rem;
  border-radius: var(--radius-control);
  border: 0;
  background: transparent;
  color: var(--color-text-tertiary);
  margin: -5px -5px -5px 0;
  font-size: 1rem;
  cursor: pointer;
}
.status-message__close:hover { background: var(--color-bg-hover); color: var(--color-text-primary); }

.toast-enter-active, .toast-leave-active {
  transition: opacity var(--duration-fast), transform var(--duration-normal) var(--ease-default);
}
.toast-enter-from, .toast-leave-to { opacity: 0; transform: translateY(-6px); }
.toast-move { transition: transform var(--duration-normal) var(--ease-default); }

@media (max-width: 640px) {
  .status-message-container {
    top: calc(var(--space-2) + env(safe-area-inset-top, 0px));
    inset-inline: var(--space-3);
    width: auto;
    align-items: center;
  }
  .status-message__close { width: 2.5rem; height: 2.5rem; margin: -9px -6px -9px 0; }
  .status-message--brief { padding-block: var(--space-3); }
}
@media (prefers-reduced-motion: reduce) {
  .toast-enter-active, .toast-leave-active, .toast-move { transition: none; }
}
</style>
