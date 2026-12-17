import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import BaseStepper from './BaseStepper.vue'

const steps = [
  { id: 'type', label: '选择类型' },
  { id: 'backend', label: '后端与节点' },
  { id: 'entry', label: '入口' },
  { id: 'confirm', label: '确认发布' },
]

describe('BaseStepper', () => {
  it('marks the current step and announces each step state', () => {
    const wrapper = mount(BaseStepper, { props: { steps, current: 'entry' } })
    expect(wrapper.get('nav').attributes('aria-label')).toBe('步骤')
    const current = wrapper.get('[aria-current="step"]')
    expect(current.text()).toContain('入口')
    expect(current.text()).toContain('当前步骤')
    expect(wrapper.get('[data-step="type"]').text()).toContain('已完成')
    expect(wrapper.get('[data-step="confirm"]').text()).toContain('未开始')
  })

  it('lets users return to completed steps only when clickable', async () => {
    const wrapper = mount(BaseStepper, { props: { steps, current: 2, clickable: true } })
    expect(wrapper.find('[data-step="confirm"] button').exists()).toBe(false)
    expect(wrapper.find('[data-step="entry"] button').exists()).toBe(false)
    await wrapper.get('[data-step="backend"] button').trigger('click')
    expect(wrapper.emitted('select')).toEqual([['backend']])

    const readonly = mount(BaseStepper, { props: { steps, current: 2 } })
    expect(readonly.find('button').exists()).toBe(false)
  })
})
