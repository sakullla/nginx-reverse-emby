<template>
  <!-- Nothing to do: crisp calibrated neutral status strip. -->
  <div v-if="clear" class="attention-clear" data-testid="attention-clear" role="status">
    <span class="attention-clear__dot" aria-hidden="true"></span>
    <div class="attention-clear__copy">
      <span class="attention-clear__title">{{ t('overview.attentionList.clear') }}</span>
      <span class="attention-clear__desc">{{ t('overview.attentionList.clearDesc') }}</span>
    </div>
    <RouterLink to="/notifications" class="attention-clear__link" data-testid="attention-alerts-link">
      <span>{{ t('overview.attentionList.alertsLink') }}</span>
      <span class="i-ph-arrow-right" aria-hidden="true"></span>
    </RouterLink>
  </div>

  <section v-else class="attention-list" data-testid="attention-list" :aria-labelledby="headingId">
    <header class="attention-list__header">
      <div class="attention-list__heading">
        <h2 :id="headingId">{{ t('overview.attentionList.title') }}</h2>
        <span
          v-if="items.length"
          class="attention-list__count tabular-nums"
          :class="hasDangerItem ? 'attention-list__count--danger' : 'attention-list__count--warning'"
          aria-hidden="true"
        >{{ items.length }}</span>
      </div>
      <RouterLink to="/notifications" class="attention-list__alerts-link" data-testid="attention-alerts-link">
        <span>{{ t('overview.attentionList.alertsLink') }}</span>
        <span class="i-ph-arrow-right" aria-hidden="true"></span>
      </RouterLink>
    </header>

    <div v-if="error" class="attention-callout attention-callout--danger" data-testid="attention-error" role="alert">
      <span class="attention-callout__dot attention-callout__dot--danger" aria-hidden="true"></span>
      <div class="attention-row__text">
        <strong class="attention-row__title">{{ t('overview.attentionList.error') }}</strong>
        <span class="attention-row__detail">{{ t('overview.attentionList.errorHint') }}</span>
      </div>
      <BaseButton variant="secondary" size="sm" data-testid="attention-retry" :loading="retrying" @click="emit('retry')">
        {{ t('overview.attentionList.retry') }}
      </BaseButton>
    </div>

    <div v-if="nodesError" class="attention-callout attention-callout--danger" data-testid="dashboard-agents-error" role="alert">
      <span class="attention-callout__dot attention-callout__dot--danger" aria-hidden="true"></span>
      <div class="attention-row__text">
        <strong class="attention-row__title">{{ t('overview.agentsErrorTitle') }}</strong>
        <span class="attention-row__detail">{{ nodesError }}</span>
      </div>
      <BaseButton variant="secondary" size="sm" data-testid="dashboard-agents-retry" :loading="nodesRetrying" @click="emit('retry-nodes')">
        {{ t('common.retry') }}
      </BaseButton>
    </div>

    <ul v-if="items.length" class="attention-list__rows">
      <li
        v-for="item in items"
        :key="item.key"
        class="attention-row attention-row--interactive"
        :class="`attention-row--${item.severity}`"
        :data-testid="`attention-${item.key}`"
        :data-severity="item.severity"
      >
        <span
          class="attention-row__dot"
          :class="`attention-row__dot--${item.severity}`"
          aria-hidden="true"
        ></span>
        <div class="attention-row__text">
          <!-- The link covers the whole row; the node micro-tags sit above it. -->
          <RouterLink
            :to="item.to"
            class="attention-row__title attention-row__link tabular-nums"
            :title="t(`overview.attentionList.items.${item.key}.action`)"
            :data-testid="`attention-action-${item.key}`"
          ><span class="visually-hidden">{{ t('overview.attentionList.severityPrefix', { label: t(`overview.attentionList.severity.${item.severity}`) }) }}</span>{{ t(`overview.attentionList.items.${item.key}.title`, { count: item.count }) }}</RouterLink>
          <div v-if="item.affected > 0 || item.nodes.length" class="attention-row__meta">
            <div v-if="item.nodes.length" class="attention-row__nodes">
              <RouterLink
                v-for="node in item.nodes.slice(0, MAX_NODES)"
                :key="node.id"
                :to="`/agents/${encodeURIComponent(node.id)}`"
                class="attention-row__node"
                :title="node.name"
                data-testid="attention-node"
              >{{ node.name }}</RouterLink>
              <RouterLink
                v-if="hiddenNodes(item) > 0"
                :to="item.to"
                class="attention-row__node attention-row__node--more tabular-nums"
                :data-testid="`attention-more-${item.key}`"
              >{{ t('overview.attentionList.moreNodes', { count: hiddenNodes(item) }) }}</RouterLink>
            </div>
            <span v-if="item.affected > 0" class="attention-row__detail tabular-nums">{{ t('overview.attentionList.affects', { count: item.affected }) }}</span>
          </div>
        </div>
        <span class="attention-row__cta" data-testid="attention-row-cta" aria-hidden="true">
          {{ t(`overview.attentionList.items.${item.key}.cta`) }}
        </span>
      </li>
    </ul>

    <div v-if="noNodes" class="attention-callout" data-testid="dashboard-empty-nodes">
      <span class="attention-callout__dot" aria-hidden="true"></span>
      <div class="attention-row__text">
        <strong class="attention-row__title">{{ t('overview.emptyNodesTitle') }}</strong>
        <span class="attention-row__detail">{{ t('overview.emptyNodesDesc') }}</span>
      </div>
      <BaseButton to="/agents" variant="secondary" size="sm">{{ t('overview.emptyNodesAction') }}</BaseButton>
    </div>

    <div
      v-if="loading && !items.length"
      class="attention-list__loading"
      role="status"
      :aria-label="t('overview.attentionList.loading')"
      data-testid="attention-loading"
    >
      <span class="attention-list__shimmer skeleton"></span>
      <span class="attention-list__shimmer attention-list__shimmer--short skeleton"></span>
    </div>
  </section>
</template>

<script setup>
import { computed, useId } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from '../../i18n'
import BaseButton from '../base/BaseButton.vue'

const props = defineProps({
  // Rows from buildAttentionItems(): already sorted by severity.
  items: { type: Array, default: () => [] },
  loading: { type: Boolean, default: false },
  error: { type: Boolean, default: false },
  retrying: { type: Boolean, default: false },
  // Why the node list could not be loaded; empty when it was.
  nodesError: { type: String, default: '' },
  nodesRetrying: { type: Boolean, default: false },
  // The node list loaded and is empty.
  noNodes: { type: Boolean, default: false }
})

const emit = defineEmits(['retry', 'retry-nodes'])
const { t } = useI18n()
const headingId = `attention-${useId()}`
const MAX_NODES = 3

const clear = computed(() =>
  !props.items.length && !props.loading && !props.error && !props.nodesError && !props.noNodes
)

const hasDangerItem = computed(() =>
  props.error || Boolean(props.nodesError) || props.items.some((item) => item.severity === 'danger')
)

function hiddenNodes(item) {
  return item.count - Math.min(item.nodes.length, MAX_NODES)
}
</script>

<style scoped>
.attention-clear {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-2-5) var(--space-3);
  padding: var(--space-3) var(--space-4);
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-xl);
  box-shadow: var(--shadow-surface);
  min-width: 0;
}

.attention-clear__dot {
  width: 8px;
  height: 8px;
  flex-shrink: 0;
  border-radius: var(--radius-full);
  background: var(--color-success-solid);
}

.attention-clear__copy {
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  gap: var(--space-1) var(--space-2-5);
  flex: 1;
  min-width: 0;
}

.attention-clear__title {
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
}

.attention-clear__desc {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
}

.attention-clear__link,
.attention-list__alerts-link {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  flex-shrink: 0;
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  text-decoration: none;
  border-radius: var(--radius-sm);
  padding: var(--space-1) var(--space-2);
  border: 1px solid transparent;
  transition:
    color var(--duration-fast) var(--ease-default),
    background-color var(--duration-fast) var(--ease-default),
    border-color var(--duration-fast) var(--ease-default);
}

.attention-clear__link:hover,
.attention-list__alerts-link:hover {
  color: var(--color-primary);
  background: var(--color-bg-hover);
  border-color: var(--color-border-default);
}

.attention-clear__link:focus-visible,
.attention-list__alerts-link:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.attention-list {
  display: flex;
  flex-direction: column;
  gap: var(--space-2-5);
  min-width: 0;
  padding: var(--space-3-5) var(--space-4);
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-xl);
  box-shadow: var(--shadow-surface);
  box-sizing: border-box;
  container-type: inline-size;
}

.attention-list__header {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
  min-height: 1.75rem;
}

.attention-list__heading {
  display: inline-flex;
  align-items: center;
  gap: var(--space-2);
  min-width: 0;
}

.attention-list h2 {
  margin: 0;
  color: var(--color-text-primary);
  font-size: var(--text-base);
  font-weight: var(--font-semibold);
  letter-spacing: var(--tracking-tight);
  line-height: var(--leading-tight);
}

.attention-list__count {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: 1.25rem;
  height: 1.25rem;
  padding: 0 var(--space-1-5);
  border-radius: var(--radius-xs);
  font-family: var(--font-mono);
  font-size: 0.6875rem;
  font-weight: var(--font-semibold);
  border: 1px solid transparent;
}

.attention-list__count--danger {
  background: var(--color-danger-soft);
  border-color: var(--color-danger-border);
  color: var(--color-danger-text);
}

.attention-list__count--warning {
  background: var(--color-warning-soft);
  border-color: var(--color-warning-border);
  color: var(--color-warning-text);
}

.attention-list__rows {
  margin: 0 calc(-1 * var(--space-4)) calc(-1 * var(--space-1-5));
  padding: 0;
  list-style: none;
}

.attention-callout {
  display: flex;
  align-items: center;
  gap: var(--space-2-5);
  padding: var(--space-2-5) var(--space-3);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  border: 1px solid var(--color-border-default);
}

.attention-callout--danger {
  background: var(--color-danger-soft);
  border-color: var(--color-danger-border);
}

.attention-callout__dot {
  width: 7px;
  height: 7px;
  flex-shrink: 0;
  border-radius: var(--radius-full);
  background: var(--color-text-muted);
}

.attention-callout__dot--danger {
  background: var(--color-danger-solid);
}

.attention-row {
  position: relative;
  display: flex;
  align-items: center;
  gap: var(--space-2-5);
  padding: var(--space-2) var(--space-4);
  transition: background-color var(--duration-fast) var(--ease-default);
}

.attention-row + .attention-row {
  border-top: 1px solid var(--color-border-subtle);
}

.attention-row--interactive:is(:hover, :focus-within) {
  background: var(--color-bg-hover);
}

.attention-row__dot {
  width: 7px;
  height: 7px;
  flex-shrink: 0;
  border-radius: var(--radius-full);
  background: var(--color-text-muted);
}

.attention-row__dot--danger { background: var(--color-danger-solid); }
.attention-row__dot--warning { background: var(--color-warning-solid); }

.attention-row__text {
  display: grid;
  flex: 1;
  min-width: 0;
  gap: 0.25rem;
  overflow-wrap: anywhere;
}

.attention-row__title {
  min-width: 0;
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  text-decoration: none;
  line-height: 1.35;
}

.attention-row__meta {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1) var(--space-2);
}

.attention-row__detail {
  color: var(--color-text-muted);
  font-size: 0.71875rem;
  line-height: 1.35;
}

.attention-row__link::after {
  content: '';
  position: absolute;
  inset: 0;
}

.attention-row__link:focus-visible { outline: none; }
.attention-row__link:focus-visible::after {
  outline: 2px solid var(--color-focus-ring);
  outline-offset: -3px;
  border-radius: var(--radius-md);
}

.attention-row__nodes {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-1);
  min-width: 0;
}

/* Precision monospace node micro-tags sitting above the full-row link. */
.attention-row__node {
  position: relative;
  z-index: 1;
  display: inline-flex;
  align-items: center;
  max-width: 100%;
  min-height: 1.25rem;
  padding: 0 var(--space-1-5);
  overflow: hidden;
  border-radius: var(--radius-xs);
  background: var(--color-bg-subtle);
  border: 1px solid var(--color-border-default);
  color: var(--color-text-secondary);
  font-family: var(--font-mono);
  font-size: 0.6875rem;
  font-weight: var(--font-medium);
  line-height: 1.3;
  text-decoration: none;
  text-overflow: ellipsis;
  white-space: nowrap;
  transition:
    background-color var(--duration-fast) var(--ease-default),
    border-color var(--duration-fast) var(--ease-default),
    color var(--duration-fast) var(--ease-default);
}

.attention-row__node--more {
  background: transparent;
  border-style: dashed;
  color: var(--color-text-muted);
}

.attention-row__node:hover {
  background: var(--color-primary-subtle);
  border-color: var(--color-primary-200);
  color: var(--color-primary);
}

.attention-row__node:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.attention-row__cta {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
  min-height: 1.625rem;
  padding: 0 var(--space-2-5);
  border-radius: var(--radius-sm);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-surface);
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  white-space: nowrap;
  transition:
    border-color var(--duration-fast) var(--ease-default),
    background-color var(--duration-fast) var(--ease-default),
    color var(--duration-fast) var(--ease-default);
}

.attention-row--interactive:is(:hover, :focus-within) .attention-row__cta {
  border-color: var(--color-border-strong);
  background: var(--color-bg-subtle);
  color: var(--color-text-primary);
}

.attention-list__loading { display: grid; gap: var(--space-2); }
.attention-list__shimmer { display: block; height: 2.75rem; border-radius: var(--radius-md); }
.attention-list__shimmer--short { width: 78%; }

/* Without the chart beside it the list is wide: two crisp columns. */
@container (min-width: 640px) {
  .attention-list__rows {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: var(--space-2);
    margin: 0;
  }
  .attention-row {
    border: 1px solid var(--color-border-subtle);
    border-radius: var(--radius-lg);
    padding: var(--space-2-5) var(--space-3-5);
  }
  .attention-row + .attention-row { border-top: 1px solid var(--color-border-subtle); }
}

@media (max-width: 640px) {
  .attention-list { padding: var(--space-3-5); }
  .attention-list__rows { margin-inline: calc(-1 * var(--space-3-5)); }
  .attention-row { padding: var(--space-2-5) var(--space-3-5); }
  .attention-clear { padding: var(--space-3) var(--space-3-5); }
  .attention-callout { flex-wrap: wrap; }
}

@media (pointer: coarse) {
  .attention-row__node { min-height: 1.625rem; padding-inline: var(--space-2); }
}
</style>
