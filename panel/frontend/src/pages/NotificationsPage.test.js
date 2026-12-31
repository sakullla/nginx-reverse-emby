// @vitest-environment jsdom

import { afterEach, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createMemoryHistory, createRouter, RouterView } from 'vue-router'
import { parseLogLink } from '../components/logs/logScope.js'
import NotificationsPage from './NotificationsPage.vue'

vi.mock('../api/alerts', async original => ({
  ...await original(),
  fetchAlertMute: vi.fn().mockResolvedValue(null),
  fetchAlertChannels: vi.fn().mockResolvedValue([]),
  fetchAlertRules: vi.fn().mockResolvedValue([]),
  fetchAlertDeliveries: vi.fn().mockResolvedValue([])
}))

let wrapper
afterEach(() => wrapper?.unmount())

async function openHistory(query) {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/notifications', component: NotificationsPage },
      { path: '/services/:id', name: 'service-detail', component: { template: '<div />' } }
    ]
  })
  await router.push({ path: '/notifications', query: { service_id: '12', ...query } })
  wrapper = mount(RouterView, { global: { plugins: [router] } })
  await flushPromises()
  return router
}

const windowQuery = { since: '2026-12-31T06:17:00.000Z', until: '2026-12-31T06:47:00.000Z' }

it('preserves a service-only incident across delivery filters, channels and a return to the service', async () => {
  const scope = { ...windowQuery, alert_scope: 'service' }
  const router = await openHistory({ ...scope, q: 'private', token: 'secret' })
  await wrapper.get('[data-testid="delivery-status-filter"] [data-value="sent"]').trigger('click')
  await flushPromises()
  expect(router.currentRoute.value.query).toEqual({ ...scope, service_id: '12', status: 'sent' })
  await wrapper.get('[data-testid="alerts-view-switcher"] [data-value="channels"]').trigger('click')
  await flushPromises()
  expect(router.currentRoute.value.query).toEqual({ ...scope, service_id: '12', view: 'channels' })
  await wrapper.get('[data-testid="service-return"]').trigger('click')
  await flushPromises()
  const { params, query } = router.currentRoute.value
  expect(params.id).toBe('12')
  expect(query).toEqual(scope)
  expect(parseLogLink({ ...query, service_id: params.id })).toMatchObject({
    needsNode: true, agentId: '', serviceId: '12', window: windowQuery, error: ''
  })
})

it('does not pair a service-only alert with a pasted node or keep the scope after clearing the service', async () => {
  const router = await openHistory({ alert_at: '2026-12-31T14:32:00+08:00', alert_scope: 'service', agent_id: 'entry' })
  await wrapper.get('[data-testid="delivery-status-filter"] [data-value="sent"]').trigger('click')
  await flushPromises()
  expect(router.currentRoute.value.query.alert_scope).toBe('service')
  expect(router.currentRoute.value.query.agent_id).toBeUndefined()
  await wrapper.get('[data-testid="delivery-reset-filters-btn"]').trigger('click')
  await flushPromises()
  expect(router.currentRoute.value.query.service_id).toBeUndefined()
  expect(router.currentRoute.value.query.alert_scope).toBeUndefined()
  expect(wrapper.find('[data-testid="service-return"]').exists()).toBe(false)
})

it('keeps the original alert instant across a tab change, browser back and return to service', async () => {
  const scope = { alert_scope: 'service', alert_at: '2026-12-31T14:32:00+08:00' }
  const router = await openHistory(scope)
  await wrapper.get('[data-testid="alerts-view-switcher"] [data-value="channels"]').trigger('click')
  await flushPromises()
  const normalized = { alert_scope: 'service', alert_at: '2026-12-31T06:32:00.000Z' }
  expect(router.currentRoute.value.query).toEqual({ ...normalized, service_id: '12', view: 'channels' })
  router.back()
  await flushPromises()
  expect(wrapper.find('[data-testid="delivery-status-filter"]').exists()).toBe(true)
  await wrapper.get('[data-testid="service-return"]').trigger('click')
  await flushPromises()
  expect(router.currentRoute.value.query).toEqual({ ...normalized, ...windowQuery })
})

it('keeps valid node links and drops unsafe node values without falling back to the current entry', async () => {
  const router = await openHistory({ ...windowQuery, agent_id: 'old-node' })
  await wrapper.get('[data-testid="alerts-view-switcher"] [data-value="channels"]').trigger('click')
  await flushPromises()
  expect(router.currentRoute.value.query).toEqual({ ...windowQuery, service_id: '12', agent_id: 'old-node', view: 'channels' })
  await router.push({ path: '/notifications', query: { ...windowQuery, service_id: '12', agent_id: 'old?token=private' } })
  await flushPromises()
  await wrapper.get('[data-testid="alerts-view-switcher"] [data-value="channels"]').trigger('click')
  await flushPromises()
  expect(router.currentRoute.value.query).toEqual({ ...windowQuery, service_id: '12', alert_scope: 'service', view: 'channels' })
})

it('does not add the incident marker without an event time or a valid time range', async () => {
  const router = await openHistory({ alert_scope: 'service', since: 'invalid' })
  await wrapper.get('[data-testid="alerts-view-switcher"] [data-value="channels"]').trigger('click')
  await flushPromises()
  expect(router.currentRoute.value.query).toEqual({ service_id: '12', view: 'channels' })
})
