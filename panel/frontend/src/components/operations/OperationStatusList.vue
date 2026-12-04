<template>
  <aside v-if="visibleOperations.length" class="operation-list" aria-label="配置生效状态">
    <OperationStatus
      v-for="operation in visibleOperations"
      :key="operation.operation_id"
      :operation="operation"
      :busy="busyID === operation.operation_id"
      :agent-name-by-id="agentNameById"
      @retry="requestRetry"
      @rollback="requestRollback"
      @dismiss="dismiss"
    />
  </aside>

  <ConfirmDialog
    v-model="confirmOpen"
    :title="confirmCopy.title"
    :message="confirmCopy.message"
    :detail="confirmCopy.detail"
    :confirm-text="confirmCopy.confirmText"
    cancel-text="取消"
    :tone="confirmCopy.tone"
    :loading="Boolean(busyID)"
    :error="confirmError"
    data-test="operation-confirm-dialog"
    @confirm="confirmPendingAction"
    @cancel="cancelPendingAction"
  />
</template>

<script setup>
import { computed, ref, watch } from 'vue'
import { useAgents } from '../../hooks/useAgents'
import { useOperationsStore } from '../../stores/operations'
import { messageStore } from '../../stores/messages'
import ConfirmDialog from '../base/ConfirmDialog.vue'
import OperationStatus from './OperationStatus.vue'

const props = defineProps({
  agentId: { type: String, default: '' }
})

const store = useOperationsStore()
const operations = store.operations
const { data: agentsData } = useAgents()
watch([() => agentsData.value, operations], ([agents]) => {
  store.reconcileAppliedAgents(agents || [])
}, { immediate: true, deep: true })
const agentNameById = computed(() => {
  const names = new Map()
  for (const agent of agentsData.value || []) {
    const id = String(agent?.id || '').trim()
    const name = String(agent?.name || '').trim()
    if (id && name) names.set(id, name)
  }
  return names
})
const visibleOperations = computed(() => operations.value
  .filter(matchesSelectedAgent)
  .filter((operation) => !operation.terminal || ['failed', 'degraded'].includes(operation.ui_status))
  .filter((operation) => !(operation.ui_status === 'draining' && operation.completed_at))
  .slice(0, 5))
const busyID = ref('')
const pendingAction = ref(null)
const confirmError = ref('')

const confirmOpen = computed({
  get: () => Boolean(pendingAction.value),
  set: (value) => {
    if (!value && !busyID.value) {
      pendingAction.value = null
      confirmError.value = ''
    }
  }
})

function resolveTargetLabel(target) {
  const agentID = String(target?.agentID || '').trim()
  if (!agentID) return ''
  return agentNameById.value.get(agentID) || agentID
}

const confirmCopy = computed(() => {
  const action = pendingAction.value
  if (!action) {
    return { title: '确认操作', message: '', detail: '', confirmText: '确认', tone: 'primary' }
  }
  const targetLabel = action.targetLabel
  if (action.type === 'retry') {
    return {
      title: '确认重试配置下发',
      message: targetLabel
        ? `将重新向节点「${targetLabel}」下发最新配置，确认继续？`
        : '将重新下发本次配置变更，确认继续？',
      detail: targetLabel ? `目标节点：${targetLabel}` : '',
      confirmText: '确认重试',
      tone: 'primary'
    }
  }
  return {
    title: '确认回滚到上次可用配置',
    message: targetLabel
      ? `将把节点「${targetLabel}」恢复到上次可用配置，确认继续？`
      : '将恢复到上次可用配置，确认继续？',
    detail: targetLabel ? `目标节点：${targetLabel}` : '',
    confirmText: '确认回滚',
    tone: 'danger'
  }
})

function matchesSelectedAgent(operation) {
  const selectedAgentID = String(props.agentId || '').trim()
  if (!selectedAgentID) return true
  if (String(operation.agent_id || '') === selectedAgentID) return true
  return operation.agents?.some((agent) => String(agent?.agent_id || '') === selectedAgentID) || false
}

function requestRetry(target) {
  if (busyID.value) return
  confirmError.value = ''
  pendingAction.value = {
    type: 'retry',
    target,
    targetLabel: resolveTargetLabel(target)
  }
}

function requestRollback(target) {
  if (busyID.value) return
  confirmError.value = ''
  pendingAction.value = {
    type: 'rollback',
    target,
    targetLabel: resolveTargetLabel(target)
  }
}

function cancelPendingAction() {
  if (busyID.value) return
  pendingAction.value = null
  confirmError.value = ''
}

async function confirmPendingAction() {
  const action = pendingAction.value
  if (!action || busyID.value) return
  const { type, target } = action
  busyID.value = target.operationID
  confirmError.value = ''
  try {
    if (type === 'retry') {
      await store.retry(target.operationID, target.agentID)
    } else {
      await store.rollback(target.operationID, target.agentID)
    }
    pendingAction.value = null
  } catch (error) {
    const fallbackMessage = type === 'retry' ? '重试失败' : '回滚失败'
    const message = error?.message || fallbackMessage
    confirmError.value = message
    messageStore.error(message)
  } finally {
    busyID.value = ''
  }
}

async function dismiss(operationID) {
  busyID.value = operationID
  try {
    await store.dismiss(operationID)
  } catch (error) {
    messageStore.error(error.message || '隐藏提示失败')
  } finally {
    busyID.value = ''
  }
}
</script>

<style scoped>
.operation-list { display: grid; gap: 0.5rem; margin-bottom: 1rem; }
</style>
