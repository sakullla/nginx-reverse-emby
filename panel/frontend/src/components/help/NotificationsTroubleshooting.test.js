import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createMemoryHistory, createRouter } from 'vue-router'
import { nextTick } from 'vue'
import NotificationsPage from '../../pages/NotificationsPage.vue'
import { setLocale } from '../../i18n'
import { collectLeakedChinese } from '../../test/zeroLeak'

async function mountNotificationsAt(path = '/notifications?view=deliveries') {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/notifications', name: 'notifications', component: NotificationsPage },
      { path: '/services/:id', name: 'service-detail', component: { template: '<div />' } },
      { path: '/certs', name: 'certs', component: { template: '<div />' } },
      { path: '/agents', name: 'agents', component: { template: '<div />' } }
    ]
  })
  await router.push(path)
  await router.isReady()
  const wrapper = mount(NotificationsPage, {
    attachTo: document.body,
    global: { plugins: [router] }
  })
  await flushPromises()
  await nextTick()
  return { wrapper, router }
}

const mocks = vi.hoisted(() => ({
  fetchAlertChannels: vi.fn(),
  fetchAlertDeliveries: vi.fn()
}))

vi.mock('../../api/alerts', async (importOriginal) => {
  const orig = await importOriginal()
  return {
    ...orig,
    fetchAlertRules: vi.fn(async () => []),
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
      occurred_at: '2026-12-16T09:15:44Z',
      created_at: '2026-12-16T09:18:12Z',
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
    const { wrapper } = await mountNotificationsAt('/notifications?view=deliveries')
    activeWrapper = wrapper

    const rows = activeWrapper.findAll('[data-testid="alert-delivery-row"]')
    expect(rows).toHaveLength(2)

    const firstChips = rows[0].findAll('[data-testid="delivery-service-chip"]')
    expect(firstChips).toHaveLength(1)
    const link = new URL(firstChips[0].attributes('href'), 'https://panel.test')
    expect(link.pathname).toBe('/services/101')
    expect(link.searchParams.get('tab')).toBe('diagnostics')
    expect(link.searchParams.get('alert_at')).toBe('2026-12-16T09:15:44.000Z')
    expect(link.searchParams.get('since')).toBe('2026-12-16T09:00:44.000Z')
    expect(link.searchParams.get('until')).toBe('2026-12-16T09:30:44.000Z')
    expect(firstChips[0].text()).toContain('Emby 家庭影院')
    // An older record carries a dispatch timestamp only.
    const old = rows[1].get('[data-testid="delivery-service-chip"]')
    expect(old.attributes('href')).toBe('/services/202')
    expect(rows[1].find('[data-testid="delivery-row-logs"]').exists()).toBe(false)

    // Only mount the secondary filters when the user opens them.
    const filters = activeWrapper.get('[data-testid="filter-toolbar-trigger"]')
    await filters.trigger('click')
    await activeWrapper.get('[data-testid="delivery-service-filter"] button').trigger('click')
    expect(activeWrapper.get('[data-testid="delivery-service-filter"] [role="listbox"]').text()).toContain('Emby 家庭影院')
    await filters.trigger('click')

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

    const { wrapper } = await mountNotificationsAt('/notifications?view=deliveries')
    activeWrapper = wrapper

    expect(collectLeakedChinese(activeWrapper.element)).toEqual([])

    await activeWrapper.get('[data-testid="alert-delivery-row"]').trigger('click')
    await nextTick()

    const drawer = document.body.querySelector('[data-testid="delivery-detail-drawer"]')
    expect(drawer.textContent).toContain('Affected Services')
    expect(drawer.textContent).toContain('Emby Media')
    expect(drawer.textContent).toContain('Troubleshooting Suggestions')
    expect(collectLeakedChinese(document.body)).toEqual([])
  })

  it('applies ?service_id= URL query filtering, reacts to route changes, and supports unknown service fallback', async () => {
    const router = createRouter({
      history: createMemoryHistory(),
      routes: [
        { path: '/notifications', name: 'notifications', component: NotificationsPage },
        { path: '/services/:id', name: 'service-detail', component: { template: '<div />' } }
      ]
    })
    await router.push('/notifications?service_id=101')
    await router.isReady()

    activeWrapper = mount(NotificationsPage, {
      attachTo: document.body,
      global: { plugins: [router] }
    })
    await flushPromises()
    await nextTick()

    // Only deliveries affecting service 101 are rendered
    let rows = activeWrapper.findAll('[data-testid="alert-delivery-row"]')
    expect(rows).toHaveLength(1)
    expect(rows[0].text()).toContain('Emby 家庭影院')
    expect(rows[0].text()).not.toContain('Minecraft 服务器')

    expect(activeWrapper.get('[data-testid="filter-chip-service"]').text()).toContain('Emby 家庭影院')
    expect(mocks.fetchAlertDeliveries).toHaveBeenLastCalledWith(expect.objectContaining({ service_id: '101' }))

    // Route query changes reactively to service 202
    await router.push('/notifications?service_id=202')
    await flushPromises()
    await nextTick()
    rows = activeWrapper.findAll('[data-testid="alert-delivery-row"]')
    expect(rows).toHaveLength(1)
    expect(rows[0].text()).toContain('Minecraft 服务器')

    expect(activeWrapper.get('[data-testid="filter-chip-service"]').text()).toContain('Minecraft 服务器')
    expect(mocks.fetchAlertDeliveries).toHaveBeenLastCalledWith(expect.objectContaining({ service_id: '202' }))

    // The active filter stays visible with an ID fallback even when no deliveries match.
    await router.push('/notifications?service_id=999')
    await flushPromises()
    await nextTick()
    expect(activeWrapper.findAll('[data-testid="alert-delivery-row"]')).toHaveLength(0)
    expect(activeWrapper.find('[data-testid="deliveries-empty"]').exists()).toBe(true)
    const fallbackFilter = activeWrapper.get('[data-testid="filter-chip-service"]')
    expect(fallbackFilter.text()).toContain('#999')

    // Resetting filters clears both UI filter and ?service_id= query param
    await activeWrapper.get('[data-testid="delivery-reset-filters-btn"]').trigger('click')
    await flushPromises()
    await nextTick()
    expect(router.currentRoute.value.query.service_id).toBeUndefined()
    expect(activeWrapper.findAll('[data-testid="alert-delivery-row"]')).toHaveLength(2)
  })

  it('preserves the active service option and cached label when deliveries reload under another filter', async () => {
    const router = createRouter({
      history: createMemoryHistory(),
      routes: [
        { path: '/notifications', name: 'notifications', component: NotificationsPage },
        { path: '/services/:id', name: 'service-detail', component: { template: '<div />' } }
      ]
    })
    await router.push('/notifications?service_id=101')
    await router.isReady()

    // Second fetch (status=sent) returns no deliveries for service 101 (empty list)
    mocks.fetchAlertDeliveries.mockResolvedValueOnce([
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
        created_at: '2026-12-16T09:15:44Z',
        affected_services: [
          { id: 101, name: 'Emby 家庭影院', kind: 'web', entry_agent_id: 'local' }
        ]
      }
    ]).mockResolvedValueOnce([])

    activeWrapper = mount(NotificationsPage, {
      attachTo: document.body,
      global: { plugins: [router] }
    })
    await flushPromises()
    await nextTick()

    expect(activeWrapper.get('[data-testid="filter-chip-service"]').text()).toContain('Emby 家庭影院')

    // Switch status filter to "sent" -> deliveries reload empty, yet service dropdown stays visible with cached name
    await activeWrapper.get('[data-testid="delivery-status-filter"] button[data-value="sent"]').trigger('click')
    await flushPromises()
    await nextTick()

    expect(mocks.fetchAlertDeliveries).toHaveBeenLastCalledWith(expect.objectContaining({ service_id: '101', status: 'sent' }))
    expect(activeWrapper.get('[data-testid="filter-chip-service"]').text()).toContain('Emby 家庭影院')
    await activeWrapper.get('[data-testid="filter-toolbar-trigger"]').trigger('click')
    const serviceFilter = activeWrapper.find('[data-testid="delivery-service-filter"]')
    expect(serviceFilter.exists()).toBe(true)
    expect(serviceFilter.text()).toContain('Emby 家庭影院')
    expect(activeWrapper.find('[data-testid="deliveries-empty"]').exists()).toBe(true)
  })
})
