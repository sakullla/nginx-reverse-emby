import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import { mount } from '@vue/test-utils'
import { computed, defineComponent, nextTick, ref } from 'vue'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { setAuthToken, clearAuthToken } from '../api/authState.js'
import { useAgentMonitorStream, AGENT_MONITOR_QUERY_KEY, applyAgentMonitorMessage } from './useAgentMonitorStream.js'
import * as api from '../api'

vi.mock('../api', async (importOriginal) => {
  const actual = await importOriginal()
  return {
    ...actual,
    consumeAgentMonitorStream: vi.fn()
  }
})

function createQueryClient() {
  return new QueryClient({
    defaultOptions: {
      queries: { retry: false },
      mutations: { retry: false }
    }
  })
}

function mountHarness(queryClient, options = {}) {
  let exposed
  const Harness = defineComponent({
    setup() {
      exposed = useAgentMonitorStream(options)
      return () => null
    }
  })
  const wrapper = mount(Harness, {
    global: {
      plugins: [[VueQueryPlugin, { queryClient }]]
    }
  })
  return { wrapper, exposed }
}

describe('useAgentMonitorStream', () => {
  it('publishes one ordered list per reconnect and ignores version targets older than a saved lock', () => {
    const client = createQueryClient()
    const sha = '1'.repeat(64)
    const pin = { desired_revision: 9, desired_version: 'sha256:' + sha, desired_package_sha256: sha,
      runtime_package_sha256: sha, package_sync_status: 'aligned' }
    client.setQueryData(['agents'], [{ id: 'b', ...pin }, { id: 'a', desired_version: 'v2', desired_package_sha256: sha }])
    const updates = []
    const stop = client.getQueryCache().subscribe(({ type, query }) => {
      if (type === 'updated' && query.queryKey[0] === 'agents') updates.push(query.state.data)
    })
    applyAgentMonitorMessage(client, { type: 'snapshot', payload: { agents: [
      { id: 'a', desired_version: 'v2', desired_package_sha256: '', package_sync_status: 'unavailable' },
      { id: 'b', desired_revision: 8, desired_version: '', desired_package_sha256: '2'.repeat(64),
        package_sync_status: 'pending', status: 'online' }
    ] } })
    stop()
    expect(updates).toHaveLength(1)
    expect(updates[0]).toMatchObject([
      { id: 'b', status: 'online', ...pin },
      { id: 'a', desired_package_sha256: '', package_sync_status: 'unavailable' }
    ])
    applyAgentMonitorMessage(client, { type: 'update', payload: { agent: {
      id: 'b', desired_revision: 10, desired_version: '', desired_package_sha256: '3'.repeat(64), package_sync_status: 'pending'
    } } })
    expect(client.getQueryData(['agents'])[0]).toMatchObject({ desired_version: '', package_sync_status: 'pending' })
    client.clear()
  })

  beforeEach(() => {
    vi.useFakeTimers()
    setAuthToken('panel-secret')
    api.consumeAgentMonitorStream.mockReset()
  })

  afterEach(() => {
    clearAuthToken()
    vi.clearAllTimers()
    vi.useRealTimers()
  })

  it('merges snapshot and update messages into monitor and agents caches', async () => {
    const queryClient = createQueryClient()
    queryClient.setQueryData(['agents'], [{ id: 'edge-1', name: 'Old Edge', status: 'offline' }])
    api.consumeAgentMonitorStream.mockImplementation(async ({ onMessage }) => {
      onMessage({ type: 'snapshot', payload: { agents: [{ id: 'edge-1', name: 'Edge 1', status: 'online' }] } })
      onMessage({ type: 'update', payload: { agent: { id: 'edge-1', status: 'offline', last_seen_ip: '203.0.113.9' } } })
    })

    const { wrapper, exposed } = mountHarness(queryClient, { reconnectDelay: -1 })
    await nextTick()
    await vi.dynamicImportSettled()

    expect(exposed.data.value).toEqual([{ id: 'edge-1', name: 'Edge 1', status: 'offline', last_seen_ip: '203.0.113.9' }])
    expect(queryClient.getQueryData(AGENT_MONITOR_QUERY_KEY)).toEqual(exposed.data.value)
    expect(queryClient.getQueryData(['agents'])[0]).toMatchObject({
      id: 'edge-1',
      name: 'Edge 1',
      status: 'offline',
      last_seen_ip: '203.0.113.9',
      monitor: expect.objectContaining({ id: 'edge-1', status: 'offline' })
    })
    expect(exposed.status.value).toBe('disconnected')
    wrapper.unmount()
  })

  it('aborts the stream when disabled', async () => {
    const enabled = computed(() => true)
    const queryClient = createQueryClient()
    const signals = []
    let resolveStream
    api.consumeAgentMonitorStream.mockImplementation(({ signal }) => {
      signals.push(signal)
      return new Promise((resolve) => {
        resolveStream = resolve
      })
    })

    const { wrapper } = mountHarness(queryClient, { enabled, reconnectDelay: -1 })
    await nextTick()
    expect(signals).toHaveLength(1)
    expect(signals[0].aborted).toBe(false)

    wrapper.unmount()
    expect(signals[0].aborted).toBe(true)
    resolveStream()
  })

  it('starts and stops the stream when enabled changes dynamically', async () => {
    const enabled = ref(true)
    const queryClient = createQueryClient()
    const signals = []
    api.consumeAgentMonitorStream.mockImplementation(({ signal, onMessage }) => {
      signals.push(signal)
      onMessage({ type: 'snapshot', payload: { agents: [{ id: 'edge-1', status: 'online' }] } })
      return new Promise(() => {})
    })

    const { wrapper, exposed } = mountHarness(queryClient, { enabled, reconnectDelay: -1 })
    await nextTick()
    expect(signals).toHaveLength(1)
    expect(signals[0].aborted).toBe(false)
    expect(exposed.active.value).toBe(true)

    enabled.value = false
    await nextTick()
    await Promise.resolve()
    expect(signals[0].aborted).toBe(true)
    expect(exposed.status.value).toBe('idle')
    expect(exposed.active.value).toBe(false)

    enabled.value = true
    await nextTick()
    await Promise.resolve()
    expect(signals).toHaveLength(2)
    expect(signals[1].aborted).toBe(false)
    expect(exposed.active.value).toBe(true)

    wrapper.unmount()
  })

  it('schedules a reconnect after stream errors', async () => {
    const queryClient = createQueryClient()
    let rejectFirst
    api.consumeAgentMonitorStream.mockImplementationOnce(() => new Promise((_, reject) => {
      rejectFirst = reject
    }))
    api.consumeAgentMonitorStream.mockImplementation(() => new Promise(() => {}))

    const { wrapper, exposed } = mountHarness(queryClient, { reconnectDelay: 25 })
    await nextTick()
    rejectFirst(new Error('network down'))
    await Promise.resolve()
    await Promise.resolve()
    expect(exposed.status.value).toBe('error')
    expect(api.consumeAgentMonitorStream).toHaveBeenCalledTimes(1)

    await vi.advanceTimersByTimeAsync(25)
    expect(api.consumeAgentMonitorStream).toHaveBeenCalledTimes(2)
    wrapper.unmount()
  })

  it('preserves monitor data while reconnecting after the backend closes the stream', async () => {
    const queryClient = createQueryClient()
    let resolveFirst
    api.consumeAgentMonitorStream.mockImplementationOnce(async ({ onMessage }) => {
      onMessage({ type: 'snapshot', payload: { agents: [{ id: 'edge-1', status: 'online' }] } })
      return new Promise((resolve) => { resolveFirst = resolve })
    })
    api.consumeAgentMonitorStream.mockImplementation(() => new Promise(() => {}))

    const { wrapper, exposed } = mountHarness(queryClient, { reconnectDelay: 25 })
    await nextTick()
    expect(exposed.data.value).toEqual([{ id: 'edge-1', status: 'online' }])

    resolveFirst()
    await Promise.resolve()
    await Promise.resolve()
    expect(exposed.status.value).toBe('disconnected')
    expect(exposed.active.value).toBe(false)
    expect(exposed.data.value).toEqual([{ id: 'edge-1', status: 'online' }])

    await vi.advanceTimersByTimeAsync(25)
    expect(api.consumeAgentMonitorStream).toHaveBeenCalledTimes(2)
    expect(exposed.data.value).toEqual([{ id: 'edge-1', status: 'online' }])

    wrapper.unmount()
  })

  it('does not regress cached DDNS fields when a monitor update omits them', async () => {
    const queryClient = createQueryClient()
    queryClient.setQueryData(['agents'], [{
      id: 'edge-1',
      name: 'Edge 1',
      status: 'online',
      last_seen_ipv4: '203.0.113.10',
      last_seen_ipv6: '2001:db8::10',
      ddns_domain: 'edge.example.com',
      ddns_status: { status: 'ok' }
    }])
    // The update carries status only — DDNS fields must be retained from cache.
    api.consumeAgentMonitorStream.mockImplementation(async ({ onMessage }) => {
      onMessage({ type: 'update', payload: { agent: { id: 'edge-1', status: 'offline' } } })
    })

    const { wrapper } = mountHarness(queryClient, { reconnectDelay: -1 })
    await nextTick()
    await vi.dynamicImportSettled()

    const merged = queryClient.getQueryData(['agents'])[0]
    expect(merged).toMatchObject({
      status: 'offline',
      last_seen_ipv4: '203.0.113.10',
      last_seen_ipv6: '2001:db8::10',
      ddns_domain: 'edge.example.com',
      ddns_status: { status: 'ok' }
    })
    wrapper.unmount()
  })

  it('keeps the running package identity while an upgrade heartbeat reports the target digest', async () => {
    const queryClient = createQueryClient()
    queryClient.setQueryData(['agents'], [{
      id: 'edge-1',
      runtime_package_version: '1.0.0',
      runtime_package_platform: 'linux',
      runtime_package_arch: 'amd64',
      runtime_package_sha256: 'a'.repeat(64),
      desired_package_sha256: 'b'.repeat(64),
      package_sync_status: 'pending'
    }])
    api.consumeAgentMonitorStream.mockImplementation(async ({ onMessage }) => {
      onMessage({
        type: 'update',
        payload: {
          agent: {
            id: 'edge-1',
            runtime_package_version: '2.0.0',
            runtime_package_platform: 'linux',
            runtime_package_arch: 'amd64',
            runtime_package_sha256: 'b'.repeat(64),
            desired_package_sha256: 'b'.repeat(64),
            package_sync_status: 'aligned'
          }
        }
      })
    })

    const { wrapper } = mountHarness(queryClient, { reconnectDelay: -1 })
    await nextTick()
    await vi.dynamicImportSettled()

    expect(queryClient.getQueryData(['agents'])[0]).toMatchObject({
      runtime_package_version: '1.0.0',
      runtime_package_platform: 'linux',
      runtime_package_arch: 'amd64',
      runtime_package_sha256: 'a'.repeat(64),
      desired_package_sha256: 'b'.repeat(64),
      package_sync_status: 'pending'
    })
    wrapper.unmount()
  })

  it('accepts a completed upgrade once the cached running digest already matches the target', async () => {
    const digest = 'b'.repeat(64)
    const queryClient = createQueryClient()
    queryClient.setQueryData(['agents'], [{
      id: 'edge-1',
      runtime_package_version: '2.0.0',
      runtime_package_platform: 'linux',
      runtime_package_arch: 'amd64',
      runtime_package_sha256: digest,
      desired_package_sha256: digest,
      package_sync_status: 'aligned'
    }])
    api.consumeAgentMonitorStream.mockImplementation(async ({ onMessage }) => {
      onMessage({
        type: 'update',
        payload: {
          agent: {
            id: 'edge-1',
            runtime_package_version: '2.0.0',
            runtime_package_platform: 'linux',
            runtime_package_arch: 'amd64',
            runtime_package_sha256: digest,
            desired_package_sha256: digest,
            package_sync_status: 'aligned'
          }
        }
      })
    })

    const { wrapper } = mountHarness(queryClient, { reconnectDelay: -1 })
    await nextTick()
    await vi.dynamicImportSettled()

    expect(queryClient.getQueryData(['agents'])[0]).toMatchObject({
      runtime_package_version: '2.0.0',
      runtime_package_sha256: digest,
      desired_package_sha256: digest,
      package_sync_status: 'aligned'
    })
    wrapper.unmount()
  })

  it('merges DDNS fields carried by a monitor snapshot into the agents cache', async () => {
    const queryClient = createQueryClient()
    queryClient.setQueryData(['agents'], [{ id: 'edge-1', name: 'Edge 1', status: 'offline' }])
    api.consumeAgentMonitorStream.mockImplementation(async ({ onMessage }) => {
      onMessage({
        type: 'snapshot',
        payload: {
          agents: [{
            id: 'edge-1',
            name: 'Edge 1',
            status: 'online',
            last_seen_ipv4: '203.0.113.77',
            ddns_domain: 'edge.example.com',
            ddns_status: { status: 'idle' }
          }]
        }
      })
    })

    const { wrapper } = mountHarness(queryClient, { reconnectDelay: -1 })
    await nextTick()
    await vi.dynamicImportSettled()

    const merged = queryClient.getQueryData(['agents'])[0]
    expect(merged).toMatchObject({
      last_seen_ipv4: '203.0.113.77',
      ddns_domain: 'edge.example.com',
      ddns_status: { status: 'idle' }
    })
    wrapper.unmount()
  })
})
