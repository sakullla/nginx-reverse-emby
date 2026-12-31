<template>
  <section v-if="visible" class="dashboard-traffic" data-testid="dashboard-traffic" :aria-labelledby="headingId">
    <header class="dashboard-traffic__header">
      <div class="dashboard-traffic__heading">
        <h2 :id="headingId">{{ t('overview.traffic.trendTitle') }}</h2>
      </div>
      <div class="dashboard-traffic__tools">
        <BaseSegmented
          v-model="granularity"
          size="sm"
          :options="granularityOptions"
          :aria-label="t('overview.traffic.granularityAria')"
        />
        <ListMoreMenu
          ref="moreMenu"
          :view="activeTrafficView"
          :view-options="viewOptions"
          :view-label="t('overview.traffic.viewAria')"
          :items="menuItems"
          @update:view="trafficView = $event"
          @select="onMenuSelect"
        />
      </div>
    </header>

    <!-- The picker doubles as the visible sign that one node is selected. -->
    <div v-if="pickingNode || selectedAgentId" ref="nodeRow" class="dashboard-traffic__node">
      <NodePicker
        ref="nodePicker"
        :model-value="selectedAgentId"
        kind="traffic_node"
        clearable
        :placeholder="t('overview.traffic.allNodes')"
        :aria-label="t('overview.traffic.pickNode')"
        class="dashboard-traffic__agent-picker"
        @update:model-value="selectNode"
        @close="onPickerClose"
      />
      <span v-if="selectedAgentId && !switching && aggregateData" class="tabular-nums" data-testid="kpi-used">
        {{ t('overview.traffic.nodeUsed', { used: selectedSummary ? formatBytes(selectedSummary.used) : '—' }) }}
      </span>
    </div>

    <div v-if="aggregateQuery.isLoading.value" class="dashboard-traffic__loading" role="status" :aria-label="t('overview.traffic.loading')">
      <span class="skeleton"></span>
      <span class="skeleton"></span>
    </div>

    <template v-else>
      <dl v-if="trendSummary" class="dashboard-traffic__telemetry tabular-nums" data-testid="traffic-telemetry">
        <div class="dashboard-traffic__stat dashboard-traffic__stat--total">
          <dt>{{ t('overview.traffic.windowTotal') }}</dt>
          <dd>{{ formatBytes(trendSummary.sum) }}</dd>
        </div>
        <div class="dashboard-traffic__stat">
          <dt>{{ t(showDetails ? 'overview.traffic.received' : 'overview.traffic.peak') }}</dt>
          <dd>{{ formatBytes(showDetails ? trendSummary.rx : trendSummary.peak) }}</dd>
        </div>
        <div class="dashboard-traffic__stat">
          <dt>{{ t(showDetails ? 'overview.traffic.sent' : 'overview.traffic.average') }}</dt>
          <dd>{{ formatBytes(showDetails ? trendSummary.tx : trendSummary.average) }}</dd>
        </div>
      </dl>

      <ErrorState
        v-if="showTrafficError"
        compact
        data-testid="traffic-error"
        :title="t('overview.traffic.errorTitle')"
        :message="trafficErrorMessage"
        :retry-label="t('common.retry')"
        :retrying="retryingTraffic"
        @retry="retryTraffic"
      />

      <TrafficTrendChart
        v-if="aggregateData"
        class="dashboard-traffic__chart"
        :class="{ 'dashboard-traffic__chart--plot': !showTable }"
        defer-until-visible
        :total-only="!showDetails"
        :as-table="showTable"
        :loading="switching"
        :aria-busy="switching"
        :points="chartPoints"
        :series-points="chartSeriesPoints"
        :granularity="granularity"
        :quota-bytes="isServicesView || selectedSummary?.mixed ? null : (selectedSummary?.quota ?? null)"
        :empty-title="t('overview.traffic.emptyTrendTitle')"
        :empty-description="t('overview.traffic.emptyTrendDesc')"
      />

      <footer v-if="aggregateData && !switching" class="dashboard-traffic__footer">
        <div v-if="showQuota" class="dashboard-traffic__quota" :title="quotaDetails" data-testid="traffic-quota">
          <span :class="`dashboard-traffic__quota--${quotaColorThreshold(selectedSummary.percent)}`" data-testid="kpi-remaining">
            {{ t('overview.traffic.quotaLeft', { remaining: formatBytes(selectedSummary.remaining), quota: formatBytes(selectedSummary.quota) }) }}
          </span>
          <span v-if="selectedSummary.percent != null" class="dashboard-traffic__quota-bar" aria-hidden="true">
            <span
              class="dashboard-traffic__quota-fill"
              :class="`dashboard-traffic__quota-fill--${quotaColorThreshold(selectedSummary.percent)}`"
              :style="{ width: `${Math.min(100, selectedSummary.percent)}%` }"
            ></span>
          </span>
          <span v-if="overQuota" class="dashboard-traffic__quota-badge dashboard-traffic__quota--danger" data-testid="traffic-over-quota">
            <span class="i-ph-warning-circle" aria-hidden="true"></span>
            {{ t('overview.traffic.over', { count: overQuota }) }}
          </span>
        </div>
        <button type="button" class="dashboard-traffic__ranking" data-testid="traffic-open-ranking" @click="openRanking()">
          <span class="i-ph-chart-bar-horizontal" aria-hidden="true"></span>
          {{ t('overview.traffic.topTitle') }}
          <span class="i-ph-arrow-right" aria-hidden="true"></span>
        </button>
      </footer>
    </template>

    <BaseModal v-model="rankingOpen" :title="t('overview.traffic.topTitle')" fit-content-on-mobile>
      <div class="traffic-ranking" :aria-busy="switching">
        <BaseSegmented
          v-model="rankingMode"
          class="traffic-ranking__mode"
          size="sm"
          :options="rankingOptions"
          :aria-label="t('overview.traffic.topTitle')"
        />
        <ErrorState
          v-if="showTrafficError" compact data-testid="traffic-ranking-error"
          :title="t('overview.traffic.errorTitle')" :message="trafficErrorMessage"
          :retry-label="t('common.retry')" :retrying="retryingTraffic" @retry="retryTraffic"
        />
        <SkeletonList v-if="switching || aggregateQuery.isLoading.value" variant="rows" :count="3" :label="t('overview.traffic.loading')" />
        <ol v-else-if="ranking.length" class="traffic-ranking__list">
          <li v-for="(row, index) in ranking" :key="row.key">
            <button
              type="button"
              class="traffic-ranking__item"
              :data-testid="rankingMode === 'rules' ? 'top-service-item' : 'top-node-item'"
              :title="row.label"
              @click="openRanked(row)"
            >
              <span class="traffic-ranking__rank tabular-nums" :class="{ 'traffic-ranking__rank--top': index === 0 }" aria-hidden="true">{{ index + 1 }}</span>
              <span class="traffic-ranking__name">{{ row.label }}</span>
              <span class="traffic-ranking__value tabular-nums">{{ formatBytes(row.bytes) }}</span>
              <span class="traffic-ranking__bar" aria-hidden="true">
                <span :style="barStyle(row.bytes, ranking[0].bytes)"></span>
              </span>
            </button>
          </li>
        </ol>
        <EmptyState
          v-else-if="!showTrafficError"
          compact
          data-testid="top-empty"
          :title="t(rankingMode === 'rules' ? 'overview.traffic.emptyServicesTitle' : 'overview.traffic.emptyNodesTitle')"
          :description="t(rankingMode === 'rules' ? 'overview.traffic.emptyServicesDesc' : 'overview.traffic.emptyNodesDesc')"
        >
          <template #icon><span class="i-ph-chart-bar" aria-hidden="true"></span></template>
        </EmptyState>
      </div>
    </BaseModal>
  </section>
</template>

<script setup>
// Total usage as one line. Everything else (per-service view, one node, data
// table, RX/TX, ranking) is opened from the "More" menu.
import { computed, nextTick, ref, useId } from 'vue'
import { useRouter } from 'vue-router'
import { useSystemInfo } from '../../hooks/useSystemInfo'
import { useTrafficAggregate } from '../../hooks/useTrafficAggregate.js'
import { usePreference } from '../../hooks/usePreference.js'
import { getPreferenceDefinition, normalizeTrafficView } from '../../preferences/definitions.js'
import TrafficTrendChart from './TrafficTrendChart.vue'
import NodePicker from '../pickers/NodePicker.vue'
import BaseModal from '../base/BaseModal.vue'
import BaseSegmented from '../base/BaseSegmented.vue'
import ListMoreMenu from '../common/ListMoreMenu.vue'
import EmptyState from '../base/EmptyState.vue'
import ErrorState from '../base/ErrorState.vue'
import SkeletonList from '../base/SkeletonList.vue'
import { formatBytes, quotaColorThreshold, summarizeTrafficUsage } from '../../utils/trafficStats.js'
import { useI18n } from '../../i18n/index.js'
import { readableSnapshot, snapshotTime } from '../dashboard/snapshot'

const router = useRouter()
const { t, locale } = useI18n()

const headingId = `dashboard-traffic-${useId()}`
const showTable = ref(false)
const showDetails = ref(false)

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
  { value: 'nodes', label: t('overview.traffic.total'), icon: 'i-ph-chart-line' },
  { value: 'rules', label: t('overview.traffic.byService'), icon: 'i-ph-stack' }
])

const activeTrafficView = computed(() => normalizeTrafficView(trafficView.value, 'nodes'))
const isServicesView = computed(() => activeTrafficView.value === 'rules')

const menuItems = computed(() => [
  { id: 'node', label: t('overview.traffic.pickNode'), icon: 'i-ph-hard-drives' },
  { id: 'details', label: t('overview.traffic.rxTx'), icon: 'i-ph-arrows-down-up', checked: showDetails.value, disabled: isServicesView.value },
  { id: 'table', label: t('overview.traffic.dataTable'), icon: 'i-ph-table', checked: showTable.value },
  { id: 'ranking', label: t('overview.traffic.topTitle'), icon: 'i-ph-chart-bar' }
])

function onMenuSelect(id) {
  if (id === 'node') pickNode()
  else if (id === 'details') showDetails.value = !showDetails.value
  else if (id === 'table') showTable.value = !showTable.value
  else if (id === 'ranking') openRanking()
}

function openRanking(mode = '') {
  rankingMode.value = mode === 'nodes' || mode === 'rules' ? mode : activeTrafficView.value
  rankingOpen.value = true
}

// ---- One node ----
const moreMenu = ref(null)
const nodeRow = ref(null)
const nodePicker = ref(null)
const pickingNode = ref(false)

async function pickNode() {
  pickingNode.value = true
  await nextTick()
  nodePicker.value?.open?.()
}

function selectNode(id) {
  selectedAgentId.value = id || ''
  if (!id) hidePicker()
}

// Closed without a choice: back to the plain chart. The picker returns the
// focus to its own trigger one tick after "close"; wait for that, so that it
// can move on to the menu. A click elsewhere keeps the focus it has set.
async function onPickerClose() {
  await nextTick()
  await nextTick()
  if (selectedAgentId.value) pickingNode.value = false
  else hidePicker()
}

function hidePicker() {
  const focused = nodeRow.value?.contains(document.activeElement)
  pickingNode.value = false
  if (focused) moreMenu.value?.focus()
}

const aggregateQuery = useTrafficAggregate(selectedAgentId, trafficStatsEnabled, granularity)
const aggregateData = computed(() => readableSnapshot(aggregateQuery))
const showTrafficError = computed(() => Boolean(aggregateQuery.isError?.value))
const trafficErrorMessage = computed(() => {
  const reason = aggregateQuery.error?.value?.message || t('overview.traffic.errorFallback')
  const time = snapshotTime(aggregateQuery.dataUpdatedAt.value, locale.value)
  return time && aggregateData.value ? `${reason} · ${t('overview.stale', { time })}` : reason
})
const retryingTraffic = computed(() => Boolean(aggregateQuery.isFetching?.value))

function retryTraffic() {
  return aggregateQuery.refetch?.()
}

defineExpose({
  showingTotals: computed(() => !selectedAgentId.value && granularity.value === 'day'),
  refresh: (options) => aggregateQuery.refetch(options),
  openRanking
})

// Keep the filter available while waiting. Never present the previous
// node's numbers or ranking under the name of a newly selected node.
const switching = computed(() => Boolean(aggregateQuery.isPlaceholderData?.value))
const scopedAgents = computed(() => {
  const agents = aggregateData.value?.agents || []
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

const trendPoints = computed(() => normalizePoints(aggregateData.value?.trend))

function hasCategoryData(points) {
  return (points || []).some((point) => {
    const accounted = Number(point?.accounted_bytes) || 0
    const rx = Number(point?.rx_bytes) || 0
    const tx = Number(point?.tx_bytes) || 0
    return accounted > 0 || rx > 0 || tx > 0
  })
}

const categorySeriesPoints = computed(() => {
  const raw = aggregateData.value?.category_trend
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

const trendSummary = computed(() => {
  if (isServicesView.value || switching.value || showTable.value) return null
  const pts = trendPoints.value
  if (!pts.length) return null
  let peak = 0
  let sum = 0
  let rx = 0
  let tx = 0
  for (const point of pts) {
    rx += point.rx_bytes
    tx += point.tx_bytes
    const value = Number(point.accounted_bytes) || 0
    if (value > peak) peak = value
    sum += value
  }
  if (peak <= 0 && (!showDetails.value || !(rx || tx))) return null
  return {
    sum,
    rx,
    tx,
    peak,
    average: Math.round(sum / pts.length)
  }
})

const selectedSummary = computed(() => summarizeTrafficUsage(scopedAgents.value))
// Blocked nodes are already listed under "Needs attention".
const overQuota = computed(() => summarizeTrafficUsage(scopedAgents.value.filter((agent) => !agent.blocked))?.exceeded || 0)
const showQuota = computed(() => !switching.value && selectedSummary.value?.quota != null)
const quotaDetails = computed(() => t('overview.traffic.quotaDetails', {
  count: selectedSummary.value.limited,
  used: formatBytes(selectedSummary.value.limitedUsed),
  quota: formatBytes(selectedSummary.value.quota)
}))

// ---- Ranking ----
const rankingOpen = ref(false)
const rankingMode = ref('nodes')
const rankingOptions = computed(() => [
  { value: 'nodes', label: t('overview.traffic.modeNode') },
  { value: 'rules', label: t('overview.traffic.modeService') }
])
const ranking = computed(() => {
  const data = aggregateData.value
  if (rankingMode.value === 'rules') {
    return (data?.top_rules ?? []).slice(0, 5).map((item) => ({
      key: topServiceKey(item), label: item.label, bytes: item.accounted_bytes, item
    }))
  }
  return (data?.top_nodes ?? []).slice(0, 5).map((item) => ({
    key: item.agent_id, label: item.name || item.agent_id, bytes: item.used_bytes, item
  }))
})

function openRanked(row) {
  rankingOpen.value = false
  if (rankingMode.value === 'rules') navigateToTopService(row.item)
  else navigateToAgent(row.item)
}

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
  return { width: `${ratio * 100}%` }
}

function topServiceKey(item) {
  return item.key || [item.agent_id, item.scope_type, item.scope_id].filter(Boolean).join(':')
}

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
  display: flex;
  flex-direction: column;
  gap: var(--space-3);
  min-width: 0;
  padding: var(--space-5);
  container-type: inline-size;
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-xl);
  box-sizing: border-box;
}

.dashboard-traffic__header,
.dashboard-traffic__heading,
.dashboard-traffic__tools,
.dashboard-traffic__node,
.dashboard-traffic__footer,
.dashboard-traffic__quota {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  min-width: 0;
}

.dashboard-traffic__heading {
  gap: var(--space-2);
}

.dashboard-traffic__header {
  justify-content: space-between;
  flex-wrap: wrap;
  gap: var(--space-2) var(--space-3);
  min-height: 1.75rem;
}

.dashboard-traffic__header h2 {
  margin: 0;
  color: var(--color-text-primary);
  font-size: var(--text-md);
  font-weight: var(--font-semibold);
  letter-spacing: var(--tracking-tight);
  line-height: var(--leading-tight);
}

.dashboard-traffic__tools { flex-shrink: 0; }

.dashboard-traffic__node {
  flex-wrap: wrap;
  gap: var(--space-2) var(--space-3);
  margin: 0;
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
}

.dashboard-traffic__agent-picker { width: min(16rem, 100%); }

.dashboard-traffic__loading {
  display: grid;
  gap: var(--space-4);
  min-height: 16rem;
  grid-template-rows: 3rem 1fr;
}

.dashboard-traffic__loading .skeleton { border-radius: var(--radius-control); }
.dashboard-traffic__loading .skeleton:first-child { width: 66%; }

.dashboard-traffic__telemetry {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-3) clamp(1.5rem, 7cqi, 3.75rem);
  margin: var(--space-1) 0 0;
}

.dashboard-traffic__stat {
  display: grid;
  grid-template-rows: auto 1fr;
  align-items: baseline;
  gap: var(--space-1);
}

.dashboard-traffic__stat dt {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
}

.dashboard-traffic__stat dd {
  margin: 0;
  align-self: center;
  font-size: var(--text-lg);
  font-weight: var(--font-semibold);
  letter-spacing: var(--tracking-tight);
  white-space: nowrap;
}

.dashboard-traffic__stat--total dd {
  font-size: clamp(1.375rem, 5cqi, 1.625rem);
  line-height: 1.25;
}

.dashboard-traffic__footer {
  flex-wrap: wrap;
  justify-content: space-between;
  padding-top: var(--space-2-5);
  border-top: 1px solid var(--color-border-subtle);
  font-variant-numeric: tabular-nums;
}

.dashboard-traffic__ranking {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  margin-left: auto;
  min-height: 2.75rem;
  padding: 0 var(--space-1-5);
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--color-primary);
  cursor: pointer;
  font: inherit;
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  white-space: nowrap;
}

.dashboard-traffic__ranking:hover { background: var(--color-primary-subtle); }

@container (max-width: 425px) {
  .dashboard-traffic__telemetry {
    justify-content: space-between;
    gap: var(--space-2);
  }

  .dashboard-traffic__stat dd { font-size: var(--text-sm); }
  .dashboard-traffic__stat--total dd { font-size: var(--text-md); }
  .dashboard-traffic__ranking { font-size: var(--text-xs); gap: var(--space-1); padding-inline: 0; }
  .dashboard-traffic__footer { gap: var(--space-1); }
  .dashboard-traffic__header { gap: var(--space-2); }
  .dashboard-traffic__header h2 { font-size: var(--text-base); }
  .dashboard-traffic__tools { gap: var(--space-1); }
  .dashboard-traffic__tools :deep(.base-segmented__item) { padding-inline: var(--space-2); }
  .dashboard-traffic__footer .dashboard-traffic__quota-bar { display: none; }
}

@container (max-width: 290px) {
  .dashboard-traffic__ranking .i-ph-chart-bar-horizontal { display: none; }
  .dashboard-traffic__stat dd { font-size: var(--text-xs); }
  .dashboard-traffic__stat--total dd { font-size: var(--text-sm); }
}

.dashboard-traffic__quota {
  flex-wrap: wrap;
  gap: var(--space-2);
  margin: 0;
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
}

.dashboard-traffic__quota > span { display: inline-flex; align-items: center; gap: var(--space-1); }
.dashboard-traffic__quota--success { color: var(--color-text-secondary); }
.dashboard-traffic__quota--warning { color: var(--color-warning-text); font-weight: var(--font-semibold); }
.dashboard-traffic__quota--danger { color: var(--color-danger-text); font-weight: var(--font-semibold); }

.dashboard-traffic__quota-bar {
  width: 4rem;
  height: 5px;
  border-radius: var(--radius-full);
  background: var(--color-meter-track);
  overflow: hidden;
}

.dashboard-traffic__quota-fill {
  display: block;
  height: 100%;
  border-radius: inherit;
  transition: width var(--duration-normal) var(--ease-default);
}

.dashboard-traffic__quota-fill--success { background: var(--color-meter); }
.dashboard-traffic__quota-fill--warning { background: var(--color-meter-warning); }
.dashboard-traffic__quota-fill--danger { background: var(--color-meter-danger); }
.dashboard-traffic__quota-fill--neutral { background: var(--color-meter); }

.dashboard-traffic__quota-badge {
  padding: 0.0625rem 0.4375rem;
  border-radius: var(--radius-xs);
  background: var(--color-danger-soft);
}

/* Expand to match the adjacent task list. The fixed basis is independent
   of the chart SVG so a resize observer cannot grow the row on each draw. */
.dashboard-traffic .dashboard-traffic__chart {
  flex: 1 0 auto;
  width: auto;
  min-height: 0;
  height: clamp(12.5rem, 17vw, 14.5rem);
}

@media (min-width: 641px) {
  /* ApexCharts pads its axis labels; nudge subtly so labels optically align with the card header. */
  .dashboard-traffic .dashboard-traffic__chart--plot { margin-left: calc(-1 * var(--space-2)); }
}

.traffic-ranking { display: grid; gap: var(--space-3); }
.traffic-ranking__mode { justify-self: start; }
.traffic-ranking__list { display: grid; gap: var(--space-1-5); margin: 0; padding: 0; list-style: none; }
.traffic-ranking__item {
  display: grid;
  grid-template-columns: 1.5rem minmax(0, 1fr) auto;
  align-items: center;
  gap: var(--space-1-5) var(--space-2-5);
  width: 100%;
  min-height: 3.125rem;
  padding: var(--space-2) var(--space-3);
  border: 1px solid transparent;
  border-radius: var(--radius-lg);
  background: transparent;
  color: var(--color-text-primary);
  font: inherit;
  font-size: var(--text-sm);
  text-align: start;
  cursor: pointer;
  transition:
    background-color var(--duration-fast) var(--ease-default),
    border-color var(--duration-fast) var(--ease-default);
}
.traffic-ranking__item:hover {
  background: var(--color-bg-hover);
  border-color: var(--color-border-subtle);
}
.traffic-ranking__item:hover .traffic-ranking__name { color: var(--color-primary); }
.traffic-ranking__item:focus-visible { outline: none; box-shadow: var(--shadow-focus); }
.traffic-ranking__rank {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 1.375rem;
  height: 1.375rem;
  border-radius: var(--radius-xs);
  background: var(--color-bg-sunken);
  color: var(--color-text-tertiary);
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
}
.traffic-ranking__rank--top {
  background: var(--color-button-bg);
  color: var(--color-button-ink);
}
.traffic-ranking__name {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-weight: var(--font-medium);
}
.traffic-ranking__value {
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
}
.traffic-ranking__bar {
  grid-column: 2 / -1;
  height: 4px;
  border-radius: var(--radius-full);
  background: var(--color-meter-track);
  overflow: hidden;
}
.traffic-ranking__bar > span {
  display: block;
  height: 100%;
  border-radius: inherit;
  background: var(--color-meter);
}

@media (max-width: 640px) {
  .dashboard-traffic {
    padding: var(--space-3-5);
  }
  .dashboard-traffic .dashboard-traffic__chart {
    height: 13.5rem;
    padding-bottom: var(--space-1);
  }
}
</style>
