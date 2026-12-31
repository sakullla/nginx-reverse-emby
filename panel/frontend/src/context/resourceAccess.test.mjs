import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import { QueryClient, useQuery, VueQueryPlugin } from '@tanstack/vue-query'
import { useResourceAccess, useResourceResult } from './resourceAccess.js'
import { useAgentsPage } from '../hooks/useAgentsPage.js'
import { useCertificatesList } from '../hooks/useCertificates.js'
import { useRelayListenersList } from '../hooks/useRelayListeners.js'
import { useEgressProfiles } from '../hooks/useEgressProfiles.js'

const requestPage = vi.fn()
vi.mock('./useAuthState.js', () => ({ useAuthState: () => ({ hasToken: ref(true) }) }))
vi.mock('../api', () => ({
  fetchAgentsPage: params => requestPage(params),
  fetchCertificatesPage: params => requestPage(params),
  fetchRelayListenersPage: params => requestPage(params),
  fetchEgressProfiles: () => requestPage()
}))

const actor = ref(null)
const loading = ref(false)
const error = ref(null)
vi.mock('./useAccessControl.js', () => ({
  useAccessControl: () => ({ actor, loading, error })
}))

beforeEach(() => {
  actor.value = null
  loading.value = false
  error.value = null
})

describe('resource access', () => {
  it('isolates resource read, write, administration and wildcard privileges', () => {
    const { canRead, canWrite, canAdmin, canAll } = useResourceAccess()
    const allowed = () => [canRead.value, canWrite.value, canAdmin.value, canAll.value]
    actor.value = { permissions: [] }
    expect(allowed()).toEqual([false, false, false, false])
    actor.value = { permissions: ['resource.read'] }
    expect(allowed()).toEqual([true, false, false, false])
    actor.value = { permissions: ['resource.write'] }
    expect(allowed()).toEqual([false, true, false, false])
    actor.value = { permissions: ['system.admin'] }
    expect(allowed()).toEqual([false, false, true, false])
    actor.value = { permissions: ['*'] }
    expect(allowed()).toEqual([true, true, true, true])
  })

  it('keeps old panels compatible without granting write access on a failed identity refresh', () => {
    const { canRead, canWrite, canAdmin } = useResourceAccess()
    loading.value = true
    expect(canWrite.value).toBe(false)
    loading.value = false
    actor.value = { username: 'legacy' }
    expect(canWrite.value).toBe(true)
    actor.value = null
    error.value = { response: { status: 404 } }
    expect(canAdmin.value).toBe(true)
    error.value = { status: 500 }
    expect(canRead.value).toBe(true)
    expect(canWrite.value).toBe(false)
    expect(canAdmin.value).toBe(false)
    error.value = { status: 403 }
    expect(canRead.value).toBe(false)
    error.value = { response: { status: 401 } }
    expect(canRead.value).toBe(false)
  })

  it.each([
    ['nodes', useAgentsPage],
    ['certificates', useCertificatesList],
    ['listeners', useRelayListenersList],
    ['egress', useEgressProfiles]
  ])('removes old %s across remounts and filter changes until a successful read', async (name, useList) => {
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    const q = ref('private')
    const page = label => {
      const items = [{ id: 7, name: label }]
      return name === 'egress' ? items : { items, total: 1 }
    }
    requestPage.mockReset().mockResolvedValueOnce(page('before denial'))
    let result
    const open = () => mount({
      setup() {
        result = useResourceResult(useList({ q }))
        return () => {
          const data = result.data.value
          return (data?.items || data)?.[0]?.name || 'hidden'
        }
      }
    }, { global: { plugins: [[VueQueryPlugin, { queryClient: client }]] } })
    let wrapper = open()
    try {
      await flushPromises()
      expect(wrapper.text()).toBe('before denial')
      requestPage.mockRejectedValueOnce({ status: 403 })
      await result.refetch()
      expect(wrapper.text()).toBe('hidden')
      requestPage.mockRejectedValueOnce({ status: 503 })
      await result.refetch()
      expect(wrapper.text()).toBe('hidden')
      wrapper.unmount()
      let resolve
      requestPage.mockReturnValueOnce(new Promise(done => { resolve = done }))
      wrapper = open()
      expect(result.isFetching.value).toBe(true)
      expect(wrapper.text()).toBe('hidden')
      if (name !== 'egress') {
        requestPage.mockResolvedValueOnce(page('public result'))
        q.value = 'public'
        await flushPromises()
        expect(wrapper.text()).toBe('public result')
        q.value = 'private'
        await flushPromises()
        expect(result.isFetching.value).toBe(true)
        expect(result.isPlaceholderData.value).toBe(true)
        expect(wrapper.text()).toBe('hidden')
      }
      resolve(page('recovered'))
      await flushPromises()
      expect(wrapper.text()).toBe('recovered')
    } finally {
      wrapper.unmount()
      client.clear()
    }
  })

  it('drops the denied snapshot on the first failed attempt even if the automatic retry returns 503', async () => {
    const client = new QueryClient({ defaultOptions: { queries: { retry: 1, retryDelay: 0 } } })
    const key = ['agents', 'detail', 'node-51']
    const sibling = ['agents', 'detail', 'node-52']
    client.setQueryData(sibling, { name: 'independent' })
    const request = vi.fn().mockResolvedValueOnce({ name: 'old' })
      .mockRejectedValueOnce({ response: { status: 403 } })
      .mockRejectedValueOnce({ status: 503 })
      .mockResolvedValueOnce({ name: 'new' })
    let result
    const wrapper = mount({
      setup() {
        result = useResourceResult(useQuery({ queryKey: key, queryFn: request }))
        return () => result.data.value?.name || 'hidden'
      }
    }, { global: { plugins: [[VueQueryPlugin, { queryClient: client }]] } })
    try {
      await flushPromises()
      expect(wrapper.text()).toBe('old')
      await result.refetch()
      expect(request).toHaveBeenCalledTimes(3)
      expect(client.getQueryState(key).error.status).toBe(503)
      expect(client.getQueryData(key)).toBeUndefined()
      expect(client.getQueryData(sibling)).toEqual({ name: 'independent' })
      expect(wrapper.text()).toBe('hidden')
      await result.refetch()
      expect(wrapper.text()).toBe('new')
    } finally {
      wrapper.unmount()
      client.clear()
    }
  })

  it('keeps snapshots for transient failures but needs a successful reread after denial', async () => {
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    const request = vi.fn().mockResolvedValueOnce('old node')
    const permitted = ref(true)
    let result
    const wrapper = mount({
      setup() {
        const query = useQuery({ queryKey: ['node'], queryFn: request })
        result = useResourceResult(query, permitted)
        return () => result.data.value || 'unavailable'
      }
    }, { global: { plugins: [[VueQueryPlugin, { queryClient: client }]] } })
    try {
      await vi.waitFor(() => expect(wrapper.text()).toBe('old node'))
      request.mockRejectedValueOnce({ status: 503 })
      await result.refetch()
      expect(wrapper.text()).toBe('old node')
      request.mockRejectedValueOnce({ response: { status: 403 } })
      await result.refetch()
      expect(wrapper.text()).toBe('unavailable')
      request.mockRejectedValueOnce(new Error('temporary'))
      await result.refetch()
      expect(wrapper.text()).toBe('unavailable')
      let finish
      request.mockReturnValueOnce(new Promise(resolve => { finish = resolve }))
      const pending = result.refetch()
      expect(result.data.value).toBeUndefined()
      finish('new node')
      await pending
      expect(wrapper.text()).toBe('new node')
      permitted.value = false
      expect(result.data.value).toBeUndefined()
    } finally {
      wrapper.unmount()
      client.clear()
    }
  })
})
