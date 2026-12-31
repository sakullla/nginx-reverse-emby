<template>
  <aside v-if="visibleOperations.length" class="operation-list" :aria-label="t('plugins.operations.listAria')">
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
    :cancel-text="t('plugins.common.cancel')"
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
import { useQueries } from '@tanstack/vue-query'
import * as api from '../../api'
import { useAgentOptionsByIds } from '../../hooks/useAgentOptions'
import { useOperationsStore } from '../../stores/operations'
import { messageStore } from '../../stores/messages'
import { useI18n } from '../../i18n'
import ConfirmDialog from '../base/ConfirmDialog.vue'
import OperationStatus from './OperationStatus.vue'

const { t } = useI18n()

const props = defineProps({
  agentId: { type: String, default: '' },
  inlineServiceId: { type: String, default: '' }
})

const store = useOperationsStore()
const operations = store.operations
// Agent data is only loaded for the operations a banner shows (at most
// VISIBLE_OPERATIONS; no full /agents list): their names through one
// /agents/options?ids= request, and the applied revision of their targets
// through GET /agents/{id} to drop operations a newer revision superseded.
// The revision lookups are bounded by MAX_REVISION_LOOKUPS distinct nodes
// whatever the number of stored operations or targets; an operation whose
// targets do not fit is not auto-cleared (it can still be dismissed).
// Only unfinished operations are polled; failed or degraded ones (restored
// from localStorage) are checked once.
const VISIBLE_OPERATIONS = 5
const MAX_REVISION_LOOKUPS = 4
const REVISION_POLL_MS = 10_000

function isShownOperation(operation) {
  // OperationTracker keeps polling this revision even when its service page
  // already reports progress. Failed, degraded and draining operations stay.
  if (props.inlineServiceId && operation.service_id === props.inlineServiceId &&
    ['pending', 'applying'].includes(operation.ui_status) && !operation.error_code && !operation.error_message) return false
  if (operation.terminal && !['failed', 'degraded'].includes(operation.ui_status)) return false
  return !(operation.ui_status === 'draining' && operation.completed_at)
}

function operationTargetIds(list) {
  const ids = new Set()
  for (const operation of list || []) {
    const own = String(operation?.agent_id || '').trim()
    if (own) ids.add(own)
    for (const target of operation?.agents || []) {
      const id = String(target?.agent_id || '').trim()
      if (id) ids.add(id)
    }
  }
  return [...ids].sort()
}
const visibleOperations = computed(() => operations.value
  .filter(matchesSelectedAgent)
  .filter(isShownOperation)
  .slice(0, VISIBLE_OPERATIONS))
const targetIds = computed(() => operationTargetIds(visibleOperations.value))
// Distinct nodes whose revision is looked up, operation by operation (all of
// an operation's targets or none), within MAX_REVISION_LOOKUPS.
const revisionTargets = computed(() => {
  const polled = new Set()
  const once = new Set()
  for (const operation of visibleOperations.value) {
    const ids = operationTargetIds([operation])
    const added = ids.filter((id) => !polled.has(id) && !once.has(id))
    if (!ids.length || polled.size + once.size + added.length > MAX_REVISION_LOOKUPS) continue
    for (const id of ids) {
      if (!operation.terminal) {
        polled.add(id)
        once.delete(id)
      } else if (!polled.has(id)) {
        once.add(id)
      }
    }
  }
  return [
    ...[...polled].sort().map((id) => ({ id, poll: true })),
    ...[...once].sort().map((id) => ({ id, poll: false }))
  ]
})
const namesQuery = useAgentOptionsByIds(targetIds)
const revisionQueries = useQueries({
  queries: computed(() => revisionTargets.value.map(({ id, poll }) => ({
    queryKey: ['agents', 'detail', id],
    queryFn: () => api.fetchAgent(id),
    refetchInterval: poll ? REVISION_POLL_MS : false,
    staleTime: poll ? 0 : Infinity,
    retry: false,
    shallow: true
  })))
})
const trackedAgents = computed(() => (revisionQueries.value || []).map((query) => query.data).filter(Boolean))
watch(trackedAgents, (agents) => {
  if (agents.length) store.reconcileAppliedAgents(agents)
}, { immediate: true })
const agentNameById = computed(() => {
  const names = new Map()
  for (const agent of [...(namesQuery.data.value?.items || []), ...trackedAgents.value]) {
    const id = String(agent?.id || '').trim()
    const name = String(agent?.name || '').trim()
    if (id && name) names.set(id, name)
  }
  return names
})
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
    return { title: t('plugins.operations.confirm.defaultTitle'), message: '', detail: '', confirmText: t('plugins.common.confirm'), tone: 'primary' }
  }
  const targetLabel = action.targetLabel
  if (action.type === 'retry') {
    return {
      title: t('plugins.operations.confirm.retryTitle'),
      message: targetLabel
        ? t('plugins.operations.confirm.retryMessageNode', { node: targetLabel })
        : t('plugins.operations.confirm.retryMessageAll'),
      detail: targetLabel ? t('plugins.operations.confirm.targetNodeDetail', { node: targetLabel }) : '',
      confirmText: t('plugins.operations.confirm.retryConfirm'),
      tone: 'primary'
    }
  }
  return {
    title: t('plugins.operations.confirm.rollbackTitle'),
    message: targetLabel
      ? t('plugins.operations.confirm.rollbackMessageNode', { node: targetLabel })
      : t('plugins.operations.confirm.rollbackMessageAll'),
    detail: targetLabel ? t('plugins.operations.confirm.targetNodeDetail', { node: targetLabel }) : '',
    confirmText: t('plugins.operations.confirm.rollbackConfirm'),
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
    const fallbackMessage = type === 'retry'
      ? t('plugins.operations.confirm.retryFailed')
      : t('plugins.operations.confirm.rollbackFailed')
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
    messageStore.error(error.message || t('plugins.operations.confirm.dismissFailed'))
  } finally {
    busyID.value = ''
  }
}
</script>

<style scoped>
.operation-list { display: grid; gap: 0.5rem; margin-bottom: 1rem; }
</style>
