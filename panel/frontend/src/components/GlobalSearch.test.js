import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import GlobalSearch from './GlobalSearch.vue'
import { resetModalStack } from '../composables/useModalStack'
import { setLocale } from '../i18n'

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

describe('GlobalSearch UX upgrades (node badges, highlighting, scopes, quick actions, recents, shortcut)', () => {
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
})
