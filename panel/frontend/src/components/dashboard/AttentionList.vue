<template>
  <!-- Nothing to do: one line instead of an empty section. -->
  <p v-if="clear" class="attention-clear" data-testid="attention-clear">
    <span class="i-ph-check-circle" aria-hidden="true"></span>
    {{ t('overview.attentionList.clear') }}
  </p>

  <section v-else class="attention-list" data-testid="attention-list" :aria-labelledby="headingId">
    <h2 :id="headingId">{{ t('overview.attentionList.title') }}</h2>

    <div v-if="error" class="attention-row attention-row--danger" data-testid="attention-error" role="alert">
      <span class="attention-row__icon i-ph-cloud-slash" aria-hidden="true"></span>
      <div class="attention-row__text">
        <strong class="attention-row__title">{{ t('overview.attentionList.error') }}</strong>
        <span class="attention-row__detail">{{ t('overview.attentionList.errorHint') }}</span>
      </div>
      <BaseButton variant="secondary" size="sm" data-testid="attention-retry" :loading="retrying" @click="emit('retry')">
        {{ t('overview.attentionList.retry') }}
      </BaseButton>
    </div>

    <div v-if="nodesError" class="attention-row attention-row--danger" data-testid="dashboard-agents-error" role="alert">
      <span class="attention-row__icon i-ph-cloud-slash" aria-hidden="true"></span>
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
        <span class="attention-row__icon" :class="ICONS[item.key]" aria-hidden="true"></span>
        <div class="attention-row__text">
          <div class="attention-row__head">
            <!-- The link covers the whole row; the node links sit above it. -->
            <RouterLink
              :to="item.to"
              class="attention-row__title attention-row__link tabular-nums"
              :title="t(`overview.attentionList.items.${item.key}.action`)"
              :data-testid="`attention-action-${item.key}`"
            ><span class="visually-hidden">{{ t('overview.attentionList.severityPrefix', { label: t(`overview.attentionList.severity.${item.severity}`) }) }}</span>{{ t(`overview.attentionList.items.${item.key}.title`, { count: item.count }) }}</RouterLink>
            <span v-if="item.affected > 0" class="attention-row__detail tabular-nums">{{ t('overview.attentionList.affects', { count: item.affected }) }}</span>
          </div>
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
        <span class="attention-row__chevron i-ph-caret-right" aria-hidden="true"></span>
      </li>
    </ul>

    <div v-if="noNodes" class="attention-row" data-testid="dashboard-empty-nodes">
      <span class="attention-row__icon i-ph-hard-drives" aria-hidden="true"></span>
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
// The only place on the overview that reports problems: attention items with
// the names of the nodes behind them, and failures to find out.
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
  align-items: center;
  gap: var(--space-2);
  margin: 0;
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
}
.attention-clear > span { color: var(--color-success); font-size: 1.125rem; }

.attention-list {
  min-width: 0;
  container-type: inline-size;
}

.attention-list h2 {
  display: flex;
  align-items: center;
  min-height: var(--control-height-md);
  margin: 0 0 var(--space-2);
  color: var(--color-text-primary);
  font-size: var(--text-lg);
  font-weight: var(--font-semibold);
  letter-spacing: -0.01em;
}

.attention-list__rows { margin: 0; padding: 0; list-style: none; }

.attention-row {
  --row-tone: var(--color-text-tertiary);
  position: relative;
  display: flex;
  align-items: flex-start;
  gap: var(--space-2-5);
  padding-block: var(--space-2-5);
}
.attention-row--interactive {
  padding: var(--space-2-5) var(--space-2);
  margin-inline: calc(-1 * var(--space-2));
  border-radius: var(--radius-md);
  transition: background-color var(--duration-fast) var(--ease-default);
}
.attention-row--interactive:hover,
.attention-row--interactive:focus-within {
  background: var(--color-bg-subtle);
}
.attention-row--danger { --row-tone: var(--color-danger-text); }
.attention-row--warning { --row-tone: var(--color-warning-text); }

.attention-row__chevron {
  flex-shrink: 0;
  align-self: center;
  color: var(--color-text-muted);
  font-size: 0.9375rem;
  opacity: 0.35;
  transform: translateX(-2px);
  transition:
    opacity var(--duration-fast) var(--ease-default),
    transform var(--duration-fast) var(--ease-default),
    color var(--duration-fast) var(--ease-default);
}

.attention-row--interactive:hover .attention-row__chevron,
.attention-row--interactive:focus-within .attention-row__chevron {
  opacity: 1;
  transform: translateX(0);
  color: var(--color-primary);
}

.attention-row__icon {
  flex-shrink: 0;
  margin-top: 1px;
  color: var(--row-tone);
  font-size: 1.125rem;
}

.attention-row__text {
  display: grid;
  flex: 1;
  min-width: 0;
  gap: var(--space-1);
  overflow-wrap: anywhere;
}

.attention-row__head {
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  justify-content: space-between;
  gap: 0 var(--space-3);
}

.attention-row__title {
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  text-decoration: none;
}

.attention-row__detail {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
}

.attention-row__link::after {
  content: '';
  position: absolute;
  inset: 0;
  border-radius: var(--radius-md);
}
.attention-row__link:hover { color: var(--color-primary); }
.attention-row__link:focus-visible { outline: none; }
.attention-row__link:focus-visible::after { box-shadow: var(--shadow-focus); }

.attention-row__nodes {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-1) var(--space-3);
}

.attention-row__node {
  position: relative;
  z-index: 1;
  max-width: 100%;
  overflow: hidden;
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  text-decoration: none;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.attention-row__node--more { color: var(--color-text-tertiary); }
.attention-row__node:hover { color: var(--color-primary); text-decoration: underline; text-underline-offset: 3px; }

.attention-list__loading { display: grid; gap: var(--space-3); }
.attention-list__shimmer { display: block; height: 2.5rem; border-radius: var(--radius-md); }
.attention-list__shimmer--short { width: 75%; }

@media (hover: none) {
  .attention-row__chevron {
    opacity: 0.55;
    transform: none;
  }
}

@container (min-width: 600px) {
  .attention-list__rows { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); column-gap: var(--space-10); }
}
@media (max-width: 640px), (pointer: coarse) {
  .attention-row__title { font-size: var(--text-base); }
  .attention-row__node { padding-block: var(--space-1); font-size: var(--text-sm); }
}
</style>
