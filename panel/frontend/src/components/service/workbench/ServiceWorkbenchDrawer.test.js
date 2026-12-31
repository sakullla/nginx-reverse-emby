import { createMemoryHistory, createRouter } from 'vue-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { AxiosError } from 'axios'
import { api } from '../../../api/client'
import { createService } from '../../../api/services'
import { flushPromises, mount } from '@vue/test-utils'
import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import { nextTick, ref } from 'vue'
import ServiceWorkbenchDrawer from './ServiceWorkbenchDrawer.vue'
import { messageStore } from '../../../stores/messages'
import { collectLeakedChinese, useEnglishLocale } from '../../../test/zeroLeak'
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

  it('keeps :443 and :80 ports unchanged on clone without showing port increment hint', async () => {
    mountDrawer({
      modelValue: true,
      mode: 'clone',
      service: {
        ...EXISTING_WEB_SERVICE,
        name: 'Emby Media',
        entry: { frontend_url: 'https://sntp.nosla.953699.xyz:443' }
      }
    })
    await flushPromises()
    await nextTick()

    const hostInput = document.body.querySelector('[data-testid="frontend-host-input"] input')
    const nameInput = document.body.querySelector('[data-testid="wizard-service-name-input"] input')
    expect(hostInput.value).toBe('sntp.nosla.953699.xyz:443')
    expect(nameInput.value).toBe('Emby Media（副本）')
    expect(document.activeElement).toBe(hostInput)
    expect(document.body.querySelector('[data-testid="clone-port-incremented-hint"]')).toBeNull()
  })

  it('preserves clone edits while the source service refreshes', async () => {
    const { wrapper } = mountDrawer({ modelValue: true, mode: 'clone', service: EXISTING_WEB_SERVICE })
    await flushPromises()
    const host = document.body.querySelector('[data-testid="frontend-host-input"] input')
    host.value = 'second.example.com'
    host.dispatchEvent(new Event('input'))
    await flushPromises()
    await wrapper.setProps({ service: { ...EXISTING_WEB_SERVICE, status: 'active', version: 12 } })
    await flushPromises()
    expect(document.body.querySelector('[data-testid="frontend-host-input"] input').value).toBe('second.example.com')
    expect(mockCreateMutateAsync).not.toHaveBeenCalled()
  })

  it('displays and copies full host:port in publish toast for wildcard port services even when :agents prop is omitted', async () => {
    mockCreateMutateAsync.mockResolvedValue({
      service: {
        id: 108,
        kind: 'port',
        name: 'TCP 27383',
        status: 'pending',
        entry_agent_id: 'edge-1',
        entry: { protocol: 'tcp', listen_host: '0.0.0.0', listen_port: 27383 },
        nodes: [{ agent_id: 'edge-1', name: 'Edge HK', roles: ['entry'], state: 'pending' }]
      }
    })

    mountDrawer({
      modelValue: true,
      mode: 'clone',
      service: {
        id: 107,
        kind: 'port',
        name: 'TCP 27382',
        entry_agent_id: 'edge-1',
        enabled: true,
        entry: { protocol: 'tcp', listen_host: '0.0.0.0', listen_port: 27382 },
        backends: [{ host: '127.0.0.1', port: 27382 }],
        routing: { path_mode: 'direct' }
      }
    })
    await flushPromises()
    await nextTick()

    const portInput = document.body.querySelector('[data-testid="port-listen-port-input"] input')
    expect(portInput.value).toBe('27383')

    document.body.querySelector('[data-testid="wizard-submit-btn"]').click()
    await flushPromises()

    expect(mockCreateMutateAsync).toHaveBeenCalledTimes(1)
    const toast = messageStore.state.messages.find((m) => m.type === 'success')
    expect(toast).toBeTruthy()
    expect(toast.text).toBe('hk.example.com:27383')
    const copyAction = toast.actions.find((a) => a.testId === 'toast-copy-service-address')
    expect(copyAction).toBeTruthy()
    await copyAction.onClick()
    expect(mockCopyText).toHaveBeenCalledWith('hk.example.com:27383')
  })

  it.each([
    ['off', { redirect_http_to_https: false }],
    ['308', { redirect_http_to_https: true, redirect_http_status: 308 }]
  ])('preserves copied HTTPS redirect (%s) on closed protocol group and submits directly', async (_label, entry) => {
    mockCreateMutateAsync.mockResolvedValue({
      service: { id: 101, kind: 'web', entry: { frontend_url: 'https://emby-2.example.com' } }
    })
    mountDrawer({
      modelValue: true,
      mode: 'clone',
      service: { ...EXISTING_WEB_SERVICE, entry: { frontend_url: 'https://emby.example.com', ...entry } }
    })
    await flushPromises()
    const group = document.body.querySelector('[data-test="workbench-section-protocol"]')
    expect(group.querySelector('.workbench-section__trigger').getAttribute('aria-expanded')).toBe('false')
    expect(group.textContent).toContain('已配置 1 项')

    const host = document.body.querySelector('[data-testid="frontend-host-input"] input')
    host.value = 'emby-2.example.com'
    host.dispatchEvent(new Event('input'))
    await flushPromises()
    document.body.querySelector('[data-testid="wizard-submit-btn"]').click()
    await flushPromises()
    expect(mockCreateMutateAsync).toHaveBeenCalledTimes(1)
    expect(mockCreateMutateAsync.mock.calls[0][0].input.entry.redirect_http_to_https).toBe(
      entry.redirect_http_to_https ? true : undefined
    )
  })

  it('supports one-step edit save via PATCH for rename, closes drawer cleanly, and guards unsaved edits on close', async () => {
    mockPatchMutateAsync.mockResolvedValue({
      service: { ...EXISTING_WEB_SERVICE, name: 'Emby Renamed' }
    })

    const { wrapper } = mountDrawer({
      modelValue: true,
      mode: 'edit',
      service: EXISTING_WEB_SERVICE
    })
    await flushPromises()

    const nameInput = document.body.querySelector('[data-testid="editor-service-name-input"] input')
    nameInput.value = 'Emby Renamed'
    nameInput.dispatchEvent(new Event('input'))
    await flushPromises()

    // Trying to close while dirty opens discard confirmation
    document.body.querySelector('.drawer__close').click()
    await flushPromises()
    expect(document.body.querySelector('[data-test="workbench-discard-dialog"]')).toBeTruthy()
    document.body.querySelector('[data-test="confirm-dialog-cancel"]').click()
    await flushPromises()
    expect(wrapper.emitted('update:modelValue')).toBeUndefined()

    // Normal edit saves directly in one step (no modal)
    document.body.querySelector('[data-testid="editor-save-btn"]').click()
    await flushPromises()

    expect(document.body.querySelector('[data-test="service-confirm-save-modal"]')).toBeNull()
    expect(mockPatchMutateAsync).toHaveBeenCalledWith(expect.objectContaining({
      id: 10,
      patch: { name: 'Emby Renamed', tags: ['media'] }
    }))
    expect(mockUpdateMutateAsync).not.toHaveBeenCalled()
    expect(wrapper.emitted('saved')?.[0]?.[0]?.isMetaOnly).toBe(true)
    expect(wrapper.emitted('update:modelValue')?.[0]).toEqual([false])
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

  it('protects unsaved drawer changes on navigation and refresh, then stops guarding after reset', async () => {
    const { router } = mountDrawer({ modelValue: true, mode: 'edit', service: EXISTING_WEB_SERVICE })
    router.addRoute({ path: '/other', name: 'other', component: { template: '<div />' } })
    await router.push('/services')
    await flushPromises()
    const name = document.body.querySelector('[data-testid="editor-service-name-input"] input')
    name.value = 'Keep it'
    name.dispatchEvent(new Event('input'))
    await flushPromises()
    const unload = () => window.dispatchEvent(new Event('beforeunload', { cancelable: true }))
    expect(unload()).toBe(false)
    const visit = router.push('/other')
    await flushPromises()
    document.body.querySelector('[data-test="confirm-dialog-cancel"]').click()
    await visit
    expect(router.currentRoute.value.name).toBe('services')
    expect(name.value).toBe('Keep it')
    document.body.querySelector('[data-testid="editor-reset-btn"]').click()
    await flushPromises()
    expect(unload()).toBe(true)
    await router.push('/other')
    expect(router.currentRoute.value.name).toBe('other')
  })

  it('clears stale server field errors when the user edits fields in edit mode', async () => {
    const conflictErr = new Error('Backend URL rejected by control plane')
    conflictErr.fieldErrors = { backends: 'Backend URL rejected by control plane' }
    mockUpdateMutateAsync.mockRejectedValueOnce(conflictErr)

    mountDrawer({
      modelValue: true,
      mode: 'edit',
      service: EXISTING_WEB_SERVICE
    })
    await flushPromises()

    const backendInput = document.body.querySelector('[data-testid="web-backend-url-0"] input')
    backendInput.value = 'http://10.0.0.8:8096'
    backendInput.dispatchEvent(new Event('input'))
    await flushPromises()

    document.body.querySelector('[data-testid="editor-save-btn"]').click()
    await flushPromises()
    expect(document.body.textContent).toContain('Backend URL rejected by control plane')

    backendInput.value = 'http://10.0.0.9:8096'
    backendInput.dispatchEvent(new Event('input'))
    await flushPromises()
    expect(document.body.textContent).not.toContain('Backend URL rejected by control plane')
  })

  it('keeps an aborted clone available for verification and replays the same HTTP request', async () => {
    const { wrapper } = mountDrawer({ modelValue: true, mode: 'clone', service: EXISTING_WEB_SERVICE })
    await flushPromises()
    const requests = []
    const original = api.defaults.adapter
    api.defaults.adapter = async config => {
      requests.push({ url: config.url, body: config.data, key: config.headers.get('Idempotency-Key') })
      if (requests.length === 1) throw new AxiosError('Request aborted', 'ECONNABORTED', config)
      return { data: { service: { ...EXISTING_WEB_SERVICE, id: 43 } }, status: 200, config }
    }
    mockCreateMutateAsync.mockImplementation(({ input, idempotencyKey }) => createService(input, { idempotencyKey }))
    try {
      const submit = document.body.querySelector('[data-testid="wizard-submit-btn"]')
      submit.click()
      await flushPromises()
      expect(requests[0]).toMatchObject({ url: '/services', key: expect.any(String) })
      expect(document.body.querySelector('[data-testid="workbench-submit-error"] a')?.target).toBe('_blank')
      expect(document.body.querySelector('[data-testid="workbench-core-section"]').hasAttribute('inert')).toBe(true)
      expect(wrapper.emitted('created')).toBeUndefined()
      submit.click()
      await flushPromises()
      expect(requests).toEqual([requests[0], requests[0]])
      expect(wrapper.emitted('created')).toHaveLength(1)
    } finally {
      api.defaults.adapter = original
    }
  })

  it('keeps incomplete examples out of the payload and treats a timed out publication as unknown with stable idempotency key', async () => {
    mockCreateMutateAsync.mockRejectedValue({ code: 'ETIMEDOUT' })
    mountDrawer({ modelValue: true, mode: 'create', initialTemplate: 'webEmby' })
    await flushPromises()
    const input = (testId, value) => {
      const field = document.body.querySelector('[data-testid="' + testId + '"] input')
      field.value = value
      field.dispatchEvent(new Event('input'))
    }
    const submit = document.body.querySelector('[data-testid="wizard-submit-btn"]')
    input('frontend-host-input', 'https://media.example.com')
    await flushPromises()
    expect(submit.disabled).toBe(true)
    input('web-backend-url-0', 'http://192.168.1.20:8096')
    await flushPromises()
    for (let i = 0; i < 2; i++) {
      submit.click()
      await flushPromises()
      const link = document.body.querySelector('[data-testid="workbench-submit-error"] a')
      expect(link.getAttribute('target')).toBe('_blank')
      expect(link.getAttribute('href')).toBe('/control/services')
    }
    expect(mockCreateMutateAsync.mock.calls[0][0].idempotencyKey).toBe(mockCreateMutateAsync.mock.calls[1][0].idempotencyKey)
  })

  it('offers collapse-all when multiple advanced groups are expanded and mounts preflight only on demand', async () => {
    mountDrawer({
      modelValue: true,
      mode: 'create',
      initialKind: 'web'
    })
    await flushPromises()

    // Preflight panel is collapsed/unmounted by default
    expect(document.body.querySelector('[data-testid="service-preflight-panel"]')).toBeNull()
    expect(document.body.querySelector('[data-testid="workbench-path-summary"]')).toBeNull()
    // Removed legacy routing controls never appear
    expect(document.body.querySelector('[data-testid="workbench-cross-node-switch"]')).toBeNull()
    expect(document.body.querySelector('[data-testid="routing-relay-port"]')).toBeNull()
    expect(document.body.querySelector('[data-testid="routing-relay-host"]')).toBeNull()
    expect(document.body.querySelectorAll('[data-testid="routing-path-mode"] button')).toHaveLength(2)

    document.body.querySelector('[data-testid="workbench-advanced-toggle"]').click()
    await flushPromises()
    expect(document.body.querySelector('[data-testid="workbench-collapse-all"]')).toBeNull()
    document.body.querySelector('[data-test="workbench-section-access-security"] .workbench-section__trigger').click()
    await flushPromises()
    document.body.querySelector('[data-test="workbench-section-media"] .workbench-section__trigger').click()
    await flushPromises()

    const collapseBtn = document.body.querySelector('[data-testid="workbench-collapse-all"]')
    expect(collapseBtn).not.toBeNull()
    collapseBtn.click()
    await flushPromises()
    expect(document.body.querySelector('[data-testid="workbench-collapse-all"]')).toBeNull()
  })

  it('preselects initialEntryAgentId in create mode instead of falling back to local', async () => {
    mountDrawer({
      modelValue: true,
      mode: 'create',
      initialKind: 'web',
      initialEntryAgentId: 'edge-1'
    })
    await flushPromises()

    const trigger = document.body.querySelector('[data-testid="wizard-entry-agent-select"] .resource-picker__trigger')
    expect(trigger).not.toBeNull()
    expect(trigger.textContent).toContain('Edge HK')
  })

  it('focuses the requested target field when opened in edit mode with focusField', async () => {
    mountDrawer({
      modelValue: true,
      mode: 'edit',
      service: EXISTING_WEB_SERVICE,
      focusField: 'backends'
    })
    await flushPromises()
    await nextTick()
    await nextTick()

    const backendInput = document.body.querySelector('[data-testid="web-backend-url-0"] input')
    expect(backendInput).not.toBeNull()
    expect(document.activeElement).toBe(backendInput)
  })

  it('links the DNS and HTTPS prerequisites to the domain and shows the Docker loopback hint at the address in the create drawer', async () => {
    mountDrawer({
      modelValue: true,
      mode: 'create',
      initialKind: 'web'
    })
    await flushPromises()

    const domain = document.body.querySelector('[data-testid="frontend-host-input"] input')
    expect(document.getElementById(domain.getAttribute('aria-describedby').split(' ')[0]).textContent).toContain('HTTPS 证书会自动申请')
    expect(document.body.querySelector('[data-testid="wizard-service-name-input"] input')).not.toBeNull()
    expect(document.body.querySelector('[data-testid="backend-docker-loopback-hint"]')).toBeNull()

    const backendInput = document.body.querySelector('[data-testid="web-backend-url-0"] input')
    backendInput.value = 'http://127.0.0.1:8096'
    backendInput.dispatchEvent(new Event('input'))
    await flushPromises()
    expect(document.body.querySelector('[data-testid="backend-docker-loopback-hint"]')).not.toBeNull()
  })

  it('shows active preset reset in core and normalizes cloned cross-node services without legacy controls', async () => {
    const { wrapper: created } = mountDrawer({ modelValue: true, mode: 'create', initialTemplate: 'webEmby' })
    await flushPromises()
    const core = () => document.body.querySelector('[data-testid="workbench-core-section"]')
    expect(core().textContent).toContain('场景预设：Emby / Jellyfin')
    core().querySelector('[data-testid="workbench-preset-reset"]').click()
    await flushPromises()
    expect(core().textContent).not.toContain('场景预设')
    created.unmount()
    mounted.pop()
    document.body.innerHTML = ''

    mountDrawer({ modelValue: true, mode: 'clone', service: { ...EXISTING_WEB_SERVICE, service_agent_id: 'edge-1' } })
    await flushPromises()
    expect(core().querySelector('[data-testid="wizard-entry-agent-select"]').textContent).toContain('Local Node')
    expect(core().querySelector('[data-testid="wizard-service-agent-select"]')).toBeNull()
    expect(document.body.querySelector('[data-testid="workbench-cross-node-switch"]')).toBeNull()
  })

  it('keeps entry before backend across create, clone, and edit drawer modes', async () => {
    for (const props of [
      { modelValue: true, mode: 'create', initialKind: 'web' },
      { modelValue: true, mode: 'clone', service: EXISTING_WEB_SERVICE },
      { modelValue: true, mode: 'edit', service: EXISTING_WEB_SERVICE }
    ]) {
      const { wrapper } = mountDrawer(props)
      await flushPromises()
      const entryEl = document.body.querySelector('[data-testid="service-web-entry-field"]')
      const backendEl = document.body.querySelector('[data-testid="service-backends-field"]')
      expect(entryEl, `${props.mode} entry field`).toBeTruthy()
      expect(backendEl, `${props.mode} backend field`).toBeTruthy()
      expect(entryEl.compareDocumentPosition(backendEl) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
      wrapper.unmount()
      mounted.pop()
      document.body.innerHTML = ''
    }
  })
})

describe('ServiceWorkbenchDrawer en-US zero-leak', () => {
  useEnglishLocale()

  it('renders create and clone drawer modes without leaked Chinese', async () => {
    const { wrapper: createWrapper } = mountDrawer({
      modelValue: true,
      mode: 'create',
      initialKind: 'web',
      initialEntryAgentId: 'edge-1'
    })
    await flushPromises()
    expect(document.body.querySelector('[data-testid="frontend-domain-suggestions"]')).toBeTruthy()
    expect(collectLeakedChinese(document.body)).toEqual([])
    createWrapper.unmount()
    mounted.pop()
    document.body.innerHTML = ''

    mockCreateMutateAsync.mockResolvedValue({
      service: { id: 88, kind: 'web', entry: { frontend_url: 'http://192.168.0.109:27383' } }
    })
    mountDrawer({
      modelValue: true,
      mode: 'clone',
      service: { ...EXISTING_WEB_SERVICE, entry: { frontend_url: 'http://192.168.0.109:27382' } }
    })
    await flushPromises()
    expect(collectLeakedChinese(document.body)).toEqual([])
    document.body.querySelector('[data-testid="wizard-submit-btn"]').click()
    await flushPromises()
    expect(mockCreateMutateAsync).toHaveBeenCalledTimes(1)
    expect(collectLeakedChinese(document.body)).toEqual([])
  })
})
