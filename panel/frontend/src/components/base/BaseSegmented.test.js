import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import BaseSegmented from './BaseSegmented.vue'

const options = [
  { value: 'all', label: '全部', count: 9 },
  { value: 'web', label: '网站' },
  { value: 'udp', label: 'UDP', disabled: true },
  { value: 'port', label: '端口' },
]

function mountSegmented(modelValue = 'all') {
  const wrapper = mount(BaseSegmented, {
    attachTo: document.body,
    props: {
      modelValue,
      options,
      ariaLabel: '服务类型',
      'onUpdate:modelValue': (value) => wrapper.setProps({ modelValue: value }),
    },
  })
  return wrapper
}

describe('BaseSegmented', () => {
  it('is a labelled radio group with a single tab stop on the checked option', () => {
    const wrapper = mountSegmented('web')
    expect(wrapper.get('[role="radiogroup"]').attributes('aria-label')).toBe('服务类型')
    const radios = wrapper.findAll('[role="radio"]')
    expect(radios.map((radio) => radio.attributes('aria-checked'))).toEqual(['false', 'true', 'false', 'false'])
    expect(radios.map((radio) => radio.attributes('tabindex'))).toEqual(['-1', '0', '-1', '-1'])
    wrapper.unmount()
  })

  it('moves focus and selection with arrow keys, skipping disabled options and wrapping', async () => {
    const wrapper = mountSegmented('web')
    const group = wrapper.get('[role="radiogroup"]')

    await group.trigger('keydown', { key: 'ArrowRight' })
    expect(wrapper.emitted('update:modelValue').at(-1)).toEqual(['port'])
    expect(document.activeElement).toBe(wrapper.get('[data-value="port"]').element)

    await group.trigger('keydown', { key: 'ArrowRight' })
    expect(wrapper.emitted('update:modelValue').at(-1)).toEqual(['all'])

    await group.trigger('keydown', { key: 'End' })
    expect(wrapper.emitted('update:modelValue').at(-1)).toEqual(['port'])

    await wrapper.get('[data-value="udp"]').trigger('click')
    expect(wrapper.emitted('update:modelValue').at(-1)).toEqual(['port'])
    wrapper.unmount()
  })
})
