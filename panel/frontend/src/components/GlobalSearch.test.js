import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import GlobalSearch from './GlobalSearch.vue'
import globalSearchSource from './GlobalSearch.vue?raw'
import { pushModal, removeModal, resetModalStack } from '../composables/useModalStack'
import { setLocale } from '../i18n'
import { collectLeakedChinese } from '../test/zeroLeak'

const mocks = vi.hoisted(() => ({
  push: vi.fn(),
  agentsData: null,
  fetchAllServices: vi.fn(),
  fetchAllAgentsCertificates: vi.fn(),
  fetchAllAgentsRelayListeners: vi.fn(),
  fetchPlugins: vi.fn()
}))

vi.mock('vue-router', () => ({
  useRouter: () => ({ push: mocks.push })
}))

vi.mock('../hooks/useAgents', () => ({
  useAgents: () => ({ data: mocks.agentsData })
}))

vi.mock('../api', () => ({
  fetchAllServices: mocks.fetchAllServices,
  fetchAllAgentsCertificates: mocks.fetchAllAgentsCertificates,
  fetchAllAgentsRelayListeners: mocks.fetchAllAgentsRelayListeners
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

const sampleServices = [
  {
    id: 101,
    kind: 'web',
    name: 'Emby 影院',
    entry_agent_id: 'edge-1',
    entry: { frontend_url: 'https://emby.example.com' },
    backends: [{ url: 'http://127.0.0.1:8096' }],
    tags: ['media']
  },
  {
    id: 202,
    kind: 'port',
    name: 'Minecraft 服务器',
    entry_agent_id: 'edge-1',
    entry: { protocol: 'tcp', listen_host: '0.0.0.0', listen_port: 25565 },
    backends: [{ host: '192.168.1.20', port: 25565 }],
    tags: ['game']
  }
]

beforeEach(() => {
  vi.useFakeTimers()
  resetModalStack()
  setLocale('zh-CN', { persist: false })
  mocks.push.mockReset()
  mocks.agentsData = ref([
    { id: 'edge-1', name: 'edge-1', status: 'online' }
  ])
  mocks.fetchAllServices.mockReset().mockResolvedValue([])
  mocks.fetchAllAgentsCertificates.mockReset().mockImplementation(async (ids = []) => ids.map((agentId) => ({ agentId, certificates: [] })))
  mocks.fetchAllAgentsRelayListeners.mockReset().mockImplementation(async (ids = []) => ids.map((agentId) => ({ agentId, listeners: [] })))
  mocks.fetchPlugins.mockReset().mockResolvedValue([])
})

afterEach(() => {
  activeWrapper?.unmount()
  activeWrapper = null
  setLocale('zh-CN', { persist: false })
  resetModalStack()
  vi.clearAllTimers()
  vi.useRealTimers()
  document.body.innerHTML = ''
})

describe('GlobalSearch service-center search (name, domain, port, ID)', () => {
  it('matches services by name, domain, port, and numeric ID and navigates to /services/:id', async () => {
    mocks.fetchAllServices.mockResolvedValue(sampleServices)
    const wrapper = mountSearch()

    // Search by name / domain
    await wrapper.get('input[name="global-search"]').setValue('emby.example.com')
    await vi.advanceTimersByTimeAsync(250)
    await flushPromises()

    let items = wrapper.findAll('.result-item')
    expect(items).toHaveLength(1)
    expect(items[0].text()).toContain('网站')
    expect(items[0].text()).toContain('Emby 影院')
    expect(items[0].text()).toContain('https://emby.example.com')

    await items[0].trigger('click')
    expect(mocks.push).toHaveBeenCalledWith('/services/101')

    // Search by port
    mocks.push.mockReset()
    await wrapper.get('input[name="global-search"]').setValue('25565')
    await vi.advanceTimersByTimeAsync(250)
    await flushPromises()

    items = wrapper.findAll('.result-item')
    expect(items).toHaveLength(1)
    expect(items[0].text()).toContain('端口')
    expect(items[0].text()).toContain('Minecraft 服务器')
    await items[0].trigger('click')
    expect(mocks.push).toHaveBeenCalledWith('/services/202')

    // Search by exact #id=
    mocks.push.mockReset()
    await wrapper.get('input[name="global-search"]').setValue('#id=202')
    await vi.advanceTimersByTimeAsync(250)
    await flushPromises()
    expect(wrapper.text()).toContain('Minecraft 服务器')

    // Search by plain numeric ID
    await wrapper.get('input[name="global-search"]').setValue('101')
    await vi.advanceTimersByTimeAsync(250)
    await flushPromises()
    expect(wrapper.text()).toContain('Emby 影院')
  })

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

  it('searches services and installed plugins together and routes to their detail URLs', async () => {
    mocks.fetchAllServices.mockResolvedValue([sampleServices[0]])
    mocks.fetchPlugins.mockResolvedValue([
      { plugin_id: 'team/emby-helper', name: 'Emby Helper', version: '1.2.0' }
    ])
    const wrapper = mountSearch()

    await wrapper.get('input[name="global-search"]').setValue('emby')
    await vi.advanceTimersByTimeAsync(250)
    await flushPromises()

    const items = wrapper.findAll('.result-item')
    expect(items).toHaveLength(2)
    expect(items[0].text()).toContain('Emby 影院')
    expect(items[1].text()).toContain('Emby Helper')

    await items[0].trigger('click')
    expect(mocks.push).toHaveBeenCalledWith('/services/101')

    mocks.push.mockReset()
    await wrapper.get('input[name="global-search"]').setValue('emby')
    await vi.advanceTimersByTimeAsync(250)
    await flushPromises()
    await wrapper.findAll('.result-item')[1].trigger('click')
    expect(mocks.push).toHaveBeenCalledWith('/plugins/team%2Femby-helper')
  })

  it('caches fetched resources per agent-set for 30s and refetches after TTL or agent-set change', async () => {
    mocks.fetchAllServices.mockResolvedValue([sampleServices[0]])
    const wrapper = mountSearch()

    await wrapper.get('input[name="global-search"]').setValue('emby')
    await vi.advanceTimersByTimeAsync(250)
    await flushPromises()
    expect(mocks.fetchAllServices).toHaveBeenCalledTimes(1)
    expect(mocks.fetchPlugins).toHaveBeenCalledTimes(1)

    // Within 30s TTL with same agent set -> cache hit
    await vi.advanceTimersByTimeAsync(10_000)
    await wrapper.get('input[name="global-search"]').setValue('example')
    await vi.advanceTimersByTimeAsync(250)
    await flushPromises()
    expect(mocks.fetchAllServices).toHaveBeenCalledTimes(1)
    expect(mocks.fetchPlugins).toHaveBeenCalledTimes(1)

    // After 30s TTL -> refetches
    await vi.advanceTimersByTimeAsync(25_000)
    await wrapper.get('input[name="global-search"]').setValue('emby')
    await vi.advanceTimersByTimeAsync(250)
    await flushPromises()
    expect(mocks.fetchAllServices).toHaveBeenCalledTimes(2)

    // Agent set changes -> invalidates cache immediately
    mocks.agentsData.value = [
      { id: 'edge-1', name: 'edge-1', status: 'online' },
      { id: 'edge-2', name: 'edge-2', status: 'online' }
    ]
    await wrapper.get('input[name="global-search"]').setValue('example')
    await vi.advanceTimersByTimeAsync(250)
    await flushPromises()
    expect(mocks.fetchAllServices).toHaveBeenCalledTimes(3)
  })
})

describe('GlobalSearch quick nav, group routing, ARIA, modal stack, and en-US zero leak', () => {
  it('provides service-center quick-nav links without legacy HTTP/L4 rule entries', async () => {
    const wrapper = mountSearch()
    const input = wrapper.get('input[name="global-search"]')
    expect(input.attributes('aria-expanded')).toBe('true')
    expect(input.attributes('aria-controls')).toBe('global-search-results')

    const navItems = wrapper.findAll('.result-item--quick-nav')
    expect(navItems.length).toBe(14)
    expect(wrapper.text()).toContain('概览')
    expect(wrapper.text()).toContain('插件仓库')
    expect(wrapper.text()).toContain('服务中心')
    expect(wrapper.text()).toContain('发布新服务')
    expect(wrapper.text()).toContain('通知中心')
    expect(wrapper.text()).toContain('日志中心')
    expect(wrapper.text()).not.toContain('HTTP 规则')
    expect(wrapper.text()).not.toContain('L4 规则')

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

  it('renders cleanly in en-US with zero Chinese leaks across quick nav and search results', async () => {
    setLocale('en-US', { persist: false })
    mocks.fetchAllServices.mockResolvedValue([
      { id: 101, kind: 'web', name: 'Emby Media', entry_agent_id: 'edge-1', entry: { frontend_url: 'https://emby.example.com' }, backends: [{ url: 'http://127.0.0.1:8096' }] }
    ])
    const wrapper = mountSearch()
    await flushPromises()

    expect(wrapper.text()).toContain('Quick Navigation')
    expect(wrapper.text()).toContain('Notifications')
    expect(wrapper.text()).toContain('Log Center')
    expect(collectLeakedChinese(wrapper.element)).toEqual([])

    await wrapper.get('input[name="global-search"]').setValue('emby')
    await vi.advanceTimersByTimeAsync(250)
    await flushPromises()
    expect(wrapper.text()).toContain('Emby Media')
    expect(collectLeakedChinese(wrapper.element)).toEqual([])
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
    mocks.fetchAllServices.mockResolvedValue([
      { id: 1, kind: 'web', name: 'edge service', entry_agent_id: 'edge-1', entry: { frontend_url: 'https://edge.example.com' } }
    ])
    mocks.fetchAllAgentsCertificates.mockResolvedValue([
      { agentId: 'edge-1', certificates: [{ id: 2, domain: 'edge.example.com' }] }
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

  it('warns that results may be incomplete when some fetches fail and bypasses 30s cache for missing agent entries', async () => {
    mocks.agentsData.value = [
      { id: 'edge-1', name: 'edge-1', status: 'online' },
      { id: 'edge-2', name: 'edge-2', status: 'online' }
    ]
    mocks.fetchAllAgentsCertificates.mockResolvedValueOnce([
      { agentId: 'edge-1', certificates: [{ id: 2, domain: 'edge.example.com' }] }
    ])

    const wrapper = mountSearch()
    await wrapper.get('input[name="global-search"]').setValue('example')
    await vi.advanceTimersByTimeAsync(250)
    await flushPromises()

    expect(wrapper.text()).toContain('edge.example.com')
    expect(wrapper.get('.global-search-partial').text()).toContain('部分资源请求失败，结果可能不完整')
    expect(mocks.fetchAllServices).toHaveBeenCalledTimes(1)

    await vi.advanceTimersByTimeAsync(5_000)
    mocks.fetchAllAgentsCertificates.mockResolvedValueOnce([
      { agentId: 'edge-1', certificates: [{ id: 2, domain: 'edge.example.com' }] },
      { agentId: 'edge-2', certificates: [{ id: 3, domain: 'edge2.example.com' }] }
    ])
    await wrapper.get('input[name="global-search"]').setValue('edge2')
    await vi.advanceTimersByTimeAsync(250)
    await flushPromises()

    expect(mocks.fetchAllServices).toHaveBeenCalledTimes(2)
    expect(wrapper.text()).toContain('edge2.example.com')
    expect(wrapper.find('.global-search-partial').exists()).toBe(false)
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

    pushModal('top-modal')
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
    expect(wrapper.emitted('update:open')).toEqual([[true]])

    removeModal('top-modal')
    const clearBtn = wrapper.get('button.clear-btn').element
    clearBtn.focus()
    expect(document.activeElement).toBe(clearBtn)
    await wrapper.get('.global-search-panel').trigger('keydown', { key: 'Tab' })
    expect(document.activeElement).toBe(wrapper.get('input[name="global-search"]').element)

    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
    expect(wrapper.emitted('update:open')?.at(-1)).toEqual([false])
  })

  it('uses semantic --color-success for online dots, preserves 80vh/80dvh max-height, and drops legacy rule APIs', () => {
    expect(globalSearchSource).toContain('.result-group__dot--online { background: var(--color-success); }')
    expect(globalSearchSource).toContain('max-height: 80vh; max-height: 80dvh;')
    expect(globalSearchSource).not.toContain('fetchAccessServices')
    expect(globalSearchSource).not.toContain('fetchAllAgentsRules')
    expect(globalSearchSource).not.toContain('fetchAllAgentsL4Rules')
  })
})
