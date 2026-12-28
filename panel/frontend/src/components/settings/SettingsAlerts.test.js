// @vitest-environment jsdom

import { afterEach, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { fetchAlertChannels, fetchAlertDeliveries, retryAlertDelivery } from '../../api/alerts'
import * as clipboard from '../../utils/clipboard'
import SettingsAlerts from './SettingsAlerts.vue'

vi.mock('../../api/alerts', async importOriginal => ({
  ...await importOriginal(),
  fetchAlertMute: vi.fn().mockResolvedValue(null),
  fetchAlertChannels: vi.fn(),
  fetchAlertDeliveries: vi.fn(),
  retryAlertDelivery: vi.fn()
}))

vi.mock('../../api/telegram', () => ({
  fetchTelegramBots: vi.fn().mockResolvedValue({ bots: [] })
}))

let wrapper
afterEach(() => {
  wrapper?.unmount()
  vi.restoreAllMocks()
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
