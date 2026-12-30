<template>
  <div class="view-toggle" role="group" :aria-label="t('common.switchLayout')">
    <button
      type="button"
      class="view-toggle__btn"
      :class="{ active: view === 'list' }"
      :title="t('common.listView')"
      :aria-label="t('common.listView')"
      :aria-pressed="view === 'list'"
      :data-testid="testPrefix ? testPrefix + '-list' : undefined"
      @click="$emit('update:view', 'list')"
    >
      <span class="i-ph-list-bullets" aria-hidden="true"></span>
    </button>
    <button
      type="button"
      class="view-toggle__btn"
      :class="{ active: view === cardValue }"
      :title="t('common.cardView')"
      :aria-label="t('common.cardView')"
      :aria-pressed="view === cardValue"
      :data-testid="testPrefix ? testPrefix + '-cards' : undefined"
      @click="$emit('update:view', cardValue)"
    >
      <span class="i-ph-squares-four" aria-hidden="true"></span>
    </button>
  </div>
</template>

<script setup>
import { useI18n } from '../../i18n'

defineProps({
  view: { type: String, required: true },
  cardValue: { type: String, default: 'card' },
  testPrefix: { type: String, default: '' }
})
defineEmits(['update:view'])

const { t } = useI18n()
</script>

<style scoped>
.view-toggle {
  display: inline-flex;
  flex-shrink: 0;
  gap: 2px;
  padding: 3px;
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-control);
  background: var(--color-bg-subtle);
}
.view-toggle__btn {
  display: grid;
  place-items: center;
  width: 2.125rem;
  height: calc(var(--control-height-md) - 8px);
  padding: 0;
  border: 0;
  border-radius: calc(var(--radius-control) - 2px);
  background: transparent;
  color: var(--color-text-secondary);
  font-size: 1rem;
  cursor: pointer;
  transition: color var(--duration-fast), background-color var(--duration-fast);
}
.view-toggle__btn:hover { color: var(--color-text-primary); }
.view-toggle__btn.active {
  background: var(--color-segment-active-bg, var(--color-bg-surface));
  color: var(--color-primary);
  box-shadow: 0 0 0 1px var(--color-primary-200), var(--shadow-xs);
}
.view-toggle__btn:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}
@media (max-width: 640px), (pointer: coarse) {
  .view-toggle { padding: 1px; gap: 0; }
  .view-toggle__btn {
    width: 2.25rem;
    height: 2.25rem;
    font-size: 1.125rem;
    border-radius: var(--radius-control);
  }
}
</style>
