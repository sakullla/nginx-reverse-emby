import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import { flushPromises, mount, RouterLinkStub } from '@vue/test-utils'
import { nextTick, reactive } from 'vue'
import LogsPage from './LogsPage.vue'
import { setLocale } from '../i18n'
import { resetModalStack } from '../composables/useModalStack'

const mockRoute = reactive({ query: {} })
const mockRouter = {
  push: vi.fn(() => Promise.resolve()),
  replace: vi.fn(() => Promise.resolve()),
  resolve: vi.fn((path) => ({ href: typeof path === 'string' ? path : '/services' }))
}

const fetchAgentsMock = vi.fn()
const fetchAllServicesMock = vi.fn()
const fetchAgentAccessLogsMock = vi.fn()
const fetchAgentRuntimeLogsMock = vi.fn()
const fetchAuditEventsPageMock = vi.fn()
const clearAuditEventsMock = vi.fn()

vi.mock('vue-router', () => ({
  useRoute: () => mockRoute,
  useRouter: () => mockRouter
}))

// Server stand-ins over the test fleet: /agents/options (ids, status, page),
// one /services page and GET /services/:id. fetchAgentsMock and
// fetchAllServicesMock hold the data (and failures) of each test.
function toOption(agent) {
  return { id: agent.id, name: agent.name, status: agent.status, online: agent.status !== 'offline', tags: [], host: '' }
}
const fetchAgentOptionsMock = vi.fn(async (params = {}) => {
  let rows = await fetchAgentsMock()
  if (Array.isArray(params.ids)) rows = rows.filter((agent) => params.ids.includes(agent.id))
  if (params.status === 'online') rows = rows.filter((agent) => agent.status !== 'offline')
  return { items: rows.slice(0, params.pageSize || 50).map(toOption), total: rows.length, page: 1, page_size: params.pageSize || 50 }
})
const fetchServicesPageMock = vi.fn(async () => {
  const items = await fetchAllServicesMock()
  return { items, total: items.length, page: 1, page_size: 100 }
})
const fetchServiceMock = vi.fn(async (id) => (await fetchAllServicesMock()).find((item) => String(item.id) === String(id)) || null)

vi.mock('../api', () => ({
  fetchAgentOptions: (...args) => fetchAgentOptionsMock(...args),
  fetchServicesPage: (...args) => fetchServicesPageMock(...args),
  fetchService: (...args) => fetchServiceMock(...args),
  fetchAgents: () => { throw new Error('the logs page must not load every node') },
  fetchAllServices: () => { throw new Error('the logs page must not load every service') }
}))

const nodePickerOpenMock = vi.fn()
const NodePickerStub = {
  name: 'NodePicker',
  inheritAttrs: false,
  props: ['modelValue', 'placeholder', 'kind', 'clearable', 'disabled', 'ariaLabel'],
  emits: ['update:modelValue'],
  methods: {
    open: () => nodePickerOpenMock()
  },
  template: '<div class="node-picker-stub" :data-testid="$attrs[\'data-testid\']">{{ modelValue }}</div>'
}

vi.mock('../api/logs', () => ({
  fetchAgentAccessLogs: (...args) => fetchAgentAccessLogsMock(...args),
  fetchAgentRuntimeLogs: (...args) => fetchAgentRuntimeLogsMock(...args)
}))

vi.mock('../api/access', () => ({
  fetchAuditEventsPage: (...args) => fetchAuditEventsPageMock(...args),
  clearAuditEvents: (...args) => clearAuditEventsMock(...args)
}))

const mountedWrappers = []

function trackMount(options = {}) {
  const wrapper = mount(LogsPage, {
    attachTo: document.body,
    ...options,
    global: { ...(options.global || {}), stubs: { RouterLink: RouterLinkStub, NodePicker: NodePickerStub, ...(options.global?.stubs || {}) } }
  })
  mountedWrappers.push(wrapper)
  return wrapper
}

// Secondary log filters live in the FilterToolbar panel; open it on demand.
async function filterControl(wrapper, selector) {
  const found = wrapper.find(selector)
  if (found.exists()) return found
  await wrapper.get('[data-testid="filter-toolbar-trigger"]').trigger('click')
  await nextTick()
  return wrapper.get(selector)
}

// Node selection goes through NodePicker (server-side search) in the filter panel.
async function pickNode(wrapper, testId, id) {
  await filterControl(wrapper, `[data-testid="${testId}"]`)
  const picker = wrapper.findAllComponents({ name: 'NodePicker' }).find((item) => item.attributes('data-testid') === testId)
  if (!picker) throw new Error(`NodePicker ${testId} not found`)
  picker.vm.$emit('update:modelValue', id)
  await nextTick()
  await flushPromises()
}

async function chooseMore(wrapper, id) {
  await wrapper.get('[data-testid="list-more-trigger"]').trigger('click')
  await nextTick()
  document.querySelector(`[data-testid="list-more-item-${id}"]`).click()
  await nextTick()
}

describe('LogsPage', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    setLocale('zh-CN', { persist: false })
    mockRoute.query = {}
    fetchAgentsMock.mockResolvedValue([
      { id: 'local', name: 'Local Node', is_local: true, status: 'online' },
      { id: 'edge-offline', name: 'Edge Offline', is_local: false, status: 'offline' }
    ])
    fetchAllServicesMock.mockResolvedValue([
      {
        id: 12,
        kind: 'web',
        name: 'Media Theater',
        entry_agent_id: 'local',
        entry: { frontend_url: 'https://media.example.com' }
      },
      {
        id: 5,
        kind: 'port',
        name: 'Minecraft Server',
        entry_agent_id: 'local',
        entry: { protocol: 'tcp', listen_host: '0.0.0.0', listen_port: 8443 }
      }
    ])
    fetchAgentAccessLogsMock.mockResolvedValue({
      agent_id: 'local',
      enabled: true,
      entries: [
        {
          timestamp: '2026-12-15T12:00:00Z',
          protocol: 'https',
          service_id: 12,
          client_ip: '203.0.113.10',
          method: 'GET',
          host: 'media.example.com',
          path: '/play?token=[REDACTED]',
          upstream: 'http://127.0.0.1:8096',
          status: 200,
          outcome: 'ok',
          duration_ms: 14,
          bytes_in: 128,
          bytes_out: 4096,
          headers: { 'x-forwarded-for': '203.0.113.10' }
        },
        {
          timestamp: '2026-12-15T12:00:05Z',
          protocol: 'https',
          service_id: 99,
          client_ip: '203.0.113.11',
          method: 'POST',
          host: 'api.example.com',
          path: '/v1/fail',
          upstream: 'http://127.0.0.1:9000',
          status: 502,
          outcome: 'error',
          duration_ms: 620,
          bytes_in: 256,
          bytes_out: 512,
          error: 'dial tcp 127.0.0.1:9000: connect: connection refused'
        }
      ],
      total: 2,
      truncated: false
    })
    fetchAgentRuntimeLogsMock.mockResolvedValue({
      agent_id: 'local',
      enabled: true,
      entries: [
        {
          timestamp: '2026-12-15T12:02:00Z',
          level: 'error',
          source: 'http.proxy',
          message: 'upstream TLS handshake failed for backend 10.0.0.8:443: x509 certificate expired'
        },
        {
          timestamp: '2026-12-15T12:01:30Z',
          level: 'warn',
          source: 'sync.client',
          message: 'heartbeat latency exceeded 1500ms'
        }
      ],
      total: 2,
      truncated: false
    })
    fetchAuditEventsPageMock.mockResolvedValue({
      audit_events: [
        {
          id: 'audit_1',
          actor_id: 'bootstrap',
          action: 'http_rule.create',
          target_kind: 'http_rule',
          target_id: 'local:12',
          service_id: 12,
          result: 'succeeded',
          metadata: {
            method: 'POST',
            request: {
              basic_auth: '[REDACTED]',
              long_note: 'A'.repeat(240) + '__END_MARKER__'
            }
          },
          created_at: '2026-12-15T12:01:00Z'
        },
        {
          id: 'audit_l4',
          actor_id: 'admin',
          action: 'l4_rule.update',
          target_kind: 'l4_rule',
          target_id: 'local:5',
          result: 'succeeded',
          metadata: { listen_port: 8443 },
          created_at: '2026-12-15T12:00:30Z'
        },
        {
          id: 'audit_svc',
          actor_id: 'admin',
          action: 'service.update',
          target_kind: 'service',
          target_id: '12',
          service_id: 12,
          result: 'succeeded',
          metadata: { name: 'Media Theater' },
          created_at: '2026-12-15T12:00:10Z'
        }
      ],
      next_cursor: 'cursor_2',
      has_more: true,
      total: 80,
      page: 1,
      limit: 50,
      total_pages: 2
    })
    clearAuditEventsMock.mockResolvedValue({ ok: true, deleted: 80 })
  })

  afterEach(() => {
    while (mountedWrappers.length) {
      mountedWrappers.pop().unmount()
    }
    resetModalStack()
    document.body.innerHTML = ''
    vi.useRealTimers()
    vi.restoreAllMocks()
  })

  it('keeps stale rows on refresh failure but removes them on a different query or node', async () => {
    const wrapper = trackMount()
    await flushPromises()
    fetchAgentAccessLogsMock.mockRejectedValueOnce(new Error('timeout'))
    await wrapper.get('[data-testid="access-refresh-btn"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="logs-access-error"]').text()).toContain('上次')
    expect(wrapper.findAll('[data-testid="access-log-row"]')).toHaveLength(2)

    fetchAgentAccessLogsMock.mockRejectedValueOnce(new Error('timeout again'))
    await wrapper.get('[data-testid="access-show-errors"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="logs-access-error"]').text()).toContain('timeout again')
    expect(wrapper.find('[data-testid="access-log-row"]').exists()).toBe(false)
    expect(wrapper.text()).not.toContain('没有匹配')

    await wrapper.get('[data-testid="access-retry-btn"]').trigger('click')
    await flushPromises()
    expect(wrapper.findAll('[data-testid="access-log-row"]')).toHaveLength(1)
    expect(wrapper.get('[data-testid="access-log-row"]').text()).toContain('502')
    await pickNode(wrapper, 'access-filter-agent', 'edge-offline')
    expect(wrapper.find('[data-testid="access-log-row"]').exists()).toBe(false)
    fetchAgentsMock.mockResolvedValueOnce([{ id: 'edge-offline', name: 'Recovered', status: 'online' }])
    await wrapper.get('[data-testid="logs-agent-offline"] button').trigger('click')
    await flushPromises()
    expect(fetchAgentAccessLogsMock).toHaveBeenLastCalledWith('edge-offline', expect.any(Object))
    expect(wrapper.find('[data-testid="logs-agent-offline"]').exists()).toBe(false)
  })

  // Keyword search on every tab: 400ms debounce, trimmed q, and clearing
  // (including whitespace-only input) queries immediately and drops any

  it('keeps the original incident window and target through polling, latest, restore and tab changes', async () => {
    vi.useFakeTimers()
    const route = { agent_id: 'local', service_id: '12', alert_at: '2026-12-31T14:32:00+08:00' }
    const bounds = { since: '2026-12-31T06:17:00.000Z', until: '2026-12-31T06:47:00.000Z' }
    mockRoute.query = { ...route, q: 'private phrase', token: 'destination-secret' }
    fetchAgentAccessLogsMock.mockResolvedValue({ entries: [{ timestamp: route.alert_at, service_id: 12 }] })
    fetchAgentRuntimeLogsMock.mockResolvedValue({ entries: [] })
    fetchAuditEventsPageMock.mockResolvedValue({ audit_events: [] })
    const wrapper = trackMount()
    await flushPromises()
    const initial = expect.objectContaining({ ...bounds, service_id: '12', q: '' })
    expect(fetchAgentAccessLogsMock).toHaveBeenLastCalledWith('local', initial)
    const label = wrapper.get('[data-testid="logs-window"]').text()
    expect(label).toContain('UTC')
    expect(wrapper.get('[data-testid="logs-scope"]').text()).toContain('Media Theater')
    await chooseMore(wrapper, 'auto-refresh')
    await flushPromises()
    const calls = fetchAgentAccessLogsMock.mock.calls.length
    await vi.advanceTimersByTimeAsync(10010)
    await flushPromises()
    expect(fetchAgentAccessLogsMock.mock.calls.length).toBeGreaterThan(calls)
    expect(fetchAgentAccessLogsMock).toHaveBeenLastCalledWith('local', initial)
    expect(wrapper.get('[data-testid="logs-window"]').text()).toBe(label)
    await wrapper.get('[data-testid="logs-latest"]').trigger('click')
    await flushPromises()
    expect(fetchAgentAccessLogsMock).toHaveBeenLastCalledWith('local', expect.objectContaining({
      service_id: '12', since: '', until: ''
    }))
    expect(wrapper.find('[data-testid="logs-window"]').exists()).toBe(false)
    await wrapper.get('[data-testid="logs-restore"]').trigger('click')
    await flushPromises()
    expect(fetchAgentAccessLogsMock).toHaveBeenLastCalledWith('local', initial)
    await wrapper.get('[data-testid="logs-tab-runtime"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="logs-scope-note"]').text()).toContain('按节点采集')
    expect(fetchAgentRuntimeLogsMock).toHaveBeenLastCalledWith('local', expect.objectContaining(bounds))
    expect(fetchAgentRuntimeLogsMock.mock.calls.at(-1)[1]).not.toHaveProperty('service_id')
    expect(mockRouter.replace).toHaveBeenLastCalledWith({ query: { ...route, tab: 'runtime' } })
    await wrapper.get('[data-testid="logs-tab-audit"]').trigger('click')
    await flushPromises()
    expect(fetchAuditEventsPageMock).toHaveBeenLastCalledWith(expect.objectContaining({
      ...bounds, target_kind: 'service', target_id: '12'
    }))
    expect(mockRouter.replace).toHaveBeenLastCalledWith({ query: { ...route, tab: 'audit' } })
  })

  it('rejects unrelated service, time and audit responses if a server ignores the requested filters', async () => {
    mockRoute.query = { service_id: '12', alert_at: '2026-12-15T12:00:00Z' }
    fetchAgentAccessLogsMock.mockResolvedValueOnce({ entries: [{ service_id: 5, host: 'other.invalid' }] })
    fetchAgentRuntimeLogsMock.mockResolvedValueOnce({ entries: [{
      timestamp: '2026-12-15T11:00:00Z', message: 'outside the requested time'
    }] })
    fetchAuditEventsPageMock.mockResolvedValueOnce({ audit_events: [{
      target_kind: 'service', target_id: '5', action: 'other.action'
    }] })
    const wrapper = trackMount()
    await flushPromises()
    for (const tab of ['access', 'runtime', 'audit']) {
      await wrapper.get('[data-testid="logs-tab-' + tab + '"]').trigger('click')
      await flushPromises()
      expect(wrapper.text()).toContain('与所选对象或时段不符')
      expect(wrapper.text()).not.toMatch(/other.invalid|outside the requested time|other.action/)
      expect(wrapper.find('.logs-row').exists()).toBe(false)
    }
  })
})
