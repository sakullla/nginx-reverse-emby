// Node facts the service center needs without loading the full /agents list
// (02 ADR-7): names come from the service payloads (service.nodes), the
// fleet size from two one-row /agents/options pages, and a handful of
// specific nodes from /agents/options?ids=…. Every query shares the options
// cache with NodePicker and the shell.
import { computed, unref } from 'vue'
import { useQuery } from '@tanstack/vue-query'
import { agentOptionsQueryOptions } from '../../hooks/useAgentOptions'
import { useAuthState } from '../../context/useAuthState'

function text(value) {
  return value == null ? '' : String(value).trim()
}

function enabledRef(options) {
  return computed(() => options.enabled === undefined || Boolean(unref(options.enabled)))
}

/**
 * /agents/options row → the agent-like shape the service components read
 * (id, name, status online|offline, host/public_host, tags).
 */
export function agentFromOption(item) {
  if (!item || !text(item.id)) return null
  const offline = item.online === false || text(item.status).toLowerCase() === 'offline'
  return {
    id: text(item.id),
    name: text(item.name) || text(item.id),
    status: offline ? 'offline' : 'online',
    list_status: text(item.status),
    host: text(item.host),
    public_host: text(item.host),
    tags: Array.isArray(item.tags) ? item.tags : [],
    config_blocked: ''
  }
}

/** Agent-like entries ({ id, name, status }) from the nodes of service views. */
export function agentsFromServices(services = []) {
  const byId = new Map()
  for (const service of Array.isArray(services) ? services : [services]) {
    if (!service) continue
    for (const node of Array.isArray(service.nodes) ? service.nodes : []) {
      const id = text(node?.agent_id)
      if (!id || byId.has(id)) continue
      byId.set(id, {
        id,
        name: text(node.name) || id,
        status: node.online === false || node.state === 'offline' ? 'offline' : 'online',
        config_blocked: node.blocked === 'needs_upgrade' || node.state === 'blocked' ? 'needs_upgrade' : ''
      })
    }
  }
  return [...byId.values()]
}

/** Merge agent lists by id; earlier lists win, later ones only fill empty fields. */
export function mergeAgentLists(...lists) {
  const byId = new Map()
  for (const list of lists) {
    for (const agent of Array.isArray(list) ? list : []) {
      const id = text(agent?.id)
      if (!id) continue
      const prev = byId.get(id)
      if (!prev) {
        byId.set(id, { ...agent, id })
        continue
      }
      for (const [key, value] of Object.entries(agent)) {
        const current = prev[key]
        const empty = current === undefined || current === null || current === '' || (Array.isArray(current) && !current.length)
        if (empty && value !== undefined && value !== null && value !== '') prev[key] = value
      }
    }
  }
  return [...byId.values()]
}

function useOptionsPage(params, options = {}) {
  const { hasToken } = useAuthState()
  const enabled = enabledRef(options)
  const lookup = computed(() => agentOptionsQueryOptions(unref(params)))
  return useQuery({
    queryKey: computed(() => lookup.value.queryKey),
    queryFn: () => lookup.value.queryFn(),
    enabled: computed(() => Boolean(hasToken.value) && enabled.value && unref(options.ready ?? true) !== false),
    placeholderData: (previous) => previous,
    shallow: true,
    staleTime: 30_000
  })
}

/**
 * Fleet size for the single-node rules: the total number of nodes and the
 * first online nodes. `{ page: 1, pageSize: 1 }` is the same cache entry the
 * shell's AgentProvider uses. With `withUpgrade`, also the number of nodes
 * that need an agent upgrade (status=upgrade).
 */
export function useAgentFleet(options = {}) {
  const allQuery = useOptionsPage({ page: 1, pageSize: 1 }, options)
  const onlineQuery = useOptionsPage({ status: 'online', page: 1, pageSize: 2 }, options)
  const upgradeQuery = useOptionsPage({ status: 'upgrade', page: 1, pageSize: 1 }, {
    enabled: computed(() => Boolean(unref(options.withUpgrade)) && enabledRef(options).value)
  })
  const loaded = computed(() => Boolean(allQuery.data.value) && Boolean(onlineQuery.data.value))
  const total = computed(() => Number(allQuery.data.value?.total) || 0)
  const onlineTotal = computed(() => Number(onlineQuery.data.value?.total) || 0)
  const upgradeTotal = computed(() => Number(upgradeQuery.data.value?.total) || 0)
  const onlineAgents = computed(() => (onlineQuery.data.value?.items || []).map(agentFromOption).filter(Boolean))
  // A fleet of at most one node; unknown while loading.
  const singleNode = computed(() => (loaded.value ? total.value <= 1 : undefined))
  return { loaded, total, onlineTotal, upgradeTotal, onlineAgents, singleNode, allQuery, onlineQuery, upgradeQuery }
}

/**
 * Resolve a few node ids (selected entry/service node, local, last used) to
 * agent-like rows. `upgradeIds` (usually the entry node) are also checked
 * against status=upgrade so needs-upgrade warnings keep working.
 */
export function useAgentLookup(ids, options = {}) {
  const wanted = computed(() => [...new Set((unref(ids) || []).map(text).filter(Boolean))].sort())
  const lookupQuery = useOptionsPage(computed(() => ({ ids: wanted.value, pageSize: Math.min(Math.max(wanted.value.length, 1), 200) })), {
    enabled: computed(() => wanted.value.length > 0 && enabledRef(options).value)
  })
  const upgradeWanted = computed(() => [...new Set((unref(options.upgradeIds) || []).map(text).filter(Boolean))].sort())
  const upgradeQuery = useOptionsPage(computed(() => ({ ids: upgradeWanted.value, status: 'upgrade', pageSize: Math.min(Math.max(upgradeWanted.value.length, 1), 200) })), {
    enabled: computed(() => upgradeWanted.value.length > 0 && enabledRef(options).value)
  })
  const agents = computed(() => {
    const blocked = new Set((upgradeQuery.data.value?.items || []).map((item) => text(item?.id)))
    return (lookupQuery.data.value?.items || [])
      .map(agentFromOption)
      .filter(Boolean)
      .map((agent) => (blocked.has(agent.id) ? { ...agent, config_blocked: 'needs_upgrade' } : agent))
  })
  return { agents, lookupQuery, upgradeQuery }
}
