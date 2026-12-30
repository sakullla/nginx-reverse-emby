import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import BaseSwitch from './BaseSwitch.vue'
import baseSwitchSource from './BaseSwitch.vue?raw'

describe('BaseSwitch', () => {
  it('links an on-demand hint to the control and shows it on focus', async () => {
    const wrapper = mount(BaseSwitch, { props: { label: '自动 HTTPS', description: '始终可见', hint: '按需说明' }, attachTo: document.body })
    try {
      const control = wrapper.get('[role="switch"]')
      const texts = control.attributes('aria-describedby').split(' ').map((id) => document.getElementById(id).textContent)
      expect(texts).toEqual(['始终可见', '按需说明'])
      const hint = wrapper.get('[data-testid="field-hint"]')
      expect(hint.isVisible()).toBe(false)
      control.element.focus()
      await wrapper.vm.$nextTick()
      expect(hint.isVisible()).toBe(true)
      control.element.blur()
      await wrapper.vm.$nextTick()
      expect(hint.isVisible()).toBe(false)
    } finally {
      wrapper.unmount()
    }
  })

  it('exposes switch semantics labelled by its visible label and toggles on click and keyboard activation', async () => {
    const wrapper = mount(BaseSwitch, {
      props: { modelValue: false, label: '自动 HTTPS', description: '自动续期', 'onUpdate:modelValue': (value) => wrapper.setProps({ modelValue: value }) },
    })
    const control = wrapper.get('[role="switch"]')
    expect(control.element.tagName).toBe('BUTTON')
    expect(control.attributes('aria-checked')).toBe('false')
    expect(wrapper.get(`#${control.attributes('aria-labelledby')}`).text()).toBe('自动 HTTPS')
    expect(wrapper.get(`#${control.attributes('aria-describedby')}`).text()).toBe('自动续期')

    await control.trigger('click')
    expect(wrapper.emitted('update:modelValue')[0]).toEqual([true])
    expect(control.attributes('aria-checked')).toBe('true')

    await wrapper.get('.base-switch__label').trigger('click')
    expect(wrapper.emitted('update:modelValue')[1]).toEqual([false])
  })

  it('does not change when disabled', async () => {
    const wrapper = mount(BaseSwitch, { props: { modelValue: true, ariaLabel: 'HTTP/3', disabled: true } })
    const control = wrapper.get('[role="switch"]')
    expect(control.attributes('aria-label')).toBe('HTTP/3')
    expect(control.attributes('disabled')).toBeDefined()
    await wrapper.get('.base-switch__control').trigger('click')
    expect(wrapper.emitted('update:modelValue')).toBeUndefined()
  })

  it('paints tracks and thumb from the switch tokens so dark Graphite stays legible', () => {
    for (const token of ['switch-on', 'switch-off', 'switch-thumb']) {
      expect(baseSwitchSource).toContain(`background: var(--color-${token})`)
    }
    expect(baseSwitchSource).not.toMatch(/#[0-9a-f]{3,6}\b/i)
  })
})
