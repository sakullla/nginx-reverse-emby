import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { nextTick, reactive } from 'vue'
import LogsPage from './LogsPage.vue'
import { setLocale } from '../i18n'
import { resetModalStack } from '../composables/useModalStack'

const CJK_RE = /[\u4e00-\u9fff]/

const mockRoute = reactive({ query: {} })
const mockRouter = { replace: vi.fn(() => Promise.resolve()) }

const fetchAgentsMock = vi.fn()
const fetchRulesMock = vi.fn()
const fetchL4RulesMock = vi.fn()
const fetchAgentAccessLogsMock = vi.fn()
const fetchAgentRuntimeLogsMock = vi.fn()
const fetchAuditEventsPageMock = vi.fn()
const clearAuditEventsMock = vi.fn()

vi.mock('vue-router', () => ({
  useRoute: () => mockRoute,
  useRouter: () => mockRouter
}))

vi.mock('../api', () => ({
  fetchAgents: (...args) => fetchAgentsMock(...args),
  fetchRules: (...args) => fetchRulesMock(...args),
  fetchL4Rules: (...args) => fetchL4RulesMock(...args)
}))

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
    ...options
  })
  mountedWrappers.push(wrapper)
  return wrapper
}

async function selectBaseOption(wrapper, testId, value) {
  const selectRoot = wrapper.get(`[data-testid="${testId}"]`)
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

describe('LogsPage', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    setLocale('zh-CN', { persist: false })
    mockRoute.query = {}
    fetchAgentsMock.mockResolvedValue([
      { id: 'local', name: 'Local Node', is_local: true, status: 'online' },
      { id: 'edge-offline', name: 'Edge Offline', is_local: false, status: 'offline' }
    ])
    fetchRulesMock.mockResolvedValue([
      { id: 12, frontend_url: 'https://media.example.com' }
    ])
    fetchL4RulesMock.mockResolvedValue([
      { id: 5, protocol: 'tcp', listen_port: 8443 }
    ])
    fetchAgentAccessLogsMock.mockResolvedValue({
      agent_id: 'local',
      enabled: true,
      entries: [
        {
          timestamp: '2026-12-15T12:00:00Z',
          protocol: 'https',
          rule_id: 12,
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
          rule_id: 99,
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
          result: 'succeeded',
          metadata: {
            method: 'POST',
            request: {
              basic_auth: '[REDACTED]',
              long_note: 'A'.repeat(240) + '__END_MARKER__'
            }
          },
          created_at: '2026-12-15T12:01:00Z'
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

  it('uses Nova BaseSelect controls (no raw selects), loads access logs, resolves rule labels with #id fallback, and shows metrics', async () => {
    const wrapper = trackMount()
    await flushPromises()

    expect(wrapper.findAll('select')).toHaveLength(0)
    expect(fetchAgentAccessLogsMock).toHaveBeenCalledWith('local', expect.objectContaining({ limit: 200 }))

    const tableText = wrapper.get('[data-testid="access-logs-table"]').text()
    expect(tableText).toContain('media.example.com/play?token=[REDACTED]')
    expect(tableText).toContain('http://127.0.0.1:8096')
    expect(tableText).toContain('200')
    // Resolved rule label for #12 and #99 fallback
    expect(tableText).toContain('media.example.com')
    expect(tableText).toContain('#12')
    expect(tableText).toContain('#99')

    const metricsText = wrapper.get('[data-testid="logs-metrics-strip"]').text()
    expect(metricsText).toContain('2')
    expect(metricsText).toContain('1')
    expect(metricsText).toContain('317 ms')
  })

  it('keeps access logs working with #id fallback when rule lookup fails', async () => {
    fetchRulesMock.mockRejectedValueOnce(new Error('rules unavailable'))
    fetchL4RulesMock.mockRejectedValueOnce(new Error('l4 unavailable'))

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

    await wrapper.get('[data-testid="access-status-pill-4xx"]').trigger('click')
    await flushPromises()
    expect(fetchAgentAccessLogsMock).toHaveBeenLastCalledWith(
      'local',
      expect.objectContaining({ status_class: '4xx' })
    )

    await wrapper.get('[data-testid="access-status-pill-errors"]').trigger('click')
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

    await selectBaseOption(wrapper, 'access-filter-agent', 'edge-offline')

    expect(wrapper.find('[data-testid="logs-agent-offline"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="logs-agent-offline"]').text()).toContain('离线')

    await wrapper.get('[data-testid="logs-tab-runtime"]').trigger('click')
    await flushPromises()

    expect(fetchAgentRuntimeLogsMock).not.toHaveBeenCalled()
    expect(wrapper.find('[data-testid="logs-agent-offline"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="logs-agent-offline"]').text()).toContain('Edge Offline')
  })

  it('passes RFC3339 since/until from quick time-range pills and custom inputs on access logs', async () => {
    const wrapper = trackMount()
    await flushPromises()

    await wrapper.get('[data-testid="access-time-pill-1h"]').trigger('click')
    await flushPromises()
    const presetCall = fetchAgentAccessLogsMock.mock.calls.at(-1)[1]
    expect(presetCall.since).toMatch(/^\d{4}-\d{2}-\d{2}T.*Z$/)
    expect(presetCall.until).toMatch(/^\d{4}-\d{2}-\d{2}T.*Z$/)

    await wrapper.get('[data-testid="access-time-pill-custom"]').trigger('click')
    await nextTick()
    await wrapper.get('[data-testid="access-filter-since"]').setValue('2026-12-15T10:00')
    await wrapper.get('[data-testid="access-filter-until"]').setValue('2026-12-15T12:00')
    await wrapper.get('form').trigger('submit')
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

    await wrapper.get('[data-testid="runtime-level-pill-error"]').trigger('click')
    await flushPromises()
    expect(fetchAgentRuntimeLogsMock).toHaveBeenLastCalledWith(
      'local',
      expect.objectContaining({ level: 'error', limit: 200 })
    )

    await wrapper.get('[data-testid="runtime-time-pill-6h"]').trigger('click')
    await flushPromises()
    const runtimeTimeCall = fetchAgentRuntimeLogsMock.mock.calls.at(-1)[1]
    expect(runtimeTimeCall.since).toMatch(/^\d{4}-\d{2}-\d{2}T.*Z$/)
    expect(runtimeTimeCall.until).toMatch(/^\d{4}-\d{2}-\d{2}T.*Z$/)
  })

  it('switches to global audit log tab, filters by result and time range, paginates, and supports clearing audit logs', async () => {
    const wrapper = trackMount()
    await flushPromises()

    await wrapper.get('[data-testid="logs-tab-audit"]').trigger('click')
    await flushPromises()

    expect(fetchAuditEventsPageMock).toHaveBeenCalledWith(expect.objectContaining({ limit: 50, page: 1 }))
    expect(wrapper.get('[data-testid="audit-logs-table"]').text()).toContain('http_rule.create')
    expect(wrapper.get('[data-testid="audit-logs-table"]').text()).toContain('[REDACTED]')

    await wrapper.get('[data-testid="audit-result-pill-failed"]').trigger('click')
    await flushPromises()
    expect(fetchAuditEventsPageMock).toHaveBeenLastCalledWith(
      expect.objectContaining({ result: 'failed', page: 1 })
    )

    await wrapper.get('[data-testid="audit-time-pill-24h"]').trigger('click')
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

    await wrapper.get('[data-testid="audit-next-btn"]').trigger('click')
    await flushPromises()

    expect(fetchAuditEventsPageMock).toHaveBeenLastCalledWith(expect.objectContaining({ limit: 50, page: 2 }))
    expect(wrapper.get('[data-testid="audit-logs-table"]').text()).toContain('alert_channel.create')

    await wrapper.get('[data-testid="audit-clear-btn"]').trigger('click')
    expect(wrapper.find('[data-testid="audit-clear-confirm-banner"]').exists()).toBe(true)
    await wrapper.get('[data-testid="audit-clear-cancel-btn"]').trigger('click')
    expect(wrapper.find('[data-testid="audit-clear-confirm-banner"]').exists()).toBe(false)

    fetchAuditEventsPageMock.mockResolvedValueOnce({
      audit_events: [],
      next_cursor: '',
      has_more: false,
      total: 0,
      page: 1,
      limit: 50,
      total_pages: 0
    })

    await wrapper.get('[data-testid="audit-clear-btn"]').trigger('click')
    await wrapper.get('[data-testid="audit-clear-confirm-btn"]').trigger('click')
    await flushPromises()

    expect(clearAuditEventsMock).toHaveBeenCalledTimes(1)
    expect(wrapper.get('[data-testid="logs-audit-notice"]').text()).toContain('80')
  })

  it('opens LogDetailDrawer with full untruncated metadata, error text, and working copy JSON/summary actions', async () => {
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

    drawer.querySelector('[data-testid="log-detail-copy-json"]').click()
    await flushPromises()
    expect(writeTextMock).toHaveBeenCalledWith(expect.stringContaining('"status": 502'))

    drawer.querySelector('[data-testid="log-detail-copy-summary"]').click()
    await flushPromises()
    expect(writeTextMock).toHaveBeenLastCalledWith(expect.stringContaining('api.example.com/v1/fail'))

    drawer.querySelector('[data-testid="log-detail-close"]').click()
    await nextTick()
    expect(document.querySelector('[data-testid="log-detail-drawer"]')).toBeNull()

    // Switch to Audit tab and verify untruncated pretty JSON metadata (>180 chars)
    await wrapper.get('[data-testid="logs-tab-audit"]').trigger('click')
    await flushPromises()
    await wrapper.get('[data-testid="audit-log-row"]').trigger('click')
    await nextTick()

    const auditDrawer = document.querySelector('[data-testid="log-detail-drawer"]')
    expect(auditDrawer).not.toBeNull()
    const metadataText = auditDrawer.querySelector('[data-testid="log-detail-metadata"]').textContent
    expect(metadataText).toContain('__END_MARKER__')
    expect(metadataText).toContain('\n')

    // Close and inspect Runtime row
    auditDrawer.querySelector('[data-testid="log-detail-close"]').click()
    await nextTick()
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
      rule_id: 12,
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

    await wrapper.get('[data-testid="access-next-btn"]').trigger('click')
    await nextTick()
    expect(wrapper.findAll('[data-testid="access-log-row"]')).toHaveLength(5)
    expect(wrapper.get('[data-testid="access-logs-table"]').text()).toContain('/item-25')
  })

  it('supports controllable auto-refresh polling, pauses on offline/error, and clears timer on unmount', async () => {
    vi.useFakeTimers()
    const wrapper = trackMount()
    await flushPromises()

    expect(fetchAgentAccessLogsMock).toHaveBeenCalledTimes(1)

    const toggle = wrapper.get('[data-testid="logs-auto-refresh-toggle"]')
    expect(toggle.attributes('aria-pressed')).toBe('false')

    await toggle.trigger('click')
    await flushPromises()
    expect(toggle.attributes('aria-pressed')).toBe('true')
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
    expect(toggle.attributes('aria-pressed')).toBe('false')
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

  it('renders all 3 tabs and LogDetailDrawer in en-US with zero Chinese leaks', async () => {
    setLocale('en-US', { persist: false })
    const wrapper = trackMount()
    await flushPromises()

    expect(CJK_RE.test(wrapper.text())).toBe(false)

    await wrapper.findAll('[data-testid="access-log-row"]')[0].trigger('click')
    await nextTick()
    expect(CJK_RE.test(document.querySelector('[data-testid="log-detail-drawer"]').textContent)).toBe(false)
    document.querySelector('[data-testid="log-detail-close"]').click()
    await nextTick()

    await wrapper.get('[data-testid="logs-tab-runtime"]').trigger('click')
    await flushPromises()
    expect(CJK_RE.test(wrapper.text())).toBe(false)
    await wrapper.findAll('[data-testid="runtime-log-row"]')[0].trigger('click')
    await nextTick()
    expect(CJK_RE.test(document.querySelector('[data-testid="log-detail-drawer"]').textContent)).toBe(false)
    document.querySelector('[data-testid="log-detail-close"]').click()
    await nextTick()

    await wrapper.get('[data-testid="logs-tab-audit"]').trigger('click')
    await flushPromises()
    expect(CJK_RE.test(wrapper.text())).toBe(false)
    await wrapper.get('[data-testid="audit-log-row"]').trigger('click')
    await nextTick()
    expect(CJK_RE.test(document.querySelector('[data-testid="log-detail-drawer"]').textContent)).toBe(false)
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
    expect(wrapper.find('[data-testid="access-reset-filters-btn"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="access-empty-clear-filters-btn"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="access-logs-table"]').text()).toContain('暂无匹配的代理访问日志')

    // Apply filter -> empty result -> shows filtered-empty message + toolbar reset + empty-state clear buttons
    fetchAgentAccessLogsMock.mockResolvedValueOnce({
      agent_id: 'local',
      enabled: true,
      entries: [],
      total: 0,
      truncated: false
    })
    await wrapper.get('[data-testid="access-status-pill-4xx"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="access-reset-filters-btn"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="access-empty-clear-filters-btn"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="access-card-empty-clear-filters-btn"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="access-logs-table"]').text()).toContain('当前筛选条件下无匹配的代理访问日志')

    // Click empty-state Clear Filters -> clears filters and reloads
    await wrapper.get('[data-testid="access-empty-clear-filters-btn"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="access-reset-filters-btn"]').exists()).toBe(false)
    expect(fetchAgentAccessLogsMock).toHaveBeenLastCalledWith(
      'local',
      expect.objectContaining({ protocol: '', status_class: '', rule_id: '', q: '' })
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
    expect(wrapper.find('[data-testid="runtime-reset-filters-btn"]').exists()).toBe(false)

    fetchAgentRuntimeLogsMock.mockResolvedValueOnce({
      agent_id: 'local',
      enabled: true,
      entries: [],
      total: 0,
      truncated: false
    })
    await wrapper.get('[data-testid="runtime-level-pill-error"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="runtime-reset-filters-btn"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="runtime-empty-clear-filters-btn"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="runtime-logs-table"]').text()).toContain('当前筛选条件下无匹配的节点运行日志')

    await wrapper.get('[data-testid="runtime-reset-filters-btn"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="runtime-reset-filters-btn"]').exists()).toBe(false)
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
    expect(wrapper.find('[data-testid="audit-reset-filters-btn"]').exists()).toBe(false)

    fetchAuditEventsPageMock.mockResolvedValueOnce({
      audit_events: [],
      total: 0,
      has_more: false,
      page: 1,
      limit: 50,
      total_pages: 0
    })
    await wrapper.get('[data-testid="audit-result-pill-denied"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="audit-reset-filters-btn"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="audit-empty-clear-filters-btn"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="audit-logs-table"]').text()).toContain('当前筛选条件下无匹配的操作审计记录')

    await wrapper.get('[data-testid="audit-empty-clear-filters-btn"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="audit-reset-filters-btn"]').exists()).toBe(false)
    expect(fetchAuditEventsPageMock).toHaveBeenLastCalledWith(
      expect.objectContaining({ target_kind: '', result: '', q: '', page: 1 })
    )
  })

  it('surfaces fetchAgents failure on runtime and access tabs and recovers via inline Retry buttons', async () => {
    // Direct visit to ?tab=runtime when fetchAgents fails
    mockRoute.query = { tab: 'runtime' }
    fetchAgentsMock.mockRejectedValueOnce(new Error('agents backend unavailable'))

    const wrapper = trackMount()
    await flushPromises()

    expect(wrapper.find('[data-testid="logs-runtime-error"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="logs-runtime-error"]').text()).toContain('agents backend unavailable')
    expect(wrapper.find('[data-testid="runtime-retry-btn"]').exists()).toBe(true)

    // Retry should re-run fetchAgents() and then load runtime logs
    await wrapper.get('[data-testid="runtime-retry-btn"]').trigger('click')
    await flushPromises()

    expect(fetchAgentsMock).toHaveBeenCalledTimes(2)
    expect(fetchAgentRuntimeLogsMock).toHaveBeenCalledWith('local', expect.objectContaining({ limit: 200 }))
    expect(wrapper.find('[data-testid="logs-runtime-error"]').exists()).toBe(false)

    // Access query failure exposes inline access-retry-btn
    fetchAgentAccessLogsMock.mockRejectedValueOnce(new Error('access query timeout'))
    await wrapper.get('[data-testid="logs-tab-access"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="logs-access-error"]').text()).toContain('access query timeout')
    await wrapper.get('[data-testid="access-retry-btn"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="logs-access-error"]').exists()).toBe(false)

    // Audit query failure exposes inline audit-retry-btn
    fetchAuditEventsPageMock.mockRejectedValueOnce(new Error('audit db busy'))
    await wrapper.get('[data-testid="logs-tab-audit"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="logs-audit-error"]').text()).toContain('audit db busy')
    await wrapper.get('[data-testid="audit-retry-btn"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="logs-audit-error"]').exists()).toBe(false)
  })

  it('clears ruleId on protocol change and preserves fallback option when active uncached ruleId disappears from entries', async () => {
    const wrapper = trackMount()
    await flushPromises()

    // Select uncached rule #99 (present in initial entries)
    fetchAgentAccessLogsMock.mockResolvedValueOnce({
      agent_id: 'local',
      enabled: true,
      entries: [],
      total: 0,
      truncated: false
    })
    await selectBaseOption(wrapper, 'access-filter-rule', '99')
    expect(fetchAgentAccessLogsMock).toHaveBeenLastCalledWith(
      'local',
      expect.objectContaining({ rule_id: '99' })
    )
    // Even though entries is now empty, BaseSelect must keep displaying #99 (NOT '全部规则')
    const ruleTrigger = wrapper.get('[data-testid="access-filter-rule"] .base-select__trigger')
    expect(ruleTrigger.text()).toContain('#99')

    // Switching protocol to l4 clears stale ruleId so it is not sent
    await selectBaseOption(wrapper, 'access-filter-protocol', 'l4')
    expect(fetchAgentAccessLogsMock).toHaveBeenLastCalledWith(
      'local',
      expect.objectContaining({ protocol: 'l4', rule_id: '' })
    )
    expect(ruleTrigger.text()).toContain('全部规则')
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

    // Switch to offline node while slow local request is still in-flight
    await selectBaseOption(wrapper, 'access-filter-agent', 'edge-offline')
    expect(wrapper.find('[data-testid="logs-agent-offline"]').exists()).toBe(true)

    // Now settle the superseded slow local request -> must NOT overwrite offline state or entries
    resolveSlowAccess({
      agent_id: 'local',
      enabled: true,
      entries: [
        {
          timestamp: '2026-12-15T12:00:00Z',
          protocol: 'https',
          rule_id: 12,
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
    expect(wrapper.get('[data-testid="access-logs-table"]').text()).not.toContain('stale.example.com')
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

    // Switch to Audit tab (total=80, page 1 of 2), then request page 2 while total shrinks to 10 (1 page)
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
            action: 'http_rule.clamped_ok',
            target_kind: 'http_rule',
            target_id: 'local:1',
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

    await wrapper.get('[data-testid="audit-next-btn"]').trigger('click')
    await flushPromises()

    expect(fetchAuditEventsPageMock).toHaveBeenLastCalledWith(expect.objectContaining({ page: 1 }))
    expect(wrapper.get('[data-testid="audit-logs-table"]').text()).toContain('http_rule.clamped_ok')
  })

  it('uses a compact 6-column access table preserving all key fields and upstream in cards', async () => {
    const wrapper = trackMount()
    await flushPromises()

    const accessTable = wrapper.get('[data-testid="access-logs-table"]')
    expect(accessTable.findAll('thead th')).toHaveLength(6)
    expect(accessTable.findAll('colgroup col')).toHaveLength(6)

    const firstRowText = wrapper.findAll('[data-testid="access-log-row"]')[0].text()
    expect(firstRowText).toContain('203.0.113.10')
    expect(firstRowText).toContain('HTTPS')
    expect(firstRowText).toContain('#12')
    expect(firstRowText).toContain('media.example.com')
    expect(firstRowText).toContain('GET')
    expect(firstRowText).toContain('media.example.com/play?token=[REDACTED]')
    expect(firstRowText).toContain('http://127.0.0.1:8096')
    expect(firstRowText).toContain('200')
    expect(firstRowText).toContain('14 ms')
    expect(firstRowText).toContain('128 B')
    expect(firstRowText).toContain('4.0 KB')

    const firstCardText = wrapper.findAll('[data-testid="access-log-card"]')[0].text()
    expect(firstCardText).toContain('http://127.0.0.1:8096')
    expect(firstCardText).toContain('203.0.113.10')
  })

  it('clears custom since/until when switching back to All time range and resets auditPage to 1 when total drops to 0', async () => {
    const wrapper = trackMount()
    await flushPromises()

    // Enter custom time range, set timestamps, then switch back to All -> Reset Filters must disappear
    await wrapper.get('[data-testid="access-time-pill-custom"]').trigger('click')
    await nextTick()
    await wrapper.get('[data-testid="access-filter-since"]').setValue('2026-12-15T10:00')
    await wrapper.get('[data-testid="access-filter-until"]').setValue('2026-12-15T12:00')
    expect(wrapper.find('[data-testid="access-reset-filters-btn"]').exists()).toBe(true)

    fetchAgentAccessLogsMock.mockResolvedValueOnce({
      agent_id: 'local',
      enabled: true,
      entries: [],
      total: 0,
      truncated: false
    })
    await wrapper.get('[data-testid="access-time-pill-all"]').trigger('click')
    await flushPromises()

    expect(wrapper.find('[data-testid="access-reset-filters-btn"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="access-logs-table"]').text()).toContain('暂无匹配的代理访问日志')

    // Switch to Audit tab (total=80, page 1 of 2), go to page 2 while total drops to 0 -> page resets to 1 / 1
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

    await wrapper.get('[data-testid="audit-next-btn"]').trigger('click')
    await flushPromises()

    const metricsText = wrapper.get('[data-testid="logs-metrics-strip"]').text()
    expect(metricsText).toContain('1 / 1')
    expect(metricsText).not.toContain('2 / 1')
  })
})
