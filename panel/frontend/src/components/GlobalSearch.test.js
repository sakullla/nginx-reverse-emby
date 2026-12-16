import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import GlobalSearch from './GlobalSearch.vue'
import globalSearchSource from './GlobalSearch.vue?raw'
import { pushModal, removeModal, resetModalStack } from '../composables/useModalStack'
import { setLocale } from '../i18n'

const mocks = vi.hoisted(() => ({
  push: vi.fn(),
  agentsData: null,
  fetchAllAgentsRules: vi.fn(),
  fetchAllAgentsL4Rules: vi.fn(),
  fetchAllAgentsCertificates: vi.fn(),
  fetchAllAgentsRelayListeners: vi.fn(),
  fetchAccessServices: vi.fn(),
  fetchPlugins: vi.fn()
}))

vi.mock('vue-router', () => ({
  useRouter: () => ({ push: mocks.push })
}))

vi.mock('../hooks/useAgents', () => ({
  useAgents: () => ({ data: mocks.agentsData })
}))

vi.mock('../api', () => ({
  fetchAllAgentsRules: mocks.fetchAllAgentsRules,
  fetchAllAgentsL4Rules: mocks.fetchAllAgentsL4Rules,
  fetchAllAgentsCertificates: mocks.fetchAllAgentsCertificates,
  fetchAllAgentsRelayListeners: mocks.fetchAllAgentsRelayListeners,
  fetchAccessServices: mocks.fetchAccessServices
}))

vi.mock('../api/plugins', () => ({
  fetchPlugins: mocks.fetchPlugins
}))

function mountSearch(props = { open: true }) {
  activeWrapper = mount(GlobalSearch, {
    props,
    attachTo: document.body,
    global: {
      stubs: {
        Teleport: true
      }
    }
  })
  return activeWrapper
}

let activeWrapper = null

beforeEach(() => {
  vi.useFakeTimers()
  resetModalStack()
  mocks.push.mockReset()
  mocks.agentsData = ref([
    { id: 'edge-1', name: 'edge-1', status: 'online' }
  ])
  mocks.fetchAllAgentsRules.mockReset().mockImplementation(async (ids = []) => ids.map((agentId) => ({ agentId, rules: [] })))
  mocks.fetchAllAgentsL4Rules.mockReset().mockImplementation(async (ids = []) => ids.map((agentId) => ({ agentId, l4Rules: [] })))
  mocks.fetchAllAgentsCertificates.mockReset().mockImplementation(async (ids = []) => ids.map((agentId) => ({ agentId, certificates: [] })))
  mocks.fetchAllAgentsRelayListeners.mockReset().mockImplementation(async (ids = []) => ids.map((agentId) => ({ agentId, listeners: [] })))
  mocks.fetchAccessServices.mockReset().mockResolvedValue([])
  mocks.fetchPlugins.mockReset().mockResolvedValue([])
})

afterEach(() => {
  activeWrapper?.unmount()
  activeWrapper = null
  setLocale('zh-CN')
  resetModalStack()
  vi.clearAllTimers()
  vi.useRealTimers()
  document.body.innerHTML = ''
})

describe('GlobalSearch exact ID and Relay deep-link', () => {
  it('includes relay listeners in #id= search and passes search=#id= on click', async () => {
    mocks.fetchAllAgentsRelayListeners.mockResolvedValue([
      { agentId: 'edge-1', listeners: [{ id: 77, name: 'relay-target', listen_port: 4433 }] }
    ])
    const wrapper = mountSearch()

    await wrapper.get('input[name="global-search"]').setValue('#id=77')
    await vi.advanceTimersByTimeAsync(250)
    await flushPromises()

    expect(wrapper.text()).toContain('relay-target')
    await wrapper.get('.result-item').trigger('click')
    expect(mocks.push).toHaveBeenCalledWith({
      path: '/relay-listeners',
      query: { agentId: 'edge-1', search: '#id=77' }
    })
  })
})

describe('GlobalSearch Services, Installed Plugins, and TTL cache', () => {
  it('searches Services and Installed Plugins and routes to their detail URLs', async () => {
    mocks.fetchAccessServices.mockResolvedValue([
      { id: 'svc-emby', name: 'Emby 影院', entry_url: 'https://emby.example.com', backend_url: 'http://127.0.0.1:8096' }
    ])
    mocks.fetchPlugins.mockResolvedValue([
      { plugin_id: 'team/emby-helper', name: 'Emby Helper', version: '1.2.0' }
    ])
    const wrapper = mountSearch()

    await wrapper.get('input[name="global-search"]').setValue('emby')
    await vi.advanceTimersByTimeAsync(250)
    await flushPromises()

    const items = wrapper.findAll('.result-item')
    expect(items).toHaveLength(2)
    expect(items[0].text()).toContain('服务')
    expect(items[0].text()).toContain('Emby 影院')
    expect(items[1].text()).toContain('插件')
    expect(items[1].text()).toContain('Emby Helper')

    await items[0].trigger('click')
    expect(mocks.push).toHaveBeenCalledWith({ path: '/services', query: { id: 'svc-emby' } })

    mocks.push.mockReset()
    await wrapper.get('input[name="global-search"]').setValue('emby')
    await vi.advanceTimersByTimeAsync(250)
    await flushPromises()
    await wrapper.findAll('.result-item')[1].trigger('click')
    expect(mocks.push).toHaveBeenCalledWith('/plugins/team%2Femby-helper')
  })

  it('caches fetched resources per agent-set for 30s and refetches after TTL or agent-set change', async () => {
    mocks.fetchAllAgentsRules.mockImplementation(async (ids = []) =>
      ids.map((agentId) => ({
        agentId,
        rules: agentId === 'edge-1' ? [{ id: 1, frontend_url: 'alpha.example.com' }] : []
      }))
    )
    const wrapper = mountSearch()

    await wrapper.get('input[name="global-search"]').setValue('alpha')
    await vi.advanceTimersByTimeAsync(250)
    await flushPromises()
    expect(mocks.fetchAllAgentsRules).toHaveBeenCalledTimes(1)
    expect(mocks.fetchAccessServices).toHaveBeenCalledTimes(1)
    expect(mocks.fetchPlugins).toHaveBeenCalledTimes(1)

    // Within 30s TTL with same agent set -> cache hit
    await vi.advanceTimersByTimeAsync(10_000)
    await wrapper.get('input[name="global-search"]').setValue('example')
    await vi.advanceTimersByTimeAsync(250)
    await flushPromises()
    expect(mocks.fetchAllAgentsRules).toHaveBeenCalledTimes(1)
    expect(mocks.fetchAccessServices).toHaveBeenCalledTimes(1)
    expect(mocks.fetchPlugins).toHaveBeenCalledTimes(1)

    // After 30s TTL -> refetches
    await vi.advanceTimersByTimeAsync(25_000)
    await wrapper.get('input[name="global-search"]').setValue('alpha')
    await vi.advanceTimersByTimeAsync(250)
    await flushPromises()
    expect(mocks.fetchAllAgentsRules).toHaveBeenCalledTimes(2)

    // Agent set changes -> invalidates cache immediately
    mocks.agentsData.value = [
      { id: 'edge-1', name: 'edge-1', status: 'online' },
      { id: 'edge-2', name: 'edge-2', status: 'online' }
    ]
    await wrapper.get('input[name="global-search"]').setValue('example')
    await vi.advanceTimersByTimeAsync(250)
    await flushPromises()
    expect(mocks.fetchAllAgentsRules).toHaveBeenCalledTimes(3)
  })
})

describe('GlobalSearch empty-state quick nav, group routing, ARIA, and modal stack', () => {
  it('provides keyboard-navigable empty-state quick-nav links', async () => {
    const wrapper = mountSearch()
    const input = wrapper.get('input[name="global-search"]')
    expect(input.attributes('aria-expanded')).toBe('true')
    expect(input.attributes('aria-controls')).toBe('global-search-results')

    const navItems = wrapper.findAll('.result-item--quick-nav')
    expect(navItems.length).toBe(13)
    expect(wrapper.text()).toContain('首页')
    expect(wrapper.text()).toContain('内部 PKI')
    expect(wrapper.text()).toContain('系统设置')
    expect(wrapper.text()).toContain('通知中心')
    expect(wrapper.text()).toContain('日志中心')

    await wrapper.get('.global-search-panel').trigger('keydown', { key: 'ArrowDown' })
    await wrapper.get('.global-search-panel').trigger('keydown', { key: 'Enter' })
    expect(mocks.push).toHaveBeenCalledWith('/services')
    expect(wrapper.emitted('update:open')?.at(-1)).toEqual([false])

    mocks.push.mockReset()
    const notifNav = navItems.find((item) => item.text().includes('通知中心'))
    expect(notifNav).toBeTruthy()
    await notifNav.trigger('click')
    expect(mocks.push).toHaveBeenCalledWith('/notifications')
  })

  it('localizes notifications and logs quick-nav entries reactively in en-US with zero Chinese leaks', async () => {
    setLocale('en-US')
    const wrapper = mountSearch()
    await flushPromises()

    const navItems = wrapper.findAll('.result-item--quick-nav')
    expect(navItems.length).toBe(13)

    const notifItem = navItems[11]
    const logsItem = navItems[12]

    expect(notifItem.get('.result-item__url').text()).toBe('Notifications')
    expect(notifItem.get('.result-item__backend').text()).toBe('Manage proactive alert channels and delivery history')
    expect(logsItem.get('.result-item__url').text()).toBe('Log Center')
    expect(logsItem.get('.result-item__backend').text()).toBe('Inspect proxy access, node runtime, and audit logs')

    expect(notifItem.get('.result-item__info').text()).not.toMatch(/[\u4e00-\u9fff]/)
    expect(logsItem.get('.result-item__info').text()).not.toMatch(/[\u4e00-\u9fff]/)
  })

  it('updates combobox aria-expanded/aria-controls dynamically when no results match', async () => {
    const wrapper = mountSearch()
    await wrapper.get('input[name="global-search"]').setValue('nonexistent-xyz')
    await vi.advanceTimersByTimeAsync(250)
    await flushPromises()

    expect(wrapper.text()).toContain('未找到匹配结果')
    const input = wrapper.get('input[name="global-search"]')
    expect(input.attributes('aria-expanded')).toBe('false')
    expect(input.attributes('aria-controls')).toBeUndefined()
  })

  it('routes group header clicks by group context using focusable buttons', async () => {
    mocks.fetchAllAgentsRules.mockResolvedValue([
      { agentId: 'edge-1', rules: [{ id: 1, frontend_url: 'edge.example.com' }] }
    ])
    mocks.fetchAccessServices.mockResolvedValue([
      { id: 'svc-edge', name: 'edge service', entry_url: 'https://edge.example.com' }
    ])
    mocks.fetchPlugins.mockResolvedValue([
      { plugin_id: 'edge.plugin', name: 'Edge Plugin' }
    ])
    const wrapper = mountSearch()
    await wrapper.get('input[name="global-search"]').setValue('edge')
    await vi.advanceTimersByTimeAsync(250)
    await flushPromises()

    const headers = wrapper.findAll('button.result-group__header')
    expect(headers.length).toBe(4)

    await headers.find((h) => h.text().includes('节点')).trigger('click')
    expect(mocks.push).toHaveBeenCalledWith('/agents')

    await wrapper.get('input[name="global-search"]').setValue('edge')
    await vi.advanceTimersByTimeAsync(250)
    await flushPromises()
    await wrapper.findAll('button.result-group__header').find((h) => h.text().includes('服务')).trigger('click')
    expect(mocks.push).toHaveBeenCalledWith('/services')

    await wrapper.get('input[name="global-search"]').setValue('edge')
    await vi.advanceTimersByTimeAsync(250)
    await flushPromises()
    await wrapper.findAll('button.result-group__header').find((h) => h.text().includes('已安装插件')).trigger('click')
    expect(mocks.push).toHaveBeenCalledWith('/plugins')

    await wrapper.get('input[name="global-search"]').setValue('edge')
    await vi.advanceTimersByTimeAsync(250)
    await flushPromises()
    await wrapper.findAll('button.result-group__header').find((h) => h.text().includes('edge-1')).trigger('click')
    expect(mocks.push).toHaveBeenCalledWith('/agents/edge-1')
  })

  it('warns that results may be incomplete when some fetches fail and clears once every fetch succeeds again', async () => {
    mocks.fetchAllAgentsRules.mockRejectedValueOnce(new Error('agent unreachable'))
    mocks.fetchAllAgentsCertificates.mockResolvedValue([
      { agentId: 'edge-1', certificates: [{ id: 2, domain: 'edge.example.com' }] }
    ])
    const wrapper = mountSearch()
    await wrapper.get('input[name="global-search"]').setValue('example')
    await vi.advanceTimersByTimeAsync(250)
    await flushPromises()

    expect(wrapper.text()).toContain('edge.example.com')
    expect(wrapper.get('.global-search-partial').text()).toContain('部分资源请求失败，结果可能不完整')

    await wrapper.get('input[name="global-search"]').setValue('ample')
    await vi.advanceTimersByTimeAsync(250)
    await flushPromises()
    expect(wrapper.find('.global-search-partial').exists()).toBe(false)
  })

  it('detects omitted per-agent entries from fetchAllAgents* as partial failure and bypasses 30s cache', async () => {
    mocks.agentsData.value = [
      { id: 'edge-1', name: 'edge-1', status: 'online' },
      { id: 'edge-2', name: 'edge-2', status: 'online' }
    ]
    // Simulate runtime.js Promise.allSettled omitting failed edge-2 without rejecting
    mocks.fetchAllAgentsRules.mockResolvedValueOnce([
      { agentId: 'edge-1', rules: [{ id: 1, frontend_url: 'edge.example.com' }] }
    ])

    const wrapper = mountSearch()
    await wrapper.get('input[name="global-search"]').setValue('example')
    await vi.advanceTimersByTimeAsync(250)
    await flushPromises()

    expect(wrapper.text()).toContain('edge.example.com')
    expect(wrapper.get('.global-search-partial').text()).toContain('部分资源请求失败，结果可能不完整')
    expect(mocks.fetchAllAgentsRules).toHaveBeenCalledTimes(1)

    // Subsequent search within 30s must NOT hit cache because the previous snapshot was incomplete
    await vi.advanceTimersByTimeAsync(5_000)
    mocks.fetchAllAgentsRules.mockResolvedValueOnce([
      { agentId: 'edge-1', rules: [{ id: 1, frontend_url: 'edge.example.com' }] },
      { agentId: 'edge-2', rules: [{ id: 2, frontend_url: 'edge2.example.com' }] }
    ])
    await wrapper.get('input[name="global-search"]').setValue('edge2')
    await vi.advanceTimersByTimeAsync(250)
    await flushPromises()

    expect(mocks.fetchAllAgentsRules).toHaveBeenCalledTimes(2)
    expect(wrapper.text()).toContain('edge2.example.com')
    expect(wrapper.find('.global-search-partial').exists()).toBe(false)

    // Now that all requested agents succeeded, the next search within 30s hits the cache
    await vi.advanceTimersByTimeAsync(5_000)
    await wrapper.get('input[name="global-search"]').setValue('example')
    await vi.advanceTimersByTimeAsync(250)
    await flushPromises()
    expect(mocks.fetchAllAgentsRules).toHaveBeenCalledTimes(2)
  })

  it('coordinates with useModalStack so shortcuts and Escape respect other modals and Tab stays trapped', async () => {
    const wrapper = mountSearch({ open: false })
    pushModal('other-modal')

    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'k', ctrlKey: true, bubbles: true }))
    document.dispatchEvent(new KeyboardEvent('keydown', { key: '/', bubbles: true }))
    expect(wrapper.emitted('update:open')).toBeUndefined()

    removeModal('other-modal')
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'k', ctrlKey: true, bubbles: true }))
    expect(wrapper.emitted('update:open')).toEqual([[true]])

    await wrapper.setProps({ open: true })
    await wrapper.get('input[name="global-search"]').setValue('edge')
    await flushPromises()

    // Another modal stacked on top -> Escape must not close GlobalSearch
    pushModal('top-modal')
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
    expect(wrapper.emitted('update:open')).toEqual([[true]])

    // Remove top modal -> Tab traps inside panel and Escape closes
    removeModal('top-modal')
    const clearBtn = wrapper.get('button.clear-btn').element
    clearBtn.focus()
    expect(document.activeElement).toBe(clearBtn)
    await wrapper.get('.global-search-panel').trigger('keydown', { key: 'Tab' })
    expect(document.activeElement).toBe(wrapper.get('input[name="global-search"]').element)

    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
    expect(wrapper.emitted('update:open')?.at(-1)).toEqual([false])
  })

  it('uses semantic --color-success for online dots and preserves 80vh/80dvh max-height', () => {
    expect(globalSearchSource).toContain('.result-group__dot--online { background: var(--color-success); }')
    expect(globalSearchSource).toContain('max-height: 80vh; max-height: 80dvh;')
  })
})
