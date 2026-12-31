import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import { nextTick, ref } from 'vue'
import ServiceSettingsEditor from './ServiceSettingsEditor.vue'
import { collectLeakedChinese, useEnglishLocale } from '../../../test/zeroLeak'
import { selectOption } from '../../../test/selectHelpers'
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

const BASE_PORT_SERVICE = {
  id: 20,
  kind: 'port',
  name: 'Game TCP',
  entry_agent_id: 'local',
  enabled: true,
  tags: [],
  entry: { protocol: 'tcp', listen_host: '0.0.0.0', listen_port: 25565, listen_mode: 'tcp' },
  backends: [{ host: '127.0.0.1', port: 25565 }],
  load_balancing: { strategy: 'adaptive' },
  routing: { path_mode: 'auto' },
  options: {}
}

const LISTENER_OPTIONS = [
  { id: 1, name: 'hk-1', agent_id: 'edge-1', agent_name: 'Edge HK', host: 'hk.example.com', port: 40001, enabled: true, status: 'active', tags: [] },
  { id: 2, name: 'jp-2', agent_id: 'edge-2', agent_name: 'Edge JP', host: 'jp.example.com', port: 40002, enabled: true, status: 'active', tags: [] },
  { id: 3, name: 'sg-3', agent_id: 'edge-3', agent_name: 'Edge SG', host: 'sg.example.com', port: 40003, enabled: true, status: 'active', tags: [] }
]

const EGRESS_PROFILES = [
  { id: 5, name: 'Socks Out', type: 'socks', enabled: true }
]

const AGENTS = [
  { id: 'local', name: 'Local Node', status: 'online', config_blocked: '' },
  { id: 'edge-1', name: 'Edge HK', status: 'online', config_blocked: '' }
]

const AGENT_OPTIONS = [
  { id: 'local', name: 'Local Node', status: 'online', online: true, host: 'local', tags: [] },
  { id: 'edge-1', name: 'Edge HK', status: 'online', online: true, host: 'hk.example.com', tags: [] }
]

const WEB_GROUPS = ['access-security', 'headers-cors', 'backend-connection', 'media', 'routing-relay', 'protocol', 'logging-meta']
const PORT_GROUPS = ['access-security', 'backend-connection', 'routing-relay', 'protocol', 'logging-meta']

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

async function selectBaseOption(wrapper, testId, value) {
  await wrapper.get(`[data-testid="${testId}"] .base-select__trigger`).trigger('click')
  const option = document.body.querySelector(`.base-select__list [role="option"][data-value="${value}"]`)
  expect(option, `option ${value} in ${testId}`).toBeTruthy()
  option.click()
  await nextTick()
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
  it('opens the seven web groups independently and saves their options through the confirmation dialog', async () => {
    const wrapper = mountEditor({
      mode: 'edit',
      service: BASE_WEB_SERVICE,
      agents: AGENTS,
      egressProfiles: EGRESS_PROFILES
    })

    const triggers = wrapper.findAll('.workbench-section__trigger')
    expect(triggers.length).toBe(7)
    for (const trigger of triggers) expect(trigger.attributes('aria-expanded')).toBe('false')
    for (const id of WEB_GROUPS) expect(wrapper.find(`[data-test="workbench-section-${id}"]`).exists()).toBe(true)
    expect(triggers.map(button => button.get('.workbench-section__title').text())).toEqual(
      ['访问与安全', '请求头与跨域', '后端连接', '媒体优化', '路由与 Relay', '协议', '日志与标签']
    )
    // Legacy migrated fields count as one change in 日志与标签.
    expect(group(wrapper, 'logging-meta').get('[data-test="workbench-section-configured"]').text()).toBe('已配置 1 项')

    await openGroup(wrapper, 'access-security')
    expect(group(wrapper, 'access-security').get('.workbench-section__trigger').attributes('aria-expanded')).toBe('true')

    // 访问与安全
    expect(wrapper.find('[data-test="inline-plugin-capability-card"]').exists()).toBe(true)
    await wrapper.get('[data-test="plugin-capability-bind-waf"]').trigger('click')
    expect(wrapper.vm.draft.policy_ref_id).toBe('policy:official.waf:default')
    await wrapper.get('[data-testid="policy-manual-override-toggle"]').trigger('click')
    await wrapper.get('[data-testid="policy-ref-overlay-textarea"]').setValue('{"mode":"observe"}')
    await wrapper.get('[data-testid="policy-ref-id-input"] input').setValue('custom-rate')
    expect(wrapper.vm.draft.policy_ref_overlay_text).toBe('')
    await wrapper.get('[data-testid="policy-ref-id-input"] input').setValue('policy:official.waf:default')
    await wrapper.get('[data-testid="policy-ref-overlay-textarea"]').setValue('{"mode":"block"}')
    await wrapper.get('[data-testid="basic-auth-switch"] button').trigger('click')
    await wrapper.get('[data-testid="basic-auth-realm"] input').setValue('Ops Area')
    await wrapper.get('[data-testid="add-basic-auth-user"]').trigger('click')
    await wrapper.get('[data-testid="basic-auth-user-0"] input').setValue('admin')
    await wrapper.get('[data-testid="basic-auth-pass-0"] input').setValue('secret123')
    await wrapper.get('[data-testid="sec-preset-strict"]').trigger('click')
    await wrapper.get('[data-testid="trusted-proxy-ranges"]').setValue('10.0.0.0/8\n192.168.0.0/16')
    expect(group(wrapper, 'access-security').get('[data-test="workbench-section-configured"]').text()).toBe('已配置 4 项')

    // 请求头与跨域
    await openGroup(wrapper, 'headers-cors')
    await wrapper.get('[data-testid="add-request-header"]').trigger('click')
    await wrapper.get('[data-testid="custom-header-name-0"] input').setValue('X-Tenant')
    await wrapper.get('[data-testid="custom-header-value-0"] input').setValue('alpha')
    await wrapper.get('[data-testid="add-response-header"]').trigger('click')
    await wrapper.get('[data-testid="response-header-name-0"] input').setValue('X-Powered-By')
    await wrapper.get('[data-testid="response-header-value-0"] input').setValue('NRE')
    await wrapper.get('[data-testid="cors-enable-switch"] button').trigger('click')
    await wrapper.get('[data-testid="cors-allow-origins"]').setValue('https://app.example.com')
    await wrapper.get('[data-testid="cors-allow-credentials"] button').trigger('click')
    expect(group(wrapper, 'headers-cors').find('[data-test="workbench-section-configured"]').exists()).toBe(true)

    // Required block: more backends stay on top.
    await wrapper.get('[data-testid="add-web-backend"]').trigger('click')
    await wrapper.get('[data-testid="web-backend-url-1"] input').setValue('http://127.0.0.2:8096')

    // 后端连接: load balancing, proxy headers, redirect rewrite, User-Agent, TLS, timeouts (seconds)
    await openGroup(wrapper, 'backend-connection')
    const connection = group(wrapper, 'backend-connection')
    expect(connection.find('[data-testid="load-balancing-select"]').exists()).toBe(true)
    // The backend source is not repeated here.
    expect(connection.find('[data-testid="web-backend-mode"]').exists()).toBe(false)
    await wrapper.get('[data-testid="proxy-redirect-switch"] button').trigger('click')
    await wrapper.get('[data-testid="pass-proxy-headers-switch"] button').trigger('click')
    await wrapper.get('[data-testid="user-agent-input"] input').setValue('Emby/4.8.0')
    await wrapper.get('[data-testid="upstream-tls-insecure-switch"] button').trigger('click')
    await wrapper.get('[data-testid="upstream-tls-server-name"] input').setValue('origin.internal')
    await wrapper.get('[data-testid="timeout-dial-seconds"] input').setValue('4')
    await wrapper.get('[data-testid="timeout-tls-seconds"] input').setValue('5')
    await wrapper.get('[data-testid="timeout-response-header-seconds"] input').setValue('15')
    expect(connection.get('[data-test="workbench-section-configured"]').text()).toBe('已配置 5 项')

    // 媒体优化 and 协议
    await openGroup(wrapper, 'media')
    await wrapper.get('[data-testid="rillight-switch"] button').trigger('click')
    // This service does not redirect to HTTPS: visible before the group is opened.
    expect(group(wrapper, 'protocol').get('[data-test="workbench-section-configured"]').text()).toBe('已配置 1 项')
    await openGroup(wrapper, 'protocol')
    await wrapper.get('[data-testid="redirect-http-switch"] button').trigger('click')
    expect(group(wrapper, 'protocol').find('[data-test="workbench-section-configured"]').exists()).toBe(false)
    await wrapper.get('[data-testid="http3-mode-segmented"] [data-value="on"]').trigger('click')
    expect(group(wrapper, 'media').get('[data-test="workbench-section-configured"]').text()).toBe('已配置 1 项')
    expect(group(wrapper, 'protocol').get('[data-test="workbench-section-configured"]').text()).toBe('已配置 1 项')

    // 转发方式（核心区）：点击经 Relay 转发自动带出第 1 跳
    await wrapper.get('[data-testid="routing-path-mode"] [data-value="custom"]').trigger('click')
    await pickOption(wrapper, 'relay-layer-picker-0', '1')
    await wrapper.get('[data-testid="add-relay-layer"]').trigger('click')
    await pickOption(wrapper, 'relay-layer-picker-1', '2')
    await wrapper.get('[data-testid="relay-obfs-switch"] button').trigger('click')

    // 路由与 Relay（出口 Profile）
    await openGroup(wrapper, 'routing-relay')
    wrapper.vm.draft.egress_profile_id = '5'
    await nextTick()
    expect(group(wrapper, 'routing-relay').find('[data-test="workbench-section-configured"]').exists()).toBe(true)

    // 日志与标签
    await openGroup(wrapper, 'logging-meta')
    await wrapper.get('[data-testid="access-log-segmented"] [data-value="off"]').trigger('click')
    const tagInput = wrapper.get('[data-testid="service-tags-input"] input')
    await tagInput.setValue('media')
    await tagInput.trigger('keydown', { key: 'Enter' })
    await tagInput.setValue('prod')
    await tagInput.trigger('keydown', { key: 'Enter' })
    expect(wrapper.findAll('[data-testid="service-tags-input"] [data-testid="tag-chip"]')).toHaveLength(2)
    expect(wrapper.find('[data-testid="legacy-unmapped-callout"]').exists()).toBe(true)

    // Footer change summary in user language (no dot paths or JSON).
    await wrapper.get('[data-testid="editor-toggle-changes-btn"]').trigger('click')
    const summaryPanel = wrapper.get('[data-testid="editor-human-changes-panel"]')
    expect(summaryPanel.text()).not.toContain('options.basic_auth')
    expect(summaryPanel.text()).toContain('HTTP 访问密码')

    // Normal edit saves directly in one step (no confirmation modal).
    await wrapper.get('[data-testid="editor-save-btn"]').trigger('click')
    await flushPromises()
    expect(document.body.querySelector('[data-test="service-confirm-save-modal"]')).toBeNull()

    const saved = wrapper.emitted('save')?.[0]?.[0]
    expect(saved).toBeTruthy()
    expect(saved.input.cutover_mode).toBeUndefined()
    expect(saved.input.entry.redirect_http_to_https).toBe(true)
    expect(saved.input.entry.http3_enabled).toBe(true)
    expect(saved.input.backends).toEqual([{ url: 'http://127.0.0.1:8096' }, { url: 'http://127.0.0.2:8096' }])
    expect(saved.input.options.basic_auth).toEqual({ enabled: true, realm: 'Ops Area', users: [{ username: 'admin', password: 'secret123' }] })
    expect(saved.input.options.security_headers).toMatchObject({ hsts: true, hsts_preload: true, x_frame_options: 'DENY', referrer_policy: 'no-referrer' })
    expect(saved.input.options.cors).toMatchObject({ enabled: true, allow_origins: ['https://app.example.com'], allow_credentials: true })
    expect(saved.input.options.custom_headers).toEqual([{ name: 'X-Tenant', value: 'alpha' }])
    expect(saved.input.options.response_headers).toEqual([{ name: 'X-Powered-By', value: 'NRE', operation: 'set' }])
    expect(saved.input.options.upstream_tls).toEqual({ insecure_skip_verify: true, server_name: 'origin.internal' })
    // Edited in seconds, stored in milliseconds.
    expect(saved.input.options.timeouts).toEqual({ dial_ms: 4000, tls_handshake_ms: 5000, response_header_ms: 15000 })
    expect(saved.input.options.rillight_acceleration).toBe(true)
    expect(saved.input.options.proxy_redirect).toBe(false)
    expect(saved.input.options.pass_proxy_headers).toBe(true)
    expect(saved.input.options.user_agent).toBe('Emby/4.8.0')
    expect(saved.input.options.trusted_proxy_ranges).toEqual(['10.0.0.0/8', '192.168.0.0/16'])
    expect(saved.input.options.legacy_unmapped).toEqual({ custom_legacy: true })
    expect(saved.input.policy_ref).toEqual({ id: 'policy:official.waf:default', overlay: { mode: 'block' } })
    expect(saved.input.routing.path_mode).toBe('custom')
    expect(saved.input.routing.relay_layers).toEqual([[1], [2]])
    expect(saved.input.routing.relay_obfs).toBe(true)
    expect(saved.input.egress_profile_id).toBe(5)
    expect(saved.input.access_log_enabled).toBe(false)
    expect(saved.input.tags).toEqual(['media', 'prod'])
    wrapper.unmount()
  })

  it('labels timeouts in seconds in user language with an empty default and no internal field names', async () => {
    const wrapper = mountEditor({
      mode: 'edit',
      service: { ...BASE_WEB_SERVICE, options: { timeouts: { dial_ms: 1500 } } },
      agents: AGENTS
    })
    await openGroup(wrapper, 'backend-connection')
    const section = wrapper.get('[data-testid="upstream-timeouts-section"]')
    expect(section.text()).toContain('连接超时')
    expect(section.text()).toContain('TLS 握手超时')
    expect(section.text()).toContain('等待响应头超时')
    expect(section.text()).toContain('秒')
    expect(wrapper.text()).not.toMatch(/dial_ms|tls_handshake_ms|response_header_ms|0 表示默认/)
    // Stored 1500ms shows as 1.5s; empty values show the actual default in seconds.
    expect(wrapper.get('[data-testid="timeout-dial-seconds"] input').element.value).toBe('1.5')
    expect(wrapper.get('[data-testid="timeout-dial-seconds"] input').attributes('placeholder')).toBe('默认 30')
    expect(wrapper.get('[data-testid="timeout-tls-seconds"] input').element.value).toBe('')
    expect(wrapper.get('[data-testid="timeout-tls-seconds"] input').attributes('placeholder')).toBe('默认 10')
    expect(wrapper.get('[data-testid="timeout-response-header-seconds"] input').attributes('placeholder')).toBe('默认 30')
    await wrapper.get('[data-testid="timeout-dial-seconds"] input').setValue('')
    expect(wrapper.vm.getInput().options?.timeouts).toBeUndefined()
    wrapper.unmount()
  })

  it('shows explanations on focus only, linked to their controls, without icons', async () => {
    const wrapper = mountEditor({ mode: 'edit', service: BASE_WEB_SERVICE, agents: AGENTS })
    for (const id of WEB_GROUPS) await openGroup(wrapper, id)
    expect(wrapper.findAll('.base-field__description')).toHaveLength(0)
    expect(wrapper.findAll('.base-switch__description')).toHaveLength(0)
    expect(wrapper.find('[data-testid="info-tip-trigger"]').exists()).toBe(false)
    const hints = wrapper.findAll('[data-testid="field-hint"]')
    expect(hints.length).toBeGreaterThan(10)
    for (const hint of hints) {
      expect(hint.isVisible(), hint.text()).toBe(false)
      const id = hint.get('span[id]').attributes('id')
      expect(wrapper.find(`[aria-describedby~="${id}"]`).exists(), hint.text()).toBe(true)
    }
    const domain = wrapper.get('[data-testid="frontend-host-input"] input')
    domain.element.focus()
    await nextTick()
    expect(hints.filter((hint) => hint.isVisible())).toHaveLength(1)
    wrapper.unmount()
  })

  it.each([
    ['direct', 'local', 'Local Node'],
    ['relay', 'edge-1', 'Edge HK']
  ])('probes the resolved %s node without rewriting a legacy auto route', async (mode, id, name) => {
    const service = {
      ...BASE_WEB_SERVICE,
      service_agent_id: 'edge-1',
      path: { mode },
      backends: [{ url: 'http://origin.example.com' }]
    }
    const wrapper = mountEditor({ service, agents: AGENTS })
    await flushPromises()
    expect(preflight).not.toHaveBeenCalled()
    await wrapper.get('[data-testid="workbench-preflight-toggle"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="preflight-scope"]').text()).toContain(`从「${name}」检查后端连接`)
    expect(preflight).toHaveBeenCalledTimes(1)
    expect(preflight.mock.calls[0][0]).toMatchObject({
      entry_agent_id: 'local', service_agent_id: id, check_backend: true, routing: { path_mode: 'auto' }
    })
    expect(wrapper.vm.getInput()).toMatchObject({ service_agent_id: 'edge-1', routing: { path_mode: 'auto' } })
    expect(wrapper.vm.diff.hasChanges).toBe(false)
    wrapper.unmount()
  })

  it('checks only the backend of a saved wildcard Web entry until the user supplies a concrete host', async () => {
    const service = { ...BASE_WEB_SERVICE, entry: { frontend_url: 'http://[::]:8080' } }
    const wrapper = mountEditor({ service, agents: AGENTS })
    await flushPromises()
    const toggle = wrapper.get('[data-testid="workbench-preflight-toggle"]')
    await toggle.trigger('click')
    await flushPromises()
    const [request] = preflight.mock.calls[0]
    expect(request).toMatchObject({ check_backend: true, check_dns: false })
    expect(request.entry).not.toHaveProperty('frontend_url')
    expect(wrapper.find('[data-testid="frontend-parsed-address"]').exists()).toBe(false)
    await toggle.trigger('click')
    await wrapper.get('[data-testid="frontend-host-input"] input').setValue('media.example.com:8080')
    await toggle.trigger('click')
    await flushPromises()
    expect(preflight.mock.calls[1][0]).toMatchObject({
      check_backend: true, check_dns: true, entry: { frontend_url: 'http://media.example.com:8080' }
    })
    wrapper.unmount()
  })

  it('omits a saved IPv4-mapped wildcard from backend probes until corrected', async () => {
    const service = { ...BASE_WEB_SERVICE, backends: [{ url: 'http://[::ffff:0:0]:8096' }] }
    preflight.mockResolvedValueOnce({ dns: { status: 'matched', domain: 'media.example.com' } })
    const wrapper = mountEditor({ service, agents: AGENTS })
    await flushPromises()
    const toggle = wrapper.get('[data-testid="workbench-preflight-toggle"]')
    await toggle.trigger('click')
    await flushPromises()
    expect(preflight.mock.calls[0][0]).toMatchObject({ check_backend: false, check_dns: true, backends: [] })
    expect(wrapper.find('[data-testid="web-backend-parsed-0"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="preflight-dns-result"]').text()).toContain('正确解析')
    expect(wrapper.get('[data-testid="preflight-unchecked"]').text()).toContain('未检查')
    expect(wrapper.get('[data-testid="preflight-unchecked"]').text()).toContain('监听')
    expect(wrapper.find('[data-testid="preflight-test-0"]').exists()).toBe(false)
    await wrapper.get('[data-testid="preflight-locate-0"]').trigger('click')
    await flushPromises()
    expect(document.activeElement).toBe(wrapper.get('[data-testid="web-backend-url-0"] input').element)
    await toggle.trigger('click')
    const url = 'http://[::ffff:192.0.2.8]:8096'
    await wrapper.get('[data-testid="web-backend-url-0"] input').setValue(url)
    await toggle.trigger('click')
    await flushPromises()
    expect(preflight.mock.calls[1][0]).toMatchObject({ check_backend: true, backends: [{ url }] })
    expect(wrapper.find('[data-testid="preflight-unchecked"]').exists()).toBe(false)
    wrapper.unmount()
  })

  it('tests a working historical Web backend with DNS and directs the user to the omitted row', async () => {
    const service = { ...BASE_WEB_SERVICE, backends: [{ url: 'http://origin.local:80' }, { url: 'http://[::ffff:0:0]:8096' }] }
    preflight.mockResolvedValueOnce({
      backends: [{ index: 0, checked: true, status: 'reachable', reachable: true, http_status_code: 200 }],
      dns: { status: 'matched', domain: 'media.example.com' }
    })
    const wrapper = mountEditor({ service, agents: AGENTS })
    await flushPromises()
    await wrapper.get('[data-testid="workbench-preflight-toggle"]').trigger('click')
    await flushPromises()
    expect(preflight.mock.calls[0][0]).toMatchObject({ check_backend: true, check_dns: true, backends: [service.backends[0]] })
    expect(wrapper.get('[data-testid="preflight-backend-result"]').text()).toContain('#1 · http://origin.local')
    const skipped = wrapper.get('[data-testid="preflight-unchecked"]')
    expect(skipped.text()).toContain('#2 · http://[::ffff:0:0]:8096')
    expect(skipped.text()).toContain('未检查')
    await skipped.get('[data-testid="preflight-locate-1"]').trigger('click')
    await flushPromises()
    expect(document.activeElement).toBe(wrapper.get('[data-testid="web-backend-url-1"] input').element)
    expect(wrapper.vm.diff.hasChanges).toBe(false)
    wrapper.unmount()
  })

  it('shows each uncheckable historical port backend without probing and permits a name-only patch', async () => {
    const service = { ...BASE_PORT_SERVICE, backends: [{ host: '0.0.0.0', port: 80 }, { host: '::', port: 81 }] }
    const wrapper = mountEditor({ service, agents: AGENTS })
    await flushPromises()
    await wrapper.get('[data-testid="workbench-preflight-toggle"]').trigger('click')
    await flushPromises()
    expect(preflight).not.toHaveBeenCalled()
    expect(wrapper.get('[data-testid="preflight-coverage"]').text()).toContain('已检查 0/2')
    const skipped = wrapper.findAll('[data-testid="preflight-unchecked"]')
    expect(skipped).toHaveLength(2)
    for (const [index, item] of skipped.entries()) {
      expect(item.text()).toContain('未检查')
      expect(item.text()).toContain('监听')
      await item.get(`[data-testid="preflight-locate-${index}"]`).trigger('click')
      await flushPromises()
      expect(document.activeElement).toBe(wrapper.get(`[data-testid="port-backend-host-${index}"] input`).element)
    }
    await wrapper.get('[data-testid="editor-service-name-input"] input').setValue('Legacy TCP')
    await wrapper.get('[data-testid="editor-save-btn"]').trigger('click')
    await flushPromises()
    expect(wrapper.emitted('save')?.[0]?.[0]).toMatchObject({ isMetaOnly: true, patch: { name: 'Legacy TCP' } })
    expect(wrapper.emitted('save')[0][0].patch).not.toHaveProperty('backends')
    wrapper.unmount()
  })

  it('preserves legacy cross-node routing losslessly on unrelated edits and allows switching to direct or custom Relay', async () => {
    const legacyService = {
      ...BASE_WEB_SERVICE,
      service_agent_id: 'edge-1',
      routing: { path_mode: 'relay', relay_listen_port: 40001, relay_public_host: 'relay.example.com' }
    }
    const wrapper = mountEditor({ mode: 'edit', service: legacyService, agents: AGENTS })
    await flushPromises()
    const core = wrapper.get('[data-testid="workbench-core-section"]')
    expect(core.get('[data-testid="editor-entry-agent-select"]').text()).toContain('Local Node')
    expect(core.find('[data-testid="editor-service-agent-select"]').exists()).toBe(false)
    expect(core.find('[data-testid="workbench-cross-node-switch"]').exists()).toBe(false)
    expect(core.find('[data-testid="routing-legacy-notice"]').exists()).toBe(true)
    expect(core.get('[data-testid="routing-legacy-notice"]').text()).toContain('Edge HK')
    expect(wrapper.get('[data-testid="backend-docker-loopback-hint"]').text()).toContain('Edge HK')

    // Saving another field preserves legacy routing verbatim
    await wrapper.get('[data-testid="web-backend-url-0"] input').setValue('http://127.0.0.1:9000')
    expect(wrapper.find('[data-testid="backend-docker-loopback-hint"]').exists()).toBe(true)
    await wrapper.get('[data-testid="editor-save-btn"]').trigger('click')
    await flushPromises()
    const saved = wrapper.emitted('save')?.[0]?.[0]
    expect(saved.input.service_agent_id).toBe('edge-1')
    expect(saved.input.routing).toMatchObject({ path_mode: 'relay', relay_listen_port: 40001, relay_public_host: 'relay.example.com' })

    // Explicitly switching to Direct clears legacy routing fields
    await wrapper.get('[data-testid="routing-path-mode"] [data-value="direct"]').trigger('click')
    expect(core.find('[data-testid="routing-legacy-notice"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="backend-docker-loopback-hint"]').text()).toContain('Local Node')
    expect(wrapper.vm.getInput().service_agent_id).toBeUndefined()
    expect(wrapper.vm.getInput().routing).toEqual({ path_mode: 'direct' })
    wrapper.unmount()
  })

  it('relay hop pickers show listeners used in other hops as disabled with the hop number', async () => {
    const wrapper = mountEditor({
      mode: 'edit',
      service: { ...BASE_WEB_SERVICE, routing: { path_mode: 'custom', relay_layers: [[1]] } },
      agents: AGENTS
    })
    await wrapper.get('[data-testid="add-relay-layer"]').trigger('click')
    await wrapper.get('[data-testid="relay-layer-picker-1"] .resource-picker__trigger').trigger('click')
    await flushPromises()
    await nextTick()
    const panel = pickerPanel(wrapper, 'relay-layer-picker-1')
    const used = panel.querySelector('[role="option"][data-key="1"]:not([data-pinned])')
    expect(used.getAttribute('aria-disabled')).toBe('true')
    expect(used.textContent).toContain('已在第 1 跳使用')
    used.click()
    await flushPromises()
    expect(wrapper.vm.draft.relay_layers[1]).toEqual([])
    panel.querySelector('[role="option"][data-key="3"]:not([data-pinned])').click()
    await flushPromises()
    expect(wrapper.vm.draft.relay_layers).toEqual([[1], [3]])
    // Hop 1's picker shows its chip label from the ids lookup.
    expect(wrapper.get('[data-testid="relay-layer-picker-0"]').text()).toContain('#1 hk-1')
    wrapper.unmount()
  })

  it('covers every port capability with 5 groups: listen host and PROXY protocol under 协议, load balancing under 后端连接', async () => {
    const wrapper = mountEditor({
      mode: 'edit',
      service: BASE_PORT_SERVICE,
      agents: AGENTS,
      egressProfiles: EGRESS_PROFILES
    })

    expect(wrapper.findAll('.workbench-section__trigger').length).toBe(5)
    for (const id of PORT_GROUPS) expect(wrapper.find(`[data-test="workbench-section-${id}"]`).exists()).toBe(true)

    const core = wrapper.get('[data-testid="workbench-core-section"]')
    expect(core.find('[data-testid="wizard-port-mode-single"]').exists()).toBe(true)
    expect(core.find('[data-testid="port-listen-host-input"]').exists()).toBe(false)

    await core.get('[data-testid="wizard-port-mode-range"]').trigger('click')
    await core.get('[data-testid="port-listen-port-end-input"] input').setValue('25600')
    await core.get('[data-testid="add-port-backend"]').trigger('click')
    await wrapper.get('[data-testid="port-backend-host-1"] input').setValue('10.0.0.9')
    await wrapper.get('[data-testid="port-backend-port-1"] input').setValue('25565')

    await openGroup(wrapper, 'protocol')
    await wrapper.get('[data-testid="port-listen-host-input"] input').setValue('127.0.0.1')
    await wrapper.get('[data-testid="pp-decode-switch"] button').trigger('click')
    await wrapper.get('[data-testid="pp-send-switch"] button').trigger('click')
    await wrapper.get('[data-testid="pp-trusted-peers"]').setValue('10.0.0.0/8')
    expect(group(wrapper, 'protocol').get('[data-test="workbench-section-configured"]').text()).toBe('已配置 4 项')

    await openGroup(wrapper, 'backend-connection')
    await selectBaseOption(wrapper, 'load-balancing-select', 'round_robin')

    await openGroup(wrapper, 'access-security')
    expect(mockFetchPluginCapabilitiesStatus).toHaveBeenCalledWith(expect.objectContaining({
      ids: ['waf', 'rate-limit'],
      extensionPoint: 'l4.accept'
    }))
    await wrapper.get('[data-testid="policy-manual-override-toggle"]').trigger('click')
    await wrapper.get('[data-testid="policy-ref-id-input"] input').setValue('policy:official.ip:default')

    await openGroup(wrapper, 'logging-meta')
    await wrapper.get('[data-testid="access-log-segmented"] [data-value="on"]').trigger('click')

    await wrapper.get('[data-testid="routing-path-mode"] [data-value="custom"]').trigger('click')
    await pickOption(wrapper, 'relay-layer-picker-0', '1')
    await wrapper.get('[data-testid="relay-obfs-switch"] button').trigger('click')
    await openGroup(wrapper, 'routing-relay')
    wrapper.vm.draft.egress_profile_id = '5'
    await nextTick()

    const input = wrapper.vm.getInput()
    expect(input.entry.listen_host).toBe('127.0.0.1')
    expect(input.entry.listen_port_end).toBe(25600)
    expect(input.entry.backend_port_mode).toBe('offset')
    expect(input.backends).toEqual([{ host: '127.0.0.1', port: 25565 }, { host: '10.0.0.9', port: 25565 }])
    expect(input.load_balancing).toEqual({ strategy: 'round_robin' })
    expect(input.options.tuning).toEqual({ proxy_protocol: { decode: true, send: true, trusted_peers: ['10.0.0.0/8'] } })
    expect(input.policy_ref).toEqual({ id: 'policy:official.ip:default' })
    expect(input.access_log_enabled).toBe(true)
    expect(input.routing.relay_layers).toEqual([[1]])
    expect(input.routing.relay_obfs).toBe(true)
    expect(input.egress_profile_id).toBe(5)
    wrapper.unmount()
  })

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

  it('keeps the backend source inline in the required block (direct addresses or plugin provider)', async () => {
    const wrapper = mountEditor({ mode: 'edit', service: BASE_WEB_SERVICE, agents: AGENTS })

    const core = wrapper.get('[data-testid="workbench-core-section"]')
    await core.get('[data-testid="web-backend-mode"] [data-value="plugin_provider"]').trigger('click')
    await flushPromises()
    expect(wrapper.findAll('[data-testid="web-backend-mode"]')).toHaveLength(1)
    expect(mockFetchHTTPBackendProviders).toHaveBeenCalledWith('local')
    expect(wrapper.find('[data-testid="plugin-provider-select"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="plugin-provider-published-note"]').exists()).toBe(true)

    await selectBaseOption(wrapper, 'plugin-provider-select', 'accelerator-sources::default')
    expect(wrapper.vm.getInput().backends).toEqual([{
      kind: 'plugin_provider',
      plugin_provider: { instance_id: 'accelerator-sources', provider_id: 'default' }
    }])
    await wrapper.get('[data-testid="plugin-provider-manual-toggle"]').trigger('click')
    expect(wrapper.find('[data-testid="plugin-provider-instance-id"]').exists()).toBe(true)
    wrapper.unmount()

    mockFetchHTTPBackendProviders.mockRejectedValueOnce(new Error('network down'))
    const fallbackWrapper = mountEditor({
      mode: 'edit',
      service: { ...BASE_WEB_SERVICE, backends: [{ kind: 'plugin_provider', plugin_provider: { instance_id: 'custom-1', provider_id: 'p1' } }] },
      agents: AGENTS
    })
    await flushPromises()
    expect(fallbackWrapper.find('[data-testid="plugin-provider-error"]').exists()).toBe(true)
    expect(fallbackWrapper.find('[data-testid="plugin-provider-instance-id"]').exists()).toBe(true)
    fallbackWrapper.unmount()
  })

  it('edits only this site’s Web mode and preserves its remaining overlay and independent IP controls', async () => {
    const web = { policy_id: 'web', kind: 'waf', automatic: true, instance_id: 'primary', default_mode: 'observe' }
    const ip = { policy_id: 'internal-ip', kind: 'ip', automatic: true, instance_id: 'primary', disabled: true }
    mockFetchPluginCapabilitiesStatus.mockResolvedValue({
      capabilities: [{
        plugin_id: 'waf', enabled: true, state: 'enabled', policies: [ip, web],
        ui_href: '/panel-api/plugins/waf/'
      }]
    })
    const mode = '[data-name="site-web-mode"]'
    const local = mountEditor({ service: BASE_WEB_SERVICE, agents: AGENTS })
    await openGroup(local, 'access-security')
    expect(local.get(mode).attributes('data-value')).toBe('inherit')
    expect(local.get('[data-test="plugin-capability-open-ui-waf"]').attributes('href')).toBe('/panel-api/plugins/waf/?agent_id=local')
    for (const value of ['off', 'observe', 'deny', 'inherit']) {
      await selectOption(local, mode, value)
      expect(local.vm.getInput().policy_ref).toEqual(value === 'inherit' ? { id: 'web' } : { id: 'web', overlay: { mode: value } })
      expect(local.get('[data-testid="policy-manual-override-toggle"]').attributes('aria-expanded')).toBe('false')
    }
    local.vm.draft.policy_ref_overlay_text = '{'
    await nextTick()
    expect(local.find(mode).exists()).toBe(false)
    expect(local.vm.draft.policy_ref_overlay_text).toBe('{')
    local.unmount()

    const overlay = { mode: 'deny', body_inspect_max_bytes: 12288, profile: 'strict' }
    const edited = mountEditor({ service: { ...BASE_WEB_SERVICE, policy_ref: { id: 'web', overlay } }, agents: AGENTS })
    await openGroup(edited, 'access-security')
    expect(edited.get(mode).attributes('data-value')).toBe('deny')
    await selectOption(edited, mode, 'off')
    expect(edited.vm.getInput().policy_ref.overlay).toEqual({ ...overlay, mode: 'off' })
    await selectOption(edited, mode, 'inherit')
    expect(edited.vm.getInput().policy_ref.overlay).toEqual({ body_inspect_max_bytes: 12288, profile: 'strict' })
    edited.vm.draft.policy_ref_id = 'other-chain'
    await nextTick()
    expect(edited.find(mode).exists()).toBe(false)
    edited.unmount()
  })

  it('opens and focuses the collapsed group when invalid policy JSON is submitted or the server rejects a field', async () => {
    const serviceWithPolicy = { ...BASE_WEB_SERVICE, policy_ref: { id: 'policy:official.waf:default', overlay: { mode: 'block' } } }
    const wrapper = mountEditor({ mode: 'edit', service: serviceWithPolicy })

    await openGroup(wrapper, 'access-security')
    await wrapper.get('[data-testid="policy-ref-overlay-textarea"]').setValue('{broken json')
    await group(wrapper, 'access-security').get('.workbench-section__trigger').trigger('click')
    expect(group(wrapper, 'access-security').get('.workbench-section__trigger').attributes('aria-expanded')).toBe('false')
    expect(group(wrapper, 'access-security').get('[data-test="workbench-section-error"]').text()).toBe('存在错误')

    await wrapper.get('[data-testid="editor-save-btn"]').trigger('click')
    await flushPromises()
    expect(wrapper.vm.hasLocalValidationErrors).toBe(true)
    expect(wrapper.emitted('save')).toBeUndefined()
    expect(group(wrapper, 'access-security').get('.workbench-section__trigger').attributes('aria-expanded')).toBe('true')
    expect(document.activeElement).toBe(wrapper.get('[data-testid="policy-ref-overlay-textarea"]').element)
    wrapper.unmount()

    const idErrWrapper = mountEditor({ mode: 'edit', service: serviceWithPolicy, errors: { policy_ref: 'Unknown policy id' } })
    await flushPromises()
    expect(group(idErrWrapper, 'access-security').get('.workbench-section__trigger').attributes('aria-expanded')).toBe('true')
    expect(document.activeElement).toBe(idErrWrapper.get('[data-testid="policy-ref-id-input"] input').element)
    idErrWrapper.unmount()

    // A timeout rejected by the server opens 后端连接 and focuses the seconds input.
    const timeoutWrapper = mountEditor({ mode: 'edit', service: BASE_WEB_SERVICE, agents: AGENTS, errors: { 'options.timeouts': 'timeout too large' } })
    await flushPromises()
    expect(group(timeoutWrapper, 'backend-connection').get('.workbench-section__trigger').attributes('aria-expanded')).toBe('true')
    expect(document.activeElement).toBe(timeoutWrapper.get('[data-testid="timeout-dial-seconds"] input').element)
    timeoutWrapper.unmount()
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

  it('blocks save while required fields are empty; missing-field chips focus the field', async () => {
    const wrapper = mountEditor({ mode: 'edit', service: BASE_WEB_SERVICE, agents: AGENTS })

    await wrapper.get('[data-testid="web-backend-url-0"] input').setValue('')
    await flushPromises()
    expect(wrapper.find('[data-testid="composer-missing-backends"]').exists()).toBe(true)
    await wrapper.get('[data-testid="editor-save-btn"]').trigger('click')
    await flushPromises()
    expect(wrapper.emitted('save')).toBeUndefined()
    expect(document.body.querySelector('[data-test="service-confirm-save-modal"]')).toBeNull()
    expect(document.activeElement).toBe(wrapper.get('[data-testid="web-backend-url-0"] input').element)

    await wrapper.get('[data-testid="web-backend-url-0"] input').setValue('http://127.0.0.1:8096')
    await wrapper.get('[data-testid="frontend-host-input"] input').setValue('')
    await flushPromises()
    await wrapper.get('[data-testid="composer-missing-entry.frontend_url"]').trigger('click')
    await flushPromises()
    expect(document.activeElement).toBe(wrapper.get('[data-testid="frontend-host-input"] input').element)
    wrapper.unmount()

    const portWrapper = mountEditor({ mode: 'edit', service: BASE_PORT_SERVICE, agents: AGENTS })
    await portWrapper.get('[data-testid="wizard-port-mode-range"]').trigger('click')
    await flushPromises()
    await portWrapper.get('[data-testid="composer-missing-entry.listen_port_end"]').trigger('click')
    await flushPromises()
    expect(document.activeElement).toBe(portWrapper.get('[data-testid="port-listen-port-end-input"] input').element)
    await portWrapper.get('[data-testid="editor-service-name-input"] input').setValue('Game Range')
    await portWrapper.get('[data-testid="editor-save-btn"]').trigger('click')
    await flushPromises()
    expect(portWrapper.emitted('save')).toBeUndefined()
    expect(document.activeElement).toBe(portWrapper.get('[data-testid="port-listen-port-end-input"] input').element)
    portWrapper.unmount()
  })

  it('a missing entry node chip opens 路由与 Relay and focuses the node picker in single-node setups', async () => {
    const wrapper = mountEditor({
      mode: 'edit',
      service: { ...BASE_WEB_SERVICE, entry_agent_id: '' },
      agents: [{ id: 'local', name: 'Local Node', status: 'online', config_blocked: '' }]
    })
    await flushPromises()
    expect(wrapper.find('[data-testid="workbench-nodes-block"]').exists()).toBe(false)
    await wrapper.get('[data-testid="composer-missing-entry_agent_id"]').trigger('click')
    await flushPromises()
    expect(group(wrapper, 'routing-relay').get('.workbench-section__trigger').attributes('aria-expanded')).toBe('true')
    expect(document.activeElement).toBe(wrapper.get('[data-testid="workbench-adv-entry-agent-select"] .resource-picker__trigger').element)
    wrapper.unmount()
  })

  it('keeps entry node errors in the required block in multi-node setups', async () => {
    const wrapper = mountEditor({ mode: 'edit', service: BASE_WEB_SERVICE, agents: AGENTS, errors: { entry_agent_id: 'Entry node unavailable' } })
    await flushPromises()
    const routing = group(wrapper, 'routing-relay')
    expect(routing.get('.workbench-section__trigger').attributes('aria-expanded')).toBe('false')
    expect(routing.classes()).not.toContain('workbench-section--error')
    expect(document.activeElement).toBe(wrapper.get('[data-testid="editor-entry-agent-select"] .resource-picker__trigger').element)
    wrapper.unmount()
  })

  it('opens the group with a server error and shows the message', async () => {
    const wrapper = mountEditor({ mode: 'edit', service: BASE_WEB_SERVICE, errors: { 'options.basic_auth': 'basic auth users invalid' } }, { attachTo: null })
    await flushPromises()
    const section = group(wrapper, 'access-security')
    expect(section.get('.workbench-section__trigger').attributes('aria-expanded')).toBe('true')
    expect(section.text()).toContain('basic auth users invalid')
    wrapper.unmount()
  })

  it('keeps a rejected field marked while other fields change, and clears it when the field itself is edited', async () => {
    const wrapper = mountEditor({ mode: 'edit', service: { ...BASE_WEB_SERVICE, version: 'v1' } })
    await flushPromises()
    const host = wrapper.get('[data-testid="frontend-host-input"] input')
    await host.setValue('taken.example.com')
    await wrapper.setProps({ errors: { 'entry.frontend_url': 'Domain already in use' } })
    await wrapper.get('[data-testid="web-backend-url-0"] input').setValue('http://10.0.0.8:8096')
    await wrapper.setProps({ errors: {} })
    expect(wrapper.text()).toContain('Domain already in use')
    expect(host.attributes('aria-invalid')).toBe('true')
    await host.setValue('free.example.com')
    expect(wrapper.text()).not.toContain('Domain already in use')
    wrapper.unmount()
  })

  it('hides node choices on the first screen in single-node setups and keeps them under 路由与 Relay', async () => {
    const wrapper = mountEditor({
      mode: 'edit',
      service: BASE_WEB_SERVICE,
      agents: [{ id: 'local', name: 'Local Node', status: 'online', config_blocked: '' }]
    }, { attachTo: null })
    expect(wrapper.find('[data-testid="workbench-nodes-block"]').exists()).toBe(false)
    await openGroup(wrapper, 'routing-relay')
    expect(wrapper.find('[data-testid="workbench-adv-entry-agent-select"]').exists()).toBe(true)
    // Switching to Relay in core exposes relay_obfs disabled until a hop listener is chosen
    await wrapper.get('[data-testid="routing-path-mode"] [data-value="custom"]').trigger('click')
    expect(wrapper.get('[data-testid="relay-obfs-switch"] button').attributes('disabled')).toBeDefined()
    wrapper.unmount()

    const directWrapper = mountEditor({
      mode: 'edit',
      service: { ...BASE_WEB_SERVICE, routing: { path_mode: 'direct' } },
      agents: [
        { id: 'local', name: 'Local Node', status: 'online', config_blocked: '' },
        { id: 'edge-offline', name: 'Offline Node', status: 'offline', config_blocked: '' }
      ]
    }, { attachTo: null })
    expect(directWrapper.find('[data-testid="workbench-nodes-block"]').exists()).toBe(false)
    directWrapper.unmount()
  })

  it('looks nodes up through /agents/options when no node list is passed', async () => {
    const wrapper = mountEditor({ mode: 'edit', service: BASE_WEB_SERVICE })
    await flushPromises()
    const calls = mockFetchAgentOptions.mock.calls.map(([params]) => params)
    expect(calls.some((params) => params.status === 'online' && params.pageSize === 2)).toBe(true)
    expect(calls.some((params) => Array.isArray(params.ids) && params.ids.includes('local'))).toBe(true)
    // Two online nodes: the entry node picker is on the first screen with the resolved name.
    expect(wrapper.find('[data-testid="workbench-nodes-block"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="editor-entry-agent-select"]').text()).toContain('Local Node')
    wrapper.unmount()
  })

  it('renders entry before backend in edit mode for both web and port services', () => {
    const web = mountEditor({ mode: 'edit', service: BASE_WEB_SERVICE, agents: AGENTS })
    const webEntryEl = web.get('[data-testid="service-web-entry-field"]').element
    const webBackendEl = web.get('[data-testid="service-backends-field"]').element
    expect(webEntryEl.compareDocumentPosition(webBackendEl) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
    web.unmount()

    const port = mountEditor({ mode: 'edit', service: BASE_PORT_SERVICE, agents: AGENTS })
    const portEntryEl = port.get('[data-testid="service-port-entry-field"]').element
    const portBackendEl = port.get('[data-testid="service-backends-field"]').element
    expect(portEntryEl.compareDocumentPosition(portBackendEl) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
    port.unmount()
  })

  it('uses inline switch buttons (no hidden checkboxes) without scroll jumps', async () => {
    const scrollContainer = document.createElement('div')
    scrollContainer.style.overflowY = 'auto'
    scrollContainer.style.height = '240px'
    document.body.appendChild(scrollContainer)

    const wrapper = mountEditor({ mode: 'edit', service: BASE_WEB_SERVICE, egressProfiles: EGRESS_PROFILES }, { attachTo: scrollContainer })
    await openGroup(wrapper, 'backend-connection')
    await openGroup(wrapper, 'media')
    expect(wrapper.findAll('input[type="checkbox"]').length).toBe(0)

    const scrollIntoViewSpy = vi.fn()
    const origScrollIntoView = Element.prototype.scrollIntoView
    Element.prototype.scrollIntoView = scrollIntoViewSpy
    try {
      scrollContainer.scrollTop = 320
      for (const testId of ['rillight-switch', 'proxy-redirect-switch', 'pass-proxy-headers-switch']) {
        const sw = wrapper.get(`[data-testid="${testId}"]`)
        const btn = sw.get('button[role="switch"]')
        expect(btn.attributes('type')).toBe('button')
        await btn.trigger('click')
        expect(scrollContainer.scrollTop).toBe(320)
        await sw.get('.base-switch__label').trigger('click')
        expect(scrollContainer.scrollTop).toBe(320)
      }
      expect(scrollIntoViewSpy).not.toHaveBeenCalled()
    } finally {
      Element.prototype.scrollIntoView = origScrollIntoView
      wrapper.unmount()
      scrollContainer.remove()
    }
  })

  it('keeps the edit footer above a reduced visual viewport and restores it after an error', async () => {
    const viewport = Object.assign(new EventTarget(), { scale: 1, height: 844, offsetTop: 0 })
    vi.stubGlobal('visualViewport', viewport)
    const container = document.createElement('div')
    container.className = 'content'
    document.body.appendChild(container)
    vi.spyOn(container, 'getBoundingClientRect').mockReturnValue(new DOMRect(0, 56, 390, 724))
    const wrapper = mountEditor({ service: BASE_WEB_SERVICE, agents: AGENTS }, { attachTo: container })
    try {
      await flushPromises()
      const form = wrapper.get('[data-testid="service-workbench-form"]').element
      const input = wrapper.get('[data-testid="frontend-host-input"] input')
      await input.setValue('media.example.com/?query')
      input.element.focus()
      viewport.height = 495
      viewport.dispatchEvent(new Event('resize'))
      expect(form.style.getPropertyValue('--wb-keyboard-inset')).toBe('285px')
      const save = wrapper.get('[data-testid="editor-save-btn"]')
      save.element.focus()
      await save.trigger('click')
      await flushPromises()
      expect(document.activeElement).toBe(input.element)
      expect(input.attributes('aria-invalid')).toBe('true')
      expect(wrapper.emitted('save')).toBeUndefined()
      viewport.offsetTop = 40
      viewport.dispatchEvent(new Event('scroll'))
      expect(form.style.getPropertyValue('--wb-keyboard-inset')).toBe('245px')
      viewport.height = 844
      viewport.offsetTop = 0
      viewport.dispatchEvent(new Event('resize'))
      expect(form.style.getPropertyValue('--wb-keyboard-inset')).toBe('0px')
      await input.setValue('cinema.example.com')
      await save.trigger('click')
      expect(wrapper.emitted('save')).toHaveLength(1)
    } finally {
      wrapper.unmount()
      container.remove()
      vi.unstubAllGlobals()
    }
  })

  it('reveals the error of the focused backend row when saving with Ctrl+S', async () => {
    const container = document.createElement('div')
    container.className = 'content'
    document.body.appendChild(container)
    const service = { ...BASE_WEB_SERVICE, backends: [...BASE_WEB_SERVICE.backends, { url: 'http://nas:80' }] }
    const wrapper = mountEditor({ service, agents: AGENTS }, { attachTo: container })
    try {
      await flushPromises()
      const input = wrapper.get('[data-testid="web-backend-url-1"] input')
      await input.setValue('ftp://invalid.example.com')
      input.element.focus()
      await flushPromises()
      const row = input.element.closest('.svc-list-row')
      const footer = wrapper.get('[data-testid="workbench-footer-wrap"]').element
      expect(row.querySelector('[role="alert"]')).toBeTruthy()
      vi.spyOn(container, 'getBoundingClientRect').mockReturnValue(new DOMRect(0, 56, 390, 724))
      vi.spyOn(footer, 'getBoundingClientRect').mockReturnValue(new DOMRect(0, 398, 356, 97))
      vi.spyOn(input.element, 'getBoundingClientRect').mockReturnValue(new DOMRect(65, 338, 292, 44))
      vi.spyOn(row, 'getBoundingClientRect').mockReturnValue(new DOMRect(33, 338, 324, 121))
      vi.spyOn(row.closest('.base-field'), 'getBoundingClientRect').mockReturnValue(new DOMRect(33, 177, 324, 372))
      container.scrollTop = 0
      await input.trigger('keydown', { key: 's', ctrlKey: true })
      await flushPromises()
      expect(wrapper.emitted('save')).toBeUndefined()
      expect(document.activeElement).toBe(input.element)
      expect(row.getBoundingClientRect().bottom - container.scrollTop).toBeLessThan(footer.getBoundingClientRect().top)
    } finally {
      wrapper.unmount()
      container.remove()
    }
  })

  it('reveals a field behind the footer only after the press that focused it', async () => {
    const container = document.createElement('div')
    container.className = 'content'
    document.body.appendChild(container)
    const wrapper = mountEditor({ mode: 'edit', service: BASE_WEB_SERVICE, agents: AGENTS }, { attachTo: container })
    await flushPromises()
    const input = wrapper.get('[data-testid="frontend-host-input"] input').element
    const rects = vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(function rect() {
      if (this === container) return new DOMRect(0, 0, 400, 600)
      if (this.contains(input)) return new DOMRect(0, 480, 400, 60)
      return new DOMRect(0, 500, 400, 100)
    })
    const settle = () => new Promise((resolve) => setTimeout(resolve, 20))
    try {
      input.dispatchEvent(new Event('pointerdown', { bubbles: true }))
      input.focus()
      await settle()
      expect(container.scrollTop).toBe(0)

      input.dispatchEvent(new Event('pointerup', { bubbles: true }))
      input.click()
      await settle()
      const revealed = container.scrollTop
      expect(revealed).toBeGreaterThan(0)

      // Keyboard focus has no press to wait for.
      input.blur()
      container.scrollTop = 0
      input.focus()
      await settle()
      expect(container.scrollTop).toBe(revealed)
    } finally {
      rects.mockRestore()
      wrapper.unmount()
      container.remove()
    }
  })

  it('keeps the pressed setting in place when the explanation of the previous field closes', async () => {
    const container = document.createElement('div')
    container.className = 'content'
    document.body.appendChild(container)
    const wrapper = mountEditor({ mode: 'edit', service: BASE_WEB_SERVICE, agents: AGENTS }, { attachTo: container })
    await flushPromises()
    const input = wrapper.get('[data-testid="web-backend-url-0"] input').element
    const hint = input.closest('.base-field').querySelector('.field-hint-line')
    const toggle = wrapper.get('[data-testid="enable-monitoring"] button').element
    // One 24px explanation above the switch; everything else is fixed.
    const hintHeight = () => (hint.style.display === 'none' ? 0 : 24)
    const boxes = vi.spyOn(HTMLElement.prototype, 'getClientRects').mockImplementation(function rects() {
      return this.style.display === 'none' ? [] : [{}]
    })
    const rects = vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(function rect() {
      if (this === container) return new DOMRect(0, 0, 400, 700)
      if (this.matches('.svc-wb__footer-wrap')) return new DOMRect(0, 640, 400, 60)
      return new DOMRect(0, this === toggle ? 400 + hintHeight() - container.scrollTop : 0, 400, 20)
    })
    let scrollTop = 0
    Object.defineProperty(container, 'scrollTop', { get: () => scrollTop, set: (value) => { scrollTop = Math.max(0, value) } })
    Object.defineProperty(container, 'scrollHeight', { value: 2000 })
    const press = async (meanwhile = () => {}) => {
      toggle.dispatchEvent(new Event('pointerdown', { bubbles: true }))
      toggle.focus()
      toggle.dispatchEvent(new Event('pointerup', { bubbles: true }))
      toggle.click()
      meanwhile()
      await new Promise((resolve) => setTimeout(resolve, 20))
    }
    const openHintAt = async (top) => {
      input.focus()
      await flushPromises()
      container.scrollTop = top
    }
    try {
      await openHintAt(200)
      expect(toggle.getBoundingClientRect().top).toBe(224)
      await press()
      expect(hint.style.display).toBe('none')
      expect(toggle.getBoundingClientRect().top).toBe(224)
      expect(container.scrollTop).toBe(176)

      // Scrolling right after the press is not undone.
      await openHintAt(200)
      await press(() => { container.scrollTop = 500 })
      expect(container.scrollTop).toBe(500)
    } finally {
      boxes.mockRestore()
      rects.mockRestore()
      wrapper.unmount()
      container.remove()
    }
  })
})

describe('versioned editor', () => {
  const three = {
    ...BASE_WEB_SERVICE, version: 'old',
    backends: ['a', 'b', 'c'].map(key => ({ url: 'http://' + key + '.example.com' }))
  }

  async function conflict(backends) {
    const wrapper = mountEditor({ service: three, agents: AGENTS })
    wrapper.vm.draft.web_backends[1].url = 'http://local.example.com'
    latest.mockResolvedValueOnce({ ...three, backends, version: 'new' })
    wrapper.vm.openConflictReview()
    await flushPromises()
    return wrapper
  }

  it('shows all changed targets and preserves concurrent independent edits', async () => {
    const remote = { url: 'http://remote.example.com' }
    const wrapper = await conflict([three.backends[0], three.backends[1], remote])
    const content = document.body.querySelector('[data-testid="service-confirm-save-content"]')
    expect(content.textContent).toContain('local.example.com')
    expect(content.textContent).toContain('remote.example.com')
    document.body.querySelector('[data-testid="review-latest"]').click()
    await flushPromises()
    expect(wrapper.vm.getInput().backends.map(item => item.url)).toEqual([three.backends[0].url, 'http://local.example.com', remote.url])
    wrapper.unmount()
  })

  it('asks before replacing a concurrent edit at the same position and retains the other remote change', async () => {
    const wrapper = await conflict([three.backends[0], { url: 'http://remote.example.com' }, { url: 'http://another.example.com' }])
    expect(document.body.querySelector('[data-testid="review-latest"]')).toBeNull()
    document.body.querySelector('[data-testid="choose-backends-draft"]').click()
    await flushPromises()
    expect(wrapper.vm.getInput().backends.map(item => item.url)).toEqual([
      three.backends[0].url, 'http://local.example.com', 'http://another.example.com'
    ])
    wrapper.unmount()
  })

  it.each(['latest', 'draft'])('requires an explicit choice of %s when the backend list changed shape', async choice => {
    const wrapper = await conflict(three.backends.slice(1))
    expect(document.body.querySelector('[data-testid="review-latest"]')).toBeNull()
    document.body.querySelector('[data-testid="choose-backends-' + choice + '"]').click()
    await flushPromises()
    const result = wrapper.vm.getInput().backends.map(item => item.url)
    expect(result).toEqual(choice === 'latest'
      ? three.backends.slice(1).map(item => item.url)
      : [three.backends[0].url, 'http://local.example.com', three.backends[2].url])
    expect(wrapper.emitted('save')).toBeUndefined()
    wrapper.unmount()
  })

  it('keeps a dirty draft across polling, compares and explicitly rebases only edited fields on 409 conflict', async () => {
    const source = { ...BASE_WEB_SERVICE, version: 'before' }
    const current = { ...source, name: 'New name', tags: ['remote'], version: 'after' }
    const wrapper = mountEditor({ service: source, agents: AGENTS })
    wrapper.vm.draft.name = 'Local name'
    await wrapper.setProps({ service: current })
    expect(wrapper.vm.draft.name).toBe('Local name')
    latest.mockResolvedValueOnce(current)
    wrapper.vm.openConflictReview()
    await flushPromises()
    const modal = document.body.querySelector('[data-testid="service-confirm-save-content"]')
    expect(modal.textContent).toContain('New name')
    expect(modal.textContent).toContain('Local name')
    expect(document.body.querySelector('[data-testid="confirm-save-btn"]')).toBeNull()
    expect(wrapper.emitted('save')).toBeUndefined()
    document.body.querySelector('[data-testid="review-latest"]').click()
    await flushPromises()
    expect(wrapper.vm.draft.name).toBe('Local name')
    expect(wrapper.vm.getInput().tags).toEqual(['remote'])
    wrapper.vm.submit()
    await flushPromises()
    expect(wrapper.emitted('save')[0][0]).toMatchObject({ version: 'after', patch: { name: 'Local name', tags: ['remote'] } })
    wrapper.unmount()
  })

  it('preserves unedited advanced options and non-default routes on a versioned backend edit in one step', async () => {
    const source = {
      ...BASE_WEB_SERVICE, version: 'original',
      options: { ...BASE_WEB_SERVICE.options, basic_auth: { enabled: true, realm: 'Test', users: [{ username: 'alice' }] }, future_setting: 'keep' },
      routing: { path_mode: 'auto', relay_layers: [[2]] },
      policy_ref: { id: 'saved', stage_modes: [{ mode: 'audit' }] }
    }
    const wrapper = mountEditor({ service: source, agents: AGENTS })
    wrapper.vm.draft.web_backends[0].url = 'http://127.0.0.1:9100'
    wrapper.vm.submit()
    await flushPromises()
    const submitted = wrapper.emitted('save')[0][0]
    expect(submitted.input.options).toMatchObject(source.options)
    expect(submitted.input.policy_ref).toEqual(source.policy_ref)
    expect(submitted.input.routing).toEqual(source.routing)
    expect(submitted.input.backends[0].url).toBe('http://127.0.0.1:9100')
    wrapper.unmount()
  })

  it('prevents isolation on one target and preserves a monitoring-only policy', async () => {
    const wrapper = mountEditor({ service: BASE_WEB_SERVICE, agents: AGENTS })
    await wrapper.get('[data-testid="enable-monitoring"] button').trigger('click')
    expect(wrapper.get('[data-testid="enable-isolation"] button').element.disabled).toBe(true)
    expect(wrapper.vm.getInput().options.health_check.isolate).toBe(false)
    const timeout = wrapper.get('[data-testid="health-policy-timeout_seconds"] input')
    await timeout.setValue('31')
    await nextTick()
    expect(wrapper.vm.hasLocalValidationErrors).toBe(true)
    await wrapper.get('[data-testid="editor-save-btn"]').trigger('click')
    await flushPromises()
    expect(document.activeElement).toBe(timeout.element)
    expect(timeout.attributes('aria-invalid')).toBe('true')
    expect(document.getElementById(timeout.attributes('aria-describedby')).textContent).toContain('30')
    expect(wrapper.emitted('save')).toBeUndefined()
    await timeout.setValue('2')
    expect(timeout.attributes('aria-invalid')).toBeUndefined()
    wrapper.vm.draft.web_backends.push({ url: 'http://localhost:8888' })
    await nextTick()
    await wrapper.get('[data-testid="enable-isolation"] button').trigger('click')
    expect(wrapper.vm.getInput().options.health_check).toMatchObject({ isolate: true, timeout_seconds: 2 })
    await wrapper.get('[data-testid="enable-monitoring"] button').trigger('click')
    expect(wrapper.vm.getInput().options.health_check).toBeUndefined()
    wrapper.unmount()
  })

  it('tracks sticky dirty footer state, mounts preflight on demand, and supports Ctrl+S / Cmd+S one-step save with error focus', async () => {
    const wrapper = mountEditor({ mode: 'edit', service: BASE_WEB_SERVICE, agents: AGENTS })
    await flushPromises()

    // Live path summary removed; preflight collapsed/unmounted until toggled
    expect(wrapper.find('[data-testid="workbench-path-summary"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="service-preflight-panel"]').exists()).toBe(false)
    await wrapper.get('[data-testid="workbench-preflight-toggle"]').trigger('click')
    expect(wrapper.find('[data-testid="service-preflight-panel"]').exists()).toBe(true)

    const footerWrap = wrapper.get('[data-testid="workbench-footer-wrap"]')
    expect(footerWrap.classes()).toContain('svc-wb__footer-wrap--clean')
    expect(footerWrap.classes()).not.toContain('svc-wb__footer-wrap--dirty')

    // Ctrl+S while clean prevents default browser save without emitting save
    const hostInput = wrapper.get('[data-testid="frontend-host-input"] input')
    const cleanEvt = new KeyboardEvent('keydown', { key: 's', ctrlKey: true, bubbles: true, cancelable: true })
    hostInput.element.dispatchEvent(cleanEvt)
    await flushPromises()
    expect(cleanEvt.defaultPrevented).toBe(true)
    expect(wrapper.emitted('save')).toBeUndefined()

    // Editing domain activates dirty sticky footer
    await hostInput.setValue('cinema.example.com')
    await flushPromises()
    expect(footerWrap.classes()).toContain('svc-wb__footer-wrap--dirty')
    expect(footerWrap.classes()).not.toContain('svc-wb__footer-wrap--clean')

    // Invalid policy JSON in collapsed group -> Cmd+S expands and focuses error field
    await openGroup(wrapper, 'access-security')
    await wrapper.get('[data-testid="policy-manual-override-toggle"]').trigger('click')
    await wrapper.get('[data-testid="policy-ref-id-input"] input').setValue('policy:official.waf:default')
    await wrapper.get('[data-testid="policy-ref-overlay-textarea"]').setValue('{invalid')
    await group(wrapper, 'access-security').get('.workbench-section__trigger').trigger('click')
    const errEvt = new KeyboardEvent('keydown', { key: 's', metaKey: true, bubbles: true, cancelable: true })
    hostInput.element.dispatchEvent(errEvt)
    await flushPromises()
    expect(errEvt.defaultPrevented).toBe(true)
    expect(group(wrapper, 'access-security').get('.workbench-section__trigger').attributes('aria-expanded')).toBe('true')
    expect(document.activeElement).toBe(wrapper.get('[data-testid="policy-ref-overlay-textarea"]').element)
    expect(wrapper.emitted('save')).toBeUndefined()

    // Fix error -> Ctrl+S saves directly in one step
    await wrapper.get('[data-testid="policy-ref-overlay-textarea"]').setValue('{"mode":"block"}')
    const saveEvt = new KeyboardEvent('keydown', { key: 's', ctrlKey: true, bubbles: true, cancelable: true })
    hostInput.element.dispatchEvent(saveEvt)
    await flushPromises()
    expect(saveEvt.defaultPrevented).toBe(true)
    expect(document.body.querySelector('[data-test="service-confirm-save-modal"]')).toBeNull()
    expect(wrapper.emitted('save')).toHaveLength(1)

    // Reset restores clean footer
    await wrapper.get('[data-testid="editor-reset-btn"]').trigger('click')
    await flushPromises()
    expect(footerWrap.classes()).toContain('svc-wb__footer-wrap--clean')
    expect(footerWrap.classes()).not.toContain('svc-wb__footer-wrap--dirty')
    wrapper.unmount()
  })
})

describe('ServiceSettingsEditor en-US zero-leak', () => {
  useEnglishLocale()

  it('renders web and port editors, the change summary and the confirm modal without Chinese leaks', async () => {
    const web = mountEditor({ mode: 'edit', service: BASE_WEB_SERVICE, agents: AGENTS, egressProfiles: EGRESS_PROFILES })
    for (const trigger of web.findAll('.workbench-section__trigger')) await trigger.trigger('click')
    await flushPromises()
    expect(collectLeakedChinese(web.element)).toEqual([])
    expect(web.text()).toContain('Connect timeout')
    expect(group(web, 'backend-connection').get('.workbench-section__trigger').text()).toContain('Backend connection')

    await pickOption(web, 'editor-entry-agent-select', 'edge-1')
    await web.get('[data-testid="editor-toggle-changes-btn"]').trigger('click')
    expect(collectLeakedChinese(web.element)).toEqual([])
    await web.get('[data-testid="editor-save-btn"]').trigger('click')
    await flushPromises()
    expect(collectLeakedChinese(document.body)).toEqual([])
    web.unmount()

    const port = mountEditor({ mode: 'edit', service: BASE_PORT_SERVICE, agents: AGENTS, egressProfiles: EGRESS_PROFILES })
    for (const trigger of port.findAll('.workbench-section__trigger')) await trigger.trigger('click')
    await flushPromises()
    expect(collectLeakedChinese(port.element)).toEqual([])
    port.unmount()
  })
})
