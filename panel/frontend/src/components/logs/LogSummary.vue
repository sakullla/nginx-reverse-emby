<template>
  <div
    v-if="showNode || total || active || autoRefresh === 'on' || autoRefresh === 'paused' || updatedAt || $slots.hint"
    class="log-summary"
    :class="{ 'log-summary--compact': compact, 'log-summary--open': expanded }"
    data-testid="logs-metrics-strip"
  >
    <div class="log-summary__context">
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
        <span class="i-ph-caret-down" aria-hidden="true"></span>
      </button>
      <span v-if="total || updatedAt" class="log-summary__count">
        {{ pageTotal != null
          ? t('logs.pageSample', { count: total, total: pageTotal })
          : t('logs.loadedCount', { count: total }) }}
      </span>
      <span v-if="matched != null && updatedAt" class="log-summary__matched">{{ t('logs.matchedCount', { count: matched }) }}</span>
      <span v-if="updatedAt" class="log-summary__updated" :title="timestampLabel" data-testid="logs-last-updated">
        <span class="i-ph-clock" aria-hidden="true"></span>
        <span>{{ t('logs.updatedAt', { time }) }}</span>
      </span>
      <button
        v-if="$slots.default"
        type="button"
        class="log-summary__toggle"
        :aria-expanded="expanded"
        :aria-controls="controlsId"
        data-testid="logs-toggle-insights"
        @click="expanded = !expanded"
      >
        {{ t('logs.insights') }}
        <span :class="expanded ? 'i-ph-caret-up' : 'i-ph-caret-down'" aria-hidden="true"></span>
      </button>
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
    </div>
    <div v-if="$slots.default" :id="controlsId" class="log-summary__controls"><slot /></div>
    <div v-if="$slots.hint" class="log-summary__hint">
      <span class="i-ph-info" aria-hidden="true"></span>
      <slot name="hint" />
    </div>
  </div>
</template>

<script setup>
import { computed, ref, useId } from 'vue'
import { useI18n } from '../../i18n'

const props = defineProps({
  compact: Boolean,
  updatedAt: { type: Number, default: 0 },
  matched: { type: Number, default: null },
  pageTotal: { type: Number, default: null },
  // The node is picked in the filter panel; its name always stays in sight.
  showNode: Boolean,
  node: { type: String, default: '' },
  total: { type: Number, default: 0 },
  active: Boolean,
  // '' | 'off' | 'on' | 'paused'
  autoRefresh: { type: String, default: '' }
})
defineEmits(['pick-node', 'toggle-auto-refresh'])
const { t, locale } = useI18n()
const controlsId = useId()
const expanded = ref(false)
const time = computed(() => new Date(props.updatedAt).toLocaleTimeString(locale.value, { hourCycle: 'h23' }))
const timestampLabel = computed(() => new Date(props.updatedAt).toLocaleString(locale.value, { timeZoneName: 'short' }))
</script>

<style scoped>
.log-summary {
  container: log-summary / inline-size;
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1) var(--space-3);
  min-width: 0;
  padding-block: 0;
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  font-variant-numeric: tabular-nums;
}
.log-summary__context, .log-summary__controls, .log-summary__hint, .log-summary__updated {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1-5) var(--space-2);
  min-width: 0;
}
.log-summary__context { flex: 1 1 auto; }
.log-summary__controls, .log-summary__hint { flex: 1 0 100%; }
@container log-summary (min-width: 50rem) {
  .log-summary--compact .log-summary__context { flex-basis: auto; }
  .log-summary--compact .log-summary__controls { flex: 0 1 auto; }
  .log-summary--compact .log-summary__updated { margin-inline: var(--space-2) 0; }
}
.log-summary__controls:not(:has(> *)) { display: none; }
.log-summary .log-summary__toggle { display: none; }
.log-summary__matched { font-weight: var(--font-semibold); color: var(--color-primary); }
.log-summary__count { font-weight: var(--font-medium); }
.log-summary__updated { margin-inline-start: auto; gap: var(--space-1); }
.log-summary__updated > span:first-child, .log-summary__hint > span:first-child { flex-shrink: 0; font-size: 0.9375rem; }
.log-summary__hint { flex-wrap: nowrap; color: var(--color-text-secondary); }

.log-summary :deep(button),
.log-summary button {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  min-width: 0;
  margin: 0;
  min-height: 2rem;
  padding: 0.25rem var(--space-2-5);
  border: 1px solid transparent;
  border-radius: var(--radius-control);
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
  padding-inline-start: 0;
  box-shadow: none;
  font-weight: var(--font-semibold);
}

.log-summary .log-summary__node:hover {
  border-color: var(--color-border-strong);
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}

.log-summary__node [aria-hidden] {
  flex-shrink: 0;
  color: var(--color-text-secondary);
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
  color: var(--color-warning-text);
  font-weight: var(--font-semibold);
}

.log-summary :deep(button[data-tone="danger"]) {
  color: var(--color-danger-text);
  font-weight: var(--font-semibold);
}

.log-summary :deep(button[aria-pressed="true"]),
.log-summary :deep(button[data-active="true"]) {
  box-shadow: inset 0 0 0 1px currentColor;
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

@container log-summary (max-width: 34rem) {
  .log-summary__context, .log-summary__controls { gap: var(--space-1-5); }
  .log-summary__node { padding-inline: 0; }
  .log-summary__updated { order: 2; font-size: var(--text-xs); }
  .log-summary:has(.log-summary__controls > *) .log-summary__toggle {
    display: inline-flex;
    min-height: 2.75rem;
    padding-inline: 0;
    margin-inline-start: auto;
    color: var(--color-primary);
  }
  .log-summary:has(.log-summary__controls > *):not(.log-summary--open) .log-summary__updated,
  .log-summary:not(.log-summary--open) .log-summary__controls { display: none; }
  .log-summary--open .log-summary__controls { padding-bottom: var(--space-2); }
  .log-summary .log-summary__node { min-height: 2.75rem; }
}
@container log-summary (max-width: 21rem) {
  .log-summary__count { font-size: 0.6875rem; }
  .log-summary__updated > span:first-child { display: none; }
  .log-summary__controls > :deep(button:not(.logs-order)) { flex: auto; justify-content: center; }
}
@media (pointer: coarse) {
  .log-summary :deep(button),
  .log-summary button { min-height: 2.25rem; }
}
</style>
