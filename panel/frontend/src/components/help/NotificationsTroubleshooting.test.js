import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, RouterLinkStub } from '@vue/test-utils'
import { nextTick } from 'vue'
import NotificationsPage from '../../pages/NotificationsPage.vue'
import { setLocale } from '../../i18n'
import { collectLeakedChinese } from '../../test/zeroLeak'

const mocks = vi.hoisted(() => ({
  fetchAlertChannels: vi.fn(),
  fetchAlertDeliveries: vi.fn()
}))

vi.mock('../../api/alerts', async (importOriginal) => {
  const orig = await importOriginal()
  return {
    ...orig,
    fetchAlertChannels: mocks.fetchAlertChannels,
    fetchAlertDeliveries: mocks.fetchAlertDeliveries,
    createAlertChannel: vi.fn(async () => ({})),
    updateAlertChannel: vi.fn(async () => ({})),
    deleteAlertChannel: vi.fn(async () => undefined),
    testAlertChannel: vi.fn(async () => ({ status: 'sent' })),
    clearAlertDeliveries: vi.fn(async () => ({ ok: true, deleted: 2 }))
  }
})

let activeWrapper = null

beforeEach(() => {
  setLocale('zh-CN', { persist: false })
  mocks.fetchAlertChannels.mockReset().mockResolvedValue([
    {
      id: 'ch-webhook',
      name: 'Ops Webhook',
      type: 'webhook',
      enabled: true,
      cooldown_seconds: 300,
      has_secret: true,
      events: ['cert.renewal_failed', 'node.offline'],
      config: { url: 'https://hooks.example.com/alerts' }
    }
  ])
  mocks.fetchAlertDeliveries.mockReset().mockResolvedValue([
    {
      id: 'del-1',
      channel_id: 'ch-webhook',
      channel_name: 'Ops Webhook',
      channel_type: 'webhook',
      event_type: 'cert.renewal_failed',
      status: 'failed',
      attempts: 3,
      title: '证书续签失败: media.example.com',
      summary: 'ACME DNS-01 校验超时',
      error_message: 'HTTP 502 Bad Gateway',
      created_at: '2026-12-16T09:15:44Z',
      affected_services: [
        { id: 101, name: 'Emby 家庭影院', kind: 'web', entry_agent_id: 'local' }
      ]
    },
    {
      id: 'del-2',
      channel_id: 'ch-webhook',
      channel_name: 'Ops Webhook',
      channel_type: 'webhook',
      event_type: 'node.offline',
      status: 'sent',
      attempts: 1,
      title: '节点离线告警: edge-hk',
      summary: '心跳超时',
      created_at: '2026-12-16T08:00:00Z',
      affected_services: [
        { id: 202, name: 'Minecraft 服务器', kind: 'port', entry_agent_id: 'edge-hk' }
      ]
    }
  ])
})

afterEach(() => {
  activeWrapper?.unmount()
  activeWrapper = null
  document.body.innerHTML = ''
  setLocale('zh-CN', { persist: false })
})

describe('NotificationsPage affected services & troubleshooting', () => {
  it('displays affected service chips on delivery rows, supports service detail drawer + troubleshooting callout', async () => {
    activeWrapper = mount(NotificationsPage, {
      attachTo: document.body,
      global: { stubs: { RouterLink: RouterLinkStub } }
    })
    await flushPromises()
    await nextTick()

    const rows = activeWrapper.findAll('[data-testid="alert-delivery-row"]')
    expect(rows).toHaveLength(2)

    const firstChips = rows[0].findAllComponents(RouterLinkStub)
    expect(firstChips).toHaveLength(1)
    expect(firstChips[0].props('to')).toBe('/services/101')
    expect(firstChips[0].text()).toContain('Emby 家庭影院')

    // Service filter dropdown appears when deliveries carry affected_services
    expect(activeWrapper.find('[data-testid="delivery-service-filter"]').exists()).toBe(true)

    // Open delivery detail drawer -> shows affected services list and troubleshooting callout
    await rows[0].trigger('click')
    await nextTick()

    const drawer = document.body.querySelector('[data-testid="delivery-detail-drawer"]')
    expect(drawer).toBeTruthy()
    expect(drawer.querySelector('[data-testid="delivery-affected-services"]').textContent).toContain('Emby 家庭影院')
    const troubleshoot = drawer.querySelector('[data-testid="delivery-troubleshooting"]')
    expect(troubleshoot).toBeTruthy()
    expect(troubleshoot.textContent).toContain('HTTPS 证书签发或续签失败')
  })

  it('renders affected services and troubleshooting callout cleanly in en-US with zero leaked Chinese', async () => {
    setLocale('en-US', { persist: false })
    mocks.fetchAlertDeliveries.mockResolvedValue([
      {
        id: 'del-en',
        channel_id: 'ch-webhook',
        channel_name: 'Ops Webhook',
        channel_type: 'webhook',
        event_type: 'cert.renewal_failed',
        status: 'failed',
        attempts: 2,
        title: 'Certificate Renewal Failed: media.example.com',
        summary: 'ACME DNS-01 challenge timed out',
        error_message: 'HTTP 502 Bad Gateway',
        created_at: '2026-12-16T09:15:44Z',
        affected_services: [
          { id: 101, name: 'Emby Media', kind: 'web', entry_agent_id: 'local' }
        ]
      }
    ])

    activeWrapper = mount(NotificationsPage, {
      attachTo: document.body,
      global: { stubs: { RouterLink: RouterLinkStub } }
    })
    await flushPromises()
    await nextTick()

    expect(collectLeakedChinese(activeWrapper.element)).toEqual([])

    await activeWrapper.get('[data-testid="alert-delivery-row"]').trigger('click')
    await nextTick()

    const drawer = document.body.querySelector('[data-testid="delivery-detail-drawer"]')
    expect(drawer.textContent).toContain('Affected Services')
    expect(drawer.textContent).toContain('Emby Media')
    expect(drawer.textContent).toContain('Troubleshooting Suggestions')
    expect(collectLeakedChinese(document.body)).toEqual([])
  })
})
