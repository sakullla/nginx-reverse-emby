import { QueryClient } from '@tanstack/vue-query'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { setAuthToken, clearAuthToken } from '../api/authState.js'
import { applyAgentMonitorMessage } from './useAgentMonitorStream.js'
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
})
