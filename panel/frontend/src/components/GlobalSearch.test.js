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
  services: [],
  agents: [],
  certs: [],
  relays: [],
  fetchServicesPage: vi.fn(),
  fetchService: vi.fn(),
  fetchAgentOptions: vi.fn(),
  fetchCertificatesPage: vi.fn(),
  fetchRelayListenerOptions: vi.fn(),
  fetchPlugins: vi.fn(),
  fetchPluginUIRoutes: vi.fn()
}))

vi.mock('vue-router', () => ({
  useRouter: () => ({ push: mocks.push })
}))

vi.mock('../api', () => ({
  fetchServicesPage: mocks.fetchServicesPage,
  fetchService: mocks.fetchService,
  fetchAgentOptions: mocks.fetchAgentOptions,
  fetchCertificatesPage: mocks.fetchCertificatesPage,
  fetchRelayListenerOptions: mocks.fetchRelayListenerOptions,
  fetchPluginUIRoutes: mocks.fetchPluginUIRoutes
}))

vi.mock('../api/plugins', () => ({
  fetchPlugins: mocks.fetchPlugins
}))

// Server-side search stand-ins: a case-insensitive match over a few fields,
// "#id=N" matching the id, and at most page_size rows.
function serverSearch(rows, fields) {
  return async ({ q = '', pageSize = 20 } = {}) => {
    const term = String(q).trim().toLowerCase()
    const exact = term.match(/^#id=(\S+)$/)
    const matched = rows().filter((row) => (exact
      ? String(row.id) === exact[1]
      : fields(row).some((value) => String(value ?? '').toLowerCase().includes(term))))
    return { items: matched.slice(0, pageSize), total: matched.length, page: 1, page_size: pageSize }
  }
}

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
  mocks.services = []
  mocks.agents = [{ id: 'edge-1', name: 'edge-1', status: 'online', host: 'edge.example.net' }]
  mocks.certs = []
  mocks.relays = []
  mocks.fetchServicesPage.mockReset().mockImplementation(serverSearch(() => mocks.services, (svc) => [
    svc.id, svc.name, svc.entry?.frontend_url, svc.entry?.listen_port, ...(svc.tags || [])
  ]))
  mocks.fetchService.mockReset().mockImplementation(async (id) => {
    const found = mocks.services.find((svc) => String(svc.id) === String(id))
    if (!found) throw Object.assign(new Error('not found'), { response: { status: 404 } })
    return found
  })
  mocks.fetchAgentOptions.mockReset().mockImplementation(serverSearch(() => mocks.agents, (agent) => [agent.id, agent.name, agent.host]))
  mocks.fetchCertificatesPage.mockReset().mockImplementation(serverSearch(() => mocks.certs, (cert) => [cert.domain, ...(cert.tags || [])]))
  mocks.fetchRelayListenerOptions.mockReset().mockImplementation(serverSearch(() => mocks.relays, (relay) => [relay.name, relay.host, relay.port]))
  mocks.fetchPlugins.mockReset().mockResolvedValue([])
  mocks.fetchPluginUIRoutes.mockReset().mockResolvedValue([])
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
    mocks.services = sampleServices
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

    // Search by exact #id= (one GET /services/:id)
    mocks.push.mockReset()
    await wrapper.get('input[name="global-search"]').setValue('#id=202')
    await vi.advanceTimersByTimeAsync(250)
    await flushPromises()
    expect(wrapper.text()).toContain('Minecraft 服务器')
    expect(mocks.fetchService).toHaveBeenCalledWith('202')

    // Search by plain numeric ID
    await wrapper.get('input[name="global-search"]').setValue('101')
    await vi.advanceTimersByTimeAsync(250)
    await flushPromises()
    expect(wrapper.text()).toContain('Emby 影院')
  })

  it('includes relay listeners in #id= search and passes search=#id= on click', async () => {
    mocks.relays = [{ id: 77, name: 'relay-target', agent_id: 'edge-1', agent_name: 'edge-1', host: 'r.example.com', port: 4433 }]
    const wrapper = mountSearch()

    await wrapper.get('input[name="global-search"]').setValue('#id=77')
    await vi.advanceTimersByTimeAsync(250)
    await flushPromises()

    expect(wrapper.text()).toContain('relay-target')
    expect(wrapper.text()).toContain('r.example.com:4433')
    await wrapper.get('.result-item').trigger('click')
    expect(mocks.push).toHaveBeenCalledWith({
      path: '/relay-listeners',
      query: { agentId: 'edge-1', search: '#id=77' }
    })
  })

  it('searches services and installed plugins together and routes to their detail URLs', async () => {
    mocks.services = [sampleServices[0]]
    mocks.fetchPlugins.mockResolvedValue([
      { plugin_id: 'team/emby-helper', name: 'Emby Helper', version: '1.2.0' }
    ])
    const wrapper = mountSearch()

    await wrapper.get('input[name="global-search"]').setValue('emby')
    await vi.advanceTimersByTimeAsync(250)
    await flushPromises()

    const items = wrapper.findAll('.result-item')
    expect(items).toHaveLength(3)
    expect(items[2].text()).toContain('发布 Emby')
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

  it('asks each global endpoint once per search with q and a limit of 5, never per node', async () => {
    mocks.agents = Array.from({ length: 40 }, (_, index) => ({ id: `node-${index}`, name: `node-${index}`, status: 'online' }))
    const wrapper = mountSearch()

    await wrapper.get('input[name="global-search"]').setValue('node')
    await vi.advanceTimersByTimeAsync(250)
    await flushPromises()

    for (const fn of [mocks.fetchServicesPage, mocks.fetchAgentOptions, mocks.fetchCertificatesPage, mocks.fetchRelayListenerOptions]) {
      expect(fn).toHaveBeenCalledTimes(1)
      expect(fn).toHaveBeenCalledWith({ q: 'node', page: 1, pageSize: 5 })
    }
    expect(wrapper.findAll('.result-item')).toHaveLength(5)

    // Plugins (a short list) are reused for 30s.
    await wrapper.get('input[name="global-search"]').setValue('node-1')
    await vi.advanceTimersByTimeAsync(250)
    await flushPromises()
    expect(mocks.fetchPlugins).toHaveBeenCalledTimes(1)
    expect(mocks.fetchAgentOptions).toHaveBeenCalledTimes(2)
  })

  it('surfaces declared plugin UI apps in quick nav and search results', async () => {
    mocks.fetchPluginUIRoutes.mockResolvedValue([
      { id: 'cloudflare-dns', label: '多 DNS 凭证', href: '/panel-api/plugins/cloudflare-dns/' },
      { id: 'waf', label: 'Web 防火墙', href: '/panel-api/plugins/waf/' }
    ])
    const wrapper = mountSearch()
    await flushPromises()

    const appsGroup = wrapper.get('[data-testid="global-search-plugin-apps"]')
    expect(appsGroup.text()).toContain('多 DNS 凭证')
    expect(appsGroup.text()).toContain('Web 防火墙')

    await wrapper.get('input[name="global-search"]').setValue('dns')
    await vi.advanceTimersByTimeAsync(250)
    await flushPromises()

    const items = wrapper.findAll('.result-item')
    expect(items.some((el) => el.text().includes('多 DNS 凭证'))).toBe(true)
  })
})

describe('GlobalSearch quick nav, group routing, ARIA, modal stack, and en-US zero leak', () => {
  it.each([
    ['游戏', '/services/new?kind=port&template=portGameTcp'],
    ['影音库', '/services/new?kind=web&template=webEmby'],
    ['打不开', '/services?status=attention'],
    ['PKI', '/pki']
  ])('finds a task by %s without a matching resource', async (query, to) => {
    const wrapper = mountSearch()
    await wrapper.get('input[name="global-search"]').setValue(query)
    await vi.advanceTimersByTimeAsync(250)
    await flushPromises()
    await wrapper.get('.global-search-panel').trigger('keydown', { key: 'Enter' })
    expect(mocks.push).toHaveBeenCalledWith(to)
  })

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
    mocks.services = [
      { id: 101, kind: 'web', name: 'Emby Media', entry_agent_id: 'edge-1', entry: { frontend_url: 'https://emby.example.com' }, backends: [{ url: 'http://127.0.0.1:8096' }] }
    ]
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
    mocks.services = [{ id: 1, kind: 'web', name: 'edge service', entry_agent_id: 'edge-1', entry: { frontend_url: 'https://edge.example.com' } }]
    mocks.certs = [{ id: 2, domain: 'edge.example.com', agent_id: 'edge-1' }]
    mocks.relays = [{ id: 3, name: 'edge relay', agent_id: 'edge-1', host: 'r.example.com', port: 443 }]
    mocks.fetchPlugins.mockResolvedValue([{ plugin_id: 'edge.plugin', name: 'Edge Plugin' }])
    const wrapper = mountSearch()
    async function search() {
      await wrapper.get('input[name="global-search"]').setValue('edge')
      await vi.advanceTimersByTimeAsync(250)
      await flushPromises()
    }
    await search()

    const headers = wrapper.findAll('button.result-group__header')
    expect(headers.length).toBe(5)

    const routes = [['节点', '/agents'], ['服务', '/services'], ['已安装插件', '/plugins'], ['证书', '/certs'], ['Relay 监听器', '/relay-listeners']]
    for (const [label, path] of routes) {
      await search()
      await wrapper.findAll('button.result-group__header').find((h) => h.text().includes(label)).trigger('click')
      expect(mocks.push).toHaveBeenLastCalledWith(path)
    }
  })

  it('warns that results may be incomplete when one endpoint fails and clears the warning on success', async () => {
    mocks.certs = [{ id: 2, domain: 'edge.example.com', agent_id: 'edge-1' }]
    mocks.fetchRelayListenerOptions.mockRejectedValueOnce(new Error('boom'))

    const wrapper = mountSearch()
    await wrapper.get('input[name="global-search"]').setValue('example')
    await vi.advanceTimersByTimeAsync(250)
    await flushPromises()

    expect(wrapper.text()).toContain('edge.example.com')
    expect(wrapper.get('.global-search-partial').text()).toContain('部分资源请求失败，结果可能不完整')

    await wrapper.get('.global-search-partial__retry').trigger('click')
    await flushPromises()
    expect(wrapper.find('.global-search-partial').exists()).toBe(false)
    expect(wrapper.text()).toContain('edge.example.com')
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
    expect(globalSearchSource).not.toContain('fetchAllAgentsCertificates')
    expect(globalSearchSource).not.toContain('fetchAllAgentsRelayListeners')
    expect(globalSearchSource).not.toContain('fetchAllServices')
  })
})
