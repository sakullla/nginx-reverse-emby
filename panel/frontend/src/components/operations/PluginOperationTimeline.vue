<script setup>
import { computed, ref, watch } from 'vue'
import { safePluginJSON, sanitizePluginText } from '../../api/pluginSecurity'
import { formatPanelDateTime, panelTimeZone } from '../../utils/panelDateTime.js'
import { pluginOperationKindLabel, pluginOperationStatusLabel } from '../../utils/pluginOperationLabels.js'
import { useI18n } from '../../i18n'
import BaseButton from '../base/BaseButton.vue'
import BaseSegmented from '../base/BaseSegmented.vue'

const { t, locale } = useI18n()

const COLLAPSED_OPERATION_COUNT = 5
const IN_PROGRESS_STATUSES = new Set([
  'pending', 'running', 'applying', 'in_progress', 'queued',
  'preparing', 'starting', 'draining', 'installing', 'upgrading', 'rolling_back'
])
const FAILED_STATUSES = new Set([
  'failed', 'error', 'cancelled', 'canceled', 'rejected',
  'superseded', 'degraded', 'crashed', 'activation_failed', 'prepare_failed',
  'timeout', 'timed_out', 'aborted'
])
const SUCCEEDED_STATUSES = new Set([
  'succeeded', 'success', 'completed', 'applied', 'active', 'ready',
  'drained', 'stopped', 'disabled', 'forced'
])
const AGENT_RESULT_STATE_LABELS = {
  succeeded: '成功',
  success: '成功',
  completed: '已完成',
  applied: '已应用',
  active: '就绪',
  ready: '就绪',
  drained: '已排空',
  stopped: '已停止',
  disabled: '已停用',
  forced: '已强制结束',
  failed: '失败',
  error: '出错',
  cancelled: '已取消',
  canceled: '已取消',
  rejected: '已拒绝',
  superseded: '已被替代',
  degraded: '已降级',
  crashed: '已崩溃',
  activation_failed: '激活失败',
  prepare_failed: '准备失败',
  timeout: '超时',
  timed_out: '超时',
  aborted: '已中止',
  pending: '等待执行',
  running: '执行中',
  applying: '应用中',
  preparing: '准备中',
  starting: '启动中',
  draining: '排空中',
  in_progress: '进行中',
  queued: '排队中'
}

const AGENT_RESULT_STATE_LABELS_EN = {
  succeeded: 'Succeeded',
  success: 'Succeeded',
  completed: 'Completed',
  applied: 'Applied',
  active: 'Ready',
  ready: 'Ready',
  drained: 'Drained',
  stopped: 'Stopped',
  disabled: 'Disabled',
  forced: 'Forced',
  failed: 'Failed',
  error: 'Error',
  cancelled: 'Cancelled',
  canceled: 'Cancelled',
  rejected: 'Rejected',
  superseded: 'Superseded',
  degraded: 'Degraded',
  crashed: 'Crashed',
  activation_failed: 'Activation Failed',
  prepare_failed: 'Prepare Failed',
  timeout: 'Timed Out',
  timed_out: 'Timed Out',
  aborted: 'Aborted',
  pending: 'Pending',
  running: 'Running',
  applying: 'Applying',
  preparing: 'Preparing',
  starting: 'Starting',
  draining: 'Draining',
  in_progress: 'In Progress',
  queued: 'Queued'
}

const props = defineProps({
  compact: { type: Boolean, default: false },
  operations: { type: Array, default: () => [] },
  agents: { type: Array, default: () => [] }
})

const expanded = ref(false)
const statusFilter = ref('all')

watch(statusFilter, () => {
  expanded.value = false
})

function statusCategory(status) {
  const value = String(status || '').trim().toLowerCase()
  if (IN_PROGRESS_STATUSES.has(value)) return 'in_progress'
  if (FAILED_STATUSES.has(value) || /(?:fail|error|crash|timeout|abort)/.test(value)) return 'failed'
  if (SUCCEEDED_STATUSES.has(value)) return 'succeeded'
  return 'in_progress'
}

const sortedOperations = computed(() => [...(props.operations || [])]
  .sort((left, right) => {
    const leftTime = Date.parse(left?.created_at || '') || 0
    const rightTime = Date.parse(right?.created_at || '') || 0
    if (leftTime !== rightTime) return rightTime - leftTime
    return String(right?.id || '').localeCompare(String(left?.id || ''))
  }))

const filterCounts = computed(() => {
  const counts = { all: sortedOperations.value.length, failed: 0, in_progress: 0, succeeded: 0 }
  for (const op of sortedOperations.value) {
    const cat = statusCategory(op?.status)
    counts[cat] += 1
  }
  return counts
})

// Only outcomes that occurred are offered; one outcome needs no filter.
const filterOptions = computed(() => {
  const outcomes = [
    { value: 'failed', label: t('plugins.operations.timeline.filterFailed') },
    { value: 'in_progress', label: t('plugins.operations.timeline.filterInProgress') },
    { value: 'succeeded', label: t('plugins.operations.timeline.filterSucceeded') }
  ].filter(({ value }) => filterCounts.value[value] > 0 || statusFilter.value === value)
  if (outcomes.length < 2) return []
  return [{ value: 'all', label: t('plugins.operations.timeline.filterAll') }, ...outcomes]
    .map((option) => ({ ...option, count: filterCounts.value[option.value], testId: `plugin-operation-filter-${option.value}` }))
})

const filteredOperations = computed(() => {
  if (statusFilter.value === 'all') return sortedOperations.value
  return sortedOperations.value.filter((op) => statusCategory(op?.status) === statusFilter.value)
})

const visibleOperations = computed(() => expanded.value
  ? filteredOperations.value
  : filteredOperations.value.slice(0, COLLAPSED_OPERATION_COUNT))

const hiddenCount = computed(() => Math.max(filteredOperations.value.length - COLLAPSED_OPERATION_COUNT, 0))

function statusTone(status) {
  const category = statusCategory(status)
  if (category === 'failed') return 'danger'
  if (category === 'succeeded') return 'success'
  return 'warning'
}

function actorLabel(actorID) {
  const value = String(actorID || '').trim()
  if (!value || value.toLowerCase() === 'system') return t('plugins.operations.timeline.systemActor')
  return sanitizePluginText(value)
}

function agentDisplayName(rawKey) {
  const en = locale.value === 'en-US'
  const key = String(rawKey || '').trim()
  if (!key) return t('plugins.operations.timeline.unknownNode')
  const slashIndex = key.indexOf('/')
  const agentID = slashIndex > 0 ? key.slice(0, slashIndex).trim() : key
  const instanceSuffix = slashIndex > 0 ? key.slice(slashIndex + 1).trim() : ''
  const baseName = agentID === 'control-plane'
    ? t('plugins.logs.controlPlane')
    : (String((props.agents || []).find((item) => String(item?.id || '').trim() === agentID)?.name || '').trim() || agentID)
  return instanceSuffix ? (en ? `${baseName} (${instanceSuffix})` : `${baseName}（${instanceSuffix}）`) : baseName
}

function agentResultStateLabel(state) {
  const en = locale.value === 'en-US'
  const value = String(state || '').trim().toLowerCase()
  if (!value) return t('plugins.common.unknown')
  const labels = en ? AGENT_RESULT_STATE_LABELS_EN : AGENT_RESULT_STATE_LABELS
  if (Object.hasOwn(labels, value)) return labels[value]
  if (/(?:fail|error)/.test(value)) return en ? 'Failed' : '执行失败'
  if (/crash/.test(value)) return en ? 'Crashed' : '已崩溃'
  return pluginOperationStatusLabel(value)
}

function summarizeAgentResults(agentResults) {
  if (!agentResults || typeof agentResults !== 'object' || Array.isArray(agentResults)) return null
  const entries = Object.entries(agentResults)
  if (!entries.length) return null
  let succeeded = 0
  let failed = 0
  let inProgress = 0
  const items = entries.map(([agentID, raw]) => {
    const rawState = typeof raw === 'string'
      ? raw
      : String(raw?.state || raw?.status || raw?.apply_status || '').trim()
    const category = statusCategory(rawState)
    if (category === 'succeeded') succeeded += 1
    else if (category === 'failed') failed += 1
    else inProgress += 1
    return {
      agentID,
      label: agentDisplayName(agentID),
      stateLabel: agentResultStateLabel(rawState),
      tone: category === 'failed' ? 'danger' : category === 'succeeded' ? 'success' : 'warning'
    }
  })
  return {
    total: entries.length,
    succeeded,
    failed,
    inProgress,
    items
  }
}

function openResults(operation) {
  return (summarizeAgentResults(operation.agent_results)?.items || []).filter((item) => item.tone !== 'success')
}

function formatStamp(value) {
  return formatPanelDateTime(value, '')
}
</script>

<template>
  <div class="plugin-operation-timeline-wrap">
    <BaseSegmented
      v-if="!compact && filterOptions.length"
      v-model="statusFilter"
      class="plugin-operation-timeline__filters"
      size="sm"
      :options="filterOptions"
      :aria-label="t('plugins.operations.timeline.filterAria')"
      data-test="plugin-operation-filter"
    />

    <p v-if="!sortedOperations.length" class="plugin-operation-timeline__empty">{{ t('plugins.operations.timeline.emptyAll') }}</p>
    <div v-else-if="!visibleOperations.length" class="plugin-operation-timeline__empty-filtered">
      <p class="plugin-operation-timeline__empty">{{ t('plugins.operations.timeline.emptyFiltered') }}</p>
      <BaseButton variant="secondary" size="sm" data-test="plugin-operation-filter-reset" @click="statusFilter = 'all'">{{ t('plugins.operations.timeline.viewAll') }}</BaseButton>
    </div>
    <ol v-else class="plugin-operation-timeline">
      <li v-for="operation in visibleOperations" :key="operation.id">
        <div class="plugin-operation-timeline__heading">
          <strong :title="operation.kind">{{ pluginOperationKindLabel(operation.kind) }}</strong>
          <span class="plugin-operation-timeline__status" :data-tone="statusTone(operation.status)" :title="operation.status">{{ pluginOperationStatusLabel(operation.status) }}</span>
          <span class="plugin-operation-timeline__meta">{{ actorLabel(operation.actor_id) }}</span>
          <time :datetime="operation.completed_at || operation.created_at" :title="operation.completed_at || operation.created_at" :data-timezone="panelTimeZone">{{ formatStamp(operation.completed_at || operation.created_at) }}</time>
        </div>
        <p v-if="operation.error" class="plugin-operation-timeline__error">{{ sanitizePluginText(operation.error) }}</p>
        <!-- Nodes that failed or are still working are named right away. -->
        <p v-if="openResults(operation).length" class="plugin-operation-timeline__results" data-test="plugin-operation-open-results">
          <span v-for="item in openResults(operation)" :key="item.agentID" :data-tone="item.tone">{{ item.label }} · {{ item.stateLabel }}</span>
        </p>
        <details v-if="operation.target_revision || summarizeAgentResults(operation.agent_results)" class="plugin-operation-timeline__details">
          <summary>{{ t('plugins.operations.timeline.details') }}</summary>
          <p v-if="operation.target_revision">{{ t('plugins.operations.timeline.revision', { rev: operation.target_revision }) }}</p>
          <template v-if="summarizeAgentResults(operation.agent_results)">
            <div data-test="plugin-operation-agent-summary">
              <p>
                {{ t('plugins.operations.timeline.nodeResultsSummary', { total: summarizeAgentResults(operation.agent_results).total }) }}<template v-if="summarizeAgentResults(operation.agent_results).succeeded">{{ t('plugins.operations.timeline.nodeResultsSucceeded', { count: summarizeAgentResults(operation.agent_results).succeeded }) }}</template><template v-if="summarizeAgentResults(operation.agent_results).failed">{{ t('plugins.operations.timeline.nodeResultsFailed', { count: summarizeAgentResults(operation.agent_results).failed }) }}</template><template v-if="summarizeAgentResults(operation.agent_results).inProgress">{{ t('plugins.operations.timeline.nodeResultsInProgress', { count: summarizeAgentResults(operation.agent_results).inProgress }) }}</template>
              </p>
              <p class="plugin-operation-timeline__results">
                <span v-for="item in summarizeAgentResults(operation.agent_results).items" :key="item.agentID" :data-tone="item.tone">{{ item.label }} · {{ item.stateLabel }}</span>
              </p>
            </div>
            <pre>{{ safePluginJSON(operation.agent_results) }}</pre>
          </template>
        </details>
      </li>
    </ol>
    <button
      v-if="hiddenCount"
      type="button"
      class="plugin-operation-timeline__more"
      :aria-expanded="expanded"
      data-test="plugin-operation-toggle"
      @click="expanded = !expanded"
    >
      {{ expanded
        ? t('plugins.operations.timeline.collapseHistory')
        : t('plugins.operations.timeline.showMoreHistory', { count: hiddenCount }) }}
    </button>
  </div>
</template>

<style scoped>
.plugin-operation-timeline-wrap {
  display: grid;
  gap: var(--space-3);
  min-width: 0;
  font-size: var(--text-sm);
  container: plugin-operations / inline-size;
}

.plugin-operation-timeline__filters { justify-self: start; }
.plugin-operation-timeline { margin: 0; padding: 0; list-style: none; }

.plugin-operation-timeline__empty {
  margin: 0;
  padding: var(--space-5) var(--space-2);
  color: var(--color-text-muted);
  text-align: center;
}

.plugin-operation-timeline__empty-filtered { display: grid; justify-items: center; padding-bottom: var(--space-3); }

.plugin-operation-timeline li {
  display: grid;
  gap: var(--space-1-5);
  min-width: 0;
  padding-block: var(--space-3);
}

.plugin-operation-timeline li:first-child { padding-top: 0; }
.plugin-operation-timeline li + li { border-top: 1px solid var(--color-border-subtle); }

.plugin-operation-timeline__heading {
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  gap: var(--space-0-5) var(--space-3);
  min-width: 0;
}

.plugin-operation-timeline__heading strong { color: var(--color-text-primary); font-size: var(--text-base); font-weight: var(--font-medium); }
.plugin-operation-timeline__status, .plugin-operation-timeline__meta { color: var(--color-text-secondary); }
.plugin-operation-timeline time {
  margin-inline-start: auto;
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  font-variant-numeric: tabular-nums;
}

.plugin-operation-timeline p { margin: 0; color: var(--color-text-secondary); line-height: 1.6; overflow-wrap: anywhere; }
.plugin-operation-timeline .plugin-operation-timeline__error,
.plugin-operation-timeline [data-tone="danger"] { color: var(--color-danger); }
.plugin-operation-timeline [data-tone="warning"] { color: var(--color-warning); }
.plugin-operation-timeline__results { display: flex; flex-wrap: wrap; gap: var(--space-0-5) var(--space-4); }

.plugin-operation-timeline__details summary { width: fit-content; cursor: pointer; color: var(--color-text-tertiary); font-size: var(--text-xs); line-height: 1.7; }
.plugin-operation-timeline__details summary:hover { color: var(--color-primary); }
.plugin-operation-timeline__details[open] summary { margin-bottom: var(--space-1); }

.plugin-operation-timeline__more {
  justify-self: start;
  min-height: 2.25rem;
  padding: 0;
  border: 0;
  background: none;
  color: var(--color-primary);
  font: inherit;
  cursor: pointer;
}

.plugin-operation-timeline__more:hover { text-decoration: underline; text-underline-offset: 3px; }
.plugin-operation-timeline__more:focus-visible { outline: 2px solid var(--color-focus-ring); outline-offset: 2px; }

pre {
  overflow: auto;
  margin: var(--space-2) 0 0;
  padding: var(--space-3);
  border-radius: var(--radius-md);
  background: var(--color-bg-subtle);
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  font-size: var(--text-xs);
}

@container plugin-operations (max-width: 30rem) {
  .plugin-operation-timeline time { margin-inline-start: 0; flex-basis: 100%; }
}
</style>
