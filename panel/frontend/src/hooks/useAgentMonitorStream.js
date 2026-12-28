import { useQueryClient } from '@tanstack/vue-query'
import { computed, onScopeDispose, ref, unref, watch } from 'vue'
import * as api from '../api'
import { useAuthState } from '../context/useAuthState'
import { mergeMonitorAgents, monitorSnapshotAgents, preserveRunningPackage } from '../utils/agentMonitor'

export const AGENT_MONITOR_QUERY_KEY = ['agent-monitor']
export const AGENT_MONITOR_RECONNECT_DELAY_MS = 2000

function mergeAgentList(previous, updates) {
  if (!Array.isArray(previous) || !previous.length || !updates.length) return previous
  const byId = updates.length > 1 ? new Map(updates.map(item => [item.id, item])) : null
  return previous.map((agent) => {
    const monitorAgent = byId ? byId.get(agent?.id) : updates[0]
    if (!monitorAgent?.id || agent?.id !== monitorAgent.id) return agent
    const merged = {
      ...agent,
      name: monitorAgent.name || agent.name,
      status: monitorAgent.status || agent.status,
      last_seen_at: monitorAgent.last_seen_at || agent.last_seen_at,
      last_seen_ip: monitorAgent.last_seen_ip || agent.last_seen_ip,
      // DDNS display fields (T7): these must be in the whitelist so a monitor
      // SSE message that omits them never regresses cached v4/v6/domain/status.
      last_seen_ipv4: monitorAgent.last_seen_ipv4 || agent.last_seen_ipv4,
      last_seen_ipv6: monitorAgent.last_seen_ipv6 || agent.last_seen_ipv6,
      ddns_domain: monitorAgent.ddns_domain || agent.ddns_domain,
      ddns_status: monitorAgent.ddns_status || agent.ddns_status,
      version: monitorAgent.version || agent.version,
      platform: monitorAgent.platform || agent.platform,
      runtime_package_version: monitorAgent.runtime_package_version || agent.runtime_package_version,
      runtime_package_platform: monitorAgent.runtime_package_platform || agent.runtime_package_platform,
      runtime_package_arch: monitorAgent.runtime_package_arch || agent.runtime_package_arch,
      runtime_package_sha256: monitorAgent.runtime_package_sha256 || agent.runtime_package_sha256,
      desired_version: monitorAgent.desired_version ?? agent.desired_version,
      desired_revision: monitorAgent.desired_revision ?? agent.desired_revision,
      desired_package_sha256: monitorAgent.desired_package_sha256 ?? agent.desired_package_sha256,
      package_sync_status: monitorAgent.package_sync_status ?? agent.package_sync_status,
      mode: monitorAgent.mode || agent.mode,
      tags: Array.isArray(monitorAgent.tags) ? monitorAgent.tags : agent.tags,
      monitor: monitorAgent
    }
    return preserveRunningPackage(agent, merged)
  })
}

export function applyAgentMonitorMessage(queryClient, message) {
  if (!message || !queryClient) return
  if (message.type === 'snapshot') {
    const agents = monitorSnapshotAgents(message.payload)
    queryClient.setQueryData(AGENT_MONITOR_QUERY_KEY, agents)
    // A reconnect sends the whole fleet. Commit it once so observers never
    // see a partially merged list or recompare every row for every node.
    queryClient.setQueryData(['agents'], (previous) => mergeAgentList(previous, agents))
    return
  }
  if (message.type === 'update') {
    const agent = message.payload?.agent
    queryClient.setQueryData(AGENT_MONITOR_QUERY_KEY, (previous) => mergeMonitorAgents(previous, message.payload))
    queryClient.setQueryData(['agents'], (previous) => mergeAgentList(previous, [agent]))
  }
}

export function useAgentMonitorStream(options = {}) {
  const queryClient = useQueryClient()
  const { hasToken } = useAuthState()
  const enabled = computed(() => {
    if (options.enabled == null) return hasToken.value
    return !!unref(options.enabled) && hasToken.value
  })
  const data = ref(queryClient.getQueryData(AGENT_MONITOR_QUERY_KEY) || [])
  const status = ref('idle')
  const error = ref(null)
  const active = computed(() => enabled.value && status.value === 'connected')
  const reconnectDelay = options.reconnectDelay ?? AGENT_MONITOR_RECONNECT_DELAY_MS
  let controller = null
  let reconnectTimer = null
  let stopped = false

  function clearReconnect() {
    if (reconnectTimer) {
      clearTimeout(reconnectTimer)
      reconnectTimer = null
    }
  }

  function stopStream() {
    clearReconnect()
    if (controller) {
      controller.abort()
      controller = null
    }
  }

  function stop() {
    stopStream()
    status.value = 'idle'
  }

  function scheduleReconnect() {
    if (stopped || !enabled.value || reconnectDelay < 0) return
    clearReconnect()
    reconnectTimer = setTimeout(() => {
      reconnectTimer = null
      startStream()
    }, reconnectDelay)
  }

  async function startStream() {
    if (stopped || !enabled.value || controller) return
    const currentController = new AbortController()
    controller = currentController
    status.value = 'connecting'
    error.value = null
    try {
      await api.consumeAgentMonitorStream({
        signal: currentController.signal,
        onMessage: (message) => {
          if (currentController.signal.aborted || controller !== currentController) return
          status.value = 'connected'
          applyAgentMonitorMessage(queryClient, message)
          data.value = queryClient.getQueryData(AGENT_MONITOR_QUERY_KEY) || []
        }
      })
      if (!currentController.signal.aborted && controller === currentController) {
        status.value = 'disconnected'
        controller = null
        scheduleReconnect()
      }
    } catch (err) {
      if (!currentController.signal.aborted && controller === currentController) {
        status.value = 'error'
        error.value = err
        controller = null
        scheduleReconnect()
      }
    }
  }

  watch(enabled, (next) => {
    if (next) {
      startStream()
      return
    }
    stop()
  }, { immediate: true })

  onScopeDispose(() => {
    stopped = true
    stopStream()
  })

  return {
    data: computed(() => data.value),
    status,
    active,
    error,
    reconnect: startStream,
    stop
  }
}
