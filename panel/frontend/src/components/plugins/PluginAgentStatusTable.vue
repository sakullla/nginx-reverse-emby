<script setup>
import { computed, reactive, ref, useId, watch } from 'vue'
import { safePluginJSON, sanitizePluginText } from '../../api/pluginSecurity'
import { formatPanelDateTime, panelTimeZone } from '../../utils/panelDateTime.js'
import { pluginOperationKindLabel, pluginOperationStatusLabel } from '../../utils/pluginOperationLabels.js'
import { useI18n } from '../../i18n'
import { desiredRevision, executionGroup, executionState, executionTone, isFailureState, uniqueAgentStatuses } from './pluginAgentStatus.js'
import BaseBadge from '../base/BaseBadge.vue'
import FilterToolbar from '../base/FilterToolbar.vue'
import ListPagination from '../common/ListPagination.vue'
import BaseActionMenu from '../base/BaseActionMenu.vue'
import BaseButton from '../base/BaseButton.vue'

const { t } = useI18n()

const props = defineProps({
  statuses: { type: Array, default: () => [] },
  agents: { type: Array, default: () => [] },
  actionable: { type: Boolean, default: false },
  busyAgent: { type: String, default: '' },
  showLogs: { type: Boolean, default: false },
  emptyText: { type: String, default: '' }
})
const emit = defineEmits(['retry', 'uninstall', 'logs'])
const filter = defineModel('filter', { type: String, default: 'all' })

const resolvedEmptyText = computed(() => props.emptyText || t('plugins.agentStatus.emptyDefault'))

const PAGE_SIZE = 20
const page = ref(1)
const root = ref(null)
const query = ref('')
const agentMap = computed(() => new Map(props.agents.map(agent => [String(agent.id || '').trim(), agent])))
const visibleStatuses = computed(() => {
  const groups = { issue: [], waiting: [], ready: [] }
  for (const status of uniqueAgentStatuses(props.statuses)) groups[statusGroup(status)].push(status)
  return [...groups.issue, ...groups.waiting, ...groups.ready]
})
const matched = computed(() => {
  const needle = query.value.trim().toLowerCase()
  if (!needle) return visibleStatuses.value
  return visibleStatuses.value.filter(status => [
    agentLabel(status.agent_id), status.agent_id, status.instance_id, status.generation_id,
    statusLabel(status), status.runtime_error_code, sanitizePluginText(status.last_apply_message)
  ].join(' ').toLowerCase().includes(needle))
})
const filters = computed(() => {
  const items = matched.value
  const count = group => items.filter(status => statusGroup(status) === group).length
  const options = [
    { value: 'issues', label: t('plugins.agentStatus.failures'), count: count('issue') },
    { value: 'pending', label: t('plugins.agentStatus.waiting'), count: count('waiting') }
  ].filter(option => option.count || option.value === filter.value)
  if (!options.length) return []
  return [{ value: 'all', label: t('plugins.common.all'), count: items.length }, ...options]
})
const matches = computed(() => {
  if (filter.value === 'issues') return matched.value.filter(status => statusGroup(status) === 'issue')
  if (filter.value === 'pending') return matched.value.filter(status => statusGroup(status) === 'waiting')
  return matched.value
})
const lastPage = computed(() => Math.max(1, Math.ceil(matches.value.length / PAGE_SIZE)))
const rows = computed(() => matches.value.slice((page.value - 1) * PAGE_SIZE, page.value * PAGE_SIZE))
const showFilters = computed(() => visibleStatuses.value.length > 1 || query.value || filter.value !== 'all')

watch([query, filter], () => { page.value = 1 })
watch(lastPage, max => { page.value = Math.min(page.value, max) })

function changePage(next) {
  page.value = next
  root.value?.scrollIntoView?.({ block: 'start' })
}

function clearFilters() {
  query.value = ''
  filter.value = 'all'
}

const listId = `plugin-agent-status-${useId()}`
const expanded = reactive(new Set())
const showsInstance = computed(() => new Set(visibleStatuses.value.map((status) => status.instance_id)).size > 1)

function rowKey(status) {
  return `${status.instance_id}:${status.agent_id}`
}

function toggle(status) {
  const key = rowKey(status)
  if (!expanded.delete(key)) expanded.add(key)
}

function menuItems(status) {
  return [{ id: 'uninstall', label: t('plugins.agentStatus.uninstallFace'), tone: 'danger', disabled: props.busyAgent === status.agent_id }]
}

// Technical values stay in the details, crashes and bad exits do not.
function runtimeProblems(status) {
  return runtimeHighlights(status).filter((item) => item.tone === 'danger')
}

function hasProblem(status) {
  return Boolean(status.runtime_error_code) || (statusGroup(status) !== 'ready' && Boolean(status.last_apply_message))
}

function targetScopeLabel(scope) {
  const value = String(scope || '').trim().toLowerCase()
  if (value === 'active') return t('plugins.agentStatus.scopeActive')
  if (value === 'pending') return t('plugins.agentStatus.scopePending')
  return sanitizePluginText(scope) || '—'
}

function agentLabel(agentID) {
  const id = String(agentID || '').trim()
  const agent = agentRecord(id)
  const name = String(agent?.name || '').trim()
  return name || id
}

function agentRecord(agentID) {
  return agentMap.value.get(String(agentID || '').trim())
}

function statusValue(status) {
  return executionState(status, agentRecord(status.agent_id))
}

function statusGroup(status) {
  return executionGroup(statusValue(status))
}

function statusTone(status) {
  return executionTone(statusValue(status))
}

function canRetry(status) {
  const value = statusValue(status)
  return isFailureState(value) && desiredRevision(status)
}

const KNOWN_STATES = new Set([
  'offline', 'failed', 'degraded', 'crashed', 'activation_failed', 'prepare_failed',
  'unsynced', 'applying', 'pending', 'active', 'ready', 'applied'
])

function statusLabel(status) {
  const value = statusValue(status)
  if (KNOWN_STATES.has(value)) return t(`plugins.agentStatus.states.${value}`)
  return sanitizePluginText(status.runtime_state || status.current_state) || t('plugins.agentStatus.states.waiting')
}

function syncLabel(status) {
  const value = statusValue(status)
  if (value === 'offline') return t('plugins.agentStatus.sync.offline')
  if (isFailureState(value)) return t('plugins.agentStatus.sync.failed')
  if (desiredRevision(status) > (Number(status.current_revision) || 0)) return t('plugins.agentStatus.sync.unsynced')
  if (!String(status.generation_id || '').trim()) return t('plugins.agentStatus.sync.waitingGen')
  return t('plugins.agentStatus.sync.synced')
}

function operationSummary(status) {
  const kind = status?.operation_kind ? pluginOperationKindLabel(status.operation_kind) : '—'
  const opStatus = status?.operation_status ? pluginOperationStatusLabel(status.operation_status) : '—'
  return `${kind} · ${opStatus}`
}

function formatBytes(value) {
  const size = Number(value)
  if (!Number.isFinite(size) || size < 0) return ''
  if (size >= 1024 ** 3) return `${(size / 1024 ** 3).toFixed(1)} GiB`
  if (size >= 1024 ** 2) return `${(size / 1024 ** 2).toFixed(1)} MiB`
  if (size >= 1024) return `${(size / 1024).toFixed(1)} KiB`
  return `${size} B`
}

function runtimeHighlights(status) {
  const items = []
  const budget = status?.runtime_budget && typeof status.runtime_budget === 'object' ? status.runtime_budget : null
  const runtime = status?.runtime_details && typeof status.runtime_details === 'object' ? status.runtime_details : null

  if (budget) {
    const mem = budget.memory_bytes ?? budget.max_memory_bytes
    if (Number.isFinite(Number(mem)) && Number(mem) > 0) {
      items.push({ key: 'budget-mem', label: t('plugins.agentStatus.highlights.memoryBudget'), value: formatBytes(mem), tone: 'neutral' })
    }
    const cpu = budget.cpu_millis ?? budget.max_cpu_millis
    if (Number.isFinite(Number(cpu)) && Number(cpu) > 0) {
      items.push({ key: 'budget-cpu', label: t('plugins.agentStatus.highlights.cpuBudget'), value: `${Number(cpu)}m`, tone: 'neutral' })
    }
    if (Number.isFinite(Number(budget.timeout_ms)) && Number(budget.timeout_ms) > 0) {
      items.push({ key: 'budget-timeout', label: t('plugins.agentStatus.highlights.timeoutBudget'), value: `${Number(budget.timeout_ms)} ms`, tone: 'neutral' })
    }
    if (Number.isFinite(Number(budget.concurrency)) && Number(budget.concurrency) > 0) {
      items.push({ key: 'budget-concurrency', label: t('plugins.agentStatus.highlights.concurrencyBudget'), value: `${Number(budget.concurrency)}`, tone: 'neutral' })
    }
  }

  if (runtime) {
    if (Number.isFinite(Number(runtime.crash_count))) {
      const crashes = Number(runtime.crash_count)
      items.push({ key: 'runtime-crash', label: t('plugins.agentStatus.highlights.crashes'), value: t('plugins.agentStatus.highlights.timesUnit', { count: crashes }), tone: crashes > 0 ? 'danger' : 'neutral' })
    }
    if (Number.isFinite(Number(runtime.restart_count))) {
      const restarts = Number(runtime.restart_count)
      items.push({ key: 'runtime-restart', label: t('plugins.agentStatus.highlights.restarts'), value: t('plugins.agentStatus.highlights.timesUnit', { count: restarts }), tone: restarts > 0 ? 'warning' : 'neutral' })
    }
    const rss = runtime.memory_bytes ?? runtime.rss_bytes
    if (Number.isFinite(Number(rss)) && Number(rss) > 0) {
      items.push({ key: 'runtime-mem', label: t('plugins.agentStatus.highlights.memoryUsage'), value: formatBytes(rss), tone: 'neutral' })
    }
    const exitCode = runtime.last_exit_code ?? runtime.exit_code
    if (exitCode !== undefined && exitCode !== null && Number.isFinite(Number(exitCode))) {
      const code = Number(exitCode)
      items.push({ key: 'runtime-exit', label: t('plugins.agentStatus.highlights.exitCode'), value: String(code), tone: code !== 0 ? 'danger' : 'neutral' })
    }
    if (Number.isFinite(Number(runtime.pid)) && Number(runtime.pid) > 0) {
      items.push({ key: 'runtime-pid', label: t('plugins.agentStatus.highlights.pid'), value: String(Number(runtime.pid)), tone: 'neutral' })
    }
  }

  return items
}
</script>

<template>
  <div ref="root" class="agent-status-table">
    <FilterToolbar
      v-if="showFilters"
      v-model:search="query"
      v-model:segment="filter"
      compact
      :segments="filters"
      :segment-label="t('plugins.agentStatus.filterLabel')"
      :search-label="t('plugins.agentStatus.search')"
      :search-placeholder="t('plugins.agentStatus.search')"
      data-test="plugin-agent-filters"
    />
    <p v-if="!visibleStatuses.length" class="agent-status-table__empty">{{ resolvedEmptyText }}</p>
    <div v-else-if="!matches.length" class="agent-status-table__empty">
      <p role="status">{{ t('plugins.agentStatus.noMatch') }}</p>
      <BaseButton variant="secondary" size="sm" @click="clearFilters">{{ t('plugins.agentStatus.viewAll') }}</BaseButton>
    </div>
    <ul v-else class="agent-status-list">
      <li
        v-for="(status, index) in rows"
        :key="rowKey(status)"
        class="agent-status"
        :data-severity="statusTone(status)"
        data-test="plugin-agent-execution-status"
      >
        <div class="agent-status__row">
          <button
            type="button"
            class="agent-status__toggle"
            :aria-expanded="expanded.has(rowKey(status)) ? 'true' : 'false'"
            :aria-controls="`${listId}-${index}`"
            :title="t('plugins.agentStatus.detailsToggle')"
            data-test="plugin-agent-details-toggle"
            @click="toggle(status)"
          >
            <span class="i-ph-caret-right agent-status__caret" aria-hidden="true"></span>
            <strong class="agent-status__name">{{ agentLabel(status.agent_id) }}</strong>
          </button>
          <BaseBadge class="agent-status__state" :tone="statusTone(status)" :data-tone="statusTone(status)" dot>{{ statusLabel(status) }}</BaseBadge>
          <span v-if="showsInstance" class="agent-status__instance">{{ status.instance_id }}</span>
          <span v-for="item in runtimeProblems(status)" :key="item.key" class="agent-status__state" data-tone="danger">
            {{ item.label }} {{ item.value }}
          </span>
          <div v-if="actionable || showLogs" class="agent-status__actions">
            <BaseButton
              v-if="showLogs && status.agent_id && status.instance_id"
              variant="ghost"
              size="sm"
              class="agent-status__logs"
              :aria-label="t('plugins.agentStatus.openLogs', { name: agentLabel(status.agent_id) })"
              :title="t('plugins.agentStatus.viewLogs')"
              data-test="plugin-agent-logs"
              @click="emit('logs', status)"
            >
              <span class="i-ph-scroll" aria-hidden="true"></span>
              <span>{{ t('plugins.agentStatus.viewLogs') }}</span>
            </BaseButton>
            <BaseButton
              v-if="actionable && canRetry(status)"
              variant="secondary"
              size="sm"
              data-test="plugin-agent-retry"
              :loading="busyAgent === status.agent_id"
              :disabled="busyAgent === status.agent_id"
              @click="emit('retry', status)"
            >
              {{ busyAgent === status.agent_id ? t('plugins.agentStatus.retrying') : t('plugins.agentStatus.retrySync') }}
            </BaseButton>
            <BaseActionMenu v-if="actionable" :items="menuItems(status)" data-test="plugin-agent-menu" @select="emit('uninstall', status)" />
          </div>
        </div>

        <p
          v-if="hasProblem(status)"
          class="agent-status__problem"
          :data-tone="statusTone(status)"
          :role="statusGroup(status) === 'issue' ? 'alert' : 'status'"
          data-test="plugin-agent-problem"
        >
          <code v-if="status.runtime_error_code">{{ status.runtime_error_code }}</code>
          {{ sanitizePluginText(status.last_apply_message) }}
        </p>

        <div v-show="expanded.has(rowKey(status))" :id="`${listId}-${index}`" class="agent-status__details" data-test="plugin-agent-details">
          <dl>
            <div>
              <dt>{{ t('plugins.agentStatus.syncStatus') }}</dt>
              <dd>{{ syncLabel(status) }}</dd>
            </div>
            <div>
              <dt>{{ t('plugins.agentStatus.configRevision') }}</dt>
              <dd>{{ status.current_revision || 0 }} / {{ desiredRevision(status) }}</dd>
            </div>
            <div>
              <dt>{{ t('plugins.agentStatus.recentOperation') }}</dt>
              <dd>{{ operationSummary(status) }}</dd>
            </div>
            <div>
              <dt>{{ t('plugins.agentStatus.lastReported') }}</dt>
              <dd :data-timezone="panelTimeZone">{{ formatPanelDateTime(status.reported_at) }}</dd>
            </div>
            <div>
              <dt>{{ t('plugins.agentStatus.generation') }}</dt>
              <dd>{{ status.generation_id || t('plugins.agentStatus.generationEmpty') }}</dd>
            </div>
            <div>
              <dt>{{ t('plugins.agentStatus.instance') }}</dt>
              <dd :title="status.target_scope || undefined">{{ status.instance_id }} · {{ targetScopeLabel(status.target_scope) }}</dd>
            </div>
          </dl>
          <dl v-if="runtimeHighlights(status).length" data-test="plugin-agent-runtime-summary">
            <div v-for="item in runtimeHighlights(status)" :key="item.key" :data-tone="item.tone">
              <dt>{{ item.label }}</dt>
              <dd>{{ item.value }}</dd>
            </div>
          </dl>
          <p v-if="status.last_apply_message && !hasProblem(status)">{{ sanitizePluginText(status.last_apply_message) }}</p>
          <details v-if="status.runtime_budget || status.runtime_details">
            <summary>{{ t('plugins.agentStatus.rawDetailsSummary') }}</summary>
            <pre>{{ safePluginJSON({ budget: status.runtime_budget, runtime: status.runtime_details }) }}</pre>
          </details>
        </div>
      </li>
    </ul>
    <ListPagination
      v-if="matches.length > PAGE_SIZE"
      :page="page"
      :page-size="PAGE_SIZE"
      :total="matches.length"
      test-prefix="plugin-agent"
      @update:page="changePage"
    />
  </div>
</template>

<style scoped>
.agent-status-table {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-3);
  scroll-margin-top: 4.5rem;
  container: plugin-agent / inline-size;
}
.agent-status-table__empty {
  margin: 0;
  padding: var(--space-5) var(--space-2);
  color: var(--color-text-muted);
  font-size: var(--text-sm);
  text-align: center;
}

.agent-status-list {
  margin: 0;
  padding: 0;
  list-style: none;
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-xl);
  box-shadow: none;
}
.agent-status { padding: var(--space-2-5) var(--space-4); font-size: var(--text-sm); min-width: 0; }
.agent-status:first-child { border-start-start-radius: inherit; border-start-end-radius: inherit; }
.agent-status:last-child { border-end-start-radius: inherit; border-end-end-radius: inherit; }
.agent-status[data-severity="danger"] { box-shadow: inset 3px 0 var(--color-danger-mark); }
.agent-status[data-severity="warning"] { box-shadow: inset 3px 0 var(--color-warning-mark); }
.agent-status__logs > span:first-child { font-size: 1.0625rem; }
.agent-status__toggle { flex: 0 1 28%; }

.agent-status + .agent-status { border-top: 1px solid var(--color-border-subtle); }

.agent-status__row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1) var(--space-4);
  min-height: 2.5rem;
}

.agent-status__toggle {
  display: inline-flex;
  align-items: center;
  gap: var(--space-2);
  min-width: 0;
  max-width: 100%;
  min-height: 2.25rem;
  padding: 0;
  border: 0;
  background: none;
  color: var(--color-text-primary);
  font: inherit;
  text-align: start;
  cursor: pointer;
}

.agent-status__toggle:hover { color: var(--color-primary); }
.agent-status__toggle:focus-visible { outline: 2px solid var(--color-focus-ring); outline-offset: 2px; border-radius: var(--radius-xs); }
.agent-status__caret { flex: none; color: var(--color-text-tertiary); transition: transform var(--duration-fast) var(--ease-default); }
.agent-status__toggle[aria-expanded="true"] .agent-status__caret { transform: rotate(90deg); }
.agent-status__name { min-width: 0; overflow-wrap: break-word; word-break: normal; font-size: var(--text-base); font-weight: var(--font-medium); }
.agent-status__state { min-width: 0; max-width: 100%; white-space: normal; overflow-wrap: break-word; word-break: normal; }
.agent-status__instance { color: var(--color-text-secondary); }
.agent-status__instance { min-width: 0; max-width: 100%; font-family: var(--font-mono); font-size: var(--text-xs); overflow-wrap: break-word; word-break: normal; }
.agent-status__actions { display: flex; align-items: center; gap: var(--space-1); margin-inline-start: auto; }

[data-tone="warning"] { color: var(--color-warning-text); }
[data-tone="danger"] { color: var(--color-danger-text); }
[data-tone="info"] { color: var(--color-info-text); }

.agent-status__problem, .agent-status__details { margin: 0 0 var(--space-2); padding-inline-start: 1.5rem; }
.agent-status__problem { line-height: 1.6; overflow-wrap: break-word; word-break: normal; }
.agent-status__problem code { margin-inline-end: var(--space-2); font-family: var(--font-mono); font-size: var(--text-xs); }

.agent-status__details {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-4);
  margin: var(--space-2) 0 0;
  padding: var(--space-3);
  background: var(--color-bg-subtle);
  border-radius: var(--radius-md);
}
.agent-status__details p { margin: 0; color: var(--color-text-secondary); overflow-wrap: break-word; word-break: normal; }
.agent-status__details dl {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(min(100%, 8rem), 1fr));
  gap: var(--space-3) var(--space-4);
  margin: 0;
}
.agent-status__details dl > div { min-width: 0; }

.agent-status__details dt { color: var(--color-text-tertiary); font-size: var(--text-xs); }
.agent-status__details dd { min-width: 0; margin: var(--space-0-5) 0 0; overflow-wrap: break-word; word-break: normal; font-variant-numeric: tabular-nums; }
.agent-status__details summary { width: fit-content; cursor: pointer; color: var(--color-text-secondary); }

pre {
  max-height: 14rem;
  overflow: auto;
  margin: var(--space-2) 0 0;
  padding: var(--space-3);
  border-radius: var(--radius-md);
  background: var(--color-bg-sunken);
  white-space: pre-wrap;
  overflow-wrap: break-word;
  word-break: normal;
  font-size: var(--text-xs);
}
@container plugin-agent (max-width: 680px) {
  .agent-status { padding-inline: var(--space-3); }
  .agent-status__row { column-gap: var(--space-2); }
  .agent-status__toggle { flex: 0 1 auto; }
  .agent-status__logs > span:last-child { display: none; }
  .agent-status__logs { padding-inline: var(--space-2); }
  .agent-status__actions { gap: var(--space-1); }
}
</style>
