<template>
  <div class="agent-overview-container" data-testid="detail-tab-overview">
    <div
      class="agent-overview"
      :class="{ 'agent-overview--no-traffic': !traffic.enabled }"
    >
    <!-- Card 1: Real-time Resource Monitoring & Live Network Speeds -->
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

    <!-- Card 2: Traffic & Quota -->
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
            :network-metrics="networkMetrics"
            :loading="traffic.summaryLoading"
          />
          <div
            v-if="quotaProgress && !traffic.summaryLoading"
            class="agent-overview__quota-bar"
            :class="{ 'agent-overview__quota-bar--danger': quotaProgress.tone === 'danger' }"
            data-testid="detail-overview-quota-bar"
          >
            <div class="agent-overview__quota-meta">
              <span>{{ t('agents.detail.overview.quotaUsed', { pct: quotaProgress.pctLabel }) }}</span>
              <button
                type="button"
                class="agent-overview__inline-action"
                data-testid="detail-overview-calibrate"
                @click="$emit('open-tab', 'traffic')"
              >{{ t('agents.detail.overview.calibrateCta') }}</button>
            </div>
            <div class="agent-overview__quota-track" aria-hidden="true">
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

    <!-- Card 3: Related Resources -->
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
          :title="item.hint || undefined"
          :data-testid="`detail-count-${item.key}`"
          @click="$emit('open-related', item.anchor)"
        >
          <span class="agent-overview__count-head">
            <span class="agent-overview__count-icon" :data-resource="item.key" aria-hidden="true">
              <span :class="item.icon"></span>
            </span>
            <span class="agent-overview__count-label">{{ item.label }}</span>
            <span class="i-ph-caret-right agent-overview__count-arrow" aria-hidden="true"></span>
          </span>
          <span class="agent-overview__count-value">
            {{ item.value }}<span v-if="item.hint" class="visually-hidden"> {{ item.hint }}</span>
          </span>
          <span v-if="item.hint" class="agent-overview__count-sub" aria-hidden="true">{{ item.hint }}</span>
        </button>
      </div>
    </SectionCard>

    <!-- Card 4: Sync & System Status -->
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
          <dd>{{ packageStatusLabel }}</dd>
        </div>
        <div class="agent-overview__sys-item">
          <dt>{{ t('agents.detail.system.lastSeen') }}</dt>
          <dd>{{ lastSeenText || '—' }}</dd>
        </div>
        <div v-if="platformDisplay" class="agent-overview__sys-item">
          <dt>{{ t('agents.detail.system.platform') }}</dt>
          <dd class="agent-overview__mono">{{ platformDisplay }}</dd>
        </div>
        <div v-if="agentTags.length" class="agent-overview__sys-item agent-overview__sys-item--wide">
          <dt>{{ t('agents.edit.tagsLabel') }}</dt>
          <dd class="agent-overview__tags">
            <span v-for="tag in agentTags" :key="tag" class="agent-overview__tag">{{ tag }}</span>
          </dd>
        </div>
      </dl>
    </SectionCard>
    </div>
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
import StatusPill from '../../base/StatusPill.vue'
import TrafficSummaryCards from '../../traffic/TrafficSummaryCards.vue'
import { barTone, bytesPair, clamp, cpuUsage, rate } from '../../../utils/agentMetrics.js'
import { agentTrafficBytes, formatPercentage, usagePercent } from '../../../utils/trafficStats.js'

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
  webCount: { type: Number, default: 0 },
  portCount: { type: Number, default: 0 },
  certificateCount: { type: Number, default: 0 },
  listenerCount: { type: Number, default: 0 },
})

defineEmits(['retry-metrics', 'open-tab', 'open-related'])

const { t } = useI18n()

const networkMetrics = computed(() => props.metrics?.network || null)
const hasNetworkRates = computed(() => {
  const net = networkMetrics.value
  return Boolean(net && (net.rx_bytes_per_second != null || net.tx_bytes_per_second != null))
})

const quotaProgress = computed(() => {
  const summary = props.traffic?.summary
  const rawQuota = summary?.monthly_quota_bytes ?? summary?.quota_bytes
  const quotaNum = rawQuota == null || rawQuota === '' ? null : Number(rawQuota)
  if (quotaNum === null || !Number.isFinite(quotaNum) || quotaNum < 0) return null
  const used = agentTrafficBytes(summary)
  const pct = usagePercent(used, quotaNum)
  if (pct == null) return null
  const tone = props.traffic?.healthBadge?.tone === 'danger' || pct >= 95
    ? 'danger'
    : (pct >= 80 ? 'warning' : 'success')
  return {
    width: clamp(pct),
    pctLabel: formatPercentage(pct),
    tone,
  }
})

const syncPillStatus = computed(() => {
  if (props.syncTone === 'success') return 'active'
  if (props.syncTone === 'danger') return 'failed'
  if (props.syncTone === 'warning') return 'pending'
  return 'neutral'
})

const packageStatusLabel = computed(() => {
  const map = {
    aligned: 'agents.detail.system.packageAligned',
    pending: 'agents.detail.system.packagePending',
    locked: 'agents.detail.system.packageLocked',
    unavailable: 'agents.detail.system.packageUnavailable',
  }
  const key = map[props.packageStatus]
  return key ? t(key) : '—'
})

const platformDisplay = computed(() => {
  const platform = String(props.agent?.runtime_package_platform || props.agent?.platform || '').trim()
  const arch = String(props.agent?.runtime_package_arch || '').trim()
  return [platform, arch].filter(Boolean).join(' / ')
})

const agentTags = computed(() => (Array.isArray(props.agent?.tags) ? props.agent.tags.filter(Boolean) : []))

const relatedCounts = computed(() => [
  {
    key: 'services',
    icon: 'i-ph-stack',
    anchor: 'detail-related-services',
    value: props.webCount + props.portCount,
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
])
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
  padding: var(--space-3);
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

.agent-overview__quota-fill--success { background: var(--color-primary); }
.agent-overview__quota-fill--warning { background: var(--color-warning-solid); }
.agent-overview__quota-fill--danger { background: var(--color-danger-solid); }

/* Related resources card */
.agent-overview__counts {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: var(--space-3);
}

.agent-overview__count {
  display: grid;
  align-content: start;
  gap: var(--space-2);
  min-width: 0;
  padding: var(--space-3);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  font: inherit;
  text-align: left;
  cursor: pointer;
  transition:
    background-color var(--duration-fast) var(--ease-default),
    border-color var(--duration-fast) var(--ease-default),
    box-shadow var(--duration-fast) var(--ease-default),
    transform var(--duration-fast) var(--ease-default);
}

.agent-overview__count:hover {
  background: var(--color-bg-surface);
  border-color: var(--color-border-strong);
  box-shadow: var(--shadow-sm);
  transform: translateY(-1px);
}

.agent-overview__count:focus-visible {
  outline: none;
  border-color: var(--color-primary);
  box-shadow: var(--shadow-focus);
}

.agent-overview__count-head {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  min-width: 0;
}

.agent-overview__count-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 1.75rem;
  height: 1.75rem;
  border-radius: var(--radius-md);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-surface);
  color: var(--color-text-secondary);
  font-size: 0.9375rem;
  flex-shrink: 0;
  transition:
    color var(--duration-fast) var(--ease-default),
    border-color var(--duration-fast) var(--ease-default),
    background-color var(--duration-fast) var(--ease-default);
}

.agent-overview__count:hover .agent-overview__count-icon,
.agent-overview__count:focus-visible .agent-overview__count-icon {
  color: var(--color-primary);
  border-color: var(--color-primary-200);
  background: var(--color-primary-50);
}

.agent-overview__count-label {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  transition: color var(--duration-fast) var(--ease-default);
}

.agent-overview__count-arrow {
  width: 0.75rem;
  height: 0.75rem;
  color: var(--color-text-muted);
  opacity: 0.6;
  flex-shrink: 0;
  transition: opacity var(--duration-fast) var(--ease-default), transform var(--duration-fast) var(--ease-default), color var(--duration-fast) var(--ease-default);
}

.agent-overview__count:hover .agent-overview__count-label,
.agent-overview__count:focus-visible .agent-overview__count-label,
.agent-overview__count:hover .agent-overview__count-arrow,
.agent-overview__count:focus-visible .agent-overview__count-arrow {
  color: var(--color-primary);
}

.agent-overview__count:hover .agent-overview__count-arrow,
.agent-overview__count:focus-visible .agent-overview__count-arrow {
  opacity: 1;
  transform: translateX(2px);
}

.agent-overview__count-value {
  margin: 0;
  color: var(--color-text-primary);
  font-family: var(--font-mono);
  font-size: var(--text-2xl);
  font-weight: var(--font-semibold);
  font-variant-numeric: tabular-nums;
  line-height: 1.15;
}

.agent-overview__count-sub {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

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

.agent-overview__sys-item--wide {
  grid-column: 1 / -1;
}

.agent-overview__sys-item dt {
  color: var(--color-text-muted);
  font-size: var(--text-xs);
}

.agent-overview__sys-item dd {
  margin: 0;
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  overflow-wrap: anywhere;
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
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-subtle);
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

@container agent-overview (max-width: 30rem) {
  .agent-overview__counts {
    grid-template-columns: minmax(0, 1fr);
    gap: var(--space-2);
  }
  .agent-overview__count {
    grid-template-columns: minmax(0, 1fr) auto auto;
    align-items: center;
    column-gap: var(--space-2);
    min-height: 2.75rem;
    padding: var(--space-2-5) var(--space-3);
  }
  .agent-overview__count-arrow { display: none; }
  .agent-overview__count-sub { grid-area: 1 / 2; }
  .agent-overview__count-value { grid-area: 1 / 3; font-size: var(--text-lg); }
  .agent-overview__sys-grid {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
