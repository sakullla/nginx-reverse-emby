import { flushPromises, mount } from '@vue/test-utils'
import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import { defineComponent, ref } from 'vue'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { AgentProvider } from './AgentContext.js'
import { clearCredentials, setAuthToken } from '../api/authState'
import { bindCredentialIdentityBoundary } from '../api/identityBoundary'
import { useSystemInfo } from '../hooks/useSystemInfo'

const { fetchSystemInfo } = vi.hoisted(() => ({ fetchSystemInfo: vi.fn() }))

vi.mock('vue-router', () => ({
  useRoute: () => ({ query: {} })
}))

vi.mock('../hooks/useAgents', () => ({
  useAgents: () => ({ data: ref([]) })
}))

vi.mock('../api', () => ({ fetchSystemInfo }))

describe('AgentProvider session boundary', () => {
  beforeEach(() => {
    clearCredentials()
    localStorage.clear()
    fetchSystemInfo.mockReset()
    fetchSystemInfo.mockResolvedValue({ default_agent_id: 'edge-a' })
  })

  it('loads system info for a fresh panel token and clears selection on identity replacement', async () => {
    localStorage.setItem('selected_agent_id', 'hidden-agent')
    setAuthToken('panel-token')
    const queryClient = new QueryClient({ defaultOptions: { queries: { staleTime: 30_000 } } })
    const unbind = bindCredentialIdentityBoundary(queryClient)
    const wrapper = mount(AgentProvider, {
      global: { plugins: [[VueQueryPlugin, { queryClient }]] },
      slots: { default: defineComponent({
        setup() { return { info: useSystemInfo().data } },
        template: '<div>{{ info?.default_agent_id }}</div>'
      }) }
    })
    await flushPromises()

    expect(fetchSystemInfo).toHaveBeenCalledOnce()
    expect(wrapper.text()).toBe('edge-a')

    fetchSystemInfo.mockResolvedValue({ default_agent_id: 'edge-b' })
    setAuthToken('replacement-token')
    await flushPromises()
    expect(localStorage.getItem('selected_agent_id')).toBeNull()
    expect(fetchSystemInfo).toHaveBeenCalledTimes(2)
    expect(queryClient.getQueryData(['system-info']).default_agent_id).toBe('edge-b')
    wrapper.unmount()
    unbind()
  })
})
