import { afterEach, describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import StatusPill from './StatusPill.vue'

let wrapper
afterEach(() => {
  wrapper?.unmount()
  wrapper = null
})

describe('StatusPill', () => {
  it.each([
    ['active', 'success', false],
    ['online', 'success', false],
    ['healthy', 'success', false],
    ['pending', 'info', true],
    ['deleting', 'info', true],
    ['degraded', 'warning', false],
    ['blocked', 'warning', false],
    ['failed', 'danger', false],
    ['offline', 'danger', false],
    ['sync_failed', 'warning', false],
    ['syncing', 'info', true],
    ['constructor', 'neutral', false],
    ['disabled', 'neutral', false],
    ['custom-backend-state', 'neutral', false],
  ])('maps status %s to tone %s (pulse=%s)', (status, tone, pulsing) => {
    wrapper = mount(StatusPill, { props: { status } })
    const el = wrapper.get('.status-pill')
    expect(el.attributes('data-status')).toBe(status)
    expect(el.classes()).toContain(`status-pill--${tone}`)
    expect(el.classes().includes('status-pill--pulse')).toBe(pulsing)
    expect(el.get('.status-mark').attributes('data-tone')).toBe(tone)
    if (['custom-backend-state', 'constructor'].includes(status)) {
      expect(el.text()).toBe(status)
    }
  })

  it('supports custom label, size variants and explicit pulse override', () => {
    wrapper = mount(StatusPill, {
      props: { status: 'active', label: '运行中', size: 'sm', pulse: true, title: '全部后端健康' },
    })
    const el = wrapper.get('.status-pill')
    expect(el.classes()).toEqual(expect.arrayContaining(['status-pill--success', 'status-pill--sm', 'status-pill--pulse']))
    expect(el.attributes('title')).toBe('全部后端健康')
    expect(el.get('.status-pill__label').text()).toBe('运行中')
  })

  it('updates the visible label and its full text when the underlying state changes', async () => {
    const label = '2 个后端，1 个异常，查看上海入口的检查结果'
    wrapper = mount(StatusPill, { props: { status: 'degraded', label } })
    expect(wrapper.text()).toBe(label)
    expect(wrapper.attributes('title')).toBe(label)
    expect(wrapper.get('.status-mark').attributes('aria-hidden')).toBe('true')

    await wrapper.setProps({ status: 'active', label: '检查通过' })
    expect(wrapper.text()).toBe('检查通过')
    expect(wrapper.attributes('title')).toBe('检查通过')
    expect(wrapper.get('.status-mark').attributes('data-tone')).toBe('success')
  })

  it('keeps a caller supplied explanation and custom text instead of substituting the status', () => {
    wrapper = mount(StatusPill, {
      props: { status: 'pending', title: 'Waiting for the node to confirm this version' },
      slots: { default: 'Saved' }
    })
    expect(wrapper.text()).toBe('Saved')
    expect(wrapper.attributes('title')).toBe('Waiting for the node to confirm this version')
  })
})
