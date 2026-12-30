import { afterEach, describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import BaseTabs from './BaseTabs.vue'

describe('BaseTabs', () => {
  afterEach(() => {
    document.body.innerHTML = ''
  })

  it('renders tabs without badges and emits update:modelValue on click', async () => {
    const wrapper = mount(BaseTabs, {
      props: {
        tabs: [
          { id: 'overview', label: '概览' },
          { id: 'nodes', label: '节点' },
        ],
        modelValue: 'overview',
      },
    })

    const tabs = wrapper.findAll('[role="tab"]')
    expect(tabs).toHaveLength(2)
    expect(tabs[0].attributes('aria-selected')).toBe('true')
    expect(tabs[0].attributes('aria-controls')).toBe('tab-panel-overview')
    expect(tabs[0].attributes('tabindex')).toBe('0')
    expect(tabs[1].attributes('aria-selected')).toBe('false')
    expect(tabs[1].attributes('tabindex')).toBe('-1')
    expect(wrapper.findAll('.base-tabs__badge')).toHaveLength(0)

    await tabs[0].trigger('click')
    expect(wrapper.emitted('update:modelValue')).toBeUndefined()

    await tabs[1].trigger('click')
    expect(wrapper.emitted('update:modelValue')).toEqual([['nodes']])
    wrapper.unmount()
  })

  it('renders optional tab.badge and tab.badgeTone with safe fallback', () => {
    const wrapper = mount(BaseTabs, {
      props: {
        tabs: [
          { id: 'overview', label: '概览', badge: 0 },
          { id: 'nodes', label: '节点执行状态', badge: 3, badgeTone: 'danger' },
          { id: 'logs', label: '日志与审计', badge: '进行中', badgeTone: 'warning' },
          { id: 'sync', label: '同步', badge: 1, badgeTone: 'unknown-tone' },
          { id: 'empty-null', label: '空值', badge: null },
          { id: 'empty-str', label: '空串', badge: '' },
          { id: 'empty-false', label: '假值', badge: false },
        ],
        modelValue: 'overview',
      },
    })

    const tabs = wrapper.findAll('[role="tab"]')
    expect(tabs[0].get('.base-tabs__badge').text()).toBe('0')
    expect(tabs[0].get('.base-tabs__badge').classes()).toContain('base-tabs__badge--neutral')

    expect(tabs[1].get('.base-tabs__badge').text()).toBe('3')
    expect(tabs[1].get('.base-tabs__badge').classes()).toContain('base-tabs__badge--danger')

    expect(tabs[2].get('.base-tabs__badge').text()).toBe('进行中')
    expect(tabs[2].get('.base-tabs__badge').classes()).toContain('base-tabs__badge--warning')

    expect(tabs[3].get('.base-tabs__badge').text()).toBe('1')
    expect(tabs[3].get('.base-tabs__badge').classes()).toContain('base-tabs__badge--neutral')

    expect(tabs[4].find('.base-tabs__badge').exists()).toBe(false)
    expect(tabs[5].find('.base-tabs__badge').exists()).toBe(false)
    expect(tabs[6].find('.base-tabs__badge').exists()).toBe(false)
    wrapper.unmount()
  })

  it('supports ArrowRight, ArrowLeft, Home, and End keyboard navigation with wrapping and focus', async () => {
    const wrapper = mount(BaseTabs, {
      attachTo: document.body,
      props: {
        tabs: [
          { id: 'overview', label: '概览' },
          { id: 'nodes', label: '节点' },
          { id: 'logs', label: '日志' },
          { id: 'maintenance', label: '维护' },
        ],
        modelValue: 'overview',
      },
    })

    const tabs = wrapper.findAll('[role="tab"]')
    tabs[0].element.focus()

    await tabs[0].trigger('keydown', { key: 'ArrowRight' })
    expect(wrapper.emitted('update:modelValue')?.at(-1)).toEqual(['nodes'])
    expect(document.activeElement).toBe(tabs[1].element)
    await wrapper.setProps({ modelValue: 'nodes' })

    await tabs[1].trigger('keydown', { key: 'End' })
    expect(wrapper.emitted('update:modelValue')?.at(-1)).toEqual(['maintenance'])
    expect(document.activeElement).toBe(tabs[3].element)
    await wrapper.setProps({ modelValue: 'maintenance' })

    // Wrapping forward from last tab goes to first tab.
    await tabs[3].trigger('keydown', { key: 'ArrowRight' })
    expect(wrapper.emitted('update:modelValue')?.at(-1)).toEqual(['overview'])
    expect(document.activeElement).toBe(tabs[0].element)
    await wrapper.setProps({ modelValue: 'overview' })

    // Wrapping backward from first tab goes to last tab.
    await tabs[0].trigger('keydown', { key: 'ArrowLeft' })
    expect(wrapper.emitted('update:modelValue')?.at(-1)).toEqual(['maintenance'])
    expect(document.activeElement).toBe(tabs[3].element)
    await wrapper.setProps({ modelValue: 'maintenance' })

    await tabs[3].trigger('keydown', { key: 'Home' })
    expect(wrapper.emitted('update:modelValue')?.at(-1)).toEqual(['overview'])
    expect(document.activeElement).toBe(tabs[0].element)

    wrapper.unmount()
  })

  it('reveals an off-screen tab on route changes without stealing focus', async () => {
    const wrapper = mount(BaseTabs, {
      attachTo: document.body,
      props: {
        tabs: [{ id: 'overview', label: 'Overview' }, { id: 'history', label: 'History' }],
        modelValue: 'overview',
      },
    })
    const bar = wrapper.element
    Object.defineProperties(bar, { clientWidth: { value: 280 }, scrollWidth: { value: 360 } })
    bar.getBoundingClientRect = () => ({ left: 16, right: 296 })
    const [first, last] = wrapper.findAll('[role="tab"]')
    last.element.getBoundingClientRect = () => ({ left: 286, right: 376 })
    first.element.getBoundingClientRect = () => ({ left: -64, right: 46 })
    await wrapper.setProps({ modelValue: 'history' })
    expect(bar.scrollLeft).toBe(80)
    expect(document.activeElement).toBe(document.body)
    await wrapper.setProps({ modelValue: 'overview' })
    expect(bar.scrollLeft).toBe(0)
    wrapper.unmount()
  })

  it('skips disabled tabs on keyboard navigation and ignores clicks on disabled tabs', async () => {
    const wrapper = mount(BaseTabs, {
      attachTo: document.body,
      props: {
        tabs: [
          { id: 'overview', label: '概览' },
          { id: 'nodes', label: '节点', disabled: true },
          { id: 'logs', label: '日志' },
        ],
        modelValue: 'overview',
      },
    })

    const tabs = wrapper.findAll('[role="tab"]')
    expect(tabs[1].attributes('disabled')).toBeDefined()
    await tabs[1].trigger('click')
    expect(wrapper.emitted('update:modelValue')).toBeUndefined()

    tabs[0].element.focus()
    await tabs[0].trigger('keydown', { key: 'ArrowRight' })
    expect(wrapper.emitted('update:modelValue')).toEqual([['logs']])
    expect(document.activeElement).toBe(tabs[2].element)

    wrapper.unmount()
  })
})
