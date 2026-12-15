import { describe, expect, it, vi, beforeEach } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { reactive } from 'vue'
import LogsPage from './LogsPage.vue'

const mockRoute = reactive({ query: {} })
const mockRouter = { replace: vi.fn(() => Promise.resolve()) }

const fetchAgentsMock = vi.fn()
const fetchAgentAccessLogsMock = vi.fn()
const fetchAuditEventsPageMock = vi.fn()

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
  fetchAuditEventsPage: (...args) => fetchAuditEventsPageMock(...args)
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
      entries: [
        {
          timestamp: '2026-12-15T12:00:00Z',
          protocol: 'https',
          rule_id: 12,
          client_ip: '203.0.113.10',
          method: 'GET',
          host: 'media.example.com',
          path: '/play?token=[REDACTED]',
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
      total: 2
    })
  })

  it('loads and renders redacted access logs for the selected node', async () => {
    const wrapper = mount(LogsPage)
    await flushPromises()

    expect(fetchAgentAccessLogsMock).toHaveBeenCalledWith('local', expect.objectContaining({ limit: 200 }))
    expect(wrapper.find('[data-testid="access-logs-table"]').text()).toContain('media.example.com/play?token=[REDACTED]')
    expect(wrapper.find('[data-testid="access-logs-table"]').text()).toContain('200')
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

  it('switches to global audit log tab, filters, and paginates with cursor', async () => {
    const wrapper = mount(LogsPage)
    await flushPromises()

    await wrapper.find('[data-testid="logs-tab-audit"]').trigger('click')
    await flushPromises()

    expect(fetchAuditEventsPageMock).toHaveBeenCalledWith(expect.objectContaining({ limit: 50, cursor: '' }))
    expect(wrapper.find('[data-testid="audit-logs-table"]').text()).toContain('http_rule.create')
    expect(wrapper.find('[data-testid="audit-logs-table"]').text()).toContain('[REDACTED]')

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
      total: 2
    })

    await wrapper.find('[data-testid="audit-load-more-btn"]').trigger('click')
    await flushPromises()

    expect(fetchAuditEventsPageMock).toHaveBeenLastCalledWith(expect.objectContaining({ cursor: 'cursor_2' }))
    expect(wrapper.find('[data-testid="audit-logs-table"]').text()).toContain('alert_channel.create')
    wrapper.unmount()
  })
})
