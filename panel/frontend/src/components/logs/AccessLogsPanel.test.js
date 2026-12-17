import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import {
  AccessLogsPanel,
  formatServiceLabel,
  getEntryServiceId,
  isLegacyRuleAuditTarget,
  resolveAuditServiceId
} from './index.js'
import { setLocale } from '../../i18n'
import { resetModalStack } from '../../composables/useModalStack'
import { collectLeakedChinese } from '../../test/zeroLeak'

const mockRouter = {
  push: vi.fn(() => Promise.resolve()),
  resolve: vi.fn((path) => ({ href: path }))
}

const fetchAgentAccessLogsMock = vi.fn()

vi.mock('vue-router', () => ({
  useRouter: () => mockRouter
}))

vi.mock('../../api', () => ({
  fetchAgents: vi.fn(async () => []),
  fetchAllServices: vi.fn(async () => [])
}))

vi.mock('../../api/logs', () => ({
  fetchAgentAccessLogs: (...args) => fetchAgentAccessLogsMock(...args)
}))

const mountedWrappers = []

function trackMount(props = {}) {
  const wrapper = mount(AccessLogsPanel, {
    attachTo: document.body,
    props
  })
  mountedWrappers.push(wrapper)
  return wrapper
}

describe('logHelpers', () => {
  it('resolves service_id from new and legacy audit targets', () => {
    expect(resolveAuditServiceId({ target_kind: 'service', target_id: '12' })).toBe('12')
    expect(resolveAuditServiceId({ target_kind: 'http_rule', target_id: 'local:12' })).toBe('12')
    expect(resolveAuditServiceId({ target_kind: 'l4_rule', target_id: 'edge-1:42' })).toBe('42')
    expect(resolveAuditServiceId({ target_kind: 'l4_rule', target_id: '7' })).toBe('7')
    expect(resolveAuditServiceId({ target_kind: 'http_rule', target_id: 'ignored', service_id: 19 })).toBe('19')
    expect(resolveAuditServiceId({ target_kind: 'alert_channel', target_id: 'ch_1' })).toBe('')
    expect(resolveAuditServiceId({ target_kind: 'service', target_id: 'abc' })).toBe('')
  })

  it('identifies legacy rule audit targets and extracts entry service_id with rule_id fallback', () => {
    expect(isLegacyRuleAuditTarget({ target_kind: 'http_rule', target_id: 'local:12' })).toBe(true)
    expect(isLegacyRuleAuditTarget({ target_kind: 'l4_rule', target_id: '5' })).toBe(true)
    expect(isLegacyRuleAuditTarget({ target_kind: 'service', target_id: '12' })).toBe(false)
    expect(getEntryServiceId({ service_id: 12, rule_id: 99 })).toBe('12')
    expect(getEntryServiceId({ rule_id: 8 })).toBe('8')
    expect(getEntryServiceId({ service_id: 0 })).toBe('')
    expect(formatServiceLabel({ id: 3, name: 'Jellyfin' })).toBe('Jellyfin')
    expect(formatServiceLabel({ id: 3, kind: 'web', entry: { frontend_url: 'https://jf.example.com/' } })).toBe('jf.example.com')
    expect(formatServiceLabel({ id: 4, kind: 'port', entry: { protocol: 'tcp', listen_port: 25565 } })).toBe('TCP :25565')
  })
})

describe('AccessLogsPanel (reusable Service Detail Logs tab mode)', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    setLocale('zh-CN', { persist: false })
    fetchAgentAccessLogsMock.mockResolvedValue({
      agent_id: 'local',
      enabled: true,
      entries: [
        {
          timestamp: '2026-12-16T09:00:00Z',
          protocol: 'https',
          service_id: 12,
          client_ip: '203.0.113.55',
          method: 'GET',
          host: 'emby.example.com',
          path: '/System/Info',
          upstream: 'http://127.0.0.1:8096',
          status: 200,
          outcome: 'ok',
          duration_ms: 19,
          bytes_in: 120,
          bytes_out: 2048
        }
      ],
      total: 1,
      truncated: false
    })
  })

  afterEach(() => {
    while (mountedWrappers.length) {
      mountedWrappers.pop().unmount()
    }
    resetModalStack()
    document.body.innerHTML = ''
  })

  it('scopes queries to locked serviceId, hides service/protocol/single-agent filters, preserves serviceId on reset, and opens built-in drawer', async () => {
    const service = {
      id: 12,
      kind: 'web',
      name: 'Emby Media',
      entry_agent_id: 'local',
      nodes: [{ agent_id: 'local', name: 'Local Node', online: true }]
    }

    const wrapper = trackMount({
      serviceId: 12,
      service,
      agentId: 'local',
      embedded: true
    })
    await flushPromises()

    expect(wrapper.classes()).toContain('logs-panel--embedded')
    expect(wrapper.find('[data-testid="access-filter-service"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="access-filter-protocol"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="access-filter-agent"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="access-reset-filters-btn"]').exists()).toBe(false)

    expect(fetchAgentAccessLogsMock).toHaveBeenCalledWith(
      'local',
      expect.objectContaining({ service_id: '12', protocol: '', limit: 200 })
    )

    // Apply a status filter, then reset -> locked service_id must remain '12'
    await wrapper.get('[data-testid="access-status-pill-4xx"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="access-reset-filters-btn"]').exists()).toBe(true)

    await wrapper.get('[data-testid="access-reset-filters-btn"]').trigger('click')
    await flushPromises()
    expect(fetchAgentAccessLogsMock).toHaveBeenLastCalledWith(
      'local',
      expect.objectContaining({ service_id: '12', status_class: '' })
    )

    // Clicking a row opens built-in LogDetailDrawer
    await wrapper.get('[data-testid="access-log-row"]').trigger('click')
    await nextTick()
    const drawer = document.querySelector('[data-testid="log-detail-drawer"]')
    expect(drawer).not.toBeNull()
    expect(drawer.textContent).toContain('Emby Media (#12)')
  })

  it('shows node selector when embedded service spans multiple nodes and renders zero Chinese leaks in en-US', async () => {
    setLocale('en-US', { persist: false })
    const multiNodeService = {
      id: 18,
      kind: 'web',
      name: 'Edge Jellyfin',
      entry_agent_id: 'edge-1',
      service_agent_id: 'local',
      nodes: [
        { agent_id: 'edge-1', name: 'Edge HK', online: true },
        { agent_id: 'local', name: 'Local Node', online: true }
      ]
    }

    const wrapper = trackMount({
      serviceId: 18,
      service: multiNodeService,
      embedded: true
    })
    await flushPromises()

    expect(wrapper.find('[data-testid="access-filter-agent"]').exists()).toBe(true)
    expect(fetchAgentAccessLogsMock).toHaveBeenCalledWith(
      'edge-1',
      expect.objectContaining({ service_id: '18' })
    )
    expect(collectLeakedChinese(wrapper.element)).toEqual([])
  })
})
