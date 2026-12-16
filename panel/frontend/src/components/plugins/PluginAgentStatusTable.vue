<script setup>
import { computed } from 'vue'
import { safePluginJSON, sanitizePluginText } from '../../api/pluginSecurity'
import { formatPanelDateTime, panelTimeZone } from '../../utils/panelDateTime.js'
import { pluginOperationKindLabel, pluginOperationStatusLabel } from '../../utils/pluginOperationLabels.js'
import { locale } from '../../i18n/index.js'
import BaseBadge from '../base/BaseBadge.vue'
import BaseButton from '../base/BaseButton.vue'
import BaseListCard from '../base/BaseListCard.vue'

const props = defineProps({
  statuses: { type: Array, default: () => [] },
  agents: { type: Array, default: () => [] },
  actionable: { type: Boolean, default: false },
  busyAgent: { type: String, default: '' },
  emptyText: { type: String, default: '尚无 Agent 执行面运行状态。' }
})
defineEmits(['retry', 'uninstall'])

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
  const en = locale.value === 'en-US'
  const value = String(scope || '').trim().toLowerCase()
  if (value === 'active') return en ? 'Active' : '当前生效'
  if (value === 'pending') return en ? 'Pending' : '待生效'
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

function statusLabel(status) {
  const value = statusValue(status)
  return {
    offline: 'Agent 离线',
    failed: '执行失败',
    degraded: '执行降级',
    crashed: '执行崩溃',
    activation_failed: '激活失败',
    prepare_failed: '准备失败',
    unsynced: '运行时世代未同步',
    applying: '同步应用中',
    pending: '等待同步',
    active: '执行面就绪',
    ready: '执行面就绪',
    applied: '执行面就绪'
  }[value] || status.runtime_state || status.current_state || '等待执行状态'
}

function syncLabel(status) {
  const value = statusValue(status)
  if (value === 'offline') return 'Agent 离线'
  if (isFailureState(value)) return '同步或启动失败'
  if (desiredRevision(status) > (Number(status.current_revision) || 0)) return '运行时世代未同步'
  if (!String(status.generation_id || '').trim()) return '等待运行时世代'
  return '运行时世代已同步'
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

  const en = locale.value === 'en-US'
  if (budget) {
    const mem = budget.memory_bytes ?? budget.max_memory_bytes
    if (Number.isFinite(Number(mem)) && Number(mem) > 0) {
      items.push({ key: 'budget-mem', label: en ? 'Memory Budget' : '内存预算', value: formatBytes(mem), tone: 'neutral' })
    }
    const cpu = budget.cpu_millis ?? budget.max_cpu_millis
    if (Number.isFinite(Number(cpu)) && Number(cpu) > 0) {
      items.push({ key: 'budget-cpu', label: en ? 'CPU Budget' : 'CPU 预算', value: `${Number(cpu)}m`, tone: 'neutral' })
    }
    if (Number.isFinite(Number(budget.timeout_ms)) && Number(budget.timeout_ms) > 0) {
      items.push({ key: 'budget-timeout', label: en ? 'Timeout Budget' : '超时预算', value: `${Number(budget.timeout_ms)} ms`, tone: 'neutral' })
    }
    if (Number.isFinite(Number(budget.concurrency)) && Number(budget.concurrency) > 0) {
      items.push({ key: 'budget-concurrency', label: en ? 'Concurrency Budget' : '并发预算', value: `${Number(budget.concurrency)}`, tone: 'neutral' })
    }
  }

  if (runtime) {
    if (Number.isFinite(Number(runtime.crash_count))) {
      const crashes = Number(runtime.crash_count)
      items.push({ key: 'runtime-crash', label: en ? 'Crashes' : '崩溃次数', value: en ? `${crashes}` : `${crashes} 次`, tone: crashes > 0 ? 'danger' : 'neutral' })
    }
    if (Number.isFinite(Number(runtime.restart_count))) {
      const restarts = Number(runtime.restart_count)
      items.push({ key: 'runtime-restart', label: en ? 'Restarts' : '重启次数', value: en ? `${restarts}` : `${restarts} 次`, tone: restarts > 0 ? 'warning' : 'neutral' })
    }
    const rss = runtime.memory_bytes ?? runtime.rss_bytes
    if (Number.isFinite(Number(rss)) && Number(rss) > 0) {
      items.push({ key: 'runtime-mem', label: en ? 'Memory Usage' : '内存占用', value: formatBytes(rss), tone: 'neutral' })
    }
    const exitCode = runtime.last_exit_code ?? runtime.exit_code
    if (exitCode !== undefined && exitCode !== null && Number.isFinite(Number(exitCode))) {
      const code = Number(exitCode)
      items.push({ key: 'runtime-exit', label: en ? 'Exit Code' : '退出码', value: String(code), tone: code !== 0 ? 'danger' : 'neutral' })
    }
    if (Number.isFinite(Number(runtime.pid)) && Number(runtime.pid) > 0) {
      items.push({ key: 'runtime-pid', label: en ? 'PID' : '进程号', value: String(Number(runtime.pid)), tone: 'neutral' })
    }
  }

  return items
}
</script>

<template>
  <div class="agent-status-table">
    <p v-if="!visibleStatuses.length" class="agent-status-table__empty">{{ emptyText }}</p>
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
        <BaseBadge tone="primary">Agent 执行面</BaseBadge>
        <BaseBadge :tone="statusTone(status)" :title="status.runtime_state || undefined" dot>{{ statusLabel(status) }}</BaseBadge>
      </template>
      <template #header-right>
        <span class="agent-status-card__scope" :title="status.target_scope || undefined">
          {{ status.instance_id }} · {{ targetScopeLabel(status.target_scope) }}
        </span>
      </template>

      <dl>
        <div>
          <dt>运行时世代</dt>
          <dd>{{ status.generation_id || '尚未生成' }}</dd>
        </div>
        <div>
          <dt>同步状态</dt>
          <dd>{{ syncLabel(status) }}</dd>
        </div>
        <div>
          <dt>配置修订</dt>
          <dd>{{ status.current_revision || 0 }} / {{ desiredRevision(status) }}</dd>
        </div>
        <div>
          <dt>最近操作</dt>
          <dd>{{ operationSummary(status) }}</dd>
        </div>
        <div>
          <dt>最近回报</dt>
          <dd :data-timezone="panelTimeZone">{{ formatPanelDateTime(status.reported_at) }}</dd>
        </div>
        <div>
          <dt>执行面错误码</dt>
          <dd>{{ status.runtime_error_code || '—' }}</dd>
        </div>
      </dl>

      <div
        v-if="runtimeHighlights(status).length"
        class="agent-status-card__summary"
        data-test="plugin-agent-runtime-summary"
      >
        <BaseBadge
          v-for="item in runtimeHighlights(status)"
          :key="item.key"
          :tone="item.tone"
          size="sm"
        >
          {{ locale === 'en-US' ? `${item.label}: ${item.value}` : `${item.label}：${item.value}` }}
        </BaseBadge>
      </div>

      <p
        v-if="status.last_apply_message"
        class="agent-status-card__message"
        :role="statusTone(status) === 'danger' ? 'alert' : 'status'"
      >
        <strong>Agent 执行面：</strong>{{ sanitizePluginText(status.last_apply_message) }}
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
            {{ busyAgent === status.agent_id ? '重试中…' : '重试节点同步' }}
          </BaseButton>
          <BaseButton
            variant="danger-soft"
            size="sm"
            data-test="plugin-agent-uninstall"
            :disabled="busyAgent === status.agent_id"
            @click="$emit('uninstall', status)"
          >
            卸载执行面
          </BaseButton>
        </div>
        <details v-if="status.runtime_budget || status.runtime_details" class="agent-status-card__details">
          <summary>查看脱敏原始详情（预算、崩溃与重试）</summary>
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
  font-weight: 700;
  color: var(--color-text-primary);
}

.agent-status-card__scope {
  max-width: 16rem;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--color-text-muted);
  font-size: 0.75rem;
}

dl {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(8.5rem, 1fr));
  gap: 0.65rem 0.9rem;
  margin: 0.15rem 0 0;
}

dt {
  color: var(--color-text-muted);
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
  gap: 0.4rem;
  margin-top: 0.45rem;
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
  border-radius: var(--radius-md);
  background: var(--color-bg-subtle);
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  font-size: var(--text-xs);
}
</style>
