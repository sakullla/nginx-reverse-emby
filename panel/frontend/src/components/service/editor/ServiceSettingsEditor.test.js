import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import ServiceSettingsEditor from './ServiceSettingsEditor.vue'
import { collectLeakedChinese, useEnglishLocale } from '../../../test/zeroLeak'

const mockFetchHTTPBackendProviders = vi.fn()
const mockFetchPluginCapabilitiesStatus = vi.fn()

vi.mock('../../../api', async (importOriginal) => {
  const actual = await importOriginal()
  return {
    ...actual,
    fetchHTTPBackendProviders: (...args) => mockFetchHTTPBackendProviders(...args)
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

const RELAY_LISTENERS = [
  { id: 1, name: 'hk-1', agent_id: 'edge-1', listen_port: 40001, public_host: 'hk.example.com', enabled: true },
  { id: 2, name: 'jp-2', agent_id: 'edge-2', listen_port: 40002, public_host: 'jp.example.com', enabled: true }
]

const EGRESS_PROFILES = [
  { id: 5, name: 'Socks Out', type: 'socks', enabled: true }
]

const AGENTS = [
  { id: 'local', name: 'Local Node', status: 'online', config_blocked: '' },
  { id: 'edge-1', name: 'Edge HK', status: 'online', config_blocked: '' }
]

async function selectBaseOption(wrapper, testId, value) {
  await wrapper.get(`[data-testid="${testId}"] .base-select__trigger`).trigger('click')
  const option = document.body.querySelector(`.base-select__list [role="option"][data-value="${value}"]`)
  expect(option, `option ${value} in ${testId}`).toBeTruthy()
  option.click()
  await wrapper.vm.$nextTick()
}

beforeEach(() => {
  document.body.innerHTML = ''
  mockFetchHTTPBackendProviders.mockReset()
  mockFetchPluginCapabilitiesStatus.mockReset()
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
        plugin_id: 'ip-policy',
        display_name: 'IP Policy',
        state: 'not_installed',
        enabled: false,
        marketplace_installable: true,
        marketplace_route: '/plugins/marketplace'
      }
    ]
  })
})

describe('ServiceSettingsEditor — Unified 5-section workbench & low-friction save', () => {
  it('collapses all 5 web sections by default, covers every advanced capability, and saves routine edits directly without a JSON diff modal', async () => {
    const wrapper = mount(ServiceSettingsEditor, {
      attachTo: document.body,
      props: {
        mode: 'edit',
        service: BASE_WEB_SERVICE,
        agents: AGENTS,
        relayListeners: RELAY_LISTENERS,
        egressProfiles: EGRESS_PROFILES
      }
    })

    // No legacy left anchor nav; 5 unified collapsible WorkbenchSections
    expect(wrapper.find('[data-testid="editor-anchor-nav"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="service-path-preview-bar"]').exists()).toBe(true)
    const triggers = wrapper.findAll('.workbench-section__trigger')
    expect(triggers.length).toBe(5)
    for (const trigger of triggers) {
      expect(trigger.attributes('aria-expanded')).toBe('false')
    }

    // 1. Access Security & Protection: Basic Auth, Security Headers, Visual Policy Card + Manual Override, Trusted Proxy Ranges
    await wrapper.get('[data-test="workbench-section-access-security"] .workbench-section__trigger').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-test="inline-plugin-capability-card"]').exists()).toBe(true)
    // One-click bind via InlinePluginCapabilityCard
    await wrapper.get('[data-test="plugin-capability-bind-waf"]').trigger('click')
    expect(wrapper.vm.draft.policy_ref_id).toBe('policy:official.waf:default')

    // Expand manual override to add JSON overlay
    await wrapper.get('[data-testid="policy-manual-override-toggle"]').trigger('click')
    await wrapper.get('[data-testid="policy-ref-overlay-textarea"]').setValue('{"mode":"block"}')

    await wrapper.get('[data-testid="basic-auth-switch"] button').trigger('click')
    await wrapper.get('[data-testid="basic-auth-realm"] input').setValue('Ops Area')
    await wrapper.get('[data-testid="add-basic-auth-user"]').trigger('click')
    await wrapper.get('[data-testid="basic-auth-user-0"] input').setValue('admin')
    await wrapper.get('[data-testid="basic-auth-pass-0"] input').setValue('secret123')
    await wrapper.get('[data-testid="sec-preset-strict"]').trigger('click')
    await wrapper.get('[data-testid="trusted-proxy-ranges"]').setValue('10.0.0.0/8\n192.168.0.0/16')
    expect(wrapper.get('[data-test="workbench-section-access-security"]').find('[data-test="workbench-section-configured"]').exists()).toBe(true)

    // 2. Headers & CORS
    await wrapper.get('[data-test="workbench-section-headers-cors"] .workbench-section__trigger').trigger('click')
    await wrapper.get('[data-testid="add-request-header"]').trigger('click')
    await wrapper.get('[data-testid="custom-header-name-0"] input').setValue('X-Tenant')
    await wrapper.get('[data-testid="custom-header-value-0"] input').setValue('alpha')
    await wrapper.get('[data-testid="add-response-header"]').trigger('click')
    await wrapper.get('[data-testid="response-header-name-0"] input').setValue('X-Powered-By')
    await wrapper.get('[data-testid="response-header-value-0"] input').setValue('NRE')
    await wrapper.get('[data-testid="cors-enable-switch"] button').trigger('click')
    await wrapper.get('[data-testid="cors-allow-origins"]').setValue('https://app.example.com')
    await wrapper.get('[data-testid="cors-allow-credentials"] button').trigger('click')
    expect(wrapper.get('[data-test="workbench-section-headers-cors"]').find('[data-test="workbench-section-configured"]').exists()).toBe(true)

    // 3. Proxy & Upstream Tuning (HTTP/3, Rillight, redirect rewrite, proxy headers, User-Agent, multi-backends, TLS, timeouts)
    await wrapper.get('[data-test="workbench-section-protocol-upstream"] .workbench-section__trigger').trigger('click')
    await wrapper.get('[data-testid="redirect-http-switch"] button').trigger('click')
    await wrapper.get('[data-testid="http3-mode-segmented"] [data-value="on"]').trigger('click')
    await wrapper.get('[data-testid="rillight-switch"] button').trigger('click')
    await wrapper.get('[data-testid="proxy-redirect-switch"] button').trigger('click')
    await wrapper.get('[data-testid="pass-proxy-headers-switch"] button').trigger('click')
    await wrapper.get('[data-testid="user-agent-input"] input').setValue('Emby/4.8.0')
    await wrapper.get('[data-testid="add-web-backend"]').trigger('click')
    await wrapper.get('[data-testid="web-backend-url-1"] input').setValue('http://127.0.0.2:8096')
    await wrapper.get('[data-testid="upstream-tls-insecure-switch"] button').trigger('click')
    await wrapper.get('[data-testid="upstream-tls-server-name"] input').setValue('origin.internal')
    await wrapper.get('[data-testid="timeout-dial-ms"] input').setValue('4000')
    await wrapper.get('[data-testid="timeout-tls-ms"] input').setValue('5000')
    await wrapper.get('[data-testid="timeout-response-header-ms"] input').setValue('15000')
    expect(wrapper.get('[data-test="workbench-section-protocol-upstream"]').find('[data-test="workbench-section-configured"]').exists()).toBe(true)

    // 4. Cross-Node Relay & Egress
    await wrapper.get('[data-test="workbench-section-routing-relay"] .workbench-section__trigger').trigger('click')
    await wrapper.get('[data-testid="routing-path-mode"] [data-value="custom"]').trigger('click')
    await wrapper.get('[data-testid="add-relay-layer"]').trigger('click')
    await wrapper.get('[data-testid="relay-layer-manual-0"] input').setValue('1')
    await wrapper.get('[data-testid="relay-layer-add-btn-0"]').trigger('click')
    await wrapper.get('[data-testid="add-relay-layer"]').trigger('click')
    await wrapper.get('[data-testid="relay-layer-manual-1"] input').setValue('2')
    await wrapper.get('[data-testid="relay-layer-add-btn-1"]').trigger('click')
    await wrapper.get('[data-testid="relay-obfs-switch"] button').trigger('click')
    wrapper.vm.draft.egress_profile_id = '5'
    await wrapper.vm.$nextTick()
    expect(wrapper.get('[data-test="workbench-section-routing-relay"]').find('[data-test="workbench-section-configured"]').exists()).toBe(true)

    // 5. Logging, Tags (interactive chips!) & Compatibility
    await wrapper.get('[data-test="workbench-section-logging-meta"] .workbench-section__trigger').trigger('click')
    await wrapper.get('[data-testid="access-log-segmented"] [data-value="off"]').trigger('click')
    const tagInput = wrapper.get('[data-testid="service-tags-input"] input')
    await tagInput.setValue('media')
    await tagInput.trigger('keydown', { key: 'Enter' })
    await tagInput.setValue('prod')
    await tagInput.trigger('keydown', { key: 'Enter' })
    expect(wrapper.findAll('[data-testid="service-tag-chip"]').length).toBe(2)
    expect(wrapper.find('[data-testid="legacy-unmapped-callout"]').exists()).toBe(true)

    // Expandable human-readable changes summary (NO raw dot-paths or JSON)
    await wrapper.get('[data-testid="editor-toggle-changes-btn"]').trigger('click')
    const summaryPanel = wrapper.get('[data-testid="editor-human-changes-panel"]')
    expect(summaryPanel.text()).not.toContain('options.basic_auth')
    expect(summaryPanel.text()).not.toContain('options.rillight_acceleration')
    expect(summaryPanel.text()).toContain('HTTP 访问密码')

    // Click Save -> routine edit (same entry host & same entry node) saves DIRECTLY without modal!
    await wrapper.get('[data-testid="editor-save-btn"]').trigger('click')
    await wrapper.vm.$nextTick()
    expect(document.body.querySelector('[data-test="service-confirm-save-modal"]')).toBeNull()

    const saved = wrapper.emitted('save')?.[0]?.[0]
    expect(saved).toBeTruthy()
    expect(saved.input.cutover_mode).toBeUndefined()
    expect(saved.input.entry.redirect_http_to_https).toBe(true)
    expect(saved.input.entry.http3_enabled).toBe(true)
    expect(saved.input.backends).toEqual([{ url: 'http://127.0.0.1:8096' }, { url: 'http://127.0.0.2:8096' }])
    expect(saved.input.options.basic_auth).toEqual({
      enabled: true,
      realm: 'Ops Area',
      users: [{ username: 'admin', password: 'secret123' }]
    })
    expect(saved.input.options.security_headers).toMatchObject({
      hsts: true,
      hsts_preload: true,
      x_frame_options: 'DENY',
      referrer_policy: 'no-referrer'
    })
    expect(saved.input.options.cors).toMatchObject({
      enabled: true,
      allow_origins: ['https://app.example.com'],
      allow_credentials: true
    })
    expect(saved.input.options.custom_headers).toEqual([{ name: 'X-Tenant', value: 'alpha' }])
    expect(saved.input.options.response_headers).toEqual([{ name: 'X-Powered-By', value: 'NRE', operation: 'set' }])
    expect(saved.input.options.upstream_tls).toEqual({ insecure_skip_verify: true, server_name: 'origin.internal' })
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

  it('covers every port capability with 4 unified sections, hides 0.0.0.0 listen_host into advanced, and supports L4 policy binding', async () => {
    const wrapper = mount(ServiceSettingsEditor, {
      attachTo: document.body,
      props: {
        mode: 'edit',
        service: BASE_PORT_SERVICE,
        agents: AGENTS,
        relayListeners: RELAY_LISTENERS,
        egressProfiles: EGRESS_PROFILES
      }
    })

    // First screen uses 4 access mode cards and hides listen_host into advanced protocolUpstream
    const core = wrapper.get('[data-testid="workbench-core-section"]')
    expect(core.find('[data-testid="wizard-port-mode-single"]').exists()).toBe(true)
    expect(core.find('[data-testid="port-listen-host-input"]').exists()).toBe(false)

    // Switch to port range via access mode cards and add a second backend
    await core.get('[data-testid="wizard-port-mode-range"]').trigger('click')
    await core.get('[data-testid="port-listen-port-end-input"] input').setValue('25600')
    await core.get('[data-testid="add-port-backend"]').trigger('click')
    await wrapper.get('[data-testid="port-backend-host-1"] input').setValue('10.0.0.9')
    await wrapper.get('[data-testid="port-backend-port-1"] input').setValue('25565')

    // Proxy & Upstream Tuning: listen_host + load balancing + PROXY Protocol
    await wrapper.get('[data-test="workbench-section-protocol-upstream"] .workbench-section__trigger').trigger('click')
    expect(wrapper.find('[data-testid="port-listen-host-input"]').exists()).toBe(true)
    await wrapper.get('[data-testid="port-listen-host-input"] input').setValue('127.0.0.1')
    await wrapper.get('[data-testid="pp-decode-switch"] button').trigger('click')
    await wrapper.get('[data-testid="pp-send-switch"] button').trigger('click')
    await wrapper.get('[data-testid="pp-trusted-peers"]').setValue('10.0.0.0/8')

    // Access Security (L4 policy binding)
    await wrapper.get('[data-test="workbench-section-access-security"] .workbench-section__trigger').trigger('click')
    await flushPromises()
    expect(mockFetchPluginCapabilitiesStatus).toHaveBeenCalledWith(expect.objectContaining({
      ids: ['ip-policy', 'rate-limit'],
      extensionPoint: 'l4.accept'
    }))
    await wrapper.get('[data-testid="policy-manual-override-toggle"]').trigger('click')
    await wrapper.get('[data-testid="policy-ref-id-input"] input').setValue('policy:official.ip:default')

    // Logging & tags
    await wrapper.get('[data-test="workbench-section-logging-meta"] .workbench-section__trigger').trigger('click')
    await wrapper.get('[data-testid="access-log-segmented"] [data-value="on"]').trigger('click')

    // Relay & egress
    await wrapper.get('[data-test="workbench-section-routing-relay"] .workbench-section__trigger').trigger('click')
    await wrapper.get('[data-testid="routing-path-mode"] [data-value="custom"]').trigger('click')
    await wrapper.get('[data-testid="add-relay-layer"]').trigger('click')
    await wrapper.get('[data-testid="relay-layer-manual-0"] input').setValue('1')
    await wrapper.get('[data-testid="relay-layer-add-btn-0"]').trigger('click')
    await wrapper.get('[data-testid="relay-obfs-switch"] button').trigger('click')
    wrapper.vm.draft.egress_profile_id = '5'
    await wrapper.vm.$nextTick()

    const input = wrapper.vm.getInput()
    expect(input.entry.listen_host).toBe('127.0.0.1')
    expect(input.entry.listen_port_end).toBe(25600)
    expect(input.entry.backend_port_mode).toBe('offset')
    expect(input.backends).toEqual([{ host: '127.0.0.1', port: 25565 }, { host: '10.0.0.9', port: 25565 }])
    expect(input.options.tuning).toEqual({
      proxy_protocol: { decode: true, send: true, trusted_peers: ['10.0.0.0/8'] }
    })
    expect(input.policy_ref).toEqual({ id: 'policy:official.ip:default' })
    expect(input.access_log_enabled).toBe(true)
    expect(input.routing.relay_layers).toEqual([[1]])
    expect(input.routing.relay_obfs).toBe(true)
    expect(input.egress_profile_id).toBe(5)
    wrapper.unmount()
  })

  it('saves meta-only renames directly via PATCH without confirmation modal, and shows confirmation modal with cutover picker when moving entry node or changing public domain', async () => {
    const wrapper = mount(ServiceSettingsEditor, {
      attachTo: document.body,
      props: {
        mode: 'edit',
        service: BASE_WEB_SERVICE,
        agents: AGENTS
      }
    })

    // 1. Rename only -> direct save with isMetaOnly: true, NO modal
    await wrapper.get('[data-testid="editor-service-name-input"] input').setValue('Emby Renamed')
    await wrapper.get('[data-testid="editor-save-btn"]').trigger('click')
    await wrapper.vm.$nextTick()
    expect(document.body.querySelector('[data-test="service-confirm-save-modal"]')).toBeNull()
    expect(wrapper.emitted('save')?.[0]?.[0]).toMatchObject({
      isMetaOnly: true,
      patch: { name: 'Emby Renamed', tags: [] }
    })

    // 2. Public domain change on same node -> confirmation modal WITHOUT cutover picker
    await wrapper.get('[data-testid="frontend-host-input"] input').setValue('emby2.example.com')
    await wrapper.get('[data-testid="editor-save-btn"]').trigger('click')
    await wrapper.vm.$nextTick()
    expect(document.body.querySelector('[data-test="service-confirm-save-modal"]')).toBeTruthy()
    expect(document.body.querySelector('[data-testid="confirm-entry-change-notice"]')).toBeTruthy()
    expect(document.body.querySelector('[data-testid="confirm-cutover-picker"]')).toBeNull()
    document.body.querySelector('[data-testid="confirm-save-btn"]').click()
    await wrapper.vm.$nextTick()
    expect(wrapper.emitted('save')?.[1]?.[0]?.input?.entry?.frontend_url).toBe('https://emby2.example.com')

    // 3. Cross-node entry move -> confirmation modal WITH replace/parallel cutover picker
    await selectBaseOption(wrapper, 'editor-entry-agent-select', 'edge-1')
    await wrapper.get('[data-testid="workbench-cross-node-switch"] button').trigger('click')
    await selectBaseOption(wrapper, 'editor-service-agent-select', 'local')
    await wrapper.get('[data-testid="editor-save-btn"]').trigger('click')
    await wrapper.vm.$nextTick()

    expect(document.body.querySelector('[data-testid="confirm-entry-move-notice"]')).toBeTruthy()
    const parallelRadio = document.body.querySelector('[data-testid="cutover-parallel-radio"]')
    expect(parallelRadio).toBeTruthy()
    parallelRadio.click()
    await wrapper.vm.$nextTick()

    document.body.querySelector('[data-testid="confirm-save-btn"]').click()
    await wrapper.vm.$nextTick()

    const moved = wrapper.emitted('save')?.[2]?.[0]
    expect(moved.isMetaOnly).toBe(false)
    expect(moved.input.entry_agent_id).toBe('edge-1')
    expect(moved.input.service_agent_id).toBe('local')
    expect(moved.input.cutover_mode).toBe('parallel')
    wrapper.unmount()
  })

  it('supports visual plugin provider dropdown via fetchHTTPBackendProviders and falls back to manual inputs on error', async () => {
    const wrapper = mount(ServiceSettingsEditor, {
      attachTo: document.body,
      props: {
        mode: 'edit',
        service: BASE_WEB_SERVICE,
        agents: AGENTS
      }
    })

    // Switch backend mode to plugin_provider inside Proxy & Upstream Tuning
    await wrapper.get('[data-test="workbench-section-protocol-upstream"] .workbench-section__trigger').trigger('click')
    await wrapper.get('[data-testid="web-backend-mode"] [data-value="plugin_provider"]').trigger('click')
    await flushPromises()

    expect(mockFetchHTTPBackendProviders).toHaveBeenCalledWith('local')
    expect(wrapper.find('[data-testid="plugin-provider-select"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="plugin-provider-published-note"]').exists()).toBe(true)

    await selectBaseOption(wrapper, 'plugin-provider-select', 'accelerator-sources::default')
    expect(wrapper.vm.getInput().backends).toEqual([{
      kind: 'plugin_provider',
      plugin_provider: { instance_id: 'accelerator-sources', provider_id: 'default' }
    }])

    // Manual toggle works
    await wrapper.get('[data-testid="plugin-provider-manual-toggle"]').trigger('click')
    expect(wrapper.find('[data-testid="plugin-provider-instance-id"]').exists()).toBe(true)
    wrapper.unmount()

    // Fetch error degrades gracefully to manual inputs
    mockFetchHTTPBackendProviders.mockRejectedValueOnce(new Error('network down'))
    const fallbackWrapper = mount(ServiceSettingsEditor, {
      attachTo: document.body,
      props: {
        mode: 'edit',
        service: {
          ...BASE_WEB_SERVICE,
          backends: [{ kind: 'plugin_provider', plugin_provider: { instance_id: 'custom-1', provider_id: 'p1' } }]
        },
        agents: AGENTS
      }
    })
    await flushPromises()
    expect(fallbackWrapper.find('[data-testid="plugin-provider-error"]').exists()).toBe(true)
    expect(fallbackWrapper.find('[data-testid="plugin-provider-instance-id"]').exists()).toBe(true)
    fallbackWrapper.unmount()
  })

  it('auto-expands and focuses collapsed advanced section when invalid policy overlay JSON is submitted', async () => {
    const serviceWithPolicy = {
      ...BASE_WEB_SERVICE,
      policy_ref: { id: 'policy:official.waf:default', overlay: { mode: 'block' } }
    }
    const wrapper = mount(ServiceSettingsEditor, {
      attachTo: document.body,
      props: {
        mode: 'edit',
        service: serviceWithPolicy
      }
    })

    await wrapper.get('[data-test="workbench-section-access-security"] .workbench-section__trigger').trigger('click')
    await flushPromises()
    await wrapper.get('[data-testid="policy-ref-overlay-textarea"]').setValue('{broken json')
    // Collapse the section again, then click Save
    await wrapper.get('[data-test="workbench-section-access-security"] .workbench-section__trigger').trigger('click')
    expect(wrapper.get('[data-test="workbench-section-access-security"] .workbench-section__trigger').attributes('aria-expanded')).toBe('false')

    await wrapper.get('[data-testid="editor-save-btn"]').trigger('click')
    await flushPromises()

    expect(wrapper.vm.hasLocalValidationErrors).toBe(true)
    expect(wrapper.emitted('save')).toBeUndefined()
    expect(wrapper.get('[data-test="workbench-section-access-security"] .workbench-section__trigger').attributes('aria-expanded')).toBe('true')
    expect(document.activeElement).toBe(wrapper.get('[data-testid="policy-ref-overlay-textarea"]').element)
    wrapper.unmount()

    // Server error on policy_ref ID (without invalid overlay) focuses policy-ref-id-input
    const idErrWrapper = mount(ServiceSettingsEditor, {
      attachTo: document.body,
      props: {
        mode: 'edit',
        service: serviceWithPolicy,
        errors: { policy_ref: 'Unknown policy id' }
      }
    })
    await flushPromises()
    expect(idErrWrapper.get('[data-test="workbench-section-access-security"] .workbench-section__trigger').attributes('aria-expanded')).toBe('true')
    expect(document.activeElement).toBe(idErrWrapper.get('[data-testid="policy-ref-id-input"] input').element)
    idErrWrapper.unmount()
  })

  it('preserves unsaved edits, expanded sections, and open confirm modal when props.service refreshes with runtime-only polling changes', async () => {
    const settlingService = {
      ...BASE_WEB_SERVICE,
      status: 'pending',
      nodes: [{ agent_id: 'local', state: 'pending', applied_revision: 1, desired_revision: 2 }]
    }
    const wrapper = mount(ServiceSettingsEditor, {
      attachTo: document.body,
      props: {
        mode: 'edit',
        service: settlingService,
        agents: AGENTS
      }
    })

    // User makes unsaved edits, expands an advanced section, and opens confirm modal via domain change
    await wrapper.get('[data-testid="editor-service-name-input"] input').setValue('Emby In-Progress')
    await wrapper.get('[data-test="workbench-section-logging-meta"] .workbench-section__trigger').trigger('click')
    await wrapper.get('[data-testid="frontend-host-input"] input').setValue('new-media.example.com')
    await wrapper.get('[data-testid="editor-save-btn"]').trigger('click')
    await flushPromises()

    expect(wrapper.get('[data-test="workbench-section-logging-meta"] .workbench-section__trigger').attributes('aria-expanded')).toBe('true')
    expect(document.body.querySelector('[data-test="service-confirm-save-modal"]')).toBeTruthy()

    // Simulate 3s runtime polling delivering a new object reference with updated status/nodes only
    await wrapper.setProps({
      service: {
        ...settlingService,
        status: 'active',
        nodes: [{ agent_id: 'local', state: 'applied', applied_revision: 2, desired_revision: 2 }]
      }
    })
    await flushPromises()

    expect(wrapper.get('[data-testid="editor-service-name-input"] input').element.value).toBe('Emby In-Progress')
    expect(wrapper.get('[data-testid="frontend-host-input"] input').element.value).toBe('new-media.example.com')
    expect(wrapper.get('[data-test="workbench-section-logging-meta"] .workbench-section__trigger').attributes('aria-expanded')).toBe('true')
    expect(document.body.querySelector('[data-test="service-confirm-save-modal"]')).toBeTruthy()

    // When editable config actually changes from server (e.g. after save or switching service), draft re-initializes
    await wrapper.setProps({
      service: {
        ...settlingService,
        name: 'Emby Saved On Server'
      }
    })
    await flushPromises()
    expect(wrapper.get('[data-testid="editor-service-name-input"] input').element.value).toBe('Emby Saved On Server')
    expect(wrapper.get('[data-test="workbench-section-logging-meta"] .workbench-section__trigger').attributes('aria-expanded')).toBe('false')
    wrapper.unmount()
  })

  it('blocks edit save & confirm modal when required fields are cleared, shows missing chips, and focuses the missing field', async () => {
    const wrapper = mount(ServiceSettingsEditor, {
      attachTo: document.body,
      props: {
        mode: 'edit',
        service: BASE_WEB_SERVICE,
        agents: AGENTS
      }
    })

    // 1. Clearing backend URL blocks direct save and focuses backend input
    await wrapper.get('[data-testid="web-backend-url-0"] input').setValue('')
    await flushPromises()
    expect(wrapper.find('[data-testid="composer-incomplete"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="composer-missing-backends"]').exists()).toBe(true)

    await wrapper.get('[data-testid="editor-save-btn"]').trigger('click')
    await flushPromises()
    expect(wrapper.emitted('save')).toBeUndefined()
    expect(document.body.querySelector('[data-test="service-confirm-save-modal"]')).toBeNull()
    expect(document.activeElement).toBe(wrapper.get('[data-testid="web-backend-url-0"] input').element)

    // 2. Restore backend and clear frontend domain -> blocks confirm modal (no "→ 无" modal) and focuses domain input
    await wrapper.get('[data-testid="web-backend-url-0"] input').setValue('http://127.0.0.1:8096')
    await wrapper.get('[data-testid="frontend-host-input"] input').setValue('')
    await flushPromises()
    expect(wrapper.find('[data-testid="composer-missing-entry.frontend_url"]').exists()).toBe(true)

    await wrapper.get('[data-testid="editor-save-btn"]').trigger('click')
    await flushPromises()
    expect(wrapper.emitted('save')).toBeUndefined()
    expect(document.body.querySelector('[data-test="service-confirm-save-modal"]')).toBeNull()
    expect(document.activeElement).toBe(wrapper.get('[data-testid="frontend-host-input"] input').element)
    wrapper.unmount()

    // 3. Port service: switching to port range without end port shows missing chip and blocks save even with other edits
    const portWrapper = mount(ServiceSettingsEditor, {
      attachTo: document.body,
      props: {
        mode: 'edit',
        service: BASE_PORT_SERVICE,
        agents: AGENTS
      }
    })
    await portWrapper.get('[data-testid="wizard-port-mode-range"]').trigger('click')
    await flushPromises()
    expect(portWrapper.find('[data-testid="composer-missing-entry.listen_port_end"]').exists()).toBe(true)

    // Clicking the missing chip jumps straight to listen_port_end
    await portWrapper.get('[data-testid="composer-missing-entry.listen_port_end"]').trigger('click')
    await flushPromises()
    expect(document.activeElement).toBe(portWrapper.get('[data-testid="port-listen-port-end-input"] input').element)

    // Even when another field changes (making diff.hasChanges true), clicking Save is blocked and focuses listen_port_end
    await portWrapper.get('[data-testid="editor-service-name-input"] input').setValue('Game Range')
    await portWrapper.get('[data-testid="editor-save-btn"]').trigger('click')
    await flushPromises()
    expect(portWrapper.emitted('save')).toBeUndefined()
    expect(document.body.querySelector('[data-test="service-confirm-save-modal"]')).toBeNull()
    expect(document.activeElement).toBe(portWrapper.get('[data-testid="port-listen-port-end-input"] input').element)
    portWrapper.unmount()
  })

  it('keeps entry_agent_id and service_agent_id errors in core (not routingRelay) in multi-node mode and reveals/focuses core selectors', async () => {
    const wrapper = mount(ServiceSettingsEditor, {
      attachTo: document.body,
      props: {
        mode: 'edit',
        service: BASE_WEB_SERVICE,
        agents: AGENTS,
        errors: { entry_agent_id: 'Entry node unavailable' }
      }
    })
    await flushPromises()

    const routingSection = wrapper.get('[data-test="workbench-section-routing-relay"]')
    expect(routingSection.get('.workbench-section__trigger').attributes('aria-expanded')).toBe('false')
    expect(routingSection.classes()).not.toContain('workbench-section--error')
    expect(document.activeElement).toBe(wrapper.get('[data-testid="editor-entry-agent-select"] button').element)

    // Service agent error reveals cross-node selector in core and focuses it without opening routingRelay
    await wrapper.setProps({ errors: { service_agent_id: 'Service node unreachable' } })
    await flushPromises()
    expect(routingSection.get('.workbench-section__trigger').attributes('aria-expanded')).toBe('false')
    expect(wrapper.find('[data-testid="editor-service-agent-select"]').exists()).toBe(true)
    expect(document.activeElement).toBe(wrapper.get('[data-testid="editor-service-agent-select"] button').element)
    wrapper.unmount()
  })

  it('auto-expands sections with server errors and shows options.basic_auth error', async () => {
    const wrapper = mount(ServiceSettingsEditor, {
      props: {
        mode: 'edit',
        service: BASE_WEB_SERVICE,
        errors: { 'options.basic_auth': 'basic auth users invalid' }
      }
    })

    await flushPromises()
    const section = wrapper.get('[data-test="workbench-section-access-security"]')
    expect(section.get('.workbench-section__trigger').attributes('aria-expanded')).toBe('true')
    expect(section.text()).toContain('basic auth users invalid')
    wrapper.unmount()
  })

  it('hides node selectors on first screen in single-node environment and keeps routing reachable in advanced', async () => {
    const wrapper = mount(ServiceSettingsEditor, {
      props: {
        mode: 'edit',
        service: BASE_WEB_SERVICE,
        agents: [{ id: 'local', name: 'Local Node', status: 'online', config_blocked: '' }],
        relayListeners: RELAY_LISTENERS
      }
    })

    expect(wrapper.find('[data-testid="workbench-nodes-block"]').exists()).toBe(false)
    await wrapper.get('[data-test="workbench-section-routing-relay"] .workbench-section__trigger').trigger('click')
    expect(wrapper.find('[data-testid="workbench-adv-entry-agent-select"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="relay-obfs-switch"] button').attributes('disabled')).toBeDefined()
    wrapper.unmount()

    // Explicit path_mode='direct' on a single-online-node environment also stays hidden on first screen
    const directWrapper = mount(ServiceSettingsEditor, {
      props: {
        mode: 'edit',
        service: { ...BASE_WEB_SERVICE, routing: { path_mode: 'direct' } },
        agents: [
          { id: 'local', name: 'Local Node', status: 'online', config_blocked: '' },
          { id: 'edge-offline', name: 'Offline Node', status: 'offline', config_blocked: '' }
        ],
        relayListeners: RELAY_LISTENERS
      }
    })
    expect(directWrapper.find('[data-testid="workbench-nodes-block"]').exists()).toBe(false)
    directWrapper.unmount()
  })

  it('uses inline BaseSwitch buttons (zero hidden checkbox inputs) with zero container scroll-jump', async () => {
    const scrollContainer = document.createElement('div')
    scrollContainer.style.overflowY = 'auto'
    scrollContainer.style.height = '240px'
    document.body.appendChild(scrollContainer)

    const wrapper = mount(ServiceSettingsEditor, {
      attachTo: scrollContainer,
      props: {
        mode: 'edit',
        service: BASE_WEB_SERVICE,
        relayListeners: RELAY_LISTENERS,
        egressProfiles: EGRESS_PROFILES
      }
    })

    await wrapper.get('[data-test="workbench-section-protocol-upstream"] .workbench-section__trigger').trigger('click')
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
})

describe('ServiceSettingsEditor en-US zero-leak', () => {
  useEnglishLocale()

  it('renders web and port editors, human summary, and confirmation modal without Chinese leaks', async () => {
    const web = mount(ServiceSettingsEditor, {
      attachTo: document.body,
      props: { mode: 'edit', service: BASE_WEB_SERVICE, agents: AGENTS, relayListeners: RELAY_LISTENERS, egressProfiles: EGRESS_PROFILES }
    })
    for (const trigger of web.findAll('.workbench-section__trigger')) {
      await trigger.trigger('click')
    }
    await flushPromises()
    expect(collectLeakedChinese(web.element)).toEqual([])

    // Verify cross-node confirmation modal in en-US
    await selectBaseOption(web, 'editor-entry-agent-select', 'edge-1')
    await web.get('[data-testid="editor-toggle-changes-btn"]').trigger('click')
    expect(collectLeakedChinese(web.element)).toEqual([])
    await web.get('[data-testid="editor-save-btn"]').trigger('click')
    await flushPromises()
    expect(collectLeakedChinese(document.body)).toEqual([])
    web.unmount()

    const port = mount(ServiceSettingsEditor, {
      attachTo: document.body,
      props: { mode: 'edit', service: BASE_PORT_SERVICE, agents: AGENTS, relayListeners: RELAY_LISTENERS, egressProfiles: EGRESS_PROFILES }
    })
    for (const trigger of port.findAll('.workbench-section__trigger')) {
      await trigger.trigger('click')
    }
    await flushPromises()
    expect(collectLeakedChinese(port.element)).toEqual([])
    port.unmount()
  })
})
