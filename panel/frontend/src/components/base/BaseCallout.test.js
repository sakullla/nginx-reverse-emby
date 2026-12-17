import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import BaseCallout from './BaseCallout.vue'

describe('BaseCallout', () => {
  it('is a passive note by default and announces only when live', () => {
    expect(mount(BaseCallout, { props: { tone: 'warning' } }).attributes('role')).toBe('note')
    expect(mount(BaseCallout, { props: { tone: 'danger', live: true } }).attributes('role')).toBe('alert')
    expect(mount(BaseCallout, { props: { tone: 'success', live: true } }).attributes('role')).toBe('status')
  })

  it('emits dismiss from its labelled close button', async () => {
    const wrapper = mount(BaseCallout, { props: { dismissible: true, title: '节点需要升级' }, slots: { default: '说明' } })
    const close = wrapper.get('button')
    expect(close.attributes('aria-label')).toBe('关闭提示')
    await close.trigger('click')
    expect(wrapper.emitted('dismiss')).toHaveLength(1)
  })
})
