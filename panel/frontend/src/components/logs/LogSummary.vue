<template>
  <div v-if="showNode || total || active || autoRefresh === 'on' || autoRefresh === 'paused' || $slots.hint" class="log-summary" data-testid="logs-metrics-strip">
    <button
      v-if="showNode"
      type="button"
      class="log-summary__node"
      :title="t('logs.switchNode')"
      :aria-label="node ? t('logs.currentNode', { name: node }) : t('logs.pickNode')"
      aria-haspopup="dialog"
      data-testid="logs-current-node"
      @click="$emit('pick-node')"
    >
      <span class="i-ph-hard-drives" aria-hidden="true"></span>
      <span class="log-summary__name">{{ node || t('logs.pickNode') }}</span>
    </button>
    <span v-if="total">{{ t('ui.pagination.count', { count: total }) }}</span>
    <slot />
    <button
      v-if="autoRefresh === 'on' || autoRefresh === 'paused'"
      type="button"
      :data-state="autoRefresh"
      :title="t(autoRefresh === 'on' ? 'logs.pauseRefresh' : 'logs.startRefresh')"
      data-testid="logs-auto-refresh-toggle"
      @click="$emit('toggle-auto-refresh')"
    >
      <span :class="autoRefresh === 'on' ? 'i-ph-pause' : 'i-ph-play'" aria-hidden="true"></span>
      {{ t(autoRefresh === 'on' ? 'logs.autoRefreshOn' : 'logs.autoRefreshPaused') }}
    </button>
    <slot name="hint" />
  </div>
</template>

<script setup>
import { useI18n } from '../../i18n'

// One line above the records: the node they come from, how many there are and
// anything out of the ordinary (errors, a running or paused auto-refresh).
defineProps({
  // The node is picked in the filter panel; its name always stays in sight.
  showNode: Boolean,
  node: { type: String, default: '' },
  total: { type: Number, default: 0 },
  active: Boolean,
  // '' | 'off' | 'on' | 'paused'
  autoRefresh: { type: String, default: '' }
})
defineEmits(['pick-node', 'toggle-auto-refresh'])
const { t } = useI18n()
</script>

<style scoped>
.log-summary {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1-5) var(--space-3);
  min-height: 1.75rem;
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  font-variant-numeric: tabular-nums;
}

.log-summary :deep(button),
.log-summary button {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  min-width: 0;
  margin: 0;
  padding: 0.1875rem 0.5625rem;
  border: 1px solid transparent;
  border-radius: var(--radius-full);
  background: transparent;
  color: inherit;
  font: inherit;
  font-weight: var(--font-medium);
  cursor: pointer;
  transition:
    background-color var(--duration-fast) var(--ease-default),
    border-color var(--duration-fast) var(--ease-default),
    color var(--duration-fast) var(--ease-default);
}

.log-summary .log-summary__node {
  max-width: 100%;
  color: var(--color-text-primary);
  background: var(--color-bg-surface);
  border-color: var(--color-border-default);
  box-shadow: var(--shadow-xs);
  font-weight: var(--font-semibold);
}

.log-summary .log-summary__node:hover {
  border-color: var(--color-border-strong);
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}

.log-summary__node [aria-hidden] {
  flex-shrink: 0;
  color: var(--color-primary);
}

.log-summary__name { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }

.log-summary button[data-state="on"] {
  border-color: var(--color-primary-200);
  background: var(--color-primary-50);
  color: var(--color-primary);
  font-weight: var(--font-semibold);
}

.log-summary button[data-state="paused"] {
  border-color: var(--color-warning-border);
  background: var(--color-warning-50);
  color: var(--color-warning-text);
  font-weight: var(--font-semibold);
}

.log-summary :deep(button[data-tone="warning"]) {
  border-color: var(--color-warning-border);
  background: var(--color-warning-50);
  color: var(--color-warning-text);
  font-weight: var(--font-semibold);
}

.log-summary :deep(button[data-tone="danger"]) {
  border-color: var(--color-danger-border);
  background: var(--color-danger-50);
  color: var(--color-danger-text);
  font-weight: var(--font-semibold);
}

.log-summary :deep(button[aria-pressed="true"]),
.log-summary :deep(button[data-active="true"]) {
  padding-inline: var(--space-2-5);
  font-weight: var(--font-semibold);
}

.log-summary :deep(button[data-tone="danger"][aria-pressed="true"]),
.log-summary :deep(button[data-tone="danger"][data-active="true"]) {
  border-color: var(--color-danger-border);
  background: var(--color-danger-soft);
}

.log-summary :deep(button[data-tone="warning"][aria-pressed="true"]),
.log-summary :deep(button[data-tone="warning"][data-active="true"]) {
  border-color: var(--color-warning-border);
  background: var(--color-warning-soft);
}

.log-summary :deep(button:hover),
.log-summary button:hover { background: var(--color-bg-hover); }

.log-summary :deep(button[data-tone="danger"]:hover) {
  background: var(--color-danger-soft);
}

.log-summary :deep(button[data-tone="warning"]:hover) {
  background: var(--color-warning-soft);
}

.log-summary :deep(button:focus-visible),
.log-summary button:focus-visible {
  outline: 2px solid var(--color-focus-ring);
  outline-offset: 1px;
}

@media (max-width: 640px) {
  .log-summary { column-gap: var(--space-2-5); }
}

@media (pointer: coarse) {
  .log-summary :deep(button),
  .log-summary button { min-height: 2.25rem; }
}
</style>
