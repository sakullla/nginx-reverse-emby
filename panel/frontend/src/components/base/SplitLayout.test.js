import { afterEach, describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { parse } from '@vue/compiler-sfc'
import { setLocale } from '../../i18n'
import SplitLayout from './SplitLayout.vue'
import splitLayoutSource from './SplitLayout.vue?raw'

let wrapper
afterEach(() => {
  wrapper?.unmount()
  wrapper = null
  setLocale('zh-CN', { persist: false })
})

function mountLayout(props = {}) {
  wrapper = mount(SplitLayout, {
    props,
    slots: {
      default: '<form class="form">表单</form>',
      aside: '<dl class="summary">摘要内容</dl>',
      'aside-compact': '经本机直连 · 可以发布',
      'aside-actions': '<button type="button" data-testid="publish">发布</button>',
    },
  })
  return wrapper
}

describe('SplitLayout', () => {
  it('renders the form and a labelled summary region with each slot exactly once', () => {
    mountLayout({ asideLabel: '发布摘要' })
    expect(wrapper.find('.split-layout__main .form').exists()).toBe(true)
    const aside = wrapper.get('[data-testid="split-layout-aside"]')
    expect(aside.element.tagName).toBe('ASIDE')
    expect(aside.attributes('aria-label')).toBe('发布摘要')
    expect(wrapper.findAll('.summary')).toHaveLength(1)
    expect(wrapper.findAll('[data-testid="publish"]')).toHaveLength(1)
    expect(wrapper.get('.split-layout__compact').text()).toBe('经本机直连 · 可以发布')
  })

  it('toggles the small-screen summary panel with aria-expanded/controls and emits v-model', async () => {
    mountLayout()
    const toggle = wrapper.get('[data-testid="split-layout-toggle"]')
    const panel = wrapper.get('[data-testid="split-layout-panel"]')
    expect(toggle.attributes('aria-controls')).toBe(panel.attributes('id'))
    expect(toggle.attributes('aria-expanded')).toBe('false')
    expect(toggle.text()).toContain('展开摘要')

    await toggle.trigger('click')
    expect(toggle.attributes('aria-expanded')).toBe('true')
    expect(wrapper.classes()).toContain('split-layout--expanded')
    expect(wrapper.emitted('update:expanded')).toEqual([[true]])
    expect(toggle.text()).toContain('收起摘要')

    await wrapper.setProps({ expanded: true })
    await wrapper.setProps({ expanded: false })
    expect(toggle.attributes('aria-expanded')).toBe('false')
  })

  it('uses the localized default summary label', () => {
    setLocale('en-US', { persist: false })
    wrapper = mount(SplitLayout, { slots: { default: 'x', aside: 'y' } })
    expect(wrapper.get('aside').attributes('aria-label')).toBe('Summary')
    expect(wrapper.get('[data-testid="split-layout-toggle"]').text()).toContain('Show summary')
  })

  it('is a sticky side column on desktop and a bottom-pinned bar below 1024px', () => {
    const { descriptor } = parse(splitLayoutSource)
    const css = descriptor.styles.map((style) => style.content).join('\n')
    const desktop = css.slice(0, css.indexOf('@media (max-width: 1023px)'))
    const mobile = css.slice(css.indexOf('@media (max-width: 1023px)'))
    expect(desktop).toMatch(/\.split-layout \{[^}]*grid-template-columns: minmax\(0, 1fr\) minmax\(18rem, 22\.5rem\)/)
    expect(desktop).toMatch(/\.split-layout__aside \{[^}]*position: sticky;[^}]*top: var\(--space-6\)/)
    expect(mobile).toMatch(/\.split-layout__aside \{[^}]*bottom: 0/)
    expect(mobile).toMatch(/\.split-layout--expanded \.split-layout__panel \{[^}]*display: grid/)
  })
})
