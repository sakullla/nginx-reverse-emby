import { afterEach, describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { parse } from '@vue/compiler-sfc'
import BaseCard from './BaseCard.vue'
import baseCardSource from './BaseCard.vue?raw'

let wrapper
afterEach(() => {
  wrapper?.unmount()
  wrapper = null
})

describe('BaseCard', () => {
  it('renders header, actions, body and footer slots with padding variants', () => {
    wrapper = mount(BaseCard, {
      props: { title: '系统状态', padding: 'lg', hover: false },
      slots: {
        actions: '<button type="button" class="act">刷新</button>',
        default: '<p class="body">一切正常</p>',
        footer: '<span class="foot">刚刚更新</span>',
      },
    })
    expect(wrapper.classes()).toContain('card--pad-lg')
    expect(wrapper.classes()).not.toContain('card-hover')
    expect(wrapper.get('.card-title').text()).toBe('系统状态')
    expect(wrapper.find('.card-actions .act').exists()).toBe(true)
    expect(wrapper.find('.card-body .body').exists()).toBe(true)
    expect(wrapper.find('.card-footer .foot').exists()).toBe(true)
  })

  it('uses refined layered surface tokens on canvas and flattens inside overlays and SectionCard', () => {
    const { descriptor } = parse(baseCardSource)
    const css = descriptor.styles.map((style) => style.content).join('\n')
    const base = css.match(/\.card \{[^}]*\}/)[0]
    expect(base).toContain('background: var(--color-bg-surface)')
    expect(base).toContain('border: 1px solid var(--color-border-default)')
    expect(base).toContain('border-radius: var(--radius-xl)')
    expect(base).toContain('box-shadow: var(--shadow-surface)')
    expect(css).toMatch(/:is\(\[role="dialog"\][^)]*\) \.card\.card[\s\S]*?background: transparent;[\s\S]*?box-shadow: none;/)
  })
})
