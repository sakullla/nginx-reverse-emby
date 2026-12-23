<template>
  <SectionCard
    class="node-health"
    :title="t('overview.nodesTitle')"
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

    <div v-else-if="!attentionAgents.length" class="node-health__ok" data-testid="dashboard-nodes-healthy">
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
const shownAgents = computed(() => attentionAgents.value.slice(0, MAX_ATTENTION_NODES))
const hiddenCount = computed(() => {
  const all = props.attentionTotal == null ? attentionAgents.value.length : Math.max(props.attentionTotal, attentionAgents.value.length)
  return Math.max(0, all - shownAgents.value.length)
})
</script>

<style scoped>
.node-health__arrow {
  width: 0.875rem;
  height: 0.875rem;
}

.node-health__ok {
  display: flex;
  align-items: center;
  gap: var(--space-2-5);
  padding: var(--space-2-5) var(--space-3-5);
  border: 1px solid var(--color-success-border);
  border-radius: var(--radius-lg);
  background: color-mix(in srgb, var(--color-success-soft) 55%, var(--color-bg-surface));
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  color: var(--color-text-primary);
}

.node-health__ok-badge {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 1.75rem;
  height: 1.75rem;
  border-radius: var(--radius-md);
  background: var(--color-bg-surface);
  border: 1px solid var(--color-success-border);
  flex-shrink: 0;
}

.node-health__ok-icon {
  width: 1.125rem;
  height: 1.125rem;
  color: var(--color-success-text, var(--color-success));
}

.node-health__ok-text {
  min-width: 0;
}

.node-health__more {
  margin: var(--space-2-5) var(--space-1) 0;
  font-size: var(--text-sm);
}

.node-health__more a {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  color: var(--color-primary);
  text-decoration: none;
  font-weight: var(--font-medium);
}

.node-health__more a:hover {
  text-decoration: underline;
}
</style>
