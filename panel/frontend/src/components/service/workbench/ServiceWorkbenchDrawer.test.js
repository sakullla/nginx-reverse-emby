import { createMemoryHistory, createRouter } from 'vue-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import { nextTick, ref } from 'vue'
import ServiceWorkbenchDrawer from './ServiceWorkbenchDrawer.vue'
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
const mockPreviewMutateAsync = vi.fn()
const mockCreateMutateAsync = vi.fn()
const mockUpdateMutateAsync = vi.fn()
const mockPatchMutateAsync = vi.fn()
const mockLiveService = ref(null)

vi.mock('../../../context/useAuthState', () => ({
  useAuthState: () => ({ hasToken: ref(true) })
}))

vi.mock('../../../api', async (importOriginal) => {
  const actual = await importOriginal()
  return {
    ...actual,
    fetchAgentOptions: (...args) => mockFetchAgentOptions(...args),
    fetchRelayListenerOptions: (...args) => mockFetchRelayListenerOptions(...args),
    fetchAgents: (...args) => mockFetchAgents(...args)
  }
})

vi.mock('../../../hooks/useEgressProfiles', () => ({
  useEgressProfiles: () => ({ data: ref([]) })
}))

vi.mock('../../../hooks/useServices', () => ({
  useServicePreview: () => ({ mutateAsync: mockPreviewMutateAsync }),
  useCreateService: () => ({ mutateAsync: mockCreateMutateAsync }),
  useUpdateService: () => ({ mutateAsync: mockUpdateMutateAsync }),
  usePatchService: () => ({ mutateAsync: mockPatchMutateAsync }),
  useService: () => ({ data: mockLiveService })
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
  routing: { path_mode: 'auto' },
  options: { rillight_acceleration: true }
}

const mounted = []
const queryClients = []

function mountDrawer(props) {
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  queryClients.push(queryClient)
  const router = createRouter({
    history: createMemoryHistory('/control/'),
    routes: [{ path: '/services', alias: '/', name: 'services', component: { template: '<div />' } }]
  })
  const wrapper = mount(ServiceWorkbenchDrawer, {
    attachTo: document.body,
    props,
    global: { plugins: [router, [VueQueryPlugin, { queryClient }]] }
  })
  mounted.push(wrapper)
  return wrapper
}

beforeEach(() => {
  document.body.innerHTML = ''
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
  mockPreviewMutateAsync.mockReset()
  mockCreateMutateAsync.mockReset()
  mockUpdateMutateAsync.mockReset()
  mockPatchMutateAsync.mockReset()
  mockLiveService.value = null
})

afterEach(() => {
  while (mounted.length) mounted.pop().unmount()
  while (queryClients.length) queryClients.pop().clear()
  document.body.innerHTML = ''
})

describe('ServiceWorkbenchDrawer', () => {
  it('supports clone mode: preserves backends & options, appends copy suffix, clears domain, and publishes new service', async () => {
    mockCreateMutateAsync.mockResolvedValue({
      service: { id: 99, kind: 'web', name: 'Emby Media（副本）', status: 'pending', entry: { frontend_url: 'https://emby-2.example.com' }, nodes: [] }
    })

    const wrapper = mountDrawer({
      modelValue: true,
      mode: 'clone',
      service: EXISTING_WEB_SERVICE
    })
    await flushPromises()

    expect(document.body.querySelector('[data-testid="workbench-clone-notice"]')).toBeTruthy()
    const hostInput = document.body.querySelector('[data-testid="frontend-host-input"] input')
    const backendInput = document.body.querySelector('[data-testid="web-backend-url-0"] input')
    const nameInput = document.body.querySelector('[data-testid="wizard-service-name-input"] input')

    expect(hostInput.value).toBe('')
    expect(backendInput.value).toBe('http://127.0.0.1:8096')
    expect(nameInput.value).toBe('Emby Media（副本）')

    hostInput.value = 'emby-2.example.com'
    hostInput.dispatchEvent(new Event('input'))
    await flushPromises()

    document.body.querySelector('[data-testid="wizard-submit-btn"]').click()
    await flushPromises()
    // Publishing shows a one-screen summary first.
    expect(mockCreateMutateAsync).not.toHaveBeenCalled()
    const summary = document.body.querySelector('[data-testid="confirm-create-summary"]')
    expect(summary.textContent).toContain('https://emby-2.example.com')
    expect(summary.textContent).toContain('http://127.0.0.1:8096')
    document.body.querySelector('[data-testid="confirm-save-btn"]').click()
    await flushPromises()

    expect(mockCreateMutateAsync).toHaveBeenCalledTimes(1)
    expect(mockCreateMutateAsync.mock.calls[0][0].input.entry.frontend_url).toBe('https://emby-2.example.com')
    expect(mockCreateMutateAsync.mock.calls[0][0].input.options.rillight_acceleration).toBe(true)
    expect(wrapper.emitted('created')?.[0]?.[0]?.service?.id).toBe(99)
    expect(document.body.querySelector('[data-testid="wizard-done-btn"]')).toBeTruthy()
    // Nodes come from /agents/options, never from the full /agents list.
    expect(mockFetchAgentOptions).toHaveBeenCalled()
    expect(mockFetchAgents).not.toHaveBeenCalled()
  })

  it.each([
    ['off', { redirect_http_to_https: false }],
    ['308', { redirect_http_to_https: true, redirect_http_status: 308 }]
  ])('shows a copied HTTPS redirect (%s) on the closed group and in the publish summary', async (_label, entry) => {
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
    expect(document.body.querySelector('[data-testid="confirm-create-summary"]').textContent).toContain('协议 (1)')
  })

  it('supports edit mode: confirmed save via PATCH for rename, closes drawer cleanly, and guards unsaved edits on close', async () => {
    mockPatchMutateAsync.mockResolvedValue({
      service: { ...EXISTING_WEB_SERVICE, name: 'Emby Renamed' }
    })

    const wrapper = mountDrawer({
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
    // Stay
    document.body.querySelector('[data-test="confirm-dialog-cancel"]').click()
    await flushPromises()
    expect(wrapper.emitted('update:modelValue')).toBeUndefined()

    // Save shows the concise change list, then PATCHes.
    document.body.querySelector('[data-testid="editor-save-btn"]').click()
    await flushPromises()
    expect(document.body.querySelector('[data-testid="confirm-meta-only-note"]')).toBeTruthy()
    document.body.querySelector('[data-testid="confirm-save-btn"]').click()
    await flushPromises()

    expect(mockPatchMutateAsync).toHaveBeenCalledWith(expect.objectContaining({
      id: 10,
      patch: { name: 'Emby Renamed', tags: ['media'] }
    }))
    expect(mockUpdateMutateAsync).not.toHaveBeenCalled()
    expect(wrapper.emitted('saved')?.[0]?.[0]?.isMetaOnly).toBe(true)
    expect(wrapper.emitted('update:modelValue')?.[0]).toEqual([false])
  })

  it('protects unsaved drawer changes on navigation and refresh, then stops guarding after reset', async () => {
    const wrapper = mountDrawer({ modelValue: true, mode: 'edit', service: EXISTING_WEB_SERVICE })
    const router = wrapper.vm.$router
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
    document.body.querySelector('[data-testid="confirm-save-btn"]').click()
    await flushPromises()
    expect(document.body.textContent).toContain('Backend URL rejected by control plane')

    // Editing the field again clears the stale server error immediately
    backendInput.value = 'http://10.0.0.9:8096'
    backendInput.dispatchEvent(new Event('input'))
    await flushPromises()
    expect(document.body.textContent).not.toContain('Backend URL rejected by control plane')
  })

  it('keeps incomplete examples out of the payload and treats a timed out publication as unknown', async () => {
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
      document.body.querySelector('[data-testid="confirm-save-btn"]').click()
      await flushPromises()
      const link = document.body.querySelector('[data-testid="workbench-submit-error"] a')
      expect(link.getAttribute('target')).toBe('_blank')
      expect(link.getAttribute('href')).toBe('/control/services')
    }
    expect(mockCreateMutateAsync.mock.calls[0][0].idempotencyKey).toBe(mockCreateMutateAsync.mock.calls[1][0].idempotencyKey)
  })

  it('offers collapse-all when multiple advanced groups are expanded', async () => {
    mountDrawer({
      modelValue: true,
      mode: 'create',
      initialKind: 'web'
    })
    await flushPromises()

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

  it('shows a preset in use and both nodes of a cross-node copy without opening the advanced settings', async () => {
    const created = mountDrawer({ modelValue: true, mode: 'create', initialTemplate: 'webEmby' })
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
    expect(core().querySelector('[data-testid="wizard-service-agent-select"]').textContent).toContain('Edge HK')
    expect(document.body.querySelector('[data-testid="workbench-cross-node-switch"]')).toBeNull()
  })

  it('keeps entry before backend across create, clone, and edit drawer modes', async () => {
    for (const props of [
      { modelValue: true, mode: 'create', initialKind: 'web' },
      { modelValue: true, mode: 'clone', service: EXISTING_WEB_SERVICE },
      { modelValue: true, mode: 'edit', service: EXISTING_WEB_SERVICE }
    ]) {
      const wrapper = mountDrawer(props)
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
    const createWrapper = mountDrawer({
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

    mountDrawer({
      modelValue: true,
      mode: 'clone',
      service: EXISTING_WEB_SERVICE
    })
    await flushPromises()
    expect(collectLeakedChinese(document.body)).toEqual([])
    const hostInput = document.body.querySelector('[data-testid="frontend-host-input"] input')
    hostInput.value = 'emby-2.example.com'
    hostInput.dispatchEvent(new Event('input'))
    await flushPromises()
    document.body.querySelector('[data-testid="wizard-submit-btn"]').click()
    await flushPromises()
    expect(document.body.querySelector('[data-testid="confirm-create-summary"]')).toBeTruthy()
    expect(collectLeakedChinese(document.body)).toEqual([])
  })
})
