<template>
  <div v-if="visible" class="dashboard-traffic" :class="{ 'dashboard-traffic--stacked': stacked }">
    <SkeletonList
      v-if="aggregateQuery.isLoading.value"
      variant="cards"
      :count="2"
      :label="t('overview.traffic.loading')"
    />

    <template v-else>
      <section class="dt-cell dt-cell--hero">
        <header class="dt-cell__header">
          <h2 class="dt-cell__title">{{ t('overview.traffic.trendTitle') }}</h2>
          <div class="dt-cell__tools">
            <NodePicker
              v-model="selectedAgentId"
              kind="traffic_node"
              clearable
              :placeholder="t('overview.traffic.allNodes')"
              :aria-label="t('overview.traffic.allNodes')"
              class="dashboard-traffic__agent-picker"
            />
            <TrafficTableToggle v-model="showTable" data-testid="trend-table-toggle" />
          </div>
        </header>

        <div class="dashboard-traffic__controls">
          <div class="dashboard-traffic__view" role="group" :aria-label="t('overview.traffic.viewAria')">
            <button
              v-for="option in viewOptions"
              :key="option.value"
              type="button"
              class="dashboard-traffic__view-btn"
              :aria-pressed="activeTrafficView === option.value"
              :data-view="option.value"
              data-testid="trend-view-btn"
              @click="trafficView = option.value"
            >
              {{ option.label }}
            </button>
          </div>
          <div class="dashboard-traffic__granularity" role="group" :aria-label="t('overview.traffic.granularityAria')">
            <button
              v-for="option in granularityOptions"
              :key="option.value"
              type="button"
              class="dashboard-traffic__granularity-btn"
              :aria-pressed="granularity === option.value"
              :data-granularity="option.value"
              @click="granularity = option.value"
            >
              {{ option.label }}
            </button>
          </div>
        </div>

        <ErrorState
          v-if="showTrafficError"
          compact
          class="dashboard-traffic__error"
          data-testid="traffic-error"
          :title="t('overview.traffic.errorTitle')"
          :message="trafficErrorMessage"
          :retrying="retryingTraffic"
          @retry="retryTraffic"
        />

        <template v-if="aggregateQuery.data.value">
          <div v-if="switching" class="dt-cell__loading" role="status">{{ t('overview.traffic.loading') }}</div>
          <div
            v-else
            class="dt-kpi-row tabular-nums"
            data-testid="health-kpi-grid"
            :aria-label="t('overview.traffic.healthBadge')"
          >
            <div class="dt-kpi">
              <span class="dt-kpi__label">{{ t('overview.traffic.used') }}</span>
              <strong class="dt-kpi__value" data-testid="kpi-used">{{ selectedSummary ? formatBytes(selectedSummary.used) : '—' }}</strong>
              <span class="dt-kpi__sub" data-testid="kpi-used-sub">
                <span class="visually-hidden" data-testid="health-badge">{{ t('overview.traffic.healthBadge') }}</span>
                {{ t('overview.traffic.nodesCount', { count: scopedAgents.length }) }}
              </span>
            </div>
            <div class="dt-kpi">
              <span class="dt-kpi__label">{{ t('overview.traffic.remaining') }}</span>
              <strong class="dt-kpi__value" data-testid="kpi-remaining">{{ remainingLabel }}</strong>
              <span class="dt-kpi__sub" data-testid="kpi-remaining-sub">{{ remainingSubLabel }}</span>
            </div>
            <div class="dt-kpi dt-kpi--percent" :title="usageSubLabel">
              <span class="dt-kpi__label">{{ t('overview.traffic.usage') }}</span>
              <strong class="dt-kpi__value" data-testid="kpi-usage">{{ usageLabel }}</strong>
              <div v-if="selectedSummary?.percent != null" class="dt-kpi__quota">
                <span class="dt-kpi__meter" aria-hidden="true">
                  <span
                    v-if="selectedSummary.percent > 0"
                    :class="`dt-kpi__fill--${quotaColorThreshold(selectedSummary.percent)}`"
                    :style="{ width: selectedSummary.percent + '%' }"
                  ></span>
                </span>
                <span v-if="selectedSummary.exceeded" class="dt-kpi__over">{{ t('overview.traffic.over', { count: selectedSummary.exceeded }) }}</span>
              </div>
              <span class="visually-hidden" data-testid="kpi-usage-sub">{{ usageSubLabel }}</span>
            </div>
          </div>

          <div class="dt-cell__body" :aria-busy="switching">
            <TrafficTrendChart
              defer-until-visible
              :as-table="showTable"
              :loading="switching"
              :points="chartPoints"
              :series-points="chartSeriesPoints"
              :granularity="granularity"
              :quota-bytes="isServicesView || selectedSummary?.mixed ? null : (selectedSummary?.quota ?? null)"
              :empty-title="t('overview.traffic.emptyTrendTitle')"
              :empty-description="t('overview.traffic.emptyTrendDesc')"
            />
          </div>
        </template>
      </section>

      <section v-if="aggregateQuery.data.value" class="dt-cell dt-cell--top" :aria-busy="switching">
        <div class="dt-cell__header">
          <h2 class="dt-cell__title">{{ t('overview.traffic.topTitle') }}</h2>
          <span class="dt-top-mode" data-testid="top-mode-label">{{ topModeLabel }}</span>
        </div>
        <SkeletonList v-if="switching" variant="rows" :count="3" :label="t('overview.traffic.loading')" />
        <template v-else-if="isServicesView">
          <button
            v-for="(item, i) in topServices"
            :key="topServiceKey(item)"
            type="button"
            class="dt-top-rule"
            data-testid="top-service-item"
            :title="item.label"
            @click="navigateToTopService(item)"
          >
            <span class="dt-top-item__rank">{{ i + 1 }}</span>
            <span class="dt-top-rule__name">{{ item.label }}</span>
            <span class="dt-top-rule__value">{{ formatBytes(item.accounted_bytes) }}</span>
            <span class="dt-top-rule__bar" aria-hidden="true">
              <span class="dt-top-rule__fill" :style="barStyle(item.accounted_bytes, topServices[0]?.accounted_bytes)" />
            </span>
          </button>
        </template>
        <template v-else>
          <button
            v-for="(node, i) in topNodes"
            :key="node.agent_id"
            type="button"
            class="dt-top-item"
            :title="node.name || node.agent_id"
            @click="navigateToAgent(node)"
          >
            <span class="dt-top-item__rank">{{ i + 1 }}</span>
            <span class="dt-top-item__name">{{ node.name || node.agent_id }}</span>
            <span class="dt-top-item__value">{{ formatBytes(node.used_bytes) }}</span>
            <span class="dt-top-rule__bar" aria-hidden="true">
              <span class="dt-top-rule__fill" :style="barStyle(node.used_bytes, topNodes[0]?.used_bytes)" />
            </span>
          </button>
        </template>
        <EmptyState
          v-if="!switching && !(isServicesView ? topServices.length : topNodes.length)"
          compact
          class="dt-cell__empty"
          data-testid="top-empty"
          :title="t(isServicesView ? 'overview.traffic.emptyServicesTitle' : 'overview.traffic.emptyNodesTitle')"
          :description="t(isServicesView ? 'overview.traffic.emptyServicesDesc' : 'overview.traffic.emptyNodesDesc')"
        >
          <template #icon><span class="i-ph-chart-bar" aria-hidden="true"></span></template>
        </EmptyState>
      </section>
    </template>
  </div>
</template>

<script setup>
import TrafficTableToggle from './TrafficTableToggle.vue'
import { ref, computed } from 'vue'
import { useRouter } from 'vue-router'
import { useSystemInfo } from '../../hooks/useSystemInfo'
import { useTrafficAggregate } from '../../hooks/useTrafficAggregate.js'
import { usePreference } from '../../hooks/usePreference.js'
import { getPreferenceDefinition, normalizeTrafficView } from '../../preferences/definitions.js'
import TrafficTrendChart from './TrafficTrendChart.vue'
import NodePicker from '../pickers/NodePicker.vue'
import EmptyState from '../base/EmptyState.vue'
import ErrorState from '../base/ErrorState.vue'
import SkeletonList from '../base/SkeletonList.vue'
import { formatBytes, formatPercentage, quotaColorThreshold, summarizeTrafficUsage } from '../../utils/trafficStats.js'
import { useI18n } from '../../i18n/index.js'

const router = useRouter()
const { t } = useI18n()

defineProps({ stacked: { type: Boolean, default: false } })
const showTable = ref(false)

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

const aggregateQuery = useTrafficAggregate(selectedAgentId, trafficStatsEnabled, granularity)
const showTrafficError = computed(() => Boolean(aggregateQuery.isError?.value))
const trafficErrorMessage = computed(() => aggregateQuery.error?.value?.message || t('overview.traffic.errorFallback'))
const retryingTraffic = computed(() => Boolean(aggregateQuery.isFetching?.value))

function retryTraffic() {
  return aggregateQuery.refetch?.()
}

defineExpose({ refresh: (options) => aggregateQuery.refetch(options) })

// Keep the filter available while waiting. Never present the previous
// node's numbers or ranking under the name of a newly selected node.
const switching = computed(() => Boolean(aggregateQuery.isPlaceholderData?.value))
const scopedAgents = computed(() => {
  const agents = aggregateQuery.data.value?.agents || []
  return selectedAgentId.value ? agents.filter(a => a.agent_id === selectedAgentId.value) : agents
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

const trendPoints = computed(() => normalizePoints(aggregateQuery.data.value?.trend))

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
  return []
})

const chartPoints = computed(() => (isServicesView.value ? [] : trendPoints.value))
const chartSeriesPoints = computed(() => (isServicesView.value ? categorySeriesPoints.value : null))

const selectedSummary = computed(() => summarizeTrafficUsage(scopedAgents.value))
const topNodes = computed(() => (aggregateQuery.data.value?.top_nodes ?? []).slice(0, 5))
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

function barStyle(value, maximum) {
  const ratio = maximum > 0 ? Math.min(1, Math.max(0, value / maximum)) : 0
  return { width: `${ratio * 100}%`, background: 'var(--color-chart-1)' }
}

function topServiceKey(item) {
  return item.key || [item.agent_id, item.scope_type, item.scope_id].filter(Boolean).join(':')
}

const remainingLabel = computed(() => {
  const summary = selectedSummary.value
  if (!summary) return '—'
  return summary.remaining == null ? t('overview.traffic.unlimited') : formatBytes(summary.remaining)
})

const remainingSubLabel = computed(() => {
  const summary = selectedSummary.value
  if (!summary) return ''
  if (summary.mixed) return t('overview.traffic.limitedNodes', { count: summary.limited })
  if (summary.quota == null) return t('overview.traffic.noQuota')
  return t('overview.traffic.totalQuota', { quota: formatBytes(summary.quota) })
})

const usageLabel = computed(() => formatPercentage(selectedSummary.value?.percent))

const usageSubLabel = computed(() => {
  const summary = selectedSummary.value
  if (!summary) return ''
  if (summary.quota == null) return t('overview.traffic.noQuota')
  return t('overview.traffic.quotaDetails', {
    count: summary.limited,
    used: formatBytes(summary.limitedUsed),
    quota: formatBytes(summary.quota)
  })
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
</script>

<style scoped>
.dashboard-traffic {
  display: grid;
  grid-template-columns: minmax(0, 1.86fr) minmax(20rem, 1fr);
  gap: var(--dashboard-gap, var(--space-4));
  align-items: stretch;
}
.dashboard-traffic--stacked { grid-template-columns: minmax(0, 1fr); }
.dashboard-traffic > :deep(.skeleton-list) { grid-column: 1 / -1; }

.dt-cell {
  --dt-pad: var(--space-5);
  min-width: 0;
  padding: var(--dt-pad);
  border-radius: var(--radius-card);
  background: var(--color-bg-surface);
  box-shadow: var(--shadow-surface);
  container-type: inline-size;
}

.dt-cell--hero {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr) auto;
  grid-auto-rows: auto;
  align-items: center;
  align-content: start;
  gap: var(--space-4) var(--space-3);
}

.dt-cell--hero:only-child { grid-column: 1 / -1; }

.dt-cell__header,
.dt-cell__tools,
.dashboard-traffic__controls {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  min-width: 0;
}

.dt-cell__header { justify-content: space-between; }
.dt-cell--hero .dt-cell__header { display: contents; }

.dt-cell__title {
  margin: 0;
  font-size: var(--text-lg);
  font-weight: var(--font-semibold);
  line-height: 1.35;
  color: var(--color-text-primary);
}
.dt-cell__tools { grid-area: 1 / 3; justify-content: flex-end; }
.dt-cell__tools .dashboard-traffic__agent-picker { width: 9rem; }
.dt-cell__tools :deep(.resource-picker__control) { min-height: var(--control-height-sm); }

.dashboard-traffic__controls { grid-area: 1 / 2; justify-content: flex-end; }

.dashboard-traffic__view,
.dashboard-traffic__granularity {
  display: inline-flex;
  align-items: stretch;
  gap: 2px;
  padding: 3px;
  border-radius: var(--radius-control);
  background: var(--color-bg-subtle);
}

.dashboard-traffic__controls button {
  min-width: 2rem;
  min-height: 1.625rem;
  padding: var(--space-1) var(--space-2-5);
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  cursor: pointer;
  white-space: nowrap;
  transition: color var(--duration-fast), background-color var(--duration-fast);
}

.dashboard-traffic__controls button:hover { color: var(--color-primary); }
.dashboard-traffic__controls [aria-pressed=true] {
  color: var(--color-primary);
  background: var(--color-bg-surface-raised);
  box-shadow: var(--shadow-sm);
}

.dt-kpi-row,
.dt-cell__body,
.dt-cell__loading,
.dashboard-traffic__error {
  grid-column: 1 / -1;
  min-width: 0;
}

.dt-kpi-row, .dt-cell__loading {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  padding: var(--space-3-5) 0;
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
}

.dt-cell__loading {
  display: flex;
  min-height: 4.25rem;
  align-items: center;
  justify-content: center;
  color: var(--color-text-tertiary);
  font-size: var(--text-sm);
}

.dt-kpi {
  display: flex;
  flex-direction: column;
  min-width: 0;
  gap: var(--space-1);
  padding-inline: var(--space-5);
}
.dt-kpi + .dt-kpi { border-left: 1px solid var(--color-border-default); }

.dt-kpi__label,
.dt-kpi__sub {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  line-height: 1.45;
}
.dt-kpi__value {
  font-weight: var(--font-semibold);
  font-size: 1.25rem;
  line-height: 1.35;
  letter-spacing: -0.025em;
  color: var(--color-text-primary);
  overflow-wrap: anywhere;
}

.dt-kpi__quota {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  min-height: 1.125rem;
  font-size: var(--text-xs);
  line-height: 1.45;
}
.dt-kpi__over { color: var(--color-danger); }
.dt-kpi__meter {
  flex: 1;
  min-width: 1rem;
  height: 5px;
  border-radius: var(--radius-full);
  background: var(--color-border-default);
  overflow: hidden;
}
.dt-kpi__meter > span {
  display: block;
  min-width: 3px;
  height: 100%;
  border-radius: inherit;
  background: var(--color-primary);
}
.dt-kpi__meter .dt-kpi__fill--warning { background: var(--color-warning-solid); }
.dt-kpi__meter .dt-kpi__fill--danger { background: var(--color-danger-solid); }

.dt-cell__body { align-self: stretch; }
.dt-cell__body :deep(.traffic-trend-chart) { height: clamp(15rem, 19vw, 20rem); }

.dt-cell--top .dt-cell__header { min-height: 2rem; margin-bottom: var(--space-2); }
.dt-cell--top:has(button:nth-of-type(5)) { display: grid; grid-template-rows: auto repeat(5, 1fr); }
.dt-top-mode {
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  padding: var(--space-1) var(--space-2);
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
  border-radius: var(--radius-sm);
}

.dt-top-rule,
.dt-top-item {
  align-content: center;
  display: grid;
  grid-template-columns: 1.5rem minmax(0, 1fr) auto;
  width: 100%;
  gap: var(--space-1) var(--space-2);
  align-items: center;
  min-height: 3.75rem;
  border: 0;
  border-radius: var(--radius-control);
  padding: var(--space-2-5) var(--space-1);
  color: var(--color-text-primary);
  background: transparent;
  font-size: var(--text-sm);
  text-align: start;
  cursor: pointer;
  transition: background-color var(--duration-fast);
}

.dt-top-rule:hover,
.dt-top-item:hover { background: var(--color-bg-hover); }
.dt-top-item__rank {
  font-variant-numeric: tabular-nums;
  font-weight: var(--font-semibold);
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  text-align: center;
}
.dt-top-rule__name,
.dt-top-item__name {
  min-width: 0;
  font-weight: var(--font-medium);
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}
.dt-top-rule__value,
.dt-top-item__value {
  text-align: end;
  font-weight: var(--font-semibold);
  font-variant-numeric: tabular-nums;
}
.dt-top-rule__bar {
  grid-column: 2 / -1;
  display: block;
  height: 5px;
  border-radius: var(--radius-full);
  background: var(--color-bg-sunken);
}
.dt-top-rule__fill {
  display: block;
  height: 100%;
  border-radius: inherit;
}

@container (min-width: 500px) {
  .dt-top-item, .dt-top-rule {
    grid-template-columns: 1.5rem minmax(0, 1fr) minmax(22%, 1fr) minmax(5.75rem, auto);
    column-gap: var(--space-3);
    min-height: 2.875rem;
  }
  .dt-top-item__value, .dt-top-rule__value { grid-area: 1 / 4; }
  .dt-top-rule__bar { grid-area: 1 / 3; height: 6px; }
}

@container (max-width: 640px) {
  .dt-cell__tools { grid-column: 2 / -1; }
  .dashboard-traffic__controls {
    grid-area: 2 / 1 / 3 / -1;
    justify-content: space-between;
    flex-wrap: wrap;
  }
  .dt-kpi { padding-inline: var(--space-3); }
  .dt-kpi__value { font-size: var(--text-xl); }
}

@container (max-width: 430px) {
  .dt-kpi { padding-inline: var(--space-2); }
  .dt-kpi__value { font-size: var(--text-md); }
  .dt-kpi-row { padding-block: var(--space-3); }
  .dt-cell__tools .dashboard-traffic__agent-picker { width: min(9rem, 48cqi); }
  .dt-cell__body :deep(.traffic-trend-chart) { height: 14rem; }
  .dashboard-traffic__controls button { padding-inline: var(--space-2); }
}

@container (max-width: 320px) {
  .dt-kpi__quota:has(.dt-kpi__over) .dt-kpi__meter { display: none; }
  .dt-cell__title { font-size: var(--text-base); }
  .dt-cell__tools .dashboard-traffic__agent-picker { width: min(8rem, 46cqi); }
  .dt-kpi__value { font-size: var(--text-base); }
  .dashboard-traffic__controls { gap: var(--space-1); }
  .dashboard-traffic__controls button { padding-inline: var(--space-1); min-width: 1.875rem; }
}

@media (max-width: 900px) {
  .dashboard-traffic { grid-template-columns: minmax(0, 1fr); }
}

@media (max-width: 640px), (pointer: coarse) {
  .dt-cell { --dt-pad: var(--space-3-5); }
  .dt-cell--hero { gap: var(--space-3) var(--space-1-5); }
  .dt-cell__tools :deep(.resource-picker__control) { min-height: 2.5rem; }
  .dashboard-traffic__controls button { min-height: 2.125rem; }
}
</style>
