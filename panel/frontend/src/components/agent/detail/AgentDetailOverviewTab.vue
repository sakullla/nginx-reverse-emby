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
          <span data-testid="detail-offline-title">{{ offlineTitle }}</span>
        </div>
        <template v-else>
          <AgentMetricTile
            data-testid="detail-metric-cpu"
            :label="t('agents.detail.metrics.cpu')"
            :value="cpuUsage(metrics)"
            :percent="metrics.cpu_usage_percent"
            :tone="barTone(metrics.cpu_usage_percent)"
            display-mode="bar"
          />
          <AgentMetricTile
            data-testid="detail-metric-memory"
            :label="t('agents.detail.metrics.memory')"
            :value="bytesPair(metrics.memory_used_bytes, metrics.memory_total_bytes)"
            :percent="metrics.memory_usage_percent"
            :tone="barTone(metrics.memory_usage_percent)"
            display-mode="bar"
          />
          <AgentMetricTile
            data-testid="detail-metric-disk"
            :label="t('agents.detail.metrics.disk')"
            :value="bytesPair(metrics.disk_used_bytes, metrics.disk_total_bytes)"
            :percent="metrics.disk_usage_percent"
            :tone="barTone(metrics.disk_usage_percent)"
            display-mode="bar"
          />
        </template>
      </div>
    </SectionCard>

    <SectionCard v-if="traffic.enabled" :title="t('agents.detail.zones.traffic')" heading-tag="h2" data-testid="detail-zone-traffic">
      <template #actions>
        <BaseBadge v-if="traffic.healthBadge.tone === 'danger'" data-testid="traffic-health-badge" :tone="traffic.healthBadge.tone" size="sm">{{ traffic.healthBadge.label }}</BaseBadge>
        <span v-else-if="!traffic.summaryFailed" class="visually-hidden" data-testid="traffic-health-badge">{{ traffic.healthBadge.label }}</span>
        <BaseButton variant="ghost" size="sm" data-testid="detail-overview-open-traffic" @click="$emit('open-tab', 'traffic')">
          {{ t('agents.detail.overview.viewTraffic') }}
          <span class="i-ph-arrow-right" aria-hidden="true"></span>
        </BaseButton>
      </template>
      <div data-testid="detail-traffic-health">
        <ErrorState
          v-if="traffic.summaryFailed"
          compact
          data-testid="traffic-summary-error"
          :title="t('agents.detail.traffic.summaryError')"
          :retry-label="t('common.retry')"
          :retrying="traffic.summaryRetrying"
          @retry="traffic.retrySummary"
        />
        <TrafficSummaryCards
          v-else
          :summary="traffic.summary"
          :direction="traffic.savedPolicy.direction"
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
          <span class="agent-overview__count-body">
            <span class="agent-overview__count-value">{{ item.value }}</span>
            <span class="agent-overview__count-label">{{ item.label }}</span>
          </span>
          <span v-if="item.hint" class="agent-overview__count-hint">{{ item.hint }}</span>
          <span class="i-ph-caret-right agent-overview__arrow" aria-hidden="true"></span>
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
import TrafficSummaryCards from '../../traffic/TrafficSummaryCards.vue'
import { barTone, bytesPair, cpuUsage } from '../../../utils/agentMetrics.js'

const props = defineProps({
  metrics: { type: Object, default: () => ({}) },
  metricsError: { type: Boolean, default: false },
  metricsRetrying: { type: Boolean, default: false },
  showOfflinePanel: { type: Boolean, default: false },
  offlineTitle: { type: String, default: '' },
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
    value: props.webCount + props.portCount,
    label: t('agents.detail.overview.services'),
    hint: t('agents.detail.services.subtitle', { web: props.webCount, port: props.portCount }),
  },
  {
    key: 'certificates',
    value: props.certificateCount,
    label: t('agents.detail.overview.certificates'),
    hint: '',
  },
  {
    key: 'listeners',
    value: props.listenerCount,
    label: t('agents.detail.overview.listeners'),
    hint: '',
  },
])
</script>

<style scoped>
.agent-overview {
  --overview-gap: clamp(1.5rem, 3vw, 2rem);
  display: grid;
  gap: var(--space-5);
  background: var(--color-bg-surface);
  border-radius: var(--radius-card);
  box-shadow: var(--shadow-surface);
  padding: clamp(1.25rem, 2.2vw, 1.5rem);
  container-type: inline-size;
}

.agent-overview > :deep(.section-block) {
  border-radius: 0;
  background: transparent;
  box-shadow: none;
  padding: 0;
  gap: var(--space-3-5);
}

.agent-overview > :deep(.section-block + .section-block) {
  padding-top: var(--space-5);
  border-top: 1px solid var(--color-border-subtle);
}

.agent-overview :deep(.section-block__header) { align-items: center; }
.agent-overview__resources,
.agent-overview__counts {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: var(--space-4) var(--overview-gap);
}
.agent-overview__span { grid-column: 1 / -1; }
.agent-overview__offline {
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
}
.agent-overview__count {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  min-width: 0;
  min-height: 2.75rem;
  padding: 0;
  background: transparent;
  border: 0;
  border-radius: var(--radius-md);
  color: var(--color-text-primary);
  font: inherit;
  text-align: left;
  overflow-wrap: anywhere;
  cursor: pointer;
}
.agent-overview__count-body {
  display: flex;
  flex-wrap: wrap;
  flex-direction: row-reverse;
  align-items: center;
  justify-content: flex-end;
  gap: var(--space-2);
}
.agent-overview__count-label { color: var(--color-text-secondary); }
.agent-overview__count-value { font-size: var(--text-lg); font-weight: var(--font-semibold); font-variant-numeric: tabular-nums; }
.agent-overview__count-hint { color: var(--color-text-tertiary); font-size: var(--text-xs); }
.agent-overview__arrow { flex-shrink: 0; margin-left: auto; color: var(--color-text-tertiary); }
.agent-overview__count:hover,
.agent-overview__count:hover :is(.agent-overview__count-label, .agent-overview__arrow) { color: var(--color-primary); }

@container (max-width: 46rem) {
  .agent-overview__resources,
  .agent-overview__counts { grid-template-columns: minmax(0, 1fr); }
  .agent-overview__counts { gap: 0; }
  .agent-overview__count-value { font-size: var(--text-base); }
  .agent-overview__count-hint { margin-left: auto; }
  .agent-overview__count-hint + .agent-overview__arrow { margin-left: 0; }
}
</style>
