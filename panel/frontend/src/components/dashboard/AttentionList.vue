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
        <span
          class="attention-list__heading-icon"
          :class="hasDangerItem ? 'attention-list__heading-icon--danger' : 'attention-list__heading-icon--warning'"
          aria-hidden="true"
        >
          <span class="i-ph-warning-circle"></span>
        </span>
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

const hasDangerItem = computed(() =>
  props.error || Boolean(props.nodesError) || props.items.some((item) => item.severity === 'danger')
)

function hiddenNodes(item) {
  return item.count - Math.min(item.nodes.length, MAX_NODES)
}
</script>

<style scoped>
.attention-clear {
  position: relative;
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-3) var(--space-3-5);
  padding: var(--space-4) var(--space-5);
  background: linear-gradient(
    135deg,
    var(--color-success-50) 0%,
    color-mix(in srgb, var(--color-success-soft) 52%, var(--color-bg-surface)) 48%,
    var(--color-bg-surface) 100%
  );
  border: 1px solid var(--color-success-border);
  border-radius: var(--radius-xl);
  box-shadow:
    var(--shadow-surface),
    0 6px 20px -12px var(--color-success-glow);
  overflow: hidden;
  min-width: 0;
}

.attention-clear::before {
  content: '';
  position: absolute;
  inset: 0 auto 0 0;
  width: 3px;
  background: linear-gradient(180deg, var(--color-success-solid), color-mix(in srgb, var(--color-success-solid) 65%, #22d3ee));
  pointer-events: none;
}

.attention-clear__icon {
  display: grid;
  place-items: center;
  width: 2.375rem;
  height: 2.375rem;
  flex-shrink: 0;
  border-radius: var(--radius-lg);
  background: var(--color-success-soft);
  border: 1px solid var(--color-success-border);
  color: var(--color-success-text);
  box-shadow: 0 0 0 3px var(--color-success-50);
  font-size: 1.25rem;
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
  color: var(--color-success-text);
  font-size: var(--text-base);
  font-weight: var(--font-semibold);
}

.attention-clear__desc {
  color: var(--color-text-secondary);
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
  border-radius: var(--radius-full);
  padding: var(--space-1) var(--space-2-5);
  border: 1px solid transparent;
  transition:
    color var(--duration-fast) var(--ease-default),
    background-color var(--duration-fast) var(--ease-default),
    border-color var(--duration-fast) var(--ease-default);
}

.attention-clear__link {
  background: color-mix(in srgb, var(--color-bg-surface) 82%, transparent);
  border-color: var(--color-success-border);
  color: var(--color-success-text);
}

.attention-clear__link:hover {
  background: var(--color-bg-surface);
  color: var(--color-primary);
  border-color: var(--color-primary-200);
}

.attention-list__alerts-link:hover {
  color: var(--color-primary);
  background: var(--color-primary-50);
  border-color: var(--color-primary-100);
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
  gap: var(--space-2-5);
  min-width: 0;
}

.attention-list__heading-icon {
  display: grid;
  place-items: center;
  width: 1.875rem;
  height: 1.875rem;
  flex-shrink: 0;
  border-radius: var(--radius-md);
  font-size: 1rem;
  border: 1px solid transparent;
}

.attention-list__heading-icon--danger {
  background: var(--color-danger-soft);
  border-color: var(--color-danger-border);
  color: var(--color-danger-text);
}

.attention-list__heading-icon--warning {
  background: var(--color-warning-soft);
  border-color: var(--color-warning-border);
  color: var(--color-warning-text);
}

.attention-list h2 {
  margin: 0;
  color: var(--color-text-primary);
  font-size: var(--text-lg);
  font-weight: var(--font-semibold);
  letter-spacing: -0.01em;
  line-height: var(--leading-tight);
}

.attention-list__count {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: 1.375rem;
  height: 1.375rem;
  padding: 0 var(--space-1-5);
  border-radius: var(--radius-full);
  font-size: var(--text-xs);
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
  border: 1px solid var(--color-border-subtle);
}

.attention-callout--danger {
  background: var(--color-danger-soft);
  border-color: var(--color-danger-border);
}

.attention-row {
  --row-tone: var(--color-text-tertiary);
  --row-solid: var(--color-border-strong);
  --row-soft: var(--color-bg-subtle);
  --row-border: var(--color-border-default);
  --row-glow: transparent;
  position: relative;
  display: flex;
  align-items: flex-start;
  gap: var(--space-3);
  padding: var(--space-3-5) var(--space-5) var(--space-3-5) calc(var(--space-5) + 2px);
  transition: background-color var(--duration-fast) var(--ease-default);
}

/* 3px left severity accent band */
.attention-row::before {
  content: '';
  position: absolute;
  left: 0;
  top: 0.5rem;
  bottom: 0.5rem;
  width: 3px;
  border-radius: 0 var(--radius-full) var(--radius-full) 0;
  background: var(--row-solid);
  opacity: 0.9;
  pointer-events: none;
  transition: opacity var(--duration-fast) var(--ease-default);
}

.attention-row + .attention-row { border-top: 1px solid var(--color-border-subtle); }

.attention-row--interactive:is(:hover, :focus-within) {
  background: color-mix(in srgb, var(--row-solid) 5.5%, var(--color-bg-subtle));
}

.attention-row--interactive:is(:hover, :focus-within)::before {
  opacity: 1;
}

.attention-row--danger {
  --row-tone: var(--color-danger-text);
  --row-solid: var(--color-danger-solid);
  --row-soft: var(--color-danger-soft);
  --row-border: var(--color-danger-border);
  --row-glow: var(--color-danger-50);
}

.attention-row--warning {
  --row-tone: var(--color-warning-text);
  --row-solid: var(--color-warning-solid);
  --row-soft: var(--color-warning-soft);
  --row-border: var(--color-warning-border);
  --row-glow: var(--color-warning-50);
}

.attention-row__icon-box {
  display: grid;
  place-items: center;
  width: 2.125rem;
  height: 2.125rem;
  flex-shrink: 0;
  border-radius: var(--radius-lg);
  background: var(--row-soft, var(--color-bg-subtle));
  border: 1px solid var(--row-border, var(--color-border-default));
  color: var(--row-tone, var(--color-text-tertiary));
  box-shadow: 0 0 0 2px var(--row-glow, transparent);
}

.attention-row__icon-box--danger {
  background: var(--color-danger-soft);
  border-color: var(--color-danger-border);
  color: var(--color-danger-text);
  box-shadow: 0 0 0 2px var(--color-danger-50);
}

.attention-row__icon-box--warning {
  background: var(--color-warning-soft);
  border-color: var(--color-warning-border);
  color: var(--color-warning-text);
  box-shadow: 0 0 0 2px var(--color-warning-50);
}

.attention-row__icon { font-size: 1.0625rem; }

.attention-row__text {
  display: grid;
  flex: 1;
  min-width: 0;
  gap: var(--space-1-5);
  overflow-wrap: anywhere;
}

.attention-row__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
}

.attention-row__title {
  min-width: 0;
  color: var(--color-text-primary);
  font-size: var(--text-base);
  font-weight: var(--font-semibold);
  text-decoration: none;
  line-height: 1.3;
}

.attention-row__severity {
  display: inline-flex;
  align-items: center;
  flex-shrink: 0;
  height: 1.3125rem;
  padding: 0 var(--space-2);
  border-radius: var(--radius-full);
  background: var(--row-soft);
  border: 1px solid var(--row-border);
  color: var(--row-tone);
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  line-height: 1;
}

.attention-row__meta {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1-5) var(--space-2-5);
}

.attention-row__detail {
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  line-height: 1.5;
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
  gap: var(--space-1-5);
  min-width: 0;
}

/* Refined interactive node chips sitting above the full-row link. */
.attention-row__node {
  position: relative;
  z-index: 1;
  display: inline-flex;
  align-items: center;
  max-width: 100%;
  min-height: 1.375rem;
  padding: 0 var(--space-2);
  overflow: hidden;
  border-radius: var(--radius-full);
  background: var(--color-bg-subtle);
  border: 1px solid var(--color-border-default);
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  line-height: 1.35;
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
  color: var(--color-text-tertiary);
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

.attention-row__chevron {
  flex-shrink: 0;
  align-self: center;
  color: var(--color-text-muted);
  font-size: 0.875rem;
  opacity: 0.55;
  transition:
    opacity var(--duration-fast) var(--ease-default),
    transform var(--duration-fast) var(--ease-default),
    color var(--duration-fast) var(--ease-default);
}

.attention-row--interactive:is(:hover, :focus-within) .attention-row__chevron {
  opacity: 1;
  transform: translateX(2px);
  color: var(--color-text-primary);
}

.attention-list__loading { display: grid; gap: var(--space-2-5); }
.attention-list__shimmer { display: block; height: 3.25rem; border-radius: var(--radius-lg); }
.attention-list__shimmer--short { width: 78%; }

/* Without the chart beside it the list is wide: two columns of sleek items. */
@container (min-width: 640px) {
  .attention-list__rows {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: var(--space-2-5);
    margin: 0;
  }
  .attention-row {
    border: 1px solid var(--color-border-subtle);
    border-radius: var(--radius-lg);
    padding: var(--space-3-5) var(--space-4) var(--space-3-5) calc(var(--space-4) + 3px);
    overflow: hidden;
  }
  .attention-row + .attention-row { border-top: 1px solid var(--color-border-subtle); }
  .attention-row::before { top: 0; bottom: 0; border-radius: 0; }
}

@media (max-width: 640px) {
  .attention-list { padding: var(--space-4); }
  .attention-list__rows { margin-inline: calc(-1 * var(--space-4)); }
  .attention-row { padding-right: var(--space-4); padding-left: calc(var(--space-4) + 2px); }
  .attention-clear { padding: var(--space-3-5) var(--space-4); }
  .attention-callout { flex-wrap: wrap; }
}

@media (pointer: coarse) {
  .attention-row__node { min-height: 1.75rem; padding-inline: var(--space-2-5); }
}
</style>
