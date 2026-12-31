import { createMemoryHistory, createRouter } from 'vue-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import { nextTick, ref } from 'vue'
import ServiceWorkbenchDrawer from './ServiceWorkbenchDrawer.vue'
import { messageStore } from '../../../stores/messages'
import { resetPickerStack } from '../../pickers/pickerStack.js'
import { resetRecentPicksCache } from '../../pickers/recentPicks.js'

const AGENT_OPTIONS = [
  { id: 'local', name: 'Local Node', status: 'online', online: true, host: 'local', tags: [] },
  { id: 'edge-1', name: 'Edge HK', status: 'online', online: true, host: 'hk.example.com', tags: [] }
]
const mockFetchAgentOptions = vi.fn()
const mockFetchRelayListenerOptions = vi.fn()
const mockFetchAgents = vi.fn()
const mockFetchService = vi.fn()
const mockPreviewService = vi.fn()
const mockCreateMutateAsync = vi.fn()
const mockUpdateMutateAsync = vi.fn()
const mockPatchMutateAsync = vi.fn()
const mockCopyText = vi.fn()

vi.mock('../../../context/useAuthState', () => ({
  useAuthState: () => ({ hasToken: ref(true) })
}))

vi.mock('../../../utils/clipboard', async (importOriginal) => {
  const actual = await importOriginal()
  return {
    ...actual,
    copyText: (...args) => mockCopyText(...args)
  }
})

vi.mock('../../../api', async (importOriginal) => {
  const actual = await importOriginal()
  return {
    ...actual,
    fetchAgentOptions: (...args) => mockFetchAgentOptions(...args),
    fetchRelayListenerOptions: (...args) => mockFetchRelayListenerOptions(...args),
    fetchAgents: (...args) => mockFetchAgents(...args),
    fetchService: (...args) => mockFetchService(...args),
    previewService: (...args) => mockPreviewService(...args)
  }
})

vi.mock('../../../hooks/useEgressProfiles', () => ({
  useEgressProfiles: () => ({ data: ref([]) })
}))

vi.mock('../../../hooks/useServices', () => ({
  useCreateService: () => ({ mutateAsync: mockCreateMutateAsync }),
  useUpdateService: () => ({ mutateAsync: mockUpdateMutateAsync }),
  usePatchService: () => ({ mutateAsync: mockPatchMutateAsync })
}))

vi.mock('../../../api/plugins', async (importOriginal) => {
  const actual = await importOriginal()
  return {
    ...actual,
    fetchPluginCapabilitiesStatus: vi.fn().mockResolvedValue({ marketplace_available: true, capabilities: [] })
  }
})

const EXISTING_WEB_SERVICE = {
  id: 10,
  kind: 'web',
  name: 'Emby Media',
  entry_agent_id: 'local',
  enabled: true,
  tags: ['media'],
  entry: { frontend_url: 'https://emby.example.com', redirect_http_to_https: true },
  backends: [{ url: 'http://127.0.0.1:8096' }],
  load_balancing: { strategy: 'adaptive' },
  routing: { path_mode: 'direct' },
  options: { rillight_acceleration: true }
}

const mounted = []
const queryClients = []

function mountDrawer(props) {
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  queryClients.push(queryClient)
  const router = createRouter({
    history: createMemoryHistory('/control/'),
    routes: [
      { path: '/services', alias: '/', name: 'services', component: { template: '<div />' } },
      { path: '/services/:id', name: 'service-detail', component: { template: '<div />' } }
    ]
  })
  const wrapper = mount(ServiceWorkbenchDrawer, {
    attachTo: document.body,
    props,
    global: { plugins: [router, [VueQueryPlugin, { queryClient }]] }
  })
  mounted.push(wrapper)
  return { wrapper, router }
}

beforeEach(() => {
  document.body.innerHTML = ''
  messageStore.clearAll()
  resetPickerStack()
  resetRecentPicksCache()
  localStorage.clear()
  mockFetchAgents.mockReset()
  mockFetchAgentOptions.mockReset()
  mockFetchAgentOptions.mockImplementation(async (params = {}) => {
    let rows = AGENT_OPTIONS
    if (params.ids) rows = rows.filter((item) => params.ids.includes(item.id))
    if (params.status === 'upgrade') rows = []
    return { items: rows, total: rows.length, page: 1, page_size: params.pageSize || 50 }
  })
  mockFetchRelayListenerOptions.mockReset()
  mockFetchRelayListenerOptions.mockResolvedValue({ items: [], total: 0, page: 1, page_size: 50 })
  mockFetchService.mockReset()
  mockPreviewService.mockReset()
  mockCreateMutateAsync.mockReset()
  mockUpdateMutateAsync.mockReset()
  mockPatchMutateAsync.mockReset()
  mockCopyText.mockReset()
  mockCopyText.mockResolvedValue({ ok: true })
})

afterEach(() => {
  while (mounted.length) mounted.pop().unmount()
  while (queryClients.length) queryClients.pop().clear()
  messageStore.clearAll()
  document.body.innerHTML = ''
})

describe('ServiceWorkbenchDrawer', () => {
  it('supports one-step clone publish: preserves access address, increments non-80/443 port, closes drawer, and emits actionable toast', async () => {
    mockCreateMutateAsync.mockResolvedValue({
      service: {
        id: 99,
        kind: 'web',
        name: 'http://192.168.0.109:27383',
        status: 'pending',
        entry: { frontend_url: 'http://192.168.0.109:27383' },
        nodes: []
      }
    })

    const { wrapper, router } = mountDrawer({
      modelValue: true,
      mode: 'clone',
      service: {
        ...EXISTING_WEB_SERVICE,
        name: 'http://192.168.0.109:27382',
        entry: { frontend_url: 'http://192.168.0.109:27382' }
      }
    })
    await flushPromises()
    await nextTick()

    expect(document.body.querySelector('[data-testid="workbench-clone-notice"]')).toBeTruthy()
    const hostInput = document.body.querySelector('[data-testid="frontend-host-input"] input')
    const backendInput = document.body.querySelector('[data-testid="web-backend-url-0"] input')
    const nameInput = document.body.querySelector('[data-testid="wizard-service-name-input"] input')

    expect(hostInput.value).toBe('192.168.0.109:27383')
    expect(document.activeElement).toBe(hostInput)
    expect(hostInput.selectionStart).toBe(14)
    expect(hostInput.selectionEnd).toBe(19)
    expect(document.body.querySelector('[data-testid="clone-port-incremented-hint"]')?.textContent).toContain('27382')
    expect(backendInput.value).toBe('http://127.0.0.1:8096')
    expect(nameInput.value).toBe('')

    // Primary button directly publishes in 1 step (no confirmation modal, no result page)
    const submitBtn = document.body.querySelector('[data-testid="wizard-submit-btn"]')
    expect(submitBtn.textContent).toContain('发布服务')
    submitBtn.click()
    await flushPromises()

    expect(document.body.querySelector('[data-test="service-confirm-save-modal"]')).toBeNull()
    expect(mockPreviewService).not.toHaveBeenCalled()
    expect(mockCreateMutateAsync).toHaveBeenCalledTimes(1)
    expect(mockCreateMutateAsync.mock.calls[0][0].input.entry.frontend_url).toBe('http://192.168.0.109:27383')
    expect(mockCreateMutateAsync.mock.calls[0][0].input.routing).toEqual({ path_mode: 'direct' })
    expect(mockCreateMutateAsync.mock.calls[0][0].input.options.rillight_acceleration).toBe(true)
    expect(wrapper.emitted('created')?.[0]?.[0]?.service?.id).toBe(99)
    expect(wrapper.emitted('update:modelValue')?.[0]).toEqual([false])

    // Actionable success toast survives drawer close with Copy Address & View Details
    const toast = messageStore.state.messages.find((m) => m.type === 'success')
    expect(toast).toBeTruthy()
    expect(toast.keepAcrossModalClose).toBe(true)
    expect(toast.text).toBe('http://192.168.0.109:27383')
    const copyAction = toast.actions.find((a) => a.testId === 'toast-copy-service-address')
    const viewAction = toast.actions.find((a) => a.testId === 'toast-view-service-detail')
    expect(copyAction).toBeTruthy()
    expect(viewAction).toBeTruthy()

    await copyAction.onClick()
    expect(mockCopyText).toHaveBeenCalledWith('http://192.168.0.109:27383')

    await viewAction.onClick()
    await flushPromises()
    expect(router.currentRoute.value).toMatchObject({ name: 'service-detail', params: { id: '99' } })
    expect(mockFetchAgentOptions).toHaveBeenCalled()
    expect(mockFetchAgents).not.toHaveBeenCalled()
  })

  it('opens focused rebase modal immediately when edit save hits 409 conflict', async () => {
    const versioned = { ...EXISTING_WEB_SERVICE, version: 'v1' }
    const latestServer = { ...EXISTING_WEB_SERVICE, name: 'Remote Rename', tags: ['remote'], version: 'v2' }
    mockPatchMutateAsync.mockRejectedValueOnce(Object.assign(new Error('conflict'), { status: 409, conflict: true }))
    mockFetchService.mockResolvedValueOnce(latestServer)

    mountDrawer({
      modelValue: true,
      mode: 'edit',
      service: versioned
    })
    await flushPromises()

    const nameInput = document.body.querySelector('[data-testid="editor-service-name-input"] input')
    nameInput.value = 'Local Rename'
    nameInput.dispatchEvent(new Event('input'))
    await flushPromises()

    document.body.querySelector('[data-testid="editor-save-btn"]').click()
    await flushPromises()

    expect(document.body.querySelector('[data-test="service-confirm-save-modal"]')).toBeTruthy()
    expect(document.body.querySelector('[data-testid="review-latest"]')).toBeTruthy()
    expect(document.body.textContent).toContain('Remote Rename')
    expect(document.body.textContent).toContain('Local Rename')
  })
})
