import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { nextTick, ref } from 'vue'
import { QueryClient, VueQueryPlugin, notifyManager } from '@tanstack/vue-query'
import { createMemoryHistory, createRouter } from 'vue-router'
import ServiceCreatePage from './ServiceCreatePage.vue'
import { LAST_ENTRY_AGENT_KEY, PREVIEW_DEBOUNCE_MS } from '../../components/service/composer'
import { collectLeakedChinese, useEnglishLocale } from '../../test/zeroLeak'
import { resetPickerStack } from '../../components/pickers/pickerStack.js'
import { resetRecentPicksCache } from '../../components/pickers/recentPicks.js'

const DEFAULT_AGENTS = [
  { id: 'local', name: 'Local Node', status: 'online', config_blocked: '' },
  { id: 'edge-1', name: 'Edge HK', status: 'online', config_blocked: '' },
  { id: 'edge-old', name: 'Legacy Edge', status: 'online', config_blocked: 'needs_upgrade' }
]

// The page never loads the full /agents list: node facts come from /agents/options.
let agentRows = [...DEFAULT_AGENTS]
const mockFetchAgentOptions = vi.fn()
const mockFetchRelayListenerOptions = vi.fn()
const mockFetchAgents = vi.fn()

function optionRow(agent) {
  return { id: agent.id, name: agent.name, status: agent.status, online: agent.status === 'online', host: agent.id, tags: [] }
}

function agentOptionsReply(params = {}) {
  let rows = agentRows
  if (params.ids) rows = rows.filter((agent) => params.ids.includes(agent.id))
  if (params.status === 'online') rows = rows.filter((agent) => agent.status === 'online')
  if (params.status === 'upgrade') rows = rows.filter((agent) => agent.config_blocked === 'needs_upgrade')
  const size = params.pageSize || 50
  return { items: rows.slice(0, size).map(optionRow), total: rows.length, page: 1, page_size: size }
}
const mockPreviewMutateAsync = vi.fn()
const mockCreateMutateAsync = vi.fn()
const mockLiveService = ref(null)
const mockFetchPluginCapabilitiesStatus = vi.fn()

vi.mock('../../context/useAuthState', () => ({
  useAuthState: () => ({ hasToken: ref(true) })
}))

vi.mock('../../api', async (importOriginal) => {
  const actual = await importOriginal()
  return {
    ...actual,
    fetchAgentOptions: (...args) => mockFetchAgentOptions(...args),
    fetchRelayListenerOptions: (...args) => mockFetchRelayListenerOptions(...args),
    fetchAgents: (...args) => mockFetchAgents(...args)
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
  useServicePreview: () => ({ mutateAsync: mockPreviewMutateAsync }),
  useCreateService: () => ({ mutateAsync: mockCreateMutateAsync }),
  useService: () => ({ data: mockLiveService })
}))

vi.mock('../../api/plugins', async (importOriginal) => {
  const actual = await importOriginal()
  return {
    ...actual,
    fetchPluginCapabilitiesStatus: (...args) => mockFetchPluginCapabilitiesStatus(...args)
  }
})

const DIRECT_PLAN = {
  path: { requested: 'auto', mode: 'direct', determined: true, summary: 'local → backend', entry_agent_id: 'local', service_agent_id: 'local', dial_agent_id: 'local' },
  warnings: []
}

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

async function settlePreview() {
  await flushPromises()
  vi.advanceTimersByTime(PREVIEW_DEBOUNCE_MS)
  await flushPromises()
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

// Publish: the button opens a one-screen summary; confirming creates the service.
async function publish(wrapper) {
  await submitButton(wrapper).trigger('click')
  await flushPromises()
  const confirm = document.body.querySelector('[data-testid="confirm-save-btn"]')
  if (confirm) {
    confirm.click()
    await flushPromises()
  }
}

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
  // vue-query batches notifications with setTimeout, which these tests fake.
  notifyManager.setScheduler((cb) => queueMicrotask(cb))
  localStorage.clear()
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
  mockPreviewMutateAsync.mockReset()
  mockCreateMutateAsync.mockReset()
  mockLiveService.value = null
  mockFetchPluginCapabilitiesStatus.mockReset()
  mockFetchPluginCapabilitiesStatus.mockResolvedValue({
    marketplace_available: true,
    capabilities: []
  })
})

afterEach(() => {
  while (mounted.length) mounted.pop().unmount()
  while (queryClients.length) queryClients.pop().clear()
  document.body.innerHTML = ''
  vi.useRealTimers()
  notifyManager.setScheduler((cb) => setTimeout(cb, 0))
})

describe('ServiceCreatePage — unified workbench flow', () => {
  it('asks only for the type, the two addresses and the entry node, with explanations on focus and no icons', async () => {
    const { wrapper } = await mountPage()
    const core = wrapper.get('[data-testid="workbench-core-section"]')
    expect(core.findAll('.base-field__label').map((label) => label.text().replace('*', '').trim())).toEqual(['访问域名', '应用地址', '入口节点'])
    expect(core.find('[data-testid="workbench-kind-group"]').exists()).toBe(true)
    expect(core.find('[data-testid="workbench-web-presets"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="workbench-web-presets"]').isVisible()).toBe(true)
    for (const id of ['wizard-service-name-input', 'workbench-cross-node-switch']) {
      expect(core.find(`[data-testid="${id}"]`).exists(), id).toBe(false)
      expect(wrapper.get(`[data-testid="${id}"]`).isVisible(), id).toBe(false)
    }
    expect(wrapper.find('[data-testid="info-tip-trigger"]').exists()).toBe(false)

    // The explanation is linked to the control at all times and shown on focus.
    const domain = wrapper.get('[data-testid="frontend-host-input"] input')
    const hint = document.getElementById(domain.attributes('aria-describedby').split(' ')[0])
    expect(hint.textContent).toContain('80 和 443')
    expect(hint.closest('p').style.display).toBe('none')
    domain.element.focus()
    await nextTick()
    expect(hint.closest('p').style.display).toBe('')

    await wrapper.get('[data-testid="workbench-advanced-toggle"]').trigger('click')
    for (const id of ['wizard-service-name-input', 'workbench-cross-node-switch']) {
      expect(wrapper.get(`[data-testid="${id}"]`).isVisible(), id).toBe(true)
    }
  })

  it('focuses the empty required fields from the footer and never shows credentials of the target address', async () => {
    const { wrapper } = await mountPage()
    await wrapper.get('[data-testid="composer-missing-entry.frontend_url"]').trigger('click')
    await flushPromises()
    const domain = wrapper.get('[data-testid="frontend-host-input"] input')
    expect(document.activeElement).toBe(domain.element)
    expect(domain.element.value).toBe('')
    await domain.setValue('my.example.org')
    await wrapper.get('[data-testid="composer-missing-backends"]').trigger('click')
    await flushPromises()
    const target = wrapper.get('[data-testid="web-backend-url-0"] input')
    expect(document.activeElement).toBe(target.element)
    expect(target.element.value).toBe('')
    await target.setValue('http://user:private@home.example.org:8096/path?token=hidden')
    await submitButton(wrapper).trigger('click')
    await flushPromises()
    const summary = document.body.querySelector('[data-testid="confirm-create-summary"]').textContent
    expect(summary).toContain('home.example.org')
    expect(summary).not.toMatch(/private|hidden/)
    expect(mockCreateMutateAsync).not.toHaveBeenCalled()
  })

  it('publishes from the game link with distinct client and target ports, preserving edits when a preset is cleared', async () => {
    const { wrapper, router } = await mountPage('/services/new?kind=port&template=portGameTcp')
    const game = wrapper.get('[data-testid="quick-port-portGameTcp"]')
    expect(game.attributes('aria-pressed')).toBe('true')
    // The preset the link brought in is visible without opening the advanced settings.
    expect(wrapper.get('[data-testid="workbench-core-section"]').text()).toContain('场景预设：Minecraft Java')
    const external = wrapper.get('[data-testid="port-listen-port-input"] input')
    const host = wrapper.get('[data-testid="port-backend-host-0"] input')
    expect(host.attributes('aria-invalid')).not.toBe('true')
    await wrapper.get('[data-testid="composer-missing-backends[0].host"]').trigger('click')
    await flushPromises()
    expect(document.activeElement).toBe(host.element)
    await external.setValue('25566')
    await host.setValue('127.0.0.1')
    await game.trigger('click')
    expect(game.attributes('aria-pressed')).toBe('false')
    expect(external.element.value).toBe('25566')
    expect(host.element.value).toBe('127.0.0.1')
    await game.trigger('click')
    expect(external.element.value).toBe('25566')
    expect(wrapper.get('[data-testid="port-backend-port-0"] input').element.value).toBe('25565')
    mockPreviewMutateAsync.mockResolvedValue({ valid: true, plan: DIRECT_PLAN })
    mockCreateMutateAsync.mockResolvedValue({
      service: { id: 91, kind: 'port', status: 'active', entry: { protocol: 'tcp', listen_port: 25566 } }
    })
    await publish(wrapper)
    const { input } = mockCreateMutateAsync.mock.calls[0][0]
    expect(input.entry).toMatchObject({ protocol: 'tcp', listen_port: 25566 })
    expect(input.backends[0]).toMatchObject({ host: '127.0.0.1', port: 25565 })
    expect(wrapper.get('[data-testid="composer-checklist-verify"]').text()).toContain('进入游戏')
    await wrapper.get('[data-testid="wizard-view-service"]').trigger('click')
    await flushPromises()
    expect(router.currentRoute.value).toMatchObject({
      name: 'service-detail', params: { id: '91' }, query: { tab: 'diagnostics', check: 'client' }
    })
  })

  it('reviews all configured backends in order and keeps credentials and query strings out of the summary', async () => {
    const { wrapper } = await mountPage()
    await wrapper.get('[data-testid="frontend-host-input"] input').setValue('movies.example.org')
    await wrapper.get('[data-testid="web-backend-url-0"] input').setValue('http://one.local:8096')
    await wrapper.get('[data-testid="workbench-advanced-toggle"]').trigger('click')
    await wrapper.get('[data-testid="add-web-backend"]').trigger('click')
    await wrapper.get('[data-testid="web-backend-url-1"] input').setValue('https://viewer:private@two.local/path?token=hidden')
    await submitButton(wrapper).trigger('click')
    await flushPromises()
    const summary = document.body.querySelector('[data-testid="confirm-create-summary"]')
    const details = summary.querySelector('details')
    expect(details.open).toBe(false)
    details.querySelector('summary').click()
    expect(details.open).toBe(true)
    const targets = [...details.querySelectorAll('li')].map(item => item.textContent)
    expect(targets).toHaveLength(2)
    expect(targets[0]).toContain('one.local:8096')
    expect(targets[1]).toContain('two.local/path')
    expect(summary.textContent).not.toMatch(/viewer|private|hidden/)
    expect(mockCreateMutateAsync).not.toHaveBeenCalled()
  })

  it('publishes a website immediately without waiting for 600ms preview, shows the certificate plan in the footer and a streamlined result', async () => {
    mockPreviewMutateAsync.mockResolvedValue({
      valid: true,
      errors: [],
      plan: {
        ...DIRECT_PLAN,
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

    expect(wrapper.get('[data-testid="workbench-advanced-toggle"]').attributes('aria-expanded')).toBe('false')
    expect(wrapper.find('[data-testid="redirect-http-switch"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="web-backend-mode"]').exists()).toBe(false)
    expect(submitButton(wrapper).attributes('disabled')).toBeDefined()

    // A preset changes options but never publishes the example address.
    await wrapper.get('[data-testid="wizard-template-webEmby"]').trigger('click')
    const details = wrapper.get('[data-testid="workbench-preset-banner"]')
    expect(details.attributes('aria-expanded')).toBe('false')
    await details.trigger('click')
    expect(details.attributes('aria-expanded')).toBe('true')
    expect(wrapper.get('[data-testid="workbench-preset-pills"]').text()).toContain('Rillight')
    expect(wrapper.get('[data-testid="web-backend-url-0"] input').element.value).toBe('')
    await wrapper.get('[data-testid="web-backend-url-0"] input').setValue('http://127.0.0.1:8096')
    expect(wrapper.find('[data-testid="backend-docker-loopback-hint"]').exists()).toBe(true)
    await wrapper.get('[data-testid="frontend-host-input"] input').setValue('media.example.com')
    const serviceName = wrapper.get('[data-testid="wizard-service-name-input"] input')
    expect(serviceName.attributes('placeholder')).toContain('media.example.com')
    expect(serviceName.element.value).toBe('')

    // Non-blocking: publish button is IMMEDIATELY enabled before 600ms preview debounce!
    expect(mockPreviewMutateAsync).not.toHaveBeenCalled()
    expect(submitButton(wrapper).attributes('disabled')).toBeUndefined()

    // Preview runs in background and surfaces non-blocking certificate hint
    await settlePreview()
    expect(mockPreviewMutateAsync).toHaveBeenCalledTimes(1)
    expect(wrapper.get('[data-testid="preview-bar-cert"]').text()).toContain('media.example.com')

    // Publishing shows a concise summary (address, backend, entry node) before creating.
    await submitButton(wrapper).trigger('click')
    await flushPromises()
    expect(mockCreateMutateAsync).not.toHaveBeenCalled()
    const summary = document.body.querySelector('[data-testid="confirm-create-summary"]')
    expect(summary.textContent).toContain('https://media.example.com')
    expect(summary.textContent).toContain('http://127.0.0.1:8096')
    document.body.querySelector('[data-testid="confirm-save-btn"]').click()
    await flushPromises()

    expect(mockCreateMutateAsync).toHaveBeenCalledTimes(1)
    const call = mockCreateMutateAsync.mock.calls[0][0]
    expect(call.idempotencyKey).toBeTruthy()
    expect(call.input.kind).toBe('web')
    expect(call.input.entry.frontend_url).toBe('https://media.example.com')
    expect(call.input.entry.redirect_http_to_https).toBe(true)
    expect(call.input.options.rillight_acceleration).toBe(true)
    expect(call.input.backends).toEqual([{ url: 'http://127.0.0.1:8096' }])

    // Streamlined result: hides engineering details behind toggle by default
    expect(wrapper.find('[data-testid="wizard-step-progress"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="wizard-verify-command"]').text()).toContain('curl -I https://media.example.com')
    expect(wrapper.get('[data-testid="result-details-toggle"]').attributes('aria-expanded')).toBe('false')
    await wrapper.get('[data-testid="result-details-toggle"]').trigger('click')
    expect(wrapper.get('[data-testid="result-details-toggle"]').attributes('aria-expanded')).toBe('true')
    expect(wrapper.get('[data-testid="result-details-panel"]').text()).toContain('#42')
    expect(localStorage.getItem(LAST_ENTRY_AGENT_KEY)).toBe('local')
    await wrapper.get('[data-testid="wizard-create-another"]').trigger('click')
    await flushPromises()
    expect(document.activeElement).toBe(wrapper.get('[data-testid="wizard-kind-web"]').element)
    expect(wrapper.get('[data-testid="frontend-host-input"] input').element.value).toBe('')
    expect(wrapper.get('[data-testid="web-backend-url-0"] input').element.value).toBe('')
    expect(mockCreateMutateAsync).toHaveBeenCalledTimes(1)
    // No full /agents list.
    expect(mockFetchAgents).not.toHaveBeenCalled()
    for (const [params] of mockFetchAgentOptions.mock.calls) expect(params.pageSize).toBeLessThanOrEqual(50)
  })

  it('hides node and Relay concepts on first screen in single-node mode and shows cross-node toggle in multi-node mode', async () => {
    // Single node
    agentRows = [{ id: 'local', name: 'Local Node', status: 'online', config_blocked: '' }]
    const single = await mountPage()
    expect(single.wrapper.find('[data-testid="workbench-nodes-block"]').exists()).toBe(false)
    expect(single.wrapper.find('[data-testid="wizard-entry-agent-select"]').exists()).toBe(false)
    await single.wrapper.get('[data-testid="frontend-host-input"] input').setValue('media.example.com')
    expect(single.wrapper.find('[data-testid="workbench-cross-node-switch"]').exists()).toBe(false)
    single.wrapper.unmount()
    mounted.pop()

    // Multi node
    agentRows = [...DEFAULT_AGENTS]
    const multi = await mountPage()
    expect(multi.wrapper.find('[data-testid="workbench-nodes-block"]').exists()).toBe(true)
    expect(multi.wrapper.find('[data-testid="wizard-service-agent-select"]').exists()).toBe(false)
    // Default entry node: the online local node, resolved through /agents/options.
    expect(multi.wrapper.get('[data-testid="wizard-entry-agent-select"]').text()).toContain('Local Node')
    await multi.wrapper.get('[data-testid="frontend-host-input"] input').setValue('media.example.com')
    await multi.wrapper.get('[data-testid="web-backend-url-0"] input').setValue('http://127.0.0.1:8096')
    await pickNode(multi.wrapper, 'wizard-entry-agent-select', 'edge-1')
    expect(multi.wrapper.get('[data-testid="workbench-local-address"]').text()).toContain('Edge HK')
    await multi.wrapper.get('[data-testid="workbench-cross-node-switch"] button').trigger('click')
    expect(multi.wrapper.find('[data-testid="wizard-service-agent-select"]').exists()).toBe(true)
    await pickNode(multi.wrapper, 'wizard-service-agent-select', 'local')
    expect(multi.wrapper.get('[data-testid="workbench-local-address"]').text()).toContain('Local Node')
    await submitButton(multi.wrapper).trigger('click')
    await flushPromises()
    const summary = document.body.querySelector('[data-testid="confirm-create-summary"]')
    expect(summary.querySelector('[data-summary-key="entry"]').textContent).toContain('Edge HK')
    expect(summary.querySelector('[data-summary-key="service"]').textContent).toContain('Local Node')
  })

  it('retains pasted addresses across task switches, and warns on HTTP', async () => {
    const { wrapper } = await mountPage()
    await wrapper.get('[data-testid="web-backend-url-0"] input').setValue('http://192.168.1.20:8096')
    await wrapper.get('[data-testid="frontend-host-input"] input').setValue('http://media.example.com')
    expect(wrapper.get('[data-testid="web-http-warning"]').text()).toContain('HTTP')
    expect(wrapper.get('[data-testid="web-http-warning"]').isVisible()).toBe(true)
    await wrapper.get('[data-testid="wizard-kind-port"]').trigger('click')
    await wrapper.get('[data-testid="wizard-kind-web"]').trigger('click')
    expect(wrapper.get('[data-testid="frontend-host-input"] input').element.value).toBe('media.example.com')
    await submitButton(wrapper).trigger('click')
    await flushPromises()
    const summary = document.body.querySelector('[data-testid="confirm-create-summary"]')
    expect(summary.textContent).toContain('访问 http://media.example.com → 转发至 http://192.168.1.20:8096')
    expect(summary.textContent).not.toContain('http://http://')
  })

  it('retains an unavailable entry from a link until the user explicitly selects a replacement', async () => {
    agentRows = [DEFAULT_AGENTS[0]]
    const { wrapper } = await mountPage('/services/new?agent_id=gone')
    expect(wrapper.text()).toContain('无法确认先前选中的节点')
    await wrapper.get('[data-testid="frontend-host-input"] input').setValue('media.example.com')
    await wrapper.get('[data-testid="web-backend-url-0"] input').setValue('http://192.168.1.20:8096')
    await publish(wrapper)
    expect(mockCreateMutateAsync).not.toHaveBeenCalled()
    await pickNode(wrapper, 'wizard-entry-agent-select', DEFAULT_AGENTS[0].id)
    expect(wrapper.text()).not.toContain('无法确认先前选中的节点')
    expect(wrapper.get('[data-testid="frontend-host-input"] input').element.value).toBe('media.example.com')
  })

  it('retains the same idempotency key after a timeout', async () => {
    const { wrapper } = await mountPage()
    mockCreateMutateAsync.mockRejectedValue(new Error('timeout'))
    await wrapper.get('[data-testid="frontend-host-input"] input').setValue('media.example.com')
    await wrapper.get('[data-testid="web-backend-url-0"] input').setValue('http://192.168.1.20:8096')
    await publish(wrapper)
    expect(wrapper.get('[data-testid="workbench-submit-error"]').text()).toContain('暂无法确认')
    await publish(wrapper)
    expect(mockCreateMutateAsync.mock.calls[0][0].idempotencyKey).toBe(mockCreateMutateAsync.mock.calls[1][0].idempotencyKey)
  })

  it('reveals the invalid check inside collapsed settings before publishing', async () => {
    const { wrapper } = await mountPage()
    await wrapper.get('[data-testid="frontend-host-input"] input').setValue('media.example.com')
    await wrapper.get('[data-testid="web-backend-url-0"] input').setValue('http://192.168.1.20:8096')
    const toggle = wrapper.get('[data-testid="workbench-advanced-toggle"]')
    await toggle.trigger('click')
    await wrapper.get('[data-testid="enable-monitoring"] button').trigger('click')
    const path = wrapper.get('[data-testid="health-policy-path"] input')
    await path.setValue('//localhost/secret')
    await toggle.trigger('click')
    expect(toggle.attributes('aria-expanded')).toBe('false')
    await submitButton(wrapper).trigger('click')
    await flushPromises()
    expect(mockCreateMutateAsync).not.toHaveBeenCalled()
    expect(toggle.attributes('aria-expanded')).toBe('true')
    expect(document.activeElement).toBe(path.element)
    expect(path.attributes('aria-invalid')).toBe('true')
    await path.setValue('/health')
    await submitButton(wrapper).trigger('click')
    await flushPromises()
    expect(document.body.querySelector('[data-testid="confirm-save-btn"]')).not.toBeNull()
  })

  it('deduplicates port modes using 4 access cards + quick-fill chips, hides 0.0.0.0 listen_host into advanced, and supports all 4 port modes', async () => {
    mockCreateMutateAsync.mockResolvedValue({
      service: { id: 99, kind: 'port', status: 'pending', entry: { protocol: 'tcp', listen_port: 25565 }, nodes: [] }
    })

    const { wrapper } = await mountPage('/services/new?kind=port')
    expect(wrapper.get('[data-testid="wizard-kind-port"]').attributes('aria-checked')).toBe('true')
    // Quick ports exposed at top in no-template port create mode; listen_host and extra modes stay hidden
    expect(wrapper.find('[data-testid="workbench-web-presets"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="workbench-quick-ports"]').exists()).toBe(true)
    const core = wrapper.get('[data-testid="workbench-core-section"]')
    expect(core.find('[data-testid="workbench-quick-ports"]').exists()).toBe(true)
    expect(core.find('[data-testid="quick-port-portProxy"]').exists()).toBe(true)
    expect(core.find('[data-testid="wizard-port-mode-range"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="workbench-core-section"]').find('[data-testid="port-listen-host-input"]').exists()).toBe(false)

    // Quick-fill SSH port
    await wrapper.get('[data-testid="quick-port-portSsh"]').trigger('click')
    expect(wrapper.get('[data-testid="port-listen-port-input"] input').element.value).toBe('2222')
    expect(wrapper.get('[data-testid="port-backend-port-0"] input').element.value).toBe('22')

    // Undo preset values, retaining the user's host.
    await wrapper.get('[data-testid="port-backend-host-0"] input').setValue('10.0.0.1')
    await wrapper.get('[data-testid="quick-port-portSsh"]').trigger('click')
    expect(wrapper.get('[data-testid="port-backend-host-0"] input').element.value).toBe('10.0.0.1')
    expect(wrapper.get('[data-testid="port-listen-port-input"] input').element.value).toBe('')

    // Switch to Port Range
    await wrapper.get('[data-testid="workbench-advanced-toggle"]').trigger('click')
    expect(wrapper.get('[data-testid="wizard-port-mode-range"]').isVisible()).toBe(true)
    for (const mode of ['single', 'range', 'tlsSni', 'proxy']) {
      expect(wrapper.get(`[data-testid="wizard-port-mode-example-${mode}"]`).text().length).toBeGreaterThan(0)
    }
    await wrapper.get('[data-testid="wizard-port-mode-range"]').trigger('click')
    expect(wrapper.find('[data-testid="workbench-quick-ports"]').exists()).toBe(false)
    await wrapper.get('[data-testid="port-listen-port-input"] input').setValue('30000')
    await wrapper.get('[data-testid="port-listen-port-end-input"] input').setValue('31500')
    expect(wrapper.text()).toContain('范围不超过 1000 个端口')

    // Switch to TLS SNI & verify UDP constraint
    await wrapper.get('[data-testid="wizard-port-mode-tlsSni"]').trigger('click')
    await wrapper.get('[data-testid="port-protocol-segmented"] [data-value="udp"]').trigger('click')
    expect(wrapper.text()).toContain('UDP 不支持 TLS 按域名分流')

    // Switch to Proxy Entry -> backend hidden, auth exposed, immediate publish works
    await wrapper.get('[data-testid="wizard-port-mode-proxy"]').trigger('click')
    await wrapper.get('[data-testid="port-protocol-segmented"] [data-value="tcp"]').trigger('click')
    expect(wrapper.find('[data-testid="wizard-proxy-no-backend"]').exists()).toBe(true)
    await wrapper.get('[data-testid="proxy-auth-switch"] button').trigger('click')
    await wrapper.get('[data-testid="proxy-auth-username"] input').setValue('ops-proxy')
    await wrapper.get('[data-testid="proxy-auth-password"] input').setValue('s3cr3t!')

    await publish(wrapper)
    expect(mockCreateMutateAsync).toHaveBeenCalledTimes(1)
    expect(mockCreateMutateAsync.mock.calls[0][0].input.entry.listen_mode).toBe('proxy')
    expect(mockCreateMutateAsync.mock.calls[0][0].input.backends).toEqual([])
  })

  it('auto-expands and focuses collapsed advanced section when invalid value is submitted, and handles server field conflicts without clearing inputs', async () => {
    const conflictError = new Error('media.example.com is already published on local')
    conflictError.fieldErrors = { 'entry.frontend_url': 'media.example.com is already published on local' }
    conflictError.fields = [{ field: 'entry.frontend_url', message: 'media.example.com is already published on local' }]
    mockCreateMutateAsync.mockRejectedValueOnce(conflictError)

    const { wrapper } = await mountPage('/services/new?template=webEmby')
    await wrapper.get('[data-testid="web-backend-url-0"] input').setValue('http://192.168.1.20:8096')
    await wrapper.get('[data-testid="frontend-host-input"] input').setValue('media.example.com')
    await wrapper.get('[data-testid="workbench-advanced-toggle"]').trigger('click')
    await wrapper.get('[data-testid="wizard-service-name-input"] input').setValue('My Emby')

    // Enter invalid JSON in collapsed Access Security section, then collapse it
    await wrapper.get('[data-test="workbench-section-access-security"] .workbench-section__trigger').trigger('click')
    await flushPromises()
    await wrapper.get('[data-testid="policy-manual-override-toggle"]').trigger('click')
    await wrapper.get('[data-testid="policy-ref-id-input"] input').setValue('policy:official.waf:default')
    await wrapper.get('[data-testid="policy-ref-overlay-textarea"]').setValue('{bad json')
    await wrapper.get('[data-test="workbench-section-access-security"] .workbench-section__trigger').trigger('click')
    await wrapper.get('[data-testid="workbench-advanced-toggle"]').trigger('click')
    expect(wrapper.get('[data-test="workbench-section-access-security"] .workbench-section__trigger').attributes('aria-expanded')).toBe('false')

    // Click Publish -> auto-expands accessSecurity and does NOT submit!
    await submitButton(wrapper).trigger('click')
    await flushPromises()
    expect(mockCreateMutateAsync).not.toHaveBeenCalled()
    expect(wrapper.get('[data-test="workbench-section-access-security"] .workbench-section__trigger').attributes('aria-expanded')).toBe('true')

    expect(wrapper.get('[data-testid="workbench-advanced-toggle"]').attributes('aria-expanded')).toBe('true')

    // Fix JSON and submit -> hits server conflict -> keeps inputs and rotates idempotency key
    await wrapper.get('[data-testid="policy-ref-overlay-textarea"]').setValue('{"mode":"block"}')
    await publish(wrapper)
    expect(mockCreateMutateAsync).toHaveBeenCalledTimes(1)
    expect(wrapper.find('[data-testid="wizard-step-progress"]').exists()).toBe(false)
    expect(wrapper.text()).toContain('media.example.com 已在节点 local 发布')
    expect(wrapper.get('[data-testid="wizard-service-name-input"] input').element.value).toBe('My Emby')

    mockCreateMutateAsync.mockResolvedValueOnce({
      service: { id: 5, kind: 'web', status: 'pending', entry: { frontend_url: 'https://other.example.com' }, nodes: [] }
    })
    await wrapper.get('[data-testid="frontend-host-input"] input').setValue('other.example.com')
    await publish(wrapper)
    expect(mockCreateMutateAsync).toHaveBeenCalledTimes(2)
    expect(mockCreateMutateAsync.mock.calls[1][0].idempotencyKey).not.toBe(mockCreateMutateAsync.mock.calls[0][0].idempotencyKey)
  })

  it('preserves user-typed content when applying/resetting presets or switching kind, and guards unsaved leave', async () => {
    const { wrapper, router } = await mountPage()
    await wrapper.get('[data-testid="frontend-host-input"] input').setValue('media.example.com')
    await wrapper.get('[data-testid="web-backend-url-0"] input').setValue('http://10.0.0.5:8096')
    await wrapper.get('[data-testid="workbench-advanced-toggle"]').trigger('click')
    await wrapper.get('[data-testid="wizard-service-name-input"] input').setValue('My Emby')

    // Apply preset -> user backend & domain are NOT clobbered
    await wrapper.get('[data-testid="wizard-template-webEmby"]').trigger('click')
    expect(wrapper.get('[data-testid="frontend-host-input"] input').element.value).toBe('media.example.com')
    expect(wrapper.get('[data-testid="web-backend-url-0"] input').element.value).toBe('http://10.0.0.5:8096')

    // Reset from the expanded details without discarding user input.
    await wrapper.get('[data-testid="workbench-preset-banner"]').trigger('click')
    await wrapper.get('[data-testid="workbench-preset-reset"]').trigger('click')
    expect(wrapper.find('[data-testid="workbench-preset-banner"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="web-backend-url-0"] input').element.value).toBe('http://10.0.0.5:8096')

    // Cancel triggers leave confirmation when dirty
    await wrapper.get('[data-testid="wizard-cancel-btn"]').trigger('click')
    await flushPromises()
    expect(document.body.querySelector('[data-test="composer-leave-dialog"]')).not.toBeNull()
    document.body.querySelector('[data-test="confirm-dialog-confirm"]').click()
    await flushPromises()
    expect(router.currentRoute.value.name).toBe('services')
  })

  it('uses the in-flight check when reviewing and ignores an older response after editing', async () => {
    let finishOld, finishCurrent
    mockPreviewMutateAsync
      .mockImplementationOnce(() => new Promise(done => { finishOld = done }))
      .mockImplementationOnce(() => new Promise(done => { finishCurrent = done }))
    mockCreateMutateAsync.mockResolvedValueOnce({ service: { id: 45, entry_agent_id: 'local' } })
    const { wrapper } = await mountPage()
    const host = wrapper.get('[data-testid="frontend-host-input"] input')
    await host.setValue('old.example.com')
    await wrapper.get('[data-testid="web-backend-url-0"] input').setValue('http://127.0.0.1:8096')
    await settlePreview()
    await host.setValue('new.example.com')
    expect(mockPreviewMutateAsync.mock.calls[0][0].signal.aborted).toBe(true)
    await settlePreview()
    await host.trigger('keydown', { ctrlKey: true, key: 'Enter', isComposing: true })
    expect(document.body.querySelector('[data-testid="confirm-save-btn"]')).toBeNull()
    await host.trigger('keydown', { ctrlKey: true, key: 'Enter' })
    await flushPromises()
    const confirm = document.body.querySelector('[data-testid="confirm-save-btn"]')
    expect(confirm.disabled).toBe(true)
    expect(mockPreviewMutateAsync).toHaveBeenCalledTimes(2)
    finishOld({ valid: false, errors: [{ message: 'Old address conflict' }] })
    await flushPromises()
    expect(confirm.disabled).toBe(true)
    expect(wrapper.find('[data-testid="preview-bar-conflict"]').exists()).toBe(false)
    finishCurrent({ valid: true, plan_token: 'plan-current', plan: DIRECT_PLAN })
    await flushPromises()
    expect(confirm.disabled).toBe(false)
    confirm.click()
    await flushPromises()
    expect(mockCreateMutateAsync).toHaveBeenCalledWith(expect.objectContaining({
      planToken: 'plan-current',
      input: expect.objectContaining({ entry: expect.objectContaining({ frontend_url: 'https://new.example.com' }) })
    }))
  })

  it('can inspect a conflicting service without leaving the draft, then correct the field in place', async () => {
    mockPreviewMutateAsync.mockResolvedValueOnce({
      valid: false,
      errors: [{ field: 'entry.frontend_url', message: 'frontend_url conflicts with existing service #31' }]
    })
    const { wrapper } = await mountPage()
    const host = wrapper.get('[data-testid="frontend-host-input"] input')
    await host.setValue('occupied.example.org')
    await wrapper.get('[data-testid="web-backend-url-0"] input').setValue('http://home.local:8096')
    await submitButton(wrapper).trigger('click')
    await flushPromises()
    const link = document.body.querySelector('[data-testid="workbench-conflict-service"]')
    expect(link.getAttribute('href')).toBe('/services/31')
    expect(link.target).toBe('_blank')
    expect(document.body.querySelector('[data-testid="confirm-save-btn"]')).toBeNull()
    document.body.querySelector('[data-testid="retry-workbench-check"]').click()
    await flushPromises()
    expect(document.activeElement).toBe(host.element)
    expect(wrapper.get('[data-testid="service-web-entry-field"]').text()).toContain('服务 #31')
    await host.setValue('other.example.org')
    expect(wrapper.get('[data-testid="service-web-entry-field"]').text()).not.toContain('服务 #31')
    expect(mockCreateMutateAsync).not.toHaveBeenCalled()
  })

  it('recovers a failed check in place and returns to a field rejected by the server', async () => {
    mockPreviewMutateAsync
      .mockRejectedValueOnce(new Error('offline'))
      .mockRejectedValueOnce(new Error('still offline'))
      .mockResolvedValueOnce({ valid: false, errors: [{ field: 'entry.frontend_url', message: 'Domain already in use' }] })
    const { wrapper } = await mountPage()
    const host = wrapper.get('[data-testid="frontend-host-input"] input')
    await host.setValue('existing.example.com')
    await wrapper.get('[data-testid="web-backend-url-0"] input').setValue('http://127.0.0.1:8096')
    await settlePreview()
    expect(wrapper.get('[data-testid="preview-bar-unavailable"]').text()).toContain('重试')
    await submitButton(wrapper).trigger('click')
    await flushPromises()
    const retry = () => document.body.querySelector('[data-testid="retry-workbench-check"]')
    expect(document.body.querySelector('[data-testid="confirm-save-btn"]')).toBeNull()
    retry().click()
    await flushPromises()
    expect(document.body.querySelector('[data-testid="workbench-check-error"]').textContent).toContain('Domain already in use')
    retry().click()
    await flushPromises()
    expect(document.activeElement).toBe(host.element)
    expect(host.element.value).toBe('existing.example.com')
    expect(mockCreateMutateAsync).not.toHaveBeenCalled()
  })

  it('keeps a dirty form when declining another template link and loads the link only after confirmation', async () => {
    const { wrapper, router } = await mountPage()
    const host = wrapper.get('[data-testid="frontend-host-input"] input')
    await host.setValue('keep.example.com')
    const link = '/services/new?kind=port&template=portGameTcp'
    const firstVisit = router.push(link)
    await flushPromises()
    document.body.querySelector('[data-test="confirm-dialog-cancel"]').click()
    await firstVisit
    expect(host.element.value).toBe('keep.example.com')
    expect(router.currentRoute.value.fullPath).toBe('/services/new')
    const secondVisit = router.push(link)
    await flushPromises()
    document.body.querySelector('[data-test="confirm-dialog-confirm"]').click()
    await secondVisit
    await flushPromises()
    expect(wrapper.get('[data-testid="wizard-kind-port"]').attributes('aria-checked')).toBe('true')
    expect(wrapper.get('[data-testid="quick-port-portGameTcp"]').attributes('aria-pressed')).toBe('true')
    expect(mockCreateMutateAsync).not.toHaveBeenCalled()
  })

  it('shows non-blocking conflict hint from /services/preview and jumps to field on click', async () => {
    mockPreviewMutateAsync.mockResolvedValue({
      valid: false,
      errors: [
        { field: 'entry.frontend_url', message: 'Domain already in use' },
        { field: 'entry_agent_id', message: 'Entry node offline' }
      ],
      plan: null
    })

    const { wrapper } = await mountPage('/services/new?template=webEmby')
    await wrapper.get('[data-testid="web-backend-url-0"] input').setValue('http://192.168.1.20:8096')
    await wrapper.get('[data-testid="frontend-host-input"] input').setValue('dup.example.com')
    await settlePreview()

    // The footer names the fields; each message is at its field and linked to the control.
    const conflictChips = wrapper.findAll('[data-testid="preview-bar-conflict"]')
    expect(conflictChips.map((chip) => chip.text())).toEqual(['访问域名', '入口节点'])
    const domain = wrapper.get('[data-testid="frontend-host-input"] input')
    expect(domain.attributes('aria-invalid')).toBe('true')
    expect(domain.attributes('aria-describedby').split(' ').map((id) => document.getElementById(id)?.textContent).join(' '))
      .toContain('Domain already in use')
    expect(wrapper.get('[data-testid="workbench-nodes-block"]').text()).toContain('Entry node offline')
    await conflictChips[0].trigger('click')
    await flushPromises()
    expect(document.activeElement).toBe(wrapper.get('[data-testid="frontend-host-input"] input').element)

    // Multi-node entry_agent_id conflict focuses core node selector without opening routingRelay
    await conflictChips[1].trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-test="workbench-section-routing-relay"] .workbench-section__trigger').attributes('aria-expanded')).toBe('false')
    expect(document.activeElement).toBe(wrapper.get('[data-testid="wizard-entry-agent-select"] .resource-picker__trigger').element)
  })

  it('keeps a conflict at its field while other fields are edited, without blocking or outliving the next check', async () => {
    const conflict = { valid: false, errors: [{ field: 'entry.frontend_url', message: 'Domain already in use' }], plan: null }
    mockPreviewMutateAsync.mockResolvedValueOnce(conflict)
    const { wrapper } = await mountPage()
    const host = wrapper.get('[data-testid="frontend-host-input"] input')
    const address = wrapper.get('[data-testid="web-backend-url-0"] input')
    const shown = () => wrapper.get('[data-testid="service-web-entry-field"]').text().includes('Domain already in use')
    await address.setValue('http://192.168.1.20:8096')
    await host.setValue('dup.example.com')
    await settlePreview()
    expect(shown()).toBe(true)

    // Stays through the wait, the running check and a failed check.
    let finish
    mockPreviewMutateAsync.mockImplementationOnce(() => new Promise((resolve, reject) => { finish = reject }))
    await address.setValue('http://192.168.1.21:8096')
    expect(shown()).toBe(true)
    expect(host.attributes('aria-invalid')).toBe('true')
    expect(wrapper.find('[data-testid="preview-bar-loading"]').exists()).toBe(true)
    await settlePreview()
    expect(shown()).toBe(true)
    finish(new Error('offline'))
    await flushPromises()
    expect(shown()).toBe(true)
    expect(wrapper.find('[data-testid="preview-bar-unavailable"]').exists()).toBe(true)

    // The field itself was changed: the message no longer applies.
    mockPreviewMutateAsync.mockResolvedValueOnce(conflict)
    await host.setValue('dup2.example.com')
    expect(shown()).toBe(false)
    await settlePreview()
    expect(shown()).toBe(true)

    // Never blocks publishing, and goes away once a check passes.
    mockPreviewMutateAsync.mockResolvedValueOnce({ valid: true, plan_token: 'plan-ok', plan: DIRECT_PLAN })
    await address.setValue('http://192.168.1.22:8096')
    expect(submitButton(wrapper).attributes('disabled')).toBeUndefined()
    await submitButton(wrapper).trigger('click')
    await flushPromises()
    expect(document.body.querySelector('[data-testid="confirm-save-btn"]').disabled).toBe(false)
    expect(shown()).toBe(false)
  })

  it('shows the message of a rejected advanced setting in the footer and opens the setting on click', async () => {
    mockPreviewMutateAsync.mockResolvedValue({
      valid: false,
      errors: [
        { field: 'service_agent_id', message: 'Target node offline' },
        { field: 'options.timeouts', message: 'Timeout too large' },
        { message: 'Plan rejected' }
      ],
      plan: null
    })
    const { wrapper } = await mountPage()
    await wrapper.get('[data-testid="web-backend-url-0"] input').setValue('http://192.168.1.20:8096')
    await wrapper.get('[data-testid="frontend-host-input"] input').setValue('app.example.com')
    await settlePreview()
    const issues = wrapper.findAll('[data-testid="preview-bar-conflict"]')
    expect(issues.map((issue) => issue.text())).toEqual(['Target node offline', 'Timeout too large', 'Plan rejected'])
    expect(issues[2].element.tagName).toBe('SPAN')
    const toggle = wrapper.get('[data-testid="workbench-advanced-toggle"]')
    expect(toggle.text()).toContain('存在错误')

    await issues[0].trigger('click')
    await flushPromises()
    expect(toggle.attributes('aria-expanded')).toBe('true')
    expect(document.activeElement).toBe(wrapper.get('[data-testid="wizard-service-agent-select"] .resource-picker__trigger').element)
    await issues[1].trigger('click')
    await flushPromises()
    expect(document.activeElement).toBe(wrapper.get('[data-testid="timeout-dial-seconds"] input').element)
  })

  it('keeps a value typed in the collapsed settings visible as a count', async () => {
    const { wrapper } = await mountPage()
    const toggle = wrapper.get('[data-testid="workbench-advanced-toggle"]')
    await toggle.trigger('click')
    await wrapper.get('[data-testid="wizard-service-name-input"] input').setValue('My app')
    await toggle.trigger('click')
    expect(toggle.text()).toContain('已配置 1 项')
  })

  it('renders presets at top, entry-first order (entry -> backend) and emits entry-first missing chips in web and port modes', async () => {
    const { wrapper } = await mountPage()

    const presetsEl = wrapper.get('[data-testid="workbench-web-presets"]').element
    const webEntryEl = wrapper.get('[data-testid="service-web-entry-field"]').element
    const backendsEl = wrapper.get('[data-testid="service-backends-field"]').element

    expect(presetsEl.compareDocumentPosition(webEntryEl) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
    expect(webEntryEl.compareDocumentPosition(backendsEl) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()

    const webMissingIds = wrapper.findAll('[data-testid^="composer-missing-"]').map((n) => n.attributes('data-testid'))
    expect(webMissingIds).toEqual([
      'composer-missing-entry.frontend_url',
      'composer-missing-backends'
    ])

    // Switch to Port mode -> port entry precedes backends, and missing chips follow entry-first order
    await wrapper.get('[data-testid="wizard-kind-port"]').trigger('click')
    const portEntryEl = wrapper.get('[data-testid="service-port-entry-field"]').element
    const portBackendsEl = wrapper.get('[data-testid="service-backends-field"]').element
    expect(portEntryEl.compareDocumentPosition(portBackendsEl) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()

    const portMissingIds = wrapper.findAll('[data-testid^="composer-missing-"]').map((n) => n.attributes('data-testid'))
    expect(portMissingIds).toEqual([
      'composer-missing-entry.listen_port',
      'composer-missing-backends'
    ])

    // Port range mode puts listen_port_end before backends
    await wrapper.get('[data-testid="workbench-advanced-toggle"]').trigger('click')
    await wrapper.get('[data-testid="wizard-port-mode-range"]').trigger('click')
    expect(wrapper.findAll('[data-testid^="composer-missing-"]').map((n) => n.attributes('data-testid'))).toEqual([
      'composer-missing-entry.listen_port',
      'composer-missing-entry.listen_port_end',
      'composer-missing-backends'
    ])

    // TLS SNI mode puts sni_hosts before backends
    await wrapper.get('[data-testid="wizard-port-mode-tlsSni"]').trigger('click')
    expect(wrapper.findAll('[data-testid^="composer-missing-"]').map((n) => n.attributes('data-testid'))).toEqual([
      'composer-missing-entry.sni_hosts',
      'composer-missing-backends'
    ])
  })

  it('auto-prepends http:// on bare host:port blur, splits pasted port host:port, and offers node wildcard domain quick-fill', async () => {
    agentRows = [
      { id: 'local', name: 'Local Node', status: 'online', config_blocked: '', host: '*.dmit.example.com,cpa.example.com' },
      { id: 'edge-1', name: 'Edge HK', status: 'online', config_blocked: '', host: 'hk.example.com' }
    ]
    mockFetchAgentOptions.mockImplementation(async (params = {}) => {
      let rows = agentRows
      if (params.ids) rows = rows.filter((agent) => params.ids.includes(agent.id))
      if (params.status === 'online') rows = rows.filter((agent) => agent.status === 'online')
      if (params.status === 'upgrade') rows = []
      const size = params.pageSize || 50
      return {
        items: rows.slice(0, size).map((agent) => ({
          id: agent.id,
          name: agent.name,
          status: agent.status,
          online: agent.status === 'online',
          host: agent.host,
          tags: []
        })),
        total: rows.length,
        page: 1,
        page_size: size
      }
    })

    const { wrapper } = await mountPage()

    // Wildcard domain quick-fill pill from entry node
    await wrapper.get('[data-testid="wizard-template-webEmby"]').trigger('click')
    const domainPills = wrapper.findAll('[data-testid="frontend-domain-suggestion"]')
    expect(domainPills.length).toBeGreaterThanOrEqual(1)
    expect(domainPills[0].text()).toBe('*.dmit.example.com')
    await domainPills[0].trigger('click')
    const hostInput = wrapper.get('[data-testid="frontend-host-input"] input')
    expect(hostInput.element.value).toBe('emby.dmit.example.com')

    // Trimming whitespace, query/hash, and trailing slash on web entry
    await hostInput.setValue('  https://media.example.com/?tab=1#top  ')
    await hostInput.trigger('blur')
    expect(hostInput.element.value).toBe('media.example.com')

    // Web backend bare host:port auto-prepends http:// on blur; Docker loopback hint toggles accurately
    const webBackendInput = wrapper.get('[data-testid="web-backend-url-0"] input')
    await webBackendInput.setValue('192.168.1.20:8096')
    await webBackendInput.trigger('blur')
    expect(webBackendInput.element.value).toBe('http://192.168.1.20:8096')
    expect(wrapper.find('[data-testid="backend-docker-loopback-hint"]').exists()).toBe(false)

    await webBackendInput.setValue('localhost:8096')
    await webBackendInput.trigger('blur')
    expect(webBackendInput.element.value).toBe('http://localhost:8096')
    expect(wrapper.find('[data-testid="backend-docker-loopback-hint"]').exists()).toBe(true)

    // Existing https:// stays intact
    await webBackendInput.setValue('https://192.168.1.20:8443')
    await webBackendInput.trigger('blur')
    expect(webBackendInput.element.value).toBe('https://192.168.1.20:8443')

    // Port mode: pasting host:port into host input auto-splits into host + port
    await wrapper.get('[data-testid="wizard-kind-port"]').trigger('click')
    const portHostInput = wrapper.get('[data-testid="port-backend-host-0"] input')
    const portNumInput = wrapper.get('[data-testid="port-backend-port-0"] input')

    await portHostInput.trigger('paste', {
      clipboardData: { getData: () => '192.168.1.20:25565' }
    })
    expect(portHostInput.element.value).toBe('192.168.1.20')
    expect(portNumInput.element.value).toBe('25565')

    // Bracketed IPv6 host:port splits cleanly on blur, while raw IPv6 stays intact
    await portHostInput.setValue('[::1]:3306')
    await portHostInput.trigger('blur')
    expect(portHostInput.element.value).toBe('::1')
    expect(portNumInput.element.value).toBe('3306')

    await portHostInput.setValue('2001:db8::1')
    await portHostInput.trigger('blur')
    expect(portHostInput.element.value).toBe('2001:db8::1')
    expect(portNumInput.element.value).toBe('3306')
    expect(wrapper.get('[data-testid="workbench-path-summary"]').text()).toContain('[2001:db8::1]:3306')
  })

  it('shows a live forwarding path summary that updates with inputs, relay nodes, proxy preset, and strips backend credentials', async () => {
    const { wrapper } = await mountPage()
    const pathEl = () => wrapper.get('[data-testid="workbench-path-summary"]').text()

    expect(pathEl()).toContain('访问域名')
    expect(pathEl()).toContain('Local Node')
    expect(pathEl()).toContain('后端目标')

    await wrapper.get('[data-testid="frontend-host-input"] input').setValue('cinema.example.com')
    await wrapper.get('[data-testid="web-backend-url-0"] input').setValue('http://user:secret@192.168.1.20:8096/?token=abc')
    expect(pathEl()).toContain('https://cinema.example.com')
    expect(pathEl()).toContain('192.168.1.20:8096')
    expect(pathEl()).not.toMatch(/secret|token=abc/)

    // Cross-node Relay reflects in path summary
    await wrapper.get('[data-testid="workbench-advanced-toggle"]').trigger('click')
    await wrapper.get('[data-testid="workbench-cross-node-switch"] button').trigger('click')
    await pickNode(wrapper, 'wizard-service-agent-select', 'edge-1')
    expect(pathEl()).toContain('Relay')
    expect(pathEl()).toContain('Edge HK')

    // Port mode with quick proxy preset
    await wrapper.get('[data-testid="wizard-kind-port"]').trigger('click')
    await wrapper.get('[data-testid="quick-port-portProxy"]').trigger('click')
    expect(wrapper.get('[data-testid="quick-port-portProxy"]').attributes('aria-pressed')).toBe('true')
    expect(wrapper.find('[data-testid="wizard-proxy-no-backend"]').exists()).toBe(true)
    expect(pathEl()).toContain('TCP :1080')
    expect(pathEl()).toContain('动态代理出口')

    // Clicking quick proxy preset again reverts to TCP forwarding
    await wrapper.get('[data-testid="quick-port-portProxy"]').trigger('click')
    expect(wrapper.get('[data-testid="quick-port-portProxy"]').attributes('aria-pressed')).toBe('false')
    expect(wrapper.find('[data-testid="wizard-proxy-no-backend"]').exists()).toBe(false)
  })

  it('clears a linked proxy preset without discarding the port or leaving focus on a removed button', async () => {
    const { wrapper } = await mountPage('/services/new?kind=port&template=portProxy')
    const port = wrapper.get('[data-testid="port-listen-port-input"] input')
    expect(port.element.value).toBe('1080')
    await port.setValue('2080')
    const reset = wrapper.get('[data-testid="workbench-preset-reset"]')
    reset.element.focus()
    await reset.trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="proxy-auth-username"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="port-backend-host-0"] input').element.value).toBe('')
    expect(port.element.value).toBe('2080')
    expect(document.activeElement).toBe(port.element)
    expect(mockCreateMutateAsync).not.toHaveBeenCalled()
  })

  it('navigates from the live route to the matching web or port controls without submitting the draft', async () => {
    const { wrapper } = await mountPage()
    async function locate(step, field) {
      const button = wrapper.get(`[data-path-step="${step}"] button`)
      await button.trigger('click')
      await flushPromises()
      expect(document.activeElement).toBe(wrapper.get(`[data-testid="${field}"] input`).element)
    }
    await locate('entry', 'frontend-host-input')
    await locate('target', 'web-backend-url-0')
    await wrapper.get('[data-testid="wizard-kind-port"]').trigger('click')
    await locate('entry', 'port-listen-port-input')
    await locate('target', 'port-backend-host-0')
    await wrapper.get('[data-testid="quick-port-portProxy"]').trigger('click')
    expect(wrapper.find('[data-path-step="target"] button').exists()).toBe(false)
    expect(mockCreateMutateAsync).not.toHaveBeenCalled()
  })

  it('guides a new proxy user to the missing username without sending an incomplete preview', async () => {
    const { wrapper } = await mountPage()
    await wrapper.get('[data-testid="wizard-kind-port"]').trigger('click')
    await wrapper.get('[data-testid="quick-port-portProxy"]').trigger('click')
    await settlePreview()
    const selector = '[data-testid="composer-missing-entry.proxy_entry_auth.username"]'
    const user = wrapper.get('[data-testid="proxy-auth-username"] input')
    expect(wrapper.find('[data-testid="workbench-local-error-status"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="wizard-submit-btn"]').attributes('disabled')).toBeDefined()
    expect(mockPreviewMutateAsync).not.toHaveBeenCalled()
    await wrapper.get(selector).trigger('click')
    await flushPromises()
    expect(document.activeElement).toBe(user.element)
    expect(user.element.labels[0].textContent).toContain('用户名')
    expect(wrapper.get('[data-testid="proxy-auth-password"] input').element.labels[0].textContent).toContain('密码')
    await user.setValue('   ')
    expect(wrapper.find(selector).exists()).toBe(true)
    await user.setValue('proxy-user')
    expect(wrapper.find(selector).exists()).toBe(false)
    await user.setValue('')
    await wrapper.get('[data-testid="proxy-auth-switch"] button').trigger('click')
    expect(wrapper.find(selector).exists()).toBe(false)
    expect(wrapper.find('[data-testid="proxy-auth-username"]').exists()).toBe(false)
  })

  it('supports Ctrl+S and Cmd+S submission in create mode and focuses first invalid/missing field on error', async () => {
    const { wrapper } = await mountPage()
    const host = wrapper.get('[data-testid="frontend-host-input"] input')

    // Ctrl+S while required fields are empty prevents default and focuses first missing field
    const missingEvt = new KeyboardEvent('keydown', { key: 's', ctrlKey: true, bubbles: true, cancelable: true })
    host.element.dispatchEvent(missingEvt)
    await flushPromises()
    expect(missingEvt.defaultPrevented).toBe(true)
    expect(document.activeElement).toBe(host.element)
    expect(document.body.querySelector('[data-testid="confirm-save-btn"]')).toBeNull()

    // Invalid URL: Cmd+S focuses the invalid backend field
    await host.setValue('app.example.com')
    const backend = wrapper.get('[data-testid="web-backend-url-0"] input')
    await backend.setValue('ftp://invalid-scheme')
    const invalidEvt = new KeyboardEvent('keydown', { key: 's', metaKey: true, bubbles: true, cancelable: true })
    host.element.dispatchEvent(invalidEvt)
    await flushPromises()
    expect(invalidEvt.defaultPrevented).toBe(true)
    expect(document.activeElement).toBe(backend.element)
    expect(document.body.querySelector('[data-testid="confirm-save-btn"]')).toBeNull()

    // Valid draft: Ctrl+S opens publish confirmation modal
    await backend.setValue('http://192.168.1.20:8096')
    const validEvt = new KeyboardEvent('keydown', { key: 's', ctrlKey: true, bubbles: true, cancelable: true })
    host.element.dispatchEvent(validEvt)
    await flushPromises()
    expect(validEvt.defaultPrevented).toBe(true)
    expect(document.body.querySelector('[data-testid="confirm-save-btn"]')).not.toBeNull()
  })

  it('separates service type and one-click scene presets into two tiers and updates the visual mini-pipeline live', async () => {
    const { wrapper } = await mountPage()
    const kindTier = wrapper.get('[data-testid="workbench-kind-tier"]')
    const presetTier = wrapper.get('[data-testid="workbench-preset-tier"]')
    expect(kindTier.text()).toContain('服务类型')
    expect(presetTier.text()).toContain('一键场景预设')
    expect(kindTier.element.compareDocumentPosition(presetTier.element) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()

    const pipeline = () => wrapper.get('[data-testid="workbench-path-summary"]')
    expect(pipeline().text()).toContain('实时转发链路预览')
    expect(pipeline().text()).toContain('访问域名')
    expect(pipeline().text()).toContain('后端目标')

    await wrapper.get('[data-testid="frontend-host-input"] input').setValue('app.example.com')
    await wrapper.get('[data-testid="web-backend-url-0"] input').setValue('http://10.0.0.8:8096')
    expect(pipeline().text()).toContain('https://app.example.com')
    expect(pipeline().text()).toContain('http://10.0.0.8:8096')
    expect(pipeline().find('[data-path-step="entry"] .i-ph-lock-simple').exists()).toBe(true)

    // Switching to cross-node inserts Relay + target node steps into the live mini-pipeline
    await wrapper.get('[data-testid="workbench-advanced-toggle"]').trigger('click')
    await wrapper.get('[data-testid="workbench-cross-node-switch"] button').trigger('click')
    await pickNode(wrapper, 'wizard-service-agent-select', 'edge-1')
    expect(pipeline().text()).toContain('Relay 中继')
    expect(pipeline().text()).toContain('Edge HK')
    expect(pipeline().get('[data-path-step="entry"] .svc-wb__path-token').attributes('data-step-tone')).toBe('https')
    expect(pipeline().get('[data-path-step="entry-node"] .svc-wb__path-token').attributes('data-step-tone')).toBe('primary')
    expect(pipeline().get('[data-path-step="relay"] .svc-wb__path-token').attributes('data-step-tone')).toBe('relay')
    expect(pipeline().get('[data-path-step="service-node"] .svc-wb__path-token').attributes('data-step-tone')).toBe('info')
    expect(pipeline().get('[data-path-step="target"] .svc-wb__path-token').attributes('data-step-tone')).toBe('success')

    // Icon selection cards for web & port presets carry semantic tones and concise descriptions
    const embyCard = wrapper.get('[data-testid="wizard-template-webEmby"]')
    expect(embyCard.classes()).toContain('svc-wb__preset-card')
    expect(embyCard.attributes('data-preset-tone')).toBe('udp')
    expect(embyCard.find('.svc-wb__preset-icon-tray').exists()).toBe(true)
    expect(embyCard.find('.svc-wb__preset-desc').text().trim().length).toBeGreaterThan(0)

    await wrapper.get('[data-testid="wizard-kind-port"]').trigger('click')
    const sshCard = wrapper.get('[data-testid="quick-port-portSsh"]')
    expect(sshCard.classes()).toContain('svc-wb__preset-card')
    expect(sshCard.attributes('data-preset-tone')).toBe('tcp')
    expect(sshCard.find('.svc-wb__preset-desc').text()).toContain(':2222')
    await sshCard.trigger('click')
    expect(pipeline().get('[data-path-step="entry"] .svc-wb__path-token').attributes('data-step-tone')).toBe('tcp')
    expect(sshCard.find('.svc-wb__preset-check').exists()).toBe(true)

  })
})

describe('ServiceCreatePage en-US zero-leak', () => {
  useEnglishLocale()

  it('renders unified workbench, expanded advanced sections, port modes, and result without leaked Chinese', async () => {
    mockPreviewMutateAsync.mockResolvedValue({
      valid: true,
      errors: [],
      plan: { ...DIRECT_PLAN, certificate: { action: 'reuse', domain: 'media.example.com' } }
    })
    mockCreateMutateAsync.mockResolvedValue({
      service: { id: 7, kind: 'web', status: 'active', entry_agent_id: 'local', entry: { frontend_url: 'https://media.example.com' }, nodes: [{ agent_id: 'local', name: 'Local Node', roles: ['entry'], state: 'applied' }] }
    })

    const { wrapper } = await mountPage()
    expect(collectLeakedChinese(wrapper.element)).toEqual([])

    await wrapper.get('[data-testid="wizard-template-webEmby"]').trigger('click')
    await wrapper.get('[data-testid="frontend-host-input"] input').setValue('media.example.com')
    await wrapper.get('[data-testid="web-backend-url-0"] input').setValue('http://192.168.1.20:8096')
    await wrapper.get('[data-testid="workbench-advanced-toggle"]').trigger('click')
    for (const trigger of wrapper.findAll('.workbench-section__trigger')) {
      await trigger.trigger('click')
    }
    await settlePreview()
    expect(collectLeakedChinese(wrapper.element)).toEqual([])

    await submitButton(wrapper).trigger('click')
    await flushPromises()
    expect(collectLeakedChinese(document.body)).toEqual([])
    document.body.querySelector('[data-testid="confirm-save-btn"]').click()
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
