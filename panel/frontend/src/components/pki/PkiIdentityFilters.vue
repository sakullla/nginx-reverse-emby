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
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  width: fit-content;
  max-width: 100%;
  gap: var(--space-1);
  padding: var(--space-1);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
}
.identity-filter {
  --icon: var(--color-text-secondary);
  display: flex;
  align-items: center;
  gap: var(--space-2);
  min-width: 0;
  min-height: 2.5rem;
  padding: var(--space-1-5) var(--space-3);
  border: 1px solid transparent;
  border-radius: var(--radius-md);
  color: var(--color-text-secondary);
  background: transparent;
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  text-align: left;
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
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  line-height: 1.25;
  font-variant-numeric: tabular-nums;
}
.identity-filter:hover { border-color: var(--color-primary-300); }
.identity-filter[aria-pressed=true] {
  border-color: var(--color-border-default);
  color: var(--color-primary);
  background: var(--color-bg-surface);
  box-shadow: var(--shadow-surface);
}
.identity-filter[aria-pressed=true] strong { color: inherit; }
.identity-filter--all[aria-pressed=true] { --icon: currentColor; }
.identity-filter:focus-visible { outline: none; box-shadow: var(--shadow-focus); }
@media (max-width: 640px) {
  .identity-filters { display: grid; width: 100%; grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .identity-filter { min-height: 2.75rem; padding: var(--space-2); gap: var(--space-1-5); }
  .identity-filter__icon { font-size: 1rem; }
}
</style>
