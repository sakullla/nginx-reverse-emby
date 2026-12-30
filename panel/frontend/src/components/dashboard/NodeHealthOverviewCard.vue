<template>
  <OverviewList
    v-model="order"
    class="node-overview"
    data-testid="dashboard-node-health"
    icon="i-ph-hard-drives"
    :title="t('overview.nodeHealth.title')"
    to="/agents"
    :link-label="t('overview.nodeHealth.viewAll')"
    link-test-id="node-health-view-all"
    :sortable="canRank"
  >
    <template v-if="ratioLabel" #meta>
      <span class="node-overview__ratio tabular-nums" :class="`node-overview__ratio--${ratioTone}`">
        {{ ratioLabel }}
      </span>
    </template>

    <SkeletonList
      v-if="loading && !rows.length"
      variant="rows"
      :count="3"
      :label="t('overview.nodeHealth.title')"
    />

    <ErrorState
      v-else-if="error && !rows.length"
      compact
      data-testid="node-health-error"
      :title="t('overview.agentsErrorTitle')"
      :message="error"
      :retrying="retrying"
      @retry="emit('retry')"
    />

    <ul v-else-if="rows.length" class="overview-list__items">
      <li v-for="node in rows" :key="node.id">
        <RouterLink
          :to="`/agents/${encodeURIComponent(node.id)}`"
          class="overview-list__row"
          data-testid="node-snapshot-row"
          :data-status="node.status"
        >
          <span class="overview-list__glyph" aria-hidden="true">
            <span class="i-ph-hard-drive-duotone"></span>
          </span>
          <span class="node-overview__main">
            <span class="node-overview__identity">
              <span class="node-overview__name" :title="node.name">{{ node.name }}</span>
              <StatusPill
                :status="pillStatus(node.status)"
                :label="t(`overview.nodeHealth.status.${node.status}`)"
                size="sm"
              />
            </span>

            <span
              v-if="node.status !== 'offline' && hasResourceMetrics(node)"
              class="node-overview__metrics tabular-nums"
              data-testid="node-snapshot-metrics"
            >
              <span v-if="node.cpuPercent != null" class="node-overview__metric">
                <span class="node-overview__metric-key">{{ t('overview.nodeHealth.cpuShort') }}</span>
                <span :class="`node-overview__metric-val--${metricTone(node.cpuPercent)}`">{{ node.cpuPercent }}%</span>
              </span>
              <span v-if="node.memPercent != null" class="node-overview__metric">
                <span class="node-overview__metric-key">{{ t('overview.nodeHealth.memShort') }}</span>
                <span :class="`node-overview__metric-val--${metricTone(node.memPercent)}`">{{ node.memPercent }}%</span>
              </span>
              <span v-if="node.diskPercent != null" class="node-overview__metric">
                <span class="node-overview__metric-key">{{ t('overview.nodeHealth.diskShort') }}</span>
                <span :class="`node-overview__metric-val--${metricTone(node.diskPercent)}`">{{ node.diskPercent }}%</span>
              </span>
            </span>
          </span>

          <span v-if="showTraffic && node.usedBytes != null" class="overview-list__value">
            <span class="node-overview__usage tabular-nums" :title="trafficTitle(node)">
              {{ formatBytes(node.usedBytes) }}
              <span v-if="node.quotaBytes != null" class="node-overview__quota">
                / {{ formatBytes(node.quotaBytes) }}
              </span>
            </span>
            <span class="overview-list__bar" aria-hidden="true">
              <span
                class="overview-list__bar-fill"
                :class="`overview-list__bar-fill--${barTone(node)}`"
                :style="{ width: `${barWidth(node)}%` }"
              ></span>
            </span>
          </span>

          <span class="overview-list__chevron i-ph-caret-right" aria-hidden="true"></span>
        </RouterLink>
      </li>
    </ul>

    <div v-else-if="totalCount > 0" class="node-overview__healthy" data-testid="node-health-all-online">
      <span class="node-overview__healthy-dot" aria-hidden="true"></span>
      <div class="node-overview__healthy-copy">
        <strong>{{ t('overview.nodeHealth.allOnlineTitle', { count: onlineCount }) }}</strong>
        <span>{{ t('overview.nodeHealth.allOnlineDesc') }}</span>
      </div>
    </div>

    <EmptyState
      v-else
      compact
      data-testid="node-health-empty"
      :title="t('overview.nodeHealth.emptyTitle')"
      :description="t('overview.nodeHealth.emptyDesc')"
    >
      <template #icon><span class="i-ph-hard-drives" aria-hidden="true"></span></template>
    </EmptyState>
  </OverviewList>
</template>

<script setup>
import { computed, ref } from 'vue'
import OverviewList from './OverviewList.vue'
import { RouterLink } from 'vue-router'
import { useI18n } from '../../i18n'
import { connectedAgentCount } from '../../utils/agentHelpers'
import { formatBytes, quotaColorThreshold, usagePercent } from '../../utils/trafficStats'
import StatusPill from '../base/StatusPill.vue'
import SkeletonList from '../base/SkeletonList.vue'
import ErrorState from '../base/ErrorState.vue'
import EmptyState from '../base/EmptyState.vue'

const MAX_ROWS = 5
const STATUS_PRIORITY = Object.freeze({
  offline: 0,
  blocked: 1,
  failed: 2,
  upgrade: 3,
  online: 4
})

const props = defineProps({
  counts: { type: Object, default: null },
  offlineNodes: { type: Array, default: () => [] },
  failedNodes: { type: Array, default: () => [] },
  upgradeNodes: { type: Array, default: () => [] },
  trafficAgents: { type: Array, default: () => [] },
  attention: { type: Object, default: null },
  showTraffic: { type: Boolean, default: false },
  loading: { type: Boolean, default: false },
  error: { type: String, default: '' },
  retrying: { type: Boolean, default: false }
})

const emit = defineEmits(['retry'])
const { t } = useI18n()
const order = ref('priority')

const totalCount = computed(() => Number(props.counts?.all) || 0)
const onlineCount = computed(() => connectedAgentCount(props.counts) ?? 0)

const ratioLabel = computed(() => {
  if (!props.counts || typeof props.counts.all !== 'number') return ''
  return t('overview.nodeHealth.onlineRatio', { online: onlineCount.value, total: totalCount.value })
})

const ratioTone = computed(() => {
  const offline = Number(props.counts?.offline) || 0
  const failed = Number(props.counts?.failed) || 0
  const upgrade = Number(props.counts?.upgrade) || 0
  if (offline > 0 && onlineCount.value === 0 && totalCount.value > 0) return 'danger'
  if (offline > 0 || failed > 0 || upgrade > 0) return 'warning'
  return 'neutral'
})

function readMetricPercent(source, key) {
  const raw = source?.monitor?.metrics?.[key] ?? source?.metrics?.[key] ?? source?.[key]
  if (raw === null || raw === undefined || raw === '') return null
  const num = Number(raw)
  return Number.isFinite(num) ? Math.max(0, Math.min(100, Math.round(num))) : null
}

function extractMetrics(source) {
  const cpuPercent = readMetricPercent(source, 'cpu_usage_percent')
  const memPercent = readMetricPercent(source, 'memory_usage_percent')
  const diskPercent = readMetricPercent(source, 'disk_usage_percent')
  const patch = {}
  if (cpuPercent != null) patch.cpuPercent = cpuPercent
  if (memPercent != null) patch.memPercent = memPercent
  if (diskPercent != null) patch.diskPercent = diskPercent
  return patch
}

const nodes = computed(() => {
  const map = new Map()
  const upsert = (id, patch) => {
    const key = String(id || '').trim()
    if (!key) return
    const prev = map.get(key) || {
      id: key,
      name: key,
      status: 'online',
      usedBytes: null,
      quotaBytes: null,
      quotaPercent: null,
      cpuPercent: null,
      memPercent: null,
      diskPercent: null
    }
    const nextStatus = patch.status && STATUS_PRIORITY[patch.status] < STATUS_PRIORITY[prev.status]
      ? patch.status
      : prev.status
    map.set(key, {
      ...prev,
      ...patch,
      name: patch.name || prev.name || key,
      status: nextStatus
    })
  }

  for (const agent of props.trafficAgents || []) {
    if (!agent?.agent_id) continue
    const used = agent.used_bytes != null && Number.isFinite(Number(agent.used_bytes))
      ? Math.max(0, Number(agent.used_bytes))
      : null
    const quota = agent.quota_bytes != null && Number.isFinite(Number(agent.quota_bytes)) ? Math.max(0, Number(agent.quota_bytes)) : null
    upsert(agent.agent_id, {
      name: agent.name || agent.agent_id,
      status: agent.blocked ? 'blocked' : 'online',
      usedBytes: used,
      quotaBytes: quota,
      quotaPercent: quota != null && used != null ? usagePercent(used, quota) : null,
      ...extractMetrics(agent)
    })
  }

  for (const node of props.offlineNodes || []) {
    if (node?.id) upsert(node.id, { name: node.name, status: 'offline', ...extractMetrics(node) })
  }
  for (const id of props.attention?.offline?.agent_ids || []) {
    upsert(id, { status: 'offline' })
  }
  for (const id of props.attention?.blocked?.agent_ids || []) {
    upsert(id, { status: 'blocked' })
  }
  for (const node of props.failedNodes || []) {
    if (node?.id) upsert(node.id, { name: node.name, status: 'failed', ...extractMetrics(node) })
  }
  for (const id of props.attention?.sync_failed?.agent_ids || []) {
    upsert(id, { status: 'failed' })
  }
  for (const node of props.upgradeNodes || []) {
    if (node?.id) upsert(node.id, { name: node.name, status: 'upgrade', ...extractMetrics(node) })
  }

  return [...map.values()]
})

const canRank = computed(() => props.showTraffic && nodes.value.some(node => node.usedBytes > 0))
const rankByTraffic = computed(() => canRank.value && order.value === 'traffic')

const rows = computed(() => {
  if (rankByTraffic.value) {
    return nodes.value
      .filter(node => node.usedBytes != null)
      .sort((a, b) => b.usedBytes - a.usedBytes || a.name.localeCompare(b.name))
      .slice(0, MAX_ROWS)
  }
  return [...nodes.value]
    .sort((a, b) => {
      const byStatus = STATUS_PRIORITY[a.status] - STATUS_PRIORITY[b.status]
      if (byStatus !== 0) return byStatus
      const aHotQuota = (a.quotaPercent ?? -1) >= 70 ? a.quotaPercent : -1
      const bHotQuota = (b.quotaPercent ?? -1) >= 70 ? b.quotaPercent : -1
      if (bHotQuota !== aHotQuota) return bHotQuota - aHotQuota
      return (b.usedBytes ?? -1) - (a.usedBytes ?? -1) || a.name.localeCompare(b.name)
    })
    .slice(0, MAX_ROWS)
})

const maxUsedBytes = computed(() => {
  let max = 0
  for (const row of rows.value) {
    if (row.usedBytes != null && row.usedBytes > max) max = row.usedBytes
  }
  return max
})

function hasResourceMetrics(node) {
  return node.cpuPercent != null || node.memPercent != null || node.diskPercent != null
}

function metricTone(value) {
  if (value >= 85) return 'danger'
  if (value >= 75) return 'warning'
  return 'normal'
}

function pillStatus(status) {
  if (status === 'offline' || status === 'failed') return 'danger'
  if (status === 'blocked' || status === 'upgrade') return 'warning'
  return 'online'
}

function barTone(node) {
  if (node.status === 'blocked') return 'danger'
  if (node.quotaPercent != null) return quotaColorThreshold(node.quotaPercent)
  return 'primary'
}

function barWidth(node) {
  if (!rankByTraffic.value && node.quotaPercent != null) return Math.min(100, Math.round(node.quotaPercent))
  if (!maxUsedBytes.value || !node.usedBytes) return 0
  return Math.max(4, Math.min(100, Math.round((node.usedBytes / maxUsedBytes.value) * 100)))
}

function trafficTitle(node) {
  if (node.usedBytes == null) return ''
  if (node.quotaBytes != null) {
    return t('overview.nodeHealth.quotaOf', {
      used: formatBytes(node.usedBytes),
      quota: formatBytes(node.quotaBytes)
    })
  }
  return `${formatBytes(node.usedBytes)} · ${t('overview.nodeHealth.noQuota')}`
}
</script>

<style scoped>
.node-overview__ratio {
  display: inline-flex;
  align-items: center;
  height: 1.25rem;
  padding: 0 var(--space-1-5);
  border-radius: var(--radius-sm);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  white-space: nowrap;
}

.node-overview__ratio--warning {
  background: var(--color-warning-soft);
  border-color: var(--color-warning-border);
  color: var(--color-warning-text);
  font-weight: var(--font-semibold);
}

.node-overview__ratio--danger {
  background: var(--color-danger-soft);
  border-color: var(--color-danger-border);
  color: var(--color-danger-text);
  font-weight: var(--font-semibold);
}

.node-overview__main {
  display: grid;
  gap: 0.1875rem;
  flex: 1;
  min-width: 0;
}

.node-overview__identity {
  display: flex;
  align-items: center;
  gap: var(--space-1-5);
  min-width: 0;
}

.node-overview__identity > :deep(.status-pill) {
  flex-shrink: 0;
}

.node-overview__name {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: var(--text-base);
  font-weight: var(--font-medium);
  color: var(--color-text-primary);
}

.overview-list__row:hover .node-overview__name {
  color: var(--color-primary);
}

.node-overview__metrics {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.125rem var(--space-2);
  min-width: 0;
  font-size: var(--text-xs);
  line-height: 1.35;
}

.node-overview__metric {
  display: inline-flex;
  align-items: baseline;
  gap: 0.25rem;
  white-space: nowrap;
}

.node-overview__metric-key {
  color: var(--color-text-muted);
}

.node-overview__metric-val--normal { color: var(--color-text-secondary); font-weight: var(--font-medium); }
.node-overview__metric-val--warning { color: var(--color-warning-text); font-weight: var(--font-semibold); }
.node-overview__metric-val--danger { color: var(--color-danger-text); font-weight: var(--font-semibold); }

.node-overview__quota {
  font-weight: var(--font-normal);
  color: var(--color-text-muted);
}

.node-overview__healthy {
  display: flex;
  align-items: center;
  gap: var(--space-2-5);
  padding: var(--space-3) var(--space-3-5);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  border: 1px solid var(--color-border-subtle);
}

.node-overview__healthy-dot {
  width: 8px;
  height: 8px;
  flex-shrink: 0;
  border-radius: var(--radius-full);
  background: var(--color-success-solid);
}

.node-overview__healthy-copy {
  display: grid;
  gap: 2px;
  min-width: 0;
}

.node-overview__healthy-copy strong {
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.node-overview__healthy-copy span {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

/* Single-line telemetry layout only when the card itself is wide enough. */
@container (min-width: 660px) {
  .node-overview__main {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--space-3);
  }
  .node-overview__identity {
    flex: 1 1 auto;
  }
  .node-overview__metrics {
    flex-shrink: 0;
    flex-wrap: nowrap;
  }
}

@container (max-width: 470px) {
  .node-overview__ratio { display: none; }
  .node-overview__quota { display: block; text-align: end; }
  .node-overview__identity { flex-wrap: wrap; gap: var(--space-1); }
}
</style>
