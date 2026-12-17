<template>
  <section class="cluster-metrics">
    <div class="cluster-metrics__head">
      <h2 class="cluster-metrics__title">{{ t('overview.metrics.title') }}</h2>
      <div v-if="serviceStatusBadges.length" class="cluster-metrics__status-pills" data-testid="metric-service-statuses">
        <RouterLink
          v-for="item in serviceStatusBadges"
          :key="item.key"
          :to="item.to"
          class="cluster-metrics__status-link"
          :data-testid="`metric-status-${item.key}`"
        >
          <StatusPill :status="item.status" :label="item.label" size="sm" />
        </RouterLink>
      </div>
    </div>

    <RouterLink to="/agents" class="cluster-metrics__nodes" data-testid="metric-nodes">
      <svg class="cluster-metrics__ring" data-testid="metric-ring" viewBox="0 0 96 96" width="84" height="84" aria-hidden="true">
        <circle class="cluster-metrics__ring-track" cx="48" cy="48" r="40" />
        <circle
          class="cluster-metrics__ring-value"
          :class="ringToneClass"
          cx="48"
          cy="48"
          r="40"
          :stroke-dasharray="ringCircumference"
          :stroke-dashoffset="ringOffset"
        />
      </svg>
      <span class="cluster-metrics__nodes-text">
        <span class="cluster-metrics__nodes-value">
          <strong>{{ onlineCount }}</strong><span class="cluster-metrics__nodes-total">/ {{ agents.length }}</span>
        </span>
        <span class="cluster-metrics__nodes-label">{{ t('overview.metrics.nodesOnline') }}</span>
        <span v-if="offlineCount > 0" class="cluster-metrics__nodes-sub cluster-metrics__nodes-sub--danger">
          {{ t('overview.metrics.offlineCount', { count: offlineCount }) }}
        </span>
        <span v-else-if="needsUpgradeCount > 0" class="cluster-metrics__nodes-sub cluster-metrics__nodes-sub--warning">
          {{ t('overview.metrics.upgradeCount', { count: needsUpgradeCount }) }}
        </span>
        <span v-else class="cluster-metrics__nodes-sub">{{ t('overview.metrics.allOnline') }}</span>
      </span>
    </RouterLink>

    <div class="cluster-metrics__rows">
      <RouterLink :to="{ path: '/services', query: { kind: 'web' } }" class="cluster-metrics__row" data-testid="metric-web">
        <span class="cluster-metrics__row-head">
          <span class="cluster-metrics__row-label">{{ t('overview.metrics.webServices') }}</span>
          <span class="cluster-metrics__row-value">{{ webTotal }}</span>
        </span>
        <span class="cluster-metrics__bar">
          <span
            v-for="seg in webSegments"
            :key="seg.id"
            class="cluster-metrics__bar-seg"
            :style="{ width: seg.percent + '%', background: seg.color }"
            :title="`${seg.name}: ${seg.count}`"
          />
        </span>
      </RouterLink>

      <RouterLink :to="{ path: '/services', query: { kind: 'port' } }" class="cluster-metrics__row" data-testid="metric-port">
        <span class="cluster-metrics__row-head">
          <span class="cluster-metrics__row-label">{{ t('overview.metrics.portServices') }}</span>
          <span class="cluster-metrics__row-value">{{ portTotal }}</span>
        </span>
        <span class="cluster-metrics__bar">
          <span
            v-for="seg in portSegments"
            :key="seg.id"
            class="cluster-metrics__bar-seg"
            :style="{ width: seg.percent + '%', background: seg.color }"
            :title="`${seg.name}: ${seg.count}`"
          />
        </span>
      </RouterLink>

      <RouterLink
        :to="certsLink"
        class="cluster-metrics__row"
        :class="{ 'cluster-metrics__row--danger': certsExpiring > 0 }"
        data-testid="metric-certs"
      >
        <span class="cluster-metrics__row-head">
          <span class="cluster-metrics__row-label">{{ t('overview.metrics.certs') }}</span>
          <span class="cluster-metrics__row-value">{{ certsTotal }}</span>
        </span>
        <span class="cluster-metrics__row-sub">
          {{ certsExpiring > 0
            ? t('overview.metrics.certsExpiring', { count: certsExpiring })
            : t('overview.metrics.certsHealthy') }}
        </span>
      </RouterLink>
    </div>
  </section>
</template>

<script setup>
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from '../../i18n'
import StatusPill from '../base/StatusPill.vue'
import { AGENT_CONFIG_BLOCKED_NEEDS_UPGRADE } from '../../api/serviceReferences'

const props = defineProps({
  agents: { type: Array, default: () => [] },
  serviceSummary: { type: Object, default: null },
  certsTotal: { type: Number, default: 0 },
  certsExpiring: { type: Number, default: 0 },
  defaultAgentId: { type: String, default: '' }
})

const { t } = useI18n()

const DISTRIBUTION_COLORS = [
  'var(--color-chart-1, #5b57e8)',
  'var(--color-chart-2, #0e9fbb)',
  'var(--color-chart-3, #16a34a)',
  'var(--color-chart-4, #d97706)',
  'var(--color-chart-5, #e11d48)',
  'var(--color-chart-6, #8b5cf6)',
  'var(--color-chart-7, #2563eb)'
]

const onlineCount = computed(() => props.agents.filter((a) => a.status === 'online').length)
const offlineCount = computed(() => props.agents.length - onlineCount.value)
const needsUpgradeCount = computed(() =>
  props.agents.filter((a) => a?.needs_upgrade === true || a?.config_blocked === AGENT_CONFIG_BLOCKED_NEEDS_UPGRADE).length
)

const ringCircumference = 2 * Math.PI * 40
const ringOffset = computed(() => {
  const total = props.agents.length
  if (total === 0) return ringCircumference
  if (onlineCount.value === 0) return 0
  const ratio = onlineCount.value / total
  return ringCircumference * (1 - ratio)
})

const ringToneClass = computed(() => {
  if (!props.agents.length) return 'cluster-metrics__ring-value--muted'
  if (onlineCount.value === 0) return 'cluster-metrics__ring-value--danger'
  return 'cluster-metrics__ring-value--success'
})

function agentKindCount(agent, kind) {
  if (agent?.services_count && typeof agent.services_count === 'object') {
    return Number(agent.services_count[kind]) || 0
  }
  return kind === 'web' ? (Number(agent?.http_rules_count) || 0) : (Number(agent?.l4_rules_count) || 0)
}

function segmentsBy(kind) {
  const contributors = props.agents
    .map((agent, i) => ({
      id: agent.id || String(i),
      name: agent.name || agent.id,
      count: agentKindCount(agent, kind)
    }))
    .filter((item) => item.count > 0)
    .sort((a, b) => b.count - a.count)
  const total = contributors.reduce((sum, item) => sum + item.count, 0)
  if (!total) return []
  const top = contributors.slice(0, 5)
  const restCount = contributors.slice(5).reduce((sum, item) => sum + item.count, 0)
  const segments = top.map((item, i) => ({
    ...item,
    percent: Math.max(2, Math.round((item.count / total) * 100)),
    color: DISTRIBUTION_COLORS[i % DISTRIBUTION_COLORS.length]
  }))
  if (restCount > 0) {
    segments.push({
      id: '__rest',
      name: t('overview.metrics.otherNodes'),
      count: restCount,
      percent: Math.max(2, Math.round((restCount / total) * 100)),
      color: 'var(--color-border-strong, #cbd5e1)'
    })
  }
  return segments
}

const agentWebSum = computed(() => props.agents.reduce((sum, a) => sum + agentKindCount(a, 'web'), 0))
const agentPortSum = computed(() => props.agents.reduce((sum, a) => sum + agentKindCount(a, 'port'), 0))

const webTotal = computed(() => {
  const fromSummary = props.serviceSummary?.web
  return typeof fromSummary === 'number' ? fromSummary : agentWebSum.value
})

const portTotal = computed(() => {
  const fromSummary = props.serviceSummary?.port
  return typeof fromSummary === 'number' ? fromSummary : agentPortSum.value
})

const webSegments = computed(() => segmentsBy('web'))
const portSegments = computed(() => segmentsBy('port'))

const PENDING_SERVICE_STATUS_KEYS = ['pending', 'deleting']
const ISSUE_SERVICE_STATUS_KEYS = ['failed', 'degraded', 'blocked']

function groupedServiceTarget(byStatus, keys) {
  const nonZero = keys.filter((key) => Number(byStatus?.[key]) > 0)
  return nonZero.length === 1 ? `/services?status=${encodeURIComponent(nonZero[0])}` : '/services'
}

const serviceStatusBadges = computed(() => {
  const byStatus = props.serviceSummary?.by_status
  if (!byStatus || typeof byStatus !== 'object') return []
  const badges = []
  const active = Number(byStatus.active) || 0
  const pending = PENDING_SERVICE_STATUS_KEYS.reduce((sum, key) => sum + (Number(byStatus[key]) || 0), 0)
  const issue = ISSUE_SERVICE_STATUS_KEYS.reduce((sum, key) => sum + (Number(byStatus[key]) || 0), 0)
  if (active > 0) {
    badges.push({ key: 'active', status: 'active', label: t('overview.metrics.statusActive', { count: active }), to: '/services?status=active' })
  }
  if (pending > 0) {
    const nonZeroPending = PENDING_SERVICE_STATUS_KEYS.filter((key) => Number(byStatus[key]) > 0)
    badges.push({
      key: 'pending',
      status: nonZeroPending.length === 1 ? nonZeroPending[0] : 'pending',
      label: t('overview.metrics.statusPending', { count: pending }),
      to: groupedServiceTarget(byStatus, PENDING_SERVICE_STATUS_KEYS)
    })
  }
  if (issue > 0) {
    const nonZeroIssue = ISSUE_SERVICE_STATUS_KEYS.filter((key) => Number(byStatus[key]) > 0)
    badges.push({
      key: 'issue',
      status: Number(byStatus.failed) > 0 ? 'failed' : (nonZeroIssue[0] || 'failed'),
      label: t('overview.metrics.statusIssue', { count: issue }),
      to: groupedServiceTarget(byStatus, ISSUE_SERVICE_STATUS_KEYS)
    })
  }
  return badges
})

const certsLink = computed(() => (props.defaultAgentId ? `/certs?agentId=${props.defaultAgentId}` : '/certs'))
</script>

<style scoped>
.cluster-metrics {
  display: flex;
  flex-direction: column;
  min-width: 0;
}

.cluster-metrics__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: var(--space-2);
  margin-bottom: var(--space-3);
}

.cluster-metrics__title {
  font-size: var(--text-base);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
  margin: 0;
}

.cluster-metrics__status-pills {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-1-5);
}

.cluster-metrics__status-link {
  text-decoration: none;
}

.cluster-metrics__nodes {
  display: flex;
  align-items: center;
  gap: var(--space-4);
  padding: var(--space-2);
  margin: 0 calc(-1 * var(--space-2));
  border-radius: var(--radius-xl);
  text-decoration: none;
  transition: background var(--duration-fast) var(--ease-default);
}

.cluster-metrics__nodes:hover {
  background: var(--color-bg-hover);
}

.cluster-metrics__ring {
  flex-shrink: 0;
  transform: rotate(-90deg);
}

.cluster-metrics__ring-track {
  fill: none;
  stroke: var(--color-border-subtle);
  stroke-width: 9;
}

.cluster-metrics__ring-value {
  fill: none;
  stroke-width: 9;
  stroke-linecap: round;
  transition: stroke-dashoffset 0.65s var(--ease-default, ease);
  animation: cluster-ring-enter 0.7s var(--ease-default, ease) both;
}

@keyframes cluster-ring-enter {
  from { opacity: 0; }
  to { opacity: 1; }
}

.cluster-metrics__ring-value--success { stroke: var(--color-success, #34d399); }
.cluster-metrics__ring-value--danger { stroke: var(--color-danger, #ef4444); }
.cluster-metrics__ring-value--muted { stroke: var(--color-text-muted); }

.cluster-metrics__nodes-text {
  display: flex;
  flex-direction: column;
  gap: 0.1rem;
  min-width: 0;
}

.cluster-metrics__nodes-value {
  font-variant-numeric: tabular-nums;
  color: var(--color-text-primary);
}

.cluster-metrics__nodes-value strong {
  font-size: var(--text-2xl);
  font-weight: var(--font-bold);
}

.cluster-metrics__nodes-total {
  font-size: var(--text-sm);
  color: var(--color-text-tertiary);
  margin-left: 0.25rem;
}

.cluster-metrics__nodes-label {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.cluster-metrics__nodes-sub {
  font-size: var(--text-xs);
  color: var(--color-text-muted);
}

.cluster-metrics__nodes-sub--danger {
  color: var(--color-danger, #ef4444);
  font-weight: var(--font-semibold);
}

.cluster-metrics__nodes-sub--warning {
  color: var(--color-warning, #d97706);
  font-weight: var(--font-semibold);
}

.cluster-metrics__rows {
  display: flex;
  flex-direction: column;
  margin-top: var(--space-2);
}

.cluster-metrics__row {
  display: flex;
  flex-direction: column;
  gap: 0.35rem;
  padding: var(--space-3) var(--space-2);
  margin: 0 calc(-1 * var(--space-2));
  border-radius: var(--radius-md);
  background-image: linear-gradient(var(--color-border-subtle), var(--color-border-subtle));
  background-size: calc(100% - 2 * var(--space-2)) 1px;
  background-position: center top;
  background-repeat: no-repeat;
  text-decoration: none;
  transition: background-color var(--duration-fast) var(--ease-default);
}

.cluster-metrics__row:hover {
  background-color: var(--color-bg-hover);
}

.cluster-metrics__row-head {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: var(--space-2);
}

.cluster-metrics__row-label {
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  color: var(--color-text-tertiary);
}

.cluster-metrics__row-value {
  font-size: var(--text-lg);
  font-weight: var(--font-bold);
  font-variant-numeric: tabular-nums;
  color: var(--color-text-primary);
}

.cluster-metrics__row--danger .cluster-metrics__row-value {
  color: var(--color-danger, #ef4444);
}

.cluster-metrics__bar {
  display: flex;
  gap: var(--space-0-5);
  height: var(--space-1-5);
  border-radius: var(--radius-full);
  overflow: hidden;
  background: var(--color-bg-subtle);
}

.cluster-metrics__bar-seg {
  height: 100%;
  border-radius: var(--radius-full);
  min-width: var(--space-1);
  animation: cluster-bar-enter 0.55s var(--ease-default, ease) both;
  transform-origin: left center;
}

@keyframes cluster-bar-enter {
  from { transform: scaleX(0); opacity: 0.4; }
  to { transform: scaleX(1); opacity: 1; }
}

.cluster-metrics__row-sub {
  font-size: var(--text-xs);
  color: var(--color-text-muted);
}

.cluster-metrics__row--danger .cluster-metrics__row-sub {
  color: var(--color-danger, #ef4444);
  font-weight: var(--font-semibold);
}

@media (max-width: 640px) {
  .cluster-metrics__ring {
    width: var(--space-16);
    height: var(--space-16);
  }

  .cluster-metrics__rows {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: var(--space-3);
    margin-top: var(--space-3);
  }

  .cluster-metrics__row {
    min-width: 0;
    margin: 0;
    padding: var(--space-3) 0;
  }

  .cluster-metrics__row-head {
    flex-direction: column;
    gap: var(--space-1);
  }

  .cluster-metrics__row-sub {
    line-height: 1.5;
  }
}
</style>
