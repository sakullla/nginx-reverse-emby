import { describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import ServiceSettingsEditor from './ServiceSettingsEditor.vue'
import { createEmptyDraft } from '../fields/serviceFormModel'
import { collectLeakedChinese, useEnglishLocale } from '../../../test/zeroLeak'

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

describe('ServiceSettingsEditor — R6 capability coverage', () => {
  it('collapses all sections by default and covers every web advanced capability with customized badges', async () => {
    const wrapper = mount(ServiceSettingsEditor, {
      props: {
        mode: 'edit',
        service: BASE_WEB_SERVICE,
        relayListeners: RELAY_LISTENERS,
        egressProfiles: EGRESS_PROFILES
      }
    })

    // All sections start collapsed
    const triggers = wrapper.findAll('.workbench-section__trigger')
    expect(triggers.length).toBe(6)
    for (const trigger of triggers) {
      expect(trigger.attributes('aria-expanded')).toBe('false')
    }

    // 1. Access & Security: Basic Auth, Security Headers, Trusted Proxy Ranges, WASM Policy Ref
    await wrapper.get('[data-test="editor-section-access-security"] .workbench-section__trigger').trigger('click')
    await wrapper.get('[data-testid="basic-auth-switch"] button').trigger('click')
    await wrapper.get('[data-testid="basic-auth-realm"] input').setValue('Ops Area')
    await wrapper.get('[data-testid="add-basic-auth-user"]').trigger('click')
    await wrapper.get('[data-testid="basic-auth-user-0"] input').setValue('admin')
    await wrapper.get('[data-testid="basic-auth-pass-0"] input').setValue('secret123')
    await wrapper.get('[data-testid="sec-preset-strict"]').trigger('click')
    await wrapper.get('[data-testid="trusted-proxy-ranges"]').setValue('10.0.0.0/8\n192.168.0.0/16')
    await wrapper.get('[data-testid="policy-ref-id-input"] input').setValue('policy:official.waf:default')
    await wrapper.get('[data-testid="policy-ref-overlay-textarea"]').setValue('{"mode":"block"}')
    expect(wrapper.get('[data-test="editor-section-access-security"]').find('[data-test="workbench-section-configured"]').exists()).toBe(true)

    // 2. Headers & CORS: custom request headers, response headers, CORS
    await wrapper.get('[data-test="editor-section-headers-cors"] .workbench-section__trigger').trigger('click')
    await wrapper.get('[data-testid="add-request-header"]').trigger('click')
    await wrapper.get('[data-testid="custom-header-name-0"] input').setValue('X-Tenant')
    await wrapper.get('[data-testid="custom-header-value-0"] input').setValue('alpha')
    await wrapper.get('[data-testid="add-response-header"]').trigger('click')
    await wrapper.get('[data-testid="response-header-name-0"] input').setValue('X-Powered-By')
    await wrapper.get('[data-testid="response-header-value-0"] input').setValue('NRE')
    await wrapper.get('[data-testid="cors-enable-switch"] button').trigger('click')
    await wrapper.get('[data-testid="cors-allow-origins"]').setValue('https://app.example.com')
    await wrapper.get('[data-testid="cors-allow-credentials"] button').trigger('click')
    expect(wrapper.get('[data-test="editor-section-headers-cors"]').find('[data-test="workbench-section-configured"]').exists()).toBe(true)

    // 3. Protocol & Perf: redirect, HTTP/3, rillight, proxy_redirect, pass_proxy_headers, user_agent
    expect(wrapper.get('[data-test="editor-section-protocol-perf"]').find('[data-test="workbench-section-configured"]').exists()).toBe(false)
    await wrapper.get('[data-test="editor-section-protocol-perf"] .workbench-section__trigger').trigger('click')
    expect(wrapper.get('[data-testid="pass-proxy-headers-switch"] button').attributes('aria-checked')).toBe('false')
    await wrapper.get('[data-testid="redirect-http-switch"] button').trigger('click')
    await wrapper.get('[data-testid="http3-mode-segmented"] [data-value="on"]').trigger('click')
    await wrapper.get('[data-testid="rillight-switch"] button').trigger('click')
    await wrapper.get('[data-testid="proxy-redirect-switch"] button').trigger('click')
    await wrapper.get('[data-testid="pass-proxy-headers-switch"] button').trigger('click')
    expect(wrapper.get('[data-testid="pass-proxy-headers-switch"] button').attributes('aria-checked')).toBe('true')
    await wrapper.get('[data-testid="user-agent-input"] input').setValue('Emby/4.8.0')
    expect(wrapper.get('[data-test="editor-section-protocol-perf"]').find('[data-test="workbench-section-configured"]').exists()).toBe(true)

    // 4. Upstream & Timeouts: multi-backends, upstream TLS, timeouts
    await wrapper.get('[data-test="editor-section-upstream-timeouts"] .workbench-section__trigger').trigger('click')
    await wrapper.get('[data-testid="add-web-backend"]').trigger('click')
    await wrapper.get('[data-testid="web-backend-url-1"] input').setValue('http://127.0.0.2:8096')
    await wrapper.get('[data-testid="upstream-tls-insecure-switch"] button').trigger('click')
    await wrapper.get('[data-testid="upstream-tls-server-name"] input').setValue('origin.internal')
    await wrapper.get('[data-testid="timeout-dial-ms"] input').setValue('4000')
    await wrapper.get('[data-testid="timeout-tls-ms"] input').setValue('5000')
    await wrapper.get('[data-testid="timeout-response-header-ms"] input').setValue('15000')
    expect(wrapper.get('[data-test="editor-section-upstream-timeouts"]').find('[data-test="workbench-section-configured"]').exists()).toBe(true)

    // 5. Routing & Relay: custom multi-hop relay layers, obfs, egress profile
    await wrapper.get('[data-test="editor-section-routing-relay"] .workbench-section__trigger').trigger('click')
    await wrapper.get('[data-testid="routing-path-mode"] [data-value="custom"]').trigger('click')
    await wrapper.get('[data-testid="add-relay-layer"]').trigger('click')
    await wrapper.get('[data-testid="relay-layer-manual-0"] input').setValue('1')
    await wrapper.get('[data-testid="relay-layer-add-btn-0"]').trigger('click')
    await wrapper.get('[data-testid="add-relay-layer"]').trigger('click')
    await wrapper.get('[data-testid="relay-layer-manual-1"] input').setValue('2')
    await wrapper.get('[data-testid="relay-layer-add-btn-1"]').trigger('click')
    await wrapper.get('[data-testid="relay-obfs-switch"] button').trigger('click')
    // Egress profile
    wrapper.vm.draft.egress_profile_id = '5'
    await wrapper.vm.$nextTick()
    expect(wrapper.get('[data-test="editor-section-routing-relay"]').find('[data-test="workbench-section-configured"]').exists()).toBe(true)

    // 6. Logging & Meta: access log, tags, preserved legacy_unmapped
    await wrapper.get('[data-test="editor-section-logging-meta"] .workbench-section__trigger').trigger('click')
    await wrapper.get('[data-testid="access-log-segmented"] [data-value="off"]').trigger('click')
    await wrapper.get('[data-testid="service-tags-input"] input').setValue('media, prod')
    expect(wrapper.find('[data-testid="legacy-unmapped-callout"]').exists()).toBe(true)

    // Open diff modal: same-node entry change (redirect/http3) shows atomic update notice and hides cutover picker
    await wrapper.get('[data-testid="editor-review-diff-btn"]').trigger('click')
    const diffTable = document.body.querySelector('[data-testid="service-diff-table"]')
    expect(diffTable).toBeTruthy()
    expect(diffTable.textContent).toContain('options.basic_auth')
    expect(diffTable.textContent).toContain('options.cors')
    expect(diffTable.textContent).toContain('routing')
    expect(document.body.querySelector('[data-testid="diff-same-node-entry-notice"]')).toBeTruthy()
    expect(document.body.querySelector('[data-testid="diff-cutover-picker"]')).toBeNull()

    document.body.querySelector('[data-testid="confirm-diff-save"]').click()
    await wrapper.vm.$nextTick()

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

  it('covers every port advanced capability (multi-backend, port range, SNI, proxy auth, PROXY Protocol, relay, egress, policy, logging)', async () => {
    const wrapper = mount(ServiceSettingsEditor, {
      props: {
        mode: 'edit',
        service: BASE_PORT_SERVICE,
        relayListeners: RELAY_LISTENERS,
        egressProfiles: EGRESS_PROFILES
      }
    })

    // Port range & backends live in the always-visible Common section
    const common = wrapper.get('[data-test="editor-section-basics"]')
    expect(wrapper.find('[data-test="editor-section-port-entry-mode"]').exists()).toBe(false)
    expect(wrapper.find('[data-test="editor-section-port-backends"]').exists()).toBe(false)
    await common.get('[data-testid="port-range-switch"] button').trigger('click')
    await common.get('[data-testid="port-listen-port-end-input"] input').setValue('25600')
    await common.get('[data-testid="add-port-backend"]').trigger('click')
    await wrapper.get('[data-testid="port-backend-host-1"] input').setValue('10.0.0.9')
    await wrapper.get('[data-testid="port-backend-port-1"] input').setValue('25565')

    // PROXY Protocol
    await wrapper.get('[data-test="editor-section-proxy-protocol"] .workbench-section__trigger').trigger('click')
    await wrapper.get('[data-testid="pp-decode-switch"] button').trigger('click')
    await wrapper.get('[data-testid="pp-send-switch"] button').trigger('click')
    await wrapper.get('[data-testid="pp-trusted-peers"]').setValue('10.0.0.0/8')
    expect(wrapper.get('[data-test="editor-section-proxy-protocol"]').find('[data-test="workbench-section-configured"]').exists()).toBe(true)

    // Policy & logging
    await wrapper.get('[data-test="editor-section-logging-meta"] .workbench-section__trigger').trigger('click')
    await wrapper.get('[data-testid="policy-ref-id-input"] input').setValue('policy:official.ip:default')
    await wrapper.get('[data-testid="access-log-segmented"] [data-value="on"]').trigger('click')

    // Relay & egress
    await wrapper.get('[data-test="editor-section-routing-relay"] .workbench-section__trigger').trigger('click')
    await wrapper.get('[data-testid="routing-path-mode"] [data-value="custom"]').trigger('click')
    await wrapper.get('[data-testid="add-relay-layer"]').trigger('click')
    await wrapper.get('[data-testid="relay-layer-manual-0"] input').setValue('1')
    await wrapper.get('[data-testid="relay-layer-add-btn-0"]').trigger('click')
    await wrapper.get('[data-testid="relay-obfs-switch"] button').trigger('click')
    wrapper.vm.draft.egress_profile_id = '5'
    await wrapper.vm.$nextTick()

    const input = wrapper.vm.getInput()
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

  it('flags meta-only edits (tags only) in diff modal without entry cutover picker', async () => {
    const wrapper = mount(ServiceSettingsEditor, {
      props: {
        mode: 'edit',
        service: BASE_WEB_SERVICE
      }
    })

    await wrapper.get('[data-test="editor-section-logging-meta"] .workbench-section__trigger').trigger('click')
    await wrapper.get('[data-testid="service-tags-input"] input').setValue('media')
    await wrapper.get('[data-testid="editor-review-diff-btn"]').trigger('click')

    expect(document.body.querySelector('[data-testid="diff-meta-only-notice"]')).toBeTruthy()
    expect(document.body.querySelector('[data-testid="diff-cutover-picker"]')).toBeNull()

    document.body.querySelector('[data-testid="confirm-diff-save"]').click()
    await wrapper.vm.$nextTick()
    const saved = wrapper.emitted('save')?.[0]?.[0]
    expect(saved.isMetaOnly).toBe(true)
    expect(saved.patch).toEqual({ name: 'Emby', tags: ['media'] })
    wrapper.unmount()
  })

  it('exposes name/entry_agent_id/service_agent_id in edit mode and gates cutover picker on entry_agent_id change', async () => {
    const wrapper = mount(ServiceSettingsEditor, {
      props: {
        mode: 'edit',
        service: BASE_WEB_SERVICE,
        agents: AGENTS
      }
    })

    // Rename only -> meta-only patch, no cutover picker
    await wrapper.get('[data-testid="editor-service-name-input"] input').setValue('Emby Renamed')
    await wrapper.get('[data-testid="editor-review-diff-btn"]').trigger('click')
    expect(document.body.querySelector('[data-testid="diff-meta-only-notice"]')).toBeTruthy()
    expect(document.body.querySelector('[data-testid="diff-cutover-picker"]')).toBeNull()
    document.body.querySelector('[data-testid="confirm-diff-save"]').click()
    await wrapper.vm.$nextTick()
    expect(wrapper.emitted('save')?.[0]?.[0]).toMatchObject({
      isMetaOnly: true,
      patch: { name: 'Emby Renamed', tags: [] }
    })

    // Move entry_agent_id from local -> edge-1 and set service_agent_id -> shows cutover picker and emits cutover_mode
    await selectBaseOption(wrapper, 'editor-entry-agent-select', 'edge-1')
    await selectBaseOption(wrapper, 'editor-service-agent-select', 'local')
    await wrapper.get('[data-testid="editor-review-diff-btn"]').trigger('click')

    expect(document.body.querySelector('[data-testid="diff-entry-change-notice"]')).toBeTruthy()
    const parallelRadio = document.body.querySelector('[data-testid="cutover-parallel-radio"]')
    expect(parallelRadio).toBeTruthy()
    parallelRadio.click()
    await wrapper.vm.$nextTick()

    document.body.querySelector('[data-testid="confirm-diff-save"]').click()
    await wrapper.vm.$nextTick()

    const moved = wrapper.emitted('save')?.[1]?.[0]
    expect(moved.isMetaOnly).toBe(false)
    expect(moved.input.entry_agent_id).toBe('edge-1')
    expect(moved.input.service_agent_id).toBe('local')
    expect(moved.input.cutover_mode).toBe('parallel')
    wrapper.unmount()
  })

  it('blocks opening diff modal and saving when policy_ref overlay JSON is invalid', async () => {
    const serviceWithPolicy = {
      ...BASE_WEB_SERVICE,
      policy_ref: { id: 'policy:official.waf:default', overlay: { mode: 'block' } }
    }
    const wrapper = mount(ServiceSettingsEditor, {
      props: {
        mode: 'edit',
        service: serviceWithPolicy
      }
    })

    await wrapper.get('[data-test="editor-section-access-security"] .workbench-section__trigger').trigger('click')
    await wrapper.get('[data-testid="policy-ref-overlay-textarea"]').setValue('{broken json')
    await wrapper.vm.$nextTick()

    const reviewBtn = wrapper.get('[data-testid="editor-review-diff-btn"]')
    expect(reviewBtn.attributes('disabled')).toBeDefined()
    expect(wrapper.vm.hasLocalValidationErrors).toBe(true)

    await reviewBtn.trigger('click')
    expect(document.body.querySelector('[data-testid="service-diff-table"]')).toBeNull()
    expect(wrapper.emitted('save')).toBeUndefined()
    wrapper.unmount()
  })

  it('auto-expands sections with errors and shows options.basic_auth error even when basic_auth is disabled', async () => {
    const wrapper = mount(ServiceSettingsEditor, {
      props: {
        mode: 'edit',
        service: BASE_WEB_SERVICE,
        errors: { 'options.basic_auth': 'basic auth users invalid' }
      }
    })

    const section = wrapper.get('[data-test="editor-section-access-security"]')
    expect(section.get('.workbench-section__trigger').attributes('aria-expanded')).toBe('true')
    expect(section.text()).toContain('basic auth users invalid')
    wrapper.unmount()
  })

  it('disables relay_obfs switch when path_mode is auto', async () => {
    const wrapper = mount(ServiceSettingsEditor, {
      props: {
        mode: 'edit',
        service: BASE_WEB_SERVICE,
        relayListeners: RELAY_LISTENERS
      }
    })

    await wrapper.get('[data-test="editor-section-routing-relay"] .workbench-section__trigger').trigger('click')
    const obfsBtn = wrapper.get('[data-testid="relay-obfs-switch"] button')
    expect(obfsBtn.attributes('disabled')).toBeDefined()
    wrapper.unmount()
  })

  it('uses inline BaseSwitch buttons (no hidden checkbox inputs) and causes zero container scroll-jump when toggling tuning switches', async () => {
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

    await wrapper.get('[data-test="editor-section-protocol-perf"] .workbench-section__trigger').trigger('click')

    // Zero hidden checkbox inputs anywhere inside the editor (root cause of legacy drawer scroll-jump)
    expect(wrapper.findAll('input[type="checkbox"]').length).toBe(0)

    const scrollIntoViewSpy = vi.fn()
    const origScrollIntoView = Element.prototype.scrollIntoView
    Element.prototype.scrollIntoView = scrollIntoViewSpy

    try {
      scrollContainer.scrollTop = 320
      const switches = ['rillight-switch', 'proxy-redirect-switch', 'pass-proxy-headers-switch']
      for (const testId of switches) {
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

describe('ServiceSettingsEditor — Common + Advanced layout', () => {
  it('shows name, nodes, address, backends, load balancing and redirect in the Common section with advanced sections collapsed', async () => {
    const wrapper = mount(ServiceSettingsEditor, {
      attachTo: document.body,
      props: { mode: 'edit', service: BASE_WEB_SERVICE, agents: AGENTS }
    })
    const common = wrapper.get('[data-test="editor-section-basics"]')
    for (const testId of [
      'editor-service-name-input',
      'editor-entry-agent-select',
      'editor-service-agent-select',
      'frontend-host-input',
      'redirect-http-switch',
      'web-backend-url-0',
      'web-backend-mode',
      'load-balancing-select'
    ]) {
      expect(common.find(`[data-testid="${testId}"]`).exists(), testId).toBe(true)
    }
    // HTTP/3 stays in the advanced protocol section
    expect(common.find('[data-testid="http3-mode-segmented"]').exists()).toBe(false)
    for (const trigger of wrapper.findAll('.workbench-section__trigger')) {
      expect(trigger.attributes('aria-expanded')).toBe('false')
    }
    // Save bar is pinned at the bottom of the editor
    expect(wrapper.get('[data-testid="editor-footer"]').classes()).toContain('svc-editor__footer')
    wrapper.unmount()
  })

  it('offers anchor navigation and a section picker that open the target section and mark customized sections', async () => {
    const wrapper = mount(ServiceSettingsEditor, {
      attachTo: document.body,
      props: {
        mode: 'edit',
        service: { ...BASE_WEB_SERVICE, options: { ...BASE_WEB_SERVICE.options, basic_auth: { enabled: true, realm: 'Ops', users: [{ username: 'ops' }] } } },
        agents: AGENTS
      }
    })
    const nav = wrapper.get('[data-testid="editor-anchor-nav"]')
    const ids = nav.findAll('button').map((item) => item.attributes('data-testid'))
    expect(ids).toEqual([
      'editor-nav-basics',
      'editor-nav-access-security',
      'editor-nav-headers-cors',
      'editor-nav-protocol-perf',
      'editor-nav-upstream-timeouts',
      'editor-nav-routing-relay',
      'editor-nav-logging-meta'
    ])
    // Customized marker in the navigation
    expect(nav.get('[data-testid="editor-nav-access-security"]').find('.svc-editor__nav-dot').exists()).toBe(true)
    expect(nav.get('[data-testid="editor-nav-headers-cors"]').find('.svc-editor__nav-dot').exists()).toBe(false)

    await nav.get('[data-testid="editor-nav-headers-cors"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-test="editor-section-headers-cors"] .workbench-section__trigger').attributes('aria-expanded')).toBe('true')
    expect(nav.get('[data-testid="editor-nav-headers-cors"]').attributes('aria-current')).toBe('true')

    await selectBaseOption(wrapper, 'editor-section-select', 'routing-relay')
    await flushPromises()
    expect(wrapper.get('[data-test="editor-section-routing-relay"] .workbench-section__trigger').attributes('aria-expanded')).toBe('true')
    wrapper.unmount()
  })

  it('renders only the advanced sections in embedded (publisher) mode', async () => {
    const draft = createEmptyDraft('web', { entryAgentId: 'local' })
    const wrapper = mount(ServiceSettingsEditor, { props: { mode: 'embedded', draft } })
    expect(wrapper.find('[data-test="editor-section-basics"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="editor-anchor-nav"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="editor-footer"]').exists()).toBe(false)
    // Routing lives in the publisher's nodes section; tags in its "More options".
    expect(wrapper.find('[data-test="editor-section-routing-relay"]').exists()).toBe(false)
    await wrapper.get('[data-test="editor-section-logging-meta"] .workbench-section__trigger').trigger('click')
    expect(wrapper.find('[data-testid="service-tags-input"]').exists()).toBe(false)
    // Backend mode and load balancing without a second backend list
    await wrapper.get('[data-test="editor-section-upstream-timeouts"] .workbench-section__trigger').trigger('click')
    expect(wrapper.find('[data-testid="load-balancing-select"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="web-backend-mode"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="web-backend-url-0"]').exists()).toBe(false)
    wrapper.unmount()
  })
})

describe('ServiceSettingsEditor en-US zero-leak', () => {
  useEnglishLocale()

  it('renders web and port editors and diff modal without Chinese leaks', async () => {
    const web = mount(ServiceSettingsEditor, {
      props: { mode: 'edit', service: BASE_WEB_SERVICE, agents: AGENTS, relayListeners: RELAY_LISTENERS, egressProfiles: EGRESS_PROFILES }
    })
    for (const trigger of web.findAll('.workbench-section__trigger')) {
      await trigger.trigger('click')
    }
    expect(collectLeakedChinese(web.element)).toEqual([])

    // Verify cross-node cutover diff modal in en-US
    await selectBaseOption(web, 'editor-entry-agent-select', 'edge-1')
    await web.get('[data-testid="editor-review-diff-btn"]').trigger('click')
    expect(collectLeakedChinese(document.body)).toEqual([])
    web.unmount()

    const port = mount(ServiceSettingsEditor, {
      props: { mode: 'edit', service: BASE_PORT_SERVICE, agents: AGENTS, relayListeners: RELAY_LISTENERS, egressProfiles: EGRESS_PROFILES }
    })
    for (const trigger of port.findAll('.workbench-section__trigger')) {
      await trigger.trigger('click')
    }
    expect(collectLeakedChinese(port.element)).toEqual([])
    port.unmount()
  })
})
