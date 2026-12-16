import { describe, expect, it, vi, beforeEach } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { reactive } from 'vue'
import LogsPage from './LogsPage.vue'

const mockRoute = reactive({ query: {} })
const mockRouter = { replace: vi.fn(() => Promise.resolve()) }

const fetchAgentsMock = vi.fn()
const fetchAgentAccessLogsMock = vi.fn()
const fetchAuditEventsPageMock = vi.fn()
const clearAuditEventsMock = vi.fn()

vi.mock('vue-router', () => ({
  useRoute: () => mockRoute,
  useRouter: () => mockRouter
}))

vi.mock('../api', () => ({
  fetchAgents: (...args) => fetchAgentsMock(...args)
}))

vi.mock('../api/logs', () => ({
  fetchAgentAccessLogs: (...args) => fetchAgentAccessLogsMock(...args)
}))

vi.mock('../api/access', () => ({
  fetchAuditEventsPage: (...args) => fetchAuditEventsPageMock(...args),
  clearAuditEvents: (...args) => clearAuditEventsMock(...args)
}))

describe('LogsPage', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    mockRoute.query = {}
    fetchAgentsMock.mockResolvedValue([
      { id: 'local', name: 'Local Node', is_local: true, status: 'online' },
      { id: 'edge-offline', name: 'Edge Offline', is_local: false, status: 'offline' }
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
          bytes_out: 4096
        }
      ],
      total: 1,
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
          metadata: { method: 'POST', request: { basic_auth: '[REDACTED]' } },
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

  it('loads and renders redacted access logs including upstream for the selected node', async () => {
    const wrapper = mount(LogsPage)
    await flushPromises()

    expect(fetchAgentAccessLogsMock).toHaveBeenCalledWith('local', expect.objectContaining({ limit: 200 }))
    const tableText = wrapper.find('[data-testid="access-logs-table"]').text()
    expect(tableText).toContain('media.example.com/play?token=[REDACTED]')
    expect(tableText).toContain('http://127.0.0.1:8096')
    expect(tableText).toContain('200')
    wrapper.unmount()
  })

  it('renders disabled banner when agent reports access logging disabled', async () => {
    fetchAgentAccessLogsMock.mockResolvedValueOnce({
      agent_id: 'local',
      enabled: false,
      entries: [],
      total: 0,
      truncated: false
    })
    const wrapper = mount(LogsPage)
    await flushPromises()

    expect(wrapper.find('[data-testid="logs-access-disabled"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="logs-access-disabled"]').text()).toContain('访问日志已关闭')
    wrapper.unmount()
  })

  it('shows offline banner when switching to an offline remote agent', async () => {
    const wrapper = mount(LogsPage)
    await flushPromises()

    await wrapper.find('[data-testid="access-filter-agent"]').setValue('edge-offline')
    await flushPromises()

    expect(wrapper.find('[data-testid="logs-agent-offline"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="logs-agent-offline"]').text()).toContain('离线')
    wrapper.unmount()
  })

  it('passes RFC3339 since/until from time-range preset and custom inputs on access logs', async () => {
    const wrapper = mount(LogsPage)
    await flushPromises()

    await wrapper.find('[data-testid="access-filter-time-range"]').setValue('1h')
    await flushPromises()
    const presetCall = fetchAgentAccessLogsMock.mock.calls.at(-1)[1]
    expect(presetCall.since).toMatch(/^\d{4}-\d{2}-\d{2}T.*Z$/)
    expect(presetCall.until).toMatch(/^\d{4}-\d{2}-\d{2}T.*Z$/)

    await wrapper.find('[data-testid="access-filter-time-range"]').setValue('custom')
    await flushPromises()
    await wrapper.find('[data-testid="access-filter-since"]').setValue('2026-12-15T10:00')
    await wrapper.find('[data-testid="access-filter-until"]').setValue('2026-12-15T12:00')
    await wrapper.find('form').trigger('submit')
    await flushPromises()

    const customCall = fetchAgentAccessLogsMock.mock.calls.at(-1)[1]
    expect(customCall.since).toBe(new Date('2026-12-15T10:00').toISOString())
    expect(customCall.until).toBe(new Date('2026-12-15T12:00').toISOString())
    wrapper.unmount()
  })

  it('switches to global audit log tab, filters by time range, paginates by page, and supports clearing audit logs', async () => {
    const wrapper = mount(LogsPage)
    await flushPromises()

    await wrapper.find('[data-testid="logs-tab-audit"]').trigger('click')
    await flushPromises()

    expect(fetchAuditEventsPageMock).toHaveBeenCalledWith(expect.objectContaining({ limit: 50, page: 1 }))
    expect(wrapper.find('[data-testid="audit-logs-table"]').text()).toContain('http_rule.create')
    expect(wrapper.find('[data-testid="audit-logs-table"]').text()).toContain('[REDACTED]')

    await wrapper.find('[data-testid="audit-filter-time-range"]').setValue('24h')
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

    await wrapper.find('[data-testid="audit-next-btn"]').trigger('click')
    await flushPromises()

    expect(fetchAuditEventsPageMock).toHaveBeenLastCalledWith(expect.objectContaining({ limit: 50, page: 2 }))
    expect(wrapper.find('[data-testid="audit-logs-table"]').text()).toContain('alert_channel.create')

    fetchAuditEventsPageMock.mockResolvedValueOnce({
      audit_events: [],
      next_cursor: '',
      has_more: false,
      total: 0,
      page: 1,
      limit: 50,
      total_pages: 0
    })

    await wrapper.find('[data-testid="audit-clear-btn"]').trigger('click')
    expect(wrapper.find('[data-testid="audit-clear-confirm-banner"]').exists()).toBe(true)
    await wrapper.find('[data-testid="audit-clear-confirm-btn"]').trigger('click')
    await flushPromises()

    expect(clearAuditEventsMock).toHaveBeenCalledTimes(1)
    expect(wrapper.find('[data-testid="logs-audit-notice"]').text()).toContain('80')
    wrapper.unmount()
  })
})
