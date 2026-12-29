<template>
  <article
    class="agent-monitor-card"
    :class="[
      `agent-monitor-card--${statusTone}`,
      { 'is-selected': selectable && selected },
    ]"
  >
    <div class="agent-monitor-card__header">
      <div class="agent-monitor-card__identity">
        <div class="agent-monitor-card__title-row">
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
          <span v-if="agent.is_local" class="agent-monitor-card__local" data-testid="monitor-card-local">{{ t('agents.table.localBadge') }}</span>
        </div>

        <div v-if="metaItems.length" class="agent-monitor-card__meta" data-testid="monitor-card-meta" :title="metaTitle">
          <template v-for="(item, index) in metaItems" :key="item.key">
            <span v-if="index > 0" class="agent-monitor-card__meta-sep" aria-hidden="true">·</span>
            <span
              class="agent-monitor-card__meta-item"
              :class="{ 'agent-monitor-card__meta-item--mono': item.mono, 'agent-monitor-card__meta-item--endpoint': item.key === 'endpoint' }"
            >{{ item.text }}</span>
          </template>
        </div>
      </div>

      <AgentStatusBadge :agent="agent" />
    </div>

    <p v-if="needsUpgrade" class="agent-monitor-card__upgrade" data-testid="monitor-card-needs-upgrade">
      <span class="i-ph-arrow-circle-up agent-monitor-card__upgrade-icon" aria-hidden="true" />
      <span>{{ t('agents.card.upgradeHint') }}</span>
    </p>

    <div v-if="showOfflinePanel" class="agent-monitor-card__offline" data-testid="monitor-card-offline">
      <span v-if="!isOffline" data-testid="monitor-card-offline-title">{{ t('agents.card.noMetricsTitle') }}</span>
      <span data-testid="monitor-card-last-seen">{{ lastSeenText }}</span>
    </div>

    <div v-else class="agent-monitor-card__metrics">
      <AgentMetricTile
        data-testid="monitor-card-cpu"
        :label="t('agents.card.cpu')"
        metric-kind="cpu"
        variant="compact"
        display-mode="ring"
        :value="cpuUsage(metrics, { compact: true })"
        :percent="metrics.cpu_usage_percent"
        :tone="barTone(metrics.cpu_usage_percent)"
      />
      <AgentMetricTile
        data-testid="monitor-card-memory"
        :label="t('agents.card.memory')"
        metric-kind="memory"
        variant="compact"
        display-mode="ring"
        :value="bytesPair(metrics.memory_used_bytes, metrics.memory_total_bytes, { compact: true })"
        :percent="metrics.memory_usage_percent"
        :tone="barTone(metrics.memory_usage_percent)"
      />
      <AgentMetricTile
        data-testid="monitor-card-disk"
        :label="t('agents.card.disk')"
        metric-kind="disk"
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

    <footer v-if="showFooter" class="agent-monitor-card__footer" data-testid="monitor-card-footer">
      <div class="agent-monitor-card__footer-row">
        <span
          v-if="hasServicesData"
          class="agent-monitor-card__services"
          :title="servicesDetail"
          data-testid="monitor-card-services"
        >
          <span class="i-ph-stack agent-monitor-card__footer-icon" aria-hidden="true" />
          <span class="agent-monitor-card__services-num">{{ totalServices }}</span>
          <span class="agent-monitor-card__services-unit">{{ t('agents.table.servicesUnit') }}</span>
          <span class="visually-hidden">{{ servicesDetail }}</span>
        </span>

        <span v-if="trafficInfo" class="agent-monitor-card__traffic" data-testid="monitor-card-traffic">
          <span class="agent-monitor-card__traffic-used">{{ trafficInfo.usedLabel }}</span>
          <span v-if="trafficInfo.blocked" class="agent-monitor-card__traffic-blocked" data-testid="monitor-card-traffic-blocked">{{ t('agents.table.quotaBlocked') }}</span>
          <span v-else-if="trafficInfo.quotaLabel" class="agent-monitor-card__traffic-quota">/ {{ trafficInfo.quotaLabel }}</span>
          <span v-else class="agent-monitor-card__traffic-quota">{{ t('agents.table.unlimitedShort') }}</span>
        </span>
      </div>

      <div
        v-if="trafficInfo?.hasQuota"
        class="agent-monitor-card__quota-track"
        aria-hidden="true"
        data-testid="monitor-card-quota-track"
      >
        <span
          class="agent-monitor-card__quota-fill"
          :class="`agent-monitor-card__quota-fill--${trafficInfo.tone}`"
          :style="{ width: `${trafficInfo.percentWidth}%` }"
        />
      </div>
    </footer>
  </article>
</template>

<script setup>
import { computed } from 'vue'
import AgentMetricTile from './AgentMetricTile.vue'
import AgentStatusBadge from './AgentStatusBadge.vue'
import { canDeleteAgent, getAgentStatus, getAgentEndpointDisplay, timeAgoLong } from '../utils/agentHelpers.js'
import { barTone, bytesPair, clamp, cpuUsage, rate } from '../utils/agentMetrics.js'
import { agentTrafficBytes, formatBytes, usagePercent } from '../utils/trafficStats.js'
import {
  getAgentPortServiceCount,
  getAgentTotalServiceCount,
  getAgentWebServiceCount,
  isAgentNeedsUpgrade,
} from './agent/agentUpgrade.js'
import { useI18n } from '../i18n/index.js'

const props = defineProps({
  agent: { type: Object, required: true },
  trafficSummary: { type: Object, default: null },
  showTraffic: { type: Boolean, default: true },
  selectable: { type: Boolean, default: false },
  selected: { type: Boolean, default: false }
})

defineEmits(['details'])

const { t } = useI18n()

const needsUpgrade = computed(() => isAgentNeedsUpgrade(props.agent))
const displayName = computed(() => props.agent.name || props.agent.id || t('agents.page.unnamed'))
const endpoint = computed(() => getAgentEndpointDisplay(props.agent))
const nameTitle = computed(() => {
  const address = endpoint.value.full
  return address === '—' ? displayName.value : `${displayName.value} · ${address}`
})

const versionLabel = computed(() => {
  const raw = String(props.agent.runtime_package_version || props.agent.version || '').trim()
  if (!raw) return ''
  return raw.startsWith('v') ? raw : `v${raw}`
})

const platformLabel = computed(() => {
  const platform = String(props.agent.runtime_package_platform || props.agent.platform || '').trim()
  const arch = String(props.agent.runtime_package_arch || '').trim()
  return [platform, arch].filter(Boolean).join('/')
})

const metaItems = computed(() => {
  const items = []
  if (endpoint.value.primary !== '—') {
    const suffix = endpoint.value.extraCount ? ` +${endpoint.value.extraCount}` : ''
    items.push({ key: 'endpoint', text: `${endpoint.value.primary}${suffix}`, mono: true })
  }
  if (versionLabel.value) {
    items.push({ key: 'version', text: versionLabel.value, mono: true })
  }
  if (platformLabel.value) {
    items.push({ key: 'platform', text: platformLabel.value, mono: true })
  }
  return items
})

const metaTitle = computed(() => {
  const parts = []
  if (endpoint.value.full !== '—') parts.push(endpoint.value.full)
  if (versionLabel.value) parts.push(versionLabel.value)
  if (platformLabel.value) parts.push(platformLabel.value)
  return parts.join(' · ') || undefined
})

const metrics = computed(() => props.agent.monitor?.metrics || props.agent.metrics || {})
const network = computed(() => metrics.value.network || null)
const status = computed(() => getAgentStatus(props.agent))
const isOffline = computed(() => status.value === 'offline')
const statusTone = computed(() => {
  if (status.value === 'online') return 'success'
  if (status.value === 'offline' || status.value === 'failed') return 'danger'
  if (status.value === 'pending') return 'warning'
  return 'neutral'
})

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

const webCount = computed(() => getAgentWebServiceCount(props.agent))
const portCount = computed(() => getAgentPortServiceCount(props.agent))
const hasServicesData = computed(() => (
  props.agent.services_count != null
  || props.agent.services_total != null
  || props.agent.http_rules_count != null
  || props.agent.l4_rules_count != null
))
const totalServices = computed(() => {
  const breakdownTotal = getAgentTotalServiceCount(props.agent)
  if (breakdownTotal > 0 || props.agent.services_count != null) return breakdownTotal
  return Number(props.agent.services_total) || 0
})
const servicesDetail = computed(() => t('agents.card.servicesSummary', {
  web: webCount.value,
  port: portCount.value,
}))

const trafficInfo = computed(() => {
  if (!props.showTraffic || !props.trafficSummary) return null
  const summary = props.trafficSummary
  const used = agentTrafficBytes(summary)
  const rawQuota = summary.quota_bytes ?? summary.monthly_quota_bytes
  const quotaNum = rawQuota == null || rawQuota === '' ? null : Number(rawQuota)
  const hasQuota = quotaNum !== null && Number.isFinite(quotaNum) && quotaNum >= 0
  const pct = hasQuota ? usagePercent(used, quotaNum) : null
  const blocked = Boolean(summary.blocked || summary.quota_blocked)
  const tone = blocked || (pct != null && pct >= 95)
    ? 'danger'
    : (pct != null && pct >= 80 ? 'warning' : 'success')
  return {
    usedLabel: formatBytes(used),
    hasQuota,
    quotaLabel: hasQuota ? formatBytes(quotaNum) : '',
    percentWidth: pct != null ? clamp(pct) : 0,
    blocked,
    tone,
  }
})

const showFooter = computed(() => Boolean(hasServicesData.value || trafficInfo.value))
</script>

<style scoped>
.agent-monitor-card {
  position: relative;
  container-type: inline-size;
  display: flex;
  flex-direction: column;
  min-width: 0;
  gap: var(--space-3-5);
  padding: var(--space-4) var(--space-4-5);
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-card);
  box-shadow: var(--shadow-surface);
  color: var(--color-text-secondary);
  font-variant-numeric: tabular-nums;
  transition:
    border-color var(--duration-fast) var(--ease-default),
    box-shadow var(--duration-fast) var(--ease-default),
    transform var(--duration-fast) var(--ease-default);
}

.agent-monitor-card--danger {
  border-color: color-mix(in srgb, var(--color-danger-border) 80%, var(--color-border-default));
}

.agent-monitor-card:has(:focus-visible),
.agent-monitor-card.is-selected {
  border-color: var(--color-primary);
  box-shadow: var(--shadow-focus);
}

@media (hover: hover) {
  .agent-monitor-card:has(.agent-monitor-card__open:hover) {
    border-color: var(--color-border-strong);
    box-shadow: var(--shadow-surface-hover);
    transform: translateY(-1px);
  }
  .agent-monitor-card__open:hover { color: var(--color-primary); }
}

@media (prefers-reduced-motion: reduce) {
  .agent-monitor-card {
    transition: none;
  }
  .agent-monitor-card:has(.agent-monitor-card__open:hover) {
    transform: none;
  }
}

.agent-monitor-card__header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: var(--space-2-5);
  min-width: 0;
}

.agent-monitor-card__identity {
  display: grid;
  gap: 3px;
  min-width: 0;
  flex: 1;
}

.agent-monitor-card__title-row {
  display: flex;
  align-items: center;
  gap: var(--space-1-5);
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

.agent-monitor-card__name {
  overflow: hidden;
  min-width: 0;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--color-text-primary);
  font-size: var(--text-base);
  font-weight: var(--font-semibold);
  letter-spacing: -0.01em;
}

.agent-monitor-card__local {
  display: inline-flex;
  align-items: center;
  height: 1.125rem;
  padding: 0 0.375rem;
  border-radius: var(--radius-full);
  border: 1px solid var(--color-primary-200);
  background: var(--color-primary-subtle);
  color: var(--color-primary);
  font-size: 0.6875rem;
  font-weight: var(--font-medium);
  white-space: nowrap;
  flex-shrink: 0;
}

.agent-monitor-card__meta {
  display: flex;
  align-items: center;
  gap: var(--space-1);
  min-width: 0;
  overflow: hidden;
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  line-height: 1.35;
}

.agent-monitor-card__meta-item {
  white-space: nowrap;
  flex-shrink: 0;
}

.agent-monitor-card__meta-item--endpoint {
  min-width: 0;
  flex-shrink: 1;
  overflow: hidden;
  text-overflow: ellipsis;
}

.agent-monitor-card__meta-item--mono {
  font-family: var(--font-mono);
}

.agent-monitor-card__meta-sep {
  color: var(--color-text-muted);
  flex-shrink: 0;
}

.agent-monitor-card__upgrade {
  display: flex;
  align-items: center;
  gap: var(--space-1-5);
  margin: calc(-1 * var(--space-1)) 0 0;
  padding: var(--space-1-5) var(--space-2-5);
  border: 1px solid var(--color-warning-border);
  border-radius: var(--radius-md);
  background: var(--color-warning-soft);
  color: var(--color-warning-text);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
}

.agent-monitor-card__upgrade-icon {
  width: 0.875rem;
  height: 0.875rem;
  flex-shrink: 0;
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
  padding: var(--space-4) var(--space-3);
  border-radius: var(--radius-lg);
  border: 1px dashed var(--color-border-default);
  background: var(--color-bg-subtle);
  color: var(--color-text-tertiary);
  font-size: var(--text-sm);
}

.agent-monitor-card__footer {
  display: grid;
  gap: var(--space-2);
  margin-top: auto;
  padding-top: var(--space-3);
  border-top: 1px solid var(--color-border-subtle);
  min-width: 0;
}

.agent-monitor-card__footer-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-1-5) var(--space-3);
  min-width: 0;
  font-size: var(--text-xs);
}

.agent-monitor-card__services {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  min-width: 0;
  color: var(--color-text-secondary);
  white-space: nowrap;
}

.agent-monitor-card__footer-icon {
  width: 0.875rem;
  height: 0.875rem;
  color: var(--color-primary);
  flex-shrink: 0;
}

.agent-monitor-card__services-num {
  color: var(--color-text-primary);
  font-weight: var(--font-semibold);
}

.agent-monitor-card__services-unit {
  color: var(--color-text-tertiary);
}

.agent-monitor-card__traffic {
  display: inline-flex;
  align-items: baseline;
  gap: var(--space-1);
  margin-left: auto;
  min-width: 0;
  font-family: var(--font-mono);
  white-space: nowrap;
}

.agent-monitor-card__traffic-used {
  color: var(--color-text-primary);
  font-weight: var(--font-semibold);
}

.agent-monitor-card__traffic-quota {
  color: var(--color-text-muted);
  font-family: var(--font-sans);
}

.agent-monitor-card__traffic-blocked {
  padding: 0 0.375rem;
  border-radius: var(--radius-full);
  border: 1px solid var(--color-danger-border);
  background: var(--color-danger-soft);
  color: var(--color-danger-text);
  font-family: var(--font-sans);
  font-size: 0.6875rem;
  font-weight: var(--font-medium);
}

.agent-monitor-card__quota-track {
  height: 4px;
  border-radius: var(--radius-full);
  background: var(--color-meter-track);
  overflow: hidden;
}

.agent-monitor-card__quota-fill {
  display: block;
  height: 100%;
  border-radius: inherit;
  transition: width var(--duration-normal) var(--ease-default);
}

.agent-monitor-card__quota-fill--success {
  background: var(--color-meter-gradient, var(--color-meter));
}

.agent-monitor-card__quota-fill--warning {
  background: var(--color-meter-warning-gradient, var(--color-warning-solid));
}

.agent-monitor-card__quota-fill--danger {
  background: var(--color-meter-danger-gradient, var(--color-danger-solid));
}
</style>
