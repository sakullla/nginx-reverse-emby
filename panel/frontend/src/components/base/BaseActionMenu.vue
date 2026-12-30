<template>
  <div
    v-if="hasItems"
    ref="rootRef"
    class="base-action-menu"
    @keydown="onKeydown"
    @focusout="onFocusOut"
  >
    <BaseIconButton
      ref="triggerRef"
      class="base-action-menu__trigger"
      :title="triggerLabel"
      :aria-controls="open ? menuId : undefined"
      :aria-expanded="open ? 'true' : 'false'"
      aria-haspopup="menu"
      @click="toggle"
    >
      <svg width="15" height="15" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true">
        <circle cx="5" cy="12" r="2" />
        <circle cx="12" cy="12" r="2" />
        <circle cx="19" cy="12" r="2" />
      </svg>
    </BaseIconButton>

    <Teleport to="body">
      <div
        v-if="open"
        :id="menuId"
        :aria-label="triggerLabel"
        ref="panelRef"
        class="base-action-menu__panel"
        role="menu"
        data-testid="base-action-menu-panel"
        :style="panelStyle"
        @keydown="onKeydown"
        @focusout="onFocusOut"
      >
        <button
          v-for="item in items"
          :key="item.id"
          type="button"
          role="menuitem"
          class="base-action-menu__item"
          :class="`base-action-menu__item--${item.tone || 'default'}`"
          tabindex="-1"
          :disabled="!!item.disabled"
          :data-testid="`base-action-menu-item-${item.id}`"
          @click.stop="choose(item)"
        >
          <span v-if="item.iconClass" :class="item.iconClass" aria-hidden="true"></span>
          {{ item.label }}
        </button>
      </div>
    </Teleport>
  </div>
</template>

<script setup>
import { computed, ref, useId } from 'vue'
import { useActionMenu } from '../../composables/useActionMenu'
import { useI18n } from '../../i18n'
import BaseIconButton from './BaseIconButton.vue'

const props = defineProps({
  items: {
    type: Array,
    default: () => [],
    validator: (list) =>
      Array.isArray(list) &&
      list.every(
        (item) =>
          item &&
          typeof item === 'object' &&
          (typeof item.id === 'string' || typeof item.id === 'number') &&
          typeof item.label === 'string',
      ),
  },
  // Trigger title / accessible name; defaults to the localized "More actions".
  label: { type: String, default: '' },
})

const emit = defineEmits(['select', 'open', 'close'])

const { t } = useI18n()
const triggerLabel = computed(() => props.label || t('common.moreActions'))

const rootRef = ref(null)
const triggerRef = ref(null)
const panelRef = ref(null)
const menuId = `action-menu-${useId()}`
const hasItems = computed(() => props.items.length > 0)
const { open, panelStyle, toggle, choose, onKeydown, onFocusOut } = useActionMenu({
  root: rootRef,
  trigger: triggerRef,
  panel: panelRef,
  props,
  emit,
  teleported: true
})
</script>

<style scoped>
.base-action-menu {
  position: relative;
  display: inline-flex;
  flex-shrink: 0;
}
</style>

<!-- Panel is teleported to body; keep unscoped panel styles under a stable class prefix -->
<style>
.base-action-menu__panel {
  box-sizing: border-box;
  position: fixed;
  z-index: var(--z-popover, 1000);
  min-width: 10rem;
  max-width: min(21rem, calc(100vw - 1rem));
  width: max-content;
  overflow-y: auto;
  overscroll-behavior: contain;
  padding: var(--space-1-5);
  background: var(--color-bg-surface-raised);
  border: 0;
  border-radius: var(--radius-lg);
  box-shadow: var(--shadow-popover);
  display: flex;
  flex-direction: column;
  gap: var(--space-0-5);
}

.base-action-menu__item {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  width: 100%;
  flex-shrink: 0;
  overflow-wrap: anywhere;
  text-align: left;
  border: none;
  background: transparent;
  color: var(--color-text-primary);
  font: inherit;
  font-size: var(--text-sm);
  line-height: 1.35;
  padding: var(--space-2) var(--space-2-5);
  border-radius: var(--radius-sm);
  cursor: pointer;
  transition: background var(--duration-fast) var(--ease-default), color var(--duration-fast) var(--ease-default);
}

.base-action-menu__item > [aria-hidden] { flex-shrink: 0; font-size: 1rem; }

.base-action-menu__item:hover:not(:disabled),
.base-action-menu__item:focus-visible:not(:disabled) {
  background: var(--color-bg-hover);
  outline: none;
}

.base-action-menu__item:disabled {
  opacity: 0.48;
  cursor: not-allowed;
}

.base-action-menu__item--danger {
  color: var(--color-danger);
}

.base-action-menu__item--danger:hover:not(:disabled),
.base-action-menu__item--danger:focus-visible:not(:disabled) {
  background: var(--color-danger-50);
  color: var(--color-danger);
}

.base-action-menu__item--warning {
  color: var(--color-warning);
}

.base-action-menu__item--success {
  color: var(--color-success);
}

@media (max-width: 640px), (pointer: coarse) {
  .base-action-menu__item { min-height: 2.625rem; }
}

.base-action-menu__item--primary {
  color: var(--color-primary);
}
</style>
