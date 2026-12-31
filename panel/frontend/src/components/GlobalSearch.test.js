import { monitoredService } from './service/list/__fixtures__/monitoredService.js'
import { DOMWrapper, flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { QueryClient } from '@tanstack/vue-query'
import GlobalSearch from './GlobalSearch.vue'
import { pushModal, removeModal, resetModalStack } from '../composables/useModalStack'
import { locale, setLocale } from '../i18n'
import { ThemeProvider } from '../context/ThemeContext'
import { collectLeakedChinese } from '../test/zeroLeak'
import { defineComponent, h } from 'vue'

const searchActor = ref(null)
vi.mock('../context/useAccessControl.js', () => ({
  useAccessControl: () => ({ actor: searchActor })
}))

const mocks = vi.hoisted(() => ({
  push: vi.fn(),
  copyText: vi.fn(),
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
  fetchAlertRules: vi.fn(),
  fetchPluginUIRoutes: vi.fn()
}))

vi.mock('../utils/clipboard.js', () => ({
  copyText: mocks.copyText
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

vi.mock('../api/alerts', async (importOriginal) => {
  const actual = await importOriginal()
  return {
    ...actual,
    fetchAlertRules: mocks.fetchAlertRules
  }
})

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

// Shape and text of the status shown in a result.
function statusOf(item) {
  const status = item.get('[data-testid="gs-status"]')
  return [status.get('.status-mark').attributes('data-shape'), status.text()]
}

function mountSearch(props = { open: true }, { teleport = false } = {}) {
  activeWrapper = mount(GlobalSearch, {
    props,
    attachTo: document.body,
    global: {
      stubs: {
        Teleport: !teleport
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
  searchActor.value = null
  localStorage.removeItem('nre_global_search_recent')
  setLocale('zh-CN', { persist: false })
  mocks.push.mockReset()
  mocks.copyText.mockReset().mockResolvedValue({ ok: true })
  mocks.services = []
  mocks.agents = [{ id: 'edge-1', name: 'edge-1', status: 'online', host: 'edge.example.net' }]
  mocks.certs = []
  mocks.relays = []
  mocks.fetchServicesPage.mockReset().mockImplementation(serverSearch(() => mocks.services, (svc) => [
    svc.id, svc.name, svc.entry?.frontend_url, svc.entry?.listen_port, ...(svc.tags || []),
    ...(svc.nodes || []).map((n) => n.name)
  ]))
  mocks.fetchService.mockReset().mockImplementation(async (id) => {
    const found = mocks.services.find((svc) => String(svc.id) === String(id))
    if (!found) throw Object.assign(new Error('not found'), { response: { status: 404 } })
    return found
  })
  mocks.fetchAgentOptions.mockReset().mockImplementation(serverSearch(() => mocks.agents, (agent) => [agent.id, agent.name, agent.host, agent.ddns_domain]))
  mocks.fetchCertificatesPage.mockReset().mockImplementation(serverSearch(() => mocks.certs, (cert) => [cert.domain, ...(cert.tags || [])]))
  mocks.fetchRelayListenerOptions.mockReset().mockImplementation(serverSearch(() => mocks.relays, (relay) => [relay.name, relay.host, relay.port]))
  mocks.fetchPlugins.mockReset().mockResolvedValue([])
  mocks.fetchAlertRules.mockReset().mockResolvedValue([])
  mocks.fetchPluginUIRoutes.mockReset().mockResolvedValue([])
})

afterEach(() => {
  activeWrapper?.unmount()
  activeWrapper = null
  localStorage.removeItem('nre_global_search_recent')
  localStorage.removeItem('theme')
  delete document.documentElement.dataset.theme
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

  it('provides unified-center quick-nav links without legacy HTTP/L4 rule entries', async () => {
    const wrapper = mountSearch()
    const input = wrapper.get('input[name="global-search"]')
    expect(input.attributes('aria-expanded')).toBe('true')
    expect(input.attributes('aria-controls')).toBe('global-search-results')

    const navItems = wrapper.findAll('.result-item--quick-nav')
    expect(navItems.length).toBe(14)
    expect(wrapper.text()).toContain('概览')
    expect(wrapper.text()).toContain('证书中心')
    expect(wrapper.text()).toContain('网络与中继')
    expect(wrapper.text()).toContain('插件中心')
    expect(wrapper.text()).toContain('插件仓库')
    expect(wrapper.text()).toContain('服务列表')
    expect(wrapper.text()).toContain('发布新服务')
    expect(wrapper.text()).toContain('告警中心')
    expect(wrapper.text()).toContain('日志中心')
    expect(wrapper.text()).not.toContain('HTTP 规则')
    expect(wrapper.text()).not.toContain('L4 规则')

    await wrapper.get('.global-search-panel').trigger('keydown', { key: 'ArrowDown' })
    await wrapper.get('.global-search-panel').trigger('keydown', { key: 'Enter' })
    expect(mocks.push).toHaveBeenCalledWith('/services')
    expect(wrapper.emitted('update:open')?.at(-1)).toEqual([false])

    mocks.push.mockReset()
    const notifNav = navItems.find((item) => item.text().includes('告警中心'))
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
    expect(wrapper.text()).toContain('Alert Center')
    expect(wrapper.text()).toContain('Certificate Center')
    expect(wrapper.text()).toContain('Network & Relay')
    expect(wrapper.text()).toContain('Plugin Center')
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

  it('includes quick actions in the scope total and opens a filtered action without another request', async () => {
    mocks.services = [sampleServices[0]]
    const wrapper = mountSearch()
    const input = wrapper.get('input[name="global-search"]')
    await input.setValue('emby')
    await vi.advanceTimersByTimeAsync(250)
    await flushPromises()
    const counts = wrapper.findAll('[data-testid="global-search-scopes"] .gs-scope-pill__count')
    expect(counts.map(count => Number(count.text()))).toEqual([2, 1, 1])
    await wrapper.get('[data-testid="gs-scope-command"]').trigger('click')
    const filteredInput = wrapper.get('input[name="global-search"]')
    expect(filteredInput.attributes('aria-haspopup')).toBe('grid')
    const results = wrapper.get('[role="grid"]')
    const rows = results.findAll('[role="row"][aria-selected]')
    expect(rows).toHaveLength(1)
    expect(rows[0].attributes('aria-selected')).toBe('true')
    expect(filteredInput.attributes('aria-activedescendant')).toBe('gs-item-0')
    await filteredInput.trigger('keydown', { key: 'Enter' })
    expect(mocks.push).toHaveBeenCalledWith('/services/new?kind=web&template=webEmby')
    expect(mocks.fetchServicesPage).toHaveBeenCalledTimes(1)
    expect(mocks.fetchAgentOptions).toHaveBeenCalledTimes(1)
  })
})

describe('GlobalSearch UX upgrades (node badges, highlighting, scopes, quick actions, recents, shortcut)', () => {
  it('keeps read-only commands, publication and administrator enrollment separate', async () => {
    searchActor.value = { permissions: ['resource.read'] }
    const wrapper = mountSearch()
    const input = wrapper.get('input[name="global-search"]')
    expect(wrapper.find('[data-testid="gs-quick-action-publish"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="gs-quick-action-node"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="gs-quick-action-alertRule"]').exists()).toBe(false)
    await input.setValue('> 发布服务')
    await input.trigger('keydown', { key: 'Enter' })
    expect(mocks.push).not.toHaveBeenCalled()
    await input.setValue('')
    searchActor.value = { permissions: ['resource.read', 'resource.write'] }
    await flushPromises()
    expect(wrapper.find('[data-testid="gs-quick-action-publish"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="gs-quick-action-node"]').exists()).toBe(false)
    await input.setValue('> 接入节点')
    await input.trigger('keydown', { key: 'Enter' })
    expect(wrapper.emitted('create-resource')).toBeUndefined()
    searchActor.value = { permissions: ['resource.read', 'system.admin'] }
    await flushPromises()
    await input.trigger('keydown', { key: 'Enter' })
    expect(wrapper.emitted('create-resource')).toEqual([['agents']])
  })

  it('drops results and cancels in-flight searches when the readable scope is revoked', async () => {
    searchActor.value = { id: 'reader', permissions: ['resource.read'] }
    mocks.services = sampleServices
    const wrapper = mountSearch()
    const input = wrapper.get('input[name="global-search"]')
    await input.setValue('emby')
    await vi.advanceTimersByTimeAsync(260)
    await flushPromises()
    expect(wrapper.text()).toContain('Emby 影院')
    let finish
    mocks.fetchServicesPage.mockImplementationOnce(() => new Promise(resolve => { finish = resolve }))
    await input.setValue('cinema')
    await vi.advanceTimersByTimeAsync(260)
    searchActor.value = { id: 'reader', permissions: [] }
    await flushPromises()
    finish({ items: sampleServices })
    await flushPromises()
    expect(wrapper.text()).not.toContain('Emby 影院')
    await input.setValue('emby')
    await vi.advanceTimersByTimeAsync(500)
    expect(mocks.fetchServicesPage).toHaveBeenCalledTimes(2)
    expect(wrapper.find('[data-testid="gs-filter-in-services"]').exists()).toBe(false)
  })

  it('filters local actions immediately, with no resource lookups even when a previous query was pending', async () => {
    const wrapper = mountSearch()
    const input = wrapper.get('input[name="global-search"]')
    await input.setValue('edge')
    await input.setValue('＞ 日志')
    expect(wrapper.text()).toContain('日志中心')
    await vi.advanceTimersByTimeAsync(300)
    for (const fn of [mocks.fetchAgentOptions, mocks.fetchServicesPage, mocks.fetchPlugins, mocks.fetchCertificatesPage, mocks.fetchRelayListenerOptions]) {
      expect(fn).not.toHaveBeenCalled()
    }
    await input.trigger('keydown', { key: 'Enter', isComposing: true })
    expect(mocks.push).not.toHaveBeenCalled()
    await input.trigger('keydown', { key: 'Enter' })
    expect(mocks.push).toHaveBeenCalledWith('/logs')
  })

  it('previews matching actions while loading but reserves the default Enter for the best resource', async () => {
    mocks.services = [sampleServices[0]]
    mountSearch({ open: true }, { teleport: true })
    const wrapper = new DOMWrapper(document.body)
    const input = wrapper.get('input[name="global-search"]')
    await input.setValue('emby')
    expect(input.attributes('aria-busy')).toBe('true')
    expect(wrapper.text()).toContain('发布 Emby / Jellyfin')
    expect(input.attributes('aria-activedescendant')).toBeUndefined()
    await input.trigger('keydown', { key: 'Enter' })
    expect(mocks.push).not.toHaveBeenCalled()

    await vi.advanceTimersByTimeAsync(250)
    await flushPromises()
    expect(input.attributes('aria-busy')).toBe('false')
    await input.trigger('keydown', { key: 'Enter' })
    expect(mocks.push).toHaveBeenCalledWith('/services/101')
  })

  it('keeps an explicitly selected action as remote resources arrive, ignoring late responses for an older term', async () => {
    let finish
    mocks.fetchServicesPage.mockImplementationOnce(() => new Promise(resolve => { finish = resolve }))
    mountSearch({ open: true }, { teleport: true })
    const wrapper = new DOMWrapper(document.body)
    const input = wrapper.get('input[name="global-search"]')
    await input.setValue('old')
    await vi.advanceTimersByTimeAsync(250)
    await input.setValue('emby')
    await input.trigger('keydown', { key: 'ArrowDown' })
    expect(input.attributes('aria-activedescendant')).toBe('gs-item-0')
    mocks.services = [sampleServices[0]]
    await vi.advanceTimersByTimeAsync(250)
    finish({ items: [sampleServices[1]] })
    await flushPromises()
    expect(wrapper.text()).not.toContain('Minecraft')
    expect(wrapper.get('[aria-selected="true"]').text()).toContain('发布 Emby / Jellyfin')
    await input.trigger('keydown', { key: 'Enter' })
    expect(mocks.push).toHaveBeenCalledWith('/services/new?kind=web&template=webEmby')
  })

  it('switches into and out of command mode by touch without losing what was typed', async () => {
    mountSearch({ open: true }, { teleport: true })
    const wrapper = new DOMWrapper(document.body)
    const input = wrapper.get('input[name="global-search"]')
    await wrapper.get('[data-testid="gs-commands-only"]').trigger('click')
    expect(input.element.value).toBe('> ')
    expect(document.activeElement).toBe(input.element)
    await input.setValue('> emby')
    await vi.advanceTimersByTimeAsync(300)
    expect(mocks.fetchServicesPage).not.toHaveBeenCalled()
    await wrapper.get('[data-testid="gs-all-resources"]').trigger('click')
    expect(input.element.value).toBe('emby')
    await vi.advanceTimersByTimeAsync(250)
    expect(mocks.fetchServicesPage).toHaveBeenCalledWith(expect.objectContaining({ q: 'emby' }))
  })

  it('copies the selected service without overriding native selection or composition shortcuts', async () => {
    mocks.services = [sampleServices[0]]
    mountSearch({ open: true }, { teleport: true })
    const wrapper = new DOMWrapper(document.body)
    const input = wrapper.get('input[name="global-search"]')
    await input.setValue('emby')
    await vi.advanceTimersByTimeAsync(250)
    input.element.select()
    await input.trigger('keydown', { key: 'c', ctrlKey: true })
    expect(mocks.copyText).not.toHaveBeenCalled()
    input.element.setSelectionRange(4, 4)
    await input.trigger('keydown', { key: 'c', ctrlKey: true, isComposing: true })
    await input.trigger('keydown', { key: 'c', ctrlKey: true, shiftKey: true })
    expect(mocks.copyText).not.toHaveBeenCalled()
    await input.trigger('keydown', { key: 'c', metaKey: true })
    expect(mocks.copyText).toHaveBeenCalledExactlyOnceWith('https://emby.example.com')
    expect(mocks.push).not.toHaveBeenCalled()
    expect(activeWrapper.emitted('update:open')).toBeUndefined()
  })

  it('distinguishes an unsuccessful lookup from zero matches and retries with the same term', async () => {
    mocks.fetchServicesPage.mockRejectedValueOnce(new Error('offline'))
    mountSearch({ open: true }, { teleport: true })
    const wrapper = new DOMWrapper(document.body)
    const input = wrapper.get('input[name="global-search"]')
    await input.setValue('zz-nothing')
    await vi.advanceTimersByTimeAsync(250)
    expect(wrapper.find('[data-testid="global-search-empty"]').exists()).toBe(false)
    const warning = wrapper.get('.global-search-partial')
    expect(warning.text()).toContain('服务')
    await warning.get('button').trigger('click')
    await flushPromises()
    expect(mocks.fetchServicesPage).toHaveBeenLastCalledWith(expect.objectContaining({ q: 'zz-nothing' }))
    expect(wrapper.find('[data-testid="global-search-empty"]').exists()).toBe(true)
  })

  it('opens node creation from its quick action and cert creation from command search without encoding it in history', async () => {
    const wrapper = mountSearch()
    await wrapper.get('[data-testid="gs-quick-action-node"]').trigger('click')
    expect(wrapper.emitted('create-resource')).toEqual([['agents']])
    expect(wrapper.emitted('update:open')).toEqual([[false]])
    expect(mocks.push).not.toHaveBeenCalled()

    await wrapper.setProps({ open: true })
    const input = wrapper.get('input[name="global-search"]')
    await input.setValue('> 签发 SSL 证书')
    await input.trigger('keydown', { key: 'Enter' })
    expect(wrapper.emitted('create-resource')).toEqual([['agents'], ['certs']])
    expect(mocks.push).not.toHaveBeenCalled()
  })

  it('navigates result groups from the keyboard and can recover from denied clipboard access', async () => {
    mocks.services = [{ ...sampleServices[0], name: 'edge media' }]
    mocks.copyText.mockResolvedValueOnce({ ok: false })
    const wrapper = mountSearch()
    const input = () => wrapper.get('input[name="global-search"]')
    await input().setValue('edge')
    await vi.advanceTimersByTimeAsync(250)
    await flushPromises()
    expect(wrapper.findAll('.result-group')).toHaveLength(2)
    expect(input().attributes('aria-activedescendant')).toBe('gs-item-0')
    await input().trigger('keydown', { key: 'PageDown' })
    expect(input().attributes('aria-activedescendant')).toBe('gs-item-1')
    await input().trigger('keydown', { key: 'PageUp' })
    expect(input().attributes('aria-activedescendant')).toBe('gs-item-0')
    await wrapper.get('[data-testid="gs-action-copy"]').trigger('click')
    await flushPromises()
    const manual = wrapper.get('input[readonly]')
    expect(manual.element.value).toBe('https://emby.example.com')
    expect(manual.element.selectionEnd).toBe(manual.element.value.length)
    await manual.trigger('keydown', { key: 'Enter' })
    expect(mocks.push).not.toHaveBeenCalled()
    await input().setValue('')
    expect(wrapper.find('input[readonly]').exists()).toBe(false)
  })

  it('resolves human node names instead of raw 32-char hex UUIDs, avoids duplicate domain subtitles, formats ddns_domain, and shows status dots', async () => {
    const rawUuid = '5c2b3da7c826794ad6d1b6742fc80926'
    const unknownUuid = 'abcdef0123456789abcdef0123456789'
    mocks.services = [
      {
        id: 301,
        kind: 'web',
        name: 'cpa.953699.xyz',
        status: 'active',
        entry_agent_id: rawUuid,
        entry: { frontend_url: 'https://cpa.953699.xyz' },
        backends: [{ url: 'http://127.0.0.1:8317' }],
        nodes: [{ agent_id: rawUuid, name: 'dmit-us' }]
      },
      {
        id: 302,
        kind: 'web',
        name: 'cpa-relay',
        status: 'degraded',
        entry_agent_id: rawUuid,
        service_agent_id: 'local',
        entry: { frontend_url: 'https://relay-cpa.example.com' },
        backends: [{ url: 'http://127.0.0.1:9000' }],
        nodes: [
          { agent_id: rawUuid, name: 'dmit-us' },
          { agent_id: 'local', name: 'local' }
        ]
      },
      {
        id: 303,
        kind: 'web',
        name: 'cpa-orphan',
        status: 'failed',
        entry_agent_id: unknownUuid,
        entry: { frontend_url: 'https://orphan-cpa.example.com' },
        backends: [{ url: 'http://127.0.0.1:9001' }]
      }
    ]
    mocks.agents = [
      { id: rawUuid, name: 'dmit-us', status: 'online', ddns_domain: '*.dmit.953699.xyz,cpa.953699.xyz' },
      { id: 'multi-1', name: 'cpa-multi', status: 'offline', ddns_domain: 'a.example.com,b.example.com,cpa.multi.example.com' }
    ]

    const wrapper = mountSearch()
    await wrapper.get('input[name="global-search"]').setValue('cpa')
    await vi.advanceTimersByTimeAsync(250)
    await flushPromises()

    // Raw 32-char hex UUIDs never leak anywhere in rendered text
    expect(wrapper.text()).not.toContain(rawUuid)
    expect(wrapper.text()).not.toContain(unknownUuid)

    const items = wrapper.findAll('.result-item')
    expect(items).toHaveLength(5)

    // Service 1: human node pill "dmit-us", no duplicated domain in subtitle, normal status
    expect(items[0].get('[data-testid="gs-node-pill"]').text()).toBe('dmit-us')
    expect(items[0].get('.result-item__backend').text()).toBe('HTTPS → http://127.0.0.1:8317')
    expect(statusOf(items[0])).toEqual(['dash', '配置已同步'])

    // Service 2: entry -> service node pill "dmit-us → local", warn status dot
    expect(items[1].get('[data-testid="gs-node-pill"]').text()).toBe('dmit-us → local')
    expect(statusOf(items[1])).toEqual(['triangle', '部分链路异常'])

    // Service 3: unknown UUID suppressed cleanly, danger status dot
    expect(items[2].find('[data-testid="gs-node-pill"]').exists()).toBe(false)
    expect(statusOf(items[2])).toEqual(['square', '发布受阻'])

    // Agent 1: 2 ddns domains formatted with comma-space + online dot
    expect(items[3].get('.result-item__backend').text()).toBe('*.dmit.953699.xyz, cpa.953699.xyz')
    expect(statusOf(items[3])).toEqual(['dot', '在线'])

    // Agent 2: 3+ ddns domains formatted as matched primary +N with full comma-space tooltip + offline dot
    expect(items[4].get('.result-item__backend').text()).toBe('cpa.multi.example.com +2')
    expect(items[4].get('.result-item__backend').attributes('title')).toBe('a.example.com, b.example.com, cpa.multi.example.com')
    expect(statusOf(items[4])).toEqual(['square', '离线'])
  })

  it('updates search from a failed mirror to a threshold warning and then a confirmed check', async () => {
    mocks.services = [monitoredService()]
    const wrapper = mountSearch()
    const query = async value => {
      await wrapper.get('input[name="global-search"]').setValue(value)
      await vi.advanceTimersByTimeAsync(250)
      await flushPromises()
      return statusOf(wrapper.get('.result-item'))
    }
    expect(await query('mir')).toEqual(['square', '2 个后端，1 个异常'])
    mocks.services = [monitoredService({ threshold: true })]
    expect(await query('mirr')).toEqual(['triangle', '2 个后端，1 个待复查'])
    mocks.services[0].health.targets[1].reason = ''
    expect(await query('mirror')).toEqual(['dot', '后端检查通过'])
  })

  it('uses the shared status meaning and neutral type icons for every resource', async () => {
    const day = 86400000
    mocks.services = ['pending', 'blocked', 'deleting', 'disabled'].map((status, index) => ({
      id: 500 + index, kind: 'web', name: `edge-${status}`, status, entry: { frontend_url: `https://${status}.example.com` }
    }))
    mocks.agents = [
      { id: 'n1', name: 'edge-failed', status: 'failed' },
      { id: 'n2', name: 'edge-syncing', status: 'pending' }
    ]
    mocks.certs = [
      { id: 1, domain: 'edge-ok.example.com', status: 'active', not_after: new Date(Date.now() + 80 * day).toISOString() },
      { id: 2, domain: 'edge-error.example.com', status: 'error' },
      { id: 3, domain: 'edge-off.example.com', status: 'active', enabled: false }
    ]
    const wrapper = mountSearch()
    await wrapper.get('input[name="global-search"]').setValue('edge')
    await vi.advanceTimersByTimeAsync(250)
    await flushPromises()

    const items = wrapper.findAll('.result-item')
    expect(items.slice(0, 6).map(statusOf)).toEqual([
      ['ring', '等待节点同步'], ['triangle', '节点需要升级'], ['dash', '删除中'], ['dash', '已停用'],
      // The node keeps serving its previous configuration, so this is not an outage.
      ['triangle', '同步失败'], ['ring', '同步中']
    ])
    expect(items.slice(6, 9).map((item) => statusOf(item)[0])).toEqual(['dot', 'square', 'dash'])
    for (const tray of wrapper.findAll('.gs-item-tray')) expect(tray.classes()).toEqual(['gs-item-tray'])
  })

  it('highlights matched tokens safely using <mark> without v-html injection', async () => {
    mocks.services = [
      {
        id: 401,
        kind: 'web',
        name: '<img src=x> cpa',
        entry_agent_id: 'edge-1',
        entry: { frontend_url: 'https://cpa.example.com' },
        backends: [{ url: 'http://127.0.0.1:8317' }]
      }
    ]
    const wrapper = mountSearch()
    await wrapper.get('input[name="global-search"]').setValue('<img')
    await vi.advanceTimersByTimeAsync(250)
    await flushPromises()

    expect(wrapper.find('img').exists()).toBe(false)
    const marks = wrapper.findAll('mark.gs-mark')
    expect(marks.length).toBeGreaterThan(0)
    expect(marks[0].text()).toBe('<img')
  })

  it('filters fetched groups client-side via scope pills without extra API calls', async () => {
    mocks.services = [{ id: 1, kind: 'web', name: 'edge-web', entry_agent_id: 'edge-1', entry: { frontend_url: 'https://edge.example.com' } }]
    mocks.certs = [{ id: 2, domain: 'edge.example.com', agent_id: 'edge-1', status: 'active' }]
    const wrapper = mountSearch()

    await wrapper.get('input[name="global-search"]').setValue('edge')
    // While loading, scope bar must stay hidden (preserving Tab trap contract)
    expect(wrapper.find('[data-testid="global-search-scopes"]').exists()).toBe(false)

    await vi.advanceTimersByTimeAsync(250)
    await flushPromises()

    expect(wrapper.find('[data-testid="global-search-scopes"]').exists()).toBe(true)
    expect(wrapper.findAll('.result-item')).toHaveLength(3)

    const callsBefore = mocks.fetchServicesPage.mock.calls.length
    await wrapper.get('[data-testid="gs-scope-agent"]').trigger('click')
    expect(wrapper.findAll('.result-item')).toHaveLength(1)
    expect(wrapper.get('.result-item').text()).toContain('edge-1')
    expect(mocks.fetchServicesPage).toHaveBeenCalledTimes(callsBefore)

    await wrapper.get('[data-testid="gs-scope-all"]').trigger('click')
    expect(wrapper.findAll('.result-item')).toHaveLength(3)
  })

  it('keeps loopback web entries copyable without sending the browser to its own machine', async () => {
    const url = 'http://[::1]:8096'
    mocks.services = [{ ...sampleServices[0], entry: { frontend_url: url } }]
    const wrapper = mountSearch()
    await wrapper.get('input[name="global-search"]').setValue('emby')
    await vi.advanceTimersByTimeAsync(260)
    await flushPromises()
    expect(wrapper.find('[data-testid="gs-action-open"]').exists()).toBe(false)
    await wrapper.get('[data-testid="gs-action-copy"]').trigger('click')
    expect(mocks.copyText).toHaveBeenCalledWith(url)
    expect(mocks.push).not.toHaveBeenCalled()
  })

  it('supports inline copy and open quick actions on service rows without triggering row navigation', async () => {
    mocks.services = sampleServices
    const wrapper = mountSearch()

    await wrapper.get('input[name="global-search"]').setValue('emby')
    await vi.advanceTimersByTimeAsync(250)
    await flushPromises()

    const copyBtn = wrapper.get('[data-testid="gs-action-copy"]')
    await copyBtn.trigger('click')
    await flushPromises()
    expect(mocks.copyText).toHaveBeenCalledWith('https://emby.example.com')
    expect(mocks.push).not.toHaveBeenCalled()

    const openLink = wrapper.get('[data-testid="gs-action-open"]')
    expect(openLink.attributes('href')).toBe('https://emby.example.com')
    expect(openLink.attributes('target')).toBe('_blank')
    await openLink.trigger('click')
    expect(mocks.push).not.toHaveBeenCalled()

    // Port service has copy action but no external web open link
    await wrapper.get('input[name="global-search"]').setValue('25565')
    await vi.advanceTimersByTimeAsync(250)
    await flushPromises()
    expect(wrapper.find('[data-testid="gs-action-copy"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="gs-action-open"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="gs-action-copy"]').attributes('aria-label')).toBe('复制端口')
    await wrapper.get('[data-testid="gs-action-copy"]').trigger('click')
    await flushPromises()
    expect(mocks.copyText).toHaveBeenLastCalledWith('25565')
    expect(wrapper.text()).not.toContain('0.0.0.0')
  })

  it('copies a client-ready IPv6 entry range and keeps backend credentials out of the result', async () => {
    mocks.agents = [{ id: 'edge-1', name: 'edge', public_host: '2001:db8::1' }]
    mocks.services = [{
      ...sampleServices[1],
      name: 'edge',
      entry: { ...sampleServices[1].entry, listen_port_end: 25570 },
      backends: [{ url: 'http://test:private@example.net:1234?token=hidden' }]
    }]
    const wrapper = mountSearch()
    await wrapper.get('input[name="global-search"]').setValue('edge')
    await vi.advanceTimersByTimeAsync(250)
    await flushPromises()
    const row = wrapper.get('.result-item--service')
    expect(row.get('.result-item__backend').attributes('title')).not.toMatch(/private|hidden/)
    expect(row.text()).not.toMatch(/private|hidden/)
    await row.get('[data-testid="gs-action-copy"]').trigger('click')
    expect(mocks.copyText).toHaveBeenCalledWith('[2001:db8::1]:25565-25570')
    expect(mocks.fetchAgentOptions).toHaveBeenCalledTimes(1)
  })

  it('navigates to /services?q=... from the Services group filter button while keeping header click -> /services', async () => {
    mocks.services = [sampleServices[0]]
    const wrapper = mountSearch()

    await wrapper.get('input[name="global-search"]').setValue('emby')
    await vi.advanceTimersByTimeAsync(250)
    await flushPromises()

    await wrapper.get('[data-testid="gs-filter-in-services"]').trigger('click')
    expect(mocks.push).toHaveBeenCalledWith({ path: '/services', query: { q: 'emby' } })
    expect(wrapper.emitted('update:open')?.at(-1)).toEqual([false])
  })

  it('restores recent queries after identity resolution but never carries them to a different username or group', async () => {
    const actor = { username: 'viewer', permissions: ['resource.read'], visible_resource_groups: ['home', 'office'] }
    searchActor.value = actor
    mocks.services = sampleServices
    const wrapper = mountSearch()
    await wrapper.get('input[name="global-search"]').setValue('emby')
    await vi.advanceTimersByTimeAsync(260)
    await flushPromises()
    await wrapper.findAll('.result-item')[0].trigger('click')
    wrapper.unmount()
    searchActor.value = null
    const next = mountSearch()
    const recent = '[data-testid="global-search-recent-chip"]'
    expect(next.find(recent).exists()).toBe(false)
    searchActor.value = { ...actor, visible_resource_groups: ['office', 'home'] }
    await flushPromises()
    expect(next.get(recent).text()).toBe('emby')
    const input = next.get('input[name="global-search"]')
    await next.get(recent).trigger('click')
    searchActor.value = { ...actor, username: 'other' }
    await flushPromises()
    expect(input.element.value).toBe('')
    expect(next.find(recent).exists()).toBe(false)
    await input.setValue('minecraft')
    await vi.advanceTimersByTimeAsync(260)
    await flushPromises()
    await next.findAll('.result-item')[0].trigger('click')
    await next.setProps({ open: false })
    await next.setProps({ open: true })
    expect(next.get(recent).text()).toBe('minecraft')
    searchActor.value = { ...actor, username: 'other', visible_resource_groups: ['home'] }
    await flushPromises()
    expect(next.find(recent).exists()).toBe(false)
  })

  it('persists up to 4 recent searches without altering the 14 quick-nav options or ArrowDown+Enter contract', async () => {
    mocks.services = sampleServices
    const wrapper = mountSearch()

    // Perform a search and open a result -> records recent search
    await wrapper.get('input[name="global-search"]').setValue('emby')
    await vi.advanceTimersByTimeAsync(250)
    await flushPromises()
    await wrapper.findAll('.result-item')[0].trigger('click')

    // Reopen with empty query
    await wrapper.setProps({ open: false })
    await wrapper.setProps({ open: true })
    await flushPromises()

    const recentSection = wrapper.get('[data-testid="global-search-recent"]')
    expect(recentSection.text()).toContain('emby')
    // 14 quick-nav contract stays completely intact
    expect(wrapper.findAll('.result-item--quick-nav')).toHaveLength(14)

    mocks.push.mockReset()
    await wrapper.get('.global-search-panel').trigger('keydown', { key: 'ArrowDown' })
    await wrapper.get('.global-search-panel').trigger('keydown', { key: 'Enter' })
    expect(mocks.push).toHaveBeenCalledWith('/services')

    // Clicking a recent chip restores query and triggers search
    await wrapper.setProps({ open: true })
    await wrapper.get('[data-testid="global-search-recent-chip"]').trigger('click')
    expect(wrapper.get('input[name="global-search"]').element.value).toBe('emby')

    // Clearing recent searches removes the section
    await wrapper.get('button.clear-btn').trigger('click')
    await wrapper.get('[data-testid="global-search-recent-clear"]').trigger('click')
    expect(wrapper.find('[data-testid="global-search-recent"]').exists()).toBe(false)
  })

  it('shows helpful empty-state hints in both locales and respects e.defaultPrevented on / shortcut', async () => {
    const wrapper = mountSearch({ open: false })

    // A "/" event already handled by a page (e.g., /services local search) must not open GlobalSearch
    const preventedEvent = new KeyboardEvent('keydown', { key: '/', bubbles: true, cancelable: true })
    preventedEvent.preventDefault()
    document.dispatchEvent(preventedEvent)
    expect(wrapper.emitted('update:open')).toBeUndefined()

    // Unhandled "/" opens GlobalSearch
    document.dispatchEvent(new KeyboardEvent('keydown', { key: '/', bubbles: true, cancelable: true }))
    expect(wrapper.emitted('update:open')).toEqual([[true]])

    // Empty state renders search hints cleanly in en-US with zero Chinese leaks
    setLocale('en-US', { persist: false })
    await wrapper.setProps({ open: true })
    await wrapper.get('input[name="global-search"]').setValue('no-such-match-xyz')
    await vi.advanceTimersByTimeAsync(250)
    await flushPromises()
    expect(wrapper.get('[data-testid="global-search-empty"]').text()).toContain('#id=')
    expect(collectLeakedChinese(wrapper.element)).toEqual([])
  })

  it('shows curated system Quick Actions (publish, alertRule, node, toggleTheme, toggleLocale, guide) and executes them cleanly', async () => {
    setLocale('en-US', { persist: false })
    localStorage.setItem('theme', 'light')
    const openState = ref(true)
    const openHelpSpy = vi.fn()
    activeWrapper = mount(defineComponent({
      setup: () => () => h(ThemeProvider, null, {
        default: () => h(GlobalSearch, {
          open: openState.value,
          'onUpdate:open': (val) => { openState.value = val },
          'onOpen-help': openHelpSpy
        })
      })
    }), {
      attachTo: document.body,
      global: { stubs: { Teleport: true } }
    })
    await flushPromises()

    const qa = () => activeWrapper.get('[data-testid="global-search-quick-actions"]')
    for (const id of ['publish', 'alertRule', 'node', 'toggleTheme', 'toggleLocale', 'guide']) {
      expect(qa().find(`[data-testid="gs-quick-action-${id}"]`).exists()).toBe(true)
    }
    expect(collectLeakedChinese(activeWrapper.element)).toEqual([])

    await qa().get('[data-testid="gs-quick-action-publish"]').trigger('click')
    expect(mocks.push).toHaveBeenCalledWith('/services/new')

    openState.value = true
    await flushPromises()
    await qa().get('[data-testid="gs-quick-action-alertRule"]').trigger('click')
    expect(mocks.push).toHaveBeenLastCalledWith('/notifications?view=rules&create=1')

    openState.value = true
    await flushPromises()
    await qa().get('[data-testid="gs-quick-action-toggleTheme"]').trigger('click')
    await flushPromises()
    expect(document.documentElement.dataset.theme).toBe('dark')
    expect(localStorage.getItem('theme')).toBe('dark')

    openState.value = true
    await flushPromises()
    await qa().get('[data-testid="gs-quick-action-toggleLocale"]').trigger('click')
    await flushPromises()
    expect(locale.value).toBe('zh-CN')

    openState.value = true
    await flushPromises()
    await qa().get('[data-testid="gs-quick-action-guide"]').trigger('click')
    await flushPromises()
    expect(openHelpSpy).toHaveBeenCalledTimes(1)
    expect(openState.value).toBe(false)
    localStorage.removeItem('theme')
  })

  it('finds and executes system commands via > command mode (alertRule, theme, language)', async () => {
    const wrapper = mountSearch()
    const input = wrapper.get('input[name="global-search"]')

    await input.setValue('> 报警规则')
    await input.trigger('keydown', { key: 'Enter' })
    expect(mocks.push).toHaveBeenCalledWith('/notifications?view=rules&create=1')

    await wrapper.setProps({ open: true })
    await wrapper.get('input[name="global-search"]').setValue('> 语言')
    await wrapper.get('input[name="global-search"]').trigger('keydown', { key: 'Enter' })
    await flushPromises()
    expect(locale.value).toBe('en-US')
  })

  it('searches alert rules in parallel, renders status dots and condition summaries, and navigates to /notifications?view=rules&rule_id=<id>', async () => {
    mocks.services = [sampleServices[0]]
    mocks.fetchAlertRules.mockResolvedValue([
      {
        id: 'alrl_cpu_high',
        name: 'Emby 节点 CPU 告警',
        description: '核心媒体节点高负载监控',
        enabled: true,
        trigger_type: 'node.cpu_high',
        condition: { threshold_percent: 85, duration_seconds: 300, hysteresis_percent: 5 },
        scope: { mode: 'all' },
        severity: 'critical',
        firing_count: 1
      },
      {
        id: 'alrl_cert_warn',
        name: 'Cert Expiry Warning',
        enabled: true,
        trigger_type: 'cert.expiring',
        condition: { days_before_expiry: 14 },
        scope: { mode: 'all' },
        severity: 'warning',
        firing_count: 0
      },
      {
        id: 'alrl_disabled',
        name: 'Paused Disk Check',
        enabled: false,
        trigger_type: 'node.disk_high',
        condition: { threshold_percent: 90, duration_seconds: 600 },
        scope: { mode: 'all' },
        severity: 'info',
        firing_count: 0
      }
    ])

    const wrapper = mountSearch()
    const input = wrapper.get('input[name="global-search"]')
    await input.setValue('emby')
    await vi.advanceTimersByTimeAsync(250)
    await flushPromises()

    expect(mocks.fetchAlertRules).toHaveBeenCalledTimes(1)
    expect(wrapper.find('[data-testid="gs-scope-alertRule"]').exists()).toBe(true)

    // Filter to alert rules via scope pill without extra requests
    await wrapper.get('[data-testid="gs-scope-alertRule"]').trigger('click')
    const ruleItems = wrapper.findAll('.result-item')
    expect(ruleItems).toHaveLength(1)
    expect(ruleItems[0].text()).toContain('Emby 节点 CPU 告警')
    expect(ruleItems[0].text()).toContain('85%')
    expect(statusOf(ruleItems[0])).toEqual(['square', '告警中'])

    // Clicking group header goes to /notifications?view=rules
    await wrapper.get('button.result-group__header').trigger('click')
    expect(mocks.push).toHaveBeenCalledWith({ path: '/notifications', query: { view: 'rules' } })

    // Reopen and click the alert rule item -> /notifications?view=rules&rule_id=alrl_cpu_high
    mocks.push.mockReset()
    await wrapper.setProps({ open: true })
    await wrapper.get('input[name="global-search"]').setValue('#id=alrl_cpu_high')
    await vi.advanceTimersByTimeAsync(250)
    await flushPromises()
    // Reuses 30s cache for alert rules
    expect(mocks.fetchAlertRules).toHaveBeenCalledTimes(1)
    await wrapper.get('.result-item').trigger('click')
    expect(mocks.push).toHaveBeenCalledWith({
      path: '/notifications',
      query: { view: 'rules', rule_id: 'alrl_cpu_high' }
    })

    // Check en-US rendering with active & disabled status dots and zero Chinese leaks
    setLocale('en-US', { persist: false })
    await wrapper.setProps({ open: true })
    await wrapper.get('input[name="global-search"]').setValue('cert')
    await vi.advanceTimersByTimeAsync(250)
    await flushPromises()
    expect(wrapper.text()).toContain('Alert Rules')
    expect(wrapper.text()).toContain('Cert Expiry Warning')
    expect(statusOf(wrapper)).toEqual(['dot', 'Enabled'])
    expect(collectLeakedChinese(wrapper.element)).toEqual([])

    await wrapper.get('input[name="global-search"]').setValue('paused')
    await vi.advanceTimersByTimeAsync(250)
    await flushPromises()
    expect(statusOf(wrapper)).toEqual(['dash', 'Disabled'])
    expect(collectLeakedChinese(wrapper.element)).toEqual([])
  })

  it('matches phrase, multi-word, and case-insensitive id commands in navigationMatches', async () => {
    const wrapper = mountSearch()
    const input = () => wrapper.get('input[name="global-search"]')

    // Chinese contiguous phrase "发布服务"
    await input().setValue('发布服务')
    await vi.advanceTimersByTimeAsync(250)
    await flushPromises()
    await wrapper.get('.global-search-panel').trigger('keydown', { key: 'Enter' })
    expect(mocks.push).toHaveBeenCalledWith('/services/new?kind=web')

    // Chinese phrase "切换语言"
    await wrapper.setProps({ open: true })
    await input().setValue('切换语言')
    await vi.advanceTimersByTimeAsync(250)
    await flushPromises()
    await wrapper.get('.global-search-panel').trigger('keydown', { key: 'Enter' })
    await flushPromises()
    expect(locale.value).toBe('en-US')

    // English multi-word "Toggle Theme"
    localStorage.setItem('theme', 'light')
    document.documentElement.dataset.theme = 'light'
    await wrapper.setProps({ open: true })
    await input().setValue('Toggle Theme')
    await vi.advanceTimersByTimeAsync(250)
    await flushPromises()
    await wrapper.get('.global-search-panel').trigger('keydown', { key: 'Enter' })
    await flushPromises()
    expect(document.documentElement.dataset.theme).toBe('dark')

    // English multi-word "Switch Language"
    await wrapper.setProps({ open: true })
    await input().setValue('Switch Language')
    await vi.advanceTimersByTimeAsync(250)
    await flushPromises()
    await wrapper.get('.global-search-panel').trigger('keydown', { key: 'Enter' })
    await flushPromises()
    expect(locale.value).toBe('zh-CN')

    // Case-insensitive camelCase command id in > mode
    await wrapper.setProps({ open: true })
    await input().setValue('> toggleTheme')
    await wrapper.get('.global-search-panel').trigger('keydown', { key: 'Enter' })
    await flushPromises()
    expect(document.documentElement.dataset.theme).toBe('light')
    localStorage.removeItem('theme')
  })

  it('finds all five themes by their current and former names from > command mode without Chinese leaks in en-US', async () => {
    const openState = ref(true)
    activeWrapper = mount(defineComponent({
      setup: () => () => h(ThemeProvider, null, {
        default: () => h(GlobalSearch, {
          open: openState.value,
          'onUpdate:open': (val) => { openState.value = val }
        })
      })
    }), {
      attachTo: document.body,
      global: { stubs: { Teleport: true } }
    })
    await flushPromises()

    // Quick actions & quick nav carry icon trays
    expect(activeWrapper.findAll('.gs-quick-action__icon')).toHaveLength(6)
    expect(activeWrapper.findAll('.result-item--quick-nav .gs-item-tray')).toHaveLength(14)

    const input = () => activeWrapper.get('input[name="global-search"]')
    for (const [query, accentId] of [
      ['> 青瓷', 'green'],
      ['> 梅子', 'violet'],
      ['> 陶土', 'orange'],
      ['> 石墨', 'graphite'],
      ['> 靛蓝', 'blue'],
      ['> Celadon', 'green'],
      ['> Plum', 'violet'],
      ['> Clay', 'orange'],
      ['> Graphite', 'graphite'],
      ['> Indigo', 'blue'],
      ['> 极光紫靛', 'violet'],
      ['> 翡翠森系', 'green'],
      ['> 琥珀暖光', 'orange'],
      ['> 现代蔚蓝', 'blue'],
      ['> Aurora Violet', 'violet'],
      ['> Emerald Studio', 'green'],
      ['> Amber Flame', 'orange'],
      ['> Cobalt Pulse', 'blue']
    ]) {
      openState.value = true
      await flushPromises()
      await input().setValue(query)
      await flushPromises()
      const presetOption = activeWrapper.get(`[data-theme-preset="${accentId}"]`)
      expect(presetOption.find(`[data-accent="${accentId}"]`).exists()).toBe(true)
      await input().trigger('keydown', { key: 'Enter' })
      await flushPromises()
      expect(document.documentElement.dataset.accent).toBe(accentId)
      expect(localStorage.getItem('theme_accent')).toBe(accentId)
    }

    // A plain search for "主题" also reaches every theme, next to the light/dark toggle.
    openState.value = true
    await flushPromises()
    await input().setValue('主题')
    await flushPromises()
    expect(activeWrapper.findAll('[data-theme-preset]')).toHaveLength(5)

    // Verify English command mode renders all presets cleanly with zero Chinese leaks
    setLocale('en-US', { persist: false })
    openState.value = true
    await flushPromises()
    await input().setValue('> theme')
    await flushPromises()
    for (const accentId of ['blue', 'green', 'violet', 'orange', 'graphite']) {
      expect(activeWrapper.find(`[data-theme-preset="${accentId}"]`).exists()).toBe(true)
    }
    expect(collectLeakedChinese(activeWrapper.element)).toEqual([])
    localStorage.removeItem('theme_accent')
  })

  it('syncs fetched alert rules into the shared Vue Query cache under ["alert-rules"] for passive shell telemetry', async () => {
    const queryClient = new QueryClient()
    const fetchedRules = [
      {
        id: 'alrl_disk',
        name: 'Disk Almost Full',
        enabled: true,
        trigger_type: 'node.disk_high',
        condition: { threshold_percent: 90, duration_seconds: 300 },
        scope: { mode: 'all' },
        severity: 'critical',
        firing_count: 2
      }
    ]
    mocks.fetchAlertRules.mockResolvedValue(fetchedRules)

    activeWrapper = mount(GlobalSearch, {
      props: { open: true },
      attachTo: document.body,
      global: {
        provide: { VUE_QUERY_CLIENT: queryClient },
        stubs: { Teleport: true }
      }
    })
    await activeWrapper.get('input[name="global-search"]').setValue('disk')
    await vi.advanceTimersByTimeAsync(250)
    await flushPromises()

    expect(queryClient.getQueryData(['alert-rules'])).toEqual(fetchedRules)
    queryClient.clear()
  })
})
