<script setup>
import { computed } from 'vue'
import { safePluginJSON, sanitizePluginText } from '../../api/pluginSecurity'
import { formatPanelDateTime, panelTimeZone } from '../../utils/panelDateTime.js'
import { pluginOperationKindLabel, pluginOperationStatusLabel } from '../../utils/pluginOperationLabels.js'
import { useI18n } from '../../i18n'
import BaseBadge from '../base/BaseBadge.vue'
import BaseButton from '../base/BaseButton.vue'
import BaseListCard from '../base/BaseListCard.vue'

const { t } = useI18n()

const props = defineProps({
  statuses: { type: Array, default: () => [] },
  agents: { type: Array, default: () => [] },
  actionable: { type: Boolean, default: false },
  busyAgent: { type: String, default: '' },
  emptyText: { type: String, default: '' }
})
defineEmits(['retry', 'uninstall'])

const resolvedEmptyText = computed(() => props.emptyText || t('plugins.agentStatus.emptyDefault'))

const visibleStatuses = computed(() => {
  const keys = []
  const byTarget = new Map()
  for (const status of props.statuses || []) {
    const key = `${String(status?.instance_id || '').trim()}\u0000${String(status?.agent_id || '').trim()}`
    const current = byTarget.get(key)
    if (!current) keys.push(key)
    if (!current || targetScopePriority(status) >= targetScopePriority(current)) byTarget.set(key, status)
  }
  return keys.map((key) => byTarget.get(key))
})

function targetScopePriority(status) {
  return String(status?.target_scope || '').trim().toLowerCase() === 'pending' ? 1 : 0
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
  const id = String(agentID || '').trim()
  return (props.agents || []).find((item) => String(item?.id || '') === id)
}

function statusValue(status) {
  const agentState = String(agentRecord(status.agent_id)?.status || '').trim().toLowerCase()
  if (status.available === false || ['offline', 'unreachable', 'disconnected'].includes(agentState)) return 'offline'
  const runtimeState = String(status.runtime_state || '').trim().toLowerCase()
  if (isFailureState(runtimeState)) return runtimeState
  const operationStatus = String(status.operation_status || '').trim().toLowerCase()
  if (isFailureState(operationStatus)) return operationStatus
  const applyStatus = String(status.last_apply_status || '').trim().toLowerCase()
  if (isFailureState(applyStatus)) return applyStatus
  if (desiredRevision(status) > (Number(status.current_revision) || 0)) return 'unsynced'
  return runtimeState || String(status.current_state || '').trim().toLowerCase()
}

function isFailureState(value) {
  return ['failed', 'degraded', 'crashed'].includes(value) || /(?:fail|error|crash)/.test(value)
}

function statusTone(status) {
  const value = statusValue(status)
  if (value === 'offline' || isFailureState(value)) return 'danger'
  if (['active', 'ready', 'applied'].includes(value)) return 'success'
  return 'warning'
}

function desiredRevision(status) {
  return Math.max(Number(status.desired_revision) || 0, Number(status.target_revision) || 0)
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
  return status.runtime_state || status.current_state || t('plugins.agentStatus.states.waiting')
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
  <div class="agent-status-table">
    <p v-if="!visibleStatuses.length" class="agent-status-table__empty">{{ resolvedEmptyText }}</p>
    <BaseListCard
      v-for="status in visibleStatuses"
      v-else
      :key="`${status.instance_id}:${status.agent_id}:${status.target_scope}`"
      class="agent-status-card"
      data-test="plugin-agent-execution-status"
      :status="statusTone(status)"
      :clickable="false"
    >
      <template #header-left>
        <strong class="agent-status-card__name">{{ agentLabel(status.agent_id) }}</strong>
        <span class="agent-status-card__face">{{ t('plugins.agentStatus.faceBadge') }}</span>
        <BaseBadge :tone="statusTone(status)" :title="status.runtime_state || undefined" dot>{{ statusLabel(status) }}</BaseBadge>
      </template>
      <template #header-right>
        <span class="agent-status-card__scope" :title="status.target_scope || undefined">
          {{ status.instance_id }} · {{ targetScopeLabel(status.target_scope) }}
        </span>
      </template>

      <dl>
        <div>
          <dt>{{ t('plugins.agentStatus.generation') }}</dt>
          <dd>{{ status.generation_id || t('plugins.agentStatus.generationEmpty') }}</dd>
        </div>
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
          <dt>{{ t('plugins.agentStatus.errorCode') }}</dt>
          <dd>{{ status.runtime_error_code || '—' }}</dd>
        </div>
      </dl>

      <dl
        v-if="runtimeHighlights(status).length"
        class="agent-status-card__summary"
        data-test="plugin-agent-runtime-summary"
      >
        <div
          v-for="item in runtimeHighlights(status)"
          :key="item.key"
          class="agent-status-card__metric"
          :data-tone="item.tone"
        >
          <dt class="visually-hidden">{{ item.label }}</dt>
          <dd>{{ t('plugins.agentStatus.highlights.pair', { label: item.label, value: item.value }) }}</dd>
        </div>
      </dl>

      <p
        v-if="status.last_apply_message"
        class="agent-status-card__message"
        :role="statusTone(status) === 'danger' ? 'alert' : 'status'"
      >
        <strong>{{ t('plugins.agentStatus.messagePrefix') }}</strong>{{ sanitizePluginText(status.last_apply_message) }}
      </p>

      <template #footer>
        <div v-if="actionable" class="agent-status-card__actions">
          <BaseButton
            v-if="canRetry(status)"
            variant="secondary"
            size="sm"
            data-test="plugin-agent-retry"
            :loading="busyAgent === status.agent_id"
            :disabled="busyAgent === status.agent_id"
            @click="$emit('retry', status)"
          >
            {{ busyAgent === status.agent_id ? t('plugins.agentStatus.retrying') : t('plugins.agentStatus.retrySync') }}
          </BaseButton>
          <BaseButton
            variant="danger-soft"
            size="sm"
            data-test="plugin-agent-uninstall"
            :disabled="busyAgent === status.agent_id"
            @click="$emit('uninstall', status)"
          >
            {{ t('plugins.agentStatus.uninstallFace') }}
          </BaseButton>
        </div>
        <details v-if="status.runtime_budget || status.runtime_details" class="agent-status-card__details">
          <summary>{{ t('plugins.agentStatus.rawDetailsSummary') }}</summary>
          <pre>{{ safePluginJSON({ budget: status.runtime_budget, runtime: status.runtime_details }) }}</pre>
        </details>
      </template>
    </BaseListCard>
  </div>
</template>

<style scoped>
.agent-status-table {
  display: grid;
  gap: var(--space-3);
}

.agent-status-table__empty {
  margin: 0;
  padding: 1.25rem 0.5rem;
  color: var(--color-text-muted);
  font-size: var(--text-sm);
  text-align: center;
}

.agent-status-card :deep(.base-list-card__header-left) {
  flex-wrap: wrap;
  min-width: 0;
  flex: 1;
}

.agent-status-card :deep(.base-list-card__footer) {
  display: grid;
  gap: 0.55rem;
  padding-top: 0.55rem;
  border-top: 1px solid var(--color-border-subtle);
}

.agent-status-card__name {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 0.9375rem;
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.agent-status-card__face {
  font-size: var(--text-xs);
  color: var(--color-text-muted);
}

.agent-status-card__scope {
  max-width: 16rem;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--color-text-muted);
  font-size: 0.75rem;
  font-family: var(--font-mono);
}

dl {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(8.5rem, 1fr));
  gap: 0.65rem 0.9rem;
  margin: 0.15rem 0 0;
}

dt {
  color: var(--color-text-tertiary);
  font-size: 0.7rem;
}

dd {
  margin: 0.15rem 0 0;
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  overflow-wrap: anywhere;
}

.agent-status-card__summary {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1-5) var(--space-4);
  margin: var(--space-3) 0 0;
  padding-top: var(--space-2-5);
  border-top: 1px solid var(--color-border-subtle);
}

.agent-status-card__metric {
  display: inline-flex;
  align-items: baseline;
}

.agent-status-card__metric dd {
  margin: 0;
  font-size: var(--text-xs);
  font-variant-numeric: tabular-nums;
  color: var(--color-text-secondary);
}

.agent-status-card__metric[data-tone="danger"] dd {
  color: var(--color-danger);
  font-weight: var(--font-medium);
}

.agent-status-card__metric[data-tone="warning"] dd {
  color: var(--color-warning);
  font-weight: var(--font-medium);
}

.agent-status-card__message {
  margin: 0.25rem 0 0;
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  overflow-wrap: anywhere;
}

.agent-status-card__actions {
  display: flex;
  flex-wrap: wrap;
  gap: 0.5rem;
}

.agent-status-card__details {
  min-width: 0;
}

.agent-status-card__details summary {
  cursor: pointer;
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
}

pre {
  max-height: 14rem;
  overflow: auto;
  margin: 0.55rem 0 0;
  padding: var(--space-3);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-md);
  background: var(--color-bg-subtle);
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  font-size: var(--text-xs);
}
</style>
