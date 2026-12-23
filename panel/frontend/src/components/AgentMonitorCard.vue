<template>
  <BaseListCard
    class="agent-monitor-card"
    :status="statusTone"
    @click="$emit('details', agent)"
  >
    <template #header-left>
      <AgentStatusBadge :agent="agent" class="agent-monitor-card__status" />
      <span class="agent-monitor-card__name" data-testid="monitor-card-name" :title="displayName">{{ displayName }}</span>
      <StatusPill
        v-if="needsUpgrade"
        status="blocked"
        size="sm"
        class="agent-monitor-card__upgrade-pill"
        data-testid="monitor-card-needs-upgrade"
      />
    </template>
    <template #header-right>
      <BaseIconButton
        :title="t('agents.card.viewDetails')"
        tone="primary"
        class="agent-monitor-card__detail-btn"
        @click="$emit('details', agent)"
      >
        <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
          <path d="M1 12s4-7 11-7 11 7 11 7-4 7-11 7-11-7-11-7z"/>
          <circle cx="12" cy="12" r="3"/>
        </svg>
      </BaseIconButton>
    </template>

    <div class="agent-monitor-card__meta">
      <div class="agent-monitor-card__meta-item">
        <span class="agent-monitor-card__meta-label">{{ t('agents.card.address') }}</span>
        <span class="agent-monitor-card__meta-value" data-testid="monitor-card-endpoint" :title="endpoint.full">{{ endpoint.primary }}</span>
        <span
          v-if="endpoint.extraCount > 0"
          class="agent-monitor-card__meta-more"
          data-testid="monitor-card-endpoint-more"
          :title="endpoint.full"
        >+{{ endpoint.extraCount }}</span>
      </div>
      <div class="agent-monitor-card__meta-item">
        <span class="agent-monitor-card__meta-label">{{ t('agents.card.lastSeen') }}</span>
        <span data-testid="monitor-card-last-seen">{{ lastSeenText }}</span>
      </div>
    </div>

    <div
      v-if="needsUpgrade"
      class="agent-monitor-card__upgrade-hint"
      data-testid="monitor-card-upgrade-hint"
    >
      <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
        <path d="M12 3 2.5 20h19L12 3z" />
        <path d="M12 10v4M12 17h.01" />
      </svg>
      <span>{{ t('agents.card.upgradeHint') }}</span>
    </div>

    <div
      v-if="showOfflinePanel"
      class="agent-monitor-card__offline"
      data-testid="monitor-card-offline"
    >
      <svg class="agent-monitor-card__offline-icon" width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
        <line x1="1" y1="1" x2="23" y2="23"/>
        <path d="M16.72 11.06A10.94 10.94 0 0 1 19 12.55"/>
        <path d="M5 12.55a10.94 10.94 0 0 1 5.17-2.39"/>
        <path d="M10.71 5.05A16 16 0 0 1 22.58 9"/>
        <path d="M1.42 9a15.91 15.91 0 0 1 4.7-2.88"/>
        <path d="M8.53 16.11a6 6 0 0 1 6.95 0"/>
        <line x1="12" y1="20" x2="12.01" y2="20"/>
      </svg>
      <div class="agent-monitor-card__offline-text">
        <span class="agent-monitor-card__offline-title" data-testid="monitor-card-offline-title">{{ offlineTitle }}</span>
        <span class="agent-monitor-card__offline-sub" data-testid="monitor-card-offline-last-seen">{{ offlineSubtitle }}</span>
      </div>
    </div>

    <div v-else class="agent-monitor-card__metrics">
      <AgentMetricTile
        data-testid="monitor-card-cpu"
        icon="i-mdi-cpu-64-bit"
        :label="t('agents.card.cpu')"
        variant="compact"
        display-mode="ring"
        :value="cpuUsage(metrics, { compact: true })"
        :percent="metrics.cpu_usage_percent"
        :tone="barTone(metrics.cpu_usage_percent)"
      />
      <AgentMetricTile
        data-testid="monitor-card-memory"
        icon="i-mdi-memory"
        :label="t('agents.card.memory')"
        variant="compact"
        display-mode="ring"
        :value="bytesPair(metrics.memory_used_bytes, metrics.memory_total_bytes, { compact: true })"
        :percent="metrics.memory_usage_percent"
        :tone="barTone(metrics.memory_usage_percent)"
      />
      <AgentMetricTile
        data-testid="monitor-card-disk"
        icon="i-mdi-harddisk"
        :label="t('agents.card.disk')"
        variant="compact"
        display-mode="ring"
        :value="bytesPair(metrics.disk_used_bytes, metrics.disk_total_bytes, { compact: true })"
        :percent="metrics.disk_usage_percent"
        :tone="barTone(metrics.disk_usage_percent)"
      />
      <AgentMetricTile
        data-testid="monitor-card-network"
        icon="i-mdi-network"
        :label="t('agents.card.network')"
        variant="compact"
        :network-down="rate(network?.rx_bytes_per_second)"
        :network-up="rate(network?.tx_bytes_per_second)"
      />
    </div>

    <template v-if="hasFooter" #footer>
      <div class="agent-monitor-card__footer-row">
        <span
          v-if="showServicesSummary"
          class="agent-monitor-card__services"
          data-testid="monitor-card-services-count"
        >
          {{ t('agents.card.servicesSummary', { web: webServicesCount, port: portServicesCount }) }}
        </span>
        <div v-if="hasTags" class="agent-monitor-card__tags">
          <BaseBadge v-for="tag in agent.tags" :key="tag" tone="neutral" class="agent-monitor-card__tag">{{ tag }}</BaseBadge>
        </div>
      </div>
    </template>
  </BaseListCard>
</template>

<script setup>
import { computed } from 'vue'
import AgentMetricTile from './AgentMetricTile.vue'
import AgentStatusBadge from './AgentStatusBadge.vue'
import BaseBadge from './base/BaseBadge.vue'
import BaseIconButton from './base/BaseIconButton.vue'
import BaseListCard from './base/BaseListCard.vue'
import StatusPill from './base/StatusPill.vue'
import { getAgentStatus, getAgentEndpointDisplay, timeAgoLong } from '../utils/agentHelpers.js'
import { barTone, bytesPair, cpuUsage, rate } from '../utils/agentMetrics.js'
import {
  getAgentPortServiceCount,
  getAgentWebServiceCount,
  isAgentNeedsUpgrade
} from './agent/agentUpgrade.js'
import { useI18n } from '../i18n/index.js'

const props = defineProps({
  agent: { type: Object, required: true }
})

defineEmits(['details'])

const { t } = useI18n()

const STATUS_TONE = {
  online: 'success',
  offline: 'neutral',
  failed: 'danger',
  pending: 'warning',
}

const needsUpgrade = computed(() => isAgentNeedsUpgrade(props.agent))
const displayName = computed(() => props.agent.name || props.agent.id || t('agents.page.unnamed'))
const statusTone = computed(() => {
  if (needsUpgrade.value && getAgentStatus(props.agent) === 'online') return 'warning'
  return STATUS_TONE[getAgentStatus(props.agent)] || 'neutral'
})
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
const lastSeenText = computed(() => (props.agent.last_seen_at ? timeAgoLong(props.agent.last_seen_at) : t('agents.card.neverReported')))
const offlineTitle = computed(() => (isOffline.value ? t('agents.card.offlineTitle') : t('agents.card.noMetricsTitle')))
const offlineSubtitle = computed(() => (
  props.agent.last_seen_at
    ? t('agents.card.lastOnline', { time: timeAgoLong(props.agent.last_seen_at) })
    : t('agents.card.neverReported')
))

const webServicesCount = computed(() => getAgentWebServiceCount(props.agent))
const portServicesCount = computed(() => getAgentPortServiceCount(props.agent))
const showServicesSummary = computed(() => (
  props.agent.services_count != null || webServicesCount.value > 0 || portServicesCount.value > 0
))
const hasTags = computed(() => Array.isArray(props.agent.tags) && props.agent.tags.length > 0)
const hasFooter = computed(() => showServicesSummary.value || hasTags.value)
</script>

<style scoped>
/* Always fill 100% of the grid column track (parent .agent-grid__item is a column flex container). */
.agent-monitor-card {
  width: 100%;
  box-sizing: border-box;
  height: auto;
  align-self: stretch;
  gap: var(--space-2-5);
  border-radius: var(--radius-card);
  transition:
    transform var(--duration-fast) var(--ease-default),
    box-shadow var(--duration-fast) var(--ease-default),
    border-color var(--duration-fast) var(--ease-default);
}

.agent-monitor-card:hover {
  transform: translateY(-1px);
  box-shadow: var(--shadow-md);
}

.agent-monitor-card :deep(.base-list-card__body) {
  flex: 0 0 auto;
}

.agent-monitor-card :deep(.base-list-card__header-left) {
  flex-wrap: nowrap;
  min-width: 0;
  flex: 1;
}

.agent-monitor-card__status,
.agent-monitor-card__upgrade-pill {
  flex-shrink: 0;
}

.agent-monitor-card__name {
  font-size: var(--text-base);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
  line-height: 1.35;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.agent-monitor-card__meta {
  display: flex;
  flex-direction: row;
  justify-content: space-between;
  flex-wrap: nowrap;
  column-gap: var(--space-3);
  padding: var(--space-1-5) var(--space-2-5);
  border-radius: var(--radius-md);
  background: var(--color-bg-subtle);
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  font-family: var(--font-mono);
  font-variant-numeric: tabular-nums;
}

.agent-monitor-card__meta-item {
  display: flex;
  align-items: baseline;
  gap: var(--space-1-5);
  min-width: 0;
}

.agent-monitor-card__meta-item:last-child {
  flex-shrink: 0;
}

.agent-monitor-card__meta-label {
  font-size: var(--text-2xs);
  color: var(--color-text-muted);
  flex-shrink: 0;
}

.agent-monitor-card__meta-value {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.agent-monitor-card__meta-more {
  flex-shrink: 0;
  padding: 0 var(--space-1-5);
  border-radius: var(--radius-full, 999px);
  background: var(--color-primary-50);
  color: var(--color-text-secondary);
  font-size: var(--text-2xs);
  line-height: 1.5;
}

.agent-monitor-card__upgrade-hint {
  display: flex;
  align-items: center;
  gap: var(--space-1-5);
  padding: var(--space-1-5) var(--space-2-5);
  border-radius: var(--radius-md);
  background: var(--color-warning-50);
  color: var(--color-warning-text, var(--color-warning));
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  line-height: 1.35;
}

.agent-monitor-card__upgrade-hint svg {
  flex-shrink: 0;
}

.agent-monitor-card__upgrade-hint span {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.agent-monitor-card__metrics {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  grid-auto-rows: 1fr;
  gap: var(--space-1-5);
  align-items: stretch;
}

.agent-monitor-card__offline {
  display: flex;
  align-items: center;
  gap: var(--space-2-5);
  padding: var(--space-2-5) var(--space-3);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  color: var(--color-text-tertiary);
}

.agent-monitor-card__offline-icon {
  flex-shrink: 0;
  color: var(--color-text-muted);
}

.agent-monitor-card__offline-text {
  display: flex;
  flex-direction: column;
  gap: var(--space-0-5);
  min-width: 0;
}

.agent-monitor-card__offline-title {
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-secondary);
}

.agent-monitor-card__offline-sub {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.agent-monitor-card__footer-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: var(--space-1-5);
  width: 100%;
  min-width: 0;
}

.agent-monitor-card__services {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}

.agent-monitor-card__tags {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-1);
  min-width: 0;
}

.agent-monitor-card__tag {
  font-size: var(--text-xs);
}

@media (max-width: 640px) {
  .agent-monitor-card__name {
    font-size: var(--text-sm);
  }

  .agent-monitor-card__metrics {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: var(--space-1);
  }
}
</style>
