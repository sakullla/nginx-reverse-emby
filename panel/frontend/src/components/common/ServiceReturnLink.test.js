// @vitest-environment jsdom

import { afterEach, expect, it, vi } from 'vitest'
import { mount, RouterLinkStub } from '@vue/test-utils'
import ServiceReturnLink from './ServiceReturnLink.vue'

const query = {
  service_id: '12', agent_id: 'relay3', alert_at: '2026-12-31T14:32:00+08:00',
  q: 'private', token: 'secret'
}
const back = vi.fn()
const original = window.history.state

vi.mock('vue-router', () => ({
  useRoute: () => ({ query }),
  useRouter: () => ({ back })
}))

function render(agentId) {
  return mount(ServiceReturnLink, { props: { agentId }, global: { stubs: { RouterLink: RouterLinkStub } } })
}

afterEach(() => {
  window.history.replaceState(original, '')
  back.mockClear()
})

it('preserves the verified incident when the previous service entry refers to a different incident', async () => {
  const wrapper = render('relay3')
  const target = wrapper.getComponent(RouterLinkStub).props('to')
  expect(target).toEqual({
    name: 'service-detail', params: { id: '12' },
    query: {
      agent_id: 'relay3', alert_at: '2026-12-31T06:32:00.000Z',
      since: '2026-12-31T06:17:00.000Z', until: '2026-12-31T06:47:00.000Z'
    }
  })
  for (const previous of [
    '/notifications', '/services/12', '/services/12?agent_id=local&alert_at=2026-12-31T06:32:00Z',
    '/services/12?agent_id=relay3&alert_at=2026-12-30T06:32:00Z'
  ]) {
    window.history.replaceState({ back: previous }, '')
    await wrapper.trigger('click')
  }
  expect(back).not.toHaveBeenCalled()
  window.history.replaceState({ back: '/services/12?tab=diagnostics&agent_id=relay3&alert_at=2026-12-31T06:32:00Z' }, '')
  await wrapper.trigger('click', { ctrlKey: true })
  expect(back).not.toHaveBeenCalled()
  await wrapper.trigger('click')
  expect(back).toHaveBeenCalledOnce()
  wrapper.unmount()
})

it.each([undefined, 'other', 'bad?key=private'])('skips an unverified or unrelated node %s', agentId => {
  const wrapper = render(agentId)
  expect(wrapper.getComponent(RouterLinkStub).props('to').query).not.toHaveProperty('agent_id')
  wrapper.unmount()
})

it('retains a verified node even when no event time is available', async () => {
  const alert = query.alert_at
  delete query.alert_at
  const wrapper = render('relay3')
  try {
    expect(wrapper.getComponent(RouterLinkStub).props('to').query).toEqual({ agent_id: 'relay3' })
    window.history.replaceState({ back: '/services/12?agent_id=local' }, '')
    await wrapper.trigger('click')
    expect(back).not.toHaveBeenCalled()
    window.history.replaceState({ back: '/services/12?agent_id=relay3' }, '')
    await wrapper.trigger('click')
    expect(back).toHaveBeenCalledOnce()
  } finally {
    query.alert_at = alert
    wrapper.unmount()
  }
})
