import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { nextTick, ref } from 'vue'
import { collectLeakedChinese, useEnglishLocale } from '../../test/zeroLeak'
import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import { createMemoryHistory, createRouter } from 'vue-router'
import ServiceCreatePage from './ServiceCreatePage.vue'
import { LAST_ENTRY_AGENT_KEY } from '../../components/service/composer'
import { messageStore } from '../../stores/messages'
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

async function pickFirstRelay(wrapper) {
  const trigger = wrapper.get('[data-testid="relay-layer-picker-0"] .resource-picker__trigger')
  await trigger.trigger('click')
  await flushPromises()
  await nextTick()
  const panel = document.getElementById(trigger.attributes('aria-controls'))
  const option = panel.querySelector('[role="option"][data-key="1"]:not([data-pinned])')
  expect(option).toBeTruthy()
  option.click()
  await flushPromises()
}

describe('Publishing through a relay in English', () => {
  useEnglishLocale()

  it('explains a missing hop and publishes the corrected route', async () => {
    mockCreateMutateAsync.mockResolvedValue({
      service: { id: 7, kind: 'web', status: 'active', entry_agent_id: 'local', entry: { frontend_url: 'https://media.example.com' }, nodes: [] }
    })

    const { wrapper } = await mountPage()
    await wrapper.get('[data-testid="wizard-template-webEmby"]').trigger('click')
    await wrapper.get('[data-testid="frontend-host-input"] input').setValue('media.example.com')
    await wrapper.get('[data-testid="web-backend-url-0"] input').setValue('http://192.168.1.20:8096')
    await wrapper.get('[data-testid="routing-path-mode"] [data-value="custom"]').trigger('click')
    await publish(wrapper)
    expect(mockCreateMutateAsync).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('Choose a listener for each hop')
    expect(collectLeakedChinese(wrapper.element)).toEqual([])

    await pickFirstRelay(wrapper)
    document.body.dispatchEvent(new MouseEvent('mousedown', { bubbles: true }))
    await publish(wrapper)
    expect(mockCreateMutateAsync).toHaveBeenCalledTimes(1)
    expect(mockCreateMutateAsync.mock.calls[0][0].input.routing).toMatchObject({
      path_mode: 'custom',
      relay_layers: [[1]]
    })
  })
})
