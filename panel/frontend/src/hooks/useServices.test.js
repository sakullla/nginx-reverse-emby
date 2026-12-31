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

import {
  SERVICE_SETTLING_REFETCH_MS,
  formatServiceMutationError,
  serviceIsSettling,
  useServiceFacets,
  refreshMonitoredRow,
  useBatchServices,
  useCancelServiceCutover,
  useCompleteServiceCutover,
  useCreateService,
  useDeleteService,
  useDiagnoseService,
  usePatchService,
  useRetryService,
  useService,
  useServicePreview,
  useServices,
  useUpdateService
} from './useServices.js'
import { useDiagnoseRule } from './useDiagnostics.js'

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

function fieldError(status, code, fields) {
  const error = new Error('rejected')
  error.status = status
  error.response = { status, data: { code, message: 'rejected', fields } }
  return error
}

beforeEach(() => {
  Object.values(api).forEach((fn) => fn.mockReset())
  Object.values(messages).forEach((fn) => fn.mockReset())
})

afterEach(() => {
  vi.useRealTimers()
})

describe('useServices list', () => {
  it('passes the normalized filters to the paged list and refetches when they change', async () => {
    api.fetchServicesPage.mockResolvedValue({ items: [], total: 0, page: 1, page_size: 20, counts: { all: 0, web: 0, port: 0 } })
    const kind = ref('web')
    const q = ref(' emby ')
    const { result, wrapper } = mountHook(() => useServices({ kind, agentId: ref('__all__'), q, page: 2, pageSize: 50, sort: '-name', status: 'pending', tag: 'media' }))
    await flushPromises()

    expect(api.fetchServicesPage).toHaveBeenLastCalledWith({
      kind: 'web', agentId: undefined, status: 'pending', tag: 'media', q: 'emby', page: 2, pageSize: 50, sort: '-name'
    })
    expect(result.data.value.counts).toEqual({ all: 0, web: 0, port: 0 })

    kind.value = 'port'
    await flushPromises()
    expect(api.fetchServicesPage).toHaveBeenLastCalledWith(expect.objectContaining({ kind: 'port' }))
    wrapper.unmount()
  })

  it('automatically polls while any listed service is settling and stops once settled', async () => {
    vi.useFakeTimers()
    api.fetchServicesPage
      .mockResolvedValueOnce({
        items: [{ id: 11, kind: 'web', status: 'pending', name: 'new.example.com' }],
        total: 1,
        page: 1,
        page_size: 20
      })
      .mockResolvedValueOnce({
        items: [{ id: 11, kind: 'web', status: 'active', name: 'new.example.com' }],
        total: 1,
        page: 1,
        page_size: 20
      })

    const { result, wrapper } = mountHook(() => useServices({ page: 1, pageSize: 20 }))
    await flushPromises()
    expect(api.fetchServicesPage).toHaveBeenCalledTimes(1)
    expect(result.data.value.items[0].status).toBe('pending')

    await vi.advanceTimersByTimeAsync(SERVICE_SETTLING_REFETCH_MS)
    await flushPromises()
    expect(api.fetchServicesPage).toHaveBeenCalledTimes(2)
    expect(result.data.value.items[0].status).toBe('active')

    // Once all listed services are settled, polling stops completely.
    await vi.advanceTimersByTimeAsync(SERVICE_SETTLING_REFETCH_MS * 3)
    await flushPromises()
    expect(api.fetchServicesPage).toHaveBeenCalledTimes(2)
    wrapper.unmount()
  })

  it('polls for deleting/cutover services, skips polling for settled lists, and respects refetchInterval: false', async () => {
    vi.useFakeTimers()
    api.fetchServicesPage
      .mockResolvedValueOnce({
        items: [{ id: 12, kind: 'port', status: 'active', cutover: { mode: 'parallel' } }],
        total: 1,
        page: 1,
        page_size: 20
      })
      .mockResolvedValueOnce({
        items: [{ id: 12, kind: 'port', status: 'active' }],
        total: 1,
        page: 1,
        page_size: 20
      })

    const cutoverRun = mountHook(() => useServices({ page: 1, pageSize: 20 }))
    await flushPromises()
    expect(api.fetchServicesPage).toHaveBeenCalledTimes(1)

    await vi.advanceTimersByTimeAsync(SERVICE_SETTLING_REFETCH_MS)
    await flushPromises()
    expect(api.fetchServicesPage).toHaveBeenCalledTimes(2)

    await vi.advanceTimersByTimeAsync(SERVICE_SETTLING_REFETCH_MS * 2)
    await flushPromises()
    expect(api.fetchServicesPage).toHaveBeenCalledTimes(2)
    cutoverRun.wrapper.unmount()

    api.fetchServicesPage.mockReset()
    api.fetchServicesPage.mockResolvedValue({
      items: [{ id: 13, kind: 'web', status: 'pending' }],
      total: 1,
      page: 1,
      page_size: 20
    })

    const disabledRun = mountHook(() => useServices({ page: 1, pageSize: 20, refetchInterval: false }))
    await flushPromises()
    expect(api.fetchServicesPage).toHaveBeenCalledTimes(1)
    await vi.advanceTimersByTimeAsync(SERVICE_SETTLING_REFETCH_MS * 3)
    await flushPromises()
    expect(api.fetchServicesPage).toHaveBeenCalledTimes(1)
    disabledRun.wrapper.unmount()
  })
})

describe('useService detail', () => {
  it('loads one service and reports settling states', async () => {
    api.fetchService.mockResolvedValue({ id: 7, status: 'active' })
    const { result, wrapper } = mountHook(() => useService(ref(7)))
    await flushPromises()

    expect(api.fetchService).toHaveBeenCalledWith('7')
    expect(result.data.value).toEqual({ id: 7, status: 'active' })
    expect(serviceIsSettling({ status: 'active' })).toBe(false)
    expect(serviceIsSettling({ status: 'pending' })).toBe(true)
    expect(serviceIsSettling({ status: 'active', cutover: { mode: 'parallel' } })).toBe(true)
    expect(serviceIsSettling({ status: 'deleting' })).toBe(true)
    wrapper.unmount()
  })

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

  it('keeps a newer same-revision sample from the list when a detail arrives late', async () => {
    const sample = checked_at => ({ id: 7, revision: 3, status: 'active', health: { targets: [{ checked_at }] } })
    api.fetchService.mockResolvedValueOnce(sample('2026-12-21T07:11:00Z'))
    const { result, wrapper, queryClient } = mountHook(() => useService(ref(7)))
    const recent = sample('2026-12-21T07:15:00Z')
    queryClient.setQueryData(['services', 'page', {}], { items: [recent] })
    await flushPromises()
    expect(result.data.value).toEqual(recent)
    wrapper.unmount()
  })

  it.each([403, 404])('drops all cached totals and tags before refreshing access after %i', async status => {
    const privatePage = {
      items: [{ id: 7, name: 'Private' }], total: 1, counts: { all: 1, web: 1 },
      facets: { tags: { private: 1 } }
    }
    const id = ref(null)
    api.fetchServicesPage.mockResolvedValue(privatePage)
    const { result, queryClient, wrapper } = mountHook(() => ({
      page: useServices({ facets: ['tags'] }), facets: useServiceFacets(), service: useService(id)
    }))
    await flushPromises()
    const inactive = ['services', 'page', { status: 'attention', page: 2 }]
    queryClient.setQueryData(inactive, { ...privatePage, items: [] })
    expect(result.facets.tags.value).toEqual([{ tag: 'private', count: 1 }])

    const requests = []
    api.fetchServicesPage.mockImplementation(() => new Promise((resolve, reject) => requests.push({ resolve, reject })))
    api.fetchService.mockRejectedValueOnce({ response: { status } })
    id.value = 7
    await flushPromises()
    expect(requests).toHaveLength(2)
    expect(queryClient.getQueryData(inactive)).toBeUndefined()
    expect(result.page.data.value).toBeUndefined()
    expect(result.facets.tags.value).toEqual([])
    for (const { reject } of requests) reject({ status: 503 })
    await flushPromises()
    expect(result.page.isError.value).toBe(true)
    expect(result.page.data.value).toBeUndefined()
    expect(result.facets.tags.value).toEqual([])

    api.fetchServicesPage.mockResolvedValue({ items: [{ id: 8 }], total: 1, facets: { tags: { new: 1 } } })
    await Promise.all([result.page.refetch(), result.facets.refetch()])
    expect(result.page.data.value.items).toEqual([{ id: 8 }])
    expect(result.facets.tags.value).toEqual([{ tag: 'new', count: 1 }])
    wrapper.unmount()
  })

  it('reconciles authorized totals and filter membership once the first monitor result lands', async () => {
    const synced = { id: 7, revision: 4, status: 'active', health: { targets: [{ state: 'unknown', reason: 'pending' }] } }
    const degraded = { ...synced, status: 'degraded', health: { targets: [{ state: 'unhealthy', status_code: 503 }] } }
    const counts = { all: 1, attention: 0, impaired: 0 }
    api.fetchServicesPage.mockResolvedValue({ items: [synced], total: 1, counts })
    const { result, queryClient, wrapper } = mountHook(() => ({
      page: useServices(), active: useServices({ status: 'active' })
    }))
    await flushPromises()
    const inactive = ['services', 'page', { status: 'attention', page: 2 }]
    queryClient.setQueryData(inactive, { items: [], total: 0, counts })
    api.fetchServicesPage.mockClear().mockImplementation(async ({ status }) => status === 'active'
      ? { items: [], total: 0 }
      : { items: [degraded], total: 1, counts: { all: 1, attention: 1, impaired: 1 } })
    refreshMonitoredRow(queryClient, degraded)
    await flushPromises()
    expect(api.fetchServicesPage).toHaveBeenCalledTimes(2)
    expect(result.page.data.value.items[0].status).toBe('degraded')
    expect(result.page.data.value.counts).toMatchObject({ attention: 1, impaired: 1 })
    expect(result.active.data.value).toMatchObject({ items: [], total: 0 })
    expect(queryClient.getQueryState(inactive).isInvalidated).toBe(true)
    wrapper.unmount()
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

  it('does not query without an id', async () => {
    const { wrapper } = mountHook(() => useService(ref('')))
    await flushPromises()
    expect(api.fetchService).not.toHaveBeenCalled()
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

  it('keeps a new service out of unrelated filters, later pages and sorts whose position is unknown', async () => {
    const created = { id: 9, kind: 'web', entry_agent_id: 'edge', name: 'New Site', status: 'pending' }
    api.createService.mockResolvedValue({ service: created, operation: null })
    const { result, queryClient, wrapper } = mountHook(() => useCreateService())
    const pages = [
      { tag: 'movies' }, { q: 'photos' }, { status: 'attention' }, { relay_listener_id: '4' },
      { egress_profile_id: 3 }, { via_agent_id: 'local' }, { agent_id: 'local' },
      { kind: 'port' }, { page: 2 }, { sort: 'name' }, { sort: '-traffic' }, { sort: 'id', page_size: 1 }
    ]
    const key = params => ['services', 'page', params]
    const all = sort => ['services', 'all', { sort }]
    for (const sort of [undefined, '-id', 'name']) queryClient.setQueryData(all(sort), [{ id: 2 }])
    for (const params of [...pages, { sort: '-id' }]) {
      queryClient.setQueryData(key(params), { items: [{ id: 2 }], total: params.page_size === 1 ? 40 : 1 })
    }
    await result.mutateAsync({ input: { kind: 'web' } })
    expect(queryClient.getQueryData(all())).toEqual([{ id: 2 }, created])
    expect(queryClient.getQueryData(all('-id'))).toEqual([created, { id: 2 }])
    expect(queryClient.getQueryData(all('name'))).toEqual([{ id: 2 }])
    for (const params of pages) expect(queryClient.getQueryData(key(params)).items).toEqual([{ id: 2 }])
    expect(queryClient.getQueryData(key({ sort: '-id' })).items).toEqual([created, { id: 2 }])
    expect(queryClient.getQueryData(['service', '9'])).toEqual(created)
    wrapper.unmount()
  })

  it('updates cached detail and matching list items immediately on updateService', async () => {
    const updated = { id: 3, kind: 'web', name: 'Updated Site', entry_agent_id: 'local' }
    api.updateService.mockResolvedValue({ service: updated })
    const { result, queryClient, wrapper } = mountHook(() => useUpdateService({ notify: false }))

    const pageKey = ['services', 'page', { page: 1, page_size: 20 }]
    queryClient.setQueryData(pageKey, {
      items: [{ id: 3, kind: 'web', name: 'Old Site', entry_agent_id: 'local' }],
      total: 1,
      page: 1,
      page_size: 20
    })

    await result.mutateAsync({ id: 3, input: { kind: 'web', name: 'Updated Site' } })

    expect(queryClient.getQueryData(['service', '3'])).toEqual(updated)
    expect(queryClient.getQueryData(pageKey).items[0].name).toBe('Updated Site')
    wrapper.unmount()
  })

  it('leaves field errors to the form and toasts other failures', async () => {
    api.createService.mockRejectedValueOnce(fieldError(409, 'service_conflict', [{ field: 'entry.listen_port', message: 'in use' }]))
    api.createService.mockRejectedValueOnce(new Error('network down'))
    const { result, wrapper } = mountHook(() => useCreateService())

    const conflict = await result.mutateAsync({ input: {} }).catch((error) => error)
    expect(conflict).toMatchObject({ conflict: true, fieldErrors: { 'entry.listen_port': 'in use' } })
    expect(messages.error).not.toHaveBeenCalled()

    await result.mutateAsync({ input: {} }).catch(() => {})
    expect(messages.error).toHaveBeenCalledTimes(1)
    wrapper.unmount()
  })

  it('can silence every toast', async () => {
    api.updateService.mockRejectedValueOnce(new Error('boom'))
    api.updateService.mockResolvedValueOnce({ service: { id: 3 } })
    const { result, invalidate, wrapper } = mountHook(() => useUpdateService({ notify: false }))

    await result.mutateAsync({ id: 3, input: {} }).catch(() => {})
    await result.mutateAsync({ id: 3, input: { kind: 'port' }, idempotencyKey: 'u' })

    expect(api.updateService).toHaveBeenLastCalledWith(3, { kind: 'port' }, { idempotencyKey: 'u' })
    expect(invalidatedKeys(invalidate)).toEqual(expect.arrayContaining([['service', '3']]))
    expect(messages.error).not.toHaveBeenCalled()
    expect(messages.success).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('patches, deletes, retries and drives the cutover by id', async () => {
    for (const fn of [api.patchService, api.deleteService, api.retryService, api.completeServiceCutover, api.cancelServiceCutover]) {
      fn.mockResolvedValue({ service: { id: 4 } })
    }
    const { result, wrapper } = mountHook(() => ({
      patch: usePatchService(),
      remove: useDeleteService(),
      retry: useRetryService(),
      complete: useCompleteServiceCutover(),
      cancel: useCancelServiceCutover()
    }))

    await result.patch.mutateAsync({ id: 4, patch: { name: 'N' } })
    await result.remove.mutateAsync({ id: 4, idempotencyKey: 'd' })
    await result.retry.mutateAsync(4)
    await result.complete.mutateAsync(4)
    await result.cancel.mutateAsync({ id: 4 })

    expect(api.patchService).toHaveBeenCalledWith(4, { name: 'N' }, { idempotencyKey: undefined })
    expect(api.deleteService).toHaveBeenCalledWith(4, { idempotencyKey: 'd' })
    expect(api.retryService).toHaveBeenCalledWith(4, { idempotencyKey: undefined })
    expect(api.completeServiceCutover).toHaveBeenCalledWith(4, { idempotencyKey: undefined })
    expect(api.cancelServiceCutover).toHaveBeenCalledWith(4, { idempotencyKey: undefined })
    wrapper.unmount()
  })

  it('previews without toasts and diagnoses by service id', async () => {
    api.previewService.mockResolvedValue({ valid: true, errors: [], plan: {} })
    api.diagnoseService.mockResolvedValue({ task_id: 't', agent_id: 'edge' })
    const { result, wrapper } = mountHook(() => ({ preview: useServicePreview(), diagnose: useDiagnoseService(), legacy: useDiagnoseRule('ignored') }))

    await result.preview.mutateAsync({ input: { kind: 'web' }, id: 5 })
    await result.diagnose.mutateAsync({ id: 5 })
    await result.legacy.mutateAsync({ id: 6, agentId: 'edge' })

    expect(api.previewService).toHaveBeenCalledWith({ kind: 'web' }, { id: 5 })
    expect(api.diagnoseService).toHaveBeenNthCalledWith(1, 5)
    expect(api.diagnoseService).toHaveBeenNthCalledWith(2, 6)
    wrapper.unmount()
  })

  it('reports partial batch failures', async () => {
    api.batchServices.mockResolvedValue({ action: 'enable', items: [{ id: 1, ok: true }, { id: 2, ok: false }], succeeded: 1, failed: 1 })
    const { result, invalidate, wrapper } = mountHook(() => useBatchServices())

    await result.mutateAsync({ action: 'enable', ids: [1, 2] })

    expect(api.batchServices).toHaveBeenCalledWith('enable', [1, 2], { idempotencyKey: undefined })
    expect(invalidatedKeys(invalidate)).toEqual(expect.arrayContaining([['services'], ['service', '1'], ['service', '2']]))
    expect(messages.warning).toHaveBeenCalledTimes(1)
    wrapper.unmount()
  })
})

describe('formatServiceMutationError', () => {
  it('turns the master DNS target constraint into an actionable message', () => {
    const error = new Error('request failed')
    error.response = { data: { message: 'invalid argument: master_cf_dns certificates can only target the local master agent; use local_http01 for remote agents' } }

    expect(formatServiceMutationError(error).message).toBe('远程节点不能使用主控 DNS 证书，请改用“节点 HTTP-01”证书，或把入口放在本地主控节点。')
  })

  it('explains forbidden services and preserves unrelated errors', () => {
    const forbidden = new Error('forbidden')
    forbidden.status = 403
    expect(formatServiceMutationError(forbidden).message).toBe('没有权限操作该服务或它引用的资源')

    const error = new Error('network unavailable')
    expect(formatServiceMutationError(error)).toBe(error)
  })
})
