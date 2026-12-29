<template>
  <!-- Nothing to do: refined positive status strip card. -->
  <div v-if="clear" class="attention-clear" data-testid="attention-clear" role="status">
    <span class="attention-clear__icon" aria-hidden="true">
      <span class="i-ph-check-circle-fill"></span>
    </span>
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
      </div>
      <RouterLink to="/notifications" class="attention-list__alerts-link" data-testid="attention-alerts-link">
        <span>{{ t('overview.attentionList.alertsLink') }}</span>
        <span class="i-ph-arrow-up-right" aria-hidden="true"></span>
      </RouterLink>
    </header>

    <div v-if="error" class="attention-callout attention-callout--danger" data-testid="attention-error" role="alert">
      <span class="attention-row__icon-box attention-row__icon-box--danger" aria-hidden="true">
        <span class="attention-row__icon i-ph-cloud-slash"></span>
      </span>
      <div class="attention-row__text">
        <strong class="attention-row__title">{{ t('overview.attentionList.error') }}</strong>
        <span class="attention-row__detail">{{ t('overview.attentionList.errorHint') }}</span>
      </div>
      <BaseButton variant="secondary" size="sm" data-testid="attention-retry" :loading="retrying" @click="emit('retry')">
        {{ t('overview.attentionList.retry') }}
      </BaseButton>
    </div>

    <div v-if="nodesError" class="attention-callout attention-callout--danger" data-testid="dashboard-agents-error" role="alert">
      <span class="attention-row__icon-box attention-row__icon-box--danger" aria-hidden="true">
        <span class="attention-row__icon i-ph-cloud-slash"></span>
      </span>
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
        <span class="attention-row__icon-box" :class="`attention-row__icon-box--${item.severity}`" aria-hidden="true">
          <span class="attention-row__icon" :class="ICONS[item.key]" aria-hidden="true"></span>
        </span>
        <div class="attention-row__text">
          <div class="attention-row__head">
            <!-- The link covers the whole row; the node links sit above it. -->
            <RouterLink
              :to="item.to"
              class="attention-row__title attention-row__link tabular-nums"
              :title="t(`overview.attentionList.items.${item.key}.action`)"
              :data-testid="`attention-action-${item.key}`"
            ><span class="visually-hidden">{{ t('overview.attentionList.severityPrefix', { label: t(`overview.attentionList.severity.${item.severity}`) }) }}</span>{{ t(`overview.attentionList.items.${item.key}.title`, { count: item.count }) }}</RouterLink>
            <span
              class="attention-row__severity"
              :class="`attention-row__severity--${item.severity}`"
              aria-hidden="true"
            >{{ t(`overview.attentionList.severity.${item.severity}`) }}</span>
          </div>
          <div v-if="item.affected > 0 || item.nodes.length" class="attention-row__meta">
            <span v-if="item.affected > 0" class="attention-row__detail tabular-nums">{{ t('overview.attentionList.affects', { count: item.affected }) }}</span>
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
          </div>
        </div>
        <span class="attention-row__chevron i-ph-caret-right" aria-hidden="true"></span>
      </li>
    </ul>

    <div v-if="noNodes" class="attention-callout" data-testid="dashboard-empty-nodes">
      <span class="attention-row__icon-box" aria-hidden="true">
        <span class="attention-row__icon i-ph-hard-drives"></span>
      </span>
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

const ICONS = {
  offline: 'i-ph-wifi-slash',
  blocked: 'i-ph-prohibit',
  sync: 'i-ph-arrows-clockwise',
  services: 'i-ph-warning-circle',
  upgrade: 'i-ph-arrow-circle-up',
  certs: 'i-ph-clock-countdown'
}

const clear = computed(() =>
  !props.items.length && !props.loading && !props.error && !props.nodesError && !props.noNodes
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
  padding: var(--space-3-5) var(--space-4-5);
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-xl);
  box-shadow: var(--shadow-surface);
  min-width: 0;
}

.attention-clear__icon {
  display: grid;
  place-items: center;
  flex-shrink: 0;
  color: var(--color-success-solid);
  font-size: 1.375rem;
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
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  text-decoration: none;
  border-radius: var(--radius-sm);
  padding: var(--space-1) var(--space-1-5);
  transition: color var(--duration-fast) var(--ease-default), background-color var(--duration-fast) var(--ease-default);
}

.attention-clear__link:hover,
.attention-list__alerts-link:hover {
  color: var(--color-primary);
  background: var(--color-bg-subtle);
}

.attention-clear__link:focus-visible,
.attention-list__alerts-link:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.attention-list {
  display: flex;
  flex-direction: column;
  gap: var(--space-3-5);
  min-width: 0;
  padding: var(--space-5);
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
  min-height: var(--control-height-sm);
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
  font-size: var(--text-lg);
  font-weight: var(--font-semibold);
  letter-spacing: -0.01em;
  line-height: var(--leading-tight);
}

.attention-list__rows {
  margin: 0 calc(-1 * var(--space-5)) calc(-1 * var(--space-2));
  padding: 0;
  list-style: none;
}

.attention-callout {
  display: flex;
  align-items: center;
  gap: var(--space-3);
  padding: var(--space-3) var(--space-3-5);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
}

.attention-callout--danger { background: var(--color-danger-soft); }

.attention-row {
  --row-tone: var(--color-text-tertiary);
  position: relative;
  display: flex;
  align-items: flex-start;
  gap: var(--space-3);
  padding: var(--space-3) var(--space-5);
  transition: background-color var(--duration-fast) var(--ease-default);
}

.attention-row + .attention-row { border-top: 1px solid var(--color-border-subtle); }
.attention-row--interactive:is(:hover, :focus-within) { background: var(--color-bg-subtle); }
.attention-row--danger { --row-tone: var(--color-danger-text); }
.attention-row--warning { --row-tone: var(--color-warning-text); }

.attention-row__icon-box {
  display: grid;
  place-items: center;
  height: 1.25rem;
  flex-shrink: 0;
  color: var(--row-tone, var(--color-text-tertiary));
}

.attention-row__icon-box--danger { color: var(--color-danger-text); }
.attention-row__icon-box--warning { color: var(--color-warning-text); }
.attention-row__icon { font-size: 1.125rem; }

.attention-row__text {
  display: grid;
  flex: 1;
  min-width: 0;
  gap: var(--space-1);
  overflow-wrap: anywhere;
}

.attention-row__head {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: var(--space-2);
}

.attention-row__title {
  min-width: 0;
  color: var(--color-text-primary);
  font-size: var(--text-base);
  font-weight: var(--font-medium);
  text-decoration: none;
  line-height: 1.25rem;
}

.attention-row__severity {
  flex-shrink: 0;
  color: var(--row-tone);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
}

.attention-row__meta {
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  gap: 2px var(--space-3);
}

.attention-row__detail {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  line-height: 1.6;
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
  border-radius: var(--radius-lg);
}

.attention-row__nodes {
  display: flex;
  flex-wrap: wrap;
  gap: 2px var(--space-2-5);
  min-width: 0;
}

/* Node names are plain links above the row link. */
.attention-row__node {
  position: relative;
  z-index: 1;
  max-width: 100%;
  overflow: hidden;
  border-radius: var(--radius-xs);
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  line-height: 1.6;
  text-decoration: underline;
  text-decoration-color: var(--color-border-strong);
  text-underline-offset: 3px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.attention-row__node--more { color: var(--color-text-tertiary); text-decoration: none; }
.attention-row__node:hover { color: var(--color-primary); text-decoration: underline; text-decoration-color: currentColor; }

.attention-row__chevron {
  flex-shrink: 0;
  height: 1.25rem;
  color: var(--color-text-muted);
  font-size: 0.875rem;
  opacity: 0.55;
}

.attention-row--interactive:is(:hover, :focus-within) .attention-row__chevron { opacity: 1; color: var(--color-text-primary); }

.attention-list__loading { display: grid; gap: var(--space-2-5); }
.attention-list__shimmer { display: block; height: 3rem; border-radius: var(--radius-lg); }
.attention-list__shimmer--short { width: 78%; }

/* Without the chart beside it the list is wide: two columns. */
@container (min-width: 640px) {
  .attention-list__rows {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
  .attention-row:nth-child(2) { border-top: 0; }
}

@media (max-width: 640px) {
  .attention-list { padding: var(--space-4); }
  .attention-list__rows { margin-inline: calc(-1 * var(--space-4)); }
  .attention-row { padding-inline: var(--space-4); }
  .attention-clear { padding: var(--space-3) var(--space-3-5); }
  .attention-callout { flex-wrap: wrap; }
}

@media (pointer: coarse) {
  .attention-row__node { padding-block: 0.25rem; }
}
</style>
