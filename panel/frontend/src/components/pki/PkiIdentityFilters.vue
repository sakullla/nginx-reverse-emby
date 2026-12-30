<template>
  <div class="identity-filters" role="group" :aria-label="t('infra.pki.identityGroupAria')">
    <button
      v-for="item in groups"
      :key="item.id"
      class="identity-filter"
      type="button"
      :data-test="'identity-filter-' + item.id"
      :class="'identity-filter--' + item.id"
      :aria-pressed="modelValue === item.id"
      :title="item.hint || item.label"
      @click="$emit('update:modelValue', modelValue === item.id ? 'all' : item.id)"
    >
      <span class="identity-filter__icon" :class="item.icon" aria-hidden="true"></span>
      <span>{{ item.label }}</span>
      <strong>{{ counts[item.id] }}</strong>
    </button>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { useI18n } from '../../i18n'

defineProps({
  counts: { type: Object, required: true },
  modelValue: { type: String, default: 'all' }
})
defineEmits(['update:modelValue'])
const { t } = useI18n()
const groups = computed(() => [
  { id: 'all', label: t('infra.pki.allIdentities'), icon: 'i-ph-identification-card-duotone' },
  { id: 'attention', label: t('infra.pki.attentionGroup'), icon: 'i-ph-warning-circle-duotone', hint: t('infra.pki.attentionHint') },
  { id: 'rotating', label: t('infra.pki.rotationGroup'), icon: 'i-ph-arrows-clockwise', hint: t('infra.pki.rotationHint') },
  { id: 'revoked', label: t('infra.pki.revokedGroup'), icon: 'i-ph-prohibit' }
])
</script>

<style scoped>
.identity-filters {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  min-width: 0;
  gap: var(--space-2-5);
}
.identity-filter {
  --icon: var(--color-text-secondary);
  display: flex;
  align-items: center;
  gap: var(--space-2);
  min-width: 0;
  min-height: 3.75rem;
  padding: var(--space-2-5) var(--space-4);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  color: var(--color-text-secondary);
  background: var(--color-bg-surface);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  text-align: left;
  box-shadow: var(--shadow-surface);
  cursor: pointer;
  transition: background var(--duration-fast), border-color var(--duration-fast);
}
.identity-filter--attention { --icon: var(--color-warning-text); }
.identity-filter--rotating { --icon: var(--color-info-text); }
.identity-filter--revoked { --icon: var(--color-danger-text); }
.identity-filter__icon { flex-shrink: 0; font-size: 1.25rem; color: var(--icon); }
.identity-filter strong {
  margin-left: auto;
  color: var(--color-text-primary);
  font-size: var(--text-xl);
  font-weight: var(--font-semibold);
  line-height: 1.25;
  font-variant-numeric: tabular-nums;
}
.identity-filter:hover { border-color: var(--color-primary-300); }
.identity-filter[aria-pressed=true] {
  border-color: var(--color-primary);
  color: var(--color-primary);
  background: var(--color-primary-subtle);
}
.identity-filter[aria-pressed=true] strong { color: inherit; }
.identity-filter--all[aria-pressed=true] { --icon: currentColor; }
.identity-filter:focus-visible { outline: none; box-shadow: var(--shadow-focus); }
@media (max-width: 810px) {
  .identity-filters { grid-template-columns: repeat(2, minmax(0, 1fr)); gap: var(--space-2); }
  .identity-filter { min-height: 2.875rem; padding: var(--space-2) var(--space-2-5); gap: var(--space-1-5); font-size: var(--text-xs); }
  .identity-filter strong { font-size: var(--text-lg); }
  .identity-filter__icon { font-size: 1rem; }
}
@media (max-width: 360px) {
  .identity-filter { padding-inline: var(--space-2); }
}
</style>
