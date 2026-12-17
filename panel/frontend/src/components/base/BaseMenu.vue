<template>
  <div ref="rootRef" class="base-menu" @keydown="onKeydown" @focusout="onFocusOut">
    <button
      ref="triggerRef"
      type="button"
      class="base-menu__trigger"
      :class="[`base-menu__trigger--${variant}`, { 'base-menu__trigger--open': open }]"
      aria-haspopup="menu"
      :aria-expanded="open ? 'true' : 'false'"
      :aria-controls="open ? menuId : undefined"
      :aria-label="ariaLabel || undefined"
      :title="variant === 'icon' ? (ariaLabel || label) : undefined"
      :disabled="disabled"
      @click="toggle"
    >
      <slot name="trigger" :open="open">
        <svg v-if="variant === 'icon'" width="15" height="15" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><circle cx="5" cy="12" r="2" /><circle cx="12" cy="12" r="2" /><circle cx="19" cy="12" r="2" /></svg>
        <template v-else>
          <span>{{ label }}</span>
          <svg class="base-menu__chevron" width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="m6 9 6 6 6-6" /></svg>
        </template>
      </slot>
    </button>
    <Transition name="base-menu-pop">
      <div
        v-if="open"
        :id="menuId"
        ref="panelRef"
        class="base-menu__panel"
        :class="`base-menu__panel--${align}`"
        role="menu"
        :aria-label="ariaLabel || label || undefined"
      >
        <template v-for="item in items" :key="item.id">
          <div v-if="item.separatorBefore" class="base-menu__sep" role="separator"></div>
          <button
            type="button"
            role="menuitem"
            class="base-menu__item"
            :class="{ 'base-menu__item--danger': item.danger }"
            :disabled="Boolean(item.disabled)"
            :data-menu-item="item.id"
            tabindex="-1"
            @click="choose(item)"
          >
            <span v-if="item.icon" class="base-menu__icon" aria-hidden="true">{{ item.icon }}</span>
            <span class="base-menu__text">
              <span class="base-menu__label">{{ item.label }}</span>
              <span v-if="item.description" class="base-menu__description">{{ item.description }}</span>
            </span>
            <kbd v-if="item.shortcut" class="base-menu__shortcut">{{ item.shortcut }}</kbd>
          </button>
        </template>
      </div>
    </Transition>
  </div>
</template>

<script setup>
import { nextTick, onBeforeUnmount, onMounted, ref, useId } from 'vue'

const props = defineProps({
  items: {
    type: Array,
    default: () => [],
    validator: (list) => Array.isArray(list) && list.every((item) => item && item.id !== undefined && typeof item.label === 'string'),
  },
  label: { type: String, default: '' },
  ariaLabel: { type: String, default: '' },
  variant: {
    type: String,
    default: 'secondary',
    validator: (value) => ['secondary', 'ghost', 'icon'].includes(value),
  },
  align: {
    type: String,
    default: 'end',
    validator: (value) => ['start', 'end'].includes(value),
  },
  disabled: { type: Boolean, default: false },
})

const emit = defineEmits(['select', 'open', 'close'])

const rootRef = ref(null)
const triggerRef = ref(null)
const panelRef = ref(null)
const open = ref(false)
const menuId = `base-menu-${useId()}`

function enabledItems() {
  return Array.from(panelRef.value?.querySelectorAll('[role="menuitem"]:not(:disabled)') || [])
}

function focusAt(index) {
  const items = enabledItems()
  if (!items.length) return
  const normalized = ((index % items.length) + items.length) % items.length
  items[normalized].focus()
}

async function openMenu(focus = 'first') {
  if (props.disabled) return
  open.value = true
  emit('open')
  await nextTick()
  focusAt(focus === 'last' ? -1 : 0)
}

function closeMenu({ restoreFocus = false } = {}) {
  if (!open.value) return
  open.value = false
  emit('close')
  if (restoreFocus) triggerRef.value?.focus()
}

function toggle() {
  if (open.value) closeMenu()
  else openMenu('first')
}

function choose(item) {
  if (item.disabled) return
  emit('select', item)
  closeMenu({ restoreFocus: true })
}

function onKeydown(event) {
  if (event.key === 'Escape' && open.value) {
    event.preventDefault()
    event.stopPropagation()
    closeMenu({ restoreFocus: true })
    return
  }
  if (event.key === 'Tab' && open.value) {
    closeMenu()
    return
  }
  if (!['ArrowDown', 'ArrowUp', 'Home', 'End'].includes(event.key)) return
  event.preventDefault()
  if (!open.value) {
    openMenu(event.key === 'ArrowUp' || event.key === 'End' ? 'last' : 'first')
    return
  }
  const items = enabledItems()
  const current = items.indexOf(document.activeElement)
  if (event.key === 'Home') focusAt(0)
  else if (event.key === 'End') focusAt(-1)
  else focusAt(current + (event.key === 'ArrowDown' ? 1 : -1))
}

function onFocusOut(event) {
  if (open.value && event.relatedTarget && !rootRef.value?.contains(event.relatedTarget)) {
    closeMenu()
  }
}

function onDocumentPointer(event) {
  if (open.value && rootRef.value && !rootRef.value.contains(event.target)) closeMenu()
}

onMounted(() => document.addEventListener('mousedown', onDocumentPointer))
onBeforeUnmount(() => document.removeEventListener('mousedown', onDocumentPointer))

defineExpose({ open: openMenu, close: closeMenu })
</script>

<style scoped>
.base-menu {
  position: relative;
  display: inline-flex;
}

.base-menu__trigger {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  min-height: var(--control-height-md);
  padding: 0 var(--space-3);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-md);
  background: var(--color-bg-surface);
  color: var(--color-text-primary);
  font: inherit;
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  box-shadow: var(--shadow-xs);
  cursor: pointer;
  transition: background var(--duration-fast) var(--ease-default), border-color var(--duration-fast) var(--ease-default);
}

.base-menu__trigger:hover:not(:disabled),
.base-menu__trigger--open {
  background: var(--color-bg-hover);
}

.base-menu__trigger--ghost {
  border-color: transparent;
  background: transparent;
  box-shadow: none;
  color: var(--color-text-secondary);
}

.base-menu__trigger--icon {
  justify-content: center;
  width: var(--control-height-icon);
  min-height: var(--control-height-icon);
  padding: 0;
  border-color: transparent;
  background: transparent;
  box-shadow: none;
  color: var(--color-text-secondary);
}

.base-menu__trigger:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.base-menu__trigger:disabled {
  opacity: 0.45;
  cursor: not-allowed;
}

.base-menu__chevron {
  color: var(--color-text-tertiary);
  transition: transform var(--duration-fast) var(--ease-default);
}

.base-menu__trigger--open .base-menu__chevron {
  transform: rotate(180deg);
}

.base-menu__panel {
  position: absolute;
  top: calc(100% + var(--space-1));
  z-index: var(--z-dropdown);
  min-width: 11rem;
  max-width: min(20rem, calc(100vw - var(--space-6)));
  padding: var(--space-1);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  background: var(--color-bg-surface-raised);
  box-shadow: var(--shadow-lg);
}

.base-menu__panel--end { right: 0; }
.base-menu__panel--start { left: 0; }

.base-menu__item {
  display: flex;
  align-items: center;
  gap: var(--space-2-5);
  width: 100%;
  min-height: 2rem;
  padding: var(--space-1-5) var(--space-2-5);
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--color-text-secondary);
  font: inherit;
  font-size: var(--text-sm);
  text-align: left;
  cursor: pointer;
}

.base-menu__item:hover:not(:disabled),
.base-menu__item:focus-visible {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
  outline: none;
}

.base-menu__item--danger {
  color: var(--color-danger);
}

.base-menu__item--danger:hover:not(:disabled),
.base-menu__item--danger:focus-visible {
  background: var(--color-danger-50);
  color: var(--color-danger);
}

.base-menu__item:disabled {
  opacity: 0.45;
  cursor: not-allowed;
}

.base-menu__text {
  display: grid;
  flex: 1;
  min-width: 0;
}

.base-menu__description {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
}

.base-menu__shortcut {
  color: var(--color-text-muted);
  font-family: var(--font-sans);
  font-size: var(--text-2xs);
}

.base-menu__sep {
  height: 1px;
  margin: var(--space-1) 0;
  background: var(--color-border-subtle);
}

.base-menu-pop-enter-active,
.base-menu-pop-leave-active {
  transition: opacity var(--duration-fast) var(--ease-default), transform var(--duration-fast) var(--ease-default);
}

.base-menu-pop-enter-from,
.base-menu-pop-leave-to {
  opacity: 0;
  transform: translateY(-4px);
}
</style>
