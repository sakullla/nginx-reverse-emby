import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { nextTick, ref } from 'vue'
import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import { createMemoryHistory, createRouter } from 'vue-router'
import ServiceCreatePage from './ServiceCreatePage.vue'
import { LAST_ENTRY_AGENT_KEY } from '../../components/service/composer'
import { messageStore } from '../../stores/messages'
import { setLocale } from '../../i18n'
import { collectLeakedChinese, useEnglishLocale } from '../../test/zeroLeak'
import { resetPickerStack } from '../../components/pickers/pickerStack.js'
import { resetRecentPicksCache } from '../../components/pickers/recentPicks.js'

const DEFAULT_AGENTS = [
  { id: 'local', name: 'Local Node', status: 'online', config_blocked: '' },
  { id: 'edge-1', name: 'Edge HK', status: 'online', config_blocked: '' },
  { id: 'edge-old', name: 'Legacy Edge', status: 'online', config_blocked: 'needs_upgrade' }
]

let agentRows = [...DEFAULT_AGENTS]
const mockFetchAgentOptions = vi.fn()
const mockFetchRelayListenerOptions = vi.fn()
const mockFetchAgents = vi.fn()
const mockPreviewService = vi.fn()
const mockPreflightService = vi.fn()
const mockCreateMutateAsync = vi.fn()
const mockFetchPluginCapabilitiesStatus = vi.fn()
const mockCopyText = vi.fn()

function optionRow(agent) {
  return { id: agent.id, name: agent.name, status: agent.status, online: agent.status === 'online', host: agent.host || agent.id, tags: [] }
}

function agentOptionsReply(params = {}) {
  let rows = agentRows
  if (params.ids) rows = rows.filter((agent) => params.ids.includes(agent.id))
  if (params.status === 'online') rows = rows.filter((agent) => agent.status === 'online')
  if (params.status === 'upgrade') rows = rows.filter((agent) => agent.config_blocked === 'needs_upgrade')
  const size = params.pageSize || 50
  return { items: rows.slice(0, size).map(optionRow), total: rows.length, page: 1, page_size: size }
}

vi.mock('../../context/useAuthState', () => ({
  useAuthState: () => ({ hasToken: ref(true) })
}))

vi.mock('../../utils/clipboard', async (importOriginal) => {
  const actual = await importOriginal()
  return {
    ...actual,
    copyText: (...args) => mockCopyText(...args)
  }
})

vi.mock('../../api', async (importOriginal) => {
  const actual = await importOriginal()
  return {
    ...actual,
    fetchAgentOptions: (...args) => mockFetchAgentOptions(...args),
    fetchRelayListenerOptions: (...args) => mockFetchRelayListenerOptions(...args),
    fetchAgents: (...args) => mockFetchAgents(...args),
    preflightService: (...args) => mockPreflightService(...args),
    previewService: (...args) => mockPreviewService(...args)
  }
})

vi.mock('../../hooks/useEgressProfiles', () => ({
  useEgressProfiles: () => ({
    data: ref([
      { id: 7, name: 'Corp Socks', type: 'socks', enabled: true }
    ])
  })
}))

vi.mock('../../hooks/useServices', () => ({
  useCreateService: () => ({ mutateAsync: mockCreateMutateAsync })
}))

vi.mock('../../api/plugins', async (importOriginal) => {
  const actual = await importOriginal()
  return {
    ...actual,
    fetchPluginCapabilitiesStatus: (...args) => mockFetchPluginCapabilitiesStatus(...args)
  }
})

const mounted = []
const queryClients = []

async function mountPage(path = '/services/new') {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/services', name: 'services', component: { template: '<div />' } },
      { path: '/services/new', name: 'service-create', component: { template: '<div />' } },
      { path: '/services/:id', name: 'service-detail', component: { template: '<div />' } }
    ]
  })
  await router.push(path)
  await router.isReady()
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  queryClients.push(queryClient)
  const wrapper = mount(ServiceCreatePage, {
    attachTo: document.body,
    global: { plugins: [router, [VueQueryPlugin, { queryClient }]] }
  })
  mounted.push(wrapper)
  await flushPromises()
  return { wrapper, router }
}

async function pickNode(wrapper, testId, key) {
  await wrapper.get(`[data-testid="${testId}"] .resource-picker__trigger`).trigger('click')
  await flushPromises()
  await nextTick()
  const panelId = wrapper.get(`[data-testid="${testId}"] .resource-picker__trigger`).attributes('aria-controls')
  const option = document.getElementById(panelId).querySelector(`[role="option"][data-key="${key}"]:not([data-pinned])`)
  expect(option, `${testId} option ${key}`).toBeTruthy()
  option.click()
  await flushPromises()
}

function submitButton(wrapper) {
  return wrapper.get('[data-testid="wizard-submit-btn"]')
}

async function publish(wrapper) {
  await submitButton(wrapper).trigger('click')
  await flushPromises()
}

const currentActor = ref(null)
vi.mock('../../context/useAccessControl.js', () => ({
  useAccessControl: () => ({ actor: currentActor })
}))

beforeEach(() => {
  currentActor.value = null
  localStorage.clear()
  messageStore.clearAll()
  resetPickerStack()
  resetRecentPicksCache()
  agentRows = [...DEFAULT_AGENTS]
  mockFetchAgents.mockReset()
  mockFetchAgentOptions.mockReset()
  mockFetchAgentOptions.mockImplementation(async (params) => agentOptionsReply(params))
  mockFetchRelayListenerOptions.mockReset()
  mockFetchRelayListenerOptions.mockResolvedValue({
    items: [{ id: 1, name: 'hk-relay', agent_id: 'edge-1', agent_name: 'Edge HK', host: 'hk.example.com', port: 40001, enabled: true, status: 'active', tags: [] }],
    total: 1,
    page: 1,
    page_size: 50
  })
  mockPreviewService.mockReset()
  mockPreflightService.mockReset().mockResolvedValue({ dns: { status: 'matched', domain: 'check.example.com' } })
  mockCreateMutateAsync.mockReset()
  mockCopyText.mockReset()
  mockCopyText.mockResolvedValue({ ok: true })
  mockFetchPluginCapabilitiesStatus.mockReset()
  mockFetchPluginCapabilitiesStatus.mockResolvedValue({
    marketplace_available: true,
    capabilities: []
  })
})

afterEach(() => {
  while (mounted.length) mounted.pop().unmount()
  while (queryClients.length) queryClients.pop().clear()
  messageStore.clearAll()
  document.body.innerHTML = ''
})

describe('ServiceCreatePage — streamlined one-step publisher', () => {
  it('keeps a direct publish link readable but never submits a form without write permission', async () => {
    currentActor.value = { permissions: ['resource.read'] }
    const { wrapper } = await mountPage('/services/new?kind=port')
    expect(wrapper.get('[data-testid="publish-readonly"]').text()).toContain('仅可查看')
    expect(wrapper.find('[data-testid="wizard-submit-btn"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="wizard-back-link"]').exists()).toBe(true)
    expect(mockCreateMutateAsync).not.toHaveBeenCalled()
  })

  it('focuses first screen on type, compact preset pills, access address, backend, entry node and two-way forwarding mode', async () => {
    const { wrapper } = await mountPage()
    const core = wrapper.get('[data-testid="workbench-core-section"]')
    expect(core.findAll('.base-field__label').map((label) => label.text().replace('*', '').trim())).toEqual(['访问域名', '应用地址', '入口节点', '转发方式'])
    expect(core.find('[data-testid="workbench-kind-group"]').exists()).toBe(true)
    expect(core.find('[data-testid="workbench-web-presets"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="workbench-path-summary"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="service-preflight-panel"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="workbench-cross-node-switch"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="routing-relay-port"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="routing-relay-host"]').exists()).toBe(false)

    // Only 2 forwarding mode choices: Direct (default) vs Via Relay
    const routingButtons = core.findAll('[data-testid="routing-path-mode"] button')
    expect(routingButtons).toHaveLength(2)
    expect(routingButtons[0].attributes('aria-checked')).toBe('true')
    expect(routingButtons[0].text()).toContain('直连')
    expect(routingButtons[1].text()).toContain('经 Relay 转发')

    // Explanation linked to control and shown on focus
    const domain = wrapper.get('[data-testid="frontend-host-input"] input')
    const hint = document.getElementById(domain.attributes('aria-describedby').split(' ')[0])
    expect(hint.textContent).toContain('80 和 443')
    expect(hint.closest('p').style.display).toBe('none')
    domain.element.focus()
    await nextTick()
    expect(hint.closest('p').style.display).toBe('')

    // On-demand preflight panel mounts only when expanded after entering an address
    await domain.setValue('check.example.com')
    expect(mockPreflightService).not.toHaveBeenCalled()
    await wrapper.get('[data-testid="workbench-preflight-toggle"]').trigger('click')
    expect(wrapper.find('[data-testid="service-preflight-panel"]').exists()).toBe(true)
    expect(mockPreflightService).toHaveBeenCalledTimes(1)
    expect(mockPreflightService.mock.calls[0][0]).toMatchObject({ check_dns: true, check_backend: false })

    await wrapper.get('[data-testid="workbench-advanced-toggle"]').trigger('click')
    expect(wrapper.get('[data-testid="wizard-service-name-input"]').isVisible()).toBe(true)
    expect(wrapper.find('[data-testid="workbench-cross-node-switch"]').exists()).toBe(false)
  })

  it('publishes a website in one click with zero preview calls, returns to services list, and shows actionable toast', async () => {
    mockCreateMutateAsync.mockResolvedValue({
      service: {
        id: 42,
        kind: 'web',
        name: 'media.example.com',
        status: 'pending',
        entry_agent_id: 'edge-1',
        entry: { frontend_url: 'https://media.example.com' },
        nodes: [{ agent_id: 'edge-1', name: 'Edge HK', roles: ['entry'], state: 'pending' }]
      }
    })

    const { wrapper, router } = await mountPage('/services/new?agent_id=edge-1')

    expect(submitButton(wrapper).text()).toContain('发布服务')
    expect(submitButton(wrapper).attributes('disabled')).toBeDefined()

    await wrapper.get('[data-testid="wizard-template-webEmby"]').trigger('click')
    await wrapper.get('[data-testid="web-backend-url-0"] input').setValue('http://127.0.0.1:8096')
    expect(wrapper.find('[data-testid="backend-docker-loopback-hint"]').exists()).toBe(true)
    await wrapper.get('[data-testid="frontend-host-input"] input').setValue('media.example.com')

    expect(submitButton(wrapper).attributes('disabled')).toBeUndefined()
    expect(mockPreviewService).not.toHaveBeenCalled()

    // One-step publish: no confirmation modal, no result screen
    await publish(wrapper)
    expect(document.body.querySelector('[data-test="service-confirm-save-modal"]')).toBeNull()
    expect(mockPreviewService).not.toHaveBeenCalled()
    expect(mockCreateMutateAsync).toHaveBeenCalledTimes(1)

    const call = mockCreateMutateAsync.mock.calls[0][0]
    expect(call.idempotencyKey).toBeTruthy()
    expect(call.input.kind).toBe('web')
    expect(call.input.entry.frontend_url).toBe('https://media.example.com')
    expect(call.input.entry.redirect_http_to_https).toBe(true)
    expect(call.input.options.rillight_acceleration).toBe(true)
    expect(call.input.routing).toEqual({ path_mode: 'direct' })
    expect(call.input.backends).toEqual([{ url: 'http://127.0.0.1:8096' }])
    expect(localStorage.getItem(LAST_ENTRY_AGENT_KEY)).toBe('edge-1')

    // Navigated directly back to /services preserving agent_id filter
    expect(router.currentRoute.value).toMatchObject({ name: 'services', query: { agent_id: 'edge-1' } })

    // Actionable toast with Copy Address & View Details
    const toast = messageStore.state.messages.find((m) => m.type === 'success')
    expect(toast).toBeTruthy()
    expect(toast.text).toBe('https://media.example.com')
    const copyAction = toast.actions.find((a) => a.testId === 'toast-copy-service-address')
    const viewAction = toast.actions.find((a) => a.testId === 'toast-view-service-detail')
    await copyAction.onClick()
    expect(mockCopyText).toHaveBeenCalledWith('https://media.example.com')
    await viewAction.onClick()
    await flushPromises()
    expect(router.currentRoute.value).toMatchObject({ name: 'service-detail', params: { id: '42' } })
    expect(mockFetchAgents).not.toHaveBeenCalled()
  })

  it('switches to Via Relay with automatic first hop listener picker, multi-hop and Obfs', async () => {
    mockCreateMutateAsync.mockResolvedValue({
      service: { id: 55, kind: 'web', entry: { frontend_url: 'https://relay.example.com' } }
    })

    const { wrapper } = await mountPage()
    await wrapper.get('[data-testid="frontend-host-input"] input').setValue('relay.example.com')
    await wrapper.get('[data-testid="web-backend-url-0"] input').setValue('http://192.168.1.20:8096')

    // Clicking Via Relay automatically reveals Hop 1 listener picker and Obfs toggle
    await wrapper.get('[data-testid="routing-path-mode"] [data-value="custom"]').trigger('click')
    expect(wrapper.find('[data-testid="relay-layer-picker-0"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="relay-obfs-switch"]').exists()).toBe(true)

    await pickNode(wrapper, 'relay-layer-picker-0', '1')
    document.body.dispatchEvent(new MouseEvent('mousedown', { bubbles: true }))
    await flushPromises()
    await wrapper.get('[data-testid="relay-obfs-switch"] button').trigger('click')
    expect(wrapper.get('[data-testid="workbench-local-address"]').text()).toContain('Edge HK')
    await wrapper.get('[data-testid="workbench-preflight-toggle"]').trigger('click')
    await flushPromises()
    expect(mockPreflightService.mock.calls[0][0]).toMatchObject({
      entry_agent_id: 'local', service_agent_id: 'edge-1', check_dns: true, check_backend: true
    })
    expect(wrapper.get('[data-testid="preflight-scope"]').text()).toContain('不经过 Relay')

    await publish(wrapper)
    expect(mockCreateMutateAsync).toHaveBeenCalledTimes(1)
    expect(mockCreateMutateAsync.mock.calls[0][0].input.service_agent_id).toBeUndefined()
    expect(mockCreateMutateAsync.mock.calls[0][0].input.routing).toEqual({
      path_mode: 'custom',
      relay_layers: [[1]],
      relay_obfs: true
    })
  })

  it('focuses empty required fields from footer chips', async () => {
    const { wrapper } = await mountPage()
    await wrapper.get('[data-testid="composer-missing-entry.frontend_url"]').trigger('click')
    await flushPromises()
    const domain = wrapper.get('[data-testid="frontend-host-input"] input')
    expect(document.activeElement).toBe(domain.element)
    await domain.setValue('my.example.org')
    await wrapper.get('[data-testid="composer-missing-backends"]').trigger('click')
    await flushPromises()
    expect(document.activeElement).toBe(wrapper.get('[data-testid="web-backend-url-0"] input').element)
  })

  it.each([
    ['web', 'web-backend-url-0', 'http://[::ffff:0:0]:8096', 'http://[::1]:8096'],
    ['port', 'port-backend-host-0', '0.0.0.0', '::1']
  ])('blocks a new %s backend that only identifies a listener before either probing or publishing', async (kind, field, invalid, valid) => {
    const { wrapper } = await mountPage('/services/new?kind=' + kind)
    if (kind === 'web') {
      await wrapper.get('[data-testid="frontend-host-input"] input').setValue('media.example.com')
    } else {
      await wrapper.get('[data-testid="port-listen-port-input"] input').setValue('1080')
      await wrapper.get('[data-testid="port-backend-port-0"] input').setValue('8096')
    }
    const target = wrapper.get(`[data-testid="${field}"] input`)
    await target.setValue(invalid)
    await wrapper.get('[data-testid="workbench-preflight-toggle"]').trigger('click')
    await flushPromises()
    expect(mockPreflightService).not.toHaveBeenCalled()
    expect(document.activeElement).toBe(target.element)
    await publish(wrapper)
    expect(mockCreateMutateAsync).not.toHaveBeenCalled()
    expect(target.attributes('aria-invalid')).toBe('true')
    expect(wrapper.get('[data-testid="service-backends-field"]').text()).toContain('监听')
    await target.setValue(valid)
    mockCreateMutateAsync.mockResolvedValueOnce({ service: { id: 94, kind, status: 'pending' } })
    await publish(wrapper)
    expect(mockCreateMutateAsync.mock.calls[0][0].input.backends).toEqual([kind === 'web' ? { url: valid } : { host: valid, port: 8096 }])
  })

  it('publishes from the game link with distinct client and target ports, preserving edits when a preset is cleared', async () => {
    const { wrapper, router } = await mountPage('/services/new?kind=port&template=portGameTcp')
    expect(wrapper.get('[data-testid="workbench-core-section"]').text()).toContain('场景预设：Minecraft Java')
    const external = wrapper.get('[data-testid="port-listen-port-input"] input')
    const host = wrapper.get('[data-testid="port-backend-host-0"] input')
    await wrapper.get('[data-testid="composer-missing-backends[0].host"]').trigger('click')
    await flushPromises()
    expect(document.activeElement).toBe(host.element)
    await external.setValue('25566')
    await host.setValue('127.0.0.1')
    await wrapper.get('[data-testid="workbench-preset-reset"]').trigger('click')
    await flushPromises()
    expect(external.element.value).toBe('25566')
    expect(host.element.value).toBe('127.0.0.1')
    expect(wrapper.get('[data-testid="port-backend-port-0"] input').element.value).toBe('')
    await wrapper.get('[data-testid="port-backend-port-0"] input').setValue('25565')
    mockCreateMutateAsync.mockResolvedValue({
      service: { id: 91, kind: 'port', status: 'active', entry: { protocol: 'tcp', listen_port: 25566 } }
    })
    await publish(wrapper)
    const { input } = mockCreateMutateAsync.mock.calls[0][0]
    expect(input.entry).toMatchObject({ protocol: 'tcp', listen_port: 25566 })
    expect(input.backends[0]).toMatchObject({ host: '127.0.0.1', port: 25565 })
    expect(router.currentRoute.value.name).toBe('services')
  })

  it('shows and copies full host:port in publish toast when creating a wildcard port service on /services/new', async () => {
    agentRows = [
      { id: 'local', name: 'Local Node', status: 'online', config_blocked: '', host: 'local.example.com' },
      { id: 'edge-1', name: 'Edge HK', status: 'online', config_blocked: '', host: 'hk.example.com' }
    ]
    mockCreateMutateAsync.mockResolvedValue({
      service: {
        id: 112,
        kind: 'port',
        status: 'pending',
        entry_agent_id: 'edge-1',
        entry: { protocol: 'tcp', listen_host: '0.0.0.0', listen_port: 27383 },
        nodes: [{ agent_id: 'edge-1', name: 'Edge HK', roles: ['entry'], state: 'pending' }]
      }
    })

    const { wrapper, router } = await mountPage('/services/new?kind=port&agent_id=edge-1')
    await wrapper.get('[data-testid="port-listen-port-input"] input').setValue('27383')
    await wrapper.get('[data-testid="port-backend-host-0"] input').setValue('192.168.1.20')
    await wrapper.get('[data-testid="port-backend-port-0"] input').setValue('27383')

    await publish(wrapper)

    expect(router.currentRoute.value).toMatchObject({ name: 'services', query: { agent_id: 'edge-1' } })
    const toast = messageStore.state.messages.find((m) => m.type === 'success')
    expect(toast).toBeTruthy()
    expect(toast.text).toBe('hk.example.com:27383')
    const copyAction = toast.actions.find((a) => a.testId === 'toast-copy-service-address')
    expect(copyAction).toBeTruthy()
    await copyAction.onClick()
    expect(mockCopyText).toHaveBeenCalledWith('hk.example.com:27383')
  })

  it('hides entry node selector in single-node mode and shows it in multi-node mode', async () => {
    agentRows = [{ id: 'local', name: 'Local Node', status: 'online', config_blocked: '' }]
    const single = await mountPage()
    expect(single.wrapper.find('[data-testid="workbench-nodes-block"]').exists()).toBe(false)
    expect(single.wrapper.find('[data-testid="wizard-entry-agent-select"]').exists()).toBe(false)
    expect(single.wrapper.get('[data-testid="workbench-single-entry"]').text()).toContain('Local Node')
    single.wrapper.unmount()
    mounted.pop()

    agentRows = [...DEFAULT_AGENTS]
    const multi = await mountPage()
    expect(multi.wrapper.find('[data-testid="workbench-nodes-block"]').exists()).toBe(true)
    expect(multi.wrapper.get('[data-testid="wizard-entry-agent-select"]').text()).toContain('Local Node')
    await multi.wrapper.get('[data-testid="web-backend-url-0"] input').setValue('http://127.0.0.1:8096')
    await pickNode(multi.wrapper, 'wizard-entry-agent-select', 'edge-1')
    expect(multi.wrapper.get('[data-testid="workbench-local-address"]').text()).toContain('Edge HK')
  })

  it('retains an unavailable entry from a link until replaced and retains idempotency key on timeout', async () => {
    agentRows = [DEFAULT_AGENTS[0]]
    const { wrapper } = await mountPage('/services/new?agent_id=gone')
    expect(wrapper.text()).toContain('无法确认先前选中的节点')
    await wrapper.get('[data-testid="frontend-host-input"] input').setValue('media.example.com')
    await wrapper.get('[data-testid="web-backend-url-0"] input').setValue('http://192.168.1.20:8096')
    await publish(wrapper)
    expect(mockCreateMutateAsync).not.toHaveBeenCalled()
    await pickNode(wrapper, 'wizard-entry-agent-select', DEFAULT_AGENTS[0].id)
    expect(wrapper.text()).not.toContain('无法确认先前选中的节点')

    mockCreateMutateAsync.mockRejectedValue(new Error('timeout'))
    await publish(wrapper)
    expect(wrapper.get('[data-testid="workbench-submit-error"]').text()).toContain('暂无法确认')
    await publish(wrapper)
    expect(mockCreateMutateAsync.mock.calls[0][0].idempotencyKey).toBe(mockCreateMutateAsync.mock.calls[1][0].idempotencyKey)
  })

  it('reveals invalid collapsed advanced fields before publishing and keeps inputs on server field conflict', async () => {
    const conflictError = new Error('media.example.com is already published on local')
    conflictError.fieldErrors = { 'entry.frontend_url': 'media.example.com is already published on local' }
    conflictError.fields = [{ field: 'entry.frontend_url', message: 'media.example.com is already published on local' }]
    mockCreateMutateAsync.mockRejectedValueOnce(conflictError)

    const { wrapper, router } = await mountPage('/services/new?template=webEmby')
    await wrapper.get('[data-testid="web-backend-url-0"] input').setValue('http://192.168.1.20:8096')
    await wrapper.get('[data-testid="frontend-host-input"] input').setValue('media.example.com')
    await wrapper.get('[data-testid="workbench-advanced-toggle"]').trigger('click')
    await wrapper.get('[data-testid="wizard-service-name-input"] input').setValue('My Emby')

    await wrapper.get('[data-test="workbench-section-access-security"] .workbench-section__trigger').trigger('click')
    await flushPromises()
    await wrapper.get('[data-testid="policy-manual-override-toggle"]').trigger('click')
    await wrapper.get('[data-testid="policy-ref-id-input"] input').setValue('policy:official.waf:default')
    await wrapper.get('[data-testid="policy-ref-overlay-textarea"]').setValue('{bad json')
    await wrapper.get('[data-test="workbench-section-access-security"] .workbench-section__trigger').trigger('click')
    await wrapper.get('[data-testid="workbench-advanced-toggle"]').trigger('click')

    // Local validation blocks submit and expands group
    await publish(wrapper)
    expect(mockCreateMutateAsync).not.toHaveBeenCalled()
    expect(wrapper.get('[data-test="workbench-section-access-security"] .workbench-section__trigger').attributes('aria-expanded')).toBe('true')
    expect(wrapper.get('[data-testid="workbench-advanced-toggle"]').attributes('aria-expanded')).toBe('true')

    // Fix JSON -> server field conflict keeps inputs on page and rotates idempotency key
    await wrapper.get('[data-testid="policy-ref-overlay-textarea"]').setValue('{"mode":"block"}')
    await publish(wrapper)
    expect(mockCreateMutateAsync).toHaveBeenCalledTimes(1)
    expect(router.currentRoute.value.name).toBe('service-create')
    expect(wrapper.text()).toContain('media.example.com 已在节点 local 发布')
    expect(wrapper.get('[data-testid="wizard-service-name-input"] input').element.value).toBe('My Emby')

    mockCreateMutateAsync.mockResolvedValueOnce({
      service: { id: 5, kind: 'web', status: 'pending', entry: { frontend_url: 'https://other.example.com' }, nodes: [] }
    })
    await wrapper.get('[data-testid="frontend-host-input"] input').setValue('other.example.com')
    await publish(wrapper)
    expect(mockCreateMutateAsync).toHaveBeenCalledTimes(2)
    expect(mockCreateMutateAsync.mock.calls[1][0].idempotencyKey).not.toBe(mockCreateMutateAsync.mock.calls[0][0].idempotencyKey)
    expect(router.currentRoute.value.name).toBe('services')
  })

  it('supports all 4 port modes, quick-fill pills, and leave confirmation when dirty', async () => {
    mockCreateMutateAsync.mockResolvedValue({
      service: { id: 99, kind: 'port', status: 'pending', entry: { protocol: 'tcp', listen_port: 1080, listen_mode: 'proxy' }, nodes: [] }
    })

    const { wrapper, router } = await mountPage('/services/new?kind=port')
    expect(wrapper.get('[data-testid="wizard-kind-port"]').attributes('aria-checked')).toBe('true')
    await wrapper.get('[data-testid="quick-port-portSsh"]').trigger('click')
    expect(wrapper.get('[data-testid="port-listen-port-input"] input').element.value).toBe('2222')
    expect(wrapper.get('[data-testid="port-backend-port-0"] input').element.value).toBe('22')

    await wrapper.get('[data-testid="workbench-advanced-toggle"]').trigger('click')
    await wrapper.get('[data-testid="wizard-port-mode-range"]').trigger('click')
    await wrapper.get('[data-testid="port-listen-port-input"] input').setValue('30000')
    await wrapper.get('[data-testid="port-listen-port-end-input"] input').setValue('31500')
    expect(wrapper.text()).toContain('范围不超过 1000 个端口')

    await wrapper.get('[data-testid="wizard-port-mode-tlsSni"]').trigger('click')
    await wrapper.get('[data-testid="port-protocol-segmented"] [data-value="udp"]').trigger('click')
    expect(wrapper.text()).toContain('UDP 不支持 TLS 按域名分流')

    await wrapper.get('[data-testid="wizard-port-mode-proxy"]').trigger('click')
    await wrapper.get('[data-testid="port-protocol-segmented"] [data-value="tcp"]').trigger('click')
    await wrapper.get('[data-testid="proxy-auth-switch"] button').trigger('click')
    await wrapper.get('[data-testid="proxy-auth-username"] input').setValue('ops-proxy')

    // Cancel triggers leave dialog while dirty
    await wrapper.get('[data-testid="wizard-cancel-btn"]').trigger('click')
    await flushPromises()
    expect(document.body.querySelector('[data-test="composer-leave-dialog"]')).not.toBeNull()
    document.body.querySelector('[data-test="confirm-dialog-cancel"]').click()
    await flushPromises()

    await publish(wrapper)
    expect(mockCreateMutateAsync).toHaveBeenCalledTimes(1)
    expect(mockCreateMutateAsync.mock.calls[0][0].input.entry.listen_mode).toBe('proxy')
    expect(router.currentRoute.value.name).toBe('services')
  })

  it('auto-prepends http:// on bare host:port blur, splits pasted port host:port, and offers node wildcard domain quick-fill', async () => {
    agentRows = [
      { id: 'local', name: 'Local Node', status: 'online', config_blocked: '', host: '*.dmit.example.com,cpa.example.com' },
      { id: 'edge-1', name: 'Edge HK', status: 'online', config_blocked: '', host: 'hk.example.com' }
    ]

    const { wrapper } = await mountPage()
    await wrapper.get('[data-testid="wizard-template-webEmby"]').trigger('click')
    const domainPills = wrapper.findAll('[data-testid="frontend-domain-suggestion"]')
    expect(domainPills.length).toBeGreaterThanOrEqual(1)
    expect(domainPills[0].text()).toBe('*.dmit.example.com')
    await domainPills[0].trigger('click')
    const hostInput = wrapper.get('[data-testid="frontend-host-input"] input')
    expect(hostInput.element.value).toBe('emby.dmit.example.com')

    await hostInput.setValue('  https://media.example.com/?tab=1#top  ')
    await hostInput.trigger('blur')
    expect(hostInput.element.value).toBe('media.example.com/?tab=1#top')
    expect(hostInput.attributes('aria-invalid')).toBe('true')
    expect(wrapper.text()).toContain('查询参数')

    const webBackendInput = wrapper.get('[data-testid="web-backend-url-0"] input')
    await webBackendInput.setValue('192.168.1.20:8096')
    await webBackendInput.trigger('blur')
    expect(webBackendInput.element.value).toBe('http://192.168.1.20:8096')

    await wrapper.get('[data-testid="wizard-kind-port"]').trigger('click')
    const portHostInput = wrapper.get('[data-testid="port-backend-host-0"] input')
    const portNumInput = wrapper.get('[data-testid="port-backend-port-0"] input')
    await portHostInput.trigger('paste', {
      clipboardData: { getData: () => '192.168.1.20:25565' }
    })
    expect(portHostInput.element.value).toBe('192.168.1.20')
    expect(portNumInput.element.value).toBe('25565')
  })

  it('supports Ctrl+S and Cmd+S one-step submission in create mode and focuses invalid fields on error', async () => {
    mockCreateMutateAsync.mockResolvedValueOnce({
      service: { id: 60, kind: 'web', entry: { frontend_url: 'https://app.example.com' } }
    })
    const { wrapper } = await mountPage()
    const host = wrapper.get('[data-testid="frontend-host-input"] input')

    const missingEvt = new KeyboardEvent('keydown', { key: 's', ctrlKey: true, bubbles: true, cancelable: true })
    host.element.dispatchEvent(missingEvt)
    await flushPromises()
    expect(missingEvt.defaultPrevented).toBe(true)
    expect(document.activeElement).toBe(host.element)
    expect(mockCreateMutateAsync).not.toHaveBeenCalled()

    await host.setValue('app.example.com')
    const backend = wrapper.get('[data-testid="web-backend-url-0"] input')
    await backend.setValue('ftp://invalid-scheme')
    const invalidEvt = new KeyboardEvent('keydown', { key: 's', metaKey: true, bubbles: true, cancelable: true })
    host.element.dispatchEvent(invalidEvt)
    await flushPromises()
    expect(invalidEvt.defaultPrevented).toBe(true)
    expect(document.activeElement).toBe(backend.element)
    expect(mockCreateMutateAsync).not.toHaveBeenCalled()

    await backend.setValue('http://192.168.1.20:8096')
    const validEvt = new KeyboardEvent('keydown', { key: 's', ctrlKey: true, bubbles: true, cancelable: true })
    host.element.dispatchEvent(validEvt)
    await flushPromises()
    expect(validEvt.defaultPrevented).toBe(true)
    expect(mockCreateMutateAsync).toHaveBeenCalledTimes(1)
  })

  it('shows both parsed addresses and preserves an HTTP URL through a keyboard preset and submit', async () => {
    const { wrapper } = await mountPage()
    const frontend = wrapper.get('[data-testid="frontend-host-input"] input')
    const backend = wrapper.get('[data-testid="web-backend-url-0"] input')
    await frontend.setValue('http://[2001:db8::1]:8443/files')
    await backend.setValue('[fd00::1]:5000/media')
    const preset = wrapper.get('[data-testid="wizard-template-webNas"]')
    preset.element.focus()
    await preset.trigger('click')
    await nextTick()
    expect(document.activeElement).toBe(wrapper.get('[data-testid="workbench-preset-banner"]').element)
    expect(frontend.element.value).toBe('[2001:db8::1]:8443/files')
    expect(wrapper.get('[data-testid="frontend-parsed-address"]').text()).toMatch(/HTTP.*2001:db8::1.*8443.*files/)
    expect(wrapper.get('[data-testid="web-backend-parsed-0"]').text()).toMatch(/HTTP.*fd00::1.*5000.*media/)
    mockCreateMutateAsync.mockResolvedValueOnce({ service: { id: 88, status: 'pending' } })
    backend.element.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', ctrlKey: true, bubbles: true }))
    await flushPromises()
    expect(mockCreateMutateAsync.mock.calls[0][0].input).toMatchObject({
      entry: { frontend_url: 'http://[2001:db8::1]:8443/files' },
      backends: [{ url: 'http://[fd00::1]:5000/media' }]
    })
  })

  it.each(['webEmby', 'webNas', 'webSite'])('explains options disabled by %s and retains manual changes on reset', async template => {
    const { wrapper } = await mountPage()
    const advanced = wrapper.get('[data-testid="workbench-advanced-toggle"]')
    const toggle = name => wrapper.get(`[data-testid="${name}-switch"] button[role="switch"]`)
    await advanced.trigger('click')
    for (const section of ['backend-connection', 'media']) {
      await wrapper.get(`[data-test="workbench-section-${section}"] .workbench-section__trigger`).trigger('click')
    }
    await toggle('pass-proxy-headers').trigger('click')
    await toggle('rillight').trigger('click')
    await advanced.trigger('click')
    await wrapper.get(`[data-testid="wizard-template-${template}"]`).trigger('click')
    const effects = () => wrapper.get('[data-testid="workbench-preset-pills"]').text()
    expect(effects()).toContain('关闭代理头透传')
    expect(effects().includes('关闭流式加速')).toBe(template !== 'webEmby')
    try {
      setLocale('en-US', { persist: false })
      await nextTick()
      expect(effects()).toContain('Proxy header forwarding off')
      expect(effects().includes('Streaming acceleration off')).toBe(template !== 'webEmby')
    } finally {
      setLocale('zh-CN', { persist: false })
    }
    await advanced.trigger('click')
    expect(toggle('pass-proxy-headers').attributes('aria-checked')).toBe('false')
    expect(toggle('rillight').attributes('aria-checked')).toBe(String(template === 'webEmby'))
    await toggle('rillight').trigger('click')
    expect(effects()).not.toContain('关闭流式加速')
    await wrapper.get('[data-testid="workbench-preset-reset"]').trigger('click')
    expect(toggle('pass-proxy-headers').attributes('aria-checked')).toBe('true')
    expect(toggle('rillight').attributes('aria-checked')).toBe(String(template !== 'webEmby'))
  })

  it('reports streaming being turned off when switching from Emby without claiming unchanged defaults', async () => {
    const { wrapper } = await mountPage('/services/new?template=webEmby')
    await wrapper.get('[data-testid="workbench-preset-banner"]').trigger('click')
    await wrapper.get('[data-testid="wizard-template-webNas"]').trigger('click')
    const summary = wrapper.get('[data-testid="workbench-preset-pills"]').text()
    expect(summary).toContain('关闭流式加速')
    expect(summary).not.toContain('关闭代理头透传')
    expect(summary).not.toContain('关闭内网跳转改写')
    await wrapper.get('[data-testid="workbench-preset-reset"]').trigger('click')
    await wrapper.get('[data-testid="wizard-template-webSite"]').trigger('click')
    expect(wrapper.get('[data-testid="workbench-preset-pills"]').text()).not.toContain('关闭')
  })

  it.each(['webNas', 'webSite'])('reports the redirect rewrite reverted by switching from Emby to %s', async template => {
    const { wrapper } = await mountPage()
    await wrapper.get('[data-testid="frontend-host-input"] input').setValue('https://media.example.com')
    await wrapper.get('[data-testid="web-backend-url-0"] input').setValue('http://nas.local:8096')
    const advanced = wrapper.get('[data-testid="workbench-advanced-toggle"]')
    await advanced.trigger('click')
    await wrapper.get('[data-test="workbench-section-backend-connection"] .workbench-section__trigger').trigger('click')
    const rewrite = () => wrapper.get('[data-testid="proxy-redirect-switch"] button[role="switch"]')
    await rewrite().trigger('click')
    expect(rewrite().attributes('aria-checked')).toBe('false')
    await advanced.trigger('click')
    await wrapper.get('[data-testid="wizard-template-webEmby"]').trigger('click')
    const effects = () => wrapper.get('[data-testid="workbench-preset-pills"]').text()
    expect(effects()).toContain('内网跳转改写')
    await wrapper.get('[data-testid="workbench-preset-banner"]').trigger('click')
    await wrapper.get(`[data-testid="wizard-template-${template}"]`).trigger('click')
    expect(effects()).toContain('关闭内网跳转改写')
    expect(effects()).toContain('关闭流式加速')
    try {
      setLocale('en-US', { persist: false })
      await nextTick()
      expect(effects()).toContain('Redirect rewrite off')
    } finally {
      setLocale('zh-CN', { persist: false })
    }
    await advanced.trigger('click')
    expect(rewrite().attributes('aria-checked')).toBe('false')
    await rewrite().trigger('click')
    expect(effects()).not.toContain('关闭内网跳转改写')
    await rewrite().trigger('click')
    mockCreateMutateAsync.mockResolvedValueOnce({ service: { id: 42, status: 'pending' } })
    await publish(wrapper)
    expect(mockCreateMutateAsync.mock.calls[0][0].input.options.proxy_redirect).toBe(false)
  })

  it('requires an explicit protocol conflict to be reconciled and reveals the HTTPS redirect error', async () => {
    const { wrapper } = await mountPage()
    const select = wrapper.getComponent('[data-testid="frontend-protocol-select"]')
    const host = wrapper.get('[data-testid="frontend-host-input"] input')
    const app = wrapper.get('[data-testid="web-backend-url-0"] input')
    select.vm.$emit('update:modelValue', 'http://')
    await nextTick()
    await host.setValue('https://media.example.com:80')
    await app.setValue('http://localhost:8096')
    await publish(wrapper)
    expect(mockCreateMutateAsync).not.toHaveBeenCalled()
    expect(host.element.value).toBe('https://media.example.com:80')
    expect(host.attributes('aria-invalid')).toBe('true')
    expect(document.activeElement).toBe(host.element)
    select.vm.$emit('update:modelValue', 'https://')
    await nextTick()
    await publish(wrapper)
    expect(host.element.value).toBe('media.example.com:80')
    expect(app.element.value).toBe('http://localhost:8096')
    expect(mockCreateMutateAsync).not.toHaveBeenCalled()
    const toggle = wrapper.get('[data-testid="redirect-http-switch"] button')
    expect(document.activeElement).toBe(toggle.element)
    await toggle.trigger('click')
    mockCreateMutateAsync.mockResolvedValueOnce({ service: { id: 90, status: 'pending' } })
    await publish(wrapper)
    expect(mockCreateMutateAsync.mock.calls[0][0].input.entry).toEqual({ frontend_url: 'https://media.example.com:80' })
  })

  it('freezes a write with no confirmed ID and replays exactly one request on explicit retry', async () => {
    let complete
    mockCreateMutateAsync
      .mockReturnValueOnce(new Promise(resolve => { complete = resolve }))
      .mockResolvedValueOnce({ service: { id: 57, status: 'pending' } })
    const { wrapper, router } = await mountPage()
    await wrapper.get('[data-testid="frontend-host-input"] input').setValue('media.example.com')
    await wrapper.get('[data-testid="web-backend-url-0"] input').setValue('http://nas:8096')
    const button = submitButton(wrapper)
    button.element.click()
    button.element.click()
    await flushPromises()
    expect(mockCreateMutateAsync).toHaveBeenCalledTimes(1)
    complete({ service: {} })
    await flushPromises()
    expect(router.currentRoute.value.name).toBe('service-create')
    expect(wrapper.get('[data-testid="workbench-submit-error"] a').attributes('target')).toBe('_blank')
    expect(wrapper.get('[data-testid="frontend-host-input"] input').element.closest('[inert]')).toBeTruthy()
    expect(messageStore.state.messages).toHaveLength(0)
    await publish(wrapper)
    expect(mockCreateMutateAsync).toHaveBeenCalledTimes(2)
    expect(mockCreateMutateAsync.mock.calls[1][0]).toEqual(mockCreateMutateAsync.mock.calls[0][0])
    expect(router.currentRoute.value.name).toBe('services')
  })
})

describe('ServiceCreatePage en-US zero-leak', () => {
  useEnglishLocale()

  it('renders streamlined publisher, expanded advanced sections and port modes without leaked Chinese', async () => {
    mockCreateMutateAsync.mockResolvedValue({
      service: { id: 7, kind: 'web', status: 'active', entry_agent_id: 'local', entry: { frontend_url: 'https://media.example.com' }, nodes: [] }
    })

    const { wrapper } = await mountPage()
    expect(collectLeakedChinese(wrapper.element)).toEqual([])

    await wrapper.get('[data-testid="wizard-template-webEmby"]').trigger('click')
    await wrapper.get('[data-testid="frontend-host-input"] input').setValue('media.example.com')
    await wrapper.get('[data-testid="web-backend-url-0"] input').setValue('http://192.168.1.20:8096')
    await wrapper.get('[data-testid="routing-path-mode"] [data-value="custom"]').trigger('click')
    await publish(wrapper)
    expect(mockCreateMutateAsync).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('Choose a listener for each hop')
    await pickNode(wrapper, 'relay-layer-picker-0', '1')
    document.body.dispatchEvent(new MouseEvent('mousedown', { bubbles: true }))
    await wrapper.get('[data-testid="workbench-preflight-toggle"]').trigger('click')
    await wrapper.get('[data-testid="workbench-advanced-toggle"]').trigger('click')
    for (const trigger of wrapper.findAll('.workbench-section__trigger')) {
      await trigger.trigger('click')
    }
    expect(collectLeakedChinese(wrapper.element)).toEqual([])

    await publish(wrapper)
    expect(mockCreateMutateAsync).toHaveBeenCalledTimes(1)
    wrapper.unmount()
    mounted.pop()

    const portPage = await mountPage('/services/new?kind=port')
    expect(collectLeakedChinese(portPage.wrapper.element)).toEqual([])
    await portPage.wrapper.get('[data-testid="workbench-advanced-toggle"]').trigger('click')
    for (const mode of ['range', 'tlsSni', 'proxy']) {
      await portPage.wrapper.get(`[data-testid="wizard-port-mode-${mode}"]`).trigger('click')
      expect(collectLeakedChinese(portPage.wrapper.element)).toEqual([])
    }
  })
})
