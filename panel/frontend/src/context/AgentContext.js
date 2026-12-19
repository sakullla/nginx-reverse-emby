import { defineComponent, provide, inject, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useQueryClient } from '@tanstack/vue-query'
import { agentOptionsQueryOptions } from '../hooks/useAgentOptions'
import { systemInfoQuery } from '../hooks/useSystemInfo'
import { setPanelTimeZone } from '../utils/panelDateTime.js'
import { isAllAgentsFilter, normalizeAgentFilter } from '../utils/agentFilter.js'
import { useAuthState } from './useAuthState'
import { reconcileSelectedAgent } from './agentSelection.js'

const AgentContextKey = Symbol('AgentContext')
// At most three ids are looked up (current, default and local node).
const SELECTION_LOOKUP_PAGE_SIZE = 3

export const AgentProvider = defineComponent({
  name: 'AgentProvider',
  setup(props, { slots }) {
    const normalizedSavedId = normalizeAgentFilter(localStorage.getItem('selected_agent_id'))
    const savedId = isAllAgentsFilter(normalizedSavedId) ? null : normalizedSavedId
    if (normalizedSavedId && !savedId) {
      localStorage.removeItem('selected_agent_id')
    }
    const selectedAgentId = ref(savedId || null)
    const route = useRoute()

    // Sync URL query agentId into persistent context so sidebar navigation
    // (which uses static paths without query params) preserves the selection.
    // The all-agents sentinel is a page-local list filter and must never become
    // the global node used by single-agent actions.
    watch(() => route.query.agentId, (id) => {
      const next = normalizeAgentFilter(id)
      if (next && !isAllAgentsFilter(next) && next !== selectedAgentId.value) {
        selectedAgentId.value = next
        localStorage.setItem('selected_agent_id', next)
      }
    }, { immediate: true })

    const queryClient = useQueryClient()

    // Track token reactively so login changes are picked up without remounting
    const { hasToken, credentialVersion } = useAuthState()
    const systemInfo = ref(null)
    // Tracks whether fetchSystemInfo has completed (success or failure).
    // This distinguishes "still loading" from "failed" so a transient /info error
    // doesn't permanently block agent auto-selection.
    const systemInfoAttempted = ref(false)

    watch(credentialVersion, () => {
      selectedAgentId.value = null
      localStorage.removeItem('selected_agent_id')
      localStorage.removeItem('nre_recent_agent_ids')
    })

    // Re-read system info when a panel token is present.
    watch([hasToken, credentialVersion], async ([authenticated, generation]) => {
	  systemInfo.value = null
	  systemInfoAttempted.value = false
	  if (authenticated) {
	    try {
		  const info = await queryClient.fetchQuery({ ...systemInfoQuery, retry: false })
		  if (credentialVersion.value !== generation) return
		  setPanelTimeZone(info?.timezone)
		  systemInfo.value = info
	    } catch (err) {
		  if (credentialVersion.value !== generation) return
		  console.error('[AgentContext] fetchSystemInfo failed', err)
	    }
	    if (credentialVersion.value === generation) systemInfoAttempted.value = true
	  }
	}, { immediate: true })

    // The shell no longer polls the full /agents list (02 ADR-7). The
    // selected node is validated through /agents/options: one ids lookup
    // for the current, default and local node, plus the first node by name
    // only when none of them exists. Results share the options cache.
    let reconcileRequest = 0

    async function loadSelectionCandidates(info) {
      const current = normalizeAgentFilter(selectedAgentId.value)
      const ids = [...new Set([current, normalizeAgentFilter(info?.default_agent_id), 'local']
        .filter((id) => id && !isAllAgentsFilter(id)))]
      // Sorted ids and a fixed page size keep one cache entry per id set.
      const byIds = await queryClient.fetchQuery(agentOptionsQueryOptions({ ids, pageSize: SELECTION_LOOKUP_PAGE_SIZE }))
      const found = new Map((byIds?.items || []).map((item) => [item.id, item]))
      const candidates = ids.filter((id) => found.has(id)).map((id) => found.get(id))
      if (candidates.length) return candidates
      const first = await queryClient.fetchQuery(agentOptionsQueryOptions({ page: 1, pageSize: 1 }))
      return first?.items || []
    }

    async function reconcile() {
      const request = ++reconcileRequest
      const generation = credentialVersion.value
      const info = systemInfo.value
      const attempted = systemInfoAttempted.value
      const current = normalizeAgentFilter(selectedAgentId.value)
      if (!hasToken.value) return
      // Wait for /info unless a node is already selected (it is validated now).
      if (!current && !info && !attempted) return
      let agents
      try {
        agents = await loadSelectionCandidates(info)
      } catch (err) {
        // Keep the current selection on a transient failure.
        if (request === reconcileRequest) console.error('[AgentContext] agent options lookup failed', err)
        return
      }
      if (request !== reconcileRequest || generation !== credentialVersion.value) return
      applySelection(reconcileSelectedAgent({
        currentSelectedAgentId: selectedAgentId.value,
        agents,
        systemInfo: info,
        systemInfoAttempted: attempted
      }))
    }

    function applySelection(next) {
      if (next.clear) {
        selectedAgentId.value = null
        localStorage.removeItem('selected_agent_id')
        return
      }

      if (next.nextSelectedAgentId !== selectedAgentId.value) {
        selectedAgentId.value = next.nextSelectedAgentId
      }
      if (next.persist && next.nextSelectedAgentId) {
        localStorage.setItem('selected_agent_id', next.nextSelectedAgentId)
      }
    }

    watch([systemInfo, systemInfoAttempted, selectedAgentId], () => {
      reconcile()
    }, { immediate: true })

    function selectAgent(id) {
      const next = normalizeAgentFilter(id)
      if (isAllAgentsFilter(next)) return
      selectedAgentId.value = next
      if (next) {
        localStorage.setItem('selected_agent_id', next)
      } else {
        localStorage.removeItem('selected_agent_id')
      }
      // Only track concrete nodes in recent usage; "all" is a filter, not a node.
      if (next && !isAllAgentsFilter(next)) {
        recordAgentUsage(next)
      }
    }

    const RECENT_AGENTS_KEY = 'nre_recent_agent_ids'
    const MAX_RECENT_AGENTS = 20

    function recordAgentUsage(id) {
      if (!id || isAllAgentsFilter(id)) return
      try {
        const raw = localStorage.getItem(RECENT_AGENTS_KEY)
        const list = raw ? JSON.parse(raw) : []
        const filtered = list.filter(item => item !== id)
        filtered.unshift(id)
        const trimmed = filtered.slice(0, MAX_RECENT_AGENTS)
        localStorage.setItem(RECENT_AGENTS_KEY, JSON.stringify(trimmed))
      } catch {
        localStorage.setItem(RECENT_AGENTS_KEY, JSON.stringify([id]))
      }
    }

    provide(AgentContextKey, { selectedAgentId, selectAgent, recordAgentUsage, systemInfo })

    return () => slots.default?.()
  }
})

export function useAgent() {
  const ctx = inject(AgentContextKey)
  if (!ctx) throw new Error('useAgent must be used within AgentProvider')
  return ctx
}
