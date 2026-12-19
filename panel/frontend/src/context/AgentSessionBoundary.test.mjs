import { flushPromises, mount } from '@vue/test-utils'
import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import { defineComponent } from 'vue'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { AgentProvider, useAgent } from './AgentContext.js'
import { clearCredentials, setAuthToken } from '../api/authState'
import { bindCredentialIdentityBoundary } from '../api/identityBoundary'
import { useSystemInfo } from '../hooks/useSystemInfo'

const { fetchSystemInfo, fetchAgentOptions, fetchAgents } = vi.hoisted(() => ({
  fetchSystemInfo: vi.fn(),
  fetchAgentOptions: vi.fn(),
  fetchAgents: vi.fn()
}))

vi.mock('vue-router', () => ({
  useRoute: () => ({ query: {} })
}))

vi.mock('../api', () => ({ fetchSystemInfo, fetchAgentOptions, fetchAgents }))

const fleet = [
  { id: 'edge-a', name: 'Edge A', status: 'online', online: true, tags: [] },
  { id: 'edge-b', name: 'Edge B', status: 'online', online: true, tags: [] },
  { id: 'local', name: 'Local', status: 'online', online: true, tags: [] }
]

function optionsAnswer(params = {}) {
  const ids = Array.isArray(params.ids) ? params.ids : []
  const items = ids.length ? fleet.filter((agent) => ids.includes(agent.id)) : fleet.slice(0, params.pageSize || 50)
  return { items, total: items.length, page: 1, page_size: params.pageSize || 50 }
}

function mountProvider(queryClient) {
  return mount(AgentProvider, {
    global: { plugins: [[VueQueryPlugin, { queryClient }]] },
    slots: { default: defineComponent({
      setup() {
        const agent = useAgent()
        return { info: useSystemInfo().data, selected: agent.selectedAgentId }
      },
      template: '<div>{{ info?.default_agent_id }}|{{ selected }}</div>'
    }) }
  })
}

describe('AgentProvider session boundary', () => {
  beforeEach(() => {
    clearCredentials()
    localStorage.clear()
    fetchSystemInfo.mockReset()
    fetchSystemInfo.mockResolvedValue({ default_agent_id: 'edge-a' })
    fetchAgentOptions.mockReset()
    fetchAgentOptions.mockImplementation(async (params) => optionsAnswer(params))
    fetchAgents.mockReset()
  })

  it('loads system info for a fresh panel token and clears selection on identity replacement', async () => {
    localStorage.setItem('selected_agent_id', 'hidden-agent')
    setAuthToken('panel-token')
    const queryClient = new QueryClient({ defaultOptions: { queries: { staleTime: 30_000 } } })
    const unbind = bindCredentialIdentityBoundary(queryClient)
    const wrapper = mountProvider(queryClient)
    await flushPromises()

    expect(fetchSystemInfo).toHaveBeenCalledOnce()
    // hidden-agent does not exist: the selection falls back to a real node.
    expect(wrapper.text()).toMatch(/^edge-a\|(edge-a|local)$/)

    fetchSystemInfo.mockResolvedValue({ default_agent_id: 'edge-b' })
    setAuthToken('replacement-token')
    await flushPromises()
    // The previous identity's selection is dropped; the new identity's
    // default node is selected instead.
    expect(localStorage.getItem('selected_agent_id')).toBe('edge-b')
    expect(localStorage.getItem('nre_recent_agent_ids')).toBeNull()
    expect(fetchSystemInfo).toHaveBeenCalledTimes(2)
    expect(queryClient.getQueryData(['system-info']).default_agent_id).toBe('edge-b')
    wrapper.unmount()
    unbind()
  })

  it('validates the selection through /agents/options without polling the full agent list', async () => {
    vi.useFakeTimers()
    try {
      localStorage.setItem('selected_agent_id', 'edge-b')
      setAuthToken('panel-token')
      const queryClient = new QueryClient({ defaultOptions: { queries: { staleTime: 30_000 } } })
      const wrapper = mountProvider(queryClient)
      await flushPromises()

      expect(wrapper.text()).toBe('edge-a|edge-b')
      expect(fetchAgentOptions).toHaveBeenCalledWith(expect.objectContaining({ ids: ['edge-a', 'edge-b', 'local'] }))
      const calls = fetchAgentOptions.mock.calls.length

      await vi.advanceTimersByTimeAsync(60_000)
      await flushPromises()
      expect(fetchAgents).not.toHaveBeenCalled()
      expect(fetchAgentOptions).toHaveBeenCalledTimes(calls)
      wrapper.unmount()
    } finally {
      vi.useRealTimers()
    }
  })

  it('falls back to the first node by name when neither the selection, the default nor local exists', async () => {
    fetchSystemInfo.mockResolvedValue({ default_agent_id: 'gone' })
    fetchAgentOptions.mockImplementation(async (params = {}) => (Array.isArray(params.ids)
      ? { items: [], total: 0, page: 1, page_size: 1 }
      : { items: [fleet[1]], total: 2, page: 1, page_size: 1 }))
    localStorage.setItem('selected_agent_id', 'missing')
    setAuthToken('panel-token')
    const queryClient = new QueryClient({ defaultOptions: { queries: { staleTime: 30_000 } } })
    const wrapper = mountProvider(queryClient)
    await flushPromises()

    expect(wrapper.text()).toBe('gone|edge-b')
    expect(localStorage.getItem('selected_agent_id')).toBe('edge-b')
    wrapper.unmount()
  })
})
