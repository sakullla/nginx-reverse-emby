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
        <span class="agent-monitor-card__name" data-testid="monitor-card-name" :title="displayName">{{ displayName }}</span>
      </label>
      <button
        v-else
        type="button"
        class="agent-monitor-card__open agent-monitor-card__name"
        data-testid="monitor-card-name"
        :aria-label="t('agents.table.viewRowAria', { name: displayName })"
        :title="displayName"
        @click="$emit('details', agent)"
      >{{ displayName }}</button>
      <AgentStatusBadge :agent="agent" />
    </div>

    <div class="agent-monitor-card__meta">
      <div v-if="endpoint.primary !== '—' || agent.is_local" class="agent-monitor-card__address">
        <span data-testid="monitor-card-endpoint" :title="endpoint.full">
          {{ endpoint.primary === '—' ? t('agents.table.localBadge') : endpoint.primary }}
        </span>
        <span
          v-if="endpoint.extraCount"
          data-testid="monitor-card-endpoint-more"
          :title="endpoint.full"
        >+{{ endpoint.extraCount }}</span>
      </div>
      <span v-if="!showOfflinePanel" data-testid="monitor-card-last-seen" :title="t('agents.card.lastSeen')">{{ lastSeenText }}</span>
    </div>

    <div
      v-if="needsUpgrade"
      class="agent-monitor-card__upgrade"
      data-testid="monitor-card-needs-upgrade"
    >
      <span data-testid="monitor-card-upgrade-hint">{{ t('agents.card.upgradeHint') }}</span>
    </div>

    <div v-if="showOfflinePanel" class="agent-monitor-card__offline" data-testid="monitor-card-offline">
      <span data-testid="monitor-card-offline-title">{{ offlineTitle }}</span>
      <span data-testid="monitor-card-offline-last-seen">
        <template v-if="hasLastSeen">{{ t('agents.card.lastOnline', { time: '' }) }}</template>
        <span data-testid="monitor-card-last-seen">{{ lastSeenText }}</span>
      </span>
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

    <div v-if="showServicesSummary" class="agent-monitor-card__services" data-testid="monitor-card-services-count">
      {{ t('agents.card.servicesSummary', { web: webServicesCount, port: portServicesCount }) }}
    </div>
  </article>
</template>

<script setup>
import { computed } from 'vue'
import AgentMetricTile from './AgentMetricTile.vue'
import AgentStatusBadge from './AgentStatusBadge.vue'
import { canDeleteAgent, getAgentStatus, getAgentEndpointDisplay, timeAgoLong } from '../utils/agentHelpers.js'
import { barTone, bytesPair, cpuUsage, rate } from '../utils/agentMetrics.js'
import {
  getAgentPortServiceCount,
  getAgentWebServiceCount,
  isAgentNeedsUpgrade
} from './agent/agentUpgrade.js'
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
const endpoint = computed(() => getAgentEndpointDisplay(props.agent))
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
const lastSeen = computed(() => timeAgoLong(props.agent.last_seen_at))
const hasLastSeen = computed(() => lastSeen.value !== '—')
const lastSeenText = computed(() => hasLastSeen.value ? lastSeen.value : t('agents.card.neverReported'))
const offlineTitle = computed(() => (isOffline.value ? t('agents.card.offlineTitle') : t('agents.card.noMetricsTitle')))

const webServicesCount = computed(() => getAgentWebServiceCount(props.agent))
const portServicesCount = computed(() => getAgentPortServiceCount(props.agent))
const showServicesSummary = computed(() => (
  props.agent.services_count != null || webServicesCount.value > 0 || portServicesCount.value > 0
))
</script>

<style scoped>
.agent-monitor-card {
  position: relative;
  container-type: inline-size;
  display: flex;
  flex-direction: column;
  min-width: 0;
  gap: var(--space-1-5);
  padding: var(--space-5);
  background: var(--color-bg-surface);
  border-radius: var(--radius-card);
  box-shadow: var(--shadow-surface);
  color: var(--color-text-secondary);
  font-variant-numeric: tabular-nums;
  transition: box-shadow var(--duration-fast) var(--ease-default);
}

.agent-monitor-card:has(:focus-visible),
.agent-monitor-card.is-selected { box-shadow: var(--shadow-focus); }

@media (hover: hover) {
  .agent-monitor-card:has(.agent-monitor-card__open:hover) { box-shadow: var(--shadow-surface-hover); }
  .agent-monitor-card__open:hover { color: var(--color-primary); }
}

.agent-monitor-card__header,
.agent-monitor-card__meta {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
  min-width: 0;
}

.agent-monitor-card__selection,
.agent-monitor-card__address {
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

.agent-monitor-card__address > :first-child,
.agent-monitor-card__name { text-overflow: ellipsis; overflow: hidden; white-space: nowrap; min-width: 0; }
.agent-monitor-card__name { color: var(--color-text-primary); font-size: var(--text-md); font-weight: var(--font-semibold); letter-spacing: -0.01em; }
.agent-monitor-card__meta,
.agent-monitor-card__services,
.agent-monitor-card__upgrade { font-size: var(--text-xs); }
.agent-monitor-card__meta { color: var(--color-text-muted); white-space: nowrap; }
.agent-monitor-card__meta:empty { display: none; }
.agent-monitor-card__address { font-family: var(--font-mono); gap: var(--space-1); }
.agent-monitor-card__upgrade { color: var(--color-warning-text); }

.agent-monitor-card__metrics {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: var(--space-4) var(--space-2);
  margin: var(--space-3-5) 0 var(--space-1-5);
}
.agent-monitor-card__metrics > :last-child { grid-column: 1 / -1; }
.agent-monitor-card__services {
  margin-top: auto;
  padding-top: var(--space-2-5);
  border-top: 1px solid var(--color-border-subtle);
  color: var(--color-text-tertiary);
}

.agent-monitor-card__offline {
  display: grid;
  flex: 1;
  align-content: center;
  gap: var(--space-1);
  font-size: var(--text-sm);
  padding-block: var(--space-4);
}
.agent-monitor-card__offline > :last-child { font-size: var(--text-xs); color: var(--color-text-tertiary); }
</style>
