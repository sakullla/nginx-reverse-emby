import { afterEach, describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { parse } from '@vue/compiler-sfc'
import SectionCard from './SectionCard.vue'
import sectionCardSource from './SectionCard.vue?raw'

let wrapper
afterEach(() => {
  wrapper?.unmount()
  wrapper = null
})

describe('SectionCard', () => {
  it('renders a labelled section with title, description, actions, body and footer', () => {
    wrapper = mount(SectionCard, {
      props: { title: '访问方式', description: '一句话说明' },
      slots: {
        default: '<p class="body">内容</p>',
        actions: '<button type="button" class="act">编辑</button>',
        footer: '<button type="button" class="save">保存</button>',
      },
    })
    const root = wrapper.get('section')
    const heading = wrapper.get('h2.section-block__title')
    expect(heading.text()).toBe('访问方式')
    expect(root.attributes('aria-labelledby')).toBe(heading.attributes('id'))
    expect(wrapper.get('.section-block__description').text()).toBe('一句话说明')
    expect(wrapper.find('.section-block__actions .act').exists()).toBe(true)
    expect(wrapper.find('.section-block__body .body').exists()).toBe(true)
    expect(wrapper.find('.section-block__footer .save').exists()).toBe(true)
  })

  it('omits the header without title or actions and supports custom tags and padding', () => {
    wrapper = mount(SectionCard, {
      props: { as: 'div', padding: 'none', quiet: true },
      slots: { default: 'x' },
    })
    expect(wrapper.element.tagName).toBe('DIV')
    expect(wrapper.find('.section-block__header').exists()).toBe(false)
    expect(wrapper.attributes('aria-labelledby')).toBeUndefined()
    expect(wrapper.classes()).toEqual(expect.arrayContaining(['section-block--pad-none', 'section-block--quiet']))
  })

  it('uses the requested heading level', () => {
    wrapper = mount(SectionCard, { props: { title: '分组', headingTag: 'h3' } })
    expect(wrapper.find('h3.section-block__title').exists()).toBe(true)
  })

  it('renders a refined layered surface card on canvas and flattens inside nested cards or dialog overlays', () => {
    const { descriptor } = parse(sectionCardSource)
    const css = descriptor.styles.map((style) => style.content).join('\n')
    const base = css.match(/\.section-block \{[^}]*\}/)[0]
    expect(base).toContain('background: var(--color-bg-surface)')
    expect(base).toContain('border: 1px solid var(--color-border-default)')
    expect(base).toContain('border-radius: var(--radius-xl)')
    expect(base).toContain('box-shadow: var(--shadow-surface)')
    expect(css).toMatch(/\.section-block \.section-block \{[^}]*border: 0;[^}]*border-top: 1px solid/)
    expect(css).toMatch(/:is\(\[role="dialog"\][^)]*\) \.section-block\.section-block[\s\S]*?background: transparent;[\s\S]*?box-shadow: none;/)

    wrapper = mount({
      components: { SectionCard },
      template: '<SectionCard title="外层"><SectionCard title="内层" heading-tag="h3">x</SectionCard></SectionCard>',
    })
    expect(wrapper.findAll('.section-block')).toHaveLength(2)
  })
})
