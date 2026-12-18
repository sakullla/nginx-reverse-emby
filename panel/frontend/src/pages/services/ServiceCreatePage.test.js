import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { ref } from 'vue'
import { createMemoryHistory, createRouter } from 'vue-router'
import ServiceCreatePage from './ServiceCreatePage.vue'
import { LAST_ENTRY_AGENT_KEY, PREVIEW_DEBOUNCE_MS } from '../../components/service/composer'
import { collectLeakedChinese, useEnglishLocale } from '../../test/zeroLeak'

const DEFAULT_AGENTS = [
  { id: 'local', name: 'Local Node', status: 'online', config_blocked: '' },
  { id: 'edge-1', name: 'Edge HK', status: 'online', config_blocked: '' },
  { id: 'edge-old', name: 'Legacy Edge', status: 'online', config_blocked: 'needs_upgrade' }
]

const mockAgents = ref([...DEFAULT_AGENTS])
const mockPreviewMutateAsync = vi.fn()
const mockCreateMutateAsync = vi.fn()
const mockLiveService = ref(null)

vi.mock('../../hooks/useAgents', () => ({
  useAgents: () => ({ data: mockAgents })
}))

vi.mock('../../hooks/useRelayListeners', () => ({
  useAllRelayListeners: () => ({
    data: ref([
      { id: 1, name: 'hk-relay', agent_id: 'edge-1', listen_port: 40001, public_host: 'hk.example.com', enabled: true }
    ])
  })
}))

vi.mock('../../hooks/useEgressProfiles', () => ({
  useEgressProfiles: () => ({
    data: ref([
      { id: 7, name: 'Corp Socks', type: 'socks', enabled: true }
    ])
  })
}))

vi.mock('../../hooks/useServices', () => ({
  useServicePreview: () => ({ mutateAsync: mockPreviewMutateAsync }),
  useCreateService: () => ({ mutateAsync: mockCreateMutateAsync }),
  useService: () => ({ data: mockLiveService })
}))

const DIRECT_PLAN = {
  path: { requested: 'auto', mode: 'direct', determined: true, summary: 'local → backend', entry_agent_id: 'local', service_agent_id: 'local', dial_agent_id: 'local' },
  warnings: []
}

const mounted = []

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
  const wrapper = mount(ServiceCreatePage, {
    attachTo: document.body,
    global: { plugins: [router] }
  })
  mounted.push(wrapper)
  await flushPromises()
  return { wrapper, router }
}

async function settlePreview() {
  await flushPromises()
  vi.advanceTimersByTime(PREVIEW_DEBOUNCE_MS)
  await flushPromises()
}

async function selectBaseOption(wrapper, testId, value) {
  await wrapper.get(`[data-testid="${testId}"] .base-select__trigger`).trigger('click')
  const option = document.body.querySelector(`.base-select__list [role="option"][data-value="${value}"]`)
  expect(option, `option ${value} in ${testId}`).toBeTruthy()
  option.click()
  await flushPromises()
}

async function openMore(wrapper) {
  if (!wrapper.find('[data-testid="wizard-advanced-panel"]').exists()) {
    await wrapper.get('[data-testid="composer-more-toggle"]').trigger('click')
  }
}

function submitButton(wrapper) {
  return wrapper.get('[data-testid="wizard-submit-btn"]')
}

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
  localStorage.clear()
  mockAgents.value = [...DEFAULT_AGENTS]
  mockPreviewMutateAsync.mockReset()
  mockCreateMutateAsync.mockReset()
  mockLiveService.value = null
})

afterEach(() => {
  while (mounted.length) mounted.pop().unmount()
  document.body.innerHTML = ''
  vi.useRealTimers()
})

describe('ServiceCreatePage single-page publisher', () => {
  it('publishes a website on one page: template + domain, automatic preview, live summary, one click and the result', async () => {
    mockPreviewMutateAsync.mockResolvedValue({
      valid: true,
      errors: [],
      plan: {
        ...DIRECT_PLAN,
        listener: null,
        certificate: { action: 'issue', domain: 'media.example.com', issuer_mode: 'local_http01', state: 'pending' }
      }
    })
    mockCreateMutateAsync.mockResolvedValue({
      service: {
        id: 42,
        kind: 'web',
        name: 'media.example.com',
        status: 'pending',
        entry_agent_id: 'local',
        entry: { frontend_url: 'https://media.example.com' },
        nodes: [{ agent_id: 'local', name: 'Local Node', roles: ['entry'], state: 'pending' }]
      },
      service_operation: { id: 'op-42', kind: 'service', agents: [{ agent_id: 'local', desired_revision: 5 }] }
    })

    const { wrapper } = await mountPage()

    // Every section is on the same page; nothing to step through.
    for (const section of ['type', 'target', 'nodes', 'more']) {
      expect(wrapper.find(`[data-composer-section="${section}"]`).exists()).toBe(true)
    }
    expect(submitButton(wrapper).attributes('disabled')).toBeDefined()
    expect(wrapper.find('[data-testid="composer-incomplete"]').exists()).toBe(true)

    await wrapper.get('[data-testid="wizard-template-webEmby"]').trigger('click')
    expect(wrapper.get('[data-testid="web-backend-url-0"] input').element.value).toBe('http://127.0.0.1:8096')
    await wrapper.get('[data-testid="frontend-host-input"] input').setValue('media.example.com')

    // Not before the debounce elapses
    await flushPromises()
    expect(mockPreviewMutateAsync).not.toHaveBeenCalled()
    await settlePreview()
    expect(mockPreviewMutateAsync).toHaveBeenCalledTimes(1)
    const previewInput = mockPreviewMutateAsync.mock.calls[0][0].input
    expect(previewInput.entry_agent_id).toBe('local')
    expect(previewInput.entry.frontend_url).toBe('https://media.example.com')

    // Live summary: address, path, certificate handling, ready state
    expect(wrapper.get('[data-testid="composer-summary-address"]').text()).toBe('https://media.example.com')
    expect(wrapper.get('[data-testid="confirm-path-card"]').text()).toContain('local → backend')
    expect(wrapper.get('[data-testid="composer-path-mode"]').text()).toBe('直连')
    expect(wrapper.get('[data-testid="confirm-certificate-card"]').text()).toContain('media.example.com')
    expect(wrapper.get('[data-testid="confirm-certificate-card"]').text()).toContain('local_http01')
    expect(wrapper.find('[data-testid="wizard-preview-ready"]').exists()).toBe(true)

    // pass_proxy_headers stays off by default in the advanced editor
    await openMore(wrapper)
    await wrapper.get('[data-test="editor-section-protocol-perf"] .workbench-section__trigger').trigger('click')
    expect(wrapper.get('[data-testid="pass-proxy-headers-switch"] button').attributes('aria-checked')).toBe('false')

    expect(submitButton(wrapper).attributes('disabled')).toBeUndefined()
    await submitButton(wrapper).trigger('click')
    await flushPromises()

    expect(mockCreateMutateAsync).toHaveBeenCalledTimes(1)
    const call = mockCreateMutateAsync.mock.calls[0][0]
    expect(call.idempotencyKey).toBeTruthy()
    expect(call.input.kind).toBe('web')
    expect(call.input.entry_agent_id).toBe('local')
    expect(call.input.entry.frontend_url).toBe('https://media.example.com')
    expect(call.input.entry.redirect_http_to_https).toBe(true)
    expect(call.input.options.pass_proxy_headers).toBe(false)
    expect(call.input.backends).toEqual([{ url: 'http://127.0.0.1:8096' }])

    // Same page shows progress and next steps
    expect(wrapper.find('[data-testid="wizard-step-progress"]').exists()).toBe(true)
    expect(wrapper.text()).toContain('#42')
    expect(wrapper.get('[data-testid="wizard-verify-command"]').text()).toContain('curl -I https://media.example.com')
    expect(wrapper.find('[data-testid="wizard-firewall-tip"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="wizard-view-service"]').exists()).toBe(true)
    expect(localStorage.getItem(LAST_ENTRY_AGENT_KEY)).toBe('local')
  })

  it('shows which node reaches the backend and the Relay listener when entry and service nodes differ', async () => {
    mockPreviewMutateAsync.mockResolvedValue({
      valid: true,
      errors: [],
      plan: {
        path: {
          requested: 'auto',
          mode: 'relay',
          determined: true,
          summary: 'edge-1 → relay(local) → backend',
          entry_agent_id: 'edge-1',
          service_agent_id: 'local',
          dial_agent_id: 'local'
        },
        listener: { action: 'create', agent_id: 'local', listen_port: 40009, public_host: 'local.nodes.example.com', shared: false },
        certificate: null,
        warnings: []
      }
    })

    const { wrapper } = await mountPage()
    expect(wrapper.get('[data-testid="composer-nodes-summary"]').text()).toContain('Local Node')
    await wrapper.get('[data-testid="composer-nodes-toggle"]').trigger('click')
    await selectBaseOption(wrapper, 'wizard-entry-agent-select', 'edge-1')
    await selectBaseOption(wrapper, 'wizard-service-agent-select', 'local')
    expect(wrapper.get('[data-testid="composer-nodes-summary"]').text()).toContain('Edge HK')
    expect(wrapper.get('[data-testid="composer-nodes-summary"]').text()).toContain('Local Node')

    await wrapper.get('[data-testid="web-backend-url-0"] input').setValue('http://192.168.1.50:8080')
    await wrapper.get('[data-testid="frontend-host-input"] input').setValue('nas.example.com')
    await settlePreview()

    const input = mockPreviewMutateAsync.mock.calls.at(-1)[0].input
    expect(input.entry_agent_id).toBe('edge-1')
    expect(input.service_agent_id).toBe('local')
    expect(wrapper.get('[data-testid="composer-path-mode"]').text()).toBe('Relay')
    expect(wrapper.get('[data-testid="confirm-path-card"]').text()).toContain('edge-1 → relay(local) → backend')
    expect(wrapper.get('[data-testid="confirm-path-card"]').text()).toContain('Local Node')
    expect(wrapper.get('[data-testid="confirm-listener-card"]').text()).toContain('local.nodes.example.com:40009')
  })

  it('completes port forwarding for TCP single port, port range, TLS SNI on 443 and an authenticated proxy entry', async () => {
    const scenarios = [
      {
        name: 'single TCP port',
        template: 'portGameTcp',
        setup: async () => {},
        assertInput: (input) => {
          expect(input.kind).toBe('port')
          expect(input.entry.protocol).toBe('tcp')
          expect(input.entry.listen_mode).toBe('tcp')
          expect(input.entry.listen_port).toBe(25565)
          expect(input.backends).toEqual([{ host: '127.0.0.1', port: 25565 }])
        }
      },
      {
        name: 'port range',
        template: 'portRange',
        setup: async (wrapper) => {
          await wrapper.get('[data-testid="port-listen-port-input"] input').setValue('31000')
          await wrapper.get('[data-testid="port-listen-port-end-input"] input').setValue('31050')
        },
        assertInput: (input) => {
          expect(input.entry.listen_port).toBe(31000)
          expect(input.entry.listen_port_end).toBe(31050)
          expect(input.entry.backend_port_mode).toBe('offset')
        }
      },
      {
        name: 'tls_sni',
        template: 'portTlsSni',
        setup: async (wrapper) => {
          await wrapper.get('[data-testid="sni-hosts-textarea"]').setValue('stream.example.com\n*.media.example.com')
          await wrapper.get('[data-testid="sni-default-switch"] button').trigger('click')
        },
        assertInput: (input) => {
          expect(input.entry.listen_mode).toBe('tls_sni')
          expect(input.entry.listen_port).toBe(443)
          expect(input.entry.sni_hosts).toEqual(['stream.example.com', '*.media.example.com'])
          expect(input.entry.sni_default).toBe(true)
        }
      },
      {
        name: 'proxy entry with auth',
        template: 'portProxy',
        setup: async (wrapper) => {
          await wrapper.get('[data-testid="proxy-auth-username"] input').setValue('ops-proxy')
          await wrapper.get('[data-testid="proxy-auth-password"] input').setValue('s3cr3t!')
        },
        assertInput: (input) => {
          expect(input.entry.listen_mode).toBe('proxy')
          expect(input.entry.listen_port).toBe(1080)
          expect(input.backends).toEqual([])
          expect(input.entry.proxy_entry_auth).toEqual({ enabled: true, username: 'ops-proxy', password: 's3cr3t!' })
        }
      }
    ]

    for (const scenario of scenarios) {
      mockPreviewMutateAsync.mockReset()
      mockCreateMutateAsync.mockReset()
      mockPreviewMutateAsync.mockResolvedValue({ valid: true, errors: [], plan: DIRECT_PLAN })
      mockCreateMutateAsync.mockResolvedValue({
        service: { id: 99, kind: 'port', status: 'pending', entry: { protocol: 'tcp', listen_port: 1080 }, nodes: [] }
      })

      const { wrapper } = await mountPage()
      await wrapper.get('[data-testid="wizard-kind-port"]').trigger('click')
      await wrapper.get(`[data-testid="wizard-template-${scenario.template}"]`).trigger('click')
      await scenario.setup(wrapper)
      await settlePreview()
      expect(submitButton(wrapper).attributes('disabled'), scenario.name).toBeUndefined()
      await submitButton(wrapper).trigger('click')
      await flushPromises()

      expect(mockCreateMutateAsync, scenario.name).toHaveBeenCalledTimes(1)
      scenario.assertInput(mockCreateMutateAsync.mock.calls[0][0].input)
      expect(wrapper.find('[data-testid="wizard-port-verify-tip"]').exists(), scenario.name).toBe(true)
      wrapper.unmount()
      mounted.pop()
    }
  })

  it('keeps the existing port constraints: range cap, UDP cannot use TLS SNI, proxy auth needs a username', async () => {
    const { wrapper } = await mountPage('/services/new?kind=port')

    // Port range above 1000 ports
    await wrapper.get('[data-testid="wizard-port-mode-range"]').trigger('click')
    await wrapper.get('[data-testid="port-listen-port-input"] input').setValue('30000')
    await wrapper.get('[data-testid="port-listen-port-end-input"] input').setValue('31500')
    await wrapper.get('[data-testid="port-backend-host-0"] input').setValue('127.0.0.1')
    await wrapper.get('[data-testid="port-backend-port-0"] input').setValue('30000')
    expect(wrapper.text()).toContain('范围不超过 1000 个端口')
    expect(wrapper.find('[data-testid="fix-error-entry.listen_port_end"]').exists()).toBe(true)

    // TLS SNI forces TCP; switching to UDP afterwards is rejected
    await wrapper.get('[data-testid="wizard-port-mode-tlsSni"]').trigger('click')
    await wrapper.get('[data-testid="port-protocol-segmented"] [data-value="udp"]').trigger('click')
    expect(wrapper.text()).toContain('UDP 不支持 TLS 按域名分流')

    // Proxy entry with auth enabled but no username
    await wrapper.get('[data-testid="wizard-port-mode-proxy"]').trigger('click')
    await wrapper.get('[data-testid="port-protocol-segmented"] [data-value="tcp"]').trigger('click')
    await wrapper.get('[data-testid="proxy-auth-switch"] button').trigger('click')
    expect(wrapper.text()).toContain('启用代理认证时必须填写用户名')

    await settlePreview()
    expect(mockPreviewMutateAsync).not.toHaveBeenCalled()
    expect(submitButton(wrapper).attributes('disabled')).toBeDefined()
  })

  it('shows field errors in place, keeps other inputs, and returns to the form on a server conflict', async () => {
    const conflictError = new Error('media.example.com is already published on local')
    conflictError.fieldErrors = { 'entry.frontend_url': 'media.example.com is already published on local' }
    conflictError.fields = [{ field: 'entry.frontend_url', message: 'media.example.com is already published on local' }]
    mockPreviewMutateAsync.mockResolvedValue({ valid: true, errors: [], plan: DIRECT_PLAN })
    mockCreateMutateAsync.mockRejectedValueOnce(conflictError)

    const { wrapper } = await mountPage()

    // Invalid backend URL: inline error, no preview
    await wrapper.get('[data-testid="web-backend-url-0"] input').setValue('not-a-url')
    await wrapper.get('[data-testid="frontend-host-input"] input').setValue('media.example.com')
    await settlePreview()
    expect(wrapper.get('[data-composer-section="target"]').text()).toContain('http://')
    expect(wrapper.find('[data-testid="composer-local-errors"]').exists()).toBe(true)
    expect(mockPreviewMutateAsync).not.toHaveBeenCalled()

    await wrapper.get('[data-testid="web-backend-url-0"] input').setValue('http://127.0.0.1:8096')
    await openMore(wrapper)
    await wrapper.get('[data-testid="wizard-service-name-input"] input').setValue('My Emby')
    await settlePreview()
    expect(mockPreviewMutateAsync).toHaveBeenCalled()

    await submitButton(wrapper).trigger('click')
    await flushPromises()

    expect(wrapper.find('[data-testid="wizard-step-progress"]').exists()).toBe(false)
    expect(wrapper.get('[data-composer-section="target"]').text()).toContain('media.example.com is already published on local')
    expect(wrapper.get('[data-testid="wizard-service-name-input"] input').element.value).toBe('My Emby')
    expect(wrapper.get('[data-testid="web-backend-url-0"] input').element.value).toBe('http://127.0.0.1:8096')
    // The stale valid preview is replaced by the rejection: no resubmit
    // without a fresh preview.
    expect(wrapper.find('[data-testid="wizard-preview-ready"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="wizard-preview-errors"]').text()).toContain('media.example.com is already published on local')
    expect(wrapper.find('[data-testid="fix-error-entry.frontend_url"]').exists()).toBe(true)
    expect(submitButton(wrapper).attributes('disabled')).toBeDefined()
    const previewCalls = mockPreviewMutateAsync.mock.calls.length
    await settlePreview()
    expect(mockPreviewMutateAsync.mock.calls.length).toBe(previewCalls)
    expect(submitButton(wrapper).attributes('disabled')).toBeDefined()
    expect(mockCreateMutateAsync).toHaveBeenCalledTimes(1)
    // A new idempotency key for the next attempt
    mockCreateMutateAsync.mockResolvedValueOnce({ service: { id: 5, kind: 'web', status: 'pending', entry: { frontend_url: 'https://other.example.com' }, nodes: [] } })
    await wrapper.get('[data-testid="frontend-host-input"] input').setValue('other.example.com')
    await settlePreview()
    await submitButton(wrapper).trigger('click')
    await flushPromises()
    const [first, second] = mockCreateMutateAsync.mock.calls
    expect(second[0].idempotencyKey).not.toBe(first[0].idempotencyKey)
  })

  it('debounces the automatic preview, drops stale answers and offers a manual recalculation', async () => {
    const deferred = []
    mockPreviewMutateAsync.mockImplementation(() => new Promise((resolve) => deferred.push(resolve)))

    const { wrapper } = await mountPage()
    await wrapper.get('[data-testid="web-backend-url-0"] input').setValue('http://127.0.0.1:8096')
    await wrapper.get('[data-testid="frontend-host-input"] input').setValue('a.example.com')
    await flushPromises()
    vi.advanceTimersByTime(PREVIEW_DEBOUNCE_MS - 1)
    await flushPromises()
    expect(mockPreviewMutateAsync).not.toHaveBeenCalled()
    vi.advanceTimersByTime(1)
    await flushPromises()
    expect(mockPreviewMutateAsync).toHaveBeenCalledTimes(1)
    expect(wrapper.find('[data-testid="wizard-preview-loading"]').exists()).toBe(true)

    // A newer input starts a second preview while the first is in flight
    await wrapper.get('[data-testid="frontend-host-input"] input').setValue('b.example.com')
    await settlePreview()
    expect(mockPreviewMutateAsync).toHaveBeenCalledTimes(2)

    deferred[1]({ valid: true, errors: [], plan: { ...DIRECT_PLAN, path: { ...DIRECT_PLAN.path, summary: 'plan-for-b' } } })
    await flushPromises()
    deferred[0]({ valid: true, errors: [], plan: { ...DIRECT_PLAN, path: { ...DIRECT_PLAN.path, summary: 'plan-for-a' } } })
    await flushPromises()
    expect(wrapper.get('[data-testid="confirm-path-card"]').text()).toContain('plan-for-b')
    expect(wrapper.get('[data-testid="confirm-path-card"]').text()).not.toContain('plan-for-a')

    // Manual recalculation
    await wrapper.get('[data-testid="wizard-refresh-preview"]').trigger('click')
    await flushPromises()
    expect(mockPreviewMutateAsync).toHaveBeenCalledTimes(3)
  })

  it('changes HTTPS redirect and status code in More options and re-runs the preview', async () => {
    mockPreviewMutateAsync.mockResolvedValue({
      valid: true,
      errors: [],
      plan: { ...DIRECT_PLAN, certificate: { action: 'issue', domain: 'media.example.com', issuer_mode: 'local_http01', state: 'pending' } }
    })
    mockCreateMutateAsync.mockResolvedValue({
      service: { id: 77, kind: 'web', status: 'pending', entry: { frontend_url: 'https://media.example.com' }, nodes: [] }
    })

    const { wrapper } = await mountPage('/services/new?template=webEmby')
    expect(wrapper.get('[data-testid="wizard-template-webEmby"]').attributes('aria-pressed')).toBe('true')
    await wrapper.get('[data-testid="frontend-host-input"] input').setValue('media.example.com')
    await settlePreview()
    expect(mockPreviewMutateAsync).toHaveBeenCalledTimes(1)
    expect(mockPreviewMutateAsync.mock.calls[0][0].input.entry.redirect_http_to_https).toBe(true)
    expect(mockPreviewMutateAsync.mock.calls[0][0].input.entry.redirect_http_status).toBe(301)

    await openMore(wrapper)
    await selectBaseOption(wrapper, 'redirect-status-select', '308')
    await settlePreview()
    expect(mockPreviewMutateAsync).toHaveBeenCalledTimes(2)
    expect(mockPreviewMutateAsync.mock.calls[1][0].input.entry.redirect_http_status).toBe(308)

    await wrapper.get('[data-testid="redirect-http-switch"] button').trigger('click')
    await settlePreview()
    expect(mockPreviewMutateAsync).toHaveBeenCalledTimes(3)
    expect(mockPreviewMutateAsync.mock.calls[2][0].input.entry.redirect_http_to_https).toBeUndefined()
    expect(wrapper.find('[data-testid="redirect-status-select"]').exists()).toBe(false)

    await submitButton(wrapper).trigger('click')
    await flushPromises()
    expect(mockCreateMutateAsync.mock.calls[0][0].input.entry.redirect_http_to_https).toBeUndefined()
  })

  it('blocks the preview and publishing on invalid policy overlay JSON', async () => {
    const { wrapper } = await mountPage('/services/new?template=webEmby')
    await wrapper.get('[data-testid="frontend-host-input"] input').setValue('media.example.com')
    await openMore(wrapper)
    await wrapper.get('[data-test="editor-section-access-security"] .workbench-section__trigger').trigger('click')
    await wrapper.get('[data-testid="policy-ref-id-input"] input').setValue('policy:official.waf:default')
    await wrapper.get('[data-testid="policy-ref-overlay-textarea"]').setValue('{invalid json')
    await settlePreview()

    expect(mockPreviewMutateAsync).not.toHaveBeenCalled()
    expect(wrapper.find('[data-testid="fix-error-policy_ref"]').exists()).toBe(true)
    expect(submitButton(wrapper).attributes('disabled')).toBeDefined()
  })

  it('opens More options and the offending advanced section for advanced-field preview errors and jumps there from the summary', async () => {
    mockPreviewMutateAsync.mockResolvedValue({
      valid: false,
      errors: [{ field: 'options.basic_auth', message: 'basic auth users list is invalid' }],
      plan: null
    })

    const { wrapper } = await mountPage('/services/new?template=webEmby')
    expect(wrapper.find('[data-testid="wizard-advanced-panel"]').exists()).toBe(false)
    await wrapper.get('[data-testid="frontend-host-input"] input').setValue('media.example.com')
    await settlePreview()

    expect(wrapper.find('[data-testid="wizard-preview-errors"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="wizard-advanced-panel"]').exists()).toBe(true)
    const accessSection = wrapper.get('[data-test="editor-section-access-security"]')
    expect(accessSection.get('.workbench-section__trigger').attributes('aria-expanded')).toBe('true')
    expect(accessSection.text()).toContain('basic auth users list is invalid')
    expect(submitButton(wrapper).attributes('disabled')).toBeDefined()

    // Collapse More options, then jump back to the field from the summary
    await wrapper.get('[data-testid="composer-more-toggle"]').trigger('click')
    expect(wrapper.find('[data-testid="wizard-advanced-panel"]').exists()).toBe(false)
    await wrapper.get('[data-testid="fix-error-options.basic_auth"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="wizard-advanced-panel"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="service-settings-editor"]').exists()).toBe(true)
  })

  it('focuses the missing field when an item of the summary checklist is clicked', async () => {
    const { wrapper } = await mountPage()
    const missing = wrapper.get('[data-testid="composer-incomplete"]')
    expect(missing.text()).toContain('后端地址')
    expect(missing.text()).toContain('访问域名')
    await wrapper.get('[data-testid="composer-missing-entry.frontend_url"]').trigger('click')
    await flushPromises()
    expect(document.activeElement).toBe(wrapper.get('[data-testid="frontend-host-input"] input').element)
  })

  it('creates nothing before submit and asks before leaving with input', async () => {
    const { wrapper, router } = await mountPage()

    // No input yet: leaves without asking
    await wrapper.get('[data-testid="wizard-cancel-btn"]').trigger('click')
    await flushPromises()
    expect(router.currentRoute.value.name).toBe('services')
    expect(document.body.querySelector('[data-test="composer-leave-dialog"]')).toBeNull()
    wrapper.unmount()
    mounted.pop()

    const second = await mountPage()
    await second.wrapper.get('[data-testid="wizard-template-webEmby"]').trigger('click')
    await second.wrapper.get('[data-testid="wizard-cancel-btn"]').trigger('click')
    await flushPromises()
    expect(document.body.querySelector('[data-test="composer-leave-dialog"]')).not.toBeNull()
    expect(second.router.currentRoute.value.name).toBe('service-create')

    // Stay
    document.body.querySelector('[data-test="confirm-dialog-cancel"]').click()
    await flushPromises()
    expect(second.router.currentRoute.value.name).toBe('service-create')

    // Leave
    await second.wrapper.get('[data-testid="wizard-cancel-btn"]').trigger('click')
    await flushPromises()
    document.body.querySelector('[data-test="confirm-dialog-confirm"]').click()
    await flushPromises()
    expect(second.router.currentRoute.value.name).toBe('services')
    expect(mockCreateMutateAsync).not.toHaveBeenCalled()
  })

  it('creates a proxy entry without the proxy template and asks for a backend when leaving proxy mode', async () => {
    mockPreviewMutateAsync.mockResolvedValue({ valid: true, errors: [], plan: DIRECT_PLAN })
    mockCreateMutateAsync.mockResolvedValue({
      service: { id: 101, kind: 'port', status: 'pending', entry: { protocol: 'tcp', listen_mode: 'proxy', listen_port: 1080 }, nodes: [] }
    })

    const { wrapper } = await mountPage()
    await wrapper.get('[data-testid="wizard-kind-port"]').trigger('click')

    // Single port without a backend lists the backend as missing
    await wrapper.get('[data-testid="port-listen-port-input"] input').setValue('25565')
    expect(wrapper.find('[data-testid="composer-missing-backends"]').exists()).toBe(true)

    await wrapper.get('[data-testid="wizard-port-mode-proxy"]').trigger('click')
    expect(wrapper.find('[data-testid="wizard-proxy-no-backend"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="composer-missing-backends"]').exists()).toBe(false)
    await wrapper.get('[data-testid="port-listen-port-input"] input').setValue('1080')
    await settlePreview()
    await submitButton(wrapper).trigger('click')
    await flushPromises()

    expect(mockCreateMutateAsync).toHaveBeenCalledTimes(1)
    expect(mockCreateMutateAsync.mock.calls[0][0].input.entry.listen_mode).toBe('proxy')
    expect(mockCreateMutateAsync.mock.calls[0][0].input.backends).toEqual([])
  })

  it('resets fields written by a previous template when switching templates', async () => {
    const { wrapper } = await mountPage()
    await wrapper.get('[data-testid="wizard-kind-port"]').trigger('click')
    await wrapper.get('[data-testid="wizard-template-portProxy"]').trigger('click')
    await wrapper.get('[data-testid="wizard-template-portTlsSni"]').trigger('click')
    await wrapper.get('[data-testid="wizard-template-portSsh"]').trigger('click')

    await wrapper.get('[data-testid="wizard-port-mode-tlsSni"]').trigger('click')
    expect(wrapper.get('[data-testid="sni-hosts-textarea"]').element.value).toBe('')
    await wrapper.get('[data-testid="wizard-port-mode-proxy"]').trigger('click')
    expect(wrapper.find('[data-testid="proxy-auth-username"]').exists()).toBe(false)
  })

  it('keeps what the user typed when switching template or type', async () => {
    const { wrapper } = await mountPage()
    await wrapper.get('[data-testid="frontend-host-input"] input').setValue('media.example.com')
    await wrapper.get('[data-testid="web-backend-url-0"] input').setValue('http://10.0.0.5:8096')
    await openMore(wrapper)
    await wrapper.get('[data-testid="wizard-service-name-input"] input').setValue('My Emby')

    // A template after input: the domain, name and backend stay, presets apply.
    await wrapper.get('[data-testid="wizard-template-webEmby"]').trigger('click')
    expect(wrapper.get('[data-testid="frontend-host-input"] input').element.value).toBe('media.example.com')
    expect(wrapper.get('[data-testid="web-backend-url-0"] input').element.value).toBe('http://10.0.0.5:8096')
    expect(wrapper.get('[data-testid="wizard-service-name-input"] input').element.value).toBe('My Emby')
    expect(wrapper.get('[data-testid="wizard-template-webEmby"]').attributes('aria-pressed')).toBe('true')

    // Switching type and back keeps the web input; the name carries over.
    await wrapper.get('[data-testid="wizard-kind-port"]').trigger('click')
    expect(wrapper.get('[data-testid="wizard-service-name-input"] input').element.value).toBe('My Emby')
    await wrapper.get('[data-testid="port-listen-port-input"] input').setValue('2200')
    await wrapper.get('[data-testid="wizard-template-portSsh"]').trigger('click')
    expect(wrapper.get('[data-testid="port-listen-port-input"] input').element.value).toBe('2200')
    expect(wrapper.get('[data-testid="port-backend-port-0"] input').element.value).toBe('22')

    await wrapper.get('[data-testid="wizard-kind-web"]').trigger('click')
    expect(wrapper.get('[data-testid="frontend-host-input"] input').element.value).toBe('media.example.com')
    expect(wrapper.get('[data-testid="web-backend-url-0"] input').element.value).toBe('http://10.0.0.5:8096')
    expect(wrapper.get('[data-testid="wizard-service-name-input"] input').element.value).toBe('My Emby')
  })

  it('hides the node choice with a single node and keeps path options reachable', async () => {
    mockAgents.value = [{ id: 'local', name: 'Local Node', status: 'online', config_blocked: '' }]
    const { wrapper } = await mountPage('/services/new?kind=port')
    expect(wrapper.get('[data-testid="wizard-kind-port"]').attributes('aria-checked')).toBe('true')
    expect(wrapper.get('[data-testid="composer-nodes-summary"]').text()).toContain('Local Node')
    await wrapper.get('[data-testid="composer-nodes-toggle"]').trigger('click')
    expect(wrapper.find('[data-testid="wizard-entry-agent-select"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="routing-path-mode"]').exists()).toBe(true)
  })

  it('defaults to the last used entry node when local is not online', async () => {
    mockAgents.value = [
      { id: 'local', name: 'Local Node', status: 'offline', config_blocked: '' },
      { id: 'edge-1', name: 'Edge HK', status: 'online', config_blocked: '' },
      { id: 'edge-2', name: 'Edge JP', status: 'online', config_blocked: '' }
    ]
    localStorage.setItem(LAST_ENTRY_AGENT_KEY, 'edge-2')
    const { wrapper } = await mountPage()
    expect(wrapper.get('[data-testid="composer-nodes-summary"]').text()).toContain('Edge JP')
  })
})

describe('ServiceCreatePage en-US zero-leak', () => {
  useEnglishLocale()

  it('renders the publisher, expanded options, summary and result without leaked Chinese', async () => {
    mockPreviewMutateAsync.mockResolvedValue({
      valid: true,
      errors: [],
      plan: { ...DIRECT_PLAN, certificate: { action: 'issue', domain: 'media.example.com', issuer_mode: 'local_http01', state: 'pending' } }
    })
    mockCreateMutateAsync.mockResolvedValue({
      service: { id: 7, kind: 'web', status: 'pending', entry_agent_id: 'local', entry: { frontend_url: 'https://media.example.com' }, nodes: [{ agent_id: 'local', name: 'Local Node', roles: ['entry'], state: 'pending' }] }
    })

    const { wrapper } = await mountPage()
    expect(collectLeakedChinese(wrapper.element)).toEqual([])

    await wrapper.get('[data-testid="wizard-template-webEmby"]').trigger('click')
    await wrapper.get('[data-testid="frontend-host-input"] input').setValue('media.example.com')
    await wrapper.get('[data-testid="composer-nodes-toggle"]').trigger('click')
    await openMore(wrapper)
    for (const trigger of wrapper.findAll('.workbench-section__trigger')) {
      await trigger.trigger('click')
    }
    await settlePreview()
    expect(wrapper.find('[data-testid="wizard-preview-ready"]').exists()).toBe(true)
    expect(collectLeakedChinese(wrapper.element)).toEqual([])

    await submitButton(wrapper).trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="wizard-step-progress"]').exists()).toBe(true)
    expect(collectLeakedChinese(wrapper.element)).toEqual([])
    wrapper.unmount()
    mounted.pop()

    const portPage = await mountPage('/services/new?kind=port')
    expect(collectLeakedChinese(portPage.wrapper.element)).toEqual([])
    for (const mode of ['range', 'tlsSni', 'proxy']) {
      await portPage.wrapper.get(`[data-testid="wizard-port-mode-${mode}"]`).trigger('click')
      expect(collectLeakedChinese(portPage.wrapper.element)).toEqual([])
    }
  })
})
