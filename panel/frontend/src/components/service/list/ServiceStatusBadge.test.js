import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import ServiceStatusBadge from './ServiceStatusBadge.vue'

const nodes = [{ agent_id: 'edge-1', name: 'Edge 1', state: 'applied', online: true }]

describe('ServiceStatusBadge', () => {
  it.each([
    ['in progress', { mode: 'replace' }, '入口切换中', 'ring'],
    ['stopped by an error', { mode: 'replace', last_error: 'bind: address in use' }, '入口切换失败', 'square']
  ])('names an entry cutover that is %s with the matching shape', (_, cutover, label, shape) => {
    const wrapper = mount(ServiceStatusBadge, { props: { service: { id: 1, status: 'active', enabled: true, nodes, cutover } } })
    const badge = wrapper.get('[data-testid="service-cutover-badge"]')
    expect(badge.text()).toBe(label)
    expect(badge.get('[data-shape]').attributes('data-shape')).toBe(shape)
  })
})
