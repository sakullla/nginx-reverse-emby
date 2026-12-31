import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import { flushPromises, mount, RouterLinkStub } from '@vue/test-utils'
import { nextTick, reactive } from 'vue'
import LogsPage from './LogsPage.vue'
import { setLocale } from '../i18n'
import { resetModalStack } from '../composables/useModalStack'
import { collectLeakedChinese } from '../test/zeroLeak'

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

async function selectBaseOption(wrapper, testId, value) {
  const selectRoot = await filterControl(wrapper, `[data-testid="${testId}"]`)
  await selectRoot.get('.base-select__trigger').trigger('click')
  await nextTick()
  const listId = selectRoot.get('.base-select__trigger').attributes('aria-controls')
  const listEl = listId ? document.getElementById(listId) : document.querySelector('.base-select__list')
  if (!listEl) throw new Error(`BaseSelect list not found for ${testId}`)
  const option = listEl.querySelector(`.base-select__option[data-value="${value}"]`)
  if (!option) throw new Error(`BaseSelect option "${value}" not found for ${testId}`)
  option.dispatchEvent(new MouseEvent('click', { bubbles: true }))
  await nextTick()
  await flushPromises()
}

async function chooseMore(wrapper, id) {
  await wrapper.get('[data-testid="list-more-trigger"]').trigger('click')
  await nextTick()
  document.querySelector(`[data-testid="list-more-item-${id}"]`).click()
  await nextTick()
}

const openAuditClearDialog = wrapper => chooseMore(wrapper, 'clear')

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

  it('uses BaseSelect controls (no raw selects), loads access logs with service names and #id fallback, and navigates to service detail on link click', async () => {
    const wrapper = trackMount()
    await flushPromises()

    expect(wrapper.findAll('select')).toHaveLength(0)
    // One filtered services page (services through the selected node).
    expect(fetchServicesPageMock).toHaveBeenCalledTimes(1)
    expect(fetchServicesPageMock).toHaveBeenCalledWith(expect.objectContaining({ viaAgentId: 'local', pageSize: 100 }))
    expect(fetchAgentAccessLogsMock).toHaveBeenCalledWith('local', expect.objectContaining({ limit: 200, service_id: '' }))

    const tableText = wrapper.get('[data-testid="access-logs-table"]').text()
    expect(tableText).toContain('media.example.com/play?token=[REDACTED]')
    expect(tableText).toContain('connection refused')
    expect(tableText).toContain('200')
    expect(tableText).toContain('Media Theater')
    expect(wrapper.get('[data-testid="access-service-link"]').attributes('title')).toContain('#12')
    expect(tableText).toContain('#99')

    const metricsText = wrapper.get('[data-testid="logs-metrics-strip"]').text()
    expect(metricsText).toContain('2')
    expect(metricsText).toContain('1')
    // The node whose records are listed stays in sight without opening filters.
    expect(metricsText).toContain('Local Node')

    // Clicking the service link navigates to /services/12 without opening the detail drawer
    const serviceLinks = wrapper.findAll('[data-testid="access-service-link"]')
    expect(serviceLinks[0].attributes('href')).toBe('/services/12')
    await serviceLinks[0].trigger('click')
    await nextTick()
    expect(mockRouter.push).toHaveBeenCalledWith('/services/12')
    expect(document.querySelector('[data-testid="log-detail-drawer"]')).toBeNull()
  })

  it('filters access logs by service_id via the Service dropdown', async () => {
    const wrapper = trackMount()
    await flushPromises()

    await selectBaseOption(wrapper, 'access-filter-service', '12')
    expect(fetchAgentAccessLogsMock).toHaveBeenLastCalledWith(
      'local',
      expect.objectContaining({ service_id: '12', limit: 200 })
    )
    const lastCallParams = fetchAgentAccessLogsMock.mock.calls.at(-1)[1]
    expect(lastCallParams).not.toHaveProperty('rule_id')
  })

  it('keeps access logs working with #id fallback when service catalog lookup fails', async () => {
    fetchAllServicesMock.mockRejectedValueOnce(new Error('services unavailable'))

    const wrapper = trackMount()
    await flushPromises()

    expect(wrapper.find('[data-testid="logs-access-error"]').exists()).toBe(false)
    const tableText = wrapper.get('[data-testid="access-logs-table"]').text()
    expect(tableText).toContain('#12')
    expect(tableText).toContain('#99')
  })

  it('supports access status filter pills including client-side errors-only filtering', async () => {
    const wrapper = trackMount()
    await flushPromises()

    await (await filterControl(wrapper, '[data-testid="access-status-pill-4xx"]')).trigger('click')
    await flushPromises()
    expect(fetchAgentAccessLogsMock).toHaveBeenLastCalledWith(
      'local',
      expect.objectContaining({ status_class: '4xx' })
    )

    await (await filterControl(wrapper, '[data-testid="access-status-pill-errors"]')).trigger('click')
    await flushPromises()
    expect(fetchAgentAccessLogsMock).toHaveBeenLastCalledWith(
      'local',
      expect.objectContaining({ status_class: '' })
    )
    const rows = wrapper.findAll('[data-testid="access-log-row"]')
    expect(rows).toHaveLength(1)
    expect(rows[0].text()).toContain('502')
    expect(rows[0].text()).not.toContain('200')
  })

  it('renders disabled banner when agent reports access logging disabled', async () => {
    fetchAgentAccessLogsMock.mockResolvedValueOnce({
      agent_id: 'local',
      enabled: false,
      entries: [],
      total: 0,
      truncated: false
    })
    const wrapper = trackMount()
    await flushPromises()

    expect(wrapper.find('[data-testid="logs-access-disabled"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="logs-access-disabled"]').text()).toContain('访问日志已关闭')
  })

  it('shows offline banner when switching to an offline remote agent on access and runtime tabs', async () => {
    const wrapper = trackMount()
    await flushPromises()

    await pickNode(wrapper, 'access-filter-agent', 'edge-offline')

    expect(wrapper.find('[data-testid="logs-agent-offline"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="logs-agent-offline"]').text()).toContain('离线')

    await wrapper.get('[data-testid="logs-tab-runtime"]').trigger('click')
    await flushPromises()

    expect(fetchAgentRuntimeLogsMock).not.toHaveBeenCalled()
    expect(wrapper.find('[data-testid="logs-agent-offline"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="logs-agent-offline"]').text()).toContain('Edge Offline')
  })

  it('opens the node choice from the current node name and keeps it out of the active filters', async () => {
    const wrapper = trackMount()
    await flushPromises()
    expect(wrapper.find('[data-testid="access-filter-agent"]').exists()).toBe(false)

    await wrapper.get('[data-testid="logs-current-node"]').trigger('click')
    await nextTick()
    expect(wrapper.find('[data-testid="access-filter-agent"]').exists()).toBe(true)
    await pickNode(wrapper, 'access-filter-agent', 'edge-offline')
    expect(wrapper.get('[data-testid="logs-current-node"]').text()).toBe('Edge Offline')
    expect(wrapper.find('[data-testid="filter-toolbar-chips"]').exists()).toBe(false)

    await wrapper.get('[data-testid="logs-tab-audit"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="logs-current-node"]').exists()).toBe(false)
  })

  it('passes RFC3339 since/until from quick time-range pills and custom inputs on access logs', async () => {
    const wrapper = trackMount()
    await flushPromises()

    await (await filterControl(wrapper, '[data-testid="access-time-pill-1h"]')).trigger('click')
    await flushPromises()
    const presetCall = fetchAgentAccessLogsMock.mock.calls.at(-1)[1]
    expect(presetCall.since).toMatch(/^\d{4}-\d{2}-\d{2}T.*Z$/)
    expect(presetCall.until).toMatch(/^\d{4}-\d{2}-\d{2}T.*Z$/)

    await (await filterControl(wrapper, '[data-testid="access-time-pill-custom"]')).trigger('click')
    await nextTick()
    await (await filterControl(wrapper, '[data-testid="access-filter-since"]')).setValue('2026-12-15T10:00')
    await (await filterControl(wrapper, '[data-testid="access-filter-until"]')).setValue('2026-12-15T12:00')
    await (await filterControl(wrapper, 'form.logs-custom-time')).trigger('submit')
    await flushPromises()

    const customCall = fetchAgentAccessLogsMock.mock.calls.at(-1)[1]
    expect(customCall.since).toBe(new Date('2026-12-15T10:00').toISOString())
    expect(customCall.until).toBe(new Date('2026-12-15T12:00').toISOString())
  })

  it('loads Node Runtime Logs tab, syncs ?tab=runtime, and supports level and time pills', async () => {
    const wrapper = trackMount()
    await flushPromises()

    await wrapper.get('[data-testid="logs-tab-runtime"]').trigger('click')
    await flushPromises()

    expect(mockRouter.replace).toHaveBeenCalledWith({ query: { tab: 'runtime' } })
    expect(fetchAgentRuntimeLogsMock).toHaveBeenCalledWith('local', expect.objectContaining({ limit: 200 }))
    const runtimeTable = wrapper.get('[data-testid="runtime-logs-table"]').text()
    expect(runtimeTable).toContain('http.proxy')
    expect(runtimeTable).toContain('upstream TLS handshake failed')
    expect(runtimeTable).toContain('ERROR')

    await (await filterControl(wrapper, '[data-testid="runtime-level-pill-error"]')).trigger('click')
    await flushPromises()
    expect(fetchAgentRuntimeLogsMock).toHaveBeenLastCalledWith(
      'local',
      expect.objectContaining({ level: 'error', limit: 200 })
    )

    await (await filterControl(wrapper, '[data-testid="runtime-time-pill-6h"]')).trigger('click')
    await flushPromises()
    const runtimeTimeCall = fetchAgentRuntimeLogsMock.mock.calls.at(-1)[1]
    expect(runtimeTimeCall.since).toMatch(/^\d{4}-\d{2}-\d{2}T.*Z$/)
    expect(runtimeTimeCall.until).toMatch(/^\d{4}-\d{2}-\d{2}T.*Z$/)
  })

  it('maps legacy http_rule/l4_rule and service audit targets to clickable service links, filters, paginates, and clears audit logs', async () => {
    const wrapper = trackMount()
    await flushPromises()

    await wrapper.get('[data-testid="logs-tab-audit"]').trigger('click')
    await flushPromises()

    expect(fetchAuditEventsPageMock).toHaveBeenCalledWith(expect.objectContaining({ limit: 50, page: 1 }))
    const auditTable = wrapper.get('[data-testid="audit-logs-table"]')
    expect(auditTable.text()).toContain('http_rule.create')
    expect(auditTable.text()).not.toContain('[REDACTED]')

    // Legacy http_rule (local:12) -> /services/12, legacy l4_rule (local:5) -> /services/5, service (12) -> /services/12
    const auditLinks = auditTable.findAll('[data-testid="audit-service-link"]')
    expect(auditLinks).toHaveLength(3)
    expect(auditLinks[0].attributes('href')).toBe('/services/12')
    expect(auditLinks[0].text()).toContain('Media Theater (#12)')
    expect(auditLinks[1].attributes('href')).toBe('/services/5')
    expect(auditLinks[1].text()).toContain('Minecraft Server (#5)')
    expect(auditLinks[2].attributes('href')).toBe('/services/12')

    // The raw legacy target stays available for traceability
    expect(auditLinks[0].attributes('title')).toContain('http_rule:local:12')
    expect(auditLinks[1].attributes('title')).toContain('l4_rule:local:5')

    // Clicking an audit service link navigates without opening drawer
    await auditLinks[1].trigger('click')
    await nextTick()
    expect(mockRouter.push).toHaveBeenCalledWith('/services/5')
    expect(document.querySelector('[data-testid="log-detail-drawer"]')).toBeNull()

    await (await filterControl(wrapper, '[data-testid="audit-result-pill-failed"]')).trigger('click')
    await flushPromises()
    expect(fetchAuditEventsPageMock).toHaveBeenLastCalledWith(
      expect.objectContaining({ result: 'failed', page: 1 })
    )

    await (await filterControl(wrapper, '[data-testid="audit-time-pill-24h"]')).trigger('click')
    await flushPromises()
    const auditTimeCall = fetchAuditEventsPageMock.mock.calls.at(-1)[0]
    expect(auditTimeCall.since).toMatch(/^\d{4}-\d{2}-\d{2}T.*Z$/)
    expect(auditTimeCall.until).toMatch(/^\d{4}-\d{2}-\d{2}T.*Z$/)

    fetchAuditEventsPageMock.mockResolvedValueOnce({
      audit_events: [
        {
          id: 'audit_2',
          actor_id: 'bootstrap',
          action: 'alert_channel.create',
          target_kind: 'alert_channel',
          target_id: 'ch_1',
          result: 'succeeded',
          metadata: {},
          created_at: '2026-12-15T11:59:00Z'
        }
      ],
      next_cursor: '',
      has_more: false,
      total: 80,
      page: 2,
      limit: 50,
      total_pages: 2
    })

    await wrapper.get('[data-testid="audit-next-page"]').trigger('click')
    await flushPromises()

    expect(fetchAuditEventsPageMock).toHaveBeenLastCalledWith(expect.objectContaining({ limit: 50, page: 2 }))
    expect(wrapper.get('[data-testid="audit-logs-table"]').text()).toContain('alert_channel.create')
    // Non-service audit targets do not render a service link
    expect(wrapper.get('[data-testid="audit-logs-table"]').findAll('[data-testid="audit-service-link"]')).toHaveLength(0)

    await openAuditClearDialog(wrapper)
    expect(document.querySelector('[role="alertdialog"]').textContent).toContain('包括当前筛选范围外')
    document.querySelector('[data-test="confirm-dialog-cancel"]').click()
    await nextTick()
    expect(clearAuditEventsMock).not.toHaveBeenCalled()

    fetchAuditEventsPageMock.mockResolvedValueOnce({
      audit_events: [],
      next_cursor: '',
      has_more: false,
      total: 0,
      page: 1,
      limit: 50,
      total_pages: 0
    })

    await openAuditClearDialog(wrapper)
    document.querySelector('[data-test="confirm-dialog-confirm"]').click()
    await flushPromises()

    expect(clearAuditEventsMock).toHaveBeenCalledTimes(1)
    expect(wrapper.get('[data-testid="logs-audit-notice"]').text()).toContain('80')
  })

  it('opens LogDetailDrawer with clickable service link, full untruncated metadata, error text, and copy actions', async () => {
    const writeTextMock = vi.fn().mockResolvedValue(undefined)
    Object.defineProperty(navigator, 'clipboard', {
      value: { writeText: writeTextMock },
      configurable: true
    })

    const wrapper = trackMount()
    await flushPromises()

    // Click the second access row (with 502 error)
    const accessRows = wrapper.findAll('[data-testid="access-log-row"]')
    await accessRows[1].trigger('click')
    await nextTick()

    const drawer = document.querySelector('[data-testid="log-detail-drawer"]')
    expect(drawer).not.toBeNull()
    expect(drawer.querySelector('[data-testid="log-detail-error"]').textContent).toContain(
      'dial tcp 127.0.0.1:9000: connect: connection refused'
    )
    expect(drawer.querySelector('[data-testid="log-detail-raw-json"]').textContent).toContain('"status": 502')

    const accessDrawerServiceLink = drawer.querySelector('[data-testid="log-detail-service-link"]')
    expect(accessDrawerServiceLink).not.toBeNull()
    expect(accessDrawerServiceLink.getAttribute('href')).toBe('/services/99')

    drawer.querySelector('[data-testid="log-detail-copy-json"]').click()
    await flushPromises()
    expect(writeTextMock).toHaveBeenCalledWith(expect.stringContaining('"status": 502'))

    drawer.querySelector('[data-testid="log-detail-copy-summary"]').click()
    await flushPromises()
    expect(writeTextMock).toHaveBeenLastCalledWith(expect.stringContaining('api.example.com/v1/fail'))

    drawer.querySelector('[data-testid="log-detail-close"]').click()
    await nextTick()
    expect(document.querySelector('[data-testid="log-detail-drawer"]')).toBeNull()

    // Switch to Audit tab and verify untruncated pretty JSON metadata (>180 chars) + Related Service link
    await wrapper.get('[data-testid="logs-tab-audit"]').trigger('click')
    await flushPromises()
    await wrapper.findAll('[data-testid="audit-log-row"]')[0].trigger('click')
    await nextTick()

    const auditDrawer = document.querySelector('[data-testid="log-detail-drawer"]')
    expect(auditDrawer).not.toBeNull()
    const metadataText = auditDrawer.querySelector('[data-testid="log-detail-metadata"]').textContent
    expect(metadataText).toContain('__END_MARKER__')
    expect(metadataText).toContain('\n')

    const auditServiceLink = auditDrawer.querySelector('[data-testid="log-detail-service-link"]')
    expect(auditServiceLink).not.toBeNull()
    expect(auditServiceLink.getAttribute('href')).toBe('/services/12')
    expect(auditServiceLink.textContent).toContain('Media Theater (#12)')
    auditServiceLink.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true, button: 0 }))
    await nextTick()
    expect(mockRouter.push).toHaveBeenCalledWith('/services/12')
    expect(document.querySelector('[data-testid="log-detail-drawer"]')).toBeNull()

    // Inspect Runtime row
    await wrapper.get('[data-testid="logs-tab-runtime"]').trigger('click')
    await flushPromises()
    await wrapper.findAll('[data-testid="runtime-log-row"]')[0].trigger('click')
    await nextTick()

    const runtimeDrawer = document.querySelector('[data-testid="log-detail-drawer"]')
    expect(runtimeDrawer).not.toBeNull()
    expect(runtimeDrawer.querySelector('[data-testid="log-detail-message"]').textContent).toContain(
      'x509 certificate expired'
    )
  })

  it('paginates client-side access logs when entries exceed page size', async () => {
    const manyEntries = Array.from({ length: 25 }, (_, i) => ({
      timestamp: `2026-12-15T12:${String(i).padStart(2, '0')}:00Z`,
      protocol: 'https',
      service_id: 12,
      client_ip: '203.0.113.10',
      method: 'GET',
      host: 'media.example.com',
      path: `/item-${i + 1}`,
      upstream: 'http://127.0.0.1:8096',
      status: 200,
      outcome: 'ok',
      duration_ms: 10
    }))
    fetchAgentAccessLogsMock.mockResolvedValueOnce({
      agent_id: 'local',
      enabled: true,
      entries: manyEntries,
      total: 25,
      truncated: false
    })

    const wrapper = trackMount()
    await flushPromises()

    await selectBaseOption(wrapper, 'access-page-size', '20')
    expect(wrapper.findAll('[data-testid="access-log-row"]')).toHaveLength(20)

    await wrapper.get('[data-testid="access-next-page"]').trigger('click')
    await nextTick()
    expect(wrapper.findAll('[data-testid="access-log-row"]')).toHaveLength(5)
    expect(wrapper.get('[data-testid="access-logs-table"]').text()).toContain('/item-25')
  })

  it('supports controllable auto-refresh polling, pauses on offline/error, and clears timer on unmount', async () => {
    vi.useFakeTimers()
    const wrapper = trackMount()
    await flushPromises()

    expect(fetchAgentAccessLogsMock).toHaveBeenCalledTimes(1)

    // Off by default: offered in the "More" menu, nothing on the page.
    expect(wrapper.find('[data-testid="logs-auto-refresh-toggle"]').exists()).toBe(false)
    await chooseMore(wrapper, 'auto-refresh')
    await flushPromises()
    const toggle = wrapper.get('[data-testid="logs-auto-refresh-toggle"]')
    expect(toggle.attributes('data-state')).toBe('on')
    expect(fetchAgentAccessLogsMock).toHaveBeenCalledTimes(2)

    await vi.advanceTimersByTimeAsync(5000)
    await flushPromises()
    expect(fetchAgentAccessLogsMock).toHaveBeenCalledTimes(3)

    // Simulate offline error during next poll -> should automatically pause polling
    const offlineErr = new Error('offline')
    offlineErr.agent_offline = true
    fetchAgentAccessLogsMock.mockRejectedValueOnce(offlineErr)

    await vi.advanceTimersByTimeAsync(5000)
    await flushPromises()
    expect(fetchAgentAccessLogsMock).toHaveBeenCalledTimes(4)
    expect(toggle.attributes('data-state')).toBe('paused')
    expect(toggle.text()).toContain('暂停')

    // Advancing further should not poll while paused
    await vi.advanceTimersByTimeAsync(15000)
    await flushPromises()
    expect(fetchAgentAccessLogsMock).toHaveBeenCalledTimes(4)

    // Re-enable and verify unmount clears interval
    await toggle.trigger('click')
    await flushPromises()
    const callsBeforeUnmount = fetchAgentAccessLogsMock.mock.calls.length
    wrapper.unmount()

    await vi.advanceTimersByTimeAsync(15000)
    await flushPromises()
    expect(fetchAgentAccessLogsMock).toHaveBeenCalledTimes(callsBeforeUnmount)
  })

  it('lets people read details, set a date filter and leave the page without polls replacing records', async () => {
    vi.useFakeTimers()
    const wrapper = trackMount()
    await flushPromises()
    await chooseMore(wrapper, 'auto-refresh')
    await flushPromises()
    await wrapper.get('[data-testid="access-log-row"]').trigger('click')
    await vi.advanceTimersByTimeAsync(10000)
    expect(fetchAgentAccessLogsMock).toHaveBeenCalledTimes(2)

    document.querySelector('[data-testid="log-detail-close"]').click()
    await nextTick()
    await (await filterControl(wrapper, '[data-testid="access-time-pill-custom"]')).trigger('click')
    await wrapper.get('[data-testid="access-filter-since"]').setValue('2026-12-15T12:00')
    await wrapper.get('[data-testid="access-filter-until"]').setValue('2026-12-15T10:00')
    await wrapper.get('[data-testid="filter-toolbar-done"]').trigger('click')
    await vi.advanceTimersByTimeAsync(10000)
    expect(fetchAgentAccessLogsMock).toHaveBeenCalledTimes(2)
    expect(wrapper.get('[role="alert"]').text()).toContain('晚于')
    expect(document.activeElement).toBe(wrapper.get('[data-testid="access-filter-until"]').element)

    fetchAgentAccessLogsMock.mockResolvedValue({ entries: [] })
    await wrapper.get('[data-testid="access-filter-until"]').setValue('2026-12-15T13:00')
    await wrapper.get('[data-testid="filter-toolbar-done"]').trigger('click')
    await flushPromises()
    expect(fetchAgentAccessLogsMock).toHaveBeenCalledTimes(3)
    expect(wrapper.get('[data-testid="filter-chip-time"]').text()).toContain('13:00')
    const hidden = vi.spyOn(document, 'hidden', 'get').mockReturnValue(true)
    await vi.advanceTimersByTimeAsync(10000)
    expect(fetchAgentAccessLogsMock).toHaveBeenCalledTimes(3)
    hidden.mockReturnValue(false)
    await vi.advanceTimersByTimeAsync(5000)
    expect(fetchAgentAccessLogsMock).toHaveBeenCalledTimes(4)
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

  it('does not open details when the user is selecting part of a log line', async () => {
    const wrapper = trackMount()
    await flushPromises()
    const row = wrapper.get('[data-testid="access-log-row"]')
    const selected = window.getSelection()
    const range = document.createRange()
    range.selectNodeContents(row.element)
    selected.removeAllRanges()
    selected.addRange(range)
    try {
      await row.trigger('click')
      expect(document.querySelector('[data-testid="log-detail-drawer"]')).toBeNull()
    } finally {
      selected.removeAllRanges()
    }
    await row.trigger('keydown', { key: ' ' })
    expect(document.querySelector('[data-testid="log-detail-drawer"]')).not.toBeNull()
  })

  it('blocks duplicate audit clearing and shows the failure without losing records', async () => {
    const wrapper = trackMount()
    await flushPromises()
    await wrapper.get('[data-testid="logs-tab-audit"]').trigger('click')
    await flushPromises()
    await openAuditClearDialog(wrapper)
    let fail
    clearAuditEventsMock.mockReturnValueOnce(new Promise((_, reject) => { fail = reject }))
    const confirm = document.querySelector('[data-test="confirm-dialog-confirm"]')
    confirm.click()
    confirm.click()
    await nextTick()
    expect(clearAuditEventsMock).toHaveBeenCalledTimes(1)
    expect(confirm.disabled).toBe(true)
    fail(new Error('cleanup failed'))
    await flushPromises()
    expect(document.querySelector('[role="alertdialog"] [role="alert"]').textContent).toContain('cleanup failed')
    expect(confirm.disabled).toBe(false)
    document.querySelector('[data-test="confirm-dialog-cancel"]').click()
    await nextTick()
    expect(wrapper.get('[data-testid="audit-log-row"]').text()).toContain('http_rule.create')
  })

  it('allows manual copy when both browser clipboard methods fail', async () => {
    Object.defineProperty(navigator, 'clipboard', {
      value: { writeText: vi.fn().mockRejectedValue(new Error('blocked')) },
      configurable: true
    })
    document.execCommand = vi.fn(() => false)
    const wrapper = trackMount()
    await flushPromises()
    await wrapper.get('[data-testid="access-log-row"]').trigger('click')
    const drawer = document.querySelector('[data-testid="log-detail-drawer"]')
    drawer.querySelector('[data-testid="log-detail-copy-summary"]').click()
    await flushPromises()
    expect(drawer.querySelector('[role="alert"]').textContent).toContain('手动复制')
    expect(drawer.querySelector('textarea').value).toContain('service=#12')
    drawer.querySelector('[data-testid="log-detail-copy-json"]').click()
    await flushPromises()
    expect(JSON.parse(drawer.querySelector('textarea').value).service_id).toBe(12)
  })

  // Keyword search on every tab: 400ms debounce, trimmed q, and clearing
  // (including whitespace-only input) queries immediately and drops any
  // pending debounced search.
  it.each([
    {
      tab: 'access',
      mock: () => fetchAgentAccessLogsMock,
      lastParams: (calls) => calls.at(-1)[1]
    },
    {
      tab: 'runtime',
      mock: () => fetchAgentRuntimeLogsMock,
      lastParams: (calls) => calls.at(-1)[1]
    },
    {
      tab: 'audit',
      mock: () => fetchAuditEventsPageMock,
      lastParams: (calls) => calls.at(-1)[0]
    }
  ])('debounces the $tab keyword search by 400ms, trims q and queries immediately when cleared', async ({ tab, mock, lastParams }) => {
    vi.useFakeTimers()
    const wrapper = trackMount()
    await flushPromises()
    if (tab !== 'access') {
      await wrapper.get(`[data-testid="logs-tab-${tab}"]`).trigger('click')
      await flushPromises()
    }
    const fetchMock = mock()
    const search = wrapper.get(`[data-testid="logs-panel-${tab}"] [data-testid="filter-toolbar-search"]`)
    const baseline = fetchMock.mock.calls.length
    expect(baseline).toBeGreaterThan(0)

    // Typing quickly coalesces into one request fired 400ms after the last keystroke.
    await search.setValue('  em')
    await vi.advanceTimersByTimeAsync(200)
    await search.setValue('  emby  ')
    await vi.advanceTimersByTimeAsync(399)
    await flushPromises()
    expect(fetchMock).toHaveBeenCalledTimes(baseline)
    await vi.advanceTimersByTimeAsync(1)
    await flushPromises()
    expect(fetchMock).toHaveBeenCalledTimes(baseline + 1)
    expect(lastParams(fetchMock.mock.calls).q).toBe('emby')

    // Clearing queries right away and cancels a pending debounced search.
    await search.setValue('jelly')
    await search.setValue('')
    await flushPromises()
    expect(fetchMock).toHaveBeenCalledTimes(baseline + 2)
    expect(lastParams(fetchMock.mock.calls).q).toBe('')
    await vi.advanceTimersByTimeAsync(1000)
    await flushPromises()
    expect(fetchMock).toHaveBeenCalledTimes(baseline + 2)

    // Whitespace-only input counts as cleared.
    await search.setValue('   ')
    await flushPromises()
    expect(fetchMock).toHaveBeenCalledTimes(baseline + 3)
    expect(lastParams(fetchMock.mock.calls).q).toBe('')
    await vi.advanceTimersByTimeAsync(1000)
    await flushPromises()
    expect(fetchMock).toHaveBeenCalledTimes(baseline + 3)
  })

  it('renders all 3 tabs and LogDetailDrawer in en-US with zero Chinese leaks (text and attributes)', async () => {
    setLocale('en-US', { persist: false })
    const wrapper = trackMount()
    await flushPromises()

    expect(collectLeakedChinese(wrapper.element)).toEqual([])

    await wrapper.findAll('[data-testid="access-log-row"]')[0].trigger('click')
    await nextTick()
    expect(collectLeakedChinese(document.querySelector('[data-testid="log-detail-drawer"]'))).toEqual([])
    document.querySelector('[data-testid="log-detail-close"]').click()
    await nextTick()

    await wrapper.get('[data-testid="logs-tab-runtime"]').trigger('click')
    await flushPromises()
    expect(collectLeakedChinese(wrapper.element)).toEqual([])
    await wrapper.findAll('[data-testid="runtime-log-row"]')[0].trigger('click')
    await nextTick()
    expect(collectLeakedChinese(document.querySelector('[data-testid="log-detail-drawer"]'))).toEqual([])
    document.querySelector('[data-testid="log-detail-close"]').click()
    await nextTick()

    await wrapper.get('[data-testid="logs-tab-audit"]').trigger('click')
    await flushPromises()
    expect(collectLeakedChinese(wrapper.element)).toEqual([])
    await wrapper.findAll('[data-testid="audit-log-row"]')[0].trigger('click')
    await nextTick()
    expect(collectLeakedChinese(document.querySelector('[data-testid="log-detail-drawer"]'))).toEqual([])
  })

  it('distinguishes true-empty vs filtered-empty and resets filters across access, runtime, and audit tabs', async () => {
    fetchAgentAccessLogsMock.mockResolvedValueOnce({
      agent_id: 'local',
      enabled: true,
      entries: [],
      total: 0,
      truncated: false
    })
    const wrapper = trackMount()
    await flushPromises()

    // Access true-empty: no reset button, generic empty message
    expect(wrapper.find('[data-testid="filter-toolbar-chips"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="access-empty-clear-filters-btn"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="access-logs-table"]').text()).toContain('暂无访问日志')

    // Apply filter -> empty result -> shows filtered-empty message + toolbar reset + empty-state clear buttons
    fetchAgentAccessLogsMock.mockResolvedValueOnce({
      agent_id: 'local',
      enabled: true,
      entries: [],
      total: 0,
      truncated: false
    })
    await (await filterControl(wrapper, '[data-testid="access-status-pill-4xx"]')).trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="filter-toolbar-chips"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="access-empty-clear-filters-btn"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="access-logs-table"]').text()).toContain('没有匹配的访问记录')

    // Click empty-state Clear Filters -> clears filters and reloads with service_id: ''
    await wrapper.get('[data-testid="access-empty-clear-filters-btn"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="filter-toolbar-chips"]').exists()).toBe(false)
    expect(fetchAgentAccessLogsMock).toHaveBeenLastCalledWith(
      'local',
      expect.objectContaining({ protocol: '', status_class: '', service_id: '', q: '' })
    )

    // Runtime tab filtered-empty + reset
    fetchAgentRuntimeLogsMock.mockResolvedValueOnce({
      agent_id: 'local',
      enabled: true,
      entries: [],
      total: 0,
      truncated: false
    })
    await wrapper.get('[data-testid="logs-tab-runtime"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="filter-toolbar-chips"]').exists()).toBe(false)

    fetchAgentRuntimeLogsMock.mockResolvedValueOnce({
      agent_id: 'local',
      enabled: true,
      entries: [],
      total: 0,
      truncated: false
    })
    await (await filterControl(wrapper, '[data-testid="runtime-level-pill-error"]')).trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="filter-toolbar-chips"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="runtime-empty-clear-filters-btn"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="runtime-logs-table"]').text()).toContain('没有匹配的运行记录')

    await wrapper.get('[data-testid="filter-chip-level"] button').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="filter-toolbar-chips"]').exists()).toBe(false)
    expect(fetchAgentRuntimeLogsMock).toHaveBeenLastCalledWith(
      'local',
      expect.objectContaining({ level: '', q: '' })
    )

    // Audit tab filtered-empty + reset
    fetchAuditEventsPageMock.mockResolvedValueOnce({
      audit_events: [],
      total: 0,
      has_more: false,
      page: 1,
      limit: 50,
      total_pages: 0
    })
    await wrapper.get('[data-testid="logs-tab-audit"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="filter-toolbar-chips"]').exists()).toBe(false)

    fetchAuditEventsPageMock.mockResolvedValueOnce({
      audit_events: [],
      total: 0,
      has_more: false,
      page: 1,
      limit: 50,
      total_pages: 0
    })
    await (await filterControl(wrapper, '[data-testid="audit-result-pill-denied"]')).trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="filter-toolbar-chips"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="audit-empty-clear-filters-btn"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="audit-logs-table"]').text()).toContain('没有匹配的操作记录')

    await wrapper.get('[data-testid="audit-empty-clear-filters-btn"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="filter-toolbar-chips"]').exists()).toBe(false)
    expect(fetchAuditEventsPageMock).toHaveBeenLastCalledWith(
      expect.objectContaining({ target_kind: '', result: '', q: '', page: 1 })
    )
  })

  it('surfaces fetchAgents failure on runtime and access tabs and recovers via inline Retry buttons', async () => {
    mockRoute.query = { tab: 'runtime' }
    fetchAgentsMock.mockRejectedValueOnce(new Error('agents backend unavailable'))

    const wrapper = trackMount()
    await flushPromises()

    expect(wrapper.find('[data-testid="logs-runtime-error"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="logs-runtime-error"]').text()).toContain('agents backend unavailable')
    expect(wrapper.find('[data-testid="runtime-retry-btn"]').exists()).toBe(true)

    await wrapper.get('[data-testid="runtime-retry-btn"]').trigger('click')
    await flushPromises()

    expect(fetchAgentsMock).toHaveBeenCalledTimes(2)
    expect(fetchAgentRuntimeLogsMock).toHaveBeenCalledWith('local', expect.objectContaining({ limit: 200 }))
    expect(wrapper.find('[data-testid="logs-runtime-error"]').exists()).toBe(false)

    fetchAgentAccessLogsMock.mockRejectedValueOnce(new Error('access query timeout'))
    await wrapper.get('[data-testid="logs-tab-access"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="logs-access-error"]').text()).toContain('access query timeout')
    await wrapper.get('[data-testid="access-retry-btn"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="logs-access-error"]').exists()).toBe(false)

    fetchAuditEventsPageMock.mockRejectedValueOnce(new Error('audit db busy'))
    await wrapper.get('[data-testid="logs-tab-audit"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="logs-audit-error"]').text()).toContain('audit db busy')
    await wrapper.get('[data-testid="audit-retry-btn"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="logs-audit-error"]').exists()).toBe(false)
  })

  it('removes incompatible HTTP filters for port sessions but retains client-side outcome filtering', async () => {
    const wrapper = trackMount()
    await flushPromises()
    await (await filterControl(wrapper, '[data-testid="access-status-pill-5xx"]')).trigger('click')
    await flushPromises()
    fetchAgentAccessLogsMock.mockResolvedValue({
      entries: [
        { protocol: 'tcp', outcome: 'ok', duration_ms: 20000, host: 'test.internal' },
        { protocol: 'udp', outcome: 'denied', duration_ms: 24000, host: 'stream.internal' }
      ]
    })
    await selectBaseOption(wrapper, 'access-filter-protocol', 'l4')
    expect(fetchAgentAccessLogsMock).toHaveBeenLastCalledWith('local', expect.objectContaining({ protocol: 'l4', status_class: '' }))
    expect(wrapper.find('[data-testid="access-status-pill-5xx"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="access-quick-status"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="access-duration-order"]').exists()).toBe(false)
    expect(wrapper.findAll('[data-testid="access-protocol-badge"]').map(b => b.text())).toEqual(['TCP', 'UDP'])
    await (await filterControl(wrapper, '[data-testid="access-status-pill-errors"]')).trigger('click')
    await flushPromises()
    expect(wrapper.findAll('[data-testid="access-log-row"]')).toHaveLength(1)
    expect(wrapper.get('[data-testid="access-log-row"]').text()).toContain('stream.internal')
    await selectBaseOption(wrapper, 'access-filter-protocol', '')
    expect(wrapper.find('[data-testid="access-quick-status"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="access-show-errors"]').attributes('aria-pressed')).toBe('true')
  })

  it('clears serviceId on protocol change and preserves fallback option when active uncached serviceId disappears from entries', async () => {
    const wrapper = trackMount()
    await flushPromises()

    // Select uncached service #99 (present in initial entries)
    fetchAgentAccessLogsMock.mockResolvedValueOnce({
      agent_id: 'local',
      enabled: true,
      entries: [],
      total: 0,
      truncated: false
    })
    await selectBaseOption(wrapper, 'access-filter-service', '99')
    expect(fetchAgentAccessLogsMock).toHaveBeenLastCalledWith(
      'local',
      expect.objectContaining({ service_id: '99' })
    )
    const serviceTrigger = (await filterControl(wrapper, '[data-testid="access-filter-service"] .base-select__trigger'))
    expect(serviceTrigger.text()).toContain('#99')

    // Switching protocol to l4 clears stale serviceId so it is not sent
    await selectBaseOption(wrapper, 'access-filter-protocol', 'l4')
    expect(fetchAgentAccessLogsMock).toHaveBeenLastCalledWith(
      'local',
      expect.objectContaining({ protocol: 'l4', service_id: '' })
    )
    expect(serviceTrigger.text()).toContain('全部服务')
  })

  it('ignores stale out-of-order async responses via monotonic request sequence guards', async () => {
    let resolveSlowAccess
    const slowAccessPromise = new Promise((resolve) => {
      resolveSlowAccess = resolve
    })
    fetchAgentAccessLogsMock.mockReturnValueOnce(slowAccessPromise)

    const wrapper = trackMount()
    await nextTick()
    await flushPromises()

    await pickNode(wrapper, 'access-filter-agent', 'edge-offline')
    expect(wrapper.find('[data-testid="logs-agent-offline"]').exists()).toBe(true)

    resolveSlowAccess({
      agent_id: 'local',
      enabled: true,
      entries: [
        {
          timestamp: '2026-12-15T12:00:00Z',
          protocol: 'https',
          service_id: 12,
          host: 'stale.example.com',
          path: '/stale',
          status: 200
        }
      ],
      total: 1,
      truncated: false
    })
    await flushPromises()

    expect(wrapper.find('[data-testid="logs-agent-offline"]').exists()).toBe(true)
    expect(wrapper.text()).not.toContain('stale.example.com')
  })

  it('falls back to execCommand copy when clipboard.writeText rejects and clamps audit page when total shrinks', async () => {
    const execCommandMock = vi.fn(() => true)
    Object.defineProperty(navigator, 'clipboard', {
      value: { writeText: vi.fn().mockRejectedValue(new Error('permission denied')) },
      configurable: true
    })
    document.execCommand = execCommandMock

    const wrapper = trackMount()
    await flushPromises()

    await wrapper.findAll('[data-testid="access-log-row"]')[0].trigger('click')
    await nextTick()
    const drawer = document.querySelector('[data-testid="log-detail-drawer"]')
    const copyBtn = drawer.querySelector('[data-testid="log-detail-copy-json"]')
    copyBtn.click()
    await flushPromises()
    expect(execCommandMock).toHaveBeenCalledWith('copy')
    expect(copyBtn.textContent).toContain('已复制')

    drawer.querySelector('[data-testid="log-detail-close"]').click()
    await nextTick()

    await wrapper.get('[data-testid="logs-tab-audit"]').trigger('click')
    await flushPromises()

    fetchAuditEventsPageMock
      .mockResolvedValueOnce({
        audit_events: [],
        has_more: false,
        total: 10,
        page: 2,
        limit: 50,
        total_pages: 1
      })
      .mockResolvedValueOnce({
        audit_events: [
          {
            id: 'audit_clamped_page1',
            actor_id: 'bootstrap',
            action: 'service.clamped_ok',
            target_kind: 'service',
            target_id: '1',
            result: 'succeeded',
            metadata: {},
            created_at: '2026-12-15T12:06:00Z'
          }
        ],
        has_more: false,
        total: 10,
        page: 1,
        limit: 50,
        total_pages: 1
      })

    await wrapper.get('[data-testid="audit-next-page"]').trigger('click')
    await flushPromises()

    expect(fetchAuditEventsPageMock).toHaveBeenLastCalledWith(expect.objectContaining({ page: 1 }))
    expect(wrapper.get('[data-testid="audit-logs-table"]').text()).toContain('service.clamped_ok')
  })

  it('keeps the request readable and reveals IDs and byte counts on inspection', async () => {
    const wrapper = trackMount()
    await flushPromises()
    const row = wrapper.get('[data-testid="access-log-row"]')
    for (const value of ['Media Theater', 'GET', 'media.example.com/play?token=[REDACTED]', '200', '14 ms']) {
      expect(row.text()).toContain(value)
    }
    // Client, protocol and upstream are one click away and still searchable.
    for (const value of ['203.0.113.10', 'HTTPS', 'http://127.0.0.1:8096']) {
      expect(row.text()).not.toContain(value)
    }
    expect(wrapper.get('[data-testid="filter-toolbar-search"]').attributes('placeholder')).toContain('IP')

    await row.trigger('click')
    await nextTick()
    const fields = document.querySelector('[data-testid="log-detail-fields"]').textContent
    expect(fields).toContain('Media Theater (#12)')
    expect(fields).toContain('203.0.113.10')
    expect(fields).toContain('http://127.0.0.1:8096')
    expect(document.querySelector('[data-testid="log-detail-drawer"]').textContent).toContain('HTTPS')
    expect(fields).toContain('128 B')
    expect(fields).toContain('4.0 KB')
  })

  it('clears custom since/until when switching back to All time range and resets auditPage to 1 when total drops to 0', async () => {
    const wrapper = trackMount()
    await flushPromises()

    await (await filterControl(wrapper, '[data-testid="access-time-pill-custom"]')).trigger('click')
    await nextTick()
    await (await filterControl(wrapper, '[data-testid="access-filter-since"]')).setValue('2026-12-15T10:00')
    await (await filterControl(wrapper, '[data-testid="access-filter-until"]')).setValue('2026-12-15T12:00')
    await wrapper.get('[data-testid="filter-toolbar-done"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="filter-toolbar-chips"]').exists()).toBe(true)

    fetchAgentAccessLogsMock.mockResolvedValueOnce({
      agent_id: 'local',
      enabled: true,
      entries: [],
      total: 0,
      truncated: false
    })
    await (await filterControl(wrapper, '[data-testid="access-time-pill-all"]')).trigger('click')
    await flushPromises()

    expect(wrapper.find('[data-testid="filter-toolbar-chips"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="access-logs-table"]').text()).toContain('暂无访问日志')

    await wrapper.get('[data-testid="logs-tab-audit"]').trigger('click')
    await flushPromises()

    fetchAuditEventsPageMock.mockResolvedValueOnce({
      audit_events: [],
      has_more: false,
      total: 0,
      page: 2,
      limit: 50,
      total_pages: 0
    })

    await wrapper.get('[data-testid="audit-next-page"]').trigger('click')
    await flushPromises()

    expect(wrapper.find('[data-testid="audit-pagination"]').exists()).toBe(false)
    await wrapper.get('[data-testid="audit-refresh-btn"]').trigger('click')
    expect(fetchAuditEventsPageMock).toHaveBeenLastCalledWith(expect.objectContaining({ page: 1 }))
  })

  it('preserves initial /logs?service_id=12 deep link, selects remote entry agent, and reacts to in-place route query updates', async () => {
    fetchAgentsMock.mockResolvedValue([
      { id: 'local', name: 'Local Node', is_local: true, status: 'online' },
      { id: 'edge-1', name: 'Edge HK', is_local: false, status: 'online' },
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
        id: 18,
        kind: 'web',
        name: 'Edge Jellyfin',
        entry_agent_id: 'edge-1',
        entry: { frontend_url: 'https://edge.example.com' }
      }
    ])

    // 1) Initial deep-link to local service_id=12 must NOT be wiped when selectedAgentId initializes
    mockRoute.query = { service_id: '12' }
    const wrapper = trackMount()
    await flushPromises()

    expect(fetchAgentAccessLogsMock).toHaveBeenCalledTimes(1)
    expect(fetchAgentAccessLogsMock).toHaveBeenLastCalledWith(
      'local',
      expect.objectContaining({ service_id: '12', limit: 200 })
    )
    expect((await filterControl(wrapper, '[data-testid="access-filter-service"] .base-select__trigger')).text()).toContain('Media Theater')

    // 2) In-place route query change to remote-node service_id=18 targets edge-1 with service_id='18'
    mockRoute.query = { service_id: '18' }
    await nextTick()
    await flushPromises()

    expect(fetchAgentAccessLogsMock).toHaveBeenLastCalledWith(
      'edge-1',
      expect.objectContaining({ service_id: '18', limit: 200 })
    )

    // 3) Explicit agent_id query overrides entry_agent_id
    mockRoute.query = { service_id: '18', agent_id: 'local' }
    await nextTick()
    await flushPromises()

    expect(fetchAgentAccessLogsMock).toHaveBeenLastCalledWith(
      'local',
      expect.objectContaining({ service_id: '18', limit: 200 })
    )

    // 4) Clearing service_id in route query resets service filter and reloads
    mockRoute.query = {}
    await nextTick()
    await flushPromises()

    expect(fetchAgentAccessLogsMock).toHaveBeenLastCalledWith(
      'local',
      expect.objectContaining({ service_id: '', limit: 200 })
    )
  })

  it('does not fetch unrelated logs when a linked node or service is missing', async () => {
    mockRoute.query = { service_id: '99' }
    const wrapper = trackMount()
    await flushPromises()
    expect(wrapper.get('[data-testid="logs-target-error"]').text()).toContain('服务')
    expect(wrapper.getComponent(RouterLinkStub).props('to')).toEqual({ name: 'service-detail', params: { id: '99' } })
    expect(fetchServiceMock).toHaveBeenCalledTimes(1)
    expect(fetchAgentAccessLogsMock).not.toHaveBeenCalled()

    mockRoute.query = { agent_id: 'deleted' }
    await flushPromises()
    expect(wrapper.get('[data-testid="logs-target-error"]').text()).toContain('节点')
    expect(fetchAgentAccessLogsMock).not.toHaveBeenCalled()
    mockRoute.query = { service_id: '12' }
    await flushPromises()
    expect(fetchAgentAccessLogsMock).toHaveBeenCalledWith('local', expect.objectContaining({ service_id: '12' }))
  })

  it('identifies the actual denied lookup even when the URL suggests another target', async () => {
    fetchServiceMock.mockRejectedValueOnce({ response: { status: 404 } })
    mockRoute.query = { service_id: '12', agent_id: 'local' }
    const wrapper = trackMount()
    await flushPromises()
    expect(wrapper.get('[data-testid="logs-target-error"]').text()).toContain('此服务')
    expect(fetchAgentOptionsMock).not.toHaveBeenCalled()

    fetchAgentOptionsMock.mockRejectedValueOnce({ status: 403 })
    mockRoute.query = { service_id: '12' }
    await flushPromises()
    expect(wrapper.get('[data-testid="logs-target-error"]').text()).toContain('指定节点')
    expect(fetchAgentAccessLogsMock).not.toHaveBeenCalled()
  })

  it('ignores a service lookup that completes after the user switched targets', async () => {
    let finish
    fetchServiceMock.mockImplementationOnce(() => new Promise(resolve => { finish = resolve }))
    mockRoute.query = { service_id: '78' }
    const wrapper = trackMount()
    await flushPromises()
    mockRoute.query = { service_id: '12' }
    await flushPromises()
    finish(null)
    await flushPromises()
    expect(wrapper.find('[data-testid="logs-target-error"]').exists()).toBe(false)
    expect(fetchAgentAccessLogsMock).toHaveBeenCalledTimes(1)
    expect(fetchAgentAccessLogsMock).toHaveBeenCalledWith('local', expect.objectContaining({ service_id: '12' }))
  })

  it('targets remote entry_agent_id on initial /logs?service_id=18 mount', async () => {
    fetchAgentsMock.mockResolvedValue([
      { id: 'local', name: 'Local Node', is_local: true, status: 'online' },
      { id: 'edge-1', name: 'Edge HK', is_local: false, status: 'online' }
    ])
    fetchAllServicesMock.mockResolvedValue([
      {
        id: 18,
        kind: 'web',
        name: 'Edge Jellyfin',
        entry_agent_id: 'edge-1',
        entry: { frontend_url: 'https://edge.example.com' }
      }
    ])

    mockRoute.query = { service_id: '18' }
    trackMount()
    await flushPromises()

    expect(fetchAgentAccessLogsMock).toHaveBeenCalledTimes(1)
    expect(fetchAgentAccessLogsMock).toHaveBeenCalledWith(
      'edge-1',
      expect.objectContaining({ service_id: '18', limit: 200 })
    )
  })

  it('does not hijack Enter/Space on nested service links while keeping row keyboard inspection working', async () => {
    const wrapper = trackMount()
    await flushPromises()

    // Access table link: Enter and Space must NOT call preventDefault or open drawer
    const accessTableLink = wrapper.get('[data-testid="access-service-link"]').element
    const accessEnter = new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true })
    accessTableLink.dispatchEvent(accessEnter)
    await nextTick()
    expect(accessEnter.defaultPrevented).toBe(false)
    expect(document.querySelector('[data-testid="log-detail-drawer"]')).toBeNull()

    const accessSpace = new KeyboardEvent('keydown', { key: ' ', bubbles: true, cancelable: true })
    accessTableLink.dispatchEvent(accessSpace)
    await nextTick()
    expect(accessSpace.defaultPrevented).toBe(false)
    expect(document.querySelector('[data-testid="log-detail-drawer"]')).toBeNull()

    // Pressing Enter directly on the Access table row DOES preventDefault and open drawer
    const accessRow = wrapper.get('[data-testid="access-log-row"]').element
    const rowEnter = new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true })
    accessRow.dispatchEvent(rowEnter)
    await nextTick()
    expect(rowEnter.defaultPrevented).toBe(true)
    expect(document.querySelector('[data-testid="log-detail-drawer"]')).not.toBeNull()
    document.querySelector('[data-testid="log-detail-close"]').click()
    await nextTick()

    // Switch to Audit tab and verify nested service links are not hijacked
    await wrapper.get('[data-testid="logs-tab-audit"]').trigger('click')
    await flushPromises()

    const auditTableLink = wrapper.get('[data-testid="audit-service-link"]').element
    const auditEnter = new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true })
    auditTableLink.dispatchEvent(auditEnter)
    await nextTick()
    expect(auditEnter.defaultPrevented).toBe(false)
    expect(document.querySelector('[data-testid="log-detail-drawer"]')).toBeNull()

    // Pressing Enter directly on the Audit row DOES open drawer
    const auditRow = wrapper.get('[data-testid="audit-log-row"]').element
    const auditRowEnter = new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true })
    auditRow.dispatchEvent(auditRowEnter)
    await nextTick()
    expect(auditRowEnter.defaultPrevented).toBe(true)
    expect(document.querySelector('[data-testid="log-detail-drawer"]')).not.toBeNull()
  })

  it('opens NodePicker directly from summary node button and toggles error/warning counts on and off', async () => {
    const wrapper = trackMount()
    await flushPromises()

    // Clicking node in Access summary opens filter panel and directly invokes NodePicker.open()
    await wrapper.get('[data-testid="logs-current-node"]').trigger('click')
    await flushPromises()
    await nextTick()
    expect(wrapper.find('[data-testid="access-filter-agent"]').exists()).toBe(true)
    expect(nodePickerOpenMock).toHaveBeenCalledTimes(1)

    // Access error count toggles errors-only on and stays visible so clicking again clears it
    const errBtn = () => wrapper.get('[data-testid="access-show-errors"]')
    expect(errBtn().attributes('aria-pressed')).toBe('false')
    await errBtn().trigger('click')
    await flushPromises()
    expect(errBtn().attributes('aria-pressed')).toBe('true')
    expect(wrapper.findAll('[data-testid="access-log-row"]')).toHaveLength(1)

    await errBtn().trigger('click')
    await flushPromises()
    expect(errBtn().attributes('aria-pressed')).toBe('false')
    expect(wrapper.findAll('[data-testid="access-log-row"]')).toHaveLength(2)

    // Switch to Runtime tab: node click invokes NodePicker.open(), error & warning counts toggle cleanly
    await wrapper.get('[data-testid="logs-tab-runtime"]').trigger('click')
    await flushPromises()
    await wrapper.get('[data-testid="logs-current-node"]').trigger('click')
    await flushPromises()
    await nextTick()
    expect(nodePickerOpenMock).toHaveBeenCalledTimes(2)

    const rtErrBtn = () => wrapper.get('[data-testid="runtime-show-errors"]')
    expect(rtErrBtn().attributes('aria-pressed')).toBe('false')
    await rtErrBtn().trigger('click')
    await flushPromises()
    expect(rtErrBtn().attributes('aria-pressed')).toBe('true')
    expect(fetchAgentRuntimeLogsMock).toHaveBeenLastCalledWith('local', expect.objectContaining({ level: 'error' }))

    await rtErrBtn().trigger('click')
    await flushPromises()
    expect(rtErrBtn().attributes('aria-pressed')).toBe('false')
    expect(fetchAgentRuntimeLogsMock).toHaveBeenLastCalledWith('local', expect.objectContaining({ level: '' }))

    const rtWarnBtn = () => wrapper.get('[data-testid="runtime-show-warnings"]')
    await rtWarnBtn().trigger('click')
    await flushPromises()
    expect(rtWarnBtn().attributes('aria-pressed')).toBe('true')
    expect(fetchAgentRuntimeLogsMock).toHaveBeenLastCalledWith('local', expect.objectContaining({ level: 'warn' }))

    await rtWarnBtn().trigger('click')
    await flushPromises()
    expect(rtWarnBtn().attributes('aria-pressed')).toBe('false')
    expect(fetchAgentRuntimeLogsMock).toHaveBeenLastCalledWith('local', expect.objectContaining({ level: '' }))
  })

  it('supports continuous prev/next navigation, boundary disabling, keyboard shortcuts, and body scroll reset in LogDetailDrawer', async () => {
    const wrapper = trackMount()
    await flushPromises()

    // Access tab: 2 entries
    await wrapper.findAll('[data-testid="access-log-row"]')[0].trigger('click')
    await nextTick()

    const drawer = () => document.querySelector('[data-testid="log-detail-drawer"]')
    const prevBtn = () => drawer().querySelector('[data-testid="log-detail-prev"]')
    const nextBtn = () => drawer().querySelector('[data-testid="log-detail-next"]')
    const pos = () => drawer().querySelector('[data-testid="log-detail-position"]')

    expect(pos().textContent.trim()).toBe('1 / 2')
    expect(prevBtn().disabled).toBe(true)
    expect(nextBtn().disabled).toBe(false)
    expect(drawer().querySelector('[data-testid="log-detail-fields"]').textContent).toContain('Media Theater (#12)')

    // Scroll body down, then navigate next -> scrollTop resets to 0 and entry updates
    const body = drawer().querySelector('.drawer__body')
    body.scrollTop = 200
    nextBtn().click()
    await nextTick()
    expect(pos().textContent.trim()).toBe('2 / 2')
    expect(prevBtn().disabled).toBe(false)
    expect(nextBtn().disabled).toBe(true)
    expect(drawer().querySelector('[data-testid="log-detail-error"]').textContent).toContain('connection refused')
    expect(drawer().querySelector('[data-testid="log-detail-fields"]').textContent).toContain('#99')
    expect(body.scrollTop).toBe(0)

    // Keyboard K / ArrowUp moves back to 1 / 2, J / ArrowDown moves forward to 2 / 2
    body.scrollTop = 150
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'k', bubbles: true, cancelable: true }))
    await nextTick()
    expect(pos().textContent.trim()).toBe('1 / 2')
    expect(body.scrollTop).toBe(0)

    // Boundary ArrowUp at index 0 stays at 1 / 2 without error
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowUp', bubbles: true, cancelable: true }))
    await nextTick()
    expect(pos().textContent.trim()).toBe('1 / 2')

    // ArrowDown moves to 2 / 2
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowDown', bubbles: true, cancelable: true }))
    await nextTick()
    expect(pos().textContent.trim()).toBe('2 / 2')

    // Focused input does not hijack J/K shortcuts
    const tempInput = document.createElement('input')
    drawer().appendChild(tempInput)
    tempInput.focus()
    tempInput.dispatchEvent(new KeyboardEvent('keydown', { key: 'k', bubbles: true, cancelable: true }))
    await nextTick()
    expect(pos().textContent.trim()).toBe('2 / 2')
    tempInput.remove()

    drawer().querySelector('[data-testid="log-detail-close"]').click()
    await nextTick()

    // Audit tab: 3 entries, stepping updates service label & position
    await wrapper.get('[data-testid="logs-tab-audit"]').trigger('click')
    await flushPromises()
    await wrapper.findAll('[data-testid="audit-log-row"]')[0].trigger('click')
    await nextTick()
    expect(pos().textContent.trim()).toBe('1 / 3')
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'j', bubbles: true, cancelable: true }))
    await nextTick()
    expect(pos().textContent.trim()).toBe('2 / 3')
    expect(drawer().querySelector('[data-testid="log-detail-fields"]').textContent).toContain('Minecraft Server (#5)')
  })

  it('applies semantic status tones, per-method classes, latency highlights, and row tint tones across access, runtime, and audit logs', async () => {
    fetchAgentAccessLogsMock.mockResolvedValueOnce({
      agent_id: 'local',
      enabled: true,
      entries: [
        { timestamp: '2026-12-15T12:00:00Z', protocol: 'https', service_id: 12, method: 'GET', host: 'a.example.com', path: '/ok', status: 200, duration_ms: 25 },
        { timestamp: '2026-12-15T12:00:01Z', protocol: 'https', service_id: 12, method: 'POST', host: 'a.example.com', path: '/redir', status: 304, duration_ms: 15 },
        { timestamp: '2026-12-15T12:00:02Z', protocol: 'https', service_id: 12, method: 'PUT', host: 'a.example.com', path: '/warn', status: 401, duration_ms: 1450 },
        { timestamp: '2026-12-15T12:00:03Z', protocol: 'https', service_id: 12, method: 'DELETE', host: 'a.example.com', path: '/err', status: 502, duration_ms: 4200, error: 'bad gateway' }
      ],
      total: 4,
      truncated: false
    })

    const wrapper = trackMount()
    await flushPromises()

    const rows = wrapper.findAll('[data-testid="access-log-row"]')
    expect(rows.map((r) => r.attributes('data-row-tone'))).toEqual(['success', 'neutral', 'warning', 'danger'])

    const statuses = wrapper.findAll('[data-testid="access-status-badge"]')
    expect(statuses.map((el) => el.attributes('data-tone'))).toEqual(['success', 'neutral', 'warning', 'danger'])

    const methods = wrapper.findAll('[data-testid="access-method-badge"]')
    expect(methods.map((method) => method.text())).toEqual(['GET', 'POST', 'PUT', 'DELETE'])
    expect(new Set(methods.map((method) => method.classes().join(' '))).size).toBe(1)

    const durations = wrapper.findAll('[data-testid="access-duration-val"]')
    expect(durations[2].classes()).toContain('logs-latency--warn')
    expect(durations[3].classes()).toContain('logs-latency--danger')

    await wrapper.get('[data-testid="logs-tab-runtime"]').trigger('click')
    await flushPromises()
    const runtimeRows = wrapper.findAll('[data-testid="runtime-log-row"]')
    expect(runtimeRows.map((r) => r.attributes('data-row-tone'))).toEqual(['danger', 'warning'])

    await wrapper.get('[data-testid="logs-tab-audit"]').trigger('click')
    await flushPromises()
    const auditRows = wrapper.findAll('[data-testid="audit-log-row"]')
    expect(auditRows[0].attributes('data-row-tone')).toBe('success')
  })

  it('inserts <wbr> break points via breakableUrl for long access URLs and removes overflow-wrap: anywhere from logsPanel.css', async () => {
    const logsPanelCss = readFileSync(resolve(process.cwd(), 'src/components/logs/logsPanel.css'), 'utf8')
    expect(logsPanelCss).not.toContain('overflow-wrap: anywhere')

    fetchAgentAccessLogsMock.mockResolvedValueOnce({
      agent_id: 'local',
      enabled: true,
      entries: [
        {
          timestamp: '2026-12-15T12:00:00Z',
          protocol: 'https',
          service_id: 12,
          method: 'POST',
          host: 'local.plex.proxy.infra.production.aws.cloud',
          path: '/Users/AuthenticateByName',
          status: 401,
          duration_ms: 9
        },
        {
          timestamp: '2026-12-15T12:00:01Z',
          protocol: 'https',
          service_id: 12,
          method: 'GET',
          host: 'local.navidrome.proxy.apps.staging.devops.net',
          path: '/rest/ping.view',
          status: 502,
          duration_ms: 5812,
          error: 'i/o timeout'
        }
      ],
      total: 2,
      truncated: false
    })

    const wrapper = trackMount()
    await flushPromises()

    const targets = wrapper.findAll('[data-testid="access-target-text"]')
    expect(targets).toHaveLength(2)
    expect(targets[0].text()).toBe('local.plex.proxy.infra.production.aws.cloud/Users/AuthenticateByName')
    expect(targets[0].findAll('wbr').length).toBeGreaterThanOrEqual(7)
    expect(targets[0].html()).toMatch(/Users\/<wbr[^>]*>AuthenticateByName/)

    expect(targets[1].text()).toBe('local.navidrome.proxy.apps.staging.devops.net/rest/ping.view')
    expect(targets[1].findAll('wbr').length).toBeGreaterThanOrEqual(8)
    expect(targets[1].html()).toMatch(/rest\/<wbr[^>]*>ping\.<wbr[^>]*>view/)

    // Detail drawer also renders breakable URL fields cleanly
    await wrapper.findAll('[data-testid="access-log-row"]')[0].trigger('click')
    await nextTick()
    const drawerFields = document.querySelector('[data-testid="log-detail-fields"]')
    expect(drawerFields.querySelectorAll('wbr').length).toBeGreaterThan(0)
    expect(drawerFields.textContent).toContain('/Users/AuthenticateByName')
  })

  it('filters and sorts only measured HTTP responses locally and restores the selected page after switching tabs', async () => {
    const entries = [
      { protocol: 'tcp', path: '/long-session', duration_ms: 98500 },
      { protocol: 'tls_sni', status: 200, path: '/tls', duration_ms: 2400 },
      { protocol: 'https', path: '/unknown', status: 200 },
      ...Array.from({ length: 22 }, (_, i) => ({
        timestamp: '2026-12-15T12:12:00Z', protocol: 'http', path: '/item-' + i, status: 200, duration_ms: i * 100 + 900
      }))
    ]
    fetchAgentAccessLogsMock.mockResolvedValue({ entries })
    const wrapper = trackMount()
    await flushPromises()
    const rows = () => wrapper.findAll('[data-testid="access-log-row"]')
    expect(rows()[0].find('.logs-latency--danger').exists()).toBe(false)
    expect(wrapper.get('[data-testid="access-quick-status-2xx"] b').text()).toBe('23')
    expect(wrapper.get('[data-testid="access-duration-order"]').text()).toContain('P95 2900 ms')
    await selectBaseOption(wrapper, 'access-page-size', '20')
    await wrapper.get('[data-testid="access-next-page"]').trigger('click')
    await wrapper.get('[data-testid="access-slow-only"]').trigger('click')
    expect(rows()).toHaveLength(20)
    expect(rows()[0].text()).toContain('/item-1')
    await wrapper.get('[data-testid="access-duration-order"]').trigger('click')
    expect(rows()[0].text()).toContain('/item-21')
    await wrapper.get('[data-testid="access-next-page"]').trigger('click')
    expect(rows()).toHaveLength(1)
    expect(fetchAgentAccessLogsMock).toHaveBeenCalledTimes(1)
    await wrapper.get('[data-testid="logs-tab-runtime"]').trigger('click')
    await flushPromises()
    await wrapper.get('[data-testid="logs-tab-access"]').trigger('click')
    await flushPromises()
    expect(rows()).toHaveLength(1)
    expect(rows()[0].text()).toContain('/item-1')
    await wrapper.get('[data-testid="filter-chip-slow"] button').trigger('click')
    expect(rows()[0].text()).toContain('/item-21')
    await wrapper.get('[data-testid="access-duration-order"]').trigger('click')
    expect(rows()[0].text()).toContain('/long-session')
  })

  it('preserves an exact runtime module filter across tabs without sending it as a keyword or opening the drawer', async () => {
    mockRoute.query = { tab: 'runtime' }
    const wrapper = trackMount()
    await flushPromises()
    await wrapper.get('[data-testid="runtime-source-filter"]').trigger('click')
    expect(document.querySelector('[data-testid="log-detail-drawer"]')).toBeNull()
    expect(wrapper.findAll('[data-testid="runtime-log-row"]')).toHaveLength(1)
    expect(fetchAgentRuntimeLogsMock).toHaveBeenCalledTimes(1)
    await wrapper.get('[data-testid="logs-tab-audit"]').trigger('click')
    await flushPromises()
    await wrapper.get('[data-testid="logs-tab-runtime"]').trigger('click')
    await flushPromises()
    expect(wrapper.findAll('[data-testid="runtime-log-row"]')).toHaveLength(1)
    expect(fetchAgentRuntimeLogsMock).toHaveBeenLastCalledWith('local', expect.objectContaining({ q: '' }))
    await wrapper.get('[data-testid="runtime-source-filter"]').trigger('click')
    expect(wrapper.findAll('[data-testid="runtime-log-row"]')).toHaveLength(2)
  })

  it('opens a clean ten-minute investigation and restores each tab without putting search terms in history', async () => {
    const wrapper = trackMount()
    await flushPromises()
    await wrapper.get('[data-testid="filter-toolbar-search"]').setValue('v1/fail')
    await wrapper.get('[data-testid="access-show-errors"]').trigger('click')
    await flushPromises()
    await wrapper.get('[data-testid="logs-tab-runtime"]').trigger('click')
    await flushPromises()
    await wrapper.get('[data-testid="runtime-show-warnings"]').trigger('click')
    await flushPromises()
    await wrapper.get('[data-testid="logs-tab-access"]').trigger('click')
    await flushPromises()
    expect(wrapper.findAll('[data-testid="access-log-row"]')).toHaveLength(1)
    await wrapper.get('[data-testid="access-log-row"]').trigger('click')
    document.querySelector('[data-testid="log-related-runtime"]').click()
    await flushPromises()
    expect(fetchAgentRuntimeLogsMock).toHaveBeenLastCalledWith('local', expect.objectContaining({
      q: '', level: '', since: '2026-12-15T11:55:05.000Z', until: '2026-12-15T12:05:05.000Z'
    }))
    expect(document.querySelector('[data-testid="log-detail-drawer"]')).toBeNull()
    expect(mockRouter.replace).toHaveBeenLastCalledWith({ query: { tab: 'runtime' } })
    await wrapper.get('[data-testid="logs-comparison-back"]').trigger('click')
    await flushPromises()
    expect(fetchAgentAccessLogsMock).toHaveBeenLastCalledWith('local', expect.objectContaining({ q: 'v1/fail', since: '', until: '' }))
    await wrapper.get('[data-testid="logs-tab-runtime"]').trigger('click')
    await flushPromises()
    expect(fetchAgentRuntimeLogsMock).toHaveBeenLastCalledWith('local', expect.objectContaining({ level: 'warn', since: '', until: '' }))
  })

  it('keeps precise instants for related audit events and resets the temporary window on exit', async () => {
    fetchAuditEventsPageMock.mockResolvedValue({ audit_events: [{
      target_kind: 'service', target_id: '12', created_at: '2026-12-16T00:00:00Z', result: 'failed'
    }] })
    fetchAgentRuntimeLogsMock.mockResolvedValue({ entries: [
      { timestamp: '2026-12-15T23:59:12.456Z', level: 'warn', source: 'sync.client' }
    ] })
    mockRoute.query = { tab: 'runtime' }
    const wrapper = trackMount()
    await flushPromises()
    await wrapper.get('[data-testid="runtime-log-row"]').trigger('click')
    document.querySelector('[data-testid="log-related-audit"]').click()
    await flushPromises()
    await wrapper.get('[data-testid="audit-quick-failed"]').trigger('click')
    await flushPromises()
    expect(fetchAuditEventsPageMock).toHaveBeenLastCalledWith(expect.objectContaining({
      since: '2026-12-15T23:54:12.456Z', until: '2026-12-16T00:04:12.456Z', result: 'failed', page: 1
    }))
    expect(wrapper.get('[data-testid="audit-quick-denied"]').find('b').exists()).toBe(false)
    await wrapper.get('[data-testid="logs-comparison-end"]').trigger('click')
    await flushPromises()
    expect(fetchAuditEventsPageMock).toHaveBeenLastCalledWith(expect.objectContaining({ result: '', since: '', until: '' }))
    expect(wrapper.find('[data-testid="logs-comparison"]').exists()).toBe(false)
  })

  it('retains successful refresh time on error, clearing it and saved filters on a different target', async () => {
    vi.useFakeTimers()
    vi.setSystemTime(new Date('2026-12-15T11:15:00Z'))
    const wrapper = trackMount()
    await flushPromises()
    const first = wrapper.get('[data-testid="logs-last-updated"]').attributes('title')
    vi.setSystemTime(new Date('2026-12-15T11:20:00Z'))
    fetchAgentAccessLogsMock.mockRejectedValueOnce(new Error('timeout'))
    await wrapper.get('[data-testid="access-refresh-btn"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="logs-last-updated"]').attributes('title')).toBe(first)
    await wrapper.get('[data-testid="access-show-errors"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="logs-last-updated"]').attributes('title')).not.toBe(first)
    await wrapper.get('[data-testid="logs-tab-runtime"]').trigger('click')
    await flushPromises()
    mockRoute.query = { tab: 'access', agent_id: 'edge-offline' }
    await flushPromises()
    expect(wrapper.find('[data-testid="logs-last-updated"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="filter-chip-status"]').exists()).toBe(false)
  })

  it('keeps the client address and query out of a shared summary, allowing explicit field and JSON copies', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined)
    Object.defineProperty(navigator, 'clipboard', { value: { writeText }, configurable: true })
    fetchAgentAccessLogsMock.mockResolvedValue({ entries: [{
      timestamp: '2026-12-15T12:00:00Z', protocol: 'https', host: 'media.example.test',
      path: '/media?token=example-query', client_ip: '192.0.2.10', method: 'GET', status: 502,
      upstream: 'https://user:example-pass@upstream.invalid/p?q=example-id',
      error: 'unavailable token=example-value', headers: { 'x-request-id': 'request-sample' }
    }] })
    const wrapper = trackMount()
    await flushPromises()
    await wrapper.get('[data-testid="access-log-row"]').trigger('click')
    const drawer = document.querySelector('[data-testid="log-detail-drawer"]')
    drawer.querySelector('[data-testid="log-detail-copy-summary"]').click()
    await flushPromises()
    const summary = writeText.mock.calls.at(-1)[0]
    expect(summary).toContain('media.example.test/media')
    expect(summary).toContain('502')
    for (const omitted of ['192.0.2.10', 'example-query', 'example-pass', 'example-id', 'example-value', 'request-sample']) {
      expect(summary).not.toContain(omitted)
    }
    drawer.querySelector('[data-testid="log-field-copy-client_ip"]').click()
    await flushPromises()
    expect(writeText).toHaveBeenLastCalledWith('192.0.2.10')
    drawer.querySelector('[data-testid="log-detail-copy-json"]').click()
    await flushPromises()
    expect(JSON.parse(writeText.mock.calls.at(-1)[0]).headers).toEqual({ 'x-request-id': 'request-sample' })
  })

  it('identifies matches in hidden fields and highlights literal log text without interpreting tags or patterns', async () => {
    vi.useFakeTimers()
    const wrapper = trackMount()
    await flushPromises()
    const search = () => wrapper.get('[data-testid="filter-toolbar-search"]')
    await search().setValue('203.0.113.10')
    await vi.advanceTimersByTimeAsync(410)
    await flushPromises()
    const row = wrapper.get('[data-testid="access-log-row"]')
    expect(row.text()).not.toContain('203.0.113.10')
    expect(row.get('[data-testid="access-hidden-match"]').text()).toContain('IP')
    await row.trigger('click')
    expect(document.querySelector('[data-testid="log-detail-fields"] mark').textContent).toBe('203.0.113.10')
    document.querySelector('[data-testid="log-detail-close"]').click()
    const message = '<button>Api[.]</button> api[.]'
    fetchAgentRuntimeLogsMock.mockResolvedValue({ entries: [{ source: 'example', message }] })
    await wrapper.get('[data-testid="logs-tab-runtime"]').trigger('click')
    await flushPromises()
    await search().setValue('API[.]')
    await vi.advanceTimersByTimeAsync(410)
    await flushPromises()
    const text = wrapper.get('.logs-message-text')
    expect(text.text()).toBe(message)
    expect(text.find('button').exists()).toBe(false)
    expect(text.findAll('mark').map(m => m.text())).toEqual(['Api[.]', 'api[.]'])
  })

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

  it('prefers explicit cross-day bounds and shows only a reported backend host in the results', async () => {
    mockRoute.query = {
      service_id: '12', since: '2026-12-30T23:50:00.123+08:00', until: '2026-12-31T00:05:00.456+08:00',
      alert_at: '2026-12-31T14:32:00+08:00'
    }
    const entry = { service_id: 12, timestamp: '2026-12-30T16:00:00Z', status: 502, method: 'GET', host: 'web.invalid' }
    fetchAgentAccessLogsMock.mockResolvedValueOnce({ entries: [
      { ...entry, upstream: 'https://admin:password@api.invalid:8443/a?q=private' },
      { ...entry, error: 'dial backend-that-was-not-reported.invalid' }
    ] })
    const wrapper = trackMount()
    await flushPromises()
    expect(fetchAgentAccessLogsMock).toHaveBeenLastCalledWith('local', expect.objectContaining({
      service_id: '12', since: '2026-12-30T15:50:00.123Z', until: '2026-12-30T16:05:00.456Z'
    }))
    expect(wrapper.get('[data-testid="logs-window"]').text()).toContain('.123')
    expect(wrapper.get('[data-testid="logs-window"]').text()).toContain('.456')
    const rows = wrapper.findAll('[data-testid="access-log-row"]')
    expect(rows[0].get('[data-testid="access-upstream"]').text()).toContain('api.invalid:8443')
    expect(rows[0].text()).not.toMatch(/admin|password|private/)
    expect(rows[1].find('[data-testid="access-upstream"]').exists()).toBe(false)
    await rows[0].trigger('click')
    const fields = document.querySelector('[data-testid="log-detail-fields"]').textContent
    expect(fields).toContain('https://api.invalid:8443')
    expect(fields).not.toMatch(/admin|password|private/)
    document.querySelector('[data-testid="log-detail-close"]').click()
    setLocale('en-US', { persist: false })
    await nextTick()
    expect(collectLeakedChinese(wrapper.element)).toEqual([])
  })

  it('can inspect context on the same tab and return to the exact search without persisting it', async () => {
    mockRoute.query = { agent_id: 'local', alert_at: '2026-12-15T12:00:00Z' }
    const wrapper = trackMount()
    await flushPromises()
    await wrapper.get('[data-testid="filter-toolbar-search"]').setValue('v1/fail')
    await wrapper.get('[data-testid="access-show-errors"]').trigger('click')
    await flushPromises()
    await wrapper.get('[data-testid="access-log-row"]').trigger('click')
    fetchAgentAccessLogsMock.mockResolvedValueOnce({ entries: [{ service_id: 99, timestamp: '2026-12-15T12:00:05Z' }] })
    document.querySelector('[data-testid="log-related-access"]').click()
    await flushPromises()
    expect(fetchAgentAccessLogsMock).toHaveBeenLastCalledWith('local', expect.objectContaining({
      service_id: '99', q: '', since: '2026-12-15T11:55:05.000Z', until: '2026-12-15T12:05:05.000Z'
    }))
    await wrapper.get('[data-testid="logs-comparison-back"]').trigger('click')
    await flushPromises()
    expect(fetchAgentAccessLogsMock).toHaveBeenLastCalledWith('local', expect.objectContaining({
      service_id: '', q: 'v1/fail', since: '2026-12-15T11:45:00.000Z', until: '2026-12-15T12:15:00.000Z'
    }))
    expect(wrapper.get('[data-testid="filter-chip-status"]').exists()).toBe(true)
    expect(JSON.stringify(mockRouter.replace.mock.calls)).not.toContain('v1/fail')
  })

  it.each([
    { service_id: '404' },
    { agent_id: 'deleted-node' },
    { agent_id: 'local?password=secret' },
    { service_id: ['12', '5'] },
    { since: 'not-an-instant', until: '2026-12-31T12:00:00Z' },
    { since: null },
    { alert_at: ['2026-12-31T12:00:00Z'] }
  ])('never falls back to all audit records for an invalid scope %j', async scope => {
    mockRoute.query = { tab: 'audit', ...scope }
    const wrapper = trackMount()
    await flushPromises()
    expect(wrapper.find('[data-testid="logs-target-error"]').exists()).toBe(true)
    expect(fetchAuditEventsPageMock).not.toHaveBeenCalled()
    expect(fetchAgentAccessLogsMock).not.toHaveBeenCalled()
    expect(fetchAgentRuntimeLogsMock).not.toHaveBeenCalled()
  })

  it('keeps the exact legacy audit target for nearby events without substituting the default log node', async () => {
    const event = {
      target_kind: 'http_rule', target_id: 'remote:12', service_id: 12, action: 'http_rule.update',
      created_at: '2026-12-15T12:01:00Z'
    }
    fetchAuditEventsPageMock.mockResolvedValue({ audit_events: [event] })
    mockRoute.query = { tab: 'audit' }
    const wrapper = trackMount()
    await flushPromises()
    await wrapper.get('[data-testid="audit-log-row"]').trigger('click')
    expect(document.querySelector('[data-testid="log-related-runtime"]')).toBeNull()
    expect(document.querySelector('[data-testid="log-related-access"]')).toBeNull()
    document.querySelector('[data-testid="log-related-audit"]').click()
    await flushPromises()
    expect(fetchAuditEventsPageMock).toHaveBeenLastCalledWith(expect.objectContaining({
      target_kind: 'http_rule', target_id: 'remote:12', since: '2026-12-15T11:56:00.000Z', until: '2026-12-15T12:06:00.000Z'
    }))
    expect(wrapper.get('[data-testid="logs-scope-note"]').text()).toContain('remote:12')
    expect(wrapper.get('[data-testid="audit-log-row"]').text()).toContain('http_rule.update')
    await wrapper.get('[data-testid="logs-comparison-back"]').trigger('click')
    await flushPromises()
    expect(fetchAuditEventsPageMock).toHaveBeenLastCalledWith(expect.objectContaining({ target_kind: '', target_id: '' }))
  })

  it('blocks the audit query when a manually selected node has disappeared', async () => {
    const wrapper = trackMount()
    await flushPromises()
    await pickNode(wrapper, 'access-filter-agent', 'missing')
    await wrapper.get('[data-testid="logs-tab-audit"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="logs-target-error"]').text()).toContain('指定节点')
    expect(fetchAuditEventsPageMock).not.toHaveBeenCalled()
  })

  it('keeps the selected certificate in nearby audit records and restores the previous selection', async () => {
    mockRoute.query = { tab: 'audit', service_id: '12' }
    fetchAuditEventsPageMock.mockResolvedValueOnce({ audit_events: [] })
      .mockResolvedValue({ audit_events: [{
        target_kind: 'certificate', target_id: '77', created_at: '2026-12-15T12:00:00Z'
      }] })
    const wrapper = trackMount()
    await flushPromises()
    await selectBaseOption(wrapper, 'audit-filter-kind', 'certificate')
    await wrapper.get('[data-testid="audit-log-row"]').trigger('click')
    document.querySelector('[data-testid="log-related-audit"]').click()
    await flushPromises()
    expect(fetchAuditEventsPageMock).toHaveBeenLastCalledWith(expect.objectContaining({
      target_kind: 'certificate', target_id: '77', since: '2026-12-15T11:55:00.000Z', until: '2026-12-15T12:05:00.000Z'
    }))
    const scope = wrapper.get('[data-testid="logs-scope-note"]').text()
    expect(scope).toContain('证书')
    expect(scope).toContain('77')
    expect(scope).not.toContain('节点')
    expect(JSON.stringify(mockRouter.replace.mock.calls)).not.toContain('77')
    await wrapper.get('[data-testid="logs-comparison-back"]').trigger('click')
    await flushPromises()
    expect(fetchAuditEventsPageMock).toHaveBeenLastCalledWith(expect.objectContaining({
      target_kind: 'certificate', target_id: '', since: '', until: ''
    }))
    await wrapper.get('[data-testid="logs-restore"]').trigger('click')
    await flushPromises()
    expect(fetchAuditEventsPageMock).toHaveBeenLastCalledWith(expect.objectContaining({
      target_kind: 'service', target_id: '12'
    }))
  })

  it.each([
    ['system', '', '系统'],
    ['', '77', '77'],
    ['', '', '未指定']
  ])('explains nearby audit scope for incomplete target %s/%s', async (kind, id, label) => {
    mockRoute.query = { tab: 'audit' }
    fetchAuditEventsPageMock.mockResolvedValue({ audit_events: [{
      target_kind: kind, target_id: id, created_at: '2026-12-15T12:00:00Z'
    }] })
    const wrapper = trackMount()
    await flushPromises()
    await wrapper.get('[data-testid="audit-log-row"]').trigger('click')
    const nearby = document.querySelector('[data-testid="log-related-audit"]')
    if (!kind && !id) expect(nearby.textContent).toContain('全部')
    nearby.click()
    await flushPromises()
    expect(fetchAuditEventsPageMock).toHaveBeenLastCalledWith(expect.objectContaining({
      target_kind: kind, target_id: id
    }))
    expect(wrapper.get('[data-testid="logs-scope-note"]').text()).toContain(label)
  })

  it.each([false, true])('restores the linked node for a new time window with a pending manual selection = %s', async pending => {
    const route = { service_id: '12', agent_id: 'relay3' }
    mockRoute.query = { ...route, alert_at: '2026-12-15T12:00:00Z' }
    fetchAgentsMock.mockResolvedValue([{ id: 'relay3', name: 'Relay 3' }, { id: 'nodeB', name: 'Node B' }])
    fetchAgentAccessLogsMock.mockResolvedValue({ entries: [] })
    const wrapper = trackMount()
    await flushPromises()
    let finish
    if (pending) fetchAgentOptionsMock.mockImplementationOnce(() => new Promise(resolve => { finish = resolve }))
    await pickNode(wrapper, 'access-filter-agent', 'nodeB')
    if (!pending) expect(fetchAgentAccessLogsMock).toHaveBeenLastCalledWith('nodeB', expect.objectContaining({ service_id: '' }))
    fetchAgentAccessLogsMock.mockClear()
    mockRoute.query = { ...route, alert_at: '2026-12-31T14:32:00+08:00' }
    await flushPromises()
    finish?.({ items: [toOption({ id: 'nodeB', name: 'Node B' })] })
    await flushPromises()
    expect(fetchAgentAccessLogsMock).toHaveBeenCalledTimes(1)
    expect(fetchAgentAccessLogsMock).toHaveBeenLastCalledWith('relay3', expect.objectContaining({
      service_id: '12', since: '2026-12-31T06:17:00.000Z', until: '2026-12-31T06:47:00.000Z'
    }))
    expect(wrapper.get('[data-testid="logs-scope"]').text()).toContain('Relay 3')
    expect(wrapper.find('[data-testid="logs-restore"]').exists()).toBe(false)
    await pickNode(wrapper, 'access-filter-agent', 'nodeB')
    mockRoute.query = { ...mockRoute.query, since: '2026-12-31T06:21:00Z', until: '2026-12-31T06:36:00Z' }
    await flushPromises()
    expect(fetchAgentAccessLogsMock).toHaveBeenLastCalledWith('relay3', expect.objectContaining({
      service_id: '12', since: '2026-12-31T06:21:00.000Z', until: '2026-12-31T06:36:00.000Z'
    }))
  })

  it('keeps a service-only event scoped without polling its new entry or another node', async () => {
    const bounds = { since: '2026-12-15T11:45:00.000Z', until: '2026-12-15T12:15:00.000Z' }
    const origin = { service_id: '12', alert_scope: 'service', ...bounds }
    mockRoute.query = { ...origin, token: 'private' }
    fetchAgentsMock.mockResolvedValue([{ id: 'alternative' }, { id: 'local' }])
    fetchAuditEventsPageMock.mockResolvedValue({ audit_events: [
      { target_kind: 'service', target_id: '12', created_at: '2026-12-15T12:00:00.000Z' }
    ] })
    fetchAgentAccessLogsMock.mockResolvedValue({ entries: [] })
    const wrapper = trackMount()
    await flushPromises()
    expect(wrapper.get('[data-testid="logs-node-choice"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="logs-latest"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="logs-scope-note"]').text()).toContain('原节点')
    expect(wrapper.getComponent(RouterLinkStub).props('to').query).toEqual({ alert_scope: 'service', ...bounds })
    expect(fetchAgentOptionsMock).not.toHaveBeenCalled()
    expect(fetchAgentAccessLogsMock).not.toHaveBeenCalled()
    await wrapper.get('[data-testid="logs-tab-runtime"]').trigger('click')
    await flushPromises()
    expect(mockRouter.replace).toHaveBeenLastCalledWith({ query: { ...origin, tab: 'runtime' } })
    expect(fetchAgentRuntimeLogsMock).not.toHaveBeenCalled()
    await pickNode(wrapper, 'logs-incident-node', 'gone')
    expect(wrapper.get('[data-testid="logs-node-choice"] [role="alert"]').text()).toContain('无法找到')
    expect(fetchAgentRuntimeLogsMock).not.toHaveBeenCalled()
    await wrapper.get('[data-testid="logs-tab-audit"]').trigger('click')
    await flushPromises()
    expect(fetchAuditEventsPageMock).toHaveBeenLastCalledWith(expect.objectContaining({
      ...bounds, target_kind: 'service', target_id: '12'
    }))
    const href = wrapper.get('[data-testid="audit-service-link"]').attributes('href')
    expect(href).toContain('alert_scope=service')
    expect(href).not.toContain('agent_id')
    await wrapper.get('[data-testid="audit-log-row"]').trigger('click')
    const link = document.querySelector('[data-testid="log-detail-service-link"]')
    expect(link.getAttribute('href')).toBe(href)
    link.click()
    await flushPromises()
    await wrapper.get('[data-testid="logs-tab-access"]').trigger('click')
    await flushPromises()
    await pickNode(wrapper, 'logs-incident-node', 'alternative')
    expect(fetchAgentAccessLogsMock).toHaveBeenCalledExactlyOnceWith('alternative', expect.objectContaining({
      service_id: '12', ...bounds
    }))
    expect(wrapper.get('[data-testid="logs-scope-note"]').text()).toContain('手动选择')
    await wrapper.get('[data-testid="logs-restore"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="logs-node-choice"]').exists()).toBe(true)
    expect(fetchAgentAccessLogsMock).toHaveBeenCalledTimes(1)
  })

  it.each([
    { alert_scope: 'service' },
    { alert_scope: 'service', service_id: '12' },
    { alert_scope: 'service', service_id: '12', alert_at: '2026-12-31T12:00:00Z', agent_id: 'local' },
    { alert_scope: ['service'], service_id: '12', alert_at: '2026-12-31T12:00:00Z' }
  ])('does not use an implicit node for a malformed service-only link %o', async query => {
    mockRoute.query = query
    const wrapper = trackMount()
    await flushPromises()
    expect(wrapper.find('[data-testid="logs-target-error"]').exists()).toBe(true)
    expect(fetchAgentAccessLogsMock).not.toHaveBeenCalled()
    expect(fetchAuditEventsPageMock).not.toHaveBeenCalled()
  })

  it('carries the verified incident node through the return link and matching audit links only', async () => {
    mockRoute.query = { service_id: '12', agent_id: 'relay3', alert_at: '2026-12-15T12:00:00Z', token: 'private' }
    fetchAgentsMock.mockResolvedValue([{ id: 'relay3' }, { id: 'local' }])
    const event = { target_kind: 'service', target_id: '12', created_at: mockRoute.query.alert_at }
    fetchAuditEventsPageMock.mockResolvedValueOnce({ audit_events: [event] })
    fetchAgentAccessLogsMock.mockResolvedValue({ entries: [] })
    const wrapper = trackMount()
    await flushPromises()
    expect(wrapper.getComponent(RouterLinkStub).props('to')).toEqual({
      name: 'service-detail', params: { id: '12' },
      query: {
        agent_id: 'relay3', alert_at: '2026-12-15T12:00:00.000Z',
        since: '2026-12-15T11:45:00.000Z', until: '2026-12-15T12:15:00.000Z'
      }
    })
    await wrapper.get('[data-testid="logs-tab-audit"]').trigger('click')
    await flushPromises()
    const link = wrapper.get('[data-testid="audit-service-link"]')
    const href = link.attributes('href')
    expect(href).toContain('agent_id=relay3')
    expect(href).not.toContain('private')
    await link.trigger('click')
    expect(mockRouter.push).toHaveBeenLastCalledWith(href)
    await wrapper.get('[data-testid="audit-log-row"]').trigger('click')
    const detailLink = document.querySelector('[data-testid="log-detail-service-link"]')
    expect(detailLink.getAttribute('href')).toBe(href)
    detailLink.click()
    await flushPromises()
    expect(mockRouter.push).toHaveBeenLastCalledWith(href)
    fetchAuditEventsPageMock.mockResolvedValueOnce({ audit_events: [{ ...event, target_id: '5' }, event] })
    await selectBaseOption(wrapper, 'audit-filter-kind', '')
    expect(wrapper.get('[data-testid="audit-service-link"]').attributes('href')).not.toContain('agent_id')
    await wrapper.get('[data-testid="audit-log-row"]').trigger('click')
    const drawerHref = () => document.querySelector('[data-testid="log-detail-service-link"]').getAttribute('href')
    expect(drawerHref()).not.toContain('agent_id')
    document.querySelector('[data-testid="log-detail-next"]').click()
    await nextTick()
    expect(drawerHref()).toContain('agent_id=relay3')
  })

  it.each(['access', 'audit'])('retains an explicitly linked node when opening the same service from %s without a time range', async tab => {
    mockRoute.query = { tab, service_id: '12', agent_id: 'relay3' }
    fetchAgentsMock.mockResolvedValue([{ id: 'relay3' }, { id: 'local' }])
    fetchAgentAccessLogsMock.mockResolvedValue({ agent_id: 'relay3', entries: [{ service_id: 12 }] })
    fetchAuditEventsPageMock.mockResolvedValue({ audit_events: [{ target_kind: 'service', target_id: '12' }] })
    const wrapper = trackMount()
    await flushPromises()
    const href = '/services/12?agent_id=relay3'
    const link = wrapper.get(`[data-testid="${tab}-service-link"]`)
    expect(link.attributes('href')).toBe(href)
    await link.trigger('click')
    expect(mockRouter.push).toHaveBeenLastCalledWith(href)
    await wrapper.get(`[data-testid="${tab}-log-row"]`).trigger('click')
    expect(document.querySelector('[data-testid="log-detail-service-link"]').getAttribute('href')).toBe(href)
  })

  it('does not turn an unknown audit association into a verified log node on a second lookup', async () => {
    mockRoute.query = { tab: 'audit' }
    fetchAuditEventsPageMock.mockResolvedValue({ audit_events: [{
      target_kind: 'service', target_id: '456', created_at: '2026-12-15T12:00:00Z'
    }] })
    const wrapper = trackMount()
    await flushPromises()
    for (let i = 0; i < 2; i++) {
      await wrapper.get('[data-testid="audit-log-row"]').trigger('click')
      expect(document.querySelector('[data-testid="log-related-access"]')).toBeNull()
      expect(document.querySelector('[data-testid="log-related-runtime"]')).toBeNull()
      document.querySelector('[data-testid="log-related-audit"]').click()
      await flushPromises()
    }
    expect(fetchAuditEventsPageMock).toHaveBeenLastCalledWith(expect.objectContaining({
      target_kind: 'service', target_id: '456'
    }))
  })

  it('blocks an in-place navigation from unrestricted audit to a malformed time or object', async () => {
    mockRoute.query = { tab: 'audit' }
    const wrapper = trackMount()
    await flushPromises()
    await wrapper.get('[data-testid="audit-log-row"]').trigger('click')
    mockRoute.query = { tab: 'audit', since: null }
    await flushPromises()
    expect(wrapper.find('[data-testid="logs-target-error"]').exists()).toBe(true)
    expect(document.querySelector('[data-testid="log-detail-drawer"]')).toBeNull()
    mockRoute.query = { tab: 'audit', service_id: null }
    await flushPromises()
    expect(wrapper.find('[data-testid="logs-target-error"]').exists()).toBe(true)
    expect(fetchAuditEventsPageMock).toHaveBeenCalledTimes(1)
    mockRoute.query = { tab: 'audit' }
    await flushPromises()
    expect(wrapper.find('[data-testid="logs-target-error"]').exists()).toBe(false)
    expect(fetchAuditEventsPageMock).toHaveBeenCalledTimes(2)
  })

  it('keeps an open sample during a timeout and closes it when a later response is out of scope', async () => {
    mockRoute.query = { tab: 'runtime' }
    const wrapper = trackMount()
    await flushPromises()
    const drawer = () => document.querySelector('[data-testid="log-detail-drawer"]')
    for (const response of [null, { agent_id: 'unrelated', entries: [] }]) {
      let settle
      fetchAgentRuntimeLogsMock.mockImplementationOnce(() => new Promise((resolve, reject) => {
        settle = () => response ? resolve(response) : reject(new Error('timeout'))
      }))
      await wrapper.get('[data-testid="runtime-refresh-btn"]').trigger('click')
      await wrapper.get('[data-testid="runtime-log-row"]').trigger('click')
      settle()
      await flushPromises()
      if (!response) {
        expect(drawer().textContent).toContain('handshake')
        drawer().querySelector('[data-testid="log-detail-close"]').click()
        await nextTick()
      } else {
        expect(drawer()).toBeNull()
        expect(wrapper.findAll('[data-testid="runtime-log-row"]')).toHaveLength(0)
        expect(wrapper.text()).toContain('其他节点')
      }
    }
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

  it('distinguishes an empty window, disabled collection, expiry and an unexpected reporting node', async () => {
    mockRoute.query = { alert_at: '2026-12-15T12:00:00Z', agent_id: 'local' }
    fetchAgentAccessLogsMock.mockResolvedValueOnce({ entries: [] })
      .mockResolvedValueOnce({ entries: [], enabled: false })
      .mockResolvedValueOnce({ entries: [], expired: true })
      .mockResolvedValueOnce({ agent_id: 'other', entries: [{ path: 'foreign-data' }] })
    const wrapper = trackMount()
    await flushPromises()
    expect(wrapper.text()).toContain('此时段内未查到记录')
    expect(wrapper.text()).not.toContain('所选时段已超出日志保留期')
    await wrapper.get('[data-testid="access-refresh-btn"]').trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('访问日志已关闭')
    await wrapper.get('[data-testid="access-refresh-btn"]').trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('所选时段已超出日志保留期')
    await wrapper.get('[data-testid="access-retry-btn"]').trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('返回的记录属于其他节点')
    expect(wrapper.text()).not.toContain('foreign-data')
    await wrapper.get('[data-testid="access-retry-btn"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="access-log-row"]').exists()).toBe(true)
    fetchAgentRuntimeLogsMock.mockResolvedValueOnce({ entries: [], enabled: false })
    await wrapper.get('[data-testid="logs-tab-runtime"]').trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('未开启运行日志采集')
  })

  it.each([
    ['access', fetchAgentAccessLogsMock, 403, '没有权限查看'],
    ['runtime', fetchAgentRuntimeLogsMock, 404, '无法读取原对象'],
    ['audit', fetchAuditEventsPageMock, 410, '已超出日志保留期']
  ])('discards stale %s rows when the requested records become unavailable', async (tab, request, status, message) => {
    mockRoute.query = { tab }
    const wrapper = trackMount()
    await flushPromises()
    const rows = () => wrapper.findAll('.logs-row')
    expect(rows().length).toBeGreaterThan(0)
    let failRequest
    request.mockImplementationOnce(() => new Promise((resolve, reject) => { failRequest = reject }))
    await wrapper.get('[data-testid="' + tab + '-refresh-btn"]').trigger('click')
    await rows()[0].trigger('click')
    expect(document.querySelector('[data-testid="log-detail-copy-json"]')).not.toBeNull()
    failRequest({ response: { status } })
    await flushPromises()
    expect(wrapper.text()).toContain(message)
    expect(rows()).toHaveLength(0)
    expect(document.querySelector('[data-testid="log-detail-drawer"]')).toBeNull()
    const drawer = wrapper.getComponent({ name: 'LogDetailDrawer' })
    expect(drawer.props('entry')).toBeNull()
    expect(drawer.props('total')).toBe(0)
    expect(wrapper.find('[data-testid="logs-last-updated"]').exists()).toBe(false)
    await wrapper.get('[data-testid="' + tab + '-retry-btn"]').trigger('click')
    await flushPromises()
    expect(rows().length).toBeGreaterThan(0)
  })
})
