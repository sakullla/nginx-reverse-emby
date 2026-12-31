import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import { nextTick, ref } from 'vue'
import ServiceSettingsEditor from './ServiceSettingsEditor.vue'
import { resetPickerStack } from '../../pickers/pickerStack.js'
import { resetRecentPicksCache } from '../../pickers/recentPicks.js'

const preview = vi.fn()
const preflight = vi.fn()
const latest = vi.fn()
const mockFetchHTTPBackendProviders = vi.fn()
const mockFetchPluginCapabilitiesStatus = vi.fn()
const mockFetchAgentOptions = vi.fn()
const mockFetchRelayListenerOptions = vi.fn()

vi.mock('../../../context/useAuthState', () => ({
  useAuthState: () => ({ hasToken: ref(true) })
}))

vi.mock('../../../api', async (importOriginal) => {
  const actual = await importOriginal()
  return {
    ...actual,
    previewService: (...args) => preview(...args),
    preflightService: (...args) => preflight(...args),
    fetchService: (...args) => latest(...args),
    fetchHTTPBackendProviders: (...args) => mockFetchHTTPBackendProviders(...args),
    fetchAgentOptions: (...args) => mockFetchAgentOptions(...args),
    fetchRelayListenerOptions: (...args) => mockFetchRelayListenerOptions(...args)
  }
})

vi.mock('../../../api/plugins', async (importOriginal) => {
  const actual = await importOriginal()
  return {
    ...actual,
    fetchPluginCapabilitiesStatus: (...args) => mockFetchPluginCapabilitiesStatus(...args)
  }
})

const BASE_WEB_SERVICE = {
  id: 10,
  kind: 'web',
  name: 'Emby',
  entry_agent_id: 'local',
  enabled: true,
  tags: [],
  entry: { frontend_url: 'https://media.example.com' },
  backends: [{ url: 'http://127.0.0.1:8096' }],
  load_balancing: { strategy: 'adaptive' },
  routing: { path_mode: 'auto' },
  options: {
    proxy_redirect: true,
    pass_proxy_headers: false,
    legacy_unmapped: { custom_legacy: true }
  }
}

const LISTENER_OPTIONS = [
  { id: 1, name: 'hk-1', agent_id: 'edge-1', agent_name: 'Edge HK', host: 'hk.example.com', port: 40001, enabled: true, status: 'active', tags: [] },
  { id: 2, name: 'jp-2', agent_id: 'edge-2', agent_name: 'Edge JP', host: 'jp.example.com', port: 40002, enabled: true, status: 'active', tags: [] },
  { id: 3, name: 'sg-3', agent_id: 'edge-3', agent_name: 'Edge SG', host: 'sg.example.com', port: 40003, enabled: true, status: 'active', tags: [] }
]

const AGENTS = [
  { id: 'local', name: 'Local Node', status: 'online', config_blocked: '' },
  { id: 'edge-1', name: 'Edge HK', status: 'online', config_blocked: '' }
]

const AGENT_OPTIONS = [
  { id: 'local', name: 'Local Node', status: 'online', online: true, host: 'local', tags: [] },
  { id: 'edge-1', name: 'Edge HK', status: 'online', online: true, host: 'hk.example.com', tags: [] }
]

const queryClients = []

function mountEditor(props, options = {}) {
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false, staleTime: 30_000 } } })
  queryClients.push(queryClient)
  return mount(ServiceSettingsEditor, {
    attachTo: options.attachTo === undefined ? document.body : options.attachTo,
    props,
    global: { plugins: [[VueQueryPlugin, { queryClient }]] }
  })
}

function group(wrapper, id) {
  return wrapper.get(`[data-test="workbench-section-${id}"]`)
}

async function openGroup(wrapper, id) {
  const trigger = group(wrapper, id).get('.workbench-section__trigger')
  if (trigger.attributes('aria-expanded') !== 'true') await trigger.trigger('click')
  await flushPromises()
}

function pickerPanel(wrapper, testId) {
  const panelId = wrapper.get(`[data-testid="${testId}"] .resource-picker__trigger`).attributes('aria-controls')
  expect(panelId, `${testId} is open`).toBeTruthy()
  return document.getElementById(panelId)
}

async function pickOption(wrapper, testId, key) {
  await wrapper.get(`[data-testid="${testId}"] .resource-picker__trigger`).trigger('click')
  await flushPromises()
  await nextTick()
  const option = pickerPanel(wrapper, testId).querySelector(`[role="option"][data-key="${key}"]:not([data-pinned])`)
  expect(option, `${testId} option ${key}`).toBeTruthy()
  option.click()
  await flushPromises()
  // Multi-select pickers stay open; close like an outside click would.
  document.body.dispatchEvent(new MouseEvent('mousedown', { bubbles: true }))
  await flushPromises()
}

async function confirmModal() {
  const button = document.body.querySelector('[data-testid="confirm-save-btn"]')
  expect(button, 'confirm modal').toBeTruthy()
  button.click()
  await flushPromises()
}

beforeEach(() => {
  document.body.innerHTML = ''
  preflight.mockReset().mockResolvedValue({})
  resetPickerStack()
  resetRecentPicksCache()
  localStorage.clear()
  mockFetchHTTPBackendProviders.mockReset()
  mockFetchPluginCapabilitiesStatus.mockReset()
  mockFetchAgentOptions.mockReset()
  mockFetchRelayListenerOptions.mockReset()
  mockFetchAgentOptions.mockImplementation(async (params = {}) => {
    let rows = AGENT_OPTIONS
    if (params.ids) rows = rows.filter((item) => params.ids.includes(item.id))
    if (params.status === 'upgrade') rows = []
    return { items: rows, total: rows.length, page: 1, page_size: params.pageSize || 50 }
  })
  mockFetchRelayListenerOptions.mockImplementation(async (params = {}) => {
    const rows = params.ids ? LISTENER_OPTIONS.filter((item) => params.ids.map(Number).includes(item.id)) : LISTENER_OPTIONS
    return { items: rows, total: rows.length, page: 1, page_size: params.pageSize || 50 }
  })
  mockFetchHTTPBackendProviders.mockResolvedValue([
    {
      kind: 'plugin_provider',
      instance_id: 'accelerator-sources',
      plugin_id: 'accelerator-sources',
      provider_id: 'default',
      display_name: 'Accelerator Sources (Default)',
      agent_id: 'local',
      state: 'active'
    },
    {
      kind: 'published_port',
      instance_id: 'local-port-offer',
      plugin_id: 'published-port-helper',
      display_name: 'Local Published Port (8096)',
      agent_id: 'local',
      port: 8096
    }
  ])
  mockFetchPluginCapabilitiesStatus.mockResolvedValue({
    marketplace_available: true,
    capabilities: [
      {
        plugin_id: 'waf',
        display_name: 'Official WAF',
        state: 'enabled',
        enabled: true,
        active_version: '1.2.0',
        policies: [{ policy_id: 'policy:official.waf:default', label: 'Default WAF', kind: 'waf' }]
      },
      {
        plugin_id: 'rate-limit',
        display_name: 'Rate Limit',
        state: 'not_installed',
        enabled: false,
        marketplace_installable: true,
        marketplace_route: '/plugins/marketplace'
      }
    ]
  })
})

afterEach(() => {
  while (queryClients.length) queryClients.pop().clear()
})

describe('ServiceSettingsEditor — required block on top, intent-grouped advanced options', () => {
  it('saves renames and domain changes in one step, and opens cutover modal only when the entry node moves', async () => {
    const wrapper = mountEditor({ mode: 'edit', service: BASE_WEB_SERVICE, agents: AGENTS })

    // 1. Rename only: direct 1-step meta-only PATCH (no modal).
    await wrapper.get('[data-testid="editor-service-name-input"] input').setValue('Emby Renamed')
    await wrapper.get('[data-testid="editor-save-btn"]').trigger('click')
    await flushPromises()
    expect(document.body.querySelector('[data-test="service-confirm-save-modal"]')).toBeNull()
    expect(wrapper.emitted('save')?.[0]?.[0]).toMatchObject({ isMetaOnly: true, patch: { name: 'Emby Renamed', tags: [] } })

    // 2. Public domain change on the same node: direct 1-step save (no modal).
    await wrapper.get('[data-testid="frontend-host-input"] input').setValue('emby2.example.com')
    await wrapper.get('[data-testid="editor-save-btn"]').trigger('click')
    await flushPromises()
    expect(document.body.querySelector('[data-test="service-confirm-save-modal"]')).toBeNull()
    expect(wrapper.emitted('save')?.[1]?.[0]?.input?.entry?.frontend_url).toBe('https://emby2.example.com')

    // 3. Entry node moves (NodePicker): opens cutover modal with replace/parallel choice.
    await pickOption(wrapper, 'editor-entry-agent-select', 'edge-1')
    await wrapper.get('[data-testid="editor-save-btn"]').trigger('click')
    await flushPromises()
    expect(document.body.querySelector('[data-testid="confirm-entry-move-notice"]')).toBeTruthy()
    expect(document.body.querySelector('[data-testid="confirm-cutover-picker"]')).toBeTruthy()
    document.body.querySelector('[data-testid="cutover-parallel-radio"]').click()
    await nextTick()
    await confirmModal()

    const moved = wrapper.emitted('save')?.[2]?.[0]
    expect(moved.isMetaOnly).toBe(false)
    expect(moved.input.entry_agent_id).toBe('edge-1')
    expect(moved.input.cutover_mode).toBe('parallel')
    wrapper.unmount()
  })

  it('keeps unsaved edits, open groups and the open confirm modal when status polling refreshes the service', async () => {
    const settlingService = {
      ...BASE_WEB_SERVICE,
      status: 'pending',
      nodes: [{ agent_id: 'local', state: 'pending', applied_revision: 1, desired_revision: 2 }]
    }
    const wrapper = mountEditor({ mode: 'edit', service: settlingService, agents: AGENTS })

    await wrapper.get('[data-testid="editor-service-name-input"] input').setValue('Emby In-Progress')
    await openGroup(wrapper, 'logging-meta')
    await pickOption(wrapper, 'editor-entry-agent-select', 'edge-1')
    await wrapper.get('[data-testid="editor-save-btn"]').trigger('click')
    await flushPromises()
    expect(document.body.querySelector('[data-test="service-confirm-save-modal"]')).toBeTruthy()

    await wrapper.setProps({
      service: { ...settlingService, status: 'active', nodes: [{ agent_id: 'local', state: 'applied', applied_revision: 2, desired_revision: 2 }] }
    })
    await flushPromises()
    expect(wrapper.get('[data-testid="editor-service-name-input"] input').element.value).toBe('Emby In-Progress')
    expect(group(wrapper, 'logging-meta').get('.workbench-section__trigger').attributes('aria-expanded')).toBe('true')
    expect(document.body.querySelector('[data-test="service-confirm-save-modal"]')).toBeTruthy()

    await wrapper.setProps({ service: { ...settlingService, name: 'Emby Saved On Server' } })
    await flushPromises()
    expect(wrapper.get('[data-testid="editor-service-name-input"] input').element.value).toBe('Emby Saved On Server')
    expect(group(wrapper, 'logging-meta').get('.workbench-section__trigger').attributes('aria-expanded')).toBe('false')
    wrapper.unmount()
  })
})
