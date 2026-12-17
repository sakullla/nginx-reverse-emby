import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import { mount } from '@vue/test-utils'
import { defineComponent, nextTick, ref } from 'vue'
import { VueQueryPlugin, QueryClient } from '@tanstack/vue-query'
import { serviceMatchesSearch, useGlobalSearch } from './useGlobalSearch.js'
import * as api from '../api'

vi.mock('../api', async (importOriginal) => {
  const actual = await importOriginal()
  return {
    ...actual,
    fetchAllServices: vi.fn(() => Promise.resolve([
      { id: 12, name: 'Emby', entry_agent_id: 'edge', entry: { frontend_url: 'https://media.example.com' }, backends: [{ url: 'http://10.0.0.5:8096' }], tags: [] },
      { id: 30, name: 'SSH', entry_agent_id: 'local', entry: { protocol: 'tcp', listen_port: 2222 }, backends: [{ host: '10.0.0.6', port: 22 }], tags: ['ops'] }
    ]))
  }
})

function createQueryClient() {
  return new QueryClient({ defaultOptions: { queries: { retry: false } } })
}

function mountHarness(queryClient, queryRef) {
  const Harness = defineComponent({
    setup() {
      useGlobalSearch(queryRef)
      return () => null
    }
  })
  return mount(Harness, {
    global: {
      plugins: [[VueQueryPlugin, { queryClient }]]
    }
  })
}

describe('useGlobalSearch', () => {
  beforeEach(() => {
    vi.useFakeTimers()
  })

  afterEach(() => {
    vi.useRealTimers()
    vi.clearAllMocks()
  })

  it('clears pending debounce timer on scope dispose', async () => {
    const clearTimeoutSpy = vi.spyOn(global, 'clearTimeout')
    const queryClient = createQueryClient()
    const query = ref('')
    const wrapper = mountHarness(queryClient, query)
    await nextTick()

    query.value = 'test'
    await nextTick()
    clearTimeoutSpy.mockClear()

    // Timer is pending; unmount before it fires
    wrapper.unmount()

    expect(clearTimeoutSpy).toHaveBeenCalled()
  })

  it('searches services by name, domain, port, backend and id, grouped by entry node', async () => {
    const queryClient = createQueryClient()
    const query = ref('')
    let search
    const Harness = defineComponent({
      setup() {
        search = useGlobalSearch(query)
        return () => null
      }
    })
    const wrapper = mount(Harness, { global: { plugins: [[VueQueryPlugin, { queryClient }]] } })

    query.value = 'media.example'
    await nextTick()
    vi.advanceTimersByTime(400)
    await vi.runAllTimersAsync()

    expect(api.fetchAllServices).toHaveBeenCalled()
    expect(search.data.value).toEqual([{ agentId: 'edge', services: [expect.objectContaining({ id: 12 })] }])
    wrapper.unmount()
  })

  it('matches every searchable service field', () => {
    const port = { id: 30, name: 'SSH', entry: { listen_port: 2222, sni_hosts: ['a.example.com'] }, backends: [{ host: '10.0.0.6', port: 22 }], tags: ['ops'] }
    expect(serviceMatchesSearch(port, '2222')).toBe(true)
    expect(serviceMatchesSearch(port, '#30')).toBe(true)
    expect(serviceMatchesSearch(port, '#id=30')).toBe(true)
    expect(serviceMatchesSearch(port, '10.0.0.6:22')).toBe(true)
    expect(serviceMatchesSearch(port, 'a.example')).toBe(true)
    expect(serviceMatchesSearch(port, 'OPS')).toBe(true)
    expect(serviceMatchesSearch(port, 'emby')).toBe(false)
    expect(serviceMatchesSearch(port, '')).toBe(false)
  })
})
