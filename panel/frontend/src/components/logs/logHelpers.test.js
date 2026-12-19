import { QueryClient } from '@tanstack/vue-query'
import { describe, expect, it, vi } from 'vitest'
import { agentOptionsQueryOptions } from '../../hooks/useAgentOptions.js'
import { fetchLogNodes, resolvePreferredLogNode } from './logHelpers.js'

function apiWith(rows) {
  return {
    fetchAgentOptions: vi.fn(async (params = {}) => ({
      items: rows.filter((row) => !params.ids || params.ids.includes(row.id)),
      total: rows.length
    }))
  }
}

describe('log node lookups', () => {
  it('share the NodePicker ids cache entry, so the same ids are requested once', async () => {
    const queryClient = new QueryClient()
    const api = apiWith([{ id: 'local', name: '本机', status: 'online', online: true }])

    const [node] = await fetchLogNodes(api, ['local'], { queryClient })
    expect(node).toMatchObject({ id: 'local', name: '本机', status: 'online' })

    // The picker chip (useAgentOptionsByIds(['local'])) reads this key.
    const pickerKey = agentOptionsQueryOptions({ ids: ['local'], pageSize: 1 }).queryKey
    expect(queryClient.getQueryData(pickerKey)?.items?.[0]?.id).toBe('local')

    await fetchLogNodes(api, ['local'], { queryClient })
    await resolvePreferredLogNode(api, { queryClient })
    expect(api.fetchAgentOptions).toHaveBeenCalledTimes(1)
    queryClient.clear()
  })

  it('falls back to a direct request without a query client', async () => {
    const api = apiWith([{ id: 'edge', name: 'Edge', status: 'offline', online: false }])
    const [node] = await fetchLogNodes(api, ['edge'])
    expect(node).toMatchObject({ id: 'edge', status: 'offline' })
    expect(api.fetchAgentOptions).toHaveBeenCalledWith({ ids: ['edge'], pageSize: 1 })
  })
})
