import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { parse } from '@vue/compiler-sfc'
import BaseButton from './BaseButton.vue'
import baseButtonSource from './BaseButton.vue?raw'

describe('BaseButton', () => {
  it('renders spinner and disables duplicate clicks in loading state across all variants', async () => {
    const variants = ['primary', 'danger', 'success', 'secondary', 'ghost', 'danger-soft']

    for (const variant of variants) {
      const wrapper = mount(BaseButton, {
        props: { variant, loading: true },
        slots: { default: '提交' },
      })

      const button = wrapper.get('button')
      expect(button.classes()).toContain('is-loading')
      expect(button.attributes('disabled')).toBeDefined()
      expect(button.attributes('aria-busy')).toBe('true')
      expect(wrapper.find('.spinner-mini').exists()).toBe(true)

      await button.trigger('click')
      expect(wrapper.emitted('click')).toBeUndefined()
      wrapper.unmount()
    }
  })

  it('emits click normally when interactive and blocks clicks when disabled', async () => {
    const wrapper = mount(BaseButton, {
      props: { variant: 'primary' },
      slots: { default: '保存' },
    })

    await wrapper.get('button').trigger('click')
    expect(wrapper.emitted('click')).toHaveLength(1)

    await wrapper.setProps({ disabled: true })
    await wrapper.get('button').trigger('click')
    expect(wrapper.emitted('click')).toHaveLength(1)
    wrapper.unmount()
  })

  it('defines explicit visible spinner colors instead of relying on transparent currentColor', () => {
    const { descriptor } = parse(baseButtonSource)
    const css = descriptor.styles.map((s) => s.content).join('\n')

    expect(css).not.toContain('currentColor')
    expect(css).toContain('.btn--primary .spinner-mini')
    expect(css).toContain('.base-button--success .spinner-mini')
    expect(css).toContain('.btn--danger .spinner-mini')
    expect(css).toContain('.btn--secondary .spinner-mini')
    expect(css).toContain('.btn--ghost .spinner-mini')
    expect(css).toContain('.btn--danger-soft .spinner-mini')
  })
})
