<template>
  <article
    class="agent-monitor-card"
    :class="[
      `agent-monitor-card--${nodeStatusTone(status)}`,
      { 'is-selected': selectable && selected },
    ]"
  >
    <div class="agent-monitor-card__header">
      <AgentPlatformMark v-if="!selectable" :agent="agent" aria-hidden="true" />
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
            <span class="agent-monitor-card__name" data-testid="monitor-card-name" :title="nameTitle"><template v-for="(part, idx) in breakableUrl(displayName)" :key="idx"><wbr v-if="idx" />{{ part }}</template></span>
          </label>
          <template v-else>
            <button
              type="button"
              class="agent-monitor-card__open agent-monitor-card__name"
              data-testid="monitor-card-name"
              :aria-label="t('agents.table.viewRowAria', { name: displayName + ' · ' + agent.id })"
              :title="nameTitle"
              @click="$emit('details', agent)"
            ><template v-for="(part, idx) in breakableUrl(displayName)" :key="idx"><wbr v-if="idx" />{{ part }}</template></button>
          </template>
        </div>
      </div>
      <AgentStatusBadge :agent="agent" />
      <AgentRowActions
        v-if="actionsEnabled"
        class="agent-monitor-card__actions"
        :agent="agent"
        @rename="$emit('rename', agent)"
        @upgrade="$emit('upgrade', agent)"
        @delete="$emit('delete', agent)"
      />
      <div v-if="showId || metaTitle || agent.is_local" class="agent-monitor-card__meta" data-testid="monitor-card-meta" :title="metaTitle">
        <code v-if="showId" class="agent-monitor-card__id">{{ agent.id }}</code>
        <span v-if="buildLabel" class="agent-monitor-card__build">{{ buildLabel }}</span>
        <div v-if="agent.is_local || endpoint.primary !== '—'" class="agent-monitor-card__address">
          <span v-if="agent.is_local" class="agent-monitor-card__local" data-testid="monitor-card-local">{{ t('agents.table.localBadge') }}</span>
          <CopyField
            v-if="actionsEnabled && endpoint.primary !== '—'"
            :value="endpoint.primary"
            inline
            mono
            wrap
            :label="t('agents.card.address')"
          />
          <span v-else-if="endpoint.primary !== '—'" class="agent-monitor-card__endpoint"><template v-for="(part, idx) in breakableUrl(endpoint.primary)" :key="idx"><wbr v-if="idx" />{{ part }}</template></span>
          <span v-if="endpoint.extraCount"> +{{ endpoint.extraCount }}</span>
        </div>
      </div>
    </div>

    <div class="agent-monitor-card__activity">
      <span>{{ status === 'failed' || status === 'pending' ? t('agents.impact.online') : agentSyncLabel(agent, t) }}</span>
      <span v-if="!showOfflinePanel">{{ lastSeenText }}</span>
      <time v-if="seen.absolute" :datetime="agent.last_seen_at">{{ seen.absolute }}</time>
    </div>
    <div v-if="!isOffline" class="agent-monitor-card__metrics">
      <AgentMetricTile
        data-testid="monitor-card-cpu"
        :label="t('agents.table.cpuShort')"
        metric-kind="cpu"
        variant="compact"
        display-mode="bar"
        details
        :value="showOfflinePanel ? null : cpuUsage(metrics, { compact: true })"
        :percent="showOfflinePanel ? null : metrics.cpu_usage_percent"
        :tone="showOfflinePanel ? 'neutral' : barTone(metrics.cpu_usage_percent)"
      />
      <AgentMetricTile
        data-testid="monitor-card-memory"
        :label="t('agents.table.memShort')"
        metric-kind="memory"
        variant="compact"
        display-mode="bar"
        details
        :value="showOfflinePanel ? null : bytesPair(metrics.memory_used_bytes, metrics.memory_total_bytes, { compact: true })"
        :percent="showOfflinePanel ? null : metrics.memory_usage_percent"
        :tone="showOfflinePanel ? 'neutral' : barTone(metrics.memory_usage_percent)"
      />
      <AgentMetricTile
        data-testid="monitor-card-disk"
        :label="t('agents.table.diskShort')"
        metric-kind="disk"
        variant="compact"
        display-mode="bar"
        details
        :value="showOfflinePanel ? null : bytesPair(metrics.disk_used_bytes, metrics.disk_total_bytes, { compact: true })"
        :percent="showOfflinePanel ? null : metrics.disk_usage_percent"
        :tone="showOfflinePanel ? 'neutral' : barTone(metrics.disk_usage_percent)"
      />
    </div>

    <footer v-if="showFooter || needsUpgrade" class="agent-monitor-card__footer" data-testid="monitor-card-footer">
      <p v-if="syncReason" class="agent-monitor-card__reason" :title="agent.last_apply_message" data-testid="monitor-card-sync-reason">{{ syncReason }}</p>
      <component
        :is="actionsEnabled ? 'button' : 'p'"
        v-if="needsUpgrade"
        :type="actionsEnabled ? 'button' : undefined"
        class="agent-monitor-card__upgrade"
        data-testid="monitor-card-needs-upgrade"
        @click="actionsEnabled && $emit('upgrade', agent)"
      >
        <span class="i-ph-arrow-circle-up agent-monitor-card__upgrade-icon" aria-hidden="true" />
        <span>{{ t('agents.card.upgradeHint') }}</span>
        <span v-if="actionsEnabled" class="i-ph-caret-right" aria-hidden="true"></span>
      </component>
      <div class="agent-monitor-card__footer-row">
        <div
          v-if="showOfflinePanel"
          class="agent-monitor-card__offline"
          :class="{ 'agent-monitor-card__offline--danger': isOffline }"
          data-testid="monitor-card-offline"
        >
          <span v-if="!isOffline" data-testid="monitor-card-offline-title">{{ t('agents.card.noMetricsTitle') }}</span>
          <span v-if="!isOffline" class="agent-monitor-card__footer-sep" aria-hidden="true">·</span>
          <span data-testid="monitor-card-last-seen">{{ lastSeenText }}</span>
        </div>

        <div v-else-if="hasNetworkRates" class="agent-monitor-card__network">
          <AgentMetricTile
            data-testid="monitor-card-network"
            :label="t('agents.card.network')"
            variant="compact"
            :network-down="rate(network?.rx_bytes_per_second)"
            :network-up="rate(network?.tx_bytes_per_second)"
          />
          <AgentNetworkTrend v-if="live" :key="agent.id" :network="network" />
        </div>

        <div v-if="hasServicesData || trafficInfo" class="agent-monitor-card__summary">
          <component
            :is="actionsEnabled ? 'button' : 'span'"
            v-if="hasServicesData"
            :type="actionsEnabled ? 'button' : undefined"
            class="agent-monitor-card__services"
            @click="actionsEnabled && $emit('open-tab', 'related')"
            :title="servicesDetail"
            data-testid="monitor-card-services"
          >
            <span class="agent-monitor-card__services-num">{{ relatedCount === null ? t('agents.impact.unknownCount') : t('agents.impact.nodeCount', { count: relatedCount }) }}</span>
            <span v-if="entryCount !== null" class="agent-monitor-card__services-unit">{{ t('agents.impact.entry', { count: entryCount }) }}</span>
            <span class="visually-hidden">{{ servicesDetail }}</span>
            <span v-if="actionsEnabled" class="i-ph-caret-right" aria-hidden="true"></span>
          </component>

          <component
            :is="actionsEnabled ? 'button' : 'span'"
            v-if="trafficInfo"
            :type="actionsEnabled ? 'button' : undefined"
            class="agent-monitor-card__traffic"
            data-testid="monitor-card-traffic"
            @click="actionsEnabled && $emit('open-tab', 'traffic')"
          >
            <span class="visually-hidden">{{ t('agents.table.colTraffic') }}</span>
            <span class="agent-monitor-card__traffic-used">{{ trafficInfo.usedLabel }}</span>
            <span v-if="trafficInfo.blocked" class="agent-monitor-card__traffic-blocked" data-testid="monitor-card-traffic-blocked"><StatusMark tone="danger" />{{ t('agents.table.quotaBlocked') }}</span>
            <span v-else-if="trafficInfo.quotaLabel" class="agent-monitor-card__traffic-quota">/ {{ trafficInfo.quotaLabel }}</span>
            <span v-else class="agent-monitor-card__traffic-quota">{{ t('agents.table.unlimitedShort') }}</span>
            <span v-if="actionsEnabled" class="i-ph-caret-right" aria-hidden="true"></span>
          </component>
        </div>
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
import { breakableUrl } from '../utils/breakableUrl.js'
import AgentMetricTile from './AgentMetricTile.vue'
import AgentPlatformMark from './agent/AgentPlatformMark.vue'
import AgentRowActions from './agent/AgentRowActions.vue'
import AgentNetworkTrend from './agent/AgentNetworkTrend.vue'
import CopyField from './base/CopyField.vue'
import AgentStatusBadge from './AgentStatusBadge.vue'
import StatusMark from './base/StatusMark.vue'
import { agentLastSeen, agentSyncLabel, agentSyncStatus, canDeleteAgent, getAgentStatus, getAgentEndpointDisplay, serviceImpactCount, syncFailureReason } from '../utils/agentHelpers.js'
import { nodeStatusTone } from '../utils/statusSemantics.js'
import { barTone, bytesPair, cpuUsage, rate } from '../utils/agentMetrics.js'
import { agentPlatform, agentTrafficInfo, agentVersionLabel } from './agent/agentPresentation.js'
import {
  getAgentPortServiceCount,
  entryServiceCount,
  getAgentWebServiceCount,
  isAgentNeedsUpgrade,
} from './agent/agentUpgrade.js'
import { useI18n } from '../i18n/index.js'

const props = defineProps({
  agent: { type: Object, required: true },
  trafficSummary: { type: Object, default: null },
  showTraffic: { type: Boolean, default: true },
  live: Boolean,
  showActions: Boolean,
  showId: Boolean,
  selectable: { type: Boolean, default: false },
  selected: { type: Boolean, default: false }
})

defineEmits(['details', 'open-tab', 'rename', 'delete', 'upgrade'])
const actionsEnabled = computed(() => props.showActions && !props.selectable)

const { t, locale } = useI18n()

const needsUpgrade = computed(() => isAgentNeedsUpgrade(props.agent))
const displayName = computed(() => props.agent.name || props.agent.id || t('agents.page.unnamed'))
const endpoint = computed(() => getAgentEndpointDisplay(props.agent))
const nameTitle = computed(() => {
  const address = endpoint.value.full
  return address === '—' ? displayName.value : `${displayName.value} · ${address}`
})

const versionLabel = computed(() => agentVersionLabel(props.agent, t))
const platformLabel = computed(() => agentPlatform(props.agent))

const buildLabel = computed(() => [versionLabel.value, platformLabel.value].filter(Boolean).join(' · '))
const metaTitle = computed(() => [buildLabel.value, endpoint.value.full === '—' ? '' : endpoint.value.full].filter(Boolean).join(' · '))

const metrics = computed(() => props.agent.monitor?.metrics || props.agent.metrics || {})
const network = computed(() => metrics.value.network || null)
const status = computed(() => getAgentStatus(props.agent))
const isOffline = computed(() => status.value === 'offline')
const syncReason = computed(() => (agentSyncStatus(props.agent) === 'failed' ? syncFailureReason(props.agent) : ''))

function hasValue(value) {
  return value !== null && value !== undefined && value !== ''
}

const hasNetworkRates = computed(() => {
  const net = network.value
  return Boolean(net && net.rate_available !== false && (hasValue(net.rx_bytes_per_second) || hasValue(net.tx_bytes_per_second)))
})

// No CPU/memory/disk reading and no network rate means there is nothing to chart.
const metricsEmpty = computed(() => {
  const m = metrics.value
  const keys = [
    'cpu_usage_percent', 'cpu_used_cores',
    'memory_usage_percent', 'memory_used_bytes',
    'disk_usage_percent', 'disk_used_bytes'
  ]
  if (keys.some((key) => hasValue(m[key]))) return false
  return !hasNetworkRates.value
})

const showOfflinePanel = computed(() => isOffline.value || metricsEmpty.value)
const seen = computed(() => agentLastSeen(props.agent, t, locale.value))
const lastSeenText = computed(() => seen.value.absolute
  ? t('agents.card.lastOnline', { time: seen.value.relative })
  : t('agents.impact.unknownTime'))
const relatedCount = computed(() => serviceImpactCount(props.agent))
const entryCount = computed(() => entryServiceCount(props.agent))
const hasServicesData = computed(() => relatedCount.value !== null || entryCount.value !== null || props.showActions)
const servicesDetail = computed(() => entryCount.value === null
  ? t('agents.impact.unknownCount')
  : t('agents.card.servicesSummary', {
      web: getAgentWebServiceCount(props.agent),
      port: getAgentPortServiceCount(props.agent)
    }))

const trafficInfo = computed(() => props.showTraffic ? agentTrafficInfo(props.trafficSummary) : null)

const showFooter = computed(() => Boolean(
  showOfflinePanel.value
  || syncReason.value
  || hasNetworkRates.value
  || hasServicesData.value
  || trafficInfo.value
))
</script>

<style scoped>
.agent-monitor-card__activity {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-1) var(--space-3);
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
  font-variant-numeric: tabular-nums;
}
.agent-monitor-card__activity time { margin-inline-start: auto; }
.agent-monitor-card {
  position: relative;
  container-type: inline-size;
  display: flex;
  flex-direction: column;
  min-width: 0;
  gap: var(--space-3);
  padding: var(--space-4);
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-card);
  color: var(--color-text-secondary);
  font-variant-numeric: tabular-nums;
  transition: border-color var(--duration-fast) var(--ease-default);
}

@supports (grid-template-rows: subgrid) {
  .agent-monitor-card {
    display: grid;
    grid-row: span 3;
    grid-template-columns: minmax(0, 1fr);
    grid-template-rows: subgrid;
    align-items: start;
  }
}

.agent-monitor-card--danger {
  border-color: color-mix(in srgb, var(--color-danger-border) 85%, var(--color-border-default));
}
.agent-monitor-card--warning {
  border-color: color-mix(in srgb, var(--color-warning-border) 85%, var(--color-border-default));
}

.agent-monitor-card:has(:focus-visible),
.agent-monitor-card.is-selected {
  border-color: var(--color-primary);
  box-shadow: var(--shadow-focus);
}

@media (hover: hover) {
  .agent-monitor-card:has(.agent-monitor-card__open:hover) {
    border-color: var(--color-border-default);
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
  display: grid;
  grid-template-columns: auto minmax(0, 1fr) auto auto;
  align-items: center;
  gap: 2px var(--space-2);
  min-width: 0;
}

.agent-monitor-card__header > .agent-platform {
  grid-row: 1 / span 2;
  align-self: start;
  width: 2.375rem;
  height: 2.375rem;
  font-size: 1.375rem;
  margin-top: 1px;
}
.agent-monitor-card__header:has(.agent-monitor-card__selection) { grid-template-columns: minmax(0, 1fr) auto; }
.agent-monitor-card__actions { z-index: 2; margin: -6px -5px -6px 0; }
.agent-monitor-card__identity { min-width: 0; }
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
  min-width: 0;
  overflow-wrap: break-word;
  word-break: normal;
  color: var(--color-text-primary);
  font-size: var(--text-base);
  font-weight: var(--font-semibold);
  letter-spacing: -0.015em;
  line-height: 1.3;
}

.agent-monitor-card__local {
  display: inline-flex;
  align-items: center;
  height: 1.125rem;
  padding: 0 0.375rem;
  border-radius: var(--radius-xs);
  border: 0;
  background: var(--color-bg-sunken);
  color: var(--color-text-secondary);
  font-family: var(--font-mono);
  font-size: 0.6875rem;
  font-weight: var(--font-medium);
  white-space: nowrap;
  flex-shrink: 0;
}

.agent-monitor-card__id {
  max-width: 100%;
  overflow-wrap: anywhere;
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
}
.agent-monitor-card__meta {
  display: contents;
  min-width: 0;
  color: var(--color-text-tertiary);
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  line-height: 1.35;
  overflow-wrap: break-word;
  word-break: normal;
}

.agent-monitor-card__build {
  grid-column: 2 / -1;
  grid-row: 2;
  min-width: 0;
}

.agent-monitor-card__header:has(.agent-monitor-card__selection) .agent-monitor-card__build { grid-column: 1 / -1; }

.agent-monitor-card__address {
  grid-column: 1 / -1;
  min-height: var(--control-height-icon-sm);
  display: flex;
  align-items: center;
  gap: var(--space-1);
  min-width: 0;
  color: var(--color-text-secondary);
}

.agent-monitor-card__endpoint {
  min-width: 0;
  overflow-wrap: break-word;
  word-break: normal;
}

.agent-monitor-card__address :deep(.copy-field__button),
.agent-monitor-card__address :deep(.copy-field__manual) { z-index: 2; position: relative; }

.agent-monitor-card__upgrade {
  display: flex;
  text-align: left;
  font: inherit;
  align-items: center;
  gap: var(--space-1-5);
  margin: calc(-1 * var(--space-0-5)) 0 0;
  padding: var(--space-1) var(--space-2);
  border: 1px solid var(--color-warning-border);
  border-radius: var(--radius-sm);
  background: var(--color-warning-soft);
  color: var(--color-warning-text);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
}

button.agent-monitor-card__upgrade {
  cursor: pointer;
  position: relative;
  z-index: 2;
}
button.agent-monitor-card__upgrade:hover { border-color: var(--color-warning); }
button.agent-monitor-card__upgrade .i-ph-caret-right { margin-left: auto; flex-shrink: 0; }
.agent-monitor-card__upgrade-icon {
  width: 0.875rem;
  height: 0.875rem;
  flex-shrink: 0;
}

.agent-monitor-card__metrics {
  display: grid;
  width: 100%;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-2);
  min-width: 0;
}

.agent-monitor-card__reason {
  margin: 0;
  overflow: hidden;
  color: var(--color-warning-text);
  font-size: var(--text-xs);
  line-height: 1.4;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.agent-monitor-card__footer {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  width: 100%;
  gap: var(--space-1-5);
  margin-top: auto;
  padding-top: var(--space-2-5);
  border-top: 1px solid var(--color-border-subtle);
  min-width: 0;
}

.agent-monitor-card__footer-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-1) var(--space-2-5);
  min-width: 0;
  font-size: var(--text-xs);
}

.agent-monitor-card__offline {
  display: inline-flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1);
  min-width: 0;
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  line-height: 1.3;
}

.agent-monitor-card__offline--danger {
  color: var(--color-danger-text);
  font-weight: var(--font-medium);
}

.agent-monitor-card__network {
  display: flex;
  width: 100%;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-3);
  min-height: 1.375rem;
  min-width: 0;
}

.agent-monitor-card__summary {
  display: inline-flex;
  flex-wrap: wrap;
  align-items: baseline;
  gap: var(--space-1-5);
  justify-content: space-between;
  width: 100%;
  min-width: 0;
  font-family: var(--font-mono);
  font-variant-numeric: tabular-nums;
}

.agent-monitor-card__footer-sep {
  color: var(--color-text-muted);
  opacity: 0.65;
  flex-shrink: 0;
}

.agent-monitor-card__services {
  display: inline-flex;
  align-items: baseline;
  gap: 0.25rem;
  min-width: 0;
  color: var(--color-text-secondary);
  white-space: nowrap;
}

.agent-monitor-card__summary button {
  z-index: 2;
  padding: var(--space-1) 0;
  border: none;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--color-text-secondary);
  font: inherit;
  cursor: pointer;
}
.agent-monitor-card__summary button:hover { text-decoration: underline; text-underline-offset: 3px; }
.agent-monitor-card__summary button:focus-visible { outline: 2px solid var(--color-focus-ring); outline-offset: 2px; }
.agent-monitor-card__summary button > [aria-hidden] { align-self: center; color: var(--color-text-muted); }
.agent-monitor-card__services-num {
  color: var(--color-text-primary);
  font-weight: var(--font-semibold);
}

.agent-monitor-card__services-unit {
  color: var(--color-text-muted);
  font-family: var(--font-sans);
}

.agent-monitor-card__traffic {
  display: inline-flex;
  align-items: baseline;
  gap: var(--space-1);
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
  --status-mark-size: 0.5rem;
  display: inline-flex;
  align-items: center;
  gap: 0.1875rem;
  white-space: nowrap;
  padding: 0 0.375rem;
  border-radius: var(--radius-full);
  border: 0;
  background: var(--color-danger-soft);
  color: var(--color-danger-text);
  font-family: var(--font-sans);
  font-size: 0.6875rem;
  font-weight: var(--font-medium);
}

.agent-monitor-card__quota-track {
  height: 3px;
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
  background: var(--color-meter);
}

.agent-monitor-card__quota-fill--warning {
  background: var(--color-meter-warning);
}

.agent-monitor-card__quota-fill--danger {
  background: var(--color-meter-danger);
}

@media (max-width: 640px), (pointer: coarse) {
  .agent-monitor-card__address, .agent-monitor-card__summary button,
  button.agent-monitor-card__upgrade { min-height: 2.25rem; align-items: center; }
}

</style>
