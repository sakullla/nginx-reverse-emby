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
  gap: var(--space-1) var(--space-4);
  min-height: 1.5rem;
  color: var(--color-text-muted);
  font-size: var(--text-xs);
  font-variant-numeric: tabular-nums;
}

.log-summary :deep(button),
.log-summary button {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  min-width: 0;
  margin: calc(-1 * var(--space-1));
  padding: var(--space-1);
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  color: inherit;
  font: inherit;
  font-weight: var(--font-medium);
  cursor: pointer;
}

.log-summary .log-summary__node { max-width: 100%; color: var(--color-text-primary); }
.log-summary__node [aria-hidden] { flex-shrink: 0; color: var(--color-text-muted); }
.log-summary__name { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.log-summary button[data-state="on"] { color: var(--color-primary); }
.log-summary button[data-state="paused"],
.log-summary :deep([data-tone="warning"]) { color: var(--color-warning-text); }
.log-summary :deep([data-tone="danger"]) { color: var(--color-danger-text); }

.log-summary :deep(button[aria-pressed="true"]),
.log-summary :deep(button[data-active="true"]) {
  padding-inline: var(--space-2);
  font-weight: var(--font-semibold);
}

.log-summary :deep(button[data-tone="danger"][aria-pressed="true"]),
.log-summary :deep(button[data-tone="danger"][data-active="true"]) {
  background: var(--color-danger-50, color-mix(in srgb, var(--color-danger) 12%, transparent));
}

.log-summary :deep(button[data-tone="warning"][aria-pressed="true"]),
.log-summary :deep(button[data-tone="warning"][data-active="true"]) {
  background: var(--color-warning-50, color-mix(in srgb, var(--color-warning) 14%, transparent));
}

.log-summary :deep(button:hover),
.log-summary button:hover { background: var(--color-bg-hover); }

.log-summary :deep(button[data-tone="danger"][aria-pressed="true"]:hover),
.log-summary :deep(button[data-tone="danger"][data-active="true"]:hover) {
  background: var(--color-danger-100, color-mix(in srgb, var(--color-danger) 18%, transparent));
}

.log-summary :deep(button[data-tone="warning"][aria-pressed="true"]:hover),
.log-summary :deep(button[data-tone="warning"][data-active="true"]:hover) {
  background: var(--color-warning-100, color-mix(in srgb, var(--color-warning) 20%, transparent));
}

.log-summary :deep(button:focus-visible),
.log-summary button:focus-visible {
  outline: 2px solid var(--color-focus-ring);
  outline-offset: 1px;
}

@media (max-width: 640px) {
  .log-summary { column-gap: var(--space-3); }
}

@media (pointer: coarse) {
  .log-summary :deep(button),
  .log-summary button { min-height: 2.25rem; }
}
</style>
