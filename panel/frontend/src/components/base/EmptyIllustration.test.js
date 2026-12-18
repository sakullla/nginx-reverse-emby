import { afterEach, describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { parse } from '@vue/compiler-sfc'
import EmptyIllustration from './EmptyIllustration.vue'
import EmptyState from './EmptyState.vue'
import PageHeader from './PageHeader.vue'
import emptyIllustrationSource from './EmptyIllustration.vue?raw'

let wrapper
afterEach(() => {
  wrapper?.unmount()
  wrapper = null
})

const NAMES = ['services', 'nodes', 'certs', 'logs', 'search', 'plugins', 'generic']

describe('EmptyIllustration', () => {
  it.each(NAMES)('draws a distinct %s scene', (name) => {
    wrapper = mount(EmptyIllustration, { props: { name } })
    expect(wrapper.attributes('data-illustration')).toBe(name)
    expect(wrapper.find('svg').exists()).toBe(true)
    expect(wrapper.findAll('svg *').length).toBeGreaterThan(4)
  })

  it('renders different drawings per scene', () => {
    const markup = NAMES.map((name) => {
      const instance = mount(EmptyIllustration, { props: { name } })
      const html = instance.find('svg').html()
      instance.unmount()
      return html
    })
    expect(new Set(markup).size).toBe(NAMES.length)
  })

  it('falls back to the generic scene for unknown names', () => {
    wrapper = mount(EmptyIllustration, { props: { name: 'unknown' } })
    expect(wrapper.attributes('data-illustration')).toBe('generic')
  })

  it('is decorative by default and named when a title is given', async () => {
    wrapper = mount(EmptyIllustration, { props: { name: 'nodes' } })
    expect(wrapper.attributes('aria-hidden')).toBe('true')
    expect(wrapper.attributes('role')).toBeUndefined()
    await wrapper.setProps({ title: '节点插画' })
    expect(wrapper.attributes('role')).toBe('img')
    expect(wrapper.attributes('aria-label')).toBe('节点插画')
    expect(wrapper.attributes('aria-hidden')).toBeUndefined()
  })

  it('takes every colour from the illustration tokens', () => {
    const { descriptor } = parse(emptyIllustrationSource)
    const css = descriptor.styles.map((style) => style.content).join('\n')
    const colours = [...css.matchAll(/(?:fill|stroke|background):\s*([^;]+);/g)].map((match) => match[1].trim())
    expect(colours.length).toBeGreaterThan(5)
    for (const value of colours) {
      if (value === 'none') continue
      expect(value).toMatch(/^var\(--/)
    }
    // No hard-coded colours inside the SVG markup either.
    expect(descriptor.template.content).not.toMatch(/#[0-9a-f]{3,6}\b/i)
  })
})

describe('EmptyState illustration prop', () => {
  it('replaces the icon tile with the named illustration', () => {
    wrapper = mount(EmptyState, { props: { illustration: 'services', title: '还没有服务', description: '' } })
    expect(wrapper.find('.empty-state-icon').exists()).toBe(false)
    expect(wrapper.get('[data-illustration]').attributes('data-illustration')).toBe('services')
    expect(wrapper.classes()).toContain('empty-state-container--illustrated')
  })

  it('keeps the icon slot when no illustration is set', () => {
    wrapper = mount(EmptyState, { props: { title: 'x' }, slots: { icon: '<svg class="custom" />' } })
    expect(wrapper.find('.empty-state-icon .custom').exists()).toBe(true)
    expect(wrapper.find('[data-illustration]').exists()).toBe(false)
  })
})

describe('PageHeader', () => {
  it('renders title, optional one-sentence description and actions', () => {
    wrapper = mount(PageHeader, {
      props: { title: '服务', description: '发布和管理网站与端口。' },
      slots: { actions: '<button type="button">发布服务</button>' },
    })
    expect(wrapper.get('h1').text()).toBe('服务')
    expect(wrapper.get('.page-header__description').text()).toBe('发布和管理网站与端口。')
    expect(wrapper.find('.page-header__actions button').exists()).toBe(true)
  })

  it('omits the description when not provided and accepts a description slot', async () => {
    wrapper = mount(PageHeader, { props: { title: '节点' } })
    expect(wrapper.find('.page-header__description').exists()).toBe(false)
    wrapper.unmount()
    wrapper = mount(PageHeader, { props: { title: '节点' }, slots: { description: '<span class="d">说明</span>' } })
    expect(wrapper.find('.page-header__description .d').exists()).toBe(true)
  })
})
