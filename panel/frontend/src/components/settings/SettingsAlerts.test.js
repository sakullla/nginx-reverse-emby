// @vitest-environment jsdom

import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createMemoryHistory, createRouter } from 'vue-router'
import { nextTick } from 'vue'
import {
  createAlertChannel,
  createAlertRule,
  deleteAlertRule,
  fetchAlertChannels,
  fetchAlertDeliveries,
  fetchAlertRules,
  retryAlertDelivery,
  testAlertRule,
  updateAlertRule,
  updateAlertChannel
} from '../../api/alerts'
import * as clipboard from '../../utils/clipboard'
import SettingsAlerts from './SettingsAlerts.vue'
import NotificationsPage from '../../pages/NotificationsPage.vue'
import { prepareLocale, setLocale } from '../../i18n'
import { collectLeakedChinese } from '../../test/zeroLeak'

vi.mock('../../api/alerts', async importOriginal => ({
  ...await importOriginal(),
  fetchAlertMute: vi.fn().mockResolvedValue(null),
  fetchAlertChannels: vi.fn(),
  createAlertChannel: vi.fn(),
  fetchAlertRules: vi.fn(),
  createAlertRule: vi.fn(),
  updateAlertRule: vi.fn(),
  updateAlertChannel: vi.fn(),
  deleteAlertRule: vi.fn(),
  testAlertRule: vi.fn(),
  fetchAlertDeliveries: vi.fn(),
  retryAlertDelivery: vi.fn()
}))

vi.mock('../../api/telegram', () => ({
  fetchTelegramBots: vi.fn().mockResolvedValue({ bots: [] })
}))

vi.mock('../../api', () => ({
  fetchAgentOptions: vi.fn().mockResolvedValue({ items: [], total: 0 }),
  fetchServicesPage: vi.fn().mockResolvedValue({ items: [], total: 0 })
}))

let wrapper

beforeEach(() => {
  setLocale('zh-CN', { persist: false })
  fetchAlertRules.mockReset().mockResolvedValue([])
  fetchAlertChannels.mockReset().mockResolvedValue([])
  createAlertChannel.mockReset()
  fetchAlertDeliveries.mockReset().mockResolvedValue([])
  createAlertRule.mockReset()
  updateAlertRule.mockReset()
  updateAlertChannel.mockReset()
  deleteAlertRule.mockReset()
  testAlertRule.mockReset()
  retryAlertDelivery.mockReset()
})

afterEach(() => {
  wrapper?.unmount()
  wrapper = null
  document.body.innerHTML = ''
  vi.restoreAllMocks()
  setLocale('zh-CN', { persist: false })
})

it('opens the firing node, related service and certificate at the actual firing times without inferring recovery from deliveries', async () => {
  const target = {
    target_id: 'edge-1', agent_name: 'Hong Kong', fired_at: '2026-12-31T14:32:00+08:00',
    last_evaluated_at: '2026-12-31T14:32:40+08:00',
    affected_services: [{ id: 12, name: 'Media', entry_agent_id: 'local' }]
  }
  const rule = {
    enabled: true, severity: 'critical', firing_count: 1, id: 'ruleA', name: 'CPU',
    trigger_type: 'node.cpu_high', firing_targets: [target], channel_ids: [],
    last_triggered_at: '2026-12-31T14:49:00+08:00'
  }
  fetchAlertRules.mockResolvedValue([
    rule,
    { ...rule, id: 'ruleB', trigger_type: 'cert.expiring', firing_targets: [{ ...target, target_id: '27', agent_name: '', certificate_domain: 'cert.example' }] },
    { ...rule, id: 'disabled', enabled: false }
  ])
  fetchAlertDeliveries.mockResolvedValue([{
    id: 1, rule_id: rule.id, event_type: 'node.cpu_recovered', status: 'sent',
    target_id: 'edge-7', created_at: '2026-12-31T14:49:00+08:00', summary: 'token=not-a-query'
  }])
  wrapper = mount(SettingsAlerts, { props: { embedded: false } })
  await flushPromises()
  const rows = wrapper.findAll('[data-testid="alert-incident"]')
  expect(rows).toHaveLength(2)
  expect(rows[0].text()).toContain('Hong Kong')
  expect(rows[0].text()).toContain('Media')
  const link = (idx, id) => {
    const url = new URL(rows[idx].get('[data-testid="' + id + '"]').attributes('href'), 'https://panel.test')
    return [url.pathname, Object.fromEntries(url.searchParams)]
  }
  const range = { since: '2026-12-31T06:17:00.000Z', until: '2026-12-31T06:47:00.000Z' }
  expect(link(0, 'incident-node-logs')).toEqual(['/logs', { tab: 'runtime', agent_id: 'edge-1', ...range }])
  expect(link(0, 'incident-service')).toEqual(['/services/12', {
    tab: 'diagnostics', agent_id: 'edge-1', alert_at: '2026-12-31T06:32:00.000Z', ...range
  }])
  expect(link(1, 'incident-certificate')).toEqual(['/certs', {
    search: '#id=27', service_id: '12', alert_at: '2026-12-31T06:32:00.000Z', ...range
  }])
  await rows[0].get('[data-testid="incident-history"]').trigger('click')
  await flushPromises()
  expect(fetchAlertDeliveries).toHaveBeenLastCalledWith(expect.objectContaining({ rule_id: 'ruleA' }))
})

it('keeps legacy firing counts separate from historical targets and marks stale results until refresh succeeds', async () => {
  fetchAlertRules.mockResolvedValueOnce([{
    id: 'rule', name: 'Offline', trigger_type: 'node.offline', enabled: true,
    firing_count: 2, last_triggered_at: '2026-01-03T00:00:00Z', channel_ids: []
  }]).mockRejectedValueOnce(new Error('timeout')).mockResolvedValueOnce([])
  fetchAlertDeliveries.mockResolvedValue([{
    id: 1, rule_id: 'rule', event_type: 'node.offline', target_id: 'unrelated',
    created_at: '2026-01-01T00:00:00Z', status: 'failed'
  }])
  wrapper = mount(SettingsAlerts, { props: { embedded: false } })
  await flushPromises()
  const incidents = () => wrapper.get('[data-testid="alert-incidents"]')
  expect(incidents().text()).toContain('2 个目标')
  expect(incidents().text()).toContain('触发时间未获取')
  expect(incidents().find('a').exists()).toBe(false)
  await wrapper.get('[data-testid="alert-refresh-all"]').trigger('click')
  await flushPromises()
  expect(incidents().text()).toContain('timeout')
  expect(incidents().text()).toContain('读取的结果')
  await incidents().get('[role="alert"] button').trigger('click')
  await flushPromises()
  expect(wrapper.find('[data-testid="alert-incidents"]').exists()).toBe(false)
})

it('drops the previous firing targets and delivery records when access is revoked', async () => {
  fetchAlertRules.mockResolvedValueOnce([{
    id: 'rule', name: 'Offline', trigger_type: 'node.offline', enabled: true,
    firing_count: 1, firing_targets: [{ target_id: 'private-edge', fired_at: '2026-01-03T00:00:00Z' }], channel_ids: []
  }]).mockRejectedValueOnce({ response: { status: 403 } })
  fetchAlertDeliveries.mockResolvedValueOnce([{
    id: 1, event_type: 'service.backend_unhealthy', occurred_at: '2026-01-03T00:59:00Z', created_at: '2026-01-03T01:00:00Z',
    affected_services: [{ id: 5, name: 'private-service' }], status: 'sent'
  }]).mockRejectedValue({ status: 403 })
  wrapper = mount(SettingsAlerts, { props: { embedded: false } })
  await flushPromises()
  expect(wrapper.text()).toContain('private-edge')
  expect(wrapper.text()).toContain('private-service')
  await wrapper.get('[data-testid="alert-refresh-all"]').trigger('click')
  await flushPromises()
  expect(wrapper.text()).toContain('没有权限')
  expect(wrapper.text()).not.toMatch(/private-edge|private-service|读取的结果/)
  await wrapper.get('[data-testid="alerts-view-switcher"] [data-value="deliveries"]').trigger('click')
  await flushPromises()
  expect(wrapper.text()).toContain('没有权限')
  expect(wrapper.find('[data-testid="alert-delivery-row"]').exists()).toBe(false)
})

it('preserves the explicit cross-day interval through the alert page, delivery row and inspector', async () => {
  const range = { since: '2026-04-01T00:00:00+02:00', until: '2026-04-01T01:00:00+02:00' }
  const expected = { since: '2026-03-31T22:00:00.000Z', until: '2026-03-31T23:00:00.000Z' }
  const router = createRouter({
    history: createMemoryHistory(),
    routes: ['/notifications', '/logs', '/services/:id'].map(path => ({ path, component: NotificationsPage }))
  })
  await router.push({ path: '/notifications', query: { ...range, q: 'private', token: 'secret', agent_id: 'edge?key=secret' } })
  fetchAlertDeliveries.mockResolvedValue([{
    id: 5, event_type: 'service.backend_unhealthy', agent_id: 'edge', status: 'suppressed', title: 'HTTP 503',
    occurred_at: '2026-03-31T22:45:00Z', created_at: '2026-03-31T22:46:00Z',
    affected_services: [{ id: 5, name: 'Media', entry_agent_id: 'next-entry' }]
  }])
  wrapper = mount(NotificationsPage, { global: { plugins: [router], stubs: { teleport: true } } })
  await flushPromises()
  const query = id => Object.fromEntries(new URL(wrapper.get('[data-testid="' + id + '"]').attributes('href'), 'https://panel.test').searchParams)
  const access = { tab: 'access', agent_id: 'edge', service_id: '5', ...expected }
  expect(query('incident-service-logs')).toEqual(access)
  await wrapper.get('[data-testid="alerts-view-switcher"] [data-value="deliveries"]').trigger('click')
  await flushPromises()
  expect(router.currentRoute.value.query).toEqual({ view: 'deliveries', ...expected })
  expect(query('delivery-row-logs')).toEqual(access)
  await wrapper.get('[data-testid="alert-delivery-row"]').trigger('click')
  expect(query('delivery-detail-service-logs')).toEqual(access)
  expect(query('delivery-detail-service-link')).toEqual({
    tab: 'diagnostics', agent_id: 'edge', alert_at: '2026-03-31T22:45:00.000Z', ...expected
  })
})

it('orders original service events by occurrence and keeps a retry of a retry in the original window', async () => {
  const copy = vi.spyOn(clipboard, 'copyText').mockResolvedValue({ ok: true })
  const failure = {
    id: 1, event_type: 'service.backend_unhealthy', agent_id: 'original', status: 'failed', channel_id: 'ops',
    occurred_at: '2026-12-31T14:32:00+08:00', created_at: '2026-12-31T14:34:00+08:00',
    target_id: '12', affected_services: [{ id: 12, name: 'Media', entry_agent_id: 'entry' }]
  }
  const recovery = {
    ...failure, id: 2, event_type: 'service.backend_recovered', status: 'sent',
    occurred_at: '2026-12-31T14:50:00+08:00', created_at: '2026-12-31T14:51:00+08:00'
  }
  const delayed = { ...failure, id: 3, created_at: '2026-12-31T15:30:00+08:00' }
  const retry = { ...failure, id: 4, retry_of_delivery_id: 1, created_at: '2026-12-31T16:00:00+08:00' }
  const retried = { ...retry, id: 5, status: 'sent', retry_of_delivery_id: 4, created_at: '2026-12-31T16:30:00+08:00' }
  const history = [retry, delayed, recovery, failure]
  retryAlertDelivery.mockImplementationOnce(async () => {
    history.unshift(retried)
    return retried
  })
  fetchAlertDeliveries.mockImplementation(async () => [...history])
  wrapper = mount(SettingsAlerts, { props: { embedded: false }, global: { stubs: { teleport: true } } })
  await flushPromises()
  const recent = () => wrapper.get('[data-testid="alert-recent-service"]')
  const query = (element, testId) => Object.fromEntries(new URL(
    element.get('[data-testid="' + testId + '"]').attributes('href'), 'https://panel.test'
  ).searchParams)
  expect(query(recent(), 'incident-service-logs')).toMatchObject({
    since: '2026-12-31T06:35:00.000Z', until: '2026-12-31T07:05:00.000Z'
  })
  expect(recent().get('time').attributes('datetime')).toBe('2026-12-31T06:50:00.000Z')
  await wrapper.get('[data-testid="alerts-view-switcher"] [data-value="deliveries"]').trigger('click')
  await flushPromises()
  const row = wrapper.get('[data-testid="alert-delivery-row"]')
  const bounds = { agent_id: 'original', since: '2026-12-31T06:17:00.000Z', until: '2026-12-31T06:47:00.000Z' }
  expect(query(row, 'delivery-row-logs')).toMatchObject(bounds)
  expect(row.text()).toContain('重发')
  await row.trigger('click')
  const detail = () => wrapper.get('[data-testid="delivery-detail-drawer"]')
  expect(query(detail(), 'delivery-detail-service-link')).toMatchObject({
    ...bounds, alert_at: '2026-12-31T06:32:00.000Z'
  })
  await detail().get('[data-testid="delivery-detail-retry-btn"]').trigger('click')
  await flushPromises()
  expect(retryAlertDelivery).toHaveBeenCalledWith(4)
  expect(query(detail(), 'delivery-detail-service-logs')).toMatchObject(bounds)
  expect(detail().text()).toContain('#4')
  expect(detail().get('[data-testid="delivery-event-node"]').text()).toBe('original')
  await detail().get('[data-testid="delivery-copy-detail-btn"]').trigger('click')
  expect(JSON.parse(copy.mock.calls.at(-1)[0])).toMatchObject({
    id: 5, agent_id: 'original', occurred_at: retried.occurred_at, created_at: retried.created_at, retry_of_delivery_id: 4
  })
  await detail().get('.drawer__close').trigger('click')
  await wrapper.get('[data-testid="alerts-view-switcher"] [data-value="rules"]').trigger('click')
  await flushPromises()
  expect(recent().get('time').attributes('datetime')).toBe('2026-12-31T06:50:00.000Z')
})

it('keeps the original interval but requires an explicit node on unscoped service history', async () => {
  fetchAlertDeliveries.mockResolvedValue([{
    id: 1, event_type: 'service.backend_recovered', status: 'sent', target_id: '12',
    occurred_at: '2026-12-31T14:32:00+08:00', created_at: '2026-12-31T14:34:00+08:00',
    affected_services: [{ id: 12, name: 'Media', entry_agent_id: 'new-entry' }]
  }])
  wrapper = mount(SettingsAlerts, { props: { embedded: false }, global: { stubs: { teleport: true } } })
  await flushPromises()
  const checkLink = id => {
    const link = wrapper.get('[data-testid="' + id + '"]')
    const query = new URL(link.attributes('href'), 'https://panel.test').searchParams
    expect(query.has('agent_id')).toBe(false)
    expect(query.get('alert_scope')).toBe('service')
    expect(query.get('since')).toBe('2026-12-31T06:17:00.000Z')
    if (id.endsWith('-logs')) expect(link.text()).toContain('选节点查日志')
  }
  checkLink('incident-service-logs')
  await wrapper.get('[data-testid="alerts-view-switcher"] [data-value="deliveries"]').trigger('click')
  await flushPromises()
  checkLink('delivery-row-logs')
  checkLink('delivery-service-chip')
  await wrapper.get('[data-testid="alert-delivery-row"]').trigger('click')
  expect(wrapper.get('[data-testid="delivery-event-node"]').text()).toContain('原节点未记录或不可见')
  checkLink('delivery-detail-service-link')
  checkLink('delivery-detail-service-logs')
})

it('never turns legacy delivery times or retries into new service incidents', async () => {
  const old = {
    id: 9, event_type: 'service.backend_unhealthy', status: 'failed', channel_id: 'ops',
    created_at: '2026-12-31T14:32:00+08:00', target_id: '12',
    affected_services: [{ id: 12, name: 'Media', entry_agent_id: 'entry' }]
  }
  fetchAlertDeliveries.mockResolvedValue([
    old,
    { ...old, id: 10, retry_of_delivery_id: 7, occurred_at: '2026-12-20T14:32:00+08:00' }
  ])
  wrapper = mount(SettingsAlerts, { props: { embedded: false }, global: { stubs: { teleport: true } } })
  await flushPromises()
  expect(wrapper.find('[data-testid="alert-recent-service"]').exists()).toBe(false)
  await wrapper.get('[data-testid="alerts-view-switcher"] [data-value="deliveries"]').trigger('click')
  await flushPromises()
  const row = wrapper.get('[data-testid="alert-delivery-row"]')
  expect(row.text()).toContain('事件时间未记录')
  expect(row.find('[data-testid="delivery-row-logs"]').exists()).toBe(false)
  expect(row.get('[data-testid="delivery-service-chip"]').attributes('href')).toBe('/services/12')
  await row.trigger('click')
  const drawer = wrapper.get('[data-testid="delivery-detail-drawer"]')
  expect(drawer.text()).toContain('事件时间未记录')
  expect(drawer.find('[data-testid="delivery-detail-service-logs"]').exists()).toBe(false)
  expect(drawer.get('[data-testid="delivery-detail-service-link"]').attributes('href')).toBe('/services/12')
  await prepareLocale('en-US')
  setLocale('en-US', { persist: false })
  await nextTick()
  const translated = wrapper.get('[data-testid="delivery-detail-drawer"]')
  expect(translated.text()).toContain('Event time unavailable')
  expect(collectLeakedChinese(translated.element)).toEqual([])
})

it('uses names in node history, expanded details, error and copied report without changing retry IDs', async () => {
  const copy = vi.spyOn(clipboard, 'copyText').mockResolvedValue({ ok: true })
  const failure = {
    id: 63, channel_id: 'primary', channel_name: 'Ops', channel_type: 'webhook',
    status: 'failed', event_type: 'node.offline', target_id: 'edge-01', agent_name: 'West Relay',
    title: 'Node offline: edge-01', summary: 'Node West Relay (edge-01) missed a heartbeat.',
    error_message: 'HTTP 502 sending alert for edge-01',
    affected_services: [{ id: 2, name: 'Media', kind: 'web', entry_agent_id: 'edge-01' }]
  }
  fetchAlertChannels.mockResolvedValue([])
  fetchAlertDeliveries.mockResolvedValue([failure])
  retryAlertDelivery.mockResolvedValueOnce({ ...failure, status: 'sent', error_message: '', id: 64 })
  wrapper = mount(SettingsAlerts, { props: { initialView: 'deliveries' }, global: { stubs: { teleport: true } } })
  await flushPromises()
  const row = wrapper.get('[data-testid="alert-delivery-row"]')
  expect(row.text()).toContain('West Relay')
  expect(row.get('button').attributes('title')).not.toContain('edge-01')
  await row.trigger('click')
  const detail = wrapper.get('[data-testid="delivery-detail-drawer"]')
  expect(detail.text()).toContain('West Relay missed a heartbeat.')
  expect(detail.get('details').text()).toContain('West Relay')
  expect(detail.text()).not.toContain('edge-01')
  await detail.get('[data-testid="delivery-copy-error-btn"]').trigger('click')
  expect(copy).toHaveBeenCalledWith('HTTP 502 sending alert for West Relay')
  await detail.get('[data-testid="delivery-copy-detail-btn"]').trigger('click')
  const report = copy.mock.calls.at(-1)[0]
  expect(report).not.toContain('edge-01')
  expect(JSON.parse(report)).toMatchObject({ agent_name: 'West Relay', affected_services: [{ id: 2, name: 'Media' }] })
  await detail.get('[data-testid="delivery-detail-retry-btn"]').trigger('click')
  expect(retryAlertDelivery).toHaveBeenCalledWith(63)
})

it('redacts endpoint secrets, limits log navigation to the selected incident and blocks retry on a disabled channel', async () => {
  const copy = vi.spyOn(clipboard, 'copyText').mockResolvedValue({ ok: true })
  const delivery = {
    id: 3, status: 'failed', event_type: 'node.offline', agent_name: 'East', target_id: 'east&other',
    channel_id: 'muted', channel_name: 'Disabled', created_at: '2026-04-01T00:00:00Z',
    first_seen_at: '2026-03-31T23:59:30Z',
    error_message: 'POST https://admin:example@hooks.example.org/send/private-path?key=queryvalue HTTP 429 token=privatetoken',
    summary: 'Failed with Bearer privatebearer'
  }
  fetchAlertChannels.mockResolvedValue([{ id: 'muted', name: 'Disabled', type: 'webhook', enabled: false }])
  fetchAlertDeliveries.mockResolvedValue([delivery, { id: 4, status: 'sent', title: 'Test sent' }])
  wrapper = mount(SettingsAlerts, { props: { initialView: 'deliveries' }, global: { stubs: { teleport: true } } })
  await flushPromises()
  const row = wrapper.get('[data-testid="alert-delivery-row"]')
  expect(row.get('[data-testid="delivery-reason"]').text()).toContain('HTTP 429')
  expect(row.html()).not.toMatch(/admin:|private-path|queryvalue|privatetoken/)
  expect(row.find('[data-testid="delivery-retry-btn"]').exists()).toBe(false)
  await row.get('[data-testid="delivery-review-btn"]').trigger('click')
  const detail = wrapper.get('[data-testid="delivery-detail-drawer"]')
  expect(detail.text()).toContain('限流')
  expect(detail.find('[data-testid="delivery-detail-retry-btn"]').exists()).toBe(false)
  const link = detail.get('[data-testid="delivery-node-logs"]').attributes('href')
  expect(Object.fromEntries(new URL(link, 'https://panel.example.org').searchParams)).toEqual({
    tab: 'runtime', agent_id: 'east&other', since: '2026-03-31T23:44:30.000Z', until: '2026-04-01T00:14:30.000Z'
  })
  await detail.get('[data-testid="delivery-copy-detail-btn"]').trigger('click')
  expect(copy.mock.calls.at(-1)[0]).not.toMatch(/admin:|private|queryvalue/)
  await detail.get('[data-testid="delivery-detail-next"]').trigger('click')
  const nextDetail = wrapper.get('[data-testid="delivery-detail-drawer"]')
  expect(nextDetail.find('[data-testid="delivery-node-logs"]').exists()).toBe(false)
  expect(nextDetail.text()).not.toContain('HTTP 429')
  await nextDetail.get('[data-testid="delivery-copy-detail-btn"]').trigger('click')
  expect(JSON.parse(copy.mock.calls.at(-1)[0]).id).toBe(4)
  expect(retryAlertDelivery).not.toHaveBeenCalled()
})

it('keeps quota amounts and non-node targets intact when rendering historical deliveries', async () => {
  const events = [
    { event_type: 'traffic.quota_warning', target_id: '80', agent_name: 'West', summary: '节点 80 已使用 80%' },
    { event_type: 'node.offline', target_id: 'old-unknown', title: 'Offline: old-unknown', summary: 'Node old-unknown offline' },
    { event_type: 'cert.expiring', target_id: 'media.example.org' }
  ]
  fetchAlertChannels.mockResolvedValue([])
  fetchAlertDeliveries.mockResolvedValue(events.map((item, index) => ({ id: index + 1, status: 'sent', ...item })))
  wrapper = mount(SettingsAlerts, { props: { initialView: 'deliveries' }, global: { stubs: { teleport: true } } })
  await flushPromises()
  const rows = wrapper.findAll('[data-testid="alert-delivery-row"]')
  const detail = () => wrapper.get('[data-testid="delivery-detail-drawer"]')
  await rows[0].trigger('click')
  expect(detail().text()).toContain('节点 West 已使用 80%')
  await rows[1].trigger('click')
  expect(wrapper.text()).not.toContain('old-unknown')
  await rows[2].trigger('click')
  expect(detail().get('details').text()).toContain('media.example.org')
})

it('links a single service once in matching titles and leaves unrelated titles intact', async () => {
  fetchAlertChannels.mockResolvedValue([])
  const event = {
    event_type: 'mcp.service_changed', title: 'MCP 服务变更: Media', status: 'sent',
    affected_services: [{ id: 42, name: 'Media' }]
  }
  fetchAlertDeliveries.mockResolvedValue([
    { ...event, id: 1 },
    { ...event, id: 2, title: 'MCP 服务变更: New Media' }
  ])
  wrapper = mount(SettingsAlerts, { props: { initialView: 'deliveries' }, global: { stubs: { teleport: true } } })
  await flushPromises()
  const [matched, other] = wrapper.findAll('[data-testid="alert-delivery-row"]')
  expect(matched.text().match(/Media/g)).toHaveLength(1)
  expect(matched.get('a').attributes('href')).toContain('/services/42')
  expect(other.get('button').text()).toBe('MCP 服务变更: New Media')
  await matched.get('button').trigger('click')
  expect(wrapper.get('[data-testid="delivery-detail-drawer"]').text()).toContain(event.title)
})

it('refreshes the deliveries from the More menu with visible progress and result', async () => {
  vi.useFakeTimers()
  try {
    const refresh = async () => {
      await wrapper.get('.delivery-history [data-testid="list-more-trigger"]').trigger('click')
      await wrapper.get('[data-testid="list-more-item-refresh"]').trigger('click')
    }
    const status = () => wrapper.get('[data-testid="delivery-refresh-status"]')
    fetchAlertChannels.mockResolvedValue([])
    fetchAlertDeliveries.mockResolvedValue([{ id: 1, status: 'sent', title: 'Node online', channel_name: 'Ops' }])
    wrapper = mount(SettingsAlerts, { props: { initialView: 'deliveries' }, global: { stubs: { teleport: true } } })
    await flushPromises()
    expect(status().text()).toBe('')
    expect(wrapper.find('[data-testid="delivery-refresh-btn"]').exists()).toBe(false)

    let finish
    fetchAlertDeliveries.mockReturnValueOnce(new Promise((resolve) => { finish = resolve }))
    await refresh()
    expect(status().text()).toBe('正在刷新…')
    expect(status().classes()).toContain('delivery-progress--busy')
    expect(wrapper.findAll('[data-testid="alert-delivery-row"]')).toHaveLength(1)

    finish([{ id: 2, status: 'sent', title: 'Node offline', channel_name: 'Ops' }])
    await flushPromises()
    expect(status().text()).toBe('已刷新')
    expect(status().classes()).not.toContain('delivery-progress--busy')
    expect(wrapper.get('[data-testid="alert-delivery-row"]').text()).toContain('Node offline')
    await vi.advanceTimersByTimeAsync(4000)
    expect(status().text()).toBe('')

    // A failure shows the error, never the finished message.
    fetchAlertDeliveries.mockRejectedValueOnce(new Error('offline'))
    await refresh()
    await flushPromises()
    expect(status().text()).toBe('')
    expect(wrapper.get('.delivery-history').text()).toContain('offline')
  } finally {
    vi.useRealTimers()
  }
})

it('retries a channel failure outside the filtered history and refreshes its status without clearing filters', async () => {
  const failure = { id: 'failure-5', status: 'failed', title: 'Node offline', error_message: 'HTTP 502' }
  fetchAlertChannels.mockResolvedValue([
    { id: 'primary', name: 'Ops', type: 'webhook', enabled: true, last_delivery: failure }
  ])
  fetchAlertDeliveries.mockResolvedValue([])
  retryAlertDelivery.mockRejectedValueOnce(new Error('Retry unavailable')).mockResolvedValueOnce({
    id: 'retry-6', title: 'Retried notification', status: 'sent', channel_id: 'primary'
  })
  wrapper = mount(SettingsAlerts, {
    props: { initialView: 'channels', initialServiceId: '42' },
    global: { stubs: { teleport: true } }
  })
  await flushPromises()
  const health = wrapper.get('[data-testid="alert-channel-health"]')
  await health.trigger('click')
  const detail = wrapper.get('[data-testid="delivery-detail-drawer"]')
  expect(detail.text()).toContain('HTTP 502')
  expect(detail.get('[data-testid="delivery-edit-channel-btn"]').text()).toContain('Ops')
  const retry = detail.get('[data-testid="delivery-detail-retry-btn"]')
  await retry.trigger('click')
  await flushPromises()
  expect(retryAlertDelivery).toHaveBeenCalledWith('failure-5')
  expect(detail.text()).toContain('Retry unavailable')

  await retry.trigger('click')
  await flushPromises()
  expect(retryAlertDelivery).toHaveBeenCalledTimes(2)
  const updated = wrapper.get('[data-testid="delivery-detail-drawer"]')
  expect(updated.text()).toContain('Retried notification')
  expect(updated.text()).not.toContain('Retry unavailable')
  expect(updated.find('[data-testid="delivery-detail-retry-btn"]').exists()).toBe(false)
  expect(fetchAlertDeliveries).toHaveBeenLastCalledWith(expect.objectContaining({ service_id: '42' }))
})

it('renders standalone 3-tab Alert Center with KPI summary, rule CRUD, test, and rule-delivery provenance', async () => {
  const channel = { id: 'ch-1', name: 'Ops Feishu', type: 'webhook', enabled: true }
  const rule = {
    id: 'alr_cpu',
    name: '节点 CPU 持续高负载',
    enabled: true,
    trigger_type: 'node.cpu_high',
    condition: { threshold_percent: 85, duration_seconds: 300, hysteresis_percent: 5 },
    scope: { mode: 'all' },
    severity: 'warning',
    channel_ids: ['ch-1'],
    cooldown_seconds: 600,
    notify_recovery: true,
    quiet_hours: { enabled: true, start: '23:00', end: '07:00' },
    firing_count: 1,
    last_triggered_at: '2026-12-23T09:12:00Z'
  }
  const delivery = {
    id: 301,
    channel_id: 'ch-1',
    channel_name: 'Ops Feishu',
    channel_type: 'webhook',
    rule_id: 'alr_cpu',
    rule_name: '节点 CPU 持续高负载',
    event_type: 'node.cpu_high',
    severity: 'warning',
    status: 'failed',
    attempts: 2,
    title: '节点 CPU 持续超阈值',
    summary: 'CPU 91%',
    error_message: 'HTTP 502',
    created_at: new Date().toISOString()
  }

  fetchAlertChannels.mockResolvedValue([channel])
  fetchAlertRules.mockResolvedValue([rule])
  fetchAlertDeliveries.mockResolvedValue([delivery])
  updateAlertRule.mockResolvedValue({ ...rule, enabled: false })
  testAlertRule.mockResolvedValue({
    rule_id: 'alr_cpu',
    rule_name: rule.name,
    deliveries: [{ id: 302, status: 'sent', channel_id: 'ch-1', rule_id: 'alr_cpu', rule_name: rule.name }]
  })

  wrapper = mount(SettingsAlerts, {
    props: { embedded: false },
    global: { stubs: { teleport: true } }
  })
  await flushPromises()

  // Standalone defaults to rules tab with 3 tabs and KPI summary strip
  expect(wrapper.findAll('[data-testid="alerts-view-switcher"] button')).toHaveLength(3)
  expect(wrapper.find('[data-testid="alert-summary-strip"]').exists()).toBe(true)
  expect(wrapper.get('[data-testid="alert-summary-firing"]').text()).toContain('1')
  expect(wrapper.find('[data-testid="alert-rules-section"]').exists()).toBe(true)
  expect(wrapper.get('[data-testid="alert-create-btn"]').attributes('data-action')).toBe('create-rule')

  // Rule card renders condition, quiet hours badge, and channel chip
  const card = wrapper.get('[data-testid="alert-rule-card"]')
  expect(card.text()).toContain('节点 CPU 持续高负载')
  expect(card.text()).toContain('85%')
  expect(card.text()).toContain('Ops Feishu')
  expect(card.find('[data-testid="rule-quiet-badge"]').exists()).toBe(true)

  // Test rule sends dry-run and shows feedback
  await card.get('[data-testid="rule-test-btn"]').trigger('click')
  await flushPromises()
  expect(testAlertRule).toHaveBeenCalledWith('alr_cpu')
  expect(wrapper.get('[data-testid="alert-feedback"]').text()).toContain('节点 CPU 持续高负载')

  // Toggle rule enabled state inline
  await card.get('[data-testid="rule-toggle-switch"] button[role="switch"]').trigger('click')
  await flushPromises()
  expect(updateAlertRule).toHaveBeenCalledWith('alr_cpu', expect.objectContaining({ enabled: false }))

  // Drill into failed deliveries via KPI card -> rule tag visible & detail drawer links directly to rule editor
  await wrapper.get('[data-testid="alert-summary-failed"]').trigger('click')
  await flushPromises()
  expect(wrapper.find('[data-testid="alert-deliveries-section"]').exists()).toBe(true)
  expect(wrapper.get('[data-testid="delivery-rule-tag"]').text()).toContain('节点 CPU 持续高负载')

  await wrapper.get('[data-testid="alert-delivery-row"]').trigger('click')
  const detail = wrapper.get('[data-testid="delivery-detail-drawer"]')
  expect(detail.get('[data-testid="delivery-detail-rule"]').text()).toContain('节点 CPU 持续高负载')
  await detail.get('[data-testid="delivery-edit-rule-btn"]').trigger('click')
  await nextTick()
  expect(wrapper.find('[data-testid="alert-rule-drawer"]').exists()).toBe(true)
})

it('handles NotificationsPage deep links for ?view=rules&create=1, ?view=rules&rule_id=, and ?view=deliveries&rule_id=', async () => {
  const channel = { id: 'ch-1', name: 'Ops Feishu', type: 'webhook', enabled: true }
  const rule = {
    id: 'alr_1',
    name: '节点离线超 2 分钟',
    enabled: true,
    trigger_type: 'node.offline',
    condition: { duration_seconds: 120 },
    scope: { mode: 'all' },
    severity: 'critical',
    channel_ids: ['ch-1'],
    cooldown_seconds: 300,
    notify_recovery: true,
    quiet_hours: { enabled: false }
  }
  fetchAlertChannels.mockResolvedValue([channel])
  fetchAlertRules.mockResolvedValue([rule])
  fetchAlertDeliveries.mockResolvedValue([])

  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/notifications', name: 'notifications', component: NotificationsPage },
      { path: '/services/:id', name: 'service-detail', component: { template: '<div />' } }
    ]
  })
  await router.push('/notifications?view=rules&create=1')
  await router.isReady()

  wrapper = mount(NotificationsPage, {
    global: { plugins: [router], stubs: { teleport: true } }
  })
  await flushPromises()
  await nextTick()

  // create=1 auto-opens rule drawer and cleans up query param
  expect(wrapper.find('[data-testid="alert-rule-drawer"]').exists()).toBe(true)
  expect(router.currentRoute.value.query.create).toBeUndefined()

  wrapper.unmount()

  // rule_id on view=rules opens edit drawer for matching rule
  await router.push('/notifications?view=rules&rule_id=alr_1')
  wrapper = mount(NotificationsPage, {
    global: { plugins: [router], stubs: { teleport: true } }
  })
  await flushPromises()
  await nextTick()
  expect(wrapper.find('[data-testid="alert-rule-drawer"]').exists()).toBe(true)
  expect(wrapper.get('[data-testid="rule-name-input"] input').element.value).toBe('节点离线超 2 分钟')

  wrapper.unmount()

  // rule_id on view=deliveries filters deliveries by rule_id
  await router.push('/notifications?view=deliveries&rule_id=alr_1')
  wrapper = mount(NotificationsPage, {
    global: { plugins: [router], stubs: { teleport: true } }
  })
  await flushPromises()
  expect(fetchAlertDeliveries).toHaveBeenLastCalledWith(expect.objectContaining({ rule_id: 'alr_1' }))
})

it('creates a rule from empty onboarding template and deletes a rule with confirmation', async () => {
  fetchAlertChannels.mockResolvedValue([{ id: 'ch-1', name: 'Ops', type: 'webhook', enabled: true }])
  fetchAlertRules.mockResolvedValueOnce([]).mockResolvedValueOnce([
    {
      id: 'alr_new',
      name: '证书提前 14 天预警',
      enabled: true,
      trigger_type: 'cert.expiring',
      condition: { days_before_expiry: 14 },
      scope: { mode: 'all' },
      severity: 'warning',
      channel_ids: ['ch-1'],
      cooldown_seconds: 86400,
      notify_recovery: false,
      quiet_hours: { enabled: false }
    }
  ]).mockResolvedValueOnce([])
  createAlertRule.mockResolvedValue({ id: 'alr_new', name: '证书提前 14 天预警' })
  deleteAlertRule.mockResolvedValue(undefined)

  wrapper = mount(SettingsAlerts, {
    props: { embedded: false },
    global: { stubs: { teleport: true } }
  })
  await flushPromises()

  expect(wrapper.find('[data-testid="alert-rules-empty"]').exists()).toBe(true)
  expect(wrapper.findAll('[data-testid="rule-empty-template"]')).toHaveLength(5)
  await wrapper.get('[data-testid="rule-empty-template"][data-template-id="certExpiring"]').trigger('click')
  await nextTick()

  expect(wrapper.find('[data-testid="alert-rule-drawer"]').exists()).toBe(true)
  await wrapper.get('form#alert-rule-form').trigger('submit')
  await flushPromises()
  expect(createAlertRule).toHaveBeenCalledWith(expect.objectContaining({
    trigger_type: 'cert.expiring',
    condition: { days_before_expiry: 14 },
    channel_ids: ['ch-1']
  }))
  expect(wrapper.find('[data-testid="alert-rule-card"]').exists()).toBe(true)
})

it('navigates cleanly from rule card "View Deliveries" without losing view=deliveries or popping edit drawer, and cleans up rule_id on tab switch / drawer close', async () => {
  const channel = { id: 'ch-1', name: 'Ops Feishu', type: 'webhook', enabled: true }
  const rule = {
    id: 'alr_1',
    name: '节点离线超 2 分钟',
    enabled: true,
    trigger_type: 'node.offline',
    condition: { duration_seconds: 120 },
    scope: { mode: 'all' },
    severity: 'critical',
    channel_ids: ['ch-1'],
    cooldown_seconds: 300,
    notify_recovery: true,
    firing_count: 1,
    quiet_hours: { enabled: false }
  }
  const delivery = {
    id: 501,
    channel_id: 'ch-1',
    channel_name: 'Ops Feishu',
    channel_type: 'webhook',
    rule_id: 'alr_1',
    rule_name: '节点离线超 2 分钟',
    event_type: 'node.offline',
    severity: 'critical',
    status: 'failed',
    title: '节点离线',
    created_at: new Date().toISOString()
  }
  fetchAlertChannels.mockResolvedValue([channel])
  fetchAlertRules.mockResolvedValue([rule])
  fetchAlertDeliveries.mockResolvedValue([delivery])

  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/notifications', name: 'notifications', component: NotificationsPage },
      { path: '/services/:id', name: 'service-detail', component: { template: '<div />' } }
    ]
  })
  await router.push('/notifications?view=rules')
  await router.isReady()

  wrapper = mount(NotificationsPage, {
    global: { plugins: [router], stubs: { teleport: true } }
  })
  await flushPromises()

  // Severity is a setting and stays neutral; only the firing state is red.
  const severityPill = wrapper.get('[data-testid="rule-severity-pill"]')
  expect(severityPill.classes()).toContain('base-badge--neutral')
  expect(severityPill.find('svg').exists()).toBe(false)
  const statePill = wrapper.get('[data-testid="rule-state-pill"]')
  expect(statePill.classes()).toContain('status-pill--danger')

  // Open action menu on rule card and click "查看关联记录"
  await wrapper.get('[data-testid="rule-actions-menu"] button').trigger('click')
  await nextTick()
  await wrapper.get('[data-menu-item="deliveries"]').trigger('click')
  await flushPromises()
  await nextTick()

  // URL must preserve view=deliveries AND rule_id=alr_1, and must NOT open edit drawer
  expect(router.currentRoute.value.query).toEqual({ view: 'deliveries', rule_id: 'alr_1' })
  expect(wrapper.find('[data-testid="alert-deliveries-section"]').exists()).toBe(true)
  expect(wrapper.find('[data-testid="alert-rule-drawer"]').exists()).toBe(false)
  expect(fetchAlertDeliveries).toHaveBeenLastCalledWith(expect.objectContaining({ rule_id: 'alr_1' }))

  // Switching back to rules tab must clear stale rule_id from URL
  await wrapper.get('[data-testid="alerts-view-switcher"] button[data-value="rules"]').trigger('click')
  await flushPromises()
  expect(router.currentRoute.value.query).toEqual({ view: 'rules' })
  expect(wrapper.find('[data-testid="alert-rules-section"]').exists()).toBe(true)

  // Deep linking to ?view=rules&rule_id=alr_1 opens edit drawer, and closing drawer clears rule_id from URL
  await router.push('/notifications?view=rules&rule_id=alr_1')
  await flushPromises()
  await nextTick()
  expect(wrapper.find('[data-testid="alert-rule-drawer"]').exists()).toBe(true)
  const cancelBtn = wrapper.findAll('.rule-drawer-footer button').find((b) => b.text().includes('取消'))
  await cancelBtn.trigger('click')
  await flushPromises()
  expect(wrapper.find('[data-testid="alert-rule-drawer"]').exists()).toBe(false)
  expect(router.currentRoute.value.query.rule_id).toBeUndefined()
})

it('keeps failed24h KPI count stable when filtering deliveries and resets returnToRuleAfterChannel on channel drawer cancel', async () => {
  const recentFailure = {
    id: 601,
    channel_id: 'ch-1',
    channel_name: 'Ops',
    channel_type: 'webhook',
    status: 'failed',
    event_type: 'node.offline',
    title: 'Node offline',
    created_at: new Date().toISOString()
  }
  const recentSent = {
    id: 602,
    channel_id: 'ch-1',
    channel_name: 'Ops',
    channel_type: 'webhook',
    status: 'sent',
    event_type: 'node.recovered',
    title: 'Node recovered',
    created_at: new Date().toISOString()
  }

  fetchAlertRules.mockResolvedValue([])
  fetchAlertChannels.mockResolvedValue([])
  fetchAlertDeliveries
    .mockResolvedValueOnce([recentFailure, recentSent])
    .mockResolvedValueOnce([recentSent])
  createAlertChannel.mockResolvedValue({
    id: 'ch-new',
    name: 'New Hook',
    type: 'webhook',
    enabled: true,
    events: [],
    config: { url: 'https://hooks.example.com/alerts', method: 'POST', preset: 'generic' }
  })

  wrapper = mount(SettingsAlerts, {
    props: { embedded: false },
    global: { stubs: { teleport: true } }
  })
  await flushPromises()

  // Initial unfiltered load sets failed24h KPI = 1
  expect(wrapper.get('[data-testid="alert-summary-failed"]').text()).toContain('1')

  // Switch to deliveries and filter to "sent" -> KPI must remain 1 (not jump to 0)
  await wrapper.get('[data-testid="alerts-view-switcher"] button[data-value="deliveries"]').trigger('click')
  await flushPromises()
  await wrapper.get('[data-testid="delivery-status-filter"] button[data-value="sent"]').trigger('click')
  await flushPromises()
  expect(wrapper.get('[data-testid="alert-summary-failed"]').text()).toContain('1')

  // Start creating a rule -> click "Add Channel Now" inside rule drawer -> cancel channel drawer
  await wrapper.get('[data-testid="alerts-view-switcher"] button[data-value="rules"]').trigger('click')
  await flushPromises()
  await wrapper.get('[data-testid="alert-create-btn"]').trigger('click')
  await nextTick()
  await wrapper.get('[data-testid="rule-drawer-add-channel-btn"]').trigger('click')
  await nextTick()
  expect(wrapper.find('[data-testid="alert-channel-drawer"]').exists()).toBe(true)

  // Close channel drawer without saving (cancels return-to-rule flow)
  await wrapper.get('[data-testid="alert-channel-drawer"] .drawer__close').trigger('click')
  await flushPromises()
  expect(wrapper.find('[data-testid="alert-channel-drawer"]').exists()).toBe(false)

  // Now go to channels tab and create a channel normally -> must NOT pop open rule drawer afterward
  await wrapper.get('[data-testid="alerts-view-switcher"] button[data-value="channels"]').trigger('click')
  await flushPromises()
  await wrapper.get('[data-testid="alert-create-btn"]').trigger('click')
  await nextTick()
  await wrapper.get('[data-testid="channel-name-input"] input').setValue('New Hook')
  await wrapper.get('[data-testid="webhook-url-input"] input').setValue('https://hooks.example.com/alerts')
  await wrapper.get('[data-testid="alert-submit-btn"]').trigger('click')
  await flushPromises()
  expect(createAlertChannel).toHaveBeenCalledTimes(1)
  expect(wrapper.find('[data-testid="alert-rule-drawer"]').exists()).toBe(false)
})

it('switches cleanly to rules view when creating a rule from ?view=deliveries&rule_id= and clears both service_id and rule_id on reset filters', async () => {
  const channel = { id: 'ch-1', name: 'Ops Feishu', type: 'webhook', enabled: true }
  const existingRule = {
    id: 'alr_1',
    name: '节点离线超 2 分钟',
    enabled: true,
    trigger_type: 'node.offline',
    condition: { duration_seconds: 120 },
    scope: { mode: 'all' },
    severity: 'critical',
    channel_ids: ['ch-1'],
    cooldown_seconds: 300,
    notify_recovery: true,
    quiet_hours: { enabled: false }
  }
  const createdRule = {
    ...existingRule,
    id: 'alr_2',
    name: '新建告警规则'
  }
  fetchAlertChannels.mockResolvedValue([channel])
  fetchAlertRules.mockResolvedValueOnce([existingRule]).mockResolvedValue([existingRule, createdRule])
  fetchAlertDeliveries.mockResolvedValue([])
  createAlertRule.mockResolvedValue(createdRule)

  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/notifications', name: 'notifications', component: NotificationsPage },
      { path: '/services/:id', name: 'service-detail', component: { template: '<div />' } }
    ]
  })

  // Case 1: Resetting delivery filters when BOTH service_id and rule_id are in URL must clear both
  await router.push('/notifications?view=deliveries&service_id=42&rule_id=alr_1')
  await router.isReady()

  wrapper = mount(NotificationsPage, {
    global: { plugins: [router], stubs: { teleport: true } }
  })
  await flushPromises()
  await nextTick()

  expect(router.currentRoute.value.query).toEqual({ view: 'deliveries', service_id: '42', rule_id: 'alr_1' })
  await wrapper.get('[data-testid="delivery-reset-filters-btn"]').trigger('click')
  await flushPromises()
  await nextTick()

  expect(router.currentRoute.value.query).toEqual({ view: 'deliveries' })

  // Case 2: Creating a new rule while on /notifications?view=deliveries&rule_id=alr_1 must switch to view=rules cleanly
  await router.push('/notifications?view=deliveries&rule_id=alr_1')
  await flushPromises()
  await nextTick()

  expect(router.currentRoute.value.query).toEqual({ view: 'deliveries', rule_id: 'alr_1' })
  await wrapper.get('[data-testid="alert-create-btn"]').trigger('click')
  await nextTick()
  expect(wrapper.find('[data-testid="alert-rule-drawer"]').exists()).toBe(true)

  await wrapper.get('[data-testid="rule-drawer-template"][data-template-id="nodeOffline"]').trigger('click')
  await nextTick()
  await wrapper.get('form#alert-rule-form').trigger('submit')
  await flushPromises()
  await nextTick()

  expect(createAlertRule).toHaveBeenCalledTimes(1)
  expect(wrapper.find('[data-testid="alert-rule-drawer"]').exists()).toBe(false)
  expect(router.currentRoute.value.query).toEqual({ view: 'rules' })
  expect(wrapper.find('[data-testid="alert-rules-section"]').exists()).toBe(true)
})

it('renders independent KPI cards, severity accents, and color-coded channel badges across rules, deliveries, and channels (including en-US)', async () => {
  setLocale('en-US', { persist: false })
  const channels = [
    {
      id: 'ch-feishu',
      name: 'Ops Feishu',
      type: 'webhook',
      enabled: true,
      config: { url: 'https://open.feishu.cn/open-apis/bot/v2/hook/abc', preset: 'feishu' },
      last_delivery: { id: 901, status: 'sent', created_at: '2026-12-23T09:12:00Z' }
    },
    {
      id: 'ch-tg',
      name: 'SRE Telegram',
      type: 'telegram',
      enabled: true,
      config: { chat_id: '-100123' },
      last_delivery: { id: 902, status: 'failed', created_at: '2026-12-23T09:15:00Z' }
    }
  ]
  const rules = [
    {
      id: 'alr_crit',
      name: 'Node Offline Critical',
      enabled: true,
      trigger_type: 'node.offline',
      condition: { duration_seconds: 120 },
      scope: { mode: 'all' },
      severity: 'critical',
      channel_ids: ['ch-feishu', 'ch-tg'],
      cooldown_seconds: 300,
      firing_count: 1
    }
  ]
  const deliveries = [
    {
      id: 902,
      channel_id: 'ch-tg',
      channel_name: 'SRE Telegram',
      channel_type: 'telegram',
      rule_id: 'alr_crit',
      rule_name: 'Node Offline Critical',
      event_type: 'node.offline',
      status: 'failed',
      title: 'Node Offline',
      created_at: new Date().toISOString()
    }
  ]

  fetchAlertChannels.mockResolvedValue(channels)
  fetchAlertRules.mockResolvedValue(rules)
  fetchAlertDeliveries.mockResolvedValue(deliveries)

  wrapper = mount(SettingsAlerts, {
    props: { embedded: false },
    global: { stubs: { teleport: true } }
  })
  await flushPromises()

  // 4 independent KPI cards with semantic classes
  expect(wrapper.findAll('[data-testid="alert-summary-strip"] .summary-card')).toHaveLength(4)
  expect(wrapper.get('[data-testid="alert-summary-firing"]').classes()).toContain('summary-card--danger')

  // Rule row exposes the severity; channel types stay neutral
  const ruleCard = wrapper.get('[data-testid="alert-rule-card"]')
  expect(ruleCard.attributes('data-severity')).toBe('critical')
  const ruleChips = ruleCard.findAll('.rule-channel-chip')
  expect(ruleChips).toHaveLength(2)

  // Delivery row exposes the status tone and shape
  await wrapper.get('[data-testid="alerts-view-switcher"] button[data-value="deliveries"]').trigger('click')
  await flushPromises()
  const deliveryRow = wrapper.get('[data-testid="alert-delivery-row"]')
  expect(deliveryRow.attributes('data-tone')).toBe('danger')
  expect(deliveryRow.get('.delivery-state .status-mark').attributes('data-shape')).toBe('square')

  // Channel cards expose type badges
  await wrapper.get('[data-testid="alerts-view-switcher"] button[data-value="channels"]').trigger('click')
  await flushPromises()
  const channelCards = wrapper.findAll('[data-testid="alert-channel-card"]')
  expect(channelCards).toHaveLength(2)
  expect(channelCards[1].get('.channel-type-badge').text()).toBe('Telegram')
  expect(wrapper.find('[data-channel-tone]').exists()).toBe(false)

  // Verify zero Chinese leaks in en-US across KPI strip and tabs
  expect(collectLeakedChinese(wrapper.element)).toEqual([])

  // Precision instrumentation invariant: AlertSummaryStrip has zero pastel radial washes, 2px top bars or glow shadows
  const summaryStripSource = readFileSync(resolve(process.cwd(), 'src/components/alerts/AlertSummaryStrip.vue'), 'utf8')
  expect(summaryStripSource).not.toContain('radial-gradient')
  expect(summaryStripSource).not.toContain('summary-card::before')
  expect(summaryStripSource).not.toContain('--color-success-glow')
  expect(summaryStripSource).not.toContain('--color-danger-glow')
})

it('uses a one-row failed delivery query when the first page cannot establish the 24-hour total', async () => {
  fetchAlertDeliveries.mockImplementation(async params => {
    if (params.status === 'failed') return { deliveries: [{ id: 4, status: 'failed' }], total: 67, has_more: true }
    return { deliveries: [{ id: 3, status: 'sent' }], page: 1, total: 99, has_more: true }
  })
  wrapper = mount(SettingsAlerts, { props: { embedded: false } })
  await flushPromises()
  const count = () => wrapper.get('[data-testid="alert-summary-failed"] strong').text()
  expect(count()).toBe('67')
  expect(fetchAlertDeliveries).toHaveBeenCalledWith({ status: 'failed', from: expect.any(String), limit: 1 })
  await wrapper.get('[data-testid="alert-summary-failed"]').trigger('click')
  await flushPromises()
  expect(fetchAlertDeliveries).toHaveBeenLastCalledWith(expect.objectContaining({ status: 'failed', limit: 50 }))
  expect(count()).toBe('67')
  await wrapper.get('[data-testid="delivery-status-filter"] [data-value="sent"]').trigger('click')
  await flushPromises()
  expect(count()).toBe('67')
  expect(fetchAlertDeliveries).toHaveBeenCalledTimes(4)
})

it('never overwrites another service’s failure count with a late response and recovers on retry', async () => {
  let finish
  let failed = true
  fetchAlertDeliveries.mockImplementation(async params => {
    if (params.limit === 1) {
      if (params.service_id === '12') return new Promise(resolve => { finish = resolve })
      if (failed) throw new Error('timeout')
      return { deliveries: [], total: 19 }
    }
    return { deliveries: [{ id: 3, status: 'sent' }], page: 1, total: 92, has_more: true }
  })
  wrapper = mount(SettingsAlerts, { props: { embedded: false, initialServiceId: '12' } })
  await flushPromises()
  await wrapper.setProps({ initialServiceId: '20' })
  await flushPromises()
  const metric = () => wrapper.get('[data-testid="alert-summary-failed"]')
  expect(metric().get('strong').text()).toBe('—')
  expect(metric().text()).toContain('重试')
  failed = false
  await metric().trigger('click')
  await flushPromises()
  expect(metric().get('strong').text()).toBe('19')
  finish({ deliveries: [], total: 456 })
  await flushPromises()
  expect(metric().get('strong').text()).toBe('19')
  expect(metric().text()).toContain('#20')
})

it('drills into channel assignments and guards the last enabled route before disabling it', async () => {
  const primary = { id: 'one', name: 'Primary', enabled: true, type: 'webhook', config: { url: 'https://host.test/events' } }
  const fallback = { id: 'two', name: 'Secondary', enabled: false, type: 'webhook', config: { url: 'https://other.test/' } }
  fetchAlertChannels.mockResolvedValue([primary, fallback])
  fetchAlertRules.mockResolvedValue([
    { name: 'Customer outage', id: 'r1', enabled: true, channel_ids: ['one', 'two'], trigger_type: 'node.offline' },
    { name: 'Already paused', id: 'r2', enabled: false, channel_ids: ['one'], trigger_type: 'node.offline' },
    { name: 'Other alert', id: 'r3', enabled: false, channel_ids: ['two'], trigger_type: 'node.offline' }
  ])
  updateAlertChannel.mockResolvedValue({ enabled: false })
  wrapper = mount(SettingsAlerts, { props: { embedded: false }, global: { stubs: { teleport: true } } })
  await flushPromises()
  const channels = () => wrapper.get('[data-testid="alert-summary-channels"]')
  await channels().trigger('click')
  expect(wrapper.findAll('[data-testid="alert-channel-card"]')).toHaveLength(1)
  await wrapper.get('[data-testid="alert-channel-rules"]').trigger('click')
  expect(wrapper.findAll('[data-testid="alert-rule-card"]')).toHaveLength(2)
  expect(wrapper.get('[data-testid="filter-chip-channel"]').text()).toContain('Primary')
  await wrapper.get('[data-testid="filter-chip-channel"] button').trigger('click')
  expect(wrapper.findAll('[data-testid="alert-rule-card"]')).toHaveLength(3)
  await channels().trigger('click')
  const toggle = () => wrapper.get('[data-testid="alert-toggle-switch"] [role="switch"]')
  await toggle().trigger('click')
  const impact = wrapper.get('[data-testid="alert-channel-impact"]')
  expect(impact.text()).toContain('Customer outage')
  expect(impact.text()).not.toContain('Already paused')
  await wrapper.get('[data-test="confirm-dialog-cancel"]').trigger('click')
  expect(updateAlertChannel).not.toHaveBeenCalled()
  expect(toggle().attributes('aria-checked')).toBe('true')
  await toggle().trigger('click')
  await wrapper.get('[data-test="confirm-dialog-confirm"]').trigger('click')
  await flushPromises()
  expect(updateAlertChannel).toHaveBeenCalledWith('one', expect.objectContaining({ enabled: false }))
  await wrapper.get('[data-testid="alerts-view-switcher"] [data-value="rules"]').trigger('click')
  await wrapper.get('[data-testid="rules-unserved"] button').trigger('click')
  expect(wrapper.findAll('[data-testid="alert-rule-card"]')).toHaveLength(1)
  expect(wrapper.get('[data-testid="alert-rule-card"]').text()).toContain('Customer outage')
})

it('returns to the same unsaved rule after cancellation or creation, even when the channel list is stale', async () => {
  const channel = { id: 'created-1', name: 'New Hook', type: 'webhook', enabled: true }
  fetchAlertChannels.mockResolvedValue([])
  fetchAlertDeliveries.mockResolvedValue([])
  createAlertChannel.mockResolvedValue(channel)
  wrapper = mount(SettingsAlerts, { props: { embedded: false }, global: { stubs: { teleport: true } } })
  await flushPromises()
  const get = id => wrapper.get('[data-testid="' + id + '"]')
  await get('alert-create-btn').trigger('click')
  await get('rule-drawer-template').trigger('click')
  await get('rule-name-input').get('input').setValue('My draft name')
  await get('rule-drawer-add-channel-btn').trigger('click')
  await get('alert-channel-drawer').get('.drawer__close').trigger('click')
  await flushPromises()
  expect(get('rule-name-input').get('input').element.value).toBe('My draft name')
  await get('rule-drawer-add-channel-btn').trigger('click')
  await get('channel-name-input').get('input').setValue(channel.name)
  await get('webhook-url-input').get('input').setValue('https://hooks.example.org/test')
  await get('alert-submit-btn').trigger('click')
  await flushPromises()
  expect(createAlertChannel).toHaveBeenCalledOnce()
  expect(get('rule-channel-option').get('input').element.checked).toBe(true)
  expect(get('rule-name-input').get('input').element.value).toBe('My draft name')
  await wrapper.get('#alert-rule-form').trigger('submit')
  await flushPromises()
  expect(createAlertRule).toHaveBeenCalledWith(expect.objectContaining({ name: 'My draft name', channel_ids: [channel.id] }))
})

it('restores only structured history filters when returning through the browser history', async () => {
  fetchAlertChannels.mockResolvedValue([])
  fetchAlertDeliveries.mockResolvedValue([])
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [{ path: '/notifications', component: NotificationsPage }]
  })
  const filters = { view: 'deliveries', channel_id: 'hook-7', event_type: 'node.offline', status: 'failed', range: '24h' }
  await router.push({ path: '/notifications', query: filters })
  wrapper = mount(NotificationsPage, { global: { plugins: [router], stubs: { teleport: true } } })
  await flushPromises()
  expect(fetchAlertDeliveries).toHaveBeenCalledWith(expect.objectContaining({
    channel_id: 'hook-7', event_type: 'node.offline', status: 'failed', from: expect.any(String)
  }))
  await wrapper.get('[data-testid="delivery-search-input"] input').setValue('private content')
  await wrapper.get('[data-testid="delivery-status-filter"] button[data-value="sent"]').trigger('click')
  await flushPromises()
  expect(router.currentRoute.value.query).toEqual({ ...filters, status: 'sent' })
  await wrapper.get('[data-testid="alerts-view-switcher"] button[data-value="channels"]').trigger('click')
  await flushPromises()
  expect(router.currentRoute.value.query).toEqual({ view: 'channels' })
  router.back()
  await flushPromises()
  expect(wrapper.get('[data-testid="filter-chip-channel"]').text()).toContain('hook-7')
  expect(router.currentRoute.value.query).toEqual({ ...filters, status: 'sent' })
  await wrapper.get('[data-testid="delivery-reset-filters-btn"]').trigger('click')
  await flushPromises()
  expect(router.currentRoute.value.query).toEqual({ view: 'deliveries' })
})
