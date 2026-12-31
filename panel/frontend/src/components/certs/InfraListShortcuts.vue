<template>
  <div class="resource-shortcuts">
    <div class="resource-shortcuts__filters" role="group" :aria-label="t('infra.common.quickFilters')">
      <button
        v-for="item in options"
        :key="item.id || item.key"
        type="button"
        class="resource-shortcuts__filter"
        :disabled="busy"
        :data-testid="prefix + '-quick-' + (item.id || item.key)"
        :data-tone="item.tone"
        :aria-pressed="values[item.key] === item.value"
        :title="item.hint || item.label"
        @click="$emit('filter', { key: item.key, value: values[item.key] === item.value ? '' : item.value })"
      >
        <span :class="item.icon" aria-hidden="true"></span>
        {{ item.label }}
      </button>
    </div>
    <div class="resource-shortcuts__result">
      <span class="resource-shortcuts__count" role="status">
        {{ total == null ? t('common.loading') : t('ui.pagination.count', { count: total }) }}
      </span>
      <div v-if="sortOptions.length" class="resource-shortcuts__sort">
        <span class="i-ph-sort-ascending" aria-hidden="true"></span>
        <BaseSelect
          size="sm"
          variant="embedded"
          align="end"
          :data-testid="prefix + '-sort'"
          :disabled="busy"
          :model-value="sort"
          :aria-label="t('ui.listMore.sort')"
          :options="sortOptions"
          @update:model-value="$emit('update:sort', $event)"
        />
      </div>
    </div>
  </div>
  <p v-if="exactLookup" class="resource-shortcuts__hint">{{ t('infra.common.lookupEveryNode') }}</p>
  <BaseCallout
    v-if="stale"
    tone="warning"
    compact
    inline-actions
    :title="t('infra.common.refreshStale')"
    :data-testid="prefix + '-stale'"
  >
    <template #actions>
      <BaseButton variant="secondary" size="sm" :loading="retrying" @click="$emit('retry')">{{ t('common.retry') }}</BaseButton>
    </template>
  </BaseCallout>
</template>

<script setup>
import { useI18n } from '../../i18n'
import BaseButton from '../base/BaseButton.vue'
import BaseCallout from '../base/BaseCallout.vue'
import BaseSelect from '../base/BaseSelect.vue'

defineProps({
  prefix: { type: String, required: true },
  values: { type: Object, required: true },
  options: { type: Array, required: true },
  total: { type: Number, default: null },
  sortOptions: { type: Array, default: () => [] },
  sort: { type: String, default: '' },
  exactLookup: Boolean,
  stale: Boolean,
  retrying: Boolean,
  busy: Boolean
})
defineEmits(['filter', 'update:sort', 'retry'])
const { t } = useI18n()
</script>

<style scoped>
.resource-shortcuts__hint { margin: 0 0 var(--space-3); font-size: var(--text-sm); color: var(--color-text-secondary); }
.resource-shortcuts ~ .base-callout { margin-bottom: var(--space-3); }
.resource-shortcuts,
.resource-shortcuts__filters,
.resource-shortcuts__result {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-2);
  min-width: 0;
}
.resource-shortcuts {
  margin-block: 0 var(--space-3-5);
  justify-content: space-between;
  container-type: inline-size;
}
.resource-shortcuts__filter {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-height: 2rem;
  min-width: 0;
  gap: var(--space-1-5);
  padding-inline: var(--space-2-5);
  border: 1px solid transparent;
  border-radius: var(--radius-control);
  background: transparent;
  color: var(--color-text-secondary);
  font: inherit;
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  line-height: 1.25;
  cursor: pointer;
  transition: background-color var(--duration-fast), border-color var(--duration-fast), color var(--duration-fast);
}
.resource-shortcuts__filter span { color: var(--color-text-tertiary); font-size: 1rem; flex-shrink: 0; }
.resource-shortcuts__filter[data-tone="danger"] span { color: var(--color-danger-text); }
.resource-shortcuts__filter[data-tone="warning"] span { color: var(--color-warning-text); }
.resource-shortcuts__filter[data-tone="info"] span { color: var(--color-info-text); }
.resource-shortcuts__filter:hover {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}
.resource-shortcuts__filter[aria-pressed=true] {
  background: var(--color-primary-subtle);
  border-color: var(--color-primary-200);
  color: var(--color-primary);
}
.resource-shortcuts__filter[aria-pressed=true] span { color: inherit; }
.resource-shortcuts__filter:focus-visible { outline: none; box-shadow: var(--shadow-focus); }
.resource-shortcuts__filter:disabled { opacity: 0.55; cursor: default; }
.resource-shortcuts__result { margin-left: auto; gap: var(--space-3); }
.resource-shortcuts__count { font-size: var(--text-xs); color: var(--color-text-secondary); font-variant-numeric: tabular-nums; }
.resource-shortcuts__sort { display: flex; align-items: center; gap: var(--space-1); color: var(--color-text-secondary); }
.resource-shortcuts__sort :deep(.base-select) { width: auto; min-width: 0; }
.resource-shortcuts__sort :deep(.base-select__trigger) {
  font-size: var(--text-sm);
  border-right: 0;
  border-radius: var(--radius-control);
  min-height: 2.125rem;
}
@container (width < 39rem) {
  .resource-shortcuts__filters { flex: 1 1 100%; gap: var(--space-1-5); }
  .resource-shortcuts__filter {
    flex: 1 0 auto;
    min-height: 2.375rem;
    padding-inline: var(--space-1-5);
    gap: var(--space-1);
    font-size: var(--text-xs);
  }
  .resource-shortcuts__result { width: 100%; justify-content: space-between; }
}
@container (width < 21.5rem) {
  .resource-shortcuts__filter span { display: none; }
}
</style>
