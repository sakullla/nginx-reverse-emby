<template>
  <div class="agent-overview" data-testid="detail-tab-overview">
    <SectionCard :title="t('agents.detail.overview.resourcesTitle')" heading-tag="h2" data-testid="detail-zone-overview">
      <div class="agent-overview__resources" data-testid="detail-info-grid">
        <ErrorState
          v-if="metricsError"
          compact
          class="agent-overview__span"
          data-testid="detail-metrics-error"
          :title="t('agents.detail.metrics.errorTitle')"
          :message="t('agents.detail.metrics.errorMessage')"
          :retrying="metricsRetrying"
          @retry="$emit('retry-metrics')"
        />
        <div v-else-if="showOfflinePanel" class="agent-overview__span agent-overview__offline" data-testid="detail-offline">
          <span class="i-ph-wifi-slash agent-overview__offline-icon" aria-hidden="true"></span>
          <div class="agent-overview__offline-text">
            <span class="agent-overview__offline-title" data-testid="detail-offline-title">{{ offlineTitle }}</span>
            <span class="agent-overview__offline-sub" data-testid="detail-offline-last-seen">{{ lastSeenText }}</span>
          </div>
        </div>
        <template v-else>
          <AgentMetricTile
            data-testid="detail-metric-cpu"
            icon="i-mdi-cpu-64-bit"
            :label="t('agents.detail.metrics.cpu')"
            :value="cpuUsage(metrics)"
            :percent="metrics.cpu_usage_percent"
            :tone="barTone(metrics.cpu_usage_percent)"
            display-mode="bar"
          />
          <AgentMetricTile
            data-testid="detail-metric-memory"
            icon="i-mdi-memory"
            :label="t('agents.detail.metrics.memory')"
            :value="bytesPair(metrics.memory_used_bytes, metrics.memory_total_bytes)"
            :percent="metrics.memory_usage_percent"
            :tone="barTone(metrics.memory_usage_percent)"
            display-mode="bar"
          />
          <AgentMetricTile
            data-testid="detail-metric-disk"
            icon="i-mdi-harddisk"
            :label="t('agents.detail.metrics.disk')"
            :value="bytesPair(metrics.disk_used_bytes, metrics.disk_total_bytes)"
            :percent="metrics.disk_usage_percent"
            :tone="barTone(metrics.disk_usage_percent)"
            display-mode="bar"
          />
        </template>
        <div class="agent-overview__ip" data-testid="detail-info-ip">
          <span class="agent-overview__ip-label">IP</span>
          <div class="agent-overview__ip-line">
            <span class="agent-overview__ip-main" data-testid="detail-info-ipv4" :title="ipv4 || undefined">{{ ipv4 || '—' }}</span>
            <CopyButton
              :value="ipv4"
              :label="t('agents.detail.metrics.copyIpv4')"
              :success-message="t('agents.detail.metrics.copiedIpv4')"
              data-testid="detail-copy-ipv4"
            />
          </div>
          <div v-if="ipv6" class="agent-overview__ip-line">
            <span class="agent-overview__ip-sub" data-testid="detail-info-ipv6" :title="ipv6">{{ ipv6 }}</span>
            <CopyButton
              :value="ipv6"
              :label="t('agents.detail.metrics.copyIpv6')"
              :success-message="t('agents.detail.metrics.copiedIpv6')"
              data-testid="detail-copy-ipv6"
            />
          </div>
        </div>
      </div>
    </SectionCard>

    <SectionCard v-if="traffic.enabled" :title="t('agents.detail.zones.traffic')" heading-tag="h2" data-testid="detail-zone-traffic">
      <template #actions>
        <BaseBadge data-testid="traffic-health-badge" :tone="traffic.healthBadge.tone" size="sm">{{ traffic.healthBadge.label }}</BaseBadge>
        <BaseButton variant="ghost" size="sm" data-testid="detail-overview-open-traffic" @click="$emit('open-tab', 'traffic')">
          {{ t('agents.detail.overview.viewTraffic') }}
          <span class="i-ph-arrow-right" aria-hidden="true"></span>
        </BaseButton>
      </template>
      <div data-testid="detail-traffic-health">
        <TrafficSummaryCards
          :summary="traffic.summary"
          :direction="traffic.policyForm.direction"
          :network-metrics="networkMetrics"
          :loading="traffic.summaryLoading"
          @open-analysis="$emit('open-tab', 'traffic', 'breakdown')"
          @open-management="$emit('open-tab', 'traffic', 'policy')"
        />
      </div>
    </SectionCard>

    <SectionCard :title="t('agents.detail.overview.relatedTitle')" heading-tag="h2" data-testid="detail-related-counts">
      <div class="agent-overview__counts">
        <button
          v-for="item in relatedCounts"
          :key="item.key"
          type="button"
          class="agent-overview__count"
          :data-testid="`detail-count-${item.key}`"
          @click="$emit('open-tab', 'related', item.key)"
        >
          <span class="agent-overview__count-icon" :class="item.icon" aria-hidden="true"></span>
          <span class="agent-overview__count-body">
            <span class="agent-overview__count-value">{{ item.value }}</span>
            <span class="agent-overview__count-label">{{ item.label }}</span>
          </span>
          <span v-if="item.hint" class="agent-overview__count-hint">{{ item.hint }}</span>
        </button>
      </div>
    </SectionCard>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { useI18n } from '../../../i18n/index.js'
import AgentMetricTile from '../../AgentMetricTile.vue'
import BaseBadge from '../../base/BaseBadge.vue'
import BaseButton from '../../base/BaseButton.vue'
import ErrorState from '../../base/ErrorState.vue'
import SectionCard from '../../base/SectionCard.vue'
import CopyButton from '../../common/CopyButton.vue'
import TrafficSummaryCards from '../../traffic/TrafficSummaryCards.vue'
import { barTone, bytesPair, cpuUsage } from '../../../utils/agentMetrics.js'

const props = defineProps({
  metrics: { type: Object, default: () => ({}) },
  metricsError: { type: Boolean, default: false },
  metricsRetrying: { type: Boolean, default: false },
  showOfflinePanel: { type: Boolean, default: false },
  offlineTitle: { type: String, default: '' },
  lastSeenText: { type: String, default: '' },
  ipv4: { type: String, default: '' },
  ipv6: { type: String, default: '' },
  traffic: { type: Object, required: true },
  webCount: { type: Number, default: 0 },
  portCount: { type: Number, default: 0 },
  certificateCount: { type: Number, default: 0 },
  listenerCount: { type: Number, default: 0 },
})

defineEmits(['retry-metrics', 'open-tab'])

const { t } = useI18n()

const networkMetrics = computed(() => props.metrics?.network || null)

const relatedCounts = computed(() => [
  {
    key: 'services',
    icon: 'i-ph-stack',
    value: props.webCount + props.portCount,
    label: t('agents.detail.services.title'),
    hint: t('agents.detail.services.subtitle', { web: props.webCount, port: props.portCount }),
  },
  {
    key: 'certificates',
    icon: 'i-ph-certificate',
    value: props.certificateCount,
    label: t('agents.detail.sections.certificates'),
    hint: '',
  },
  {
    key: 'listeners',
    icon: 'i-ph-arrows-left-right',
    value: props.listenerCount,
    label: t('agents.detail.sections.relayListeners'),
    hint: '',
  },
])
</script>

<style scoped>
.agent-overview {
  display: grid;
  gap: var(--space-4);
}

.agent-overview__resources {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: var(--space-3);
}

.agent-overview__span {
  grid-column: span 3;
}

.agent-overview__offline {
  display: flex;
  align-items: center;
  gap: var(--space-3);
  padding: var(--space-3) var(--space-4);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  color: var(--color-text-tertiary);
}

.agent-overview__offline-icon {
  width: 1.25rem;
  height: 1.25rem;
  flex-shrink: 0;
  color: var(--color-text-muted);
}

.agent-overview__offline-text {
  display: grid;
  gap: 2px;
  min-width: 0;
}

.agent-overview__offline-title {
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
}

.agent-overview__offline-sub {
  font-size: var(--text-xs);
}

.agent-overview__ip {
  display: grid;
  align-content: start;
  gap: var(--space-1);
  min-width: 0;
  padding: var(--space-2-5) var(--space-3);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
}

.agent-overview__ip-label {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
}

.agent-overview__ip-line {
  display: flex;
  align-items: center;
  gap: var(--space-1);
  min-width: 0;
}

.agent-overview__ip-main,
.agent-overview__ip-sub {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-family: var(--font-mono);
  font-variant-numeric: tabular-nums;
}

.agent-overview__ip-main {
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
}

.agent-overview__ip-sub {
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
}

.agent-overview__counts {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: var(--space-3);
}

.agent-overview__count {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--space-1) var(--space-3);
  min-width: 0;
  padding: var(--space-3) var(--space-4);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  color: inherit;
  font: inherit;
  text-align: left;
  cursor: pointer;
  transition:
    background-color var(--duration-fast) var(--ease-default),
    border-color var(--duration-fast) var(--ease-default),
    transform var(--duration-fast) var(--ease-default);
}

.agent-overview__count:hover {
  background: var(--color-bg-hover);
  border-color: var(--color-border-default);
  transform: translateY(-1px);
}

.agent-overview__count:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.agent-overview__count-icon {
  width: 1.25rem;
  height: 1.25rem;
  flex-shrink: 0;
  color: var(--color-primary);
}

.agent-overview__count-body {
  display: grid;
  min-width: 0;
}

.agent-overview__count-value {
  color: var(--color-text-primary);
  font-size: var(--text-xl);
  font-weight: var(--font-semibold);
  font-variant-numeric: tabular-nums;
  line-height: var(--leading-tight);
}

.agent-overview__count-label {
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
}

.agent-overview__count-hint {
  margin-left: auto;
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  white-space: nowrap;
}

@media (max-width: 1023px) {
  .agent-overview__resources {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .agent-overview__span {
    grid-column: 1 / -1;
  }
}

@media (max-width: 640px) {
  .agent-overview__resources,
  .agent-overview__counts {
    grid-template-columns: minmax(0, 1fr);
  }

  .agent-overview__count-hint {
    margin-left: 0;
  }
}
</style>
