import { computed, unref } from 'vue'
import { useQuery } from '@tanstack/vue-query'
import { agentOptionsQueryOptions, useAgentOptionsByIds } from '../../hooks/useAgentOptions'
import { useAuthState } from '../../context/useAuthState'
import { ALL_AGENTS_FILTER, isAllAgentsFilter, normalizeAgentFilter } from '../../utils/agentFilter.js'

/**
 * Node scope of the certificate and Relay listener lists without loading
 * every node: the list request starts at once with the URL / remembered
 * node (or every node), while two small /agents/options lookups run next to
 * it — the chosen node (unknown ids fall back to every node) and the first
 * node with the total (empty state and single-node create).
 *
 * `extraIds` (ref/getter) resolves more node names, for example the owner
 * of the form being edited.
 */
export function useInfraNodeScope({ route, selectedAgentId, extraIds } = {}) {
  const { hasToken } = useAuthState()

  const requested = computed(() => (
    normalizeAgentFilter(route.query.agentId || unref(selectedAgentId)) || ALL_AGENTS_FILTER
  ))
  const requestedId = computed(() => (isAllAgentsFilter(requested.value) ? null : requested.value))

  const scopeLookup = useAgentOptionsByIds(computed(() => (requestedId.value ? [requestedId.value] : [])))
  const scopeResolved = computed(() => (
    Boolean(requestedId.value)
    && Boolean(scopeLookup.data.value)
    && !scopeLookup.isPlaceholderData?.value
    && !scopeLookup.isFetching?.value
  ))
  const unknownRequested = computed(() => (
    scopeResolved.value && !(scopeLookup.data.value?.items || []).some((item) => item.id === requestedId.value)
  ))

  /** Concrete node id or ALL_AGENTS_FILTER; never null. */
  const agentFilter = computed(() => (unknownRequested.value ? ALL_AGENTS_FILTER : requested.value))
  const agentId = computed(() => (isAllAgentsFilter(agentFilter.value) ? null : agentFilter.value))

  const firstNode = useQuery({
    ...agentOptionsQueryOptions({ page: 1, pageSize: 1 }),
    enabled: computed(() => Boolean(hasToken.value))
  })
  const nodeTotal = computed(() => {
    const total = firstNode.data.value?.total
    return total == null ? null : Number(total) || 0
  })
  /** False only once the server says there is no node at all. */
  const hasNodes = computed(() => nodeTotal.value == null || nodeTotal.value > 0)

  const namesLookup = useAgentOptionsByIds(computed(() => {
    const raw = typeof extraIds === 'function' ? extraIds() : unref(extraIds)
    return (Array.isArray(raw) ? raw : [raw]).map((id) => String(id || '').trim()).filter(Boolean)
  }))

  function agentById(id) {
    const key = String(id || '').trim()
    if (!key) return null
    const rows = [
      ...(scopeLookup.data.value?.items || []),
      ...(namesLookup.data.value?.items || []),
      ...(firstNode.data.value?.items || [])
    ]
    return rows.find((item) => item.id === key) || null
  }

  /** The node shown for the concrete scope ({ id } until its name resolves). */
  const selectedAgent = computed(() => (agentId.value ? (agentById(agentId.value) || { id: agentId.value, name: '' }) : null))

  /**
   * The scope as a visible filter condition: a concrete node among several.
   * With a single node there is nothing to choose or to clear.
   */
  const canFilterByNode = computed(() => nodeTotal.value !== 1)
  const scopeValue = computed(() => (canFilterByNode.value && agentId.value) || '')

  /**
   * Owner of a new resource: the concrete scope, else the only node, else
   * ask (needsSelection) when nodes exist.
   */
  function resolveCreateOwner() {
    if (agentId.value) return { agentId: agentId.value, needsSelection: false }
    if (nodeTotal.value === 1) {
      const only = firstNode.data.value?.items?.[0]
      if (only?.id) return { agentId: only.id, needsSelection: false }
    }
    return { agentId: null, needsSelection: nodeTotal.value == null || nodeTotal.value > 0 }
  }

  return {
    agentFilter,
    agentId,
    hasNodes,
    nodeTotal,
    canFilterByNode,
    scopeValue,
    selectedAgent,
    agentById,
    resolveCreateOwner
  }
}
