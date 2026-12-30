<template>
  <div class="node-states" role="group" :aria-label="t('agents.filter.statusLabel')">
    <button
      v-for="item in options"
      :key="item.key"
      type="button"
      class="node-states__option"
      :data-tone="item.tone"
      :data-testid="'agents-status-' + item.key"
      :aria-pressed="modelValue === item.value ? 'true' : 'false'"
      :title="item.hint"
      @click="$emit('update:modelValue', item.value === modelValue ? '' : item.value)"
    >
      <span class="node-states__label">{{ item.label }}</span>
      <strong class="node-states__value">{{ item.total }}</strong>
    </button>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { useI18n } from '../../i18n'
import { nodeStatusTone, statusTone } from '../../utils/statusSemantics'

const props = defineProps({
  modelValue: { type: String, required: true },
  counts: { type: Object, required: true }
})
defineEmits(['update:modelValue'])
const { t } = useI18n()

// Labels match the status shown on each node, except 'online': that facet holds
// only online nodes that are in sync, so it reads "Synced". It adds up to the
// total with syncing, sync failed and offline; 'upgrade' can overlap them, so
// each count comes directly from the matching facet.
const options = computed(() => [
  { key: 'all', label: t('agents.filter.all') },
  { key: 'online', label: t('agents.status.synced'), hint: t('agents.status.syncedHint') },
  { key: 'offline', label: t('agents.status.offline') },
  { key: 'failed', label: t('agents.status.failed') },
  { key: 'pending', label: t('agents.status.pending') },
  { key: 'upgrade', label: t('agents.status.needsUpgrade'), hint: t('agents.card.upgradeHint') }
].map((item) => {
  const total = props.counts[item.key]
  const tone = item.key === 'upgrade' ? statusTone('needs_upgrade') : nodeStatusTone(item.key)
  return {
    ...item,
    value: item.key === 'all' ? '' : item.key,
    total: Number.isFinite(total) ? total : '—',
    // Only problems that exist are coloured.
    tone: total > 0 && ['danger', 'warning'].includes(tone) ? tone : undefined
  }
}))
</script>

<style scoped>
.node-states {
  display: inline-flex;
  flex: none;
  gap: 2px;
  padding: 3px;
  max-width: 100%;
  box-sizing: border-box;
  border: 1px solid transparent;
  border-radius: var(--radius-control);
  background: var(--color-segment-bg, var(--color-bg-sunken));
}

.node-states__option {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: var(--space-1-5);
  min-width: 0;
  min-height: calc(var(--control-height-md) - 8px);
  padding: 0 var(--space-2-5);
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--color-text-secondary);
  font: inherit;
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  white-space: nowrap;
  cursor: pointer;
  transition: background-color var(--duration-fast), color var(--duration-fast), box-shadow var(--duration-fast);
}
.node-states__option:hover { color: var(--color-text-primary); }
.node-states__option[aria-pressed="true"] {
  background: var(--color-segment-active-bg, var(--color-bg-surface));
  color: var(--color-text-primary);
  font-weight: var(--font-semibold);
  box-shadow: var(--shadow-sm), 0 0 0 1px var(--color-segment-active-border);
}
.node-states__option:focus-visible { outline: 2px solid var(--color-focus-ring); outline-offset: 0; }

.node-states__value {
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  font-variant-numeric: tabular-nums;
}
.node-states__option[data-tone] .node-states__value { font-weight: var(--font-semibold); }
.node-states__option[data-tone="danger"] .node-states__value { color: var(--color-danger-text); }
.node-states__option[data-tone="warning"] .node-states__value { color: var(--color-warning-text); }

@media (max-width: 640px) {
  .node-states {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
  }
  .node-states__option {
    min-height: 2.25rem;
    padding: 0 var(--space-1);
    white-space: normal;
    line-height: 1.2;
  }
}
@media (pointer: coarse) {
  .node-states__option { min-height: 2.25rem; }
}
</style>
