<template>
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

  <section v-else ref="list" class="attention-list" data-testid="attention-list" :aria-labelledby="headingId">
    <header class="attention-list__header">
      <div class="attention-list__heading">
        <span class="i-ph-list-checks attention-list__icon" aria-hidden="true"></span>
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
        ><span :class="issueIcons[item.key] || 'i-ph-warning-circle'"></span></span>
        <div class="attention-row__text">
          <!-- The row link extends behind the separate node shortcuts. -->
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
          <span class="i-ph-caret-right"></span>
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
import { computed, ref, useId } from 'vue'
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
const list = ref(null)
const issueIcons = {
  services: 'i-ph-warning-circle-duotone',
  offline: 'i-ph-plugs-duotone',
  blocked: 'i-ph-prohibit-duotone',
  sync: 'i-ph-arrows-clockwise-bold',
  upgrade: 'i-ph-arrow-circle-up-duotone',
  certs: 'i-ph-shield-warning-duotone'
}

function focusFirst() {
  const first = list.value?.querySelector('.attention-row__link')
  if (!first) return
  first.focus({ preventScroll: true })
  list.value.scrollIntoView?.({ block: 'nearest' })
  first.scrollIntoView?.({ block: 'nearest' })
}

defineExpose({ focusFirst })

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
  overflow: clip;
}

.attention-list__header {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
  min-height: 2.25rem;
}

.attention-list__heading {
  display: inline-flex;
  align-items: center;
  gap: var(--space-2);
  min-width: 0;
}

.attention-list__icon {
  width: 1.25rem;
  height: 1.25rem;
  color: var(--color-text-tertiary);
}

.attention-list h2 {
  margin: 0;
  color: var(--color-text-primary);
  font-size: var(--text-md);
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
  border-radius: var(--radius-full);
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  box-sizing: border-box;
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
  min-height: 2.875rem;
  box-sizing: border-box;
  transition: background-color var(--duration-fast) var(--ease-default);
}

.attention-row + .attention-row {
  border-top: 1px solid var(--color-border-subtle);
}

.attention-row--interactive {
  padding-block: var(--space-1-5);
}

.attention-row--interactive:is(:hover, :focus-within) {
  background: var(--color-bg-hover);
}

.attention-row__dot {
  display: grid;
  place-items: center;
  flex-shrink: 0;
  width: 2rem;
  height: 2rem;
  border-radius: var(--radius-control);
  color: var(--color-text-muted);
}

.attention-row__dot > span { width: 1.25rem; height: 1.25rem; }
.attention-row__dot--danger { color: var(--color-danger-text); background: var(--color-danger-50); }
.attention-row__dot--warning { color: var(--color-warning-text); background: var(--color-warning-50); }

.attention-row__text {
  display: grid;
  flex: 1;
  min-width: 0;
  gap: 0.125rem;
  overflow-wrap: anywhere;
}

.attention-row__title {
  min-width: 0;
  color: var(--color-text-primary);
  font-size: var(--text-base);
  font-weight: var(--font-medium);
  text-decoration: none;
  line-height: 1.35;
}

.attention-row__meta {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0 var(--space-2);
}

.attention-row__detail {
  color: var(--color-text-muted);
  font-size: var(--text-xs);
  line-height: 1.35;
}

.attention-row__link {
  display: flex;
  align-items: center;
  min-height: 1.5rem;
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
  gap: var(--space-0-5) var(--space-2);
  min-width: 0;
}

.attention-row__node {
  position: relative;
  z-index: 1;
  min-width: 1.5rem;
  max-width: 100%;
  overflow: hidden;
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  line-height: 1.5rem;
  text-decoration: underline dotted var(--color-border-strong);
  text-underline-offset: 3px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.attention-row__node--more { color: var(--color-text-muted); }
.attention-row__node:hover { color: var(--color-primary); text-decoration: underline; }
.attention-row__node:focus-visible { border-radius: var(--radius-xs); }

.attention-row__cta {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  flex-shrink: 0;
  min-height: var(--control-height-sm);
  color: var(--color-primary);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  white-space: nowrap;
}

.attention-row__cta > span {
  width: 0.875rem;
  height: 0.875rem;
  transition: transform var(--duration-fast) var(--ease-default);
}

.attention-row--interactive:is(:hover, :focus-within) .attention-row__cta > span {
  transform: translateX(2px);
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
  .attention-row { padding: var(--space-2-5) var(--space-3-5); gap: var(--space-2); }
  .attention-row__title { font-size: var(--text-sm); }
  .attention-row__cta { font-size: var(--text-xs); }
  .attention-row__dot { width: 1.75rem; height: 1.75rem; }
  .attention-clear { padding: var(--space-3) var(--space-3-5); }
  .attention-callout { flex-wrap: wrap; }
}

@container (max-width: 316px) {
  .attention-list__icon { display: none; }
  .attention-list__heading { gap: var(--space-1); }
  .attention-list__header h2 { font-size: var(--text-base); }
  .attention-list__header .attention-list__alerts-link { padding-inline: 0; }
}

@media (pointer: coarse) {
  .attention-row__node { line-height: 2rem; }
}
</style>
