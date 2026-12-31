import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { mount } from '@vue/test-utils'
import { QueryClient, useQuery, VueQueryPlugin } from '@tanstack/vue-query'
import { useResourceAccess, useResourceResult } from './resourceAccess.js'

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
