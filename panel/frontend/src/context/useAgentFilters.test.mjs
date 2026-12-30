// @vitest-environment node

import { effectScope, nextTick, reactive } from 'vue'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { agentSortParam, normalizeAgentSortField, useAgentFilters as createAgentFilters } from '../hooks/useAgentFilters.js'

const routerState = vi.hoisted(() => ({
  route: { query: {} },
  router: { replace: vi.fn() }
}))

vi.mock('vue-router', () => ({
  useRoute: () => routerState.route,
  useRouter: () => routerState.router
}))

const activeScopes = []

function useAgentFilters(options) {
  const scope = effectScope()
  activeScopes.push(scope)
  return scope.run(() => createAgentFilters(options))
}

describe('useAgentFilters (server-side list inputs)', () => {
  beforeEach(() => {
    activeScopes.length = 0
    routerState.route = reactive({ path: '/agents', query: {} })
    routerState.router.replace.mockClear()
    localStorage.clear()
    vi.useFakeTimers()
  })

  afterEach(() => {
    for (const scope of activeScopes) scope.stop()
    vi.useRealTimers()
  })

  it('falls back to the default view for unsupported route and persisted views', () => {
    for (const setup of [
      () => { routerState.route.query = { view: 'grid' } },
      () => { localStorage.setItem('agent-list-view', 'table') }
    ]) {
      routerState.route.query = {}
      localStorage.clear()
      setup()
      expect(useAgentFilters().view.value).toBe('monitor')
      expect(useAgentFilters({ defaultView: 'list' }).view.value).toBe('list')
    }
  })

  it('reads filters from the URL and builds the server sort value', () => {
    routerState.route.query = { status: 'offline', mode: 'pull', tag: 'edge', search: 'hk', sort: 'name', order: 'asc' }
    const filters = useAgentFilters()
    expect(filters.listParams.value).toEqual({ q: 'hk', status: 'offline', mode: 'pull', tag: 'edge', sort: 'name' })
    expect(filters.hasActiveFilters.value).toBe(true)
    filters.sortOrder.value = 'desc'
    expect(filters.sortParam.value).toBe('-name')
  })

  it('maps legacy and unknown sort keys onto supported server fields', () => {
    expect(normalizeAgentSortField('http_rules_count')).toBe('web_services_count')
    expect(normalizeAgentSortField('l4_rules_count')).toBe('port_services_count')
    expect(normalizeAgentSortField('bogus')).toBe('status')
    expect(agentSortParam('last_seen_at', 'desc')).toBe('-last_seen_at')
  })

  it('sorts by status by default and keeps every sort named in a link', () => {
    const sortOf = (query) => {
      routerState.route.query = query
      return useAgentFilters().sortParam.value
    }
    expect(sortOf({})).toBe('status')
    expect(sortOf({ status: 'offline', order: 'desc' })).toBe('status')
    expect(sortOf({ sort: 'last_seen_at', order: 'desc' })).toBe('-last_seen_at')
    expect(sortOf({ sort: 'last_seen_at' })).toBe('-last_seen_at')
    expect(sortOf({ sort: 'name' })).toBe('-name')
    expect(sortOf({ sort: 'l4_rules_count', order: 'asc' })).toBe('port_services_count')
    expect(sortOf({ sort: 'status', order: 'desc' })).toBe('-status')
  })

  it('preserves page and unrelated query keys on layout changes and resets only when search settles', async () => {
    routerState.route.query = { page: '3', view: 'list', from: 'services' }
    const filters = useAgentFilters()
    expect(filters.page.value).toBe(3)
    filters.view.value = 'monitor'
    await nextTick()
    expect(routerState.router.replace).toHaveBeenLastCalledWith({ query: expect.objectContaining({
      page: '3', view: 'monitor', from: 'services'
    }) })
    filters.searchQuery.value = 'berlin'
    await nextTick()
    expect(filters.page.value).toBe(3)
    vi.advanceTimersByTime(250)
    await nextTick()
    expect(filters.page.value).toBe(1)
    expect(routerState.router.replace.mock.calls.at(-1)[0].query).not.toHaveProperty('page')
  })

  it('follows navigation to another filtered page without replaying a pending search', async () => {
    const filters = useAgentFilters()
    filters.searchQuery.value = 'old'
    await nextTick()
    routerState.router.replace.mockClear()
    routerState.route.query = { search: 'new', view: 'list', page: '4', status: 'offline', tag: 'hk' }
    await nextTick()
    vi.advanceTimersByTime(300)
    await nextTick()
    expect(filters.listParams.value).toMatchObject({ q: 'new', tag: 'hk', status: 'offline' })
    expect(filters.page.value).toBe(4)
    expect(routerState.router.replace).not.toHaveBeenCalled()
    routerState.route.query = { view: 'list', page: '-5', status: 'bogus' }
    await nextTick()
    expect(filters.listParams.value).toMatchObject({ q: '', tag: '', status: '' })
    expect(filters.page.value).toBe(1)
  })

  it('debounces the search before it reaches the list params and syncs the URL', async () => {
    const filters = useAgentFilters()
    filters.searchQuery.value = 'ed'
    await nextTick()
    filters.searchQuery.value = 'edge'
    await nextTick()
    expect(filters.listParams.value.q).toBe('')
    expect(routerState.router.replace).toHaveBeenLastCalledWith({ query: expect.objectContaining({ search: 'edge' }) })
    vi.advanceTimersByTime(250)
    expect(filters.listParams.value.q).toBe('edge')
  })

  it('clears every filter at once, including a pending search', async () => {
    routerState.route.query = { status: 'online', tag: 'edge' }
    const filters = useAgentFilters()
    filters.searchQuery.value = 'x'
    await nextTick()
    filters.clearFilters()
    expect(filters.listParams.value).toMatchObject({ q: '', status: '', mode: '', tag: '' })
    expect(filters.hasActiveFilters.value).toBe(false)
  })
})
