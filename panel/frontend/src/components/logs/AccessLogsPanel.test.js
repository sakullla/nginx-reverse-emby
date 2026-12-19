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

const fetchAgentsMock = vi.fn(async () => [])
const fetchAllServicesMock = vi.fn(async () => [])
const fetchAgentAccessLogsMock = vi.fn()

vi.mock('vue-router', () => ({
  useRouter: () => mockRouter
}))

// Standalone panels resolve their opening node through /agents/options
// (stand-in over fetchAgentsMock); no full node or service list is loaded.
const fetchAgentOptionsMock = vi.fn(async (params = {}) => {
  let rows = await fetchAgentsMock()
  if (Array.isArray(params.ids)) rows = rows.filter((agent) => params.ids.includes(agent.id))
  if (params.status === 'online') rows = rows.filter((agent) => agent.status !== 'offline')
  return { items: rows.slice(0, params.pageSize || 50).map((agent) => ({ id: agent.id, name: agent.name, status: agent.status, online: agent.status !== 'offline' })), total: rows.length }
})

vi.mock('../../api', () => ({
  fetchAgentOptions: (...args) => fetchAgentOptionsMock(...args),
  fetchAgents: () => { throw new Error('must not load every node') },
  fetchAllServices: (...args) => fetchAllServicesMock(...args)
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
    fetchAgentsMock.mockResolvedValue([])
    fetchAllServicesMock.mockResolvedValue([])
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

    // Protocol and service filters stay hidden inside the filter panel too.
    await wrapper.get('[data-testid="filter-toolbar-trigger"]').trigger('click')
    expect(wrapper.find('[data-testid="access-filter-service"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="access-filter-protocol"]').exists()).toBe(false)

    // Apply a status filter, then reset -> locked service_id must remain '12'
    await wrapper.get('[data-testid="access-status-pill-4xx"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="access-reset-filters-btn"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="filter-chip-status"]').text()).toContain('4xx')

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

  it('re-targets the service node automatically when props.service resolves asynchronously in embedded mode', async () => {
    fetchAgentsMock.mockResolvedValue([
      { id: 'local', name: 'Local Node', is_local: true, status: 'online' },
      { id: 'edge-1', name: 'Edge HK', is_local: false, status: 'online' }
    ])

    const wrapper = trackMount({
      serviceId: 18,
      service: null,
      embedded: true
    })
    await flushPromises()

    expect(fetchAgentAccessLogsMock).toHaveBeenCalledWith(
      'local',
      expect.objectContaining({ service_id: '18' })
    )

    await wrapper.setProps({
      service: {
        id: 18,
        kind: 'web',
        name: 'Edge Jellyfin',
        entry_agent_id: 'edge-1',
        nodes: [{ agent_id: 'edge-1', name: 'Edge HK', online: true }]
      }
    })
    await flushPromises()

    expect(fetchAgentAccessLogsMock).toHaveBeenLastCalledWith(
      'edge-1',
      expect.objectContaining({ service_id: '18' })
    )
    expect(wrapper.find('[data-testid="access-filter-agent"]').exists()).toBe(false)
  })

  it('resets stale manual node selection when switching embedded AccessLogsPanel to another service on a different node', async () => {
    const serviceA = {
      id: 18,
      kind: 'web',
      name: 'Edge Jellyfin',
      entry_agent_id: 'edge-1',
      nodes: [
        { agent_id: 'edge-1', name: 'Edge HK', online: true },
        { agent_id: 'local', name: 'Local Node', online: true }
      ]
    }
    const serviceB = {
      id: 25,
      kind: 'web',
      name: 'Tokyo Media',
      entry_agent_id: 'edge-2',
      nodes: [{ agent_id: 'edge-2', name: 'Edge Tokyo', online: true }]
    }
    const serviceC = {
      id: 26,
      kind: 'web',
      name: 'Hybrid Media',
      entry_agent_id: 'edge-2',
      nodes: [
        { agent_id: 'edge-2', name: 'Edge Tokyo', online: true },
        { agent_id: 'local', name: 'Local Node', online: true }
      ]
    }

    const wrapper = trackMount({
      serviceId: 18,
      service: serviceA,
      embedded: true
    })
    await flushPromises()

    expect(fetchAgentAccessLogsMock).toHaveBeenLastCalledWith(
      'edge-1',
      expect.objectContaining({ service_id: '18' })
    )

    // User manually picks 'local' node on multi-node service A
    const selectRoot = wrapper.get('[data-testid="access-filter-agent"]')
    await selectRoot.get('.base-select__trigger').trigger('click')
    await nextTick()
    const listId = selectRoot.get('.base-select__trigger').attributes('aria-controls')
    const listEl = document.getElementById(listId)
    listEl.querySelector('.base-select__option[data-value="local"]').dispatchEvent(new MouseEvent('click', { bubbles: true }))
    await nextTick()
    await flushPromises()

    expect(fetchAgentAccessLogsMock).toHaveBeenLastCalledWith(
      'local',
      expect.objectContaining({ service_id: '18' })
    )

    // Switch to service B (only on edge-2): must query edge-2 once, never stale 'local'
    const callsBeforeB = fetchAgentAccessLogsMock.mock.calls.length
    await wrapper.setProps({ serviceId: 25, service: serviceB })
    await flushPromises()

    expect(fetchAgentAccessLogsMock.mock.calls.length).toBe(callsBeforeB + 1)
    expect(fetchAgentAccessLogsMock).toHaveBeenLastCalledWith(
      'edge-2',
      expect.objectContaining({ service_id: '25' })
    )

    // Switch to service C (entry edge-2, also includes local): resets to service C's entry_agent_id
    const callsBeforeC = fetchAgentAccessLogsMock.mock.calls.length
    await wrapper.setProps({ serviceId: 26, service: serviceC })
    await flushPromises()

    expect(fetchAgentAccessLogsMock.mock.calls.length).toBe(callsBeforeC + 1)
    expect(fetchAgentAccessLogsMock).toHaveBeenLastCalledWith(
      'edge-2',
      expect.objectContaining({ service_id: '26' })
    )
  })
})
