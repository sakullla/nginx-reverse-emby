<template>
  <div v-if="visible" class="dashboard-traffic">
    <SkeletonList
      v-if="aggregateQuery.isLoading.value"
      variant="cards"
      :count="2"
      :label="t('overview.traffic.loading')"
    />

    <ErrorState
      v-else-if="showTrafficError"
      compact
      class="dt-cell dashboard-traffic__error"
      data-testid="traffic-error"
      :title="t('overview.traffic.errorTitle')"
      :message="trafficErrorMessage"
      :retrying="retryingTraffic"
      @retry="retryTraffic"
    />

    <template v-else>
      <!-- Trend hero (with embedded KPI strip) + Top Traffic card -->
      <div class="dashboard-traffic__row dashboard-traffic__row--main">
        <section class="dt-cell dt-cell--hero">
          <div class="dt-cell__header">
            <h2 class="dt-cell__title">{{ t('overview.traffic.trendTitle') }}</h2>
            <div class="dt-cell__tools">
              <div class="dashboard-traffic__controls">
                <div class="dashboard-traffic__view" role="group" :aria-label="t('overview.traffic.viewAria')">
                  <button
                    v-for="option in viewOptions"
                    :key="option.value"
                    type="button"
                    class="dashboard-traffic__view-btn"
                    :class="{ 'dashboard-traffic__view-btn--active': activeTrafficView === option.value }"
                    :aria-pressed="activeTrafficView === option.value"
                    :data-view="option.value"
                    data-testid="trend-view-btn"
                    @click="trafficView = option.value"
                  >
                    {{ option.label }}
                  </button>
                </div>
                <span class="dashboard-traffic__controls-divider" aria-hidden="true"></span>
                <div class="dashboard-traffic__granularity" role="group" :aria-label="t('overview.traffic.granularityAria')">
                  <button
                    v-for="option in granularityOptions"
                    :key="option.value"
                    type="button"
                    class="dashboard-traffic__granularity-btn"
                    :class="{ 'dashboard-traffic__granularity-btn--active': granularity === option.value }"
                    :aria-pressed="granularity === option.value"
                    :data-granularity="option.value"
                    @click="granularity = option.value"
                  >
                    {{ option.label }}
                  </button>
                </div>
              </div>
              <AgentPicker
                :agents="selectableAgents"
                v-model:model-id="selectedAgentId"
                :show-all-option="true"
                :all-label="t('overview.traffic.allNodes')"
                class="dashboard-traffic__agent-picker"
              />
            </div>
          </div>

          <!-- KPI strip -->
          <div class="dt-kpi-row" data-testid="health-kpi-grid">
            <div class="dt-kpi dt-kpi--status">
              <span class="dt-kpi__badge dt-kpi__badge--success" data-testid="health-badge">
                {{ t('overview.traffic.healthBadge') }}
              </span>
              <span class="dt-kpi__meta">{{ t('overview.traffic.nodesCount', { count: overviewAgents.length }) }}</span>
            </div>
            <div class="dt-kpi">
              <span class="dt-kpi__label">{{ t('overview.traffic.used') }}</span>
              <span class="dt-kpi__value" data-testid="kpi-used">{{ formatBytes(selectedSummary?.used_bytes || 0) }}</span>
              <span class="dt-kpi__sub" data-testid="kpi-used-sub">{{ usedSubLabel }}</span>
            </div>
            <div class="dt-kpi">
              <span class="dt-kpi__label">{{ t('overview.traffic.remaining') }}</span>
              <span class="dt-kpi__value" data-testid="kpi-remaining">{{ remainingLabel }}</span>
              <span class="dt-kpi__sub" data-testid="kpi-remaining-sub">{{ remainingSubLabel }}</span>
            </div>
            <div class="dt-kpi">
              <span class="dt-kpi__label">{{ t('overview.traffic.usage') }}</span>
              <span class="dt-kpi__value" data-testid="kpi-usage">{{ usageLabel }}</span>
              <span class="dt-kpi__sub" data-testid="kpi-usage-sub">{{ usageSubLabel }}</span>
            </div>
          </div>

          <div class="dt-cell__body">
            <TrafficTrendChart
              defer-until-visible
              :points="chartPoints"
              :series-points="chartSeriesPoints"
              :granularity="granularity"
              :quota-bytes="isServicesView ? null : (selectedSummary?.quota_bytes ?? null)"
              :empty-title="t('overview.traffic.emptyTrendTitle')"
              :empty-description="t('overview.traffic.emptyTrendDesc')"
            />
          </div>
        </section>

        <section class="dt-cell dt-cell--top">
          <div class="dt-cell__header">
            <h2 class="dt-cell__title">{{ t('overview.traffic.topTitle') }}</h2>
            <span class="dt-top-mode" data-testid="top-mode-label">{{ topModeLabel }}</span>
          </div>

          <template v-if="isServicesView">
            <button
              v-for="(item, i) in topServices"
              :key="topServiceKey(item)"
              type="button"
              class="dt-top-rule"
              data-testid="top-service-item"
              @click="navigateToTopService(item)"
            >
              <span class="dt-top-rule__info">
                <span class="dt-top-rule__name">{{ item.label }}</span>
                <span class="dt-top-rule__value">{{ formatBytes(item.accounted_bytes) }}</span>
              </span>
              <span class="dt-top-rule__bar">
                <span class="dt-top-rule__fill" :style="{ width: topServicePercent(item) + '%', background: DISTRIBUTION_COLORS[i % DISTRIBUTION_COLORS.length] }" />
              </span>
            </button>
            <EmptyState
              v-if="!topServices.length"
              compact
              class="dt-cell__empty"
              data-testid="top-empty"
              :title="t('overview.traffic.emptyServicesTitle')"
              :description="t('overview.traffic.emptyServicesDesc')"
            >
              <template #icon><TopEmptyIcon /></template>
            </EmptyState>
          </template>

          <template v-else>
            <button
              v-for="(node, i) in topNodes"
              :key="'top-node-' + node.agent_id"
              type="button"
              class="dt-top-item"
              @click="navigateToAgent(node)"
            >
              <span class="dt-top-item__rank" :style="rankStyle(i)">{{ i + 1 }}</span>
              <span class="dt-top-item__name">{{ node.name || node.agent_id }}</span>
              <span class="dt-top-item__value">{{ formatBytes(node.used_bytes) }}</span>
            </button>
            <EmptyState
              v-if="!topNodes.length"
              compact
              class="dt-cell__empty"
              data-testid="top-empty"
              :title="t('overview.traffic.emptyNodesTitle')"
              :description="t('overview.traffic.emptyNodesDesc')"
            >
              <template #icon><TopEmptyIcon /></template>
            </EmptyState>
          </template>
        </section>
      </div>
    </template>
  </div>
</template>

<script setup>
import { ref, computed, h } from 'vue'
import { useRouter } from 'vue-router'
import { useSystemInfo } from '../../hooks/useSystemInfo'
import { useTrafficAggregate } from '../../hooks/useTrafficAggregate.js'
import { usePreference } from '../../hooks/usePreference.js'
import { getPreferenceDefinition, normalizeTrafficView } from '../../preferences/definitions.js'
import TrafficTrendChart from './TrafficTrendChart.vue'
import AgentPicker from '../../components/AgentPicker.vue'
import EmptyState from '../base/EmptyState.vue'
import ErrorState from '../base/ErrorState.vue'
import SkeletonList from '../base/SkeletonList.vue'
import { formatBytes, usagePercent } from '../../utils/trafficStats.js'
import { useI18n } from '../../i18n/index.js'

const router = useRouter()
const { t } = useI18n()

const TopEmptyIcon = () => h('svg', {
  width: 20,
  height: 20,
  viewBox: '0 0 24 24',
  fill: 'none',
  stroke: 'currentColor',
  'stroke-width': 1.8,
  'stroke-linecap': 'round',
  'aria-hidden': 'true'
}, [
  h('path', { d: 'M4 20V10M10 20V4M16 20v-7M22 20H2' })
])

const { data: systemInfo } = useSystemInfo()

const trafficStatsEnabled = computed(() => !!systemInfo.value && systemInfo.value.traffic_stats_enabled !== false)
const visible = trafficStatsEnabled

const selectedAgentId = ref('')
const granularity = ref('day')
const granularityOptions = computed(() => [
  { value: 'hour', label: t('overview.traffic.granularityHour') },
  { value: 'day', label: t('overview.traffic.granularityDay') },
  { value: 'month', label: t('overview.traffic.granularityMonth') }
])

const viewDef = getPreferenceDefinition('dashboard.trafficView')
const trafficView = usePreference('dashboard.trafficView', viewDef?.defaultValue || 'nodes')
if (trafficView.value === 'business' || trafficView.value === 'services') trafficView.value = 'rules'

const viewOptions = computed(() => [
  { value: 'nodes', label: t('overview.traffic.byNode') },
  { value: 'rules', label: t('overview.traffic.byService') }
])

const activeTrafficView = computed(() => normalizeTrafficView(trafficView.value, 'nodes'))
const isServicesView = computed(() => activeTrafficView.value === 'rules')
const topModeLabel = computed(() => (isServicesView.value ? t('overview.traffic.modeService') : t('overview.traffic.modeNode')))

const allAgentsQuery = useTrafficAggregate('', trafficStatsEnabled, granularity)
const aggregateQuery = useTrafficAggregate(selectedAgentId, trafficStatsEnabled, granularity)
const showTrafficError = computed(() => Boolean(aggregateQuery.isError?.value))
const trafficErrorMessage = computed(() => aggregateQuery.error?.value?.message || t('overview.traffic.errorFallback'))
const retryingTraffic = computed(() => Boolean(aggregateQuery.isFetching?.value))

function retryTraffic() {
  if (allAgentsQuery.isError?.value) {
    allAgentsQuery.refetch?.()
  }
  return aggregateQuery.refetch?.()
}

const MOCK_AGENTS = [
  { agent_id: 'mock-1', name: 'Node-A', used_bytes: 1073741824, quota_bytes: 2147483648, remaining_bytes: 1073741824, direction: 'both', cycle_start: '2026-05-01', cycle_end: '2026-06-01', blocked: false },
  { agent_id: 'mock-2', name: 'Node-B', used_bytes: 536870912, quota_bytes: 1073741824, remaining_bytes: 536870912, direction: 'both', cycle_start: '2026-05-01', cycle_end: '2026-06-01', blocked: false },
  { agent_id: 'mock-3', name: 'Node-C', used_bytes: 3221225472, quota_bytes: 3221225472, remaining_bytes: 0, direction: 'both', cycle_start: '2026-05-01', cycle_end: '2026-06-01', blocked: true }
]

const MOCK_TREND = Array.from({ length: 30 }, (_, i) => {
  const day = String(i + 1).padStart(2, '0')
  return {
    bucket_start: `2026-05-${day}T00:00:00Z`,
    rx_bytes: Math.round(Math.random() * 80000000 + 20000000),
    tx_bytes: Math.round(Math.random() * 60000000 + 10000000),
    accounted_bytes: Math.round(Math.random() * 100000000 + 50000000)
  }
})

const overviewAgents = computed(() => {
  const agents = aggregateQuery.data.value?.agents ?? []
  if (agents.length) return agents
  if (!import.meta.env.DEV) return []
  return MOCK_AGENTS
})

const selectableAgents = computed(() => {
  const agents = allAgentsQuery.data.value?.agents
  return agents?.length ? agents : overviewAgents.value
})

function categoryLabel(category) {
  switch (category) {
    case 'service':
      return t('overview.traffic.categoryService')
    case 'relay_listener':
      return t('overview.traffic.categoryRelay')
    case 'http_rule':
      return 'HTTP'
    case 'l4_rule':
      return 'L4'
    default:
      return category || t('overview.traffic.categoryFallback')
  }
}

const trendPoints = computed(() => {
  const pts = aggregateQuery.data.value?.trend
  if (pts?.length) return normalizePoints(pts)
  if (import.meta.env.DEV) return normalizePoints(MOCK_TREND)
  return []
})

function hasCategoryData(points) {
  return (points || []).some((point) => {
    const accounted = Number(point?.accounted_bytes) || 0
    const rx = Number(point?.rx_bytes) || 0
    const tx = Number(point?.tx_bytes) || 0
    return accounted > 0 || rx > 0 || tx > 0
  })
}

const categorySeriesPoints = computed(() => {
  const raw = aggregateQuery.data.value?.category_trend
  if (Array.isArray(raw) && raw.length) {
    return raw.map((entry) => ({
      name: categoryLabel(entry.category),
      category: entry.category,
      points: normalizePoints(entry.points)
    })).filter((entry) => hasCategoryData(entry.points))
  }
  if (import.meta.env.DEV && trendPoints.value.length) {
    return [
      { name: categoryLabel('service'), category: 'service', points: scalePoints(trendPoints.value, 0.85) },
      { name: categoryLabel('relay_listener'), category: 'relay_listener', points: scalePoints(trendPoints.value, 0.15) }
    ].filter((entry) => hasCategoryData(entry.points))
  }
  return []
})

const chartPoints = computed(() => (isServicesView.value ? [] : trendPoints.value))
const chartSeriesPoints = computed(() => (isServicesView.value ? categorySeriesPoints.value : null))

const selectedSummary = computed(() => {
  const agents = overviewAgents.value
  if (selectedAgentId.value) {
    return agents.find((a) => a.agent_id === selectedAgentId.value) ?? null
  }
  if (!agents.length) return null
  return {
    used_bytes: agents.reduce((s, a) => s + (a.used_bytes || 0), 0),
    quota_bytes: agents.every((a) => a.quota_bytes == null) ? null : agents.reduce((s, a) => s + (a.quota_bytes || 0), 0),
    remaining_bytes: agents.every((a) => a.remaining_bytes == null) ? null : agents.reduce((s, a) => s + (a.remaining_bytes || 0), 0)
  }
})

const aggregateNodes = computed(() => aggregateQuery.data.value?.top_nodes ?? [])

const topNodes = computed(() => {
  const nodes = aggregateNodes.value
  if (nodes.length) return nodes.slice(0, 5)
  if (!import.meta.env.DEV) return []
  const agents = [...overviewAgents.value]
  agents.sort((a, b) => {
    const pa = a.quota_bytes ? a.used_bytes / a.quota_bytes : a.used_bytes
    const pb = b.quota_bytes ? b.used_bytes / b.quota_bytes : b.used_bytes
    return pb - pa
  })
  return agents.slice(0, 5)
})

const topServices = computed(() => (aggregateQuery.data.value?.top_rules ?? []).slice(0, 5))

function navigateToAgent(agent) {
  if (agent?.agent_id) {
    router.push({
      name: 'agent-detail',
      params: { id: agent.agent_id }
    })
  }
}

function navigateToTopService(item) {
  const scopeType = String(item?.scope_type || '').trim()
  const scopeId = String(item?.scope_id ?? '').trim()
  if ((scopeType === 'service' || scopeType === 'http_rule' || scopeType === 'l4_rule') && scopeId) {
    router.push(`/services/${encodeURIComponent(scopeId)}`)
    return
  }
  if (scopeType === 'relay_listener' && scopeId) {
    const query = { search: `#id=${scopeId}` }
    if (item?.agent_id) query.agentId = item.agent_id
    router.push({ path: '/relay-listeners', query })
    return
  }
  navigateToAgent(item)
}

// Theme chart tokens (themes.css), so ranks and bars follow light/dark.
const DISTRIBUTION_COLORS = [
  'var(--color-chart-1)',
  'var(--color-chart-2)',
  'var(--color-chart-3)',
  'var(--color-chart-4)',
  'var(--color-chart-5)',
  'var(--color-chart-6)',
  'var(--color-chart-7)'
]

function rankStyle(index) {
  return { background: DISTRIBUTION_COLORS[index % DISTRIBUTION_COLORS.length] }
}

function topServicePercent(item) {
  const items = topServices.value
  if (!items.length) return 0
  const max = items[0].accounted_bytes || 1
  return Math.round((item.accounted_bytes / max) * 100)
}

function topServiceKey(item) {
  return item.key || [item.agent_id, item.scope_type, item.scope_id].filter(Boolean).join(':')
}

const remainingLabel = computed(() => {
  if (selectedSummary.value?.remaining_bytes == null) return t('overview.traffic.unlimited')
  return formatBytes(selectedSummary.value.remaining_bytes)
})

const remainingSubLabel = computed(() => {
  if (selectedSummary.value?.remaining_bytes == null) return t('overview.traffic.noQuota')
  return t('overview.traffic.availableQuota')
})

const usedSubLabel = computed(() => {
  const quota = selectedSummary.value?.quota_bytes
  if (quota == null) return '—'
  const pct = usagePercent(selectedSummary.value?.used_bytes || 0, quota)
  return t('overview.traffic.ofQuota', { pct: pct ?? '—' })
})

const usageLabel = computed(() => {
  const quota = selectedSummary.value?.quota_bytes
  if (quota == null) return '—'
  const pct = usagePercent(selectedSummary.value?.used_bytes || 0, quota)
  return pct == null ? '—' : `${pct}%`
})

const usageSubLabel = computed(() => {
  if (selectedSummary.value?.quota_bytes == null) return t('overview.traffic.noQuota')
  return t('overview.traffic.usedOverQuota')
})

function normalizePoints(raw) {
  return (raw || []).map((p) => ({
    bucket_start: p.bucket_start,
    bucket_local_start: p.bucket_local_start,
    rx_bytes: Number(p.rx_bytes) || 0,
    tx_bytes: Number(p.tx_bytes) || 0,
    accounted_bytes: Number(p.accounted_bytes) || 0
  }))
}

function scalePoints(points, factor) {
  return (points || []).map((p) => ({
    ...p,
    rx_bytes: Math.round((Number(p.rx_bytes) || 0) * factor),
    tx_bytes: Math.round((Number(p.tx_bytes) || 0) * factor),
    accounted_bytes: Math.round((Number(p.accounted_bytes) || 0) * factor)
  }))
}
</script>

<style scoped>
.dashboard-traffic {
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
  margin-bottom: var(--space-4);
}

.dashboard-traffic__row {
  display: grid;
  gap: var(--space-4);
  align-items: start;
}

.dashboard-traffic__row--main {
  grid-template-columns: minmax(0, 2.2fr) minmax(0, 1fr);
}

.dt-cell {
  /* Single-level soft surface (no visible border), like SectionCard. */
  background: var(--color-bg-surface);
  border-radius: var(--radius-card);
  box-shadow: var(--shadow-surface);
  padding: var(--space-5);
  min-width: 0;
}

.dt-cell--hero {
  display: flex;
  flex-direction: column;
}

.dt-cell__header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: var(--space-3);
  margin-bottom: var(--space-3);
}

.dt-cell__title {
  font-size: var(--text-lg);
  letter-spacing: -0.01em;
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
  margin: 0;
}

.dt-cell__tools {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  flex-wrap: wrap;
}

.dt-cell__body {
  flex: 1;
  min-height: 0;
}

.dt-cell--hero .dt-cell__body :deep(.traffic-trend-chart) {
  height: clamp(14rem, 22vw, 20rem);
}

.dt-cell--top {
  display: flex;
  flex-direction: column;
}

.dt-cell__empty {
  padding: var(--space-6) var(--space-2);
  animation: none;
}
.dt-cell__empty :deep(.empty-state-icon) {
  width: 40px;
  height: 40px;
  margin-bottom: var(--space-2);
  border-radius: var(--radius-lg);
}
.dt-cell__empty :deep(.empty-state-icon svg) {
  width: 20px;
  height: 20px;
}
.dt-cell__empty :deep(.empty-state-title) {
  margin-bottom: var(--space-1);
  font-size: var(--text-sm);
}
.dt-cell__empty :deep(.empty-state-description) {
  margin-bottom: 0;
  font-size: var(--text-xs);
}

.dt-kpi-row {
  display: grid;
  grid-template-columns: auto repeat(3, minmax(0, 1fr));
  gap: var(--space-3);
  align-items: stretch;
  padding: var(--space-3);
  margin-bottom: var(--space-3);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  transition: background-color 0.15s ease;
}

.dt-kpi {
  min-width: 0;
  padding: 0 var(--space-3);
  border-left: 1px solid var(--color-border-subtle);
}

.dt-kpi--status {
  display: flex;
  flex-direction: column;
  justify-content: center;
  gap: 0.35rem;
  border-left: none;
  padding-left: 0;
}

.dt-kpi__badge {
  display: inline-flex;
  align-items: center;
  padding: 0.2rem 0.55rem;
  border-radius: var(--radius-full);
  font-size: 0.75rem;
  font-weight: var(--font-semibold);
  line-height: 1.25;
  width: fit-content;
}

.dt-kpi__badge--success {
  background: var(--color-success-50);
  color: var(--color-success-text, var(--color-success));
}

.dt-kpi__meta {
  font-size: 0.75rem;
  color: var(--color-text-tertiary);
}

.dt-kpi__label {
  display: block;
  color: var(--color-text-tertiary);
  font-size: 0.75rem;
  font-weight: var(--font-medium);
  margin-bottom: 0.2rem;
}

.dt-kpi__value {
  display: block;
  color: var(--color-text-primary);
  font-size: var(--text-xl);
  font-weight: var(--font-semibold);
  font-variant-numeric: tabular-nums;
  line-height: 1.25;
  animation: dt-kpi-pop 0.45s var(--ease-default, ease) both;
}

.dt-kpi__sub {
  display: block;
  font-size: 0.6875rem;
  color: var(--color-text-muted);
  margin-top: 0.2rem;
}

@keyframes dt-kpi-pop {
  from { opacity: 0; transform: translateY(4px); }
  to { opacity: 1; transform: translateY(0); }
}

.dt-top-mode {
  display: inline-flex;
  align-items: center;
  padding: 0.2rem 0.6rem;
  border-radius: var(--radius-pill);
  background: var(--color-bg-subtle);
  color: var(--color-text-tertiary);
  font-size: 0.75rem;
  font-weight: var(--font-semibold);
}

.dt-top-item {
  width: 100%;
  display: flex;
  align-items: center;
  gap: 0.5rem;
  padding: 0.45rem 0;
  font-size: 0.8125rem;
  font-family: inherit;
  text-align: left;
  background: transparent;
  border: 0;
  border-bottom: 1px solid var(--color-border-subtle);
  cursor: pointer;
  transition: background 150ms;
}
.dt-top-item:hover,
.dt-top-item:focus-visible {
  background: var(--color-bg-hover);
  border-radius: var(--radius-sm);
  margin: 0 -0.25rem;
  padding-left: 0.25rem;
  padding-right: 0.25rem;
  width: calc(100% + 0.5rem);
}
.dt-top-item:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}
.dt-top-item:last-of-type { border-bottom: none; }
.dt-top-item__rank {
  width: 18px;
  height: 18px;
  border-radius: 50%;
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 0.65rem;
  font-weight: var(--font-bold);
  color: var(--color-text-inverse);
  flex-shrink: 0;
}
.dt-top-item__name {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--color-text-primary);
}
.dt-top-item__value {
  color: var(--color-text-secondary);
  font-weight: var(--font-semibold);
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}

.dt-top-rule {
  display: block;
  width: 100%;
  padding: 0.45rem 0;
  font-family: inherit;
  text-align: left;
  background: transparent;
  border: 0;
  border-bottom: 1px solid var(--color-border-subtle);
  cursor: pointer;
  transition: background 150ms;
}
.dt-top-rule:hover,
.dt-top-rule:focus-visible {
  background: var(--color-bg-hover);
  border-radius: var(--radius-sm);
  margin: 0 -0.25rem;
  padding-left: 0.25rem;
  padding-right: 0.25rem;
  width: calc(100% + 0.5rem);
}
.dt-top-rule:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}
.dt-top-rule:last-of-type { border-bottom: none; }
.dt-top-rule__info {
  display: flex;
  justify-content: space-between;
  gap: 0.5rem;
  font-size: 0.8125rem;
  margin-bottom: 0.25rem;
}
.dt-top-rule__name {
  color: var(--color-text-primary);
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.dt-top-rule__value {
  color: var(--color-text-secondary);
  font-weight: var(--font-semibold);
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}
.dt-top-rule__bar {
  display: block;
  height: 6px;
  background: var(--color-bg-subtle);
  border-radius: var(--radius-full);
  overflow: hidden;
}
.dt-top-rule__fill {
  display: block;
  height: 100%;
  border-radius: var(--radius-full);
  transition: width 0.45s var(--ease-default, ease);
  animation: dt-bar-enter 0.55s var(--ease-default, ease) both;
}

@keyframes dt-bar-enter {
  from { transform: scaleX(0); transform-origin: left center; opacity: 0.4; }
  to { transform: scaleX(1); transform-origin: left center; opacity: 1; }
}

.dashboard-traffic__controls {
  display: inline-flex;
  align-items: center;
  gap: 2px;
  padding: 3px;
  background: var(--color-bg-subtle);
  border-radius: var(--radius-pill);
}

.dashboard-traffic__controls-divider {
  width: 1px;
  height: 1.1rem;
  background: var(--color-border-default);
  margin: 0 var(--space-0-5);
  flex-shrink: 0;
}

.dashboard-traffic__view,
.dashboard-traffic__granularity {
  display: inline-flex;
  gap: var(--space-0-5);
}

.dashboard-traffic__view-btn,
.dashboard-traffic__granularity-btn {
  min-height: 1.75rem;
  padding: 0 0.65rem;
  border: 0;
  border-radius: var(--radius-pill);
  background: transparent;
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  cursor: pointer;
  font-family: inherit;
  white-space: nowrap;
  transition: color var(--duration-fast) var(--ease-default),
    background-color var(--duration-fast) var(--ease-default);
}

.dashboard-traffic__view-btn--active,
.dashboard-traffic__granularity-btn--active {
  background: var(--color-bg-surface);
  color: var(--color-primary);
  box-shadow: var(--shadow-xs);
}

.dashboard-traffic__view-btn:focus-visible,
.dashboard-traffic__granularity-btn:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

@media (prefers-reduced-motion: reduce) {
  .dt-kpi__value,
  .dt-top-rule__fill {
    animation: none;
  }
}

.dashboard-traffic__agent-picker {
  flex-shrink: 0;
}
.dashboard-traffic__agent-picker :deep(.agent-picker__trigger) {
  min-height: 2rem;
  padding: 0.25rem 0.65rem;
  font-size: 0.75rem;
}

@media (max-width: 1024px) {
  .dashboard-traffic__row--main {
    grid-template-columns: 1fr;
  }
}

@media (max-width: 640px) {
  .dt-cell {
    padding: var(--space-3-5, var(--space-4));
  }

  .dt-kpi-row {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .dt-kpi {
    padding: 0;
    border-left: none;
  }

  .dt-cell__tools {
    width: 100%;
  }

  .dashboard-traffic__controls {
    max-width: 100%;
    overflow-x: auto;
  }
}
</style>
