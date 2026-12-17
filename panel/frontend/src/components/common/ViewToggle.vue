<template>
  <div class="view-toggle">
    <button
      type="button"
      class="view-toggle__btn"
      :class="{ active: view === 'card' }"
      :title="t('common.cardView')"
      :aria-label="t('common.cardView')"
      :aria-pressed="view === 'card'"
      @click="$emit('update:view', 'card')"
    >
      <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
        <rect x="3" y="3" width="7" height="7" rx="1"/>
        <rect x="14" y="3" width="7" height="7" rx="1"/>
        <rect x="3" y="14" width="7" height="7" rx="1"/>
        <rect x="14" y="14" width="7" height="7" rx="1"/>
      </svg>
    </button>
    <button
      type="button"
      class="view-toggle__btn"
      :class="{ active: view === 'list' }"
      :title="t('common.listView')"
      :aria-label="t('common.listView')"
      :aria-pressed="view === 'list'"
      @click="$emit('update:view', 'list')"
    >
      <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
        <line x1="8" y1="6" x2="21" y2="6"/>
        <line x1="8" y1="12" x2="21" y2="12"/>
        <line x1="8" y1="18" x2="21" y2="18"/>
        <line x1="3" y1="6" x2="3.01" y2="6"/>
        <line x1="3" y1="12" x2="3.01" y2="12"/>
        <line x1="3" y1="18" x2="3.01" y2="18"/>
      </svg>
    </button>
  </div>
</template>

<script setup>
import { useI18n } from '../../i18n'

defineProps({
  view: { type: String, required: true }
})
defineEmits(['update:view'])

const { t } = useI18n()
</script>

<style scoped>
.view-toggle {
  display: inline-flex;
  align-items: center;
  gap: var(--space-0-5);
  min-height: 34px;
  background: var(--color-bg-subtle);
  border-radius: var(--radius-md);
  padding: var(--space-1);
  border: var(--border-width-thin) solid var(--color-border-subtle);
  box-sizing: border-box;
}
.view-toggle__btn {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 28px;
  height: 28px;
  border-radius: var(--radius-sm);
  border: none;
  background: transparent;
  color: var(--color-text-tertiary);
  cursor: pointer;
  transition: background var(--duration-fast) var(--ease-default),
              color var(--duration-fast) var(--ease-default),
              box-shadow var(--duration-fast) var(--ease-default);
}
.view-toggle__btn:hover {
  color: var(--color-text-primary);
  background: color-mix(in srgb, var(--color-bg-hover) 70%, transparent);
}
.view-toggle__btn:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}
.view-toggle__btn.active {
  background: var(--color-bg-surface);
  color: var(--color-primary);
  box-shadow: var(--shadow-sm);
}
</style>
