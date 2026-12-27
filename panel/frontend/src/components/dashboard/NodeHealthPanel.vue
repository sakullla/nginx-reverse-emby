<template>
  <SectionCard
    class="node-health"
    :title="attentionAgents.length ? t('overview.nodes.title') : t('overview.nodesTitle')"
    :class="{ 'node-health--healthy': healthy }"
    data-testid="dashboard-nodes"
    padding="sm"
  >
    <template #actions>
      <BaseButton
        to="/agents"
        variant="ghost"
        size="sm"
        data-testid="dashboard-view-all-nodes"
      >
        {{ t('overview.viewAllNodes') }}
        <span class="i-ph-arrow-right node-health__arrow" aria-hidden="true"></span>
      </BaseButton>
    </template>

    <SkeletonList v-if="loading" variant="rows" :count="3" :label="t('overview.loadingLabel')" />

    <ErrorState
      v-else-if="error"
      compact
      data-testid="dashboard-agents-error"
      :title="t('overview.agentsErrorTitle')"
      :message="errorMessage || t('overview.agentsErrorFallback')"
      :retry-label="t('common.retry')"
      :retrying="retrying"
      @retry="emit('retry')"
    />

    <EmptyState
      v-else-if="!nodeTotal"
      compact
      illustration="nodes"
      data-testid="dashboard-empty-nodes"
      :title="t('overview.emptyNodesTitle')"
      :description="t('overview.emptyNodesDesc')"
    >
      <template #action>
        <BaseButton to="/agents" size="sm">{{ t('overview.emptyNodesAction') }}</BaseButton>
      </template>
    </EmptyState>

    <div v-else-if="!attentionAgents.length && pending" class="node-health__sync" data-testid="dashboard-nodes-syncing">
      <span class="i-ph-arrows-clockwise" aria-hidden="true"></span>
      {{ t('overview.nodes.syncing', { count: pending }) }}
    </div>

    <div v-else-if="!attentionAgents.length && !attentionTotal" class="node-health__ok" data-testid="dashboard-nodes-healthy">
      <span class="node-health__ok-badge" aria-hidden="true">
        <span class="node-health__ok-icon i-ph-check-circle"></span>
      </span>
      <span class="node-health__ok-text tabular-nums">{{ t('overview.nodes.healthy', { count: nodeTotal }) }}</span>
    </div>

    <div v-else :aria-label="t('overview.nodes.ariaLabel')" role="group">
      <AgentStatusTiles :agents="shownAgents" :detailed="false" />
      <p v-if="hiddenCount > 0" class="node-health__more tabular-nums" data-testid="dashboard-nodes-more">
        <RouterLink to="/agents">
          <span>{{ t('overview.nodes.moreAttention', { count: hiddenCount }) }}</span>
          <span class="i-ph-arrow-right" aria-hidden="true"></span>
        </RouterLink>
      </p>
    </div>
  </SectionCard>
</template>

<script setup>
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from '../../i18n'
import BaseButton from '../base/BaseButton.vue'
import EmptyState from '../base/EmptyState.vue'
import ErrorState from '../base/ErrorState.vue'
import SectionCard from '../base/SectionCard.vue'
import SkeletonList from '../base/SkeletonList.vue'
import AgentStatusTiles from './AgentStatusTiles.vue'
import { getAgentSyncStatus } from '../../utils/syncStatus'
import { agentNeedsUpgrade } from './attentionItems'

const MAX_ATTENTION_NODES = 6

// `agents` holds the candidate nodes that may need attention (the dashboard
// asks the server only for offline / failed / upgrade nodes); `total` is the
// number of every node and `attentionTotal` how many need attention, both
// from server counts. Without them the list itself is counted (tests,
// small callers).
const props = defineProps({
  agents: { type: Array, default: () => [] },
  total: { type: Number, default: null },
  pending: { type: Number, default: 0 },
  attentionTotal: { type: Number, default: null },
  loading: { type: Boolean, default: false },
  error: { type: Boolean, default: false },
  errorMessage: { type: String, default: '' },
  retrying: { type: Boolean, default: false }
})

const emit = defineEmits(['retry'])
const { t } = useI18n()

// Offline first, then sync failures, then nodes that only need an upgrade.
function attentionRank(agent) {
  const status = getAgentSyncStatus(agent)
  if (status === 'offline') return 0
  if (status === 'failed') return 1
  if (agentNeedsUpgrade(agent)) return 2
  return -1
}

const attentionAgents = computed(() =>
  (Array.isArray(props.agents) ? props.agents : [])
    .map((agent, index) => ({ agent, index, rank: attentionRank(agent) }))
    .filter((entry) => entry.rank >= 0)
    .sort((left, right) => left.rank - right.rank || left.index - right.index)
    .map((entry) => entry.agent)
)

const nodeTotal = computed(() => (props.total == null ? (Array.isArray(props.agents) ? props.agents.length : 0) : props.total))
const healthy = computed(() => !props.error && !props.loading && nodeTotal.value > 0 &&
  !attentionAgents.value.length && !props.attentionTotal && !props.pending)
const shownAgents = computed(() => attentionAgents.value.slice(0, MAX_ATTENTION_NODES))
const hiddenCount = computed(() => {
  const all = props.attentionTotal == null ? attentionAgents.value.length : Math.max(props.attentionTotal, attentionAgents.value.length)
  return Math.max(0, all - shownAgents.value.length)
})
</script>

<style scoped>
.node-health {
  --section-pad: var(--space-4) var(--space-5);
  gap: var(--space-3);
  container-type: inline-size;
}
.node-health :deep(.section-block__header) { align-items: center; }
.node-health :deep(.section-block__title) { font-size: var(--text-base); }
.node-health :deep(.section-block__actions .btn) { padding-inline: var(--space-1); color: var(--color-text-tertiary); }
.node-health :deep(.section-block__actions .btn:hover) { color: var(--color-primary); }
.node-health__arrow { font-size: 0.875rem; }
.node-health__more { margin: var(--space-2) 0 0; }
.node-health__more a {
  display: flex;
  align-items: center;
  gap: var(--space-1);
  color: var(--color-primary);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  text-decoration: none;
  min-height: 2rem;
}
.node-health__more a:hover { text-decoration: underline; text-underline-offset: 3px; }
.node-health__ok,
.node-health__sync {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  min-height: 2rem;
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
}
.node-health__ok-badge { color: var(--color-success); display: flex; font-size: 1.25rem; }
.node-health__sync > span { color: var(--color-primary); font-size: 1.125rem; }
.node-health--healthy {
  padding-block: var(--space-3);
  grid-template-columns: auto minmax(0, 1fr) auto;
  column-gap: var(--space-4);
}
.node-health--healthy :deep(.section-block__header),
.node-health--healthy :deep(.section-block__body) { grid-column: 1 / -1; }
@container (min-width: 600px) {
  .node-health--healthy :deep(.section-block__header) { display: contents; }
  .node-health--healthy :deep(.section-block__heading) { grid-area: 1 / 1; align-self: center; }
  .node-health--healthy :deep(.section-block__body) { grid-area: 1 / 2; }
  .node-health--healthy :deep(.section-block__actions) { grid-area: 1 / 3; }
}
@media (max-width: 640px), (pointer: coarse) {
  .node-health__more a { min-height: 2.625rem; }
}
</style>
