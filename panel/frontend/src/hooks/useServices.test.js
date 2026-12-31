import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { defineComponent, ref } from 'vue'
import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'

const api = vi.hoisted(() => ({
  fetchServicesPage: vi.fn(),
  fetchAllServices: vi.fn(),
  fetchService: vi.fn(),
  previewService: vi.fn(),
  createService: vi.fn(),
  updateService: vi.fn(),
  patchService: vi.fn(),
  deleteService: vi.fn(),
  retryService: vi.fn(),
  diagnoseService: vi.fn(),
  completeServiceCutover: vi.fn(),
  cancelServiceCutover: vi.fn(),
  batchServices: vi.fn(),
  fetchAgentTask: vi.fn()
}))
const messages = vi.hoisted(() => ({ success: vi.fn(), error: vi.fn(), warning: vi.fn() }))

vi.mock('../api', () => api)
vi.mock('../stores/messages', () => ({ messageStore: messages }))

import { useServiceFacets, useCreateService, useService, useServices } from './useServices.js'

function mountHook(setup) {
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })
  const invalidate = vi.spyOn(queryClient, 'invalidateQueries')
  let result
  const Harness = defineComponent({
    setup() {
      result = setup()
      return () => null
    }
  })
  const wrapper = mount(Harness, { global: { plugins: [[VueQueryPlugin, { queryClient }]] } })
  return { result, wrapper, queryClient, invalidate }
}

function invalidatedKeys(invalidate) {
  return invalidate.mock.calls.map((call) => call[0].queryKey)
}

beforeEach(() => {
  Object.values(api).forEach((fn) => fn.mockReset())
  Object.values(messages).forEach((fn) => fn.mockReset())
})

afterEach(() => {
  vi.useRealTimers()
})

describe('useService detail', () => {
  it('refreshes stable details at the requested interval, speeds up while syncing and stops on denial', async () => {
    vi.useFakeTimers()
    const id = ref(7)
    api.fetchService.mockResolvedValueOnce({ id: 7, status: 'active' })
      .mockResolvedValueOnce({ id: 7, status: 'pending' })
      .mockResolvedValueOnce({ id: 7, status: 'active' })
      .mockRejectedValueOnce({ status: 403 })
    const { result, wrapper } = mountHook(() => useService(id, { refetchInterval: 30000 }))
    try {
      await vi.advanceTimersByTimeAsync(29999)
      expect(api.fetchService).toHaveBeenCalledTimes(1)
      await vi.advanceTimersByTimeAsync(1)
      expect(result.data.value.status).toBe('pending')
      await vi.advanceTimersByTimeAsync(3000)
      expect(result.data.value.status).toBe('active')
      await vi.advanceTimersByTimeAsync(30000)
      expect(result.data.value).toBeNull()
      expect(result.isError.value).toBe(true)
      await vi.advanceTimersByTimeAsync(60000)
      expect(api.fetchService).toHaveBeenCalledTimes(4)
    } finally {
      wrapper.unmount()
      vi.useRealTimers()
    }
  })

  it('withdraws placeholder rows and facets during an unfinished filter change on denial', async () => {
    const id = ref(null)
    const status = ref('')
    api.fetchServicesPage.mockResolvedValue({
      items: [{ id: 7, name: 'Private' }], total: 1, counts: { all: 1 }, facets: { tags: { private: 1 } }
    })
    const { result, wrapper } = mountHook(() => ({
      page: useServices({ status }), tags: useServiceFacets({ status }), detail: useService(id)
    }))
    await flushPromises()
    const requests = []
    api.fetchServicesPage.mockImplementation(() => new Promise(resolve => requests.push(resolve)))
    status.value = 'attention'
    await flushPromises()
    expect(result.page.isPlaceholderData.value).toBe(true)
    expect(result.tags.tags.value).toEqual([{ tag: 'private', count: 1 }])
    api.fetchService.mockRejectedValueOnce({ status: 403 })
    id.value = 7
    await flushPromises()
    expect(result.page.data.value).toBeUndefined()
    expect(result.tags.tags.value).toEqual([])
    for (const resolve of requests) resolve({ items: [], total: 0 })
    await flushPromises()
    expect(result.page.data.value).toEqual({ items: [], total: 0 })
    wrapper.unmount()
  })
})

describe('service mutations', () => {
  it('creates with an idempotency key, populates caches immediately, and invalidates services and agents', async () => {
    const created = { id: 9, kind: 'web', name: 'New Site', entry_agent_id: 'local', status: 'pending' }
    api.createService.mockResolvedValue({ service: created, operation: null })
    const { result, queryClient, invalidate, wrapper } = mountHook(() => useCreateService())

    const pageKey = ['services', 'page', { page: 1, page_size: 20 }]
    queryClient.setQueryData(pageKey, {
      items: [{ id: 1, kind: 'web', name: 'Existing' }],
      total: 1,
      page: 1,
      page_size: 20,
      counts: { all: 1, web: 1, port: 0 }
    })

    await result.mutateAsync({ input: { kind: 'web' }, idempotencyKey: 'k-1' })

    expect(api.createService).toHaveBeenCalledWith({ kind: 'web' }, { idempotencyKey: 'k-1' })
    expect(queryClient.getQueryData(['service', '9'])).toEqual(created)
    expect(queryClient.getQueryData(pageKey)).toMatchObject({
      items: [{ id: 1, kind: 'web', name: 'Existing' }, created],
      total: 2,
      counts: { all: 2, web: 2, port: 0 }
    })
    expect(invalidatedKeys(invalidate)).toEqual(expect.arrayContaining([['services'], ['service', '9'], ['agents']]))
    expect(messages.success).toHaveBeenCalledTimes(1)
    wrapper.unmount()
  })
})
