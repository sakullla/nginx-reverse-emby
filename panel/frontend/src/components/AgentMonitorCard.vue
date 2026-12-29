<template>
  <article class="agent-monitor-card" :class="{ 'is-selected': selectable && selected }">
    <div class="agent-monitor-card__header">
      <label v-if="selectable" class="agent-monitor-card__selection">
        <input
          type="checkbox"
          :checked="selected"
          :disabled="!canDeleteAgent(agent)"
          :aria-label="canDeleteAgent(agent) ? t('agents.page.selectNodeAria', { name: displayName }) : t('agents.page.localNodeCannotDelete')"
          @change="$emit('details', agent)"
        />
        <span class="agent-monitor-card__name" data-testid="monitor-card-name" :title="nameTitle">{{ displayName }}</span>
      </label>
      <button
        v-else
        type="button"
        class="agent-monitor-card__open agent-monitor-card__name"
        data-testid="monitor-card-name"
        :aria-label="t('agents.table.viewRowAria', { name: displayName })"
        :title="nameTitle"
        @click="$emit('details', agent)"
      >{{ displayName }}</button>
      <AgentStatusBadge :agent="agent" />
    </div>

    <p v-if="needsUpgrade" class="agent-monitor-card__upgrade" data-testid="monitor-card-needs-upgrade">{{ t('agents.card.upgradeHint') }}</p>

    <div v-if="showOfflinePanel" class="agent-monitor-card__offline" data-testid="monitor-card-offline">
      <span v-if="!isOffline" data-testid="monitor-card-offline-title">{{ t('agents.card.noMetricsTitle') }}</span>
      <span data-testid="monitor-card-last-seen">{{ lastSeenText }}</span>
    </div>

    <div v-else class="agent-monitor-card__metrics">
      <AgentMetricTile
        data-testid="monitor-card-cpu"
        :label="t('agents.card.cpu')"
        variant="compact"
        display-mode="ring"
        :value="cpuUsage(metrics, { compact: true })"
        :percent="metrics.cpu_usage_percent"
        :tone="barTone(metrics.cpu_usage_percent)"
      />
      <AgentMetricTile
        data-testid="monitor-card-memory"
        :label="t('agents.card.memory')"
        variant="compact"
        display-mode="ring"
        :value="bytesPair(metrics.memory_used_bytes, metrics.memory_total_bytes, { compact: true })"
        :percent="metrics.memory_usage_percent"
        :tone="barTone(metrics.memory_usage_percent)"
      />
      <AgentMetricTile
        data-testid="monitor-card-disk"
        :label="t('agents.card.disk')"
        variant="compact"
        display-mode="ring"
        :value="bytesPair(metrics.disk_used_bytes, metrics.disk_total_bytes, { compact: true })"
        :percent="metrics.disk_usage_percent"
        :tone="barTone(metrics.disk_usage_percent)"
      />
      <AgentMetricTile
        data-testid="monitor-card-network"
        :label="t('agents.card.network')"
        variant="compact"
        :network-down="rate(network?.rx_bytes_per_second)"
        :network-up="rate(network?.tx_bytes_per_second)"
      />
    </div>
  </article>
</template>

<script setup>
import { computed } from 'vue'
import AgentMetricTile from './AgentMetricTile.vue'
import AgentStatusBadge from './AgentStatusBadge.vue'
import { canDeleteAgent, getAgentStatus, getAgentEndpointDisplay, timeAgoLong } from '../utils/agentHelpers.js'
import { barTone, bytesPair, cpuUsage, rate } from '../utils/agentMetrics.js'
import { isAgentNeedsUpgrade } from './agent/agentUpgrade.js'
import { useI18n } from '../i18n/index.js'

const props = defineProps({
  agent: { type: Object, required: true },
  selectable: { type: Boolean, default: false },
  selected: { type: Boolean, default: false }
})

defineEmits(['details'])

const { t } = useI18n()

const needsUpgrade = computed(() => isAgentNeedsUpgrade(props.agent))
const displayName = computed(() => props.agent.name || props.agent.id || t('agents.page.unnamed'))
// The card leaves the address out; it stays reachable in the name tooltip.
const nameTitle = computed(() => {
  const address = getAgentEndpointDisplay(props.agent).full
  return address === '—' ? displayName.value : `${displayName.value} · ${address}`
})
const metrics = computed(() => props.agent.monitor?.metrics || props.agent.metrics || {})
const network = computed(() => metrics.value.network || null)
const isOffline = computed(() => getAgentStatus(props.agent) === 'offline')

function hasValue(value) {
  return value !== null && value !== undefined && value !== ''
}

// No CPU/memory/disk reading and no network rate means there is nothing to chart.
const metricsEmpty = computed(() => {
  const m = metrics.value
  const keys = [
    'cpu_usage_percent', 'cpu_used_cores',
    'memory_usage_percent', 'memory_used_bytes',
    'disk_usage_percent', 'disk_used_bytes'
  ]
  if (keys.some((key) => hasValue(m[key]))) return false
  const net = network.value
  return !(net && (hasValue(net.rx_bytes_per_second) || hasValue(net.tx_bytes_per_second)))
})

const showOfflinePanel = computed(() => isOffline.value || metricsEmpty.value)
const lastSeenText = computed(() => {
  const time = timeAgoLong(props.agent.last_seen_at)
  return time === '—' ? t('agents.card.neverReported') : t('agents.card.lastOnline', { time })
})
</script>

<style scoped>
.agent-monitor-card {
  position: relative;
  container-type: inline-size;
  display: flex;
  flex-direction: column;
  min-width: 0;
  gap: var(--space-4);
  padding: var(--space-4) var(--space-4-5);
  background: var(--color-bg-surface);
  border-radius: var(--radius-card);
  box-shadow: var(--shadow-tile);
  color: var(--color-text-secondary);
  font-variant-numeric: tabular-nums;
  transition: box-shadow var(--duration-fast) var(--ease-default);
}

.agent-monitor-card:has(:focus-visible),
.agent-monitor-card.is-selected { box-shadow: var(--shadow-focus); }

@media (hover: hover) {
  .agent-monitor-card:has(.agent-monitor-card__open:hover) { box-shadow: var(--shadow-tile-hover); }
  .agent-monitor-card__open:hover { color: var(--color-primary); }
}

.agent-monitor-card__header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
  min-width: 0;
}

.agent-monitor-card__selection {
  display: inline-flex;
  align-items: center;
  gap: var(--space-2);
  min-width: 0;
  cursor: pointer;
}

.agent-monitor-card__selection:has(:disabled) { cursor: not-allowed; }
.agent-monitor-card__selection input { width: 1rem; height: 1rem; margin: 0; accent-color: var(--color-primary); }
.agent-monitor-card__open {
  border: 0;
  padding: 0;
  background: transparent;
  font: inherit;
  text-align: left;
  cursor: pointer;
}
.agent-monitor-card__selection::after,
.agent-monitor-card__open::after { content: ''; position: absolute; inset: 0; z-index: 1; }

.agent-monitor-card__name { overflow: hidden; min-width: 0; text-overflow: ellipsis; white-space: nowrap; color: var(--color-text-primary); font-size: var(--text-base); font-weight: var(--font-semibold); }
.agent-monitor-card__upgrade {
  margin: calc(-1 * var(--space-1-5)) 0 0;
  padding: var(--space-1-5) var(--space-2-5);
  border-radius: var(--radius-md);
  border: 1px solid var(--color-warning-border);
  background: var(--color-warning-soft);
  color: var(--color-warning-text);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
}

.agent-monitor-card__metrics {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: var(--space-3) var(--space-2);
}
.agent-monitor-card__metrics > :last-child { grid-column: 1 / -1; }

.agent-monitor-card__offline {
  display: grid;
  flex: 1;
  align-content: center;
  justify-items: center;
  gap: var(--space-1);
  padding-block: var(--space-4);
  color: var(--color-text-tertiary);
  font-size: var(--text-sm);
}
</style>
