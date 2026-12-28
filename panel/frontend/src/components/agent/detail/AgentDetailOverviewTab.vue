<template>
  <div class="agent-overview" data-testid="detail-tab-overview">
    <SectionCard :title="t('agents.detail.overview.resourcesTitle')" heading-tag="h2" data-testid="detail-zone-overview">
      <template #actions>
        <BaseButton variant="ghost" size="sm" class="agent-overview__link" data-testid="detail-overview-open-system" @click="$emit('open-tab', 'system')">
          {{ t('agents.detail.overview.viewSystem') }}
          <span class="i-ph-arrow-right" aria-hidden="true"></span>
        </BaseButton>
      </template>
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
        <BaseButton variant="ghost" size="sm" class="agent-overview__link" data-testid="detail-overview-open-traffic" @click="$emit('open-tab', 'traffic')">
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
          :network-metrics="networkMetrics"
          :loading="traffic.summaryLoading"
        />
      </div>
    </SectionCard>

    <SectionCard :title="t('agents.detail.overview.relatedTitle')" heading-tag="h2" data-testid="detail-related-counts">
      <template #actions>
        <BaseButton variant="ghost" size="sm" class="agent-overview__link" data-testid="detail-overview-open-related" @click="$emit('open-tab', 'related')">
          {{ t('agents.detail.overview.viewRelated') }}
          <span class="i-ph-arrow-right" aria-hidden="true"></span>
        </BaseButton>
      </template>
      <dl class="agent-overview__counts">
        <div v-for="item in relatedCounts" :key="item.key" class="agent-overview__count" :data-testid="`detail-count-${item.key}`">
          <dt>{{ item.label }}</dt>
          <dd :title="item.hint || undefined">{{ item.value }}<span v-if="item.hint" class="visually-hidden"> {{ item.hint }}</span></dd>
        </div>
      </dl>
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
  display: grid;
  gap: var(--space-6);
  container-type: inline-size;
}

.agent-overview :deep(.section-block__header) { align-items: center; }
/* The arrow ends in line with the content edge. */
.agent-overview__link { margin-right: calc(-1 * var(--space-2-5)); color: var(--color-text-secondary); }
.agent-overview__resources,
.agent-overview__counts {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: var(--space-4) clamp(1.5rem, 3vw, 2rem);
  margin: 0;
}
.agent-overview__span { grid-column: 1 / -1; }
.agent-overview__offline {
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
}
.agent-overview__count { display: grid; gap: var(--space-1); min-width: 0; }
.agent-overview__count dt { color: var(--color-text-tertiary); font-size: var(--text-xs); }
.agent-overview__count dd { margin: 0; color: var(--color-text-primary); font-size: var(--text-xl); font-weight: var(--font-semibold); font-variant-numeric: tabular-nums; }

@container (max-width: 46rem) {
  .agent-overview__resources { grid-template-columns: minmax(0, 1fr); }
  .agent-overview__counts { gap: var(--space-3); }
}
</style>
