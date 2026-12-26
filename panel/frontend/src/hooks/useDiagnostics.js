import { computed, unref } from 'vue'
import { useMutation, useQuery } from '@tanstack/vue-query'
import * as api from '../api'
import { messageStore } from '../stores/messages'
import { locale } from '../i18n/index.js'

const TERMINAL_STATES = new Set(['completed', 'failed'])
const ACTIVE_STATES = new Set(['pending', 'dispatched', 'running'])

export function diagnosticFinished(task) {
  return TERMINAL_STATES.has(task?.state)
}

export function useDiagnosticTask(agentId, taskId) {
  const currentAgentId = computed(() => unref(agentId))
  const currentTaskId = computed(() => unref(taskId))

  return useQuery({
    queryKey: ['diagnosticTask', currentAgentId, currentTaskId],
    enabled: computed(() => Boolean(currentAgentId.value && currentTaskId.value)),
    retry: false,
    refetchOnWindowFocus: false,
    refetchOnReconnect: false,
    networkMode: 'always',
    refetchInterval: (query) => {
      if (query.state.status === 'error' || diagnosticFinished(query.state.data?.task)) return false
      return 1200
    },
    queryFn: async ({ queryKey: [, agent, id] }) => {
      const data = await api.fetchAgentTask(agent, id)
      const task = data?.task
      if ((!diagnosticFinished(task) && !ACTIVE_STATES.has(task?.state)) ||
          (task?.id && String(task.id) !== String(id))) {
        throw new Error('Invalid diagnostic task')
      }
      return data
    }
  })
}

export { useDiagnoseService } from './useServices.js'

// @deprecated Rule-era diagnose hooks for the pages F3b deletes
// (RulesPage/L4RulesPage). Diagnostics run per service now
// (POST /services/{id}/diagnose); the agent argument is ignored and the
// response names the entry node (agent_id) that runs the task.
function deprecatedDiagnose(failureTitle) {
  return useMutation({
    mutationFn: (input) => {
      const serviceId = input && typeof input === 'object' ? input.id : input
      return api.diagnoseService(serviceId)
    },
    onError: (error) => {
      messageStore.error(error, failureTitle())
    }
  })
}

/** @deprecated Use useDiagnoseService. Removed by F3b. */
export function useDiagnoseRule() {
  return deprecatedDiagnose(() => (locale.value === 'en-US' ? 'Failed to start HTTP diagnostics' : '启动 HTTP 诊断失败'))
}

/** @deprecated Use useDiagnoseService. Removed by F3b. */
export function useDiagnoseL4Rule() {
  return deprecatedDiagnose(() => (locale.value === 'en-US' ? 'Failed to start L4 diagnostics' : '启动 L4 诊断失败'))
}

export function diagnosticStateLabel(state) {
  if (locale.value === 'en-US') {
    return {
      pending: 'Queued',
      dispatched: 'Dispatched',
      running: 'Running',
      completed: 'Completed',
      failed: 'Failed'
    }[state] || 'Processing'
  }
  return {
    pending: '等待派发',
    dispatched: '已派发',
    running: '诊断中',
    completed: '已完成',
    failed: '失败'
  }[state] || '处理中'
}

export function diagnosticStateTone(state) {
  return {
    completed: 'success',
    failed: 'danger',
    pending: 'muted',
    dispatched: 'info',
    running: 'info'
  }[state] || 'muted'
}
