import { useMutation, useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, unref } from 'vue'
import * as api from '../api'

function trafficTrendKey(agentId, params = {}) {
  const id = unref(agentId)
  const value = unref(params) || {}
  const granularity = unref(value.granularity) || 'day'
  const range = unref(value.range)
  const from = (Array.isArray(range) ? unref(range[0]) : unref(value.from)) || ''
  const to = (Array.isArray(range) ? unref(range[1]) : unref(value.to)) || ''
  const scope = unref(value.scope) || [
    unref(value.scope_type) || '',
    unref(value.scope_id) || ''
  ]
  return ['traffic-trend', id, granularity, from, to, scope]
}

function trafficTrendParams(params = {}) {
  const value = unref(params) || {}
  const range = unref(value.range)
  const scope = unref(value.scope)
  return {
    granularity: unref(value.granularity) || 'day',
    from: Array.isArray(range) ? range[0] : unref(value.from),
    to: Array.isArray(range) ? range[1] : unref(value.to),
    scope_type: Array.isArray(scope) ? scope[0] : unref(value.scope_type),
    scope_id: Array.isArray(scope) ? scope[1] : unref(value.scope_id)
  }
}

function invalidateTraffic(qc, agentId) {
  const id = unref(agentId)
  qc.invalidateQueries({ queryKey: ['traffic-policy', id] })
  qc.invalidateQueries({ queryKey: ['traffic-summary', id] })
  qc.invalidateQueries({ queryKey: ['traffic-trend', id] })
  qc.invalidateQueries({ queryKey: ['agents'] })
}

export function useTrafficPolicy(agentId) {
  return useQuery({
    queryKey: computed(() => ['traffic-policy', unref(agentId)]),
    queryFn: () => {
      const id = unref(agentId)
      if (!id) return null
      return api.fetchTrafficPolicy(id)
    },
    enabled: () => !!unref(agentId)
  })
}

export function useTrafficSummary(agentId) {
  return useQuery({
    queryKey: computed(() => ['traffic-summary', unref(agentId)]),
    queryFn: () => {
      const id = unref(agentId)
      if (!id) return null
      return api.fetchTrafficSummary(id)
    },
    enabled: () => !!unref(agentId)
  })
}

export function useTrafficTrend(agentId, params) {
  return useQuery({
    queryKey: computed(() => trafficTrendKey(agentId, params)),
    queryFn: () => {
      const id = unref(agentId)
      if (!id) return []
      return api.fetchTrafficTrend(id, trafficTrendParams(params))
    },
    enabled: () => !!unref(agentId)
  })
}

// Carry the target id with each request so an in-flight operation cannot
// accidentally refresh or change a different node after navigation.
export function useUpdateTrafficPolicy() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ agentId, patch }) => api.updateTrafficPolicy(agentId, patch),
    onSuccess: (_, { agentId }) => invalidateTraffic(qc, agentId)
  })
}

export function useCalibrateTraffic() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ agentId, usedBytes }) => api.calibrateTraffic(agentId, { used_bytes: usedBytes }),
    onSuccess: (_, { agentId }) => invalidateTraffic(qc, agentId)
  })
}

export function useCleanupTraffic() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ agentId }) => api.cleanupTraffic(agentId),
    onSuccess: (_, { agentId }) => invalidateTraffic(qc, agentId)
  })
}
