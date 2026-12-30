<template>
  <div class="node-states" role="group" :aria-label="t('agents.filter.statusLabel')">
    <button
      v-for="item in options"
      :key="item.key"
      type="button"
      class="node-states__option"
      :data-tone="item.tone"
      :data-testid="'agents-status-' + item.key"
      :aria-pressed="modelValue === item.value"
      :title="item.hint"
      @click="$emit('update:modelValue', item.value === modelValue ? '' : item.value)"
    >
      <span class="node-states__glyph" aria-hidden="true"><span :class="item.icon"></span></span>
      <span class="node-states__label">{{ item.label }}</span>
      <strong class="node-states__value">{{ item.total }}</strong>
    </button>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { useI18n } from '../../i18n'

const props = defineProps({
  modelValue: { type: String, required: true },
  counts: { type: Object, required: true }
})
defineEmits(['update:modelValue'])
const { t } = useI18n()

// The API's 'online' filter means fully in sync. 'upgrade' can overlap
// other states, so each count comes directly from the matching facet.
const options = computed(() => [
  { key: 'all', label: t('agents.filter.all'), icon: 'i-ph-hard-drives', tone: 'primary' },
  { key: 'online', label: t('agents.filter.synced'), hint: t('agents.status.synced'), icon: 'i-ph-check-circle', tone: 'success' },
  { key: 'pending', label: t('agents.status.pending'), icon: 'i-ph-arrows-clockwise', tone: 'warning' },
  { key: 'failed', label: t('agents.filter.failed'), icon: 'i-ph-warning-circle', tone: 'danger' },
  { key: 'offline', label: t('agents.status.offline'), icon: 'i-ph-plugs', tone: 'neutral' },
  { key: 'upgrade', label: t('agents.filter.upgrade'), hint: t('agents.card.upgradeHint'), icon: 'i-ph-arrow-circle-up', tone: 'warning' }
].map(item => ({
  ...item,
  value: item.key === 'all' ? '' : item.key,
  total: Number.isFinite(props.counts[item.key]) ? props.counts[item.key] : '—'
})))
</script>

<style scoped>
.node-states {
  container: node-states / inline-size;
  display: grid;
  grid-template-columns: repeat(6, minmax(0, 1fr));
  gap: var(--space-1);
  padding: var(--space-1);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-xl);
  background: var(--color-bg-surface);
  box-shadow: var(--shadow-surface);
}

.node-states__option {
  --tone: var(--color-primary);
  --tint: var(--color-primary-subtle);
  display: grid;
  grid-template-columns: auto minmax(0, 1fr);
  align-items: center;
  gap: 1px var(--space-3);
  padding: var(--space-2-5) clamp(0.5rem, 1.6cqi, 1.5rem);
  min-width: 0;
  border: 0;
  border-radius: var(--radius-lg);
  background: transparent;
  color: var(--color-text-secondary);
  font: inherit;
  font-size: var(--text-sm);
  line-height: 1.3;
  text-align: left;
  cursor: pointer;
  transition: background-color var(--duration-fast), box-shadow var(--duration-fast);
}
.node-states__option[data-tone="success"] { --tone: var(--color-success-text); --tint: var(--color-success-soft); }
.node-states__option[data-tone="warning"] { --tone: var(--color-warning-text); --tint: var(--color-warning-soft); }
.node-states__option[data-tone="danger"] { --tone: var(--color-danger-text); --tint: var(--color-danger-soft); }
.node-states__option[data-tone="neutral"] { --tone: var(--color-text-secondary); --tint: var(--color-bg-subtle); }
.node-states__option:hover { background: var(--color-bg-subtle); }
.node-states__option[aria-pressed="true"] {
  color: var(--color-primary);
  background: var(--color-primary-subtle);
  box-shadow: inset 0 0 0 1px var(--color-primary-200);
}
.node-states__option:focus-visible { outline: 2px solid var(--color-focus-ring); outline-offset: -2px; }

.node-states__glyph {
  grid-row: 1 / span 2;
  display: grid;
  place-items: center;
  width: 2.125rem;
  height: 2.125rem;
  border-radius: var(--radius-md);
  background: var(--tint);
  color: var(--tone);
  font-size: 1.25rem;
}
.node-states__option[aria-pressed="true"] .node-states__glyph { background: var(--color-bg-surface); }
.node-states__label { font-size: var(--text-xs); font-weight: var(--font-medium); }
.node-states__value {
  font-size: var(--text-xl);
  font-weight: var(--font-display);
  font-variant-numeric: tabular-nums;
  letter-spacing: var(--tracking-tight);
  line-height: 1.15;
  color: var(--color-text-primary);
}
.node-states__option[aria-pressed="true"] .node-states__value { color: inherit; }

@container node-states (width < 56rem) {
  .node-states__option { column-gap: var(--space-2); padding-inline: var(--space-2); }
  .node-states__glyph { width: 1.75rem; height: 1.75rem; font-size: 1.125rem; }
}

@container node-states (width < 45rem) {
  .node-states__option {
    grid-column: span 2;
    grid-template-columns: auto auto;
    justify-content: center;
    min-height: 2.375rem;
    gap: var(--space-2);
    padding: var(--space-1);
  }
  .node-states__glyph { display: none; }
  .node-states__label { overflow-wrap: anywhere; }
  .node-states__value { font-size: var(--text-base); color: var(--tone); }
}
@container node-states (width < 25rem) {
  .node-states__option {
    grid-template-columns: minmax(0, 1fr);
    justify-content: stretch;
    text-align: center;
    gap: 2px;
    padding-inline: 2px;
    min-height: 2.75rem;
  }
}
</style>
