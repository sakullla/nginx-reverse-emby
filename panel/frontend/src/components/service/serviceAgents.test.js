import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h, ref } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import { agentFromOption, agentsFromServices, mergeAgentLists, useAgentFleet, useAgentLookup } from './serviceAgents.js'

const mockFetchAgentOptions = vi.fn()
const mockFetchAgents = vi.fn()

vi.mock('../../context/useAuthState', () => ({
  useAuthState: () => ({ hasToken: ref(true) })
}))

vi.mock('../../api', async (importOriginal) => {
  const actual = await importOriginal()
  return {
    ...actual,
    fetchAgentOptions: (...args) => mockFetchAgentOptions(...args),
    fetchAgents: (...args) => mockFetchAgents(...args)
  }
})

const ROWS = [
  { id: 'local', name: 'Local', status: 'online', online: true, host: 'local', tags: [] },
  { id: 'edge-1', name: 'Edge HK', status: 'online', online: true, host: 'hk', tags: ['hk'] },
  { id: 'edge-old', name: 'Old', status: 'offline', online: false, host: 'old', tags: [] }
]

let wrapper = null
let client = null

function run(setup) {
  client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  let result
  wrapper = mount(defineComponent({ setup() { result = setup(); return () => h('div') } }), {
    global: { plugins: [[VueQueryPlugin, { queryClient: client }]] }
  })
  return result
}

beforeEach(() => {
  mockFetchAgents.mockReset()
  mockFetchAgentOptions.mockReset()
  mockFetchAgentOptions.mockImplementation(async (params = {}) => {
    let rows = ROWS
    if (params.ids) rows = rows.filter((row) => params.ids.includes(row.id))
    if (params.status === 'online') rows = rows.filter((row) => row.online)
    if (params.status === 'upgrade') rows = rows.filter((row) => row.id === 'edge-old')
    return { items: rows.slice(0, params.pageSize || 50), total: rows.length, page: 1, page_size: params.pageSize || 50 }
  })
})

afterEach(() => {
  wrapper?.unmount()
  client?.clear()
})

describe('serviceAgents', () => {
  it('maps option rows and service node payloads to agent-like rows and merges them', () => {
    expect(agentFromOption(ROWS[2])).toMatchObject({ id: 'edge-old', name: 'Old', status: 'offline', host: 'old', public_host: 'old' })
    expect(agentFromOption({})).toBeNull()
    const fromServices = agentsFromServices([
      { nodes: [{ agent_id: 'edge-1', name: 'Edge HK', online: true }, { agent_id: 'edge-old', state: 'blocked', blocked: 'needs_upgrade' }] },
      { nodes: [{ agent_id: 'edge-1', name: 'dup' }] }
    ])
    expect(fromServices).toEqual([
      { id: 'edge-1', name: 'Edge HK', status: 'online', config_blocked: '' },
      { id: 'edge-old', name: 'edge-old', status: 'online', config_blocked: 'needs_upgrade' }
    ])
    expect(mergeAgentLists([{ id: 'a', name: 'A', host: '' }], [{ id: 'a', name: 'other', host: 'h' }, { id: 'b', name: 'B' }]))
      .toEqual([{ id: 'a', name: 'A', host: 'h' }, { id: 'b', name: 'B' }])
  })

  it('learns the fleet size in a single request when /agents/options returns counts', async () => {
    mockFetchAgentOptions.mockImplementationOnce(async () => ({
      items: ROWS.filter((row) => row.online).slice(0, 2),
      total: 2,
      page: 1,
      page_size: 2,
      counts: { all: 3, online: 2, offline: 1, failed: 0, upgrade: 1 }
    }))
    const fleet = run(() => useAgentFleet({ withUpgrade: true }))
    await flushPromises()
    expect(mockFetchAgentOptions).toHaveBeenCalledTimes(1)
    expect(fleet.loaded.value).toBe(true)
    expect(fleet.total.value).toBe(3)
    expect(fleet.onlineTotal.value).toBe(2)
    expect(fleet.upgradeTotal.value).toBe(1)
    expect(fleet.singleNode.value).toBe(false)
    expect(fleet.onlineAgents.value.map((agent) => agent.id)).toEqual(['local', 'edge-1'])
  })

  it('learns the fleet size from one-row option pages, never from the full /agents list', async () => {
    const fleet = run(() => useAgentFleet({ withUpgrade: true }))
    await flushPromises()
    const calls = mockFetchAgentOptions.mock.calls.map(([params]) => params)
    expect(calls).toHaveLength(3)
    for (const params of calls) expect(params.pageSize).toBeLessThanOrEqual(2)
    expect(fleet.total.value).toBe(3)
    expect(fleet.onlineTotal.value).toBe(2)
    expect(fleet.upgradeTotal.value).toBe(1)
    expect(fleet.singleNode.value).toBe(false)
    expect(fleet.onlineAgents.value.map((agent) => agent.id)).toEqual(['local', 'edge-1'])
    expect(mockFetchAgents).not.toHaveBeenCalled()
  })

  it('looks up specific ids and flags the ones that need an upgrade', async () => {
    const lookup = run(() => useAgentLookup(['edge-old', '', 'local', 'local'], { upgradeIds: ['edge-old'] }))
    await flushPromises()
    const calls = mockFetchAgentOptions.mock.calls.map(([params]) => params)
    expect(calls).toContainEqual(expect.objectContaining({ ids: ['edge-old', 'local'], pageSize: 2 }))
    expect(calls).toContainEqual(expect.objectContaining({ ids: ['edge-old'], status: 'upgrade' }))
    const byId = Object.fromEntries(lookup.agents.value.map((agent) => [agent.id, agent]))
    expect(byId['edge-old'].config_blocked).toBe('needs_upgrade')
    expect(byId.local.config_blocked).toBe('')
  })

  it('reuses fresh cached agent options and skips status=upgrade when upgradeCheckEnabled is false', async () => {
    client = new QueryClient({ defaultOptions: { queries: { retry: false, staleTime: 30_000 } } })
    client.setQueryData(['agent-options', 'infinite', { pageSize: 50 }], {
      pages: [{ items: ROWS, total: ROWS.length, page: 1, page_size: 50 }],
      pageParams: [1]
    })
    let lookup
    wrapper = mount(defineComponent({
      setup() {
        lookup = useAgentLookup(['local', 'edge-1'], { upgradeIds: ['local'], upgradeCheckEnabled: false })
        return () => h('div')
      }
    }), {
      global: { plugins: [[VueQueryPlugin, { queryClient: client }]] }
    })
    await flushPromises()
    expect(mockFetchAgentOptions).not.toHaveBeenCalled()
    expect(lookup.ready.value).toBe(true)
    expect(lookup.agents.value.map((agent) => agent.id)).toEqual(['edge-1', 'local'])
  })
})
