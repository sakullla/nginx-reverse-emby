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

  it('renders a RouterLink with the button look when `to` is set', async () => {
    const RouterLinkStub = {
      props: ['to'],
      emits: ['click'],
      template: '<a :href="typeof to === \'string\' ? to : to.path" data-router-link @click.prevent="$emit(\'click\', $event)"><slot /></a>'
    }
    const wrapper = mount(BaseButton, {
      props: { to: '/services/new', variant: 'secondary' },
      slots: { default: '发布服务' },
      global: { components: { RouterLink: RouterLinkStub } }
    })

    const link = wrapper.get('a[data-router-link]')
    expect(link.attributes('href')).toBe('/services/new')
    expect(link.classes()).toEqual(expect.arrayContaining(['btn', 'btn--secondary', 'btn--link']))
    expect(link.attributes('type')).toBeUndefined()
    await link.trigger('click')
    expect(wrapper.emitted('click')).toHaveLength(1)
    wrapper.unmount()
  })

  it('renders an anchor for `href` and adds safe rel for new tabs', () => {
    const wrapper = mount(BaseButton, {
      props: { href: 'https://example.com/docs', target: '_blank', variant: 'ghost' },
      slots: { default: 'Docs' }
    })

    const link = wrapper.get('a')
    expect(link.attributes('href')).toBe('https://example.com/docs')
    expect(link.attributes('target')).toBe('_blank')
    expect(link.attributes('rel')).toBe('noopener noreferrer')
    expect(link.classes()).toEqual(expect.arrayContaining(['btn', 'btn--ghost']))
    wrapper.unmount()
  })

  it('falls back to a disabled button when a link is disabled or loading', async () => {
    const wrapper = mount(BaseButton, {
      props: { href: '/logs', disabled: true },
      slots: { default: 'Logs' }
    })
    expect(wrapper.find('a').exists()).toBe(false)
    expect(wrapper.get('button').attributes('disabled')).toBeDefined()

    await wrapper.setProps({ disabled: false, loading: true })
    expect(wrapper.find('a').exists()).toBe(false)
    expect(wrapper.get('button').attributes('aria-busy')).toBe('true')

    await wrapper.setProps({ loading: false })
    expect(wrapper.get('a').attributes('href')).toBe('/logs')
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

  it('uses pure solid semantic fills without multi-hue gradients or !important overrides', () => {
    const { descriptor } = parse(baseButtonSource)
    const css = descriptor.styles.map((s) => s.content).join('\n')
    const successRule = css.match(/\.base-button--success\s*\{[^}]*\}/)?.[0] || ''

    expect(successRule).toContain('background: var(--color-success-solid)')
    expect(css).not.toContain('linear-gradient(')
    expect(successRule).not.toContain('!important')
  })
})
