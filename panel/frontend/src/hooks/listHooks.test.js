import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { defineComponent, nextTick, ref } from 'vue'
import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'

const api = vi.hoisted(() => ({
  updateAgent: vi.fn(),
  fetchAgentOptions: vi.fn(),
  fetchRelayListenerOptions: vi.fn(),
  fetchTrafficSummaries: vi.fn(),
  fetchServicesPage: vi.fn(),
  fetchAgentsPage: vi.fn()
}))

vi.mock('../api', () => api)
vi.mock('../context/useAuthState', () => ({ useAuthState: () => ({ hasToken: ref(true) }) }))

import { SEARCH_DEBOUNCE_MS, useDebouncedRef } from './useDebouncedRef'
import { fetchAllMatchingAgentIds, useAgentOptions, useAgentOptionsByIds } from './useAgentOptions'
import { useRelayListenerOptions } from './useRelayListenerOptions'
import { useTrafficSummaries } from './useTrafficSummaries'
import { useServiceFacets } from './useServices'
import { useAgentsPage } from './useAgentsPage'
import { useUpdateAgent } from './useAgents'

function mountHook(setupHook) {
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false, staleTime: 30_000 } } })
  let result
  const wrapper = mount(defineComponent({
    setup() {
      result = setupHook()
      return () => null
    }
  }), { global: { plugins: [[VueQueryPlugin, { queryClient }]] } })
  return { wrapper, result: () => result, queryClient }
}

function agentPage(page, pageSize, total) {
  const start = (page - 1) * pageSize
  const count = Math.max(0, Math.min(pageSize, total - start))
  return {
    items: Array.from({ length: count }, (_, index) => ({ id: `n-${start + index}`, name: `Node ${start + index}`, status: 'online', online: true, tags: [] })),
    total,
    page,
    page_size: pageSize
  }
}

it('publishes confirmed edits to list and detail before the next fetch without caching draft credentials', async () => {
  const { wrapper, queryClient, result } = mountHook(() => useUpdateAgent({ silent: true }))
  const key = ['agents', 'detail', 'edge']
  const page = ['agents', 'page', { page: 1 }]
  const old = { id: 'edge', download_relay_listener_id: 1, status: 'online' }
  const other = { id: 'other', download_relay_listener_id: 3 }
  queryClient.setQueryData(key, old)
  queryClient.setQueryData(page, { items: [old, other], total: 2 })
  queryClient.setQueryData(['agents'], [old])
  api.updateAgent.mockResolvedValueOnce({ id: 'edge', download_relay_listener_id: 0, outbound_proxy_url: 'masked' })
  await result().mutateAsync({ agentId: 'edge', payload: { download_relay_listener_id: 0, outbound_proxy_url: 'draft' } })
  const current = { ...old, download_relay_listener_id: 0, outbound_proxy_url: 'masked' }
  expect(queryClient.getQueryData(key)).toEqual(current)
  expect(queryClient.getQueryData(page)).toEqual({ items: [current, other], total: 2 })
  expect(queryClient.getQueryData(['agents'])).toEqual([current])
  wrapper.unmount()
})

describe('useDebouncedRef', () => {
  beforeEach(() => vi.useFakeTimers())
  afterEach(() => vi.useRealTimers())

  it('follows the source after 250ms of quiet and can flush early', async () => {
    const source = ref('a')
    const { result, wrapper } = mountHook(() => useDebouncedRef(source))
    expect(SEARCH_DEBOUNCE_MS).toBe(250)
    expect(result().value).toBe('a')

    source.value = 'ab'
    await nextTick()
    vi.advanceTimersByTime(200)
    source.value = 'abc'
    await nextTick()
    vi.advanceTimersByTime(200)
    expect(result().value).toBe('a')
    vi.advanceTimersByTime(60)
    expect(result().value).toBe('abc')

    source.value = 'x'
    await nextTick()
    result().flush()
    expect(result().value).toBe('x')
    wrapper.unmount()
  })
})

describe('useAgentOptions', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    api.fetchAgentOptions.mockReset()
    api.fetchAgentOptions.mockImplementation(async (params) => {
      if (params.idsOnly) return { ids: ['n-1', 'n-2'], total: 2, truncated: false }
      if (params.ids) return { items: params.ids.map((id) => ({ id, name: id, status: 'online', online: true, tags: [] })), total: params.ids.length, page: 1, page_size: params.ids.length }
      return agentPage(params.page, params.pageSize, params.q ? 3 : 120)
    })
  })
  afterEach(() => vi.useRealTimers())

  it('loads pages on demand and searches server-side after the debounce', async () => {
    const q = ref('')
    const { result, wrapper } = mountHook(() => useAgentOptions({ q }))
    await vi.advanceTimersByTimeAsync(0)
    await flushPromises()

    expect(api.fetchAgentOptions).toHaveBeenLastCalledWith({ pageSize: 50, page: 1 })
    expect(result().items.value).toHaveLength(50)
    expect(result().total.value).toBe(120)
    expect(result().hasNextPage.value).toBe(true)

    await result().fetchNextPage()
    await result().fetchNextPage()
    await flushPromises()
    expect(result().items.value).toHaveLength(120)
    expect(result().hasNextPage.value).toBe(false)
    expect(api.fetchAgentOptions).toHaveBeenCalledTimes(3)

    q.value = 'n-1'
    await nextTick()
    await vi.advanceTimersByTimeAsync(100)
    q.value = 'n-11'
    await nextTick()
    await vi.advanceTimersByTimeAsync(100)
    expect(api.fetchAgentOptions).toHaveBeenCalledTimes(3)
    await vi.advanceTimersByTimeAsync(200)
    await flushPromises()
    expect(api.fetchAgentOptions).toHaveBeenCalledTimes(4)
    expect(api.fetchAgentOptions).toHaveBeenLastCalledWith({ q: 'n-11', pageSize: 50, page: 1 })
    expect(result().searchQuery.value).toBe('n-11')
    expect(result().total.value).toBe(3)
    wrapper.unmount()
  })

  it('resolves selected ids and fetches every matching id', async () => {
    const ids = ref(['b', 'a', 'a'])
    const { result, wrapper } = mountHook(() => useAgentOptionsByIds(ids))
    await flushPromises()
    expect(api.fetchAgentOptions).toHaveBeenCalledWith({ ids: ['a', 'b'], pageSize: 2 })
    expect(result().data.value.items.map((item) => item.id)).toEqual(['a', 'b'])

    await expect(fetchAllMatchingAgentIds({ q: ' hk ', status: 'offline', tag: '' })).resolves.toMatchObject({ total: 2 })
    expect(api.fetchAgentOptions).toHaveBeenLastCalledWith({ q: 'hk', status: 'offline', idsOnly: true })
    wrapper.unmount()
  })
})

describe('useRelayListenerOptions', () => {
  beforeEach(() => {
    api.fetchRelayListenerOptions.mockReset()
    api.fetchRelayListenerOptions.mockResolvedValue({ items: [{ id: 3, name: 'r3', agent_id: 'edge', agent_name: 'Edge', host: 'h', port: 1, enabled: true, status: 'active', tags: [] }], total: 1, page: 1, page_size: 50 })
  })

  it('passes node, enabled and used-listener exclusions to the server', async () => {
    const excludeIds = ref([9, 2])
    const { result, wrapper } = mountHook(() => useRelayListenerOptions({ agentId: 'edge', enabled: true, excludeIds, debounceMs: 0 }))
    await flushPromises()
    expect(api.fetchRelayListenerOptions).toHaveBeenLastCalledWith({ agentId: 'edge', enabled: true, excludeIds: ['2', '9'], pageSize: 50, page: 1 })
    expect(result().items.value.map((item) => item.id)).toEqual([3])

    excludeIds.value = [9, 2, 3]
    await flushPromises()
    expect(api.fetchRelayListenerOptions).toHaveBeenLastCalledWith({ agentId: 'edge', enabled: true, excludeIds: ['2', '3', '9'], pageSize: 50, page: 1 })
    wrapper.unmount()
  })

  it('passes the tag filter as a sorted CSV', async () => {
    const tag = ref('')
    const { wrapper } = mountHook(() => useRelayListenerOptions({ tag, debounceMs: 0 }))
    await flushPromises()
    expect(api.fetchRelayListenerOptions).toHaveBeenLastCalledWith({ pageSize: 50, page: 1 })
    tag.value = ['hk', 'edge']
    await flushPromises()
    expect(api.fetchRelayListenerOptions).toHaveBeenLastCalledWith({ tag: 'edge,hk', pageSize: 50, page: 1 })
    wrapper.unmount()
  })
})

describe('useTrafficSummaries', () => {
  beforeEach(() => {
    api.fetchTrafficSummaries.mockReset()
    api.fetchTrafficSummaries.mockResolvedValue({ a: { used_bytes: 1 }, b: { used_bytes: 2 } })
  })

  it('fetches one batch for the visible agents and shares it for the same set', async () => {
    const ids = ref(['b', 'a', 'b'])
    const first = mountHook(() => useTrafficSummaries(ids))
    await flushPromises()
    expect(api.fetchTrafficSummaries).toHaveBeenCalledTimes(1)
    expect(api.fetchTrafficSummaries).toHaveBeenCalledWith(['a', 'b'])
    expect(first.result().summaryFor('b')).toEqual({ used_bytes: 2 })
    expect(first.result().summaryFor('c')).toBeNull()
    first.wrapper.unmount()
  })

  it('does not fetch with no agents or with traffic stats disabled', async () => {
    const empty = mountHook(() => useTrafficSummaries([]))
    const disabled = mountHook(() => useTrafficSummaries(['a'], { trafficStatsEnabled: false }))
    await flushPromises()
    expect(api.fetchTrafficSummaries).not.toHaveBeenCalled()
    empty.wrapper.unmount()
    disabled.wrapper.unmount()
  })
})

describe('useServiceFacets and useAgentsPage', () => {
  beforeEach(() => {
    api.fetchServicesPage.mockReset()
    api.fetchAgentsPage.mockReset()
  })

  it('reads tag options from facets with a one-item page', async () => {
    api.fetchServicesPage.mockResolvedValue({ items: [], total: 9, page: 1, page_size: 1, counts: {}, facets: { tags: { media: 4, https: 6, a: 4 } } })
    const { result, wrapper } = mountHook(() => useServiceFacets({ kind: 'web', agentId: 'edge' }))
    await flushPromises()
    expect(api.fetchServicesPage).toHaveBeenCalledWith(expect.objectContaining({ kind: 'web', agentId: 'edge', facets: 'tags', page: 1, pageSize: 1 }))
    expect(result().tags.value).toEqual([{ tag: 'https', count: 6 }, { tag: 'a', count: 4 }, { tag: 'media', count: 4 }])
    wrapper.unmount()
  })

  it('requests the server-paged agent list', async () => {
    api.fetchAgentsPage.mockResolvedValue({ items: [], total: 0, page: 2, page_size: 50, counts: { all: 0 } })
    const { wrapper } = mountHook(() => useAgentsPage({ page: 2, pageSize: 50, q: 'hk', status: 'offline', sort: 'name' }))
    await flushPromises()
    expect(api.fetchAgentsPage).toHaveBeenCalledWith({ page: 2, page_size: 50, pageSize: 50, q: 'hk', status: 'offline', sort: 'name' })
    wrapper.unmount()
  })
})
