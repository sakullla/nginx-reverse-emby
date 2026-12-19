import { useQuery, useMutation, useQueryClient } from '@tanstack/vue-query'
import * as api from '../api'
import { useAuthState } from '../context/useAuthState'
import { messageStore } from '../stores/messages'
import { mergeFetchedAgents } from '../utils/agentMonitor'
import { AGENT_OPTIONS_QUERY_KEY } from './useAgentOptions'

function invalidateAgentQueries(qc) {
  qc.invalidateQueries({ queryKey: ['agents'] })
  qc.invalidateQueries({ queryKey: [AGENT_OPTIONS_QUERY_KEY] })
}

/**
 * Full agent list (GET /agents), polled every 10s while mounted. Only pages
 * that really need every node use it; lists use useAgentsPage and pickers
 * useAgentOptions. The shell no longer mounts it app-wide.
 */
export function useAgents() {
  const { hasToken } = useAuthState()
  const queryClient = useQueryClient()
  return useQuery({
    queryKey: ['agents'],
    queryFn: async () => {
      const next = await api.fetchAgents()
      return mergeFetchedAgents(queryClient.getQueryData(['agents']), next)
    },
    refetchInterval: () => hasToken.value ? 10_000 : false,
    enabled: () => !!hasToken.value,
    shallow: true
  })
}

export function useDeleteAgent() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (agentId) => api.deleteAgent(agentId),
    onSuccess: () => {
      invalidateAgentQueries(qc)
      messageStore.success('节点已删除')
    },
    onError: (error) => {
      messageStore.error(error, '删除节点失败')
    }
  })
}

export function useRenameAgent() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ agentId, name }) => api.renameAgent(agentId, name),
    onSuccess: () => {
      invalidateAgentQueries(qc)
      messageStore.success('节点名称已更新')
    },
    onError: (error) => {
      messageStore.error(error, '重命名节点失败')
    }
  })
}

export function useUpdateAgent() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ agentId, payload }) => api.updateAgent(agentId, payload),
    onSuccess: () => {
      invalidateAgentQueries(qc)
      qc.invalidateQueries({ queryKey: ['agent-stats'] })
      messageStore.success('节点设置已更新')
    },
    onError: (error) => {
      messageStore.error(error, '更新节点设置失败')
    }
  })
}
