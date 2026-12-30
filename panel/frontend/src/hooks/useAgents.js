import { useQuery, useMutation, useQueryClient } from '@tanstack/vue-query'
import * as api from '../api'
import { useAuthState } from '../context/useAuthState'
import { messageStore } from '../stores/messages'
import { useI18n } from '../i18n/index.js'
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
  const { t } = useI18n()
  return useMutation({
    mutationFn: (agentId) => api.deleteAgent(agentId),
    onSuccess: () => {
      invalidateAgentQueries(qc)
      messageStore.success(t('agents.page.deleted'))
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

export function useUpdateAgent({ silent = false } = {}) {
  const qc = useQueryClient()
  const { t } = useI18n()
  return useMutation({
    mutationFn: ({ agentId, payload }) => api.updateAgent(agentId, payload),
    onSuccess: (saved, { agentId, payload }) => {
      // Reopening the editor immediately must reflect the server's reply.
      // Keep live metrics and never put the draft's proxy credentials in cache.
      if (saved?.id === agentId) {
        const changes = {}
        for (const key of ['name', 'tags', 'outbound_proxy_url', 'download_relay_listener_id']) {
          if (Object.hasOwn(payload, key) && Object.hasOwn(saved, key)) changes[key] = saved[key]
        }
        if (Object.hasOwn(payload, 'ddns_config')) {
          for (const key of ['ddns_config', 'ddns_domain', 'ddns_status']) {
            if (Object.hasOwn(saved, key)) changes[key] = saved[key]
          }
        }
        if (Object.hasOwn(payload, 'desired_version')) {
          for (const key of ['desired_revision', 'desired_version', 'desired_package_sha256', 'package_sync_status']) {
            if (Object.hasOwn(saved, key)) changes[key] = saved[key]
          }
        }
        if (Object.keys(changes).length) {
          const update = (row) => row?.id === agentId ? { ...row, ...changes } : row
          qc.setQueriesData({ queryKey: ['agents'] }, (current) => {
            if (Array.isArray(current)) return current.map(update)
            if (Array.isArray(current?.items)) return { ...current, items: current.items.map(update) }
            return update(current)
          })
        }
      }
      invalidateAgentQueries(qc)
      qc.invalidateQueries({ queryKey: ['agent-stats'] })
      if (!silent) messageStore.success(t('agents.edit.saved'))
    },
    onError: (error) => {
      if (silent) return
      if (error?.code === 'agent_version_unconfirmed') {
        messageStore.error(t('agents.edit.unconfirmed'), t('agents.edit.unconfirmedTitle'))
        return
      }
      const stale = /node version policy changed|version lock must match|node settings or running package changed/i.test(error?.message || '')
      messageStore.error(stale ? t('agents.edit.versionChanged') : error, t('agents.edit.saveFailed'))
    }
  })
}
