<template>
  <div class="agent-overview-container" data-testid="detail-tab-overview">
    <div
      class="agent-overview"
      :class="{ 'agent-overview--no-traffic': !traffic.enabled }"
    >
    <!-- Related Resources -->
    <SectionCard
      class="agent-overview__card agent-overview__card--related"
      :title="t('agents.detail.overview.relatedTitle')"
      heading-tag="h2"
      data-testid="detail-related-counts"
    >
      <template #actions>
        <BaseButton variant="ghost" size="sm" class="agent-overview__link" data-testid="detail-overview-open-related" @click="$emit('open-tab', 'related')">
          {{ t('agents.detail.overview.viewRelated') }}
          <span class="i-ph-arrow-right" aria-hidden="true"></span>
        </BaseButton>
      </template>
      <div class="agent-overview__counts">
        <button
          v-for="item in relatedCounts"
          :key="item.key"
          type="button"
          class="agent-overview__count"
          :data-resource="item.key"
          :class="{ 'has-error': item.failed }"
          :aria-busy="item.loading"
          :disabled="item.loading"
          :title="item.hint || undefined"
          :data-testid="`detail-count-${item.key}`"
          @click="item.failed ? $emit('retry-resource', item.key) : $emit('open-related', item.anchor)"
        >
          <span class="agent-overview__count-head">
            <span class="agent-overview__count-icon" :data-resource="item.key" aria-hidden="true">
              <span :class="item.icon"></span>
            </span>
            <span class="agent-overview__count-label">{{ item.label }}</span>
          </span>
          <span class="agent-overview__count-arrow" :class="item.failed ? 'i-ph-arrow-clockwise' : 'i-ph-caret-right'" aria-hidden="true"></span>
          <span class="agent-overview__count-value">
            {{ item.value }}<span v-if="item.hint" class="visually-hidden"> {{ item.hint }}</span>
          </span>
          <span v-if="item.hint" class="agent-overview__count-sub" aria-hidden="true">{{ item.hint }}</span>
        </button>
      </div>
    </SectionCard>

    <!-- Sync & System Status -->
    <SectionCard
      class="agent-overview__card agent-overview__card--system"
      :title="t('agents.detail.overview.systemTitle')"
      heading-tag="h2"
      data-testid="detail-zone-system"
    >
      <template #actions>
        <BaseButton variant="ghost" size="sm" class="agent-overview__link" data-testid="detail-overview-system-link" @click="$emit('open-tab', 'system')">
          {{ t('agents.detail.overview.viewSystem') }}
          <span class="i-ph-arrow-right" aria-hidden="true"></span>
        </BaseButton>
      </template>
      <AgentRevisionStatus v-if="agent" :agent="agent" :tone="syncTone" />
      <dl class="agent-overview__sys-grid">
        <div class="agent-overview__sys-item">
          <dt>{{ t('agents.detail.sync.status') }}</dt>
          <dd>
            <StatusPill :status="syncPillStatus" :label="syncLabel || '—'" size="sm" />
          </dd>
        </div>
        <div class="agent-overview__sys-item">
          <dt>{{ t('agents.detail.system.version') }}</dt>
          <dd class="agent-overview__mono">{{ version || '—' }}</dd>
        </div>
        <div class="agent-overview__sys-item">
          <dt>{{ t('agents.detail.system.packageStatus') }}</dt>
          <dd :class="{ 'is-warning': ['unavailable', 'pending'].includes(packageStatus) }">{{ packageStatusLabel }}</dd>
        </div>
        <div class="agent-overview__sys-item">
          <dt>{{ t('agents.detail.system.lastSeen') }}</dt>
          <dd>{{ lastSeenText || '—' }}</dd>
        </div>
        <div v-if="platformDisplay" class="agent-overview__sys-item">
          <dt>{{ t('agents.detail.system.platform') }}</dt>
          <dd class="agent-overview__mono">{{ platformDisplay }}</dd>
        </div>
        <div v-if="agentTags.length" class="agent-overview__sys-item">
          <dt>{{ t('agents.edit.tagsLabel') }}</dt>
          <dd class="agent-overview__tags">
            <span v-for="tag in agentTags" :key="tag" class="agent-overview__tag">{{ tag }}</span>
          </dd>
        </div>
      </dl>
    </SectionCard>

    <!-- Real-time Resource Monitoring & Live Network Speeds -->
    <SectionCard
      class="agent-overview__card agent-overview__card--resources"
      :title="t('agents.detail.overview.resourcesTitle')"
      heading-tag="h2"
      data-testid="detail-zone-overview"
    >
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
          <span class="i-ph-plugs" aria-hidden="true"></span>
          <span data-testid="detail-offline-title">{{ offlineTitle }}</span>
          <span v-if="offline" class="agent-overview__no-data" data-testid="detail-offline-no-data">{{ t('agents.table.noData') }}</span>
        </div>
        <template v-else>
          <AgentMetricTile
            data-testid="detail-metric-cpu"
            :label="t('agents.detail.metrics.cpu')"
            metric-kind="cpu"
            :value="cpuUsage(metrics)"
            :percent="metrics.cpu_usage_percent"
            :tone="barTone(metrics.cpu_usage_percent)"
            display-mode="bar"
          />
          <AgentMetricTile
            data-testid="detail-metric-memory"
            :label="t('agents.detail.metrics.memory')"
            metric-kind="memory"
            :value="bytesPair(metrics.memory_used_bytes, metrics.memory_total_bytes)"
            :percent="metrics.memory_usage_percent"
            :tone="barTone(metrics.memory_usage_percent)"
            display-mode="bar"
          />
          <AgentMetricTile
            data-testid="detail-metric-disk"
            :label="t('agents.detail.metrics.disk')"
            metric-kind="disk"
            :value="bytesPair(metrics.disk_used_bytes, metrics.disk_total_bytes)"
            :percent="metrics.disk_usage_percent"
            :tone="barTone(metrics.disk_usage_percent)"
            display-mode="bar"
          />
          <div v-if="hasNetworkRates" class="agent-overview__network-strip" data-testid="detail-metric-network">
            <span class="agent-overview__network-label">
              <span class="i-ph-arrows-down-up" aria-hidden="true"></span>
              {{ t('agents.detail.overview.networkRate') }}
            </span>
            <AgentNetworkTrend :key="agent?.id" :network="networkMetrics" />
            <span class="agent-overview__network-rates">
              <span class="agent-overview__rate agent-overview__rate--down">
                <span class="agent-overview__rate-arrow" aria-hidden="true">↓</span>
                <span>{{ rate(networkMetrics.rx_bytes_per_second) }}</span>
              </span>
              <span class="agent-overview__rate-sep" aria-hidden="true">·</span>
              <span class="agent-overview__rate agent-overview__rate--up">
                <span class="agent-overview__rate-arrow" aria-hidden="true">↑</span>
                <span>{{ rate(networkMetrics.tx_bytes_per_second) }}</span>
              </span>
            </span>
          </div>
        </template>
      </div>
    </SectionCard>

    <!-- Traffic & Quota -->
    <SectionCard
      v-if="traffic.enabled"
      class="agent-overview__card agent-overview__card--traffic"
      :title="t('agents.detail.zones.traffic')"
      heading-tag="h2"
      data-testid="detail-zone-traffic"
    >
      <template #actions>
        <BaseBadge v-if="traffic.healthBadge.tone === 'danger'" data-testid="traffic-health-badge" :tone="traffic.healthBadge.tone" size="sm">{{ traffic.healthBadge.label }}</BaseBadge>
        <span v-else-if="!traffic.summaryFailed" class="visually-hidden" data-testid="traffic-health-badge">{{ traffic.healthBadge.label }}</span>
        <BaseButton variant="ghost" size="sm" class="agent-overview__link" data-testid="detail-overview-open-traffic" @click="$emit('open-tab', 'traffic')">
          {{ t('agents.detail.overview.viewTraffic') }}
          <span class="i-ph-arrow-right" aria-hidden="true"></span>
        </BaseButton>
      </template>
      <div class="agent-overview__traffic-body" data-testid="detail-traffic-health">
        <ErrorState
          v-if="traffic.summaryFailed"
          compact
          data-testid="traffic-summary-error"
          :title="t('agents.detail.traffic.summaryError')"
          :retry-label="t('common.retry')"
          :retrying="traffic.summaryRetrying"
          @retry="traffic.retrySummary"
        />
        <template v-else>
          <TrafficSummaryCards
            :summary="traffic.summary"
            :loading="traffic.summaryLoading"
          />
          <div
            v-if="!traffic.summaryLoading"
            class="agent-overview__quota-bar"
            :class="{ 'agent-overview__quota-bar--danger': quotaProgress?.tone === 'danger' }"
            data-testid="detail-overview-quota-bar"
          >
            <div class="agent-overview__quota-meta">
              <span v-if="quotaProgress">{{ t('agents.detail.overview.quotaUsed', { pct: quotaProgress.pctLabel }) }} · {{ quotaProgress.limit }}</span>
              <span v-else>{{ directionLabel }}</span>
              <button
                type="button"
                v-if="canWrite"
                class="agent-overview__inline-action"
                data-testid="detail-overview-calibrate"
                @click="$emit('open-management')"
              >{{ t('agents.detail.overview.calibrateCta') }}</button>
            </div>
            <div v-if="quotaProgress" class="agent-overview__quota-track" aria-hidden="true">
              <span
                class="agent-overview__quota-fill"
                :class="`agent-overview__quota-fill--${quotaProgress.tone}`"
                :style="{ width: `${quotaProgress.width}%` }"
              />
            </div>
          </div>
        </template>
      </div>
    </SectionCard>
    </div>
  </div>
</template>

<script setup>
import { useResourceAccess } from '../../../context/resourceAccess.js'
import { computed } from 'vue'
import { useI18n } from '../../../i18n/index.js'
import AgentMetricTile from '../../AgentMetricTile.vue'
import AgentNetworkTrend from '../AgentNetworkTrend.vue'
import AgentRevisionStatus from './AgentRevisionStatus.vue'
import { agentPlatform } from '../agentPresentation'
import { getAgentStatus } from '../../../utils/agentHelpers.js'
import BaseBadge from '../../base/BaseBadge.vue'
import BaseButton from '../../base/BaseButton.vue'
import ErrorState from '../../base/ErrorState.vue'
import SectionCard from '../../base/SectionCard.vue'
import StatusPill from '../../base/StatusPill.vue'
import TrafficSummaryCards from '../../traffic/TrafficSummaryCards.vue'
import { barTone, bytesPair, clamp, cpuUsage, rate } from '../../../utils/agentMetrics.js'
import { formatBytes, formatPercentage, normalizeNullableBytes, quotaUsageBytes, usagePercent } from '../../../utils/trafficStats.js'

const props = defineProps({
  agent: { type: Object, default: null },
  version: { type: String, default: '' },
  packageStatus: { type: String, default: '' },
  syncTone: { type: String, default: 'neutral' },
  syncLabel: { type: String, default: '—' },
  lastSeenText: { type: String, default: '' },
  metrics: { type: Object, default: () => ({}) },
  metricsError: { type: Boolean, default: false },
  metricsRetrying: { type: Boolean, default: false },
  showOfflinePanel: { type: Boolean, default: false },
  offlineTitle: { type: String, default: '' },
  traffic: { type: Object, required: true },
  resourceStates: { type: Object, default: () => ({}) },
  serviceCount: { type: Number, default: null },
  webCount: { type: Number, default: 0 },
  portCount: { type: Number, default: 0 },
  certificateCount: { type: Number, default: 0 },
  listenerCount: { type: Number, default: 0 },
})

defineEmits(['retry-metrics', 'open-tab', 'open-related', 'open-management', 'retry-resource'])

const { t } = useI18n()
const { canWrite } = useResourceAccess()

const offline = computed(() => Boolean(props.agent) && getAgentStatus(props.agent) === 'offline')

const networkMetrics = computed(() => props.metrics?.network || null)
const hasNetworkRates = computed(() => {
  const net = networkMetrics.value
  return Boolean(net && net.rate_available !== false && (net.rx_bytes_per_second != null || net.tx_bytes_per_second != null))
})

const directionLabel = computed(() => {
  const { policy, direction } = props.traffic.summary || {}
  const name = { rx: 'directionRx', tx: 'directionTx', both: 'directionBoth', max: 'directionMax' }[policy?.direction || direction]
  if (!name) return t('agents.trafficTools.policy.quotaTitle')
  return t('agents.trafficTools.policy.direction') + ' · ' + t('agents.trafficTools.policy.' + name)
})

const quotaProgress = computed(() => {
  const summary = props.traffic?.summary
  const quotaNum = normalizeNullableBytes(summary?.monthly_quota_bytes ?? summary?.quota_bytes)
  const used = quotaUsageBytes(summary)
  if (quotaNum == null || used == null) return null
  const pct = usagePercent(used, quotaNum)
  if (pct == null) return null
  const tone = props.traffic?.healthBadge?.tone === 'danger' || pct >= 95
    ? 'danger'
    : (pct >= 80 ? 'warning' : 'success')
  return {
    width: clamp(pct),
    limit: formatBytes(quotaNum),
    pctLabel: formatPercentage(pct),
    tone,
  }
})

const syncPillStatus = computed(() => {
  if (props.syncTone === 'success') return 'active'
  if (props.syncTone === 'warning') return 'sync_failed'
  if (props.syncTone === 'info') return 'syncing'
  return 'neutral'
})

const packageStatusLabel = computed(() => {
  if (props.agent?.desired_version && props.packageStatus === 'aligned') return t('agents.detail.system.packageLocked')
  const map = {
    aligned: 'agents.detail.system.packageAligned',
    pending: 'agents.detail.system.packagePending',
    locked: 'agents.detail.system.packageLocked',
    unavailable: 'agents.detail.system.packageUnavailable',
  }
  const key = map[props.packageStatus]
  return key ? t(key) : '—'
})

const platformDisplay = computed(() => props.agent && agentPlatform(props.agent))

const agentTags = computed(() => (Array.isArray(props.agent?.tags) ? props.agent.tags.filter(Boolean) : []))

const relatedCounts = computed(() => [
  {
    key: 'services',
    icon: 'i-ph-stack',
    anchor: 'detail-related-services',
    value: props.serviceCount ?? (props.webCount + props.portCount),
    label: t('agents.detail.overview.services'),
    hint: t('agents.detail.services.subtitle', { web: props.webCount, port: props.portCount }),
  },
  {
    key: 'certificates',
    icon: 'i-ph-certificate',
    anchor: 'detail-related-certificates',
    value: props.certificateCount,
    label: t('agents.detail.overview.certificates'),
    hint: '',
  },
  {
    key: 'listeners',
    icon: 'i-ph-broadcast',
    anchor: 'detail-related-listeners',
    value: props.listenerCount,
    label: t('agents.detail.overview.listeners'),
    hint: '',
  },
].map(item => {
  const state = props.resourceStates[item.key]
  if (!state?.failed && !state?.loading) return item
  return {
    ...item,
    failed: state.failed,
    loading: state.fetching || state.loading,
    value: state.available ? item.value : '—',
    hint: state.failed ? t('agents.detail.overview.retry') : t('common.loading')
  }
}))
</script>

<style scoped>
.agent-overview-container {
  container-type: inline-size;
  container-name: agent-overview;
  min-width: 0;
}

.agent-overview {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-5);
  align-items: stretch;
}

.agent-overview--no-traffic .agent-overview__card--resources {
  grid-column: 1 / -1;
}

.agent-overview__card {
  height: 100%;
  align-content: start;
}

.agent-overview :deep(.section-block__header) { align-items: center; }
.agent-overview__link { margin-right: calc(-1 * var(--space-2)); color: var(--color-text-secondary); }

/* Resources card */
.agent-overview__resources {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-3-5);
  margin: 0;
}

.agent-overview--no-traffic .agent-overview__resources {
  grid-template-columns: repeat(3, minmax(0, 1fr));
}

.agent-overview__span { grid-column: 1 / -1; }

.agent-overview__offline {
  display: inline-flex;
  align-items: center;
  gap: var(--space-2);
  padding: var(--space-3) var(--space-3-5);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
}

.agent-overview__no-data { color: var(--color-text-tertiary); }

.agent-overview__network-strip {
  grid-column: 1 / -1;
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
  padding-top: var(--space-3);
  border-top: 1px solid var(--color-border-subtle);
  font-size: var(--text-xs);
  font-variant-numeric: tabular-nums;
}

.agent-overview__network-label {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  color: var(--color-text-tertiary);
}

.agent-overview__network-rates {
  display: inline-flex;
  flex-wrap: wrap;
  align-items: baseline;
  gap: var(--space-1-5);
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  font-variant-numeric: tabular-nums;
  color: var(--color-text-primary);
  font-weight: var(--font-semibold);
}

.agent-overview__rate {
  display: inline-flex;
  align-items: baseline;
  gap: 0.25rem;
  white-space: nowrap;
  line-height: 1.25;
}

.agent-overview__rate-arrow {
  color: var(--color-text-muted);
  font-weight: var(--font-medium);
}

.agent-overview__rate--down .agent-overview__rate-arrow { color: var(--color-chart-2); }
.agent-overview__rate--up .agent-overview__rate-arrow { color: var(--color-chart-3); }

.agent-overview__rate-sep {
  color: var(--color-text-muted);
  opacity: 0.6;
}

/* Traffic card */
.agent-overview__traffic-body {
  display: grid;
  gap: var(--space-4);
}

.agent-overview__quota-bar {
  display: grid;
  gap: var(--space-2);
  padding: var(--space-2) var(--space-3);
  border-radius: var(--radius-lg);
  border: 1px solid var(--color-border-subtle);
  background: var(--color-bg-subtle);
}

.agent-overview__quota-bar--danger {
  border-color: var(--color-danger-border);
  background: var(--color-danger-50);
}

.agent-overview__quota-meta {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
  font-variant-numeric: tabular-nums;
}

.agent-overview__inline-action {
  min-height: 2rem;
  padding: 0;
  border: 0;
  background: transparent;
  color: var(--color-primary);
  font: inherit;
  font-weight: var(--font-medium);
  cursor: pointer;
}

.agent-overview__inline-action:hover { text-decoration: underline; }
.agent-overview__inline-action:focus-visible { outline: 2px solid var(--color-focus-ring); outline-offset: 2px; border-radius: var(--radius-xs); }

.agent-overview__quota-track {
  height: 6px;
  border-radius: var(--radius-full);
  background: var(--color-meter-track);
  overflow: hidden;
}

.agent-overview__quota-fill {
  display: block;
  height: 100%;
  border-radius: inherit;
  transition: width var(--duration-normal) var(--ease-default);
}

.agent-overview__quota-fill--success { background: var(--color-meter); }
.agent-overview__quota-fill--warning { background: var(--color-meter-warning); }
.agent-overview__quota-fill--danger { background: var(--color-meter-danger); }

/* Related resources card */
.agent-overview__counts {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-2);
}
.agent-overview__count {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto auto auto;
  gap: var(--space-2);
  align-items: center;
  min-height: 3.25rem;
  padding: var(--space-2) var(--space-3);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-lg);
  background: var(--color-bg-surface);
  color: var(--color-text-primary);
  font: inherit;
  text-align: start;
  cursor: pointer;
  transition: background-color var(--duration-fast) var(--ease-default), border-color var(--duration-fast) var(--ease-default);
}
.agent-overview__count.has-error { color: var(--color-warning-text); border-color: var(--color-warning-border); }
.agent-overview__count:hover:not(:disabled) {
  border-color: var(--color-border-default);
  background: var(--color-bg-hover);
}
.agent-overview__count:disabled { cursor: progress; }
.agent-overview__count:focus-visible { outline: 2px solid var(--color-focus-ring); outline-offset: 2px; }
.agent-overview__count-head {
  display: inline-flex;
  align-items: center;
  gap: var(--space-2-5);
  min-width: 0;
}
.agent-overview__count-icon {
  display: inline-grid;
  place-items: center;
  width: 1.875rem;
  height: 1.875rem;
  border-radius: var(--radius-md);
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
  font-size: 1.125rem;
  flex: none;
}
.agent-overview__count-label {
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  overflow-wrap: break-word;
  word-break: normal;
}
.agent-overview__count-arrow { grid-area: 1 / 4; color: var(--color-text-tertiary); font-size: var(--text-sm); }
.agent-overview__count-value {
  grid-area: 1 / 3;
  font-size: var(--text-lg);
  font-weight: var(--font-semibold);
  font-variant-numeric: tabular-nums;
  line-height: 1.15;
}
.agent-overview__count-sub {
  grid-area: 1 / 2;
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
}
.has-error .agent-overview__count-sub { color: var(--color-warning-text); }

/* System & Sync card */
.agent-overview__sys-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-3-5) var(--space-4);
  margin: 0;
}

.agent-overview__sys-item {
  display: grid;
  gap: var(--space-1);
  min-width: 0;
  align-content: start;
}

.agent-overview__sys-item dd.is-warning { color: var(--color-warning-text); }
.agent-overview__card--system :deep(.node-revision) {
  padding-block-end: var(--space-3);
  border-bottom: 1px solid var(--color-border-subtle);
  margin-bottom: var(--space-3);
}

.agent-overview__sys-item dt {
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
}

.agent-overview__sys-item dd {
  margin: 0;
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  overflow-wrap: break-word;
  word-break: normal;
}

.agent-overview__mono {
  font-family: var(--font-mono);
  font-size: var(--text-xs);
}

.agent-overview__tags {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-1-5);
}

.agent-overview__tag {
  padding: 0.125rem 0.4375rem;
  border-radius: var(--radius-xs);
  border: 0;
  background: var(--color-bg-sunken);
  color: var(--color-text-secondary);
  font-family: var(--font-mono);
  font-size: 0.6875rem;
  font-weight: var(--font-medium);
}

@media (prefers-reduced-motion: reduce) {
  .agent-overview__count,
  .agent-overview__count-label,
  .agent-overview__count-arrow,
  .agent-overview__quota-fill {
    transition: none;
  }
  .agent-overview__count:hover {
    transform: none;
  }
}

@container agent-overview (max-width: 52rem) {
  .agent-overview {
    grid-template-columns: minmax(0, 1fr);
    gap: var(--space-4);
  }
  .agent-overview--no-traffic .agent-overview__resources {
    grid-template-columns: minmax(0, 1fr);
  }
}

@container agent-overview (max-width: 25rem) {
  .agent-overview__count { gap: var(--space-1-5); padding-inline: var(--space-2); }
  .agent-overview__count-arrow { display: none; }
  .agent-overview__count-sub { max-width: 9em; text-align: end; }
  .agent-overview__sys-grid { gap: var(--space-3); }
}
</style>
