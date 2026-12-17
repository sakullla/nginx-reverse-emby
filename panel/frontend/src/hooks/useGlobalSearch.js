import { useQuery } from '@tanstack/vue-query'
import * as api from '../api'
import { ref, watch, computed, onScopeDispose } from 'vue'

function backendLabels(service) {
  return (Array.isArray(service?.backends) ? service.backends : [])
    .map((backend) => {
      const url = String(backend?.url || '').trim()
      if (url) return url
      const host = String(backend?.host || '').trim()
      const port = Number(backend?.port)
      return host && Number.isInteger(port) && port > 0 ? `${host}:${port}` : host
    })
    .filter(Boolean)
}

/**
 * Whether a service matches a global search term: name, ID (plain or #id),
 * frontend URL / domain, listen port, SNI hosts, backends and tags.
 */
export function serviceMatchesSearch(service, term) {
  const q = String(term || '').trim().toLowerCase()
  if (!q || !service) return false
  const id = q.startsWith('#') ? q.replace(/^#(id=)?/, '') : q
  if (String(service.id) === id) return true
  const entry = service.entry || {}
  const values = [
    service.name,
    entry.frontend_url,
    entry.listen_port ? String(entry.listen_port) : '',
    entry.listen_port_end ? `${entry.listen_port}-${entry.listen_port_end}` : '',
    ...(entry.sni_hosts || []),
    ...backendLabels(service),
    ...(service.tags || [])
  ]
  return values.some((value) => String(value || '').toLowerCase().includes(q))
}

/**
 * Debounced global search over services. Results group matches by entry
 * node: [{ agentId, services }].
 */
export function useGlobalSearch(query) {
  const debouncedQuery = ref('')
  let timer = null

  function clearTimer() {
    if (timer !== null) {
      clearTimeout(timer)
      timer = null
    }
  }

  watch(query, (val) => {
    clearTimer()
    timer = setTimeout(() => { debouncedQuery.value = val }, 400)
  })

  onScopeDispose(clearTimer)

  return useQuery({
    queryKey: ['services', 'global-search', debouncedQuery],
    queryFn: async () => {
      const term = String(debouncedQuery.value || '').trim()
      if (!term) return []
      const services = await api.fetchAllServices()
      const groups = new Map()
      for (const service of services || []) {
        if (!serviceMatchesSearch(service, term)) continue
        const agentId = service.entry_agent_id || ''
        if (!groups.has(agentId)) groups.set(agentId, [])
        groups.get(agentId).push(service)
      }
      return [...groups.entries()].map(([agentId, matches]) => ({ agentId, services: matches }))
    },
    enabled: computed(() => String(debouncedQuery.value || '').trim().length > 0)
  })
}
